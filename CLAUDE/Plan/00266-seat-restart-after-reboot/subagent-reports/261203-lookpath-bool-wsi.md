# wsi: LookPath folded to a bool (DBF class sweep)

Class: `has(name) bool` returned `err == nil`, so a failed look (a PATH entry that cannot be
looked at) took the "not installed" branch.

## Fix (src-go/internal/wsi/prepare.go, transcribe.go)

`has` is replaced by `onPath(name) (bool, error)` (true+nil found; false+nil only for
`exec.ErrNotFound`; else `could not look for <prog>: <cause>`) and `missing(ctx, name)`, which
fails the step with that message through `r.fail` and otherwise returns "absent".

| Caller                                     | Decision                                                                                                                          |
| ------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------- |
| preflight: pw-record, sox, soxi            | failed look fails preflight (exit 1, recorder not started) with "could not look for X"; absent keeps "Required command not found" |
| preflight: transcriber (no `--server`)     | same                                                                                                                              |
| pasteTools: ydotool (auto-paste)           | looked up first; a failed look fails; absent keeps "ydotool not found"                                                            |
| pasteTools: wl-copy (Wayland), xsel (X11)  | switch on session; failed look fails; absent keeps the old message                                                                |
| transcribe.go claude(): wsi-claude-process | failed look fails the step with "could not look for ..."                                                                          |

Existing tests needed no change: the kit's fake already returns `exec.ErrNotFound` for
`missing` and a separate error for `lookFails`.

## Red tests (written first, seen failing)

- TestW12AFailedLookupIsNotTakenAsNotInstalled (sox, whisper, ydotool, wl-copy, xsel subtests):
  red showed "Required command not found: sox" etc. instead of "could not look for ...".
- TestW23AFailedLookupOfTheClaudeHelperIsNotTakenAsNotInstalled: red showed "wsi-claude-process
  not found".

## Result

See the final message; `go test ./internal/wsi` and `go vet ./internal/wsi` run in the background
(output in untracked/scratch/wsi-green.txt). A concurrent golangci-lint from the edit hook was
refused ("parallel golangci-lint is running"), so lint was not run by this agent.
