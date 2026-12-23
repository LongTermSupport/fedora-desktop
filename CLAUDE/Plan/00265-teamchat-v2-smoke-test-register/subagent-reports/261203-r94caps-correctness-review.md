# R94 page caps: correctness review of 95e3724c0..9b6c46de3

Read-only review of commits d075d2712 (R94: the receipts read and LatestOwn refuse at their page
caps) and 9b6c46de3 (R87 register text). The tests of the touched packages pass at 9b6c46de3
(`go test -p 2 -count=1` over `notice`, `member/teamsync` and `member/ends`: all ok).

## The readers themselves: correct

- `ReadReceipts` (`member/teamsync/heard.go:53-79`) and `LatestOwn` (`notice/notice.go:157-178`)
  return normally when the last allowed page (page 10) holds an event older than the bound, or
  has no end token. They refuse only when the tenth page has an end token and no older event.
  An empty tenth page with an end token also refuses, which is right because the read could not
  see past it.
- An unparseable event (`ReadReceipts`) or an event with no sender or time (`lifecycle` !ok) is
  skipped and never treated as older. This is the same as before the change.
- The new `return out, nil` inside the loop reverses `out` the same way the old code did after
  the loop. Ordering is unchanged.
- `Disconnected` maps `ErrPageCap` to `Outcome{Why: whyPageCap}` before `judged`. Without that
  mapping, `judged` would have turned this non-matrix error into a transient error. The order is
  correct.

The defects are in what the callers do with the new refusal.

## Findings

### 1. HIGH: EN3 `Close` now fails the whole team session forever when the previous run's end is `attempted` and main is busy

- **Where:** `member/ends/ends.go:121-124` and `member/teamsync/session.go:433-435`, retried by
  `member/teamsync/teamsync.go:267-270` (`backoff`).
- **Evidence:** `Close` on a run with `ended.State == attempted` calls
  `notice.LatestOwn(ctx, n, nt)` with `SinceMS = prev.StartedMS` (`noticeOf`, `ends.go:351`), and
  that is the start of the whole previous run. If main holds more than 1000 events since the
  previous run started (a run that lived days on an active team), `LatestOwn` now returns
  `ErrPageCap`. `Close` returns it, `sess.ends` returns it, `session` returns it, and
  `stopCode` does not class it, so `Run` takes `backoff` and tries again. The condition is
  permanent because main only grows since that start. The session never reaches `poll`, so the
  team stays down for good. It goes "down" once the streak is `downAfter` old, and each retry
  repeats verify, `RecoverSends` and a 10-page read.
- **How the previous run gets there:** `send` records `attempted` and the post then fails. This
  happens when the homeserver is unreachable at shutdown (a host reboot), and there is a
  failpoint for exactly this window (`LinkMidEndSends`).
- **It contradicts the design:** DESIGN-v2-B-member.md 2.11 says "`ended.state` `attempted`:
  re-sent with its recorded transaction id, which the homeserver stores once (M22), so a notice
  that did reach the room is not doubled". The `LatestOwn` look-up is only a shortcut here, and
  re-sending on the cap is safe by the design's own argument.
- **Before R94:** the cap read as "none" and the notice was re-sent under its recorded txn.
- **Fix:** in `Close`, treat `errors.Is(err, notice.ErrPageCap)` as "not found" and fall through
  to `e.send(..., true)`, because the recorded txn makes it idempotent. Log the cap so it is not
  silent. Add a test: a previous run `attempted`, a main over the cap, and `Close` returns nil and
  posts once.
- **Also wrong because of this:** the register's sweep ("the callers handle it") and the
  changelog do not mention this path.

### 2. MEDIUM: `teamchat status <id>` / `--all-open` answer the receipts refusal as an opaque internal failure, and its text is lost

- **Where:** `member/engine/sentstatus.go:144-146`, then `sentOne` → `teamDone` → `doneOf` →
  `internal` (`member/engine/serve.go:170-186`), and `allOpen` → `records.TeamFailedOf`
  (`records.go:582-587`).
