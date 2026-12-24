# Defence Before Fix report: runner verdicts dropped beside the exit status (issue #718)

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed
(with DETECTOR-SPEC 1.0.0 and TOOLING-SPEC 0.2.0).

## Toolchain

- **Languages:** the class lives in Go only. It is a property of `src-go/qa/internal/proc`'s
  `Result`, a Go type of the nested `src-go/qa` module. No bash, Python or YAML in this
  repository calls that runner. The Go toolchain guide was used.
- **Rule host:** the project's own Go rule host, `src-go/qa/rules` (a `go/analysis` analyzer
  registered in `All()`). That is the project's rule host in the contract's order, since no
  existing rule or configuration detected the class.
- **Entry point:** go-qa (`scripts/qa-go-qa.bash`, configured by `src-go/qa/go-qa.toml`), whose
  analyzer stage runs the driver over both modules. It runs in `qa-all.bash` and
  `qa-changed.bash`, and in CI.
- **Single-rule harness:** `go test -run TestRunnerVerdictDropped ./rules/` (analysistest),
  and the driver alone with `-project_runner_verdict_dropped` for the sweep.
- **Listing:** the catalogue in `CLAUDE/GoProjectRules.md` and `ruleScopes` in
  `src-go/qa/rules/scope.go`. Exceptions are `table.go` rows only; none was added. Calibration
  is the project's recorded one: blocking, no inline suppression.

## Defect and class

- **Originating instance:** `src-go/qa/godeps/run.go:330` (`vuln`) switched on `res.Code` of the
  govulncheck run and read neither verdict, so a leftover run with code 0 printed
  `GO-VULN-OK`.
- **Class:** a qa runner `proc.Result` whose `Code` is read without both runner verdicts
  (`TimedOut`, `Leftover`).
- **Hazard:** a run the runner cut short is taken for the command's own exit status. A leftover
  run that exited 0 passes, and a git that answered 1 before its leftover was killed reads as an
  answer ("not an ancestor", "absent").

## Rule

- **Identifier:** `project_runner_verdict_dropped`, in `src-go/qa/rules/runnerverdictdropped.go`,
  documented in `CLAUDE/GoProjectRules.md` (catalogue row and section).
- **Message:** "a run's exit status read without both runner verdicts: a run the runner cut
  short (TimedOut, Leftover) is taken for the command's own exit
  (project_runner_verdict_dropped); treat res.TimedOut and res.Leftover as a failure of the
  command before reading res.Code".
- **What it flags:** outside test files, a read of `Code` of a `proc.Result` in a function that
  does none of the following: read both verdicts of that Result, return it whole to its caller,
  or get it from a function that judges its run. A Result passed to a call or stored is still
  this function's to judge.
- **Judging wrappers:** a judging function is one that returns a Result whose two verdicts it
  read. It is exported as an analysis fact, so wrappers such as `runTool` count across packages.
- **Keying:** a Result is keyed by its variable or field path and by the latest assignment to
  it, so a reused variable is judged run by run. A read inside a loop body is also a read of
  each later assignment in that body, whose value it sees on the loop's next turn.
- **Off other expressions:** a `Code` read off a call, an index, an assertion or a receive is
  always reported.
- **Excluded as hazard-free:** test files, which do not judge real runs (the rule's
  test-file skip); building a Result; reading output without the code.
- **Next wider rule considered and not built:** one over every runner of the repository, taking
  in the kit's `execx` in the main module. `execx` reports a leftover as `exec.ErrWaitDelay`, an
  error beside its Result rather than a field on it. That is a different API and hazard shape:
  its detector would follow error values, not field reads, and is issue #762's remediation. The
  hazard does arise there (one known instance on F44, `metadeploy/batch.go`, whose fix is on a
  branch the owner holds), so leaving that rule unbuilt here is referred to the owner
  (Decisions).

## Proof

- **Defence red:** `a67d9e0c9`, a commit of its own before any fix.
  - Fixture `testdata/runnerverdictdropped`: 8 findings, the clean cases clean.
  - Real tree: 40 findings in `src-go/qa`, 0 in `src-go`.
- **Widening red:** `bcb32219f`, the reuse fixture added with the rule unchanged. It failed with
  `bad.go:33: no diagnostic was reported matching project_runner_verdict_dropped`. The rule then
  followed assignments (`67b0dc61c`).
