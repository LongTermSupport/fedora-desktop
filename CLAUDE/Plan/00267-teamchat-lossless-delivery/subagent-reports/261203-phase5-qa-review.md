## QA review: Plan 00267 Phase 5 (Tasks 5.1, 5.2, 5.3), a9c342baf..29665564e

**Verdict: PASS WITH NITS. Two should-fix items need work before Phase 6 relies on this code.** No blockers.

### Blocking
None.

### Should fix

1. **`status <id>` refuses an own send in a multi-team session unless `--team` is given.** `engine/sendstate.go:23` resolves the team through `e.single(ctx, a.Team, *a.ID)`. That calls `knows()` (`engine/serve.go`), which only looks in Ledger, Pending and Drops. A member's own sends are in none of these, so with two teams held the lookup always falls through to the "ambiguous team" error. The test accepts this as intended (`engine/sendstate_test.go`, `"unknown id"` → ExitUsage). PLAN.md Task 5.1 says "the own send by id", and the skill line (`kit/skill.txt`, `teamchat status '<id>'`) does not mention `--team`.
   **Fix:** when no team knows the id, ask each held team's `SendStates` (the `GetEvent` in `ownSends` already returns not-found or not-own). Or check the own-sends resolver (`RecordOwnSend`) first. Otherwise, at least make the skill line say `--team` is needed when the session holds more than one team.

2. **`help status` defines the `dropped` count more broadly than the code counts it.** `cli/verbs.go:468` says the count covers drops "(… a limit past its hold, stale, gone, redacted); each is listed … by teamchat dropped". But `team.Counts` is a judge-time batch counter (`team/team.go:142-164`). PLAN.md says losses after the judge (gone, redacted, render, rejudge, forge recheck) are not counted (PLAN.md:295-297, Phase 3 (b); Phase 4 open decision at :317-321). "Each is listed" is also not true once the ledger cap is hit: only the newest 256 drops that owe no bounce are kept, and withheld bounces are named in link.log only (PLAN.md:267-270). This was the R71 text meant to define every count, so it should be accurate.
   **Fix:** define `dropped` as "events addressed to this member that its judgement dropped". Say that losses after delivery and recheck drops appear in `teamchat dropped` but not in the count. Drop "each is listed", or qualify it with the ledger cap.

3. **The send-state `kit` is worked out without using the kits the link already holds.** `teamsync/sendstate.go:122` and `:144` take the kit only from receipts in the reports room's last 100 events. The team goroutine's `t.kits` (`kits.go`) is not consulted. So an agent the link has judged recently, which has posted no receipt within the page, shows `unconfirmable` with `kit: null`, while its member record in the same status shows the kit. The two records contradict each other, and the help's "never seen with a kit that sends receipts" is wrong for that agent.
   **Fix:** merge `t.kits` into `seen.kits` in `sendStates`, keeping only kit levels that send receipts, and add one test where the kit is known but no receipt is in the page.

4. **The `--redeliver` test does not cover what Task 5.2 claims.** `engine/dropped_test.go` `TestRedeliverPutsADropBackPending` runs against `fakeTeam.Refetch`, which returns canned verdicts. It checks only the store change. Not covered:
   - that the redelivered item is delivered and owes a `delivered` receipt that supersedes the bounce (Task 5.2: "its proof owes the delivered receipt");
   - the ping branch (`p.Verb`);
   - the relay branch (`RelayedBy`/`Q`);
   - redelivering a drop whose bounce is still `owed` (evID(1) is only used for the gone case).

   I checked that the supersede logic is sound: the bounce's `AtMS` is the drop time (`state/store.go:820`), and `OutgoingPosted` tolerates a drop that has left the ledger (`state/store.go:864-870`). But nothing tests it.
   **Fix:** add an engine test that redelivers a drop with bounce `owed`, proves the delivery, and asserts the Outgoing queue holds both the bounce and a later `delivered` receipt. Add one ping case.

### Nits

5. **The verb description leaves out `recorded`.** `cli/verbs.go:286` (`Does`) says "--all-open, each own recent send not yet delivered or bounced everywhere". The code (`teamsync/sendstate.go` `open()`) and the help notes also treat `recorded` as closed. Add "or recorded".
6. **Kit tracking includes probes, but probe receipts are ignored.** `teamsync/kits.go` records kits for `SenderProbe`, while `receiptsTo` (`sendstate.go:115`) drops receipts from probes. Make the two agree, or add a one-line comment explaining why probes are counted in one and not the other.

### Checked and clean
- **Tasks match the code:** the wire op `status.sent` (60 s) and `dropped` (30 s); both-or-neither refused in the client and the engine; send states from the latest receipt per (send, sender) by `at`; `--all-open` across held teams or `--team`; the `Redelivered` flag bypasses the floor in `rejudge` (`recv.go:360`), with its own test; drops added to `knows()`; the drop leaves the ledger and enters pending in one `change` write.
- **Tests hit the real code path:** `teamsync/sendstate_test.go` and `kits_test.go` run the real `Team` against the fake homeserver (`w.receipt`, `w.agentText`), not a stub. The `itemKind` test was moved to `records.TestItemOf` and kept, not deleted.
- **Fail-fast:** every error is returned. The redeliver failure is logged and returned. `receiptArgs` treats a `--since` parse failure as internal. No error is swallowed.
- **Version bumps:** both code commits bump. At 29665564e the Dockerfile LABEL is `2.84.340` and `REQUIRED_CONTAINER_VERSION` is `2.84.340` (they agree), `CCY_VERSION` is `3.124.340`, and `docs/ccy-changelog.md` has entries for 330 and 340.
- **Skill copies:** `kit/skill.txt` and the plugin `SKILL.md` are byte-identical (`diff` exit 0).
- **Plan drift:** tasks 5.1-5.3 are ticked with a matching description; the open decisions (Phase 5) record the one-page limit, the in-memory-only kit and the skill size cap; the handoff and journal entries are committed.
- **Public-repo safety:** grepping the added lines for home paths, emails, private IPs and container names found only false positives.

### Mechanical gates
- `qa-all.bash`, `plan-qa --sweep`, `go test`: **not run**. You said not to run full suites, and the worktree is mid-merge of origin/F44, so its working tree is not 29665564e. Run `go test ./internal/teamchat/member/...` at 29665564e once the merge is settled.
- `ansible-playbook --syntax-check`: not applicable, no playbook changed.

**Verdict:** sound and well-tested on the main paths. Fix 1-4 (multi-team `status <id>`, the `dropped` count's help definition, the send-state kit source, redeliver receipt coverage) before Phase 6 builds on them.