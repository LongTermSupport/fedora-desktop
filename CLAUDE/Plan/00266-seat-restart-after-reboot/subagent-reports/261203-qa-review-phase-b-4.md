## QA Review: Plan 00266, range dc38de486..f40849da3 (commits 69f064e2f, f40849da3)

**Verdict**: FIX-BEFORE-MERGE

Nothing blocks the merge. Two defects in the new code paths and some gaps in verification and process need fixing first.

### Should fix

1. **`seats conversation` still assumes ccy when a cc seat has no seat record, and the comment that justifies it is wrong.** `src-go/internal/teams/seatconversation.go:601-605`

   - When no seat record exists, the query sets the launcher to `membership.KindCcy`. The comment says "a host cc session's end always writes its seats' records".
   - That only holds when cc-run reaches its own end. A cc seat record is written in only two places: `teamchatlaunch/ccrun.go:308` (`syncSeats`, after `Foreground` returns) and `--set` (`seatconversation.go:88`). Nothing writes one at launch: the only launch-time writers are in `seatresume.go:212,278`, and both are ccy.
   - So a cc session killed before its end (SIGKILL, a crash, power loss) leaves no cc seat record. This plan exists for the restart after a reboot. In that case `seats conversation <team>` reads ccy's session records and its refusal names `ccy --teams`. That is finding 5's defect again, and `TestSeatConversationAnswersForACCSeat` cannot catch it because it plants a cc seat record first.
   - **Fix:** when `SeatsLauncher` returns "", ask both launchers the way `RepairLauncher` does: answer from the one launcher that finds the seats, and refuse when both do. Add a test with a cc session record and no seat record. Delete the comment.

2. **The class that finding 1 fixed came back in the next commit: restore and the seat sweep judge seats differently.** `src-go/internal/sessions/recordcheck.go:30` against `src-go/internal/teams/seatsweep/stranded.go:47-81`

   - Journal 055132Z item 1 says the fix for "two judges of one record that ask different questions" is one shared function, so checkout and token moved to `registry`.
   - f40849da3 then added a third question, `seatsRefusal`, as a method in `sessions`. `seatsweep.RestoreRefusal` does not ask it.
   - A record that restore refuses as `seat-not-declared` or `seat-wrong-kind` therefore does not count as a refusal for the sweep, so the sweep keeps that record's seat even though restore will never start it.
   - **Fix:** move the seat judgement into a shared package (it needs only the record, the pool reader and the team status), call it from both judges, and add a row to `TestRestoreRefusalIsOnlyADefiniteRefusal`. If the sweep can never reach this case, record why in the journal instead.

3. **The B.2 seats test covers 4 of the 7 refusal paths, and the cc host-seat success case is never tested.** `src-go/internal/sessions/seatcheck_test.go:15-44` against `seatcheck.go`

   - Untested:
     - `:31` and `:40`: the pool or the status could not be read.
     - `:90-95`: a teamchat team that has a status record but no pool seat in this checkout (`"this checkout has no seat of team"`). This is the only thing that separates it from the "agent-bus team, not judged" pass, so a team that should be refused is reported the same as one that is skipped.
     - `:119-121`: a team named alone whose pool holds only the other kind.
   - Every cc row in the test is a refusal (`cc-pod`). Nothing shows a cc record on a host seat being RESTORABLE.
   - grep finds none of these sentences in any `internal/sessions/*_test.go`.
   - **Fix:** add these rows: a team with a status record but no pool seat, `cc --teams alpha` (team alone) against a pool with podman seats only, `cc-good` `2@alpha --bus` RESTORABLE, and an unreadable seat store.

4. **When a seat cannot be judged, `--check` still reports `seat-not-declared`.** `src-go/internal/sessions/seatcheck.go:31,40`

   - A read error refuses the record (fail-safe, good), but the reason code says the seat is missing, and `docs/ccy.md:566` documents `seat-not-declared` only as "a seat the pool does not have".
   - Anything that reads `restore --check` output cannot tell a missing seat from an unreadable store.
   - **Fix:** use a distinct reason (for example `seat-unjudged`) and document it, or at least state the case under `seat-not-declared` in docs/ccy.md.

5. **Defence Before Fix: findings 5 and 7 (journal items 5 and 6) have no detector and no statement that none is possible.** `CLAUDE/Plan/00266-seat-restart-after-reboot/JOURNAL/2026-12-03/055132Z-action-b7e035.md` items 5 and 6

   - Items 1, 2 and 4 each say whether a detector exists.
   - Item 5 (`LaunchFile` accepted a path as a token) and item 6 (`cc-run` replaced claude's exit status with the sync's) only say "Red: …".
   - The HARD RULE requires either a rule or the statement "a class no detector can express".
   - **Fix:** a journal entry stating each one's class and its detector or the reason there is none. "Wrapper exit status overwritten by teardown" may be expressible as an analyzer.

