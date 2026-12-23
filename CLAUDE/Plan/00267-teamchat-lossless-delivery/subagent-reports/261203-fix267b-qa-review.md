## QA Review: Plan 00267 duplicate-line fixes, range 9cc09a111..a50c1cd7a (worktree `/workspace/untracked/wtsmoke`)

**Verdict**: FIX-BEFORE-MERGE

The range has 8 commits. They touch 18 Go files under `src-go/internal/teamchat`, the ccy launcher, the Dockerfile, `docs/ccy-changelog.md`, and the plan's PLAN.md, JOURNAL/ and subagent-reports/.

### Blocking
None.

### Should fix
1. **Fix 03 adds a path where an item is told "bounced" and then delivered anyway. The author saw it, and the plan still marks Fix 03 done.**
   - **Where:** `src-go/internal/teamchat/member/engine/storewrite.go:456-466` (`addItems`) and `writeFitting` (`storewrite.go`, added in a50c1cd7a).
   - **Why it happens:**
     - `writeFitting` writes part of a refused batch and leaves the position unchanged, so the whole batch is fetched again.
     - Inside that part, an agent item that meets a full agent share goes through `overflow()`. It is dropped `rate`, entered in the drop ledger, and its sender is owed a bounced receipt.
     - When the batch is fetched again, `addItems` only skips ids that are in `s.Pending` and `s.Ledger` (lines 457-462). It does not check `s.Dropped`.
     - So if the agent share has room by then, the bounced item is added to pending and delivered. The sender is sent both `bounced` and `delivered` for one event.
   - **Before this range** a refused batch wrote nothing, so this could not happen. It is a regression in a plan about lossless delivery.
   - **Evidence it is known:** `JOURNAL/2026-12-03/030022Z-action-328e39.md` ends with "Known edge, left to the review: an item overflowed `rate` in a written part, then re-fetched … would be added to pending although already bounced".
   - **Plan drift:** `PLAN.md` marks "Fix 03" `[x] ✅` and does not mention this edge. Leaving a known instance unfixed is the owner's decision under Defence Before Fix, not something to leave in a journal.
   - **Fix:** add the ids in `s.Dropped` to the `known` set in `addItems`, so an item already dropped is never added again. Add a test: overflow inside a written part, make room in the share, fetch again, and assert nothing is delivered and no second receipt is owed. Then mark Fix 03 as done only once that is in.

2. **One recovery branch of the new `settleRecorded` is untested, and part of its comment is not true.**
   - **Where:** `src-go/internal/teamchat/member/engine/recv.go` (`settleRecorded`, added in ea4a5fdf8).
   - **What the comment claims:** a refused receipt "keeps the item to ForgeRetryEveryMs on, for its next re-fetch". The code sets `NotBefore = wall + ForgeRetryEveryMs`.
   - **What actually happens:** `plan()` at `recv.go:92` only skips an item that is not due yet when `it.ForgeUntil != 0`. A restored answer has `ForgeUntil == 0`, so the `NotBefore` set here does not stop it being picked again on every recv. The back-off holds only for forge-held items.
   - **Untested:** `TestARejudgedRecordedAnswerIsSettled` (`forgehold_test.go`) never fills the owed queue. The only tests that use `fullOwed` are `owe_test.go:175` and `:206` and `forgehold_test.go:100`, and none of them reaches `settleRecorded`. So the refused-receipt branch never runs in a test.
   - **Fix:** either widen the skip in `plan()` to any item with `NotBefore > wall` that already has a verdict, or correct the comment. Either way, add a test with a full owed queue for the "restored" case.

3. **A debugging line was committed in a test.**
   - **Where:** `src-go/internal/teamchat/member/engine/owe_test.go:177`
   - **What:** `t.Logf("DEBUG loaded %+v %+v", w.store(ops).Pending, w.store(ops).Missed)`, added in 1ba4f83b1 to `TestARefusedDeliveredReceiptLeavesTheAckUnsettled`. It is leftover debugging. Remove it.

