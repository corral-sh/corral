package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/loosebox/loosebox/internal/agent"
	"github.com/loosebox/loosebox/internal/box"
	"github.com/loosebox/loosebox/internal/config"
	"github.com/loosebox/loosebox/internal/lima"
	"github.com/loosebox/loosebox/internal/paths"
	"github.com/loosebox/loosebox/internal/policy"
	"github.com/loosebox/loosebox/internal/selfupdate"
	"github.com/loosebox/loosebox/internal/ui"
)

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// ---------------------------------------------------------------------------
// doctor
// ---------------------------------------------------------------------------

type check struct {
	name   string
	ok     bool
	detail string
	fix    string
}

// hostChecks runs the prerequisite checks. fatalOnly restricts to the ones
// that must pass before a box can be created.
func hostChecks(ctx context.Context) []check {
	var out []check

	// OS
	switch runtime.GOOS {
	case "darwin":
		ver := macOSVersion()
		ok := macOSAtLeast(ver, 13, 5)
		out = append(out, check{"macOS ≥ 13.5", ok, ver, "Apple Virtualization (vz) with virtiofs needs macOS 13.5 or newer"})
	case "linux":
		out = append(out, linuxChecks(openKVM, exec.LookPath, runtime.GOARCH)...)
	default:
		out = append(out, check{"Supported OS", false, runtime.GOOS, "Loosebox runs on macOS and Linux (experimental)"})
	}
	out = append(out, check{"CPU architecture", true, runtime.GOARCH, ""})
	if runtime.GOOS == "darwin" && runtime.GOARCH == "arm64" {
		// Optional: only boxes with rosetta = true need it. Lima installs it on
		// demand but the prompt is easy to miss, so surface it here.
		err := exec.CommandContext(ctx, "arch", "-x86_64", "/usr/bin/true").Run()
		detail := "installed"
		if err != nil {
			detail = "not installed (only needed for rosetta = true)"
		}
		out = append(out, check{"Rosetta 2 (optional)", err == nil, detail, "softwareupdate --install-rosetta --agree-to-license"})
	}

	// Lima
	lh, _ := paths.LimaHome()
	lc, err := lima.New(lh)
	if err != nil {
		out = append(out, check{"Lima installed", false, "limactl not found", limaInstallHint()})
	} else {
		v, verr := lc.Version(ctx)
		ok := verr == nil && lima.VersionAtLeast(v, lima.MinVersion)
		out = append(out, check{"Lima ≥ " + lima.MinVersion, ok, v, "brew install " + lima.PinnedFormula})
		if verr == nil {
			// Advisory (name must not start with "Lima": those block a launch).
			detail := v + " (" + ui.ShortenHome(lc.Bin) + ")"
			if !lima.Tested(v) {
				detail = v + " — Loosebox is tested with " + lima.TestedVersion + "; the guest OS image is pinned per Lima release"
			}
			fix := untestedLimaRemedy(v)
			if lc.Managed() {
				fix = "nothing to run — Loosebox installed this Lima and updates it to " + lima.TestedVersion + " at the next launch"
			}
			out = append(out, check{"Tested Lima release", lima.Tested(v), detail, fix})
		}
	}

	// ssh
	if _, err := exec.LookPath("ssh"); err != nil {
		fix := "install Xcode command line tools"
		if runtime.GOOS == "linux" {
			fix = "install openssh-client (apt) or openssh-clients (dnf)"
		}
		out = append(out, check{"ssh client", false, "not found", fix})
	} else {
		out = append(out, check{"ssh client", true, "found", ""})
	}
	// Editors (optional): only `loosebox code` needs them.
	if _, err := exec.LookPath("code"); err != nil {
		out = append(out, check{"VS Code CLI (optional)", true, "not found (only needed for loosebox code)", ""})
	} else {
		out = append(out, check{"VS Code CLI (optional)", true, "found", ""})
	}

	// Loosebox home & socket length
	h, err := paths.Home()
	if err != nil {
		out = append(out, check{"Loosebox home", false, err.Error(), ""})
	} else {
		n, err := paths.MaxBoxNameLen()
		ok := err == nil && n >= 8
		detail := ui.ShortenHome(h)
		if err != nil {
			detail = err.Error()
		}
		out = append(out, check{"Loosebox home", ok, detail, "export LOOSEBOX_HOME to a shorter path"})
	}

	// Box budget: the box has no balloon device, so a running box grows into
	// its memory ceiling and never gives it back until stopped.
	if host := policy.HostMemoryBytes(); host > 0 {
		d, _ := config.Resolve(config.Defaults())
		per, _ := parseSizeGiB(d.Memory)
		hostGiB := float64(host) / (1 << 30)
		n := int((hostGiB - 8) / per) // leave ~8 GiB for the host OS and the editor
		if n < 1 {
			n = 1
		}
		out = append(out, check{"Box budget", hostGiB >= 16, fmt.Sprintf("%.0f GiB RAM → about %d concurrent box(es) at the default %s, keeping 8 GiB for the host", hostGiB, n, d.Memory), "stop idle boxes (idle_stop does this) or lower `memory`"})
	}

	// Disk space: an unattended host fills its disk with nobody
	// watching. Warn below 20 GiB or 10 % free and name what would free it.
	if free, total := diskGiB(h); free >= 0 {
		ok := free >= 20 && (total <= 0 || free/total >= 0.10)
		detail := fmt.Sprintf("%.0f GiB free", free)
		if total > 0 {
			detail = fmt.Sprintf("%.0f of %.0f GiB free (%.0f %%)", free, total, 100*free/total)
		}
		fix := "each box needs ~3 GiB initially and grows as tools are installed"
		if !ok {
			fix = diskReclaimHint()
		}
		out = append(out, check{"Free disk ≥ 20 GiB and ≥ 10 %", ok, detail, fix})
	}

	// Yolobox coexistence is fine; Docker not required.
	if _, err := exec.LookPath("docker"); err == nil {
		out = append(out, check{"Docker (not required)", true, "present — not used by Loosebox; the box runs its own engine if toolchains includes docker", ""})
	}
	return out
}

func newDoctorCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor [box]",
		Short: "Check the host; with a box name, preflight what the project declared from inside the box",
		Long: `Without arguments: host prerequisites (macOS or Linux/KVM, Lima, Rosetta, memory budget) and Loosebox health.

With a box name (or -C <project>): boots the box if needed and checks, from inside it, what this
project's configuration declared — agent and toolchains installed, in-guest controls active, each
git_tokens host and egress entry reachable through the box's own network mode, granted variables
set on the host, provision scripts of this boot. Exit status is non-zero when anything fails.`,
		GroupID: "insight",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 || gf.project != "" || gf.name != "" {
				var b *box.Box
				var err error
				if len(args) == 1 {
					b, err = openBoxByName(args[0])
				} else {
					b, err = openBox()
				}
				if err != nil {
					return err
				}
				// openBoxByName falls back to defaults on a config error so
				// lifecycle commands still work; a preflight against those
				// defaults would pass for a project whose config `run` refuses.
				if _, statErr := os.Stat(b.Project); len(args) == 1 && statErr == nil {
					if _, err := loadConfig(b.Project, b.Name); err != nil {
						return fmt.Errorf("%s's configuration does not load, so there is nothing to preflight: %w (see `loosebox -C %s config`)", b.Name, err, b.Project)
					}
				}
				return runBoxDoctor(cmd.Context(), b, asJSON)
			}
			ui.Banner(os.Stdout, Version)
			fmt.Println()
			checks := hostChecks(cmd.Context())
			bad := 0
			for _, c := range checks {
				mark := ui.Ok.Render("✓")
				if !c.ok {
					mark = ui.Bad.Render("✗")
					bad++
				}
				fmt.Printf("  %s %-24s %s\n", mark, c.name, ui.Subtle.Render(c.detail))
				if !c.ok && c.fix != "" {
					fmt.Printf("      %s %s\n", ui.Warn.Render("fix:"), c.fix)
				}
			}
			fmt.Println()
			rows, err := collectRows(cmd.Context())
			if err == nil {
				running := 0
				var disk int64
				for _, r := range rows {
					if r.Status == "Running" {
						running++
					}
					disk += r.DiskUsed
				}
				fmt.Printf("  %s %d boxes, %d running, %s on disk\n", ui.Info.Render("ℹ"), len(rows), running, ui.HumanBytes(disk))
			}
			for _, a := range agent.All() {
				dir, _ := paths.AgentStateDir(a.Name())
				loggedIn := a.LoggedIn(dir, os.Getenv)
				state := ui.Subtle.Render("no login stored yet — " + a.LoginHint())
				if loggedIn {
					state = ui.Ok.Render("login stored in " + ui.ShortenHome(dir))
				}
				fmt.Printf("  %s %s: %s\n", ui.Info.Render("ℹ"), a.Name(), state)
			}
			if bad > 0 {
				return fmt.Errorf("%d check(s) failed", bad)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "machine-readable output (box preflight)")
	return cmd
}

