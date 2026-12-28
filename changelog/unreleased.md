# Unreleased

**Upgrading:** —

### Added

### Changed

- **New logo** (#131): an L that closes into a box around the spark. The round fence was drawn for Corral.

### Fixed

- **"Run `/login`" is only shown when you need to log in** (#133). It used to appear for every new box, even with a login already stored.

### Security

- **Signature library updated** (#135): `aead.dev/minisign` 0.4.0. The release key and existing signatures are unchanged, and the tests now also check a real published release.