6. **The tooling faults met were not logged, the workarounds were used anyway, and there is a flaky test with no explanation.** `CLAUDE/Plan/00266-seat-restart-after-reboot/subagent-reports/261203-handoff-phase-b-4.md:29-40`

   - The handoff lists six faults, says "none was filed", and records workarounds already used: `--allow-parallel-runners`, `gofmt -w -r`, and a Python edit that bypassed the content guards.
   - It also records `TestRestoreRefusesAHostCCRecordWhoseClaudeConfigIsUnapproved` failing once, "Not explained".
   - The Dogfood rule allows a workaround only once the fault is logged, and a seat that cannot file passes the fault to the coordinator, who logs it.
   - **Fix (coordinator):** file an issue for each of the six faults and the flaky test before this plan's Phase B is closed.

7. **Docs drift: the user docs for seat conversations still describe ccy only.** `docs/ccy.md:1349-1358`

   - `seats conversation` now answers for host cc seats, and `--set` on seats with no record picks the launcher whose transcript holds the conversation (refused when both do). Only the changelog says so.
   - `docs/agent-bus.md:865-877` (the cc-on-teamchat section) does not mention that `cc-run` now exits with claude's status and fails a clean claude run whose sync failed.
   - **Fix:** one sentence in each.

### Nits

- `src-go/internal/sessions/recordcheck.go:8-16`: the doc comment still lists only checkout and token, but the function now ends in `seatsRefusal`.
- `src-go/internal/sessions/recordcheck.go:26-28`: this throws away `TokenNameRefusal`'s specific reason and prints `tokens.ErrBadName`. The sweep (`stranded.go:61-62`) prints the specific reason, so the two judges word the same refusal differently.
- `src-go/internal/sessions/seatcheck.go:100-103`: a pool seat name that does not parse as a handle is silently skipped. If all of them fail to parse, the result is a confident `seat-not-declared` with an empty "(it has: )", or `seat-wrong-kind` for a team named alone.
- `CLAUDE/Plan/00266-seat-restart-after-reboot/JOURNAL/2026-12-03/055551Z-action-05a29d.md:5`: "Seen in passing, not changed". If a team-alone teamchat record restoring only by its mark is a defect, log it. If not, say why.
- `CLAUDE/Plan/00266-seat-restart-after-reboot/subagent-reports/261203-handoff-phase-b-4.md:3-4`: "Image range ccy 3.124.427-3.124.439, container 2.84.427-2.84.439" reads as a contradiction of "container stays 2.84.402". Say it is a reserved number range, or drop it.

### Checked and clean

- **Version bump and changelog:** `CCY_VERSION` goes 426 → 427 (69f064e2f) → 428 (f40849da3), and the launcher comment is updated. `docs/ccy-changelog.md` has entries for both 3.124.427 and 3.124.428. None of the changed packages are in `files/var/local/claude-yolo/image-source-paths` (grep found none), so leaving the container at 2.84.402 is correct.
- **Rule catalogue:** `project_transcript_launcher` has its second shape in both the catalogue row and the detail section of `CLAUDE/GoProjectRules.md`, with red evidence on a fixture and on the real tree. The new fixture packages are included in `TestTranscriptLauncher` (`fix/internal/conversation`, `fix/internal/sessions`), and `go test ./rules/ -run TestTranscriptLauncher` passes. Its "Not caught" list names the returned-constant shape.
- **Refactor faithfulness:** `registry.RecordedToken` cuts at `--` with `slices.Index`, the same as `sessions.ownArgs` (`restore.go:317-322`). `h.Type == kind` matches `seatchoice.KindOf`, which returns `h.Type`.
- **cc-run exit status:** the logic matches the coordinator's decision, and the test covers claude exiting 78 and 0 with a failed sync.
- **Plan state:** B.2 and its subtasks are ticked, with the version numbers, and the Status line is updated. Journal entries were written through mkplan (the stamped names agree). No untracked plan directory: the worktree is clean.
- **Public-repo safety:** grepping the added lines for home paths, emails, private IPs and worktree names found nothing. Commit trailers are correct and use no closing keywords.
- **Naming:** `CheckoutRefusal`, `TokenNameRefusal`, `RepairLauncher`, `seatsRefusal` and `ForSeatsOf` each say what they do.
- **Not triggered by this diff:** no playbook, helper, extension, interactive script or Ansible change, so the playbook syntax check, helper tests and ESLint gates do not apply.

### Mechanical gates

- **qa-all.bash:** not run. It is a full-suite run, which a sub-agent is denied (R-SUBAGENT-FULL-QA), so the coordinator must run it or rely on CI on the merge commit.
- **Targeted Go tests:** all pass: `go test` over `internal/registry`, `internal/sessions`, `internal/conversation`, `internal/teams`, `teams/seatsweep`, `teams/teamchatlaunch` and `teams/seats`, plus `qa/rules` `TestTranscriptLauncher`.
- **plan-qa --sweep:** no finding for 00266. It exits 1 on two existing block findings in other plans (00244's status token, 00238's header against its body), which this range did not cause.
- **syntax-check:** not applicable; no playbooks changed.
