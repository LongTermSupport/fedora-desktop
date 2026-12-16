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

Two searches, both on the record.

**The practitioner's own search**, `CLAUDE/DBF/2026-12-15-semgrep-raw-check-id-search.md`. The
practitioner ran it itself, not a separate agent: the remediation ran as a sub-agent and a
sub-agent cannot start another (the workspace's hooks refuse it; the first attempt was also
refused by the branch-pool cap). It was written before the rule, but it was first committed in
the red commit that also adds the rule, so history cannot show that order; it is not the
independent search clause 3.1 asks for.

Technique 1 (text search for every spelling of the field over every tracked file) found the test
fakes and the plan capture script, which no invocation sits beside, and showed that nothing
outside Go spells the field. Technique 2 (every semgrep invocation in any language, followed to
its report's consumer, with a probe of each invocation form) found which reads are bare only by
an invocation detail (`--no-rewrite-rule-ids` in readywait, sttrules and the self-test; the
`../rules.yml` placing in patterns) and that the bash `qa-*` scripts only run Go tools; text
search cannot see an invocation's form. It listed 7 sites in 6 packages. It is not saturated as
it claimed: technique 1 matched `semgrepreport/report_test.go` and the search filed it as a fake
(line 9 builds the document) without reading on to line 14, which reads `r.CheckID`; the rule
flagged that line. The search under-read test code; the rule is wider than it, not narrower.

**The independent search**,
`CLAUDE/DBF/2026-12-15-semgrep-raw-check-id-search-independent.md`: a separately dispatched
searcher on the pre-fix tree (`9519be355^`), without sight of the rule or of the search above,
by text search and by reading each invocation to its consumer. It found 5 raw reads and
`ghscopes`' own accessor (`ruleOf`), and no reader outside Go. Reconciled in the Scope decision
below: every one of its findings is caught by the rule, and the rule found three more sites
(`ghscopes`' second decoder, `ghscopes`' accessor counted as a read, and `report_test.go`). By
clause 3.1 the rule is correct as written for what both searches found.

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
| read by reflection, a raw-message walker, a variable key | no       | toolchain gap (clause 3.2), recorded and referred below; no instance exists today          |
| read by a program in another language                    | no       | in-class miss: the next wider rule, referred below                                         |

Independent search findings (`-search-independent.md`, tree `9519be355^`):

| Independent finding                                         | Marked                                                                                                                    |
| ----------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| 1. `changed/checks.go:710`                                  | caught by the rule                                                                                                        |
| 2. `patterns/semgrep.go:189`                                | caught by the rule                                                                                                        |
| 3. `readywait/scan.go:220` (bare by the flag)               | caught by the rule: the read is raw whatever the argv; the flag is a fact of one invocation, not of the read              |
| 4. `sttrules/scan.go:89` (bare by the flag)                 | caught by the rule, as 3                                                                                                  |
| 5. `semgrepreport/selftest.go:175`                          | caught by the rule                                                                                                        |
| `ghscopes/scan.go:236` `ruleOf` (filed by it as accessor)   | caught by the rule: in class, as a second normaliser outside the one accessor; it now takes `r.Rule()`                    |
| `ghscopes/scan.go:150`, `semgrepreport/report.go:28` (decl) | `ghscopes`' decoder caught (a second decoder of the key outside the owner); the owner's field outside the class, as below |
| the test fakes it listed                                    | outside the class, as below (each writes a fake report)                                                                   |
| missed by it, caught by the rule                            | `semgrepreport/report_test.go:14` (a test read of `r.CheckID`)                                                            |
| missed by the rule                                          | none                                                                                                                      |

Practitioner's search findings:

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
| `semgrepreport/report_test.go`           | filed by this search as a fake (line 9); line 14 reads `r.CheckID`, in class, caught by the rule. The search missed it.                                                                                                                                                  |

In-class parts the rule does not reach: (1) reflection, a raw-message or generic JSON walker, a
key held in a variable. The class sentence stays as drawn ("read anywhere"); it is not narrowed
on the practitioner's authority. This part is recorded as a toolchain gap under clause 3.2 where
the project keeps its rule gaps, the rule's section of `CLAUDE/GoProjectRules.md` (§
project_semgrep_check_id, "Toolchain gap"): a `go/analysis` rule cannot follow a key held in
data without flagging every generic JSON walk, and no bespoke detector is practical. No such read
exists today: a search of the fixed tree for reflection, `json.RawMessage`, `map[string]any` and
the key in every spelling, read at each hit, found only writes of fake reports and semgrep's
error types, none reaching `check_id`. Leaving the part undefended is referred to the owner
below. (2) another language's reader: the next wider rule, referred to the owner.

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

