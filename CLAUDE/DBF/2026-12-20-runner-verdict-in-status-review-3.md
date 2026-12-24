# Conformance review 3: project_runner_verdict_in_status (issue #713)

Third and final review. Reviewer: the `defence-before-fix` conformance reviewer (plugin 0.3.0),
against `SPEC.md` 1.1.0 sections 3, 4, 7 and 8, the toolchain contract and its Go guide.

Commits reviewed: fix round 2, `e36026e69..01aa8a131`. The reds are `fe8af843b` (N1, `edgelock`)
and `4d32187ec` (N2, the `Exit`/`ExitStatus` `Code` writes). The green is `566abded6`, the
report `9b0af31b3`, and `01aa8a131` adds the `edgerun` fixture and the Doc's limit (the final
work commit). Earlier reviews: `-review.md` (W1-W9, R1, R2) and `-review-2.md` (N1-N5,
`e36026e69`).

## Verdict

**The remediation does not conform as it stands. One work finding blocks it: X1.** Every
reproduction holds, and each of review 2's five findings is resolved or recorded. But the
exit-edge narrowing built for N1 reaches further than its clause 3.3 Part B sentence is true.
Four probes spare code that carries the class's hazard, including the originating defect's own
shape and finding 17's in-class instance. The Doc and the report state the narrowing's limit as
a start failure's 127 only (X2). Nothing in the real tree is affected today: the tree's non-rule
code is unchanged since `7165f3d51`, which was green under the wider third form, so the
narrowing excludes no real code. What is left is a gap in the defence and in its record. No
instance remains unfixed.

As a Defence (section 7: clauses 3.1, 3.2, 3.3, 3.5, 3.6), the rule also fails on X1 alone. The
rest holds.

## Reproduction

All runs used `GOFLAGS=-p=4 GOMAXPROCS=4`. Old commits ran in a detached worktree under
`untracked/worktrees/`, which was removed clean afterwards. The final commit ran in the branch's
own worktree, read only.

