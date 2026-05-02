//go:build !windows

package main

import "syscall"

func setDetached(proc *syscall.SysProcAttr) {
	proc.Setsid = true
}
