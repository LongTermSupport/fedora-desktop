## QA Review: Plan 00267 Task 3.1 and half of 3.2 (the uncommitted Phase 3 diff)

**Verdict: FIX-BEFORE-MERGE.** The proto and member tests pass (`go test ./internal/teamchat/proto/... ./internal/teamchat/member/...`, exit 0). I did not run `qa-all` or `plan-qa`, because this was a read-only sub-agent review.

### MAJOR

1. **An item that overflows still uses up a flood slot and a budget slot, and a flood makes the windows grow without limit.** `proto/limits.go:350-361`, `proto/verdict.go:514`, `teamsync/budget.go:49`.

   - `Slot` records the slot when the item is judged. The overflow happens later, in `engine/storewrite.go` `apply`, and the slot is never taken back.
   - `commitJudged` keeps the windows between syncs (`session.go:657-659`). `recent` and `Prune` only remove past times, so future slots pile up.
   - The result: a sender who keeps posting faster than 60 a minute grows `Times[sender]` with every event. `NotBefore` then moves further out by one window per 60 events, even after pending's agent share is full and every new item is being dropped.
   - Once the flood ends, that sender's next real message waits behind the slots the dropped items used. Nothing limits that wait.
   - Fix: cap how far ahead a slot can be (no further than the time the agent share could actually drain), or turn an item that would sit past the cap into the `rate` bounce in `take`. Add a test with a sustained flood larger than the agent share.

2. **The sync can still stall.** `engine/storewrite.go:327-335`, `teamsync/session.go:221-227`.

   - An item gets no `Overflow` when it owes no bounce. Two cases: an admin's notice (`bounce.go:34`, class `SenderAdmin`) and any content carrying a receipt (`ReceiptOwed`).
   - When the agent share is full, such an item still makes the whole batch fail with `ErrFull`.
   - Before this change, held items never entered pending, so the share rarely filled. Now held items sit in the share until their `NotBefore`, which finding 1 makes unbounded. A single admin notice then blocks the sync for that whole time.
   - DESIGN C4 says the limits should "never stall". Fix: give notices that owe no bounce a path that does not stall (for example, count them under the reserve, or add a drop with no bounce owed). Add an engine test.

3. **No test covers the production replay path for Task 3.2.** `proto/stale_replay_test.go:47` sets `j.Replayed = true` by hand. `teamsync/budget_test.go:165` puts the `Late` mark on through a fake `judge`.

   - Nothing checks that `judgeRoom` (`session.go:880`) actually sets `Replayed` for an event from replayed history.
   - Nothing checks that an `expired` drop judged on replay becomes a bounce in the batch.
   - Add a teamsync test that sends a stale event through the replay predicate. It should check `Pending.Late` for the stale item, and a `Drops`/`Bounces` entry with reason `expired` for a ping whose verb expects an answer.

### MINOR

4. **The new `held back:` line can be wrong.** `teamsync/budget.go:56-59` counts an item in `HeldBack` before the store write. If that item then overflows into a `rate` drop, the line "delivered later, or read with" is false for it. Either leave overflowed items out of the count, or reword the line so it does not promise delivery.
5. **The engine overflow test builds `team.Overflow` by hand.** `engine/hold_test.go:21-27`. The real builder (`sess.overflow`) is only checked for the shape of what it returns (`budget_test.go:114-119`). Nothing runs the two together, so a mismatch in IDs or reasons between them would not be caught. One teamsync-to-Persist round trip with a full share would cover it.
6. **A comment line is over-long and reads as change history.** `engine/storewrite.go:213-214`: the "except an agent item that owes a bounce … (SY7 case 4)" line is about 130 columns. Rewrap it.
7. **`Admit` and `Slot` share one window.** Humans use `Admit` on their own key and agents use `Slot`, so there is no clash today. But if a sender's class changes (a roster edit), `Admit` would add `nowMs` after slots already in the future, out of order. `recent` assumes the times are in order. Add a one-line note on the invariant, or have `Admit` refuse when the last time is in the future.

### Checked and clean

- The `fallthrough` from a stale-but-late item into the rate hold is correct. A relay still skips the window and the age check.
- A refused batch is not committed, so re-judging it does not use slots twice (`commit` only runs after Persist succeeds).
- The `validHold` and `late` store checks are sound. The full-store test holds every agent item at the furthest time and `sizePending` is unchanged.
- `lookAt` waits for a held item and works out the right due time (`hold_test.go`).
- Plan and journal: PLAN marks 3.1 as done and 3.2 as in progress, which matches the code. Both journal entries record red then green.
- Public safety: the fixtures only use the standard `myrepo`/`myteam` placeholders. Nothing in the diff is specific to an install.

Files: `src-go/internal/teamchat/proto/limits.go`, `.../proto/verdict.go`, `.../member/teamsync/budget.go`, `.../member/teamsync/session.go`, `.../member/engine/storewrite.go`, `.../member/engine/hold_test.go`, `.../proto/stale_replay_test.go`.
