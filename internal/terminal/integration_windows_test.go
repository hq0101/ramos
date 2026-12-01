//go:build windows

package terminal

import (
	"encoding/base64"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRealFinalOutputDrained(t *testing.T) {
	integration(t)
	m := NewManager()
	defer m.CloseAll()
	s, err := m.Open(Options{Shell: "powershell", Cols: 120, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	send(t, m, s.ID, "1..5000 | ForEach-Object { [Console]::WriteLine(('row-' + $_)) }; exit 0\r")
	output, last := collect(t, m, s.ID)
	if !strings.Contains(output, "row-5000") || last.ExitCode != 0 {
		t.Fatalf("lost final output, code %d, length %d", last.ExitCode, len(output))
	}
}
func TestRealChildProcessCleanup(t *testing.T) {
	integration(t)
	m := NewManager()
	defer m.CloseAll()
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "child.pid")
	s, err := m.Open(Options{Shell: "powershell", Directory: dir, Cols: 120, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	send(t, m, s.ID, "$child=Start-Process powershell.exe -WindowStyle Hidden -ArgumentList '-NoProfile -Command Start-Sleep 60' -PassThru; [IO.File]::WriteAllText('child.pid',[string]$child.Id)\r")
	var pid int
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidFile); err == nil {
			pid, _ = strconv.Atoi(string(b))
			if pid > 0 {
				break
			}
		}
		o, _ := m.Pull(s.ID)
		data, _ := base64.StdEncoding.DecodeString(o.Data)
		if strings.Contains(string(data), "\x1b[6n") {
			send(t, m, s.ID, "\x1b[1;1R")
		}
	}
	if pid == 0 {
		t.Fatal("child did not start")
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err = m.Close(s.ID); err != nil {
		t.Fatal(err)
	}
	status, err := windows.WaitForSingleObject(h, 3000)
	if err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatalf("child survived closing terminal: %d %v", status, err)
	}
}