- **Widenings after the first conformance review**, each red on its own commit with the rule
  unchanged, then green:
  - a Result passed to a call, then read by its code: red `4b80b1134` (`bad.go:34`, no
    diagnostic), green `cd08a9aeb`;
  - a read in a loop that a later assignment in the loop body reaches on the next turn: red
    `8a35647f6` (`bad.go:45`, no diagnostic), green `8d3af2d01`;
  - a `for` post clause, which runs after the body: red `2c9374fcd` (`good.go:108`, a false
    positive on a loop whose condition judges every run), green `5877d81fb`.
- **Widenings after the second conformance review**, red together at `40cd0f381` (`bad.go:74`
  and `bad.go:90`, no diagnostic), green `da4f45139`:
  - a `Code` read before the Result is returned whole;
  - a `Code` promoted from an embedded Result.
- **Fixture at the tip:** 14 findings, clean cases clean.
- **After the merge of F44:** the rule found two sites that had landed since the sweep, both in
  `qa/probeexitrules/scan.go`. Neither dropped a verdict: `runTool` judged the run, but two helpers
  that only passed its Result on stood between it and the reader, and the judging fact does not pass
  through such a helper. The helpers were removed. The rule was not changed.

## Independent search

`CLAUDE/DBF/2026-12-23-runner-verdict-dropped-search.md`, committed verbatim (`c638b95a7`).
The `defence-before-fix:independent-searcher` agent made it before any rule existed and without
sight of one; it kept out of `src-go/qa/rules/` and `go-qa.toml`.

- **Text search found** what reading could not enumerate:
  - every `.Run(` site and `.Code` reader across more than 100 files;
  - the complete set of `.Leftover` and `.TimedOut` readers, whose negative space named the
    packages that never read a verdict;
  - the census of test fakes;
  - that `ErrWaitDelay` is named in one place outside `execx` and `proc`.
- **Reading found** what text search could not check:
  - the `runTool` wrapper chains, which made the many `res.Code` hits in the engine gates safe;
  - the closure and struct-field runners;
  - the partial handling in `changed.runCmd`, `branchhygiene`, `hookhandlers.ask` and
    `hiddenbindings`, which a read-or-not grep marks as reading a verdict;
  - the verdict each wrapper maps a code to;
  - the `execx` result-beside-error contract.
- **The rule initially missed nothing the search found.** Before its red commit, a first draft
  of the rule also flagged the callers of the judging `runTool` wrappers (66 findings), which
  the search's reading had shown safe. The judging fact was added so those callers are clean:
  that removed false positives and narrowed nothing in the class.
- **The search was wrong on two sites** it called safe (`cmdmaintest.Child`,
  `SelfTest.judge`). The rule flagged both, and both carry the hazard (Scope decision).

## Scope decision

Class sentence, as named at attribution: **a qa runner `proc.Result` whose `Code` is read
without both runner verdicts (`TimedOut`, `Leftover`), so a run the runner cut short is taken
for the command's own exit.**

### Parts of the sentence and the rule

| Part                                                | Detected | Shown by                                                                                       |
| --------------------------------------------------- | -------- | ---------------------------------------------------------------------------------------------- |
| `Code` read with neither verdict                    | yes      | fixture `vuln`                                                                                 |
| `Code` read with `TimedOut` only                    | yes      | fixture `timedOutOnly`                                                                         |
| `Code` read with `Leftover` only                    | yes      | fixture `leftoverOnly`                                                                         |
| `Code` read in a `switch`, a closure, a field path  | yes      | fixtures `isAncestor`, closure, `session.failed`                                               |
| `Code` read off a call (verdicts unreadable)        | yes      | fixture `codeOfCall`                                                                           |
| the Result reached through a wrapper                | yes      | fixtures `runwrap.HalfJudged` (flagged), `runTool` and `runwrap.Judged` (judging, clean)       |
| one variable reused for two runs                    | yes      | fixture `reused` (flagged), `reusedJudged` (clean); red `bcb32219f`, green `67b0dc61c`         |
| a Result in a map, slice, channel or interface      | yes      | an index, assertion or receive has no key, so its `Code` read is always reported (`resultKey`) |
| an assignment reaching a read only by a loop's turn | yes      | fixtures `loopTurn` (flagged), `loopTurnJudged` (clean); red `8a35647f6`, green `8d3af2d01`    |
| a `for` post clause's run (runs after the body)     | yes      | `forPostUnjudged` (flagged), `forPostJudged` (clean); red `2c9374fcd`, green `5877d81fb`       |
| the Result passed to a call, then its `Code` read   | yes      | fixture `printedThenRead` (flagged); red `4b80b1134`, green `cd08a9aeb`                        |
| a `Code` read before the Result is returned         | yes      | fixture `readThenReturned` (flagged); red `40cd0f381`, green `da4f45139`                       |
| a `Code` promoted from an embedded Result           | yes      | fixture `promoted` (flagged); red `40cd0f381`, green `da4f45139`                               |
| runs assigned on two branches, judged on one        | no       | in-class miss, referred to the owner (below)                                                   |
| a verdict read that decides nothing                 | no       | in-class miss, referred to the owner (below)                                                   |

