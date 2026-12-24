# Conformance review 2: project_runner_verdict_in_status (issue #713)

Second review. Reviewer: the `defence-before-fix` conformance reviewer (plugin 0.3.0), against
`SPEC.md` 1.1.0 sections 3, 4, 7 and 8, the toolchain contract and its Go guide.

Commits reviewed: fix round 1, `a7c608b5e..18a449270`. Red/green pairs: `16fee5565`/`11b8cf2e9`
(meta-deploy), `e18399203`/`e492a7ac4` (VM lab), `aed403e1d`/`ea352ca74` (consumer-install),
`3d3752d96`/`3e4df366e` (rule); `7165f3d51` (qa-changed, the final work commit); `18a449270`
(report only: `git diff 7165f3d51 18a449270` touches only the report). The first review is
`-review.md` (`a7c608b5e`).

## Verdict

**The remediation does not conform yet. One work finding blocks: N1.** Every reproduction
holds. The defence is green through the project's entry point with the rule loaded, each of the
round's four reds fails at its red commit and passes at its green one, and every changed
package's tests pass. W1, W3, W4, W5, W6, W7, W8 and W9 are resolved. W2 is not: its owner
referral is a decision section 4 leaves to the practitioner (N1). One smaller work finding (N2)
and three report findings (N3 to N5) remain.

## Reproduction

All runs used `GOFLAGS=-p=4 GOMAXPROCS=4`. Old commits ran in a detached worktree under
`untracked/worktrees/`, removed clean afterwards; the final commit ran in the branch's own
worktree, read only.

| Run                     | Commit             | What was run                                                                                                                                                                                                                                   | Result                                                                                           |
| ----------------------- | ------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| Green, entry point      | `7165f3d51` (tree) | `./scripts/qa-go-qa.bash --no-wait -t analyzers` (not refused, lock free)                                                                                                                                                                      | exit 0, `analyzers passed`                                                                       |
| Green, driver           | same               | from `src-go/qa`: `go build -o <scratch>/drv ./driver`; `go vet -vettool=<scratch>/drv ./...` from `src-go/qa` and from `src-go`                                                                                                               | exit 0 each, 0 findings; binary removed                                                          |
| Rule loaded             | same               | `<drv> help` lists the rule; `<drv> help project_runner_verdict_in_status` prints the 63-line Doc; `go test ./rules/` passes in the same tree (its fixture fires)                                                                              | loaded, identifier resolves                                                                      |
| Red, rule               | `3d3752d96`        | `go test -count=1 ./rules/ -run RunnerVerdict`                                                                                                                                                                                                 | FAIL: `bad.go:168` (130) and `:177` (124) not reported, `left.go:114` (`waitDelay`'s 0) reported |
| Green, rule             | `3e4df366e`        | same                                                                                                                                                                                                                                           | ok                                                                                               |
| Red, meta-deploy        | `16fee5565`        | `go test -count=1 ./internal/metadeploy/`                                                                                                                                                                                                      | FAIL: the three new tests (passed, summary note, log note)                                       |
| Green, meta-deploy      | `11b8cf2e9`        | same                                                                                                                                                                                                                                           | ok                                                                                               |
| Red, VM lab             | `e18399203`        | `python3 -m unittest tests.helpers.vmtest.test_transcript`; `go test -count=1 ./internal/vmtest/`                                                                                                                                              | Python: 2 failures, 1 error; Go: `TestE38RunBashStatusIsRecorded` FAIL                           |
| Green, VM lab           | `e492a7ac4`        | same                                                                                                                                                                                                                                           | 26 OK; ok                                                                                        |
| Red, consumer-install   | `aed403e1d`        | `go test -count=1 ./internal/consumer/`                                                                                                                                                                                                        | FAIL: both new tests                                                                             |
| Green, consumer-install | `ea352ca74`        | same                                                                                                                                                                                                                                           | ok                                                                                               |
| Tests, final            | `7165f3d51` (tree) | `go test -count=1` of `qa/rules`, `qa/changed`, `qa/cmd/qa-lock`, `internal/consumer`, `internal/metadeploy`, `internal/vmtest`, `internal/pingbus/statusline/...`; golden with `-impl=python`; Python `test_statusline` and `test_transcript` | all ok; Python 89 tests OK                                                                       |

The defence's own red at `427f02550` was reproduced by the first review (29 reports through the
entry point) and the rule's real-tree behaviour since then changed only by the widening and the
`ErrWaitDelay` narrowing, both proven above, so it was not rerun.

