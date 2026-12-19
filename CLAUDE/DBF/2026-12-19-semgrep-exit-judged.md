# Defence Before Fix report: a JSON-mode semgrep run judged by its exit status (issue #706)

## Specification followed

Defence Before Fix method specification **version 1.1.0, published 2026-10-02**, read from the
plugin's cached copy (`defence-before-fix-defence-before-fix/spec/SPEC.md` in the plugin data
directory). The refresh script was not run in this session, so the copy is the cached one, not a
fresh fetch. The `defence-before-fix:dbf` skill 0.3.0 (its `SKILL.md`, the report template and
the Go toolchain guide `references/toolchain/go.md`) was read for this revision. The first pass
of this remediation (commits `9e62bc1de` to `31d9692f8`) was done without the skill loaded and
without reading the specification; the conformance review found that, and this revision is
written against the copy named here. Every clause quoted below is quoted from that copy.

## Toolchain

- **Language:** Go. Every program in this repository that runs semgrep is Go under `src-go/qa`.
  Bash, Python and workflows hold no semgrep run (independent search, technique 1).
- **Guide:** `references/toolchain/go.md`. Rule host: an analyzer on
  `golang.org/x/tools/go/analysis`, the guide's native host for "any class over syntax and
  types". It is registered in `rules.All()` and built into the project driver
  (`src-go/qa/driver`, a multichecker).
- **Entry point:** go-qa-ci's `analyzers` stage of the Go gate (`scripts/qa-go-qa.bash`), which
  `qa-changed.bash`, `qa-all.bash` and CI run. A finding fails the gate.
