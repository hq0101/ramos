package remote

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ramos/internal/connection"
)

type ftpFixture struct {
	root            string
	listener        net.Listener
	serverTLS       *tls.Config
	trust           *tls.Config
	implicit        bool
	mu              sync.Mutex
	connections     map[net.Conn]bool
	uploaded        atomic.Int64
	passwords       atomic.Int64
	tlsData         atomic.Int64
	loseRenameReply atomic.Bool
	wg              sync.WaitGroup
}

func newFTPFixture(t *testing.T, secure, implicit bool) *ftpFixture {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &ftpFixture{root: t.TempDir(), listener: l, implicit: implicit, connections: map[net.Conn]bool{}}
	if secure {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "FTP fixture"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, DNSNames: []string{"localhost"}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
		der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		pool := x509.NewCertPool()
		pool.AddCert(cert)
		f.trust = &tls.Config{RootCAs: pool}
		f.serverTLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	}
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			f.mu.Lock()
			f.connections[c] = true
			f.mu.Unlock()
			f.wg.Add(1)
			go func() {
				defer f.wg.Done()
				defer func() { c.Close(); f.mu.Lock(); delete(f.connections, c); f.mu.Unlock() }()
				f.serve(c)
			}()
		}
	}()
	t.Cleanup(func() {
		l.Close()
		f.mu.Lock()
		for c := range f.connections {
			c.Close()
		}
		f.mu.Unlock()
		f.wg.Wait()
	})
	return f
}

func (f *ftpFixture) profile() connection.Input {
	host, port, _ := net.SplitHostPort(f.listener.Addr().String())
	n, _ := strconv.Atoi(port)
	p := connection.Input{ID: "ftp-fixture", Name: "FTP fixture", Protocol: connection.FTP, Host: host, Port: n, Username: "fixture", Group: "tests"}
	if f.serverTLS != nil {
		p.Protocol = connection.FTPS
		p.FTPSMode = "explicit"
		if f.implicit {
			p.FTPSMode = "implicit"
		}
	}
	return p
}

