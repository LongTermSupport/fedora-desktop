# Second conformance review: project_semgrep_exit_judged (issue #706)

Reviewer: the Defence Before Fix conformance reviewer, against SPEC.md v1.1.0 (the plugin's
cached copy) sections 3, 4, 7 and 8. Commits: first defence `9e62bc1de`, widened defence
`e182c847c`, final work commit `a75bb8999`; the branch tip `8701e0a76` changes only the report.
Report reviewed: `CLAUDE/DBF/2026-12-19-semgrep-exit-judged.md` at `8701e0a76`. Search file:
`CLAUDE/DBF/2026-12-19-semgrep-exit-judged-search.md`. First review:
`CLAUDE/DBF/2026-12-19-semgrep-exit-judged-review.md`.

## Verdict

**Does not conform, as a remediation or as a defence.** Every first-review finding is resolved
in substance. The reds and the green reproduce through the project's entry point. Two problems
remain:

- The widened rule fired on two sites that carry no hazard (W7), and the report justifies those
  two findings with a statement the code contradicts (R6). Clause 3.1's upper bound is a MUST.
- Four in-class forms are still silent, with no widening and no route (W8 to W11). Clause 3.1
  and the template both say: "a part the rule does not check is an in-class miss, whether or
  not the search found an instance of it". None of the four has an instance in the tree today.

## Reproduction (section 7)

All runs were in a detached worktree under `untracked/worktrees/`, switched with
`git checkout --detach`. The worktree was removed (clean, without force) at the end.
`GOFLAGS=-p=4`, `GOMAXPROCS=4`.

The entry point was `scripts/qa-go-qa.bash --no-wait -t analyzers`: the Go gate, restricted to
go-qa-ci's `analyzers` stage. The QA lock was free, so it ran without waiting. No full-suite run
was needed, so nothing was refused.

| Commit      | Entry point result                                                                                                                                                                                                                                                                                        |
| ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `9e62bc1de` | **Red.** `analyzers: FAILED`, exit 1. Five `error[project_semgrep_exit_judged]` findings: `changed/checks.go:679`, `ghscopes/scan.go:169`, `patterns/semgrep.go:121`, `readywait/scan.go:208`, `sttrules/scan.go:77`. This matches the report and the first review, which reproduced it by detector only. |
| `e182c847c` | **Red.** `analyzers: FAILED`, exit 1. Exactly four findings, all from this rule: `changed/checks.go:676`, `:684`, `changed/rulegate_test.go:324`, `:325`. At the same commit, `go test ./rules/ -run 'TestSemgrepExitJudged\|TestAllIsValid\|Scope'` passed, so this red comes from the rule alone (W5).  |
| `a75bb8999` | **Green.** `analyzers: passed`, exit 0. `go test -count=1 ./rules/ ./changed/ ./internal/semgrepreport/` passed, including the fixture harness and the real-semgrep `rulegate_test.go`.                                                                                                                   |

**The rule was loaded in the green run.** At `a75bb8999` I added two review probes with a plain
`r.Code >= 2` / `r.Code != 0` comparison to the tree: `zzprobe/probe.go:18` and
`internal/semgrepreport/zz_probe.go:31`. The same entry point then failed with exactly those two
`project_semgrep_exit_judged` findings. It also gave two `project_package_tests` findings,
because the probe packages have no tests. A driver built from `src-go/qa/driver` lists the rule
in `<driver> help`, and `<driver> help project_semgrep_exit_judged` prints its `Doc`. The probes
were deleted before the worktree was removed. The probe forms that stayed silent are W8 to W11.

**Not reproduced:**

- The report's fixture red: the widened `want` cases run against the unwidened rule source. It
  rests on the report. The real-tree red at `e182c847c` reproduces, and that is the clause 3.3
  proof.
- The originating symptom (a transient semgrep exit 2) cannot be reproduced on demand. The
  fake-semgrep behaviour tests stand in for it, and they pass at `a75bb8999`.

## First-review findings

