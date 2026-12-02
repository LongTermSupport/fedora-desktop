# Plan 00275 revision 1: after review 1, with the status-line memory and 80% warning

Scope: PLAN.md and DESIGN.md revised from `261201-review-1.md`, plus two items the owner asked
for through the coordinator. Docs only; nothing was built or run.

## Citations checked against the code before use

- `playbooks/imports/play-claude-yolo.yml:66-70` (`ccy_agents_oomd_dropin_dirs`,
  `ccy_agents_oomd_checked_slices`), `:801-821` (drop-in copy; `:803` "ccy makes no pods",
  `:804` leaves `app.slice`/`session.slice` to this plan), `:986-1011` (read-back and assert
  `auto`): as the review says.
- `files/home/.config/systemd/user/agents.slice.d/50-no-memory-pressure-kill.conf`: one file,
  `ManagedOOMMemoryPressure=auto`.
- `files/var/local/claude-yolo/lib/container-limits.bash:26-40`, `:47-78`, `:56`: match. No
  `--memory-swap` is passed there or in `ccylimits.go:78-81`.
- `play-systemd-user-tweaks.yml:132-134` (no `user.slice` in the user manager) and
  `scripts/test-ccy-container-limits.bash:258`: match.
- Status line: `files/opt/claude-yolo/optional/teamchat/settings.json` (v2 seat,
  `teamchat status-line`), `files/opt/claude-yolo/optional/agent-bus/settings.json` (v1 seat,
  `pingbus-status-line`), `src-go/internal/teamchat/member/statusline/statusline.go:81-82`,
  `inner.go:110/:135/:197`, `ccystart.go:198`, `Dockerfile:88`, `:587`. A session on no team has
  no ccy status line today.
- tmux: `src-go/internal/tmuxccy/tmuxccy.go:20` (socket `ccy`, host server),
  `panes.go:19` (`Panes`), `submit.go:42-92` (`Submit`: `send-keys -l` then Enter, box check,
  copy mode left with `send-keys -X cancel`), `sessprobe/join.go:79-123` and `:181`
  (`SessionContainers`), `collect.go:139` (`ProcessTable`), `teams/winddown/windstep.go:339`
  (an existing typed message), `internal/screen/screen.go:37-44` (Ready, Busy, Typed,
  NotDrawn; Busy overrides Typed).

## Findings applied

- **B1**: per-container `memory.high` removed from Goals, D1, the limit set, tests, acceptance
  and success criteria; D1 says why.
- **B2**: the pressure kill over `agents.slice` is written as done by Plan 00274, with the play
  lines, the drop-in file and the assert. Pod slices and the manager's `user.slice` row are
  gone. D2b lists only `app.slice` and `session.slice`. Acceptance reads `agents.slice` once and
  names 00274 on failure. Q5 (a) reuses 00274's file, moved to a neutral path, with its own list
  in `play-systemd-user-tweaks.yml`.
- **S1**: `OOMPolicy=continue` annotation in the limit set, checked by T3 and acceptance;
  `--cgroup-conf memory.oom.group=0` only if the annotation does not reach the scope.
- **S2**: T3 records which cgroup holds the processes and carries each setting; D2, D3 and D5
  take their paths from it.
- **S3**: Q1 states the trade-off; recommended factor 1; the overview and design say the goal
  holds below the slice's limit.
- **S4**: per-process EACCES recorded and the scan continues; dirfd + `openat` against PID
  reuse; `cmdline` read only below 1000. Guard faults reach the status line through a status
  file (the hook channel no longer exists, see below).
- **S5**: T3 records what `CLAUDE_CODE_SHELL_PREFIX` wraps and its argument form.
  `additionalContext` on `PreToolUse` is no longer relied on.
- **S6**: acceptance runs a CLI-matching ballast at about 70% and a hog at about 40%.
- **S7**: Q2 recommends yes.
- **N1**: the warning always names the CLI's RSS. **N2**: formula written as
  `min(max(x, 4096), slice)`. **N3**: `oom_score_adj_min` wording; T3 records it. **N4**: Q3 is
  Task 5.3. **N5**: Q4 recommends dropping `--memory-reservation`. **N6**: the CLI matcher takes
  the node and native forms.

## Owner items added

- **D5, status line**: `src-go/internal/ccymem` measures `memory.current` less `inactive_file`
  against `memory.max`; green below 60%, orange 60-80% inclusive, red above 80%. Drawn by
  `teamchat status-line`, `pingbus-status-line`, and a new `ccy-status-line` for a session on
  no team (passed by `ccystart` with `--settings`, running the user's own status line as its
  inner line).
- **D3, typed warning**: a host process, `ccy-sessions memory-watch`, run by a user unit
  installed by `play-claude-yolo.yml`, because the tmux server is the host's. Pane to container
  by `tmuxccy.Panes` + `sessprobe.SessionContainers`. Fires once when use rises above 80%,
  re-arms below 70%, state persisted under `$XDG_RUNTIME_DIR`. Labelled as automated. Sent only
  by `tmuxccy.Submit` (text and Enter, never Escape or Ctrl-C), only into an empty box; a draft,
  dialog or tmux mode defers it. Tests as the owner listed.

## Design decision taken in this revision

The earlier D3 managed-settings hook is replaced by the typed warning rather than kept beside
it: one channel, and the unverified `PreToolUse` `additionalContext` is no longer needed. The
managed settings file stays for `CLAUDE_CODE_SHELL_PREFIX` only. A guard fault reaches the human
via the status line, not the model; it is an image defect fixed by a release, not by the agent.

## Not verifiable here

- That Claude Code queues a line entered during a turn rather than interrupting it, on the
  pinned release (T3 checks with the real CLI).
- Which cgroup is the leaf, whether the `OOMPolicy` and `ManagedOOMPreference` annotations reach
  it, and the scope's `OOMPolicy` default (T3).
- That `-.slice.d` reaches only the root slice and not `app.slice`/`session.slice` is systemd's
  documented drop-in rule, not checked on a host here (T3 reads both slices).

## Not done

- `CLAUDE/Plan/README.md`'s row for this plan still says "Q1-Q4 open" and `memory.high`. The
  edit was refused by plan QA's `index-row-length` check, which fails on seven other plans'
  rows (lines 39, 41, 111, 115, 119 and two more) over 500 characters, not on this edit alone.
  Those rows belong to other plans, so they were not shortened here.
