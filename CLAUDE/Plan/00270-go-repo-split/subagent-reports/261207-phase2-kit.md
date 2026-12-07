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

## State and what remains

See the closing section, written when the CI verdicts were in.
