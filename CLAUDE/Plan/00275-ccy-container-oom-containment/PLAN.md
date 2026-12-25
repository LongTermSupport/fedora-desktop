# Plan 00275: ccy container oom containment

**Status**: In Progress (Task 0.1, issue #478, is built; Phases 1-5 are not started)
**Created**: 2026-12-01
**Owner**: dev
**Priority**: High

Addresses #458 (the owner approved the design; revised after review 1). Sibling: Plan 00274
(`00274-agents-slice-desktop-headless-reserve`).

## Overview

systemd-oomd killed three whole agent containers on a headless host whose `agents.slice` was
set low. The kill came from Fedora's vendor user-level drop-in, which gives every user-manager
slice `ManagedOOMMemoryPressure=kill`. Plan 00274 has turned that off over ccy containers: its
drop-in `files/home/.config/systemd/user/agents.slice.d/50-no-memory-pressure-kill.conf` is
installed by `play-claude-yolo.yml:801-821` and asserted `auto` at `:986-1011`.

The owner asked: "cant the containers maintain their own internal memory limit and OOM their
own sub processes?" This plan makes that true for ccy. A memory runaway inside one agent
container is killed on its own. The Claude CLI process in that container survives, the
container survives, and no other container is touched, while the containers together stay
under the slice's limit. The session's status line shows its memory use, and the agent is
told, in its own session, when use passes 80% of its cap. The 80% alert to a team's
coordinator belongs to another repository.

Plan 00274 sets the slice's size; this plan divides it between containers and does not change
how it is worked out. It also decides `app.slice` and `session.slice`, which 00274 leaves
alone (Q5). The full design, with the evidence cited by `file:line`, is
[DESIGN.md](DESIGN.md).

## Goals

- Each container's default cap is a share of the slice, with no swap and no per-container
  throttle. Explicit overrides keep winning (D1).
- At a container's cap, the kernel kills a tool process, never a Claude CLI, and the container
  keeps running: `oom_score_adj` 1000 on everything else, `memory.oom.group` 0,
  `OOMPolicy=continue` (D2).
- systemd-oomd's swap kill never picks an agent container (D2).
- The status line shows the container's memory use against its cap: green below 60%, orange
  from 60% to 80%, red above 80% (D5).
- One labelled warning is typed into the session each time use rises past 80%, re-armed only
  below 70% (D3).

## Non-Goals

- The coordinator's alert and any cross-container action (another repository).
- The slice's size and the pressure kill over `agents.slice` (Plan 00274), and admission
  control by free RAM (Plan 00181).
- LXC team members (rootful, outside `agents.slice`).

## Tasks

### Phase 0: The fork chain found on the way

- [x] ✅ **Task 0.1 (issue #478)**: Run by its source path, the bash launcher asked itself the
  questions meant for the Go front, without end: the likely mechanism of the 1 Dec container
  OOM. The launcher now refuses every flag the front answers and refuses to be its own front;
  `src-go/internal/ccylaunch/selfcall_test.go` is the detector. Built in fb468fb31 (ccy
  3.124.167), with the review's fixes in the commit after it (ccy 3.124.168). Those fixes
  include `scripts/test-ccy-token-handoff.bash`'s "no fixed name" check, red since c11a12007
  (ccy 3.124.130): its hand list of the front's questions missed `--checkout-file`, and it
  still counted the Dockerfile calls with the directory argument that commit dropped. The check
  now reads every flag call as a question and counts the calls as they are. Report:
  `subagent-reports/261202-selfcall-fix.md`. Two suites the guard broke are fixed in ccy
  3.124.170: `test-ccy-teams.bash` runs the launcher as installed (the built front beside
  `claude-yolo.bash`), and the three newly refused flags are in the replay drop lists. Report:
  `subagent-reports/261202-guard-regressions.md`.

### Phase 1: Facts

- [ ] ⬜ **Task 1.1 (T3)**: `triage.bash`, read-only on the host. It reports:

  - `ManagedOOMMemoryPressure` and its drop-in paths on `app.slice` and `session.slice`;
  - which `app-*.scope` a host `cc` seat runs in;
  - `ManagedOOMSwap` on `-.slice`;
  - for a running ccy container: the cgroup of the CLI and of a tool process, and which cgroup
    carries `memory.max`, `memory.oom.group`, `OOMPolicy` and the `user.oomd_*` xattrs, with
    their owner (review S2);
  - whether `/sys/fs/cgroup` inside the container is the cgroup that carries `memory.max`;
  - `oom_score_adj` and `oom_score_adj_min` of the CLI and its ancestors;
  - the CLI's process form (node entry script or native binary);
  - podman, crun and systemd versions;
  - whether a throwaway `podman run --rm` of the ccy image accepts `--memory-swap`, the
    `OOMPolicy` and `ManagedOOMPreference` annotations, and they reach the scope;
  - with the real CLI in a throwaway session: what `CLAUDE_CODE_SHELL_PREFIX` wraps (Bash,
    hooks) and the argument form the wrapper receives, and that a line entered while a turn
    runs is queued, not an interrupt (review S5).

  Findings go to `RESULTS-triage.md`, and DESIGN.md is corrected where they disagree.

### Phase 2: Per-container cap (DESIGN D1)

- [ ] ⬜ **Task 2.1**: Red-first helper tests, then `container_max_mb` in `helpers/agents_slice`.
  `ccy_agents_slice_sessions` (default 4) and the overcommit factor 1 (Q1, ruled).
- [ ] ⬜ **Task 2.2**: The template writes `X-CcyContainerMemoryMax`. The play's read-back asks
  the live manager for `MemoryMax`/`MemoryHigh` only, and systemd ignores `X-` keys, so the new
  assert reads the deployed unit file.
- [ ] ⬜ **Task 2.3** (in ccy's own repository, where the launcher and `internal/ccylimits` now
  live): Red-first rows in `scripts/test-ccy-container-limits.bash` and `ccylimits_test.go`. Then the launcher reads the key before `MemoryMax`, and the limit set
  gains `--memory-swap` (Q2, ruled), the `OOMPolicy=continue` and oomd annotations, and drops
  `--memory-reservation` (Q4, ruled).

### Phase 3: Kill the runaway (DESIGN D2)

- [ ] ⬜ **Task 3.1**: Red-first fake-`/proc` tests, then `ccy-oom-guard` with its status file.
  `ccystart` starts it before the exec (recording-Execer test first).
- [ ] ⬜ **Task 3.2**: A new managed settings file in the image (none exists today) sets
  `CLAUDE_CODE_SHELL_PREFIX` to the raise-then-exec wrapper.
- [ ] ⬜ **Task 3.3**: The oomd fallback drop-in, only if triage shows the annotation cannot
  carry the preference.
- [ ] ⬜ **Task 3.4**: Q5 as the owner answers it: move 00274's drop-in file to a neutral
  path, and give `play-systemd-user-tweaks.yml` its own list and read-back assert for the
  chosen slices (DESIGN D2b).

### Phase 4: Show and warn (DESIGN D5, D3)

- [ ] ⬜ **Task 4.1**: Red-first tests, then `src-go/internal/ccymem` (the use measure, the
  colour band, the segment) and the segment in `teamchat status-line` and
  `pingbus-status-line`.
- [ ] ⬜ **Task 4.2**: Red-first tests, then `ccy-status-line` for a session on no team, with
  the inner-command search moved to a shared package, and `ccystart` passing it.
- [ ] ⬜ **Task 4.3**: Red-first tests (state machine, message builder, recording tmux runner),
  then `ccy-sessions memory-watch` and its user unit, installed and read back by
  `play-claude-yolo.yml`.

### Phase 5: Release and host proof (DESIGN D4, D6)

- [ ] ⬜ **Task 5.1**: ccy and Container version bump, changelog, docs/ccy.md "Container
  limits", `localhost.yml.dist`.
- [ ] ⬜ **Task 5.2**: `deploy.bash` and `acceptance.bash`, and this folder added to
  `CLAUDE/Plan/meta-deploy.list`.
- [ ] ⬜ **Task 5.3**: Narrow Plan 00181 to admission control by free RAM: its per-session
  memory limit is covered by this plan. Edit its PLAN.md and say so in both journals.
- [ ] ⬜ **Task 5.4**: The host run passes. qa-reviewer is the final step.

## Rulings and Owner Questions

Q1, Q2 and Q4 are engineering trade-offs, settled by the team's coordinator on 1 Dec 19:13Z
as the plan recommended; the owner can overturn any of them.

- **Q1 (ruled: factor 1)**: each container may use a quarter of the slice with
  `ccy_agents_slice_sessions` 4, so one runaway never gets a neighbour killed at the slice's
  limit. With 2, the sum can reach the slice's limit, where the kernel may kill a tool
  process in another container, and the slice's `MemoryHigh` throttles it first.
- **Q2 (ruled: no swap)**: `--memory-swap` equal to `--memory`. podman's default lets a
  container fill a cap's worth of swap before the OOM kill, which is the long stall again.
  The oomd omit annotation is kept as a backstop.
- **Q4 (ruled: drop it)**: `--memory-reservation` sets `memory.low`, which protects nothing
  because `agents.slice` has no `MemoryLow`.

Open, for the owner: it changes the owner's own desktop, and the rest is built without it.

- **Q5**: The vendor `slice.d` drop-in still arms `app.slice` (desktop apps and host `cc`
  seats) and `session.slice`. The options for each are:

  - (a) override to `auto`;
  - (b) keep oomd on, with `cc` seat scopes marked `ManagedOOMPreference=avoid`;
  - (c) leave as is.

  Recommended: **(a)** for both. It matches the `user@.service` decision already taken, and
  the kernel still kills at real OOM. The cost on a desktop is that a real runaway app causes a
  stall before the kernel acts. DESIGN D2b has the table.

Q3 (narrowing Plan 00181) is now Task 5.3.

## Success Criteria

- [ ] On the host, a hog in container A is killed while a CLI-like ballast larger than it
  lives. A's CLI and A keep running, and B is untouched.
- [ ] The container's cgroup shows `memory.oom.group` 0, `OOMPolicy=continue`, no swap, and
  `oom_score_adj` 1000 on tool processes, lower on the CLI.
- [ ] systemd-oomd's swap kill cannot select a ccy container (`user.oomd_omit` on the
  candidate cgroup).
- [ ] A's status line shows its memory use in the right colour.
- [ ] A receives exactly one labelled warning per rise past 80%, and another only after use
  fell below 70%; B receives none.

## Delivery & Milestones

- Plan written; revised after review 1; implementation not started.
