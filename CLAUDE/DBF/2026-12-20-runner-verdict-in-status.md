# Defence Before Fix report: runner verdict written into the child's exit status (issue #713)

## Specification followed

Method specification `SPEC.md` version 1.1.0, fetched by the refresh script of the
`defence-before-fix` plugin 0.3.0 (`DETECTOR-SPEC.md` 1.0.0 and `TOOLING-SPEC.md` 0.2.0 fetched
with it). Every quotation below is from that copy.

## Toolchain

- Languages the class can occur in: Go (both modules, `src-go` and the nested `src-go/qa`),
  Python (`helpers/`, the pingbus status line's twin), and bash. The Go guide
  (`references/toolchain/go.md`) and the toolchain contract were used; Python and bash were
  covered by the search only (see the Scope decision).
- Toolchain: go-qa-ci's `go-qa`, pinned by the `tool` directive of `src-go/qa/go.mod` and
  configured by `src-go/qa/go-qa.toml`, whose `[analyzers]` stage runs the project rules through
  `./driver`. Entry points: `scripts/qa-go-qa.bash` (the Go gate), run by `scripts/qa-changed.bash`
  (diff mode) and `scripts/qa-all.bash` (full).
- Listing: `CLAUDE/GoProjectRules.md` (the catalogue table) and the driver's own help
  (`<driver> help`, the driver built from `src-go/qa/driver`).
- Identifier resolution: `<driver> help project_runner_verdict_in_status` prints the rule's doc;
  the catalogue section of the same name carries the proofs.
- Single-rule harness: `analysistest.Run` in `src-go/qa/rules/runnerverdict_test.go` over
  `testdata/runnerverdict`.
- Sweep command: `go build -o <scratch>/drv ./driver && go vet -vettool=<scratch>/drv ./...`
  from `src-go/qa`, then the same `go vet` from `src-go`.
- Rule host: the project's own rule host, `src-go/qa/rules` (a `go/analysis` analyzer), the second
  place in the contract's rule-host order: no existing rule or configuration detects the class,
  and the project's own host is where its Go defect classes live (CLAUDE.md, "Defence Before Fix").
  No new detector was added, so the entry point did not change.
- Calibration: the project's recorded one (rules run over non-test files of both modules; the
  rule's scope is `generic` in `src-go/qa/rules/scope.go` and
  `CLAUDE/Plan/00270-go-repo-split/rule-scopes.tsv`).

## Defect and class

Originating instance: `src-go/qa/changed/run.go:607-610` (`runCmd`): a run with
`Leftover && Code == 0` had its `Code` rewritten to 1. For semgrep 1 is "findings", so the
semgrep check read its clean report and passed after the runner had killed a process.

Class: a process runner's own verdict about a run (a process left over, a timeout, a kill, a
start failure, the harness ending it) written into the child's exit status, where a caller reads
the status with the child tool's own meaning.

Hazard: the runner's failure is taken for an answer of the tool, so a run the runner cut short
can pass.

The defect was reported as a behaviour (a check passed over a killed run). That behaviour is
pinned by a test a runner executes: `TestSemgrepThatLeftAProcessBehindFailsOverACleanReport`
(`src-go/qa/changed/checks_test.go`).

## Rule

`project_runner_verdict_in_status`, a `go/analysis` analyzer in
`src-go/qa/rules/runnerverdict.go`, registered in `All()`. Message: what was found, then
"(project_runner_verdict_in_status): carry the runner's verdict in a field of its own, judged
before the child's status, and leave the status as the child gave it". Documentation: the
analyzer's `Doc` (printed by the driver's help) and the section of the same name in
`CLAUDE/GoProjectRules.md`.

Width: in non-test files, (1) a write of the runner's status field outside its runner
(`proc.Result.Code` outside `qa/internal/proc`, `execx.Result.ExitCode` outside `execx`); (2) a
constant written into a status slot, a local or a function result holding a child's status,
found to a fixed point and across packages by an exported fact (any constant but 0; 0 only as the
slot's default or on a branch on a runner verdict with no error beside it); (3) an ordered
comparison of a status a kill leaves at -1 with a constant.

Deliberate exclusions, each a fixture form in `testdata/runnerverdict/src/fix/internal/leftverdict`
or `goodstatus`: a signal-derived status (`128+n`, `-n`), which is how the kernel reported the
child's end; a test of the kill itself (`< 0`, `>= 0`); an ordered comparison guarded by the
error's `Signal`; test files, whose fake results are the input under test and are read by no
production caller.

Next wider rule considered and not built: "every comparison of a child's status with a value
other than 0". It would flag correct reads of a tool's own meaning (git's `== 1` "no", semgrep's
`Judged`), where no runner verdict is encoded, so the hazard cannot arise in what it would add.

