package remote

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"io"
	"math"
	"net"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"github.com/jlaffaye/ftp"
	"ramos/internal/connection"
)

const ftpIdleTimeout = 20 * time.Second

// FTP's STOR/RNTO commands do not provide an atomic no-replace primitive.
// Uploads use private staging directories and check the final destination twice.
// Another client racing the final RNTO remains a protocol limitation.
var errFTPTemporaryCleanup = errors.New("FTP temporary files could not be cleaned up; check the remote directory and retry")
var errFTPCommitUncertain = errors.New("The FTP commit result is unconfirmed; check the target directory and start the transfer again")

type ftpBackend struct {
	profile  connection.Input
	mu       sync.Mutex
	password string
	tls      *tls.Config
	ctx      context.Context
	cancel   context.CancelFunc
	done     chan struct{}
	failure  error
}

func OpenFTP(ctx context.Context, p connection.Input, c Credentials) (*Files, error) {
	return openFTPWithTLS(ctx, p, c, nil)
}

// The optional trust config is internal for controlled TLS fixtures, never a UI bypass.
func openFTPWithTLS(ctx context.Context, p connection.Input, c Credentials, trust *tls.Config) (*Files, error) {
	p, err := connection.Normalize(p)
	if err != nil {
		return nil, err
	}
	if p.Protocol != connection.FTP && p.Protocol != connection.FTPS {
		return nil, errors.New("This connection is not FTP/FTPS")
	}
	if strings.ContainsAny(c.Password, "\x00\r\n") {
		return nil, errors.New("The FTP password contains invalid control characters")
	}
	base, cancel := context.WithCancel(context.Background())
	b := &ftpBackend{profile: p, password: c.Password, ctx: base, cancel: cancel, done: make(chan struct{})}
	if p.Protocol == connection.FTPS {
		b.tls = &tls.Config{MinVersion: tls.VersionTLS12, ServerName: p.Host, ClientSessionCache: tls.NewLRUClientSessionCache(16)}
		if trust != nil {
			if trust.InsecureSkipVerify {
				cancel()
				return nil, errors.New("FTPS does not allow skipping certificate verification")
			}
			b.tls.RootCAs = trust.RootCAs
		}
	}
	stop := context.AfterFunc(ctx, cancel)
	client, err := b.open(base)
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	var home string
	if err == nil {
		home, err = client.conn.CurrentDir()
	}
	stop()
	if err == nil && !validFTPPath(home) {
		err = errors.New("The FTP server returned an invalid home directory")
	}
	if err != nil || ctx.Err() != nil {
		cancel()
		if client != nil {
			client.Close()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	f := &Files{ftp: b, jobs: map[string]*transferJob{}, home: path.Clean(home)}
	go b.monitor(client)
	f.watch()
	return f, nil
}

func (b *ftpBackend) monitor(client *ftpFileClient) {
	defer close(b.done)
	defer client.Close()
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-b.ctx.Done():
			return
		case <-ticker.C:
			if err := client.conn.NoOp(); err != nil {
				b.mu.Lock()
				if b.ctx.Err() == nil {
					b.failure = err
				}
				b.mu.Unlock()
				b.cancel()
				return
			}
		}
	}
}

func (b *ftpBackend) Wait() error { <-b.done; b.mu.Lock(); defer b.mu.Unlock(); return b.failure }
func (b *ftpBackend) Close() error {
	b.cancel()
	b.mu.Lock()
	b.password = ""
	b.mu.Unlock()
	<-b.done
	return nil
}

type ftpFileClient struct {
	conn       *ftp.ServerConn
	backend    *ftpBackend
	ctx        context.Context
	cancel     context.CancelFunc
	stopBase   func() bool
	stopCancel func() bool
	mu         sync.Mutex
	wires      map[net.Conn]bool
	closed     bool
	listLimit  bool
}