### Every search finding

All 22 unsafe sites (rows 1-26) are **caught by the rule**. Each is caught at its `Code` read
or, where the site hands the Result back (`changed.runCmd`, `godeps.goRun`,
`ccyversionbase.git`), at its callers' reads. The first real-tree sweep at `a67d9e0c9` gave 40
lines, all inside these sites, plus the two below.

Of the 17 sites the search called safe, 15 are clean under the rule. The other two are flagged,
and on examination each carries the hazard, so they are **inside the class, caught by the rule,
and the search's "safe" was wrong**:

- `internal/cmdmaintest` `Child` reads `Code` only. A child test binary that leaves a process
  holding its output is cut by the runner and still passes on its exit mark.
- `internal/semgrepreport` `SelfTest.judge` gets its Result through a function value, so it
  cannot know the run was judged, and it prints a timeout's `-1` as semgrep's exit.

Both are fixed (Fixes, below). No search finding is outside the class.

The search's sibling part (c), the kit's `execx` and `exec.ErrWaitDelay`, is **not covered by
this rule, and that exclusion is referred to the owner**. No clause 3.3 Part B sentence can be
written for it. The hazard in plain words, a run cut short taken for the command's own exit,
does arise there: the search found `internal/metadeploy/batch.go:130-141` treating
`ErrWaitDelay` as status 0.

What does differ is the shape. `execx` keeps no verdict field on its Result: its leftover is an
error value returned beside the Result. The searcher read `execx.go:214-217` and the callers
that inspect the error, and no `execx` caller reads a `proc.Result`. So this rule's detector,
which follows field reads, cannot express it. One that follows error values can, and that is
issue #762's remediation. The draft called the part outside the class; the conformance review
showed that wrong, and the doubt is stated here and referred (Decisions).

### In-class misses and their routes

- **One variable reused for two runs.** The rule was widened to catch it, red at `bcb32219f`
  then green at `67b0dc61c`. Clause 3.1: "If an independent search finds [Instances]
  the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be widened until it
  catches them." The search found no instance. Widening rather than leaving it was taken under
  section 4, as the practitioner's own decision: "What [Class] the [Defect] belongs to, and
  where its bounds sit (clause 3.1)."

- **An assignment that reaches a read only by a loop going round again.** The draft left this
  unbuilt and referred it. The review pointed out that it is buildable, so it is built: red
  `8a35647f6`, green `8d3af2d01`. No SSA was needed. A read inside a loop body also counts as a
  read of each later assignment in that body. A loop that checks the verdicts at the top of each
  turn is clean (`loopTurnJudged`). A `for` post clause comes before the body in the source but
  runs after it, so it is placed at the body's end (red `2c9374fcd` was a false positive,
  green `5877d81fb`). The sweep found no instance.

- **A Result passed to a call, then its `Code` read.** The draft rule counted any pass or store
  as handing the Result on, and so as judged. The review showed `fmt.Println(res)` then
  `return res.Code` going unflagged. Only a Result returned whole now moves the judgement to the
  caller: red `4b80b1134`, green `cd08a9aeb`. The sweep found no instance that had relied on the
  old exemption.

