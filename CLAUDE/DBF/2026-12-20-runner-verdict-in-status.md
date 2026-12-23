# Defence Before Fix report: runner verdict written into the child's exit status (issue #713)

## Specification followed

Method specification `SPEC.md` version 1.1.0, fetched by the refresh script of the
`defence-before-fix` plugin 0.3.0 (`DETECTOR-SPEC.md` 1.0.0 and `TOOLING-SPEC.md` 0.2.0 fetched
with it). Every quotation below is from that copy.

## Toolchain

- Languages the class can occur in: Go (both modules, `src-go` and the nested `src-go/qa`),
  Python (`helpers/`, the pingbus status line's twin and the VM lab's transcript judge), bash,
  YAML (Ansible's `rc` reads) and JavaScript (the GNOME extensions, which start subprocesses
  and read their exit statuses). The Go guide (`references/toolchain/go.md`) and the toolchain
  contract were used; Python, bash, YAML and JavaScript were covered by the searches only (see
  the Scope decision).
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
(`proc.Result.Code` outside `qa/internal/proc`; `execx.Result.ExitCode` and the `Code` of
`execx.Exit` and `execx.ExitStatus` outside `execx`, the last two added in the second review
round); (2) a
constant written into a status slot, a local or a function result holding a child's status (from
a runner's result, an error's `Code`, the `Code` of the kit's `execx.Exit` or
`execx.ExitStatus`, or `os.ProcessState.ExitCode()`), found to a fixed point and across packages
by an exported fact (any constant but 0; 0 only as the slot's default or on a branch on a runner
verdict with no error beside it); (3) an ordered comparison of a status a kill leaves at -1 with
a constant.

