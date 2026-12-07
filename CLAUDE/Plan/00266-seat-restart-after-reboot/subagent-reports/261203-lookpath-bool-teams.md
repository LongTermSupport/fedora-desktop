# LookPath folded to bool: ccy-teams flow, choose, login, ops

Class: a helper turns every LookPath failure into "not installed". Fixed in the teams packages
after the chooser's model (`hasTool` returns found, absent only on `exec.ErrNotFound`, else
"could not look for X: cause").

## Callers and decisions

| Site                                      | Decision                                                                                                                                        |
| ----------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| `flow.Kit.HasTool`                        | now `(bool, error)`; absent only on `exec.ErrNotFound`, otherwise `could not look for <prog>: <cause>`                                          |
| `Kit.NeedGum` / `NeedFzf` (shared `need`) | a failed look is PrintError'd as such and `Leave(ExitFailure)`; Choose/Confirm go through NeedFzf, so they refuse too                           |
| `choose.PickSeat` (gum)                   | a failed look is said (`--teams <team> asks which seat to take: could not look for gum: ...`) and ends `ExitFailure`; no seat is chosen         |
| `login.offerCopy` (wl-copy, wl-paste)     | new `clipboardToolProblem`: a failed look is said as such and the copy is not offered (password stays on screen); absent keeps the install text |
| `login.clipboardHistory` (gsettings)      | a failed look is `historyUnknown` with the error, so the existing branch refuses the offer (it no longer falls to "off" and offers the copy)    |
| `ops.hasTool` / `takePlayLock` (fzf)      | a failed look is said and the lock is not taken (`lockNotTakenError`, nothing changed); it no longer falls to the plain wait                    |

Existing tests whose fake meant "absent" now return `exec.ErrNotFound`: flow/kit_test.go (2),
choose/choose_test.go (1), login/element_test.go (1), login/password_test.go (3).

## Red tests (seen failing before the fix)

- flow: `TestAFailedLookForGumOrFzfIsNotTakenAsNotInstalled/{gum,fzf}` (said "not installed")
- choose: `TestAFailedLookForGumIsNotTakenAsNotInstalled`
- login: `TestAFailedLookForAClipboardToolIsNotTakenAsNotInstalled/{wl-copy,wl-paste,gsettings}`
- ops: `TestAFailedLookForFzfIsNotTakenAsNoFzfInTheLockWait` (took the plain wait to its bound)

Each uses a fake LookPath returning `&fs.PathError{Op: "stat", Path: "/opt/bin/x", Err: fs.ErrPermission}`
for one program.

## Result

`go vet ./internal/teams/...` is clean. `go test ./internal/teams/...` passes in flow, choose, login
and ops. Two tests fail in `internal/teams/picker` (outside this dispatch's files), because
their fake LookPath means "absent" with a plain error: `picker/picker_test.go:246`
(`errors.New("not found: " + name)`) and `:259` (`errors.New("not found")`). They must return
`exec.ErrNotFound`; the picker's NeedGum/NeedFzf now correctly report "could not look for".
Failing: `TestPickerMissingGumIsRefusedWhereItIsNeeded`, `TestPickerWithoutFzfSaysWhatInstallsIt`.