| Finding | Kind   | Status at `8701e0a76`                                                                                                                                                                                                                                                                                     |
| ------- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| W1      | work   | **Resolved** for every form the first review named (helper, `slices.Contains`, map lookup, package-level function literal, package-level argv): each is a `want` case, and the harness passes. The literal-field change created W7. The `semgrepreport` allowance the first review proposed left W8 open. |
| W2      | work   | **Resolved.** The test-file exclusion is gone, `rulegate_test.go` judges through `ExitError`, and the entry point is green over test files.                                                                                                                                                               |
| W3      | work   | **Resolved.** Two techniques, by a separate agent without sight of the rule, each with what the other could not check, reconciled in the search's favour (T7 led to widening; T6 to a referral). See the note on ordering below.                                                                          |
| W4      | work   | **Resolved.** The cross-function rule is named and referred. The two section 4 bullets are quoted verbatim, and the count, the obstacle and the next step are given.                                                                                                                                      |
| W5      | work   | **Resolved.** Confirmed above: `e182c847c` is red on the rule only.                                                                                                                                                                                                                                       |
| W6      | work   | **Resolved.** The `Doc` names `NonzeroExitError`.                                                                                                                                                                                                                                                         |
| R1      | report | **Resolved.** Every template heading is present and filled.                                                                                                                                                                                                                                               |
| R2      | report | **Resolved in form.** The table goes part by part, every search finding is placed, and the clauses are quoted. I checked each quotation against the spec copy and all are verbatim. The content still has R6 and R8.                                                                                      |
| R3      | report | **Resolved.**                                                                                                                                                                                                                                                                                             |
| R4      | report | **Resolved.** The failed first-pass `qa-changed` run and this revision's entry-point green are both recorded, and this review reproduced the green.                                                                                                                                                       |
| R5      | report | **Resolved** for the forms then known. W8 to W11 are new unlisted forms.                                                                                                                                                                                                                                  |

**Note on ordering (clause 3.1, step 2).** Clause 3.1 asks for the search to be done "before the
[Rule] is run against the codebase". This search was done after the first pass had already run
the rule. The report says so ("It searched after the first pass's rule existed"). The searcher
never saw the rule. Its one lapse, grep lines from fixture files, is disclosed and nothing was
drawn from it. The search found what the rule missed, and the rule was widened. The ordering
cannot be repaired after the fact. I record it here, disclosed, and do not count it as a finding.

## Findings about the work

### W7 (high): false report. The rule fired on two sites with no hazard (clause 3.1 upper bound; clause 3.4)

Two of the four findings at `e182c847c` are D2: `changed/checks.go:676` and `:684`. In both, a
composite literal carries `res.Code` into `checkResult.code`. Neither carries the hazard:

- **`:684`** runs only after `semgrepreport.ExitError` has returned non-nil. The status is
  therefore 2 or more, or -1, and the cause is already in `output` (`exitErr.Error()`). The
  consumer is `session.timed` (`changed/run.go`):

  - `gate && res.code == int(ExitCannotRun)` never applies, because the semgrep check's row
    (`changed/checks.go:70`) has no `gate: true`;
  - `res.code != 0` therefore makes it `failed`.

  No abnormal exit can pass there, and no cause is dropped.

- **`:676`** is the `res.TimedOut` branch. `proc.Result.TimedOut` means "the context's deadline
  passed". The context is the one `timed` passed in, so `timed` returns `timedOut` (or
  `interrupted`) from the context before it reads `res.code` at all.

The independent search had already placed D2 outside the class: "nothing takes it as a pass".
The report overrides that with the wrong statement in R6.

Clause 3.1: "If the [Rule] matches code that does not carry the [Hazard], the [Class] is drawn
too broadly and MUST be narrowed. ... One report on code that does not carry the [Hazard] is
enough; there is no tolerated rate."

The change at those sites (carry 1, not the status) is harmless, but it does not fix a hazard.
Clause 3.4 says "Each fix MUST address the [Hazard] rather than the [Rule]". The tightened
`TestSemgrepFailuresAreFailuresNotPasses` was red before the fix only because it now demands
exactly 1. The fixture `badexit/widened.go` `carried()` keeps the same form as a `want` case.

**Resolve** by one of:

