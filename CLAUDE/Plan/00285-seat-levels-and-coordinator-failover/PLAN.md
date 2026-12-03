# Plan 00285: seat levels and coordinator failover

**Status**: Not Started (design written and reviewed; OQ1 and OQ7 asked of the owner and gating Phase 1, OQ3 open for Phase 3, the other six decided by the coordinator; no code)
**Created**: 2026-12-03
**Owner**: dev
**Priority**: Medium

## Overview

A teamchat (v2) team has one coordinator. When that seat's machine is off, the seats on other
machines keep working with nobody to report to, and nobody answers the humans' questions room.
The owner wants a "second in command": a seat that acts as a worker while the first coordinator
is present and becomes the coordinator when it is not. The example is a laptop seat that
coordinates, and a home-server seat that takes over when the laptop shuts down.

That is the first step of a wider model in the source issue, `lts-agentic-teamchat#18` (opened
as fedora-desktop issue 419 and moved to the teamchat repository): seat roles with levels, an
L3 controller, an L2 coordinator per machine and L1 workers, with failover in two tiers.

This plan is design only. [DESIGN.md](DESIGN.md) holds the model, the options and reasons for
each open point, the failure modes, the tests, the owner questions and the engineering calls.

## The model

- A team declares its `coordinator` (the primary) and one standby, both approved by the owner.
- The roster names one coordinator at every moment. The host's health tick on the homeserver's
  machine, the roster's only writer, switches the role: to the standby when the primary has been
  absent, and back when the primary has stayed present.
- Absence is a run of consecutive presence readings, never one reading and never a saved time.
- No seat promotes itself, no new role value or notice event goes on the wire, and old kits keep
  working.
- Levels come after: more than one standby, and a lead per site.

## Goals

- A team keeps a coordinator while either of two approved seats is present.
- Two coordinators in the roster stay impossible, as today.
- A human post made to a coordinator that had vanished is delivered to the seat that takes over.
- Every switch shows in the main room and in the questions room's topic.
- The step that ships first is small: one standby, no rename, no new wire role.

## Non-Goals

- Covering a team whose homeserver is on the machine that goes away: with no bus there is
  nothing to coordinate over.
- Detecting a coordinator whose machine is up but whose session is stuck (a later phase).
- Renaming `coordinator` on the wire.
- Moving a ping in flight from the old coordinator to the new one.
- Any code in this plan's first commit.

## Dependencies

- **Plan 00282, decision D4** (who writes and approves a v2 coordinator change): Task 1.13
  reuses its declaration writer. Decided; the writer is that plan's Task 2.6 and is not built.
- **Plan 00283, decision D4** (its wound-down state; a different D4): Tasks 0.4 and 1.11 need a
  host-side "team is resting" fact.
- **Plan 00270** (repository split): the plan lives here, where the teamchat code is today. If
  the code moves to the teamchat repository, this work moves with it (Task 0.3).

## Tasks

### Phase 0: decisions and facts

- [ ] ⬜ **Task 0.1**: The owner answers the two questions that gate Phase 1: OQ1 (a switch with
  no human present, asked as Q39) and OQ7 (the online indicator decides, asked as Q40). OQ2,
  OQ4, OQ5, OQ6, OQ8 and OQ9 are decided by the team's coordinator, each option 1, and stay
  the owner's to overrule (DESIGN.md section 11).
- [ ] ⬜ **Task 0.2**: Check facts F1-F10 of DESIGN.md section 13: the source facts with the plan
  fact-checker, the homeserver's presence behaviour with tagged tests against the real server.
  Correct the design where one is wrong.
- [ ] ⬜ **Task 0.3**: Before building, check where the teamchat code lives: here, or in the
  teamchat repository if Plan 00270 has moved it, in which case this plan moves with it.
- [ ] ⬜ **Task 0.4**: Settle with Plan 00283 where the "team is resting" fact lives.

### Phase 1: one standby (the minimal useful step)

- [ ] ⬜ **Task 1.1**: The declaration field `standbys`: one entry, gated as an ordered value,
  held to every rule a coordinator passes; the edits table of DESIGN.md section 5.
