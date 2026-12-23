# Conformance review 1: issue #718, `project_runner_verdict_dropped`

The first review by the `defence-before-fix:conformance-reviewer` agent, of the work at
`0bfc3260a`, as it returned it. The report's Conformance review section records what resolved
each finding. The second review, of the work at `f2742094f`, is
`2026-12-23-runner-verdict-dropped-review-2.md`.

**Verdict: the work conforms, but the remediation does not conform yet.** The rule, its red proof and the 40 fixes reproduce. The record has three gaps to close. The execx exclusion rests on a Part B sentence that does not hold. The loop-case referral cites the wrong section 4 bullet. The report overstates how the fixes were tested and gives no examined-versus-pattern record.

## Reproduction

- **Red run at `a67d9e0c9`.**
  - `go test -count=1 -run TestRunnerVerdictDropped ./rules/` in `src-go/qa` passes. The analysistest expects the diagnostics, so the rule fires on the retained fixture.
  - The driver, `go vet -vettool=driver -project_runner_verdict_dropped ./...`, gives **40** findings in `src-go/qa`. I did not run the driver over `src-go` at this commit. The report's 0 there is not independently shown by me.
- **Green run at `0bfc3260a`.**
  - The same driver, built at the tip, gives **0** findings in `src-go/qa` and **0** in `src-go`.
  - The rule was loaded: the driver registers it (`-project_runner_verdict_dropped` is accepted). The same rule fired in the red run, and the fixture proof is in the same `rules` package.
  - I did not rerun `TestRunnerVerdictDropped` at the tip, so the reuse fixture's green is not reproduced by me.
- **Not reproduced, by instruction.**
  - I did not run go-qa (`scripts/qa-go-qa.bash`) or the full suite, so the claim that the rule is blocking through the entry point is unverified. It rests on `src-go/qa/go-qa.toml` line 41 (`[analyzers]`, `driver = "./driver"`) and the report.
  - I did not reproduce the originating `godeps` symptom end to end. I read the fix and its test in the diff (`TestAGoCommandTheRunnerCutShortIsExitTwo`) and did not run them.

## Findings

### 1. The execx exclusion rests on a circular sentence (WORK and REPORT; clauses 3.1, 3.3 Part B, section 4)

- Report lines 55-60 and 135-141 reject the next wider rule, one over `execx`, as "a sibling class". The 3.3 Part B sentence says the hazard of this class cannot arise because `execx` has no `TimedOut` field.
- That sentence defines the hazard by the field name. The class's own hazard sentence is "a run the runner cut short is taken for the command's own exit status" (report line 32).
- The searcher's file (lines 139-141) found a confident instance of that hazard in `execx`: `internal/metadeploy/batch.go:130-141` takes `ErrWaitDelay` as status 0. A sentence that the hazard cannot arise is therefore false for the hazard as the report states it.
- Under 3.1's lower-bound paragraph, rejecting the wider rule needs "a sentence stating why the [Hazard] cannot arise in the code the wider [Rule] would add, confirmed by search". Here search found the opposite.
- This is the rejection ground of section 4's "Leaving unbuilt the next wider [Rule] ... where it was rejected because no [Instance] of it exists today rather than because the [Hazard] cannot arise there". The report states, in its Decisions section, that the execx class is "not a referral of this report", but this bullet is the one that applies.
- What would resolve it: either route the execx decision to the owner under that bullet, with the `batch.go` count of 1 unfixed, what stopped it (the owner-held branch) and what to try next, or restate the class bounds honestly. Issue #762 records the follow-up. The report must still quote the section 4 bullet and count the unfixed instance.
- Severity: highest. It is a recorded known instance of the hazard left in place without an owner decision.

### 2. The loop-case referral cites the wrong bullet (REPORT; section 4, clause 3.1)

- Report lines 151-157 and 194-196 refer "the rule does not follow a loop's later assignment" under the bullet about the "next wider rule that clause 3.1 required the Practitioner to name".
- The loop case is not the named next wider rule. That is the execx one. It is a part of the class sentence the rule does not detect.
- The matching bullet is the last one: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the reason is that the wider check is harder to build...".
- The report itself says control-flow analysis is "buildable" (line 153), and the search found no instance. A part of the class sentence the rule misses, with the reason that it is buildable, is a decision for the practitioner to widen or refer. The report widened the reuse case under section 4's first bullet and referred the loop case. The two choices are inconsistent without a stated reason.
- What would resolve it: quote the correct bullet, or build the SSA pass.