- **A `Code` read before the Result is returned whole, and a `Code` promoted from an embedded
  Result.** The second review found both by probing. Both are built: red `40cd0f381`, green
  `da4f45139`. Returning now moves only the caller's reads to the caller. The widened sweep found
  one real site, `privatenames.askStatus` (Fixes).

Each of these was widened as the practitioner's decision under section 4: "What [Class] the
[Defect] belongs to, and where its bounds sit (clause 3.1)."

Two parts are left narrower and referred to the owner (Decisions), each because a wider check
that is cheap to build has false positives:

- **Runs assigned on two branches of an `if` or `switch`, judged on one.** The rule keys a read
  to the latest assignment in source order. So in
  `if c { res = run1() } else { res = run2(); judge(res) }; use(res.Code)`, the read counts as
  judged, though `run1`'s run never was. The cheap widening counts every assignment that could
  reach a read. It flags correct code, such as `var res proc.Result` then a judge inside each
  branch: the zero value seems to reach the read too. Doing it without that needs reaching
  definitions over the control-flow graph, which is a rule of its own size. The search and the
  sweep found no instance.
- **A verdict read that decides nothing** (`_ = res.TimedOut`). A read counts wherever it is. The
  cheap widening would require the read to sit in a condition, which flags
  `cut := res.TimedOut || res.Leftover; if cut { … }`. No instance was found.

**Flagged though hazard-free:** a copy of a judged Result into another variable (`b := a`) is
reported, because the copy is a new Result with no verdict reads. This only over-reports, so it
hides nothing, and no site in the tree hits it.

## Sweep and count

- **Scope:** every first-party Go package of both modules, `src-go` and `src-go/qa`, vendored
  code excluded (the driver over `./...` of each module, which never reads `vendor/` as
  first-party), test files excluded by the rule as above.
- **Counts:** 40 findings at `a67d9e0c9`, all in `src-go/qa`, 0 in `src-go`. After the
  fixes, and after each widening (reuse, a passed Result, the loop turn, the post clause), the
  sweep finds 0 in both modules. The read-before-return widening found 1 new site in `src-go/qa`
  (`privatenames/main.go:483`), now fixed. At the tip the sweep finds 0 in both modules.
- **Narrowing:** none.

## Fixes

All 41 sites are fixed. The first 40 are in five commits from `8f1d47aca` to `a1ef33b96`, made by
a sub-agent that examined each site. I re-checked them here: sweep 0, and I ran the tests of
the 35 changed packages, which pass. The 41st,
`privatenames.askStatus`, was found by the read-before-return widening and fixed here, test
first. A status run the runner cut short, with teamchat's busy code 4, was asked again, and the
scan then passed on the second answer. It is now returned to the caller, which fails closed on
it: red `b7c79ba78` (`TestACutShortTeamchatStatusIsNotTakenForBusy`), then the fix.

- **The shared package.** One new package, `src-go/qa/internal/judgedrun`, is a judging run
  (`Run` returns a `*CutShortError` for a run with either verdict), tested first. The frozen
  `qa/internal/proc` is not touched. The six `cmd` mains, `qa-hooks-path`, `bashlimits`,
  `qaverdict` and the other plain git askers route through it.
- **Local checks.** Packages with their own error forms check locally:
  - `godeps`: `vuln` is exit 2 for a cut-short run, and `goRun` is an error;
  - `ccyversionbase.git`, `branchhygiene.git`, `branchdelete`, `untrackedaudit`,
    `nestedscratch`, `hiddenbindings`, `hookhandlers.ask`, `privatenames` (`app.git`,
    `askStatus`, `publicrepos`), `qalock.Path`, `qa-lock`'s `runCommand`, `cmdmaintest.Child`
    (`t.Fatalf`), `semgrepreport.SelfTest.judge`;
  - `changed.runCmd`, whose `cutShortError` keeps the output it wrote and makes every
    `changed` caller fail. The old `Leftover`-only branch and `runSemgrep`'s pass-through of a
    timed-out run are gone.
- **Tests.**
  - Each package with a local check gained a test: its fake runner gives `TimedOut` and
    `Leftover` (with code 0), and the test asserts the failure.
  - `judgedrun` has its own tests. The six `cmd` mains and the other callers that route
    through `judgedrun.Run` got that one tested check by pattern, with no test each.
  - `cmdmaintest.Child` is test support, and its fix (`t.Fatalf` for either verdict) has no
    test of its own.
