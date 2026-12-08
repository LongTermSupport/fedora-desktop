# Plan 00266 stat-error class 1 widened: group E (vmtest and the qa module)

All 12 findings fixed; `go vet -vettool=statscan2` prints nothing for `./internal/vmtest/...` (module src-go) and `./...` (module src-go/qa). `go build ./...`, `go test` and `go vet` pass for the packages changed. Nothing committed.

Shared helpers: `lookAt`/`isDir`/`present` in `internal/vmtest/lab.go` (absent per `fsx.Absent`, other failure `cannot look at <path>: <err>`); the qa module cannot import `internal/fsx`, so a new `qa/internal/absent` (`absent.Is`, test `absent_test.go`) is its twin.

## internal/vmtest (test file `stat_error_test.go`)

| Site                                                               | Before: absent / failure                                      | Now                                                                     | Test                                                                                                                      |
| ------------------------------------------------------------------ | ------------------------------------------------------------- | ----------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| fetch.go:127 (stat of dest)                                        | no `-z` / failure also no `-z`, curl ran                      | absent: no `-z`; failure: refused `cannot look at <dest>`, curl not run | `TestDownloadRefusesADestinationItCannotLookAt`                                                                           |
| fetch.go:135 (stat of curl's output)                               | "not modified" if dest held / failure taken as "not modified" | failure refused                                                         | `TestDownloadRefusesAResultItCannotLookAt`                                                                                |
| lab.go:156 `isDir` (callers lab.go:194 GPG key dir, :207 checkout) | false: "is missing" / same                                    | now `(bool, error)`; failure refused with `cannot look at`              | table cases "the distribution key directory", "the checkout" in `TestAPathThatCannotBeLookedAtIsRefusedNotTakenForAbsent` |
| link.go:81 link-up                                                 | proceeds / proceeds                                           | failure refused                                                         | none (see below)                                                                                                          |
| link.go:393 link-down                                              | nothing removed, `VMTEST-LINK-DOWN` printed, exit 0 / same    | failure refused                                                         | case "link-down"                                                                                                          |
| member.go:281 member-up                                            | not on disk / not on disk                                     | failure refused                                                         | none (see below)                                                                                                          |
| member.go:501 member-down                                          | nothing removed, exit 0 / same                                | failure refused                                                         | case "member-down"                                                                                                        |

Red seen first for fetch (both), link-down, member-down, GPG dir, checkout (exit 0 or "is missing"/"does not name an existing" instead of `cannot look at`).

No test for link-up (link.go:81) and member-up (member.go:281): the same symlink loop in `links/` or `members/` is already refused one step later (`drawLinkPorts` reads `links/`; the lab setup does `MkdirAll` on `members/`), so no path reaches the decision with only that stat failing; both now read the error all the same. Direct call of `checkMemberFree` is possible but needs a cli built by hand; not done.

## src-go/qa (module)

| Site                                                                                                       | Before: absent / failure                                                         | Now                                                                                                                                                       | Test                                                                                          |
| ---------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| cmd/qa-hook-handlers/main.go:42 `isDir` (Env.IsDir, used in hookhandlers/run.go daemonDir)                 | "not a directory" or next candidate / same                                       | `Env.IsDir` is `func(string) (bool, error)`; failure is exit 2 `cannot look at <path>: ...` for HOOKS_DAEMON_ROOT_DIR, own daemon, main checkout's daemon | `TestADaemonPathThatCannotBeLookedAtIsRefused`, `TestIsDirAsksTheFileSystem` (loop)           |
| ansible/walk.go:28 `dirExists` (callers run.go Scan x2, playux.go repositoryVars, sudoers.go collectTasks) | dir skipped, or "none of the expected dirs exist" / same                         | `(bool, error)`; failure returned                                                                                                                         | `TestADirectoryThatCannotBeLookedAtIsAnError` (dirExists, collectTasks, Scan, repositoryVars) |
| deployeddrift/run.go:299, :302                                                                             | "source directory not found" / "playbooks directory not found" for a failure too | `dirPresent` helper; failure is a fatal `cannot look at <path>` (exit 2)                                                                                  | `TestE4APathThatCannotBeLookedAtIsExitTwo` (red first)                                        |
| deployeddrift/run.go:405                                                                                   | "the play that deploys it is missing" for a failure too                          | failure is a fatal `cannot look at <play>`                                                                                                                | same test                                                                                     |

The hookhandlers and ansible tests were written with the signature change, so no separate red run (they would not compile before the fix); their assertions are on the new refusal text.

## Left for the owner

- No foreign callers: `isDir` (vmtest), `dirExists` (ansible) and `Env.IsDir` (hookhandlers) have callers only in their own packages and tests.
- `qa/docs/links.go` has its own copy of the absent test (`present`); not in this group, could use `qa/internal/absent` later.
- No false alarms.
