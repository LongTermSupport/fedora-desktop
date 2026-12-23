# ftpcamera: onPath folded a failed lookup into "not installed"

Class: a helper reducing `exec.LookPath`'s error to a bool, so every failure (a PATH entry that
cannot be looked at gives a permission error) took the "absent" branch.

## Change

`(*cli).onPath` in `src-go/internal/ftpcamera/app.go` now returns `(bool, error)`: found is
true/nil; `false/nil` only when `errors.Is(err, exec.ErrNotFound)`; anything else is the error
`could not look for <prog>: <cause>`. A small `needOnPath(name, absentMsg)` serves the
callers that fail when a program is missing.

## Each caller

| Caller                                              | Failed lookup now                                                                                                                                                                       |
| --------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `sort.go` sortPass (exiftool)                       | fails the pass: `ERROR: could not look for exiftool: ...`                                                                                                                               |
| `remote.go` (rclone)                                | fails: `ERROR: could not look for rclone: ...`                                                                                                                                          |
| `server.go` checkViewer (geeqie)                    | fails the viewer check with the cause                                                                                                                                                   |
| `server.go` hotspot (nmcli)                         | fails `--hotspot` with the cause                                                                                                                                                        |
| `app.go` inhibit (systemd-inhibit)                  | exit 1 with the cause; the run does not carry on without the suspend lock                                                                                                               |
| `args.go` chooser (gum, fzf)                        | `chooser` returns `(ask, error)`; a failed look ends the launcher with the cause. Neither installed is the sentinel `errNoPicker`, which keeps the "TUI unavailable" note               |
| `verify.go` completeness                            | takes `func(string) (bool, error)`; a failed look is `unverifiable` with the cause as reason (sort.go and upload.go already print that reason); sort.go:292 and upload.go:121 unchanged |
| `network.go` detectHotspot (nmcli), detectWifi (iw) | optional probes: warn `WARNING: could not look for X: ..., so no hotspot is used` / `so the WiFi band is unknown`, then return empty as before; absent stays silent                     |
| `network.go` AP-mode fallback (iw)                  | returns the nmcli error joined with the lookup error                                                                                                                                    |
| `teardown.go` (rclone-tail)                         | prints the cause in yellow instead of "not installed"; absent keeps its hint                                                                                                            |

## Tests

New `lookfail_test.go` (kit gained `lookFail` / `lookFails`, a lookup failing with
`&fs.PathError{Op:"stat", Path:"/opt/bin/<n>", Err: fs.ErrPermission}`):
`TestFailedLookupRefusesSortPass`, `...Rclone`, `...Viewer`, `...Hotspot`, `...Inhibit`,
`...LauncherPicker` (gum and fzf), `TestFailedLookupSaidByOptionalProbes`; and
`TestCompletenessFailedLookupIsNotAbsent` in `verify_test.go`. Red run on the unchanged code: all
seven kit tests failed (they printed "not found", took the no-picker branch, or said nothing);
the completeness test is red by compile error (new signature). The inhibit test needed a config
file added after the first red run, because the run stopped at the missing config before the
inhibit step; its red is therefore not shown separately. Existing fakes already
returned `exec.ErrNotFound` for "absent"; `have()` in `verify_test.go` took the new signature.

## Result

See the final run recorded in `untracked/scratch/ftp-green.txt` of the worktree
(`go test ./internal/ftpcamera`, `go vet ./internal/ftpcamera`).
