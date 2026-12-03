# Correctness review: Phase B, range 781325d5f..bc60ad1b0 (src-go)

Scope: the Go changes of Tasks B.5 (earlier-name release), B.6 (held-seat ways on), B.7
(starting seats), the seat-check move into `internal/teams/seatdecl` with the sweep asking it,
and the unregistered rule `project_stat_error_dropped`.

Checks run: `go test -p 2` on seatdecl, seatchoice, tmuxccy, seatsweep, system,
teamchat/seat, teamchatlaunch, sessions, chooser (all pass); `go vet` on the changed packages
(clean); `go test -run 'TestStatErrorDropped|TestAllIsValid' ./rules` in `src-go/qa` (pass).

## Findings

### 1. BUG: "earlier name" can be any other session in the same checkout naming the seat, so a restorable or starting session's seat is taken from it

- Where: `src-go/internal/teams/seatdecl/seatdecl.go:577-590` (`Renamed`), used by
  `src-go/internal/teams/teamchatlaunch/adapters.go:44-56` (`Succeeds`) and
  `src-go/internal/teamchat/seat/take.go:227-228, 267-280` (`earlierNameHolds`).

- What it does: `Renamed(later, earlier, seat, team)` is true when both records have the same
  prefix, resolve to the same checkout, and both name `seat@team` **or the team alone**. Nothing
  shows that `later` comes from `earlier`. The test is symmetric, and it holds for any two
  sessions started in the same checkout with the same `--teams`. Once `Succeeds` is true,
  `earlierNameHolds` lets the take go ahead whenever the holder's keeper does not hold the seat
  lock. It no longer asks whether the holder is restorable. That breaks the n2c-D14 rule that a
  restorable session holds its seat.

- Failure scenario A (after a reboot, the case this plan is for): session `ccy-proj`
  (`--teams 1@alpha`) holds seat 1 and is restorable after the reboot, not yet restored. The
  person starts `ccy --teams 1@alpha` (or `--teams alpha` with seat 1 chosen) in the same
  checkout. `tmux-session.bash:426` writes the record of the new session (for example
  `ccy-proj-2`) before the container launch, so the record exists when `launch-args` takes the
  seat. `Succeeds(ccy-proj-2, ccy-proj)` is true and `ccy-proj`'s keeper is not live, so the
  take releases `ccy-proj`'s holding and retires its token. Before this change that take was
  `ErrHeld`, with "restore ccy-proj" as a way on. Now `ccy-proj` can no longer be restored
  onto its seat, and its conversation is cut off from it.

- Failure scenario B (a race, which B.7 itself documents): session A has just taken seat 1. Its
  container and keeper are still starting, so the keeper is not live; B.7 shows this window as
  "Starting up" for up to 10 minutes. A second launch B in the same checkout with the same
  `--teams` reaches `clearHeld`, finds A "renamed" and not live, and releases A's holding
  partway through A's start. A then comes up on a retired token.

- Why the tests miss it: `take_test.go:292-325` uses the world fake, where `Succeeds` is true
  only for an explicit `rename()` pair, so the production rule is never applied. The "other"
  case is a session with no rename entry, not a second session that names the same seat.
  `adapters_test.go:72-106` and `seatdecl_test.go:824-856` test only pairs that differ by seat,
  launcher or checkout. No test has two distinct sessions in one checkout with identical
  `--teams`, and in that case `Renamed` answers true.