func (f *ftpFixture) serve(raw net.Conn) {
	var conn net.Conn = raw
	if f.implicit {
		conn = tls.Server(raw, f.serverTLS)
	}
	r := bufio.NewReader(conn)
	reply := func(code int, msg string) { fmt.Fprintf(conn, "%d %s\r\n", code, msg) }
	reply(220, "Fixture ready")
	var passive net.Listener
	defer func() {
		if passive != nil {
			passive.Close()
		}
	}()
	var rename string
	protected := false
	full := func(name string) string {
		return filepath.Join(f.root, filepath.FromSlash(strings.TrimPrefix(name, "/")))
	}
	data := func() (net.Conn, error) {
		if passive == nil {
			return nil, fmt.Errorf("no passive socket")
		}
		if tcp, ok := passive.(*net.TCPListener); ok {
			tcp.SetDeadline(time.Now().Add(3 * time.Second))
		}
		c, e := passive.Accept()
		passive.Close()
		passive = nil
		if e != nil {
			return nil, e
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		if protected {
			f.tlsData.Add(1)
			secured := tls.Server(c, f.serverTLS)
			if err := secured.Handshake(); err != nil {
				c.Close()
				return nil, err
			}
			c = secured
		}
		return c, nil
	}
	for {
		line, e := r.ReadString('\n')
		if e != nil {
			return
		}
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		cmd, arg, _ := strings.Cut(line, " ")
		switch cmd {
		case "AUTH":
			if f.serverTLS == nil {
				reply(502, "No TLS")
				continue
			}
			reply(234, "Start TLS")
			conn = tls.Server(raw, f.serverTLS)
			r = bufio.NewReader(conn)
		case "USER":
			reply(331, "Password required")
		case "PASS":
			f.passwords.Add(1)
			if arg == "fixture-password" {
				reply(230, "Logged in")
			} else {
				reply(530, "Bad login")
			}
		case "FEAT":
			fmt.Fprint(conn, "211-Features\r\n MLST type*;size*;modify*;\r\n UTF8\r\n211 End\r\n")
		case "TYPE", "OPTS", "PBSZ", "NOOP":
			reply(200, "OK")
		case "PROT":
			protected = arg == "P"
			reply(200, "OK")
		case "PWD":
			reply(257, "\"/\" is current directory")
		case "EPSV":
			if passive != nil {
				passive.Close()
			}
			passive, e = net.Listen("tcp", "127.0.0.1:0")
			if e != nil {
				return
			}
			reply(229, fmt.Sprintf("Entering Extended Passive Mode (|||%d|)", passive.Addr().(*net.TCPAddr).Port))
		case "MLSD", "LIST":
			items, e := os.ReadDir(full(arg))
			if e != nil {
				reply(550, "Directory unavailable")
				continue
			}
			reply(150, "Opening data")
			c, e := data()
			if e != nil {
				reply(425, "Data failed")
				continue
			}
			for _, entry := range items {
				info, e := entry.Info()
				if e != nil {
					continue
				}
				kind := "file"
				if info.IsDir() {
					kind = "dir"
				}
				fmt.Fprintf(c, "type=%s;size=%d;modify=%s; %s\r\n", kind, info.Size(), info.ModTime().UTC().Format("20060102150405"), info.Name())
			}
			c.Close()
			reply(226, "Listed")
		case "RETR":
			file, e := os.Open(full(arg))
			if e != nil {
				reply(550, "File unavailable")
				continue
			}
			reply(150, "Opening data")
			c, e := data()
			if e != nil {
				file.Close()
				reply(425, "Data failed")
				continue
			}
			_, e = io.Copy(c, file)
			file.Close()
			c.Close()
			if e != nil {
				reply(426, "Transfer failed")
			} else {
				reply(226, "Transferred")
			}
		case "STOR":
			file, e := os.Create(full(arg))
			if e != nil {
				reply(550, "File unavailable")
				continue
			}
			reply(150, "Opening data")
			c, e := data()
			if e != nil {
				file.Close()
				reply(425, "Data failed")
				continue
			}
			buffer := make([]byte, 32*1024)
			for {
				n, readErr := c.Read(buffer)
				if n > 0 {
					file.Write(buffer[:n])
					f.uploaded.Add(int64(n))
					time.Sleep(time.Millisecond)
				}
				if readErr != nil {
					e = readErr
					break
				}
			}
			file.Close()
			c.Close()
			if e != io.EOF {
				reply(426, "Transfer failed")
			} else {
				reply(226, "Transferred")
			}
		case "MKD":
			if e = os.Mkdir(full(arg), 0755); e != nil {
				reply(550, "Cannot create directory")
			} else {
				reply(257, "Created")
			}
		case "DELE", "RMD":
			if e = os.Remove(full(arg)); e != nil {
				reply(550, "Cannot remove")
			} else {
				reply(250, "Removed")
			}
		case "RNFR":
			rename = full(arg)
			if _, e = os.Lstat(rename); e != nil {
				reply(550, "Missing source")
			} else {
				reply(350, "Destination required")
			}
		case "RNTO":
			if e = os.Rename(rename, full(arg)); e != nil {
				reply(550, "Cannot rename")
			} else {
				if f.loseRenameReply.Load() {
					return
				}
				reply(250, "Renamed")
			}
		case "QUIT":
			reply(221, "Bye")
			return
		default:
			reply(502, "Unsupported")
		}
	}
}

func openFixtureFTP(t *testing.T, fixture *ftpFixture) *Files {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	f, err := openFTPWithTLS(ctx, fixture.profile(), Credentials{Password: "fixture-password"}, fixture.trust)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestFTPAndFTPSFileRoundTrip(t *testing.T) {
	for _, mode := range []string{"plain", "explicit", "implicit"} {
		t.Run(mode, func(t *testing.T) {
			fixture := newFTPFixture(t, mode != "plain", mode == "implicit")
			f := openFixtureFTP(t, fixture)
			local := t.TempDir()
			source := filepath.Join(local, "source")
			os.MkdirAll(filepath.Join(source, "empty"), 0755)
			os.WriteFile(filepath.Join(source, "文 件.txt"), []byte("hello FTP\n"), 0600)
			os.WriteFile(filepath.Join(source, "zero"), nil, 0600)
			job, err := f.StartTransfer("upload", source, "/tree")
			if err != nil {
				t.Fatal(err)
			}
			if got := waitTreeTransfer(t, f, job.ID); got.State != "completed" || got.CompletedFiles != 2 {
				t.Fatalf("upload: %+v", got)
			}
			dir, err := f.Directory(context.Background(), "/tree")
			if err != nil || len(dir.Entries) != 3 {
				t.Fatalf("directory: %+v %v", dir, err)
			}
			download := filepath.Join(local, "download")
			job, err = f.StartTransfer("download", download, "/tree")
			if err != nil {
				t.Fatal(err)
			}
			if got := waitTreeTransfer(t, f, job.ID); got.State != "completed" {
				t.Fatalf("download: %+v", got)
			}
			got, err := os.ReadFile(filepath.Join(download, "文 件.txt"))
			if err != nil || string(got) != "hello FTP\n" {
				t.Fatalf("roundtrip: %q %v", got, err)
			}
			if mode != "plain" && fixture.tlsData.Load() == 0 {
				t.Fatal("FTPS did not protect data connection")
			}
			job, err = f.StartTransfer("upload", filepath.Join(source, "文 件.txt"), "/tree/文 件.txt")
			if err != nil {
				t.Fatal(err)
			}
			if got := waitTreeTransfer(t, f, job.ID); got.State != "failed" {
				t.Fatalf("existing target was overwritten: %+v", got)
			}
			if err = f.Operation("rename", "/tree", "文 件.txt", "renamed.txt"); err != nil {
				t.Fatal(err)
			}
			if err = f.Operation("delete", "/tree", "renamed.txt", ""); err != nil {
				t.Fatal(err)
			}
			if err = f.Operation("mkdir", "/tree", "new-directory", ""); err != nil {
				t.Fatal(err)
			}
			if err = f.Operation("delete", "/tree", "new-directory", ""); err != nil {
				t.Fatal(err)
			}
			entries, _ := os.ReadDir(filepath.Join(fixture.root, "tree"))
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), ".ramos-") {
					t.Fatalf("temporary upload left: %s", e.Name())
				}
			}
		})
	}
}