All 8 fixed in commit `a4cdb8fa8`. At each site what was examined: what the value is used for
(printed, sorted, keyed or compared), which `--config` form the site's invocation uses, and
whether the rule's own id is the right value there under every form; at every site it is, given
`Rule()`'s one assumption that no rule id has a dot, which `TestNoSemgrepRuleIDInTheRepositoryHasADot`
now holds (commit `9e09f21c8`):

- `semgrepreport`: `Result.Rule()` added (the last dot-separated part of `check_id`; no rule id
  in any tracked config has a dot, held by the test above); `selftest.go` keys by `r.Rule()`,
  compared with the bare ids of the `ruleid:` annotations; `report_test.go` asserts `r.Rule()`
  and a new test covers four qualified forms, CI's among them.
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
- "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be,
  where the reason is that the wider check is harder to build without [False positives] rather
  than that the [Hazard] is absent from what it would add. The [Instances] the search found are
  fixed regardless; what stays with the [Owner] is the [Class] left partly undefended." The part
  left: a Go read of `check_id` through reflection, a `json.RawMessage` or generic JSON walker,
  or a key held in a variable. The hazard is not absent there; a check over those forms would
  flag every generic JSON walk, and a `go/analysis` rule cannot follow the key through data
  (recorded as a toolchain gap, `CLAUDE/GoProjectRules.md` § project_semgrep_check_id). Count
  fixed 0, remaining 0 (no such read exists; neither search found one). The owner decides
  whether the class stays partly undefended or the class sentence is redrawn to the rule's
  reach.

### Rulings

The team's coordinator settled all three referrals as engineering calls, in its message of
2026-12-16T00:53:08Z to the remediating seat:

1. **The next wider rule for non-Go readers.** Ruling: "if any non-Go code reads a semgrep
   check_id today, file one issue for the wider rule; if none does, record "none found" in the
   report and stop." None found. On F44 at `1a0565bbe`, `git grep -i 'check_id\|checkid'` outside
   Go, these records and the rule catalogue finds only documentation, test data, a plan capture
   script that writes a fake report and reads none, and an unrelated name
   (`check_idle_timeout`). No issue is filed.
2. **Reads by reflection, a generic JSON walker, or a key held in a variable.** Ruling: "accept
   them as a stated gap in the report, with no rule." Accepted. The gap stands as recorded above
   and in `CLAUDE/GoProjectRules.md` § project_semgrep_check_id. The class sentence is unchanged.
3. **The original fix shares `a4cdb8fa8` with the sweep** (second review, residual D). Ruling:
   "The shared commit stays as it is. History is never rewritten for tidiness." It stays, with the
   reproducing test shown red at `a4cdb8fa8^` (The original defect).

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

After the conformance review, `./scripts/qa-changed.bash --base 3bcd2b5af` (the branch's merge
base with F44; without `--base` a clean tree checks nothing and says so):

- On `5f482e72e`: the `go` check's analyzers stage failed on the new dotted-id test itself
  (`project_walk_open`: a globbed config read without a regular-file check;
  `gqaci_map_range_order`: the dotted list built from a map range, unsorted), fixed in
  `e90abddc9`; `walk-open` could not run, its semgrep timing out on three unchanged Python files
  under load. Every other check passed.
