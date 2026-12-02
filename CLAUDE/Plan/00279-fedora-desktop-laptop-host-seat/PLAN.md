# Plan 00279: the fedora-desktop team's host seat on the owner's laptop

**Status**: In Progress (issued; the place entry is queued in meta-deploy; the owner's run and start are next)
**Created**: 2026-12-02
**Owner**: dev
**Priority**: High

## Overview

The `fedora-desktop` team has a coordinator in a container and the owner, but no seat on the
owner's laptop. Work that needs that machine (Plan 00268's evidence, the deploy proofs of Plans
00267, 00271, 00276 and 00277, `meta-deploy.bash` runs) has to go through another team's laptop
seat or the owner. This plan gives the team its own host seat there: a `cc --teams` session in
the laptop's checkout of this repository, as [agent-bus.md](../../../docs/agent-bus.md#a-cc-session)
describes ("On a teamchat (v2) team").

It is ordered after Plan 00277 (the owner's Lightning account) and before Plan 00278 (v1
removal).

## Goals

- A host seat of `fedora-desktop` on the laptop, live as the coordinator procedure's section 10
  defines it: in `teamchat status --team fedora-desktop`, answering a fetch with a done reply,
  and reporting its own delivery working.

## Non-Goals

- Changing how seats are issued or placed: that is Plan 00269.
- Running heavy QA from the seat: a host seat cannot (see [QA.md](../../QA.md)).

## How the seat is made

The seat is a pool seat of the laptop's checkout
([agent-bus-cross-network.md](../../../docs/agent-bus-cross-network.md#a-member-on-another-machine)).
The team's homeserver belongs to another estate, which declares, issues and supplies the place
script, as it does the owner's Lightning account (Plan 00277):

1. **Declare** (the administering estate): done there, a host seat of `fedora-desktop` on the
   laptop, so the handle is `fedora-desktop.<N>+<site>.host`.
2. **Issue** (the administering estate, with its own laptop-seat issue tool): after its seat
   repository is back to a single branch, which its config tool requires.
3. **Place** (on the laptop): the administering estate's laptop place script, run from the
   team-admin checkout. The owner's rule is that a host run is a meta-deploy entry, never an ad
   hoc line, so this plan gets a `deploy.bash` that finds the team-admin checkout as Plan 00277's
   does and runs that script with stdin from `/dev/null`. It is queued in `meta-deploy.list`
   only once the seat is issued.
4. **Start** (the owner, at a terminal on the laptop, outside ccy's tmux): `cc --teams fedora-desktop`
   in that checkout.

## Tasks

### Phase 1: Make the seat

- [x] ✅ **Task 1.1**: declared by the administering estate (its coordinator checked its seat list)
- [x] ✅ **Task 1.2**: issued by the administering estate (its coordinator, 2 Dec); its place
  script resolves the handle with `--team` alone at its pinned commit
- [x] ✅ **Task 1.3**: `deploy.bash` runs `bus-seats-place-laptop.bash --team fedora-desktop -y`
  from the team-admin checkout (found by Plan 00277's include), stdin closed, then names
  `cc --teams fedora-desktop`; `triage.bash` runs it with `--check`; tested against a stub
  (`test_place_laptop_seat.py`); a `--check` that says the seat is already in this user's pool
  passes the triage leg (issue #489 logs the text match)
- [ ] 🔄 **Task 1.4**: queued in `meta-deploy.list`; the owner runs
  `./CLAUDE/Plan/meta-deploy.bash`, then starts the seat (one question, with the line)
- [ ] ⬜ **Task 1.5**: proven live: the seat in `teamchat status --team fedora-desktop`, a done
  reply to the coordinator's fetch, and its own report that delivery works

## Success Criteria

- [ ] The coordinator directs a live `fedora-desktop` host seat on the laptop.

## Delivery & Milestones

- This plan's tracking commit.
