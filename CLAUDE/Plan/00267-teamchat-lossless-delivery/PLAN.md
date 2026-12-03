# Plan 00267: teamchat lossless delivery

**Status**: In Progress (questions answered; build test-first, batch by batch)
**Created**: 2026-11-26
**Owner**: dev
**Priority**: High (owner's standing rule, marked MAJOR)

## Overview

The owner's standing rule (26 Nov): "teamchat messages must be guaranteed delivery or bounce
... premium first class signed for delivery. The message transport must be totally lossless."

Today a sender sees only that the homeserver accepted its message. On the receiving side, many
verdicts discard an addressed message, and nobody is told: rate, the delivery budget, stale,
forge, relay, render, re-fetch, team removal, redaction and others. One host seat lost every
PEER message for a day this way (register R69). Delivery to the session is already proven
properly: the link waits until the session's transcript shows the delivery's nonce, not just a
socket write. But only a HUMAN sender ever hears that back.

This plan makes every addressed message end, for its sender, in exactly one visible state:
delivered (proven in the session), held (with the reason, delivered later), bounced (with the
reason), or recorded (an ack taken but not shown). The full verdict table (48 rows), the
delivery path as it is, and the design are in [DESIGN.md](DESIGN.md), every claim with its
file and line.

## Goals

- Each addressed message reaches exactly one terminal state the sender can see: delivered or
  bounced (held is the visible interim). "Accepted by the homeserver" is not delivery.
- Every receive verdict that discards an addressed message bounces it. DESIGN.md section A
  lists each verdict and says whether it bounces or why it is not a loss.
- Rate and budget limits delay a message (held, delivered later) and never drop it.
- A sender can ask for a sent id's state per addressee (`teamchat status <id>`). A member can
  list, and re-deliver, what it dropped (`teamchat dropped [--redeliver <id>]`). Neither needs
  link.log.
- A member on a kit too old to send receipts is shown to senders as "cannot confirm".

## Non-Goals

- Changing who is trusted. Drops of outsiders' events and of forged content stay drops; only
  the report back is added, and an outsider is never bounced to.
- A cryptographic signature per message. The sender is attested by the homeserver, as today.

## Tasks

### Phase 0: decisions

- [x] ✅ **Task 0.1**: The three open questions in DESIGN.md section D, answered by the
  coordinator on 26 Nov as engineering calls under the owner's rule:
  - **Receipts go in the reports room.** A receipt is for its sender, and an old-kit sender
    cannot act on one, so a `schema` drop in main per receipt would buy nothing.
  - **Stale on replay is delivered late, never dropped.** It is marked late, with the original
    send time, and the receiver judges it. The one exception is a verb that means something
    only while its sender waits (a halt or sync ping whose sender has given up): it is bounced
    as `expired`, so the sender is told.
  - **A bounce to a human** is a reply in the room and thread their message came from, which
    they see in their client. A human's message to the coordinator arrives in the questions
    room, so its bounce goes there, never to main.

### Phase 1: protocol (DESIGN.md C1, C7)

- [x] ✅ **Task 1.1**: The `teamchat.receipt` key (v 1), its decoder and closed reason set,
  added inside protocol major 1. Test first, with corpus and agreement tests.
- [x] ✅ **Task 1.2**: A `kit` field on every typed send, ignored by old kits.
- [x] ✅ **Task 1.3**: The receipt-of-receipt guard (one receipt per item and addressee).

### Phase 2: receiver bookkeeping (C2, C6)

- [x] ✅ **Task 2.1**: A bounded drop ledger in the store that refuses loudly when full, never
  drops. Store keys `drops` (256) and `outgoing` (128), absent while empty so an older store
  reads; a full ledger forgets its oldest settled drop, and refuses the batch when every entry
  still owes its bounce. The file cap is 4.25 MiB.
- [x] ✅ **Task 2.2**: Bounce selection: addressees only, with the coordinator as bouncer for
  undecodable content and for unheard human posts. `proto.Bouncer.Bounce`, the raw `to` reader
  `proto.RawTo`, wired into teamsync's `take`: the drop and its bounce go in the batch's write.
- [x] ✅ **Task 2.3**: A durable receipt queue and its sender loop. The existing `m.read` queue
  stops losing when full. The `outgoing` queue is posted in the reports room by the team's
  receipt sender, under a transaction id fixed by item, state and reason; every failure but a
  refused token keeps it. A delivery is refused while the `m.read` queue lacks room for the
  receipts its HUMAN items' proofs will owe, and a proof that finds no room is refused and
  retried, never proven without its receipt.

### Phase 3: never lose under limits (C3, C4)

- [x] ✅ **Task 3.1**: Rate and budget hold the item (`NotBefore`) instead of dropping it. A full
  agent share of pending bounces `rate`. `proto.Window.Slot` gives a limit's next free time;
  pending's `not_before`/`held_why` (agent items only) keep it, and the deliver loop waits for
  it. Each agent item carries its rate drop and bounce (`team.Overflow`), which the store write
  uses when the agent share is full. The `held back:` line now says "delivered later". A hold
  reaches at most `proto.HoldHorizonMs` ahead, past which the item drops `rate`; an item that
  owes no bounce overflows with bounce `none`, so a full share never stalls the sync; an
  overflowed item leaves the `held back:` count (phase 3 review, findings 1, 2, 4). A ping whose
  verb waits for an answer is held no later than its deadline (`proto.HoldBound`), past which it
  drops `expired`; an overflowed answer settles no own ping (second review, findings 1, 2).
  A batch owing more bounces than `outgoing` can ever hold (a gap fill reads up to 2000 events)
  is written once it meets an empty queue: the judged drops' bounces are queued first, and each
  bounce past the queue's room is withheld (its drop owes none) and logged; one meeting a
  non-empty queue still waits for the drain (second review, finding 3, proven red; third
  review, `261202-phase3c-qa-review.md`, findings 1-5).
  `wiring/e2e_overflow_test.go` drives the overflow through the real judge and store write
  (finding 4).
- [x] ✅ **Task 3.2**: A transient forge failure retries to a deadline. A stale item on replay is
  delivered marked late with its send time; a waiting-only verb whose sender gave up bounces
  `expired`. The stale half: `Judge.Replayed`, `Verdict.Late`, pending's `late`, the entry's
  `late:` line; a ping whose verb expects an answer bounces `expired`. The forge retry (design
  A): teamsync's `forgeCheck` holds a transiently answered item (`held_why` `unresolved` or
  `forge-rate`, `not_before` from `proto.ForgeRetry`: its age, 30 s to 10 min, no later than
  an hour from its send or a ping's answer deadline; past the deadline a drop as before); the
  budget keeps the forge reason. The engine re-fetches a forge-held item when it falls due
  (`Team.Refetch`, which asks the forge again), never shows it before (delivery, `recv`), and
  settles the recheck in `forgeRecheck`: proven clears the hold, transient holds again, a drop
  goes into the ledger with its bounce (`forgeDrop`, through `dropWriter`). Found on the way and
  fixed: a delivery showed an item a limit held to a later time beside one that fell due first
  (`deliveryItems` read no time, red journalled); `Refetch` judged a restored item stale past
  its age, so it now judges as replayed (delivered late).

### Phase 4: receipts at each point (C2)

- [ ] 🔄 **Task 4.1**: delivered at the transcript proof and at `recv` + ack; held on each held
  transition; bounced at each verdict and at the post-delivery loss points (render, rejudge,
  removal, redaction); recorded for a recorded ack. Bounced at each verdict is Phase 2's.
  - [x] ✅ **4.1a delivered.** `state.Store.Delivered` owes an agent item's sender (not HUMAN,
    whose m.read is its receipt; not a TIMEOUT, the admin's or its own) a `delivered` receipt,
    queued in the proof's write (`prove`, `findLate`) and the ack's (`Ack`). The room is kept:
    `OutgoingRoom` counts every agent item handed (to a delivery or a recv) or missed, a
    delivery (`handTo`) and a `recv` hand-out (`choose`, which logs the wait) are refused
    without it, and a bounce (`AddBounce`, the batch's and the forge recheck's) never takes it.
  - [ ] 🔄 **4.1b held** on each held transition (C2's list, once per reason). Done: an agent
    item owing a delivered receipt, not handed and sent `heldAfterMS` (5 minutes) ago, owes a
    `held` receipt naming its forge recheck, its limit (while `NotBefore` is ahead), `missing`,
    or `absent` (delivery not live); once per reason, kept in memory (`held.heldSent`), queued
    outside the proofs' reserve by `heldPass` on the status heartbeat. Left: `full` (see the
    open decision below).
  - [ ] 🔄 **4.1c bounced** at the post-delivery loss points. `state.Store.Lost` is the drop of a
    pending item lost after its judge, its bounce owed to its sender as persisted (none for the
    admin's or its own; a TIMEOUT is not ledgered). Done: redaction (`redact` in `apply`,
    `redacted`; an item awaiting proof, watched as missed or handed to a recv is left to its
    proof, late find or ack), render (`unrendered`, both of a delivery's drop sites, `render`),
    rejudge (`loseRestored`: `gone`, or the verdict's reason, `stale` for a drop no bounce takes,
    nothing for an ignore no bounce takes (`seen`, `not-addressed`); a floor-covered item bounces
    nothing; closes Phase 3 open decision (f)). Review:
    `subagent-reports/261202-phase4-qa-review.md`. Left: removal (see the open decision below).
  - [x] ✅ **4.1d recorded** for a recorded ack or late answer (row 37). The judge's `Record`
    outcome marks its `team.Answer` `Recorded`; `state.Store.Recorded` owes the answer's agent
    sender (not the admin, not itself) a `recorded` receipt, queued in the batch's write beside
    its bounces (`dropWriter.receipt`: outside the proofs' reserve, so a full queue refuses the
    batch, and a batch meeting an empty queue withholds and logs what it cannot hold).

### Phase 5: verbs and text (C5, C6, C7)

- [x] ✅ **Task 5.1**: `teamchat status <id>` and `--all-open`. The verb's forms (an event id or
  `--all-open`, never both), the wire op `status.sent` (60 s) and its args, the `send-state`
  record (states `delivered`, `held`, `bounced`, `recorded`, `awaiting`, `unconfirmable`; the
  addressee's kit). The link serves it (`engine/sendstate.go`, `teamsync/sendstate.go`): the own
  send by id (refused when not this member's agent event in main) or each own send in main's
  last page; the receipts to this member in the reports room's last page, the latest per (send,
  sender) by `at`; `--all-open` asks every held team, or `--team`'s.
- [x] ✅ **Task 5.2**: `teamchat dropped [--since] [--redeliver <id>]`. This also closes register
  R71's lost-items verb. The verb lists each held team's drop ledger (`dropped` records, the
  sender as a handle, the bounce none/owed/sent). `--redeliver` re-fetches the event and judges
  it as a restored item (`Team.Refetch`: trust rules hold, stale/rate/budget do not); one that
  passes is pending again (`Pending.Redelivered`, late), out of the ledger in the same write,
  and its room's floor never covers it at its rejudge; its proof owes the delivered receipt
  that supersedes the bounce. Refused: not in the ledger, or gone from the server (not-found),
  still failing its judgement (untrusted).
- [x] ✅ **Task 5.3**: Kit display in the roster view; the skill text; the help defines every
  status count (R71). Help status defines every team-record count by its key, every send state
  and the kit. The member record carries `kit` (the team goroutine remembers each agent's last
  judged kit, `teamsync/kits.go`; this member's own for itself). The skill (kit copy and plugin
  copy, identical) names `status <id>`, `--all-open`, `dropped` and `--redeliver`.
- [x] ✅ **Phase 5 review** (`subagent-reports/261203-phase5-qa-review.md`, no blockers): `status <id>` with several teams and no `--team` asks each held team in turn (an own send is in no
  store); a send-state addressee takes the kits the link has judged (coordinators and workers,
  the classes whose receipts it reads), so one heard but with no receipt in the page is
  `awaiting`; help status's `dropped` count says it counts judged drops only and that the
  ledger keeps the newest 256; tests for redelivering a drop whose bounce is owed and for the
  delivered receipt a redelivered item's proof owes.

### Phase 6: proof (DESIGN.md D)

- [ ] ⬜ **Task 6.1**: A table-driven test per bounce row, each one: send, force the drop, assert
  exactly one bounce, the sender's `status` shows it, and the receiver's `dropped` lists it.
- [ ] ⬜ **Task 6.2**: Delivered only on proof (a socket write alone is never delivered);
  absent, compacting and restarting sessions are held, then delivered.
- [ ] ⬜ **Task 6.3**: Old-kit interop, and a failpoint between the drop-ledger write and the
  receipt send that yields exactly one receipt after a restart.

### Phase 7: turn efficiency (the owner, Q19, 26 Nov)

The owner: "teamchat should try to buffer events messages etc and batch deliver info, batch
responses should also be encouraged from agents." Then, 26 Nov 09:10Z (relayed by the
coordinator): "I'd suggest any unfetched status receipts are sent along with the next batch. Ask
fedora dekstop to generally look for turn efficiency opportuntities and make a plan to get this
implemented - a single turn carrying multiple types of info, status, mesages etc at once. Its
not an API its an agentic interface - design it this way. I see no reason to limit to 8
messages but we do need to limit turn/message size by volume"

So a delivery is designed for an agent's turn, not as an API call: one delivery carries every
kind of information pending for the session at once, each kind in its own section, and is
limited by volume only.

Today (checked): one delivery carries up to 8 entries in 12 KiB (`proto/delivery.go:16-17`,
`Fit` at :129-157), one team's pending at a time (`member/deliver/deliver.go:112-150`). The
deliver loop sends as soon as something is pending and then waits `paceWait` 2 s
(`member/engine/deliverloop.go:21-26`); that is a pace, not a window, so a burst is split across
the first delivery and the next. Delivery debouncing (Plan 00209 Task 3.5, issue #129) is
planned, not built; this phase builds it here and closes that task.

- [x] ✅ **Task 7.1**: A coalesce window before a delivery: items for one session are held for a
  short quiet bound with a ceiling, then delivered as one. A HUMAN item and a halt ping skip the
  hold. Test first, on the fake clock. This supersedes Plan 00209 Task 3.5, whose gate (after
  Plan 00246 Task 8.8) the owner's Q19 lifts for this work (the coordinator, 26 Nov).
- [ ] 🔄 **Task 7.2** (revised by the owner, 26 Nov 09:10Z): A receipt never gets a delivery of
  its own. An unfetched receipt (one the sender has not read by `status`) rides in the next
  delivery, folded into a compact status section; a bounce likewise. Done: a receipt is never
  an item, so it can never make a delivery (`TestAReceiptIsNeverAnItem`, 5ad4357b8). To do: the
  status section carrying the unfetched receipts and bounces, once batches 2-4 send them.
- [x] ✅ **Task 7.3**: Notices from one sender about one member pending together fold into one
  entry, the latest, with an `earlier:` line for each before it (e.g. left then back).
- [x] ✅ **Task 7.4**: The skill text (`member/kit/skill.txt` and the plugin's copy, which must
  stay identical) asks a seat to answer several messages in one reply where it can. The line,
  agreed with the coordinator: "When a delivery holds several messages, or more arrive while you
  work, answer them together: one reply per sender covering each of their messages, not one
  reply per message. A closed verb (ack, done) still goes to its own ping."
- [x] ✅ **Task 7.5**: The human message debounce (the owner asked for it in Q19): a settle
  window on HUMAN items only. Each new HUMAN item from the same human restarts a 3 s wait,
  capped at 10 s from the first, so several quick messages arrive as one delivery and cost one
  turn. 3 s covers a person sending a thought in two or three short posts. The 10 s cap bounds
  how late the first message can be. A halt ping passes straight through. Test first, on the
  fake clock.
- [ ] ⬜ **Task 7.6**: The 8-entry cap goes (the owner: "I see no reason to limit to 8
  messages"). A delivery is limited by volume only (its bytes on the wire); what does not fit
  carries to the next delivery, and the delivery says how much is still pending.
- [ ] ⬜ **Task 7.7**: One delivery carries every kind pending at once (HUMAN items, PEER
  messages, pings, notices, receipts, bounces, the trailing facts), each in its own section, so
  a turn reads it all.
- [ ] ⬜ **Task 7.8**: A survey of the whole agent-side surface for further turn savings
  (deliveries, verb outputs, `status`, `recv` and `verify` outputs, the skill's procedures):
  each opportunity with its saving and its cost, in `TURN-SURVEY.md` in this plan folder.

## Open decisions (Phase 2, for the owner or the coordinator)

- **A bounce to a human** is queued like any receipt and, until the reply form of decision 3
  is built, posted as a typed receipt in the reports room, which a human sees only if they are
  in it. The reply in the human's own room and thread needs a composer every kit's judge
  accepts there (an untyped notice in main is dropped `schema` by every kit).
- **Not ledgered:** unparseable JSON (row 4: no id, no sender), the admin's malformed events
  (rows 23-25: software, a fault), outsiders (row 10), and the questions index's malformed
  posts (row 8: the poster is the coordinator, the only bouncer there).
- **A store with drops cannot be read by an older link** (its strict decoder refuses the new
  keys). Rolling a seat's kit back after it recorded a drop needs the store's `drops` and
  `outgoing` keys removed first.
- **A full queue of owed receipts stalls the sync** (the batch is refused and fetched again)
  until the receipt sender drains it. The 128-entry `outgoing` queue fills before the 256-entry
  drop ledger can fill with owed entries, so `outgoing` is where the stall starts. That is the loud refusal C2 asks for; if the reports room
  stays unreachable, the seat stops taking messages until it is reachable. A batch that owes
  more bounces than the queue's cap could never be written, so one meeting an empty queue is
  written with the bounces past the cap withheld (Phase 3; see the next section).

## Open decisions (Phase 3)

- **How long a limit may hold an item.** Built with the proposed default,
  `proto.HoldHorizonMs` = one hour: a flood or budget slot later than that is refused, and the
  item is dropped `rate`, its sender bounced (review finding 1). At the budget's default of 10
  per 600 s, a sender has at most 60 items held (70 within the hour). **Decided:** it stays a
  constant for now, not a roster limit (decided by the coordinator on the recommended answer,
  reversible by the owner).
- **An item owing no bounce overflows silently.** When pending's agent share is full, an agent
  item that owes no bounce (an admin's notice, one carrying a receipt) is dropped `rate` with
  bounce `none`, kept in the ledger for Phase 5's `dropped --redeliver` (review finding 2). No
  one is told at the time; the alternative is to let such items use the HUMAN/TIMEOUT reserve.
  **Decided:** it overflows silently as built (decided by the coordinator on the recommended
  answer, reversible by the owner).
- **A batch owing more bounces than the receipt queue's cap (128) withholds the rest.** Built:
  once the queue is empty, such a batch is written; the bounces past the queue's room are not
  sent, each named in link.log, and their drops owe none. The drop ledger keeps its newest 256
  drops owing none, so past that a withheld drop is not kept for `dropped --redeliver` either.
  Open for the owner: whether this loss (a sender not told, of a flood of 129 or more drops in
  one batch) is acceptable, or a batch should instead be split so each part fits.
- **An `ExpectsAnswer` ping that goes stale on replay bounces `expired`**, even when its
  sender's TIMEOUT may not have fired yet (a link that was away for less than the verb's
  timeout cannot judge it stale).
- **How Task 3.2's forge retry holds the item (DESIGN row 42).** Today `forgeCheck`'s
  transient `unresolved` or `forge-rate` is a drop. Two ways to retry it to a deadline:
  **Decided:** design A (decided by the coordinator on the recommended answer, reversible by the
  owner).
  - **A, pending with a recheck state (recommended).** The item enters pending held
    (`held_why: unresolved` or `forge-rate`, `not_before` a backoff), with the ping's reference;
    the deliver loop asks the forge again when it falls due and delivers on `proven`, drops
    `provenance` (bounced), or holds again until a deadline (proposed: the verb's answer
    timeout), then drops and bounces. The floor moves on, so the sync never stalls, but the
    engine needs the forge checker, which only teamsync holds today, and pending gains a state.
  - **B, the floor kept below the item.** teamsync keeps a retry list and leaves the room's
    floor below the oldest unproven item until its deadline. No new pending state, but a long
    retry holds the floor back for every later item, so a restart re-reads and re-judges all of
    them, and the list must survive a restart to keep its deadline.
- **`recv` reads a held item before its time.** The limits keep pushed deliveries from flooding
  a session, and `recv` is the session pulling the item itself. A forge-held item is the
  exception: `recv` neither shows nor rechecks it before its time (Task 3.2).
- **Task 3.2's forge hold, as built (open for the owner).** (a) A forge-held answer settles no
  own ping while held, and a later proof does not settle it either, so that ping may time out
  though answered; the alternative is to carry the answer through the hold. (b) A recheck's drop
  is in the ledger and bounced but not counted in status's `dropped_by` (a restored item's
  rejudged drop is not counted either; Phase 5's status). (c) The `held back:` line still names
  the flood limit only; a forge hold is named in link.log (`held <id> for a forge recheck`), and
  Phase 5's status is where it would show. (d) The deadline runs from the item's send (an hour,
  or a ping's answer deadline when sooner), so an item first read more than an hour after its
  send, transient, drops at once. (e) A recheck whose drop the ledger refuses keeps the item
  held and retries every 30 s with no deadline. (f) Since `Refetch` judges as replayed, a
  restored (not forge-held) ping whose verb waits for an answer, past its deadline, is dropped
  `expired` through the common rejudge, with no ledger entry or bounce: Phase 4's "bounced at
  rejudge" covers it. Review: `subagent-reports/261202-phase3e-qa-review.md` (findings 1, 2
  fixed: a held answer gone stale is dropped `stale` into the ledger and bounced, not lost;
  the delivery loop's recheck has its own test).

## Open decisions (Phase 4)

- **A removal loses what the store owes.** `Remove` (teams.go `drop`) deletes the team's store,
  and with it its pending items and every receipt still queued in `outgoing` (bounces owed
  included); a removed member may also no longer post in the reports room. Bouncing `removed`
  needs either a final drain of `outgoing` (with the new bounces) before the store goes, bounded
  like the removal's other steps, or accepting the loss and naming it in link.log. Open for the
  owner; Task 4.1c's removal point waits on it.
- **A post-delivery loss (render, rejudge, redaction) bounces the item's sender as persisted,**
  without asking today's roster (a sender since removed is still bounced); a bounce the queue has
  no room for is withheld and logged, as a forge recheck's is (render would only fail again, so
  waiting for a drain would stall the delivery). Its drop is not counted in status's
  `dropped_by` (as Phase 3 (b)).
- **Held: N is 5 minutes, and `full` is not sent.** C2 leaves N open; `heldAfterMS` is 5 minutes
  (the owner may set another), counted from the item's send, not from when it became held.
  Which held reason was told is kept in memory only, so a restart may tell a reason once more;
  likewise an ack re-judged after a restart (its room's floor held below it by an older pending
  item) queues its `recorded` receipt again. Both repeat the same state with the same
  transaction id, and the receiver's status shows the latest either way; a durable record would
  cost a store list. In `wait` mode delivery is never live, so an item not taken by `recv`
  within N is told `held(absent)` though the session may be there. `held(full)`
  has no item to come from: a full pending list refuses the whole batch, which is fetched
  again, so its items are in no store. Sending it needs either a small write of held receipts
  for a refused batch's agent items (re-sent at each refusal) or accepting that a full pending
  list is reported in status and link.log only. Open for the owner.
- **The receipt queue's room is reserved for proofs and acks.** `OutgoingRoom` counts every agent
  item handed or missed (the admin's too, which owe none), so a full queue holds deliveries and
  `recv` hand-outs of agent items back, and a batch's bounces cannot take that room (the batch
  waits for a drain, or on an empty queue withholds as before). So delivery of agent items
  stops while receipt posting stalls (the reports room unreachable) until the queue drains.

## Open decisions (Phase 5)

- **status reads one page each way.** `status <id>` and `--all-open` read one backward page of
  100 events of the reports room (and of main for `--all-open`), so a receipt older than the
  room's last 100 events is not seen, and that addressee shows `awaiting` or `unconfirmable`;
  `--all-open` keeps an addressee `unconfirmable` open for ever. Paging further, or settling
  `unconfirmable` as closed, is the owner's call.
- **The member record's kit is memory only.** The team goroutine remembers each agent's last kit
  as it judges, so after a link restart a member shows `kit: null` until it is next heard from.
  Persisting it costs a store field; open for the owner.
- **The skill is at its size cap** (8192 bytes, `TestTheSkillIsShortAndInOrder`): the Phase 5
  verbs went in by tightening three passages; the next verb needs the cap raised or a passage
  moved into `teamchat help`.

## Success Criteria

- [ ] Every row of DESIGN.md's verdict table marked "bounce" has a passing test that forces it
  and sees the bounce at the sender.
- [ ] No addressed message can be discarded without a ledger entry and a receipt (a test sweeps
  every drop and ignore call site).
- [ ] Live: a message to a seat, held while its session is down, shows "held" to the sender and
  "delivered" once the session is back.

## Delivery & Milestones

- Design: [DESIGN.md](DESIGN.md), read in the code on 26 Nov.
