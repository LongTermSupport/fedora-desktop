## QA Review: Plan 00267 Phase 4 (fcf2a4210..32b9d16bd, merge d7b707b36)

**Verdict: FIX-BEFORE-MERGE.** Two receipts can be wrong (a duplicate `recorded` receipt, and a false `bounced redacted` for an item the session did read). The queue reserve holds everywhere I traced it.

### Blocker

None.

### Should fix

1. **A redaction bounces an item the session already read.**

   - Where: `engine/storewrite.go:415-431` (`redact`) and `engine/deliver.go:168-178` (`awaitingIDs`).
   - What happens: `redact` spares only items in `Awaiting`, i.e. handed to a delivery. Two other kinds of item still get dropped and bounced `redacted`:
     - an item handed to a `recv` (`Handed`=ack, its record already written to the session);
     - an item in `Missed`, which `findLate` may still prove.
   - Result: the later `Ack` or `findLate` finds nothing pending, so the sender gets `bounced redacted` for a message the session saw, and never gets `delivered`.
   - Fix: skip `p.Handed != nil || s.missed(p)` in `redact`, the same way awaiting items are skipped, and let the ack or proof settle them. Add a test for each case.

2. **A `recorded` receipt can be sent twice.**

   - Where: `engine/storewrite.go:393-411` (`owed`), `state/store.go:853-856` (`OutgoingPosted`), `engine/storewrite.go:157,162`.
   - What happens:
     - The only dedupe is `AddOutgoing`'s `same`, which works only while the first receipt is still queued.
     - `OutgoingPosted` deletes the receipt once it is posted.
     - The judge's seen set (`SeenIDs`) holds only pending and ledger ids. A recorded ack is in neither.
     - So after a restart, if the floor is still below the ack (an older owed item in that room) and the ping is still in the outbox, the ack is judged `Record` again and a second `recorded` receipt goes out. That breaks C1's "one receipt per (item, addressee)".
   - Fix: keep a durable record that it was sent, the way bounces use `Drops`. Either add a ledger entry for recorded answers, or skip `owed` when the ping's `answerNote` for that id is already applied.
   - The test `TestARecordedAnswerOwesARecordedReceipt` (bounces_test.go:89) only re-persists while the first receipt is still queued, so it misses this. Add a post, re-persist, assert-nothing-queued case.

3. **A rejudged Ignore is bounced as `stale`.**

   - Where: `engine/recv.go:343-351`.
   - What happens: any non-Deliver reason outside `BounceReasons` is relabelled `stale`. That covers `not-addressed`, `admin`, `not-coordinator` and `seen`.
     - A refetch judged `not-addressed` after a roster change tells the sender `stale`. That is false, and DESIGN row 35 says it is not a loss at all.
     - A refetch judged `Record` is also bounced.
   - Fix: bounce `stale` only for `ReasonStale`/`ReasonExpired`. Map the Ignore reasons to "drop, no bounce" (`reason=""`). Log what is left.

### Notes (open decisions; is their reasoning sound?)

4. **`held(absent)` in wait mode.**

   - `heldWhy` returns `absent` whenever `!live` (heldreceipts.go:54).
   - `liveLocked` is socket mode only (deliver.go:292-294), so in `wait` mode any agent item not recv'd within 5 minutes is reported `absent`, even when the session is present.
   - C2 does say "not live", so this follows the spec. But the changelog wording "a session not taking deliveries" over-claims for `wait` mode. Decide whether `wait` should be told `absent`.

5. **Delivery now depends on posting receipts.**

   - `OutgoingRoom` gates every agent-item delivery (`handTo`, deliverloop.go:511) and every hand-out (`choose`, recv.go:270).
   - Before this change only HUMAN m.read had that coupling. Now, if receipt posting stalls, all agent-item delivery stops too, not only receipts.
   - Also, `choose` asks `OutgoingRoom(1)` for a missed item whose slot is already reserved, so a missed item cannot be recv'd when the queue is exactly at its reserve.
   - The open decision "reserved for proofs and acks" doesn't mention this coupling. Add it so the owner decides knowingly.

6. **N is measured from the send time, not from entering the held state.**

   - `nowMS-p.SentMS` (heldreceipts.go:24) uses the event's origin time, so an old item replayed after an absence is told `held` at once.
   - That is consistent with the PLAN text. It should be said in the open decision.

7. **The other open decisions hold up:**

   - **held(full)**: a refused batch is in no store (row 47).
   - **Removal**: `Remove` deletes the queued `outgoing`.
   - **Render/forge bounces withheld when the queue has no room**: they would otherwise stall delivery. Logged, which is acceptable.

### Checked and clean

- **Delivered receipts**: queued only at `prove`, `findLate` and `Ack`. `settleStore` skips awaiting items. `findLate`'s `takePending` leaves nothing for a later Ack, so no double sends. HUMAN, TIMEOUT, admin and own items are excluded (store.go `Delivered`).
- **The queue reserve**: every non-proof writer goes through `AddBounce` (storewrite.go:461,491; heldreceipts.go:80). `AddOutgoing` is called directly only by `receipt`, at proof.go:509, and by `Ack`, at recv.go:525. `choose` marks `Handed` in the copy before it checks the next candidate.
- **Held receipts once per reason**: `same` includes `Reason` (store.go:339-341), so a change of reason is queued. An `ErrFull` or a failed write un-notes the item.
- **Tests**: `TestTheHeartbeatRunsTheHeldPass` goes through `advanceTo` and `statusDue`, the production timer path. `armStatus` runs the heartbeat while `holdsTeam()`.
- **Version bump**: ccy 3.124.295 and container 2.84.295 match in `claude-yolo:17,108` and `Dockerfile:110`. F44 is at 3.124.266, so this is higher. The changelog has entries for both versions. The merge d7b707b36 touched only the version line in `claude-yolo`.
- **Plan state**: PLAN.md 4.1a and 4.1d are ✅, 4.1b and 4.1c are 🔄 with what is left named. Journal entries are present.
- **Public repo**: nothing install-specific in the diff (`untracked/wt267` is the repo's own relative path).

### Mechanical gates

- **Tests**: `go test -count=1` over engine, state, teamsync and proto: all `ok`.
- **qa-all**: not run, because the sub-agent rule forbids a full-suite run. CI on this commit is for you to confirm.
- **plan-qa --sweep**: could not run against the worktree. `.claude/hooks-daemon/bin/hooks-daemon` is not there (exit 127), and the main checkout's sweep doesn't see plan 00267. This is a tooling fault to log.
- **Not applicable**: syntax-check, helper-tests and eslint (no playbook, helper or extension changes).

Files: `src-go/internal/teamchat/member/engine/{storewrite.go,recv.go,heldreceipts.go,deliverloop.go}`, `src-go/internal/teamchat/member/state/store.go`, `CLAUDE/Plan/00267-teamchat-lossless-delivery/PLAN.md`
