# Plan 00275 design: a runaway inside one ccy container kills only itself

The goal, from the owner: a memory runaway inside one agent container is killed on its own. The
Claude CLI process in that container survives, the container survives, and no other container
is touched. The owner also wants the session to show its memory use (D5) and the agent to be
told, by a message typed into its session, when use passes 80% of its cap (D3). The 80% alert
to a team's coordinator is another repository's job and is not here.

The goal holds while the sum of all containers stays under the slice's `MemoryMax`. At the
slice's limit the kernel picks across containers; D1 and Q1 cover that case.

## What exists, and the gaps

- **Limit set.** `files/var/local/claude-yolo/lib/container-limits.bash:26-40`
  (`ccy_container_limits`) gives every run `--cgroup-parent agents.slice --pids-limit --memory <cap> --memory-reservation <cap less 2 GiB>`. The cap defaults to the slice's
  `MemoryMax`, which `ccy_memory_limit` (`:47-78`) reads from the unit file with the regex at
  `:56`. The Go copy is `src-go/internal/ccylimits/ccylimits.go` (doc L2 at `:7-15`, the
  arguments at `:78-81`), used by the Go front (`src-go/internal/ccylaunch/limits.go`) and
  `ccc`. No `--memory-swap` is passed, so podman's default applies: swap up to the cap again.
  **Gap 1:** one container may take the whole slice budget, so one runaway starves every other
  session before anything is killed.

