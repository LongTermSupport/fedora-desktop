# Runner verdicts dropped (issue #718): the two sites in frozen trees

**Settled on 24 December 2026: no choice is left.** The first site is deleted, and the second is no longer in
a frozen tree. What follows is how it stood on 23 December.

The facts for the owner's choice on landing #718. The landing's CI run failed one gate,
`extracted-trees`; every other gate in the full run passed. Two of the 41 fixed sites are in trees
that now live in the `lts-agentic-ccy` repository and are frozen here
(`src-go/extracted-trees.tsv`). The freeze allows only deletions under such a tree. Both trees
are still built and run here: `qa-nokill-containerwatch` is a QA gate, and `cmdmaintest` backs
the command tests.

## The two sites

Line numbers are those on F44 before the fix. Both are fixed in `a1ef33b96` on
`fix-718-runner-verdict-dropped`.

1. `src-go/qa/cmd/qa-nokill-containerwatch/main.go`, `published()` (tree at
   `extracted-trees.tsv` line 95).
   - Line 53: `res, err := proc.OS{}.Run(ctx, proc.Cmd{Argv: argv, Dir: root})`
   - Line 57: `if res.Code != 0 {`, with no read of `TimedOut` or `Leftover`.
   - Fix: line 53 becomes `res, err := judgedrun.Run(ctx, proc.OS{}, proc.Cmd{Argv: argv, Dir: root})`,
     and the import of `internal/judgedrun` is added. One line is changed and one is added.
2. `src-go/qa/internal/cmdmaintest/cmdmaintest.go`, `Child()` (tree at `extracted-trees.tsv`
   line 101).
   - Line 67: `res, err := proc.OS{}.Run(context.Background(), proc.Cmd{`
   - Lines 74 and 76: `res.Code` is read with no read of `TimedOut` or `Leftover`.
   - Fix: six lines added after line 73: `t.Fatalf` when `res.TimedOut`, and when
     `res.Leftover`.

## In the tree's own repository

Both files also exist in `lts-agentic-ccy` with the same hazard
(`qa-nokill-containerwatch` `main.go:56-61`, `cmdmaintest.go:67-79`), together with two more
sites there. This is the claim of that repository's seat, as reported by the team's
coordinator; this remediation did not read that repository. That seat has queued a detector
first, and then the four fixes, red first, after its current units. Under option (a) below, the
live copies are fixed in their own repository on that schedule.

## The choice

Each option is the owner's: a known instance left unfixed, a freeze exception, or a narrower
rule.

- **(a), recommended:** take the two edits out of this branch, and let the rule skip the trees
  listed in `src-go/extracted-trees.tsv`. The two frozen copies here keep the hazard until Plan
  00270 deletes them. The fixes are made in their own repository, on the schedule above.
- **(b):** a freeze exception for these lines (one changed and seven added), landing as is.
- **(c):** hold #718 until Plan 00270 deletes these two frozen trees here.

Until the owner answers, F44 does not move for #718, the branch and its `ci/` branch stay, and
the edits stay in the branch.
