# Plan 00270 Phase 2 (kit): seat report

## What was found

- The kit repository already held Tasks 2.2 and 2.3, done by an earlier seat: import `7e8e2e0`
  of fedora-desktop `a588f2e9e` (on F44), the go/ast rewrite `8a1918f`, CI green with branch
  protection, `v0.1.0` signed on `ee63ff3` and resolving through the module proxy. That import
  ran before the freeze gate was on F44, so `extract.bash` was not its route and was not re-run
  (the clone already holds every kit path; the script makes the initial import only).
- One kit file changed in fedora-desktop after the import: `src-go/internal/ttyecho/ttyecho_test.go`
  (`1c7a3d7d6`, EINTR retry in two test selects). Test only, so `v0.1.0`'s library code is what
  F44 holds.

## What was done

### fedora-desktop

1. Merged the tooling branch `plan270-phase2-tooling` (freeze gate, go-import-rewrite) cleanly.
2. Task 2.1: the 21 kit rows in `src-go/extracted-trees.tsv`; red proof
   `qa-extracted-trees --files src-go/internal/execx/exec.go` exits 1 naming the kit.
   Commit `565851726`, pushed to `ci/plan270-phase2` (seeded at F44 `bf5273141`).
3. Task 2.5: `require` kit `v0.1.0`, `go mod vendor`, allowlist row, 1047 files rewritten by
   go-import-rewrite with the kit trees skipped. Two tool changes it needed:
   - go-import-rewrite `--skip DIR` (the freeze gate refuses any edit of a kit tree);
   - the project rules matched kit owners only by the `/internal/<pkg>` suffix, so every rule
     naming a kit package would have stopped seeing calls into the kit module. `ownedBy` now
     maps a kit owner to its kit-module home (`kitHomes`, held to the groupKit rows by a test),
     and four matchers that compared path strings directly use `ownedBy`/`ownedByTree`.
   - `image-source-paths` regenerated (the ccy image builds from the vendored kit); CCY
     3.124.704, container 2.84.704, changelog entry.

### lts-agentic-go-kit

- Task 2.4: `HANDOVER.md` completed (source sha, initial commit, 21-row path table, the
  history commands checked in a fedora-desktop clone); the ttyecho EINTR test fix carried
  over; its Plan 00001 Tasks 2.1 and 2.8 ticked. CI green on `ci/handover`, `main`
  fast-forwarded to `6d9fdec`, branch deleted. No new tag: the change is test and docs only.

## Commits (fedora-desktop, work branch `agent-ac64067f9812e15f2-1b90a09b`)

- `a69f6e10e` merge of the tooling branch; `565851726` Task 2.1 (step 1, on
  `ci/plan270-phase2`).
- `d4bb82c51` Task 2.5; `98a5f41e4` a gitleaks false positive (`internal/ui/esckey` beside
  "key" in the rules test) allowed for that value and file in `.gitleaks.toml`, the test moved
  to `ui/pathinput`.

Local proof before push: `go build ./...`, `go vet ./...` and `go test ./...` over all of
src-go green; `qa/rules` tests and golangci-lint green; `qa-go-deps.bash` green (vendor in
sync); the freeze gate over the 1062-file diff reports no frozen tree touched; the pre-commit
CCY gates accepted both bumps.

## State and what remains

- Step 1 (`565851726`) and Task 2.5 (`98a5f41e4`) go to `ci/plan270-phase2` one after the
  other: a push there cancels the run in progress (`cancel-in-progress` on non-F refs), so
  2.5 is pushed only once step 1's run is green. The coordinator lands each green sha on F44.
  At handoff, step 1's run 47882972548 was green on gitleaks, helpers and rest, with the Go
  diff job still running. A background watcher pushes `65f62c004` (2.5 plus this report) to
  `ci/plan270-phase2` only if that run ends green; check with
  `git ls-remote origin refs/heads/ci/plan270-phase2`, and push it by hand if it is not
  there once step 1 is green.
- Task 2.6 is not started: it waits for 2.5 green on CI. It must also drop the 21 `groupKit`
  rows of `repoGroups` (`TestRepoGroupRowsExist` requires the directories), and with them
  `extract.bash`'s KIT_UNITS check, and the src-go/CLAUDE.md lines that list the kit packages
  as this module's. `kitHomes` is already anchored to the freeze table, which keeps its rows.
- Kit repository: a GitHub release with checksums waits on its release workflow (its Plan
  00001 Task 3.1); `kitinfo` is still to be deleted there (its Task 2.3).
- Dogfood: the pre-commit sensitive-pattern scan took over 300 s on the 1121-file commit
  (filed as issue #574); the brief's 300 s commit timeout was raised to 1500 s for that commit.
- The kit clone was given an SSH push URL (`git remote set-url --push`), because its https
  origin has no credential helper here; `extract.bash` checks only the fetch URL.
