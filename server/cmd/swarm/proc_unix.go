//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// probe reports whether pid exists (signal 0).
func probe(pid int) error { return syscall.Kill(pid, 0) }

// terminate asks pid to stop (SIGTERM: the swarm logs its bots out first).
func terminate(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }

// kill ends pid at once (SIGKILL): for a fleet that did not stop when asked.
func kill(pid int) error { return syscall.Kill(pid, syscall.SIGKILL) }

// ownGroup starts cmd in a process group of its own, so that a Ctrl-C at
// the terminal reaches the swarm alone and the swarm stops its fleets.
func ownGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// raiseFiles lifts this process's open-file limit to its hard limit and
// returns the new limit. The fleets the swarm starts inherit it: a fleet
// holds one socket per bot, and the usual soft limit is 1024.
func raiseFiles() uint64 {
	var lim syscall.Rlimit
	if syscall.Getrlimit(syscall.RLIMIT_NOFILE, &lim) != nil {
		return 0
	}
	if lim.Cur < lim.Max {
		lim.Cur = lim.Max
		if syscall.Setrlimit(syscall.RLIMIT_NOFILE, &lim) != nil {
			syscall.Getrlimit(syscall.RLIMIT_NOFILE, &lim)
		}
	}
	return uint64(lim.Cur)
}
