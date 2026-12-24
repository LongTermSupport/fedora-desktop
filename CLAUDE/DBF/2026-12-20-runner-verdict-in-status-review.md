# Conformance review: project_runner_verdict_in_status (issue #713)

First review. Reviewer: the `defence-before-fix` conformance reviewer (plugin 0.3.0), against
`SPEC.md` 1.1.0 sections 3, 4, 7 and 8, the toolchain contract and its Go guide.

Commits reviewed: search `7944fe02f`; red `427f02550`; sweep `a18fb616f`, `dd774c637`,
`4853d243e`, `eed77531e`, `a38048c8a`, `da1ec4a28`, `17d2e1f2e`; original fix `a49a147fa`;
catalogue `02d85fa30`; report `2306e5b10`. The rule (`src-go/qa/rules/runnerverdict.go`) and
its fixture are unchanged from `427f02550` to `2306e5b10`.

## Verdict

**The remediation does not conform yet.** The reproduction holds: the defence is red at
`427f02550` and green at the final commit through the project's entry point, and the original
fix reproduces the pass test-first. Nine findings are about the work (W1 to W9) and two about
the report (R1, R2). W1, W2, W3 and W5 must be resolved before conformance can be claimed;
the others are smaller corrections.

## Reproduction

All runs used `GOFLAGS=-p=4 GOMAXPROCS=4`, in a detached worktree of the reviewed commits
(removed afterwards) or the branch's own worktree, read only.

