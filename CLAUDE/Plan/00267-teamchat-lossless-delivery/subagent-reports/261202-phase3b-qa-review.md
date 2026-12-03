## QA Review: Plan 00267 Phase 3, second pass (cc89d7f06 to the review-fix tree)

**Verdict: FIX-BEFORE-MERGE**

The qa-reviewer ran `go test` on proto, teamsync, engine, state, deliver and team: all `ok` (cached). I did not run qa-all, as you asked.

### MAJOR

1. **A held ping can reach the member after its sender has already had its TIMEOUT, with no `expired` bounce and no `late:` line.** `member/teamsync/budget.go:28-35`, `proto/verdict.go:513-520`, `member/engine/deliverloop.go:231-236`.

   - Holds can now reach `HoldHorizonMs`, which is 3600 s.
   - `PingStale` (`proto/verbs.go:133-141`) uses the verb's answer timeout. The default `ack_timeout_s` is 900 s and `halt_ack_timeout_s` is 300 s (`limits.go:34-35`).
   - The budget holds the 21st ping in a window until about 1200 s. `lookAt` releases a held item without judging its age again.
   - So the member acts on a request the sender has already given up on. This contradicts Task 3.2: "a waiting-only verb whose sender gave up bounces `expired`".
   - Fix: for a ping whose verb `ExpectsAnswer`, refuse a slot past `originTs + answerTimeout` and drop it `expired` with a bounce. Alternatively, check `PingStale` again when the item is released. Add a test with a budget-held `run-qa` ping.

2. **An answer that overflows still settles the member's own ping, but the answer is never delivered.** `member/teamsync/session.go:929-933` calls `answered(j, v)` for every Deliver, including items that later overflow. `engine/storewrite.go:243` (`applyOutbox`) then marks the ping answered from `b.Answered`, whatever happened to the item.

   - Before this change, a `done` or `nack` dropped for rate never set `v.Answer`.
   - Now a `done`/`blocked` that lands on a full agent share is dropped. The ping counts as answered, so its TIMEOUT never fires, and the member never sees the answer.
   - Fix: in `Persist`, remove the answers of overflowed IDs from `b.Answered` before `applyOutbox` and `answeredLines`. Add an engine test.

### MINOR

3. **Nothing limits a batch's owed bounces to the space left in `outgoing` (`capOutgoing = 128`, `state/store.go:52`).** The overflow path (`storewrite.go:345-350`) and the horizon drops both add bounces.

   - If a single batch needs more than the free space, `AddOutgoing` returns `ErrFull` and the whole batch is refused.
   - The refused batch added nothing to the queue, so fetching it again gives the same result.
   - I did not prove a batch can hold that many bounces. I also found no bound that prevents it.
   - Fix: add a test that floods past 128 owed bounces in one batch, or bound the batch.

4. **The engine tests still build `team.Overflow` by hand** (`engine/hold_test.go:21-27`, and the overflow built inline in `TestAFullAgentShareDropsAnItemOwingNoBounce`). No test passes a real `sess.overflow` result through `Persist` with a full share.

   - Fix: add one teamsync-to-Persist round trip.

5. **The admin-notice case is claimed but not tested.** The comments at `session.go:976-979` and `team.go:123-126` name an admin's notice. `teamsync/overflow_test.go` only covers an item carrying a receipt.

   - Fix: add a `SenderAdmin` notice row.

6. **The changelog and version comment overstate the behaviour.** `CCY_VERSION`'s comment (`claude-yolo:17`) says the limits "never drop". `docs/ccy-changelog.md` (3.124.265) says nothing about the one-hour horizon drop or the silent `none` overflow.

   - Fix: reword both to name the horizon and the `none` overflow.

7. **A test comment refers to the review instead of the behaviour.** `engine/hold_test.go`: "Plan 00267 review (minor 4)".

   - Fix: describe the behaviour the test pins.

### Earlier review (`261202-phase3a-qa-review.md`)

| #   | Finding                                      | Status                                                                                                                                                                                                                                      |
| --- | -------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Holds grow without limit                     | **Resolved.** `Window.Slot` refuses past `HoldHorizonMs` and records nothing (`limits.go:276-294`), tested in `limits_test` and `TestAFloodPastTheHorizonIsDroppedForRate`. Overflowed items still use slots, but now only within the hour. |
| 2   | An item owing no bounce stalls the sync      | **Resolved** for the agent share: every non-HUMAN/TIMEOUT item gets a `BounceNone` overflow (`session.go:980-990`). A related stall remains, see finding 3.                                                                                 |
| 3   | No test of the production replay path        | **Resolved.** `teamsync/stale_replay_test.go` goes through `judgeRoom`'s replay check and asserts both the `Late` text and the `expired` bounce.                                                                                            |
| 4   | `held back:` count includes overflowed items | **Resolved.** `heldBackWritten` (`storewrite.go:288-304`), tested.                                                                                                                                                                          |
| 5   | Overflow built by hand                       | **Open**, see finding 4.                                                                                                                                                                                                                    |
| 6   | Over-long comment                            | **Resolved.** Rewrapped at `storewrite.go:212-215`.                                                                                                                                                                                         |
| 7   | `Admit` out of order                         | **Resolved.** It now inserts in order (`limits.go:267-271`), with `TestAdmitKeepsTheTimesInOrder`.                                                                                                                                          |

### Checked and clean

- **Store invariants:** `validHold` and the late/TIMEOUT check are in `checkPending`. An overflow drop passes `checkDrops`: a real event ID, a store room, reason `rate`, and `BounceNone` sits in `bounceStates`.
- **Slot arithmetic:** `times[n-l]+span` matches `recent`'s `>= span` boundary.
- **Budget refusal:** a budget slot past the horizon drops `rate` and is not counted as held back.
- **Plan:** PLAN.md marks Task 3.1 done and 3.2 in progress, and the open decisions match the code. The PLAN edit and the new journal entry are uncommitted alongside the code.
- **Public safety:** no hosts, paths or emails in the added lines.
