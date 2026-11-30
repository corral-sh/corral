# Unreleased

**Upgrading:** —

### Added

- `corral upgrade` upgrades a release-binary install (#99). Before, it knew only Homebrew and source
  checkouts, so a downloaded `corral-<os>-<arch>` could never be upgraded. Now it fetches the latest
  release, verifies `SHA256SUMS` against the minisign key built into corral and the binary against
  `SHA256SUMS`, checks that the new binary runs, then swaps it in place. It refuses on any mismatch and
  checks that the directory is writable before downloading. `--check` only reports whether a newer
  release exists, and `--force` reinstalls. Binaries of 0.11.0 and earlier do not have this yet:
  download 0.12.0 by hand once.

### Changed

- Examples, `corral setup` prompts and the config template use neutral variable names (`MY_TOKEN`,
  `DEPLOY_TOKEN`) instead of `GITLAB_TOKEN`, and the `api_brokers` walkthrough uses a generic API
  (`api.example.com`, route `review`) instead of GitLab and Jira (#97). Docs and prompts only.

### Fixed

- `corral version` reports the real version for `go install …@vX.Y.Z` builds, and the commit and date
  for builds from a checkout, from Go's build info (#102). It said `dev`. The README lists `go install`
  as an install route.

### Security
