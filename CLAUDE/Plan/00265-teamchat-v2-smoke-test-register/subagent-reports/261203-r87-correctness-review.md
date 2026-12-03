# R87 correctness review: operator signal to host cc team seats

Diff reviewed: `1c7c4ed25..8f47eb447` (src-go sessions, keeper, link, engine, state, proto,
wire, paths; skill text; version files). Read-only review. The targeted tests of the changed
packages (sessions, state, proto, wire, paths; `-run` on the signal tests) pass.

Writer and reader paths agree: `ccy-sessions notify` writes `Store.OperatorSignalFile(session)`,
and the host keeper is launched with `--desired store.Control(name)` (teamchatlaunch/ccrun.go),
so `Layout.OperatorSignalFile()` is the same file. The temp name `operator-signal.json.tmp.*`
does not match the watched base name. Mode 0600 under the owner's uid passes `trustedRead`.
The dry run writes nothing (it reads desired.json only). The JSON grammar is the same on both ends.

## Findings

### 1. HIGH: signals race each other in the link, so a withdrawal can arrive before its warning or be lost

`src-go/internal/teamchat/member/link/link.go:390` starts one goroutine per `KindSignal`
(`l.bg.Go(func() { l.signal(ctx, s) })`). Nothing orders them: each blocks on
`e.members <- req` in `sendNotice`, and goroutines that wait on the same channel are not served
in arrival order. MEMBERSHIP avoids this with one sender, the `mem.sending` mutex and state it
works out again before each send. The signal has none of these.

Scenario: `ccy-sessions reboot --minutes 5` writes the warning to the seat, then a project
refuses the warning (or the owner presses Ctrl-C) and `withdraw` writes the cancellation
milliseconds later. The keeper reads both (two IN_MOVED_TO events) and sends warning W, then
cancellation C. The link starts two goroutines. C's `SendSignal` can win the channel, so the
session reads "the reboot is cancelled" and then "this machine reboots in 5 minutes". Its last
word is a reboot that is not coming, and it parks its work.

### 2. HIGH: `owedSignal` is last-writer-wins across those racing goroutines

`src-go/internal/teamchat/member/link/opsignal.go:26` and `:29`. On failure a goroutine stores
its own signal, and on success it stores nil whatever the slot holds.

- C's socket write fails (owed = C), then W's goroutine, which started first, succeeds and
  stores nil. The cancellation is dropped silently: no socket delivery, no prompt fallback.
- C succeeds (owed = nil), then W fails and stores W. The next prompt shows the stale warning
  after the cancellation.

Fix with finding 1: one ordered sender, for example a single goroutine fed by a buffered
channel, or the keeper's id order. A success should clear the slot only when it still holds
that same signal (a CompareAndSwap).

### 3. MEDIUM: a signal the keeper has told is lost if the link dies before showing it

`src-go/internal/teamchat/member/keeper/seats.go:202-203`. `k.tell` only logs a `Send` error
(loop.go:238). Even so, `tellSignal` sets `signalTold = s.ID` and clears `k.signal`. The link
holds an undelivered signal only in memory (`owedSignal`). If the link exits (crash, supervised
restart, killed) after the keeper told it but before the socket or a prompt showed it, the
restarted link is never told: `readSignal` returns early on `s.ID == k.signalTold`, and `onReady`
has nothing pending.

Scenario: a 5-minute warning arrives while the session's inbox socket is not live (owed to the
next prompt), and the link restarts a minute later. The session is never warned. The same
happens when `conn.Send` fails, because the id is still marked told.

### 4. MEDIUM: the rendered minutes are the original minutes, and freshness is not checked again at delivery

`src-go/internal/teamchat/member/link/opsignal.go:18` passes `s.Minutes` unchanged.
`proto.OperatorSignal` has no time in it. `readSignal` (`seats.go:184`) checks freshness only
when it reads the file. It does not check again:

- when the keeper sends a signal that was held for a link that was not ready (`tellSignal`)
- when a prompt shows an owed signal (`owedSignalLines`), which can be any length of time later

Scenarios:

- A session launched 4 minutes into a 5-minute warning (TestOperatorSignalWaitsForTheLink's own
  path) is told "reboots in 5 minutes", but 1 is left.
- After `ccy-sessions notify reboot-warning --minutes 5` with no reboot and no cancellation,
  an idle seat whose socket was not live is told "reboots in 5 minutes" at its next prompt,
  hours later.

Render the minutes left from `at_ms`, and drop the signal once its time is past, at the
socket and at the prompt alike.

### 5. MEDIUM: a withdrawal to host seats is skipped whenever any project fails the cancellation check

`src-go/internal/sessions/reboot.go:231` calls `signalProjects(kindCancelled)`, which calls
`checkProjectsTelling`. That returns `nil, errReported` (routes.go:262 and after) when a project
has no CLI (`missing` is still collected for a cancellation), when tmux cannot be listed, or
when a sidecar cannot be read. In each case `deliverSignal` never runs, so no seat gets
`reboot-cancelled`, even though writing a seat's file does not depend on any project's daemon.
The comment on `tellHostSeats` says "a withdrawal carries on", but here it does not. Projects
already had this behaviour, but the seats inherit it with no reason to.

Scenario: a host seat is warned. Meanwhile a ccy project's checkout loses its
`.claude/hooks-daemon` CLI. The reboot fails and `withdraw` runs. The seat is never told the
reboot is off.

### 6. LOW-MEDIUM: "told by teamchat" is claimed from desired.json alone

`src-go/internal/sessions/seatsignal.go:101` classes a `cc-*` session as reached when
`control/<name>/desired.json` names any seat. Nothing checks that a keeper is running for it.
If a plain `cc` (no `--teams`) runs in a tmux session whose name matches an earlier team
session, and that session's desired.json was left behind, the operator is told
"Told by teamchat". Before this change the line said "not shown ... finish or hand off in these
yourself". The file is written, but nobody reads it.

### 7. LOW: a recent withdrawal is told to a session that was never warned

`seats.go:184`: a cancellation counts as fresh for 10 minutes after `at_ms`, whatever the
session has seen. A keeper that starts within those 10 minutes (with no warning told, because
`signalTold` is empty) delivers "the owner cancelled the reboot or shutdown announced earlier".
The session never received that announcement.

### 8. LOW: the reboot countdown leaves seats out of its count

`src-go/internal/sessions/routes.go:375` returns `0, nil` when only seats were told, and the
normal path returns `len(projects)` without the seats. `rebootSteps` then prints
"Rebooting in N minute(s); 0 project(s) warned." even though seats were told. This is
misleading output, not lost delivery.

### 9. LOW (test gap): a test's comment claims a link restart that the test never performs

`src-go/internal/teamchat/member/keeper/opsignal_test.go:59` says the signal is given to the
link "and not again to a link restarted after it was told". The test only starts one link and
ends it. Nothing restarts the link or checks that no second `KindSignal` arrives, so the
deduplication across a restart (and the loss in finding 3) is not tested. No test covers the
ordering of two signals sent close together in the link (findings 1 and 2).

### 10. LOW (doc): unrelated skill wording change

`kit/skill.txt` and the plugin's SKILL.md line 132 drop "means another took its number" from
the not-counted hook line. The cause of the hook line is no longer stated. This is unrelated
to R87, and the two copies stay identical.