- **Examined and by pattern.** The sub-agent examined each of the 40 sites. The `judgedrun`
  callers received one answer by pattern. Sample re-read here, diff and test:
  - `godeps.vuln`: a cut-short run is exit 2 with nothing on stdout, for every step;
  - `changed.runCmd`;
  - `semgrepreport.SelfTest.judge`: its test is `TestSelfTestCannotRunOnARunTheRunnerCutShort`;
  - `cmdmaintest.Child`.
- **What a judging wrapper relies on.** `judgedrun.Run` and the local wrappers return the
  cut-short run as an error. The rule does not check that the caller handles that error. That
  is the job of the repository's no-discarded-error rules (golangci's errcheck, and the
  project's error-hiding guard).
- **No suppression.** No instance was satisfied by suppressing the rule, adding a `table.go`
  row, or leaving the hazard in place.

## Decisions referred to the owner

Four decisions. The rule half of each of the first three falls under section 4's last bullet: "Leaving a [Rule]
narrower than an independent search under clause 3.1 showed it should be, where the reason is
that the wider check is harder to build without [False positives] rather than that the [Hazard]
is absent from what it would add. The [Instances] the search found are fixed regardless; what
stays with the [Owner] is the [Class] left partly undefended."

### 1. The `execx` part

Its known instance also falls under "Accepting a known [Instance] as unfixed for any reason."
Its wider check is harder to build here because it has another shape: a field-read detector
would match nothing in `execx`'s callers. It needs one that follows error values.

