## 21:52 · blocker · — — Task 4.3: ccy v0.1.0 verifies but cannot be pinned

Task 4.3 stopped before any play changed. The ccy `v0.1.0` release was downloaded and verified:
`sha256sum --check sha256sums.txt` passes for all 33 assets, the tag object is a verified
signed tag on `05a0ca8`, and `ssh-keygen -Y verify -f release-signers -I release -n file` (the
`release-signers` file at the tag) reports a good signature.

Three defects stop the pin, filed as lts-agentic-ccy issue 156:

- `release.yml` links only `version.release`, so the released `claude-yolo` front has an empty
  `main.Version`. With the tarball's bash launcher and `lib/` beside it, `-v` and `--help` both
  refuse ("built without its version"); `--version` prints `v0.1.0`. An installed ccy would lose
  `-v` and `--help` (ccy Plan 00001 Task 3.2, still open).
- The tarball has no `VERSION` file; the launcher still carries `CCY_VERSION="3.124.711"`.
- The tarball's `Dockerfile` builds the image's Go tools from a fedora-desktop commit
  (`CCY_SOURCE_COMMIT`), so the image cannot be built once this repository's ccy tree is deleted.

`scripts/test-ccy-info-flags.bash` was left as it is: it builds the front from this checkout's
`src-go`, whose `--version` still prints `ccy version V`. Its expectations change when the test
runs the pinned release's front, which is part of the install change, after the patch release.
