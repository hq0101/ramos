package terminal

import (
	"encoding/base64"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

func integration(t *testing.T) {
	t.Helper()
	if os.Getenv("RAMOS_PTY_TEST") != "1" {
		t.Skip("set RAMOS_PTY_TEST=1 to run real local shell tests")
	}
}
func send(t *testing.T, m *Manager, id, command string) {
	t.Helper()
	if err := m.Write(id, base64.StdEncoding.EncodeToString([]byte(command))); err != nil {
		t.Fatal(err)
	}
}
func collect(t *testing.T, m *Manager, id string) (string, Output) {
	t.Helper()
	var output strings.Builder
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		o, err := m.Pull(id)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := base64.StdEncoding.DecodeString(o.Data)
		output.Write(b)
		if strings.Contains(string(b), "\x1b[6n") {
			send(t, m, id, "\x1b[1;1R")
		}
		if o.Exited {
			return output.String(), o
		}
	}
	t.Fatalf("shell did not exit; output: %q", output.String())
	return "", Output{}
}
func TestRealShellRoundTrip(t *testing.T) {
	integration(t)
	for _, shell := range Shells() {
		t.Run(shell.Name, func(t *testing.T) {
			m := NewManager()
			defer m.CloseAll()
			dir := t.TempDir()
			info, err := m.Open(Options{Shell: shell.ID, Directory: dir, Cols: 80, Rows: 24, Env: map[string]string{"RAMOS_TEST": "round-trip-ok"}})
			if err != nil {
				t.Fatal(err)
			}
			if err = m.Resize(info.ID, 113, 37); err != nil {
				t.Fatal(err)
			}
			command := "printf '%s\\n' \"$RAMOS_TEST\"; printf '\\344\\270\\255\\346\\226\\207\\n'; pwd; exit 7\n"
			if runtime.GOOS == "windows" {
				if shell.ID == "cmd" {
					command = "echo %RAMOS_TEST% & cd & exit /b 7\r"
				} else {
					command = "[Console]::WriteLine($env:RAMOS_TEST); [Console]::WriteLine(([string][char]0x4e2d)+[char]0x6587); (Get-Location).Path; exit 7\r"
				}
			}
			send(t, m, info.ID, command)
			output, last := collect(t, m, info.ID)
			// ConPTY inserts CRLF at the terminal width, including inside long paths.
			unwrapped := strings.ReplaceAll(output, "\r\n", "")
			if !strings.Contains(output, "round-trip-ok") || !strings.Contains(strings.ToLower(unwrapped), strings.ToLower(dir)) {
				t.Fatalf("missing env/cwd: %q", output)
			}
			if shell.ID != "cmd" && !strings.Contains(output, "中文") {
				t.Fatalf("missing UTF-8: %q", output)
			}
			if last.ExitCode != 7 || last.Error != "" {
				t.Fatalf("exit: %+v", last)
			}
		})
	}
}
func TestRealCloseWithBackpressure(t *testing.T) {
	integration(t)
	m := NewManager()
	defer m.CloseAll()
	info, err := m.Open(Options{Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	command := "while :; do printf 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\\n'; done\n"
	if runtime.GOOS == "windows" {
		command = "while ($true) { [Console]::WriteLine(('x' * 1024)) }\r"
	}
	send(t, m, info.ID, command)
	// Intentionally leave output unread so the bounded queue fills.
	time.Sleep(500 * time.Millisecond)
	done := make(chan struct{})
	go func() { m.CloseAll(); close(done) }()
	select {
	case <-done:
	case <-time.After(8 * time.Second):
		t.Fatal("close blocked under output backpressure")
	}
	if _, err = m.Open(Options{Cols: 80, Rows: 24}); err == nil {
		t.Fatal("opened after shutdown")
	}
}
func TestRealSessionIsolation(t *testing.T) {
	integration(t)
	m := NewManager()
	defer m.CloseAll()
	a, err := m.Open(Options{Cols: 80, Rows: 24, Env: map[string]string{"RAMOS_TEST": "one"}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.Open(Options{Cols: 80, Rows: 24, Env: map[string]string{"RAMOS_TEST": "two"}})
	if err != nil {
		t.Fatal(err)
	}
	if a.ID == b.ID {
		t.Fatal("shared session ID")
	}
	if err = m.Close(a.ID); err != nil {
		t.Fatal(err)
	}
	command := "printf '%s\\n' \"$RAMOS_TEST\"; exit\n"
	if runtime.GOOS == "windows" {
		command = "[Console]::WriteLine($env:RAMOS_TEST); exit\r"
	}
	send(t, m, b.ID, command)
	output, _ := collect(t, m, b.ID)
	if !strings.Contains(output, "two") {
		t.Fatalf("second session stopped: %q", output)
	}
}
