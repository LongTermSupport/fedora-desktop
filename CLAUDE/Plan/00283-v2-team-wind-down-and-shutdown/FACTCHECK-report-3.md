# Fact check 3: Plan 00283 (Related plans section, D1-D3, other diff changes)

Checked against the worktree /workspace/untracked/wt-winddown-plan (merged with origin/F44).

## REFUTED / PARTLY WRONG

1. **Plan 00135 (In Progress): "the pre-reboot compact of every session of one machine (#290's
   machine-local half, built as `ccy-sessions wind-down`)"**. REFUTED as a description of 00135.
   Status is correct (In Progress). But 00135's PLAN.md never mentions `wind-down`, #290 or a
   pre-reboot compact: it is the warn-before-reboot plus restore plan; its compact is the
   restore-time `set-going` (Tasks 8.1/8.2). `grep -n -i wind 00135-*/PLAN.md` finds nothing.
   The wind-down is #290's work, built in `src-go/internal/sessions/winddown.go`, which no plan
   file in the tree claims. Change: say 00135 is the reboot warning and restore plan whose restore
   step used to compact (`set-going` no longer does), and that `ccy-sessions wind-down` came from
   #290 with no owning plan.
2. **"none reaches a seat on another machine" (Related plans intro)**: partly doubtful for Plan
   00257 (cross-host LXC team members: an LXC on any host joins a v2 team). It does not wind
   seats down across machines (Task B.13 is the local close), so the claim holds for wind-down,
   but the sentence should say "none winds down a seat on another machine".

## Table

| #   | Claim                                                                                                        | Verdict                          | Evidence                                                                                                                               |
| --- | ------------------------------------------------------------------------------------------------------------ | -------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Plan 00203 is In Progress                                                                                    | VERIFIED                         | 00203 PLAN.md `**Status**: In Progress (Decisions 5-24 ...`                                                                            |
| 2   | 00203: host-local team wind-down, shut-down, compact, resume of `ccy-teams`                                  | VERIFIED                         | 00203 PLAN.md:261 `ccy-teams wind-down`, :283 shutdown, :291-303 `--then-shutdown`, `resume` (Tasks 3.14-3.17), SPEC-team-wind-down.md |
| 3   | Plan 00257 is In Progress                                                                                    | VERIFIED                         | 00257 PLAN.md line 3                                                                                                                   |
| 4   | 00257 Task B.13 closes every seat of a team with `/compact` then `/exit` on the local host                   | VERIFIED                         | 00257 PLAN.md:157-160 ("`/compact` then `/exit`, never killed"); local-ness inferred from ccy-teams (no cross-machine reach stated)    |
| 5   | Plan 00135 is In Progress                                                                                    | VERIFIED                         | 00135 PLAN.md `**Status**: In Progress`                                                                                                |
| 6   | 00135 is the pre-reboot compact of one machine's sessions (#290's machine-local half)                        | REFUTED                          | See item 1                                                                                                                             |
| 7   | `ccy-sessions wind-down` is built (#290 machine-local half)                                                  | VERIFIED                         | Report 1 claims 1, 10; README.md:37 "the machine-local half is built"                                                                  |
| 8   | Plan 00256 is Dormant; its end state is inside shut-down; names #290 and #291 wind-down as its trigger       | VERIFIED                         | 00256 PLAN.md `**Status**: Dormant`; lines 13-17 and 180 "Relates to issues #290 and #291 ..., which would trigger it"                 |
| 9   | Plan 00266 is In Progress; restores LXC seats after a reboot                                                 | VERIFIED                         | 00266 PLAN.md lines 3, 10-13, 33                                                                                                       |
| 10  | D5's restore relies on 00266                                                                                 | VERIFIED (plan text)             | D5 (PLAN.md:144) concerns the restore record; 00266 owns restore of LXC seats and host seats after reboot                              |
| 11  | Plan 00282 is "v1 removal", ports 1 and 2 are wind-down and restart on v2                                    | VERIFIED                         | 00282 PLAN.md Task 2.1 `[Port 1]` (line 137), Task 2.3 `[Port 2]` (line 145); status Not Started                                       |
| 12  | 00282 ports "point here for design"                                                                          | UNVERIFIABLE-HERE                | 00282's own wording not checked beyond the port tasks; DESIGN.md section 1 says 00282 lists them                                       |
| 13  | D1 to D3 are decided by the coordinator, D4 to D7 open (PLAN.md status, DESIGN.md section 7, Open decisions) | VERIFIED (internally consistent) | PLAN.md, DESIGN.md and README.md:37 all say the same; this is a ruling, not a repo fact                                                |
| 14  | D1 owner quote "maybe as separate verb"                                                                      | UNVERIFIABLE-HERE                | Owner statement, no repo file                                                                                                          |
| 15  | D2 `ccy-sessions wind-down --team <team>` exists today                                                       | N/A                              | Plan states it as new (DESIGN.md section 5: "is new in one respect only"); `--team` is a plan item. Flag parser not checked            |
| 16  | DESIGN.md: `CLAUDE/core/SessionModes.core.md` holds the modes                                                | VERIFIED                         | Report 2 item 4                                                                                                                        |
| 17  | lts-agentic-ccy#65 wording change                                                                            | VERIFIED                         | Report 2 item 1 (issue is about a seats-only machine not seeing the team)                                                              |
| 18  | Research R7 "(row NOT BUILT) and its port row"                                                               | VERIFIED                         | Report 2 item 13                                                                                                                       |
| 19  | 00282 Task 2.1 and 00283 Task 3.3 overlap; v1 mirror tables deleted by 00282                                 | VERIFIED                         | Report 2 items 9-11                                                                                                                    |

## Summary line

19 rows: 14 verified, 1 refuted (00135 role), 1 partly doubtful (wording "none reaches a seat on another machine"), 2 unverifiable-here, 1 n/a.
