# Unreleased

**Upgrading:** Corral is now **Loosebox**. **Rebuild every box**: the paths and services inside it have new names.

### Added

- **Coming from Corral** (#124): the first command copies your settings and agent logins from
  `~/.corral` to `~/.loosebox`. Boxes are built again. `~/.corral` is left as it is, because it may also
  hold another product's data. `.corral.toml`, `CORRAL_PLAIN`, `CORRAL_VERBOSE` and `CORRAL_LIMACTL`
  still work for now, with a warning.

### Changed

- **Corral is renamed to Loosebox** (#123). Another macOS developer tool is also called Corral, with the
  same `corral` command and the same `~/.corral` folder. The command is now `loosebox`, settings live
  in `~/.loosebox`, the repository file is `.loosebox.toml`, and environment variables start with
  `LOOSEBOX_`. Releases are signed with the same key as before.

### Fixed

### Security
