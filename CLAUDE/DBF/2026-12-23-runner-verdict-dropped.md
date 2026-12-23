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

- **Identifier:** `project_runner_verdict_dropped`, in `src-go/qa/rules/runnerverdict.go`,
  documented in `CLAUDE/GoProjectRules.md` (catalogue row and section).
- **Message:** "a run's exit status read without both runner verdicts: a run the runner cut
  short (TimedOut, Leftover) is taken for the command's own exit
  (project_runner_verdict_dropped); treat res.TimedOut and res.Leftover as a failure of the
  command before reading res.Code".
- **What it flags:** outside test files, a read of `Code` of a `proc.Result` in a function that
  does none of the following: read both verdicts of that Result, hand it on whole (return it,
  pass it, store it), or get it from a function that judges its run.
- **Judging wrappers:** a judging function is one that returns a Result whose two verdicts it
  read. It is exported as an analysis fact, so wrappers such as `runTool` count across packages.
- **Keying:** a Result is keyed by its variable or field path and by the latest assignment to
  it, so a reused variable is judged run by run.
- **Off other expressions:** a `Code` read off a call, an index, an assertion or a receive is
  always reported.
- **Excluded as hazard-free:** test files, which do not judge real runs (the rule's
  test-file skip); building a Result; reading output without the code.
- **Next wider rule considered and not built:** one over every runner of the repository, taking
  in the kit's `execx` in the main module. `execx` reports a leftover as `exec.ErrWaitDelay`, an
  error beside its Result rather than a field on it. That is a different API and hazard shape:
  its detector would follow error values, not field reads. So it is a sibling class with its own
  DBF (issue #762), not a widening of this one. Its one confident instance is on a branch the
  owner holds.

## Proof

- **Defence red:** `a67d9e0c9`, a commit of its own before any fix.
  - Fixture `testdata/runnerverdict`: 8 findings, the clean cases clean.
  - Real tree: 40 findings in `src-go/qa`, 0 in `src-go`.
- **Widening red:** `bcb32219f`, the reuse fixture added with the rule unchanged. It failed with
  `bad.go:33: no diagnostic was reported matching project_runner_verdict_dropped`. The rule then
  followed assignments, and the fixture is green: 9 findings, clean cases clean.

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
| an assignment reaching a read only by a loop's turn | no       | in-class miss: no instance in the search; see below                                            |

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

The search's sibling class (part (c), `execx` and `exec.ErrWaitDelay`) is **outside the class**.
The sentence clause 3.3 Part B asks for: *the hazard of this class cannot arise in `execx`
callers, because `execx` keeps no `TimedOut` or `Leftover` field on its Result: its leftover
verdict is an error value returned beside the Result, which is the hazard of a different class.*
Confirmed by search: the searcher read `execx.go:214-217` and the callers that inspect the
error, and no `execx` caller reads a `proc.Result`. It is recorded as issue #762, for its own
DBF.

### In-class misses and their routes

- **One variable reused for two runs.** The rule was widened to catch it, red at `bcb32219f`
  then green at `67b0dc61c`. Clause 3.1: "If an independent search finds [Instances]
  the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be widened until it
  catches them." The search found no instance. Widening rather than leaving it was taken under
  section 4, as the practitioner's own decision: "What [Class] the [Defect] belongs to, and
  where its bounds sit (clause 3.1)."
- **An assignment that reaches a read only by a loop going round again.** Not widened. The
  rule's model is source order inside one function, and a loop's later assignment reaching an
  earlier read needs control-flow analysis. That is buildable, so this is not a toolchain gap.
  No instance exists in the tree. Leaving it unbuilt for that reason is the owner's decision
  under section 4: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the
  [Practitioner] to name, where it was rejected because no [Instance] of it exists today rather
  than because the [Hazard] cannot arise there." It is referred below.

## Sweep and count

- **Scope:** every first-party Go package of both modules, `src-go` and `src-go/qa`, vendored
  code excluded (the driver over `./...` of each module, which never reads `vendor/` as
  first-party), test files excluded by the rule as above.
- **Counts:** 40 findings at `a67d9e0c9`, all in `src-go/qa`, 0 in `src-go`. After the
  fixes, and with the reuse widening, the sweep finds 0 in both modules: the widening found no
  reuse site.
- **Narrowing:** none.

## Fixes

All 40 sites are fixed, in five commits from `8f1d47aca` to `a1ef33b96`. A sub-agent made them,
examining each site, and they were re-checked here (sweep 0, 35 changed packages' tests pass).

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
- **Tests.** Each changed package gained a test with its fake runner giving `TimedOut` and
  `Leftover` (with code 0) and asserting the failure.
- **No suppression.** No instance was satisfied by suppressing the rule, adding a `table.go`
  row, or leaving the hazard in place.

## Decisions referred to the owner

One, under section 4: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the
[Practitioner] to name, where it was rejected because no [Instance] of it exists today rather
than because the [Hazard] cannot arise there."

- **What:** the rule does not follow a loop's later assignment back to an earlier read.
- **Counts:** fixed 0, remaining 0 known instances (the search and the sweep found none).
- **What stopped it:** it needs control-flow analysis, which this rule host offers (`ctrlflow`,
  SSA) but which is a rule of its own size.
- **What to try next:** a pass over the SSA form that follows each `Result` value through phi
  nodes.

The rule is merged at full width for everything else. Nothing is weakened.

The sibling class (`execx`, issue #762) is not a referral of this report. It is a class of its
own, waiting on the owner-held branch named in that issue.

## Permanence

The rule is in `All()` (97 rules), scoped generic in `ruleScopes`, and runs in go-qa's analyzer
stage over both modules. go-qa blocks on a finding, and it runs in `qa-all.bash`,
`qa-changed.bash` and CI (`.github/workflows/qa.yml`, read, not changed). The green run through
the project's own entry point is CI's QA on the landing merge commit.

## Toolchain and detector gaps

None. The loop case is buildable in this host (above).

## The original defect

`godeps.vuln` now refuses a cut-short govulncheck run as cannot-judge (exit 2), before reading
`Code`. `godeps/run_test.go` holds it, with a fake run giving `Leftover` and code 0, which
printed `GO-VULN-OK` before the fix.

## Conformance review

Pending.