## Proof

Red, committed on its own before any fix: commit `427f02550`. From `src-go/qa`,
`go build -o <scratch>/drv ./driver && go vet -vettool=<scratch>/drv ./...` reported 13 findings,
and the same `go vet` from `src-go` 16, among them the originating
`changed/run.go:608:3: the runner's exit status rewritten outside the runner (project_runner_verdict_in_status): ...`. The fixture (`runnerverdict_test.go`) proves each
flagged form (`badstatus`, `badverdict`), the clean forms (`goodstatus`, `goodverdict`) and the
left-out forms unflagged (`leftverdict`).

## Independent search

The searcher's file: `CLAUDE/DBF/2026-12-20-runner-verdict-in-status-search.md` (commit
`7944fe02f`), written before the rule existed and without sight of it, keeping out
`src-go/qa/rules/`, `.semgrep/`, `src-go/vendor/` (read only to learn `execx`'s encodings) and
the daemon's tree.

Techniques: a text search (every status assignment, comparison with a non-zero value and ordered
comparison in Go, bash, Python and YAML; the census of who reads `Leftover` and `TimedOut`) and
a reading of every runner's callers (all of `qa/changed`'s `runCmd` callers, the vmtest path into
`transcript.py`, both status-line twins, meta-deploy, `go-tool.bash`, `run.bash`).

- Text search found what reading could not have scaled to: the full list of status comparisons
  across four languages, the `>= 2` semgrep reads (findings 9, 10), the `Leftover` census (the
  sibling class) and the bash `timeout` sites (18).
- Reading found what text search could not have: runCmd's 1 reaching git probes as "no such ref"
  or "no merge base" (4, 5), the Stdout note that saved eslint by accident (6) and hid the reason
  (8), meta-deploy's `ErrWaitDelay` to 0 to PASS (3), which has no comparison to grep for, the
  SIGHUP and timeout sentinel collision (11, 12), and the vmtest path from 124 to a product FAIL
  (13, 14).

The rule caught every Go instance the search found, at the writer or at the reader; none needed
the rule widened. The second technique found instances the first missed, and the search file
records no third technique, so saturation as clause 3.1 states it ("A second technique that
turns up new [Instances] means a third is owed") is not shown by the file; this is stated here
for the conformance review rather than claimed met.

## Scope decision

Class sentence, unchanged: a process runner's own verdict about a run (a process left over, a
timeout, a kill, a start failure, the harness ending it) written into the child's exit status,
where a caller reads the status with the child tool's own meaning.

Parts of the sentence and whether the rule detects them:

| Part                                                          | Detected | Shown by                                                                         |
| ------------------------------------------------------------- | -------- | -------------------------------------------------------------------------------- |
| verdict written into the runner's own result field            | yes      | `badverdict` fixture; real `changed/run.go:608`                                  |
| verdict written into a local or result holding a status       | yes      | `badstatus` fixture (124, 127, -1, 1, a default 0); real metadeploy, wsi, vmtest |
| the same through another function or package                  | yes      | `statuslib` fixture (the fact); real wsi readers, vmtest `stream`                |
| a kill's -1 read by order as a tool status                    | yes      | `badverdict` fixture; real `checks.go:679`, ghscopes, readywait, sttrules        |
| verdict carried in a struct of the caller's own, map, channel | no       | `leftverdict` (`caught`, `mapped`): in-class miss                                |
| a 0 on a branch that names no verdict but is one              | no       | `leftverdict` (`startFailure`): in-class miss                                    |
| verdict written as text parsed by another program             | no       | `leftverdict` (`transcriptLine`): in-class miss                                  |
| the same construct in bash or Python                          | no       | no Go rule reads them: in-class miss                                             |

Every finding of the search file:

- Caught by the rule: 1 (`run.go:608`), 2 (`checks.go:679`), 3 (`batch.go:86/95/104`), 9 and 10
  (the ordered reads), 11 (`statusline.go:288/295`), 13 (vmtest `guest.go:123`, `steps.go:128`,
  `consumer.go:148/152/157`, `lab.go:348`), 17 (`qa-lock/main.go`, eight constants).
- Caught at their writer: 4, 5, 6, 7, 8 read the 1 that finding 1 wrote; the rule flags that
  write, and the original fix removes it for every reader.
- Inside the class, missed by the rule: 12 (`helpers/pingbus/statusline.py`, Python) and 14 (the
  vmtest transcript's `RUN-BASH-EXIT -1`, a status written as text and parsed by Python). Both
  are fixed (see Fixes); the rule is left narrower on the owner route below.
- Outside the class, each with clause 3.3 Part B's sentence:
  - 15 and the `128+n` part of 19: "a signal-derived status is the kernel's report of how the
    child ended, not a value the runner decided, and every reader reads it as stopped". Confirmed
    by the search's reading of each reader (`internal/consumer/app.go`,
    `internal/setuprclone/app.go`, `run.bash`) and by the `signalled` and `goodstatus` fixtures.
  - 16 (`scripts/lib/go-tool.bash`): "2 is the gate contract's cannot-run for both the wrapper
    and the gate it runs, so no reader reads it with any other meaning". Confirmed by the
    search's reading of its callers.
  - 18 (bash `timeout` sites): "the status read is timeout(1)'s own documented one, produced by
    the program the caller runs rather than written by project code, and every reader fails on
    it". Confirmed by the search's text hits, each read.
- Sibling class (a `Leftover` kept beside the status and then dropped): no verdict is written
  into the status, so it is not this class. Filed as issue #718. Its qa-lock instance was fixed
  here with finding 17.

Decisions and the clauses they rely on:

- The rule was not widened for the in-class misses. Clause 3.1: "If an independent search finds
  [Instances] the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be
  widened until it catches them." It is left narrower because each wider check would match code
  that does not carry the hazard: a project struct's int field is the caller's own verdict as
  often as a child's status (`qa-changed`'s `checkResult.code` is a check's verdict); a branch
  that names no verdict also holds for a nil error, where 0 is the child's success; a string
  holding a number is any number; and a semgrep rule cannot tell which Python int is a
  returncode. That is section 4's last bullet, quoted under Decisions referred to the owner; the
  instances the search found there (12, 14) are fixed.
- The exclusions under Rule (signal-derived status, the kill test, the `Signal` guard, test
  files) are narrowings. Clause 3.3 Part B: "Can the [Practitioner] write down why the [Hazard]
  cannot arise in the code being excluded? If they can, the exclusion is a [Narrowing], it is
  theirs to make, and they record that sentence." The sentences are in the rule's `Doc` and the
  `leftverdict` fixture.
- The next wider rule was rejected on the hazard, not on the absence of instances. Clause 3.1:
  "the record MUST also name the next wider [Rule], the one with the [Instance]'s distinguishing
  detail dropped, and state why it was rejected."

## Sweep and count

Scope: first-party Go in both modules (`go vet ./...` excludes `vendor/`); the rule's own
fixtures excluded. Clause 3.4: "Where a project has recorded no such decision, [Sweep] all
first-party source in every language where the pattern can occur, and exclude generated code and
vendored dependencies", and "A [Rule]'s own [Fixtures] under clause 3.3 are never [Instances]".
Python and bash were swept by the independent search only (findings 12, 16, 18).

Count at the red commit: 29 (13 in `src-go/qa`, 16 in `src-go`). No narrowing was applied to
reduce it. Count now: 0 in both modules.

## Fixes

Every finding was examined individually; each fix gives the verdict a value of its own and leaves
the status as the child gave it, and each carries a test that fails without it.

