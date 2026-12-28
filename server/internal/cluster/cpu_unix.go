//go:build unix

package cluster

import (
	"syscall"
	"time"
)

// cpuLoad is the cores this process kept busy since the last call.
func (n *Node) cpuLoad(now time.Time) float64 {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	cpu := time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
	var load float64
	if !n.cpuAt.IsZero() && now.After(n.cpuAt) {
		load = float64(cpu-n.cpuPrev) / float64(now.Sub(n.cpuAt))
	}
	n.cpuPrev, n.cpuAt = cpu, now
	return load
}
