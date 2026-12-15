## 20:46 · finding · T2.2 — the defence, red then green

The defence (catalogue_test.go) was seen red before the sweep and green after it. The full record is the DBF report in `dbf/`.

- Red at 16bbe7819: all five tests failed. The pass line was missing 28 check IDs, `--help` was missing 8, 11 labels were built by hand, 5 comments counted checks, and 6 failures were named under the wrong check.
- Red at 8873235cf, after widening to the gate's docs: the QA.md row was missing six IDs, and `main.go` and the wrapper named only part of the list.
- Red at 6a2eca4fa, after widening to src-go/CLAUDE.md: its paragraph named three checks and counted "six play-UX rules".
- Green at cb0cdb552: `go test ./ansible/ ./cmd/qa-ansible/` ok, and `./scripts/qa-ansible.bash` over the real tree passed with the 31-check pass line. `qa-changed.bash` was green across two runs: every check passed in one, and the go analyzers passed in the other after a `project_walk_open` finding in the test's own file walk was fixed.
- qa-reviewer finding: the failure count line still used hand-written labels. Its two tests were changed to expect the catalogue IDs and seen red (TestSummaryFailCountsEachList, TestMainReportsEveryCheckInOrder), then the line was built from the rule constants and turned green.
