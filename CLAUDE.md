# Loosebox — notes for Claude Code

Loosebox (`loosebox`) runs AI coding agents inside per-project Lima VMs on
macOS. Go 1.26, Cobra CLI, Bubble Tea/lipgloss/huh TUI. Module path
`github.com/loosebox/loosebox`.

## Commands

```bash
make build            # → bin/loosebox (version from git describe)
make test             # go test ./...
make lint             # vet + gofmt + golangci-lint (gosec etc.)
make security         # lint + govulncheck + shellcheck + gitleaks — same as the CI security stage
make e2e              # real boxes under a temp LOOSEBOX_HOME; asserts mounts, hide, broker, offline, snapshots (~4 min; CI runs it on Linux)
make dist             # darwin + linux, arm64/amd64 binaries + SHA256SUMS
./install.sh          # from-source install: brew deps + build + install
bin/loosebox doctor     # host prerequisite check
LOOSEBOX_PLAIN=1 bin/loosebox run -- claude --version   # e2e against a real VM (~3 min first time)
```

Never run `limactl` against the user's default `~/.lima`; Loosebox owns
`~/.loosebox/lima` (`LIMA_HOME`). Set `LOOSEBOX_HOME` to a temp dir for
experiments — tests already do (`t.Setenv`).

## Layout

