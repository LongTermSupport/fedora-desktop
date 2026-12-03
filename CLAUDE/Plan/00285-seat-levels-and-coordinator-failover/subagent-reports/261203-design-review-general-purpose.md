# Independent review: Plan 00285 design (standby coordinator and failover)

> Note added by the plan's author: this review read the first draft of `DESIGN.md`. Its section
> and line references are to that draft; the design was rewritten to address it (DESIGN.md
> section 14), so they no longer match.

Reviewed: `PLAN.md`, `DESIGN.md` and the study
`subagent-reports/261203-teamchat-study-general-purpose.md`, against the source in the same
worktree. `tc/` is `src-go/internal/teamchat/`. Nothing was built or run; every statement about
the code is from reading it, and every statement about the homeserver's own behaviour (Tuwunel)
is marked as not checkable from this repository.

Verdict: the core choice (one decider, which is the roster's only writer; no new wire role) is
sound, and the wire-level "two coordinators" claim holds. The design is not ready to build as
written: the switch is not crash-safe the way section 9 says, three more code paths than E4
names converge the coordinator to the declared one, the hand-back "announce" has no wire
vehicle, the timing rule does not do what it claims against clock jumps and host suspend, and
the only real split brain (a live primary cut off from the bus) is dismissed in one sentence.

Severity: **blocker** (the design is wrong or unsafe as written), **should-fix** (a gap that
will become a defect or a wrong owner answer), **note**.

## Findings

### 1. Blocker: the split brain the design does not cover is off the bus

- **Claim:** DESIGN section 9, "The primary still believes it leads: it is cut off from the
  homeserver, so it can post nothing."
- **Evidence:** true for the bus, and only for the bus. A coordinator's authority is mostly
  exercised elsewhere: it merges and pushes, files issues, queues host runs, and talks to the
  human in its own terminal. A primary on a laptop with no route to the homeserver (network
  down, the TLS terminator unit down: `tc/health/probe.go:86-110` shows members reach the
  server only through it) reads `unavailable` then `offline` exactly as a shut laptop does,
  while its session and its owner are both there and working. After `failover_absent_s` the
  standby is a full coordinator (OQ6 option 1) and starts dispatching and answering. Two seats
  now act as coordinator in every channel except Matrix, and neither knows.
- The classic lease rule is missing: the old holder must stop acting before the new one starts.
  Here the primary has no local expiry at all.
- **Change:** add a self-fencing rule on the member side: a link whose sync has failed for
  longer than a bound strictly shorter than `failover_absent_s` tells its session (the existing
  MEMBERSHIP path) "you have lost the team's bus; if a standby is declared, treat yourself as
  not the coordinator until the roster is verified again". Add the failure-mode row "primary
  alive, cut off, owner present". Add an owner question: with the owner at the primary and the
  bus unreachable, should the standby take over at all, as a full coordinator or as caretaker.

### 2. Blocker: the switch is not crash-safe as section 9 claims

- **Claim:** "The tick dies between demote and promote: the pending step is saved before the
  rooms change, as today. The next tick finishes it."
- **Evidence:** `roles()` clears `f.Coordinator`, records only `role demoted <handle>` as the
  pending step, converges, and then computes the promotion afresh from the declaration
  (`tc/apply/apply.go:330-361`, pending written at `:366-384`). The promotion target is never
  persisted. Today that is safe because the target is the declared scalar, which cannot change
  between runs. Under the design the target is the output of a function of a *new* presence
  reading. After a crash the next tick sees "nobody acting", and by the design's own rules an
  `unknown` reading, a homeserver restart or one `online` reading ends the run. The team then
  sits with no coordinator and a closed questions room for up to a further
  `failover_absent_s`, or for ever if the reads keep failing.
- The table test in section 10 lists no row with the saved state "no acting coordinator".
- **Change:** persist the decision before the demote: a pending record that names both the
  handle demoted and the handle to promote, finished by any later run without a new reading.
  State as an invariant: "when no seat is acting and at least one of the two is a member, the
  next run promotes the recorded target, else the primary, with no wait". Add the rows: crash
  after demote with the target then absent, and with the read then failing.

### 3. Blocker: E4 names three callers; the code has five paths that converge to the declared coordinator

- **Claim:** E4, "One function decides the acting coordinator; the tick, `team apply` and
  `role apply` all call it."
- **Evidence:** `roles()` is also called from `promoteWanted` on `member add` and
  `member return` of the declared coordinator (`tc/apply/member.go:697-706`), and from
  `finishPending` when any verb rolls forward a pending `team.apply` role step
  (`tc/apply/member.go:462-477`). `memberNotice` and `refuseState` read `f.Coordinator` and
  `r.team.Coordinator` directly (`:346-364`, `:680-693`). So a `member return` of the primary
  while the stand-in acts would demote the stand-in and promote the primary at once, with no
  announce and no return wait; and a roll-forward by an unrelated member verb would do the
  same.
- **Change:** replace `roles()` itself (one place) with the new function, and list every caller
  in the design. Say what each non-tick caller passes as "the reading": none. A caller without
  a reading may finish a recorded switch and may keep the acting seat; it never starts a switch
  and never adds to or ends the run of readings (otherwise running the play N times satisfies
  the minimum count).

### 4. Blocker: the hand-back "announce" has no wire vehicle, and the takeover notice reaches no agent

- **Claim:** section 4, "the host posts a notice to the main room: the primary is back";
  "the stand-in, told by that notice, writes a handover note"; section 8.3, "on the takeover
  notice run `teamchat questions`"; E5 and the plan goal, "no new role value on the wire, and
  old kits keep working".
- **Evidence:**
  - Notice events are a closed set, and "an unknown event is dropped `schema`"
    (`tc/proto/content.go:77-91`). None of the eight fits "the primary is back and will lead
    again". An admin posting `back` is ignored outright (`tc/proto/verdict.go:453-456`). So the
    announce needs a new event value, which every kit not yet upgraded drops. That is a wire
    addition the design does not list, and an old-kit stand-in never hears the announce.
  - An admin notice may be addressed only to the humans and the coordinator, never its subject
    (`tc/proto/verdict.go:749-757`; composed the same way at `tc/apply/member.go:738-742`).
    The `role promoted` notice has the new coordinator as its subject, and the `role demoted`
    notice is composed over a roster that names no coordinator. Both go to the humans only. No
    agent session is delivered a host takeover notice. What a session actually receives is the
    link's local MEMBERSHIP line (`tc/proto/membership.go:204-248`), which carries no cause.
  - "The existing `role` notice ... with the cause added": `noticeBody` is a fixed sentence
    (`tc/apply/member.go:757-767`).
- **Change:** decide the vehicle explicitly. Either (a) a new notice event with its
  compatibility cost stated (old kits drop it; the hand-back then happens with no handover note
  from an old-kit stand-in), or (b) no new event: the announce is a `role`-shaped fact carried
  in the new optional roster key (for example a "returning" marker with a time), which a new
  kit turns into a MEMBERSHIP line and an old kit ignores. Rewrite 8.3 and the skill section to
  key on the MEMBERSHIP line, and say that the cause reaches a session only through the new
  roster key.

### 5. Should-fix: the readings rule does not defend against clock jumps or host suspend

- **Claim:** "A switch needs both the elapsed time and a minimum count of readings, so a jump
  of the wall clock cannot cause one."
- **Evidence:** the tick is a short process on a 60 s timer (`tc/unitfiles/unitfiles.go:172`),
  so it has no monotonic clock across runs and must save wall time. With any count smaller than
  `failover_absent_s / 60`, a few not-online readings followed by a forward jump satisfy both
  conditions. The realistic case is not NTP but the homeserver's machine suspending or being
  paused: on wake the saved start is old, the count is already met, the remote primary has not
  reconnected yet, and the first tick switches although the primary was never away.
- A tick can also produce no reading at all: the lock is taken without waiting and a busy lock
  drops the team (`tc/health/health.go:290-310`), and a failed view skips the member step
  (`:216-221`). The design does not say whether a dropped tick ends the run, pauses it or
  counts.
- **Change:** define absence in readings, not seconds: N consecutive not-online readings with
  no gap between neighbours larger than a bound (for example three tick periods); a larger gap
  ends the run. Derive N from `failover_absent_s` and the tick period. Say that a tick with no
  reading neither extends nor ends the run unless the gap bound is passed. Add table rows:
  host suspend, a dropped tick, a tick that took longer than its period.

### 6. Should-fix: the timing arithmetic in OQ5 is wrong, and the hold has no default

- **Evidence:** a dead link stays `online` for up to 120 s
  (`tc/host/render.go:193-194`; `CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-v2-A-protocol.md:759-760`),
  then up to 60 s passes before a tick reads it, and only then does the run start. "Ten minutes
  away" is therefore about 13 to 14 minutes from the lid closing. OQ5 option 2, "about three
  minutes each way", is wrong in both directions: a return has no server floor (the first sync
  reads `online` at once), and a takeover's floor is the idle timer plus the minimum count of
  ticks.
