# Plan 00270 Phase 3 (teamchat), second seat: what is done, and what still blocks the import

Picks up from [261207-phase3-teamchat.md](261207-phase3-teamchat.md).

## fedora-desktop

- **Phase 2 merged in** (`c0627bf5e`, Phase 2's branch at `e16fc3035`, carrying the freeze-gate
  test fix `2ae4735f9`), then `origin/F44` (`234305fec`, F44 at `f7854426e`). Phase 2 had made
  `extract.bash` take `kit` and `ccy` on a new shape (UNITS pairs, an import map); the two
  versions conflicted, so the merge took Phase 2's and the teamchat group was written again on
  it (`f46147c83`).
- **extract.bash teamchat** (`f46147c83`): every Go package of the four `groupTeamchat` units
  is a unit at its LAYOUT.md place (the 24 `teamchatAPI` packages at the module root, the rest
  under `internal/`, `installplay` left here); files are placed one by one at their longest
  unit, so a package's `testdata` goes with it and a nested package to its own place; the
  commands go to `cmd/`, the plugin tree to `plugin/`, each `docs/teamchat-*.md` (none yet) to
  its own path. The import map now carries the kit units for every group but the kit. The
  freeze-gate rows (45) are written to the run folder.
- **v1, as the coordinator decided**: the v1 refusal is gone; `migrate/v1`, `v1names` and the v1
  fakehs test move as dormant code. The owner's words are recorded in PLAN.md Task 3.1:
  "for now we skip removal and just "deactivate"". No v1 code was deleted.
- **gitleaks, changed from the brief**: lts-agentic-teamchat's required check "public-safety /
  Secret scan (gitleaks)" runs go-qa-ci's `scripts/secret-scan.sh` (at the pinned `10c4a84`),
  which exits 2 on any tracked `.gitleaks.toml` or `.gitleaksignore` ("No suppression route").
  An allowlist there would turn the required check red. So the 13 fake values in 9 teamchat test
  files were rewritten so the default rules do not fire (`e8403c46d`): low-entropy keys
  (`0a0a0a0a0a0a0a0a`, and `0A0A...` for the upper-case refusal), low-entropy `tok-` values, the
  `syt_` and `xoxb-` samples joined from parts as `proto`'s other samples are. The tests of the
  six packages pass under `-race`, golangci-lint is clean. fedora-desktop's 5 teamchat
  allowlists are gone, so the default rules judge these files here too. extract.bash scans with
  no configuration and refuses one in the tree. The coordinator was told before the change.
- PLAN.md: Task 3.1 status, the v1 decision, the gitleaks route, and the release key as an
  external dependency (Task 3.2).

### Proof

- `extract.bash teamchat <branch commit> --check` from a scratch copy whose base ref is this
  branch (the script refuses a commit not on F44): every leg green. 91 units, 1181 files, 2639
  import paths all carried or allowed, private names 1181 files against 27 terms with 0
  findings, gitleaks no leaks, 45 freeze rows, an import map of 111 rows.
- A trial import, the same copy writing to a scratch clone (never pushed): the signed import
  commit made; `go-import-rewrite` with the map rewrote 730 files and left no
  `fedora-desktop/src-go` import; with `lts-agentic-go-kit v0.1.0` required, `go mod tidy`,
  `go build ./...` and `go vet ./...` pass. The trial's `go test -race ./...` is recorded below
  once it ends.
- `go mod tidy` there takes the newest goldmark, dbus, x/text and x/sys; the real import should
  pin the versions fedora-desktop's `src-go/go.mod` holds.

### CI

`ci/plan270-phase3-2` was pushed at F44's tip `f7854426e`, then at `234305fec`. Its run is
recorded here once it ends.

## lts-agentic-teamchat

Nothing pushed by this seat. The import cannot be made yet: extract.bash takes a source commit
on F44, and that commit must carry Phase 2 (the kit imports rewritten to the kit module, the
freeze gate). Phase 2 is not on F44 (checked at `f7854426e`). Once Phase 2 and this branch have
landed, the import is: `extract.bash teamchat <F44 sha>`, push `ci/import`, then the rewrite
with the run's import map, `go.mod` requiring kit `v0.1.0` at fedora-desktop's dependency
versions, and the freeze rows from the run folder committed in fedora-desktop.

Not done, by the plan's own order: Task 3.3 (fedora-desktop on the pinned release) needs a
release, and `v0.1.0` needs the import, its CI green on `main`, a review, and the release key.

## Still blocked

1. Phase 2 landing on F44 (the coordinator's queue), then this branch.
2. The release environment and `RELEASE_SIGNING_KEY` on lts-agentic-teamchat: an external
   dependency, routed by the coordinator; no key or secret was made here.

## Tooling faults met (dogfooding)

- secret_file_guard denied two `Bash` commands naming no protected path: a `cd $W` on a
  variable, and a bash parameter substitution with `\/` and `\$\{` escapes ("the scan stopped").
  Commented on the existing issue, as asked:
  [hooks-daemon issue 474](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon/issues/474#issuecomment-7493384327).
- project_containment resolved `../untracked/scratch/x` (relative, from `src-go/`) against the
  session's primary directory, not the command's `cd`, and denied it as outside the repository;
  absolute paths pass. Not yet logged; for the coordinator to file.
- The first push of this branch to `ci/plan270-phase3-2` (F44 tip, then this commit) started no
  CI run on GitHub for several minutes (none listed by the runs API). The commit of this report was pushed
  after it.
