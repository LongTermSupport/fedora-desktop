**Verdict: FIX-BEFORE-MERGE.** The spill rule itself is correct: it only gives up a bounce when no drain could ever make room for it. But each bounce it gives up disappears without a trace, and past 256 drops the "kept as drops owing none" promise in the changelog and PLAN is false.

Tests I ran with `go test -count=1`: engine, state, teamsync and proto all `ok`. `TestE2EAFullAgentShareDropsAPeerItemForRate` passed (2.38s). `go vet -tags busfailpoints ./internal/teamchat/member/wiring/` is clean, so moving `store()` and `storePath()` out of the failpoints file left no unused imports.

### BLOCKER

None.

### MAJOR

1. **A bounce the sender was owed is withheld with no log line, no count and no status entry.** `engine/storewrite.go:401-403` changes `d.Bounce` to `BounceNone` and drops it from the queue. The only log is `overflowCounts` (`storewrite.go:286`), which says "dropped … rate" whether or not a bounce was owed. This commit also took "its sender told" out of that line (staged diff, line 166), so nothing records the difference any more.

   - The coordinator's decision (`PLAN.md:209-214`) covers items that never owed a bounce. This is a different case: a bounce that *was* owed is given up. Nobody decided that.
   - **Fix:** have `addDrop` report each downgrade. Log `team %s: dropped %s: %s, bounce withheld (outgoing full on an empty queue)` and add a count such as `counts.BouncesWithheld`. Assert both in `TestABatchOwingMoreBouncesThanTheQueueHoldsIsWritten`. Add the case to "Open decisions (Phase 3)" for the coordinator or owner to rule on.

2. **Past 256 drops in one batch, the spilled drops are not kept.** `state/store.go:758-763` handles a full ledger by deleting its oldest drop that owes no bounce. In a spilling batch (the reason cited is a 2000-event gap fill), every drop past the 128th owes none, so each new one deletes one written moments before. Of 2000 overflowed items, at most 256 drops survive in total, and about 1744 vanish from the ledger.

   - That contradicts the changelog ("kept owing no bounce", `docs/ccy-changelog.md:13`), the `CCY_VERSION` comment ("kept as drops owing none"), and `PLAN.md:96` and `:198-199`. Phase 5's `dropped --redeliver` depends on these entries (`PLAN.md:211`).
   - Both tests use n = 130/131, so they never reach the cap.
   - **Fix:** either cap a page so its drops fit in the ledger (fetch a smaller page when a gap fill would overflow), or reword all three documents to "the first 256 drops are kept, the rest only logged" and add a test with n > 256 that pins exactly what survives.

### MINOR

3. **When room runs out, the judged drops (including `expired` pings) lose their bounces before the rate overflows do.** `apply` adds the overflows first (`storewrite.go:340-361`) and calls `applyDrops` afterwards (`:362`). If the queue fills, it is the `b.Drops` entries that get downgraded. **Fix:** apply `b.Drops` before the overflow loop, or note the order in the comment at `:393-396`.

4. **The wait test passes on any error.** `TestABatchOwingMoreBouncesThanTheQueueHoldsWaitsForAnEmptyQueue` (`engine/hold_test.go:141-152`) only checks `err != nil`. **Fix:** check `errors.Is(err, state.ErrFull)`, and that the store still has one entry in `Outgoing`, one in `Drops`, and an unchanged `NextBatch`.

5. **Second-review finding 7 has come back in three new places.** These comments cite the review instead of describing behaviour: `engine/bounces_test.go:63` ("Phase 3 second review, finding 3"), `engine/hold_test.go:102` ("second review, finding 3") and `wiring/e2e_overflow_test.go:55` ("Phase 3 review, finding 4"). **Fix:** keep the `Plan 00267 C2/C4` tag and drop the review references.

6. **The wiring test hardcodes pending's agent share.** `wiring/e2e_overflow_test.go:18` has `const agentShare = 2048 - 256`, with no reference to the state package. If the cap changes, the test fails loudly rather than passing by mistake, so this is about keeping one source for the number, not about the test being wrong. **Fix:** export the share from `state` (or the test helpers) and use it.

### Is the e2e test vacuous?

No. It stops the first link, fills pending's agent share on disk, then starts a real link over fakehs. It asserts three things: the peer item is in `Drops` with reason `rate` and a bounce that is not `none`, the item is not in pending, and a later human post is still delivered (`recvUntil`). The items it writes to fill the share do not take budget-window slots, so the full share is the only route to a `rate` drop here. I did not mutate the code to see it go red.

### Plan, docs, versions, safety

- Task 3.2 is honest: `PLAN.md:100-104` marks it in progress, with "Left: the forge retry". Design A is recorded as decided (`:218-221`).
- Versions agree: `CCY_VERSION` is 3.124.291, `REQUIRED_CONTAINER_VERSION` is 2.84.291, and the Dockerfile LABEL is 2.84.291. All are above the 3.124.290/2.84.290 resolution, and the comment and changelog entry are added at the top.
- The PLAN edit and the journal entry are staged with the code.
- Public-repo safety: the added lines contain no hosts, paths, names or emails. The test IDs are synthetic (`$000…`).

### Second review's findings

| #   | Finding                                                             | Status                                                                                                                                                             |
| --- | ------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1   | A held ping arrives after its sender gave up                        | **Resolved.** `proto.HoldBound` (`limits.go:107-115`) caps a ping's hold at its `PingDeadlineMs` and drops it `expired`; `teamsync/budget.go` uses it in `SlotBy`. |
| 2   | An overflowed answer settles the own ping                           | **Resolved.** `storewrite.go:238-239` takes overflowed IDs out of `b.Answered` before `applyOutbox` and `answeredLines`.                                           |
| 3   | A batch owing more bounces than the queue holds is refused for ever | **Resolved for the stall.** New defects in MAJOR 1 and 2.                                                                                                          |
| 4   | Overflow only ever built by hand in tests                           | **Resolved.** `wiring/e2e_overflow_test.go` goes through the real judge and store write.                                                                           |
| 5   | Admin notice claimed but untested                                   | **Resolved.** `teamsync/overflow_test.go:24-30` adds a `SenderAdmin` notice row.                                                                                   |
| 6   | Changelog and version comment overstate                             | **Resolved for Phase 3a/b** (horizon, `none` overflow, ping deadline now named). The new 3.124.291 entry overstates again (MAJOR 2).                               |
| 7   | Test comment cites the review                                       | **Original resolved** ("minor 4" is gone); **the same kind of comment is back** in three new places (MINOR 5).                                                     |

Files: `src-go/internal/teamchat/member/engine/storewrite.go`, `src-go/internal/teamchat/member/state/store.go`, `src-go/internal/teamchat/member/engine/hold_test.go`, `src-go/internal/teamchat/member/engine/bounces_test.go`, `src-go/internal/teamchat/member/wiring/e2e_overflow_test.go`, `CLAUDE/Plan/00267-teamchat-lossless-delivery/PLAN.md`, `docs/ccy-changelog.md`
