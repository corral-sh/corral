package lima

import (
	"bufio"
	"path/filepath"
	"strconv"
	"strings"
)

// The guest's own /proc/meminfo understates what a box costs the host: the vz
// guest has no balloon device, so pages the guest freed stay resident in the
// Virtualization.framework process until the box stops (a tester measured
// 485 MiB "used" in the guest against a 6 GB host footprint). The right
// host metric is phys_footprint — `ps rss` double-counts shared and
// reclaimable pages for a VM and reads ~2× too high.

// parseFootprint extracts phys_footprint in bytes from `footprint -p <pid>`
// output; 0 when absent.
func parseFootprint(out string) int64 {
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) >= 3 && f[0] == "phys_footprint:" {
			n, err := strconv.ParseFloat(f[1], 64)
			if err != nil {
				return 0
			}
			switch strings.ToUpper(f[2]) {
			case "B", "BYTES":
				return int64(n)
			case "KB":
				return int64(n * 1024)
			case "MB":
				return int64(n * 1024 * 1024)
			case "GB":
				return int64(n * 1024 * 1024 * 1024)
			}
		}
	}
	return 0
}

// instanceFromOpenFiles maps a VM process to its Lima instance: the
// Virtualization.framework XPC service is not a child of the host agent, so
// the only link is the instance's disk image it holds open. out is
// `lsof -p <pid> -Fn` output (one "n<path>" line per file).
func instanceFromOpenFiles(out, limaHome string) string {
	// lsof prints resolved paths: a LIMA_HOME behind a symlink (/tmp is
	// /private/tmp on macOS) must also match in its resolved form.
	prefixes := []string{filepath.Clean(limaHome) + string(filepath.Separator)}
	if r, err := filepath.EvalSymlinks(limaHome); err == nil && filepath.Clean(r) != filepath.Clean(limaHome) {
		prefixes = append(prefixes, filepath.Clean(r)+string(filepath.Separator))
	}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		l := sc.Text()
		prefix := ""
		for _, p := range prefixes {
			if strings.HasPrefix(l, "n"+p) {
				prefix = p
				break
			}
		}
		if prefix == "" {
			continue
		}
		rel := strings.TrimPrefix(l[1:], prefix)
		name, file, ok := strings.Cut(rel, string(filepath.Separator))
		if ok && (file == "disk" || file == "diffdisk" || file == "basedisk") {
			return name
		}
	}
	return ""
}

// instanceFromQemuArgs maps a QEMU process to its Lima instance by the disk
// it boots (`-drive file=<LIMA_HOME>/<name>/disk,…`); "" when none matches.
func instanceFromQemuArgs(args []string, limaHome string) string {
	prefix := filepath.Clean(limaHome) + string(filepath.Separator)
	for _, a := range args {
		i := strings.Index(a, prefix)
		if i < 0 {
			continue
		}
		rel := a[i+len(prefix):]
		if j := strings.IndexByte(rel, ','); j >= 0 {
			rel = rel[:j]
		}
		name, file, ok := strings.Cut(rel, string(filepath.Separator))
		if ok && (file == "disk" || file == "diffdisk") {
			return name
		}
	}
	return ""
}

// parseVmRSS extracts VmRSS in bytes from /proc/<pid>/status; 0 when absent.
func parseVmRSS(status string) int64 {
	sc := bufio.NewScanner(strings.NewReader(status))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) >= 3 && f[0] == "VmRSS:" && strings.EqualFold(f[2], "kB") {
			n, err := strconv.ParseInt(f[1], 10, 64)
			if err != nil {
				return 0
			}
			return n * 1024
		}
	}
	return 0
}
