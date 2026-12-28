package lima

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseFootprint(t *testing.T) {
	out := "======\ncom.apple.Virtualization.VirtualMachine [42202]: 64-bit    Footprint: 1552 MB (16384 bytes per page)\n    phys_footprint: 1552 MB\n    phys_footprint_peak: 6039 MB\n"
	if got := parseFootprint(out); got != 1552<<20 {
		t.Errorf("got %d", got)
	}
	if got := parseFootprint("    phys_footprint: 2528 KB\n"); got != 2528<<10 {
		t.Errorf("KB: %d", got)
	}
	if parseFootprint("nothing here") != 0 {
		t.Error("absent → 0")
	}
}

func TestInstanceFromOpenFiles(t *testing.T) {
	home := "/Users/x/.loosebox/lima"
	out := "p42202\nn/dev/null\nn" + home + "/loosebox-ee07a8/vz-efi\nn" + home + "/loosebox-ee07a8/serialv.log\nn" + home + "/loosebox-ee07a8/disk\n"
	if got := instanceFromOpenFiles(out, home); got != "loosebox-ee07a8" {
		t.Errorf("got %q", got)
	}
	if got := instanceFromOpenFiles("n/Users/x/.lima/default/disk\n", home); got != "" {
		t.Errorf("foreign LIMA_HOME must not match: %q", got)
	}
}

func TestInstanceFromQemuArgs(t *testing.T) {
	home := "/home/u/.loosebox/lima"
	args := []string{"/usr/bin/qemu-system-x86_64", "-m", "4096", "-drive", "file=/home/u/.loosebox/lima/my-app-3f9c2a/disk,if=virtio,discard=on", "-cdrom", "/home/u/.loosebox/lima/my-app-3f9c2a/cidata.iso"}
	if got := instanceFromQemuArgs(args, home+"/"); got != "my-app-3f9c2a" {
		t.Errorf("got %q", got)
	}
	if got := instanceFromQemuArgs([]string{"qemu-system-x86_64", "-drive", "file=/other/lima/x/disk"}, home); got != "" {
		t.Errorf("a VM outside LIMA_HOME is not ours: %q", got)
	}
	if got := instanceFromQemuArgs([]string{"qemu-system-x86_64", "-cdrom", home + "/x/cidata.iso"}, home); got != "" {
		t.Errorf("only the disk identifies the instance: %q", got)
	}
}

func TestParseVmRSS(t *testing.T) {
	status := "Name:\tqemu-system-x86\nVmPeak:\t 9000000 kB\nVmRSS:\t 2097152 kB\nThreads:\t9\n"
	if got := parseVmRSS(status); got != 2<<30 {
		t.Errorf("got %d", got)
	}
	if parseVmRSS("Name:\tx\n") != 0 {
		t.Error("absent VmRSS is 0")
	}
}

func TestInstanceFromOpenFilesSymlinkedHome(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	resolved, _ := filepath.EvalSymlinks(real)
	out := "n" + resolved + "/box-1/disk\n"
	if got := instanceFromOpenFiles(out, link); got != "box-1" {
		t.Errorf("lsof reports the resolved path; a symlinked LIMA_HOME must still match: %q", got)
	}
}
