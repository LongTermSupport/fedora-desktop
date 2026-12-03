## QA Review: Plan 00265, commits 95e3724c0..9b6c46de3 (R94 page caps, R87 notes)

**Verdict: BLOCK**

### Blocking

1. **A busy main room now stops a member's team from starting, and it never recovers.** `src-go/internal/teamchat/member/ends/ends.go:121-124`
   - `Close` (EN3), for an `attempted` previous end, calls `notice.LatestOwn` and returns any error.
   - After this change, `LatestOwn` returns `ErrPageCap` (`notice.go:178`) when main holds more than 1000 events since `prev.StartedMS`.
   - `sess.ends` passes that error up (`session.go:433-435`). `stopCode` does not recognise it, so `teamsync.go:266` backs off and retries without end.
   - The retry can never succeed. Events since the previous run's start only grow, and `BeginRun` is never reached, so the team never syncs or delivers.
   - Before this change, `Close` re-sent the goodbye under its recorded txn. Now one long run in a busy team takes that member offline.
   - The register's R94 sweep and its tests cover `notice.Disconnected` and `ReadReceipts` only. No test covers `Close` with an attempted end at the cap: `TestCloseAnAttemptedEnd` has no cap case.
   - Fix: handle `ErrPageCap` in `Close`: log it and let the run begin. Add a red test using the `pager` fake. `Back` (`ends.go:144`) only logs "back not posted", which is acceptable, but it should be named in the register too.

### Should fix

2. **SPEC-n3 EN3 still says a busy room gets a goodbye.** `CLAUDE/Plan/00209-agent-bus-v2-in-go/SPEC-n3.md:728-731`
   - At the cap, the host and the link now post nothing. Only NT2 in SPEC-n2e was amended.
   - Amend EN3, and n3c-D19, to match whatever fix 1 decides.
3. **A busy reports room now hides every receipt, not just the oldest.** `heard.go:79` with `engine/receipts.go:76`
   - `since` is the oldest open send, looked back over up to `openReadMS` (1 hour). If the reports room has more than 1000 events in that window, every read fails, so no receipt is heard and `sent` fails (`sentstatus.go:144`).
   - It recovers when the oldest open send ages out of that window, so it is bounded.
   - Record it next to the coordinator's decision so the owner sees what it costs.
4. **Plan 00209's spec changed with no journal entry.** Add an entry with `mkplan.bash --journal 00209`.

### Nits

5. The register says the notify writer "can reuse" `conversation.sessionSeats`. That function is unexported (`internal/conversation/seatrecord.go:572`), so using it means exporting or moving it.

### Checked and clean

- Version bumps: `CCY_VERSION` 3.124.458, Dockerfile LABEL and `REQUIRED_CONTAINER_VERSION` 2.84.458, changelog entry matches.
- R87 code claims: `paths.Store.Control`, `DesiredFile`, `SeatStore`, `StateHome`, `keeper/seats.go` `onWatch`, `KindDesired`, `trustedRead` and `memberReq` all exist as described.
- Tests call the real code. Repeated logging: the refusal text is the same on each failure, so `readHeard` logs it once.
- No public-repo leaks or jargon found.

### Mechanical gates

- qa-all / qa-changed not run, as instructed. go test of `notice` and `ends` passed, neither covering fix 1.
