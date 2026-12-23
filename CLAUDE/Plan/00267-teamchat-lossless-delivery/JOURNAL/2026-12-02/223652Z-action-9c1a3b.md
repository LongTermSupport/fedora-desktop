## 22:36 · action · —

Task 3.2 forge retry (design A), test first. Red runs, before the code:

- proto: `TestAForgeRetryWaitsItsAgeUntilItsDeadline` failed to build: `undefined: ForgeRetryMinMs`, `ForgeRetry`, `ForgeHeld`.
- state: `TestAHeldItemRoundTrips` failed: "a pending entry's hold is not a time and a limit on an agent item" for `held_why` `unresolved`.
- teamsync: SD5-r1, r2, r4, r5, r8, r11, r12, `TestAForgeHoldPastItsDeadlineDrops` and `TestTheBudgetKeepsAForgeHold` failed: each transient answer was a drop with a bounce (e.g. r1 "items [ids5] ... Dropped:5"), and `Refetch` dropped an item older than its age `stale` (the deadline test's verdict "Reason:stale").
- engine: `TestAForgeHeldItemIsRecheckedAtItsTime` (due item known, not re-fetched), `TestARecvNeverShowsAForgeHeldItemBeforeItsTime` ("recv = ping"), `TestAProvenRecheckClearsTheHold` (hold kept), `TestATransientRecheckHoldsAgain` ("recv = ping"), `TestAFailedRecheckDropsAndBounces` ("drops []").
- engine, a defect found while reading, not part of the forge work: `TestADeliveryLeavesTheItemsStillHeld` with `deliveryItems` taking the time but ignoring it delivered all three items, the rate-held one (not_before 9000 at 5000) and the forge-held one beside the due item. Phase 3's limit holds were only kept by the look (`lookAt`), never by the delivery's build. No analyzer can express "a slice filter forgets a field"; fixed conventionally.

All green after the code.