// blocksLaunch reports whether a failed host check must stop a launch; the
// rest are advisory. Advisory checks must not use these names.
func blocksLaunch(name string) bool {
	for _, p := range []string{"macOS", "Supported OS", "KVM", "QEMU", "Lima"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return name == "Loosebox home"
}

// openKVM checks that /dev/kvm can be opened for read and write, which is
// what QEMU needs for hardware acceleration.
func openKVM() error {
	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

// linuxChecks are the host prerequisites on Linux: KVM usable by this user,
// and QEMU for the host's architecture (Lima's qemu driver).
func linuxChecks(kvm func() error, lookPath func(string) (string, error), arch string) []check {
	out := []check{{"Linux (experimental)", true, arch + " · QEMU/KVM with 9p mounts", ""}}

	switch err := kvm(); {
	case err == nil:
		out = append(out, check{"KVM (/dev/kvm)", true, "read/write", ""})
	case errors.Is(err, fs.ErrNotExist):
		out = append(out, check{"KVM (/dev/kvm)", false, "not present", "enable virtualization (VT-x/AMD-V) in the firmware and load the kvm module; in a cloud VM, use an instance type with nested virtualization"})
	case errors.Is(err, fs.ErrPermission):
		out = append(out, check{"KVM (/dev/kvm)", false, "no permission", "sudo usermod -aG kvm $USER, then log out and back in"})
	default:
		out = append(out, check{"KVM (/dev/kvm)", false, err.Error(), "check that /dev/kvm is a working KVM device"})
	}

	qemu, pkgs := "qemu-system-x86_64", "sudo apt install qemu-system-x86 qemu-utils ovmf (Debian/Ubuntu) · sudo dnf install qemu-kvm qemu-img edk2-ovmf (Fedora)"
	if arch == "arm64" {
		qemu, pkgs = "qemu-system-aarch64", "sudo apt install qemu-system-arm qemu-utils qemu-efi-aarch64 (Debian/Ubuntu) · sudo dnf install qemu-kvm qemu-img edk2-aarch64 (Fedora)"
	}
	var missing []string
	for _, bin := range []string{qemu, "qemu-img"} {
		if _, err := lookPath(bin); err != nil {
			missing = append(missing, bin)
		}
	}
	if len(missing) > 0 {
		out = append(out, check{"QEMU", false, strings.Join(missing, ", ") + " not found", pkgs})
	} else {
		out = append(out, check{"QEMU", true, qemu + ", qemu-img", ""})
	}
	return out
}

// checkHost is the fast pre-flight before touching Lima.
func checkHost(ctx context.Context, b *box.Box) error {
	syncManagedLima(ctx)
	for _, c := range hostChecks(ctx) {
		if !c.ok && blocksLaunch(c.name) {
			if strings.HasPrefix(c.name, "Lima installed") && ui.IsTTY() {
				installed, err := offerLimaInstall(ctx)
				if err != nil {
					return err
				}
				if installed {
					lh, _ := paths.LimaHome()
					lc, err := lima.New(lh)
					if err != nil {
						return err
					}
					b.Lima = lc
					continue
				}
			}
			return fmt.Errorf("%s: %s — %s", c.name, c.detail, c.fix)
		}
	}
	return nil
}

// limaAfterUpgradeNote says what happens to Lima after a binary upgrade:
// a Lima Loosebox installed follows the new tested release at the next
// launch; any other Lima is the user's (doctor flags a mismatch).
func limaAfterUpgradeNote() string {
	lh, _ := paths.LimaHome()
	if lc, err := lima.New(lh); err == nil && lc.Managed() {
		return "The Lima Loosebox installed follows the release the new loosebox is tested with at the next launch."
	}
	return "Lima is yours to upgrade (Homebrew or your own install); `loosebox doctor` says when it differs from the release Loosebox is tested with."
}

// limaInstallHint is the fix for a missing Lima on this host.
func limaInstallHint() string {
	if _, err := exec.LookPath("brew"); err == nil {
		return "brew install " + lima.PinnedFormula
	}
	return "loosebox setup (downloads Lima " + lima.TestedVersion + " from its GitHub release, checksum-verified)"
}

// offerLimaInstall asks to install Lima: with Homebrew when it is there,
// otherwise from Lima's GitHub release into Loosebox's own directory.
func offerLimaInstall(ctx context.Context) (bool, error) {
	if _, err := exec.LookPath("brew"); err == nil {
		if !ui.Confirm(os.Stderr, "Lima is not installed. Install it now with Homebrew?", true) {
			return false, nil
		}
		return true, brewInstallLima(ctx)
	}
	dest, err := paths.LimaInstallDir()
	if err != nil {
		return false, err
	}
	if !ui.Confirm(os.Stderr, fmt.Sprintf("Lima is not installed. Download Lima %s from its GitHub release (checksum-verified) into %s?", lima.TestedVersion, ui.ShortenHome(dest)), true) {
		return false, nil
	}
	return true, installLimaRelease(ctx)
}

// installLimaRelease installs the tested Lima release into Loosebox's own
// directory (lima.InstallRelease).
func installLimaRelease(ctx context.Context) error {
	dest, err := paths.LimaInstallDir()
	if err != nil {
		return err
	}
	err = ui.RunWithProgress(ctx, "Lima "+lima.TestedVersion+" → "+ui.ShortenHome(dest), func(r func(string)) error {
		_, err := lima.InstallRelease(ctx, nil, lima.TestedVersion, runtime.GOOS, runtime.GOARCH, dest, r)
		return err
	})
	if err != nil {
		return fmt.Errorf("install Lima: %w (or install it yourself: https://lima-vm.io/docs/installation/)", err)
	}
	box.Audit(box.AuditEvent{Event: "lima-install", Argv: []string{lima.TestedVersion, ui.ShortenHome(dest)}})
	return nil
}

// syncManagedLima keeps a Lima that Loosebox installed itself at the release
// Loosebox is tested with; a Lima from Homebrew or elsewhere is never touched.
// Best effort: on failure the installed Lima stays and doctor says so.
func syncManagedLima(ctx context.Context) {
	lh, err := paths.LimaHome()
	if err != nil {
		return
	}
	lc, err := lima.New(lh)
	if err != nil || !lc.Managed() {
		return
	}
	if v, err := lc.Version(ctx); err == nil && v == lima.TestedVersion {
		return
	}
	if err := installLimaRelease(ctx); err != nil {
		ui.Warning(os.Stderr, "could not update the Lima Loosebox installed: %v", err)
	}
}

func brewInstallLima(ctx context.Context) error {
	brew, err := exec.LookPath("brew")
	if err != nil {
		return fmt.Errorf("homebrew not found; install Lima manually: https://lima-vm.io/docs/installation/")
	}
	return ui.RunWithProgress(ctx, "brew install "+lima.PinnedFormula, func(report func(string)) error {
		c := exec.CommandContext(ctx, brew, "install", lima.PinnedFormula)
		out, err := c.CombinedOutput()
		for _, l := range strings.Split(string(out), "\n") {
			if strings.TrimSpace(l) != "" {
				report(l)
			}
		}
		return err
	})
}

func macOSVersion() string {
	out, err := exec.CommandContext(context.Background(), "sw_vers", "-productVersion").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func macOSAtLeast(ver string, major, minor int) bool {
	parts := strings.Split(ver, ".")
	if len(parts) < 1 {
		return false
	}
	maj, _ := strconv.Atoi(parts[0])
	min := 0
	if len(parts) > 1 {
		min, _ = strconv.Atoi(parts[1])
	}
	return maj > major || (maj == major && min >= minor)
}

// ---------------------------------------------------------------------------
// agents
// ---------------------------------------------------------------------------

func newAgentsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "agents",
		Short:   "List supported agents and manage their persistent state",
		GroupID: "insight",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var rows [][]string
			for _, a := range agent.All() {
				dir, _ := paths.AgentStateDir(a.Name())
				login := ui.Subtle.Render("not yet")
				if a.LoggedIn(dir, os.Getenv) {
					login = ui.Ok.Render("stored")
				}
				rows = append(rows, []string{a.Name(), a.Summary(), strings.Join(a.YoloArgs(), " "), login, ui.ShortenHome(dir)})
			}
			fmt.Println(ui.Table([]string{"AGENT", "DESCRIPTION", "YOLO FLAGS", "LOGIN", "STATE DIR"}, rows))
			return nil
		},
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "import <agent>",
		Short: "Copy host settings/skills (never credentials) into the agent's box state",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, ok := agent.Lookup(args[0])
			if !ok {
				return fmt.Errorf("unknown agent %q (known: %s)", args[0], strings.Join(agent.Names(), ", "))
			}
			return importAgentConfig(a, false)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "logout <agent>",
		Short: "Remove the stored login for an agent from ~/.loosebox/agents",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, ok := agent.Lookup(args[0])
			if !ok {
				return fmt.Errorf("unknown agent %q", args[0])
			}
			dir, err := paths.AgentStateDir(a.Name())
			if err != nil {
				return err
			}
			removed := 0
			for _, f := range []string{".credentials.json"} {
				if err := os.Remove(filepath.Join(dir, f)); err == nil {
					removed++
				}
			}
			ui.Success(os.Stdout, "removed %d credential file(s) from %s", removed, ui.ShortenHome(dir))
			return nil
		},
	})
	return cmd
}