### 3. The "handed on" exemption is wider than the hazard (WORK; clause 3.1 upper and lower bounds)

- `runnerverdict.go:216-225` (`markHandedOn`) treats a Result passed to any call as judged.
- I confirmed the gap with a scratch probe, which I deleted. At `a67d9e0c9` the rule's driver did not flag a function that ran `fmt.Println(res)` and then returned `res.Code`. A control function with a plain `res.Code` read was flagged.
- Passing a Result to a printer does not judge it. This is a part of the class sentence ("`Code` read without both verdicts") that the rule misses.
- The Scope decision table (report lines 105-115) does not list it. Its "Detected" claims cover only the cases the fixtures show.
- The sweep is clean, but a call that merely prints a result would hide a real instance. I did not search for one.
- What would resolve it: add a fixture row, then narrow the exemption to callees that judge. The rule already has the judging-fact mechanism for that.

### 4. The report overstates the testing of the fixes and gives no examined-versus-pattern record (REPORT; clause 3.4)

- Report lines 187-188 say "Each changed package gained a test". The diff shows no test change for these packages:
  - the cmd mains `qa-ansible`, `qa-deployed-drift`, `qa-extracted-trees`, `qa-hooks-path`, `qa-nokill-containerwatch`, `qa-seat-text` and `qa-teamchat-separate`;
  - `internal/cmdmaintest`.
- The cmd mains hard-wire `proc.OS{}` and go through `judgedrun.Run` (for example `qa-hooks-path/main.go:57`), which `judgedrun_test.go` tests. That is acceptable as a pattern fix, but the report must say so.
- Clause 3.4 requires: "the [Practitioner] MUST record which were examined individually and which received the change by pattern". Report line 172 says only "examining each site", with no split and no sample.
- What would resolve it: list the individually examined sites and the ones changed by pattern, and state the sample checked for the latter.

### 5. The judging fact trusts the caller's handling of the error (WORK; observation, clause 3.1)

- `judgedrun.Run` is marked as judging because it returns a Result whose verdicts it reads, while the verdict itself is carried in the returned error.
- A caller that ignores the error and reads `Code` is then clean to the rule. Discarded errors are banned separately in this repository, so this is a low-severity observation. The report could name it.

### 6. Minor

- Report line 229, "Conformance review: Pending", is expected at this stage and needs updating when the review is committed.
- Report lines 214-215 say CI runs go-qa on the landing merge commit as the green run. That is not yet true until the merge lands.

## What I checked and found sound

- **Quotations.** I compared every specification quotation in the Scope decision and the referral against SPEC 1.1.0, at the cited lines. They are verbatim, modulo line wraps: the clause 3.1 sentence, the section 4 first bullet and the section 4 next-wider-rule bullet.
- **Class and rule.**
  - The class sentence is restated, and the table of its parts is present and honest apart from finding 3.
  - All 22 search sites are placed as caught.
  - The two sites the search called safe, `cmdmaintest.Child` and `SelfTest.judge`, are recorded as flagged and fixed.
- **Proof ordering.**
  - The defence red is a commit of its own, `a67d9e0c9`, before the fixes `8f1d47aca..a1ef33b96`.
  - The widening red `bcb32219f` is followed by the green `67b0dc61c`.
  - The search was committed before the rule, as commit `c638b95a7` precedes `a67d9e0c9`.
- **The original defect and one shared fix.** `godeps.vuln` now refuses a cut-short run as exit 2, with a test for timeout and leftover that also covers `govulncheck`. `judgedrun` has its own tests for the cut-short, start-failure and normal paths.
- **Sweep scope.** Both modules were swept, with test files excluded by the rule.
- **Rule hygiene.** I did not find a suppression, a baseline or a `table.go` exception in the diff. The `scope.go` and `table.go` changes are one line each (the registration and one other line), and the catalogue is in `CLAUDE/GoProjectRules.md`.
