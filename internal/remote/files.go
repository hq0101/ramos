package remote

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"github.com/cockroachdb/errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"ramos/internal/connection"
	"ramos/internal/diagnostic"
)

type FileEntry struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`
	Directory bool   `json:"directory"`
	Link      bool   `json:"link"`
	Modified  string `json:"modified"`
}
type Directory struct {
	Path    string      `json:"path"`
	Entries []FileEntry `json:"entries"`
}
type Transfer struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Direction      string `json:"direction"`
	Bytes          int64  `json:"bytes"`
	Total          int64  `json:"total"`
	State          string `json:"state"`
	Error          string `json:"error"`
	Local          string `json:"local"`
	Remote         string `json:"remote"`
	CanRetry       bool   `json:"canRetry"`
	Files          int    `json:"files"`
	CompletedFiles int    `json:"completedFiles"`
}
type transferJob struct {
	mu     sync.Mutex
	info   Transfer
	cancel context.CancelFunc
}
type Files struct {
	client    *sftp.Client
	ftp       *ftpBackend
	ssh       *ssh.Client
	mu        sync.Mutex
	jobs      map[string]*transferJob
	transfers sync.WaitGroup
	closed    bool
	home      string
	owned     bool
	failure   string
	ended     bool
	done      chan struct{}
	journal   *diagnostic.Journal
	reference string
}

func OpenFiles(ctx context.Context, p connection.Input, c Credentials) (*Files, error) {
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	sc, err := openSFTPContext(ctx, client)
	if err != nil || ctx.Err() != nil {
		client.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	home, err := sc.Getwd()
	if err != nil {
		sc.Close()
		client.Close()
		return nil, err
	}
	f := &Files{client: sc, ssh: client, jobs: map[string]*transferJob{}, home: home, owned: true}
	f.watch()
	return f, nil
}
func entries(infos []os.FileInfo) []FileEntry {
	result := make([]FileEntry, 0, len(infos))
	for _, i := range infos {
		result = append(result, FileEntry{Name: i.Name(), Size: i.Size(), Directory: i.IsDir(), Link: i.Mode()&os.ModeSymlink != 0, Modified: i.ModTime().Format(time.RFC3339)})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Directory != result[j].Directory {
			return result[i].Directory
		}
		return result[i].Name < result[j].Name
	})
	return result
}
func LocalDirectory(dir string) (Directory, error) {
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return Directory{}, err
	}
	f, err := os.Open(absolute)
	if err != nil {
		return Directory{}, err
	}
	defer f.Close()
	infos, err := f.Readdir(10001)
	if err != nil && !errors.Is(err, io.EOF) {
		return Directory{}, err
	}
	if len(infos) > 10000 {
		return Directory{}, errors.New("The directory has more than 10000 entries; open a smaller directory")
	}
	return Directory{Path: absolute, Entries: entries(infos)}, nil
}
func (f *Files) Directory(ctx context.Context, dir string) (Directory, error) {
	if dir == "" {
		dir = f.home
	}
	if !path.IsAbs(dir) {
		dir = path.Join(f.home, dir)
	}
	dir = path.Clean(dir)
	var client fileClient = sftpFileClient{f.client}
	if f.ftp != nil {
		var err error
		client, err = f.ftp.open(ctx)
		if err != nil {
			return Directory{}, err
		}
		defer client.Close()
	}
	infos, err := client.ReadDirContext(ctx, dir)
	if err != nil {
		return Directory{}, err
	}
	if len(infos) > 10000 {
		return Directory{}, errors.New("The directory has more than 10000 entries; open a smaller directory")
	}
	return Directory{Path: dir, Entries: entries(infos)}, nil
}
func (f *Files) StartTransfer(direction, local, remotePath string) (Transfer, error) {
	if direction != "upload" && direction != "download" {
		return Transfer{}, errors.New("Invalid transfer direction")
	}
	if !filepath.IsAbs(local) || !path.IsAbs(remotePath) {
		return Transfer{}, errors.New("Transfer paths must be absolute")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed || f.ended {
		return Transfer{}, errors.New("The file session is closed")
	}
	active := 0
	for _, j := range f.jobs {
		j.mu.Lock()
		if j.info.State == "running" {
			if direction == "upload" && j.info.Direction == "upload" && overlappingRemotePaths(remotePath, j.info.Remote) {
				j.mu.Unlock()
				return Transfer{}, errors.New("An upload to the target path is already running; wait for it to finish")
			}
			active++
		}
		j.mu.Unlock()
	}
	if active >= 4 {
		return Transfer{}, errors.New("At most 4 transfers can run per session")
	}
	// Retain a bounded history rather than letting progress records grow forever.
	if len(f.jobs) >= 100 {
		for id, j := range f.jobs {
			j.mu.Lock()
			done := j.info.State != "running"
			j.mu.Unlock()
			if done {
				delete(f.jobs, id)
			}
		}
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return Transfer{}, err
	}
	id := hex.EncodeToString(b[:])
	ctx, cancel := context.WithCancel(context.Background())
	job := &transferJob{info: Transfer{ID: id, Name: filepath.Base(local), Direction: direction, State: "running", Local: local, Remote: remotePath, CanRetry: true}, cancel: cancel}
	f.jobs[id] = job
	f.transfers.Add(1)
	initial := job.info
	go f.copy(ctx, job, local, remotePath)
	return initial, nil
}
func (f *Files) copy(ctx context.Context, j *transferJob, local, remotePath string) {
	defer f.transfers.Done()
	var err error
	started := time.Now()
	defer func() {
		f.mu.Lock()
		journal, reference := f.journal, f.reference
		f.mu.Unlock()
		journal.Record("transfer", f.Protocol(), reference, err, time.Since(started))
	}()
	defer func() {
		j.cancel()
		j.mu.Lock()
		defer j.mu.Unlock()
		if err != nil {
			j.info.State = "failed"
			j.info.Error = err.Error()
			if errors.Is(err, context.Canceled) {
				j.info.State = "cancelled"
				j.info.Error = ""
			}
		} else {
			j.info.State = "completed"
		}
	}()
	// Each transfer owns a subsystem channel. Cancelling it leaves the directory
	// browser and other transfers on the SSH connection alive.
	client, openErr := f.transferClient(ctx)
	if openErr != nil {
		err = openErr
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	err = f.copyTree(ctx, client, j, local, remotePath)

}
func (f *Files) Transfers() []Transfer {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Transfer, 0, len(f.jobs))
	for _, j := range f.jobs {
		j.mu.Lock()
		out = append(out, j.info)
		j.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func (f *Files) Cancel(id string) error {
	f.mu.Lock()
	j := f.jobs[id]
	f.mu.Unlock()
	if j == nil {
		return errors.New("The transfer job does not exist")
	}
	j.cancel()
	return nil
}
func (f *Files) Close() error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return nil
	}
	f.closed = true
	for _, j := range f.jobs {
		j.cancel()
	}
	f.mu.Unlock()
	if f.ftp != nil {
		// Keep authentication available briefly for cancelled uploads to remove
		// their private staging paths before shutting down the FTP backend.
		done := make(chan struct{})
		go func() { f.transfers.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(8 * time.Second):
		}
		return f.ftp.Close()
	}
	_ = f.client.Close()
	if f.owned {
		return f.ssh.Close()
	}
	return nil
}

type FileStatus struct {
	Connected bool   `json:"connected"`
	Detail    string `json:"detail"`
}

func (f *Files) watch() {
	f.done = make(chan struct{})
	go func() {
		defer close(f.done)
		var err error
		if f.ftp != nil {
			err = f.ftp.Wait()
		} else {
			err = f.client.Wait()
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.ended = true
		if err != nil && !f.closed {
			f.failure = err.Error()
		}
	}()
}

func (f *Files) Protocol() string {
	if f.ftp != nil {
		return string(f.ftp.profile.Protocol)
	}
	return "SFTP"
}
func (f *Files) Status() FileStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return FileStatus{Connected: !f.closed && !f.ended, Detail: f.failure}
}
