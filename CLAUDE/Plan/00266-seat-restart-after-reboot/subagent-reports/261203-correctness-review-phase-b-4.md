# Correctness review: dc38de486..f40849da3 (Phase B review findings + Task B.2 seats)

Reviewer: independent subagent. Scope: correctness only. Commits 69f064e2f, f40849da3.

Tests run (all pass): `go test -p 2` over `internal/conversation`, `internal/sessions`,
`internal/registry`, `internal/teams`, `internal/teams/seatsweep`,
`internal/teams/teamchatlaunch`; `qa/rules -run Transcript` (nested module).

Nothing high severity found. The refactors (`ForSeats` -> `ForSeatsOf`, `RecordSeats` ->
`RecordSeatsOf`, `checkoutOf` -> `CheckoutOf`, `checkoutRefusal`/`recordedToken` moved to
`registry`) are behaviour-preserving: every former ccy-default caller now passes
`membership.KindCcy`. `StartPlan`'s `!otherLauncher(err)` guard is correct and needed, because
`bySeats`' error is joined with `errNotRecorded`, so `errors.Is` matched. The version bumps are
consistent: 426 -> 427 in 69f064e2f, 427 -> 428 in f40849da3, each with its own changelog entry.

## Findings

### 1. `seats conversation` falls back to ccy for unrecorded seats; the comment justifying it is false (medium)

`src-go/internal/teams/seatconversation.go:55-59`. When no seat of the list has a seat record,
the plain query sets `launcher = membership.KindCcy`. The comment says "a host cc session's end
always writes its seats' records". That is only true when `ccRunTeamchat` reaches its end.
`syncSeats` runs after `Foreground` returns, so it covers SIGHUP and SIGTERM. It does not cover
SIGKILL, an OOM kill, a power loss or a hard reset, which are this plan's reboot cases. It also
does not cover a sync that fails: finding 7's own case, `syncErr` "disk full", leaves no record.

Failure scenario: a host cc seat `1@alpha` runs. The host loses power, so `syncSeats` never runs
and no seat record exists. `ccy-teams seats conversation alpha` takes ccy. `ForSeatsOf(ccy, ...)`
builds a `Prefix: ccy` record for the cc session found through `v2Sessions` and reads its
conversation and transcript where ccy keeps them, so it does not find the cc conversation. The
query refuses, and `WaysOn(ccy, ...)` names `ccy --teams alpha ... --rebind / --fresh`. That is
the wrong launcher, and finding 5 was meant to stop exactly this. The restore path is not
affected, because `bySeats` uses `rec.Prefix`.

Suggested direction: with no seat record, ask the session records which launcher they are
(the session record's prefix), or try both as `RepairLauncher` does. At the least, correct the
comment. Confidence: medium. I did not trace whether `v2Sessions` could pick up a cc session's
registry record under a ccy prefix by luck. The fallback and the false comment are certain.

### 2. A seat check that cannot run is reported as `seat-not-declared` (low/medium)

`src-go/internal/sessions/seatcheck.go:31` and `:40`. If `recordPool` fails (EvalSymlinks,
CheckoutKeyOf, StateHome or SeatStore) or `PoolSeats` or `TeamStatus` returns an error, the plan
is `why: seat-not-declared`. `docs/ccy.md:566` defines `seat-not-declared` as "a teamchat seat of
its `--teams` this checkout's pool does not have".

Failure scenario: the seat store is briefly unreadable at boot, for example XDG_STATE_HOME is not
set up yet or a permission error occurs. `restore --check` then prints
`UNRESTORABLE seat-not-declared` for seats that are declared. Anything that branches on the reason
code (the manifest, an operator following the doc) is misled, because the doc says "add a seat"
and the real fault is an unreadable store. The sentence does say "could not be judged", but the
code does not. Use a distinct reason (for example `seat-check-failed`), or document it.

### 3. `RepairLauncher` treats every `TranscriptOf` error as "not under this launcher" (low)

`src-go/internal/conversation/seatrecord.go:481-484`. With no seat record, an error from either
launcher's `TranscriptOf` is collected as `missing`, whatever its cause: an I/O or permission
error, or an unset HOME for the cc directory. If the ccy lookup fails for such a reason and the
cc transcript exists, `len(found)==1` and the repair records cc without telling the user the ccy
side could not be checked. This defeats the "under both launchers is refused" rule. Only a
definite not-found should count as absent; any other error should fail the repair. Confidence:
medium. I did not check which errors `TranscriptOf` wraps.

### 4. The seat sweep does not judge `seat-wrong-kind` (low, unsure)

`src-go/internal/teams/seatsweep/stranded.go:49-81`. Changelog 3.124.427 says the sweep frees a
seat whose record a restore refuses, "judged by the same code". After f40849da3 a restore also
refuses `seat-wrong-kind`, but `RestoreRefusal` has no seats check. A seat held by a record that
restore now refuses as wrong-kind is therefore kept by the sweep forever. This is only reachable
if a holding can exist across kinds, for example a seat's kind changed after it was taken. I did
not verify whether that is possible, so treat this as a consistency question, not a confirmed
bug. Changelog 3.124.428 does not claim the sweep, so no doc contradicts it.

### 5. Untested branches of new code (low)

- `seatcheck.go:90-95`: a team with no pool seat in this checkout but with a status record (the
  `seat-not-declared` "this checkout has no seat of team ..." sentence). The test covers only the
  agent-bus side (`ccy-v1`, no status record).
- `seatcheck.go:119-121`: a team named alone with no seat of the record's kind (`seat-wrong-kind`
  for a bare team). `ccy-team` passes only because a podman seat exists, and no cc bare-team
  record is tested.
- The pool, PoolSeats and TeamStatus error paths (finding 2) have no test.
- `ccrun.go`: a failing `ccEnd` (as opposed to `syncSeats`) is untested. The exit != 0 path where
  writing to stderr itself fails is untested.
- `seatsweep.RestoreRefusal`: the `CheckoutRefusal` error path (HOME unset, so the seat is kept)
  is untested.

### 6. Minor: the token-refusal text differs between restore and sweep (nit)

Restore says `tokens.ErrBadName.Error()` (`recordcheck.go:27`) and ignores the `why` it was
given. The sweep says the `why` from `TokenNameRefusal`, which is `tokens.ValidName`'s full error
(`stranded.go:61`). Both name the same refusal, so the outcome is right, but the "same code"
claim holds for the decision only, not the words.

## Checked and found correct

- `CheckoutRefusal`: moving it changed only its error shape. The restore keeps a "cannot judge"
  as a refusal (the documented choice) and the sweep keeps the seat (the documented choice).
- `LaunchFile`: a slash token returns not-found. It is reachable only after `recordRefusal`, which
  refuses slash tokens first, so no `token-gone` is mislabelled.
- `ccRunTeamchat`'s exit logic matches its test and comment: (claude 0, sync fails) gives
  ExitFailure with the error. (claude != 0) gives claude's status, with the sync error printed.
  The end still runs after a failed sync, because `errors.Join` evaluates both.
- `constantLauncher` analyzer and its fixture: the test passes. The "Red, real tree" lines cited
  in GoProjectRules.md are pre-fix positions and could not be re-verified at HEAD (expected).