- `failover_hold_s` has no default anywhere and no owner question, yet it decides the earliest
  hand-back. If it is longer than `failover_return_s`, the announce ("leads again after
  `failover_return_s`") states a time that is false.
- **Change:** state OQ5's options as measured from the moment the seat vanishes, with the
  worked sum. Give the hold a default and make the announce quote the real time,
  `max(return, hold remaining)`.

### 7. Should-fix: the hold does not prevent flapping, and the flapping rules contradict each other

- **Evidence (DESIGN section 4 and 9):**
  - A takeover needs the acting primary absent, and "if the acting coordinator itself goes
    absent, the hold does not apply". So the hold can never delay a takeover. It only sets a
    minimum tenure for the stand-in. A primary that is up six minutes and down fourteen flips
    the team twice per cycle for ever. Each flip costs two roster writes, two questions-room
    power-level and topic writes (`tc/proto/rooms.go:142-151`), and two MEMBERSHIP lines per
    seat ("there is no coordinator now", then "the coordinator is now ...",
    `tc/proto/membership.go:240-246`), each of which wakes a session for a model turn.
  - "Never decided from one reading" against "the primary takes the role back at once (the hold
    does not apply)" when the stand-in is absent. "At once" on one not-online reading of the
    stand-in is a decision from one reading.
  - Undefined: the stand-in vanishes during the return wait; the primary vanishes during the
    return wait (the stand-in has been told a hand-back is coming and nothing withdraws it);
    the primary flaps while away (one announce per flap).