- Narrow the rule to the shape these sites share, with a confirmed clause 3.3 Part B sentence,
  a retained fixture of the excluded shape, and the before-and-after proof clause 3.3 asks for.
  The shape might be a use in a branch where a `semgrepreport` judge has already returned
  non-nil for that status, or a use under `res.TimedOut`.
- Or show a hazard at these sites that this review missed.

Either way, drop the two sites from the count (R7). If the practitioner cannot write a sentence
that keeps every hazardous literal field flagged, the false-positive cost of keeping the width
is a recorded decision, not a silent one.

### W8 (medium): unrecorded form. A local helper inside package `semgrepreport` is silent (clause 3.1; clause 3.3 Part B; section 4)

`handedToJudge` allows an argument to any function of `semgrepreport`. The report dropped the
owner-package exclusion so that `semgrepreport`, where T6 lived, is "judged like any other".
Inside that package, though, every local helper is "a function of `semgrepreport`".

Review probe at `a75bb8999`, in package `semgrepreport`: a JSON-mode run followed by
`if !probePassed(r.Code)`, where `probePassed(code int) bool { return code == 0 }`. This is the
exact local-helper form W1 required to be flagged everywhere else. It was **silent** through the
entry point. The same run with a direct `r.Code != 0` was flagged.

The only Part B sentence written is for `fmt.Errorf`. The `semgrepreport` allowance rests on
its two judges and has no sentence covering its other functions. Any future exported non-judge
function taking an `int` would open the same hole in every package. Section 4: "Where the
[Practitioner] is not confident that code they are about to exclude is free of the [Hazard],
that exclusion is a [Suppression] and belongs to the [Owner]".

The first review's own proposal ("allowing only arguments to `semgrepreport` functions") was too
wide, and this review corrects it.

**Resolve:** allow only `semgrepreport.ExitError` and `NonzeroExitError`, matched by object, and
add a `want` case for a `semgrepreport`-local helper to `testdata/semgrepexit`.

### W9 (low): unrecorded form. A status read through a struct that embeds `proc.Result` is silent (clause 3.1)

`isExitCode` tests `selection.Recv()`, which for a promoted field is the outer struct, not
`proc.Result`. Review probe: `type wrapped struct{ proc.Result; note string }`, then
`w := wrapped{Result: r}` and `if w.Code >= 2`. It was **silent**.

The field read is `proc.Result`'s own `Code`, so neither of the `Doc`'s phrases fits it:

- "Not flagged ... a `Code` field of another type than `proc.Result`" claims there is no hazard;
- "Not caught ... a status read through another type than `proc.Result`" is not what this is.

**Resolve:** judge the field object (`selection.Obj()`, the `Code` field declared in
`qa/internal/proc`) instead of the receiver type, and add a `want` case.

### W10 (low): unrecorded form. Semgrep named by a constant path is silent (clause 3.1)

`runsSemgrepJSON` requires a constant exactly equal to `"semgrep"`. Review probe:
`Argv: []string{"/usr/bin/semgrep", "--json", "."}` with `r.Code >= 2`. It was **silent**.

The scope table's "that runs semgrep" row lists only "a name computed at run time" as missed. A
constant path is not computed at run time. `project_seam_commands` already judges a program "by
its base name".

**Resolve:** match the constant's base name and add a `want` case, or record the form with its
route.

### W11 (low): unrecorded form. An argv held in another package's variable is silent (clause 3.1)

`packageVarValues` reads only the current package's variables. Review probe: package `argvpkg`
holds `var Argv = []string{"semgrep", "--json", "."}`, and another package runs
`proc.Cmd{Argv: argvpkg.Argv}` and judges `r.Code >= 2`. It was **silent**.

The `Doc`'s "Not caught" list names "a run whose argv is built in one function and whose result
is judged in another" and "a program name or flag computed at run time". Neither is this. The
report's reason for leaving the cross-function rule unbuilt is value flow through function
values, which needs SSA. That reason does not reach this case: an object fact on a package-level
variable is the plain `go/analysis` fact mechanism.

