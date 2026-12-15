# Defence Before Fix report: semgrep's raw check_id read as the rule (issue #646)

## Specification followed

Method specification 1.1.0 (`SPEC.md`), the cached copy the plugin's refresh script listed
(defence-before-fix plugin 0.3.0); the project prompt generated from it. The plugin's `dbf` skill
loaded part-way through the work and its runbook was followed from then on.

## Toolchain

Language: Go (the class can occur only where a program reads semgrep's JSON report; every such
program in this repository is Go under `src-go/qa`, see the search). The project's own rule
host is the first choice of the contract's rule-host order: a `go/analysis` analyzer in
`src-go/qa/rules`, registered in `rules.All()` and run by go-qa-ci's `analyzers` stage of the Go
gate (`scripts/qa-go-qa.bash`), which `qa-changed.bash`, `qa-all.bash` and CI run. Harness:
`analysistest` with a fixture tree (`testdata/semgrepcheckid`). Listing: the catalogue
`CLAUDE/GoProjectRules.md` (table and one section per rule); identifier resolution: the rule's
doc string (`<driver> help project_semgrep_check_id`) and its catalogue section. The project
declares no DBF manifest entry. Calibration assumed where the project records none: none was
needed beyond the project's existing ones (rules judge both modules, test files included unless
a rule says otherwise).

## Defect and class

Originating instance: `src-go/qa/changed/checks.go:710` (`semgrepFindings`) printed
`r.CheckID`; CI run 49514177696 showed
`scripts/test-ccy-token-failover-play.bash:249 home.runner.work.fedora-desktop.fedora-desktop..semgrep.pipe-into-grep-q-under-pipefail <message>`.

Class: a semgrep finding's rule is shown to a person, or compared, keyed or looked up, from
semgrep's raw `check_id` value, read anywhere but one accessor that turns it into the rule's own
`id`.

Hazard: semgrep qualifies `check_id` with the dotted directory of the `--config` path, so the
value depends on where and how semgrep was invoked: the reader cannot see which rule fired,
output and comparisons differ across machines and invocation forms, and the checkout's path
leaks into the output.

Probed with semgrep 1.177.0 (table in the search file): the qualifier is the config's directory
relative to the working directory (`cfg/sub/one.yml` gives `cfg.sub.<id>`), the whole absolute
path when the config is outside it, nothing when the config sits in the working directory or its
parent, and nothing under `--no-rewrite-rule-ids`.

A second defect of the same output, fixed conventionally (it is not of this class): an
extensionless script was named by its mirror copy's name, `.bash` appended.

## Rule

`project_semgrep_check_id` (`src-go/qa/rules/semgrepcheckid.go`), documented in its doc string
and in `CLAUDE/GoProjectRules.md` § project_semgrep_check_id. Message:
`semgrep's raw check_id read outside semgrepreport.Result.Rule (project_semgrep_check_id); call r.Rule(), the rule's own id under every --config form`.

