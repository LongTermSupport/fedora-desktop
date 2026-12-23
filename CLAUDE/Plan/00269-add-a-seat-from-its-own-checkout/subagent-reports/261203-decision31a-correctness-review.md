# Decision 3.1-a: correctness review (db057f5bd)

A general-purpose sub-agent reviewed the diff range effd39184..db057f5bd. It was not given the
author's conclusions.

It found no definite bug. `go vet` and `go test` pass on the changed packages. The field reaches
every place it should.

Doubtful findings and how each was resolved:

1. **Older binaries reject the new status record.** `status.Decode` requires a record to
   re-encode exactly as it was read, so a binary built before this change refuses a record that
   carries `last_active_ms`. Its readers (the board, `system`, `element`, the admin wire) and the
   health tick are host binaries built from one checkout by the same deploy. Recorded as a
   rollout note in PLAN.md. No change.
2. **An older host rejects a new child's view.** The child is the same `teamchat-admin` binary,
   re-executed, so the two cannot differ in version. No change.
3. **A broken `status.json` now stops `member list` and so `seat add`.** This is intended (fail
   fast): a time that is not known is never shown as none. The SPEC says so (S29). No change.
4. **Disabled presence fails the whole view.** The team's homeserver config sets the presence
   timers, presence is on by default, and `status` already reads each member's presence (Plan
   00265 R14). Not a live path. No change.
5. **One test check is weaker than it looks.** Fixed: the record now says seat 2 is enrolled
   while the roster has it parked, so the test pins that the roster decides.
6. **The view test leans on a one-shot fault.** Fixed: the fault now matches only the worker's
   presence path.