// importAgentConfig copies the agent's HostConfigImports into its state dir.
func importAgentConfig(a agent.Agent, quiet bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dst, err := paths.AgentStateDir(a.Name())
	if err != nil {
		return err
	}
	n := 0
	for src, rel := range a.HostConfigImports() {
		from := filepath.Join(home, src) //nolint:gosec // src comes from the compiled-in agent registry, not user input
		info, err := os.Stat(from)
		if err != nil {
			continue
		}
		to := filepath.Join(dst, rel)
		if info.IsDir() {
			if err := copyDir(from, to); err != nil {
				return fmt.Errorf("copy %s: %w", from, err)
			}
		} else {
			if err := copyFile(from, to); err != nil {
				return fmt.Errorf("copy %s: %w", from, err)
			}
		}
		n++
		if !quiet {
			ui.Success(os.Stdout, "%s → %s", ui.ShortenHome(from), ui.ShortenHome(to))
		}
	}
	if n == 0 {
		ui.Warning(os.Stderr, "nothing to import for %s", a.Name())
	} else if quiet {
		ui.Success(os.Stderr, "imported %d item(s) of %s config into %s", n, a.Name(), ui.ShortenHome(dst))
	}
	return nil
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o600) //nolint:gosec // dst is under ~/.loosebox/agents, built from registry constants
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			resolved, err := filepath.EvalSymlinks(p)
			if err != nil {
				return nil //nolint:nilerr // dangling symlink: skip it, keep importing the rest
			}
			return copyFile(resolved, target)
		}
		return copyFile(p, target)
	})
}

// ---------------------------------------------------------------------------
// audit
// ---------------------------------------------------------------------------

func newAuditCmd() *cobra.Command {
	var n int
	var jsonOut bool
	cmd := &cobra.Command{
		Use:     "audit",
		Short:   "Show the session audit log (who launched what, where, with which env)",
		GroupID: "insight",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			events, err := box.ReadAudit(n)
			if err != nil {
				return err
			}
			if jsonOut {
				return printJSON(events)
			}
			if len(events) == 0 {
				fmt.Println(ui.Subtle.Render("no sessions recorded yet"))
				return nil
			}
			var rows [][]string
			for _, e := range events {
				detail := ""
				switch e.Event {
				case "launch":
					detail = strings.Join(e.Argv, " ")
					if len(e.Forwarded) > 0 {
						detail += ui.Subtle.Render("  env: " + strings.Join(e.Forwarded, ","))
					}
				case "exit":
					if e.ExitCode != nil {
						detail = fmt.Sprintf("exit %d after %s", *e.ExitCode, e.Duration)
					}
				case "delete", "idle-stop", "stop", "create":
					if e.Cmd != "" {
						detail = "by `loosebox " + e.Cmd + "`"
						if e.Parent != "" {
							detail += ui.Subtle.Render("  from " + e.Parent)
						}
					}
				}
				rows = append(rows, []string{e.Time.Format("01-02 15:04:05"), e.Event, e.Box, e.Agent, ui.Truncate(detail, 70)})
			}
			fmt.Println(ui.Table([]string{"TIME", "EVENT", "BOX", "AGENT", "DETAIL"}, rows))
			logs, _ := paths.LogsDir()
			fmt.Println(ui.Subtle.Render("  full log: " + ui.ShortenHome(filepath.Join(logs, "sessions.jsonl"))))
			return nil
		},
	}
	cmd.Flags().IntVarP(&n, "lines", "n", 30, "number of events to show")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "machine-readable output")
	return cmd
}

