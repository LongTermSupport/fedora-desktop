# Correctness review: owner decisions Q15, Q16, Q12 (origin/F44..0b62533d8)

Read-only review. No repository file other than this report was written.

## Verified

- The answers are quoted verbatim and attached to the right question and option: Q15 to option 1 (approve), Q16 to option 1 (accept, left to review), Q12 to option 1 (ccy-teams writes, the owner approves).
- Code facts match the repository:
  - The five `notOurs` entries are in `src-go/internal/helpcheck/helpcheck_test.go` (lines 44, 46, 49, 54, 62).
  - `project_empty_page_end` is in `src-go/qa/rules/emptypageend.go`.
  - `src-go/internal/teams/declwrite` exists.
  - `teamchat_approve_teams` is in play-teamchat.yml and in v2decl.
  - `term.AsksHelp` stops at `--`, so an operand of `-h` or `--help` needs `--` before it, as the text says.
- The second half of Q15 (the `_ccy` prefix) is recorded as "to be planned, nothing built".
- Q12 is recorded as decided but not built.
- No install-specific names and no gendered pronoun for the owner.
- The GoProjectRules.md table churn is only the table being re-aligned. The F44 table was already out of line: one row is 270 wide against a 217-wide header. No cell content changed.

## Findings

1. nit: `CLAUDE/Plan/00282-v1-agent-bus-removal/PLAN.md:390`. "Skipped, and why: coordinator change (D4, owner)" still gives the owner's decision as the reason. That is stale now that D4 is decided: the real reason is that it is not built yet (Task 2.6).
2. nit: `CLAUDE/Plan/00269-add-a-seat-from-its-own-checkout/JOURNAL/2026-12-03/115610Z-decision-ff802d.md:5`. The "verbatim" quote has `\_ccy`. The owner typed `_ccy`. The backslash is a markdown escape, so the raw text is not byte-for-byte verbatim.
3. nit: `CLAUDE/GoProjectRules.md:2838-2844`. The two side notes (the sandbox-only write check, and `--` before `-h`) sit under the "Accepted limit (owner, 3 Dec)" lead. The question only listed them as side notes, and the owner approved the five exclusions. The wording "Two further limits" keeps them apart, but it could read as if the owner accepted them too.
