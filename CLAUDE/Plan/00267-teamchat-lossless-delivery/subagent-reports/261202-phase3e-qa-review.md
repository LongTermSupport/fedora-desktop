## QA Review: commit a66594495 (Plan 00267 Task 3.2, the forge retry, design A)

**Verdict**: FIX-BEFORE-MERGE

I found no case where a forge-held item is shown before the forge proves it. There is one real loss path at the recheck, and one recheck path has no test.

1. **should-fix: a held answer that goes stale before its recheck is removed silently, and its own ping is never settled.** `proto/verdict.go:495-498`: an answer ping that is stale becomes `Outcome = Record` before any forge check. "Stale" for an answer verb such as `done` means older than `ack_timeout_s`, default 900 s (`proto/limits.go:34`). The forge hold for that verb lasts up to an hour (`ForgeRetry`, `proto/limits.go:858-870`, because `done` has no answer deadline). So any answer held for more than 15 minutes comes back from `Refetch` as `Record`.
   - `forgeRecheck` returns false for anything that is not Deliver or Drop (`engine/forgehold.go:149`).
   - `rejudgeAll` then calls `rejudge`, which returns `"it no longer passes: "` with an empty reason (`engine/recv.go:330-331`).
   - The item is deleted from pending with only a link.log line (`recv.go:228-238`). There is no ledger entry and no bounce, and the answer never settles its ping.
   - The unproven reference is not shown, so the "never shown before proven" guarantee holds. But the commit message says "a drop goes into the ledger with its bounce", and this path does neither.
   - Fix: decide what a `Record` verdict at the recheck means. Either it settles the answer, or it is a ledgered drop. Then add a test.

2. **should-fix: no test covers the delivery loop's recheck (`prepare`).** All of `TestAProvenRecheckClearsTheHold`, `TestATransientRecheckHoldsAgain` and `TestAFailedRecheckDropsAndBounces` go through `recv` only (`forgehold_test.go`, `recvOnce` calls `wire.OpRecv`). The pushed delivery, which is the common path, has three things nothing tests:
   - `prepare` calls `rejudgeAll` with `map[paths.TeamID]namer{j.id: j.names}` (`deliverloop.go:345`). That map decides `n.verified` and therefore whether a bounce is owed.
   - After `prepare` commits, `deliveryItems` must see the cleared hold.
   - `TestAForgeHeldItemIsRecheckedAtItsTime` only asserts that `lookAt` picks the item to fetch. It never runs `prepare` or `forgeRecheck`.
   - All the engine tests use a fake `Refetch` with a fixed verdict. Nothing connects the real `teamsync.Refetch` (with `Replayed` and `forgeCheck`) to the engine, which is why finding 1 went unseen.

3. **note: memory changes before the commit, but the failure modes are safe.** `forgehold.go:165` writes `h.content[id] = v` and `forgeDrop` deletes from content (`:202`), both before `e.commit`. If the commit fails, the store still holds the old forge hold (only the copy changed), and `known && !p.ForgeHeld()` (`deliverloop.go:241`, `recv.go:404`) forces a refetch. I found no item shown and no item lost. Two costs remain:
   - In `recv`, a failed commit after a "held again" leaves the old `NotBefore` (already in the past), so every later `recv` refetches and spends a forge check from the sender's budget.
   - `rejudgeAll:225` already had the same write-before-commit pattern; this commit did not introduce it.

4. **note: the recheck loop does not spin.**
   - A "held again" verdict always gets `NotBefore` at least now + 30 s, capped at a deadline that is still in the future (`ForgeRetry` returns false once `now >= deadline`).
   - A failed fetch sets `fetchAfter` (`deliverloop.go:339-343`), which `lookAt` respects.
   - One exception: if the ledger refuses the drop, `forgeDrop` pushes the item back by `now + ForgeRetryMinMs` (`forgehold.go:193`) with no deadline. While the ledger keeps refusing, it retries every 30 s with no end and spends a forge check each time. Consider a cap.

5. **note: older ccy versions cannot read a store this version writes.** `state/store.go:478` now accepts `held_why` values `unresolved` and `forge-rate`. A 3.124.291 link meeting one fails `validHold`, the store check at `store.go:872`. So going back from .292 to .291 with any forge-held item pending makes that team's store unreadable. The comment at `store.go:459-462` only promises the other direction (stores written by older links still read). Either say this is accepted or record it in the changelog.

6. **note: the `Refetch` change to `Replayed: true` (`teamsync/verbs.go:490`) affects more than forge-held items.** Every restored item fetched again is now judged as history:
   - a restored human post in main past its age is delivered marked late (`verdict.go:396-400`);
   - a restored agent item past its age is delivered marked late;
   - a restored ping that waits for an answer becomes a Drop with reason `expired`.

   That `expired` drop goes through the common `rejudgeAll` path, which does not ledger or bounce (`recv.go:228-238`), although the reason `expired` implies the sender is told. A forge-held item dropped at its recheck does get ledgered and bounced, so the two paths now disagree. Open decision (b) in `PLAN.md` covers the count only, not the missing bounce.

7. **note: budget and flood holds interact correctly.** `budget.go:36-40` keeps the forge reason and moves the recheck later. `unproven` takes `max(v.NotBefore, at)`, so a rate hold is never shortened. A proven recheck clears `NotBefore`, which is safe because the recheck already happened at or after the latest hold. One cost: a forge-held item uses a delivery-budget slot at sync time even if it is dropped later.

8. **nit: a test name now contradicts its body.** `TestSD5r1FailedChecksAreDropped` (`teamsync/forge_test.go:617`) now asserts that four of its five failed checks are held, not dropped.

9. **nit: the design text in `PLAN.md` disagrees with the build.** `PLAN.md:242` still proposes "the verb's answer timeout" as the deadline under the Decided design. The build uses an hour from the send, or the answer deadline when sooner. The Task 3.2 line states what was built, but the design bullet should be brought in line.

### Checked and clean
- **Shown before proven:** `deliveryItems` (`deliver.go:78`), recv `plan` (`recv.go:400`) and `render` (`recv.go:288`) all exclude forge-held items. `lookAt` waits for `NotBefore` and then forces a refetch.
- **Restart:** a held item in `store.json` waits for its `NotBefore`, then is refetched with empty memory.
- **Version bumps:** `CCY_VERSION` is 3.124.292 with its comment updated; the Dockerfile LABEL and `REQUIRED_CONTAINER_VERSION` are both 2.84.292 and agree.
- **Changelog and plan:** `docs/ccy-changelog.md` has the 3.124.292 entry; Task 3.2 is ticked in `PLAN.md` with its open decisions; the journal records the red runs.
- **Public-repo safety:** I saw no hostnames, usernames, checkout paths or other install details in the diff. The test reference `example-org/repo` is a placeholder.

### Mechanical gates
- `go test -count=1` on proto, member/state, member/teamsync and member/engine at a66594495: all four `ok`.
- Not run, as you instructed: `qa-all` and `qa-changed`.
- Also not run: `plan-qa --sweep` and the `busfailpoints`/`-race` stages.