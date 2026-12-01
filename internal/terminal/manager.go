// Package terminal owns local processes independently of frontend tab selection.
// Output is byte-oriented, bounded and pulled with acknowledgement after rendering.
package terminal

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"github.com/cockroachdb/errors"

	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"ramos/internal/diagnostic"
)

type Shell struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}
type Options struct {
	Shell     string            `json:"shell"`
	Directory string            `json:"directory"`
	Env       map[string]string `json:"env"`
	Cols      int               `json:"cols"`
	Rows      int               `json:"rows"`
}
type Info struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Directory string `json:"directory"`
}
type Output struct {
	Data     string `json:"data"`
	Exited   bool   `json:"exited"`
	ExitCode int    `json:"exitCode"`
	Error    string `json:"error"`
}
type process interface {
	io.ReadWriteCloser
	Resize(int, int) error
	Wait() (int, error)
}

// Process is the terminal byte-stream contract shared by local, SSH and Telnet.
type Process = process

// Attach transfers ownership of an already connected remote terminal.
func (m *Manager) Attach(name, address string, p Process) (Info, error) {
	return m.AttachProtocol(name, address, p, "Local")
}

func (m *Manager) AttachProtocol(name, address string, p Process, protocol string) (Info, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || len(m.sessions) >= 32 {
		_ = p.Close()
		return Info{}, errors.New("Terminal sessions are full or the app is quitting")
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		_ = p.Close()
		return Info{}, err
	}
	id := hex.EncodeToString(b[:])
	s := &session{p: p, output: make(chan []byte, 8), stop: make(chan struct{}), done: make(chan struct{})}
	m.sessions[id] = s
	go s.read()
	go func() {
		code, err := p.Wait()
		s.mu.Lock()
		s.code = code
		if err != nil {
			s.err = err.Error()
		}
		s.mu.Unlock()
		s.release()
		m.journal.Record("ended", protocol, id, err, 0)
		close(s.done)
	}()
	return Info{ID: id, Name: name, Directory: address}, nil
}

type session struct {
	p         process
	output    chan []byte
	stop      chan struct{}
	done      chan struct{}
	stopOnce  sync.Once
	closeOnce sync.Once
	control   sync.Mutex
	write     sync.Mutex
	pull      sync.Mutex
	mu        sync.Mutex
	log       *os.File
	code      int
	err       string
	closed    bool
}
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*session
	closed   bool
	journal  *diagnostic.Journal
}

func NewManager(journal ...*diagnostic.Journal) *Manager {
	m := &Manager{sessions: make(map[string]*session)}
	if len(journal) > 0 {
		m.journal = journal[0]
	}
	return m
}

func (m *Manager) Counts() (retained, active int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		retained++
		select {
		case <-s.done:
		default:
			active++
		}
	}
	return
}
func (m *Manager) HasActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		select {
		case <-s.done:
		default:
			return true
		}
	}
	return false
}
func validSize(cols, rows int) bool { return cols >= 2 && cols <= 500 && rows >= 1 && rows <= 300 }

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func prepare(o Options) (Shell, Options, []string, error) {
	if !validSize(o.Cols, o.Rows) {
		return Shell{}, o, nil, errors.New("The terminal size is out of range")
	}
	shells := Shells()
	var shell Shell
	for _, s := range shells {
		if o.Shell == s.ID || (o.Shell == "" && shell.ID == "") {
			shell = s
		}
	}
	if shell.ID == "" {
		return shell, o, nil, errors.New("The selected shell is not available")
	}
	if o.Directory == "" {
		o.Directory, _ = os.UserHomeDir()
	}
	if !filepath.IsAbs(o.Directory) {
		return shell, o, nil, errors.New("The startup directory must be an absolute path")
	}
	dir, err := os.Stat(o.Directory)
	if err != nil || !dir.IsDir() {
		return shell, o, nil, errors.New("The startup directory does not exist or is not accessible")
	}
	values := map[string]string{}
	key := func(k string) string {
		if runtime.GOOS == "windows" {
			return strings.ToUpper(k)
		}
		return k
	}
	for _, v := range os.Environ() {
		if k, val, ok := strings.Cut(v, "="); ok && k != "" {
			values[key(k)] = val
		}
	}
	values["TERM"] = "xterm-256color"
	values["COLORTERM"] = "truecolor"
	if len(o.Env) > 64 {
		return shell, o, nil, errors.New("At most 64 environment variables are allowed")
	}
	for k, v := range o.Env {
		if !envName.MatchString(k) || strings.ContainsRune(v, 0) || len(k)+len(v) > 8192 {
			return shell, o, nil, errors.New("An environment variable name or value is invalid")
		}
		values[key(k)] = v
	}
	env := make([]string, 0, len(values))
	total := 0
	for k, v := range values {
		env = append(env, k+"="+v)
		total += len(k) + len(v) + 2
	}
	if total > 60000 {
		return shell, o, nil, errors.New("The total environment variable size is too large")
	}
	sort.Strings(env)
	return shell, o, env, nil
}
func (m *Manager) Open(o Options) (Info, error) {
	shell, o, env, err := prepare(o)
	if err != nil {
		return Info{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return Info{}, errors.New("The app is quitting")
	}
	if len(m.sessions) >= 16 {
		return Info{}, errors.New("At most 16 local terminals can be open at once; close unused tabs first")
	}
	var b [16]byte
	if _, err = rand.Read(b[:]); err != nil {
		return Info{}, err
	}
	id := hex.EncodeToString(b[:])
	p, err := startProcess(shell, o, env)
	if err != nil {
		return Info{}, errors.Wrap(err, "Starting the local terminal failed")
	}
	s := &session{p: p, output: make(chan []byte, 8), stop: make(chan struct{}), done: make(chan struct{})}
	m.sessions[id] = s
	go s.read()
	go func() {
		code, waitErr := p.Wait()
		s.mu.Lock()
		s.code = code
		if waitErr != nil {
			s.err = waitErr.Error()
		}
		s.mu.Unlock()
		s.release()
		m.journal.Record("ended", "Local", id, waitErr, 0)
		close(s.done)
	}()
	return Info{ID: id, Name: shell.Name, Directory: o.Directory}, nil
}
func (s *session) read() {
	defer close(s.output)
	buffer := make([]byte, 32768)
	for {
		n, err := s.p.Read(buffer)
		if n > 0 {
			data := append([]byte(nil), buffer[:n]...)
			select {
			case s.output <- data:
			case <-s.stop: /* drain while ConPTY closes */
			}
		}
		if err != nil {
			return
		}
	}
}
func (s *session) release() {
	s.closeOnce.Do(func() { s.control.Lock(); defer s.control.Unlock(); s.closed = true; _ = s.p.Close() })
}
func (m *Manager) get(id string) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[id]
	if s == nil {
		return nil, errors.New("The terminal session does not exist or is closed")
	}
	return s, nil
}

