package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/loosebox/loosebox/internal/agent"
	"github.com/loosebox/loosebox/internal/config"
	"github.com/loosebox/loosebox/internal/migrate"
	"github.com/loosebox/loosebox/internal/ui"
)

// calledCorral reports whether this binary still has the old name, which is
// how `corral upgrade` from 0.12 installs it, and where it is.
func calledCorral(arg0 string) (string, bool) {
	if filepath.Base(arg0) != "corral" {
		return "", false
	}
	if p, err := exec.LookPath(arg0); err == nil {
		return p, true
	}
	return arg0, true
}

// migrateFromCorral runs before every command that uses Loosebox's home. All
// of its output goes to stderr: stdout may be JSON.
func migrateFromCorral(cmd *cobra.Command, _ []string) error {
	top := cmd
	for top.HasParent() && top.Parent().HasParent() {
		top = top.Parent()
	}
	switch top.Name() {
	case "version", "docs", "help", "completion", "upgrade", "uninstall", "broker", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd:
		return nil
	}
	if exe, renamed := calledCorral(os.Args[0]); renamed {
		ui.Warning(os.Stderr, "Corral is now Loosebox. This is the new version under the old name; rename it with: mv %s %s", exe, filepath.Join(filepath.Dir(exe), "loosebox"))
	}
	for _, old := range migrate.Env() {
		ui.Warning(os.Stderr, "%s still works but is deprecated: use %s", old, strings.Replace(old, "CORRAL_", "LOOSEBOX_", 1))
	}
	r, err := migrate.Home(agent.Names())
	if err != nil {
		ui.Warning(os.Stderr, "Corral is now Loosebox, but its settings could not be copied: %v", err)
		return &exitError{code: 1, msg: "fix that and run the command again, or start fresh with: mkdir -m 700 ~/.loosebox"}
	}
	if r != nil {
		ui.Success(os.Stderr, "Corral is now Loosebox: copied settings and agent logins from %s to %s", ui.ShortenHome(r.From), ui.ShortenHome(r.To))
		ui.Warning(os.Stderr, "boxes are not copied: the next launch builds a new one. %s is unchanged; it can also belong to another product called Corral, so look inside before deleting it", ui.ShortenHome(r.From))
	}
	if project, err := projectDir(); err == nil {
		if p := config.ProjectFile(project); strings.HasSuffix(p, config.LegacyProjectFileName) {
			ui.Warning(os.Stderr, "%s still works but is deprecated: git mv %s %s", ui.ShortenHome(p), config.LegacyProjectFileName, config.ProjectFileName)
		}
	}
	return nil
}
