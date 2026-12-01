# Plan 00275: ccy container oom containment

**Status**: Not Started
**Created**: 2026-12-01
**Owner**: dev
**Priority**: High

Addresses #458 (the owner approved the design). Sibling: Plan 00274
(`00274-agents-slice-desktop-headless-reserve`).

## Overview

systemd-oomd killed three whole agent containers on a headless host whose `agents.slice` was
set low. The kill came from Fedora's vendor user-level drop-in
`/usr/lib/systemd/user/slice.d/10-oomd-per-slice-defaults.conf`, which gives every
user-manager slice `ManagedOOMMemoryPressure=kill` at 80% for 20 s.
`play-systemd-user-tweaks.yml` overrides only the system unit `user@.service`, which does not
reach those slices. The team lead has assigned the override for `agents.slice`, its nested
slices and the pod slices to Plan 00274, shipped with the reserve. It is not yet in that plan's
PLAN.md, and this plan does not duplicate it. The owner asked: "cant the containers maintain their own internal memory limit and OOM
their own sub processes?" This plan makes that true for ccy. A memory runaway inside one agent
container is killed on its own. The Claude CLI process in that container survives, the
container survives, and no other container is touched. The 80% alert to a team's coordinator
belongs to another repository.

Today every container's default cap is the whole slice's `MemoryMax`, so one runaway can take
every session's memory. The CLI and its tool processes share one `oom_score_adj`, so a kill
at the cap is decided by size alone. systemd-oomd's swap kill can still pick a container's
scope, and it kills a whole cgroup. The full design, with the evidence cited by `file:line`,
is [DESIGN.md](DESIGN.md).

Plan 00274 sets the slice's size (the desktop/headless reserve) and is to turn off the
per-slice pressure kill for agent slices. This plan divides that size between containers and does not
change how it is worked out. It also decides the other user-manager slices: `app.slice`,
`session.slice`, and the manager's `user.slice` if one exists (Q5, DESIGN D2b).

## Goals

- Each container's default cap is a share of the slice, with `memory.high` just under it.
  Explicit overrides keep winning.
- At a container's cap, and at the slice's, the kernel kills a tool process, never a Claude CLI
  (`oom_score_adj` raised to 1000 on everything else, `memory.oom.group` 0).
- systemd-oomd never picks an agent container's scope. Plan 00274 is to turn off the pressure kill;
  this plan handles the swap kill, and acceptance checks both.
- The agent is told when its container passes 80% of its cap.

## Non-Goals

- The coordinator's alert and any cross-container action (another repository).
- The slice's size (Plan 00274), and admission control by free RAM (Plan 00181).
- LXC team members (rootful, outside `agents.slice`).

## Tasks

### Phase 1: Facts

- [ ] ⬜ **Task 1.1 (T3)**: `triage.bash`, read-only on the host. It reports:

  - `ManagedOOMMemoryPressure` and its drop-in paths on `agents.slice`, `app.slice`,
    `session.slice`, and whether the manager has a `user.slice` at all (the tweaks play,
    `:132-134`, says it has none);
  - which `app-*.scope` a host `cc` seat runs in;
  - `ManagedOOMSwap` on `-.slice`;
  - for a running ccy container's scope: `memory.oom.group`, its owner and `user.oomd_*` xattrs;
  - `oom_score_adj` and `oom_score_adj_min` of the CLI and its ancestors;
  - whether `/sys/fs/cgroup` inside the container is the container's own cgroup;
  - podman and crun versions;
  - whether a throwaway `podman run --rm` of the ccy image accepts `--cgroup-conf memory.high`/`memory.oom.group` and the `ManagedOOMPreference` annotation.

  Findings go to `RESULTS-triage.md`, and DESIGN.md is corrected where they disagree.

### Phase 2: Per-container cap (DESIGN D1)

- [ ] ⬜ **Task 2.1**: Red-first helper tests, then `container_max_mb` in `helpers/agents_slice`.
  `ccy_agents_slice_sessions` (default 4).
