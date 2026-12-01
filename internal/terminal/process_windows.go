//go:build windows

package terminal

import (
	"github.com/cockroachdb/errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

func Shells() []Shell {
	var result []Shell
	for _, s := range []Shell{{ID: "pwsh", Name: "PowerShell 7", Path: "pwsh.exe"}, {ID: "powershell", Name: "Windows PowerShell", Path: filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")}, {ID: "cmd", Name: "CMD", Path: filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")}} {
		if p, err := exec.LookPath(s.Path); err == nil {
			s.Path = p
			result = append(result, s)
		}
	}
	return result
}

type windowsProcess struct {
	input, output         *os.File
	console, job, process windows.Handle
}

func (p *windowsProcess) Read(b []byte) (int, error) {
	n, err := p.output.Read(b)
	if err != nil {
		_ = p.output.Close()
	}
	return n, err
}
func (p *windowsProcess) Write(b []byte) (int, error) { return p.input.Write(b) }
func (p *windowsProcess) Resize(cols, rows int) error {
	return windows.ResizePseudoConsole(p.console, windows.Coord{X: int16(cols), Y: int16(rows)})
}
func (p *windowsProcess) Wait() (int, error) {
	// Only Wait owns this process handle; Close cannot invalidate/reuse it.
	defer windows.CloseHandle(p.process)
	_, err := windows.WaitForSingleObject(p.process, windows.INFINITE)
	if err != nil {
		return -1, err
	}
	var code uint32
	err = windows.GetExitCodeProcess(p.process, &code)
	return int(code), err
}
func (p *windowsProcess) Close() error {
	// All descendants join the job before the suspended shell is resumed.
	_ = windows.TerminateJobObject(p.job, 1)
	_ = windows.CloseHandle(p.job)
	_ = p.input.Close()
	// Keep the reader draining while ClosePseudoConsole flushes final output.
	windows.ClosePseudoConsole(p.console)
	// Read closes its own handle after EOF, preserving bytes still in the pipe.
	return nil
}
func startProcess(shell Shell, o Options, env []string) (process, error) {
	if windows.NewLazySystemDLL("kernel32.dll").NewProc("CreatePseudoConsole").Find() != nil {
		return nil, errors.New("Local terminals require ConPTY support from Windows 10 1809 or newer")
	}
	ptyIn, input, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer ptyIn.Close()
	output, ptyOut, err := os.Pipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	defer ptyOut.Close()
	p := &windowsProcess{input: input, output: output}
	ok := false
	defer func() {
		if !ok {
			input.Close()
			output.Close()
			if p.console != 0 {
				windows.ClosePseudoConsole(p.console)
			}
			if p.job != 0 {
				windows.CloseHandle(p.job)
			}
		}
	}()
	err = windows.CreatePseudoConsole(windows.Coord{X: int16(o.Cols), Y: int16(o.Rows)}, windows.Handle(ptyIn.Fd()), windows.Handle(ptyOut.Fd()), 0, &p.console)
	if err != nil {
		return nil, err
	}
	p.job, err = windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(p.job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return nil, err
	}
	attrs, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		return nil, err
	}
	defer attrs.Delete()
	// PSEUDOCONSOLE takes the handle value, not a pointer to a handle.
	updated, _, updateErr := windows.NewLazySystemDLL("kernel32.dll").NewProc("UpdateProcThreadAttribute").Call(uintptr(unsafe.Pointer(attrs.List())), 0, windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, uintptr(p.console), unsafe.Sizeof(p.console), 0, 0)
	if updated == 0 {
		return nil, updateErr
	}
	flags := " -NoLogo -NoProfile"
	if shell.ID == "cmd" {
		flags = " /D"
	}
	command, err := windows.UTF16PtrFromString(syscall.EscapeArg(shell.Path) + flags)
	if err != nil {
		return nil, err
	}
	app, err := windows.UTF16PtrFromString(shell.Path)
	if err != nil {
		return nil, err
	}
	directory, err := windows.UTF16PtrFromString(o.Directory)
	if err != nil {
		return nil, err
	}
	block := utf16.Encode([]rune(strings.Join(env, "\x00") + "\x00\x00"))
	si := windows.StartupInfoEx{StartupInfo: windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfoEx{})), Flags: windows.STARTF_USESTDHANDLES}, ProcThreadAttributeList: attrs.List()}
	var pi windows.ProcessInformation
	err = windows.CreateProcess(app, command, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT|windows.CREATE_SUSPENDED, &block[0], directory, &si.StartupInfo, &pi)
	runtime.KeepAlive(block)
	runtime.KeepAlive(attrs)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(pi.Thread)
	if err = windows.AssignProcessToJobObject(p.job, pi.Process); err == nil {
		_, err = windows.ResumeThread(pi.Thread)
	}
	if err != nil {
		windows.TerminateProcess(pi.Process, 1)
		windows.CloseHandle(pi.Process)
		return nil, err
	}
	p.process = pi.Process
	ok = true
	return p, nil
}
