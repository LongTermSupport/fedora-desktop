# reclaim: `have` folded a failed PATH look into "absent"

`have(name)` in `src-go/internal/reclaim/app.go` now returns `(found, ok bool)`. A look that
fails with anything but `exec.ErrNotFound` prints `reclaim: could not look for <prog>: <cause>`
on stderr (`failf`) and returns ok=false. Every caller refuses or fails the step on !ok, and
never takes the absent branch.

## Callers

| Site                                | Decision on a failed look                                                           |
| ----------------------------------- | ----------------------------------------------------------------------------------- |
| menu.go ncdu note                   | label `(could not look for ncdu)` instead of "du summary"                           |
| menu.go flatpak note                | label `(could not look for flatpak)` instead of "(flatpak absent)"                  |
| menu.go enginesNote                 | label `(could not look for podman)` or `(could not look for docker)` instead of "-" |
| containers.go pruneContainers       | return false (action failed) before any engine is chosen                            |
| report.go podman storage            | section skipped, report marked incomplete (exit 1)                                  |
| report.go duf                       | `filesystems` returns ("", false): no silent fall-back to df                        |
| report.go journalLine               | "journal: usage unavailable", false (not "journalctl not present")                  |
| actions.go ncdu (analyse)           | return false: no du fall-back                                                       |
| actions.go baobab                   | step marked not done; baobab not offered                                            |
| actions.go journal                  | return false                                                                        |
| actions.go rootReady (sudo)         | return false                                                                        |
| actions.go flatpak                  | return false                                                                        |
| actions.go trash (trash-empty)      | return false: no manual trash-directory fall-back                                   |
| actions.go sweep podman and flatpak | sweep marked not done; the step is not added                                        |

## Tests

New `lookfail_test.go`, with `world.lookFails` and a fake LookPath that returns a
`*fs.PathError` wrapping `fs.ErrPermission`. Absent programs now return `exec.ErrNotFound`
in `world_test.go`.

Red before the fix (seen failing):

- TestFailedLookRefusesTheAction (subtests flatpak, journalctl, sudo, engines, trash)
- TestFailedLookShowsInMenuNotes
- TestFailedLookOfNcduDoesNotFallBack
- TestFailedLookInReport

Result: `go vet ./internal/reclaim` clean, `go test ./internal/reclaim` ok.
The sweep and baobab paths have no dedicated red test.
