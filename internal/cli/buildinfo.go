package cli

import (
	"runtime/debug"
	"strings"
)

// init fills Version/Commit/Date from the Go build info when -ldflags did
// not set them: `go install github.com/loosebox/loosebox/cmd/loosebox@v0.12.0`
// records the module version, and any build from a checkout records the
// VCS revision and time. A release or install.sh build keeps its ldflags.
func init() {
	if bi, ok := debug.ReadBuildInfo(); ok {
		applyBuildInfo(bi)
	}
}

func applyBuildInfo(bi *debug.BuildInfo) {
	if Version == "dev" {
		if v := bi.Main.Version; v != "" && v != "(devel)" {
			Version = strings.TrimPrefix(v, "v")
		}
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			if Commit == "" && len(s.Value) >= 7 {
				Commit = s.Value[:7]
			}
		case "vcs.time":
			if Date == "" {
				Date = s.Value
			}
		}
	}
}
