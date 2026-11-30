# Unreleased

**Upgrading:** —

### Added

- Linux hosts, part 1 (#75): on Linux a box runs on QEMU/KVM with the project mounted over 9p
  (macOS keeps Apple Virtualization and virtiofs, and macOS templates are unchanged). `corral doctor`
  checks Linux hosts: `/dev/kvm` must be readable and writable by you, and `qemu-system-*` and
  `qemu-img` must be on your PATH, with the fix for each named. `rosetta = true` is refused on Linux
  with the reason. Linux support is experimental and not released yet; it ships as a whole in 0.11.0.
- Linux hosts, part 2 (#78): copy-on-write golden clones. Once a golden image is built, its disk moves
  to a read-only base in `~/.corral/goldens/`, and every box cloned from it is a thin qcow2 overlay
  holding only its own changes. Before this, each clone was a full copy (the spike measured 6.2 GB for a
  golden and two boxes, and 29 s per new box). Snapshots copy only that overlay, and btrfs and XFS
  reflink it. A base is removed once no box, golden or snapshot backs onto it, so `golden prune` never
  breaks a box cloned from it. macOS is unchanged (APFS clones were already copy-on-write).
- Linux hosts, part 3 (#79): release binaries for `linux-amd64` and `linux-arm64`, listed in the signed
  `SHA256SUMS` like the macOS ones. The Homebrew formula works on Homebrew for Linux (its macOS version
  requirement now applies only on macOS, and on Linux its caveats name the KVM and QEMU setup).
  `install.sh` has a Linux path: it checks KVM and QEMU (with apt and dnf hints), and without Homebrew
  it installs Lima from its GitHub release, at the tested version and checksum-verified, into
  `~/.local`. `keychain_env` on Linux refuses with the fix (export the variable or use `env_file`)
  instead of a macOS `security` command.

### Changed

- CI boots real boxes (#77): a new `e2e` job runs `make e2e` on an Ubuntu runner with KVM, on the Linux
  host path (Lima at the tested release, checksum-verified, plus QEMU), for every pull request. Before
  this, real boxes were only tested by hand on a Mac. The e2e mount check now expects the host's
  filesystem (virtiofs on macOS, 9p on Linux).
- Linux everywhere it belongs (#80). The tagline is now "Your agent, unleashed. Your machine,
  untouched." (CLI banner, `--help`, site, README banner, social card). CLI messages say "the host"
  where they said "the Mac". The README has a Linux (experimental) install section, a macOS-vs-Linux
  table, a badge, and positioning against native Linux sandboxes. The site, `llms.txt`,
  ARCHITECTURE, SECURITY, CONTRIBUTING, the bug-report template and the diagrams are updated, and
  FEASIBILITY records the Linux spike's measurements. The images are re-rendered.

- The brand reaches GitHub (#72): `tools/brand/render.sh` also renders the org avatar and the repository's
  social preview into `docs/assets/github/`, with upload steps (GitHub has no API for either).
- README redesigned in the new brand (#81): a banner, badges, an animated terminal demo, a boundary
  diagram and a lifecycle diagram (replacing the two Mermaid charts), a benchmark chart and an icon grid
  of features. The reference is reordered (guest controls, repository trust and toolchains now have
  their own sections) and the comparison table is shorter per cell. The images are rendered from
  `tools/brand/readme/` by `tools/brand/render.sh`, so they can be regenerated.

### Fixed

- macOS: a box's host memory read as 0 when `CORRAL_HOME` sits behind a symlink (e.g. under `/tmp`,
  which is `/private/tmp`), because `lsof` reports resolved paths (#93). Admission, `list` and the
  dashboard then saw no memory for that box. The default `~/.corral` was not affected.

- Linux hosts measure each box's memory (#89): the QEMU process's resident memory feeds `memory_reserve`
  admission, `list` / `list --json` (`HostMem`) and the dashboard, as `footprint(1)` does on macOS.
  Without it, admission on Linux counted running boxes as using no memory.

- `install.sh` is executable again (it was committed without the bit). `./install.sh`, as the README
  says, and `corral upgrade` from a source checkout both failed with "permission denied".

- `make e2e`'s "broker process gone after stop" check failed on Linux hosts even when no broker was
  left (#76). procps `pgrep -f` matched the check's own `bash -c`, whose arguments contain the pattern;
  BSD `pgrep` on macOS skips its ancestors, so the Mac never saw this. The broker itself was fine.
- `corral doctor`'s free-disk check now runs `df -P -k`, which GNU `df` also understands; with
  `df -g` the check was silently skipped off macOS.

### Security
