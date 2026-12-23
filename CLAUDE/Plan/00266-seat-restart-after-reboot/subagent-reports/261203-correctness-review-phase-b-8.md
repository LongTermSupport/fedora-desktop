# Correctness review: Phase B, through Task B.8 (src-go)

Range: `git diff 3d19f00d0 HEAD` in the review worktree, the branch's own commits of
`f08302e80..HEAD`. Most of that range was covered by the earlier correctness reviews
(`261203-review-correctness-phase-b.md`, `-phase-b-4.md`, `-phase-b-5.md`). This pass looked
hardest at what came after them: the B.5-B.7 review fixes (5c0ef1c29), the two test fixes
(4673b4f17, 70b853b58) and Task B.8 (ed6df446f). It also read the seat sweep's stranded judge
again. `go test -run 'SeatsRecent|DispatchSeatsRecent' ./internal/teams/` passes.

## Findings

### 1. MEDIUM: `seats recent` can list a seat whose record belongs to the other kind, and resuming it is refused

- `src-go/internal/teams/seatrecent.go:126-131` (`ranHere`)
- `src-go/internal/conversation/seatrecord.go:87-89` and `:435`

The seat counter is kept per handle prefix, and the prefix includes the type: `proto.Handle.Prefix`
is `<repo>+<site>.<type>` (`proto/ids.go:133-134`; `restore/merge.go:209` counts by it). So one
team in one checkout can have both a podman seat `1` and a host seat `1`. The seat record does
not include the kind. It is `.claude/ccy/seat-conversations/<team>/<seat>.json`, and `SeatRan`
looks it up by team and seat name only. Its `Launcher` field is read but never returned through
`LastRan`.

`ranHere` asks `LastRan(checkout, team, s.Name)` for the seats of both kinds. Both seat `1`s
therefore get the same `LastRanMS` and prompt, and both are listed as resumable.

