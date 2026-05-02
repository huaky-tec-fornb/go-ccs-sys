//go:build darwin

package main

import (
	"os"
	"syscall"
	"unsafe"
)

func isTerminal() bool {
	fd := int(os.Stdin.Fd())
	var termios syscall.Termios
	_, _, err := syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), syscall.TIOCGETA, uintptr(unsafe.Pointer(&termios)), 0, 0, 0)
	return err == 0
}
