<!-- The defence-before-fix:conformance-reviewer agent's second review, committed verbatim but
for one change: the specification's install path is replaced by <spec> (public repository).
The report's Conformance review section records what resolved each finding. -->

# Second conformance review: runner verdicts dropped (issue #718)

Branch `fix-718-runner-verdict-dropped`, tip `f2742094f`, base `70bb0b3f8`. Spec: `<spec>/SPEC.md`.

## Verdict

The work conforms with one open report finding. The three new reds fail and the tip passes. Both driver sweeps at the tip give 0 findings. The fixes for first-review findings 2 and 3 hold up. The report's Decisions section cites the wrong section 4 bullet for the rule half of the `execx` referral (finding R1, report-only, small to fix). My probes found four limits of the rule that no search finding contradicts; they are recorded as observations (W1 to W4), and none blocks the remediation. The review is complete once R1 is resolved and the coordinator accepts or records W1 to W4.

## Reproduction

I ran these from `src-go/qa` with `GOFLAGS=-p=4 GOMAXPROCS=4`, in detached worktrees under the scratch directory.

| Commit                                     | Command                                                                                                                               | Result                                                                                                  |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `4b80b1134` (red, Result passed to a call) | `go test -count=1 -run TestRunnerVerdictDropped ./rules/`                                                                             | FAIL: `fix/qa/badverdict/bad.go:34: no diagnostic was reported matching project_runner_verdict_dropped` |
| `8a35647f6` (red, read in a loop)          | same                                                                                                                                  | FAIL: `bad.go:45: no diagnostic was reported matching ...`                                              |
| `2c9374fcd` (red, `for` post clause)       | same                                                                                                                                  | FAIL: `good.go:108:12: unexpected diagnostic`, shown twice, so the double report is real                |
| `f2742094f` (tip)                          | same, with `-v`                                                                                                                       | PASS (1.5 s)                                                                                            |
| `f2742094f`                                | `go build -o <scratch>/driver ./driver`, then `go vet -vettool=<scratch>/driver -project_runner_verdict_dropped ./...` in `src-go/qa` | 0 findings, exit 0                                                                                      |
| `f2742094f`                                | same `go vet` in `src-go`                                                                                                             | 0 findings, exit 0                                                                                      |

- **Each red fails on the new case named in the report.** The line numbers match the report.
- **The rule is loaded in the tip runs.** `RunnerVerdictDropped` is the last entry in `All()` at `table.go:476`. The driver build fires on my probe package (see W1 to W4), so the sweeps of 0 are not a green from an unloaded rule.
- **Fixture count.** `bad.go` carries 12 `// want` lines, matching the report's "12 findings at the tip".
- **Not run.** I did not run go-qa or any full-suite QA, which a sub-agent may not. The report's Permanence section says this honestly.
- **Cleanup.** All four worktrees and my scratch files are removed. `git status` is clean, and I made no commits or branches.

## Findings

### Report

**R1. The rule half of the `execx` referral cites a bullet whose own condition the report says does not hold.**

- Evidence: Decisions, `CLAUDE/DBF/2026-12-23-runner-verdict-dropped.md`, around lines 240-244. The bullet is quoted verbatim, and I checked it against spec lines 782-784. The report then says "The reason here is not that no instance exists (one does)".
- Clause: section 4.
- The right bullet is the last one, spec lines 788-791: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the reason is that the wider check is harder to build without [False positives] rather than that the [Hazard] is absent from what it would add." The search found `batch.go` as an instance of the hazard, and the rule's detector cannot follow error values. That is the situation this bullet names. The report even says the hazard "does arise there".
- Resolution: quote the last bullet for the rule half. Quote "Accepting a known [Instance] as unfixed for any reason." for the instance half, which is already right and verbatim. The bullet now quoted may stay as a secondary reference to the "next wider rule" paragraph, or be dropped.

The rest of the Decisions section and the Scope decision `execx` paragraph are sound.

- The withdrawn Part B sentence is stated as withdrawn.
- The referral gives count fixed 0 and remaining 1, what stopped it, and what to try next.
- It states that the rule merges at full width and is not weakened (spec section 4, "What to do whilst waiting").
- `batch.go:130-141` is the right site: line 137 tests `errors.Is(runErr, exec.ErrWaitDelay)` and leaves status at 0.
- Observation, no change required: `batch.go:138-139` carries a comment giving a reason for treating `ErrWaitDelay` as finished ("exited 0 while a process it started still held its output"). The owner may weigh that, and the report could say it saw the comment. Doubt routes upward, which the report already does.

**R2. Housekeeping (observation).**

- The last line of the report, "Second review ... pending", should be replaced by this review's outcome when the coordinator commits it.
- The Fixes section's "sweep 0, 35 changed packages' tests pass" is a claim I did not reproduce. I reproduced only the sweep of 0.