// ---------------------------------------------------------------------------
// config
// ---------------------------------------------------------------------------

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "config",
		Short:   "Show the resolved configuration for the current project",
		GroupID: "insight",
		Long: `Shows the effective configuration: built-in defaults, overlaid with
~/.loosebox/config.toml, overlaid with .loosebox.toml from the project,
overlaid with your host-side ~/.loosebox/projects/<box>.toml.

The project file belongs to the repository, so it is not trusted with keys that
widen host access — those are refused and the box does not start:
  trusted-only (global config):  ` + strings.Join(policy.TrustedOnlyKeys(), ", ") + `
  project may only tighten:      ` + strings.Join(policy.TightenOnlyKeys(), ", ") + `

  loosebox config init        write a commented .loosebox.toml into the project
  loosebox config init --host write ~/.loosebox/projects/<box>.toml (per-project privilege, yours)
  loosebox setup            interactive global configuration`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			project, err := projectDir()
			if err != nil {
				return err
			}
			cfg, err := loadConfig(project, gf.name)
			if err != nil {
				return err
			}
			gp, _ := paths.GlobalConfigFile()
			fmt.Println(ui.Header.Render("Sources"))
			ui.KV(os.Stdout, "defaults", "built-in")
			ui.KV(os.Stdout, "global", ui.ShortenHome(gp)+existsTag(gp))
			pp := config.ProjectFile(project)
			ui.KV(os.Stdout, "project", ui.ShortenHome(pp)+existsTag(pp)+ui.Subtle.Render("  (repo-owned: guest-only keys)"))
			if hp, err := hostProjectConfig(project, cfg.Name); err == nil {
				ui.KV(os.Stdout, "host-project", ui.ShortenHome(hp)+existsTag(hp)+ui.Subtle.Render("  (yours: per-project privilege)"))
			}
			fmt.Println()
			fmt.Println(ui.Header.Render("Resolved"))
			printResolved(os.Stdout, cfg)
			return nil
		},
	}
	var host bool
	initCmd := &cobra.Command{
		Use:   "init",
		Short: "Write a commented .loosebox.toml into the project (--host: your per-project file instead)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			project, err := projectDir()
			if err != nil {
				return err
			}
			if host {
				gp, _ := paths.GlobalConfigFile()
				hp, err := hostProjectConfig(project, effectiveBoxName(project, gf.name, gp))
				if err != nil {
					return err
				}
				if _, err := os.Stat(hp); err == nil {
					return fmt.Errorf("%s already exists", hp)
				}
				if err := os.MkdirAll(filepath.Dir(hp), 0o700); err != nil {
					return err
				}
				if err := os.WriteFile(hp, []byte(fmt.Sprintf(hostProjectTemplate, project)), 0o600); err != nil {
					return err
				}
				ui.Success(os.Stdout, "wrote %s", ui.ShortenHome(hp))
				return nil
			}
			p := filepath.Join(project, config.ProjectFileName)
			if old := config.ProjectFile(project); old != p {
				return fmt.Errorf("%s already exists: rename it to %s", old, config.ProjectFileName)
			}
			if _, err := os.Stat(p); err == nil {
				return fmt.Errorf("%s already exists", p)
			}
			if err := os.WriteFile(p, []byte(projectTemplate), 0o644); err != nil { //nolint:gosec // a config file meant to be committed; world-readable is correct
				return err
			}
			ui.Success(os.Stdout, "wrote %s", ui.ShortenHome(p))
			return nil
		},
	}
	initCmd.Flags().BoolVar(&host, "host", false, "write your host-side per-project file (~/.loosebox/projects/<box>.toml) instead of the repo file")
	cmd.AddCommand(initCmd)
	cmd.AddCommand(&cobra.Command{
		Use:   "path",
		Short: "Print the global config file path",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			gp, err := paths.GlobalConfigFile()
			if err != nil {
				return err
			}
			fmt.Println(gp)
			return nil
		},
	})
	return cmd
}

func existsTag(p string) string {
	if _, err := os.Stat(p); err == nil {
		return ui.Ok.Render("  (present)")
	}
	return ui.Subtle.Render("  (absent)")
}

const projectTemplate = `# Loosebox project configuration. Commit this file so the whole team gets
# the same box. Every key is optional; CLI flags > this file > ~/.loosebox/config.toml.
#
# This file is part of the repository, so it can only shape the guest — it can
# never widen what the box reaches on your machine. Keys that grant host access
# (ssh_agent, mounts, git_tokens, forward_env, env_from_host, name, and bare
# "KEY" entries in env) are refused here; put them in ~/.loosebox/config.toml.
# yolo / readonly_project / agent_state / no_env_passthrough /
# protect_git_metadata / network / source / profile may only be made stricter here.

# A profile is a floor: keys may tighten beyond it, never loosen below it,
# whichever file or flag set them. "offline" = no egress, sudo removed.
# "strict" = offline + private agent login + no SSH agent + no ambient env +
# .git metadata shadowed. "loosebox info" prints the effective profile.
# profile = "strict"

# Resources for this project's box (applied on create / rebuild).
# cpus = 4
# memory = "4GiB"          # default; use "6GiB" with the docker toolchain or big Go builds
# disk = "60GiB"

# Toolchains installed into the box: node, go, python, docker.
# toolchains = ["node", "go"]      # [] installs none — the default node is dropped
# toolchain_versions = { node = "22.23.2", go = "1.25.14" }   # pin releases (flutter: "3.44.2[@<commit>]"); its own golden image

# Run amd64 binaries and docker --platform linux/amd64 inside the arm64
# box via Rosetta 2 (Apple Silicon only; needs a rebuild).
# rosetta = true

# Extra Ubuntu packages.
# packages = ["default-jdk", "maven"]

# Environment inside the box: literal "KEY=value" only. Forwarding a host
# variable ("KEY", env_from_host, git_tokens, mounts) is global-config only.
# env = ["DEBUG=1", "APP_ENV=dev"]

# Project-local provisioning scripts (run as the box user once at create time;
# add the line "# loosebox: system" to run as root).
# provision = ["scripts/box-setup.sh"]

# Paths the box must not see (an empty file / directory is shown instead;
# relative to the project, "dir/" for directories). Hygiene, not a boundary.
# hide = [".env", "secrets/"]
# box_dirs = ["node_modules", "build"]   # kept on the box disk: installs at disk speed, empty on the host

# No internet from the box (egress rejected, sudo removed so the agent cannot
# undo it). Installs happen at create/rebuild, before the lockdown.
# network = "offline"

# Clone the repository inside the box instead of mounting this checkout: no
# host file is shared; the handoff back is a pushed branch. Needs git_tokens
# for the origin host in your global config.
# source = "clone"

# Mount the project read-only (outputs must go elsewhere).
# readonly_project = true

# Stop the VM when the session ends (saves RAM; next start ~20 s).
# stop_on_exit = false

# Stop the VM after this long without a session ("off" to never). Checked
# whenever loosebox runs (any command) and by loosebox gc.
# idle_stop = "30m"
`