func (b *ftpBackend) open(ctx context.Context) (*ftpFileClient, error) {
	b.mu.Lock()
	password := b.password
	b.mu.Unlock()
	if b.ctx.Err() != nil {
		return nil, errors.New("The FTP session is closed; reconnect")
	}
	owned, cancel := context.WithCancel(ctx)
	c := &ftpFileClient{backend: b, ctx: owned, cancel: cancel, wires: map[net.Conn]bool{}}
	c.stopBase = context.AfterFunc(b.ctx, cancel)
	c.stopCancel = context.AfterFunc(owned, c.closeWires)
	first := true
	dial := func(network, address string) (net.Conn, error) {
		control := first
		first = false
		dialCtx, cancelDial := context.WithTimeout(owned, 12*time.Second)
		defer cancelDial()
		raw, err := (&net.Dialer{}).DialContext(dialCtx, network, address)
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		if c.closed || owned.Err() != nil {
			c.mu.Unlock()
			raw.Close()
			return nil, context.Canceled
		}
		c.wires[raw] = true
		limit := int64(0)
		if !control && c.listLimit {
			limit = 8 << 20
		}
		c.mu.Unlock()
		wire := &ftpWire{Conn: raw, owner: c, remaining: limit, limited: limit > 0}
		if b.tls != nil && (!control || b.profile.FTPSMode == "implicit") {
			return tls.Client(wire, b.tls), nil
		}
		return wire, nil
	}
	options := []ftp.DialOption{ftp.DialWithDialFunc(dial), ftp.DialWithShutTimeout(ftpIdleTimeout), ftp.DialWithTrustPasvIP(false)}
	if b.tls != nil {
		if b.profile.FTPSMode == "implicit" {
			options = append(options, ftp.DialWithTLS(b.tls))
		} else {
			options = append(options, ftp.DialWithExplicitTLS(b.tls))
		}
	}
	connectCtx, stopConnect := context.WithTimeout(owned, 12*time.Second)
	stopTimeout := context.AfterFunc(connectCtx, c.closeWires)
	var err error
	c.conn, err = ftp.Dial(Address(b.profile), options...)
	if err == nil {
		err = c.conn.Login(b.profile.Username, password)
	}
	stopTimeout()
	if connectCtx.Err() != nil {
		err = connectCtx.Err()
	}
	stopConnect()
	if err != nil {
		c.Close()
		if classified := transportError(err); classified != err {
			return nil, classified
		}
		return nil, errors.Wrap(err, "FTP connection failed")
	}
	return c, nil
}

func (c *ftpFileClient) closeWires() {
	c.mu.Lock()
	c.closed = true
	wires := make([]net.Conn, 0, len(c.wires))
	for wire := range c.wires {
		wires = append(wires, wire)
	}
	c.mu.Unlock()
	for _, wire := range wires {
		_ = wire.Close()
	}
}
func (c *ftpFileClient) Close() error {
	c.cancel()
	c.stopBase()
	c.stopCancel()
	c.closeWires()
	return nil
}

type ftpWire struct {
	net.Conn
	owner     *ftpFileClient
	remaining int64
	limited   bool
}

func (c *ftpWire) Read(p []byte) (int, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(ftpIdleTimeout))
	if c.limited && c.remaining <= 0 {
		return 0, errors.New("The FTP directory response exceeds 8 MiB")
	}
	if c.limited && int64(len(p)) > c.remaining {
		p = p[:c.remaining]
	}
	n, err := c.Conn.Read(p)
	if c.limited {
		c.remaining -= int64(n)
	}
	return n, err
}
func (c *ftpWire) Write(p []byte) (int, error) {
	_ = c.Conn.SetWriteDeadline(time.Now().Add(ftpIdleTimeout))
	return c.Conn.Write(p)
}
func (c *ftpWire) Close() error {
	c.owner.mu.Lock()
	delete(c.owner.wires, c.Conn)
	c.owner.mu.Unlock()
	return c.Conn.Close()
}

func validFTPPath(name string) bool {
	return path.IsAbs(name) && !strings.ContainsAny(name, "\x00\r\n")
}
func (c *ftpFileClient) ReadDirContext(ctx context.Context, name string) ([]os.FileInfo, error) {
	if !validFTPPath(name) {
		return nil, errors.New("The FTP path must be a valid absolute path")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.listLimit = true
	c.mu.Unlock()
	items, err := c.conn.List(name)
	c.mu.Lock()
	c.listLimit = false
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if len(items) > 10000 {
		return nil, errors.New("The directory has more than 10000 entries; open a smaller directory")
	}
	infos := make([]os.FileInfo, 0, len(items))
	for _, e := range items {
		if e.Name == "." || e.Name == ".." {
			continue
		}
		if !validFileName(e.Name) || e.Size > math.MaxInt64 {
			return nil, errors.New("The FTP server returned an invalid file entry")
		}
		infos = append(infos, ftpInfo{e})
	}
	return infos, nil
}
func (c *ftpFileClient) Lstat(name string) (os.FileInfo, error) {
	if !validFTPPath(name) {
		return nil, errors.New("Invalid FTP path")
	}
	name = path.Clean(name)
	if name == "/" {
		return ftpInfo{&ftp.Entry{Name: "/", Type: ftp.EntryTypeFolder}}, nil
	}
	// Prefer MLST to avoid downloading the whole parent directory for every
	// entry in a recursive transfer. A failed MLST is not proof of absence;
	// require a successful parent listing before reporting ErrNotExist.
	if entry, err := c.conn.GetEntry(name); err == nil {
		if entry.Size > math.MaxInt64 {
			return nil, errors.New("Invalid FTP file size")
		}
		entry.Name = path.Base(name)
		return ftpInfo{entry}, nil
	}
	entries, err := c.ReadDirContext(c.ctx, path.Dir(name))
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Name() == path.Base(name) {
			return entry, nil
		}
	}
	return nil, &os.PathError{Op: "stat", Path: name, Err: os.ErrNotExist}
}
func (c *ftpFileClient) Open(name string) (io.ReadCloser, error) {
	if !validFTPPath(name) {
		return nil, errors.New("Invalid FTP path")
	}
	return c.conn.Retr(name)
}
func (c *ftpFileClient) Mkdir(name string) error {
	if !validFTPPath(name) {
		return errors.New("Invalid FTP path")
	}
	if _, err := c.Lstat(name); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return os.ErrExist
	}
	return c.conn.MakeDir(name)
}
func (c *ftpFileClient) Rename(from, to string) error {
	if !validFTPPath(from) || !validFTPPath(to) {
		return errors.New("Invalid FTP path")
	}
	if _, err := c.Lstat(to); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return errors.New("The target name already exists; use a different name")
	}
	return c.conn.Rename(from, to)
}
func (c *ftpFileClient) Remove(name string) error {
	if !validFTPPath(name) {
		return errors.New("Invalid FTP path")
	}
	return c.conn.Delete(name)
}
func (c *ftpFileClient) RemoveDirectory(name string) error {
	if !validFTPPath(name) {
		return errors.New("Invalid FTP path")
	}
	return c.conn.RemoveDir(name)
}