### Work: observations, with no search finding behind them

I probed the tip rule with a scratch package in the `qa` module. Each limit below is path- or shape-insensitivity of a kind the rule's Doc does not list as "not caught". The report's Scope decision table does not list them either. Under spec clause 3.1 the Scope decision should say, for each part of the class, whether the rule detects it. The sweep is 0, so nothing is unfixed, but the report should record these limits as known gaps, or the coordinator should decide whether to widen.

**W1. A promoted `Code` through an embedded `proc.Result` is not seen.**

- Probe: `type wrap struct{ proc.Result }`, then `w.Code`. It was not flagged. `markField` tests `isProcResult(TypeOf(sel.X))`, and `sel.X` has type `wrap`.
- Clauses: 3.1 and 3.3. The class is "`Code` read without both verdicts".
- No embedding of `proc.Result` exists in `src-go/qa` (grep, non-test files), so there is no instance today.

**W2. A merge of assignments from branches is judged by source order only.**

- Probe: `if c { res, _ = run() } else { res, _ = run(); if res.TimedOut || res.Leftover { return } }; return res.Code`. It was not flagged, although the `if` branch's run is unjudged on one path.
- The keying uses the latest assignment before the read, in source order. The loop case was built, but the branch-merge case was not.
- Clause: 3.1.

**W3. A Code read in a function that also returns the Result whole is exempt.**

- Probe: `if res.Code == 1 { return res, false }; return res, true`. It was not flagged.
- `returned` suppresses the report for any local `Code` read. The hazard is real if the local branch acts on the status before the caller judges it.
- The Doc says only that the Result is returned "whole to its caller, where the caller's reads are judged instead", which is true for the caller's reads but not for the callee's own.

**W4. Verdict reads count wherever they sit and whatever they do.**

- Probe: `code := res.Code; _ = res.TimedOut; _ = res.Leftover; return code`. It was not flagged.
- There is no order or consumption check. A `Code` read before the verdicts, or a verdict read that is only logged, counts as judged.
- This one is an accepted limit of a field-read detector, and the report could say so.

**W5 (false positive, minor). A copy of a judged Result is flagged.**

- Probe: `res` judged, then `cp := res; return cp.Code`. It was flagged at the `cp.Code` read, because `cp` is a new key with no verdict reads.
- Clause: 3.1 upper bound ("one report on code that does not carry the Hazard is enough").
- No such site exists in the tree, since the sweep is 0, but the Doc should say copies must be judged too, or the rule should follow a copy. Aliasing through `p := &res; p.Code` is flagged the same way. There the original `res` was unjudged, so it is a true positive.

### Items checked and found sound

- **First-review finding 3 (a Result passed to a call).** `markReturned` is the only way a Result is handed on. Red `4b80b1134` fails at the stated line, and green `cd08a9aeb` passes. The `printedThenRead` fixture is flagged.
- **First-review finding 2 (a read in a loop).**
  - `keys` returns the keyAt result plus every later assignment in the same loop span. The span is the `for` condition through the body, or the `range` body.
  - A `for` post clause is moved to `Body.Rbrace` through `moved`, and `recordFor` is met before the post clause because `ast.Inspect` visits the `ForStmt` first.
  - `reported[u.code]` makes a read report once. Red `2c9374fcd` shows the double report and the false positive, and the tip passes.
  - Both loop fixtures, `loopTurn` and `loopTurnJudged`, are in place, plus `forPostJudged` and `forPostUnjudged`.
- **The red proofs survive as commits of their own** (spec 3.3 Part A): `a67d9e0c9`, `bcb32219f`, `4b80b1134`, `8a35647f6`, `2c9374fcd`. Each fix follows its red.
- **Quotations in the revised report.**
  - The clause 3.1 sentence in the Scope decision: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be widened until it catches them." Spec lines 363-364 have it verbatim.
  - The section 4 bullet "What [Class] the [Defect] belongs to, and where its bounds sit (clause 3.1)." Spec line 769 has it verbatim.
- **Section 4 referral content.** Counts, what stopped it, and what to try next are all present for the one referral.
- **No suppression, no baseline, no `table.go` row.**
- **Catalogue.** `CLAUDE/GoProjectRules.md` at line 5844 matches the Doc and the report on the loop, post clause, call-passing and `execx` points.
- **Original defect.** `godeps.vuln` is fixed last, with a reproducing test, as before. I did not re-run it.

## Summary of what the coordinator should do

1. Fix R1 by correcting the second quoted bullet in Decisions.
2. Replace the "pending" line (R2).
3. Either record W1 to W5 as known limits in the Scope decision and the rule's Doc, or widen the rule. W2, W3 and W5 are the more plausible ones to widen. This is the practitioner's decision under section 4 ("where its bounds sit"), so no referral to the owner is needed.