// Pull returns at most 32 KiB, with one outstanding request per terminal.
// Waiting for xterm's write callback before the next Pull supplies backpressure.
func (m *Manager) Pull(id string) (Output, error) {
	s, err := m.get(id)
	if err != nil {
		return Output{}, err
	}
	s.pull.Lock()
	defer s.pull.Unlock()
	timer := time.NewTimer(150 * time.Millisecond)
	defer timer.Stop()
	select {
	case data, ok := <-s.output:
		if ok {
			s.mu.Lock()
			if s.log != nil {
				_, _ = s.log.Write(data)
			}
			s.mu.Unlock()
			return Output{Data: base64.StdEncoding.EncodeToString(data)}, nil
		}
		select {
		case <-s.done:
		case <-timer.C:
			return Output{}, nil
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		return Output{Exited: true, ExitCode: s.code, Error: s.err}, nil
	case <-s.stop:
		return Output{Exited: true}, nil
	case <-timer.C:
		return Output{}, nil
	}
}
func (m *Manager) Write(id, data string) error {
	if len(data) > 44000 {
		return errors.New("The input chunk is too large")
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(b) > 32768 {
		return errors.New("Invalid terminal input")
	}
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.write.Lock()
	defer s.write.Unlock()
	select {
	case <-s.done:
		return errors.New("The terminal has exited")
	case <-s.stop:
		return errors.New("The terminal is closed")
	default:
	}
	for len(b) > 0 {
		n, err := s.p.Write(b)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func (m *Manager) Resize(id string, cols, rows int) error {
	if !validSize(cols, rows) {
		return errors.New("The terminal size is out of range")
	}
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.control.Lock()
	defer s.control.Unlock()
	if s.closed {
		return nil // A final ResizeObserver callback may race normal process exit.
	}
	return s.p.Resize(cols, rows)
}
func (m *Manager) Close(id string) error {
	m.mu.Lock()
	s := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if s == nil {
		return nil
	}
	s.stopOnce.Do(func() { close(s.stop) })
	s.release()
	<-s.done
	s.mu.Lock()
	if s.log != nil {
		_ = s.log.Close()
		s.log = nil
	}
	s.mu.Unlock()
	return nil
}

// StartLog tees raw output into path until StopLog or session close.
func (m *Manager) StartLog(id, path string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.log != nil {
		return errors.New("This session is already logging")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	s.log = f
	return nil
}

func (m *Manager) StopLog(id string) error {
	s, err := m.get(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.log == nil {
		return errors.New("This session is not logging")
	}
	err = s.log.Close()
	s.log = nil
	return err
}
func (m *Manager) CloseAll() {
	m.mu.Lock()
	m.closed = true
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(id string) { defer wg.Done(); _ = m.Close(id) }(id)
	}
	wg.Wait()
}
