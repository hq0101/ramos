//go:build darwin || linux

package terminal

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"

	"github.com/creack/pty"
)

func Shells() []Shell {
	var result []Shell
	seen := map[string]bool{}
	for _, path := range []string{os.Getenv("SHELL"), "/bin/zsh", "/bin/bash", "/bin/sh"} {
		if !filepath.IsAbs(path) || seen[path] {
			continue
		}
		info, err := os.Stat(path)
		if err != nil || info.IsDir() || info.Mode()&0111 == 0 {
			continue
		}
		seen[path] = true
		result = append(result, Shell{ID: path, Name: filepath.Base(path), Path: path})
	}
	return result
}

type unixProcess struct {
	*os.File
	cmd      *exec.Cmd
	readDone chan struct{}
	readOnce sync.Once
	waited   atomic.Bool
}

func startProcess(shell Shell, o Options, env []string) (process, error) {
	cmd := exec.Command(shell.Path, "-l")
	cmd.Dir = o.Directory
	cmd.Env = env
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(o.Cols), Rows: uint16(o.Rows)})
	if err != nil {
		return nil, err
	}
	if err = syscall.SetNonblock(int(f.Fd()), true); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = f.Close()
		return nil, err
	}
	return &unixProcess{File: f, cmd: cmd, readDone: make(chan struct{})}, nil
}
func (p *unixProcess) Read(b []byte) (int, error) {
	n, err := p.File.Read(b)
	if err != nil {
		p.readOnce.Do(func() { close(p.readDone) })
	}
	return n, err
}
func (p *unixProcess) Resize(cols, rows int) error {
	return resizePTY(p.File, cols, rows)
}
func (p *unixProcess) Wait() (int, error) {
	err := p.cmd.Wait()
	p.waited.Store(true)
	// Do not truncate buffered output when the shell exits before the UI reads it.
	<-p.readDone
	if _, ok := err.(*exec.ExitError); ok {
		err = nil
	}
	if p.cmd.ProcessState == nil {
		return -1, err
	}
	return p.cmd.ProcessState.ExitCode(), err
}
func (p *unixProcess) Close() error {
	// HUP the foreground job as well as the shell's group. Explicitly detached
	// daemons are outside the terminal lifecycle, as in native terminal apps.
	if group, err := foregroundGroup(p.File); err == nil && group > 0 {
		_ = syscall.Kill(-group, syscall.SIGHUP)
		_ = syscall.Kill(-group, syscall.SIGKILL)
	}
	if !p.waited.Load() {
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGHUP)
		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)
	}
	return p.File.Close()
}