- [ ] ⬜ **Task 1.2**: The decision as one pure function (declaration, roster facts, saved runs,
  one reading), with its table test written first.
- [ ] ⬜ **Task 1.3**: The fake homeserver ages presence on the fake clock; tagged tests prove
  the real server does the same.
- [ ] ⬜ **Task 1.4**: The role function is replaced for every caller: a switch is recorded with
  its target before any write, and a caller with no reading never starts one.
- [ ] ⬜ **Task 1.5**: The health tick reads presence through a new child operation, keeps the
  runs in its own file, and makes the switch, with crash points.
- [ ] ⬜ **Task 1.6**: The optional roster key (primary, standby, returning marker); the frozen
  decoder fixture; a standby on an older kit is not promoted.
- [ ] ⬜ **Task 1.7**: On promotion the link delivers every unanswered human post in the
  questions index.
- [ ] ⬜ **Task 1.8**: The link's lines to its session: standing in, returning, withdrawn, "you
  no longer lead", and the fence when the bus is lost.
- [ ] ⬜ **Task 1.9**: The standby duty: launch under the coordinator's model rule, the crons on
  the acting seat only, the board reading the acting seat from the status record.
- [ ] ⬜ **Task 1.10**: Display: the status line letters and marks, the frame line, the questions
  room topic.
- [ ] ⬜ **Task 1.11**: The tick reads the "team is resting" fact and acts as OQ5 is answered.
- [ ] ⬜ **Task 1.12**: The coordinator skill: the "standing in" section, the hand-back step, the
  reworded rule on a change of coordinator and the stand-in's limits, as OQ1 and OQ6 are
  answered.
- [ ] ⬜ **Task 1.13**: `ccy-teams`: naming or changing a standby goes through the declaration
  writer Plan 00282's D4 decision provides.
- [ ] ⬜ **Task 1.14**: End-to-end test over the fake homeserver, as DESIGN.md section 10.
- [ ] ⬜ **Task 1.15**: Documentation for a team's owner: declaring a standby, putting the
  homeserver on the machine that stays up, and what to expect.

### Phase 2: a smoother takeover

- [ ] ⬜ **Task 2.1**: The standby's link follows the questions room and keeps the index while
  standing by.
- [ ] ⬜ **Task 2.2**: The acting coordinator may retitle any open question.
- [ ] ⬜ **Task 2.3**: A timeout on a ping sent to a coordinator that has since changed names the
  new coordinator.
- [ ] ⬜ **Task 2.4**: A stuck primary: decide whether a probe the coordinator's link must answer
  is worth building, from what Phase 1 shows in use.

### Phase 3: levels

- [ ] ⬜ **Task 3.1**: The owner answers OQ3 (one stand-in or one lead per machine), which
  would change the 25 November directive. OQ4 (the role names) is decided: option 1.
- [ ] ⬜ **Task 3.2**: A standby order longer than one; the first present seat acts.
- [ ] ⬜ **Task 3.3**: Site leads: one per site, leading their site's workers as OQ3 is answered,
  with "report to" told to each worker.
- [ ] ⬜ **Task 3.4**: Place Plan 00207's roles (its deployer is this issue's devops) and Plan
  00225's liaison in the levelled model, so no two plans define the same role.
- [ ] ⬜ **Task 3.5**: Display of levels as OQ4 is answered.

### Phase 4: review

- [ ] ⬜ **Task 4.1**: The `qa-reviewer` agent over the whole plan's diff, as the final step.

## Success Criteria

- [ ] With the primary's machine off and the standby present, the roster names the standby as
  coordinator after the absent run, proved end to end over the fake homeserver on the fake clock.
- [ ] No test and no row of DESIGN.md section 9 leaves the roster naming two coordinators.
- [ ] A human post made to the vanished primary is delivered to the stand-in at its promotion.
- [ ] A crash at any point of a switch is finished by the next run with no new reading.
- [ ] A team that declares no standby behaves exactly as it does today.
- [ ] A kit that predates the change still trusts a roster that names a standby.

## Delivery & Milestones

- Design and its independent review: this plan's first commit.
