# Plan 00279: the fedora-desktop team's host seat on the owner's laptop

**Status**: In Progress (steps sent; waiting on the issuing team and the owner)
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

The seat is a pool seat of the laptop's checkout, made with the existing verbs
([agent-bus-cross-network.md](../../../docs/agent-bus-cross-network.md#a-member-on-another-machine)):

1. **Declare** (the team's administering estate): the seat in the team's tracked declaration,
   if that declaration lists host seats.
2. **Issue** (a seat holding the homeserver's issuing credentials):
   `teamchat-admin member add --team fedora-desktop --prefix fedora-desktop+<site>.host --credential password`
   on the homeserver host, `<site>` being the laptop's declared `teamchat_site`.
3. **Place** (on the laptop): the issued document piped into
   `teamchat seat place-issued --checkout <the laptop's checkout of this repository>`, by the
   relay or the pull form of that doc. Nothing secret is in its arguments or output.
4. **Start** (the owner, at a terminal on the laptop, outside ccy's tmux): `cc --teams fedora-desktop`
   in that checkout.

## Tasks

### Phase 1: Make the seat

- [ ] ⬜ **Task 1.1**: the declare and issue steps sent to the issuing team; the issuer's done
  reply names the handle issued
- [ ] ⬜ **Task 1.2**: the owner places the seat and starts it (one question, with the lines)
- [ ] ⬜ **Task 1.3**: proven live: the seat in `teamchat status --team fedora-desktop`, a done
  reply to the coordinator's fetch, and its own report that delivery works

## Success Criteria

- [ ] The coordinator directs a live `fedora-desktop` host seat on the laptop.

## Delivery & Milestones

- This plan's tracking commit.
