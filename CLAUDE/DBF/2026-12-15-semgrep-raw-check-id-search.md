# Independent search: semgrep's raw check_id read as the rule

Issue #646. Written before any detector rule for the class existed; `src-go/qa/rules/` was not
consulted.

**Who searched.** The remediation ran as a sub-agent, and a sub-agent cannot start another (the
workspace's hooks refuse the dispatch; the first attempt was also refused by the branch-pool
cap). The practitioner ran the search itself, with the two techniques below fixed and run before
the rule was written. This is weaker independence than a separate agent would give, and is
recorded as such in the report.

## Class and hazard

**Class:** a semgrep finding's rule is shown to a person, or compared, keyed or looked up, from
semgrep's raw `check_id` value, read anywhere but one accessor that turns it into the rule's own
`id`.

**Hazard:** semgrep qualifies `check_id` with the dotted directory of the `--config` path, so
the value depends on where and how semgrep was invoked: the reader cannot see which rule fired,
output and comparisons differ across machines and invocation forms, and the checkout's path
leaks into the output.

Probe (semgrep 1.177.0, one rule `demo-rule` in `cfg/sub/one.yml`, run on one bash file):

| Invocation                                                  | `check_id`                                |
| ----------------------------------------------------------- | ----------------------------------------- |
| `--config cfg/sub/one.yml` from the parent of `cfg`         | `cfg.sub.demo-rule`                       |
| the same config named absolutely, from the parent of `cfg`  | `cfg.sub.demo-rule`                       |
| `--config ../cfg/sub/one.yml` from a sibling directory      | `cfg.sub.demo-rule`                       |
| `--config one.yml` from its own directory                   | `demo-rule`                               |
| `--config ../one.yml` (config in the parent of the cwd)     | `demo-rule`                               |
| an absolute config outside the cwd                          | `<every directory of the path>.demo-rule` |
| an absolute config outside the cwd, `--no-rewrite-rule-ids` | `demo-rule`                               |

CI run 49514177696 printed
`home.runner.work.fedora-desktop.fedora-desktop..semgrep.pipe-into-grep-q-under-pipefail`: the
last row but one.

## Technique 1: text search for every spelling of the field

