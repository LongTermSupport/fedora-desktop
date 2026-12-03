# Correctness review, Plan 00266 Phase B (B.1, B.2 checkout/token, B.4) and the A.7 tail

Range reviewed: `f08302e80..9013eee28` (worktree `untracked/wt266b`), Go under `src-go/` and what it calls.
Targeted tests run (`go test -p 2` on seatsweep, teamchat/sweep, conversation, sessions, boottime,
teamchatlaunch): all pass.

## Findings

### 1. medium: the sweep's stranded judge releases a seat on any StartPlan error, transient ones included

`src-go/internal/teams/seatsweep/stranded.go:54-58`, wired at `src-go/internal/teams/app.go:676`.
`Refusal` is `conversation.StartPlan(...)`'s error, and every non-nil error counts as "a restore
would not start it" → `stranded=true` → the seat is released with its notice. StartPlan's error is
not only a record-level refusal: `byHand(rec, err)` also wraps I/O failures (a transcript dir or
seat-record dir that returns EACCES/EIO, `registry.Dir` failing, `ownedNames` failing to read the
registry, `system.Resolve` failing, `supervisorShipped` stat errors inside `ResumeArgs`). The
judge's own contract (sweep.go:30-35, "a holding it cannot judge is an error, and the holding is
kept"; `TestJudgeErrorsAreNeverAStranding`) is held for Boot and Record but not for this third
seam. Trigger: after a reboot, the per-minute sweep runs before a slow or briefly unreadable mount
(an encrypted home, a NAS checkout) is up; `recordedElsewhere`'s `os.ReadDir` fails with a
non-ENOENT error → StartPlan errors → the seat is released, and the later restore of that session
finds its seat taken or gone. The fix is to strand only on the refusal classes (`*SeatError`,
`*ElsewhereError`, `*ArgsError`, the not-recorded/no-transcript family) and return any other
error as the judge's error. No test exercises a non-refusal StartPlan error.

### 2. medium: the stranded judge ignores restore's other refusals, so those seats are still held for ever

`stranded.go:55` asks only StartPlan, but `sessions.planRestore` (restore.go:172-197) refuses
earlier, before StartPlan: `directory-gone`, the new `checkout-refused` / `token-not-a-name`
(`recordRefusal`), and `launcher-unknown`. A record refused only by one of those (for example a
record whose `--token` is a path, or whose directory is now a symbolic link or is not a git work
tree) passes StartPlan, so `Stranded` says "not stranded" and the seat stays held by a session no
restore will ever start. That is the defect B.4 exists to remove. The exception the plan wants
(cc `claude-config-unapproved` keeps its seat) is the only refusal that should be left out.
Trigger: a record whose `--token /abs/path` is now `token-not-a-name`, with its hold from before
the reboot and no keeper → the seat is never freed.

### 3. medium: `seats conversation --set` cannot record a cc conversation for seats with no cc record, which the #431 repair advice now hands to cc records

`src-go/internal/conversation/seatrecord.go:247-273` (`SeatsLauncher`) and
`src-go/internal/teams/seatconversation.go:73-88`. The launcher comes only from the seats'
existing records, `ccy` when none. `elsewhereError` (elsewhere.go:131) tells a seated record,
cc's included, to repair with `ccy-teams seats conversation <teams> --set <id>`. For a cc record
whose seats have no record yet (or only ccy records), `--set` looks for `<id>` in ccy's
transcript directory of the checkout, not under `~/.claude/projects/`, and refuses "not there";
had it succeeded it would write a ccy record that the cc restore then refuses as
`CaseOtherLauncher`. There is no way to say which launcher `--set` is for. Trigger: a renamed
host `cc --teams 4@alpha` session (B.3 case) → the restore prints the `--set` repair → it fails.
Not tested (`TestSeatsLauncherIsTheirRecordsLauncher` checks only the lookup, never `--set` for a
cc id with no record).

### 4. medium: a marked (fresh-if-no-conversation) seated record whose seats last ran under the other launcher is started fresh, not refused

