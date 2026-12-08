# Plan 00265: teamchat v2 smoke test register

**Status**: In Progress
**Created**: 2026-11-25
**Owner**: dev
**Priority**: Critical

## Overview

The owner is smoke testing v2 of the agent-team tooling (teamchat, `ccy --teams`, `ccy-teams`,
`ccy-sessions`) and judges that today it is worse than v1. This plan keeps the single running
register of every v2 fault found while it is used for real work, by this seat, its sub-agents, the
other seats of the team and the owner. Every fault is logged the moment it is seen, however small,
and stays open until a fix is proven.

This repository's seat is the primary fixer. Faults are fixed one per unit, each unit in its own
worktree and branch, in parallel. Each unit merges into the integration branch `v2-smoke`. CI runs
on that branch when a batch is ready, and it lands on F44 after one review, as the owner's CI
directive asks.

## Register

[REGISTER.md](REGISTER.md): one entry per fault (R1, R2, ...), with what was seen, where and
when, who hit it, how to reproduce it, its severity, issue, unit and state.

## Goals

- Every v2 fault seen is an entry in the register, with how to reproduce it.
- Every entry is fixed and proven, or explicitly deferred by the owner.
- Nothing v1 did is lost in v2 (no degrade against v1).

## Non-Goals

- New features beyond what makes v2 at least as usable as v1.
- The model-class refusal for coordinator and L2 seats (owner: later, not now).

## Tasks

### Phase 1: the faults that stop real work

Batch 3 (U1, U3, U4, U5, U6, U7, U9, R42, R47, R48) is on F44 at 9d37999ce: live proofs follow
the coordinator's worker restarts.

- [ ] 🔄 **Task 1.1** (U1): R6, R18, #421: a refusal names its cause and the fix; detector first.
  On F44 (9d37999ce); live proof owed.

- [ ] 🔄 **Task 1.2** (U2): R1, R2, R21, #422: every PEER reaches the session or its sender is
  told why; reply works on what history lists. On F44 (c1b20004f, the home pin);
  live proof owed after the re-pin and a worker restart.

- [ ] 🔄 **Task 1.3** (U3): R3, #423: seat choice at launch is at least v1's. Merged into
  `v2-smoke` (d9b11903f); live proof owed.

- [ ] 🔄 **Task 1.4** (U4): R4, #417: a seat's conversation survives joining a team and `/exit`.
  Merged into `v2-smoke` (15fbc90cd, ccy 3.124.45); the chooser's never-used seat goes back to
  U3; next F44 batch with U3, before any worker restart.

- [ ] 🔄 **Task 1.5** (U5): R5, #416: a seat is added in a couple of commands with a derived name.
  First slice merged (751bdeab3): `ccy-teams seats add` on the homeserver's machine; the in-launch
  creation follows U3; other-machine, coordinator requests and named seats wait on the owner (Q6).

- [ ] 🔄 **Task 1.6** (U8): R22, R23, #425: LXC members on another host (Plan 00257 B.4). R23 on
  F44 (5fea8d97f); L2 to L4 on F44 (c1b20004f) with U2; the key is trusted at home (R31),
  so the estate's re-pin (L5) is with the coordinator. Route: other-host only (Q8). See [ROUTE-TO-LIVE.md](ROUTE-TO-LIVE.md).

- [ ] 🔄 **Task 1.7** (U10): R41, R42: a seat is added to a running v2 session as v1 allowed
  (R42 on F44, 9d37999ce; R41 next, on `v2-smoke`)
  (`ccy-teams session add`), and `--to-coordinator` leaves out a team this session coordinates.
  F19: no-degrade.

### Phase 2: threads, procedure and authority

- [ ] 🔄 **Task 2.1** (U6): R10, R12: reply to an edited human message; a worker can verify a
  relayed human answer. Merged (c3c336cd4); live proof owed.
- [ ] 🔄 **Task 2.4** (U9): R34: a human's in-thread answer is delivered with its question.
  Merged (b3044e711); live proof owed.
- [ ] 🔄 **Task 2.3**: R7, R9, R11. R9 decided, no change; R7 is `reply '<id>'`, now named by
  `help thread` and `help reply`; R11's plain replies are never reported "not counted" (batch
  24). Live check owed (R11: two replies to one owner post, then no "not counted" line).
