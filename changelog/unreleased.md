# Unreleased

**Upgrading:** —

### Added

- Linux hosts, part 1 (#75): on Linux a box runs on QEMU/KVM with the project mounted over 9p
  (macOS keeps Apple Virtualization and virtiofs, and macOS templates are unchanged). `corral doctor`
  checks Linux hosts: `/dev/kvm` must be readable and writable by you, and `qemu-system-*` and
  `qemu-img` must be on your PATH, with the fix for each named. `rosetta = true` is refused on Linux
  with the reason. Linux support is experimental and not released yet; it ships as a whole in 0.11.0.

### Changed

- The brand reaches GitHub (#72): `tools/brand/render.sh` also renders the org avatar and the repository's
  social preview into `docs/assets/github/`, with upload steps (GitHub has no API for either).
- README redesigned in the new brand (#81): a banner, badges, an animated terminal demo, a boundary
  diagram and a lifecycle diagram (replacing the two Mermaid charts), a benchmark chart and an icon grid
  of features. The reference is reordered (guest controls, repository trust and toolchains now have
  their own sections) and the comparison table is shorter per cell. The images are rendered from
  `tools/brand/readme/` by `tools/brand/render.sh`, so they can be regenerated.

### Fixed

- `make e2e`'s "broker process gone after stop" check failed on Linux hosts even when no broker was
  left (#76). procps `pgrep -f` matched the check's own `bash -c`, whose arguments contain the pattern;
  BSD `pgrep` on macOS skips its ancestors, so the Mac never saw this. The broker itself was fine.
- `corral doctor`'s free-disk check now runs `df -P -k`, which GNU `df` also understands; with
  `df -g` the check was silently skipped off macOS.

### Security
