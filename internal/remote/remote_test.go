package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"ramos/internal/connection"
	"ramos/internal/terminal"
)

func TestTrustRoundTripAndChangedIdentity(t *testing.T) {
	file := filepath.Join(t.TempDir(), "identities.json")
	trust, err := NewTrust(file)
	if err != nil {
		t.Fatal(err)
	}
	i := Identity{Address: "host:22", Fingerprint: "SHA256:test-first"}
	if err = trust.Remember("ssh", i); err != nil {
		t.Fatal(err)
	}
	trust, err = NewTrust(file)
	if err != nil {
		t.Fatal(err)
	}
	if !trust.Annotate("ssh", i).Known {
		t.Fatal("identity lost")
	}
	i.Fingerprint = "SHA256:changed"
	if !trust.Annotate("ssh", i).Changed {
		t.Fatal("change not detected")
	}
	if err = trust.Remember("ssh", i); err == nil {
		t.Fatal("changed identity overwritten")
	}
	if err = os.WriteFile(file, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = NewTrust(file); err == nil {
		t.Fatal("corrupt trust silently ignored")
	}
}
func TestHostKeyMismatchBeforeAuthentication(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := ssh.NewSignerFromKey(private)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	auth := make(chan bool, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		config := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) { auth <- true; return nil, nil }}
		config.AddHostKey(signer)
		server, _, _, _ := ssh.NewServerConn(conn, config)
		if server != nil {
			server.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	var p int
	for _, c := range port {
		p = p*10 + int(c-'0')
	}
	profile := connection.Input{Name: "fixture", Protocol: connection.SSH, Host: "127.0.0.1", Port: p, Username: "test"}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err = OpenSSH(ctx, profile, Credentials{Password: "fixture-only", Fingerprint: "SHA256:wrong"}, 80, 24)
	if err == nil {
		t.Fatal("mismatched key accepted")
	}
	<-done
	select {
	case <-auth:
		t.Fatal("credentials sent before identity verified")
	default:
	}
}
func TestPendingHandshakeCancellation(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			accepted <- conn
		}
	}()
	address := listener.Addr().(*net.TCPAddr)
	p := connection.Input{Name: "fixture", Protocol: connection.SSH, Host: "127.0.0.1", Port: address.Port, Username: "test"}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := ProbeSSH(ctx, p); done <- err }()
	conn := <-accepted
	defer conn.Close()
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancel accepted")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not interrupt handshake")
	}
}
func TestRealSSHAndSFTP(t *testing.T) {
	if os.Getenv("RAMOS_REMOTE_TEST") != "1" {
		t.Skip("opt-in remote test")
	}
	password := os.Getenv("RAMOS_TEST_PASSWORD")
	if password == "" {
		t.Fatal("test password not supplied")
	}
	p := realTestProfile(t, connection.SSH)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	identity, err := ProbeSSH(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("SSH identity: %s %s", identity.Algorithm, identity.Fingerprint)
	c := Credentials{Password: password, Fingerprint: identity.Fingerprint}
	process, err := OpenSSH(ctx, p, c, 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	manager := terminal.NewManager()
	defer manager.CloseAll()
	info, err := manager.Attach("smoke", Address(p), process)
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.Resize(info.ID, 113, 37); err != nil {
		t.Fatal(err)
	}
	command := "printf 'ssh-%s\\n' ok; printf '\\344\\270\\255\\346\\226\\207\\n'; stty size; exit 7\n"
	if err = manager.Write(info.ID, base64.StdEncoding.EncodeToString([]byte(command))); err != nil {
		t.Fatal(err)
	}
	var output strings.Builder
	deadline := time.Now().Add(10 * time.Second)
	exited := false
	for time.Now().Before(deadline) {
		o, err := manager.Pull(info.ID)
		if err != nil {
			t.Fatal(err)
		}
		bytes, _ := base64.StdEncoding.DecodeString(o.Data)
		output.Write(bytes)
		if o.Exited {
			if o.ExitCode != 7 {
				t.Fatalf("exit code %d", o.ExitCode)
			}
			exited = true
			break
		}
	}
	if !exited || !strings.Contains(output.String(), "ssh-ok") || !strings.Contains(output.String(), "中文") || !strings.Contains(output.String(), "37 113") {
		t.Fatalf("terminal round trip failed, exited=%v", exited)
	}
	p.Protocol = connection.SFTP
	files, err := OpenFiles(ctx, p, c)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	if _, err = files.Directory(ctx, ""); err != nil {
		t.Fatal(err)
	}
	var random [12]byte
	rand.Read(random[:])
	name := ".ramos-test-" + base64.RawURLEncoding.EncodeToString(random[:])
	remoteDir := files.home + "/" + name
	if err = files.client.Mkdir(remoteDir); err != nil {
		t.Fatal(err)
	}
	t.Log("created isolated test directory:", remoteDir)
	defer func() {
		if err := files.client.RemoveDirectory(remoteDir); err != nil {
			t.Errorf("test directory cleanup: %v", err)
		}
	}()
	remoteFile := remoteDir + "/roundtrip.txt"
	defer func() {
		if err := files.client.Remove(remoteFile); err != nil {
			t.Errorf("test file cleanup: %v", err)
		}
	}()
	dir := t.TempDir()
	source := filepath.Join(dir, "upload.txt")
	payload := []byte(strings.Repeat("Ramos 中文 file transfer\n", 8000))
	if err = os.WriteFile(source, payload, 0600); err != nil {
		t.Fatal(err)
	}
	job, err := files.StartTransfer("upload", source, remoteFile)
	if err != nil {
		t.Fatal(err)
	}
	waitTransfer(t, files, job.ID, "completed")
	job, err = files.StartTransfer("upload", source, remoteFile)
	if err != nil {
		t.Fatal(err)
	}
	waitTransfer(t, files, job.ID, "failed") // no overwrite
	target := filepath.Join(dir, "download.txt")
	job, err = files.StartTransfer("download", target, remoteFile)
	if err != nil {
		t.Fatal(err)
	}
	waitTransfer(t, files, job.ID, "completed")
	got, err := os.ReadFile(target)
	if err != nil || string(got) != string(payload) {
		t.Fatal("download differs from original")
	}
	// A cancelled upload removes only its own new file and leaves browsing alive.
	large := filepath.Join(dir, "cancel.bin")
	largeFile, err := os.Create(large)
	if err != nil {
		t.Fatal(err)
	}
	err = largeFile.Truncate(64 << 20)
	largeFile.Close()
	if err != nil {
		t.Fatal(err)
	}
	cancelPath := remoteDir + "/cancel.bin"
	job, err = files.StartTransfer("upload", large, cancelPath)
	if err != nil {
		t.Fatal(err)
	}
	started := false
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		for _, current := range files.Transfers() {
			if current.ID == job.ID && current.Bytes > 0 {
				started = true
				break
			}
		}
		if started {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !started {
		t.Fatal("upload did not start")
	}
	if err = files.Cancel(job.ID); err != nil {
		t.Fatal(err)
	}
	waitTransfer(t, files, job.ID, "cancelled")
	if _, err = files.client.Stat(cancelPath); !os.IsNotExist(err) {
		t.Fatalf("cancelled file was not removed: %v", err)
	}
	if _, err = files.Directory(ctx, remoteDir); err != nil {
		t.Fatal("cancellation closed directory browser:", err)
	}
	t.Log("SSH PTY/UTF-8/resize/exit and SFTP upload/download/no-overwrite passed; isolated test files removed on return")
}
func waitTransfer(t *testing.T, f *Files, id, state string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		for _, job := range f.Transfers() {
			if job.ID == id && job.State != "running" {
				if job.State != state {
					t.Fatalf("transfer state %s: %s", job.State, job.Error)
				}
				return
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("transfer timed out")
}
