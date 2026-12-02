# Plan 00278: v1 teams full removal

**Status**: In Progress (Phase 3 cancelled by the owner; the rest is queued behind #478, the launcher recursion fix)
**Created**: 2026-12-02
**Owner**: dev
**Priority**: High

## Overview

The owner, 2 Dec 13:00Z, in another team's questions room (relayed verbatim by that team's
coordinator): "ok we need full removal. We need that fedora desktop team up and running and then
this task can be given to that". Their standing rule: only v2 (teamchat) teams exist, on their
laptop and everywhere else.

v1 is the pingbus / agent-bus system: a Matrix homeserver per team, rosters, `agent-bus` seat
takes, `pingbus`, v1 membership directories and the agent-bus plays. The survey of what this
repository still ships is [Plan 00209's v1 survey](../00209-agent-bus-v2-in-go/subagent-reports/261202-v1-survey.md)
(89 items in 11 groups). The estate-wide picture and the removal order come from the other team's
plan that asked for this one; its five surveys cover the laptop, the estate's guests, the
infrastructure repository, this repository and one client repository.

This plan owns the removal end to end and tracks every step, including the steps other seats
run (asked through that team's coordinator, or directly for the client repository's seat). It
takes over Plan 00209 Task 6.5 ("removing v1"), cancelled there in its favour.

The owner, 2 Dec 14:46Z (relayed verbatim by that team's coordinator), asked whether a second
v1 history export is needed first: "drop it lets just wrap this up - time to move on". So there
is no second export, and Plan 00178 Task 2.2 (the owner's read of the first) is cancelled.

## Goals

- v2 needs nothing of v1: each of the four places it leans on v1 has a v2 replacement, live.
- No laptop team, session or seat is on v1.
- No v1 software is installed or deployed anywhere, and no play of this repository installs it.
- The retired v2 teams still running (three, on two bus guests) are stopped and their seats
  released.
- Proof: the five surveys are re-run and each finds nothing.

## Non-Goals

- Changing v2 (teamchat) beyond what replacing the four v1 dependencies needs.
- Removing anything v2 uses before its replacement is live (rule from the brief).

## Tasks

### Phase 1: v2 stops needing v1

- [ ] ⬜ **Task 1.1**: A ccy launch with no team gets no v1 membership (the survey's
  `teamchatlaunch/verbs.go:201-259`).
- [ ] ⬜ **Task 1.2**: Hot add to a running session goes through teamchat, a session with no v2
  membership included (#475; `hot/hot.go:228`, `hot/add.go`).
- [ ] ⬜ **Task 1.3**: The v2 teams' Lightning and Element launchers come from a v2 play, not
  `play-agent-bus-element.yml` and `agent-bus-lightning`.
- [ ] ⬜ **Task 1.4**: `cc` stops putting the v1 kit on PATH.
- [ ] ⬜ **Task 1.5**: The infrastructure repository's laptop seat placer stops reading the v1 board
  (asked of that team's coordinator; tracked here).

### Phase 2: move what is on v1 now

- [ ] ⬜ **Task 2.1**: The one laptop session holding a v1 seat, and the no-team sessions running
  the v1 plugin (laptop and a dev VM), move to v2. Each is restarted only by resuming its recorded
  conversation; a session the owner has open is restarted by the owner, on their word.

### Phase 3: the second export (cancelled)

- [x] ❌ **Task 3.1**: Cancelled by the owner, 2 Dec 14:46Z ("drop it"): no second export.
- [x] ❌ **Task 3.2**: Cancelled with Task 3.1: there is no export to read.

### Phase 4: remove the laptop's v1 teams

- [ ] ⬜ **Task 4.1**: Homeservers, their backup and health timers, firewall rules, the bus
  interface, Element launchers and sign-ins, seat stores, and the host_vars entries: by a play
  run through meta-deploy, never by hand.

### Phase 5: remove the v1 software and its deploys

- [ ] ⬜ **Task 5.1**: This repository: `playbook-main.yml:48`'s import of `play-agent-bus.yml`, the
  v1 plays, programs, units, Go packages and Python trees, docs and QA (the survey's groups A-K),
  each removed with its users first. The removal play uninstalls what earlier plays installed.
- [ ] ⬜ **Task 5.2**: The installed software on the laptop and the three dev VMs (through the
  removal play; the dev VMs through that team's coordinator).
- [ ] ⬜ **Task 5.3**: The infrastructure and client repositories' v1 items (asked of their seats).

### Phase 6: retired v2 teams

- [ ] ⬜ **Task 6.1**: Stop the three retired v2 teams and release their seats (that team's
  coordinator dispatches; tracked here).

### Phase 7: proof

- [ ] ⬜ **Task 7.1**: Re-run the five surveys; each finds nothing.
- [ ] ⬜ **Task 7.2**: Run the `qa-reviewer` agent over the plan's diff; resolve its findings.

## Success Criteria

- [ ] The five surveys, re-run, each find no v1 item and no retired team.
- [ ] A fresh desktop converge installs no v1 software.

## Delivery & Milestones

- Survey: 6415dbbb0 (Plan 00209's v1 survey).