- **Evidence:** `errHeardPageCap` is a plain `fmt.Errorf`, not an `*exits.Error` (every other
  `ReadReceipts` failure goes through `t.verbErr`). The verb's answer is therefore
  `CodeInternal`: "the link failed inside; run status, and tell a human if it goes on".
  `internal` never quotes `err`, and nothing on this path logs it. So the refusal "naming the
  cap and what it read" reaches neither the caller nor link.log on this path.
- **Since bound:** `teamSent`'s `since` has no `openReadMS` bound. It is the oldest picked row's
  `AtMS`, and `openIDs` includes rows to an older-kit addressee that stay open for ever
  (`receipts.go:73-75`). Once the reports room holds more than 1000 receipts since then,
  `status --all-open` fails for that team permanently, and so does `status <id>` on an old send.
- **Before R94:** the rows were shown with their stored receipt state.
- **Fix:** make the cap a classed `exits.Error` in the way `windowRead` does it
  (`history_window.go:118`, `CodeUsage` + `msgWindowFar`): a template that names the cap and
  what to do. Also decide whether the on-demand `status` path should show stored states with a
  "not all read" note instead of failing outright. Add a test at the engine/verb level.
- **Doc inaccuracy:** the register line "The receipts loop logs the refusal once and reads again
  every 20 s" names only the `heard` loop and omits this second caller.

### 3. MEDIUM: the health tick swallows `whyPageCap`, so an LXC member's disconnected notice is dropped with no trace

- **Where:** `health/online.go:214-218`, which takes its answer from `admin/serveview.go:135`.
- **Evidence:** `moveOn` discards the returned `health.Notice` and sets `entry.Posted = true`
  whatever `Why` says. No problem is raised and nothing is logged.
- **Effect:** `SinceMS` here is the tick that first saw the run held (`held`, `online.go:178-179`),
  so it is essentially the run's start. For any run that saw more than 1000 main events, the
  notice is now never posted and the only record is the child's answer.
- **The same holds for the link's own EN3 `ended == nil` path:** it logs one line
  (`ends.go:287-289`) and does not post.
- **The other `Why` values have the same gap**, so it was there before R94. R94 adds a new and
  common reason that falls into it, which defeats "refuse loudly".
- **Fix:** when `Why != ""`, the health tick should add a `status.Problem` (or at least a log
  line) naming it.
- **Design question to raise with the owner:** because the bound is the run's start, NT1
  degenerates to "never post" for long runs on a busy team. One option is to read only the
  subject's own events (a `/messages` filter with `senders` and `types`, which
  `matrix.MessagesRequest` lacks today). The cap would then count the subject's own
  `m.room.message` events, not everyone's events.

### 4. LOW: EN4 `Back` reads with `SinceMS = 0`, so its cap refusal is the normal case and logs "back not posted" at every start on a busy main

- **Where:** `member/ends/ends.go:139-145` and `member/teamsync/session.go:460-461`.
- **Evidence:** `noticeOf(n, state.StoreRun{ID: run.ID})` leaves `StartedMS` 0. Any main with
  more than 1000 events, and no own lifecycle notice among the newest 1000, now returns
  `ErrPageCap`. The message says "every one at or after 0 ms", which is always true.
- **Effect:** the outcome is unchanged, because no back was posted before either. But each start
  logs "back not posted: ...reached its page cap", which reads as a fault when none was owed. No
  retry storm: the call is made once per start.
- **Fix:** in `Back`, treat `ErrPageCap` as "no `disconnected` within the bound" and say nothing,
  or log a plain line that says no `disconnected` was found in the newest 1000 events. That is a
  design decision, since `Back` has no since bound of its own.

### 5. LOW (docs): the register's sweep says "seven capped `/messages` loops" but accounts for six