Not reproduced, and resting on the report alone: the mutation evidence (go-qa-ci's ask C) and
`7165f3d51`'s control mutation (runCmd's leftover check disabled). Both need an edit to the tree,
which this reviewer does not make.

## The first review's findings

| Finding | State             | Evidence                                                                                                                                                                                                                                                                                                                                                              |
| ------- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| W1      | resolved          | `transcriptLine` writes `RUN-BASH-ENDED timed-out\|by-harness`; `transcript.py` judges it before `RUN-BASH-EXIT`, and run.bash's own 124 is read as its exit (test at line 124). `run_bash_exit` has no other reader (searched). Red and green reproduced.                                                                                                            |
| W2      | **not resolved**  | N1                                                                                                                                                                                                                                                                                                                                                                    |
| W3      | resolved          | M7 restored (PASS, leftover said), mechanism corrected in `ended()`, the report and the catalogue. `batch.go:95` re-placed (see N3 for the wording). Red and green reproduced.                                                                                                                                                                                        |
| W4      | resolved          | The ordered-comparison calibration is in the Doc, the catalogue and the fixture; the test claim is corrected in the report and the catalogue.                                                                                                                                                                                                                         |
| W5      | resolved          | Techniques 3 (caller graph) and 4 (verdict-side text search) recorded, with what each found; 3 added `consumer/app.go:787`, 4 added nothing. My own probe (every sentinel constant 124 to 127, 137, 143, 255, -1 written in Go and Python outside tests, vendor and fixtures) found nothing new either.                                                               |
| W6      | resolved          | (a) widened, proven red/green; (b) and (c) recorded as LEFT-OUT fixtures and Scope rows; `consumer/app.go:787` fixed test-first. The (b) referral holds: the narrow widening the report suggests (a runner verdict's `ExitCode()` written into a status slot) would flag `consumer/app.go:202`, the command's own 128+n exit after a signal, which carries no hazard. |
| W7      | resolved          | The sentence now names the runner's own kill and rests on the readers. Probed below; it holds.                                                                                                                                                                                                                                                                        |
| W8      | resolved          | JavaScript and YAML are in the Toolchain, the Independent search and the Sweep sections.                                                                                                                                                                                                                                                                              |
| W9      | resolved          | The practitioner's entry-point run at `7165f3d51` is recorded; reproduced above.                                                                                                                                                                                                                                                                                      |
| R1      | resolved (record) | The report states that the Scope decision was first written after the sweep. That ordering cannot be repaired now; see N5.                                                                                                                                                                                                                                            |
| R2      | resolved          | The five rule-only finds, `lab.go:348`, the "Sites" column, the test claim and finding 18's wording are corrected.                                                                                                                                                                                                                                                    |

Quotations in the revised report were checked against `SPEC.md`: all are verbatim (bold and line
breaks aside).

## New narrowings probed at their edges (clause 3.3 Part B)

- **`ErrWaitDelay`'s 0.** The sentence: "os/exec returns `ErrWaitDelay` only for a process that
  exited with a successful status". Checked against the Go source the module builds with
  (`os/exec/exec.go`). `Wait` turns an unsuccessful state into an `*ExitError` first and keeps it.
  `awaitGoroutines`' `ErrWaitDelay` is taken only when `err == nil`. `watchCtx` sets it only when
  its own error is nil, which means `Cancel` found the process already done, and `Wait` still
  prefers an `ExitError`. If the kill races a successful exit, the kill's state wins whenever it
  landed. The doc comment says the same. The kit's `execx` and `qa/internal/proc` produce no
  `ErrWaitDelay` of their own. A context end that falls together with an `ErrWaitDelay` is still
  flagged through `ctx.Err`/`DeadlineExceeded`, which stay verdicts. **The sentence holds.**
- **Signal-derived status.** The sentence: every reader treats a status above 128 or below 0 as
  stopped. I read each signal-derived writer's readers: meta-deploy's `ended` (a FAIL row, "exit
  143"), the VM lab (`RUN-BASH-EXIT 143`, a fail), consumer-install (`> 128` is "stopped" at
  `app.go:706` and `:805`), the status line ("exit -1", shown, never a pass), qa-lock (`Code < 0`
  is "killed"), and the five commands that return `term.ExitCode(se.ExitCode())` as their own
  exit. I also searched every comparison of a status with 125 to 149: only consumer's two, both
  "stopped". One edge does not break it: `consumer/app.go:787` wrote the launcher's
  `SignalError.ExitCode()` as the play's exit. That value comes from the runner's received
  signal, not from the child's, so it is outside the sentence's "computed from the child's
  signal" and correctly sits in the computed-value miss. The rule judges constants only, so
  `128 + 15` or `128 + int(syscall.SIGTERM)` is still flagged (a constant expression). **The
  sentence holds.**
- **Kill tests and `Signal`-guarded comparisons.** Unchanged since the first review, which
  accepted them.

## Findings

### N1. W2's owner referral is the practitioner's own decision, and it keeps a false-report form in the rule (WORK: false report; no instance in the real tree today)

Clause 3.1, upper bound: "If the [Rule] matches code that does not carry the [Hazard], the
[Class] is drawn too broadly and MUST be narrowed. [...] One report on code that does not carry
the [Hazard] is enough; there is no tolerated rate." Section 4 gives the practitioner "What
[Class] the [Defect] belongs to, and where its bounds sit (clause 3.1)" and "Which [Detector] to
use and how to express the [Rule] in it (clause 3.2)".

The report places qa-lock's five `held` returns outside the class ("qa-lock's own exits, not a
verdict about the run"). It still keeps the form that reported them (the third calibration: "a
constant returned by a function whose result also passes a child's status on [...] even when it
is the command's own exit at its edge"), and it refers the narrowing to the owner.

- **The referral quotes no section 4 bullet.** It cites clause 3.3 Part B ("not sure which"),
  but that doubt concerns whether the *excluded code* carries the hazard. The report is sure the
  five returns carry none. Its doubt is about how far one particular narrowing would reach (it
  would also spare a pre-run 127). That is a question of how to express the rule, which is the
  practitioner's. No section 4 bullet covers keeping a rule wider than its hazard. The last
  bullet covers the opposite case.
- **The form has no hazard basis on the rule's own terms.** The first two calibration forms
  give a latent hazard (one added branch makes a default 0 a pass; the runner's sentinel picks
  the side of an ordered read). Under section 3's "code nobody can safely change" they are
  defensible calibrations. The third form gives no such reason. Worse, the construction the Doc
  recommends, qa-lock's present `exitCode` (`return exitCannotRun`, `return exitInterrupted`,
  `return o.status` in one function, `qa/cmd/qa-lock/main.go:166-175`), has exactly the shape
  the third form flags. It goes unreported only because the status arrives in `outcome.status`,
  a struct field the rule does not follow. So the rule calls one shape hazardous at `held` and
  correct at `exitCode`, and the only difference is the blind spot.
