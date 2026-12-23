## QA Review: Plan 00266, merge of origin/F44 6bbab2fb8 (94f53ae91) and the ruling commit cf2409936

**Verdict**: FIX-BEFORE-MERGE

No blocking findings. The versions and changelog are right. Two documents were not updated with the merge, and one known gap is not logged anywhere a later seat will see it.

### Should fix
1. **The PLAN.md status line describes the previous merge.** `CLAUDE/Plan/00266-seat-restart-after-reboot/PLAN.md:3` still says "B.8 built … (ccy 3.124.503, container 2.84.503, merged with F44 4bc89fc78)". The branch is now 3.124.518 / 2.84.518, merged with 6bbab2fb8. Neither 94f53ae91 nor cf2409936 touches PLAN.md (checked with `git show --stat`). The merge also replaced B.4's record design with "one record, one writer, one reader", and PLAN.md does not say so. This breaks the Plan Commit Rule. Fix: update the status line and add the B.4/#444 merge note under Task B.1/B.4.

2. **The usage text for `seats conversation` is stale.** `src-go/internal/teams/usage.txt:357-369` describes it as ccy-only:
   - "the one a plain `ccy --teams <list>` resumes"
   - "--set … whose transcript must be in this checkout"

   After the merge, `RepairLauncher` (`seatrecord.go:540`) looks under both launchers, and a cc transcript lives in the host's Claude home, not the checkout. The usage text also never mentions the `other-launcher` refusal or the ambiguous refusal for mixed launchers. `docs/ccy.md` (around line 1373) was updated for this; usage.txt was not. Fix: reword it to match docs/ccy.md.

3. **A known gap is recorded only in the journal.** `JOURNAL/2026-12-03/084903Z-decision-8c6724.md` ends with "Left as known: bySeats … a cc record run in a subdirectory would not find its seats by the restore". `grep subdirectory PLAN.md` finds nothing, and no issue is named. The Dogfood rule requires a known fault to be logged as an issue or a plan item. Fix: add an open item to PLAN.md or file an issue.

4. **A repair can disagree with the record it writes, for cc.** `RepairLauncher` calls `TranscriptOf(launcher, checkout, …)` with the unresolved working directory and the checkout's top (`seatrecord.go:544-560`). `RecordSeatsOf(cc, …)` then writes `Dir` as `hostDir(checkout, checkout)`, which is the top with links resolved (`seatrecord.go:161-168`).
   - **Symlinked checkout path:** the repair checks the transcript under one folder name, and the later launch reads under another.
   - **Seat whose record names a subdirectory:** `--set` checks the top's transcript and overwrites the record's `Dir` with the top. A cc run in that subdirectory is then refused as being in another directory.

   Fix: resolve through `hostDir` before `TranscriptOf` for cc, and use the record's `Dir` when the seats already have a cc record.

### Nits
- `readSeatRecord` refuses a record that names both a kind and a launcher (`seatrecord.go:146`), but no test covers it. The refusal table in `seatrecord_test.go:526-535`, and its comment at 524-525, still use only the legacy `"kind"` form.
- The changelog at `docs/ccy-changelog.md:33-34` says cc-run "keeps claude's own exit status when the record cannot be written". When claude exits 0, a failed sync turns that into a failure: the code does this (`ccrun.go:322-331`), `docs/agent-bus.md:876-878` says so, and `TestCCRunReturnsClaudesStatusAndSaysAFailedSync` pins it. The changelog line should say it too.

### Checked and clean
- **Versions:** CCY_VERSION is 3.124.518, and REQUIRED_CONTAINER_VERSION and the Dockerfile LABEL are both 2.84.518. All are above F44's 3.124.517 / 2.84.517, and the launcher comment is updated.
- **Changelog:** a heading diff against origin/F44 shows only additions, so every F44 entry is kept. The branch's 3.124.502/503 and 492-496 entries are kept. The 3.124.518 entry is on top.
- **Names in code and docs:** the old names (`ForHostSeats`, `SyncHostSession`, `RecordSeats(`) are gone from code; only historical plan text keeps them. `ForSeatsIn`, `SyncSessionIn`, `CaseOtherLauncher` and `CaseAmbiguous` match what REGISTER.md:2460-2463 and the journal claim. The `"kind":"cc"` record is still read (`seatrecord.go:146-152`) and has a test (`TestAKindCCRecordIsReadAsAHostSeat`).
- **The ruling commit:** cf2409936 changed only the expected cases in the tests. The code already gave those cases (`fromSeatRecords`: mixed launchers give `CaseAmbiguous`, a record of the other launcher gives `CaseOtherLauncher`).
- **GoProjectRules.md:** the only lines removed are table rows that were re-aligned. 84 rule sections match the 84 rules in `All()`. The table has 83 rows because `project_secret_scrollback` has no row, and that gap already exists on F44.
- **Install-specific names:** a scan of the added lines in the docs, plans, journal and rules found none; only placeholders appear.

### Mechanical gates
- qa-all.bash, plan-qa --sweep and syntax-check: not run. Full QA is barred in a sub-agent (R-SUBAGENT-FULL-QA), and no playbook changed.
- `go test ./internal/conversation/ ./internal/teams/teamchatlaunch/`: pass.
- `go test ./rules/ -run 'TestAllIsValid|TestTranscriptLauncher|TestClaudeStart'` in `src-go/qa`: pass (84 rules).