**Scenario:** a podman seat `1@alpha` ran here. A host seat `1@alpha` also exists, and the
recorded conversation is ccy's. `seats recent` shows two rows with the same time and prompt,
one with "cc, on this machine". The person picks the cc row, and the command runs
`cc --teams 1@alpha`. The seat-resume of that launch finds a record whose launcher is ccy
(`SeatError` "another launcher's", #448) and refuses. The list has offered something it cannot
do.

The restore's seat pass has the same mix-up (`sessions/seatpass.go:124-135`). With the record
written by ccy, it tells the person "the restore starts ccy seats only; run ccy-teams seats
recent" for a host seat that never ran. It may also skip starting the podman seat if the host
seat is visited first; the order is unsure.

**Fix:** have `LastRan` (and the chooser's `Teamchat.LastRan`) return `Ran.Launcher`, and in
`ranHere` keep a seat only when `Ran.Launcher == seatchoice.Launcher(kind)`. Do the same in
`seatpass.seat`. The underlying problem is a seat record keyed without its kind. Name that as
the defect class, either by adding the kind to the record path or by refusing a pool where two
kinds share one seat name. Add a test fixture with the same seat name in both kinds; the current
one (`seatrecent_test.go:63-64`) uses 1 and 2 for podman and 3 for host, which hides this.

I did not check whether seat issuance actually hands out the same number to two kinds in one
team today. The prefix includes the type, so it looks possible.

### 2. LOW-MEDIUM: the restore sends a host seat whose transcript is gone to `seats recent`, which does not list it

- `src-go/internal/sessions/seatpass.go:129-139`

The host branch (`kind == KindHost`) comes before the `ran.MS == 0` branch. A host seat with a
record but no transcript is told "run ccy-teams seats recent there to resume it with cc".
`SeatRecent.ranHere` keeps only `s.Used()` seats (`LastRanMS > 0`), so that seat is not listed.
If it is the only one, the person sees "No seat has run in this checkout yet" right after the
restore pointed them there.

**Fix:** check `ran.MS == 0` first for both kinds. For a host seat, name `cc --teams <team>`
(the chooser), as the ccy branch names `ccy --teams <team>`. Add a seatpass test for a host seat
with no transcript.

### 3. LOW: `sessionname.Predates` misjudges two edges

- `src-go/internal/teams/sessionname/sessionname.go:192-210`

**a. Too strict.** It refuses any earlier name that starts with `<launcher>-<team>-`. A project
whose name starts with the team's name is caught by this: team `alpha`, project `alpha-site`,
old name `ccy-alpha-site`. Its earlier name is never taken for a rename, so the renamed launch
stays refused by its own predecessor, which is the original #448 defect 2 for that layout. The
fix fails safe here.

**b. Too lenient.** N4 is judged with seat numbers, not roles (the doc says so). Suppose the
role-labelled name is over `MaxLen` but the numbered one is not. The session that got today's
plain `<launcher>-<project>` name (N4) is then taken as "predating". A second launch in the same
seats can take the seat of that restorable or starting session, the very bug review 5 finding 1
fixed. It needs project and team names near the 120-character limit, so it is unlikely.

**c. Team-alone records.** An earlier record whose `--teams` is a team alone (`alpha`; cc
passes the list as typed, N3) makes `parseSeats` fail, so `Predates` is false. A pre-3.124.55
cc session launched as `cc --teams alpha` is therefore never recognised as renamed.
`namesSeat` accepts team-alone for both records, but `Predates` now quietly limits that to the
later one. The new doc says so ("the team alone for later"), so this may be intended. It is
worth a test either way.

**Fix:** for (a), compare against the names N1 would give (`NameBy` with the labels, or every
label form) instead of a prefix test. For (b), compute the N4 check with the role labels where
the record's checkout can be read. Otherwise record it as a known gap in N8.

### 4. LOW: `btime` moves when the wall clock is stepped, so the starting and stranded judgements can flip

- `src-go/internal/boottime/boottime.go`
- `src-go/internal/teams/seatchoice/seatchoice.go:71-80`
- `src-go/internal/teams/seatsweep/stranded.go:98-101`

The kernel computes `/proc/stat` `btime` as the current wall clock minus uptime, so it moves
when NTP steps the clock.

**Scenario:** the RTC runs slow. A seat is taken just after boot, then NTP steps the clock
forward by several minutes. `btime` moves later than the hold's `since_ms`. `Starting` becomes
false, and the row reads "Not running ... restore it" for a session that is still starting.
The way on is then a restore, which would start a second copy, though the take refuses that.
The stranded judge would also treat the hold as from before this boot. It frees the seat only
if a restore would refuse the record, so the harm there is small.

**Fix (optional):** give a margin (for example, a hold within 60 s before `btime` counts as
this boot), or compare against the boot ID (`/proc/sys/kernel/random/boot_id`) if the hold
records it.

### 5. LOW: `seats recent` reads its checkout and its pool through two different lookups

- `src-go/internal/teams/app.go`, `newSeatRecent`

`Checkout` comes from `h.Checkouts.Find(ctx, "")`, which is then used for `LastRan`. `Pool` and
`Teams` (`system.Cmd.PoolState` and `PoolTeams`) find the checkout again on their own, through
`Here(c.Getenv, c.Getwd)`. If the two disagree (a symlinked path, a nested repository, a linked
worktree), the seats of one checkout get the last-run times of the other. The chooser has the
same split, so this is not new to B.8. `TestDispatchSeatsRecent` checks only that the fields
are not nil, so no test covers the wiring.

**Fix:** pass the resolved checkout key into the pool lookup, or test that both lookups agree
for a subdirectory and a symlinked checkout.

### 6. LOW: the restore-askpass suite's project is now outside `GIT_CEILING_DIRECTORIES`

- `scripts/test-ccy-restore-askpass.bash:70-76, 483`

`PROJ` now lives under `mktemp -t` (that is, `$TMPDIR` or `/tmp`). `GIT_CEILING_DIRECTORIES` is
still `$REPO_ROOT/untracked`, so the comment "git must not read the checkout's own remote and
config" no longer holds for the sessions' checkout. If any directory above the temp directory
is a git work tree (a CI runner or container with `/` under git), git commands run in `PROJ`
would read it.

**Fix:** add `$OUTSIDE` to `GIT_CEILING_DIRECTORIES` (it takes a colon-separated list), or
`git init` the project so it is a work tree of its own.

### 7. NIT: a team taken down between `PoolTeams` and `PoolState` fails all of `seats recent`

- `src-go/internal/teams/seatrecent.go:122-125`

`PoolTeams` skips teams with `ErrTeamGone`. `PoolState` calls `Life` again and returns that
error, which `ranHere` turns into exit 1. This is a narrow race. Skipping `ErrTeamGone` in
`ranHere` would match `PoolTeams`.

## Checked and found sound

- **B.8 run path.** `execx.Cmd.Dir` is honoured by the exec path (`execx/exec.go:109-113`
  chdirs before the exec), so the launcher runs in the checkout. `cc --teams <seat>@<team>` is
  valid grammar (`files/var/local/claude-code/cc` and `cc-teams.bash`). A held seat never
  reaches the exec, and `term.ExitBusy` is 75. Leave and back say "Nothing resumed." and exit 0.
  A tag the picker never offered is refused. With no terminal, the list goes to stdout, the
  notice to stderr, and nothing starts.
- **A held host seat that is stopped.** It is held only while its registry record is kept
  (`system.sessionHolds`), so its way on, `ccy-sessions restore`, reaches a record the restore
  handles (B.1). The restore and `seats recent` do not send each other round in a loop.
- **`boottime.ReadMS`.** It returns 0 together with the error, and every caller checks the
  error before using the value. `teamchatlaunch.Verbs.withWays` folds the boot-time error into
  each team's line instead of dropping it. The only other `Verbs` construction,
  `sessions/cards.go`, never reaches `withWays`.
- **`seatdecl.Renamed`.** The `Predates` check runs before either checkout is resolved, so
  review 5's finding 4 (a raw error on an unresolvable checkout) now applies only to genuine
  rename candidates.
- **The cc-claude main test (70b853b58).** It now runs in a symlink-resolved temporary checkout
  with its own state directory, which exercises the dispatch path without the repository's own
  CLAUDE.md files.
