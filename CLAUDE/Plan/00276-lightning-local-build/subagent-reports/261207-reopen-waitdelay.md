# 7 Dec run: reopen WaitDelay, environ noise, rerun

Brief: two faults from the 7 Dec laptop run of `deploy.bash` (install passed, the run aborted
before its tag and prune), the coordinator's added acceptance (reopened instances must not
inherit a pipe the launcher drops; their output goes to the journal), and a rerun that must
skip build and install. Task 3.12 of PLAN.md records it.

## 1. reopen: a launcher run with its output captured (Defence Before Fix)

**Class.** An `execx.Cmd` of a launcher (`gio launch`/`open`, `xdg-open`, `gtk-launch`,
`setsid -f`) whose stdout or stderr is not an `*os.File`. The launched program inherits the
stream; a non-file stream is a pipe the runner copies from, which the program never closes, so
the run waits out `WaitDelay` and fails a launch that worked, and the program then writes into a
pipe nobody reads (the 5 reopened instances logged nothing to the journal since).

**Rule.** `project_launcher_output_captured` (`src-go/qa/rules/launcheroutput.go`), registered in
`All()` (92 rules), `scope.go` and `rule-scopes.tsv` (generic), catalogued with its section in
`CLAUDE/GoProjectRules.md`. Judges `execx.Cmd` literals whose constant words hold a launcher
anywhere (so `systemd-run ... -- setsid -w gio launch` counts); both streams must have static
type `*os.File`, in the literal or assigned to its variable in the same function.

- Red, fixture `testdata/launcheroutput`: 6 findings (the captured reopen, `io.Discard`, an
  interface stream, a buffer, one stream assigned later, a wrapped launcher); clean forms beside.
- Red, real tree (driver as `go vet -vettool`, both modules): 3 findings:
  `internal/lightning/restart.go` (the defect), `internal/ftpcamera/upload.go` (geeqie under
  `setsid -f` with `io.Discard`: the same WaitDelay failure, reported as "geeqie could not be
  started"), `internal/open/launch.go` (`gio launch` on `Env.Stdout`, an `io.Writer`).
- Green: 0 findings in both modules; golangci-lint clean on the touched packages.

**Fixes, each test first and seen red.**

- lightning reopen now runs `systemd-cat --identifier=<launcher name> systemd-run --user --scope --quiet --collect -- gio launch <launcher>`, given `/dev/null`. gio, and the instance it
  starts, get journal streams (as a start from the desktop has), in a user scope of its own (the
  deploy's terminal scope does not own the instance). Success stays the existing process check
  (L26). A failed launch names `journalctl --user -t <id>`. Test
  `TestL24ReopenLaunchesWithNoCapturedOutput`; L24 in `lightning.go` updated.
- ftp-camera's geeqie gets `/dev/null` (`TestViewer`).
- open's `Env` gains `LaunchOut`/`LaunchErr *os.File` (the terminal in `NewEnv`), behaviour
  unchanged in production (`TestSetDefaultRegistersThenLaunches`).

## 2. start-check scan: unreadable or ended pids

`llb_smoke_holds` let bash's redirect print "Permission denied" / "No such process". It now has
`grep -qzxF` open the environ itself and classifies its message (LC_ALL=C): Permission denied,
No such process, No such file or directory are a skipped pid, silently; any other failure prints
`[FAIL] the environment of pid N could not be read` and returns 2, which `llb_smoke_left` and
`llb_smoke_reap` turn into a failed run. Tests `test_unreadable_and_ended_pids_are_skipped_silently`
and `test_any_other_environ_read_failure_fails_by_pid` (a `grep` fault hook in the harness: the
tests run as root, which no file mode refuses). Not shown red against the old code: its fault
came from the redirect, which the hook cannot reach; the 7 Dec log is the red. Plan-folder
scripts are exempt from the bash limits.

## 3. rerun with the build installed

It did not skip the build: `llb_build_legs` ran flatpak-builder before `llb_decide_install` found
the build current. `llb_build_legs` now reads the installed build first and returns ("no build")
when it is the commit to build; the install legs' `current` path then runs the reopen, the tag
and the prune only. Test `test_a_rerun_with_the_build_installed_builds_nothing`, seen red (it
built).

## Verification

- `go test` of `internal/lightning/...`, `internal/ftpcamera`, `internal/open`, `qa/rules`: pass.
- The plan's tests (`test_build_cycle`, `test_install_deferred`, `test_build_memory_limit`,
  `test_lightning_manifest_check`): pass.
- The meta-deploy entry `00276-lightning-local-build` is still queued; no queue change needed.
