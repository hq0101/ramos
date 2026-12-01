package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ramos/internal/connection"
	zmodem "github.com/hq0101/zmodem-go"
	"github.com/pkg/sftp"
)

type zmodemTestProcess struct{ *SSHProcess }

func (p zmodemTestProcess) Write(b []byte) (int, error) {
	time.Sleep(2 * time.Millisecond)
	return p.SSHProcess.Write(b)
}

func TestRealZmodemAvailability(t *testing.T) {
	if os.Getenv("RAMOS_ZMODEM_TEST") != "1" {
		t.Skip("explicit SSH test opt-in required")
	}
	p := realTestProfile(t, connection.SSH)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := Credentials{Password: os.Getenv("RAMOS_TEST_PASSWORD"), Fingerprint: realTestValue(t, "RAMOS_SSH_FINGERPRINT")}
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	s, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	out, err := s.CombinedOutput("command -v rz && command -v sz")
	if err != nil {
		t.Fatalf("lrzsz availability: %v (%s)", err, out)
	}
	t.Logf("available: %s", out)
}

// This test creates only an isolated, randomly named directory and deletes its
// own files afterwards. It does not install software or modify the server.
func TestRealZmodemRoundTrip(t *testing.T) {
	if os.Getenv("RAMOS_ZMODEM_TEST") != "1" {
		t.Skip("explicit SSH test opt-in required")
	}
	profile := realTestProfile(t, connection.SSH)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	credentials := Credentials{Password: os.Getenv("RAMOS_TEST_PASSWORD"), Fingerprint: realTestValue(t, "RAMOS_SSH_FINGERPRINT")}
	client, e := connectSSH(ctx, profile, credentials, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	fs, e := sftp.NewClient(client)
	if e != nil {
		t.Fatal(e)
	}
	defer fs.Close()
	var nonce [12]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		t.Fatal(e)
	}
	dir := path.Join("/tmp", "ramos-zmodem-"+hex.EncodeToString(nonce[:]))
	if e = fs.Mkdir(dir); e != nil {
		t.Fatal(e)
	}
	names := []string{"binary.bin", "报告 2026.txt", "empty.dat"}
	defer func() {
		for _, name := range names {
			if e := fs.Remove(path.Join(dir, name)); e != nil && !os.IsNotExist(e) {
				t.Error("cleanup file", e)
			}
		}
		if e := fs.RemoveDirectory(dir); e != nil {
			t.Error("cleanup directory", e)
		}
	}()
	base := make([]byte, 256)
	for i := range base {
		base[i] = byte(i)
	}
	contents := [][]byte{bytes.Repeat(base, 8192), []byte("中文文件内容\r\nZMODEM\x00\x18\xff"), {}}
	local := t.TempDir()
	paths := []string{}
	for i, name := range names {
		file := filepath.Join(local, name)
		if e = os.WriteFile(file, contents[i], 0600); e != nil {
			t.Fatal(e)
		}
		paths = append(paths, file)
	}
	upstream, e := OpenSSH(ctx, profile, credentials, 100, 30)
	if e != nil {
		t.Fatal(e)
	}
	p := wrapZmodem(zmodemTestProcess{upstream})
	defer p.Close()
	go func() { _, _ = p.Wait() }()
	var output bytes.Buffer
	var mu sync.Mutex
	go func() {
		b := make([]byte, 32768)
		for {
			n, e := p.Read(b)
			if n > 0 {
				mu.Lock()
				if output.Len() < 1<<20 {
					output.Write(b[:n])
				}
				mu.Unlock()
			}
			if e != nil {
				return
			}
		}
	}()
	write := func(cmd string) {
		t.Helper()
		if _, e := p.Write([]byte(cmd)); e != nil {
			t.Fatal(e)
		}
	}
	wait := func(previous, phase string) zmodem.Status {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			s := p.Status()
			if s.ID != previous && s.Phase == phase {
				return s
			}
			if s.ID != previous && s.Phase == "failed" {
				t.Fatalf("ZMODEM: %+v", s)
			}
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		text := output.String()
		mu.Unlock()
		t.Fatalf("timed out: %+v, terminal %q", p.Status(), text)
		return zmodem.Status{}
	}
	write("cd '" + dir + "' && rz\r")
	request := wait("", "waiting")
	if request.Direction != "upload" {
		t.Fatal(request)
	}
	if e = p.Accept(request.ID, paths, ""); e != nil {
		t.Fatal(e)
	}
	result := wait("", "completed")
	if result.Completed != len(names) {
		t.Fatal(result)
	}
	for i, name := range names {
		f, e := fs.Open(path.Join(dir, name))
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(f)
		f.Close()
		if e != nil || !bytes.Equal(data, contents[i]) {
			t.Fatalf("upload mismatch %s: %v", name, e)
		}
	}
	t.Log("rz: binary, Chinese/spaced filename and zero-byte upload verified")
	download := t.TempDir()
	write("sz -- 'binary.bin' '报告 2026.txt' 'empty.dat'\r")
	request = wait(request.ID, "waiting")
	if request.Direction != "download" {
		t.Fatal(request)
	}
	if e = p.Accept(request.ID, nil, download); e != nil {
		t.Fatal(e)
	}
	result = wait("", "completed")
	if result.Completed != len(names) {
		t.Fatal(result)
	}
	for i, name := range names {
		data, e := os.ReadFile(filepath.Join(download, name))
		if e != nil || !bytes.Equal(data, contents[i]) {
			t.Fatalf("download mismatch %s: %v", name, e)
		}
	}
	t.Log("sz: all downloaded bytes match; batch complete")
	// Repeating rz requests protection of existing remote files.
	write("rz\r")
	request = wait(request.ID, "waiting")
	if e = p.Accept(request.ID, paths, ""); e != nil {
		t.Fatal(e)
	}
	result = wait("", "completed")
	if result.Skipped != len(names) || result.Completed != 0 {
		t.Fatalf("remote skip: %+v", result)
	}
	t.Log("rz: existing remote files skipped")
	// A local collision aborts the batch and leaves the original file intact.
	write("sz -- 'binary.bin'\r")
	request = wait(request.ID, "waiting")
	if e = p.Accept(request.ID, nil, download); e != nil {
		t.Fatal(e)
	}
	result = wait("", "failed")
	if !strings.Contains(result.Error, "not overwritten") {
		t.Fatal(result)
	}
	if data, e := os.ReadFile(filepath.Join(download, "binary.bin")); e != nil || !bytes.Equal(data, contents[0]) {
		t.Fatal("local collision changed original", e)
	}
	t.Log("sz: local collision protected")
	// Delay each SSH write slightly so cancellation occurs inside a transfer,
	// even on a fast LAN. No delay is enabled in the application.
	write("sz -- 'binary.bin'\r")
	request = wait(request.ID, "waiting")
	cancelDir := t.TempDir()
	if e = p.Accept(request.ID, nil, cancelDir); e != nil {
		t.Fatal(e)
	}
	deadlineCancel := time.Now().Add(10 * time.Second)
	for p.Status().Bytes == 0 && time.Now().Before(deadlineCancel) {
		time.Sleep(time.Millisecond)
	}
	if state := p.Status(); state.Phase != "transferring" || state.Bytes == 0 {
		t.Fatalf("cannot cancel during transfer: %+v", state)
	}
	if e = p.Cancel(request.ID); e != nil {
		t.Fatal(e)
	}
	result = wait("", "cancelled")
	if _, e = os.Stat(filepath.Join(cancelDir, "binary.bin")); !os.IsNotExist(e) {
		t.Fatal("partial download not removed", e)
	}
	t.Log("sz: mid-transfer cancellation cleaned partial file")
	// Cancel an upload after data has reached rz. Remote partial-file policy is
	// rz's responsibility; cleanup below removes our unique test file.
	uploadCancelName := "cancel-upload.bin"
	names = append(names, uploadCancelName)
	uploadCancelPath := filepath.Join(local, uploadCancelName)
	if e = os.WriteFile(uploadCancelPath, contents[0], 0600); e != nil {
		t.Fatal(e)
	}
	write("rz\r")
	request = wait(request.ID, "waiting")
	if e = p.Accept(request.ID, []string{uploadCancelPath}, ""); e != nil {
		t.Fatal(e)
	}
	deadlineCancel = time.Now().Add(10 * time.Second)
	for p.Status().Bytes == 0 && time.Now().Before(deadlineCancel) {
		time.Sleep(time.Millisecond)
	}
	if state := p.Status(); state.Phase != "transferring" || state.Bytes == 0 {
		t.Fatalf("cannot cancel upload: %+v", state)
	}
	if e = p.Cancel(request.ID); e != nil {
		t.Fatal(e)
	}
	wait("", "cancelled")
	t.Log("rz: mid-transfer cancellation returned control")
	// Cancelling the native selection path must also return control to the shell.
	write("rz\r")
	request = wait(request.ID, "waiting")
	if e = p.Cancel(request.ID); e != nil {
		t.Fatal(e)
	}
	wait("", "cancelled")
	write("printf 'zmodem-shell-%s\\n' recovered\r")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		ok := strings.Contains(output.String(), "zmodem-shell-recovered")
		mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("shell did not recover after transfers")
}
