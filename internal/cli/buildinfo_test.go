package cli

import (
	"runtime/debug"
	"testing"
)

func TestApplyBuildInfo(t *testing.T) {
	oldV, oldC, oldD := Version, Commit, Date
	t.Cleanup(func() { Version, Commit, Date = oldV, oldC, oldD })

	Version, Commit, Date = "dev", "", ""
	applyBuildInfo(&debug.BuildInfo{
		Main:     debug.Module{Version: "v0.12.0"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "a0767c6f00ba"}, {Key: "vcs.time", Value: "2026-11-30T06:02:30Z"}},
	})
	if Version != "0.12.0" || Commit != "a0767c6" || Date != "2026-11-30T06:02:30Z" {
		t.Errorf("go install build: %s %s %s", Version, Commit, Date)
	}

	Version, Commit, Date = "dev", "", ""
	applyBuildInfo(&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}})
	if Version != "dev" {
		t.Errorf("a local build without ldflags stays dev: %s", Version)
	}

	Version, Commit, Date = "0.11.0", "abc1234", "then"
	applyBuildInfo(&debug.BuildInfo{
		Main:     debug.Module{Version: "v9.9.9"},
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "ffffffffff"}, {Key: "vcs.time", Value: "now"}},
	})
	if Version != "0.11.0" || Commit != "abc1234" || Date != "then" {
		t.Errorf("ldflags must win: %s %s %s", Version, Commit, Date)
	}
}