`git grep -n -i -E 'check_?id|check-id'` over every tracked file but `src-go/vendor` (which
covers `check_id`, `CheckID`, `checkId`, `check-id`, and a jq `.check_id`), the matches on
`check_idle` (a Python method) and on `isCheckID`/`checkIDs` (qa-changed's and qa-ansible's own
check names, nothing of semgrep's) set aside after reading each.

## Technique 2: every semgrep invocation, followed to its consumer

`git grep -w semgrep` over `.github`, `scripts`, `helpers`, `files`, `playbooks`, `tasks`, every
`*.py` and `*.bash`, and every Go file building an argv with `"semgrep"`; each invocation read
for its `--config` form, its working directory and whether it passes `--no-rewrite-rule-ids`,
then the code reading its report followed to where a result's rule is printed or compared.

Every `scripts/qa-*.bash` that names semgrep is a wrapper that builds and runs a Go tool (the
comments say "semgrep stays the engine"); `.github/workflows/qa.yml` only installs semgrep;
`files/` and the ccy Dockerfiles mention it only in comments. No bash, Python, jq or workflow
step reads a semgrep report. The Go invocations are:

| Invocation                                         | Config, cwd                                 | Flag    | `check_id` it gets                     |
| -------------------------------------------------- | ------------------------------------------- | ------- | -------------------------------------- |
| `src-go/qa/changed/checks.go:664` runSemgrep       | absolute repo path, cwd a temporary mirror  | no      | qualified by the checkout's whole path |
| `src-go/qa/ghscopes/scan.go:168` (12 gates)        | absolute repo path (`g.path`), cwd the root | no      | qualified (`.semgrep.<id>` or longer)  |
| `src-go/qa/patterns/semgrep.go:117`                | `../rules.yml`, cwd the mirror              | no      | bare today, only by the copy's placing |
| `src-go/qa/readywait/scan.go:200`                  | absolute repo path                          | **yes** | bare                                   |
| `src-go/qa/sttrules/scan.go:69`                    | the path given                              | **yes** | bare                                   |
| `src-go/qa/internal/semgrepreport/selftest.go:142` | the path given                              | **yes** | bare                                   |

## Sites

| Site                                                 | What it does with the value                                                               | Hazard | Why                                                                                                 |
| ---------------------------------------------------- | ----------------------------------------------------------------------------------------- | ------ | --------------------------------------------------------------------------------------------------- |
| `src-go/qa/changed/checks.go:710` (semgrepFindings)  | prints `r.CheckID` as the finding's rule                                                  | yes    | the issue #646 instance: a path-qualified id in CI and on every machine                             |
| `src-go/qa/ghscopes/scan.go:150` (own struct)        | declares a second decoder of `check_id`                                                   | yes    | a second reader beside `semgrepreport.Result`, with its own normaliser                              |
| `src-go/qa/ghscopes/scan.go:236` (verdict, `ruleOf`) | compares the last dot segment with the spec's own rules, prints the matched name          | yes    | correct today, but a second normaliser: any reader not using it shows the raw value                 |
| `src-go/qa/patterns/semgrep.go:189` (judge)          | stores `r.CheckID` as the finding's rule, printed and sorted in `report.go`               | yes    | bare only because the config copy sits in the mirror's parent; moving it qualifies every printed id |
| `src-go/qa/readywait/scan.go:220` (scanPython)       | stores `r.CheckID` as the rule, printed `<path>:<line>: <rule>`                           | yes    | bare only by a flag of that one argv; the read itself does not hold it                              |
| `src-go/qa/sttrules/scan.go:89` (scanLanguage)       | the same                                                                                  | yes    | the same                                                                                            |
| `src-go/qa/internal/semgrepreport/selftest.go:175`   | keys the fixture's reported lines by `r.CheckID`, compared with the `ruleid:` annotations | yes    | inside the shared package; bare only by the flag of its own argv                                    |
| `src-go/qa/internal/semgrepreport/report.go:28`      | the shared `Result.CheckID` field                                                         | no     | the decoder itself; the accessor belongs beside it                                                  |

## Test fakes and fixtures (not instances)

These build a report and can hide the hazard, because each fakes `check_id` as semgrep would
give it under one invocation only:

- `src-go/qa/changed/checks_test.go:586` and `src-go/qa/changed/testdata/scenarios.json:1211`
  fake `"rule.x"`, a qualified-looking id printed as is.
- `src-go/qa/patterns/helpers_test.go:299` fakes the bare rule name (an earlier review,
  `CLAUDE/Plan/00192-…/subagent-reports/261014-fable-review-qa-patterns.md`, already traced the
  absolute-path prefix to this gate and moved its config beside the mirror).
- `src-go/qa/ghscopes/helpers_test.go:292` and `ownrules_test.go:38` fake `tmp.rules.<id>`.
- `src-go/qa/readywait/run_test.go:513,534`, `src-go/qa/sttrules/helpers_test.go:128` build the
  result struct with a bare id.
- `src-go/qa/internal/semgrepreport/report_test.go:9`, `selftest_test.go:120` and
  `selftestfake/selftestfake.go:71` (the shared package's own fakes).
- `CLAUDE/Plan/00192-…/qa-changed-golden/capture.py:204`, a plan-folder capture script, not run
  by any gate.

## Rule ids

No rule id in any tracked semgrep config (`.semgrep/*.yml`, 19 files) contains a dot, so the
last dot-separated segment of `check_id` is the rule's own id under every invocation form.

## What each technique found that the other could not

- Technique 1 found the fakes and fixtures above (no invocation sits beside them) and the plan
  capture script, and showed that nothing outside Go spells the field.
- Technique 2 found which reads carry the hazard at run time and which only escape it by an
  invocation detail (the `--no-rewrite-rule-ids` flag, the `../rules.yml` placing), and that
  every bash `qa-*` script naming semgrep runs a Go tool rather than reading a report itself.
  Text search for the field cannot see an invocation's form.

## Saturation

Technique 2 found no reader site that technique 1 had not already listed; the search stopped at
the seven Go sites above (six packages), all in `src-go/qa`.

**Correction, after the conformance review:** it was not saturated. Technique 1 matched
`src-go/qa/internal/semgrepreport/report_test.go`, filed above as a fake for its line 9, but its
line 14 reads `r.CheckID`, an eighth site, which the rule caught and this search did not. The
search under-read test code. The separate independent search
(`2026-12-15-semgrep-raw-check-id-search-independent.md`) is the one clause 3.1 relies on.
