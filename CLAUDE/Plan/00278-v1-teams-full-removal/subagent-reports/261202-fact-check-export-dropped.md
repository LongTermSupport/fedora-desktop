# Fact check: second v1 history export dropped (Plans 00278 and 00209)

Commit 72abb6465, branch v2-smoke. Scope: claims added or changed by the two PLAN.md diffs.
The 00209 diff also touches BUILT-n3.md, DESIGN-questions-v2.md and DESIGN-v2-A-protocol.md;
those are out of the requested scope and were not checked.

## REFUTED (most consequential first)

**R1. Plan 00209 PLAN.md line 259-260: "the owner dropped the second history export that waited on #299".**
Nothing in the repository ties the export to #299. `00209/TASKS-in-full.md:323-325` says Task 6.5
(removing v1) "needs ... issue #299 (an Element profile left behind by a dropped item) fixed first".
That is a precondition of the removal, not of the export. The old 00278 Task 3.2 only grouped it
as "The owner reads it (with Plan 00178 Task 2.2 and #299)", and the new 00278 text no longer
mentions #299 at all (grep of 00278/PLAN.md and Completed/00178 PLAN.md for 299: no hit).
Change to the plan: say the cancelled Task 6.5 needed #299 fixed first, and the owner dropped the
second export; do not say the export waited on #299.

## Table

| #   | Claim                                                                                                                                          | Verdict           | Evidence                                                                                                                                                                                                                                                        |
| --- | ---------------------------------------------------------------------------------------------------------------------------------------------- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | 00278: Plan 00209 Task 6.5 is "removing v1"                                                                                                    | VERIFIED          | 00209/TASKS-in-full.md:317-319 "## Task 6.5 removing v1, D 7.2 steps 4 to 7"                                                                                                                                                                                    |
| 2   | 00278: Task 6.5 is "cancelled there [00209] in its favour"                                                                                     | VERIFIED          | 00209/PLAN.md:258-261 `[x] ❌ Task 6.5 ... Cancelled here`, links to 00278                                                                                                                                                                                      |
| 3   | 00278: Plan 00178 Task 2.2 is "the owner's read of the first [export]" and is cancelled                                                        | VERIFIED          | Completed/00178-agent-team-history-export/PLAN.md:68-70 (Task 2.2 cancelled); the text of Task 2.2 before cancellation is not in the tree, but 00178 PLAN.md:76 and the old 00278 Task 3.2 ("The owner reads it (with Plan 00178 Task 2.2 ...)") are consistent |
| 4   | 00278: "Plan 00178 moved" so the plan can cite it (path)                                                                                       | VERIFIED          | `ls`: 00178 only under Completed/; no CLAUDE/Plan/00178\*                                                                                                                                                                                                       |
| 5   | 00278: owner, 2 Dec 14:46Z, relayed verbatim by that team's coordinator: "drop it lets just wrap this up - time to move on"                    | UNVERIFIABLE-HERE | Other team's chat. The same quote and "2 Dec" appear in Completed/00178 PLAN.md:68-69 (same author, not independent). The 14:46Z time and the relaying are settled only by that team's questions room                                                           |
| 6   | 00278: owner "asked whether a second v1 history export is needed first"                                                                        | UNVERIFIABLE-HERE | Same source as 5; 00178 PLAN.md:68-69 says "asked whether another export was needed before v1's removal"                                                                                                                                                        |
| 7   | 00278: "there is no second export" / Phase 3 Tasks 3.1, 3.2 cancelled                                                                          | VERIFIED          | 00278/PLAN.md:64-67 mark both `[x] ❌`; consistent with 00178 Task 2.2 cancelled                                                                                                                                                                                |
| 8   | 00278: Plan 00178's tool exists (the first export was made)                                                                                    | VERIFIED          | Completed/00178 PLAN.md:55-67 Tasks 1.4 and 2.1 done (export.bash run, four teams exported and verified)                                                                                                                                                        |
| 9   | 00209 line 258-261: Task 6.5 "Cancelled here: removing v1 is owned end to end by Plan 00278" and link `../00278-v1-teams-full-removal/PLAN.md` | VERIFIED          | Link target exists (`ls` shows 00278-v1-teams-full-removal; PLAN.md read) and 00278 Overview line 22-24 states it owns the removal end to end                                                                                                                   |
| 10  | 00209: link `TASKS-in-full.md#task-65` ("the original task")                                                                                   | VERIFIED          | TASKS-in-full.md:317 `## Task 6.5` gives anchor `task-65`                                                                                                                                                                                                       |
| 11  | 00209: removed text "(D 7.2 steps 4 to 7)" was accurate                                                                                        | VERIFIED          | TASKS-in-full.md:319                                                                                                                                                                                                                                            |
| 12  | 00209: owner quote "2 Dec: drop it lets just wrap this up - time to move on"                                                                   | UNVERIFIABLE-HERE | As claim 5                                                                                                                                                                                                                                                      |
| 13  | 00209: the export "waited on #299"                                                                                                             | REFUTED           | See R1                                                                                                                                                                                                                                                          |

Counts: 13 claims: 8 verified, 1 refuted, 3 unverifiable-here (5, 6, 12), plus claim 3 verified
with a note (pre-cancellation wording of Task 2.2 is not in the tree).

Note: the 00278 header status "In Progress" and the queued-behind-#478 wording are statements of
intention or unchanged text, and were not itemised.
