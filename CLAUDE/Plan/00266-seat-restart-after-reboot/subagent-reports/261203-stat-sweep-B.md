# Stat-error sweep, group B

The statscan rule prints nothing for group B except the one finding left (matrixclients, below).
Build and tests pass for every changed package (gitx, promptgit, kit, reclaim, login, restart,
teamchatlaunch, board). Tests make the failure with a self-pointing symlink (ELOOP), so they run as root.

| Finding                                     | Before: absent / failure                                                  | Now                                                                                                                                    | Test                                                                                                                                    |
| ------------------------------------------- | ------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| teams/teamchatlaunch/ccrun.go:106 needFiles | "is missing" for both                                                     | failure refused as "could not be looked at (err)"; absence unchanged                                                                   | TestNeedFilesSaysAFileItCannotLookAt (red first), TestNeedFilesSaysAMissingFileIsMissing                                                |
| teams/restart/v2.go:88 and jobs.go:274      | "folder no longer exists" for both                                        | one helper `folderRefusal` in jobs.go: absence or non-dir keeps the old words, a failure says "its folder could not be looked at: err" | TestFolderRefusalTellsAFailureToLookFromAbsence (unit test of the helper, written after it; the two call sites are one-line uses of it) |
| teams/login/v2open.go:130                   | "apply wrote no launcher" for both                                        | a failure is refused with the stat error; absence unchanged                                                                            | TestAnElementApplyWhoseLauncherCannotBeLookedAtSaysSo (red first)                                                                       |
| teams/board/fetch.go:83                     | seat dir skipped for both                                                 | a failure becomes that checkout's seatRead.err, so the board prints it and says it is incomplete                                       | TestCollectSaysASeatDirectoryItCannotLookAt (red first)                                                                                 |
| teamchat/member/kit/place.go:52 Missing     | a failure counted as a missing part, so Place removed and rebuilt the kit | `Missing` returns `([]string, error)`; a failure is an error and Place stops. Callers: Place and the kit tests only                    | TestMissingSaysAKitItCannotLookAt (existing tests updated to the new signature)                                                         |
| reclaim/actions.go:391 isLink               | failure taken as "not a link", the clear went on                          | failure printed and the action refused (isLink true)                                                                                   | TestClearRefusesAPathItCannotLookAt (red first: exit 0)                                                                                 |
| gitx/repo.go:98 dirIdentity                 | failure gave "", meaning walk again or no identity                        | `dirIdentity` and `walkedAlready` return errors; `pinned` and `PromptWalked` pass them on                                              | TestDirIdentityTellsAFailureToLookFromAbsence (red: compile)                                                                            |
| gitx/repo.go:298 linkedGitDir               | refused as "not a directory" for both                                     | a failure refused as "could not be looked at: err"                                                                                     | none: `common` comes from `EvalSymlinks`, so a stat failure there is only a race, and no fixture can make one.                          |

## Left for the owner

- internal/matrixclients/list.go:237 (`List.Accepted`). It returns `[]string` with nil for "no
  consent record", and Lstat of the record's directory failing is taken as no record. That is the
  safe direction (no consent), but the failure is not said. Fixing it means changing the signature
  to return an error. The one non-test caller is `internal/lightning/lightning.go:370`, outside
  group B, so I did not edit it. A caller-side fix is to refuse on the error rather than treat nil as
  "ask for consent". Tests that use it are in `matrixclients/list_test.go`, which my group would own.
- Lint was reporting "parallel golangci-lint is running" on my edits (other agents); the hook
  result was a collision, not a finding. Not run by me: golangci-lint.
