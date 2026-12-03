# Design: a standby coordinator, then seat levels

Design only; nothing here is built. Statements about today's code come from the study in
[subagent-reports/261203-teamchat-study-general-purpose.md](subagent-reports/261203-teamchat-study-general-purpose.md)
and from the independent review in
[subagent-reports/261203-design-review-general-purpose.md](subagent-reports/261203-design-review-general-purpose.md),
which both cite file and line at the commit this plan was written on. Both read the source and
ran nothing. `tc/` means `src-go/internal/teamchat/`. Section 14 says what the review changed.

Two kinds of decision are kept apart:

- **OQ** (owner question): the owner's to decide. Each is written as a candidate question in
  [section 11](#11-owner-questions). The design names a recommendation; it decides none of them.
- **E** (engineering call): made here, with the reason. Listed in
  [section 12](#12-engineering-calls).

## 1. What exists today

- A team has one **homeserver**, on one machine. A team declared on another machine is
  `served_by` that machine; seats there join over the network.
- The roster is one state event in the main room, written only by the server admin on the
  homeserver's machine. A member's role is `coordinator`, `worker` or `probe`. A roster with two
  non-parked coordinators is invalid, and an invalid roster makes the team untrusted for every
  member. The host demotes before it promotes.
- The coordinator is one declared handle (`coordinator` in `teamchat_teams`). It is a gated
  field: a change is approved, then applied on the homeserver's machine. No member can change it.
- "Present" is Matrix presence: `online` while a member's link is syncing. The server ages a
  silent member to `unavailable` after 120 seconds and to `offline` 60 seconds later. An owner
  decision of the v2 design (OD-A1) made presence display only; nothing relies on it. Nothing on
  the wire is a heartbeat or a lease. The truth of liveness, the seat lock, is a local file.
- No record says which machine a seat is on. The only locality is the **site** in the handle
  (`<repo>.<seat>+<site>.<type>`). It is declared, defaults to `local`, and is never a hostname.
- A message to an absent coordinator waits for its timeout. Nothing re-routes it.
- The questions room lets the humans and exactly one agent post: the coordinator. With no
  coordinator the room is closed and the server refuses a human's post there. The question index
  is rebuilt from the room, so a new coordinator sees the same ledger.
- Every member judges a message by the roster it verified at the start of handling that batch,
  so a demoted seat's coordinator-only message is dropped by its receivers.
- The coordinator skill says a change of coordinator needs a human's verified word.

So when the coordinator's machine is off, the seats on other machines keep working with nobody to
report to, and the humans have a questions room nobody answers.

## 2. The model

### Step one: one standby

A team declares, beside its `coordinator` (the **primary**), one **standby**: a seat that is
approved to coordinate.

- While the primary is present, the standby is a worker. It takes direction like any other.
- When the primary has been absent for a set time and the standby is present, the standby becomes
  the coordinator. It is the roster's one coordinator: it owns the questions room and its
  direction carries the coordinator's authority.
- When the primary is back, the role returns to it ([point 2](#4-point-2-hand-back)).

The roster names one coordinator at every moment. Only who it is changes.

### The target: levels

The levelled model is an owner directive of 25 November, recorded outside this repository and
written up as the issue: one primary, the L3 controller; each machine has a local L2
coordinator, which "takes over that machine's workers when the controller is on another machine
that is absent"; and any seat at L2 or above runs on a model of the coordinator's class. A
search of every branch of this repository found nothing built and no earlier plan for it. The
model, with the terms this design uses for it:

| Issue's role     | Meaning here                                                                |
| ---------------- | --------------------------------------------------------------------------- |
| `L3:controller`  | The primary: the declared `coordinator`.                                    |
| `L2:coordinator` | A **site lead**: one per site, and the seats the standby order draws from.  |
| `L1:worker`      | A worker.                                                                   |
| `L1:devops`      | A worker whose job is deploys and live proofs (a duty, not a kind of seat). |

Step one is the levelled model with one site lead. The step from one standby to full levels adds
two things: more than one seat in the standby order, and a site lead leading its own site's
workers. The second raises a choice the issue does not settle
([OQ3](#oq3-controller-away-several-machines-up)).

**The site is the unit the tooling can enforce (E10).** The issue says "one per machine". The
code has no machine identity and refuses a site that spells a hostname. A site is a declared
group: it defaults to `local` on every machine, two machines can share one, and one machine can
hold several. So the tooling can enforce "one lead per site" and nothing more. "One site per
machine" is a discipline of the team's declaration: Phase 3 refuses site leads for a team whose
seats all carry the default site, and the documentation says to give each machine its own.

## 3. Point 1: presence

What counts as the primary being "absent", and who decides.

### Who decides (E1)

| Option                                                  | For                                                                                           | Against                                                                                                                 |
| ------------------------------------------------------- | --------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| **A. The host's health tick on the homeserver machine** | One decider, and it is the roster's only writer. Two coordinators cannot be written. No vote. | Needs the homeserver's machine up. But with it down there is no bus, so there is nothing to coordinate over either way. |
| B. The standby decides for itself (a lease it watches)  | Works without host code.                                                                      | The standby would need to write the role. Two seats judging by their own clocks is how two coordinators happen.         |
| C. Any member may call a vote                           | No single point.                                                                              | Far more machinery than a two-seat problem needs.                                                                       |

**Recommendation: A.** The switch is a roster write. The roster has one writer, and that writer's
machine is by definition up whenever the team can talk.

A consequence to state plainly: **the standby helps only when the homeserver is not on the
machine that goes away.** In the owner's example the homeserver belongs on the home server and
the laptop joins it (`served_by`). The documentation says so; the tooling cannot check it, since
it does not know which seats share a machine.

### What signal

| Option                                                         | For                                                                                                   | Against                                                                                                  |
| -------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| **A. Matrix presence, read by the host, held over many reads** | Exists today. Means exactly "this member's link is syncing". Covers shutdown, sleep and lost network. | Reverses OD-A1 for one use. Says nothing about a session that is up but stuck.                           |
| B. A heartbeat event each link posts                           | An explicit signal on the wire.                                                                       | Adds events to every room for ever, to carry what the server already tracks.                             |
| C. A lease state event the coordinator renews                  | The classic design.                                                                                   | Gives agents a state write they do not have; the server's presence timers already are the lease's timer. |
| D. A probe ping the coordinator's link must answer             | Tests the path a real message takes.                                                                  | A receipt needs the session's link store; adds a verb. Worth it only if A proves too weak.               |

**Recommendation: A.** It is not an engineering call: it changes an owner decision, so it is
asked as [OQ7](#oq7-may-the-online-indicator-decide-a-takeover). The case for it:

- A member can set only its own presence. A standby cannot make the primary look absent. A
  primary that lies "online" only delays a takeover, which is today's behaviour.
- A wrong "absent" costs one announced, reversible switch between two seats the owner already
  approved, bounded further by the fence of [section 8.1](#81-a-primary-that-loses-the-bus-but-is-still-running).

### The rule, in readings (E2)

The tick runs once a minute as a short process, so it has no clock that survives between runs
and a saved wall time can be fooled by a suspend of the host. The rule is therefore counted in
**readings**, not seconds.

- Each tick takes one reading per seat (primary and standby): `online`, `not-online`
  (`unavailable` or `offline`), or `unknown` (the read failed, returned not-found, or the tick
  could not take the team's lock).
- A **run** is a count of consecutive equal readings. It ends, and every count starts again at
  zero, on any of: an `unknown`; a gap between two readings longer than three tick periods (a
  suspended or stalled host); a homeserver restart, seen by the unit's start time changing.
- The primary is **absent** when its not-online run reaches `absent_readings`. A seat is
  **present** when its online run reaches `present_readings`. A takeover needs the primary
  absent and the standby present: the standby is held to a run as well, since a dead seat can
  read `online` for two minutes.
- A host-known state overrides readings: a **parked or lost** seat is absent at once and
  is never a promotion target ([OQ9](#oq9-parking-the-primary) for the parked case).

The counts are constants in step one (E13): `absent_readings` 10, `present_readings` 3,
`return_readings` 10. Today no limit is settable per team, and these are read only by the host,
so they do not go in the wire roster.

**What that means on the clock.** A link that dies stays `online` for up to 120 seconds; a tick
then reads it within 60; ten readings follow. A takeover therefore lands about 12 to 13 minutes
after the seat vanishes, and no sooner than about five even with the smallest sensible counts.
A return has no such floor: the first sync reads `online` at once.

**Where the counts are kept.** In a file the tick owns, beside the one it already keeps for LXC
members, not in the roster file: the roster file is strictly decoded, versioned, backed up and
carried, and every save moves its sequence number. A restore or a carry of the team starts the
counts at zero. Only the acting coordinator and a recorded switch are roster facts
([section 5](#5-point-3-where-roles-are-declared)).

**Out of scope for step one:** a primary whose link is up but whose session is stuck (wedged,
paused on a usage ceiling, waiting on a human). The owner's words are about a machine that is
off. A stuck session is option D's job and is left for a later phase.

## 4. Point 2: hand-back

When the primary returns while the standby is acting.

| Option                                                 | For                                                                                        | Against                                                                            |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------- |
| **A. Automatic, announced first, after a steady time** | Matches the owner's words. No human needed. The stand-in gets time to write what it holds. | A switch can still land mid-task; the handover note covers it.                     |
| B. The stand-in keeps the role until a human says      | No surprise switch.                                                                        | The owner must act every time the laptop opens. The primary sits idle as a worker. |
| C. The stand-in hands back when it chooses             | The stand-in picks a clean moment.                                                         | A seat deciding its own role; it may never choose to.                              |

**Recommendation: A.** It is the owner's to confirm ([OQ2](#oq2-hand-back)).

### The states

The tick holds one of two roster facts, "primary leads" or "stand-in acts", and one marker,
"returning". Every row below is decided from runs, never from one reading.

| Acting   | Condition                                                             | The tick does                                                                     |
| -------- | --------------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| Primary  | Primary absent, standby present                                       | Takeover: records the switch, demotes the primary, promotes the standby.          |
| Primary  | Primary absent, standby not present                                   | Nothing. The team is as it is today with its coordinator away.                    |
| Stand-in | Primary present (its online run reaches `present_readings`)           | Sets the returning marker in the roster. Nothing else changes.                    |
| Stand-in | Returning, and the primary's online run breaks                        | Withdraws the marker. The stand-in carries on.                                    |
| Stand-in | Returning, primary's online run reaches `return_readings`, not damped | Hand-back: records the switch, demotes the stand-in, promotes the primary.        |
| Stand-in | Stand-in absent, primary present                                      | Hand-back without the wait and without the damper: the present seat leads.        |
| Stand-in | Stand-in absent, primary not present                                  | Nothing. The roster keeps naming the stand-in; whichever is present first leads.  |
| Either   | No seat acting (a switch was cut short)                               | Finishes the recorded switch with no new reading ([section 5](#crash-safety-e4)). |

**The announce (E5).** The returning marker is the announcement. A kit that knows the roster's
new key turns it into a line for its session: to the stand-in, "the primary is back; it leads
again in about N minutes; write your handover note now"; and a second line if it is withdrawn.
There is no new notice event: notice events are a closed set that an older kit drops, and a host
notice is never delivered to the seat it is about.

**The handover.** The stand-in, told by that line, writes a handover note for the primary (open
threads, who holds which job, what it promised a human) and sends it to the primary.

**What humans see.** The existing `role` notices in the main room at each demotion and
promotion, addressed to the humans as today, and the questions room's topic, which names the
acting seat and "standing in for" the primary. The stand-in also says so itself in the questions
room as its first act (procedure).

**Time for the handover note.** The marker is set at `present_readings` (3) and the hand-back
lands at `return_readings` (10), so the stand-in has about seven minutes to write its note.

**Against flapping (the damper, E12).** A takeover is never delayed: a team with the standby
present is never left unled. Hand-backs are damped: after two hand-backs within six hours, the
next one needs the primary present for sixty readings in a row (about an hour) instead of ten,
and the status record carries a problem for the owner ("the primary keeps coming and going; the
stand-in keeps the role until the primary has stayed an hour"). The damped state ends when six
hours pass with no switch. So a primary that is up six minutes and down fourteen moves the team
five times (takeover, back, takeover, back, takeover) and then the stand-in keeps it; without the
damper it would move it all day. There is no separate hold timer.

## 5. Point 3: where roles are declared

| Option                                                   | For                                                               | Against                                                                     |
| -------------------------------------------------------- | ----------------------------------------------------------------- | --------------------------------------------------------------------------- |
| **A. A new gated field `standbys`, an ordered list**     | `coordinator` keeps its one meaning. Old declarations stay valid. | One more field.                                                             |
| B. `coordinator` becomes a list                          | One field.                                                        | Changes the shape of a gated field every team already has approved.         |
| C. A per-seat `roles` map now (`handle: L2:coordinator`) | The issue's final shape.                                          | Builds the whole level vocabulary before one standby works, and before OQ4. |
| D. Extend `duties`                                       | Exists.                                                           | A duty is a host-side fact about what a seat is for; this is a wire role.   |

**Recommendation: A (E3).** `standbys` is a list from the start so that a longer order later is
not a change of shape to an approved field; step one refuses more than one entry.

- It is a **gated security field**, like `coordinator`: naming a standby is approving a seat to
  coordinate. It is approved **as an ordered value**: the gate compares today's list fields as
  sets, which would let a change of order (who takes over first) through unapproved. An approval
  file written before the field exists reads as approving no standby.
- A standby must pass every rule a coordinator passes: it is a member, has human text, is not a
  host member, is not the primary, is not parked or lost. Retiring a declared primary or standby is
  refused, as retiring the coordinator is today, so a retired seat never reaches the tick.
- **Changing it hot** follows the owner's decision D4 of Plan 00282: `ccy-teams` writes the
  declaration change through its declaration writer and asks the owner for the approval; the
  approval stays the owner's. That writer is not built yet (Plan 00282 Task 2.6), and naming or
  changing a standby waits for it (F6).
- **A switch is not a declaration change.** The declaration says who the primary and the standby
  are. Which of them is acting is a roster fact, kept in the host's roster file.

### Declaration edits while the stand-in acts

| Edit                                                         | Result                                                                                                                            |
| ------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------- |
| The acting stand-in becomes the declared `coordinator`       | Allowed, with or without emptying `standbys`. No role changes on the wire. This is the way out when the primary is gone for good. |
| The acting stand-in is removed from `standbys`, nothing else | Refused: "the standby is acting; make it the coordinator, or wait for the hand-back".                                             |
| `coordinator` changes to a third seat                        | Allowed. The third seat is the new primary and gets the role by the hand-back rows.                                               |
| A standby that is not acting is removed or replaced          | Allowed, as any gated edit.                                                                                                       |

### Crash safety (E4)

Today one function converges the roster's coordinator to the declared handle: it demotes,
records only the demotion as the pending step, converges the rooms, then works out the promotion
again from the declaration. That is safe only because the declared handle cannot change between
two runs. Under this design the target comes from readings, which can. So:

- **The decision is recorded before anything is written**: a pending switch names the seat to
  demote and the seat to promote. Any later run finishes it without a new reading.
- **Invariant:** when no seat is acting and a switch is recorded, the next run promotes the
  recorded target if it is still eligible, and otherwise the primary, with no wait.
- **That one function is replaced, not wrapped.** It has more callers than `team apply` and
  `role apply`: adding or returning the declared coordinator as a member, and the roll-forward
  of a pending step by any other verb, also reach it. Every caller that is not the tick passes
  **no reading**: it may finish a recorded switch and it keeps the acting seat, but it never
  starts a switch and never adds to or ends a run. Running the play does not count as a reading.
- A switch respects the restore guard, as every other roster write does.

### On the wire (E5)

A new role value cannot be added: today's kits refuse a roster holding a role they do not know,
and kits on several machines are never upgraded at the same instant. So:

- The roles stay `coordinator` and `worker`. The acting coordinator has the role `coordinator`.
  The primary, while it is away or waiting to return, has the role `worker`.
- The roster gains one optional top-level key naming the primary, the standby order, and the
  returning marker. A kit that does not know the key ignores it (unknown keys are ignored on
  decode today) and sees an ordinary team whose coordinator changed.
- A kit that knows the key can tell its session "you are the standby", "the coordinator is
  standing in for the primary" and "the primary is returning", and show it.
- **A standby whose kit predates the key is not promoted.** Its session would be told to load
  today's coordinator skill, which tells an incoming seat to wait for a human's word, and the
  roster would name a coordinator that does not act. The kit a member reports is already on
  record; the tick reads it and puts a problem in the status record instead.

## 6. Point 4: display

Engineering calls (E6), which the owner may overrule as a matter of taste:

| Where                    | Primary leading   | Stand-in acting                                           |
| ------------------------ | ----------------- | --------------------------------------------------------- |
| Status line, the standby | `(s)`             | `(c)` and the mark `(standing in)`                        |
| Status line, the primary | `(c)`             | `(w)` and the mark `(primary)`                            |
| A session's frame line   | `coordinator: P`  | `coordinator: S, standing in for P`                       |
| Questions room topic     | names P           | names S, "standing in for P"                              |
| `ccy-teams` board        | `(standby)` on S  | `(coordinator, standing in)` on S, `(primary, away)` on P |
| tmux session name        | the declared duty | unchanged: a live session is never renamed                |

The board reads the acting seat from the status record, not from the duty, which follows the
declaration. Matrix display names are not used: the homeserver has them switched off. Level
numbers (`L1`, `L2`, `L3`) appear nowhere in step one
([OQ4](#oq4-what-the-roles-are-called)).

## 7. Point 5: the questions room

| Option                                            | For                                                | Against                                                                                                        |
| ------------------------------------------------- | -------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| **A. Only the acting coordinator may post**       | Keeps "the humans and one agent". No new clash.    | The room is closed for the moment between demotion and promotion.                                              |
| B. Primary and standby may both post at all times | No power-level write at a switch.                  | Each computes the next question number alone, so two posters can take one number. Both would relay and bounce. |
| C. Every site lead may post                       | Fits "each machine's lead asks its own questions". | The same clash, more often; the owner gets one room with several voices.                                       |

**Recommendation: A (E7).**

- **Who may post:** the humans and the acting coordinator. A switch is the same power-levels
  write a coordinator change is today.
- **Which seat opens the room for humans:** none. The host invites humans as the admin; that
  does not change.

Human posts around a switch fall into two kinds:

- **Posted in the closed moment** between demotion and promotion: the server refuses them, so
  the human sees the failure and posts again. Nothing to redeliver.
- **Posted to a coordinator that had already vanished**, in the minutes before the takeover:
  these are in the room and the index and were delivered to nobody (a gap the v2 spec records).
  This is the normal case of a takeover, not an edge. **Step one closes it in code**: on
  promotion the link delivers every human post in the index that no coordinator has answered.

Two smaller things follow in Phase 2: the standby's link follows the questions room while it
stands by, so a takeover starts with the index already built instead of a not-ready wait; and
the acting coordinator may retitle any open question, which today only the seat that asked can.

## 8. Points this design found

### 8.1 A primary that loses the bus but is still running

A laptop with no route to the homeserver reads not-online exactly as a shut laptop does, while
its session, and perhaps its owner, are there and working. After the takeover two seats act as
coordinator: not on the bus, where the roster and every receiver's judge allow only one, but
everywhere else a coordinator acts (merging, pushing, filing issues, queuing host runs, talking
to the owner in its terminal). This is the one real split brain.

**The fence (E14).** A link whose sync has failed for longer than a bound well inside the
shortest takeover time tells its own session, by the path that carries a membership change
today: "you have lost the team's bus. A standby is declared, so treat yourself as not the
coordinator until the roster is verified again: finish nothing that needs the coordinator's
authority." When the sync returns, the link verifies the roster and says who leads. The fence is
an instruction to a session, not a lock: it narrows the window, it cannot close it. What the
owner wants in the case where they are sitting at the cut-off primary is
[OQ8](#oq8-the-primary-is-cut-off-but-you-are-at-it).

### 8.2 The switch needs no human at the time

The coordinator skill says a change of coordinator needs a human's verified word, and that a peer
cannot grant a role. A takeover that waits for the owner is no use: the usual reason the primary
is away is that the owner closed the laptop. The design's answer is that the owner's word is
given **in advance**, by approving the standby in the declaration. Every later switch is the
host carrying out that approval, between those two seats only. No seat promotes itself and no
peer grants anything. The skill's sentence is reworded to say so. This changes a safety rule, so
it is [OQ1](#oq1-a-switch-with-no-human-present).

### 8.3 What the stand-in may do

The owner's words are "becomes coordinator". The alternative is a caretaker that answers humans
and unblocks running work but starts nothing new. Much of what a coordinator does is off the
bus: merging to a protected branch, queuing host runs, closing issues. The roster cannot tell a
full coordinator from a caretaker; the difference is the skill's text
([OQ6](#oq6-what-the-stand-in-may-do)).

### 8.4 The stand-in's session

Nothing relaunches a seat at a takeover, so a standby must be launched ready to coordinate
(E11).

- **Duty.** The host-side duty gains the value `standby` (the duty never travels on the wire, so
  no kit is affected). It is derived from `standbys` as the coordinator's duty is derived from
  `coordinator`.
- **Model.** A seat with the standby duty is launched under the coordinator's model rule. The
  owner's directive already says any seat at L2 or above runs on a model of the coordinator's
  class, so this is not a new decision.
- **Crons.** A coordinator's declared crons must run on the acting seat only. How they are
  attached today is fact F3; the design's requirement is that a returned primary and a stand-in
  never both run them.
- **What it is told.** A session learns of a switch only from its own link's membership line,
  which carries no cause. The cause ("standing in for the primary", "returning") reaches a
  session only through the roster's new key.

### 8.5 What a stand-in needs to know, with no handover

A planned handover has a document. A takeover has none, because the primary is gone. So what a
coordinator holds must be recoverable at any moment:

| State                            | Where it is                      | At a takeover                                                            |
| -------------------------------- | -------------------------------- | ------------------------------------------------------------------------ |
| Questions and their numbers      | The questions room               | Read at takeover; the unanswered human posts are delivered (section 7).  |
| The human's standing rules       | A tracked file the project names | Read at takeover, as at launch.                                          |
| Who holds which job              | Only the primary's conversation  | The stand-in sends every present seat a `sync` and rebuilds it (E8).     |
| Pings the primary was waiting on | The primary's own link store     | Lost to the stand-in; the answers arrive at the primary when it returns. |

The skill gains a short "standing in" section keyed on the membership line: run
`teamchat questions`, read the standing rules, `sync` the present seats, tell the humans in the
questions room that you are standing in. It also gains the hand-back step of section 4.

### 8.6 Messages in flight at a switch (E9)

- A ping names user IDs, so a ping sent to the primary is not moved to the stand-in:
  re-addressing it could change what it means. The sender gets its timeout as today, and
  `--to-coordinator` resolves to the acting coordinator from then on. Phase 2 makes the
  timeout's text name the new coordinator.
- A message is judged by the receiver's roster at the time it is judged. Text a seat sent as a
  worker and judged after its promotion is labelled as the coordinator's direction; a
  coordinator-only ping judged after the sender's demotion is dropped. Both are safe, and the v2
  design accepted the first because "the owner made the change". With automatic switching they
  stop being rare, and the reason becomes "the owner approved the seat". A stand-in's `sync`
  round cut short by a quick hand-back is simply dropped by late receivers.
- A primary that wakes holds its old roster until its next handled sync and can send a
  coordinator-only ping in that gap. Nothing acts on it (the receivers and the questions room's
  power levels both refuse). The sender should be told "you are no longer the coordinator"
  rather than get a bare drop or timeout: one line of code and one test in Phase 1.

### 8.7 A team that was wound down

Plan 00283 lets a coordinator wind a team down; the coordinator goes last, and then the laptop
is shut. That is the daily pattern and it is exactly what triggers a takeover: without a rule,
the standby is woken most nights to lead a team its owner just put to rest, at the cost of its
usage. A session judging its own history is not a safe rule, since that history does not survive
a compact. The tick needs a host-side fact, "this team is resting", set by a wind-down and
cleared when a coordinator next directs work. Where that fact lives depends on Plan 00283's
open decision on its wound-down state, so **step one depends on it**. What should happen for a
resting team is [OQ5](#oq5-a-team-that-was-wound-down).

### 8.8 Controller away, several machines up

The issue says: when the controller is away, each machine's L2 takes over its own machine's
seats. With two or more servers up, that means several seats leading at once. Work splits by
machine; three things do not: the questions room (one poster), answers to the humans (one
voice), and work that crosses machines (one shared branch). The design's recommendation is one
stand-in for the whole team, the first present seat in the standby order, with site leads
leading their own site only on the acting coordinator's instruction
([OQ3](#oq3-controller-away-several-machines-up)). Step one is the same under either answer.

### 8.9 Related plans

- **Plan 00207** (team roles and minimum models, not started) defines roles by contract:
  coordinator, worker, reviewer, outside collaborator, deployer. Its deployer is this issue's
  `L1:devops`. The dedupe scout suggested folding this work into it. This plan stays separate
  because failover is a mechanism and 00207 is a vocabulary; Phase 3 here adopts 00207's role
  names where they overlap, so that no role is defined twice.
- **Plan 00225** (team liaison role, not started) adds a seat that answers the human for a busy
  coordinator. If built, the liaison and not the coordinator owns the questions room, and a
  takeover then moves only direction of the work. Phase 3 places it.
- **Plan 00283** (wind-down): section 8.7. The fact this design needs waits on that plan's own
  decision D4 (its wound-down state), which is a different decision from Plan 00282's D4.
- **Plan 00211** (reports and questions rooms, in progress) requires the side rooms' power
  levels to be read back from the server. Every switch here is a power-levels write of the
  questions room, by the same code path a coordinator change uses today, so that read-back
  covers a switch too; this design adds no second way to write them.
- **Plan 00196** (team coordinator role, in progress) built "at most one coordinator" for v1,
  which Plan 00282 removes. Its rule survives here unchanged; its mechanics do not apply.
- **Plan 00270** (repository split): the issue this plan serves now lives in the teamchat
  repository, which holds no code yet. The plan is kept here, where the teamchat code is today;
  if the code moves to that repository, this work moves with it.
- **Issue 420 of this repository** (role procedures per level) writes the skills for each role
  as the levels land. Phase 3's role names are what it waits for.

## 9. Failure modes

| Failure                                                        | What happens                                                                                                                                                                                   |
| -------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Two coordinators in the roster**                             | Cannot be written: one handle in the roster file, one writer, demote before promote, and validation refuses it. Unchanged from today.                                                          |
| **Primary alive but cut off from the bus**                     | Reads as absent; the standby takes over. On the bus only one leads. Off the bus both could act: the fence tells the primary's session to stop acting as coordinator (8.1, OQ8).                |
| **Primary slept and woke believing it leads**                  | Its link holds the old roster until its next handled sync. A coordinator-only post in that gap is refused by receivers and by the questions room; the sender is told it no longer leads (8.6). |
| **The primary's kit is old** and does not know the new key     | It sees an ordinary coordinator change and behaves as a worker. It gets no fence line and no cause. Nothing else is lost.                                                                      |
| **The standby's kit is old**                                   | It is not promoted; the status record says why (section 5).                                                                                                                                    |
| **Laptop sleeps without shutting down**                        | Its link stops with no goodbye; the server ages it to not-online. A sleep shorter than the absent run changes nothing.                                                                         |
| **Presence flaps** (poor network)                              | Every `online` reading ends the absent run. A hand-back needs a full unbroken return run, and hand-backs are capped (the damper).                                                              |
| **The host cannot read presence, or the tick is dropped**      | The reading is `unknown`; every run starts again. No switch is ever started on a failed read.                                                                                                  |
| **The host suspends, or a tick stalls**                        | The gap between readings exceeds three periods, so every run starts again. A saved time is never compared with the clock.                                                                      |
| **Homeserver restarts cleanly**                                | Seen by the unit's start time; every run starts again.                                                                                                                                         |
| **Homeserver stops uncleanly** (power loss)                    | What presence reads afterwards is not known from this repository (F8). If a vanished seat could read `online` for ever, the standby's present run would be satisfied by a dead seat.           |
| **The tick dies between demote and promote**                   | The switch was recorded first, with its target. The next run of any verb finishes it with no new reading. In between the team has no coordinator, as during any coordinator change.            |
| **The recorded target became ineligible** before the promotion | The invariant promotes the primary instead, with no wait.                                                                                                                                      |
| **Both primary and standby absent**                            | No switch.                                                                                                                                                                                     |
| **Standby goes absent while acting**                           | Primary present: hand-back at once. Primary not present: the roster keeps naming the standby; the first to be present leads.                                                                   |
| **Stand-in vanishes during the return wait**                   | The same row: the primary is present, so it leads without the rest of the wait. No handover note; the primary runs the "standing in" steps itself.                                             |
| **Primary vanishes during the return wait**                    | Its online run breaks; the returning marker is withdrawn and the stand-in is told.                                                                                                             |
| **The play, or any member verb, runs while the stand-in acts** | Every such caller passes no reading: it keeps the acting seat and starts nothing (E4).                                                                                                         |
| **The primary is parked or lost**                              | Absent at once, with no presence wait (OQ9 for parking). A parked or lost seat is never promoted.                                                                                              |
| **The acting stand-in is parked or lost**                      | As "standby goes absent while acting".                                                                                                                                                         |
| **The primary is gone for good**                               | The owner declares the acting stand-in as the coordinator; nothing changes on the wire (section 5).                                                                                            |
| **The team was wound down**                                    | As OQ5 is answered; the tick reads a host-side "resting" fact (8.7).                                                                                                                           |
| **The homeserver is on the machine that went away**            | No bus, so no takeover. Stated in the documentation.                                                                                                                                           |

## 10. How it is tested with fakes

No test waits on real time or needs two machines. One fake clock drives everything in a test
world: the tick, the apply verbs, the members and the fake homeserver's timers.

- **The decision is one pure function**: declaration, roster facts, saved runs and one reading
  in; the acting coordinator, the recorded switch, the new runs and the status problems out. A
  table test covers every row of the state table in section 4 and every row of section 9 that is
  about readings, including: `unknown` in the middle, a gap of four periods, a server restart, a
  dropped tick, a tick slower than its period, "no seat acting" with the target present, absent,
  and with the read failing, each parked or lost seat, the damper at its cap.
- **Every caller of the role function**: `team apply`, `role apply`, adding and returning the
  declared coordinator, and the roll-forward of a pending step by another verb, each run with
  the stand-in acting, each asserting that no role step is planned and no run is touched.
- **The tick through its real seams**: the root tick, the child operation that reads presence
  as the control user, the decision, the child operation that writes the switch under the team
  lock. Tests cover a busy lock (reading `unknown`) and a restore in progress (no switch).
- **The fake homeserver** gains the two presence timers, driven by the fake clock. A tagged
  test against the real server proves the fake matches it for: a silent member ageing, a member
  that keeps syncing never ageing, a read of another member's presence by the admin, a
  not-found read, presence after a clean restart and after a kill, and whether any request but
  a sync marks a member online.
- **End to end**, in the existing world that runs keeper and link over the fake homeserver: stop
  the primary's link with no goodbye, advance the clock, and assert the standby's session is told
  it is the coordinator with the cause, the unanswered human post is delivered to it, and the
  questions room's power levels name it. Return the primary and assert two separate refusals:
  the server refuses its post in the questions room, and receivers drop each of `halt`, `sync`,
  `fetch`, `wind-down` and `shut-down` it sends in the main room. Then the returning line, the
  withdrawal, the wait and the hand-back.
- **The fence**: a link whose sync fails past the bound gives its session the fence line, and
  the "roster verified" line when the sync returns.
- **Crash points**: the existing failpoint build tag, with a point after the switch is recorded
  and one between demote and promote, each followed by a run with a different reading.
- **Compatibility**: a frozen copy of today's roster decoder, kept as a fixture, decodes and
  trusts a roster that carries the new key. A standby reporting an older kit is not promoted.
- **The declaration**: table tests for `standbys` (not a member, no human text, a host member,
  the primary itself, two entries, a parked seat), for each edit of section 5's table, and for
  the gate: a change of order needs approval, an old approval file approves no standby.

Not testable here: that an instruction to a session (the fence, the caretaker rule, the handover
note) is followed. Those are procedure, and the design says so wherever it relies on one.

## 11. Owner questions

Each is written to be asked as it stands. The recommended option is first.

Where each stands:

| Question | State                                                                 | Gates   |
| -------- | --------------------------------------------------------------------- | ------- |
| OQ1      | Open. Asked of the owner as Q39.                                      | Phase 1 |
| OQ2      | Decided by the team's coordinator: option 1.                          |         |
| OQ3      | Open, the owner's: it would change the 25 November directive.         | Phase 3 |
| OQ4      | Decided by the team's coordinator: option 1.                          |         |
| OQ5      | Decided by the team's coordinator: option 1.                          |         |
| OQ6      | Decided by the team's coordinator: option 1.                          |         |
| OQ7      | Open. Asked of the owner as Q40.                                      | Phase 1 |
| OQ8      | Decided by the team's coordinator: option 1.                          |         |
| OQ9      | Decided by the team's coordinator: option 1.                          |         |

The coordinator decided those six on this design's recommendations, as engineering calls or as
already answered by the owner's standing words. Each is reversible: the owner may overrule any
of them, and none is built yet.

### OQ1: a switch with no human present

**Open: asked of the owner as Q39. Gates Phase 1.**

**Headline:** May the standby take over, and hand back, without asking you each time?

**Context:** Today the rule is that a change of coordinator needs your verified word. The
standby is useful mainly when you are away (the laptop is shut). You would name and approve the
standby once, in the team's declaration. After that the host would switch between those two
seats only, and every switch would show in the main room.

1. **Yes: approving the standby is my word for every later switch between those two seats**
   (recommended: without it the standby cannot act when it is needed).
2. No: the stand-in is proposed in the questions room and waits for my word each time.
3. Yes for the takeover, but the hand-back waits for my word.

### OQ2: hand-back

**Decided by the team's coordinator: option 1.** The owner may overrule it.

**Headline:** When the primary comes back, how does it get the role back?

**Context:** Each switch costs a little: the stand-in writes a handover note and the primary
catches up. A primary that keeps dropping in and out gets it back twice, and after that only once it has
stayed present for an hour.

1. **By itself: the stand-in is told the primary is back, writes a handover note, and the
   primary leads again once it has stayed present for about ten minutes** (recommended: it
   matches "acts as a worker while the first is present").
2. The stand-in keeps the role until you say.
3. The stand-in hands back when it reaches a clean stopping point.

### OQ3: controller away, several machines up

**Open: the owner's to decide. Gates Phase 3 only; asked when Phase 3 is near.**

**Headline:** With the primary away and two or more servers up, is there one stand-in for the
whole team, or one lead per machine?

**Context:** Does not affect the first step (one standby). Your directive of 25 November says
each machine's lead takes over that machine's workers, so option 1 would change it; it is
recommended because the questions room, answers to you, and work that crosses machines cannot be
split by machine, which the directive does not cover.

1. **One stand-in for the whole team (the first present seat in a declared order); a machine's
   lead leads its own machine only when the acting coordinator tells it to** (recommended).
2. One lead per machine, as the directive says, plus one of them named to hold the questions
   room and answer you.
3. One lead per machine, each with its own questions room.

### OQ4: what the roles are called

**Decided by the team's coordinator: option 1.** The owner may overrule it.

**Headline:** Do we rename the roles now, or keep "coordinator" and add "standby"?

**Context:** The issue names `L3:controller`, `L2:coordinator`, `L1:worker`, `L1:devops`. Today
"coordinator" means the primary everywhere: the declaration, the skill, the status line, every
running kit. Renaming it on the wire breaks every kit not yet upgraded.

1. **Keep "coordinator" for the seat that leads; add "standby" now; settle the level names when
   the levels themselves are built** (recommended).
2. Adopt the issue's names in documents and on screen now; leave the wire as it is.
3. Rename everywhere, the wire included, with a planned upgrade of every kit.

### OQ5: a team that was wound down

**Decided by the team's coordinator: option 1.** The owner may overrule it.

**Headline:** You wind the team down and shut the laptop. Should the standby take over?

**Context:** Winding down and then closing the laptop looks, to the host, like the primary
vanishing. A takeover wakes the standby and spends its usage overnight. No takeover means a
question you post from your phone overnight waits for the primary.

1. **No: a resting team gets no takeover; it starts when a coordinator next starts work**
   (recommended: winding down is you saying the team should rest).
2. Yes, as a caretaker: the standby wakes only to answer what you post, and starts no work.
3. Yes, in full: the standby carries on the team's work.

### OQ6: what the stand-in may do

**Decided by the team's coordinator: option 1.** The owner may overrule it.

**Headline:** While standing in, is the standby a full coordinator or a caretaker?

**Context:** The roster cannot tell the two apart; it is the procedure the stand-in follows.
Much of a coordinator's work is off the bus: merging to a protected branch, queuing host runs,
closing issues.

1. **A full coordinator, on and off the bus: it dispatches, merges, answers you and asks you
   questions; it does not change plans the primary set unless you say** (recommended: it matches
   "becomes coordinator").
2. A full coordinator on the bus, but it merges nothing to a protected branch and queues no
   host run until the primary is back or you say.
3. A caretaker: it answers you and unblocks work already running, and starts nothing new.

### OQ7: may the online indicator decide a takeover

**Open: asked of the owner as Q40. Gates Phase 1.**

**Headline:** May the takeover be decided from the bus's online indicator?

**Context:** When v2 was designed you decided the online indicator is for display only and
nothing may rely on it. It is the one signal that already exists and that a seat cannot fake for
another seat. The takeover would need it to read "not online" ten times in a row, about 12 to 13
minutes from the moment the seat vanishes, and it would never act on a failed read.

1. **Yes, for this one use, counted over ten readings** (recommended).
2. Yes, and faster: about five minutes from the moment the seat vanishes.
3. Yes, and slower: about half an hour.
4. No: build an explicit check the coordinator's seat must answer, and decide from that.

### OQ8: the primary is cut off but you are at it

**Decided by the team's coordinator: option 1.** The owner may overrule it.

**Headline:** The laptop loses its connection to the bus while you are working at it. Should the
standby still take over?

**Context:** The host cannot tell a laptop that is off from one that has lost its network. With
a takeover, the laptop's coordinator is told to stop acting as coordinator until it is back on
the bus; that is an instruction to the session, not a lock.

1. **Yes: the rest of the team needs a coordinator it can reach; the cut-off primary stands
   down until it reconnects** (recommended).
2. Yes, but the stand-in is a caretaker until a human confirms in the questions room.
3. No takeover unless the primary said goodbye (a clean shutdown); a silent loss waits for you.

### OQ9: parking the primary

**Decided by the team's coordinator: option 1.** The owner may overrule it.

**Headline:** If you park the primary's seat, does the standby take over at once?

**Context:** Parking is something you do on purpose; the host knows it without watching the
online indicator.

1. **Yes, at once, and the role returns when you un-park it** (recommended).
2. No: parking the coordinator leaves the team with none, as today.

## 12. Engineering calls

| Call | Decision                                                                                                                                                      |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| E1   | The host's health tick on the homeserver's machine decides and makes every switch. No seat decides its own role.                                              |
| E2   | Absence and presence are runs of consecutive readings with a bound on the gap between them. `unknown` is never "absent". The counts are in a tick-owned file. |
| E3   | A new gated declaration field `standbys`, an ordered list approved as ordered, capped at one entry in step one.                                               |
| E4   | The one function that converges the coordinator is replaced. A switch is recorded with its target before any write. Only the tick passes a reading.           |
| E5   | No new role value and no new notice event on the wire. One optional roster key carries the primary, the standby order and the returning marker.               |
| E6   | Display as in section 6.                                                                                                                                      |
| E7   | The questions room keeps one posting agent, the acting coordinator. Unanswered human posts are delivered on promotion, in step one.                           |
| E8   | A stand-in rebuilds "who holds what" by `sync`, not from a new shared record.                                                                                 |
| E9   | A ping in flight is not re-addressed at a switch. A demoted sender is told it no longer leads.                                                                |
| E10  | The site is the unit for levels that the tooling enforces; one site per machine is a declaration discipline. No machine or hostname field is added.           |
| E11  | A host-side duty value `standby`; a standby is launched under the coordinator's model rule; a standby on a kit older than the key is not promoted.            |
| E12  | The damper: takeovers are never delayed; after two hand-backs in six hours the next needs the primary present for an hour; no hold timer.                                                   |
| E13  | The reading counts are constants in step one. A per-team setting waits until a team needs one.                                                                |
| E14  | The fence: a link that has lost its sync past a bound tells its session to stop acting as coordinator while a standby is declared.                            |

## 13. Facts to check before building

The study and the review read the source; they ran nothing, and the homeserver's own behaviour
cannot be read from this repository. Phase 0 checks these and corrects this design where one is
wrong.

- **F1.** The admin account can read another member's presence, and a not-found answer is
  distinguishable from "offline". The tick's view child has no presence call today, so this is a
  new child operation.
- **F2.** A kit at today's wire version trusts a roster carrying an unknown top-level key (the
  decoder says so; the frozen-decoder fixture proves it).
- **F3.** How a coordinator's declared crons are attached (to the duty or to the seat), so a
  stand-in gets them and a returned primary does not run them twice.
- **F4.** How a seat on a `served_by` machine learns its duty, since the duty is derived on the
  host and the standby is by design on another machine than the primary.
- **F5.** What a link does on waking between its first send and its first handled sync
  (section 8.6 states it from the source; a test should hold it).
- **F6.** Plan 00282 Task 2.6 has built the declaration writer the `standbys` edit will reuse.
- **F7.** How the tick learns the homeserver restarted: the unit's start time is available to
  it; that it changes on every restart needs proving.
- **F8.** What presence reads after the homeserver is killed: whether a member that vanished
  during the outage can read `online` afterwards with no timer running.
- **F9.** That no request other than a sync, made with a member's token, marks it online. The
  host posts some notices with a member's token copy.
- **F10.** Where the "team is resting" fact can live, once Plan 00283 settles its wound-down
  state.

## 14. What the independent review changed

The review found four blockers and fifteen further gaps; all were accepted. In short: the
cut-off primary and its fence (8.1, OQ8); recording a switch with its target, and replacing the
one role function for all its callers (section 5); the announce carried in the roster key
because no notice event can carry it (section 4); runs counted in readings, kept out of the
roster file (section 3); the damper in place of a hold that damped nothing (section 4); the
edits table and the way out when the primary is gone (section 5); parked and lost
seats; presence as an owner question (OQ7) with real timings; the site reworded (E10); the gate
on an ordered list; the stand-in's duty, model and kit (8.4); constants instead of per-team
limits; delivery of unanswered human posts and the resting-team fact moved into step one; the
wind-down and parking questions (OQ5, OQ9); and a test list that names each production path.
