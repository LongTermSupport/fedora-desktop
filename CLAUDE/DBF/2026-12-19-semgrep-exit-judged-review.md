# Conformance review: project_semgrep_exit_judged (issue #706)

Reviewer: the Defence Before Fix conformance reviewer, against SPEC.md v1.1.0 sections 3, 4, 7
and 8. Commits: defence `9e62bc1de`, fix `d65e582f9`, final `31d9692f8`, on branch
`fix-706-semgrep-errors`. Merge base with F44 is `d6375067b`. F44 has since moved to
`7f05b57c6`, so a diff against that base also shows unrelated F44 work, reversed. Report
reviewed: `CLAUDE/DBF/2026-12-19-semgrep-exit-judged.md`, as committed in `d65e582f9`. No
independent-search file exists.

## Verdict

**Does not conform, as a remediation or as a defence.** The rule is real, blocking and
documented, and it fired on five real instances before they were fixed. But:

- the rule misses in-class judgements of the exit status in the same function (finding W1);
- one in-class instance remains unfixed, in a test file the rule excludes without a written
  sentence (W2);
- no independent search was done (W3);
- the report is missing most of the template, and nothing is quoted from the specification (R1-R5).

## Reproduction (section 7)

- **Red, defence commit `9e62bc1de`** (detached worktree, removed afterwards). The fixture
  harness `go test ./rules/ -run SemgrepExit` passed, so the fixture fired as expected. The
  project driver built from the rule (`go vet -vettool=<driver> -project_semgrep_exit_judged ./...`) gave 5 findings in module `src-go/qa` (exit 1): `changed/checks.go:679`,
  `ghscopes/scan.go:169`, `patterns/semgrep.go:121`, `readywait/scan.go:208` and
  `sttrules/scan.go:77`. Module `src-go` gave 0. This matches the report. The rule's source
  is byte-identical at `9e62bc1de` and `31d9692f8`.
- **Green, final commit `31d9692f8`.** The fixture harness passed, together with
  `TestAllIsValid` and the scope test, and the rule fired on the fixture in the same run. The
  driver gave 0 findings over both modules.