- **Change:** write the full state table (acting seat x primary reading run x stand-in reading
  run x hold) instead of prose. Add a real damper: a cap on switches per period, after which
  the acting seat stays and a problem is put in the status record for the owner. Announce a
  return only after it has held for several readings, and define a withdrawal.

### 8. Should-fix: no way out when the primary is gone for good

- **Claim:** "Removing the acting stand-in from `standbys` is refused until the role is back
  with the primary"; a standby "is not the primary".
- **Evidence:** the obvious repair after a dead laptop is to declare the stand-in as
  `coordinator` and empty `standbys`. That edit removes the acting stand-in from `standbys`, so
  the stated rule refuses it, and the role can never go "back with the primary". Also undefined:
  changing `coordinator` to a third seat while the stand-in acts; retiring a standby that is not
  acting (allowed today, since `refuseState` guards only the declared and acting coordinator,
  `tc/apply/member.go:349-360`), which leaves the declaration naming a retired seat.
- **Change:** define each declaration edit against each running state. Allow "acting stand-in
  becomes the declared coordinator" explicitly (it is no role change on the wire). Extend
  `checkRoles` (`tc/apply/apply.go:199-218`) and the retire refusal to the standby.

### 9. Should-fix: parked, lost and retired states are not in the model

- **Evidence:** a parked coordinator keeps `f.Coordinator` but is no coordinator on the wire
  (`tc/apply/apply.go:445-453`, `tc/proto/roster.go:423-430`), and a parked member's link has
  left, so it reads `offline`. The design does not say whether an owner parking the primary
  triggers a takeover (presence says yes after the wait), whether a parked standby may be
  promoted (`eligible` in `roles()` accepts parked, `apply.go:333-336`, which would yield a
  roster with a parked coordinator and a closed room), or what happens when the acting stand-in
  is parked.
- **Change:** add rows: primary parked, standby parked, acting stand-in parked or lost. A
  parked or lost seat should never be a promotion target, and parking the primary should be a
  stated case, not a side effect of presence.

### 10. Should-fix: the roster file is the wrong place for the run of readings

- **Claim:** section 3 and PLAN Task 1.4, the tick "keeps, in the host's roster file, when the
  current run of not-online readings began and how many there have been".
- **Evidence:** the roster file is decoded strictly against a fixed key list
  (`tc/apply/files.go:234-236`, `:146-165`), so new keys change a versioned file that backup,
  restore, carry and the view all read. Every save raises `seq` (`tc/apply/files.go:419-425`),
  so a tick that records a reading each minute moves `seq` 1440 times a day; member and human
  records carry sequence numbers taken from it (`:73-91`). The tick's own state already has a
  precedent in a separate file with its own version, `lxc-online.json`
  (`tc/health/online.go:76-90`).