| Commit      | Findings | Fix                                                                                                                                                   |
| ----------- | -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `a18fb616f` | 4        | the ordered semgrep reads (`changed`, `ghscopes`, `readywait`, `sttrules`) use `semgrepreport.Judged` (0 or 1 only); one pattern, each read examined  |
| `dd774c637` | 8        | qa-lock: `runCommand` returns an outcome (how it ended, the status only for an exit); a leftover is "not run to an exit"; `exitCode` at the edge      |
| `4853d243e` | 3        | meta-deploy: `exec` returns a `unitEnd` (the runner's failure, then the status); a leftover and a start failure FAIL with the reason; M7 updated      |
| `eed77531e` | 1        | git-prompt-git: the kill decided (`Signal == 0`) before the ordered read                                                                              |
| `a38048c8a` | 4        | speech-to-text: `exitCodeOf` and `exitCode` replaced by `exited`/`endText`/`silentReason`, a status only for an exit                                  |
| `da1ec4a28` | 2        | pingbus status line: `runInner` returns an `innerEnd`; the Python twin's `TIMED_OUT` is `None` (finding 12); golden scenario `inner-killed-by-sighup` |
| `17d2e1f2e` | 6        | VM lab: `runEnd` from `statusOf`, `stream`, `attended`, `provision`; `shellStatus` at the transcript and member-ssh edges; `helperExited`             |
| `a49a147fa` | 1        | the original (below)                                                                                                                                  |

Finding 14 was fixed with commit `17d2e1f2e`: a kill now reaches the transcript as `128+n`, which
`transcript.py` parses as a failed provisioning. No instance was satisfied by suppressing the rule
or by leaving the hazard in place. meta-deploy's change of behaviour (a unit that leaves a process
holding its output now fails, where it passed) had no recorded owner decision behind the old
behaviour: it came in as an agent's review fix, and issue #488 records none.

## Decisions referred to the owner

The class left partly undefended: the rule does not catch a verdict carried in a struct of the
caller's own, a map or a channel; a 0 on a branch that names no verdict; a verdict written as
text parsed by another program; or the construct in bash or Python. Section 4's bullet: "Leaving
a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the
reason is that the wider check is harder to build without [False positives] rather than that the
[Hazard] is absent from what it would add. The [Instances] the search found are fixed regardless;
what stays with the [Owner] is the [Class] left partly undefended."

- Fixed: 2 (findings 12 and 14). Remaining known instances: 0.
- What stopped the widening: each wider check matches code without the hazard (see Scope
  decision).
- What to try next: a rule that follows a status from a runner's result into a struct field of
  the caller's own and flags a constant written into that same field (tractable within one
  package, as the rule's facts already do for functions); for Python, a semgrep taint rule from
  `proc.returncode` to a constant in the same return slot.
- The rule is merged at full width as built; it is not weakened.

## Permanence

The rule is in `All()` (`src-go/qa/rules`), so the driver go-qa's `[analyzers]` stage runs
(`src-go/qa/go-qa.toml`, `driver = "./driver"`) loads it over both modules. That stage is part of
`scripts/qa-go-qa.bash`, which `scripts/qa-changed.bash` runs in diff mode and
`scripts/qa-all.bash` runs whole; a finding fails the gate. The project's CI
(`.github/workflows/qa.yml`) runs `qa-changed.bash` in diff mode on a `ci/` branch and a
protected push, and `qa-all.bash` on the release flow (read, not changed). The green run of the
entry point on this branch, `./scripts/qa-changed.bash --base origin/F44`, is recorded by the
conformance review; the driver run directly reports 0 findings over both modules.

## Toolchain and detector gaps

None for Go. No Go rule reads Python or bash; for those the project's route is a semgrep rule in
`.semgrep/` (CLAUDE.md), and no semgrep rule was built because the wider check would match
correct code (referred above, not a toolchain gap).

## The original defect

Commit `a49a147fa`: `runCmd` no longer touches the status. A leftover is a `*leftoverError`
returned beside the result, so every caller sees it before the status: the checks (`exec`,
`eslint`, `semgrep`) turn it into the check's failure with the output kept and what was left
named (`checkFailedOr`); the git and `go list` callers stop with it as the cause.
`TestSemgrepThatLeftAProcessBehindFailsOverACleanReport` reproduced the pass (semgrep Code 0,
`Leftover`, a clean report) before the change and passes after it;
`TestESLintThatLeftAProcessBehindFails` and `TestGitThatLeftAProcessBehindIsAnError` pin the
other callers.

## Conformance review

Pending: the conformance review has not run. No conformance is claimed.