const hostProjectTemplate = `# Loosebox host-side configuration for %s
# This file is yours, not the repository's: it may grant what .loosebox.toml
# in the repo cannot. Precedence: flags > this file > repo file > global.

# Forward your SSH agent into this box only.
# ssh_agent = true

# Credentials for an unattended host (launchd has no login keychain): KEY=value
# lines, chmod 0600, consulted after the exported environment.
# env_file = "~/.loosebox/env"

# Extra mounts "host:guest[:ro]". Home, ~/.ssh, ~/.aws etc. are still refused.
# mounts = ["~/Code/utils/lib-go-common:/libs:ro"]

# HTTPS git credentials per host, from a host environment variable.
# git_tokens = { "git.example.com" = "MY_TOKEN" }
# git_tokens = { "git.example.com" = { token = "DEPLOY_TOKEN", user = "gitlab+deploy-token-1" } }  # deploy token

# Forward host variables, by name or under a different name (fails closed if unset).
# forward_env = ["MY_API_KEY"]
# env_from_host = ["GH_TOKEN=LOOSEBOX_READONLY_GH_TOKEN"]

# Loosen what the repo tightened, if you decide to.
# readonly_project = false

# Let the agent write .git/hooks and .git/config on your machine's copy (they run on
# the host at your next git command). On by default; only you can turn it off.
# protect_git_metadata = false
`

// ---------------------------------------------------------------------------
// version / upgrade / uninstall
// ---------------------------------------------------------------------------

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			fmt.Printf("loosebox %s", Version)
			if Commit != "" {
				fmt.Printf(" (%s", Commit)
				if Date != "" {
					fmt.Printf(", %s", Date)
				}
				fmt.Print(")")
			}
			fmt.Printf(" %s/%s\n", runtime.GOOS, runtime.GOARCH)
			lh, _ := paths.LimaHome()
			if lc, err := lima.New(lh); err == nil {
				if v, err := lc.Version(cmd.Context()); err == nil {
					fmt.Printf("lima %s (%s)\n", v, lc.Bin)
				}
			}
			return nil
		},
	}
}

// printResolved prints the effective configuration, one line per key. Every
// key in policy.FileKeys() must appear here — TestResolvedViewShowsEveryKey
// fails otherwise, so a key can never be silently absent from the view.
func printResolved(w io.Writer, cfg *config.Config) {
	ui.KV(w, "profile", cfg.Profile+"  ("+policy.ProfileGuarantee(cfg.Profile)+")")
	ui.KV(w, "default_agent", cfg.DefaultAgent)
	ui.KV(w, "cpus / memory / disk", fmt.Sprintf("%d / %s / %s", cfg.CPUs, cfg.Memory, cfg.Disk))
	ui.KV(w, "yolo", fmt.Sprint(cfg.Yolo))
	ui.KV(w, "stop_on_exit", fmt.Sprint(cfg.StopOnExit))
	ui.KV(w, "readonly_project", fmt.Sprint(cfg.ReadonlyProject))
	ui.KV(w, "agent_state", cfg.AgentState)
	ui.KV(w, "git_identity", fmt.Sprint(cfg.GitIdentity))
	ui.KV(w, "ssh_agent", fmt.Sprint(cfg.SSHAgent))
	ui.KV(w, "no_env_passthrough", fmt.Sprint(cfg.NoEnvPassthrough))
	ui.KV(w, "protect_git_metadata", fmt.Sprint(cfg.ProtectGitMetadata))
	ui.KV(w, "hide", joinNames(cfg.Hide))
	var bd []string
	for _, d := range cfg.BoxDirs {
		if _, err := policy.BoxDirPath(d); err != nil {
			bd = append(bd, d+ui.Bad.Render("  ✗ refused: "+err.Error()))
			continue
		}
		bd = append(bd, d)
	}
	ui.KV(w, "box_dirs", joinNames(bd))
	ui.KV(w, "network", cfg.Network)
	ui.KV(w, "agents", joinNames(cfg.Agents))
	ui.KV(w, "egress", joinNames(box.EgressHosts(cfg))+ui.Subtle.Render("  (broker mode; includes the agents' API hosts and git_tokens hosts)"))
	var apis []string
	for _, ab := range cfg.APIBrokers {
		apis = append(apis, fmt.Sprintf("%s → %s ← %s (%d rule(s))", ab.Name, ab.Upstream, ab.Token, len(ab.Allow)))
	}
	ui.KV(w, "api_brokers", joinNames(apis))
	ui.KV(w, "rosetta", fmt.Sprint(cfg.Rosetta))
	ui.KV(w, "idle_stop", idleStopString(cfg.IdleStop))
	ui.KV(w, "golden", fmt.Sprint(cfg.Golden))
	ui.KV(w, "source", cfg.Source)
	ui.KV(w, "snapshot", cfg.Snapshot)
	ui.KV(w, "snapshots_keep", fmt.Sprint(cfg.SnapshotsKeep))
	fwd := joinNames(cfg.ForwardEnv)
	if cfg.NoEnvPassthrough {
		why := "no_env_passthrough = true"
		if cfg.Profile == config.ProfileStrict {
			why = "profile \"strict\" sets no_env_passthrough"
		}
		fwd += ui.Bad.Render("  ✗ suppressed: "+why) + ui.Subtle.Render("  (agent credential variables too; keychain_env / env_from_host / env / env_file still apply)")
	}
	ui.KV(w, "forward_env", fwd)
	ui.KV(w, "env", joinNames(cfg.Env))
	ui.KV(w, "env_from_host", joinNames(cfg.EnvFromHost))
	ui.KV(w, "keychain_env", joinNames(cfg.KeychainEnv))
	envFile := ui.Subtle.Render("none")
	if cfg.EnvFile != "" {
		envFile = ui.ShortenHome(cfg.EnvFile)
		if _, err := box.LoadEnvFile(cfg.EnvFile); err != nil {
			envFile += ui.Bad.Render("  ✗ " + err.Error())
		}
	}
	ui.KV(w, "env_file", envFile)
	maxRunning := ui.Subtle.Render("no limit")
	if cfg.MaxRunning > 0 {
		maxRunning = fmt.Sprint(cfg.MaxRunning)
	}
	ui.KV(w, "max_running", maxRunning)
	ui.KV(w, "memory_reserve", cfg.MemoryReserve+ui.Subtle.Render("  (kept free for the host OS when a box starts)"))
	timeout := ui.Subtle.Render("none")
	if cfg.Timeout != "" {
		timeout = cfg.Timeout
	}
	ui.KV(w, "timeout", timeout)
	var gt []string
	for h, v := range cfg.GitTokens {
		gt = append(gt, h+"←"+v.String())
	}
	ui.KV(w, "git_tokens", joinNames(gt))
	ui.KV(w, "toolchains", joinNames(cfg.Toolchains))
	var tv []string
	for k, v := range cfg.ToolchainVersions {
		tv = append(tv, k+"="+v)
	}
	sort.Strings(tv)
	ui.KV(w, "toolchain_versions", joinNames(tv))
	ui.KV(w, "packages", joinNames(cfg.Packages))
	var ms []string
	for _, m := range cfg.Mounts {
		ms = append(ms, m.String())
	}
	ui.KV(w, "mounts", joinNames(ms))
	ui.KV(w, "provision", joinNames(cfg.Provision))
	name := cfg.Name
	if name == "" {
		name = ui.Subtle.Render("derived from the project path")
	}
	ui.KV(w, "name", name)
}

