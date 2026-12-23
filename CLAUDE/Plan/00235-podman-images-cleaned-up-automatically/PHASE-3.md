# Plan 00235: Phase 3 task detail

Moved out of [PLAN.md](PLAN.md) to keep it under the size limit; PLAN.md keeps each task's
summary and status.

## Phase 3: ccy removes what its build replaced

- **Task 3.1**: Tests first, then a Go command (working name `container-images`, Decision
  1. in `src-go/cmd/` over `internal/engine`: `before <repository>` prints the id of each of the
     repository's tags; `replaced <repository> <ids-file>` removes each recorded id that no tag now
     names and no container (`ps -a`) uses, naming each removal and each kept image (with why) on
     stderr. A self-prune failure after the build (a refused removal, a list or log it cannot
     get) is reported and not fatal to the launch; while another ccy build lock is held,
     `replaced --lock <own lock>` removes nothing (review F1, F2). Fakes mirror the real
     engine's output (`execx.ErrUnexpected` for anything unscripted)
  - cases: two containers of one project on the old image (agent teams) keep it; a stopped
    container keeps it; `:base` re-tagged under the `:latest` key is covered; a failed build
    removes nothing; an id another tag still names is kept
- **Task 3.2**: `ccy_image_build_locked` (`lib/image-build-lock.bash:28`) records before the
  build and calls `replaced` after a successful one, inside the lock; within the 60-line limit
  (measured by `qa-bash-limits`), else the lock's own lines shrink. This covers B1-B6. CCY
  version bump; play-claude-yolo.yml builds and installs the command. Built:
  `lib/image-build-prune.bash` (sourced by the lock, which stays at 58 lines and 90
  statements, and passes its lock file to it); CCY 3.102.0, 3.102.1 with the review fixes; `tasks/claude-yolo-image.yml`
  installs the command before it copies the libs that call it
- **Task 3.3**: B7: `play-claude-devtools.yml` runs the same `before`/`replaced` around its
  build. VOID: the owner decided on 1 Dec to remove ccdt and claude-devtools completely
  (commit 119176f20: `play-claude-devtools.yml` now only removes the old install), so B7 no
  longer exists
- **Task 3.4**: Stale project images: `claude-yolo:<project>` tags no container uses and
  unused for longer than Q1's age are removed by the timer (Phase 4), recorded in its log; the
  next launch of that project rebuilds it as it does today. Built into `prune` (rule P2 in
  `src-go/internal/containerimages`): stale only when both its creation and its last ccy launch (the mtime of
  ~/.cache/claude-yolo-update-checks/claude-yolo\_<project>; creation alone when absent) are over 30 days old (28 since Task 4.14)
