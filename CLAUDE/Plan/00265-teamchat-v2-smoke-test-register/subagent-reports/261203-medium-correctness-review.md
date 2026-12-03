# Correctness review: f08302e80..5189f6fa5 (R75 seats forget, R89 disconnect log, issue 444 host seat records)

Read-only review. Changed packages' tests pass (`go test -p 2` of internal/conversation,
internal/teamchat/seat, internal/teams/seatsweep, internal/teams/teamchatlaunch).

## Findings, most severe first

### 1. Medium: ForSeats and the record rewriters ignore the new `kind`, so a host seat's record is judged and rewritten as a ccy one

- `src-go/internal/conversation/seatrecord.go:476-510` (`fromSeatRecords`) reads each record with
  `readSeatRecord` and then checks the id with `TranscriptOf(checkout, got.ID)`
  (seatrecord.go:455), which always looks in the ccy transcript directory
  (`transcript.Dir(membership.KindCcy, ...)`). It never calls `r.where`.
- Why it is a bug: after this change a host cc session writes `kind: cc` records
  (`syncSeats`, seatrecord.go:614-616). Every `ForSeats` caller then reads that record and looks
  for its transcript in the wrong place. `ccy-teams seats conversation <host seat>`
  (teams/seatconversation.go:52) and the resume paths (teams/seatresume.go:227, 251) report
  CaseNoTranscript ("recorded a conversation that cannot be resumed") for a conversation that is
  present under the host Claude home. A list that mixes a ccy seat and a host seat returns
  CaseAmbiguous. `RecordSeats` (seatconversation.go:77 `--set`, seatresume.go:212, 278) writes
  `seatRecord{V:1,...}` with no kind, so it turns a host record back into a ccy record without
  saying so.
- Fix: make `fromSeatRecords` resolve each record's transcript through `r.where(checkout, where.ClaudeHome)` and not through `TranscriptOf`. Refuse, with words, a ccy launch or resume
  of a seat whose record is `kind: cc`, or one that mixes kinds. Have `RecordSeats` keep the
  existing record's kind and dir, or refuse to overwrite a cc record from a ccy path. Add a test
  that runs `ForSeats` and `seats conversation` on a host seat's record.

### 2. Low to medium: a record planted in the checkout can point host reads at any host project's conversation

- `seatrecord.go:282-286` (validation) and `seatrecord.go:82-87` (`where`).
- Why: the checkout is writable from the container, and the validation accepts any absolute,
  clean `dir`. The host's chooser (teams/app.go:228 `LastRan`) and the restore
  (sessions/seatpass.go:124) then stat
  `<ClaudeHome>/projects/<encoded dir>/<id>.jsonl` and show its first prompt and time. The path
  stays inside `ClaudeHome/projects`, because the encoding turns every non-alphanumeric
  character into `-` and the id is validated, so there is no traversal. But a planted record
  can make the host user see another project's conversation as this seat's, and the restore
  wording vouches for it ("resuming "<prompt>"").
- The doc of `SyncHostSession` says `dir` is "a directory of checkout". Fix: in
  `readSeatRecord`, refuse a cc record whose `Dir` is not the checkout or below it
  (`filepath.Rel(checkout, r.Dir)` must not start with `..`). Add a refusal case to
  `TestASeatRecordWithAWrongKindOrDirectoryIsRefused`.

### 3. Low: a cc record breaks older readers outright (on-disk compatibility)

- `readSeatRecord` uses `DisallowUnknownFields` (seatrecord.go:271). A ccy-teams built before
  this change fails on any `kind`/`dir` record with "is not a seat record". In the chooser's
  `LastRan` that error is returned. The new test `TestACcySeatRecordCarriesNoKind` proves only
  that ccy records stay readable. The comment at seatrecord.go:74-77 implies compatibility the
  cc records do not have.
- Exposure is limited: the container image does not ship ccy-teams (Dockerfile has no
  reference), so the risk is a rollback or a second checkout's older binary. Fix: either write
  cc records as `v: 2`, so an older reader refuses them with a version message and a newer
  reader keeps v1 for ccy, or state the one-way upgrade in the changelog.

