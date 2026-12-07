# Plan 00266 stat2 review: should-fix findings, decisions and tests

Packages tested green: metadeploy, ccyenv, ccystart, promptgit, sessions, teams/host, teamchat/member/... (keeper, whoami), and tuwunelhs under `-tags tuwunel` (`TestNotTheServer*`, `TestProcesses*`). `go build ./...` passes.

## 1. sessions declare drops the verdict (fixed)

Decision: the record is written before `restoreEnabled` is asked, so the verdict line is always printed. A failure to look at the restore unit is then reported on stderr and fails the run (exit 1); the "restore is off" note is printed only when the look succeeded.
Test: `TestDeclareStillPrintsTheVerdictWhenTheRestoreUnitCannotBeLookedAt` (a looping `default.target.wants` link). Seen red: stdout was empty.
Code: `src-go/internal/sessions/declare.go`.

## 2. promptgit holdsSelf on a dead mount (fixed)

Decision: an entry whose git cannot be looked at (EACCES, ELOOP, ENAMETOOLONG, ENOTCONN, EIO, ESTALE) cannot hold a git any shell could run, since the shell's exec would meet the same error. It is skipped (kept on PATH, as an absent one is). The errno is read in `cannotHoldAGit`, with the reason in its doc comment. Any other errno (for example EINVAL) still stops the run.
Tests: `TestPathWithoutSkipsADirectoryItCannotLookIn`, which replaces the old test that pinned the refusal and uses a self-pointing link in a parent component, and `TestCannotHoldAGitNamesTheErrnosOfAnUnreachableEntry`, which uses fake `PathError`s with ENOTCONN and EIO because a dead FUSE mount cannot be made. The old behaviour was the failing case for the first: it returned an error where the new test wants the entry kept. The second test failed to compile before the function existed.
Code: `src-go/internal/promptgit/promptgit.go`, `pathstat_test.go`.

## 3. ccystart onBus unreadable plugin or supervisor (refusal kept)

Decision: refusal is right. The old code warned only for absence ("will need a relaunch by hand" is a statement about a missing plugin). An unreadable file is a failure, not absence. For the supervisor, `missingSupervisor` and `pythonOnShell` already refuse every launch, bus or not, when the supervisor cannot be looked at, because the wrapper would run it. For the lifecycle plugin, an unreadable file is an image fault the launch cannot work around, and warning "relaunch by hand" would be wrong. No code change.
Test: I added the pinning case `the lifecycle plugin of a bus seat` to `TestAFileThatCannotBeLookedAtIsRefusedNotTakenForMissing`. It was green on first run, which is expected for a pin of existing behaviour.

## 4. whoami and keeper use fsx.Absent (fixed)

whoami: both `fs.ErrNotExist` tests (open and read) are now `fsx.Absent`. homefs wraps ENOTDIR as ErrConfig and the errno together (`%w` twice), so `fsx.Absent` matches. A run directory below a file is now 69 no-link, as an absent one is.
Test: `TestARunDirectoryBelowAFileIsAnAbsentOne`. Seen red: it exited 78 `runtime`.
keeper: `readLaunchDesired` uses `fsx.Absent`. Test: subtest `below a file is missing` in `TestDesiredAtLaunch`. Seen red with the old test: the message was "cannot be read or is not valid".
Not changed (left on purpose): `keeper/prepare.go` lines 376 (session.pid read in leftover cleanup) and 596 (lock probe). Treating ENOTDIR as absent there would make cleanup proceed on a run directory that is not a directory, which is a behaviour change beyond the finding. `vmtest/freshness.go:72,82` and `migrate/v1/record.go` (65, 194, 329) were not touched either: the finding named them low impact, and the fold rule is not in `All()` yet. A follow-up sweep should take them, since they are the same class.

## 5. keeper absent-file text (fixed)

Decision: `msgDesiredAbsent` is back to the exact old text, "the desired membership {} is missing or cannot be read". The not-absent case keeps its new text, "cannot be read or is not valid".
Test: subtest `missing keeps its exact text`, which asserts the full sentence including the path. Seen red: it said "is missing".
Code: `keeper.go`.

## 6. ccyenv.Missing says "not inside a CCY container" when it could not tell (fixed)

Decision: the `func() bool` seam is unchanged. When `inContainer()` is true, `Missing` asks `InContainerAt(workspace)` again. If that look fails it says "<tool> runs on the host, and cannot tell whether this is a CCY container: <cause>". A real container keeps the exact old sentence, so the three tests that pin it (`ccyenv`, `sessions`, `teams/host`) and the specs stay valid. `Missing` is now a wrapper over the testable `missingAt(tool, lib, workspace, inContainer)`.
Test: `TestMissingSaysItCannotTellWhenTheWorkspaceCannotBeLookedAt` (self-pointing link above the workspace). It was written together with `missingAt`, so its red state was a compile failure.

## 7. tuwunelhs scan and metadeploy eager executable

metadeploy (real regression, fixed): the old code looked at each script just before its step, and the sweep had made all three look eager. It is lazy again: triage, then deploy, then acceptance, each at its own step, so a script an earlier step makes or chmods is seen. Test: `TestAScriptTheTriageMakesIsStillRun`. Seen red: the deploy the triage made was not run. The rule-b fault recording from `b.executable` is unchanged.
tuwunelhs (fixed): a non-absent, non-ESRCH `Lstat` error aborted the whole scan, where it used to skip the pid. Under hidepid, another user's pid gives EACCES or EPERM. The new `notTheServer` skips absent, ESRCH and permission errors, since a process whose environ cannot be looked at because it is another user's is not the server this test user started. ELOOP and EIO still abort. Test: `TestNotTheServerIsAnotherUsersOrAGoneProcessOnly` (a classifier test, because EACCES cannot be made as root). It was written first and failed to compile before `notTheServer` existed. It runs only under `-tags tuwunel`; the plain lint hook cannot analyse it.

## Not in scope

The review's notes (the `statusline.innerDir` and `member/statusline/inner.go` inconsistency, and `ghaccount/app.go:1022`) were not asked for and are untouched. Nothing was committed. No rule files, table.go, version files or plan files other than this report were touched.