- Suggested fix: require positive proof of a rename, not just matching records. Options:

  - The later record names its predecessor (a `renamed_from` key written by the launcher that
    renamed it, or by the 3.124.55 migration).
  - The two records name the same conversation (the seat record's conversation, or
    `conversation.CheckoutOf` plus the session's transcript id).
  - At minimum, the earlier name has no tmux session and is not restorable under the new naming
    scheme. Also keep any holding inside `seatchoice.StartingWindowMS` of its `since_ms`.

  Add a take test through the real `RegistrySessions` with two distinct sessions in one
  checkout and the same `--teams`, and assert `ErrHeld`.

### 2. RISK: after a reboot, a seat taken in the last 10 minutes is shown as "Starting up"

- Where: `src-go/internal/teams/seatchoice/seatchoice.go:383-390` (`Starting`), `:399-400`
  (`Row`), `:410-413` (`WaysOn`); `Live` and `HeldSinceMS` come from
  `src-go/internal/teams/system/cmd.go:240-255`.
- What it does: `Starting` is held, not live, and `since_ms` less than 10 minutes ago. A
  machine that rebooted (or a launch that failed after its take, or a container whose lock is
  `KeeperRefused`) matches too. The way on then says "do not start another copy of its seat;
  once it is up, re-attach". Nothing is starting, and the right way on is
  `ccy-sessions restore`. A `since_ms` in the future (clock skew) makes `nowMS-HeldSinceMS`
  negative, which also reads as starting.
- Suggested fix: tell "starting" apart from "restorable and not running". For example, use
  boot time (a hold whose `since_ms` is before the last boot is never starting), or ask whether
  the holder's tmux session exists. Treat a negative age as not starting.

### 3. RISK / nit: the re-attach way on says "it runs in tmux session X" when it does not

- Where: `src-go/internal/teams/seatchoice/seatchoice.go:414-417`.
- What it does: every held seat gets "which holds a seat: it runs in tmux session X; attach it
  with: tmux -L ccy attach-session -t =X". A held seat may only be restorable (not live), and
  then the attach fails with "can't find session". `Seat.Live` is now available but is not used
  to choose the wording.
- Suggested fix: when `!s.Live && !s.Starting(nowMS)`, lead with the restore line and leave out
  the attach command (or say "not running now").

### 4. Nit: an unresolvable checkout on the holder's record now blocks the take with a raw error

- Where: `src-go/internal/teams/seatdecl/seatdecl.go:581-588`, via `take.go:272-275`.
- What it does: if the earlier record's `Dir` no longer resolves (`EvalSymlinks` fails), the
  take fails with "seat: whether X is session Y renamed: ...". Before, it was `ErrHeld`, which
  the launchers turn into the ways on (`withWays`). The fail-closed result is right, but the
  person loses the ways on.
- Suggested fix: wrap the error so it still reads as held (`ErrHeld` plus the cause), or let
  `withWays` print the ways on for this error too.

### 5. Nit: `verbs_test` now checks "Starting up" instead of "Running now"

- Where: `src-go/internal/teams/teamchatlaunch/verbs_test.go:498-499`.
- What it does: the fixture's fresh take now falls in the starting window, so the expectation
  was changed. As a result, this end-to-end launch refusal no longer covers the "Running now"
  row. `seatchoice_test` still covers that row, so this is coverage drift, not a bug.
- Suggested fix: make the fixture's take older than `StartingWindowMS` (or give it a live
  keeper) for the "Running now" case, and add a separate case for starting.

### 6. Nit: the stat-error rule's documentation and behaviour disagree on one case (rule not registered)

- Where: `src-go/qa/rules/staterror.go:24-25` versus `:58-60`, `:64-71`.
- What it does: the doc lists "the error assigned to a variable read only after the if" under
  "Not caught". For the statement-before-the-if form, `statDropped` looks only at the if's body
  and else. So `info, err := os.Stat(p); if err != nil { ... }; return err` **is** reported, and
  that is a false positive, not a miss. The rule is not in `All()` (the 83 count comes from the
  F44 merge, commit f81e38411), which PLAN.md records as awaiting a decision. So this does not
  affect the gate today, but it would add to the 49-finding sweep.
- Suggested fix: for the statement-before form, also count reads of `errVar` in the statements
  after the if in the same block, or correct the doc.

## Checked and found sound

- `sessions/seatcheck.go` now delegates to `seatdecl.Check.Refusal`. The refusal codes are
  unchanged (`seat-not-declared`, `seat-wrong-kind`), and the unjudged sentence ("its seats X
  could not be judged: ...") matches the old text.
- `membership.KindCcy`/`KindCC` ("ccy"/"cc") match the old `prefixCcy`/`prefixCC`.
- The sweep's `RestoreRefusal` puts the seat check before the launcher and conversation checks.
  An error keeps the seat and a sentence frees it. `system.StatusUnder(h.TeamchatRoot)` is the
  same source as `sessions`' default `system.StatusRecord` (`StatusUnder("")`).
- A pool seat name that is not a handle is now an error (it was skipped before). That fails
  closed both in a restore and in the sweep.
- `system.sessionHolds` gains a live result. Its only caller is `PoolState`, and `live` is set
  only on the keeper-running path.
- `tmuxccy.AttachLine` and `seatchoice.cdWord` quoting are right. A `~/` prefix is left
  unquoted so the shell expands it.
- `clearHeld`'s new switch keeps the error check after both branches. A `Sessions` that does
  not implement `Successors` leaves the seat held.