- **Entry point: not reproduced.** I ran `scripts/qa-go-qa.bash -t analyzers`, the project's
  Go gate restricted to its analyzers stage. It waited on the QA lock behind another agent's
  `qa-changed` run for the whole of this review and never started. Both runs above are
  therefore detector runs, not entry-point runs. Clause 3.5 ("demonstrated through the
  project's own entry point") is **unverified** by this review.
- The report records no entry-point green run either. The practitioner's scratch log of
  `qa-changed` is not tracked, so it is evidence from the report side only. In it, go-qa's
  `analyzers` stage passed, but the go step timed out at 30 minutes and walk-open and
  exit-count could not run: `qa-changed FAILED`, exit 2.
- **The originating symptom** (a transient semgrep exit 2 on the real argv-leak gate) cannot be
  reproduced on demand. The fake-semgrep tests stand in for it, and the report says
  `ghscopes` and `patterns` were seen red before the fix. That is on the report alone.

## Findings about the work

**W1 (high): the rule is narrower than the class, with no route (clause 3.1, section 4).**

The class sentence is "a function that runs semgrep in JSON mode and judges the run's exit
status itself". I ran a probe module through the same driver at the final commit. Only the
control case (`res.Code >= 2`) fired. These forms are silent:

- **Same-function judgements, inside the class as written:**
  - `if helper(res.Code)`, a local helper that does the comparison
  - `!slices.Contains([]int{0, 1}, res.Code)`
  - `!map[int]bool{0: true, 1: true}[res.Code]`
- **Other variants:**
  - a package-level `var f = func() error {...}` holding the run and the comparison, which
    the rule's scan skips because it only reads `FuncDecl`s; not documented
  - an argv held in a package-level variable; documented as "computed program name", although
    the name is a constant here
  - a `proc.Result` returned by one function and judged by its caller; documented

The allowance "Handing the status on as a value (a call's argument ...) is not flagged" excludes
code that does carry the hazard. No clause 3.3 Part B sentence can be written for it, so under
section 4 it is a suppression: "Where the [Practitioner] is not confident that code they are
about to exclude is free of the [Hazard], that exclusion is a [Suppression] and belongs to the
[Owner]". The allowance is also wider than its stated reason, which is
`semgrepreport.ExitError`.

Resolve by:

- allowing only arguments to `semgrepreport` functions and composite-literal fields;
- flagging index expressions;
- inspecting package-level function literals;
- adding the probe forms to `testdata/semgrepexit` as `// want` cases.

The cross-function case is the next wider rule (W4).

**W2 (high): an unfixed in-class instance, hidden by an exclusion with no written sentence
(clauses 3.3 Part B and 3.4, section 4).**

`src-go/qa/changed/rulegate_test.go:322-325` (`semgrepScanned`) runs real semgrep with
`--json`, then does `if err != nil || res.Code >= 2 ... { t.Fatalf("... exit %d\n%s", ..., res.Stderr) }`. That is the issue's exact shape: with `--quiet`, a transient exit 2 fails this
test with a bare status and empty stderr. The rule's "outside test files" exclusion hides it.
Neither the report nor the doc string gives a sentence for why the hazard cannot arise in test
code, and here it does arise. Clause 3.3: "If the excluded code **carries the [Hazard]**, the
exclusion is [Suppression] and is forbidden to the [Practitioner]".

Resolve by:

- fixing `semgrepScanned` to judge through `semgrepreport.ExitError`;
- sweeping the other test files that run real semgrep in JSON mode (the
  `cmd/qa-*` real-semgrep tests, `changed/golden_test.go`);
- either dropping the test-file exclusion or writing and confirming its sentence. Since the
  hazard was shown present, dropping it is the likely outcome.

**W3 (high): no independent search (clause 3.1, clause 3.4 corroboration).**

The report's "Search" is one technique: text searches for the `"semgrep"` constant, `--json`
spellings and semgrep mentions. The practitioner who wrote the rule ran it, not an independent
searcher, and nothing shows it was done before the rule was run. Clause 3.1: "The record MUST
name both techniques, chosen before the [Rule] is run against the codebase, and MUST state what
each found that the other could not have checked". A second technique would have found
W1-style forms and the W2 test instance. One example is reading every consumer of a
`proc.Result` whose argv names semgrep, test files included. The sweep count of 6 is therefore
not corroborated (clause 3.4: "The count MUST be corroborated independently").

Resolve by: a two-technique search by a separate agent without sight of the rule, recorded in a
`-search.md` file and reconciled with the rule.

**W4 (medium): the next wider rule named is not the next one (clause 3.1, lower bound).**

The report rejects "package scope", correctly, because of false positives on git. The rule that
drops this instance's distinguishing detail, though, is the cross-function one: a
`proc.Result` that comes from a semgrep-JSON run (via a returned value or an analysis fact) and
is judged elsewhere. It is buildable with `go/analysis` facts and is not named. Name it, and
either build it or give the reason it was rejected. If the reason is that no instance exists
today, the decision is the owner's under the section 4 bullet "Leaving unbuilt the next wider
[Rule] ...".

**W5 (low): the red commit is red for bookkeeping too.**

At `9e62bc1de`, `TestAllIsValid` (expects 96 rules) and the scope-table test fail, because
the rule was registered in `All()` without its count or scope row. Those rows were added in
the fix commit. The rule's findings are still the red signal, but a red commit should fail
only on the rule. Nothing to change now; note it for next time.

**W6 (low): the doc string's fix text is incomplete (clauses 3.6, 8.4).**

The identifier is in the message and resolves offline through `driver help project_semgrep_exit_judged` (the analyzer's `Doc`) and the `CLAUDE/GoProjectRules.md`
section, which is the project's convention. The `Doc`'s "How to fix" names only `ExitError`.
`NonzeroExitError` (for gates where exit 1 is a failure) appears only in the catalogue. Add it
to `Doc`.

**Checked and in order:**

- The detector reads code (clause 3.2).
- The rule is registered in `rules.All()` and in the go-qa `analyzers` stage, so it blocks
  (clause 3.5, structurally; the entry-point run was not reproduced).
- Five instances were fixed onto one helper, each with a fake-semgrep test whose report holds
  an error the message must name. This pins the reported behaviour (clause 3.1 behaviour
  check, section 6).
- The self-test in the owner package was fixed too.
- No suppression comment and no baseline was used.
- The fix addresses the hazard: the cause is printed, not just the rule turned green.
- The final commit's 20-error cap is tested.
- Python and bash were swept: no semgrep JSON run outside Go. I confirmed that the
  `scripts/qa-*.bash` that name semgrep only run Go tools.

## Findings about the report

**R1 (high): the template is not filled (clause 7; the dbf skill's REPORT-TEMPLATE).**

These headings are missing:

- Independent search, with the searcher's file
- Sweep and count, as its own section with the scope decision recorded
- Fixes: which instances were examined individually and which by pattern
- Decisions referred to the owner: none are stated; W1, W2 and W4 need them or need work
- Permanence: no green run through the entry point is recorded
- Toolchain and detector gaps
- The original defect
- Conformance review: it should say the review is pending

**R2 (high): the Scope decision does not do what clause 3.1 asks.**

It is three sentences:

- It does not take the class sentence part by part and say whether the rule detects each part.
  W1 shows "judges" is only partly detected.
- It places no search findings, because there is no search file.
- It quotes no clause text.

Nothing in the report is quoted from the specification, so there is no evidence the
specification was read. The report says the dbf skill was not loaded. That is a finding
against clause 3.1.

**R3 (medium): the specification version is not stated.**

"Specification followed" names CLAUDE.md and an earlier report instead of SPEC.md v1.1.0.

**R4 (medium): the proof records detector runs only.**

The red and green runs are given as `go vet -vettool=<driver>` runs. Clause 3.5 requires the
green run through the entry point. The report also does not mention that the practitioner's
`qa-changed` run did not pass (go timed out, two semgrep gates could not run).

**R5 (low): the "Not caught" list is incomplete.**

It omits the call-argument judgements, the index expression and package-level function
literals (W1), and the test-file exclusion's reason (W2).

## What would resolve it

1. Widen the rule (W1), with `// want` fixtures for each form.
2. Fix `rulegate_test.go`, and any other test-file instance a sweep finds; drop or justify the
   test-file exclusion (W2).
3. Run an independent two-technique search and reconcile it with the rule (W3).
4. Name the cross-function rule and decide or refer it (W4).
5. Rewrite the report to the full template with verbatim clause quotes, including a green run
   through `scripts/qa-go-qa.bash` (or `qa-changed.bash`) in which `analyzers` passes with the
   rule loaded (R1-R5).
6. Dispatch the review again: W1-W3 change commits, so they need reproduction.