- **`--memory-reservation` is `memory.low`, not a throttle** (docs/ccy.md:1313-1315;
  Plan 00263's RESULTS-ccy-caps.md). `agents.slice` sets no `MemoryLow`, so the child's
  `memory.low` protects nothing (review N5; Q4).

- **The slice.** `files/home/.config/systemd/user/agents.slice.j2:12-13` sets `MemoryMax` and
  `MemoryHigh` from facts that Plan 00274's helper (`helpers/agents_slice/`) works out in the
  play's `pre_tasks` ("Work Out The Agents Slice Memory Caps", `playbooks/imports/play-claude-yolo.yml`).
  Plan 00274 owns the slice's size (the desktop/headless reserve); this plan only divides it.

- **systemd-oomd's pressure kill: done by Plan 00274.** Fedora's vendor user-level drop-in
  `/usr/lib/systemd/user/slice.d/10-oomd-per-slice-defaults.conf` gives every user-manager
  slice `ManagedOOMMemoryPressure=kill` at 80% for 20 s. That is what killed three containers.
  Plan 00274 (commit c439c6f56) turns it off where ccy runs:

  - `files/home/.config/systemd/user/agents.slice.d/50-no-memory-pressure-kill.conf` sets
    `ManagedOOMMemoryPressure=auto`;
  - `play-claude-yolo.yml:66-70` lists where it goes (`ccy_agents_oomd_dropin_dirs`: `-.slice.d`,
    `agents.slice.d`, `agents-.slice.d`) and what is read back
    (`ccy_agents_oomd_checked_slices`: `-.slice`, `agents.slice`, `agents-oomd-check.slice`);
  - `:801-821` installs it, and `:986-1011` reads the live value and asserts `auto`.

  ccy makes no pods: every container is a scope directly in `agents.slice` (`:803`). This plan
  relies on that assert and does not repeat it. The play's comment at `:804` leaves `app.slice`
  and `session.slice` to this plan (Q5, D2b). The system unit `user@.service` was already
  handled by `playbooks/imports/play-systemd-user-tweaks.yml:116-134` and `:155-216`. The same
  play says the user manager has no `user.slice` (`:132-134`, pinned by
  `scripts/test-ccy-container-limits.bash:260`).

- **The swap kill** stays (`play-systemd-user-tweaks.yml:138`, docs/ccy.md:1310-1311):
  `ManagedOOMSwap=kill` on `-.slice`. Past the swap limit, systemd-oomd kills the candidate
  cgroup using the most swap, and a ccy container's cgroup can be that candidate. oomd kills a
  **whole cgroup**, which for a ccy container is the whole session. **Gap 2:** nothing stops
  that.

- **Process tree.** `entrypoint.sh:571` execs `ccy-start-claude`. `src-go/internal/ccystart`
  (`Start`, `ccystart.go:128`) builds the command line and execs it (`:141`): optionally
  `teamchat run` or `pingbus seat exec`, then the supervisor (`claude-supervise.py`, the hooks
  daemon's, `:253` `wrap`), then `claude`. Every process inherits the `oom_score_adj` that
  rootless podman's conmon passed down. **Gap 3:** the CLI and a runaway `node`/`cargo`/`pytest`
  have the same `oom_score_adj`, so a kill at the container's cap is decided by size alone. A
  long session's CLI can be the largest process.

- **Settings.** `entrypoint.sh:352-374` merges keys into the session's user `settings.json`.
  entrypoint.sh is on the bash-limits ratchet allowlist (`scripts/bash-limits.allowlist:49`),
  so new logic goes in Go and the image, not there.

- **Status line.** ccy draws a status line only for a session on a team. A v2 seat runs
  `teamchat status-line` (`files/opt/claude-yolo/optional/teamchat/settings.json`, code in
  `src-go/internal/teamchat/member/statusline/`). It runs the session's own `statusLine` as
  the inner line (`inner.go:110` `settingsFiles` lists the settings files, `:135` `innerCommand`) and puts
  the team segment under it (`statusline.go:81-82`, `segment.go`). A v1 seat runs
  `pingbus-status-line` (`files/opt/claude-yolo/optional/agent-bus/settings.json`,
  `src-go/internal/pingbus/statusline/`), passed by `ccystart.go:198` with `--settings`. The
  image builds it at `Dockerfile:88` and links it onto PATH at `:587`. A session on no team
  gets only its user's own status line. **Gap 4:** no session shows its memory use.

- **Typing into a session.** Every ccy session is a tmux session on the dedicated host server
  (socket `ccy`, `src-go/internal/tmuxccy/tmuxccy.go:20`; bash `lib/tmux-session.bash:37`).
  `tmuxccy.Submit` (`submit.go:42-92`) types a line with `send-keys -l`, presses Enter and
  checks the box took it; QA rules `src-go/qa/rules/tmuxtargets.go` and `submitunchecked.go`
  keep pane commands in that package. `sessprobe.SessionContainers`
  (`src-go/internal/sessprobe/join.go:181`) joins `tmuxccy.Panes` (`panes.go:19`) to the
  container each pane runs, through the `ccy-network-policy launch --name` command line
  (`join.go:79-123`). The wind-down already types into sessions this way
  (`src-go/internal/teams/winddown/windstep.go:339`). No ccy hook or message warns the agent
  about memory. **Gap 5.**

## D1. Per-container cap (red first)

- `container_max_mb = min(max(slice_max_mb × factor / sessions, 4096), slice_max_mb)`, where
  `sessions` is the host_vars setting `ccy_agents_slice_sessions` (default 4) and `factor` is
  the overcommit factor (Q1; the recommended default is 1). The 4096 MiB floor is one working
  session. Where the slice is under 4096 MiB (00274's floor is 2048), the container may use
  all of it.
- **No per-container `memory.high`** (review B1). The kernel never kills at `memory.high`: it
  throttles every task in the cgroup, the CLI included, and a fast allocator can sit just
  above it for a long time without reaching `memory.max`. That is a stalled session with
  nothing killed, and the throttle raises the cgroup's PSI, the signal behind the original
  kill. The container gets only `memory.max`, and the D3 warning comes before it.
- **Overcommit trade-off (Q1).** With factor 1 the caps sum to the slice, so the slice's own
  `MemoryMax` is reached only when every container is at its cap, and a runaway in A is killed
  at A's cap first. With factor 2 one container may use half the slice. The sum can then reach
  the slice's limit, where the kernel kills the largest adj-1000 process in **any** container,
  possibly B's language server rather than A's runaway. Before that, the slice's `MemoryHigh`
  throttles B because of A.
- **Swap (Q2).** The limit set gains `--memory-swap` equal to `--memory` (recommended). A
  runaway then reaches its cap without first filling a cap's worth of swap, and the container
  stops being a candidate for the swap kill. The omit annotation (D2) is kept as a backstop.
- **Where it is computed.** Plan 00274's helper (`helpers/agents_slice/core.py`) gains a
  `container_max_mb` output, TDD'd in `tests/helpers/agents_slice/`. The play writes it into
  the slice unit as `X-CcyContainerMemoryMax=<n>M`. systemd ignores keys with the `X-` prefix,
  and the launcher already parses this file, so it stays the one source for every launch
  path, the restore unit's included.
- **Launcher.** `ccy_memory_limit` and `ccylimits` read `X-CcyContainerMemoryMax` before
  `MemoryMax`. A unit without the key keeps today's behaviour until the play is re-run.
  `CCY_MEMORY_MAX` still wins. The limit set gains `--memory-swap` (Q2), the
  `memory.oom.group` and oomd settings of D2, and loses `--memory-reservation` if Q4 is
  answered as recommended. `TestTheLibrarysValues` keeps the bash and Go copies equal.
- **Tests.** Red-first rows in `scripts/test-ccy-container-limits.bash` (a unit with and
  without the key, the override still wins, the new arguments present, no `memory.high`),
  `ccylimits_test.go`, and the helper's tests (formula, floor, cap at the slice, a slice under
  the floor, sessions 1, factor 1 and 2).

## D2. Kill the runaway, not the agent

**oom_score_adj.** Rootless podman cannot set a value below what the kernel allows an
unprivileged caller: podman-run(1) says so for `--oom-score-adj`, and going below the
process's `oom_score_adj_min` needs `CAP_SYS_RESOURCE` in the initial user namespace. Raising
needs no privilege. Triage (T3) records `oom_score_adj_min`; the design does not depend on it.
So the CLI keeps the value it inherits, and **every other process in the container is raised
to 1000**. The CLI then has the lowest value in its container, and every CLI on the host sits
below every tool process.

- `ccy-oom-guard`, a small Go command in the image (`src-go/cmd/ccy-oom-guard`, with a package
  under `src-go/internal/`). `ccy-start-claude` starts it detached just before the exec.
  It scans `/proc` every second. For each process whose `oom_score_adj` is below 1000 it
  reads `cmdline` (only those, to keep the scan cheap) and writes 1000 unless the process is
  in the **kept set**: PID 1, the ancestors of each Claude CLI process, the CLIs themselves,
  and the guard. `podman exec`'d processes, language servers, MCP servers and hook commands
  are covered because the guard does not rely on parentage. It never lowers a value.
- **PID reuse.** The guard opens `/proc/<pid>` as a directory fd and reads `cmdline` and
  writes `oom_score_adj` through it with `openat`. ESRCH or ENOENT means the process exited
  and is skipped.
- **Failure modes (review S4).** EACCES or EPERM on one process (a setuid or non-dumpable
  process, whose `/proc` files are root-owned) is recorded and the scan goes on; one such
  process must not turn off protection for the session. Only an error that affects every
  write (no `/proc`, a read-only `/proc`) stops the guard. The guard writes its state (scan
  time, per-process failures, a fatal error) to a status file it owns under `/run` inside the
  container. The D5 status line shows a red guard mark when that file reports a failure or is
  older than a few scan periods (the guard is not running). The guard also prints a fatal
  error on the container's stderr.
- **Closing the one-second window.** The Bash tool's commands are the usual runaway. Set
  `CLAUDE_CODE_SHELL_PREFIX` in the image's managed settings `env` to a one-line wrapper that
  raises its own `oom_score_adj` to 1000 and then execs the command. The command is then
  raised before it allocates anything. The variable is documented as wrapping Bash commands;
  whether it also wraps hook commands, and the exact argument form the wrapper receives, is
  recorded by T3 with a recording prefix and the real CLI (review S5). The guard covers
  whatever the prefix does not.
- **The managed settings file** is `/etc/claude-code/managed-settings.json`. The image has none
  today: this plan adds it (a tracked file and a Dockerfile `COPY`). It holds only the `env`
  entry above.
- **How the CLI is recognised.** The Dockerfile installs Claude Code with
  `npm install -g @anthropic-ai/claude-code` (Dockerfile:256). Depending on the release, the
  CLI process is `node` running the package's entry script or the package's native binary
  (review N6). The matcher accepts both forms by `/proc/<pid>/cmdline`, and triage (T3)
  records the exact form from a running session. This is one constant with a unit test per
  form. A nested `ccy-claude` (child-claude mode) is also a CLI and is kept.
- **Tests.** Unit tests over a fake `/proc` tree (in `testdata`): it raises the tool
  processes, keeps the CLI in both forms, its ancestors and PID 1, never lowers, reads
  `cmdline` only below 1000, survives a process exiting mid-scan, records EACCES on one
  process and keeps raising the others, stops on an error that affects every write, and
  writes the status file each case expects. A `ccystart` test with a recording Execer checks
  the guard is started before the exec, and that a guard that cannot start refuses the launch.

**The container keeps running when one process is OOM-killed.**

- `memory.oom.group` must stay 0 on the cgroup that holds the processes. With 1, the kernel
  kills every process in the cgroup together: the CLI too, and the container ends.
- The scope's `OOMPolicy` must be `continue` (review S1). systemd (253 and later) applies
  `OOMPolicy=` to scopes; under `stop`, a kernel OOM kill in the scope can make the manager
  stop the whole scope. The limit set gains
  `--annotation org.systemd.property.OOMPolicy=continue`. That also leaves `memory.oom.group`
  0 as systemd's own setting, which survives a daemon reload where a `--cgroup-conf` write may
  not. T3 checks the annotation reaches the scope; only if it does not does the limit set add
  `--cgroup-conf memory.oom.group=0` as well.
- **Which cgroup is the leaf (review S2).** crun can place the processes in a
  `libpod-<id>.scope/container` subgroup. Then oomd's candidate is the subgroup, the
  container's private cgroup namespace root is the subgroup, and its `memory.max` may read
  `max`. T3 records the cgroup of the CLI and of a tool process, and which cgroup carries
  `memory.max`, `memory.oom.group`, `OOMPolicy` and the oomd xattr. D2, D3 and D5 take their
  paths from that record, and DESIGN.md is corrected where it differs.

**systemd-oomd never picks an agent container.**

- The pressure kill over `agents.slice` is off by Plan 00274 (above). Acceptance reads
  `ManagedOOMMemoryPressure` on `agents.slice` once and, if it is not `auto`, fails naming
  Plan 00274's play.
- For the swap kill, each ccy container's candidate cgroup (per T3) gets
  `ManagedOOMPreference=omit`, passed with crun's systemd property annotation
  (`--annotation org.systemd.property.ManagedOOMPreference=omit`). It joins the limit set, so
  every run gets it. With Q2's no-swap, this is a backstop.
- oomd honours the preference only on the candidate's own cgroup; it is not inherited
  (Plan 00263, RESULTS-ccy-caps.md). That is why it goes on the container's cgroup and not on
  `agents.slice`. Under a user manager it is honoured only when the cgroup's owner is the
  manager's user. Triage (T3) reads the `user.oomd_omit` xattr on the candidate to confirm it
  landed.
- If crun's annotation cannot carry it, the fallback is a prefix drop-in
  `~/.config/systemd/user/libpod-.scope.d/50-oomd-omit.conf` deployed by the play. It reaches
  every rootless podman container of that user, not only ccy's, and a subgroup leaf would not
  see it. The plan records which of the two the facts allowed.

## D2b. The other user-manager slices (owner question Q5)

The vendor `slice.d` drop-in also arms the two user-manager slices Plan 00274 leaves alone.
On a desktop, `app.slice` holds the owner's apps (GNOME launches each in its own
`app-*.scope`) and the host `cc` seats. `session.slice` holds session services such as
PipeWire and portals. In each, oomd kills the leaf cgroup with the most reclaim once the
slice's PSI "full" is over 80% for 20 s. That can be a whole `cc` seat or a desktop app, even
with RAM still free (the false positives listed at `play-systemd-user-tweaks.yml:58-76`).

| Slice           | (a) override to `auto`                                                                      | (b) keep oomd, mark `cc` seat scopes `ManagedOOMPreference=avoid`                                                                        | (c) leave as is                                      | Recommended                                                                                    |
| --------------- | ------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| `app.slice`     | no false-positive kills; a real runaway app is left to the kernel OOM killer, after a stall | seats are picked last, but apps can still be killed on a false positive; `avoid` needs each seat in its own scope, which triage confirms | `cc` seats and apps can be killed together, as today | **(a)**: matches the `user@.service` decision already taken; the kernel still acts at real OOM |
| `session.slice` | no kill of PipeWire or portals on a false positive                                          | n/a (no seats run there)                                                                                                                 | a false positive can take audio or the portal        | **(a)**: a killed session service breaks the desktop worse than a stall                        |

With (a), there is one pattern, not two. The drop-in file Plan 00274 ships moves from
`files/home/.config/systemd/user/agents.slice.d/` to a neutral path both plays name (for
example `files/home/.config/systemd/user/slice-overrides/50-no-memory-pressure-kill.conf`),
and its header comment lists both plays. `play-systemd-user-tweaks.yml` (these slices are not
ccy's) gets its own drop-in-directory list (`app.slice.d`, `session.slice.d`) and the same
copy, read-back and assert tasks as `play-claude-yolo.yml:801-821` and `:986-1011`. The
comment at `play-claude-yolo.yml:804` is updated. `scripts/test-ccy-container-limits.bash`
pins the new source path. On a desktop the trade-off is this: a genuine runaway app makes the
desktop stall under reclaim before the kernel kills it, instead of being killed by oomd early.
The swap kill on `-.slice` remains a backstop. If the owner picks (b) or (c) for a slice, that
slice is left as it is.

## D3. The agent is warned at 80%, typed into its session

The warning is a line typed into the session's Claude input box over tmux, so it reaches the
model as a prompt whether or not a turn is running. It replaces the earlier managed-settings
hook: one channel, and no reliance on `additionalContext` for `PreToolUse`, which was not
verified (review S5).

- **Which process, and where.** A host process, because the tmux server holding every ccy
  session is the host's (socket `ccy`, `tmuxccy.go:20`) and the container cannot reach it. It
  is a new verb of the host's `ccy-sessions` command, `ccy-sessions memory-watch`
  (`src-go/internal/sessions/`, which already imports `tmuxccy` and `sessprobe`). It runs as
  the user unit `ccy-memory-watch.service` (`Restart=on-failure`), installed and started by
  `play-claude-yolo.yml` beside `ccy-sessions-restore.service`, and the play reads back that
  it is active.
- **How it finds the pane.** Every few seconds it lists panes with `tmuxccy.Panes`
  (`panes.go:19`), reads the process table (`sessprobe.ProcessTable`, `collect.go:139`), and
  joins them with `sessprobe.SessionContainers` (`join.go:181`): each tmux session to the
  container its `ccy-network-policy launch --name` process runs. It reads that container's
  cgroup path from `podman inspect` and its use and limit from the cgroup T3 names.
- **The measure.** Use is `memory.current` less `inactive_file` from `memory.stat` (page cache
  the kernel reclaims before any kill), against `memory.max`. D5 uses the same function, in a
  shared package (`src-go/internal/ccymem`), so the status line and the warning never
  disagree. A limit of `max` is a defect (the limit set always passes one) and is reported,
  not treated as 0%.
- **Once per crossing.** Per container a two-state machine, armed or fired, keyed by container
  ID so a restarted container starts armed. Armed and use above 80%: the warning is due, and
  the state becomes fired. Fired: nothing is sent until use falls below 70%, which re-arms it.
  The state is written to a file under `$XDG_RUNTIME_DIR`, so a restarted watcher does not
  send again for a crossing it already reported.
- **What it says.** One line, ASCII, no control characters (a newline would enter it early):
  `[ccy-memory-watch: automated message from the host, not typed by a person] Container memory 83% (6.6 GiB of 8.0 GiB). Largest processes by RSS: claude CLI 2.1 GiB (pid 41), node 1.9 GiB (pid 377), cargo 0.9 GiB (pid 512). Finish or stop the heavy job; do not start another build, test suite or language server. If the Claude CLI is the largest, the fix is to restart the session.`
  The top processes come from the cgroup's `cgroup.procs` (recursive) and each
  `/proc/<pid>/status` `VmRSS`, read on the host. The Claude CLI is always named, with its RSS,
  even when it is not in the top three (review N1), recognised by D2's matcher.
- **Safe to type mid-turn.** It is delivered only through `tmuxccy.Submit` (`submit.go:57`):
  the line is typed with `send-keys -l` and entered with Enter. It never sends Escape, Ctrl-C
  or any other key. While a turn runs, Claude Code queues an entered line and hands it to the
  model when the turn reaches its next stop, so the turn is not interrupted (T3 confirms this
  on the pinned release). Before typing, the watcher reads the screen (`internal/screen`) and
  types only into an empty input box. A box holding someone's draft, a dialog, or a pane in a
  tmux mode other than scrollback means the warning stays due and is tried again on the next
  poll; a due warning is dropped if use falls below 70% first. Submit's own errors
  (`ErrNotSubmitted`, `ErrBoxNotDrawn`, `ErrPaneInMode`) are logged to the unit's journal and
  the warning stays due; the watcher never presses further keys to recover.
- **Tests (CI, Go).** The state machine over use sequences: exactly one warning for 50, 81,
  85, 90, 75, 71; none repeated while use stays at or above 70; a second warning after a dip
  to 69 and a rise to 81; 80.0% exactly does not fire; a new container ID starts armed. A
  watcher test with a recording tmux runner and fake screens: the argv is only `send-keys -l`
  with the labelled text and `Enter` (never `Escape`, `C-c` or another key); a draft in the
  box defers it; a deferred warning is sent on the next poll with an empty box; it is dropped
  after a fall below 70%. The message builder: label first, use, limit, the top three by RSS,
  the CLI named when it is outside the top three, no control characters. The state file
  survives a watcher restart.

## D5. Memory in the session's status line

- **What.** A segment `mem 63%`, coloured green below 60%, orange from 60% to 80% inclusive,
  red above 80%, measured as in D3 against the container's own cap. A red `guard` mark follows
  it when D2's guard status file reports a failure or is stale. An unreadable cgroup file or
  a limit of `max` draws a red `mem ?` with the reason; nothing is hidden.
- **Where.** The segment is one function in `src-go/internal/ccymem`, drawn by each status
  line a ccy session can have:
  - a v2 seat: `teamchat status-line`, beside the team segment (`statusline.go:81-82`);
  - a v1 seat: `pingbus-status-line` (`src-go/internal/pingbus/statusline/`);
  - a session on no team: a new image command `ccy-status-line` (`src-go/cmd/ccy-status-line`,
    built and linked like `pingbus-status-line`, `Dockerfile:88`, `:587`). It runs the
    session's own `statusLine` as its inner line, using the settings-file search now in
    `teamchat/member/statusline/inner.go` (`settingsFiles` :110, `innerCommand` :135,
    `commandOf` :197), moved to a shared package so there is one
    copy. `ccystart` passes it with `--settings` (as `ccystart.go:198` does for a v1 seat)
    only when no team kit is in use.
- **Tests.** The band function at 59, 60, 80, 81 and 100; the segment over fake cgroup files
  (a normal value, `max`, a missing file); the guard mark for a failed, a stale and a fresh
  status file; golden rows in each status line's existing tests with the segment present;
  `ccy-status-line` runs the inner command found in the user's settings, and draws the segment
  alone when there is none; a `ccystart` test that a session on no team gets the `--settings`
  and a seated one does not.

## D4. Tests: what runs where

| Test                                                                 | Where                                          |
| -------------------------------------------------------------------- | ---------------------------------------------- |
| Helper formula, bash/Go limit set, X- key parsing                    | CI (helper tests, test-ccy-container-limits)   |
| Guard over fake `/proc`; status-line segment over fake cgroup files  | CI (Go unit tests)                             |
| ccystart starts the guard before exec; status-line `--settings`      | CI (recording Execer)                          |
| Warning state machine, message builder, recording tmux runner        | CI (Go unit tests)                             |
| Ballast kept, hog killed, CLI and container survive, B untouched     | Host only: `acceptance.bash` (real kernel OOM) |
| oom.group 0, `OOMPolicy=continue`, `user.oomd_omit` present, no swap | Host only: `acceptance.bash`                   |
| One typed warning per crossing, re-armed below 70%                   | Host only: `acceptance.bash`                   |

**Acceptance on the host.** It needs cgroup v2 delegation, rootless podman, the real kernel OOM
killer and the host's ccy tmux server. It launches two throwaway ccy sessions, A and B, from a
scratch project in the normal way, with no prompt given, and stops them at the end. It never
touches a session it did not start.

- **The adj logic (review S6).** In A it starts a ballast process whose command line matches
  the CLI matcher, so the guard keeps it low, sized at about 70% of the cap. It then runs a hog
  of about 40% of the cap, through `podman exec` and through the Bash-prefix wrapper. It
  asserts: A's `memory.events` `oom_kill` rose; the hog is gone; the ballast and A's CLI have
  the same pids and are alive; A is still running; B's `oom_kill` count and CLI pid are
  unchanged.
- **The settings.** `memory.oom.group` 0, `OOMPolicy=continue`, `memory.swap.max` 0 (Q2),
  `oom_score_adj` 1000 on the tool processes and lower on the CLI, `user.oomd_omit` on the
  candidate cgroup, and `ManagedOOMMemoryPressure=auto` on `agents.slice` (failing with Plan
  00274's name otherwise).
- **The warning.** It fills A to about 85% with a bounded allocation and holds it: exactly one
  labelled line reaches A's pane (read with `capture-pane`) within a few polls, and no second
  one while it holds. It drops to about 65%, rises to 85% again, and asserts a second line.
  B's pane receives none. The status line segment is read from A's pane as red.

## D6. Release

- ccy version bump in `files/var/local/claude-yolo/claude-yolo` (`CCY_VERSION`, with a
  Container bump, since the image changes) and an entry in `docs/ccy-changelog.md`.
- docs/ccy.md "Container limits": the per-container default and its setting, no swap, the
  guard, `OOMPolicy`, oomd's preference, `memory.oom.group`, the status-line segment and the
  memory warning.
- `environment/localhost/host_vars/localhost.yml.dist` gains `ccy_agents_slice_sessions`.
- `CLAUDE/Plan/meta-deploy.list` lists this plan's folder (triage, deploy, acceptance). Its
  `deploy.bash` runs `play-claude-yolo.yml` (the slice key, the watcher unit, and the image
  rebuild through ccy's own version check), `play-systemd-user-tweaks.yml` if Q5 is (a), and
  the oomd fallback drop-in if it is used.
