# Plan 00269 handoff (seventh seat): Phase 3 done, Phase 4 next

The worktree is `untracked/wt269`, detached at the tip of `ci/269-seat-add`. Phase 3 is done
(Tasks 3.2 and 3.3 together): `Adder.Add` lists the prefix's seats (`Issuer.List`), classifies
the lost ones and, with one, asks S31's question at a terminal or refuses 78 headless (S33);
"Recover" reissues (`Issuer.Reissue`) and places. Reviews: `261202-qa-review-task32a.md`,
`261202-qa-review-task32b.md` (all findings fixed).

## The branch

- `origin/F44` was merged in (CI on 930f2001f failed in qa-ci-scope: the branch held no protected
  line's tip). CCY 3.124.275, container 2.84.275. Before the branch lands, merge F44 again if it
  moved, and bump past both sides again if the pre-commit hook asks.

## Open

- Review item (3) / Task 2.5: a new seat issued but not placed still prints the reissue pipe
  (`seatadd.go`, the `else` branch of `Add`), until R90's detector (Plan 00265 Task 4.2) is red
  on it; then it becomes `notPlaced` (S28), which the recovery path already uses.
- Decision 3.1-a (PLAN.md): `last_login_ms` is always null; the question words it "when it last
  signed in is not known".
- An older serving host without member serve's `list` now refuses every add over its route
  (the list fails first). Deliberate (fail fast); worth a line in Task 4.2's docs.

## Next: Phase 4

Task 4.1 (the R90 picker's rows, with Plan 00265 Task 4.2), Task 4.2 (docs, the usage text),
Task 4.3 (#416 row, register), Task 4.4 (acceptance on real hosts: an owner/host step).

## Tool faults met (report to the coordinator; not filed by this seat)

- `lint_on_edit` reports "parallel golangci-lint is running" as a lint failure (a false deny).
- `gofumpt` is not installed in the container; `golangci-lint fmt` does the same job.
- The project-containment guard resolves a relative redirect (`../untracked/scratch/x`) against
  the main checkout, not the command's working directory, and refuses it; absolute paths work.
- The pre-commit hook on a merge commit runs longer than a 25 s foreground call.