Drawn at the read, not at one spelling: in every package, tests included, a selector of any
struct field encoding/json fills from `check_id` (by tag, tag options allowed, or by a tagless
name that folds onto it), through a pointer or promotion; the declaration of such a field
outside `semgrepreport`; and a read of a string-keyed map at a constant `"check_id"`. Inside
`semgrepreport` only `Result.Rule` may read it. Excluded as carrying no hazard: building a
result (composite literal) and writing the key into a map (both a fake's report, nothing read),
and a field of that name decoding another key.

Next wider rule considered: the same read in a bash, Python or jq consumer of a semgrep report (a
semgrep rule over `.check_id` / `["check_id"]`). Not built: no such consumer exists (every
`scripts/qa-*.bash` naming semgrep runs a Go tool; no workflow, helper or play reads a report),
so it was rejected because no instance exists today, not because the hazard cannot arise there.
Referred to the owner below.

## Proof

Fixture: `go test ./rules/ -run TestSemgrepCheckID` in `src-go/qa`, 10 expected findings
(the shared result printed, through a pointer, a second decoder with a tag option and its read, a
tagless `Check_ID` and its read, a promoted field, a map read by a literal and by a constant, a
read in the owner outside `Result.Rule`) and the clean forms silent; passed first run.

Real tree, red: `go vet -vettool=<driver> -project_semgrep_check_id ./...`: 8 findings in
`src-go/qa`, 0 in `src-go`. Through the entry point: `./scripts/qa-changed.bash` failed only on
the `go` check, its `analyzers` stage listing the same 8 findings; every other check passed. The
red survives as commit `9519be355` on `fix-646-semgrep-rule-id`.

## Independent search

`CLAUDE/DBF/2026-12-15-semgrep-raw-check-id-search.md`, run before the rule was written or run.
It was run by the practitioner itself, not a separate agent: the remediation ran as a sub-agent
and a sub-agent cannot start another (the workspace's hooks refuse it; the first attempt was also
refused by the branch-pool cap). The parent can dispatch a separate searcher to check it.

Technique 1 (text search for every spelling of the field over every tracked file) found the test
fakes and the plan capture script, which no invocation sits beside, and showed that nothing
outside Go spells the field. Technique 2 (every semgrep invocation in any language, followed to
its report's consumer, with a probe of each invocation form) found which reads are bare only by
an invocation detail (`--no-rewrite-rule-ids` in readywait, sttrules and the self-test; the
`../rules.yml` placing in patterns) and that the bash `qa-*` scripts only run Go tools; text
search cannot see an invocation's form. Technique 2 added no site technique 1 lacked: saturated
at 7 sites in 6 packages. The rule caught all 7 and one more (the shared package's own
`report_test.go`), and missed none.

## Scope decision

Class sentence, unchanged: "a semgrep finding's rule is shown to a person, or compared, keyed or
looked up, from semgrep's raw `check_id` value, read anywhere but one accessor that turns it
into the rule's own `id`."

Parts, and whether the rule detects each:

| Part                                                     | Detected | Shown by                                                                                   |
| -------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------ |
| shown to a person (printed, formatted)                   | yes      | fixture `printed`; real `changed/checks.go:710`, `readywait`, `sttrules`, `patterns`       |
| compared, keyed or looked up                             | yes      | fixture `compared`; real `ghscopes/scan.go:236`, `semgrepreport/selftest.go:175` (map key) |
| read through the shared struct                           | yes      | fixtures `printed`, `throughPointer`, `promoted`                                           |
| read through a second decoder (tag, tag options, name)   | yes      | fixtures `ownReport` (declaration and read), `folded` (declaration and read)               |
| read from a decoded map                                  | yes      | fixtures `fromMap`, `fromMapByConstant`                                                    |
| "anywhere but one accessor"                              | yes      | fixture `Result.Describe` in the owner flagged, `Result.Rule` not                          |
| read by reflection, a raw-message walker, a variable key | no       | in-class miss: no detector over one package's types can follow a key held in data          |
| read by a program in another language                    | no       | in-class miss: the next wider rule, referred below                                         |

Search findings:

| Search finding                           | Marked                                                                                                                                                                                                                                                                   |
| ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `changed/checks.go:710`                  | caught by the rule                                                                                                                                                                                                                                                       |
| `ghscopes/scan.go:150` (decoder)         | caught by the rule                                                                                                                                                                                                                                                       |
| `ghscopes/scan.go:236` (`ruleOf`)        | caught by the rule                                                                                                                                                                                                                                                       |
| `patterns/semgrep.go:189`                | caught by the rule                                                                                                                                                                                                                                                       |
| `readywait/scan.go:220`                  | caught by the rule                                                                                                                                                                                                                                                       |
| `sttrules/scan.go:89`                    | caught by the rule                                                                                                                                                                                                                                                       |
| `semgrepreport/selftest.go:175`          | caught by the rule                                                                                                                                                                                                                                                       |
| `semgrepreport/report.go:28` (the field) | outside the class: the decoder itself, the accessor's own field. Sentence: "A declaration in the owning package reads nothing; the only read it serves is the accessor's." Confirmed by the red run: no finding there, and every read of it elsewhere was flagged.       |
| the test fakes and fixtures listed       | outside the class: each builds a report (a composite literal or a map write) and reads nothing. Sentence: "A value written into a fake report is never shown or compared by the code that writes it." Confirmed by reading each listed site: all are literals or writes. |
| the plan capture script (Python)         | outside the class: it writes a fake `check_id` into a stub's report and reads none.                                                                                                                                                                                      |

In-class misses: (1) reflection, a raw-message or generic JSON walker, a key held in a variable:
no instance found; a `go/analysis` rule cannot follow a key through data, so this part is
recorded as a limit in the rule's "Not caught" (clause 3.2's gap applies only where no detector
is practical; here the rule is built as far as the detector reaches). (2) another language's
reader: the next wider rule, referred to the owner.

Clauses relied on, quoted verbatim:

- 3.1: "If an independent search finds nothing the [Rule] did not already have, then one
  [Instance] is a reasonable conclusion rather than an assumption, and the [Rule] is correct as
  written."
- 3.3 Part B: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision
  and is required by clause 3.1's upper bound."
- Section 4: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner]
  to name, where it was rejected because no [Instance] of it exists today rather than because
  the [Hazard] cannot arise there."

