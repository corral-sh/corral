# Unreleased

**Upgrading:** —

### Added

### Changed

- The brand reaches GitHub (#72): `tools/brand/render.sh` also renders the org avatar and the repository's
  social preview into `docs/assets/github/`, with upload steps (GitHub has no API for either).
- README redesigned in the new brand (#81): a banner, badges, an animated terminal demo, a boundary
  diagram and a lifecycle diagram (replacing the two Mermaid charts), a benchmark chart and an icon grid
  of features. The reference is reordered (guest controls, repository trust and toolchains now have
  their own sections) and the comparison table is shorter per cell. The images are rendered from
  `tools/brand/readme/` by `tools/brand/render.sh`, so they can be regenerated.

### Fixed

### Security
