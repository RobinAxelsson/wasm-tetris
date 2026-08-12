//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// detach configures a command so it survives the parent exiting.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// syscallZero returns signal 0 — a no-op signal used to probe whether a pid is alive.
func syscallZero() os.Signal { return syscall.Signal(0) }

// killPid best-effort terminates a process by pid.
func killPid(pid int) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	_ = p.Signal(syscall.SIGTERM)
}