- **Commands:** the single-rule harness is
  `go test ./rules/ -run TestSemgrepExitJudged` (`analysistest` over `testdata/semgrepexit`).
  The sweep is `go vet -vettool=<driver> -project_semgrep_exit_judged ./...` in each module
  (`src-go/qa`, `src-go`); `go vet` analyses test files by default. Identifier resolution is
  `<driver> help project_semgrep_exit_judged` (the analyzer's `Doc`) and the
  `CLAUDE/GoProjectRules.md` section of the same name. Listing is `<driver> help`.
- **Calibration:** the project's recorded one (`CLAUDE/GoProjectRules.md`): first-party Go in
  both modules, test files included, `vendor/` and `testdata/` excluded.

## Defect and class

**Originating instance:** `src-go/qa/ghscopes/scan.go`, `scan` (before `d65e582f9`). On
`res.Code >= 2` it returned `semgrep failed (exit %d)\n%s` with stderr only. qa-changed's
argv-leak gate failed once with the bare line `semgrep failed (exit 2)`, then passed on a rerun.

**Class (unchanged since attribution):** a function that runs semgrep in JSON mode and judges the
run's exit status itself, so an abnormal exit is reported by its status and stderr while the
cause, which semgrep wrote into the report's `errors`, is dropped.

**Hazard:** a gate failure that cannot be diagnosed. A transient fault (the issue's case) leaves
no trace. A lasting one (a rule semgrep cannot load) sends the reader to rerun with flags instead
of reading the cause the run already produced. A run a signal killed can also be taken as a pass.

**Behaviour pinned (clause 3.1, fifth item):** the reported behaviour (a semgrep failure whose
message lacks the cause) is pinned by tests a runner executes, one per gate. In each, a fake
semgrep exits 2 with empty stderr and a report holding one error, and the message must name it.
The tests are listed under "The original defect".

## Rule

- **Detector and identifier:** the analyzer `project_semgrep_exit_judged`
  (`src-go/qa/rules/semgrepexit.go`).
- **Message:** `semgrep's exit status judged outside semgrepreport's ExitError or NonzeroExitError in code that runs semgrep in JSON mode (project_semgrep_exit_judged): on an abnormal exit the cause is in the report's errors, not on stderr; hand the status to semgrepreport.ExitError (or NonzeroExitError)`.
- **Documentation:** the analyzer's `Doc` and `CLAUDE/GoProjectRules.md`
  § `project_semgrep_exit_judged`. Both state what the rule is about, why it exists, and how to
  fix with `ExitError` or `NonzeroExitError` (W6).

**Width, as widened in `e182c847c`.** The rule looks at code that runs semgrep in JSON mode:

- a function declaration, or a function literal a package-level declaration holds;
- that holds the string constant `"semgrep"` and a constant `"--json"`, `"--json-output"` or
  `"--json-output=<file>"`;
- either itself, or in the initialiser of a package-level variable it names.

In that code it flags every use of `proc.Result.Code` except an argument to a function of
`semgrepreport` or to `fmt.Errorf`. That covers:

- comparisons and switches;
- copies, writes and returns;
- a composite literal's field;
- an argument to any other function: a local helper, `slices.Contains`, `t.Fatalf`;
- an index or map lookup keyed by the status.

Test files and package `semgrepreport` are judged too; the first pass excluded both.

**Excluded as not carrying the hazard:** an argument to `fmt.Errorf`. The sentence is under
Scope decision. Also excluded: semgrep in text mode (`--version`), whose errors go to stderr;
another program; a `Code` field of another type.

**Next wider rule (W4):** the cross-function rule. It drops this rule's distinguishing detail
(that the run and the use are in one function). It would follow a `proc.Result` from a
semgrep-JSON run, through a returned value, a function value or a parameter, carried as
`go/analysis` facts, to a use of its `Code` in another function. It is not built. The
reason, and the referral, are under Scope decision and Decisions referred to the owner.

## Proof

- **Fixture red, then green.** The widened `// want` cases were written first: `badexit/widened.go`,
  `badexit/bad_test.go`, and the owner's `selfJudged` in `internal/semgrepreport/report.go`. Run
  against the unwidened rule (the rule source of `28b78c7c8`),
  `go test ./rules/ -run TestSemgrepExitJudged` failed, missing all ten expected diagnostics:

  - `widened.go` lines 19, 31, 43, 55, 70, 89, 91 and 92;
  - `bad_test.go:12`;
  - `report.go:42`.

  With the widened rule it passed.

- **Real tree red, at commit `e182c847c`** (the widened rule committed alone, before any fix).
  The driver built from that commit,
  `go vet -vettool=<driver> -project_semgrep_exit_judged ./...`, gave exit 1 with 4 findings in
  `src-go/qa`:

  - `changed/checks.go:676:48`
  - `changed/checks.go:684:60`
  - `changed/rulegate_test.go:324:19`
  - `changed/rulegate_test.go:325:62`

  It gave exit 0 with 0 findings in `src-go`.

- The first pass's red (`9e62bc1de`, 5 findings on the five gates) stands, as the review
  reproduced it.

- **Green, at commit `a75bb8999`:** the driver over `src-go/qa` and over `src-go` gave exit 0
  with 0 findings each. `go test ./rules/...` passed (the fixture harness, `TestAllIsValid` and
  the scope test; the rules source is identical at `e182c847c`, so that run stands for the red
  commit's suite too: it is red on the real tree's findings only). `go test ./changed/ ./internal/semgrepreport/` passed, the real-semgrep `TestTheRuleGateReaderAgreesWithRealSemgrep`
  included. All runs were made with `GOFLAGS=-p=4` and `GOMAXPROCS=4`.

## Independent search

**File:** `CLAUDE/DBF/2026-12-19-semgrep-exit-judged-search.md`, committed in `28b78c7c8`. A
separate agent did the search without sight of the rule. Its independence disclosure records
one lapse: grep result lines from the rule's fixture files appeared in its output, and the files
were not opened. It searched after the first pass's rule existed, but it was dispatched without
the rule. Its techniques use nothing of the detector.

**Technique 1, text search:**

- every file naming semgrep;
- `"semgrep"`, `--json` and `--json-output` in Go;
- semgrep at a command position in bash, Python and YAML;
- every `semgrepreport.` use;
- every `.Code` read in the semgrep gate packages.

It found seven JSON-mode run sites (T1-T7), all in Go.

**Technique 2, reading by data flow:** each run's `proc.Result`, followed through every wrapper
into every place its `Code`, `TimedOut` or `Leftover` is compared, rewritten, stored or returned.

**What each found that the other could not have checked:**

- Only the text search could establish the negative space: no bash, Python, workflow or plan
  script runs semgrep, and every rule gate command routes through four packages.
- Only the reading found D1: a status rewritten in `changed/run.go`'s `runCmd`, a function that
  never names semgrep. It also found D2 (the status stored and returned in `changed`) and showed
  that T6 is reachable only with an error-free report.

**Saturation:** the reading added no in-class instance the text search had missed. A third pass
(the `.Code` sweep) found nothing new.

**What the search found that the first rule missed:**

- T7 (`rulegate_test.go`), hidden by the test-file exclusion;
- T6 (`selftest.go:169`), cross-function and in the excluded owner package.

The rule was widened in response (W1, W2): the test-file and owner exclusions were dropped, and
the call-argument allowance was narrowed to `semgrepreport` and `fmt.Errorf`. The widened rule
catches T7. T6 stays outside any single-function rule; see Scope decision.

## Scope decision

**Class sentence, unchanged:** "a function that runs semgrep in JSON mode and judges the run's
exit status itself, so an abnormal exit is reported by its status and stderr while the cause,
which semgrep wrote into the report's `errors`, is dropped."

**The sentence, part by part:**

| Part                                                                                    | Detected?                                                                                                                                                                                                                                                                                                                                                                                                                           | Shown by                                                                                                                                                                                                                                   |
| --------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| "a function"                                                                            | Yes for a function declaration (test files and `semgrepreport` included) and for a function literal a package-level declaration holds; a closure inside a function is part of it. **No** where the run and the use are in two functions (the next wider rule, below).                                                                                                                                                               | `badexit/*.go` functions; `widened.go` `scanVar`; `bad_test.go`; the owner's `selfJudged`; the cross-function miss is T6                                                                                                                   |
| "that runs semgrep"                                                                     | Yes when the program name is the constant `"semgrep"`, a named constant, or in a package-level variable's initialiser. **No** for a name computed at run time (none exists: every run site the search found spells `"semgrep"` as a constant).                                                                                                                                                                                      | `bad.go` `toFile` (named constant); `widened.go` `fromVar` (package-level argv)                                                                                                                                                            |
| "in JSON mode"                                                                          | Yes: `--json`, `--json-output`, `--json-output=<file>`; text mode (`--version`) is left alone.                                                                                                                                                                                                                                                                                                                                      | `bad.go` `toFile`, `toFileEq`; `good.go` `version`                                                                                                                                                                                         |
| "and judges the run's exit status itself"                                               | Yes, as any use of `proc.Result.Code` other than an argument to `semgrepreport` or `fmt.Errorf`: comparison either side, through a pointer and parentheses, switch, tagless switch case, copy, write, return, literal field, any other call's argument (helper, `slices.Contains`), index or map lookup. **No** for a status read through another type than `proc.Result` (none exists: every run goes through `qa/internal/proc`). | `bad.go` (6 cases), `widened.go` (8 cases), `bad_test.go`, `report.go` `selfJudged`; clean: `good.go` `scan` (`ExitError` and `fmt.Errorf`), `strict` (`NonzeroExitError`), `otherCode`, `git`; `report.go` `scan` (the owner's own judge) |
| "so an abnormal exit is reported by its status and stderr while the cause … is dropped" | The consequence, not a syntactic part: the rule flags the judgement that produces it.                                                                                                                                                                                                                                                                                                                                               | The behaviour tests under "The original defect"                                                                                                                                                                                            |

**Every finding in the search file:**

| Finding                                                                                                                      | Marking                                                | Reason, and how confirmed                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| ---------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| T1 `ghscopes/scan.go:162-169`, T2 `sttrules/scan.go:69-82`, T3 `readywait/scan.go:200-213`, T4 `patterns/semgrep.go:117-127` | Outside the class (fixed in the first pass)            | Each hands the status to `ExitError` or `NonzeroExitError`, and formats it afterwards only in `fmt.Errorf`. Part B sentence: "an argument to `fmt.Errorf` is formatted into an error and decides nothing, and an error cannot be compared back to the status, so an abnormal exit cannot pass there and the report's errors cannot be dropped there". Confirmed by reading each `fmt.Errorf` the search lists (T1 173/175, T2 81, T3 212): each is reached only after the judge returned nil, that is, for 0 or 1. The rule is silent on them at the green commit.                 |
| T5 `changed/checks.go:664-685`, the `ExitError` call                                                                         | Outside the class                                      | Judged by the shared judge.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| D2 `changed/checks.go:675-676` and `:684`, the raw status stored in the check result                                         | **Caught by the widened rule** (`:676`, `:684`); fixed | The search placed D2 outside because `timed` takes no failure as a pass. The rule draws the class at the handoff because no Part B sentence can be written for a literal's field: the value reaches `timed`, which judges `res.code` itself (`!= 0`, and `== ExitCannotRun` for a gate check). `ExitCannotRun` is 2, semgrep's own abnormal status, so semgrep's 2 carried on reads as "could not run" in the session's vocabulary. Fixed to carry the check's own failure code 1.                                                                                                 |
| T6 `semgrepreport/selftest.go:169`                                                                                           | **Inside the class, missed by the rule**               | A direct `res.Code != 0` after the report decoded with no errors. It printed the status and stderr, and named a kill by a signal as "exited -1". It is in class by form. The search grades the hazard weak (no report error can be lost on that path), not absent. It is cross-function: `argv` and `judge` are two methods, joined through a closure handed to `Prove`. It is fixed through `NonzeroExitError` (test `TestSelfTestJudgesAFailedExitThroughTheJudge`, red before the fix) and counted. The rule stays narrower than this miss: see the cross-function rule, below. |
| T7 `changed/rulegate_test.go:322-326`                                                                                        | **Caught by the widened rule** (`:324`, `:325`); fixed | A test runs real `semgrep --json --quiet` and judges `res.Code >= 2`, printing `exit %d` and stderr: the issue's shape. A signal kill (-1, not timed out) also passed this check. Fixed to judge through `ExitError`, with the timeout and leftover checks kept and named.                                                                                                                                                                                                                                                                                                         |
| R1 `runTool` in the four gate wrappers                                                                                       | Outside the class                                      | Each turns `TimedOut` and `Leftover` into errors before the status reaches the judge, and none judges `Code`. Confirmed by the driver: silent on those files, which name no JSON flag.                                                                                                                                                                                                                                                                                                                                                                                             |
| R2, the self-test closures handed to `Prove`                                                                                 | Judged as T6                                           | The closure reaches `selftest.go`'s `judge`, now fully through the judges.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| D1 `changed/run.go:607-610`, `runCmd` turns a leftover-process exit 0 into 1                                                 | **Outside the class; a separate finding**              | `runCmd` never names semgrep and is not a judgement of semgrep's status. It is a status fabricated before the shared judge sees it: a killed leftover becomes exit 1, which `ExitError` reads as "findings". It carries the class's second hazard (a killed run taken as a pass) by a route the class does not describe, so it is a different class. It is not fixed here; it is filed as **issue #713**.                                                                                                                                                                          |
| `--version` probes, test fakes, the golden capture stub, `git` status checks in tests                                        | Outside the class                                      | Text mode writes its errors to stderr; a fake emits a status and judges none; `git` is another program. The rule leaves them alone (the `good.go` cases `version` and `git`), and the driver is silent on them at the green commit.                                                                                                                                                                                                                                                                                                                                                |

**The in-class miss and its route.** T6 shows a part the rule does not check: "a function", where
the run and the judgement are in two. The next wider rule would catch it. That rule follows a
`proc.Result` from a semgrep-JSON run to a `Code` use in another function, through a return, a
function value or a parameter.

It is not built, because no practical version of it avoids false positives. T6's path runs from
`argv`, a method returning a `[]string`, into a closure built in another package
(`ghscopes/scan.go:55` and three siblings) over `runTool`. The closure is handed to `Prove` as a
function value, and its result reaches `judge` as a parameter. `go/analysis` facts attach to
objects, not to values flowing through function values. Following that path needs
interprocedural value flow (SSA with taint across packages). The practical approximation is "any
`proc.Result` parameter or return in a package that runs semgrep in JSON mode". It would flag
`changed`, `ghscopes`, `readywait` and `sttrules`, which run git and judge git's status through
the same `proc.Result`: false positives with no hazard.

Under clause 3.1: "where the [Practitioner] leaves the [Rule] unwidened because the wider check is
harder to build without [False positives], that is the [Owner]'s decision under section 4 and is
recorded as one." It is referred below. The T6 instance is fixed regardless, as section 4
requires: "The [Instances] the search found are fixed regardless; what stays with the [Owner] is
the [Class] left partly undefended."

**The `fmt.Errorf` allowance (clause 3.3 Part B).** "Can the [Practitioner] write down why the
[Hazard] cannot arise in the code being excluded? If they can, the exclusion is a [Narrowing], it
is theirs to make, and they record that sentence."

The sentence is: an argument to `fmt.Errorf` is formatted into an error and decides nothing; the
call yields an error, from which no comparison can read the status back; so an abnormal exit
cannot pass there, and the report's errors cannot be dropped there.

The search confirms it. Every `fmt.Errorf` holding the status in a scope the rule judges was
read (T1-T3 above, and `good.go`). Each is reached after the judge returned or beside its error.

The first pass allowed every call argument and every literal field. No sentence can be written
for those (T7 was reached through `t.Fatalf`, and D2 through a literal), so they are no longer
allowed. Clause 3.3: "If the excluded code **carries the [Hazard]**, the exclusion is
[Suppression] and is forbidden to the [Practitioner]".

**The dropped test-file exclusion (W2).** The hazard was shown present in a test (T7), so no
sentence exists. The exclusion was removed rather than referred. Section 4 says "Where the
[Practitioner] is not confident that code they are about to exclude is free of the [Hazard], that
exclusion is a [Suppression] and belongs to the [Owner]", and dropping it is no exclusion at all.

**The dropped owner-package exclusion.** `semgrepreport`'s judges take the status as an `int` and
never touch `proc.Result`. Its self-test held an instance (T6). So the package is judged like any
other, and its own calls to `ExitError` pass as arguments to a `semgrepreport` function.

**Upper bound.** At the green commit the rule fires on nothing in either module. On the fixtures
it fires only on the `want` lines. Every clean case is silent: `ExitError`, `NonzeroExitError`,
`fmt.Errorf`, text mode, git, another type's `Code`.

## Sweep and count

**Scope (the project's recorded decision, `CLAUDE/GoProjectRules.md`):**

- First-party Go in both modules (`src-go`, `src-go/qa`), test files included.
- `vendor/` and `testdata/` are excluded: `./...` leaves them out. The rule's own fixtures are
  never instances.
- Go is the only language the pattern can occur in: the independent search shows no bash,
  Python or workflow runs semgrep.
- No generated Go file names semgrep.

**Runs:** the driver, `go vet -vettool=<driver> -project_semgrep_exit_judged ./...`, once per
module.

**Count:**

- First pass (`9e62bc1de`): 5 rule findings, plus the self-test's decode path found by reading.
  6 instances, all fixed in `d65e582f9`.
- This revision (`e182c847c`): 4 rule findings at 3 sites, plus T6 found by the search and
  missed by the rule. That is 4 instances:
  - `changed/checks.go:676`
  - `changed/checks.go:684`
  - `changed/rulegate_test.go:324-325` (one judgement, two flagged uses)
  - `semgrepreport/selftest.go:169`
- **Total: 10 instances, 10 fixed, 0 remaining.**

**Narrowing:** only the `fmt.Errorf` allowance and text mode, each with its sentence above.
Nothing was narrowed to reduce the count.

## Fixes

Each instance was examined individually. None received a change by pattern.

- `changed/checks.go:676` (timed out) and `:684` (judge failed): the check result carries the
  check's own failure code 1, not semgrep's status. `TestSemgrepFailuresAreFailuresNotPasses`
  now requires code exactly 1 and has a timed-out case. It was red before the fix: four cases
  carried -1 or 2.
- `changed/rulegate_test.go:322-327`:
  - an error, a timeout and a leftover process each fail by name;
  - the status is judged by `semgrepreport.ExitError`, so an exit of 2 or more, or a kill by a
    signal, names the report's errors instead of a bare status;
  - the test passed before and after, against real semgrep (it is a real-semgrep test with no
    fault to inject; the judge's behaviour is pinned by `exit_test.go`).
- `semgrepreport/selftest.go:169`: judged by `NonzeroExitError` (the self-test passes no
  `--error`, so only 0 is clean, as before). A nonzero status after an error-free report now
  names the status, a kill as a kill, the report's state and stderr.
  `TestSelfTestJudgesAFailedExitThroughTheJudge` was red before the fix.
- The first pass's six fixes stand, as the review checked them.

No instance was satisfied by suppressing the rule. The project's Go has no suppression route
for these rules (no `nolint` reaches a project analyzer), and none was added. No instance was
left with the hazard in place.

## Decisions referred to the owner

**1. The cross-function rule is left unbuilt, so the rule is narrower than the search showed it
should be (T6).** It falls under this section 4 bullet:

> Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where
> the reason is that the wider check is harder to build without [False positives] rather
> than that the [Hazard] is absent from what it would add. The [Instances] the search found are
> fixed regardless; what stays with the [Owner] is the [Class] left partly undefended.

It is also the next wider rule clause 3.1 required to be named. Once T6 is fixed, no instance of
it exists today, which is this bullet's ground too:

> Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to name, where
> it was rejected because no [Instance] of it exists today rather than because the [Hazard] cannot
> arise there.

- **Count:** 1 found (T6), 1 fixed, 0 remaining.
- **What stopped it:** following a `proc.Result` through a function value and a parameter needs
  interprocedural value flow. `go/analysis` facts attach to objects. The approximation that
  facts allow would flag the git runs in the same packages.
- **What to try next:** an SSA-based analyzer (`golang.org/x/tools/go/analysis/passes/buildssa`)
  that taints a `proc.Result` whose `Cmd.Argv` holds the `"semgrep"` and JSON-flag constants, and
  follows it through calls in the package, with facts on functions exporting "returns a semgrep
  result" across packages.
- **What it would take:** a new analyzer of a few hundred lines with fixtures for each flow
  (return, closure, parameter, method). The cost is the closure-through-`Prove` path, which
  crosses packages as a function value.
- **The rule is not weakened:** it merges at the width above, which is wider than the first pass.
  It does not stay unmerged, because the referral concerns a wider rule, not a weakening of this
  one, and no known instance remains.

**2. No other decision is referred.** Dropping the two exclusions, narrowing the argument
allowance and fixing every instance were within the practitioner's authority (section 4: "What
[Class] the [Defect] belongs to, and where its bounds sit").

## Permanence

- **Where it blocks:** the rule is in `rules.All()`, run by go-qa-ci's `analyzers` stage of
  `scripts/qa-go-qa.bash`. That gate is in `qa-changed.bash` (for a `src-go/` change),
  `qa-all.bash` and CI (`.github/workflows/qa.yml` runs `qa-changed.bash` in diff mode on every
  branch push, and `qa-all.bash` on the release flow, as read from that file and `CLAUDE/QA.md`;
  this run did not change CI). A finding fails the stage.

- **Entry-point run in this revision:** `scripts/qa-go-qa.bash --no-wait -t analyzers` at
  `a75bb8999` (the Go gate, restricted to its analyzers stage, which runs the project driver as
  `go vet -vettool` over both modules): `analyzers passed in 58.1s`, exit 0. The driver built
  from the same tree lists `project_semgrep_exit_judged` among its analyzers (`<driver> help`),
  so the rule was loaded. A sub-agent may not run full QA, so the whole `qa-changed.bash` was not
  run in this revision; CI runs it on the branch push.

- **The first pass's entry-point run failed.** It did not show a green run through the entry
  point. Its `qa-changed` run (scratch log, untracked) ended `qa-changed FAILED`, exit 2:

  - go-qa's `analyzers` stage passed;
  - the `go` step timed out at 30 minutes;
  - the `walk-open` and `exit-count` gates could not run inside it. Each was run alone
    afterwards and passed.

  The first report did not say so. The review's finding R4 is right.

## Toolchain and detector gaps

- `go vet -vettool` prints the message only, not the analyzer's name, as the Go guide says. The
  identifier sits in the message by the project's convention.
- No other gap. The cross-function rule is a build cost, not a detector gap: the SSA pass is
  available to an analyzer.
- **Dogfooding fault, carried from the first pass:** the hooks-daemon's block messages name
  `.claude/hooks-daemon/bin/hooks-daemon` by a relative path, which does not exist in a linked
  agent worktree. The daemon is not this repository's code; the fault went to the coordinator to
  report upstream.

## The original defect

**Fix (`d65e582f9`, `31d9692f8`):** `semgrepreport.ExitError` (0 and 1 pass) and
`NonzeroExitError` (only 0 passes) name:

- the status, or a kill by a signal;
- each of the report's `errors` with its level, up to 20, counting the rest;
- the report as written when it is not JSON, cut at 4 KiB;
- stderr.

Every run uses one of them.

**Tests that reproduce the defect and now pass.** In each, a fake semgrep exits 2 with empty
stderr and a report holding one error, which the message must name:

- `ghscopes`: `TestASemgrepFailureNamesTheErrorsOfItsReport`, the originating gate. It was red
  before the fix.
- `patterns`: `TestP11ASemgrepFailureNamesTheErrorsOfItsReport`. It was red before the fix.
- `readywait` and `sttrules`: `TestASemgrepFailureNamesTheErrorsOfItsReport`.
- `changed`: `TestSemgrepFailuresAreFailuresNotPasses`, case "issue #706".
- `semgrepreport`: `TestSelfTestWithoutAReportNamesTheErrorsSemgrepGave`.

The transient exit 2 itself cannot be reproduced on demand; the fake stands in for it.

## Conformance review

**First review:** `CLAUDE/DBF/2026-12-19-semgrep-exit-judged-review.md`, committed in
`114a21e49`. It reproduced the red at `9e62bc1de` and the green at `31d9692f8` through the
detector, and did not reproduce the entry point (the QA lock was held throughout). **Verdict:
does not conform, as a remediation or as a defence.**

| Finding                                       | Kind   | Resolution                                                                                                                                                                                                                                                   |
| --------------------------------------------- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| W1 rule narrower than the class               | work   | Widened in `e182c847c`: helper, `slices.Contains`, map lookup, package-level function literal and package-level argv each a `// want` case; the argument allowance narrowed to `semgrepreport` and `fmt.Errorf` (with its sentence), literal fields flagged. |
| W2 unfixed test instance, unwritten exclusion | work   | Test-file exclusion dropped in `e182c847c`; `rulegate_test.go` fixed in `a75bb8999`; the owner exclusion dropped too; T6 fixed in `a75bb8999`.                                                                                                               |
| W3 no independent search                      | work   | Done by a separate agent: `-search.md`, `28b78c7c8`; reconciled under Scope decision.                                                                                                                                                                        |
| W4 next wider rule not named                  | work   | Named (the cross-function rule), not built, referred under section 4 with its bullets quoted.                                                                                                                                                                |
| W5 red commit red for bookkeeping too         | work   | Noted. `e182c847c` adds no rule, so `TestAllIsValid` and the scope test are unaffected; that commit is red on the rule's findings only.                                                                                                                      |
| W6 `Doc` omits `NonzeroExitError`             | work   | Added to `Doc` in `e182c847c`.                                                                                                                                                                                                                               |
| R1 template not filled                        | report | This revision fills every heading.                                                                                                                                                                                                                           |
| R2 Scope decision                             | report | Rewritten: part by part, every search finding placed, clauses quoted.                                                                                                                                                                                        |
| R3 specification version                      | report | Stated: 1.1.0, cached copy.                                                                                                                                                                                                                                  |
| R4 detector runs only; failed qa-changed      | report | The failed `qa-changed` run is recorded under Permanence. This revision's entry-point run is recorded there.                                                                                                                                                 |
| R5 "Not caught" incomplete                    | report | The rule's `Doc` and the catalogue now list every form not caught, and why.                                                                                                                                                                                  |

**Second review: pending.** W1, W2 and W4 changed commits, so the reviewer must reproduce red at
`e182c847c` and green at the final commit.