- **The narrowing the report names was not attempted.** That narrowing is an exit-edge one: a
  function whose result is the command's exit code. Its Part B sentence would be the one
  findings 16 and 18 already use: at a command's own exit edge, the code is the command's
  documented contract for that verdict, and its readers read that contract. Building it, testing
  it with a before/after fixture, and confirming it by search across the command edges (qa-lock,
  consumer-install, nvidia-status, gh-account-setup and the others) is within section 4's first
  list. Section 4: "Where the work is entirely [Agent]-driven, do the work."

**Resolution:** narrow the third form. Either build the exit-edge narrowing with its sentence,
confirmed by search, and prove it both ways under clause 3.3 Part B (`held` at the red commit
flagged before and not after; a retained fixture of a pre-run 127 inside a non-edge function
still flagged). Or drop the form and record what that leaves uncaught as an in-class miss. Only
if the search finds an instance the narrower rule then misses does that gap go to the owner, and
then under section 4's last bullet, quoted. Then update the Doc, the catalogue's Calibration
paragraph, the Scope decision and the Decisions section.

### N2. The `Exit`/`ExitStatus` field-write gap is referred under the wrong bullet, and the build is the practitioner's (WORK: wrong statement; no instance in the real tree)

Section 4: leaving unbuilt a wider rule "where it was rejected because no [Instance] of it
exists today rather than because the [Hazard] cannot arise there" is one bullet. The last bullet
covers a rule left narrower because "the wider check is harder to build without \[False
positives\]".