- **Change:** keep two things apart. The *acting coordinator* and a recorded switch belong in
  the roster file (they are roster facts and need its pending discipline). The *run of
  readings* belongs in a tick-owned file beside `lxc-online.json`. Say what a restore and a
  carry do with each.

### 11. Should-fix: presence as the homeserver serves it has unverified edges that decide correctness

Not checkable from this repository; each needs a tagged test against the real server before
Phase 1, and F1 covers only the first.

- Whether the admin account may read another member's presence (`GET /presence/{user}/status`,
  `tc/matrix/sync.go:96-120`; a 404 reads as not found, which the design must map to
  `unknown`, never to not-online). The view child's client interface has no presence call
  today (`tc/health/view/view.go:33-37`), so this is a new child operation.
- What presence reads after an *unclean* homeserver stop (power loss, kill). If the server
  stores `online` and its timers are in memory, a member that vanished during the outage reads
  `online` for ever. For the primary that is only "no takeover"; for the standby it satisfies
  "the standby is online" and promotes a dead seat. The design's row "every member reads not
  online until it syncs again" is an assumption.
- Whether any request other than `/sync` made with a member's token marks it online. The host
  posts the `disconnected` notice as an LXC member with its token copy
  (`tc/admin/serveview.go:96-131`); 00209's design says no other request touches presence
  (`DESIGN-v2-A-protocol.md:744-750`), recorded on one server version.
- How the tick learns of a homeserver restart. It has the unit's invocation and active-since
  (`tc/health/probe.go:28-34`); the design should name that as the signal and persist the last
  invocation seen.
- The standby's presence must be held to the same rule as the primary's. "A takeover also needs
  the standby to be `online` at that moment" is one reading of a value that stays `online` for
  up to two minutes after the seat dies.
- **Change:** extend section 13 with these as F7 to F10, require a run of `online` readings
  for the standby, and add the tagged tests to section 10.

### 12. Should-fix: E2 reverses a recorded owner decision as an engineering call

- **Evidence:** "presence as display only (the seat lock stays the truth)" is owner decision
  OD-A1 in Plan 00209 (`DESIGN-v2-A-protocol.md:2313`), and that plan's risk table relies on it:
  "presence is display only, so OD-A1 (b) drops it with nothing else changing" (`:2332`).
  Making presence decide a role removes that fallback. The design argues the case well in
  section 3 but files it under E2.
- **Change:** make it an owner question, or fold it into OQ1 in plain words: "the takeover is
  decided from the online indicator, which until now nothing was allowed to rely on".

### 13. Should-fix: "the site is the machine unit" (E10) is not true of the code

- **Evidence:** the site defaults to `local` on every machine that declares none, and an LXC
  entry may carry its own site (`tc/declare/declare.go:8-17`, `:78-81`, `:209-213`, `:553-554`).
  Two machines can share a site and one machine can hold several. E12's message ("the
  homeserver is on the primary's site") is computed from the same equation and will be wrong
  in both directions.
- **Change:** either require distinct declared sites for a team that declares a standby and
  say so as a rule with its refusal, or drop the equation and word E12 as advice only. Phase 3
  (one lead per site) cannot rest on E10 as written.

### 14. Should-fix: the gate compares lists as sets; `standbys` is an order

- **Evidence:** gated list fields are sorted and compared as sets (`tc/declare/gate.go:90`,
  `:121-125`, `:138-140`). An ordered `standbys` gated that way lets a reorder (who takes over
  first) through without approval. Step one's cap of one hides this until Phase 3. The approval
  file also has a required-keys list (`:23-25`) in which a new field must be optional, as
  `duties` is.
- **Change:** say now that `standbys` is approved as an ordered value, and that an approval
  file written before the field reads as approving none.

### 15. Should-fix: the duty and everything keyed on it stay with the declared coordinator

- **Evidence:** the duty is derived from the *declared* coordinator alone
  (`tc/duty/duty.go:52-63`) and is what a launch and the board read
  (`src-go/internal/teams/teamchatlaunch/launch.go:173-179`,
  `src-go/internal/teams/hot/list.go:239-240`). An acting stand-in has wire role coordinator and
  duty worker; a returned primary the reverse. The stand-in's session was launched as a worker:
  its model, its declared crons and its frame are a worker's. The skill's own launch step
  checks the model class. F3 and F4 touch this as open facts; it is a design gap, not a fact to
  look up.
