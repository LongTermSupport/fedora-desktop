# Fact check: Plan 00266 PLAN.md, commits 17627abe2 (A.7) and 57171c034 (Phase C move)

## REFUTED / defects (most consequential first)

1. **Task A.7's "option 1, pin" contradicts #445.** `gh issue view 445` (no comments) numbers the
   options: 1 = refuse a host cc launch in a mounted checkout, 2 = pin by hash, 3 = accept. "Pin" is
   option 2. Either the label or the decision is wrong; the plan must say "option 2" or state that the
   owner's 1 Dec decision renumbered them.
2. **The owner's decision of 1 Dec is not recorded anywhere checkable.** #445 has zero comments, and
   the plan folder's JOURNAL/, DESIGN.md, HANDOFF and subagent-reports hold no decision entry. DESIGN.md
   lines 128 and 163 still say "open, the owner's decision: #445". The quoted words "any repo can be run
   from cc or ccy" occur only in PLAN.md. UNVERIFIABLE-HERE; needs a journal entry or an issue comment.
3. **A.7 scope is wider than the issue.** The issue names `.claude/settings.json`, `.mcp.json`,
   `CLAUDE.md` (and its imports). A.7 adds `.claude/settings.local.json` and says "CLAUDE.md files".
   Plausible but not in the issue. Also, "Unconditional, nothing tries to detect a mount" is the
   opposite of the issue's option 1 (detect mount); consistent with pinning only.
4. **The Phase C move broke a sentence and did not keep text verbatim.** PLAN.md Task C.2 now reads
   "agreed 26 Nov with a seat whose / Detail (the record...)". The tail "host's own IaC already starts
   the right containers at boot..." was moved to PHASE-C.md line 87 as an orphan fragment under
   "Task C.2 detail". PHASE-C.md line 3 claims "the text is unchanged", but the sentence is now cut in
   two. Fix: put "seat whose host's own IaC already starts the right containers at boot and after its
   maintenance runs." whole in one place.

## Move check (nothing lost)

- Every one of the 160 removed lines from PLAN.md is present line-for-line in PHASE-C.md or PLAN.md
  (script check; the only problem is item 4's sentence split).
- All task lines and statuses are kept: C.0 [x], C.1 [ ], C.2 [~] (in progress), C.3 [x], C.4 [ ]. The five C.2
  sub-bullets are kept in shortened form with the correct checkbox state (open item for C.3 still [ ]).
  The shortened sub-bullets lose none of the detail, which is in PHASE-C.md.
- Links: `PHASE-C.md#lxc-seat-route-sign-in-and-claude-lookup` matches heading "LXC seat route,
  sign-in and claude lookup"; `PHASE-C.md#task-c2-detail` matches "Task C.2 detail". Both resolve.
  PHASE-A-BUILT.md anchors for `security-review-findings-2-and-12` resolve (heading exists).
- Minor: Task C.0 says "answered above", but the answer now lives in PHASE-C.md.

## New or reworded claims

| #   | Claim                                                                           | Verdict                                       | Evidence                                                                                              |
| --- | ------------------------------------------------------------------------------- | --------------------------------------------- | ----------------------------------------------------------------------------------------------------- |
| 1   | Status: A.1-A.6 and three security reviews' fixes are built                     | VERIFIED (partly)                             | PHASE-A-BUILT.md has sections for findings 2/12/10, review 2, review 3                                |
| 2   | "await review 4"                                                                | UNVERIFIABLE-HERE                             | no review 4 report or mention outside PLAN.md                                                         |
| 3   | A.7 "built on the checkoutpin store and approval screens"                       | VERIFIED                                      | `src-go/internal/checkoutpin/pin.go`, `display.go`, `checkoutfile.go` exist                           |
| 4   | A.7 decided by owner, "option 1, pin"                                           | REFUTED (numbering) / UNVERIFIABLE (decision) | see items 1 and 2                                                                                     |
| 5   | A.7 "Git a person runs in a checkout stays #445's open half"                    | VERIFIED                                      | issue body "Also open, same class"                                                                    |
| 6   | Findings 2 and 12 line, ccy 3.124.129                                           | VERIFIED                                      | PHASE-A-BUILT.md section says ccy 3.124.129; `tmuxccy.commandWord` named there                        |
| 7   | B.4: `transcript.Dir` already finds a cc transcript under `~/.claude/projects/` | VERIFIED                                      | `src-go/internal/transcript/transcript.go:29-42`, case "cc" returns `configHome + "/projects/" + ...` |
| 8   | B.4: seat-record path hardcodes `KindCcy` near lines 411 and 435                | VERIFIED                                      | `src-go/internal/conversation/seatrecord.go:412` and `:436` (also `:557`)                             |
| 9   | B.4: `.claude/ccy/seat-conversations` store                                     | VERIFIED                                      | `seatrecord.go:34`                                                                                    |
| 10  | B.5: rename made by ccy 3.124.55's session-name change                          | VERIFIED (via earlier report)                 | `261201-fact-check-a6-b48.md` cites docs/ccy-changelog.md lines 710-720; not rechecked here           |
| 11  | DESIGN.md "every gitx git" list, filter-only residual                           | not checked in depth                          | outside commits 17627abe2/57171c034                                                                   |

Notes: the supplied diff file also contains DESIGN.md and PHASE-A-BUILT.md hunks that these two commits
do not touch (they came from earlier commits); I checked PLAN.md claims only, plus anchors.
