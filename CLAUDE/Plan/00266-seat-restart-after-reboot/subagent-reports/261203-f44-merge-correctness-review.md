# F44 merge: correctness review of the seat-record Go files

Scope: `git diff origin/F44...HEAD` over the eleven listed files (the conversation package's seat
records, the teams wiring, seatsweep, teamchatlaunch cc-run and verbs, the qa rule table). Read-only.
Targeted tests run green: `./internal/conversation/`, `./internal/teams/teamchatlaunch/`,
`./internal/teams/seatsweep/`, and `TestAllIsValid` in `src-go/qa/rules` (84 rules).

Finding 1 is in `internal/conversation/start.go`, which is outside the listed files. It is the
consumer of the changed `ForSeatsOf` and is wrong because of how that function now behaves, so it is
reported here.

## Findings

### 1. Medium: `bySeats` passes a host cc record's run directory as the checkout

`src-go/internal/conversation/start.go:121`: `ForSeatsOf(rec.Prefix, rec.Dir, list, where)`.

For a cc registry record, `rec.Dir` is the directory cc ran in, which can be a subdirectory of the
checkout. `CheckoutOf` walks up from it to `.git` because of this, and `sessionRecord` documents it.
`ForSeatsOf` takes that directory as the checkout. So:

- `readSeatRecord` looks for `<subdir>/.claude/ccy/seat-conversations/...`, but the records are kept
  under the checkout's top. No seat record is found.
- `hostDir(subdir, subdir)` makes `top` equal to `subdir`, so the code falls back to the session
  records only.

Scenario: a host cc session ran in `<checkout>/sub`. Its own conversation record is gone (never
written, or removed) while its registry record remains. Its seats' record correctly names conversation
X, run in `<checkout>/sub`. A restore calls `StartPlan`, then `bySeats`, and gets
`CaseNoSession`/`errNotRecorded`. A record marked fresh-if-no-conversation then starts fresh and loses
X. An unmarked one is refused, and `Unresumable` calls the refusal permanent, so the seat sweep may
free the seat.

Fix: for cc, call `ForSeatsIn(KindCC, CheckoutOf(rec), rec.Dir, list, where)`. Add a test for a cc
record whose `Dir` is a subdirectory.

### 2. Medium: the cc repair and the query cannot handle a seat that ran in a subdirectory

- `seatrecord.go:544-551` (`RepairLauncher`) calls `TranscriptOf(cc, checkout, id)`, which looks only
  in the Claude-home folder for the checkout's top.
- `seatrecord.go:161-169` (`RecordSeatsOf`) always writes `Dir` as the resolved top.

Scenario: seat `h1@alpha` has a cc record with `Dir=<ck>/sub`. The owner runs
`ccy-teams seats conversation alpha --set <id of the sub conversation>`. It is refused with "no
transcript on this host", because only `projects/-ck` was searched, not `projects/-ck-sub`. If the id
happens to be in `projects/-ck`, the repair rewrites `Dir` to `<ck>`. The next `cc --teams alpha` run
from `<ck>/sub` is then refused with "run cc in <ck>". A host seat in a subdirectory cannot be
repaired to stay there.

The query path has the same problem. Plain `seats conversation alpha` goes through `ForSeats` and
`ForSeatsOf(cc, wd)`, so `dir` is the top. `fromSeatRecords` at `seatrecord.go:694` then refuses a
valid subdirectory record with `CaseNoTranscript` and prints the rebind/fresh ways on.

### 3. Low: unresolved checkout path used for the cc transcript folder in two places

- `seats.go` `ForSeatsIn`, in the session-record fallback: `base := registry.Record{Dir: checkout, ...}`.
  `readRecorded` then builds `transcript.Dir(cc, checkout)` from the unresolved checkout, even though
  `top`/`dir` was resolved just above.
- `seatrecord.go:646` `TranscriptOf(cc, checkout)` does the same.

Claude Code names the folder from the resolved cwd, as `newSeatRecord` and `hostDir` assume. When the
checkout is reached through a symlink, both look in the wrong folder and report no transcript. That
happens with `seats conversation`, because `wd` comes from `os.Getwd`, which honours `$PWD`.

Fix: use `dir` (equal to `top` at that point) for `base.Dir` when the launcher is cc, and resolve the
path before calling `transcript.Dir` in `TranscriptOf` for cc.

### 4. Low (needs a decision): a host cc launch with no seat records can now be refused

`ForHostSeats` returned `CaseNoSession` whenever no seat had a record, and `hostConversation` started
fresh. `ForSeatsIn(cc)` run at the checkout's top now asks the session records. Any session (v1
report or v2 desired membership) that holds all the seats but has no cc transcript gives
`CaseNoTranscript` or `CaseNoConversation`. `hostConversation` then refuses with exit 64 instead of
starting fresh. A ccy session's stale v1 keeper report naming the same seats is enough to trigger it.
This may be intended (it covers "a session killed before its end wrote them"), but it changes the
behaviour of a first host launch.

### 5. Low (test): one assertion in `TestCCRunOnTeamchatRecordsTheSeatsConversationAsCCs` is tautological

The test asserts `syncedBy == [cc]`, but the fake `syncHostSeats` in `verbs_test.go` writes
`membership.KindCC` itself, unconditionally. The assertion proves only that `SyncHostSeats` was called.
It does not prove the session is recorded as cc's, which is the wiring in `app.go`
(`SyncSessionIn(KindCC, ...)`). Nothing tests that wiring.

### 6. Low (test gap): the new `launcher` key's refusals are untested

`TestASeatRecordWithAWrongKindOrDirectoryIsRefused` uses only the legacy `"kind"` key. These new
branches of `readSeatRecord` are never exercised:

- both `kind` and `launcher` set
- `launcher` of `"ccy"` or an unknown value
- `launcher: "cc"` with a missing, relative or outside-the-checkout `dir`

They are what stands against a record planted by a container.

### 7. Low: compatibility with older readers

Records now carry `"launcher"`. Binaries 3.124.515 to 3.124.517 decode with
`DisallowUnknownFields`, so they refuse these records as "not a seat record", which is a hard error.
Older binaries already refuse any cc record. This matters only if two versions read one checkout's
records, for example a container's older `ccy-teams` reading them.

## Checked and found correct

- The writer path is sound: lock, `os.Root`, exclusive temp file, rename. Copying `base` per seat
  fixes the reuse of a shared variable.
- `newSeatRecord` and `readSeatRecord` agree (ccy is written with no launcher). The legacy `kind`
  record is normalised correctly.
- `fromSeatRecords` catches disagreement on id, launcher or directory, and the other launcher.
- `ForSeats` handles the both-launchers and neither-launcher cases.
- `ccRunTeamchat` returns claude's status, says a failed sync or end on stderr, and fails a clean run.
  `ccEnd` still runs after a failed sync.
- `withWays` handles the boot time: the units are milliseconds throughout, and a failed read says so.
  `cards.go` builds Verbs without `BootMS` but never reaches `withWays`.
- The sweep `Stranded` wiring uses seconds, as `Judge` expects.
- The `seats` dispatch refactor is unchanged in behaviour.
- The qa rule table grows from 82 to 84 with a matching count.
