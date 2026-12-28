package cli

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestLinuxChecks(t *testing.T) {
	found := func(string) (string, error) { return "/usr/bin/x", nil }
	missing := func(name string) func(string) (string, error) {
		return func(bin string) (string, error) {
			if bin == name {
				return "", errors.New("not found")
			}
			return "/usr/bin/" + bin, nil
		}
	}
	get := func(cs []check, name string) check {
		for _, c := range cs {
			if c.name == name {
				return c
			}
		}
		t.Fatalf("no %q check in %+v", name, cs)
		return check{}
	}

	ok := linuxChecks(func() error { return nil }, found, "amd64")
	for _, c := range ok {
		if !c.ok {
			t.Errorf("all present: %s failed: %s", c.name, c.detail)
		}
	}

	for _, c := range []struct {
		err  error
		want string
	}{
		{fs.ErrNotExist, "enable virtualization"},
		{fs.ErrPermission, "usermod -aG kvm"},
	} {
		k := get(linuxChecks(func() error { return c.err }, found, "amd64"), "KVM (/dev/kvm)")
		if k.ok || !strings.Contains(k.fix, c.want) {
			t.Errorf("kvm %v: %+v", c.err, k)
		}
		if !blocksLaunch(k.name) {
			t.Error("a missing KVM must block a launch")
		}
	}

	q := get(linuxChecks(func() error { return nil }, missing("qemu-system-aarch64"), "arm64"), "QEMU")
	if q.ok || !strings.Contains(q.detail, "qemu-system-aarch64") || !strings.Contains(q.fix, "qemu-system-arm") {
		t.Errorf("arm64 without qemu: %+v", q)
	}
	q = get(linuxChecks(func() error { return nil }, missing("qemu-img"), "amd64"), "QEMU")
	if q.ok || q.detail != "qemu-img not found" || !blocksLaunch(q.name) {
		t.Errorf("amd64 without qemu-img: %+v", q)
	}
}

func TestBlocksLaunch(t *testing.T) {
	for name, want := range map[string]bool{
		"macOS ≥ 13.5": true, "Supported OS": true, "Lima installed": true, "Loosebox home": true,
		"Linux (experimental)": false, "Tested Lima release": false, "Box budget": false, "ssh client": false,
	} {
		if blocksLaunch(name) != want {
			t.Errorf("blocksLaunch(%q) = %v", name, !want)
		}
	}
}
