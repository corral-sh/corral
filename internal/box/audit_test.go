package box

import (
	"os"
	"testing"
)

func TestInvokedSubcommandNeverRecordsUserArgs(t *testing.T) {
	orig := os.Args
	t.Cleanup(func() { os.Args = orig })
	cases := map[string][]string{
		"run":             {"loosebox", "-C", "/p", "run", "--", "bash", "-c", "secret-looking text"},
		"snapshot create": {"loosebox", "snapshot", "create", "tag1"},
		"delete":          {"loosebox", "--box", "x", "delete", "--yes"},
		"dashboard":       {"loosebox"},
		"claude":          {"loosebox", "claude", "-p", "do things"},
	}
	for want, args := range cases {
		os.Args = args
		if got := invokedSubcommand(); got != want {
			t.Errorf("%v → %q, want %q", args, got, want)
		}
	}
	if p := parentProcess(); p == "" {
		t.Error("parentProcess must at least return the ppid")
	}
}
