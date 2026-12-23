<!-- The defence-before-fix:conformance-reviewer agent's third review, of the work at
da4f45139 and the report at 12aa554e9, committed verbatim. -->

# Third conformance review: runner verdicts dropped (issue #718)

**Verdict: the work conforms, and so does the report. I have no blocking findings and no open record findings.** Everything below is reproduced, not taken from the report. I did not run the full go-qa, as instructed.

## Reproduction

| Check                                                                                       | Result                                                                                                                                                                         |
| ------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Tip `12aa554e9` (code equals `da4f45139`): `go test -run TestRunnerVerdictDropped ./rules/` | ok. The fixture has 14 `// want` lines in `badverdict/bad.go`. The one other match is in `goodverdict/good.go`, and I did not look at it.                                      |
| Red `40cd0f381`, same test (detached worktree)                                              | FAIL on exactly the two stated cases: `bad.go:74` (`readThenReturned`) and `bad.go:90` (`promoted`), "no diagnostic was reported".                                             |
| Sweep at the tip, `src-go/qa` (driver, `-project_runner_verdict_dropped ./...`)             | 0 findings, exit 0.                                                                                                                                                            |
| Sweep at the tip, `src-go`                                                                  | 0 findings, exit 0.                                                                                                                                                            |
| `b7c79ba78` (red) with the `da4f45139` rule file                                            | The sweep gives exactly one finding, `privatenames/main.go:483:41`.                                                                                                            |
| `go test ./privatenames/` at `b7c79ba78` (red)                                              | `TestACutShortTeamchatStatusIsNotTakenForBusy` fails for both the timed-out and the leftover run, each with exit 0 and "asked again: 2 status calls". That is the stated case. |
| `go test ./privatenames/` at the tip                                                        | ok.                                                                                                                                                                            |

- **Rule loaded:** the rule is registered and its fixture fires at red. The sweep with the real driver at the tip is green with the rule on, because the same driver reports `main.go:483` on the pre-fix code.
- **Not reproduced:** the project's own entry point (full go-qa). The report says plainly that CI on the landing merge commit is the green run. The sweep and the rule's own harness reproduce the permanence claim, but not the entry point.
- **Worktrees:** both of mine are removed, and the `fix-718` checkout is clean.

## Extra probes

I ran a throwaway probe package in my own detached worktree with the tip rule. All results are as the Doc says.

- A promoted `s.Code` after `s.TimedOut || s.Leftover` is clean.
- A pointer-embedded Result is flagged.
- A nested embed is flagged.
- `mk(...).Code`, a read off a call, is flagged.
- `p := &res; p.Code` is flagged. This is over-reporting of a hazard-free alias. It hides nothing, and it sits in the same family as the recorded copy case (W5).

## WORK findings

None. Checked:

- **Each new red fails on its own case:** the two fixture lines at `40cd0f381` and the privatenames test at `b7c79ba78`. Both are commits of their own before the green.
- **The tip is green.**
- **The real site was caught and fixed test first:** the rule with the read-before-return widening finds `privatenames.askStatus`. The `b7c79ba78` red test, then `f99045b26`, follows the method.
- **No narrowing and no suppression:** the report adds no `table.go` row and no inline suppression.

## REPORT findings

None open. Checked against the three decisions and the earlier reviews:

- **Section 4 quotes:** the last bullet is quoted verbatim, including "rather than that the [Hazard] is absent from what it would add" and "what stays with the [Owner] is the [Class] left partly undefended". "Accepting a known [Instance] as unfixed for any reason." is verbatim too.
- **Decision 1, the `execx` referral:**
  - It cites both bullets that apply: the known instance at `batch.go:130-141`, and the rule half.
  - It gives counts (fixed 0, remaining 1), what stopped it (the class has another shape, and the fix is on a branch the owner holds), and what to try next (issue #762's remediation).
  - It no longer relies on the withdrawn Part B sentence.
- **Decisions 2 and 3** (branch-merge, and a verdict read that decides nothing):
  - Both are routed under the last bullet. The reason given is false positives from the cheap widening, which is that bullet's exact ground.
  - Both give counts (0 known instances), what stopped them, and what to try next (reaching definitions over a CFG, or tracking the verdict into a condition).
  - Both are correctly kept out of the class-bounds authority of section 4's first bullet.
  - The loop case was built, not referred. That resolves the first review's finding 2.
- **Doc and catalogue** (`GoProjectRules.md` lines 145 and 5844+):
  - The catalogue row and the Doc agree with the rule's behaviour in the probes. That covers promoted `Code`, reads before a return, a passed Result, loop turns and the post clause.
  - The "14 findings" count matches the fixture.
  - The "Not caught" list matches report decisions 1 to 3.
  - The red sequence is recorded: `40cd0f381` then `b7c79ba78`.
- **Resolutions of the earlier reviews:** R1 and R2 are resolved in the report, and W1 to W5 are each built, referred or recorded as the report says. The review-history section matches the commits.
- **Counts:** "40 findings, then 0 at the tip, plus the 41st site, `askStatus`" matches the reproduction. The `a67d9e0c9` count of 40 findings I did not re-run.

## Notes, not findings

- **Prior claims I did not check:** the report's "35 changed packages' tests pass" and the search file's unsafe-site count. Earlier reviews accepted the second claim, and I did not reproduce the first.
- **The report's last sentence** says a third review's outcome "is recorded in the review file". The coordinator should append this review there.