## Sweep and count

Scope: first-party Go in both modules (`src-go` and `src-go/qa`), test files included,
`src-go/vendor` and the rule's own fixtures excluded (vendored and fixture code). No other
language reads a semgrep report (search technique 2). Count: 8 instances, all in `src-go/qa`.

## Fixes

All 8 fixed in commit `a4cdb8fa8`, each examined individually:

- `semgrepreport`: `Result.Rule()` added (the last dot-separated part of `check_id`; no rule id
  in any tracked config has a dot); `selftest.go` keys by `r.Rule()`; `report_test.go` asserts
  `r.Rule()` and a new test covers four qualified forms, CI's among them.
- `changed`: `semgrepFindings` prints `r.Rule()`.
- `ghscopes`: its own decoder removed; `semgrepReport.Results` is `[]semgrepreport.Result`, and
  `ruleOf` takes `r.Rule()` (its private last-segment cut removed).
- `patterns`, `readywait`, `sttrules`: `r.Rule()`.

The readers' test fakes now give a config-qualified `check_id`, so each reader's tests fail on
the raw value (seen red before the fix in `patterns`, `readywait` and `sttrules`). No instance
was suppressed and no allowance row was added.

## Decisions referred to the owner

- "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to name,
  where it was rejected because no [Instance] of it exists today rather than because the
  [Hazard] cannot arise there." The wider rule: a semgrep rule (bash, Python) flagging a read of
  `check_id` (jq `.check_id`, `["check_id"]`, `.get("check_id")`) in a non-Go consumer of a
  semgrep report. Count fixed 0, remaining 0 (no instance exists). Building it would take a rule
  file under `.semgrep/` with its fixture and a gate wiring like the other semgrep gates. The Go
  rule is merged at full width; nothing is weakened.

## Permanence

The rule is in `rules.All()` (96 rules, `TestAllIsValid`), scoped generic (`scope.go`, Plan 00270
`rule-scopes.tsv`), and runs in the Go gate's `analyzers` stage, which fails on any finding.
Green through the entry point: `./scripts/qa-changed.bash` on the tree of commit `a4cdb8fa8`: every check passed. The `go` check (go-qa over both modules,
the analyzers stage included) and eight gates passed in one run, which the 25-minute timeout then
stopped; the remaining checks ran with `--except` and passed but for `walk-open` and
`exit-count`, whose semgrep timed out on unchanged Python files under a host load near 20; both
passed with `--only` once the load fell. The
red run through the same entry point listed the rule's findings, so it was loaded. CI
(`.github/workflows/qa.yml`) runs `qa-changed.bash` in diff mode on a `ci/` branch and a
protected branch's push and `qa-all.bash` on the release flow; both run the Go gate. Not changed.

## Toolchain and detector gaps

- go-qa-ci expects one page per analyzer under its docs directory; the project's catalogue
  stands in for them (already recorded in `GoProjectRules.md` § Fit with go-qa-ci).
- The independent searcher and the conformance reviewer could not be separate agents (a
  sub-agent cannot start one); see Independent search and Conformance review.
- The workspace's markdown guard refuses `.dbf/reports/`, so these records are in `CLAUDE/DBF/`.

## The original defect

`qa-changed`'s semgrep check now prints `<repository path>:<line> <rule id> <message>`.
`TestSemgrepMirrorsFilesWithABashExtensionAndReadsItsJSON` (`src-go/qa/changed/checks_test.go`)
gives a finding on the extensionless `tool` (mirrored as `tool.bash`) with `check_id`
`home.runner.work..semgrep.rule-x` and asserts `tool:3 rule-x do not`; the code before the fix
prints `r.Path` and `r.CheckID` verbatim, `tool.bash:3 home.runner.work..semgrep.rule-x do not`
(read from the code; this test was not run against the old code on its own, as the test and the
fix were written in one step). A partial-parse note names the repository
path too, and a finding on a file never handed fails the check. The golden replay's scenario
`run-semgrep-finding` is pinned as deviation B78 (`SPEC-qa-changed.md` § 10); its stub now
reports a recorded finding on the Go's mirror name. Not changed: the list of handed files semgrep
did not scan still names mirror names (it is semgrep's own failure, not a finding), and the order
of a check's detail against its ✗ line (issue #660).

## Conformance review

Pending: a sub-agent cannot start the conformance reviewer. The parent is asked to dispatch it on
`9519be355..a4cdb8fa8` with this report, `SPEC.md`, the search file and the Go toolchain guide,
writing `CLAUDE/DBF/2026-12-15-semgrep-raw-check-id-review.md`.
