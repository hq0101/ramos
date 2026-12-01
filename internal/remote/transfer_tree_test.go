package remote

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
	"ramos/internal/connection"
)

type slowFileReader struct{ sftp.FileReader }

type slowFileWriter struct{ sftp.FileWriter }

func (s slowFileWriter) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	v, e := s.FileWriter.Filewrite(r)
	return slowWriterAt{v}, e
}

type slowWriterAt struct{ io.WriterAt }

func (s slowWriterAt) WriteAt(p []byte, off int64) (int, error) {
	time.Sleep(15 * time.Millisecond)
	return s.WriterAt.WriteAt(p, off)
}

func (s slowFileReader) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	v, e := s.FileReader.Fileread(r)
	return slowReaderAt{v}, e
}

type slowReaderAt struct{ io.ReaderAt }

func (s slowReaderAt) ReadAt(p []byte, off int64) (int, error) {
	time.Sleep(15 * time.Millisecond)
	return s.ReaderAt.ReadAt(p, off)
}

func memoryTransferFiles(t *testing.T) *Files {
	t.Helper()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		server, channels, requests, err := ssh.NewServerConn(conn, config)
		if err != nil {
			conn.Close()
			return
		}
		defer server.Close()
		go ssh.DiscardRequests(requests)
		handlers := sftp.InMemHandler()
		handlers.FileGet = slowFileReader{handlers.FileGet}
		handlers.FilePut = slowFileWriter{handlers.FilePut}
		for next := range channels {
			channel, reqs, err := next.Accept()
			if err != nil {
				continue
			}
			go func() {
				defer channel.Close()
				for r := range reqs {
					if r.Type != "subsystem" {
						r.Reply(false, nil)
						continue
					}
					r.Reply(true, nil)
					srv := sftp.NewRequestServer(channel, handlers)
					srv.Serve()
					srv.Close()
					return
				}
			}()
		}
	}()
	client, err := ssh.Dial("tcp", listener.Addr().String(), &ssh.ClientConfig{User: "fixture", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	sc, err := sftp.NewClient(client)
	if err != nil {
		client.Close()
		t.Fatal(err)
	}
	f := &Files{client: sc, ssh: client, owned: true, jobs: map[string]*transferJob{}, home: "/"}
	t.Cleanup(func() { f.Close() })
	return f
}
func waitTreeTransfer(t *testing.T, f *Files, id string) Transfer {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		for _, v := range f.Transfers() {
			if v.ID == id && v.State != "running" {
				return v
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("transfer did not finish")
	return Transfer{}
}
func TestRecursiveTransferRoundTripAndCollision(t *testing.T) {
	f := memoryTransferFiles(t)
	source := filepath.Join(t.TempDir(), "源目录")
	os.MkdirAll(filepath.Join(source, "nested", "empty"), 0755)
	data := []byte("目录传输\n内容\x00binary")
	os.WriteFile(filepath.Join(source, "nested", "文 件.txt"), data, 0600)
	os.WriteFile(filepath.Join(source, "zero"), nil, 0600)
	up, err := f.StartTransfer("upload", source, "/tree")
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTreeTransfer(t, f, up.ID); v.State != "completed" || v.Files != 2 || v.CompletedFiles != 2 || v.Bytes != int64(len(data)) {
		t.Fatal(v)
	}
	destination := filepath.Join(t.TempDir(), "copy")
	down, err := f.StartTransfer("download", destination, "/tree")
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTreeTransfer(t, f, down.ID); v.State != "completed" {
		t.Fatal(v)
	}
	got, err := os.ReadFile(filepath.Join(destination, "nested", "文 件.txt"))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("round trip mismatch", err)
	}
	if info, err := os.Stat(filepath.Join(destination, "nested", "empty")); err != nil || !info.IsDir() {
		t.Fatal("empty directory lost")
	}
	up, err = f.StartTransfer("upload", source, "/tree")
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTreeTransfer(t, f, up.ID); v.State != "failed" {
		t.Fatal("merged existing directory", v)
	}
	file, err := f.client.Open("/tree/nested/文 件.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, _ = io.ReadAll(file)
	file.Close()
	if !bytes.Equal(got, data) {
		t.Fatal("existing contents changed")
	}
}
func TestTransferCancelRetryAndIsolation(t *testing.T) {
	f := memoryTransferFiles(t)
	data := bytes.Repeat([]byte("transfer"), 128*1024)
	file, err := f.client.OpenFile("/large", os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		t.Fatal(err)
	}
	file.Write(data)
	file.Close()
	destination := filepath.Join(t.TempDir(), "download")
	job, err := f.StartTransfer("download", destination, "/large")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	started := false
	for time.Now().Before(deadline) {
		for _, v := range f.Transfers() {
			if v.ID == job.ID && v.Bytes > 0 {
				started = true
			}
		}
		if started {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if !started {
		t.Fatal("no data received")
	}
	if err = f.Cancel(job.ID); err != nil {
		t.Fatal(err)
	}
	ended := waitTreeTransfer(t, f, job.ID)
	if ended.State != "cancelled" || !ended.CanRetry {
		t.Fatal(ended)
	}
	if _, err = os.Stat(destination); !os.IsNotExist(err) {
		t.Fatal("partial file not removed", err)
	}
	if _, err = f.Directory(context.Background(), "/"); err != nil {
		t.Fatal("cancellation closed browsing channel", err)
	}
	retry, err := f.RetryTransfer(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTreeTransfer(t, f, retry.ID); v.State != "completed" {
		t.Fatal(v)
	}
	got, err := os.ReadFile(destination)
	if err != nil || !bytes.Equal(data, got) {
		t.Fatal("retry contents differ", err)
	}
	if _, err = f.RetryTransfer(retry.ID); err == nil {
		t.Fatal("completed transfer retried")
	}
}
func TestRecursiveTransferRejectsLinksBeforeWriting(t *testing.T) {
	f := memoryTransferFiles(t)
	if err := f.client.Mkdir("/source"); err != nil {
		t.Fatal(err)
	}
	file, err := f.client.Create("/source/file")
	if err != nil {
		t.Fatal(err)
	}
	file.Close()
	if err = f.client.Symlink("/source/file", "/source/link"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "new")
	job, err := f.StartTransfer("download", dest, "/source")
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTreeTransfer(t, f, job.ID); v.State != "failed" {
		t.Fatal(v)
	}
	if _, err = os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("destination changed before plan validated", err)
	}
}

func TestRecursiveUploadCancelCleanupAndRetry(t *testing.T) {
	f := memoryTransferFiles(t)
	source := filepath.Join(t.TempDir(), "tree")
	os.MkdirAll(filepath.Join(source, "nested"), 0755)
	os.WriteFile(filepath.Join(source, "nested", "large"), bytes.Repeat([]byte("x"), 1<<20), 0600)
	job, err := f.StartTransfer("upload", source, "/cancelled-tree")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	started := false
	for time.Now().Before(deadline) {
		for _, v := range f.Transfers() {
			if v.ID == job.ID && v.Bytes > 0 {
				started = true
			}
		}
		if started {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if !started {
		t.Fatal("upload did not start")
	}
	f.Cancel(job.ID)
	if v := waitTreeTransfer(t, f, job.ID); v.State != "cancelled" || !v.CanRetry {
		t.Fatal(v)
	}
	if _, err = f.client.Lstat("/cancelled-tree"); !os.IsNotExist(err) {
		t.Fatal("partial tree remains", err)
	}
	retry, err := f.RetryTransfer(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTreeTransfer(t, f, retry.ID); v.State != "completed" {
		t.Fatal(v)
	}
}

func TestRealRecursiveTransfer(t *testing.T) {
	if os.Getenv("RAMOS_REMOTE_TEST") != "1" {
		t.Skip("opt-in test host")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p := realTestProfile(t, connection.SFTP)
	identity, err := ProbeSSH(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := OpenFiles(ctx, p, Credentials{Password: os.Getenv("RAMOS_TEST_PASSWORD"), Fingerprint: identity.Fingerprint})
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	source := filepath.Join(t.TempDir(), "folder")
	if err = os.MkdirAll(filepath.Join(source, "empty"), 0755); err != nil {
		t.Fatal(err)
	}
	data := []byte("Ramos recursive transfer smoke — 中文\n")
	if err = os.WriteFile(filepath.Join(source, "文 件.txt"), data, 0600); err != nil {
		t.Fatal(err)
	}
	remotePath := f.home + "/ramos-tree-" + time.Now().Format("20060102-150405.000000000")
	defer func() {
		f.client.Remove(remotePath + "/文 件.txt")
		f.client.RemoveDirectory(remotePath + "/empty")
		f.client.RemoveDirectory(remotePath)
	}()
	job, err := f.StartTransfer("upload", source, remotePath)
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTreeTransfer(t, f, job.ID); v.State != "completed" {
		t.Fatal(v)
	}
	destination := filepath.Join(t.TempDir(), "received")
	job, err = f.StartTransfer("download", destination, remotePath)
	if err != nil {
		t.Fatal(err)
	}
	if v := waitTreeTransfer(t, f, job.ID); v.State != "completed" {
		t.Fatal(v)
	}
	got, err := os.ReadFile(filepath.Join(destination, "文 件.txt"))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("real round-trip mismatch", err)
	}
}