func newUpgradeCmd() *cobra.Command {
	var check, force bool
	cmd := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade loosebox (Homebrew, source checkout or release binary) and Lima",
		Long: `Upgrades loosebox the way it was installed:

  Homebrew        brew update && brew upgrade loosebox/tap/loosebox lima
  source checkout git pull --ff-only, then install.sh (recorded in ~/.loosebox/install.json)
  release binary  downloads the latest release for this OS/arch, verifies SHA256SUMS
                  against the minisign key built into loosebox and the binary against
                  SHA256SUMS, checks it runs, then swaps it in place

--check only reports whether a newer release exists.`,
		GroupID: "insight",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			self, _ := os.Executable()
			self, _ = filepath.EvalSymlinks(self)
			kind, src := installKind(self)
			if check {
				return checkLatest(ctx, kind)
			}
			var err error
			switch kind {
			case installBrew:
				for _, step := range brewUpgradeSteps {
					if err = runVisible(ctx, step[0], step[1:]...); err != nil {
						break
					}
				}
			case installSource:
				ui.Step(os.Stdout, "updating source checkout %s", ui.ShortenHome(src))
				if err = runVisible(ctx, "git", "-C", src, "pull", "--ff-only"); err == nil {
					err = runVisible(ctx, filepath.Join(src, "install.sh"))
				}
			default:
				err = upgradeBinary(ctx, self, force)
			}
			if err != nil {
				return err
			}
			// Housekeeping an unattended host never gets to do by hand:
			// goldens no box references are cache, not state.
			pruneOrphanGoldens(ctx)
			return nil
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only report whether a newer release exists")
	cmd.Flags().BoolVar(&force, "force", false, "release binary: install the latest release even if this build is the same or newer")
	return cmd
}

const (
	installBrew   = "homebrew"
	installSource = "source checkout"
	installBinary = "release binary"
)

// installKind tells how the running loosebox was installed: a Homebrew
// keg, a source checkout recorded by install.sh, or (anything else) a
// release binary that upgrades itself.
func installKind(self string) (kind, source string) {
	if strings.Contains(self, "/Cellar/") {
		return installBrew, ""
	}
	if src := installSourceDir(); src != "" {
		return installSource, src
	}
	return installBinary, ""
}

// checkLatest reports the newest release against this build.
func checkLatest(ctx context.Context, kind string) error {
	r, err := selfupdate.New("loosebox/" + Version).Latest(ctx)
	if err != nil {
		return fmt.Errorf("cannot reach the GitHub releases: %w", err)
	}
	switch c := selfupdate.Compare(Version, r.Version()); {
	case c < 0:
		ui.Step(os.Stdout, "loosebox %s is available (this is %s, installed as a %s): run loosebox upgrade", r.Version(), Version, kind)
	case c == 0:
		ui.Success(os.Stdout, "loosebox %s is the latest release", Version)
	default:
		ui.Success(os.Stdout, "loosebox %s is newer than the latest release (%s)", Version, r.Version())
	}
	return nil
}

