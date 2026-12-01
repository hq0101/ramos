package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type logFakeProcess struct {
	data chan []byte
	done chan struct{}
}

func (p *logFakeProcess) Read(b []byte) (int, error) {
	d, ok := <-p.data
	if !ok {
		return 0, os.ErrClosed
	}
	return copy(b, d), nil
}
func (p *logFakeProcess) Write(b []byte) (int, error) { return len(b), nil }
func (p *logFakeProcess) Close() error {
	select {
	case <-p.done:
	default:
		close(p.done)
	}
	return nil
}
func (p *logFakeProcess) Resize(int, int) error { return nil }
func (p *logFakeProcess) Wait() (int, error)    { <-p.done; return 0, nil }

func TestLogTeesRawOutputAndStopsOnClose(t *testing.T) {
	m := NewManager()
	defer m.CloseAll()
	p := &logFakeProcess{data: make(chan []byte, 4), done: make(chan struct{})}
	info, err := m.Attach("log-test", "fixture", p)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "session.log")
	if err := m.StartLog(info.ID, path); err != nil {
		t.Fatal(err)
	}
	if err := m.StartLog(info.ID, path); err == nil {
		t.Fatal("double start accepted")
	}
	p.data <- []byte("hello log\r\n")
	out, err := m.Pull(info.ID)
	if err != nil || out.Data == "" {
		t.Fatal(out, err)
	}
	if err := m.StopLog(info.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.StopLog(info.ID); err == nil {
		t.Fatal("double stop accepted")
	}
	p.data <- []byte("after stop\r\n")
	if _, err := m.Pull(info.ID); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello log\r\n" {
		t.Fatalf("log content %q", b)
	}
	if err := m.StartLog(info.ID, path); err != nil {
		t.Fatal(err)
	}
	p.data <- []byte("second run\r\n")
	if _, err := m.Pull(info.ID); err != nil {
		t.Fatal(err)
	}
	if err := m.Close(info.ID); err != nil {
		t.Fatal(err)
	}
	b, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(b), "second run\r\n") {
		t.Fatalf("append content %q", b)
	}
}