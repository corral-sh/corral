# Unreleased

**Upgrading:** —

### Added

### Changed

### Fixed

- After `corral upgrade` of a release binary, the Lima note says which case applies: a Lima Corral
  installed follows the new tested release at the next launch; any other Lima is yours to upgrade
  (#109).
- `corral info` for a box that isn't created no longer shows an "ok" drift badge or an empty Sessions
  section; it says the first launch builds the box with the configuration shown (#111).
- `corral delete` says the box's settings file (`~/.corral/projects/<box>.toml`) is kept along with
  the project and the agent login (#111).

### Security

- Built with Go 1.26.12, which fixes three `net/http` advisories in code Corral uses, mainly the egress
  broker: GO-2026-7049, GO-2026-7051 and GO-2026-7052 (#118).
