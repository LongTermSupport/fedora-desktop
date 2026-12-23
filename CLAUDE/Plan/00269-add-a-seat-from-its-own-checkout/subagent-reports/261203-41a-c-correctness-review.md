# Correctness review: 3d19f00d0..145c965c5 (decision 4.1-a part (c), seats renew, seat handle)

Scope: the Go diff, the docs pipe, and the QA shapes. Read only; nothing edited or committed.

## F1 (high): the LXC renewal pipe runs `teamchat seat handle` with no `--user`, so it always fails

- `src-go/internal/teamchat/reissue/reissue.go:179` (`LXCPipe`), and the same text in
  `docs/agent-bus-lxc-members.md` (the new bash block).
- The verb is declared at `src-go/internal/teamchat/member/cli/verbs.go:343` with `userFlag`, and
  `userFlag` is `Required: true` (`verbs.go:218`). `parse.go:181` refuses a missing required flag:
  "teamchat seat handle needs --user". The CLI test (`guest_test.go:149`) passes `--user dev`; the
  pipe does not. The pipe's place-lxc half passes `--user <agent-user>`; the seat-handle half does not.
- What happens: the `$(...)` inner ssh exits 64 with nothing on stdout, and the outer shell keeps
  going. `member reissue --handle ""` runs on the bus. That is refused, or worse, if an empty handle
  is ever accepted. `place-lxc` then reads an empty stdin. So every route named for an off-host LXC
  seat fails: rotate-ca's stderr and `--help`, health's fix, a member's status fix, and the doc.
- Test gap: `TestLXCPipeSuppliesTheHandleFromTheContainer` (`reissue_test.go:242`) pins the exact
  broken string, and `rotate_test.go:148` compares against `LXCPipe` itself. No test feeds the
  pipe's `seat handle` argv through the CLI parser. Fix: add `--user <agent-user>` to the
  substitution, and add a test that parses that argv with the real verb table.
- Also: a failed `$(...)` does not stop the pipe. Consider documenting `set -o pipefail`, or
  capturing the handle first and checking it is non-empty. A fail-fast gap.

## F2 (medium): a held seat can still be renewed, because the check and the reissue race

- `src-go/internal/teams/seatadd/renew.go:454-469` with `chooseRenew` at `:482-537`.
- RN2's held check runs once, when the pool is read. At a terminal, `a.Pick` then waits for the
  person, which can take minutes. A session launched in the meantime (another terminal, or a
  restore) takes a seat already chosen. `a.reissue` then issues a new credential, and the old one
  is signed out, so that running session is cut off. Only after that does `placeissued.Place`
  (`place.go:149`, `seat.ErrHeld`) refuse to place it. The result is the worst state: the session
  is cut off, and the new credential is not placed. RN2 says this never happens. The headless path
  has the same window, shorter.
- Nothing takes the seat or allocation lock across check, reissue and place, and nothing checks
  held again just before each `a.reissue`. Fix: re-read held for the chosen seat right before
  reissue, or take the store's allocation lock before the check and hold it to the end. No test
  covers a seat that becomes held after the pick.

## F3 (medium): fixes point at `seats renew` for seats whose session is running, and renew refuses those

- `src-go/internal/teamchat/member/engine/status.go:405-410`: a running member's own status
  problem (bad bundle) says "run ccy-teams seats renew <team>, then restart the member".
  `health/view/view.go:127` gives the same fix for "has a device that is not its seat's". After
  rotate-ca (`admin/rotate.go:52`), every seat that is still running is in the same position.
- In each case the seat's session usually still exists, live or restorable, so `HeldBy != ""`.
  `chooseRenew` then refuses it: 78 headless, and at a terminal the seat is not offered. The person
  following the fix is refused first. The refusal text does name "End that session", so a person
  can recover. Still, the fix texts should say "end the seat's session (ccy-sessions), then …", or
  the order "restart" comes too late.

## F4 (low): "running now" is wrong for a restorable session

- `renew.go:417-419` and `:517-519`. `Seat.HeldBy` is "live or restorable" (`seatchoice.go:38`).
  For a restorable, not running, session, the text "is running now in session X … End that session"
  is false, and there may be nothing to end. Say "held by session X (running or restorable)", and
  give the restore or discard path.

## F5 (low): a transcript problem fails a headless renew that never shows rows

- `src-go/internal/teams/app.go:301-307` (`renewSeats`). `conversation.SeatRan` runs for every seat,
  and any error aborts the renew, even headless, where `LastRanMS` and `Prompt` are never shown. An
  unreadable transcript blocks a credential fix. The error text also names `seat N@team`
  (`conversation/seatrecord.go:422,428`), a seat number on renew's stderr, which RN6 forbids. This
  is less important than the rest, because the number is not given for a person to type.

## F6 (low): a QA loophole in the --handle shape

- `src-go/qa/seattext/shapes.go:69`. Any `"$(` after `--handle` is now judged clean, so
  `--handle "$(echo <handle>)"` (a handle still typed, but wrapped) passes. A tighter shape would
  allow only a substitution that runs `teamchat seat handle`.

## Checked and found sound

- In `HandleOffHost`, the key directory names (`k.text()`) equal `SeatKey.String()`. The bundle's
  team, type and seat number are cross-checked. None gives not-found and several give ambiguous.
  Nothing is written, and stdout carries only the handle.
- In `reissue`, the issuer's answer for another handle is refused before placement. The secrets
  test (`noSecretShown`) covers renew. Stdout stays empty. Exit codes: usage 64, held or none 78,
  cancel 130, failure 1.
- `Add`'s `notPlaced` path is unchanged by the `unplaced` refactor.
- Removing the allowance and `allowed.tsv` entries matches the texts that no longer carry a handle.

## Disposition (worker)

- F1 fixed: `--user <agent-user>` in the pipe (reissue, doc, fixture, shape test), and a test that
  parses each teamchat step of `reissue.LXCPipe` against the verb table (red, then green). What
  member reissue does with an empty `--handle ""` after a failed `$(...)` is not checked here;
  reported to the coordinator.
- F2 fixed: the seats are read again just before each reissue; a seat taken meanwhile refuses the
  run 78 (`TestRenewReadsTheHolderAgainBeforeEachReissue`, red then green).
- F3 not changed: a held seat is refused with "end that session, then run seats renew again",
  which is the repair; renewing under a live session would cut it off. Reported to the coordinator.
- F4 not changed: the words are seatchoice's own rows (a restorable session is one a take refuses).
- F5 not changed: fail fast on an unreadable seat record is the project rule; reported.
- F6 not changed: a `$(...)` is a value the machine supplies; recorded as the shape's limit.
