//go:build windows

package cluster

import (
	"time"

	"golang.org/x/sys/windows"
)

// cpuLoad is the cores this process kept busy since the last call, from the
// process's kernel and user times (GetProcessTimes). The same calculation as
// the Unix side, so a Windows host's load is real and PickHost can use it.
func (n *Node) cpuLoad(now time.Time) float64 {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &creation, &exit, &kernel, &user); err != nil {
		return 0
	}
	cpu := time.Duration(kernel.Nanoseconds() + user.Nanoseconds())
	var load float64
	if !n.cpuAt.IsZero() && now.After(n.cpuAt) {
		load = float64(cpu-n.cpuPrev) / float64(now.Sub(n.cpuAt))
	}
	n.cpuPrev, n.cpuAt = cpu, now
	return load
}
