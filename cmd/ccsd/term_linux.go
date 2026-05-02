//go:build linux

package main

import (
	"os"
	"syscall"
	"unsafe"
)

const tiocgeta = 0x5401 // TCGETS on Linux

func isTerminal() bool {
	fd := int(os.Stdin.Fd())
	var termios syscall.Termios
	_, _, err := syscall.Syscall6(syscall.SYS_IOCTL, uintptr(fd), tiocgeta, uintptr(unsafe.Pointer(&termios)), 0, 0, 0)
	return err == 0
}