`src-go/internal/conversation/start.go:51-79`. When the session's own record is missing,
`bySeats` returns the new `CaseOtherLauncher` `SeatError`, which is joined with `%w` to the
not-recorded error. `errors.Is(err, errNotRecorded)` is still true, so line 74 takes the fresh
branch for a record with `FreshIfNoConversation` (and for ccy adds `--fresh`). The seats do name
a conversation (the other launcher's), and `CaseOtherLauncher`'s own text says fresh is only "on
purpose with --fresh"; the doc comment at start.go:37-40 says a seated record "is never started
fresh while its seats name a conversation". Trigger: a ccy seated record declared fresh, its seats
last run by host cc, its own record removed by a clean end → reboot → restore starts ccy fresh,
leaving the cc conversation behind without asking. The same path already applied to
`CaseAmbiguous` and `CaseNoTranscript` before this range, but `CaseOtherLauncher` is new here and
is the common case for a seat moved between ccy and cc. Also, the sweep judge sees StartPlan
succeed, so that seat is never released either. No test of a marked record with an other-launcher
seat record.

### 5. low: checkoutRefusal checks only the last path component for a link, and uses lexical paths for the home and .git tests

`src-go/internal/sessions/recordcheck.go:513-540`. `os.Lstat(dir)` catches only a symlinked leaf;
the home comparison and the `.git` walk use `filepath.Clean`/`filepath.Dir` on the unresolved
path. Trigger: `Dir=/home/u/repo/l/u` where `repo/l -> /home` (a link a container can create
inside its checkout). The leaf is a real directory (it is `/home/u`), the lexical home test
misses, and the walk finds `/home/u/repo/.git` → accepted, so the session starts in the home
directory, which is the case B.2 says it refuses. The same lexical comparison misses a home
reached by another path (for example `HOME=/home/u` with `/home -> var/home` and a record
written as `/var/home/u` in a dotfiles-git home). Records are host-written (`~/.local/state/ccy/ sessions`), so this needs the host user's cwd to have gone through the link. `filepath.EvalSymlinks`
on both `dir` and `HOME` before the tests (and a refusal when the resolved path differs from the
recorded one) closes it. Not tested.

### 6. low: a cc-run seat-record sync failure now replaces claude's exit status with an error

`src-go/internal/teams/teamchatlaunch/ccrun.go:306-309`. `errors.Join(synced, ccEnd(...))` →
`return 0, err` when only the sync failed (for example an unreadable seat-record lock). `ccEnd`
still runs (sound), but the run's result is now the error, not claude's exit code. This is the
same as bus-disconnected's ccy handling, so it is probably intended. Noted, not a defect claim.

## Checked and sound

- `boottime.Read`: same parsing as both replaced copies; `btime 0` is now refused in buildlock
  (was accepted), which is correct. The setgoing error wording doubles "the boot time" (cosmetic).
- `RecordSeatsOf` / `readSeatRecord`: only `""`/`"cc"` written and accepted; `"ccy"` refused on read
  as not a record, which matches the writer. Older readers still read ccy records (no field).
- `fromSeatRecords`: mixed launchers → `CaseAmbiguous`; other launcher → `CaseOtherLauncher` before
  the transcript lookup; the transcript is looked up in the start's launcher's dir.
- `sweep.one` refactor: actions and errors unchanged for every old path; the stranded check runs
  only for complete, restorable holdings, before desire; the release goes through the same
  `store.Release` with the session (notice kept).
- `Judge` order (boot, keeper, record) is as documented; a `KeeperRefused` lock keeps the seat; boot
  and record errors are errors (tested).
- `ccRunTeamchat`: the sync runs before `ccEnd` forgets the session's state, with `KindCC`; a sync
  error does not skip `ccEnd`. `busDisconnected` is ccy-only (only claude-yolo's lib calls it), so
  `KindCcy` there is right.
- `claudeConfigRefusal`: only for `cc` records, runs after StartPlan, and a non-refusal error is
  still refused (fail closed). The A.7 residuals (hook scripts, rules/agents/commands/skills) are
  already logged as an owner question in PLAN.md; not repeated here.
- `recordRefusal` token test: `ValidName` rejects any path or `..`; the `--token=` form is refused
  earlier by `ReplayRefusal` (unknown flag), so it cannot slip past `recordedToken`.
