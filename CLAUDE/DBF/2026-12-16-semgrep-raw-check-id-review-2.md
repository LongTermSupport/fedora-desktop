# Second review: semgrep raw check_id (issue #646), final a20a1c424

Reproduction (detached worktree at a20a1c424, since removed):

- Guard green: `go test ./internal/semgrepreport/ -run Dot` passes (TestNoSemgrepRuleIDInTheRepositoryHasADot, TestADottedRuleIDIsFound).
- Guard red: a throwaway `.semgrep/` config with id `has.a.dot` made the guard fail ("Result.Rule would cut these rule ids at their last dot"). Removed afterwards.
- `go test ./rules -run SemgrepCheckID` (in src-go/qa) passes. Red 9519be355 unchanged.
- The qa-changed local results (5f482e72e and e90abddc9 runs) were NOT rerun by me (told not to; go was not run). Unverified by me, but the report states them in a way consistent with the brief: all checks passed except go, whose test stage failed only in qa/cmd/qa-js (four tests needing extensions/node_modules, issues 548 and 135); the 5f482e72e run's walk-open timeout is also disclosed. No overclaim found; the report says "Not green locally on that account alone".

Verdict: conforming, with one residual about history (D).

Findings:

- A resolved: separate independent search file on record, reconciled finding by finding (3.1).
- B resolved: report_test.go:14 miss and the overstated saturation stated in the report and in the findings table.
- C resolved: the reflection/RawMessage/variable-key part recorded as a clause 3.2 gap in GoProjectRules.md and referred to the owner quoting the section 4 bullet; class sentence not narrowed. Scope table states per-part detection.
- D residual, not resolvable without rewriting history: the original fix still shares a4cdb8fa8 with the sweep (3.4 order not shown by commits). Mitigated: the report says so plainly and shows the reproducing test red at a4cdb8fa8^ with its output. Accept as a recorded deviation, or the owner may require a split.
- E resolved: guard test and its own red proof, shown by me.
- F resolved as stated: a whole-run result on the final code commit, with the qa-js gap disclosed honestly.
- G, H, I, J resolved: report_test.go row added, Pending statuses updated, Fixes states what was examined per site, gaps listed.

New findings: none. Minor: the Permanence "every check passed" sentence for a4cdb8fa8 is hedged by the following text; no change needed.
