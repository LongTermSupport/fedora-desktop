# QA review: Plan 00269 part (e), e45e33ce2..90077b9cc

Reviewer: the qa-reviewer agent (read-only); saved by the worker.

**Verdict**: FIX-BEFORE-MERGE

## Should fix

1. **The detector does not block in diff mode for most commands.** CI's `--changed` run tests
   only the changed packages and their importers. `go list -test -deps ./internal/helpcheck`
   shows it imports none of `cmd/*` or several internal packages
   (`wsi`, `wsimedia`, `chatclientinfo`, `checkoutgate`, `metadeploy`, `promptfetch`,
   `fetchage`, `tlstrust`). So the diff gate never runs helpcheck when one of those regresses,
   or when a new `cmd/` directory is added. Fix: a `[[stage]]` in `src-go/qa/go-qa.toml`
   without `when = "full"` that runs the test.
2. **A local run can reuse a stale pass from Go's test cache.** The test builds the commands in
   a child `go build`; Go's test cache does not track files a child reads.
3. **Count error in the plan.** PLAN.md part (e) said "Four commands are not held" and listed
   five. All five reasons check out.

## Nits

- The "nothing written" check walks only the sandbox; writes to `/tmp` or the `RootDir` build
  path would not be seen.
- `term.AsksHelp` treats `-h` anywhere before `--` as help, so an operand that is `-h` needs
  `--`; intended, but no usage text says so.

## Checked and clean

- Defence Before Fix: class named in GoProjectRules.md and the journal with the red run;
  `go test -count=1 ./internal/helpcheck ./internal/term` passed.
- Version bumps agree; changelog present. No public-repo leaks. The detector runs the real
  built binaries, so it exercises the production path.

## Dispositions (worker)

1. Fixed: go-qa stage `help-detector` (no `when`), running `go test ./internal/helpcheck` on
   every src-go change.
2. Fixed: the test reads every file under `cmd/`, `internal/` (but testdata) and `vendor/`, and
   the module files, so the cache key covers what the build reads (go-qa-ci refuses `-count` in
   a stage that is not full-only).
3. Fixed: "Five".
4. Nits: kept as they are, recorded in PLAN.md.