- [ ] ⬜ **Task 2.2**: The template writes `X-CcyContainerMemoryMax`. The play's read-back asks
  the live manager for `MemoryMax`/`MemoryHigh` only, and systemd ignores `X-` keys, so the new
  assert reads the deployed unit file.
- [ ] ⬜ **Task 2.3**: Red-first rows in `scripts/test-ccy-container-limits.bash` and
  `ccylimits_test.go`. Then the launcher reads the key before `MemoryMax`, and the limit set
  gains `memory.high`, `memory.oom.group=0` and the oomd preference.

### Phase 3: Kill the runaway (DESIGN D2)

- [ ] ⬜ **Task 3.1**: Red-first fake-`/proc` tests, then `ccy-oom-guard`. `ccystart` starts it
  before the exec (recording-Execer test first).
- [ ] ⬜ **Task 3.2**: A new managed settings file in the image (none exists today) sets `CLAUDE_CODE_SHELL_PREFIX` to
  the raise-then-exec wrapper.
- [ ] ⬜ **Task 3.3**: The oomd fallback drop-in, only if triage shows the annotation cannot
  carry the preference.
- [ ] ⬜ **Task 3.4**: Q5 as the owner answers it: per-slice override drop-ins with a read-back
  assert, beside Plan 00274's (DESIGN D2b).

### Phase 4: Warn the agent (DESIGN D3)

- [ ] ⬜ **Task 4.1**: Red-first fake-cgroup tests, then `ccy-start-claude memory-hook` and its
  managed-settings hook entries.

### Phase 5: Release and host proof (DESIGN D4, D5)

- [ ] ⬜ **Task 5.1**: ccy and Container version bump, changelog, docs/ccy.md "Container
  limits", `localhost.yml.dist`.
- [ ] ⬜ **Task 5.2**: `deploy.bash` and `acceptance.bash`, and this folder added to
  `CLAUDE/Plan/meta-deploy.list`.
- [ ] ⬜ **Task 5.3**: The host run passes. qa-reviewer is the final step.

## Owner Questions

- **Q1**: Default `ccy_agents_slice_sessions` 4 with overcommit factor 2 (each container may
  use half the slice by default)?

- **Q2**: Should agent containers have no swap (`--memory-swap` equal to `--memory`)? That
  takes them out of the swap kill entirely, and a runaway hits its cap without first thrashing
  swap.

- **Q3**: Plan 00181's per-session memory limit is covered by the caps and by this plan. Should
  00181 be narrowed to admission control only?

- **Q4**: Drop `--memory-reservation` (`memory.low`, which protects nothing inside the slice),
  or keep it?

- **Q5**: The vendor `slice.d` drop-in also arms `app.slice` (desktop apps and host `cc` seats),
  `session.slice`, and the manager's `user.slice` if triage finds one (the tweaks play says the
  manager has none). The options for each are:

  - (a) override to `auto`;
  - (b) keep oomd on, with `cc` seat scopes marked `ManagedOOMPreference=avoid`;
  - (c) leave as is.

  The recommendation is (a) for each slice that exists. It matches the `user@.service` decision already
  taken, and the kernel still kills at real OOM. The cost on a desktop is that a real runaway
  app causes a stall before the kernel acts. DESIGN D2b has the table.

## Success Criteria

- [ ] On the host, a memory hog in container A is killed. A's CLI and A keep running, and B is
  untouched.
- [ ] The container scopes show `memory.oom.group` 0, `memory.high` set, and
  `oom_score_adj` 1000 on tool processes, lower on the CLI.
- [ ] systemd-oomd's swap kill cannot select a ccy scope, and acceptance shows every agent
  scope's parent slice at `ManagedOOMMemoryPressure=auto` (Plan 00274's override).
- [ ] The agent receives the warning at 80%.

## Delivery & Milestones

- Plan written; implementation not started.