- **Where:** REGISTER.md, the R94 "Sweep of the class" bullet.
- **Evidence:** it names `windowRead`, `newestRaw`, `fill` and `newerThan`, plus the two fixed
  readers: six. The seventh is `traffic.readRoom` (`traffic/traffic.go:165-168`), which already
  refuses at `most` pages ("narrow the window").
- **Unbounded loops, outside the class:** `admin/serverestore.go` `roomEvents` and the questions
  builder have no page cap and refuse a page that does not move.
- **Fix:** name `traffic.readRoom` among the loops that already refuse.

### 6. NIT (tests): the cap tests prove only the refusal, not the "ends normally on its last allowed page" boundary

- **Tests:** `TestReadReceiptsRefusesAtItsPageCap`, `TestLatestOwnRefusesAtItsPageCap` and
  `TestThePageBound` each feed endless "more" pages. No test has page 10 ending with
  `End == ""`, or with an event older than the bound, and expects a normal answer.
- **Whether it matters:** reading the code shows the boundary is correct. But an off-by-one
  (refusing after the loop when the tenth page had no end token) would pass every test that
  exists.
- **Unrelated assertion:** the `waits` assertion in the teamsync test, "owing nothing, waited 0
  backoffs", is true but has nothing to do with R94. It is harmless.
- **Fix:** add one boundary test per reader: exactly `MaxPages` pages, the last with no end
  token, and the answer is nil error plus what was read.

## Claims checked and found accurate (suspicions that did not hold)

- **SPEC-n2e NT2 amendment:** it matches `Disconnected` (no post, `Outcome{Why}`). The design's
  NT1 text still says "at most 10 pages of 100", and that is still true.
- **Register claims about the other capped loops, all true:**
  - `windowRead` refuses with `exits.New(CodeUsage, msgWindowFar)`.
  - `newestRaw` refuses ("no event in its newest %d pages").
  - `fill` returns `!done` as its gap flag.
  - `newerThan` ends at `recoveryPages` (5) with what it read.
  - `recoverReports`' comment says a report not found is put again under a new token, as the
    register says for n3d-D4.
- **R87 register claims, all true:**
  - `seatStore` = `paths.SeatStore(paths.StateHome(HOME, XDG_STATE_HOME))`
    (`conversation/conversation.go:146-151`).
  - `ccRunTeamchat` refuses an empty session (`ErrNoSession`) and an unparseable session
    (`teamchatlaunch/ccrun.go:257-263`).
  - It passes `--kind host ... --desired store.Control(name)` (`ccrun.go:295`).
  - `DesiredFile` is in `Control(n)` (`paths.go:727-730`).
  - `keeper/seats.go` `onWatch` re-reads on an event naming `desired.json` (or an overflow).
  - `trustedRead` exists (`keeper/prepare.go:282`).
  - `wire.KindDesired` exists (`wire/control.go:41`), and `link.go` `dispatch` handles it at
    line 380.
  - `memberReq` carries a `proto.Membership` (`engine/deliver.go:398-401`).
  - One small imprecision: `conversation.sessionSeats` does not read "exactly this". It reads the
    desired file first, then falls back to the v1 `membership.ReadReport(checkout, session)`, and
    it needs a checkout argument (`seatrecord.go:572-601`). A writer that reuses it gets the v1
    fallback too. Say so in the register, or use `readDesired` directly.
- **Retry storm in the `heard` loop: does not hold.** The error text is stable (cap, count and
  `sinceMS`), so `readHeard` logs it once, and the read repeats every 20 s as it already did.
  The read is bounded to the last hour by `openReadMS`. The cost is that no receipt is applied
  while the cap holds: before R94 the newest 1000 receipts were applied. `Hear` only moves a row
  forward, so a partial answer could not regress a row. This is a trade-off for the coordinator
  rather than a bug.
- **Changelog and CCY version bump:** both are present and consistent (3.124.458 / 2.84.458).