func TestFTPSRejectsUntrustedCertificateBeforePassword(t *testing.T) {
	for _, implicit := range []bool{false, true} {
		t.Run(fmt.Sprint(implicit), func(t *testing.T) {
			fixture := newFTPFixture(t, true, implicit)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			f, err := OpenFTP(ctx, fixture.profile(), Credentials{Password: "fixture-password"})
			if err == nil {
				f.Close()
				t.Fatal("untrusted TLS accepted")
			}
			if fixture.passwords.Load() != 0 {
				t.Fatal("password sent before certificate was trusted")
			}
		})
	}
}

func TestFTPCancelCleansTemporaryUploadAndPreservesSession(t *testing.T) {
	fixture := newFTPFixture(t, false, false)
	f := openFixtureFTP(t, fixture)
	source := filepath.Join(t.TempDir(), "large")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Truncate(32 << 20); err != nil {
		t.Fatal(err)
	}
	file.Close()
	job, err := f.StartTransfer("upload", source, "/large")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for fixture.uploaded.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if fixture.uploaded.Load() == 0 {
		t.Fatal("transfer never started")
	}
	if err = f.Cancel(job.ID); err != nil {
		t.Fatal(err)
	}
	got := waitTreeTransfer(t, f, job.ID)
	if got.State != "cancelled" || !got.CanRetry {
		t.Fatalf("cancelled: %+v", got)
	}
	entries, err := os.ReadDir(fixture.root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary files remain: %+v %v", entries, err)
	}
	if _, err = f.Directory(context.Background(), "/"); err != nil {
		t.Fatalf("cancel broke browser: %v", err)
	}
}

func TestFTPRejectsCommandInjectionAndBadLogin(t *testing.T) {
	fixture := newFTPFixture(t, false, false)
	if f, err := OpenFTP(context.Background(), fixture.profile(), Credentials{Password: "bad"}); err == nil {
		f.Close()
		t.Fatal("bad password accepted")
	}
	f := openFixtureFTP(t, fixture)
	if _, err := f.Directory(context.Background(), "/\r\nDELE file"); err == nil {
		t.Fatal("command injection accepted")
	}
	if err := f.Operation("mkdir", "/", "new\nname", ""); err == nil {
		t.Fatal("newline name accepted")
	}
}

func TestFTPCloseCleansRunningUpload(t *testing.T) {
	fixture := newFTPFixture(t, false, false)
	f := openFixtureFTP(t, fixture)
	source := filepath.Join(t.TempDir(), "large")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	if err = file.Truncate(32 << 20); err != nil {
		t.Fatal(err)
	}
	file.Close()
	if _, err = f.StartTransfer("upload", source, "/large"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for fixture.uploaded.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if fixture.uploaded.Load() == 0 {
		t.Fatal("transfer never started")
	}
	start := time.Now()
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 5*time.Second {
		t.Fatal("close blocked")
	}
	entries, err := os.ReadDir(fixture.root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("shutdown left upload staging: %+v %v", entries, err)
	}
	if f.Status().Connected {
		t.Fatal("closed session is connected")
	}
}

func TestFTPUncertainCommitPreservesFileAndDisablesBlindRetry(t *testing.T) {
	fixture := newFTPFixture(t, false, false)
	f := openFixtureFTP(t, fixture)
	fixture.loseRenameReply.Store(true)
	source := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(source, []byte("committed"), 0600); err != nil {
		t.Fatal(err)
	}
	job, err := f.StartTransfer("upload", source, "/reply-lost")
	if err != nil {
		t.Fatal(err)
	}
	got := waitTreeTransfer(t, f, job.ID)
	if got.State != "failed" || got.CanRetry || !strings.Contains(got.Error, "commit result is unconfirmed") {
		t.Fatalf("uncertain commit: %+v", got)
	}
	data, err := os.ReadFile(filepath.Join(fixture.root, "reply-lost"))
	if err != nil || string(data) != "committed" {
		t.Fatalf("unconfirmed target must remain untouched: %q %v", data, err)
	}
}
