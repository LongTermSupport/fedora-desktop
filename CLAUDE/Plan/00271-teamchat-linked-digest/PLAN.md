# Plan 00271: teamchat linked digest

**Status**: Not Started (ordered after the ccc B1 hotfix and Plan 00267 Phase 5)
**Created**: 2026-12-01
**Owner**: dev
**Priority**: Medium

## Overview

The owner, 1 Dec (verbatim, relayed by the coordinator): "the links worked well - lets get this
baked into the coordinator docs/skills and supported by ccy tooling somehow. Reports with
message/thread links should be used extensively to help human stay on top of things. Report
channel is the best place for this and a report shoudl be generated on demand or otherwise at
least once per day when it make sense".

A coordinator posted a hand-made digest of waiting threads to the reports room, each line a
`matrix.to` permalink, and the owner confirmed Lightning opens them. This plan makes that a
teamchat verb and a standing practice in the coordinator skill. It extends issue #450.

## Goals

- One teamchat command posts a linked digest of waiting threads to the reports room, grouped
  "needs you now", "can wait" and "in flight", one line per thread with its permalink.
- The digest never truncates: it splits itself into numbered parts under the body limit.
- Any message id can be turned into a permalink, so a report can link a specific message.
- The coordinator skill makes linked reports the human's main way to stay on top: a digest on
  demand, and at least once a day when anything is open; every report that names a thread
  links it.

## Non-Goals

- An issue tracker for thread-type comms (the owner's longer-term option in #450; recorded
  there, not built here).
- A timer or daemon that posts on its own: "at least once a day" is the coordinator's duty in
  the skill; a scheduled post can follow if the practice proves it is needed.

## Tasks

### Phase 1: the verbs

- [ ] ⬜ **Task 1.1**: A permalink helper: `teamchat link '<id>'` prints
  `https://matrix.to/#/<room id>/<event id>?via=<server>` for any message id this member can
  see (room from the id's record, server from the team's homeserver). Test first; an unknown id
  is a fix-class exit.
- [ ] ⬜ **Task 1.2**: `teamchat questions --digest` (extended, or a new verb if its record shape
  forbids it) builds the linked digest from the open questions: "needs you now" (waiting on a
  human), "can wait" (open, not waiting on a human) and "in flight" (a seat is working on it),
  each line the question number, headline, age and permalink. The rule for each group is taken
  from the question records, not guessed; the report says which field decides it.
- [ ] ⬜ **Task 1.3**: Parts, never cuts: the post splits into numbered parts (`1/N`), each under
  the body limit (1500 bytes; exit 10, code body), at line boundaries; a single over-long line
  is refused naming the question, never cut. Tests at the boundary.
- [ ] ⬜ **Task 1.4**: The help, the JSON Lines records and the exit classes follow the existing
  verbs; the teamchat skill text (both copies) names the new verb.

### Phase 2: the practice

- [ ] ⬜ **Task 2.1**: A section in the coordinator skill (`teamchat:coordinator`): linked reports
  are the human's main way to stay on top; post a digest on demand and at least once a day when
  anything is open; every report that mentions a thread links it (with `teamchat link`).
- [ ] ⬜ **Task 2.2**: Issue #450: record that Lightning opens a `matrix.to` event permalink and
  jumps to the thread (proven by the owner, 1 Dec), and link this plan.

### Phase 3: release and proof

- [ ] ⬜ **Task 3.1**: Version bumps (ccy, container: teamchat is in the image), the changelog,
  the teamchat play queued in `meta-deploy.list`; through CI to F44.
- [ ] ⬜ **Task 3.2**: Proof run: after the deploy, the coordinator posts a real digest with the
  verb to the reports room; its ids are recorded here, and the owner can open each link.
- [ ] ⬜ **Task 3.3**: `qa-reviewer` on the plan's diff.

## Success Criteria

- [ ] A released teamchat posts a grouped, linked digest in numbered parts, never truncated.
- [ ] The coordinator skill carries the practice.
- [ ] A real digest posted by the verb, with working links.

## Delivery & Milestones

- Order: after the ccc B1 hotfix (F44) and Plan 00267 Phase 5 (same teamchat packages).
