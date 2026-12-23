STOPPING BECAUSE: the review is finished and the verdict is below. I did not write this file in the plan's `subagent-reports/` (the lead copied it here). My reviewer rules forbid any write, heredocs included, so the full report follows here. Copy it to that path if you want it on file.

**Verdict: FIX-BEFORE-MERGE**

- **MAJOR** `src-go/internal/teamchat/proto/bounce.go:61-64`: a member bounces a human post only if the post @-mentions it. The judge (`proto/verdict.go:407-410`) also counts `@room`, a reply to this member, a thread it started and an edit of an addressed message.
- **MAJOR** `src-go/internal/teamchat/member/engine/deliverloop.go:459-472`: nothing tests that `handTo` refuses a delivery, yet `PLAN.md` marks Task 2.3 ✅ and claims it.

## QA Review: Plan 00267 Phase 2 (staged diff in a worktree)

### Should fix

1. **Some addressed human posts are lost without a bounce.** `Bouncer.addressed` (`proto/bounce.go:61-64`) treats a human post as addressed only if it @-mentions this member, or if it is `@room` and this member is the coordinator.

   - **Stale drops:** a `stale` drop (row 20) only happens after `humanAddressed` has passed. So when a reply, thread, edit or `@room` post goes stale on a worker, that worker owes the bounce but does not send it.
   - **`@room`:** only the coordinator bounces, and it only does so when its own verdict is a Drop. If any worker drops an `@room` post (stale, or `human_text` off), nobody tells the human.
   - **Tests:** `proto/bounce_test.go` has no `@room`, reply, thread or edit case.
   - **Fix:** have the verdict carry the judge's own "addressed" answer, or give `Bouncer` the `Lookup`, and add table cases for each form.

2. **The delivery refusal is claimed but not shown.** No test covers `handTo` refusing a delivery (`deliverloop.go:459-472`), and the journal admits it. `handTo` works on a plain `*state.Store`, so a test with a full receipt queue is a few lines.

   - Likewise, `TestAProofNeverLosesItsReadReceipt` calls `prove` and `findLate` directly. Nothing shows that `settleProof` refuses the write and retries.

3. **`ReceiptRoom` counts too many receipts as owed** (`state/store.go:696-705`). It counts every HUMAN item with `Handed != nil`, which includes items `recv` handed out (`engine/recv.go:258`).

   - Only `prove` and `findLate` queue an `m.read` receipt (`proof.go:506` is the only `AddReceipt` caller), so `recv` items never need one.
   - `handTo` also asks even when `humanCount == 0`. A backlog of read receipts can therefore block socket deliveries of agent-only items.
   - **Fix:** skip the check when `n == 0`, and count only items handed to an awaiting nonce or watched as missed.

4. **The plan describes the stall wrongly.** `PLAN.md`'s open decision and Task 2.1 say a ledger full of owed bounces stalls the sync. In fact `capOutgoing` (128) is below `capDrops` (256), and every owed drop needs a queued receipt. So `AddOutgoing` stalls the batch at 128 owed. The `drops` "full" error (`AddDrop`) cannot be reached in production; `engine/bounces_test.go:12` says as much. Correct the plan text.

### Nits

5. **One bad proof undoes a whole round** (`proof.go:393-415`). If `prove` or `findLate` errors, the round's write is refused, which also rolls back `declareMissing` and the expiry of watched missed entries for unrelated entries. The reservation in item 3 mostly prevents this.
6. **A forgotten drop can be bounced twice.** Once a settled drop leaves the ledger, a replay re-judges its event and bounces it again (`storewrite.go:330` skips only ledgered ids). The fixed transaction id only stops the duplicate while the same access token is in use.
7. **Interim bounces are not recorded.** `rate`, `forge-rate` and `unresolved` are in `DropReasons`, so until Phase 3 they are bounced at once rather than held. The plan does not say so.

### Checked and clean

- **Store compatibility:** `omitempty` keys, an empty list present in the file is refused on read, and a store with neither list writes neither key (`TestDropLedgerRoundTrips`).
- **Store rules:** `checkDrops` holds every owed bounce queued and refuses a receipt held twice. The 4.25 MiB file cap matches the sum of the list caps.
- **Who never bounces:** outsiders, the admin, receipts and own events all return no bounce, with table cases. No bounce is sent without a valid event id.
- **Durability:** a full receipts or outgoing queue refuses loudly and never drops. The refused batch is rolled back whole (test confirms). An owed receipt is retried on every failure but a refused token.
- **src-go rules:** no `_ =` on errors, no wall clock or `time.Sleep` in the new tests (fake clock). Every changed package builds.
- **Public-repo hygiene:** a grep of the diff for home paths, IPs and email-like ids found nothing. Test ids are synthetic.
- **Plan and journal:** they match the code, apart from items 2 and 4.

### Mechanical gates

- **`go test`** over proto, member/state, member/engine, member/teamsync, member/team and member/wiring: pass (exit 0).
- **`go vet ./internal/teamchat/...`:** pass.
- **`qa-all.bash`:** not run. Sub-agents may not run full QA, and the Go gate cannot run on arm64 (issue #426).
- **`plan-qa --sweep`:** the worktree has no daemon binary (exit 127). Run from the main checkout it sweeps that checkout, which never sees the staged plan. So plan-qa did not check this diff; that is a tooling gap to log.