Calibration, each form flagged whichever paths follow it, because whether it carries the hazard
is decided by code the rule does not follow: a default 0 (it becomes a pass no child reported
when one branch is added); and an ordered comparison (the side a kill's -1 lands on is chosen by
the runner's sentinel, not by the reader). Under this calibration both forms carry the hazard in
latent form, so the sites they found are in-class sites (Scope decision). The first review round
had a third form, a constant returned by a function whose result also passes a child's status
on, even at a command's own exit edge; it had no hazard basis and is replaced by the exit-edge
narrowing below (the second review's N1).

Narrowings, each a fixture form in `testdata/runnerverdict/src/fix/internal/leftverdict`,
`goodstatus` or `qa/cmd/edgelock`, with its clause 3.3 Part B sentence:

- A constant returned by a command's exit edge that holds no outcome of a run: "such a constant
  is about the command's own work (its usage, its lock), its only reader is whoever reads the
  command's exit, and that reader reads the command's documented contract". An edge is a
  function, never a method, every use of which is a call whose result goes to `os.Exit` and
  nowhere else: `os.Exit`'s argument, assigned to a local only `os.Exit` is given, returned
  straight by an edge, or passed by one straight through a generic call it returns whose
  constraint names no type (`emit.Finish`'s code). An edge holds an outcome when it has a
  runner's result, a status field, a local holding a status, or a call of a function that gives
  one. The last two, the constraint and the methods came in round 4 (see Fourth round), which
  also ended the sparing of qa-lock's `held` described at the end of this item.
  The third review's X1 disproved the wider form this replaces, which spared every constant of
  every function the edge relation reached. Now judged, each red at `46a499dfd` or `f80f5f78b`
  in `edgerun` and `edgereach`: a constant in a function that holds the run's outcome
  (`os.Exit(run())` with `run` starting the child, or an edge returning such a function's call
  straight), and one in a function whose result is also compared, handed on as a value, called
  by a function that is no edge, given to a function that can read it, or held in an exit local
  that is read first. An exported function of a package other than `main` is no edge, because its
  callers there are not seen. An assignment to a local inside an edge is still judged. An edge
  is known only in the package that calls `os.Exit` (a fact travels from callee to caller, and
  the edge relation runs the other way). First proof, of the wider form, both ways: the red fixture `edgelock` (qa-lock's `held` at `427f02550`, no
  `want`) failed with five reports at `fe8af843b` and passes at `566abded6`, where the retained
  fixture, `runCommand`'s pre-run 127 in a function that is not an edge, is still flagged. Over
  the real red commit, `427f02550` with the new rule file, the driver reports 24 where the old
  rule reported 29: `held`'s five (`qa-lock/main.go:101`, `112`, `119`, `122`, `127`) are gone,
  and `runCommand`'s three (`155`, `157`, `160`) stay. Search: see the exit-edge search under
  Independent search.

- A signal-derived status (`128+n`, `-n`): "it can be the runner's own kill (execx's Cancel
  sends SIGTERM, `qa/internal/proc` kills a timed-out group), but every reader in this repository
  treats a status above 128 or below 0 as stopped, never as a pass or an answer of the tool".
  Confirmed by reading every `128 +` and `-int(...Signal)` site of both modules and its reader
  (meta-deploy's `passed`, the VM lab's `ok` and its transcript, open's and setup-rclone's exit
  codes, the status line's note, consumer-install's and gh-account-setup's exits) and the first
  search's readers of finding 15.

- A 0 on an `exec.ErrWaitDelay` branch: "os/exec returns `ErrWaitDelay` only for a process that
  exited with a successful status (its doc; `exec.go` sets it only when `Wait`'s error is nil), so
  the 0 is the child's own". Proof: `leftverdict`'s `waitDelay` was flagged at `3d3752d96` and is
  not at `3e4df366e`.

- A test of the kill itself (`< 0`, `>= 0`) and an ordered comparison guarded by the error's
  `Signal`: the kill is decided before the status is read.

- Test files: their fake results are the input under test and are read by no production caller.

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

Red of the first review's rule changes, committed on its own: `3d3752d96` (the `Exit` and
`ExitStatus` sources not reported, the `ErrWaitDelay` 0 reported); green `3e4df366e`.

Mutation evidence (go-qa-ci's ask C), each run against `3e4df366e`'s fixture with one part of the
rule disabled and not committed. It rests on this report alone: the second review could not
reproduce it without editing the tree.

- The cross-package fact disabled (`ImportObjectFact` never consulted in `statusResults`): the
  test fails with `badstatus/bad.go:120: no diagnostic was reported matching "124, a value the runner decided"` (`imported`, whose status comes from `statuslib.StatusOf`), and only that
  `want` goes silent.
- The ordered comparison check disabled (`checkOrdered` not run): every ordered `want` goes
  silent, five of five: `badverdict/bad.go:68`, `badverdict/bad.go:74`,
  `badstatus/bad.go:144`, `152` and `159`.

## Independent search

The searcher's file: `CLAUDE/DBF/2026-12-20-runner-verdict-in-status-search.md` (commit
`7944fe02f`), written before the rule existed and without sight of it, keeping out
`src-go/qa/rules/`, `.semgrep/`, `src-go/vendor/` (read only to learn `execx`'s encodings) and
the daemon's tree.

Techniques 1 and 2 (the searcher's): a text search (every status assignment, comparison with a
non-zero value and ordered comparison in Go, bash, Python and YAML; the census of who reads
`Leftover` and `TimedOut`) and a reading of every runner's callers (all of `qa/changed`'s
`runCmd` callers, the vmtest path into `transcript.py`, both status-line twins, meta-deploy,
`go-tool.bash`, `run.bash`).

- Text search found what reading could not have scaled to: the full list of status comparisons
  across four languages, the `>= 2` semgrep reads (findings 9, 10), the `Leftover` census (the
  sibling class) and the bash `timeout` sites (18).
- Reading found what text search could not have: runCmd's 1 reaching git probes as "no such ref"
  or "no merge base" (4, 5), the Stdout note that saved eslint by accident (6) and hid the reason
  (8), meta-deploy's `ErrWaitDelay` path (3), which has no comparison to grep for, the SIGHUP and
  timeout sentinel collision (11, 12), and the vmtest path from 124 to a product FAIL (13, 14).

The red run found five sites neither technique had named, so the two shared a blind spot (a
status made up in a helper function that formats a message): `wsi/app.go:321`, `323`, `325`
(`exitCodeOf`), `wsipost/app.go:232` (`exitCode`), `vmtest/lab.go:348` (`helperExitCode`,
which the first report wrongly filed under finding 13), `pingbus/statusline/statusline.go:295`
(`notStarted`) and `promptgit.go:73`. All were fixed in the sweep (`a38048c8a`, `17d2e1f2e`,
`da1ec4a28`, `eed77531e`). By clause 3.1 the two were one technique for that shape, and a third
was owed.

Technique 3 (the practitioner's, first review round): a caller-graph reading from each runner's
entry points (`execx`'s `Run`, `Foreground` and `Start`, `qa/internal/proc`'s `Run`,
`os.ProcessState.ExitCode`) outward, reading every non-test function of both modules that
stores, returns, passes on or formats a child's status (117 non-comparison reads of a `Code` or
`ExitCode`, and every `Foreground` and `Wait` call). It reaches the blind spot's shape (every
`exit %d` formatter and status helper), so the five red-run sites above are in what it reads.
It found one instance the first two had missed: `internal/consumer/app.go:787-790`, the launcher's
stop verdict (`pr.stop.ExitCode()`) written over the play's own `exit.Code` (the review's W6,
which found it first). Nothing else: every other site reads the status with the tool's meaning
or keeps the verdict apart (nvidia-status's `problem` judged before `code`, every `qa` reader
judging `TimedOut` before `Code`, `engine.merged` returning the status only for an exit).

Technique 4 (the practitioner's, because technique 3 added an instance): a verdict-side text
search, independent of the status-side reads, for every branch on a runner verdict
(`DeadlineExceeded`, `ErrWaitDelay`, `SignalError`, `context.Cause`, `Canceled`, `Leftover`,
`TimedOut`, `IsNotInstalled`, a `SignalError`'s `ExitCode()`): 102 sites in 52 files (a count
that rests on this report alone; the second review did not recount it), each branch body read
for what it writes. It found nothing new: each branch returns an error, a verdict of its
own (`runEnd`, `innerEnd`, `problem`, `timedOut`, `leftoverError`) or the command's own exit at
its edge. Saturation as clause 3.1 states it: the last technique added nothing.

Noted by technique 4, not in this class: `qa/pushgate` (`cibranch.go:116`, `:152`,
`mergeonly.go:55`, `pushgate.go:435`), `qa/unsigned/unsigned.go:47` and
`qa/plandrift/plandrift.go:761` fail loud on `TimedOut` or `Leftover`, but their message says
"exit N" with the status beside it and not the verdict: the leftover is dropped from the text
beside a true status, issue #718's sibling class.

The exit-edge search (the second review's N1, clause 3.3 Part B's search of what a narrowing
excludes, to clause 3.1's standard). Two parts:

- A text search, independent of the rule: every `os.Exit(` in non-test Go of both modules (106
  sites outside `vendor/` and fixtures), each followed to what it is given. 98 are
  `os.Exit(int(run(...)))` or `os.Exit(run(...))` in a command's own `main` package; 5 give a
  local assigned from a call (`run`, or the status line's `help`); 3 are constants of qa-lock,
  qa-all and qa-changed given before any run. The command edges that pass a child's status on as the command's
  exit were then read where the status reaches the exit code: qa-lock (`exitCode`, from an
  `outcome`), consumer-install (`app.go:202`, `:707`, `:807`), nvidia-status (its `problem`
  judged before `code`), gh-account-setup, nord, setup-rclone and ssh-with-key
  (`term.ExitCode(se.ExitCode())`, the launcher's received signal), ccc (`app.go:200`),
  ssh-with-key's `foreground` (`agent.go:243`), git-prompt-git (`promptgit.go:77`), the status
  line's `main.go:62`, the VM lab's `verify.go:40` and `member.go:495`. Every constant beside a
  passed-on status there is the command's own documented exit (a usage error, a start failure
  as `ExitFailure`, a run the runner ended as 2 or 130, member-ssh's bound as 124 under E58), and
  no reader of any of these commands takes a non-zero for a pass. No instance.
- The rule's own view, as confirmation: with a temporary diagnostic on every edge (not
  committed), the driver named 112 edge functions over both modules (each command's `run`, the
  `fail` helpers of chat-client-info, git-prompt-git, the status line and release-plan, the
  `runIn` of qa-ccy-version-base, qa-ci-scope and qa-unsigned-commits, qa-unsigned-commits'
  `judge`, and qa-lock's `held` and `exitCode`), and none of them holds a child's status in the
  rule's terms. Today the narrowing excludes nothing in the tree.

That count and view are of the wider form. With the narrowing as the third review round leaves
it, the driver again reports 0 findings over both modules, so none of the constants it now
judges is an instance in the tree.

What the search shows the rule does not reach: every src-go edge above lives in an `internal/`
package, whose function returns `term.ExitCode`, and converts the status with
`term.ExitCode(exit.Code)`. The rule follows no conversion, so those functions are not status
slots at all (a LEFT-OUT form, `leftverdict`'s `converted`, recorded in the Doc). Following the
conversion would report the same edges' `ExitFailure` beside the passed-on status, code the
edge sentence places outside the hazard but which an analysis of that package cannot know as an
edge, because its `os.Exit` is in the `cmd` package that imports it. No instance was found
there, so nothing is referred as a missed instance; the form is listed with the class left
partly undefended (Decisions referred to the owner).

JavaScript (both techniques 3 and 4 covered it; the review's W8):
`speech-to-text@fedora-desktop/extension.js:1652` and `recorderLaunch.js:33` keep a signal
apart from the status (`signal N`); `remote-desktop-toggle@fedora-desktop/extension.js:37` and
`dock-recovery-on-unlock@fedora-desktop/extension.js:103` read `get_exit_status()` or
`get_successful()`, which GLib answers as a failure for a killed process; no project code writes a
verdict into a status. No instance.

## Scope decision

When it was fixed (the review's R1): this section was first written in `2306e5b10`, after every
sweep commit, not before the sweep; the search file holds no scope decision. Its rows were
corrected and extended in the first review round, and again in the second (the exit-edge
narrowing, the `Exit` and `ExitStatus` writes, the calibration sites' placement, member-ssh's
124). Writing it after the sweep is a standing departure from the order the method asks for; it
cannot be repaired now, and any conformance claim carries it (the second review's N5).

Class sentence, unchanged: a process runner's own verdict about a run (a process left over, a
timeout, a kill, a start failure, the harness ending it) written into the child's exit status,
where a caller reads the status with the child tool's own meaning.

Parts of the sentence and whether the rule detects them:

| Part                                                             | Detected | Shown by                                                                         |
| ---------------------------------------------------------------- | -------- | -------------------------------------------------------------------------------- |
| verdict written into the runner's own result field               | yes      | `badverdict` fixture; real `changed/run.go:608`                                  |
| verdict written into a local or result holding a status          | yes      | `badstatus` fixture (124, 127, -1, 1, a default 0); real metadeploy, wsi, vmtest |
| the same with the status from `execx.Exit` or `execx.ExitStatus` | yes      | `badstatus` (`foreground`, `started`), widened in `3e4df366e`                    |
| the same through another function or package (a static call)     | yes      | `statuslib` fixture (the fact); real wsi readers, vmtest `stream`                |
| a kill's -1 read by order as a tool status                       | yes      | `badverdict` fixture; real `checks.go:679`, ghscopes, readywait, sttrules        |
| verdict carried in a struct of the caller's own, map, channel    | no       | `leftverdict` (`caught`, `mapped`): in-class miss                                |
| verdict written as a computed value, not a constant              | no       | `leftverdict` (`computed`): in-class miss; real `consumer/app.go:787` (fixed)    |
| status reached through a function value or interface method      | no       | `leftverdict` (`throughValue`): in-class miss                                    |
| a 0 on a branch that names no verdict but is one                 | no       | `leftverdict` (`startFailure`): in-class miss                                    |
| verdict written as text parsed by another program                | no       | `leftverdict` (`transcriptLine`): in-class miss; real VM lab transcript (fixed)  |
| a write of `execx.Exit` or `ExitStatus` `Code` outside execx     | yes      | `badverdict` (`foregroundStopped`, `waitBounded`, `builtExit`), in `566abded6`   |
| verdict written into a status converted to another type          | no       | `leftverdict` (`converted`): in-class miss, no instance found                    |
| the same construct in bash, Python or JavaScript                 | no       | no Go rule reads them: in-class miss                                             |

The Doc's earlier "a slot reached only from a function in a package that does not import the one
holding the status" (the review's W6(c)) was the function-value row: a fact travels only along a
static call, and any static call imports its callee's package.

Every finding of the search file:

- Caught by the rule: 1 (`run.go:608`), 2 (`checks.go:679`), 3 (`batch.go:86` and `:104`, a
  log that could not be created as 1 and a start failure as 127), 9 and 10 (the ordered reads),
  11 (`statusline.go:288`), 13 (vmtest `guest.go:123`, `steps.go:128`,
  `consumer.go:148/152/157`), 17 in part (qa-lock's `runCommand`: a start failure, an interrupt
  and a kill written as 2 and 130 where the child's status went).
- Caught at their writer: 4, 5, 6, 7, 8 read the 1 that finding 1 wrote; the rule flags that
  write, and the original fix removes it for every reader.
- Inside the class, missed by the rule: 12 (`helpers/pingbus/statusline.py`, Python) and 14 and
  the transcript part of 13 (the vmtest transcript's `RUN-BASH-EXIT`, a status written as text and
  parsed by Python). All are fixed (see Fixes); the rule is left narrower on the owner route below.
- Latent in-class sites under the recorded calibration (the second review's N3), each fixed:
  - 3's `batch.go:95` (the first review's W3), a default 0: at the red commit it survived only on
    a nil error and on `exec.ErrWaitDelay`, both the unit's own 0, so no reader had yet been given
    a pass no child reported; but one added branch would have done it, which is the latent hazard
    the calibration names. Fixed by `4853d243e` (`exec` returns a `unitEnd`). Dropping the
    leftover beside the true status is the sibling class (#718), a separate matter.
  - `promptgit.go:73` (the first review's W4), an ordered read: the kill's -1 fell on the failing
    side, but the side was the runner's sentinel's choice. Fixed by `eed77531e`.
  - 17's five returns in qa-lock's `held` (the first review's W2). A usage error, a missing
    toolchain line, an interrupted lock wait, a lock error and a release error are qa-lock's own
    exits, but at the red commit `held` returned the child's status too, so a child's own 2 or
    130 read the same. The second review's N1 placed them outside the class; round 4 judges them
    (`edgelock`). The current code is clean: the status reaches `held` in an `outcome`.
- Outside the class:
  - 3's `ErrWaitDelay` path in meta-deploy: the unit exited 0 (the 0 is its own status, not a
    runner verdict written into it), so outside this class; its dropped leftover is #718's.
- Outside the class, each with clause 3.3 Part B's sentence:
  - 15 and the `128+n` part of 19: the signal-derived sentence under Rule.
  - 16 (`scripts/lib/go-tool.bash`): "2 is the gate contract's cannot-run for both the wrapper
    and the gate it runs, so no reader reads it with any other meaning". Confirmed by the
    search's reading of its callers.
  - 18 (bash `timeout` sites): "the status read is timeout(1)'s own documented one, produced by
    the program the caller runs rather than written by project code, and every reader treats it
    as a run that did not finish" (the review's R2: `agent-bus-membership.bash:117-123` only
    logs it, which is still no pass). Confirmed by the search's text hits, each read.
  - member-ssh's 124 (`shellStatus`, written at `internal/vmtest/member.go:495`, the second
    review's N4): a runner verdict in the place of the remote command's status, kept on purpose.
    Sentence: "SPEC-vmtest E58 makes 124 member-ssh's documented exit for a command that did not
    finish within its bound, an `ERROR:` line on stderr says so, `statusOf` never yields a
    harness-ended run there, and no reader of member-ssh takes a non-zero for a pass". The
    callers were read by the second review (the u23 acceptance, x30-lab, the 00268 reproduction
    and the vmtest black-box suite), which found none that reads a non-zero as a pass. The rule does not flag it (the status travels in a `runEnd` and an
    `exitStatusError`, and the edge is in another package from `os.Exit`); it is the exit-edge
    sentence applied by reading.
- Sibling class (a `Leftover` kept beside the status and then dropped): no verdict is written
  into the status, so it is not this class. Filed as issue #718. Its qa-lock instance was fixed
  with finding 17; meta-deploy's now shows the leftover beside the pass (`11b8cf2e9`).

Decisions and the clauses they rely on:

- The rule was not widened for the in-class misses. Clause 3.1: "If an independent search finds
  [Instances] the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be
  widened until it catches them." It is left narrower because each wider check would match code
  that does not carry the hazard: a project struct's int field is the caller's own verdict as
  often as a child's status (`qa-changed`'s `checkResult.code` is a check's verdict); a computed
  value is the child's own status as often as a verdict (`status = 128 + sig`); a call through a
  function value names no callee to carry a fact from; a branch that names no verdict also holds
  for a nil error, where 0 is the child's success; a string holding a number is any number; and a
  semgrep rule cannot tell which Python int is a returncode. That is section 4's last bullet,
  quoted under Decisions referred to the owner; the instances found there (12, 14, the transcript
  part of 13, `consumer/app.go:787`) are fixed.
- The `Exit` and `ExitStatus` sources were widened (the first review's W6(a)): the existing
  shape takes them at no cost in precision, because their `Code` is a child's status as surely as
  `Result.ExitCode` is. By the same argument a write of that `Code` outside execx, and an `Exit`
  or `ExitStatus` built there with its `Code` set, are now flagged too (the second review's N2,
  red `4d32187ec`, green `566abded6`). The first round left that write unbuilt for want of an
  instance and referred it under section 4's last bullet, which was the wrong bullet; it is built
  now, so nothing is referred for it. No such write exists outside the vendored kit (`ccc`'s
  `guard.go` builds `execx.Exit{}` with no `Code`).
- The third calibration form was dropped and the exit-edge narrowing built in its place (the
  second review's N1): the form had no hazard basis, and how far a narrowing reaches is a
  question of how to express the rule, which section 4 gives the practitioner ("Which
  [Detector] to use and how to express the [Rule] in it (clause 3.2)"). The first round's
  referral of it to the owner is withdrawn.
- The narrowings under Rule are clause 3.3 Part B narrowings: "Can the [Practitioner] write down
  why the [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a
  [Narrowing], it is theirs to make, and they record that sentence." The sentences are in the
  rule's `Doc`, the catalogue and the `leftverdict` fixture.
- The next wider rule was rejected on the hazard, not on the absence of instances. Clause 3.1:
  "the record MUST also name the next wider [Rule], the one with the [Instance]'s distinguishing
  detail dropped, and state why it was rejected."

## Sweep and count

Scope: first-party Go in both modules (`go vet ./...` excludes `vendor/`); the rule's own
fixtures excluded. Clause 3.4: "Where a project has recorded no such decision, [Sweep] all
first-party source in every language where the pattern can occur, and exclude generated code and
vendored dependencies", and "A [Rule]'s own [Fixtures] under clause 3.3 are never [Instances]".
Python, bash and YAML were swept by the independent search (findings 12, 16, 18) and JavaScript
by techniques 3 and 4 (no instance).

Count at the red commit: 29 reports (13 in `src-go/qa`, 16 in `src-go`). No narrowing was applied
to reduce it. Of the 29, `batch.go:95` and `promptgit.go:73` are latent in-class sites under the
calibration (Scope decision), and qa-lock's five `held` returns are outside the class: they were
false reports of the dropped third form, and the exit-edge narrowing of the second review round
removes them (24 reports at the red commit with the rule as it now is). Count now: 0 in both
modules (the driver at `566abded6`), with the rule widened.

## Fixes

Every finding was examined individually. Each fix in the class gives the verdict a value of its
own and leaves the status as the child gave it; each carries a test that fails without it, except
`eed77531e` (the review's W4: git-prompt-git's kill already fell on the failing side, so its test
passes without the fix; the site was flagged by calibration).

| Commit      | Sites | Fix                                                                                                                                                   |
| ----------- | ----- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `a18fb616f` | 4     | the ordered semgrep reads (`changed`, `ghscopes`, `readywait`, `sttrules`) use `semgrepreport.Judged` (0 or 1 only); one pattern, each read examined  |
| `dd774c637` | 8     | qa-lock: `runCommand` returns an outcome (how it ended, the status only for an exit); a leftover is "not run to an exit"; `exitCode` at the edge      |
| `4853d243e` | 3     | meta-deploy: `exec` returns a `unitEnd`; a start failure fails with the reason; a held output failed too, reversed by `11b8cf2e9`                     |
| `eed77531e` | 1     | git-prompt-git: the kill decided (`Signal == 0`) before the ordered read                                                                              |
| `a38048c8a` | 4     | speech-to-text: `exitCodeOf` and `exitCode` replaced by `exited`/`endText`/`silentReason`, a status only for an exit                                  |
| `da1ec4a28` | 2     | pingbus status line: `runInner` returns an `innerEnd`; the Python twin's `TIMED_OUT` is `None` (finding 12); golden scenario `inner-killed-by-sighup` |
| `17d2e1f2e` | 6     | VM lab: `runEnd` from `statusOf`, `stream`, `attended`, `provision`; `shellStatus` at member-ssh's edge; `helperExited`                               |
| `e492a7ac4` | -     | VM lab transcript: `RUN-BASH-ENDED timed-out` or `by-harness` in its own line, judged by `transcript.py` before `RUN-BASH-EXIT` (red `e18399203`)     |
| `ea352ca74` | -     | consumer-install: a stop's signal shown beside the play's own end, never as its exit (red `aed403e1d`); not reported by the rule                      |
| `a49a147fa` | 1     | the original (below)                                                                                                                                  |

"Sites" is the number of red-run reports each commit cleared (29 in all), not a search-finding
number. A dash is a site the rule did not report.

Finding 14 and the transcript part of 13: after `17d2e1f2e` a kill reached the transcript as
`128+n`, but the bound still became `RUN-BASH-EXIT 124` and a harness-ended run
`RUN-BASH-EXIT 1`, which `transcript.py` reported as "run.bash exit N: provisioning failed in the
guest" and which run.bash's own 124 could not be told from (the review's W1; the first report's
claim that 13 was fixed was wrong for this edge). `e492a7ac4` writes the harness's verdict in a
line of its own. A run that did not finish provisioning is still run.bash's fail, the design the
consumer path records, now named as the harness's verdict.

meta-deploy (the review's W3, the team coordinator's decision): `4853d243e` failed a unit that
exited 0 while a process it started still held its output, on a wrong mechanism: the kit's
`execx` sets no process group, `WaitDelay` kills only the direct child, which has already exited,
and the process left behind runs on; meta-deploy only stops reading. `11b8cf2e9` restores M7: the
unit has passed (its 0 is its own status, not a runner verdict written into it, so this is outside
#713's class), and the leftover is shown, a line "meta-deploy: <unit> left a process holding its
output" in the unit's output and log and "(left a process holding its output)" in its summary row
(red `16fee5565`). Evidence for the pass: plan 00276's deploy reopens Lightning, which inherits
the unit's descriptor (`CLAUDE/Plan/00276-lightning-local-build/_lightning-local-build.inc.bash`,
`llb_lock_run`).

speech-to-text's user-visible texts changed with `a38048c8a` (go-qa-ci's ask A): a command that
could not start, ran out of time or was killed was shown with a made-up exit code (127, 124 or 1,
and wsipost's killed helper as "exit -1, no output"); it is now shown by its error text. The
wording for a real exit is unchanged.

The original fix's other call sites (go-qa-ci's ask Q2): `runCmd`'s callers that are not checks
return its `*leftoverError` as a hard error, and none was converted to `checkFailedOr`:
`ahead.go:36` and `:43` (`emptyDiffError`'s probes), `collect.go:24` (`git`), `collect.go:56`
(`forkBase`) and `suites.go:103` (`closureDirs`). Each asks a question that decides what is
checked, so an answer from a run that left a process behind cannot be trusted, and a hard error
(nothing checked, the run fails) is right for each. `7165f3d51` adds
`TestALeftoverInTheEmptyDiffProbeFailsLoudNotGreen`: a leftover on `--is-ancestor` with status 0
fails the run, where it would have passed as "nothing to check"; with runCmd's leftover check
disabled the test fails (exit 0, "nothing to check"); that control mutation rests on this report
alone, as the mutation evidence under Proof does.

consumer-install's summary row (go-qa-ci's consumer question on `ea352ca74`: does anything parse
the old row text?): `git grep "stopped part way"` outside the DBF files finds the row text only in
the consumer package's own code and tests (`app_test.go:488`, `:533`). `run.bash:2040` prints the
same words from its own bash summary, with its own test (`scripts/test-run-bash-optional.bash`),
and reads nothing from consumer-install; completed plan 00228 quotes the row as history; the
other hits use the phrase for something else (a builder's status, a placement, a changelog).
Nothing parses the old row text.

No instance was satisfied by suppressing the rule or by leaving the hazard in place.

## Decisions referred to the owner

The class left partly undefended: the rule does not catch a verdict carried in a struct of the
caller's own, a map or a channel; a verdict written as a computed value; a status reached through
a function value or interface method; a 0 on a branch that names no verdict; a verdict written as
text parsed by another program; a verdict written into a status converted to another type (no
instance found: the exit-edge search under Independent search); or the construct in bash, Python
or JavaScript. Section 4's bullet: "Leaving a [Rule] narrower than
an independent search under clause 3.1 showed it should be, where the reason is that the wider
check is harder to build without [False positives] rather than that the [Hazard] is absent from
what it would add. The [Instances] the search found are fixed regardless; what stays with the
[Owner] is the [Class] left partly undefended."

- Fixed: 4 (findings 12 and 14, the transcript part of 13, `consumer/app.go:787`). Remaining
  known instances: 0.
- What stopped the widening: each wider check matches code without the hazard (see Scope
  decision).
- What to try next: a rule that follows a status from a runner's result into a struct field of
  the caller's own and flags a constant written into that same field (tractable within one
  package, as the rule's facts already do for functions); for a computed value, flagging a
  call's result written into a status slot when the call is a runner verdict's own method
  (`SignalError.ExitCode`); for Python, a semgrep taint rule from `proc.returncode` to a
  constant in the same return slot; for a converted status, following the conversion once an
  exit edge can be known across packages (a fact exported by the `cmd` package cannot reach the
  `internal` package it imports, so this needs the edge marked where it is declared, for example
  by its `term.ExitCode` result type).
- The rule will merge at full width as built; it is not weakened. It is on
  `fix-713-leftover-status`, not yet on F44.

The first round's second decision (the exit-edge form, the first review's W2) is withdrawn: the
narrowing is built (Rule, Scope decision), and no owner decision is pending for it.

## Permanence

The rule is in `All()` (`src-go/qa/rules`), so the driver go-qa's `[analyzers]` stage runs
(`src-go/qa/go-qa.toml`, `driver = "./driver"`) loads it over both modules. That stage is part of
`scripts/qa-go-qa.bash`, which `scripts/qa-changed.bash` runs in diff mode and
`scripts/qa-all.bash` runs whole; a finding fails the gate. The project's CI
(`.github/workflows/qa.yml`) runs `qa-changed.bash` in diff mode on a `ci/` branch and a
protected push, and `qa-all.bash` on the release flow (read, not changed).

The practitioner's entry-point run (the review's W9), at `7165f3d51`:
`./scripts/qa-go-qa.bash --no-wait -t analyzers` (go-qa's `[analyzers]` tool, the driver over
both modules), run directly by the practitioner's seat: exit 0, `analyzers passed`. The driver run
directly over both modules reports 0 findings at the same commit. The red run through the same
entry point at `427f02550` (29 reports, exit 1) is the conformance review's. After the second
review round, at `566abded6`, the practitioner ran the driver directly over both modules (from
`src-go/qa`, then from `src-go`): 0 findings, exit 0; in the same tree the rule's fixture test
fires, and the rule is in `All()`, which the driver loads.

## Toolchain and detector gaps

None for Go. No Go rule reads Python, bash or JavaScript; for the first two the project's route is
a semgrep rule in `.semgrep/` (CLAUDE.md), and no semgrep rule was built because the wider check
would match correct code (referred above, not a toolchain gap).

## The original defect

Commit `a49a147fa`: `runCmd` no longer touches the status. A leftover is a `*leftoverError`
returned beside the result, so every caller sees it before the status: the checks (`exec`,
`eslint`, `semgrep`) turn it into the check's failure with the output kept and what was left
named (`checkFailedOr`); the git and `go list` callers stop with it as the cause.
`TestSemgrepThatLeftAProcessBehindFailsOverACleanReport` reproduced the pass (semgrep Code 0,
`Leftover`, a clean report) before the change and passes after it;
`TestESLintThatLeftAProcessBehindFails` and `TestGitThatLeftAProcessBehindIsAnError` pin the
other callers.

## First conformance review

`CLAUDE/DBF/2026-12-20-runner-verdict-in-status-review.md` (commit `a7c608b5e`): does not
conform. Fix round 1 of at most 2; each finding and the commit that resolved it:

| Finding | What it asked                                                       | Resolved by                                                                                                       |
| ------- | ------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| W1      | the VM lab's harness verdict out of `RUN-BASH-EXIT`                 | `e18399203` (red), `e492a7ac4`; the report's finding 13 and 14 claims corrected here                              |
| W2      | qa-lock's five `held` returns: false reports or unfixed             | placed outside the class; the owner referral withdrawn in round 2 (N1: the narrowing built)                       |
| W3      | meta-deploy's mechanism, finding 3's placement, FAIL or PASS        | `16fee5565` (red), `11b8cf2e9` (M7 restored, leftover shown); `3d3752d96`, `3e4df366e` (`ErrWaitDelay` narrowing) |
| W4      | git-prompt-git flagged without the hazard; its test claim           | `3d3752d96`, `3e4df366e` (calibration in fixture, Doc and catalogue); the test claim corrected here               |
| W5      | a third technique                                                   | techniques 3 and 4 run and recorded here (saturated at technique 4)                                               |
| W6      | `Exit`/`ExitStatus`, computed values, the Doc's (c); `consumer:787` | `3d3752d96` (red), `3e4df366e` (widened, rows recorded); `aed403e1d` (red), `ea352ca74` (`consumer:787`)          |
| W7      | the signal-derived sentence                                         | `3e4df366e` (Doc and catalogue, confirmed by reading every `128+n`/`-n` site); this report                        |
| W8      | JavaScript and YAML scope                                           | this report (Toolchain, Independent search, Sweep): no JavaScript instance                                        |
| W9      | the practitioner's entry-point run                                  | this report (Permanence): `qa-go-qa.bash -t analyzers` exit 0 at `7165f3d51`                                      |
| R1      | when the Scope decision was fixed                                   | this report (Scope decision: after the sweep, in `2306e5b10`)                                                     |
| R2      | record corrections                                                  | this report (the five rule-only finds, `lab.go:348`, the "Sites" column, the test claim, finding 18's wording)    |
| Q2      | runCmd's unconverted call sites                                     | `7165f3d51` (the loud-failure test); the list and decision under Fixes                                            |
| A       | wsi's user-visible text change                                      | this report (Fixes)                                                                                               |
| C       | mutation evidence for the fact and the ordered comparison           | this report (Proof), run on `3e4df366e`, not committed                                                            |

Q2, A and C are go-qa-ci's notes on the same branch. go-qa-ci answered YES on fix round 1 at
`18a449270`; its consumer question is answered under Fixes.

## Second conformance review

`CLAUDE/DBF/2026-12-20-runner-verdict-in-status-review-2.md` (commit `e36026e69`): does not
conform, one blocking work finding (N1). Fix round 2, the last; each finding and the commit that
resolved it:

| Finding | What it asked                                                          | Resolved by                                                                                                    |
| ------- | ---------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| N1      | narrow the third calibration form; the owner referral was the agent's  | `fe8af843b` (red: `edgelock`, `held` flagged), `566abded6` (exit-edge narrowing, Doc, catalogue); this report  |
| N2      | `Exit`/`ExitStatus` `Code` writes: build, or refer under the right one | `4d32187ec` (red), `566abded6` (built, literals too); Decisions corrected in this report                       |
| N3      | calibration sites called "outside the class"                           | this report: `batch.go:95` and `promptgit.go:73` latent in-class sites; the Sweep paragraph corrected          |
| N4      | member-ssh's 124 with no placement sentence                            | this report: its sentence in the Scope decision (E58, the stderr line, no reader takes a non-zero for a pass)  |
| N5      | "merged", R1's standing departure, what rests on the report alone      | this report: "will merge"; the departure stated in the Scope decision; technique 4 and the mutations so marked |

**Coordinator's question on N1.** N1 is the narrowing round 1 deferred. It was built because
review 2's N1 found the deferral had no section 4 basis, and the third calibration form flagged
code with no hazard (clause 3.1). go-qa-ci answered YES on round 2 at `9b0af31b3`, with one
residue: a function handed straight to `os.Exit` (`os.Exit(run())`) that starts the child
itself, returns 127 for a start failure and otherwise the child's code is an edge, so its 127
was spared, while the Doc read as if only a child run through a local were in question. Round 2
placed it outside the class by the narrowing's sentence and recorded it as a limit. The third
review showed the sentence does not cover it, and the 127 is now flagged (`edgerun`).

## Third conformance review

Does not conform, on one work finding (X1) and one on the record of it (X2). Both ask for a
tighter rule, never a looser one:

| Finding | What it asked                                                                            | Resolved by                                                                                                                                                                                                     |
| ------- | ---------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| X1      | the exit-edge narrowing spares code that carries the hazard: hold it to its own sentence | `46a499dfd` and `f80f5f78b` (red: ten constants not reported), then the commit that holds this text (an edge's every use is an exit position; an edge that holds the outcome is judged); `held` is still spared |
| X2      | state the narrowing's full reach, and the collision caution in "How to fix"              | the `Doc`, the catalogue and this report, in the same commit                                                                                                                                                    |

The tenth shape (an exit local that is read before the exit) is this round's own find, not the
review's. No conformance is claimed: the next review decides.

## Fourth round

The QA seat's review of the third round found shapes the narrowing's sentence does not cover.
Each was red first, at `e61c8fa3f` (nine constants not reported):

- an edge that gets the child's status from another function, in a local or returned straight,
  beside a constant of its own (`beside`, `straight`, and `edgelock`'s `held`): such an edge now
  holds an outcome;
- an edge's result read by a generic function that knows it is a number (`atMostOne`): only a
  constraint that names no type passes a value through;
- a method, in this package or called from another, which an interface reaches without naming it
  (`code`, `Code`): a method is never an edge.

The narrowing is left with a refusal in a function that holds no outcome (`edgelock`'s
`refused`). Rerun over both modules, the rule finds nothing, so the tightening found no new
instance. Two limits are added to "Not caught". The team coordinator set this round as the last:
a shape found after it is filed as an issue. The QA seat's review of this round accepted it and
found one such shape: `held` returns `refused()` straight, so the constant in that one-line helper
is spared though `held` holds the child's status. It is issue #777 and is named under "Not
caught". No conformance is claimed here.