- **What:** `internal/metadeploy/batch.go:130-141`, in the main module, treats `execx`'s
  `ErrWaitDelay` as status 0. That is a run cut short taken for the command's own exit. Its
  comment at lines 138-139 gives a reason (the unit "exited 0 while a process it started still
  held its output"), for the owner to weigh. It is
  the one known instance the search found of the hazard in the sibling `execx` class (issue
  #762), which this rule does not cover (Scope decision).

- **Counts:** fixed 0, remaining 1.

- **What stopped it:** it belongs to a class of its own, whose detector follows error values
  rather than field reads. Its fix is on a branch the owner holds, named in issue #762, which
  this remediation did not read.

- **What to try next:** the sibling class's own remediation under issue #762 (its rule, sweep
  and fix), once the owner decides on the held branch.

### 2. Runs assigned on two branches, judged on one

- **What:** the rule keys a read to the latest assignment in source order, so a run assigned on
  one branch and judged only on the other counts as judged (Scope decision).
- **Counts:** fixed 0, remaining 0 known instances (the search and every sweep found none).
- **What stopped it:** the cheap widening, counting every assignment that could reach a read,
  flags correct code where each branch judges its own run (a zero `var res proc.Result` seems
  to reach the read).
- **What to try next:** reaching definitions over the function's control-flow graph
  (`golang.org/x/tools/go/cfg`, or the SSA form's phi nodes), as a widening of this rule.

### 3. A verdict read that decides nothing

- **What:** a read of `TimedOut` or `Leftover` counts wherever it is, so `_ = res.TimedOut`
  satisfies the rule, and so does a verdict read placed after the `Code` read it should guard
  (`code := res.Code; _ = res.TimedOut; _ = res.Leftover; return code`).
- **Counts:** fixed 0, remaining 0 known instances.
- **What stopped it:** requiring the read to sit in a condition flags the common
  `cut := res.TimedOut || res.Leftover; if cut { … }`.
- **What to try next:** following each verdict read's value into a branch condition or a
  returned error, on the same control-flow work as decision 2.

### 4. Two fixed sites in frozen trees (found at landing)

This decision was found at landing. It falls under "Accepting a known [Instance] as unfixed for any
reason." and "Suppressing an [Instance], or removing or disabling an existing [Rule] (clauses 3.4
and 3.5)." It is also under the project's own freeze of extracted trees, which allows only
deletions under such a tree.

- **What:** the landing's CI run failed the `extracted-trees` gate. Two of the 41 fixed sites,
  `qa-nokill-containerwatch` `main.go` and `cmdmaintest.Child`, are in trees that now live in
  `lts-agentic-ccy` and are frozen here. The sites, the exact lines and the options are in
  `2026-12-23-runner-verdict-dropped-frozen-sites.md`.
- **Counts:** both are fixed in the branch (`a1ef33b96`). If the fixes are taken out, 2 remain.
- **What stopped it:** the freeze refuses the added lines, and the rule flags the two sites if
  the fixes are taken out.
- **What to try next:** the owner's choice among the three options in that file. Option (a) is
  recommended: the fixes are made in the trees' own repository, which has queued them, and the
  rule skips the frozen trees here until Plan 00270 deletes them.

The draft's referral of the loop case is withdrawn, because the case is now built (Scope
decision). This rule is merged at full width for everything else. Nothing is weakened.

## Permanence

The rule is in `All()` (97 rules), scoped generic in `ruleScopes`, and runs in go-qa's analyzer
stage over both modules. go-qa blocks on a finding, and it runs in `qa-all.bash`,
`qa-changed.bash` and CI (`.github/workflows/qa.yml`, read, not changed). The green run through
the project's own entry point will be CI's QA on the landing merge commit. CI run `51269453887`,
on the merge `bf7e9c63f`, passed every gate but `extracted-trees` (Decisions 4). go-qa's
analyzer stage, with this rule, passed in that run. A sub-agent may not run go-qa whole, and the full local run is held
for load. So before landing, the reproduction is the rule's own harness and the driver sweep
(above).

## Toolchain and detector gaps

None. The loop case is built in this host (above).

## The original defect

`godeps.vuln` now refuses a cut-short govulncheck run as cannot-judge (exit 2), before reading
`Code`. `godeps/run_test.go` holds it, with a fake run giving `Leftover` and code 0, which
printed `GO-VULN-OK` before the fix.

## Conformance review

First review, of the work at `0bfc3260a`: the work reproduces, but the remediation does not
conform yet. Its findings, and what resolved each:

1. **execx's exclusion rested on a false Part B sentence, and its known instance was not
   routed** (work and report). Resolved in this report: the sentence is withdrawn, the
   exclusion and the `batch.go` instance are referred under both bullets that apply
   (Decisions), and the wider rule is issue #762.
2. **Loop case referred under the wrong bullet** (report). Resolved in the work: the case is
   built (`8a35647f6`, `8d3af2d01`) and the referral withdrawn. Building it also showed the
   `for` post-clause false positive, fixed at `2c9374fcd` and `5877d81fb`.
3. **A Result passed to any call counted as judged** (work). Resolved in the work: red
   `4b80b1134`, green `cd08a9aeb`.
4. **"Each changed package gained a test" was false** (report). Resolved in this report: Fixes
   now says what was tested directly, what by pattern, and the sample.
5. **The judging fact trusts the caller with the error** (observation). Answered under Fixes:
   errcheck and the error-hiding guard hold that.
6. **Housekeeping** (report). This section, and the CI claim under Permanence.

Second review, of the work at `f2742094f`: **the work conforms.** It reproduced the three new
reds and the green at the tip (12 `// want` lines, sweep 0 in both modules). Its findings, and
what resolved each:

- **R1** (report, section 4): the rule half of the `execx` referral quoted the next-wider-rule
  bullet. Resolved in this report: the referral now quotes section 4's last bullet (Decisions).
- **R2** (report): this line, and the "35 packages" claim, which the reviewer did not reproduce.
  I ran those tests myself (Fixes), and the report says so.
- **W1** (work), a promoted `Code`: built, red `40cd0f381`, green `da4f45139`.
- **W2** (work), runs on two branches: referred (Decisions 2).
- **W3** (work), a `Code` read before a return: built, red `40cd0f381`, green `da4f45139`. Its
  sweep found the real site `privatenames.askStatus`, fixed test first (`b7c79ba78`).
- **W4** (work), a verdict read that decides nothing: referred (Decisions 3).
- **W5** (work), a copy of a judged Result flagged: recorded as flagged though hazard-free (Scope
  decision). It only over-reports.

Third review, of the work at `da4f45139` and this report at `12aa554e9`: **the work and the
report conform**, with no work findings and no open report findings
(`2026-12-23-runner-verdict-dropped-review-3.md`). It also found `p := &res; p.Code` flagged, an
over-report of the same family as the copy case, which hides nothing.