// upgradeBinary replaces a release-binary install with the latest
// release, verified against the release key built into this binary.
func upgradeBinary(ctx context.Context, self string, force bool) error {
	c := selfupdate.New("loosebox/" + Version)
	r, err := c.Latest(ctx)
	if err != nil {
		return fmt.Errorf("cannot reach the GitHub releases: %w", err)
	}
	if cmp := selfupdate.Compare(Version, r.Version()); cmp >= 0 && !force {
		if cmp == 0 {
			ui.Success(os.Stdout, "loosebox %s is the latest release", Version)
		} else {
			ui.Success(os.Stdout, "loosebox %s is newer than the latest release (%s); --force installs %s anyway", Version, r.Version(), r.Version())
		}
		return nil
	}
	if err := selfupdate.CheckWritable(self); err != nil {
		return err
	}
	ui.Step(os.Stdout, "downloading loosebox %s (%s/%s)", r.Version(), runtime.GOOS, runtime.GOARCH)
	bin, err := c.Download(ctx, r, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	ui.Step(os.Stdout, "verified: SHA256SUMS signed by the release key, binary matches it")
	if err := selfupdate.Replace(ctx, self, bin); err != nil {
		return err
	}
	box.Audit(box.AuditEvent{Event: "upgrade", Argv: []string{Version, r.Version(), ui.ShortenHome(self)}})
	ui.Success(os.Stdout, "loosebox %s → %s (%s)", Version, r.Version(), ui.ShortenHome(self))
	fmt.Println(ui.Subtle.Render("  " + limaAfterUpgradeNote()))
	return nil
}

func newUninstallCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "uninstall",
		Short:   "Delete every box and Loosebox state (agent logins included)",
		GroupID: "insight",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			h, err := paths.Home()
			if err != nil {
				return err
			}
			if ok, err := confirmDestructive(yes, fmt.Sprintf("Delete all boxes and %s (including stored agent logins)?", ui.ShortenHome(h)), "loosebox uninstall"); !ok {
				return err
			}
			metas, _ := box.AllMeta()
			for _, m := range metas {
				if b, err := openBoxByName(m.Name); err == nil {
					_ = ui.RunWithProgress(ctx, "Deleting "+b.Name, func(r func(string)) error { return b.Delete(ctx, r) })
				}
			}
			if err := os.RemoveAll(h); err != nil {
				return err
			}
			ui.Success(os.Stdout, "removed %s. Remove the binary with `brew uninstall loosebox/tap/loosebox` or `rm $(which loosebox)`.", ui.ShortenHome(h))
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask for confirmation")
	return cmd
}

// installSourceDir reads ~/.loosebox/install.json written by install.sh.
func installSourceDir() string {
	h, err := paths.Home()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(h, "install.json"))
	if err != nil {
		return ""
	}
	var v struct {
		Source string `json:"source"`
	}
	if json.Unmarshal(data, &v) != nil {
		return ""
	}
	if _, err := os.Stat(v.Source); err != nil {
		return ""
	}
	return v.Source
}

// brewUpgradeSteps is what `upgrade` runs for a Homebrew install, in order,
// stopping at the first failure. Homebrew auto-updates at most once a day
// (HOMEBREW_AUTO_UPDATE_SECS), so without the explicit `brew update` a formula
// pushed to the tap since then is invisible and the upgrade reports
// "already installed".
var brewUpgradeSteps = [][]string{
	{"brew", "update"},
	{"brew", "upgrade", "loosebox/tap/loosebox", "lima"},
}

func runVisible(ctx context.Context, name string, args ...string) error {
	c := exec.CommandContext(ctx, name, args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	return c.Run()
}

// diskGiB returns free and total GiB of the volume holding path (-1, 0 when
// df cannot say).
func diskGiB(path string) (free, total float64) {
	// -P -k: POSIX output in KiB, the same on BSD (macOS) and GNU df.
	out, err := exec.CommandContext(context.Background(), "df", "-P", "-k", path).Output()
	if err != nil {
		return -1, 0
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return -1, 0
	}
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < 4 {
		return -1, 0
	}
	free, err = strconv.ParseFloat(f[3], 64)
	if err != nil {
		return -1, 0
	}
	total, _ = strconv.ParseFloat(f[1], 64)
	return free / (1 << 20), total / (1 << 20)
}

// diskReclaimHint names the largest goldens and boxes and the commands that
// free them — orphan goldens first, because they cost nothing to remove.
func diskReclaimHint() string {
	type item struct {
		name string
		size int64
		cmd  string
	}
	var items []item
	if names, bytes, err := orphanGoldens(false); err == nil {
		for _, n := range names {
			items = append(items, item{n, bytes[n], "loosebox golden prune"})
		}
	}
	if metas, err := box.AllMeta(); err == nil {
		lh, _ := paths.LimaHome()
		if lc, err := lima.New(lh); err == nil {
			for _, m := range metas {
				if !m.IsGolden() {
					items = append(items, item{m.Name, lima.DiskUsage(lc.InstanceDir(m.Name)), "loosebox delete " + m.Name})
				}
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].size > items[j].size })
	if len(items) > 3 {
		items = items[:3]
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		parts = append(parts, fmt.Sprintf("%s %s (%s)", it.name, ui.HumanBytes(it.size), it.cmd))
	}
	if len(parts) == 0 {
		return "free disk space; `loosebox golden prune --dry-run` and `loosebox list` show what Loosebox holds"
	}
	return "largest: " + strings.Join(parts, " · ")
}

// parseSizeGiB converts "4GiB"/"512MiB" to GiB for display.
func parseSizeGiB(s string) (float64, bool) {
	m := regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(GiB|MiB|GB|MB|G|M)$`).FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	f, _ := strconv.ParseFloat(m[1], 64)
	if m[2] == "MiB" || m[2] == "MB" || m[2] == "M" {
		f /= 1024
	}
	return f, true
}

// untestedLimaRemedy is doctor's fix line for a Lima release other than the
// tested one. An older one can be upgraded; Homebrew offers no older Lima, so
// for a newer one there is nothing to run — say so instead of naming a
// command that changes nothing.
func untestedLimaRemedy(have string) string {
	if !lima.VersionAtLeast(have, lima.TestedVersion) {
		return "brew upgrade " + lima.PinnedFormula
	}
	return "nothing to run — a newer Lima usually works; if a box misbehaves, open an issue at https://github.com/loosebox/loosebox/issues with `limactl --version` and `loosebox doctor <box>`"
}