- On `e90abddc9`, one whole run: every check passed but `go`, whose fmt, golangci, analyzers
  (the rule included), deadcode, vuln, mod and build stages passed and whose test stage failed
  only in `qa/cmd/qa-js`: its four real-tool tests need `extensions/node_modules`, which no
  playbook installs and this checkout lacks (already logged, issues #548 and #135). `walk-open`
  passed in this run. Not green locally on that account alone; CI installs the ESLint tooling.

## Toolchain and detector gaps

- go-qa-ci expects one page per analyzer under its docs directory; the project's catalogue
  stands in for them (already recorded in `GoProjectRules.md` § Fit with go-qa-ci).
- The practitioner, a sub-agent, could not start the independent searcher or the conformance
  reviewer; the parent dispatched both afterwards (see Independent search and Conformance
  review).
- The workspace's markdown guard refuses `.dbf/reports/`, so these records are in `CLAUDE/DBF/`.
- The class's reads through reflection, a raw-message walker or a variable key: a toolchain gap
  under clause 3.2, recorded in `CLAUDE/GoProjectRules.md` § project_semgrep_check_id and
  referred to the owner.

## The original defect

`qa-changed`'s semgrep check now prints `<repository path>:<line> <rule id> <message>`.
`TestSemgrepMirrorsFilesWithABashExtensionAndReadsItsJSON` (`src-go/qa/changed/checks_test.go`)
gives a finding on the extensionless `tool` (mirrored as `tool.bash`) with `check_id`
`home.runner.work..semgrep.rule-x` and asserts `tool:3 rule-x do not`; the code before the fix
prints `r.Path` and `r.CheckID` verbatim, `tool.bash:3 home.runner.work..semgrep.rule-x do not`.

The original fix shares commit `a4cdb8fa8` with the sweep (the 8 fixes, the second defect and
the pinned deviation), so history does not show it fixed last, and the test and the fix were
written in one step. History is not rewritten. The test was proven red afterwards instead: in a
detached worktree at `a4cdb8fa8^` (`9519be355`, the sweep not applied) with only `checks_test.go`
taken from `a4cdb8fa8`, `go test ./changed/ -run 'TestSemgrepMirrorsFilesWithABashExtensionAndReadsItsJSON$' -count=1`
in `src-go/qa` failed:

```
--- FAIL: TestSemgrepMirrorsFilesWithABashExtensionAndReadsItsJSON (0.00s)
    checks_test.go:596: a finding must fail the check: {output:tool.bash:3 home.runner.work..semgrep.rule-x do not
         code:1}
FAIL
FAIL	github.com/LongTermSupport/fedora-desktop/src-go/qa/changed	0.015s
```

The same test passes at `a4cdb8fa8`. A partial-parse note names the repository
path too, and a finding on a file never handed fails the check. The golden replay's scenario
`run-semgrep-finding` is pinned as deviation B78 (`SPEC-qa-changed.md` § 10); its stub now
reports a recorded finding on the Go's mirror name. Not changed: the list of handed files semgrep
did not scan still names mirror names (it is semgrep's own failure, not a finding), and the order
of a check's detail against its ✗ line (issue #660).

## Conformance review

`CLAUDE/DBF/2026-12-15-semgrep-raw-check-id-review.md`, a separately dispatched reviewer on
`9519be355..a4cdb8fa8`. It reproduced the red (8 findings in `src-go/qa`, 0 in `src-go`) and the
green (0 in both) with the driver, not through `qa-changed.bash`.

Verdict: "The rule and its proof are sound and the sweep is complete. Not yet conforming as
reported." Each finding, and what resolved it:

| Finding                                                       | Resolved by                                                                                                                                                  |
| ------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| A. independent search not independent                         | the separate search (`-search-independent.md`) on the record and reconciled, finding by finding: this revision, Independent search and Scope decision        |
| B. the search missed `report_test.go:14`                      | this revision: the miss and the overstated saturation said in Independent search and the search findings table; `GoProjectRules.md`                          |
| C. rule narrower than "read anywhere"                         | toolchain gap recorded in `GoProjectRules.md` § project_semgrep_check_id; owner referral quoting section 4; no such read exists (searched)                   |
| D. original fix not last, its test not shown red              | history not rewritten; the test proven red at `a4cdb8fa8^` (The original defect); the shared commit stated plainly                                           |
| E. `Rule()` assumes no dotted rule id                         | commits `9e09f21c8` and `e90abddc9`: `TestNoSemgrepRuleIDInTheRepositoryHasADot` over `.semgrep/*.yml`, with `TestADottedRuleIDIsFound` proving it finds one |
| F. entry-point evidence not one run                           | `qa-changed.bash` rerun as one whole run on the final code commit `e90abddc9`, result in Permanence (red only on the known qa-js tooling gap)                |
| G. 8th instance missing from the search findings table        | this revision: `report_test.go` row added                                                                                                                    |
| H. next wider rule referral                                   | no change needed                                                                                                                                             |
| I. "Pending" statuses, self-run note, "examined individually" | this revision: Independent search, this section, and Fixes (what was examined at each site)                                                                  |
| J. toolchain gaps recorded                                    | no change needed; the C gap added to the list                                                                                                                |

Second review: `CLAUDE/DBF/2026-12-16-semgrep-raw-check-id-review-2.md`, the same reviewer on the
final commit `a20a1c424`. It reproduced the guard test green, and red on a throwaway dotted rule
id, and the rule's analysistest green. Verdict: "conforming, with one residual about history
(D)". A, B, C and E to J resolved; no new finding. D stays with the owner: the original fix shares
`a4cdb8fa8` with the sweep, which only a history rewrite could split, and this project forbids
one. The owner accepts this as a recorded deviation or requires a split.