### Nits
4. **A test's doc comment is now attached to the wrong function** (`serve_test.go:435-439`).
   - The comment "Plan 00267 C4's bound: a held agent item that finds pending's agent share full bounces rate…" belongs to `TestAHeldItemPastTheAgentShareBouncesRate`.
   - New code was inserted under it, so it now runs straight into the `// agentShareFull is …` comment. Go reads both as the doc for `agentShareFull`, and the test is left with no doc.
   - Move the C4 comment back above `TestAHeldItemPastTheAgentShareBouncesRate`.

5. **Two parts of `settleRecorded` are misleading** (`recv.go`).
   - Its log lines always say "restored item %s …". `rejudgeAll` also sends forge-held answers to it (the test's "forge-held" case), so the log calls those "restored" too.
   - The `c.drop(h, id, "")` error branch can never run: `copies.drop` with an empty reason only returns `false, nil` or `true, nil` (`recv.go:309-329`). Remove the branch or note why it is there.

6. **A ping dropped by the delivery budget has already used a slot in the receive flood window.**
   - `Judge.agent` reserves the slot with `Flood.ReserveBy` (`proto/verdict.go`, 05a056d68).
   - `sess.take` then calls `admitted` (`teamsync/session.go:952`), which can refuse it under the budget and turn it into a drop. The flood slot stays recorded.
   - So the claim in `admit`'s comment that a refusal is "recorded nowhere" is true of the budget window only. This is not a loss, but either word it precisely or release the slot.

### Checked and clean
- **Version bumps:**
  - Every commit that touches Go code baked into the image bumps `CCY_VERSION`, `REQUIRED_CONTAINER_VERSION` and the Dockerfile `claude-yolo-version` LABEL in step: .370, .371, .372, .373, .374, .375, .376.
  - 87e9a5fa1 is plan-only and correctly bumps nothing.
  - At the tip all three values agree (3.124.376 / 2.84.376).
  - The changelog's top entry is 3.124.376. It describes all nine fixes in one entry, which is acceptable.
- **Placement:** all logic stays in the packages that own it (`proto` for limits and verdicts, `teamsync` for the budget, `engine` for store writes). Exporting `state.Reserved` is justified: `addItems` uses it.
- **Public-repo safety:** I scanned every added line for home paths, `/workspace`, email addresses, private IPs and hostnames. The only match was ccy command names in the `CCY_VERSION` comment, which is not a leak. The plan reports use no install-specific names.
- **Comment rules:** no changelog narrative in the Go comments beyond the existing "Plan 00267 finding #N" references, which the package already uses.
- **Verification of the other fixes:**
  - The ReserveBy and HoldBy tests check both the refusal and that nothing is recorded (Count before and after).
  - The budget tests check the bounce's ID and reason.
  - The redaction tests cover both the handed and the missed cases.
  - The journal records each test failing before its fix, and a mutation check (the bound widened a thousandfold makes the test fail).
- **Plan state:** the plan files were updated within the range (PLAN.md, two journal entries, the handoff and the findings report). There are no untracked plan folders, and `git status` in the worktree is clean. Fix-commit 01 and the earlier ones are recorded in the handoff table. The exception is the Fix 03 edge in Should-fix 1.

### Mechanical gates
- **qa-all.bash:** not run, at the caller's instruction (sub-agent; the full suite is the coordinator's).
- **Targeted tests:** `go test` over `internal/teamchat/member/engine`, `member/teamsync`, `proto` and `member/state` in the worktree exited 0. go-qa's lint and coverage stages were not run.
- **plan-qa --sweep** (run in the worktree): no findings for 00267. Its 3 block findings are in other plans (00244, 00238, and README retention) and outside this range.
- **syntax-check:** not applicable; no playbooks changed.
- **qa-helper-tests and extension ESLint:** not needed; the diff touches no `helpers/`, `tests/helpers/` or `extensions/` files.