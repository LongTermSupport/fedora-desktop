# Correctness review: 8dddc2c79..9e6588f51 (R87 lossless signal, issue 444 host resume)

Scope: the Go changes only (keeper/link `taken`, `state.UntilMS`, wire `Taken`,
`conversation.ForHostSeats`, `teamchatlaunch.hostConversation`). Targeted `go test` of the five
changed packages passes. No blocking defect found; the findings below are ordered by severity.

## F1 (medium-low): a `taken` the link sent just before it ends can be dropped, so the signal is told again

- Where: `src-go/internal/teamchat/member/keeper/loop.go:207-211` (wait and read are two independent
  goroutines), `loop.go:333` (`if l != k.link { return }`), `loop.go:387-396` (`linkExited` closes
  `l.conn` and sets `k.link = nil`).
- What: the link's exit and its last messages reach the keeper loop on unordered paths. If the
  wait goroutine posts `linkExited` before the reader posts the final `taken`, the keeper closes
  the connection (unread bytes lost) or `onMsg` discards the message because `l` is no longer
  `k.link`. `k.signal` stays held, and `onReady` of the restarted link calls `tellSignal` again.
- Scenario: a reboot warning is delivered on the inbox socket and the link sends `taken`, then the
  link crashes (or is killed by `killLink`/`notReady`) a moment later. The keeper sees the exit
  first and restarts the link, and the session is warned a second time.
- Effect: a duplicate notice, never a lost one. Previously the outcome was at most once, and now
  it is at least once. The doc comments (`prepare.go:67-70`, `seats.go:193-195`, wire `Taken`)
  say the signal is held "until the link says it is taken", so the duplicate is allowed by that
  wording, but nothing documents it and no test covers it. The same ordering already affects
  `state`/`removed`/`left`, so this is not new to this change. Fix options: drain the reader
  before handling `linkExited`, or accept and document at-least-once.

## F2 (low): a later signal past its time on the link leaves an earlier owed signal in place

- Where: `src-go/internal/teamchat/member/link/opsignal.go` `signal()`, the `!current` branch
  (sends `taken(s.ID)` and returns without touching `l.owedSignal`).
- What: "one told replaces any owed before it" holds only on the delivered path. If warning A is
  owed (socket refused) and signal B, which replaces it, is past its time by the time the drain
  goroutine reaches it (or fails `UntilMS`), B is reported taken but A stays owed. The next
  prompt then tells A, which is stale.
- Scenario: A is a reboot warning that the socket refused, so it is owed. B is a cancellation the
  keeper read while it was current, but the link processes it more than `CancelFresh` later. The
  next prompt says "reboots in N" and never says the reboot was cancelled. This needs a long delay
  inside the link, so it is unlikely. The behaviour existed before this change, but the new `taken`
  bookkeeping now records B as handled.

## F3 (low): an empty selector value counts as "no selector", so the launch passes two

- Where: `src-go/internal/teams/teamchatlaunch/ccrun.go:329-336,353` with `registry.Selectors`
  (`registry/restore.go:257-287`).
- What: `--resume=` (empty id), `--session-id=`, or a trailing `--session-id` with no value
  leaves `Selection` empty, so `Count()==0`. `hostConversation` then treats the launch as plain
  and appends `--resume <recorded id>` while the person's own selector word is still in the
  arguments.
- Scenario: `cc --teams alpha -- --session-id` results in claude being given
  `--session-id --resume <id>`, and claude reads `--resume` as the session id or refuses.
  Expected: exit 64, as for `--fresh` together with a selector, or a refusal of the malformed
  selector.

## F4 (low): `--fresh` is removed wherever it appears, including as another flag's value

- Where: `ccrun.go:327` (`slices.DeleteFunc(... a == registry.FlagFresh)`).
- What: every word equal to `--fresh` is removed and the launch is treated as fresh, even when the
  word is the value of a claude flag that takes one, or a positional prompt.
- Scenario: `-- --append-system-prompt --fresh` removes the value, so `--append-system-prompt`
  consumes the next word or fails. This is unlikely in practice.

## F5 (nit): the resume note is printed before the seat take, which can still refuse

- Where: `ccrun.go:280-287,353`.
- What: "cc: resuming the conversation X ..." goes to stderr before `launch.Take`. If the take is
  refused (for example, the seat is held by another run that has that conversation open), the
  person reads that a resume is happening and then gets a refusal. The note could move after
  `Take`, or the wording could say "will resume".

## F6 (nit): doc comment out of date

- Where: `src-go/internal/teamchat/member/keeper/seats.go:157-160` (`readSignal`).
- What: it still says the link is told "once per id". A signal is now told to each link that
  becomes ready until it is taken (see F1). The comment on `tellSignal` is correct.

## Checked and found correct

- `UntilMS` overflow: `AtMS` is bounded by `validMS` and minutes by `maxSignalMinutes`, so the
  sum stays in int64. The `math.MaxInt` case is refused by `Rule()` before any arithmetic.
- `notice` minutes rounding (`(end-now+minute-1)/minute`) matches the old Duration form with no
  overflow. A cancellation still renders while it is within `CancelFresh`.
- The keeper ignores a `taken` for an id that is not the held one. When a replaced signal is
  taken after its successor, the successor is still held. `readSignal` dedupes against both
  the held id and the last taken id.
- `link.send` is serialised by `sendMu`, so `taken` from the drain goroutine and from the prompt
  hook cannot interleave. An old keeper given `taken` logs a protocol refusal and keeps reading,
  so a mixed-version pair is harmless.
- `ForHostSeats`: `dir` is resolved with `EvalSymlinks`, which matches `SyncHostSession`, and
  `os.Getwd` returning a `$PWD` path that goes through a symlink resolves to the same directory.
  `readSeatRecord` already refuses a host record outside the checkout (`within` resolves the
  checkout). For subdirectories, an exact match is required, and a record of another directory
  is refused with the right `cc` hint. A ccy record, disagreeing records and a missing transcript
  map to the cases the doc names. Unrecorded seats are reported. The CaseNoSession path starts a
  new conversation.
