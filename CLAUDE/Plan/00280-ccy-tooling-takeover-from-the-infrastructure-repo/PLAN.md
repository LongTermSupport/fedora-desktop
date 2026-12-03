# Plan 00280: ccy and teamchat client tooling comes home from the infrastructure repository

**Status**: In Progress (inventory received; the order of moves is proposed, nothing moved yet)
**Created**: 2026-12-02
**Owner**: dev
**Priority**: High

## Overview

The owner, 2 Dec, on a ccy session-token failover timer installed on the dev machines: it is ccy
tooling and belongs in this repository, or in the repositories the Go split creates
([Plan 00270](../00270-go-repo-split/PLAN.md)), not in the estate's infrastructure repository.
They suspect that repository has taken on more that is not its own.

That repository's coordinator agreed and sent an inventory (kept there, in its own plan's
report). It lists, besides the failover tool: the dev machines' ccy session, project-env and
restart plays; token copying to the machines; the seat issuing and placing scripts (each says
its intended home is this repository, issues #415 and #416); the human client (Lightning) install
and trust scripts; and ccy on the CI runners. The estate's own decisions (which sessions, which
tokens, which machines) stay there as inventory; the code that acts on them moves.

The owner, later the same day: the list of misplaced tooling and each item's state are tracked
on the infrastructure repository's side, in one plan there that pushes the tooling here. Its
coordinator re-swept and keeps that hand-off plan: 18 items, each with a state ladder (not
started, ported, deployed and proven, removed there), the failover tool first. Beyond the first
inventory it adds the dev machines' container-keeping pieces, the CI runners' ccy image builds,
and the upgrade and teardown plays that call `ccy-sessions`. This plan is the receiving end: it
ports and installs what that list names, and tells that coordinator each item's commit here so
the item's state moves there.

## Goals

- Each ccy or teamchat client tool runs from this repository's code (or the split
  repositories'), fed by the estate's inventory, and the infrastructure repository keeps only
  what names the estate.
- No gap: each tool is removed there only after ours is deployed and proven on the machines.

## Non-Goals

- The bus guests' server side (homeserver, firewall, accounts): estate infrastructure, stays.
- Estate inventory (session and token declarations, machine lists): stays as input.

## Rules every move keeps

- **New tooling is Go.** The failover tool is about 1800 lines of bash; it is ported to Go
  (with its behaviour suite as the parity oracle), not copied. The same holds for every other
  script over the bash limits.
- **Machine-facing names take `_ccy-`** ([#484](https://github.com/LongTermSupport/fedora-desktop/issues/484)):
  the failover tool arrives as `_ccy-session-token-failover`. A rename on a machine needs the
  old unit stopped, disabled and removed, proved `not-found`; the two cannot run at once (they
  share one lock), so retire-then-install is safe. The `_` name is the installed name only:
  its Go source directory takes a name without `_`, because the Go tool skips `_` directories
  ([Plan 00286](../00286-machine-only-command-prefix/PLAN.md) holds the convention).
- **Nothing install-specific** comes across: the infrastructure repository's estate names stay
  there as inventory passed in.

## Tasks

### Phase 1: the failover tool

- [ ] ⬜ **Task 1.1**: Port the failover tool to a Go command `_ccy-session-token-failover`, its
  behaviour suite carried over as tests (parity first, then the Go rules).
- [ ] ⬜ **Task 1.2**: Install it, its user service and timer from this repository's ccy play,
  taking the session and token declarations as input; retire the old names on the machine.
- [ ] ⬜ **Task 1.3**: The infrastructure repository's sessions task calls the installed copy
  for its usage verdicts (its one hard coupling), then removes its own tool once ours is proven.

### Phase 2: the rest of the inventory

- [ ] ⬜ **Task 2.1**: Agree with the infrastructure repository's coordinator, item by item, what
  moves (sessions/restore client state, token copy, seat issue/place as seat verbs per #415 and
  #416, the Lightning client install, the runners' ccy shim and image tools) and in what order.
- [ ] ⬜ **Task 2.2**: One task per agreed move, each ending on the old copy's removal there.

## Success Criteria

- [ ] The failover timer on the machines is this repository's `_ccy-session-token-failover`,
  and the old one is gone.
- [ ] The infrastructure repository holds no ccy or teamchat client code, only its inventory.

## Delivery & Milestones

- This plan's tracking commit.
