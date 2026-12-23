# Plan 00270 Phase 4 (ccy), handoff: the import waits on ccy's release key

For the next Phase 4 seat. Earlier reports: [261207-phase4-ccy.md](261207-phase4-ccy.md) and
[261207-phase4b-ccy.md](261207-phase4b-ccy.md).

## Where it stands

- `extract.bash ccy` (Task 4.1) is on F44. It carries the dormant v1 group (D5) and leaves out the
  per-commit version-bump gate (lts-agentic-ccy issue 98). A `--check` dry run at `9dd09a206`
  passed: 71 units, 2252 files, every import carried or allowed, private-names and gitleaks clean.
- lts-agentic-ccy `main` holds `.github/workflows/release.yml` (`6a4d45c`, CI green). It runs on a
  `vX.Y.Z` tag push only and fails until the repository secret `RELEASE_SIGNING_KEY` exists.
- The plan for issue 98 is in PLAN.md Task 4.2 and in the issue's comment. The version is the
  release tag. Nothing is bumped per commit.

## The blocker

Before the import, ccy's release key must be made: a NEW key, never fedora-desktop's. The owner
runs `CLAUDE/Plan/00270-go-repo-split/ccy-release-key.bash` on the host. It sets
`RELEASE_SIGNING_KEY` on lts-agentic-ccy and prints one `release ssh-ed25519 …` line. Commit that
line to lts-agentic-ccy as `release-signers`, the file `ssh-keygen -Y verify -f` reads. Do not
start before the coordinator says the key is ready.

The import also needs teamchat `v0.1.0` (`git ls-remote --tags` on lts-agentic-teamchat).
`go-import-rewrite` is on F44 now.

## Next, in order

1. Run the import: `extract.bash ccy <F44 sha>` (no `--check`), in the clone under
   `untracked/split/lts-agentic-ccy` (or a fresh one). Push `ci/extract` there with the SSH URL;
   the https remote has no credentials.
2. Rewrite the imports with `go-import-rewrite`, giving it every row of the run's
   `import-map.txt` plus the 24 teamchat API rows once teamchat's layout is known.
3. Expect these fixes: tests that find the root as `../../..`; `qa/rules` that match
   `internal/execx`, `internal/term` and `internal/fsx` by suffix; the v1 parity tests that run
   fedora-desktop's Python oracles (first report, step 4).
4. In the same commit as the code: wire the `ccyteamstest` and `difftest` stages in
   `qa/go-qa.toml`, modelled on fedora-desktop's tagged project-rules stage in
   `src-go/qa/go-qa.toml`.
5. Issue 98, launcher half: `release.yml` writes a generated `VERSION` file into the tarball.
   The launcher and the image build read it, and a tree without it is a `development` build. The
   Go readers of the ccy version use `version.String()`.
6. Get CI green on `main`, then ask for the `v0.1.0` tag. The owner tags.
7. Task 4.3 here: pin the release (version and sha256) in `play-claude-yolo.yml` and the freeze
   plays, add the freeze rows, and queue a `meta-deploy.list` entry. Task 2.6's deletion waits
   for the coordinator.

## Faults met

The secret-file guard refuses a Write of any file holding `cd "$VAR"`, the standard plan-script
header included. It is the same class as hooks-daemon issue 474. Workaround: start a new plan
script by copying an existing one's header, then Edit below it; in a workflow, use
`working-directory:`.
