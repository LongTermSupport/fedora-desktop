# Stat-error sweep: conversation callers no longer take an unreadable transcript for an absent one

## Files changed (src-go/internal, uncommitted)

- `transcript/transcript.go`: exported `ErrAbsent`; `For` and `Newest` absent cases are `absentError` (same text, `Is(ErrAbsent)`). `Newest`'s `os.ReadDir` failure no longer reads "there is no transcript directory": it is "could not read the transcript directory ...: %w".
- `conversation/conversation.go` (`readRecorded`): only `ErrAbsent` gets `errNoTranscript`; any other error is returned wrapped with `%w` and no `errNoTranscript`, so `StartPlan` refuses (no fresh start) and `Unresumable` is false (seat kept).
- `conversation/seatrecord.go`:
  - `TranscriptOf`: absence keeps its message and is `ErrAbsent`; other errors are returned `%w`.
  - `RepairLauncher`: with no seat record it asked both launchers and treated every error as missing, so an unreadable ccy transcript let the cc one win. A non-absent error now returns at once.
  - `fromSeatRecords`: an unreadable transcript is a plain wrapped error, not a `SeatError{CaseNoTranscript}`. No new Case was invented; callers only branch on CaseNoSession and CaseOtherLauncher, and `seats.go choose` already files a non-absent session error under CaseNoConversation.
- Tests added: `transcript/absent_test.go` and `conversation/unreadable_test.go`. They use a self-pointing symlink as the transcript folder (ELOOP, works as root).

## Red proof (seen failing before the fix, for the right reason)

- StartPlan with a marked record started fresh.
- TranscriptOf said "has no transcript ... is not there".
- RepairLauncher picked cc past the unreadable ccy transcript.
- ForSeats of a seat record gave CaseNoTranscript.
- ForSeats of a session record gave CaseNoTranscript and errNoTranscript.
- The ErrAbsent test needed the symbol, so there was no earlier red.

## Green

`go vet` and `go test` pass for transcript, conversation, sessions, teams/... and seatsweep. Existing absent-transcript tests are unchanged and green.

## For the owner

- `go-qa` and the full suite were not run, as instructed.
- No analyzer was added for the class. The sweep rule `project_stat_error_dropped` covers the stat sites; a caller folding a distinct error into one is not covered by it.
