//go:build windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// detach starts the process detached from the parent console.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000008 | 0x00000200, // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
	}
}

// syscallZero is unused on Windows but kept for API parity.
func syscallZero() os.Signal { return nil }

// killPid terminates a process by pid. Windows has no graceful signal;
// Kill() terminates immediately.
func killPid(pid int) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	_ = p.Kill()
}