- `cmd/loosebox/main.go` — entry; blank-imports agent packages to register them.
- `internal/cli` — commands (`root.go`, `launch.go`, `lifecycle.go`, `insight.go`, `setup.go`, `dashboard.go`). Only this package prints to the terminal.
- `internal/box` — the core: box naming, metadata, **Lima template rendering** (`Render`), launch env (`BuildLaunch`), audit log.
- `internal/broker` — egress allow-list proxy (`network = "broker"`); host-side lifecycle in `internal/box/broker.go`, guest funnel in `scripts/broker.sh`.
- `internal/lima` — `limactl` wrapper + `ssh -F <instance>/ssh.config` builder. Keep it policy-free.
- `internal/agent` — `Agent` interface + registry; `internal/agent/claude` is the reference implementation.
- `internal/guest/scripts/*.sh` — embedded scripts run inside the VM. `base.sh` (root), `toolchain-*.sh` (root), `user-base.sh` (user). Keep them idempotent; they run once via cloud-init and again on `rebuild`.
- `internal/config` — TOML schema. Pointer fields = "unset"; lists are unioned across layers. Layers: defaults < global < project (restricted) < `~/.loosebox/projects/<box>.toml` (trusted) < flags.
- `internal/policy` — the only place that decides what config is acted on: trust class per key (`trust.go`), path confinement and refused mounts (`paths.go`), `policy.Load`. New rules go here, not in `box` or `cli`.
- The website is its own repository, `loosebox/loosebox.github.io` (GitHub serves the root address only from there): one hand-authored landing page, no build step. Keep it short; reference material belongs in the README/docs. Brand: the L-box mark (an L that closes into a box around the spark) (`assets/mark.svg` there, README `docs/assets/mark-*.svg`) and `✦` (`ui.Logo`) in the terminal. Raster images (social card, icons, and the README's banner, diagrams and chart from `tools/brand/readme/` into `docs/assets/readme/`) come from `tools/brand/render.sh` (headless Chrome; it writes the site images into a sibling checkout, `SITE=` overrides); re-run it after changing the mark or a README source. A README fact that a diagram shows (e.g. network modes, launch steps) must be changed in its source too.
- `docs/` — `FEASIBILITY.md` (why Lima, measurements), `ARCHITECTURE.md`, `SECURITY.md`, `FEATURES.md` (**generated**: `make docs` after any command/config change — `TestFeaturesCatalogUpToDate` fails otherwise; one-line descriptions live in `internal/cli/docs.go`). `llms.txt` at the root points AI assistants at these.

## Conventions

- Changing anything that ends up in the Lima template (mounts, provisioning, resources) changes the **template hash**; existing boxes then show as drifted and need `loosebox rebuild`. That is intended — mention it in the changelog.
- Secrets: never put values on a command line or in logs. Forwarding goes through `LOOSEBOX_FWD_*` env + SSH `SendEnv`; the guest `AcceptEnv` list is in `base.sh`. Audit entries carry variable *names* only.
- Adding an agent: new package under `internal/agent/<name>`, implement the interface, `agent.Register` in `init()`, blank import in `main.go`, add a test like `claude_test.go`. Do not special-case agents elsewhere.
- Refuse dangerous mounts/paths in `internal/policy` (`ExtraMount`, `ProjectPath`, `ProvisionPath`); add to the list rather than loosening it. Adding a config key requires a trust class in `policy.trustTable` (a test enforces this).
- Box names must fit Lima's UNIX socket path (`paths.MaxBoxNameLen`). Do not lengthen the default `~/.loosebox` layout.
- Guest scripts must not use `curl | bash` except the agent vendor's own installer; download + checksum-verify instead (see `toolchain-node.sh`).
- Keep `changelog/unreleased.md` (Keep a Changelog format) current; one file per release under `changelog/`, `CHANGELOG.md` is only the index. The release workflow publishes `changelog/<version>.md` as the GitHub release notes, so never write "see CHANGELOG.md" — each release is self-contained. Releases are annotated git tags `vX.Y.Z` pushed to `main`.
- Work items: **every change starts as a GitHub issue** (open one if none exists) and the commit or PR carries `Fixes #N` so GitHub closes it on merge. Status flows through labels: `status: triage` → `accepted` → `in progress` (or `deferred`/`blocked`); releases group under milestones. Exempt: Dependabot bumps and pure typo fixes.
- **`main` only moves by pull request with every CI check green** (protect-main ruleset: PR required + the seven ci.yml checks, including `e2e`: real boxes on a Linux KVM runner, ~9 min). Direct pushes are refused, so a `Fixes #N` issue can never be closed by a broken build. Flow: branch → PR → `gh pr merge --auto --squash`.
- Error messages tell the user the next command to run (`loosebox logs <box>`, `loosebox rebuild`).

## Release checklist

1. `git mv changelog/unreleased.md changelog/X.Y.Z.md`, set its heading to `# X.Y.Z — YYYY-MM-DD`, add a row to `CHANGELOG.md`, recreate an empty `changelog/unreleased.md`.
2. Bump `tag` in `Formula/loosebox.rb` **and** push the identical file to the tap repo
   `https://github.com/loosebox/homebrew-tap` (Formula/loosebox.rb).
3. `make security test build && bin/loosebox version`, then `make e2e` on a Mac (real boxes, ~4 min; `scripts/e2e.sh`). CI's `e2e` job covers the Linux host path; only a Mac covers vz + virtiofs.
4. Merge the release PR (main cannot be pushed directly), then tag the merge commit:
   `git pull && git tag -a vX.Y.Z -m "..." && git push origin vX.Y.Z`.
5. CI does the rest on the tag (`.github/workflows/release.yml`): verify → build + sign → GitHub release
   with `changelog/X.Y.Z.md` as the notes and the binaries, `SHA256SUMS` and `SHA256SUMS.minisig` attached.
   Manual fallback: `make dist`, sign with `go run ./tools/sign -sign dist/SHA256SUMS`, then
   `gh release create vX.Y.Z dist/* --notes-file changelog/X.Y.Z.md`.

## Facts that cost time to rediscover

- Tests that set `LOOSEBOX_HOME` must use a **short** directory (`os.MkdirTemp("/tmp", …)`, not
  `t.TempDir()`): LIMA_HOME feeds a UNIX socket path capped at 104 bytes and `paths` refuses long ones.
- The idle sweep runs on launch, in the dashboard and via `gc` — **never from `list`** (a supervisor
  polls it). A session is registered *before* the box boots (`SessionStart` with a nil Meta is adopted by
  `Create`), so a booting box is never idle; keep that ordering when touching `launch`/`ensureRunning`.
- `~/.loosebox/projects/<box>.toml` is keyed on the **effective** box name (`--box`, `name =`, else
  derived) — `loadConfig(project, boxName)`; pass the box's real name for existing boxes.
- `profile = "strict"` intentionally drops `forward_env`; the launcher must warn and `config` must show
  the suppression. `keychain_env` errors are typed (`ErrKeychainNotFound` / `NoInteraction` /
  `Denied`, `security` exit 44/36/51) — use `box.KeychainRemedy`, never a generic "add one".
- Release signing: `tools/sign` (pure Go minisign). Secret = one base64 line in the GitHub Actions secret
  `CORRAL_MINISIGN_KEY` (pre-rename name); public key `release/minisign.pub`. A tag build without the key fails by
  design. Never regenerate the key pair (`-gen` refuses if the .pub exists).
- Live checks that need a real box: use a scratch project under the session scratchpad with `--box`,
  `LOOSEBOX_PLAIN=1`, and `delete --yes` afterwards. To test exit 69, `loosebox stop <box>` from a
  second shell while `run -- sleep 120` is attached.