- [ ] 🔄 **Task 2.2**: R8, R17, #420. R8 is built elsewhere: the kit's `teamchat:coordinator`
  skill (R44) with its writing style and thread lifecycle, `close` retitling the first post, and
  Plan 00271's status digests. R17 is built as decided. Live proof owed for both; R8's small
  residue (R44's U5 and U6) is in "Open work, by size".

### Phase 3: what misleads, and comfort

- [ ] 🔄 **Task 3.1** (U7): R14: presence reflects a live link. Merged (b1d62a0e0); live proof
  owed.
- [ ] 🔄 **Task 3.3**: R13, R15, R16. R13 and R16 fixed on v2-smoke; R15 on F44 (batch 9) and
  named by role since Task 4.2. Live checks owed for all three.
- [ ] 🔄 **Task 3.2**: R19 (#424), R20. R19 is built elsewhere: Plan 00267 Task 7.5's human
  settle (3 s, capped at 10 s; `member/engine/coalesce.go`, 8e0e0fea0). #424's longer hold while
  the human types is not built, and first needs a live check of Lightning's typing notices. R20
  (and R35 with it) is built on v2-smoke: a new team's Lightning starts with the spaces rail
  hidden and closing its window keeps it running in the system tray (`[shell] closeToTray=true`,
  the owner's request of 4 Dec). The laptop proves it.

### Phase 4: owner requirements met on the way

- [x] ✅ **Task 4.1**: R78 (the owner's Q18): run.bash refuses a dirty checkout, or one behind or
  ahead of its upstream after a fetch, and `--force` runs anyway. The batch after 24. Built in Go, since
  run.bash may not grow (bash-limits ratchet). Built: `src-go/cmd/checkout-gate` (G1-G15), run
  before every play run.bash runs (a single play, `--changed`, `--rerun`, `--optional-only`, an
  install's main playbook; not the self-update cycle or `--consumer`); decisions in R78. Report:
  [subagent-reports/261126-task-4-1.md](subagent-reports/261126-task-4-1.md).

- [x] ✅ **Task 4.2**: R90 and R89 (the owner, 26 Nov 10:44Z): a human never needs a seat
  number. A standing rule, built in this order:

  1. A detector first (Defence Before Fix): no human-facing text (a message, an error, a
     prompt, a doc, restore output) asks for or shows a seat number as the thing to type.
     Prove it red on today's tree, and sweep.
  2. `ccy --teams <team>`, a bare `ccy --teams`, and `cc` in a checkout pick the seat this
     checkout already holds and resume its recorded conversation. They ask only when there is
     a genuine choice, in words (what each seat is for, when it last ran).
  3. R89's one restore command for every seat on a machine, with a dry run, speaking the same
     way.
  4. Docs and errors rewritten without seat numbers.
     Design: [DESIGN-4.2-no-seat-numbers.md](DESIGN-4.2-no-seat-numbers.md).

  Built: step 1's Go rule `project_seat_number_text` (blocking, red then green) with its Go
  sweep, and step 2 for `ccy --teams <team>` and `cc --teams <team>` at a terminal
  (`seatchoice.Pick`). Step 1's text check, the gate `seat-number-text` (`src-go/qa/seattext`,
  blocking in `qa-changed` and `qa-all`, red at 47 then green), with its sweep of the docs, help
  and launcher messages (step 4's text half); step 2's bare `--teams` taking the one team this
  checkout has seats in. Then plain `cc` joining its seat, the unattended pick, step 3
  (`ccy-sessions restore`'s seat pass and its dry run in words), session names by role, and rows
  naming each seat's role and first prompt. Outside this task: why R89's records were missing,
  asking for a seat's own model in words, and #444 (a host seat's history is not read). Report
  (parts one to four):
  [subagent-reports/261126-task-4-2-build.md](subagent-reports/261126-task-4-2-build.md).

## Open work, by size

From the register triage of 1 Dec
([report](subagent-reports/261201-register-triage.md)). Smallest first; each is one unit unless
it names its owning plan. Detail and the cited code are in each register entry.

**Small (one text or one branch):**

01. R33: `ask-human --skeleton` and its help say the questions room renders markdown. Fixed
    on v2-smoke; live check owed.
02. R88: the reboot countdown prints its "Left out" and "Not shown" blocks once. Fixed on
    v2-smoke; live check owed.
03. R83: the stdin notice speaks to a pipe as a pipe; the ctrl-D advice only to a terminal. Fixed
    on v2-smoke in all three readers; live check owed.
04. R32: `close` takes a silent stdin as no note instead of failing after 60 s. Fixed on
    v2-smoke; live check owed.
05. R28: an edit of an unattached human post is its original, not a second entry. Fixed on
    v2-smoke; live check owed.
06. R14: `unavailable` is a stopped link, not an idle member; `help status` now defines each
    presence, trust and room state. Fixed on v2-smoke; U7's live proof owed.
07. R27: a homeserver refusal the agent's request caused names what to change, not "tell a human".
    Fixed on v2-smoke (400 and 413); live check owed.
08. R24: a ping of a commit just pushed is not refused as a provenance failure. Fixed on
    v2-smoke: the refusal names a push not yet shown; live check owed.
09. R8: R44's U5 (the procedure in `whoami --json`) and U6 (a promotion's notice names the skill).
    U6 fixed on v2-smoke, live check owed; U5 decided not built (no reader; R8).
10. R43: needs the owner (moved below): every fix narrows the merge-commit gate.

**Medium (a detector, a verb or a design read):**

11. R84, R52 (#427): built (`qa-hooks-path` in local `qa-changed` and at session start), swept
    and re-scanned, 1 Dec. Owed: the host run queued with R79, and the owner's call on one
    journal entry and the history the re-scan found (R84).
12. R75: `ccy-teams seats forget` and the own-homeserver rule; the owner's Q17 names the teams.
    `seats forget <team>` built generically on ci/265-medium; the own-homeserver rule (a) and
    which teams to forget (Q17) are open.
13. R90 residue (#444): a host seat's conversation is found. Built on ci/265-medium: a host
    session's end records its seats as cc ones, and `SeatRan` reads them from the host's Claude
    home, and plain `cc --teams` resumes that conversation by itself (`--fresh` for a new one).
    Left: the owner's answer on a never-used host seat (REGISTER #444), and review.
14. R89 residue: why the session records were missing. Investigated: a shutdown that stops the
    container before the pane reads as an ended session (record removed, seats released);
    Task 4.2's restore seat pass already recovers it. The disconnect log now names the status;
    a read of the laptop's log around 26 Nov is owed.
15. R25: a seat on the fallback image says so. Built on v2-smoke (ccy 3.124.255): a team seat's
    diagnostic first prompt tells it to tell its coordinator before taking work; live check owed.
16. R81: a coordinator's room read by time window, paged, with a body-free mode. Built
    (ccy 3.124.454): `history --since/--until`, the `window` record's next page, `--shape`.
    Live check owed.
17. R85, R86: the shutdown warning reaches every live session or names it; a stale record shows
    stopped. Built on v2-smoke: a ccy project whose daemon has no session sidecar is named and
    refused before any signal; a ccy session with no container and no launcher shows as
    stopped. Live checks owed.
18. R26, R53 (#426): go-qa runs on arm64. R94: a history read ends only on a page with no end
    token, never an empty one; rule `project_empty_page_end` and nine readers fixed.
19. R29: each tooling fault filed with its owner.

**Large, or owned by another plan:**

20. R19's typing-aware hold (#424), after a live check that Lightning sends typing notices.
21. R87: an operator signal reaches a host `cc` seat (a teamchat notice or the supervisor path).
    Designed (3 Dec): `notify` writes it where the seat's link watches, and the link delivers it
    as a local entry through the inbox socket, as MEMBERSHIP is. Built on ci/265-medium (ccy
    3.124.512); the host step that proves it is in the register.
22. R91: Plan 00269 (the add half); the v1 carry-over has no owner.
23. R56: Plans 00268 and 00276.
24. R73: Plan 00146. R30, R74: Plan 00270.
25. R93: Plan 00209 n3f-e's three texts telling a promoted coordinator to run
    `teamchat questions` (the notice sentence, the skill step, the ready line). All three fixed
    on v2-smoke; live checks owed.

**Needs the owner:** R38 and R66 (excluding the rule fixtures from `lint_on_edit` narrows a
guard); R79 (the owner's meta-deploy run, which asks for names at the terminal, and the
redaction route); R22 (the estate's re-pin, L5, which the datacentre's key trust decides, R31);
R43 (which back-merge the merge-commit gate stops judging: options in the entry, (b) recommended);
R84 (a 25 Nov journal entry on both lines still holds an owner-pinned name, which the journal
guard keeps an agent from editing; and the history the re-scan found holds more, which only a
force-push removes).

**Live proof owed, no code:** R1-R5, R10-R17, R19-R21, R23, R34, R35, R41, R51, R57, R59-R65,
R68-R72, R76-R78, R80, R82, R92. Most waited on the host deploy, which the laptop ran at F44
2172bc9e0 (3 Dec, its plays passed), and now wait on a seat relaunch on the new image.

## Success Criteria

- [ ] Every register entry is proven fixed or set aside by the owner.
- [x] `v2-smoke` has passed CI and one review, and has landed on F44 (3 Dec, merge 9cc09a111;
  `origin/v2-smoke` is an ancestor of `origin/F44`).

## Delivery & Milestones

- Register opened on branch `v2-smoke`.
