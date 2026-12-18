# Raw semgrep check_id reads, tree at 9519be355^ (independent search)

Run by a separately dispatched searcher on the pre-fix tree (`9519be355^`), without sight of the
rule or of the practitioner's own search. Reconciled against the rule in the report's Independent
search and Scope decision sections.

Searches: git grep -i -E 'check_id|check-id|checkid|CheckID' over the whole tree (detector dirs and CLAUDE/DBF excluded); git grep semgrep in go/bash/py/yml; then followed each invocation to its report consumer by reading.
Spellings: JSON `check_id`, Go field `CheckID`, param `checkID`, `isCheckID`/`checkIDs` (unrelated: ansible check catalogue, changed gate check names), `check_idle_timeout` (unrelated).
No bash, Python or workflow consumer reads check_id; the only readers are Go.

## Instances (raw read of the field)

1. src-go/qa/changed/checks.go:710 (semgrepFindings). Prints r.CheckID to a person. Invocation :665-666 `--config <abs root>/.semgrep/bash-conventions.yml`, no --no-rewrite-rule-ids, so QUALIFIED (checkout path leaks). IN CLASS, confident.
2. src-go/qa/patterns/semgrep.go:189. finding{rule: r.CheckID}; the rule is printed (report.go:63) and sorted (report.go:59). Invocation :117 `--config ../rules.yml` from the mirror dir, no --no-rewrite-rule-ids. The plan note (subagent-reports/261014-fable-review-qa-patterns.md:51) says this form is bare, so it depends on invocation form. IN CLASS (raw read, shown and compared); the value is currently bare here, but the hazard is latent. Fairly confident.
3. src-go/qa/readywait/scan.go:220. finding{rule: r.CheckID}, printed by String() at :170. Invocation :201-202 uses --no-rewrite-rule-ids, so BARE. IN CLASS (the read is raw, not through an accessor) but not currently hazardous. Unsure whether the rule counts a flag-guarded read.
4. src-go/qa/sttrules/scan.go:89. Same shape; printed at :22 and sorted at :99. Invocation :70-71 --no-rewrite-rule-ids, so BARE. Same status as 3.
5. src-go/qa/internal/semgrepreport/selftest.go:175. reported.add(r.CheckID, line) keys lineSets by rule id and compares with the fixture annotations. Invocation :142-143 has --no-rewrite-rule-ids, so BARE. IN CLASS (keyed and compared), not currently hazardous.

## Out of class or accessor

- src-go/qa/ghscopes/scan.go:236,271-272. ruleOf(r.CheckID) takes the text after the last "." and matches it to the spec's own rule names. This is the one accessor, so OUT. Invocation :168 has an absolute --config, so QUALIFIED, which is why the accessor exists. Note it is a local accessor, not shared. It only works on ids without "." in them.
- src-go/qa/ghscopes/scan.go:150 and src-go/qa/internal/semgrepreport/report.go:28. Field declarations (the decode), not reads.
- src-go/qa/changed/rulegate_test.go:322 invokes with an absolute --config. It reads no check_id in that file.
- Tests that fake check_id: patterns/helpers_test.go:255,299 (fakes it bare), ghscopes helpers_test.go:292 and ownrules_test.go:38 (`tmp.rules.<id>`), changed/checks_test.go:586, testdata/scenarios.json:1211 (`rule.x`), semgrepreport/selftest_test.go:120, selftestfake.go:71, readywait/run_test.go:513,534, sttrules/helpers_test.go:128. These are fixtures, not reads.
- Plan/docs mentions (not code): Plan/00192 SPEC-qa-ready-wait-rules.md:81,145 and SPEC-qa-changed.md:414 (specs of the findings above), qa-changed-golden/capture.py:204 (a fixture), the fable review reports, Plan/00245 journal.
- The cmd/qa-\* gates (arch-pin, argv-leak and so on) have no check_id read of their own. I did not trace which shared package each one uses; the readers above are all that exist in the tree.
- src-go/qa/rules/semgreptest.go imports semgrepreport. It is detector territory and I did not open it.

## Technique attribution

Text search found: all five raw reads, the ruleOf accessor, and the fixtures.
Reading found: the invocation form behind each read (absolute path means qualified, `../rules.yml` means bare per the plan probe, --no-rewrite-rule-ids means bare), and that the findings are printed or sorted (patterns report.go, readywait and sttrules String). The same reading separated the accessor from the raw reads, and showed the `check_idle_timeout`/`isCheckID` hits are unrelated.
Unverified by me: I did not run semgrep, so "bare" and "qualified" come from the code and the plan note.

Count: 5 raw reads in class (1 qualified and hazardous now, 1 invocation-dependent, 3 bare through the flag), plus 1 accessor.