- **Change:** add a section on the stand-in's session: which model a declared standby must be
  launched with (the coordinator's rule, from launch, since nothing relaunches it at a
  takeover), which crons it gets and when, and that the board must read the acting seat from
  the status record, not from the duty.

### 16. Should-fix: the compatibility claim holds for decoding, not for behaviour

- **Evidence:** decoding is as claimed: unknown roster keys are ignored
  (`tc/proto/roster.go:87-96`) and unknown limit keys too (`tc/proto/limits.go:53-65`).
  Section 9 considers only an old-kit *primary*. An old-kit *stand-in* is promoted, is told to
  load the coordinator skill, and that skill tells an incoming seat to wait for a human's
  verified confirmation (SKILL.md lines 270-271 and 331-332). The roster then names a
  coordinator that, following its instructions, does not act, and the humans' room is "open"
  with nobody answering.
- **Change:** add the row. Either refuse to promote a standby whose kit predates the change
  (the kit number a member reports is already on record) or accept it and say so.

### 17. Should-fix: E13 and OQ5 assume per-team limits that do not exist

- **Evidence:** the roster's limits are always the defaults (`tc/apply/apply.go:439`); no
  declaration key sets a limit. "A per-team setting either way" (OQ5) and "team limits in the
  roster, like the ack limits" (E13) describe a mechanism nobody has built. The three values
  are also read only by the host; putting them in the wire roster serves display alone.
- **Change:** choose: constants in step one (and reword OQ5), or a new declaration key with its
  bounds, in which case it is a Phase 1 task and may need gating.

### 18. Should-fix: Phase 1 is not shippable alone against the plan's own goals

- PLAN goal: "A takeover and a hand-back lose no human question". The normal takeover is a
  human posting to a coordinator that has already vanished, during the 13 or so minutes before
  the switch. Those posts are not delivered to the new coordinator (the membership line itself
  says so, `tc/proto/membership.go:215-216`). Phase 1 covers this by asking a language model to
  run a command. Task 2.1 is what makes the goal true, so it belongs in Phase 1, or the goal
  must say "Phase 2".