| Run                     | Commit                                   | What was run                                                                                                                                                                           | Result                                                                                                                                    |
| ----------------------- | ---------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| Green, entry point      | `01aa8a131` (tree)                       | `./scripts/qa-go-qa.bash --no-wait -t analyzers` (not refused, lock free)                                                                                                              | exit 0, `analyzers passed`                                                                                                                |
| Rule loaded             | same                                     | driver built from `src-go/qa/driver`: `help` lists the rule, `help project_runner_verdict_in_status` prints the Doc with the edge narrowing and its limit; `go test -count=1 ./rules/` | listed, identifier resolves; `ok` (the fixture fires in the same tree)                                                                    |
| Red, N1                 | `fe8af843b`                              | `go test -count=1 ./rules/ -run RunnerVerdict`                                                                                                                                         | FAIL: five unexpected diagnostics, `edgelock/main.go:44, 50, 55, 57, 61` (held's 2, 2, 130, 2, 2)                                         |
| Red, N2                 | `4d32187ec`                              | same                                                                                                                                                                                   | FAIL: `badverdict/bad.go:83`, `:92`, `:100` not reported, plus the five edgelock reports                                                  |
| Green                   | `566abded6`                              | same                                                                                                                                                                                   | `ok`                                                                                                                                      |
| Narrowing on real code  | `427f02550` with `01aa8a131`'s rule file | driver built there; `go vet -vettool` from `src-go/qa` and from `src-go`                                                                                                               | 8 + 16 = 24 reports. held's five gone; `qa-lock/main.go:155`, `157`, `160` (runCommand) still reported; the other 21 as at the red commit |
| Tests, changed packages | `01aa8a131` (tree)                       | `go test -count=1 ./rules/` (the only package the round changed outside fixtures and docs)                                                                                             | `ok`                                                                                                                                      |

The report's 24-at-the-red-commit claim is reproduced. Its exit-edge text search count is too:
108 `os.Exit(` lines in non-test, non-vendor, non-fixture Go, less one doc comment
(`cmdmaintest.go:8`) and the rule's own Doc, gives 106. `git diff --stat 7165f3d51 01aa8a131`
touches only the rule, its test, its fixtures, the catalogue and the DBF files. So the real tree
judged green at `7165f3d51` by review 2 under the third form is the tree judged now.

Not reproduced, and still resting on the report alone: the mutation evidence and `7165f3d51`'s
control mutation (both need an edit to the tree), and technique 4's count. The temporary
diagnostic that listed 112 edges was not reproduced either. The conclusion it supports ("the
narrowing excludes nothing in the tree") is shown independently by the `7165f3d51` argument
above.

## Review 2's findings

| Finding | State                         | Evidence                                                                                                                                                                                                                                                                                                                              |
| ------- | ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| N1      | resolved as asked; X1 follows | The third form is gone and the owner referral withdrawn. The exit-edge narrowing is built and proven both ways (`fe8af843b` red, `566abded6` green, `edgelock`'s pre-run 127 retained and flagged), and real code goes from 29 to 24 reports. Its Part B sentence holds for held, but not for the whole reach the rule gives it (X1). |
| N2      | resolved                      | Built, not referred. `reportFieldWrite` and `checkResultLiteral` cover the `Code` of `execx.Exit` and `ExitStatus` outside execx. Red and green reproduced. Real tree: `ccc/guard.go:55, 59, 65` build `execx.Exit{}` with no `Code`, and no other literal or write exists outside vendor. The Decisions section is corrected.        |
| N3      | resolved                      | `batch.go:95` and `promptgit.go:73` are placed as latent in-class sites under the recorded calibration (Scope decision). The Sweep paragraph now says the same.                                                                                                                                                                       |
| N4      | resolved                      | member-ssh's 124 has its sentence (E58, the `ERROR:` line, `statusOf`, no reader taking a non-zero for a pass). The report honestly attributes the reading of the callers to review 2.                                                                                                                                                |
| N5      | resolved                      | "will merge" (not on F44). The Scope decision's standing departure is stated (written after the sweep, cannot be repaired). Technique 4 and the mutations are marked as resting on the report.                                                                                                                                        |

The section 4 quotations the report adds or relies on were checked against `SPEC.md`: section
4's second and last bullets of the practitioner's and owner's lists, clause 3.3 Part B's
sentence test, clause 3.1's widening and next-wider sentences, and clause 3.4's scope sentences.
All are verbatim. The one owner referral left (the class left partly undefended: struct, map or
channel, computed value, function value, unnamed verdict branch, text, converted status, other
languages) quotes section 4's last bullet. It gives the count fixed (4), the count remaining (0),
what stopped the widening and what to try next. Its ground fits the bullet: each wider check
would flag code without the hazard.

## The exit-edge narrowing probed at its edges

The rule's edge set (`exitEdges`) has three parts:

- a function whose call `os.Exit` is given, or is assigned to the local `os.Exit` is given;
- to a fixed point, a function whose call an edge returns straight;
- a function whose call is passed as an argument of the same type as the call the edge returns
  (meant for `emit.Finish`'s code).

`checkReturn` then judges no return of an edge at all.

Probes: a scratch module (`module fix`, the fixture's `qa/internal/proc` copied in) run through
the driver built at `01aa8a131`. Nothing was committed; the scratch files are untracked.

| Probe | Shape                                                                                                                              | Rule        | Hazard present?                                                                                                                      |
| ----- | ---------------------------------------------------------------------------------------------------------------------------------- | ----------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| P1    | `os.Exit(wrapSemgrep())`; wrapSemgrep returns `1` on `res.Leftover`, `124` on `res.TimedOut`, else `res.Code`                      | not flagged | Yes, for any caller that reads the wrapper's exit with semgrep's meaning (1 = findings). This is issue #713's own defect at an edge. |
| P2    | edgelock's held ending `return runCommand(ctx)` instead of through a local; runCommand as at the red commit (2, 130, 2)            | not flagged | The report places these exact constants in the class (finding 17, "Caught by the rule"), and fixed them in `dd774c637`.              |
| P3    | `os.Exit(shared())`; shared returns `1` on a leftover, else git's status; `reader()` tests `shared() == 1` (git's "no merge base") | not flagged | Yes, inside the program. No exit contract is involved: the reader reads the runner's 1 as git's answer.                              |
| P5    | edge `return judge(probe())`; probe returns `1` on a leftover, else git's status; `judge` maps 1 to 0                              | not flagged | Yes: a leftover becomes exit 0, a pass. probe is an edge only through the same-type argument link.                                   |
| P4    | control: the code reaches `os.Exit` through two locals; `127` on a start error                                                     | flagged     | (the narrowing does not reach it)                                                                                                    |

Answers to the three questions put to this review:

- **What counts as "the command's exit code".** In the rule, it is whatever reaches `os.Exit`,
  either straight or through returns, plus any same-typed argument of a returned call. The last
  link (P5) makes any `int` helper whose result is fed to the edge's final call an edge, though
  that callee interprets it rather than passes it on. The sentence assumes the code is the
  command's own documented exit. P5's probe result is not.
- **Whether a non-edge function returning a child's status slips out.** Yes, two ways. A
  function returned straight by an edge becomes an edge, so a status source refactored from
  `code := f(); return code` to `return f()` stops being judged (P2). A function's edge status is
  per function, not per call, so a status source that is an edge for `main` and also read with
  the child's meaning elsewhere is spared at every caller (P3).
- **Whether the spared in-edge 127 is honestly recorded.** The 127 itself is recorded and
  fixtured (`edgerun`), and for a 127 the sentence is plausible: no reader takes 127 for a pass.
  But the Doc's "Limit: a start failure's code returned by the edge function itself" names only
  that one value, and so does the report's "Coordinator's question on N1". The real limit covers
  every constant (a leftover's 1, a timeout's 124, an interrupt's 130), in the edge and in every
  function returned straight or passed same-typed into its final call. `edgerun`'s own comment
  ("only a child run in a function the edge calls through a local ... stays flagged") is the
  accurate one. See X2.

## Findings

### X1. The exit-edge narrowing excludes code that carries the hazard (WORK: unrecorded form; no instance in the real tree)

Clause 3.3 Part B: "If the excluded code **carries the [Hazard]**, the exclusion is
[Suppression] and is forbidden to the [Practitioner], however many or few [Instances] it
removes." Also: "Code a [Narrowing] excludes MUST be searched to the standard of clause 3.1,
and an [Instance] that search finds there disproves the sentence and reverses the
[Narrowing]."

The sentence ("at a command's own exit edge the code is the command's documented contract for
that verdict, and its readers read that contract") is true for held: its constants are about
qa-lock's own lock and usage, and finding 16 confirmed that 2 means cannot-run to go-qa's
readers too. The rule's reach is wider than held:

- **P1: the originating defect at an edge.** For a pass-through command whose callers read its
  exit with the child's meaning, a verdict written there collides with the child's own codes.
  This repository has such commands: qa-lock is read by `qa-go-qa.bash` with go-qa's meaning,
  and run.bash and go-tool.bash are others.
- **P2: the report's own placement.** The same 2 and 130 the report calls in-class in
  runCommand become "contract" if held returns runCommand's call straight.
- **P3 and P5: no contract at all.** P3's reader inside the program reads the runner's 1 as
  git's answer. In P5, `judge` turns a leftover into exit 0.

The real tree holds no such code today (shown under Reproduction). So no instance is
suppressed, and the search the report did is correct for the tree. But the narrowing is a
standing exclusion of a shape the sentence does not cover, and it will hide the next instance
written that way. Review 2 proposed this narrowing and its sentence. This review corrects that
proposal: the sentence fits held's kind of edge, not every function the rule's edge relation
reaches.

**Resolution, either of:**

- (a) Narrow the narrowing to what its sentence covers. For example, spare an edge's constant
  only where the edge does not itself read a runner's result, its status arriving only through a
  call of another function, as in held. Do not make a function an edge when its result is also
  read by a non-edge caller. Limit the same-type argument link to a pass-through such as
  `emit.Finish`. Prove it both ways: P1, P2, P3 and P5 as `badverdict`/`badstatus` wants, held
  still spared.
- (b) Keep the rule as built and record the reach as an in-class miss. That means LEFT-OUT
  fixtures for P1, P2, P3 and P5, a row in the Scope decision's parts table, and the referral
  under section 4's last bullet, quoted, if the ground is that a tighter edge test is harder to
  build without false positives on held. Otherwise it goes to the owner as a suppression under
  clause 3.3 Part B, with the doubt stated.

With no fix round left, this goes to the coordinator, and through it to the owner, as it stands.

### X2. The narrowing's limit is stated as a start failure's 127 only (WORK: wrong statement in the Doc and catalogue; REPORT for the report)

Clause 3.6 ("how to fix a violation correctly"), clause 8.4, and clause 3.3 Part B ("The
sentence is recorded with the [Narrowing] as part of the [Rule]'s [Remediation docs]").

These three places say only a start failure's code returned by the edge itself is spared:

- `runnerverdict.go`'s Doc ("Limit: a start failure's code returned by the edge function itself
  ... is spared");
- the catalogue (`CLAUDE/GoProjectRules.md`, the Narrowings paragraph, same words);
- the report ("Coordinator's question on N1").

What is spared is every constant in an edge and in every function the edge relation reaches
(P1-P3, P5). The Doc's "How to fix" also recommends translating a verdict "at its edge, from the
field". That is right only where the code chosen does not collide with a passed-on child status
its readers interpret (P1). It should say so.

**Resolution:** state the narrowing's full reach in the Doc, the catalogue and the report,
together with X1's (a) or (b), and add the collision caution to "How to fix".

## What holds

- **Proof (clause 3.3 Part A).** Round 2's reds are commits of their own, each fails for the
  stated reason, and the green passes. The narrowing is proven both ways on a fixture and on real
  code: held's five out, runCommand's three in.
- **Permanence and identifier (clauses 3.5, 3.6, 8.3 to 8.5).** The rule is blocking through the
  project's entry point with the rule loaded. Its identifier resolves through the driver and the
  catalogue.
- **Section 4.** N2's build is correct practitioner's work. The remaining owner referral quotes
  its bullet and carries the counts. No referral asks the owner for a practitioner's decision.
- **Clause 3.1.** The Scope decision, Sweep and Decisions sections are internally consistent,
  apart from X2. Every quotation is verbatim. The standing R1 departure (the Scope decision
  written after the sweep) is stated and carried.
- **Fixes (clause 3.4).** No instance is left unfixed, suppressed or baselined. The original
  defect's fix and its reproducing test are unchanged since review 2.

## Tooling faults met during this review (for the coordinator to log)

- **hooks-daemon `destructive_git` (R-GIT-CHECKOUT-DISCARD).** It refuses
  `git checkout --detach <commit>` in a worktree with a staged change, although git without `-f`
  refuses to overwrite local changes itself. `git switch --detach <commit>` was accepted for the
  same move.
- **hooks-daemon `scratch_unowned_entry`.** It told this sub-agent to make its entry with
  `hooks-daemon scratch new`, but that binary is absent from the linked worktree
  (`.claude/hooks-daemon/bin/` is not checked out there). Run from the main checkout, it made
  the directory under the main checkout's scratch, not the worktree's. This review's scratch went
  into a session-named directory under the worktree's `untracked/scratch/` instead.
