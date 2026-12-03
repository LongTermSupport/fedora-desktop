## 23:14 · action · —

Task 4.1b (held), test first.

Red (untracked/scratch/red41b.log), with heldOwed and heldPass stubbed:
TestHeldIsOwedOncePerReason "the receipts owed: [], want \[... held absent, missing, rate,
unresolved\]"; TestTheHeldPassQueuesEachReceiptOnce "the receipts owed: [], want \[... held
absent\]". Red (red41b-hb.log): TestTheHeartbeatRunsTheHeldPass "leakcheck: every other
goroutine is blocked and the condition does not hold" (that run advanced the clock a minute at
a time; the committed form advances once past heldAfter and a heartbeat).

Green (green41b.log, green41b-hb.log): heldOwed owes an agent item (one owing a delivered
receipt) not handed and sent heldAfterMS (5 minutes) ago a `held` receipt with its reason:
its forge recheck, its limit while NotBefore is ahead, missing, else absent while delivery is
not live; once per reason, remembered in memory by event id and forgotten when the item
leaves pending. heldPass queues them with AddBounce (outside the proofs' reserve); one the full
queue refuses is not noted as told. It runs from statusDue, the engine's one periodic turn.

Not built: held(full). A full pending list refuses the batch, so its items are in no store to
owe a receipt from; recorded as a Phase 4 open decision with heldAfter's value.

Tooling: the post-edit lint reported "parallel golangci-lint is running" (a background lint of
mine held its lock) as a lint failure of the edited file.
