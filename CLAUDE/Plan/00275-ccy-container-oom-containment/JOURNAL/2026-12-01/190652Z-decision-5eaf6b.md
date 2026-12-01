## 19:06 · decision · — — revision after review 1

Revised PLAN.md and DESIGN.md after review 1 (all of B1, B2, S1-S7, N1-N6), and added the
owner's two items: memory use in the status line (D5) and one warning typed into the session
over tmux per rise past 80%, re-armed below 70% (D3). The per-container `memory.high` is gone;
the pressure kill over `agents.slice` is recorded as done by Plan 00274; Q3 became Task 5.3.
The managed-settings memory hook was replaced by the typed warning (one channel; the unverified
`PreToolUse` `additionalContext` is no longer needed). Detail and citations:
subagent-reports/261201-revision-1.md. The README index row could not be updated: plan QA's
row-length check fails on other plans' rows.