### 4. Low: os.Getwd versus Claude Code's real working directory

- `teamchatlaunch/ccrun.go:321` takes `dir` from `v.Getwd()`. Go's `os.Getwd` returns `$PWD`
  when it names the same directory, which is the logical path with symlinks kept. Claude Code
  names its project directory from the resolved path. Under a symlinked checkout path,
  `readRecorded` (conversation.go:263-268) does not find the transcript, the result is
  errNoTranscript, and the step reports "Nothing", so the host seat's conversation is never
  recorded and no failure is shown.
- Fix: `filepath.EvalSymlinks(dir)` before the sync, or check how cc's registry `Dir` is
  produced elsewhere and use the same source. Also note that `checkoutOf` walks to the nearest
  `.git` from `dir` (conversation.go:285-297): a cwd inside a submodule or nested repo resolves
  to a different checkout than `l.checkout`.

### 5. Nit: a stderr write after SIGHUP turns a successful end into a failure

- `ccrun.go:306-307, 330-332`: on SIGHUP or SIGTERM the terminal is usually gone, so
  `v.note(...)` fails with EIO. Its error is joined into the return, and the run returns
  `(0, err)` even though the records were written and `ccEnd` succeeded. `ccEnd` still runs, so
  nothing is lost; only the outcome is misreported. Fix: when a hangup was received, do not
  turn a note's write failure into an error, or skip the note.

### 6. Test gap: the cc-run test cannot tell the working directory from the checkout

- `teamchatlaunch/verbs_test.go:894-905`: the fake asserts `dir == checkout`, and the test world's
  Getwd returns the checkout. Passing `l.checkout` as `dir` (the wrong value) would pass this
  test. Fix: have Getwd return `checkout + "/sub"` in `TestCCRunOnTeamchatRecordsTheHostSeatsConversationFirst`
  and assert the fake receives that.

## Areas with nothing found

- `seat.Store.Forget` (teamchat/seat/forget.go): it runs under the allocation lock and checks
  held/ without following links. It reuses the existing `quarantine` (RENAME_NOREPLACE, then
  unlinks the credential file), and a seat that is missing is no-op. This is consistent with
  take.go:143. The team directory it leaves empty is harmless, because `PoolTeams` skips teams
  with no seats. `.claim` directories are not touched, which is correct.
- `seatsweep` forget verb: the argument parsing, the known-team refusal, the exit-code ordering
  (1 > 75 > 0) and the per-seat handling are correct. A seat that is gone between
  `PoolSeats` and `Forget` is silently fine.
- `syncSession`/`syncSeats` refactor: the ccy path is unchanged (rec Prefix ccy, Dir checkout),
  and the record still has no kind. Using `recordSeatsIn` directly keeps the lock and root.
- The ordering in ccRunTeamchat: the sync runs before `ccEnd`, and `errors.Join` evaluates
  both, so a sync failure still ends the session (and the test checks this).
- The bash line in agent-bus-membership.bash: the expansion `${running:-${container_rc-}}`
  matches the one passed to ccy-teams. The test's anchored grep checks it.
- The version bumps (Dockerfile label and REQUIRED_CONTAINER_VERSION match).

## Disposition (the worker, after the review)

1. Fixed: `fromSeatRecords` refuses a host record (CaseNoTranscript), naming `cc --teams`; a ccy
   launch never takes a host seat (R55), so the mixed list is unreachable. `RecordSeats` via
   `--set` is the owner's explicit ccy repair and is left as it is.
2. Fixed: a host record's directory must be in the checkout (read and written).
3. Not changed: older readers refuse any unknown field, so `v: 2` would only change the words of
   the refusal; the changelog says a downgrade refuses a host record.
4. Fixed: `SyncHostSession` resolves the directory's links before it builds the transcript path.
5. Not changed: a stderr that cannot be written fails the end, as every other note of cc-run does.
6. Fixed: the cc-run test runs in a subdirectory of the checkout.