type ftpInfo struct{ entry *ftp.Entry }

func (i ftpInfo) Name() string { return i.entry.Name }
func (i ftpInfo) Size() int64  { return int64(i.entry.Size) }
func (i ftpInfo) Mode() os.FileMode {
	switch i.entry.Type {
	case ftp.EntryTypeFolder:
		return os.ModeDir | 0755
	case ftp.EntryTypeLink:
		return os.ModeSymlink | 0777
	default:
		return 0644
	}
}
func (i ftpInfo) ModTime() time.Time { return i.entry.Time }
func (i ftpInfo) IsDir() bool        { return i.entry.Type == ftp.EntryTypeFolder }
func (i ftpInfo) Sys() any           { return nil }

type ftpUpload struct {
	client          *ftpFileClient
	writer          *io.PipeWriter
	done            chan error
	tempDir, target string
	once            sync.Once
	err             error
	committed       bool
}

func (c *ftpFileClient) OpenFile(name string, flags int) (io.WriteCloser, error) {
	if flags != (os.O_WRONLY|os.O_CREATE|os.O_EXCL) || !validFTPPath(name) {
		return nil, errors.New("FTP only supports uploading new files")
	}
	if _, err := c.Lstat(name); !os.IsNotExist(err) {
		if err != nil {
			return nil, err
		}
		return nil, errors.New("The target file already exists; skip it or keep both")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	tempDir := path.Join(path.Dir(name), ".ramos-upload-"+hex.EncodeToString(random[:]))
	if err := c.Mkdir(tempDir); err != nil {
		return nil, err
	}
	r, w := io.Pipe()
	u := &ftpUpload{client: c, writer: w, done: make(chan error, 1), tempDir: tempDir, target: name}
	go func() { err := c.conn.Stor(path.Join(tempDir, "payload"), r); r.CloseWithError(err); u.done <- err }()
	return u, nil
}
func (u *ftpUpload) Write(p []byte) (int, error) { return u.writer.Write(p) }
func (u *ftpUpload) Abort(err error)             { u.writer.CloseWithError(err) }
func (u *ftpUpload) Close() error {
	u.once.Do(func() {
		u.writer.Close()
		u.err = <-u.done
		if u.err == nil && u.client.ctx.Err() != nil {
			u.err = u.client.ctx.Err()
		}
		if u.err == nil {
			u.err = u.client.Rename(path.Join(u.tempDir, "payload"), u.target)
			u.committed = u.err == nil
			// Losing the final RNTO reply does not prove that the rename failed.
			// Never delete a possibly competing target or offer a blind retry.
			var networkError net.Error
			if u.err != nil && (errors.As(u.err, &networkError) || errors.Is(u.err, io.EOF) || errors.Is(u.err, io.ErrUnexpectedEOF) || u.client.ctx.Err() != nil) {
				u.err = errors.Join(u.err, errFTPCommitUncertain)
			}
		}
		if u.err == nil {
			u.err = u.client.RemoveDirectory(u.tempDir)
			if u.err == nil {
				return
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		cleanup, err := u.client.backend.open(ctx)
		if err == nil {
			defer cleanup.Close()
			for {
				// A cancelled STOR can take a moment to release its open file on
				// Windows servers. Retry this private staging directory only.
				err = nil
				payload := path.Join(u.tempDir, "payload")
				if _, statErr := cleanup.Lstat(payload); statErr == nil {
					err = cleanup.Remove(payload)
				} else if !os.IsNotExist(statErr) {
					err = statErr
				}
				if err == nil {
					err = cleanup.RemoveDirectory(u.tempDir)
				}
				if err == nil {
					break
				}
				select {
				case <-ctx.Done():
					break
				case <-time.After(50 * time.Millisecond):
				}
				if ctx.Err() != nil {
					break
				}
			}
		}
		if err != nil {
			u.err = errors.Join(u.err, errFTPTemporaryCleanup)
		}
	})
	return u.err
}
