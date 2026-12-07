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
  `go build ./...` and `go vet ./...` pass. `go test -race ./...` fails in 6 packages, every one
  a test that reads fedora-desktop's layout by path or by a string, which the AST rewrite cannot
  see (the teamchat repository's Plan 00001 Task 2.3, fixed there after the import):
  - `internal/failpoint` TestAReleaseBuildHoldsNoPointName: builds `cmd/teamchat` by a relative
    path one directory deeper than it now is.
  - `internal/member/keeper` TestNoNetwork: names its own package as a string,
    `.../internal/teamchat/member/keeper`.
  - `internal/member/kit`: four tests read `files/opt/claude-yolo/optional/teamchat/...` (now
    `plugin/`), the image kit files and the agent-text corpus at fedora-desktop paths.
  - `internal/v1names` TestEveryUnitTextSourceIsJudged: walks from the old `internal/teamchat`
    root, so the `unitfiles` package (now public, at the module root) is not reached.
  - `paths`: four separation tests read `src-go/qa/teamchatseparate/v1-names.txt`, fedora-desktop
    gate data that does not move.
    The other packages pass.
- `go mod tidy` there takes the newest goldmark, dbus, x/text and x/sys; the real import should
  pin the versions fedora-desktop's `src-go/go.mod` holds.

### CI

`ci/plan270-phase3-2` was pushed at F44's tip `f7854426e`, then at `234305fec`; GitHub started
no run for either push, and the report commit `4c2686df2` is documentation only, which the
workflow's path filter skips. So the QA workflow was started by hand on the branch
(`workflow_dispatch`, which runs the full suite, C13): run 47900309400 on `4c2686df2`, which
sat queued for over half an hour.

A local `qa-changed --base origin/F44` meanwhile failed two checks, neither from this seat's
change: `unit-tests` (two `self_update` tests naming `src-go/internal/ui`, which Phase 2 moved
to the kit; Phase 2 has since fixed them in `69611ff4b`) and `go` (go-qa could not install its
pinned ast-grep 0.50.0: "release archives are pinned for linux/amd64 only, not linux/arm64", so
go-qa cannot run on an arm64 container at all; a go-qa-ci fault, for the coordinator to log).
Phase 2's branch was merged again (`d7a244add`, at `0eed1f185`) for the fix.

**Detector fixtures still prove their refusal** (the coordinator's check): two of the 13 values
feed teamchat's own secret detector, and both are built at run time from parts. With the
detector broken they go red, and they are green again once it is restored. With the slack
pattern narrowed to `xox[aposr]-`, `proto` TestSecretShapes fails
(`SecretShape("xoxb-0000000000") = "", false; want "slack-token"`). With the own-token check
disabled, `engine` TestN3dD28SayReadsItsText fails ("the own token ... want secret"). The other
11 are keys and tokens whose tests check a value is passed on and never printed, which holds
for any distinct value.

**Green**: run 47905746064 on `9dd09a206` (a push to `ci/plan270-phase3-2`, diff mode): gitleaks,
QA (diff, go), QA (diff, helpers), QA (diff, rest) and QA (diff) all passed. `9dd09a206`
contains `origin/F44` at `f7854426e`. It carries Phase 2's branch, so it lands after Phase 2 or
with it. This report's last commit, on top of it, is documentation only.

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
