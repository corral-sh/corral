//go:build linux

package lima

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
)

// HostFootprints returns, per running instance, the resident memory of its
// QEMU process: what the host has committed to the box (QEMU has no balloon
// here either, so it only grows until the box stops). The process is found
// by the instance disk on its command line. Best effort: unreadable entries
// are skipped, never an error to the UI.
func (c *Client) HostFootprints(context.Context) map[string]int64 {
	res := map[string]int64{}
	procs, _ := filepath.Glob("/proc/[0-9]*")
	for _, p := range procs {
		raw, err := os.ReadFile(filepath.Join(p, "cmdline")) //nolint:gosec // procfs
		if err != nil || len(raw) == 0 {
			continue
		}
		args := strings0(raw)
		if !bytes.HasPrefix([]byte(filepath.Base(args[0])), []byte("qemu-system")) {
			continue
		}
		name := instanceFromQemuArgs(args, c.LimaHome)
		if name == "" {
			continue
		}
		status, err := os.ReadFile(filepath.Join(p, "status")) //nolint:gosec // procfs
		if err != nil {
			continue
		}
		if n := parseVmRSS(string(status)); n > 0 {
			res[name] = n
		}
	}
	return res
}

// strings0 splits a NUL-separated /proc cmdline.
func strings0(raw []byte) []string {
	var out []string
	for _, f := range bytes.Split(bytes.TrimRight(raw, "\x00"), []byte{0}) {
		out = append(out, string(f))
	}
	return out
}
