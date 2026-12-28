//go:build windows

package cluster

import (
	"syscall"
	"time"
)

// cpuLoad is the cores this process kept busy since the last call, from the
// process's kernel and user times (GetProcessTimes), so that a Windows
// host's load is real and PickHost can use it.
func (n *Node) cpuLoad(now time.Time) float64 {
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0
	}
	var creation, exit, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(self, &creation, &exit, &kernel, &user); err != nil {
		return 0
	}
	cpu := ticks(kernel) + ticks(user)
	var load float64
	if !n.cpuAt.IsZero() && now.After(n.cpuAt) {
		load = float64(cpu-n.cpuPrev) / float64(now.Sub(n.cpuAt))
	}
	n.cpuPrev, n.cpuAt = cpu, now
	return load
}

// ticks is a Filetime that holds a length of time, in steps of 100 ns.
// Filetime.Nanoseconds is for dates: it counts from 1970.
func ticks(t syscall.Filetime) time.Duration {
	return time.Duration(int64(t.HighDateTime)<<32|int64(t.LowDateTime)) * 100
}
