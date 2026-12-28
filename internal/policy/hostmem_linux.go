//go:build linux

package policy

import "golang.org/x/sys/unix"

// hostMemoryBytes returns physical RAM, or 0 if unknown.
func hostMemoryBytes() uint64 {
	var si unix.Sysinfo_t
	if err := unix.Sysinfo(&si); err != nil {
		return 0
	}
	return si.Totalram * uint64(si.Unit) // Totalram is uint64 on the 64-bit hosts Loosebox ships for
}