- E11 (a wound-down team is not woken) rests in Phase 1 on a session judging its own history,
  which does not survive a compact. Wind-down followed by closing the laptop is the daily
  pattern and is exactly the takeover trigger. Without a host-side fact, Phase 1 wakes a
  resting team most nights. Either Task 2.5 moves to Phase 1 or Phase 1 waits for Plan 00283's
  state. Whether an overnight takeover should happen at all (it costs the stand-in's usage) is
  the owner's call, not E11.
- Finding 1's self-fencing is needed for Phase 1 to be safe.

### 19. Should-fix: tests that do not exercise the path they vouch for, and what is untested

- The production path is: timer, root tick, a child operation as the control user for the
  read, the decision, a second child operation for the switch under the team lock taken
  without waiting. The pure-function table and a tick test with a fake reader cover the rules
  but not the root-to-child seam, the busy lock, or a restore in progress (the tick takes the
  lock unguarded, `tc/health/host.go:55-59`; a switch must respect the restore guard).
- The end-to-end test asserts "the standby's session is told" and "a coordinator-only post
  from the returned primary is refused". The second needs two assertions, since two different
  mechanisms refuse: the server's power levels for the questions room, and the receivers'
  judge for `halt`, `sync`, `fetch`, `wind-down` and `shut-down` in main, where the server
  accepts the event. Name which verbs are tested on which path.
- Three clocks are involved (the tick's `Clock`, apply's `Now`, the members' `clock.Clock`),
  and the fake server's timers would be a fourth user. The design should say they are one fake
  in the end-to-end world.
- Untested as listed: the `member return` and roll-forward paths of finding 3; a crash with the
  target then absent (finding 2); host suspend (finding 5); an unclean server restart
  (finding 11); a parked seat (finding 9); an old-kit stand-in (finding 16); a kit that
  predates the key is to be "the oldest kit still deployed", which a unit test in this tree
  cannot be: say whether a frozen fixture of that kit's decoder is kept.
- The fake's new presence timers must be proved equal to the real server's by the tagged test,
  as the design says; add the sync-refresh case (a member that keeps syncing never ages),
  which is the one that makes a live primary read not-online if the fake and the server
  differ.

### 20. Note: authority is judged at the receiver's roster at judge time, in both directions

- **Evidence:** a batch is judged with the roster verified at the start of handling it
  (`tc/member/teamsync/session.go:553-566`, `:971-974`), and the class comes from the role
  there (`tc/proto/roster.go:385-405`). Section 9 names one direction (text a stand-in sent as
  a worker is later labelled as direction from the coordinator). The other direction: pings a
  seat sent as coordinator and judged after it was demoted are dropped. A stand-in that follows
  section 8.3 sends `sync` to every seat at takeover; after a quick hand-back, late receivers
  drop them. Both are safe. With automatic switching they stop being rare, and the
  justification "the owner made the change" (00209) becomes "the owner approved the seat";
  say so.

### 21. Note: the send side after a sleep is safe, but F5 should be closed, not left open

- A link that wakes holds its pre-sleep roster until its next handled sync, and a send composes
  from it (`tc/member/engine/send.go:184-193`, `:368-369`). A returned primary can therefore
  emit a coordinator-only ping in that gap. Receivers drop it by their own roster and the
  questions room refuses by power level, so nothing is acted on. The sender, however, gets a
  drop or a timeout instead of "you are no longer the coordinator". Worth a line in the design
  and one test.

### 22. Note: internal contradictions and wrong statements

- DESIGN's opening says the owner questions are "in section 9" and the engineering calls "in
  section 10"; they are sections 11 and 12 (the link targets are right, the words are not).
- PLAN Task 2.3 puts "the standby's link follows the questions room" in Phase 2. DESIGN
  section 7 (E7) and the table in 8.3 ("Already read (standby follows the room)") describe it
  as part of step one.
- PLAN status says "design written and reviewed" while the review is this document.
- PLAN Task 0.1 says only OQ1 gates Phase 1, but OQ2 decides whether Tasks 1.4, 1.6, 1.9 and
  1.11 build a hand-back at all, and OQ6 decides the skill text of Task 1.9.
- DESIGN section 1: "With no coordinator the room is closed" is right; add that a human's post
  is then refused by the server (messages at 100, humans at 50, `tc/proto/rooms.go:143-151`),
  so "human posts made during a switch" splits into posts refused in the closed window and
  posts made to a vanished coordinator before the switch. Only the second can be redelivered.
- DESIGN section 5: "today's kits refuse a roster holding a role they do not know" is correct
  (`tc/proto/roster.go:438-464`).

### 23. Note: owner questions that are missing

- The partition case of finding 1.
- Whether a takeover should follow a deliberate wind-down (finding 18).
- Whether parking the primary hands the team to the standby (finding 9).
- The presence decision (finding 12).
- What the stand-in may do off the bus: merge to a protected branch, queue host runs, close
  issues. OQ6 speaks of dispatching and answering only.

## Checked and found sound

- Two coordinators cannot be written to the roster: one handle in the file
  (`tc/apply/files.go:66-68`), derivation and validation before the rooms step
  (`tc/apply/apply.go:435-463`), wire validation of at most one non-parked coordinator.
- Members cannot be fooled by a stale roster into honouring a demoted seat: verification
  precedes judging in every handled sync (`tc/member/teamsync/session.go:553-566`).
- A member can set only its own presence; the standby cannot make the primary read absent.
- Unknown top-level roster keys and unknown limit keys are ignored on decode; only `features`
  is refused (`tc/proto/roster.go:87-96`, `tc/proto/limits.go:53-65`).
- The tick period is 60 s with 5 s accuracy (`tc/unitfiles/unitfiles.go:172-173`), and the
  presence timers are 120 s and 60 s (`tc/host/render.go:193-194`).
- The fake homeserver models no presence ageing today (`tc/matrix/fakehs/session.go:188-223`),
  as the design says, and the real-server helper uses 3 s timers
  (`tc/matrix/tuwunelhs/tuwunelhs.go:40-43`).
- The questions index is rebuilt from the room, and the membership line already tells a new
  coordinator about undelivered human posts.
- Choosing the host tick as the one decider (E1) and refusing a new wire role (E5) are the
  right calls; the study's claims the design leans on were accurate wherever spot-checked,
  except that it does not list the extra callers of `roles()` (finding 3) and does not note
  that limits are never per team (finding 17).