The Scope table rejects "a write of `execx.Exit` or `ExitStatus` `Code` outside execx" with
"not built (no instance to build it on)". The Decisions section then refers it under the last
bullet (false positives). The stated reason is absence of an instance, so the quoted bullet does
not fit. The report's own argument for the W6(a) widening ("their `Code` is a child's status as
surely as `Result.ExitCode` is") applies unchanged. The check is one more `isOwnedField` term in
`reportFieldWrite`, the same shape as the `Result.ExitCode` write the rule already makes.
Searched: no such write exists outside the vendored kit.

**Resolution:** build it, with a `badverdict` fixture and its red, which is the practitioner's
work. Or keep it unbuilt and refer it under the no-instance bullet, quoted. Either way, correct
the Decisions section.

### N3. Calibration sites are placed "outside the class" while the Doc calibrates them as carrying the hazard (REPORT)

The Scope decision re-places `batch.go:95` as "the sibling class (#718), not this one", flagged
"by calibration". The Sweep says the review "re-placed six of them [...] as calibration reports
on code outside the class". But the Doc's calibration for a default 0 and an ordered read says
those forms carry the hazard in latent form. Read with that calibration, `batch.go:95` and
`promptgit.go:73` are in-class sites (fixed by `4853d243e` and `eed77531e`). Read without it,
they are false reports that clause 3.1 requires to be narrowed. The record must say one or the
other. Once N1 is resolved, qa-lock's five returns follow whichever way N1 goes.
**Resolution:** place the two first-form and second-form sites as latent in-class sites under
the recorded calibration, and correct the Sweep paragraph's "outside the class".

### N4. member-ssh's 124 is kept with no placement sentence (REPORT)

`shellStatus` still writes the bound as 124 into member-ssh's exit status
(`internal/vmtest/member.go:495`). That is a runner verdict in the place of the remote command's
status, kept on purpose and documented (SPEC-vmtest E58, with an `ERROR:` line on stderr). Its
only reachable verdict is the bound (`statusOf` never yields `runEndedByHarness` there). Finding
18's sentence does not cover it, because here project code writes the value. The report lists it
only as "`shellStatus` at member-ssh's edge". I read its callers (the u23 acceptance, x30-lab,
the 00268 repro and the vmtest black-box): none reads a non-zero as a pass, so no instance.
**Resolution:** write its sentence in the Scope decision (E58's contract, the stderr line, no
reader takes a non-zero for a pass), as finding 16 has. N1's exit-edge narrowing would cover it.

### N5. Record corrections (REPORT)

- The report says "The rule is merged at full width as built". The rule is on
  `fix-713-leftover-status`, not on F44 (`427f02550` is not an ancestor of `origin/F44`). Say
  "will merge".
- R1: the report now says truthfully that the Scope decision post-dates the sweep. That is a
  standing departure from the order the method asks for. It cannot be repaired, and any
  conformance claim must carry it.
- Technique 4's count ("102 sites in 52 files") and the two mutations rest on the report alone
  (see Reproduction).

## What holds

- The rule is blocking in go-qa's `[analyzers]` stage, listed by the driver and the catalogue,
  and its identifier resolves to a Doc that states the hazard, the origin, the calibration, the
  narrowings with their sentences, the left-out forms and the correct construction (clauses
  3.5, 3.6, 8.3 to 8.5).
- Every red of the round is a commit of its own, each fails for the stated reason, and each
  green passes (clause 3.3 Part A).
- The Python status-line change (`da1ec4a28`), read in full: `TIMED_OUT` is `None`, the type
  says `int | None`, `_inner` tests `status is TIMED_OUT` before formatting any status, and
  `run_command` is the only producer, with `_inner` and the tests as the only readers. It
  matches Go's `innerEnd` on every path the change touched: a timeout gives the timeout note
  with the output dropped in both; a signal gives `exit -n` in both; a 0 gives the text in both.
  The golden scenario `inner-killed-by-sighup` passes for Go and for the Python zipapp. Not
  parity, and not introduced by this work: Go answers a start failure (`/bin/sh` unstartable)
  with "(status line could not be run)", while the Python's `Popen` raises `OSError`. That was
  already so at `427f02550`, and the golden set has no scenario for it.
- The `qa-changed` follow-up (`7165f3d51`) pins the dangerous unconverted call site (a leftover
  on `--is-ancestor` no longer passes as "nothing to check"), and the other four call sites
  failing hard is right for each.
- The computed-value, struct, function-value and text referrals under section 4's last bullet
  quote it, give the counts (4 fixed, 0 remaining) and what to try next, and each wider check
  would flag code without the hazard (W6 row above).