| Run                | Where       | What was run                                                                                                                                                                                                                                                                                                                                                      | Result                                                                                                            |
| ------------------ | ----------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| Red, entry point   | `427f02550` | `./scripts/qa-go-qa.bash --no-wait -t analyzers` (go-qa's `[analyzers]` tool, the driver over both modules)                                                                                                                                                                                                                                                       | exit 1, **29** `error[project_runner_verdict_in_status]`, `changed/run.go:608` among them                         |
| Red, driver        | `427f02550` | from `src-go/qa`: `go build -o <scratch>/drv ./driver`, `go vet -vettool=<scratch>/drv ./...`; same `go vet` from `src-go`                                                                                                                                                                                                                                        | 13 + 16 findings, exit 1 each: matches the report's 29                                                            |
| Red, fixture       | `427f02550` | `go test ./rules/ -run RunnerVerdict`                                                                                                                                                                                                                                                                                                                             | ok: every `// want` in `badstatus` and `badverdict` matched, `goodstatus`, `goodverdict`, `leftverdict` unflagged |
| Green, entry point | `2306e5b10` | `./scripts/qa-go-qa.bash --no-wait -t analyzers`                                                                                                                                                                                                                                                                                                                  | exit 0, `analyzers passed`                                                                                        |
| Green, driver      | `2306e5b10` | the same `go vet` over both modules                                                                                                                                                                                                                                                                                                                               | 0 findings, exit 0 each                                                                                           |
| Rule loaded        | `2306e5b10` | `<drv> help` lists the rule; `<drv> help project_runner_verdict_in_status` prints its Doc; it is in `All()`; the fixture test passes in the same tree                                                                                                                                                                                                             | loaded, identifier resolves                                                                                       |
| Tests              | `2306e5b10` | `go test -count=1` of `qa/rules`, `qa/changed`, `qa/cmd/qa-lock`, `qa/internal/semgrepreport`, `qa/ghscopes`, `qa/readywait`, `qa/sttrules`, `internal/metadeploy`, `internal/promptgit`, `internal/wsi`, `internal/wsipost`, `internal/pingbus/statusline/...` (golden included), `internal/vmtest`; `python3 -m unittest tests.helpers.pingbus.test_statusline` | all pass (Python: 63 tests)                                                                                       |
| Parity             | `2306e5b10` | `go test ./internal/pingbus/statusline/golden/ -args -impl=python`                                                                                                                                                                                                                                                                                                | pass, the new `inner-killed-by-sighup` scenario included                                                          |

The full `qa-changed.bash` was not run: the targeted entry point (`qa-go-qa.bash` restricted to
the analyzers tool) is the stage that carries the rule, and the remaining gates do not bear on it.

Test-first checks, each by adding the commit's new tests (unchanged) as an untracked file at the
commit's parent:

| Commit                       | Tests                                                                                                                                       | Before the fix                                                      |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| `a49a147fa` (original)       | `TestSemgrepThatLeftAProcessBehindFailsOverACleanReport`, `TestESLintThatLeftAProcessBehindFails`, `TestGitThatLeftAProcessBehindIsAnError` | all FAIL; semgrep: `{output: code:0}`, the reported pass reproduced |
| `4853d243e` (meta-deploy)    | `TestUnitWithAProcessStillHoldingItsOutputHasFailed`, `TestUnitThatCouldNotStartFailsWithTheReason`                                         | both FAIL                                                           |
| `da1ec4a28` (status line)    | golden scenario `inner-killed-by-sighup`                                                                                                    | FAIL: Go printed "timed out after 10 s"                             |
| `eed77531e` (git-prompt-git) | `TestRunFailsWhenGitIsKilled`                                                                                                               | **PASS**: the test does not fail without the fix (W4)               |

Not reproduced: the vmtest and wsi tests use the new types, so they cannot compile at the
parent. That is expected and is not a finding.

## Findings

### W1. The VM lab still writes the harness's verdict into run.bash's status (WORK: missed instance and wrong statement; present in the real tree)

Clause 3.4: "Each fix MUST address the [Hazard] rather than the [Rule]. [...] What is forbidden
is a change that turns the [Rule] green whilst leaving the failure mode intact".

Search finding 13 named the failure mode: the bound's 124 and the harness's 1 become run.bash's
`RUN-BASH-EXIT <rc>` line, and `helpers/vmtest/transcript.py:157-162` reports them as "run.bash
exit N: provisioning failed in the guest". After `17d2e1f2e`, `shellStatus`
(`src-go/internal/vmtest/guest.go`) still maps `runTimedOut` to 124 and `runEndedByHarness` to 1,
and `run.go:301` writes that value into the same line. `transcript.py` reads it with run.bash's
meaning, and a run.bash that exits 124 by itself still cannot be told from the bound. The rule
went green only because the value now passes through `runEnd.status`, a struct field: that is the
"verdict written as text" and "struct of the caller's own" form, which the report lists as an
in-class miss.

The report says finding 13 was caught and fixed, and that "each fix gives the verdict a value of
its own and leaves the status as the child gave it". For the transcript edge, both statements are
wrong. The member-ssh part of finding 13 is fixed.

No pass can come from this, but the mislabel that finding 13 records is still there.
**Resolution:** carry the harness's verdict to the transcript in a line of its own, judged by
`transcript.py` before `RUN-BASH-EXIT`. The alternative is to place this part of finding 13
explicitly: say why a provisioning bound and a harness-ended run are correctly run.bash's fail
(the consumer path already records that design), and settle the collision with run.bash's own 124.
Then correct the report.

### W2. The qa-lock flags were either false reports or remain unfixed (WORK: false report, or a missed instance hidden by a blind spot; the code is in the real tree)

Clause 3.1, upper bound: "If the [Rule] matches code that does not carry the [Hazard], the
[Class] is drawn too broadly and MUST be narrowed. [...] One report on code that does not carry
the [Hazard] is enough". Clause 3.4 is quoted under W1.

At `427f02550` the rule flagged eight constants in `src-go/qa/cmd/qa-lock/main.go`. Five of them
(lines 101, 112, 119, 122, 127, in `held`) are qa-lock's own exits: a usage error, a missing
toolchain line, an interrupted lock wait, a lock error, a release error. None is a runner's
verdict about a run, and in most of these cases the child never started. The search placed
finding 17 as "read consistently (no hazard found)": 2 is "cannot run" to every reader. That is
the same argument the report accepts to place `go-tool.bash` (finding 16) outside the class.

At the final commit these five returns are unchanged. The rule is green only because the child's
status now reaches `held` through `outcome.status`, a struct field the rule does not follow, and
`exitCode` writes the same constants beside it.

So one of two things is true. If the five carry no hazard, they are false reports and the rule
must be narrowed. The likely line is a constant returned before any run, or at a command's
exit-code edge, which the rule's own Doc recommends ("translates it at its edge"). If they do
carry the hazard, they are unfixed and hidden by the blind spot. The report places 17 as
"caught by the rule (eight constants)" and reconciles neither reading with the search. The
leftover half of the qa-lock fix is the sibling class (#718) and is correct.
**Resolution:** decide which it is. Narrow with a Part B sentence and a fixture, or fix the five
for real. Either way, re-place finding 17 consistently with finding 16.

### W3. Meta-deploy: a false flag, a misplaced finding, and a behaviour change on a wrong mechanism (WORK: false report and wrong statement; the statements are in the real tree)

Clauses 3.1 (upper bound) and 3.3 Part B (a recorded reason must be true and confirmed). Section 4
gives the practitioner the decision on correct behaviour, "What the correct behaviour is at each
[Instance]", but not the right to record a false reason for it.

- `batch.go:95` was flagged as "a status that starts at 0, a success no child reported". The 0
  could survive only on two paths. One is `err == nil`. The other is `exec.ErrWaitDelay`, which
  os/exec returns only when the command otherwise succeeded. On both, the unit itself exited 0.
  The old code dropped the leftover verdict beside a true status. That is the sibling class
  (#718), not this one, so finding 3 is misplaced and the flag is a false report. Lines 86 (1)
  and 104 (127) are genuine instances.
- The new FAIL is justified in `ended()` ("cut off: the runner ended the run"), in `list.go` M7
  ("a unit the runner ended") and in the `4853d243e` message. The kit's `execx` sets no process
  group (`sysProcAttr` is nil unless a credential or user namespace is asked for), and
  `WaitDelay` kills only the direct child, which has already exited. The process left behind
  keeps running; meta-deploy only stops reading the output after the grace. The unit did end on
  its own, with status 0.
- The change reverses deliberate, tested behaviour (`59036746f`), which the searcher flagged as
  "Unsure whether the owner means it". After it, a deploy unit that leaves a process holding the
  terminal fails, and its plan's acceptance is skipped, in a run the owner relies on.

**Resolution:** correct the mechanism in the code comment, M7, the report and the catalogue.
Re-place finding 3 under the sibling class, or say why it is in this one. Decide FAIL, or PASS
with the verdict shown in the row, on the true basis, and record that basis.

### W4. git-prompt-git was flagged without the hazard, and its test passes without the fix (WORK: false report at a site, wrong statement; the site was changed, the form stays in the rule)

Clause 3.1 upper bound (quoted under W2). Clause 3.3 Part C: "[Rules] are software, and SHOULD be
built test-first".

At `427f02550`, `promptgit.go:73` read `exitErr.Code > 0`. A kill's -1 is not above 0, so it
fell to `a.fail(term.ExitFailure, err)` and was never passed through as git's status. The
`eed77531e` message itself says the code "held". `TestRunFailsWhenGitIsKilled` passes on the
unfixed code (reproduced above). The report says each fix "carries a test that fails without
it", which is not true here.

The `positive` fixture's reason ("a kill's -1 falls with 0 on the side that is not a refusal")
does describe a real hazard where the other branch is a pass, but not at this site.
**Resolution:** either record the calibration that the ordered form is flagged whichever branch
follows, because the reader's correctness depends on the runner's sentinel (put it in the Doc and
the hazard sentence), or narrow. Correct the report's test claim.

### W5. The search did not saturate; a third technique is owed (WORK: missing step; possible missed instances)

Clause 3.1: "A second technique that turns up new [Instances] means a third is owed", and
"Where a later technique shows that two earlier checks shared a blind spot, they were one
technique, and a third is owed". Clause 3.4: "The count MUST be corroborated independently".
Section 4 gives the bounds of the class to the practitioner.

The report admits that no third technique was run and leaves saturation "for the conformance
review". That work was the practitioner's to do. Beyond that, the red run found sites neither
technique had found, and the record does not mention them:

- `wsi/app.go:321`, `323`, `325` (`exitCodeOf`)
- `wsipost/app.go:232`
- `vmtest/lab.go:348` (`helperExitCode`, which the report files under finding 13 although the
  search never named it)
- `pingbus/statusline/statusline.go:295` (`notStarted`)
- `promptgit.go:73`

The rule is not a technique. But five functions that both techniques missed show that the two
shared a blind spot (made-up statuses in helper functions that format messages). W6 shows forms
that are still missed.
**Resolution:** run a third technique that is independent of the first two (for example, a
reading of every function that returns or stores a child's status, by caller graph from each
runner's `Run`, `Foreground` and `Start`), record what it found, and reconcile.

### W6. Forms the rule misses that no record names, with an unplaced instance (WORK: unrecorded forms; one instance in the real tree)

Clause 3.1 (the class bounded both ways; "MUST be widened until it catches them" for any instance
found). The reviewer's brief: "a part the rule misses may have no search finding".

- (a) The rule knows `proc.Result.Code`, `execx.Result.ExitCode`, an error type's `Code` and
  `os.ProcessState.ExitCode()` as status sources, but not the kit's `execx.Exit.Code`
  (`Foreground`) or the `Code` of `Start`'s result.
- (b) It flags only constants: a verdict written as a computed value is not seen.
- (c) The Doc's own "slot reached only from a function in a package that does not import the one
  holding the status" is missing from the report's table of parts.

Instance of (a) and (b) together: `src-go/internal/consumer/app.go:787-790`. `code := exit.Code`
from `Foreground` is overwritten with `pr.stop.ExitCode()`, the launcher's stop verdict, and is
then shown as "stopped part way (exit N)" for a play that exited 0 or never started. It is
display-only and cannot cause a pass, but it is in the class and is neither placed nor fixed.
**Resolution:** add (a), (b) and (c) to the Scope table and the Doc, each with a `leftverdict`
fixture. Widen for (a), which fits the existing shape cheaply, or refer it under section 4's
last bullet. Fix or place `consumer/app.go:787`.

### W7. The signal-derived narrowing sentence is partly false (WORK: wrong statement; the Doc and report are in the real tree)

Clause 3.3 Part B: "Can the [Practitioner] write down why the [Hazard] cannot arise in the code
being excluded? [...] confirm it by search".

The sentence reads "a signal-derived status is how the kernel reported the child's end, not a
value the runner decided". That is not true where the runner sent the signal itself. `execx`'s
`Cancel` sends SIGTERM when the context ends (`execx.go:187`), and `qa/internal/proc` kills the
group at a timeout. A runner's own kill reaches readers as 128+n or -n: for example, meta-deploy's
`ended()` turns a cancelled run into "exit 143". The second half of the sentence, that every
reader reads such a status as stopped, is what keeps the hazard out, and the search did confirm
it for finding 15's readers.
**Resolution:** rewrite the sentence around the hazard (no reader treats a status above 128, or
below 0, as a pass), confirm it by search, and update the Doc, the catalogue and the report.

### W8. The sweep scope leaves out JavaScript (WORK: scope; no instance found)

Clause 3.4: "[Sweep] all first-party source in every language where the pattern can occur".

The GNOME extensions start subprocesses and read their exit statuses
(`extensions/speech-to-text@fedora-desktop/extension.js:1652`, `recorderLaunch.js:33`,
`remote-desktop-toggle@fedora-desktop/extension.js:37`,
`dock-recovery-on-unlock@fedora-desktop/extension.js:103`). Neither the search nor the report
covers JavaScript, and the report's language list also omits the YAML that the search did read.
A spot check of these four sites found the status kept apart from the kill (`null`, or
"signal N"), so no instance.
**Resolution:** add JavaScript and YAML to the recorded scope, with what was found.

### W9. The entry point's green run was left to the reviewer (WORK: missing step; no instance)

Clause 3.5: "The [Practitioner] MUST run the invocation the project uses to accept changes, over
everything that invocation covers, and see the [Rule] reported there."

The report says the entry point's green run "is recorded by the conformance review", and shows
only direct driver runs. The reviewer's entry-point runs above (red 29, green pass) now exist,
but they are not the practitioner's.
**Resolution:** the practitioner runs `./scripts/qa-changed.bash` (or `scripts/qa-go-qa.bash`) on
the final commit and records it.

### R1. The Scope decision is not shown to predate the sweep (REPORT)

The reviewer's checklist requires the Scope decision to be written before the sweep. The report
file first appears in `2306e5b10`, after every sweep commit, and the search file holds no scope
decision. **Resolution:** state when the section was fixed. If it was after the sweep, say so.

### R2. Record corrections (REPORT)

- The report does not record the five rule-only finds (W5), and it attributes `lab.go:348` to
  search finding 13.
- The Fixes table's "Findings" column counts sites, but reads as search-finding numbers (for
  example, `a18fb616f | 4`).
- "Every finding was examined individually [...] each carries a test that fails without it" is
  false for `eed77531e` (W4).
- Finding 18's sentence "every reader fails on it" does not hold for
  `files/var/local/claude-yolo/lib/agent-bus-membership.bash:117-123`, which only logs. The
  hazard is still absent there, so reword rather than re-place.
- Each verdict claim above (W1, W2, W3, W7) also needs its sentence corrected in the report and
  in the catalogue section.
- Quotations checked against `SPEC.md`: every one is verbatim (line breaks aside).

## What holds

- The rule exists in the project's own host, is blocking in go-qa's `[analyzers]` stage, is
  listed in `All()`, the catalogue and the driver's help, and its identifier resolves to a Doc
  that states the hazard, its origin and the correct construction (clauses 3.5, 3.6, 8.3, 8.4,
  8.5).
- The red run is its own commit, reproduced both from a fresh checkout and through the entry
  point, and the fixture covers every flagged, clean and left-out form (clause 3.3).
- The search predates the rule (`7944fe02f`). Every search finding is placed somewhere, though W2
  and W3 contest two of the placements. The sibling class is filed (#718). The next wider rule is
  named, with a reason grounded in the hazard.
- The owner referral quotes section 4's last bullet verbatim, gives the counts (2 fixed, 0
  remaining) and what to try next.
- The original defect is fixed last, and its test reproduces the reported pass before the fix.
- The ordered semgrep reads now use `semgrepreport.Judged` (0 or 1), so a kill's -1 is a run
  that did not judge.
- The pingbus fix keeps parity: the golden scenario fails the old Go and passes both the Go and
  the Python zipapp, and the Python unit test pins the same.
