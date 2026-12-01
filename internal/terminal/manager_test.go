package terminal

import (
	"encoding/base64"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestValidation(t *testing.T) {
	for _, o := range []Options{{Cols: 0, Rows: 24}, {Shell: "does-not-exist", Cols: 80, Rows: 24}, {Cols: 80, Rows: 24, Directory: "relative"}, {Cols: 80, Rows: 24, Env: map[string]string{"BAD=NAME": "value"}}, {Cols: 80, Rows: 24, Env: map[string]string{"GOOD": "bad\x00value"}}} {
		m := NewManager()
		if _, err := m.Open(o); err == nil {
			m.CloseAll()
			t.Fatal("invalid options accepted")
		}
	}
}

type fakeProcess struct {
	reader *io.PipeReader
	writer *io.PipeWriter
	once   sync.Once
}

func (p *fakeProcess) Read(b []byte) (int, error)  { return p.reader.Read(b) }
func (p *fakeProcess) Write(b []byte) (int, error) { return len(b), nil }
func (p *fakeProcess) Resize(int, int) error       { return nil }
func (p *fakeProcess) Wait() (int, error)          { return 0, nil }
func (p *fakeProcess) Close() error {
	p.once.Do(func() { p.reader.Close(); p.writer.Close() })
	return nil
}
func TestBoundedOutputAndClose(t *testing.T) {
	r, w := io.Pipe()
	p := &fakeProcess{reader: r, writer: w}
	s := &session{p: p, output: make(chan []byte, 8), stop: make(chan struct{}), done: make(chan struct{})}
	m := NewManager()
	m.sessions["a"] = s
	go s.read()
	close(s.done)
	finished := make(chan struct{})
	go func() { defer close(finished); _, _ = w.Write([]byte(strings.Repeat("x", 1024*1024))) }()
	select {
	case <-finished:
		t.Fatal("producer should be backpressured")
	case <-time.After(100 * time.Millisecond):
	}
	if len(s.output) > 8 {
		t.Fatal("unbounded queue")
	}
	result, err := m.Pull("a")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := base64.StdEncoding.DecodeString(result.Data)
	if len(data) != 32768 {
		t.Fatalf("chunk size %d", len(data))
	}
	if err = m.Close("a"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("producer leaked")
	}
	if _, err = m.Pull("a"); err == nil {
		t.Fatal("closed session readable")
	}
	if err = m.Close("a"); err != nil {
		t.Fatal("close is not idempotent")
	}
}
func TestBinaryOutputPreserved(t *testing.T) {
	m := NewManager()
	s := &session{output: make(chan []byte, 8), stop: make(chan struct{}), done: make(chan struct{})}
	m.sessions["a"] = s
	// Deliberately split a UTF-8 rune between frames; no lossy Go string decoding.
	s.output <- []byte{0xe4}
	s.output <- []byte{0xb8, 0xad}
	var data []byte
	for i := 0; i < 2; i++ {
		o, err := m.Pull("a")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := base64.StdEncoding.DecodeString(o.Data)
		data = append(data, b...)
	}
	if string(data) != "中" {
		t.Fatal("UTF-8 changed")
	}
}
