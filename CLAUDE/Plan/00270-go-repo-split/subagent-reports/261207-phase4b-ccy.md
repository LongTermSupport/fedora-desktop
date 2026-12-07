# Plan 00270 Phase 4 (ccy), second seat: Task 4.2, the ccy release workflow

Follows [261207-phase4-ccy.md](261207-phase4-ccy.md).

## 1. fedora-desktop CI on `ci/plan270-phase4`

QA run 47891302596 at the merge `709e53b65` is green. Every job passed: QA diff go, rest and
helpers, the QA verdict, and gitleaks. actions-qa-ci was skipped by its scope. **`709e53b65` is
the sha to land on F44.** This report's commit sits on top of it and changes only this file, so
it was not pushed to `ci/plan270-phase4`.

## 2. Task 4.2 in lts-agentic-ccy

Commit `6a4d45c` was pushed to `ci/release-workflow` over SSH, because the https remote has no
credentials. Both runs on that branch passed: CI run 47892078370 (go-qa on amd64 and arm64, the
cross build, and actions-qa-ci, which judged the new workflow) and Public safety. Then
`main` was fast-forwarded from `87c4333` to `6a4d45c`.

The branch `ci/release-workflow` is still on the remote. The destructive-git guard could not
check that the delete was safe, because the push used a URL, not a remote with a known default
branch. It is merged and safe to delete.

`.github/workflows/release.yml`:

- Trigger: a push of a tag `vX.Y.Z` only (the same pattern `ci.yml` uses). No schedule, no
  manual run, no matrix: one job on `ubuntu-24.04` cross-builds both architectures in a loop.
  `concurrency` per tag with `cancel-in-progress: true`; `timeout-minutes: 20`. Nothing is
  published before the last step, so a cancelled run leaves nothing half made.
- Checks first that the tagged commit is on `main` and that a `ci.yml` run passed on it (ccy's
  own Plan 00001 Task 3.1 asks for both). It reads the unfiltered run listing, as fedora-desktop's
  release does, because the listing filtered by commit lags.
- Builds every directory under `cmd/` with `CGO_ENABLED=0 -trimpath -buildvcs=false` and
  `-X .../version.release=<tag>`, for linux/amd64 and linux/arm64, as `<cmd>-linux-<arch>`. An
  empty `cmd/` fails the run.
- Packs `ccy-<version>.tar.gz` of `files/` and `docs/`, where `<version>` is the tag without
  its `v`. Owner, group, mtime and order are fixed, so the checksum depends on the content only.
- Writes `sha256sums.txt`, signs it with `ssh-keygen -Y sign -n file` into
  `sha256sums.txt.sig`, and verifies the signature against the public half derived from the
  key. This is the same key handling as fedora-desktop's `.github/actions/release-key`: an
  unencrypted SSH key in a secret, the public half derived and never configured, and a missing
  key is a failure, not a skip. That action's git and push setup is left out, because this
  workflow neither commits nor pushes.
- Publishes a GitHub release for the tag carrying every file.

**Secret a human must set:** the repository secret `RELEASE_SIGNING_KEY` on
lts-agentic-ccy, an unencrypted OpenSSH private key. Its public half is the key installers
verify `sha256sums.txt.sig` with. Nothing was created, read or set.

Checked locally: `shellcheck` over every `run:` block, clean. actions-qa v0.3.0 could not be
built here, because it needs go 1.27 and the container has go 1.26.11 with `GOTOOLCHAIN=local`.
The branch's CI `actions-qa-ci` job judged the workflow and passed.

Not done, and why:

- **Dry run.** ccy's Task 3.1 acceptance asks for a dry run on a `ci/` branch. The brief says
  tag push only, and there is nothing to build until the import brings `cmd/`, `files/` and
  `docs/`. The first real run is the `v0.1.0` tag (ccy Task 3.3).
- **`ccyteamstest` and `difftest` stages.** These wait for the import. The code they test
  (`internal/teams/...`, `cmd/claude-yolo/...`, `internal/ccylaunch/difftest`) is not in the
  ccy repository yet. ccy's Plan 00001 Task 2.4 already says the stages land in the same commit
  as that code. The model is fedora-desktop `src-go/qa/go-qa.toml`'s tagged project-rules stage.

## 3. The real import is waiting

The import has not been run. `extract.bash ccy` without `--check` waits for two things: teamchat
`v0.1.0`, because the teamchat repository has no code yet, and `go-import-rewrite` landing on F44
(it is on `origin/ci/plan270-phase2`). Steps 2 to 6 of the first seat's "Not done" list stand
as written.

## Fault met (Dogfood)

`secret_file_guard` refused a Write of the workflow while the build step held
`(cd "$out" && sha256sum ...)`: "placing a directory it moves to ... raised an error". This is
the same class as hooks-daemon issue 474, where a path built from a variable in `git -C` or
`tar --directory` is denied although the guidance says it is allowed with an advisory. This
case is `cd "$VAR"` inside file content written by Write. The workaround is a separate step
with `working-directory:`. This seat did not comment on 474. The coordinator should add `cd` to
the issue.
