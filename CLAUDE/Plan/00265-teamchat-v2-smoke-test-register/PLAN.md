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
  24). Live check owed.
- [ ] ⬜ **Task 2.2**: R8, R17, #420.

### Phase 3: what misleads, and comfort

- [ ] 🔄 **Task 3.1** (U7): R14: presence reflects a live link. Merged (b1d62a0e0); live proof
  owed.
- [ ] 🔄 **Task 3.3**: R13, R15, R16. R13 and R16 fixed on v2-smoke (live checks owed).
- [ ] ⬜ **Task 3.2**: R19 (#424), R20.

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
     The design goes here before the build; it touches `ccy-teams` and the launch, so it follows
     batch 24. Design: [DESIGN-4.2-no-seat-numbers.md](DESIGN-4.2-no-seat-numbers.md).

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

## Success Criteria

- [ ] Every register entry is proven fixed or deferred by the owner.
- [ ] `v2-smoke` has passed CI and one review, and has landed on F44.

## Delivery & Milestones

- Register opened on branch `v2-smoke`.
