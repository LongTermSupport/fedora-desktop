# Fact check: Plan 00235 trim (commit c1b6b1517, with 119176f20)

## Part 1: nothing lost or changed in the move

| Moved block                                                                   | Destination               | Result                                                                             |
| ----------------------------------------------------------------------------- | ------------------------- | ---------------------------------------------------------------------------------- |
| Context & Background (Facts F1-F10, H1-H2, unverified premises x8, precedent) | RESEARCH.md (62 lines)    | Text identical to the removed block. Nothing lost.                                 |
| Questions Q1-Q7 full text                                                     | DECISIONS.md lines 5-41   | Identical (109 lines, as in the diff). PLAN.md keeps a one-line summary of each.   |
| Decisions 1-5 full text                                                       | DECISIONS.md from line 43 | Identical. PLAN.md keeps a numbered list.                                          |
| Phase 3 task text (3.1-3.4)                                                   | PHASE-3.md (34 lines)     | Identical except Task 3.3, which gains the VOID note (see Part 2).                 |
| Phase 4 task text (4.1-4.16, 4.7a-f, 4.8a, 4.10)                              | PHASE-4.md (189 lines)    | Identical, including the odd order (4.11 before 4.9). Every task's detail is kept. |

Task lines and statuses in PLAN.md:

- Every task id present before is present after: 3.1-3.4, 4.1-4.16, 4.7a-f, 4.8a, 4.10 and 4.11.
- Statuses are unchanged except Task 3.3, which went from `[ ] ⬜` to `[x] 🚫` (intended, Part 2).
- 4.4 stays ⬜ and 4.11 stays ⬜. 4.7 stays 🔄 and its sub-tasks stay ✅.
- Phase 1, 2, 5-8 are untouched, apart from the "(in RESEARCH.md)" pointer on 2.1.

Links:

- All resolve: RESEARCH.md, DECISIONS.md, PHASE-3.md, PHASE-4.md.
- The DECISIONS.md anchors `#questions-for-the-owner` and `#technical-decisions` match headings at DECISIONS.md lines 5 and 43.
- All seven `subagent-reports/*.md` targets exist.
- `../../QA.md#find-race-negated-stat-test` and `#regex-class-escape` resolve to CLAUDE/QA.md lines 1192 and 2236.

## Part 2: new or reworded claims

| #   | Claim                                                              | Verdict  | Evidence                                                                                                                                 |
| --- | ------------------------------------------------------------------ | -------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Commit 119176f20 exists and removed ccdt                           | VERIFIED | `git show 119176f20`: the ccdt script and its bashrc include are deleted, feature docs are removed.                                      |
| 2   | "the play now only removes the old install"                        | VERIFIED | `playbooks/imports/optional/common/play-claude-devtools.yml` at that commit contains only absent-state tasks and an image rmi. No build. |
| 3   | "the owner decided on 1 Dec"                                       | VERIFIED | The commit date is 2026-12-01. The commit body says "the owner ... chose removal".                                                       |
| 4   | "B7 no longer exists"                                              | VERIFIED | The play has no build or commit step, and the tracked tree has no ccdt script.                                                           |
| 5   | Task 7.1 no longer lists play-claude-devtools.yml                  | VERIFIED | Consistent with claim 2. deploy.bash and acceptance.bash name no devtools play.                                                          |
| 6   | Task 6.1 and the success criterion: red on B8 only                 | VERIFIED | Follows from claims 2 and 4.                                                                                                             |
| 7   | Status line: "3.3 void (ccdt removed)", "done on the host" for 4.7 | VERIFIED | Matches the 4.7d text, which records the 2026-10-30 host run.                                                                            |

## REFUTED

None.

## Observations (not refutations)

- RESEARCH.md F5 still says "Eight image-making paths (B1-B8) ... B7 (devtools build) ... do not" run inside the lock. It is a historical fact that is now stale, and nothing marks it superseded. A short note "(B7 gone, Task 3.3)" would stop drift.
- Void tasks are marked `[x] 🚫`, while the other superseded task (4.4) stays `[ ] ⬜` with "NOT BUILT, superseded". The two conventions differ, so the plan has an unchecked item that will never be done.
- PHASE-3.md Task 3.1 keeps the original "Decision / 1." line break, which renders as a nested list. It was moved verbatim, so this is not a regression.

Tally: 7 claims, 7 verified, 0 refuted, 0 unverifiable.
