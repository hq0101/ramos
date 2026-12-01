//go:build darwin || linux

package terminal

import (
	"golang.org/x/sys/unix"
	"os"
)

func foregroundGroup(f *os.File) (group int, err error) {
	conn, err := f.SyscallConn()
	if err != nil {
		return 0, err
	}
	var callErr error
	err = conn.Control(func(fd uintptr) { group, callErr = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) })
	if err == nil {
		err = callErr
	}
	return
}
func resizePTY(f *os.File, cols, rows int) error {
	conn, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var callErr error
	err = conn.Control(func(fd uintptr) {
		callErr = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &unix.Winsize{Col: uint16(cols), Row: uint16(rows)})
	})
	if err != nil {
		return err
	}
	return callErr
}