**Resolve:** export an object fact for a package-level variable whose initialiser holds the
semgrep and JSON-flag constants, read it in importers, and add a `want` case. Or record the form
under the referred wider rule with a reason that applies to it.

## Findings about the report

### R6 (medium): wrong statement in D2's placement (clause 3.3 Part B; section 7)

The Scope decision row for D2 says:

> `ExitCannotRun` is 2, semgrep's own abnormal status, so semgrep's 2 carried on reads as
> "could not run" in the session's vocabulary.

This is false, because the semgrep check is not a gate (W7). The `:676` code is never read. The
commit message of `a75bb8999` makes the same claim. A commit cannot be corrected, so the report
must say so.

The Fixes entry for `checks.go` ("red before the fix: four cases carried -1 or 2") presents a
tightened assertion as a reproduced hazard.

**Resolve:** restate D2 as the search placed it, outside the class with the search's sentence,
or as narrowed under W7.

### R7 (medium): the count includes two non-instances (clause 3.4)

"Total: 10 instances, 10 fixed, 0 remaining" counts `checks.go:676` and `:684`. On W7 the count
is 8: the first pass's 6, T7 and T6. The revision count under Sweep and count, and the
`checks.go` entry under Fixes, need to follow.

### R8 (low): the Scope decision table omits parts the rule does not check (template, Scope decision)

The table gives "Yes" for "that runs semgrep" and "and judges the run's exit status itself",
with misses only where none exist. W8 to W11 show four more unchecked forms. Each needs a row,
and either its widening and commit or its route. The `Doc`'s and `CLAUDE/GoProjectRules.md`'s
"Not caught" lists follow the same.

## Checked and in order

- **Detector and blocking (clauses 3.2, 3.5):** the detector reads code and is registered in
  `rules.All()`. Its entry-point findings fail go-qa's `analyzers` stage with exit 1. It is on
  the scope table (`rules/scope.go`).
- **Message and documentation (clause 3.6; clauses 8.2 to 8.5):**
  - the message is terse and carries the identifier;
  - the entry point prints `error[project_semgrep_exit_judged]`;
  - the identifier resolves offline through `<driver> help project_semgrep_exit_judged` and the
    `CLAUDE/GoProjectRules.md` section;
  - the docs state what, why and the correct construction (`ExitError`, `NonzeroExitError`,
    and the check's own failure code);
  - the rule is enumerable through `<driver> help` and the catalogue table.
- **Instances fixed (clause 3.4):** T7 (`rulegate_test.go`) and T6 (`selftest.go`) are true
  instances, fixed through the judges. T6's fix has a test that the report says was red first.
  No suppression and no baseline. The first pass's five gate fixes and their fake-semgrep
  behaviour tests stand and pass.
- **Referral (section 4):** the cross-function rule's referral quotes the right bullets and
  gives the count fixed (1), the count remaining (0), what stopped it and what to try next.
  The rule is not weakened by it.
- **D1:** it is placed outside the class because `runCmd` never names semgrep and judges no
  semgrep status. It is filed as issue #713, open: "a leftover process rewrites exit 0 to 1,
  which the semgrep judge reads as findings". That is a separate class with its own record,
  not a hidden instance.
- **Sweep scope:** Go in both modules, test files included. The search's text technique shows
  no semgrep run in bash, Python or workflows.
- **`fmt.Errorf` allowance:** its sentence is written and confirmed against the sites the
  search lists. "No comparison can read the status back" overstates it, since an error's text
  could be compared, but no such use exists and the hazard-bearing claim holds.
- **Original defect (clause 3.4, section 6):** reproducing tests exist per gate. The originating
  `ghscopes` test was red before its fix (report side; the first review accepted it).

## What would resolve it

1. W7: narrow with a sentence, fixture and proof, or show the hazard. Then correct R6 and R7.
2. W8: restrict the allowance to the two judges, with a `semgrepreport`-local helper `want` case.
3. W9 to W11: widen each with a `want` case, or record each with a route in the `Doc`, the
   catalogue and the Scope decision table (R8).
4. Dispatch the review again. W7 to W11 change commits, so the reds and the green need
   reproducing.
