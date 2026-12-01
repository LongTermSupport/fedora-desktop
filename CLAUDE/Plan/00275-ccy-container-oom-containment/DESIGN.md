# Plan 00275 design: a runaway inside one ccy container kills only itself

The goal, from the owner: a memory runaway inside one agent container is killed on its own. The
Claude CLI process in that container survives, the container survives, and no other container
is touched. The 80% alert to a team's coordinator is another repository's job and is not here.

## What exists, and the gaps

- **Limit set.** `files/var/local/claude-yolo/lib/container-limits.bash:26-40`
  (`ccy_container_limits`) gives every run `--cgroup-parent agents.slice --pids-limit --memory <cap> --memory-reservation <cap less 2 GiB>`. The cap defaults to the slice's
  `MemoryMax`, which `ccy_memory_limit` (`:47-78`) reads from the unit file with the regex at
  `:56`. The Go copy is `src-go/internal/ccylimits/ccylimits.go` (doc L2 at `:7-15`, the
  arguments at `:80`), used by the Go front (`src-go/internal/ccylaunch/limits.go`) and `ccc`.
  **Gap 1:** one container may take the whole slice budget, so one runaway starves every other
  session before anything is killed.
- **`--memory-reservation` is `memory.low`, not a throttle** (docs/ccy.md:1304-1306;
  Plan 00263's RESULTS-ccy-caps.md). **Gap 2:** no container has a `memory.high` of its own.
- **The slice.** `files/home/.config/systemd/user/agents.slice.j2:10-11` sets `MemoryMax` and
  `MemoryHigh` from facts that Plan 00274's helper (`helpers/agents_slice/`) works out in the
  play's `pre_tasks` ("Work Out The Agents Slice Memory Caps", `playbooks/imports/play-claude-yolo.yml`).
  Plan 00274 owns the slice's size (the desktop/headless reserve); this plan only divides it.
- **systemd-oomd.** `playbooks/imports/play-systemd-user-tweaks.yml:116-134` explains Fedora's
  `ManagedOOMMemoryPressure=kill` on `user@.service`, and `:155-216` turns it off with
  `files/etc/systemd/system/user@.service.d/50-no-memory-pressure-kill.conf`, then reads it back.
  `agents.slice` is under `user@UID.service`, so that covers it. What stays (`:138`, and
  docs/ccy.md:1302) is the **swap kill** on `-.slice`: systemd-oomd watches every cgroup in
  the machine, and past the swap limit it kills the candidate using the most swap. A
  `libpod-<id>.scope` is a leaf cgroup, so it can be chosen. oomd kills a **whole cgroup**,
  which for a ccy container is the whole session. **Gap 3:** nothing stops that.
- **Process tree.** `entrypoint.sh:571` execs `ccy-start-claude`. `src-go/internal/ccystart`
  (`Start`, `ccystart.go:128`) builds the command line and execs it (`:141`): optionally
  `teamchat run` or `pingbus seat exec`, then the supervisor (`claude-supervise.py`, the hooks
  daemon's, `:253` `wrap`), then `claude`. Every process inherits the `oom_score_adj` that
  rootless podman's conmon passed down. **Gap 4:** the CLI and a runaway `node`/`cargo`/`pytest`
  have the same `oom_score_adj`, so a kill at the container's cap is decided by size alone. A
  long session's CLI can be the largest process.
- **Settings.** `entrypoint.sh:352-374` merges keys into the session's user `settings.json`.
  entrypoint.sh is on the bash-limits ratchet allowlist (`scripts/bash-limits.allowlist:49`),
  so new logic goes in Go and the image, not there. No ccy hook warns the agent about memory;
  `pingbus-status-line` is the only in-image status line, and a status line reaches the human,
  not the model.

## D1. Per-container cap (red first)

- `container_max_mb = clamp(slice_max_mb × 2 / sessions, 4096, slice_max_mb)`, where
  `sessions` is the host_vars setting `ccy_agents_slice_sessions` (default 4). The factor 2
  overcommits on purpose. Sessions rarely peak together, the slice still bounds the sum, and
  D2 makes the kill at the slice's limit safe too. With the default, one container may use
  half the slice. The 4096 MiB floor is one working session. Where the slice is smaller, the
  container may use all of it.
- `container_high_mb = container_max_mb − min(1024, container_max_mb / 8)`: the kernel throttles
  and reclaims at `memory.high` before it kills at `memory.max`.
- **Where it is computed.** Plan 00274's helper (`helpers/agents_slice/core.py`) gains a
  `container_max_mb` output, TDD'd in `tests/helpers/agents_slice/`. The play writes it into
  the slice unit as `X-CcyContainerMemoryMax=<n>M`. systemd ignores keys with the `X-` prefix,
  and the launcher already parses this file, so it stays the one source for every launch
  path, the restore unit's included.
- **Launcher.** `ccy_memory_limit` and `ccylimits` read `X-CcyContainerMemoryMax` before
  `MemoryMax`. A unit without the key keeps today's behaviour until the play is re-run.
  `CCY_MEMORY_MAX` still wins. The limit set gains `--cgroup-conf memory.high=<bytes>`.
  `TestTheLibrarysValues` keeps the bash and Go copies equal. `--memory-reservation` is left
  as it is (owner question Q4).
- **Tests.** Red-first rows in `scripts/test-ccy-container-limits.bash` (a unit with and
  without the key, the override still wins, `memory.high` in the argument list),
  `ccylimits_test.go`, and the helper's tests (formula, floor, cap at the slice, sessions 1).

## D2. Kill the runaway, not the agent

**oom_score_adj.** Rootless podman cannot set a value below the caller's own. podman-run(1)
says this for `--oom-score-adj`, and the kernel needs `CAP_SYS_RESOURCE` in the initial user
namespace to go below `oom_score_adj_min`. Raising needs no privilege. So the CLI keeps the
value it inherits, and **every other process in the container is raised to 1000**. The CLI
then has the lowest value in its container. Every CLI on the host also sits below every tool
process, so a kill at the slice's `MemoryMax` (several containers together) also takes a
tool process.

- `ccy-oom-guard`, a small Go command in the image (`src-go/cmd/ccy-oom-guard`, with a package
  under `src-go/internal/`). `ccy-start-claude` starts it detached just before the exec.
  It scans `/proc` every second and writes 1000 to `/proc/<pid>/oom_score_adj` for every
  process whose value is lower, except a **kept set**: PID 1, the ancestors of each Claude CLI
  process, the CLIs themselves, and the guard. `podman exec`'d processes, language servers,
  MCP servers and hook commands are covered because the guard does not rely on parentage.
  It never lowers a value. A write that fails for any reason other than the process having
  exited stops the guard with a message on the container's stderr, and D3's hook reports a
  guard that is not running.
- **Closing the one-second window.** The Bash tool's commands are the usual runaway. Set
  `CLAUDE_CODE_SHELL_PREFIX` in the image's managed settings `env` to a one-line wrapper that
  raises its own `oom_score_adj` to 1000 and then execs the command. The command is then
  raised before it allocates anything.
- **How the CLI is recognised.** The Dockerfile installs Claude Code with `npm install -g @anthropic-ai/claude-code` (Dockerfile:256), so the CLI process may be `node` running the
  package's entry script rather than a binary of its own. It is recognised by its command line
  (`/proc/<pid>/cmdline` naming the package's entry point), and triage (T3) records the exact
  form from a running session. This is one constant with a unit test. A nested `ccy-claude`
  (child-claude mode) is also a CLI and is kept.
- **Tests.** Unit tests over a fake `/proc` tree (in `testdata`): it raises the tool processes,
  keeps the CLI, its ancestors and PID 1, never lowers, survives a process exiting mid-scan,
  and fails loudly on EACCES. A `ccystart` test with a recording Execer checks the guard is
  started before the exec, and that a guard that cannot start refuses the launch.

**memory.oom.group must stay 0** on the container's cgroup. With 1, the kernel kills every
process in the cgroup together: the CLI too, and the container ends. systemd sets 1 on a unit
with `OOMPolicy=kill`. Whether crun's transient `libpod-<id>.scope` gets that is a fact for
triage (T3), not an assumption. The limit set gains `--cgroup-conf memory.oom.group=0`, so the
value is passed explicitly, as the pids and memory limits already are. Acceptance reads it back.

**systemd-oomd never picks an agent container.**

- The pressure kill is already off for all of `user@UID.service`. The existing read-back covers
  it, and acceptance re-asserts it.
- For the swap kill, each ccy container's scope gets `ManagedOOMPreference=omit`, passed with
  crun's systemd property annotation (`--annotation org.systemd.property.ManagedOOMPreference=...`). It joins the limit set, so every run gets it.
- oomd honours the preference only on the candidate's own cgroup; it is not inherited
  (Plan 00263, RESULTS-ccy-caps.md). That is why it goes on the scope and not on
  `agents.slice`. Under a user manager it is honoured only when the cgroup's owner is the
  manager's user. Triage (T3) reads the scope's `user.oomd_omit` xattr to confirm it landed.
- If crun's annotation cannot carry it, the fallback is a prefix drop-in
  `~/.config/systemd/user/libpod-.scope.d/50-oomd-omit.conf` deployed by the play. It reaches
  every rootless podman container of that user, not only ccy's. The plan records which of the
  two the facts allowed.

## D3. The agent is warned at 80% of its cap

- **Where.** A hook in a managed settings file, `/etc/claude-code/managed-settings.json`. The
  image has none today: this plan adds it (a tracked file and a Dockerfile `COPY`), and D2's
  `CLAUDE_CODE_SHELL_PREFIX` goes in the same file.
  Claude Code merges managed hooks with the project's and the user's, so the hooks daemon is
  untouched and no `settings.json` is edited. The hook runs on `PreToolUse` (every tool) and on
  `UserPromptSubmit`.
- **What.** `ccy-start-claude memory-hook` (a subcommand, so no new binary to build) reads
  `/sys/fs/cgroup/memory.current` and `memory.max`. podman gives a rootless container a
  private cgroup namespace by default on cgroup v2, so that is the container's own cgroup
  (confirmed in T3). Below 80% it prints nothing and exits 0. At 80% or more it returns
  `additionalContext` naming the use, the cap and the advice: do not start another build, test
  suite or language server; finish or stop the heavy job first. It never denies. Unreadable
  cgroup files, or a guard that is not running, are reported in the same channel and are not
  hidden.
- **Tests.** Fake cgroup files at 79% (silent), 80% (warns), `max` (no limit, which the limit
  set makes impossible, reported as a defect), and a missing file (reported).

## D4. Tests: what runs where

| Test                                                   | Where                                          |
| ------------------------------------------------------ | ---------------------------------------------- |
| Helper formula, bash/Go limit set, X- key parsing      | CI (helper tests, test-ccy-container-limits)   |
| Guard over fake `/proc`; hook over fake cgroup files   | CI (Go unit tests)                             |
| ccystart starts the guard before exec                  | CI (recording Execer)                          |
| Hog killed, CLI and container survive, B untouched     | Host only: `acceptance.bash` (real kernel OOM) |
| oom.group 0, memory.high set, `user.oomd_omit` present | Host only: `acceptance.bash`                   |

**Acceptance on the host.** It needs cgroup v2 delegation, rootless podman and the real kernel
OOM killer. It launches two throwaway ccy sessions, A and B, from a scratch project in the
normal way, with no prompt given. In A it runs a memory hog both through `podman exec` and
through the Bash-prefix wrapper (`tail /dev/zero` grows without bound). It then asserts:

- A's `memory.events` `oom_kill` rose;
- the hog's pid is gone;
- A's CLI pid is the same and alive, and A is still running;
- B's `oom_kill` count and CLI pid are unchanged;
- `memory.oom.group` is 0, `memory.high` is set, and `oom_score_adj` is 1000 on the tool
  processes and lower on the CLI;
- the scope's `user.oomd_omit` xattr is set.

It also runs the hook command in A after filling to 85% (a bounded allocation under the cap)
and asserts the warning. It stops A and B at the end. It never touches a session it did not
start.

## D5. Release

- ccy version bump in `files/var/local/claude-yolo/claude-yolo` (`CCY_VERSION`, with a
  Container bump, since the image changes) and an entry in `docs/ccy-changelog.md`.
- docs/ccy.md "Container limits": the new row (`memory.high`), the per-container default and
  its setting, the guard, oomd's preference and `memory.oom.group`.
- `environment/localhost/host_vars/localhost.yml.dist` gains `ccy_agents_slice_sessions`.
- `CLAUDE/Plan/meta-deploy.list` lists this plan's folder (triage, deploy, acceptance). Its
  `deploy.bash` runs `play-claude-yolo.yml` (the slice key, and the image rebuild through
  ccy's own version check) and, if the fallback is used, the drop-in.
