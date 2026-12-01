# Plan 00274: agents.slice reserve for desktop and headless hosts

**Status**: In Progress (built and tested; awaits the host run of play-claude-yolo.yml)
**Created**: 2026-12-01
**Owner**: dev
**Priority**: Medium

## Overview

`agents.slice` caps every ccy and ccc container together, and its `MemoryMax` is also each
container's default cap (the launcher reads it). Its default kept 16 GiB of RAM outside the
slice on every machine. That suits a GNOME Shell desktop, where the owner's apps run beside the
agents, but on a headless server it left most of the RAM unused: on a headless machine of about
26 GiB it capped all agent containers at about 9 GiB, and systemd-oomd killed three containers.

The owner asked for a simple desktop/headless setting: 16 GiB kept on a desktop, 2 GiB on a
server. The repository already has one desktop-or-server switch, `provisioning_profile`
(`desktop` where `systemctl get-default` is `graphical.target`, else `server`;
docs/architecture.md), so the reserve follows it rather than a second notion. A host that runs
other work outside the slice (a database, LXC containers) declares an extra reserve.

## Goals

- The default reserve is 16 GiB with `provisioning_profile: desktop`, 2 GiB with `server`.
- `ccy_agents_slice_extra_reserve_mb` (MiB, default 0) comes off the default.
- `ccy_agents_slice_memory_max_mb` still wins over everything.
- The arithmetic lives in a TDD'd stdlib helper, `helpers/agents_slice/`, not a Jinja expression.

## Non-Goals

- Changing the launcher (`files/var/local/claude-yolo/`): it reads the slice unit as before, so
  no ccy version bump.
- A second desktop/headless variable: `provisioning_profile` is set in host_vars where detection
  is wrong.

## Design

- Default `MemoryMax` = max(RAM - profile reserve, min(RAM * 3/4, 4 GiB)) - extra reserve.
- The 4 GiB / three-quarters fallback is kept for both profiles. It binds below 20 GiB on a
  desktop and below 6 GiB on a server: there honouring the reserve would leave less than the
  4 GiB one working container needs, and three quarters still leaves the host a quarter of a
  small machine. The max of two non-decreasing terms never shrinks as the RAM grows, and a
  server's default is never below a desktop's.
- The extra reserve comes off after the fallback, so a declared reserve is kept even on a small
  machine; where that leaves less than the 2048 MiB floor the play's first-task assert refuses,
  naming both settings.
- `MemoryHigh` stays 1 GiB below, or a quarter below on a slice under 4 GiB.

## Tasks

### Phase 1: Reserve by profile

- [x] ✅ **Task 1.1**: Red-first tests `tests/helpers/agents_slice/test_core.py` and
  `test_cli.py`: desktop, server, extra reserve, override, small-RAM floors, monotonic growth.
- [x] ✅ **Task 1.2**: `helpers/agents_slice/core.py` and `cli.py` (JSON on stdout).
- [x] ✅ **Task 1.3**: `play-claude-yolo.yml` runs the helper in `pre_tasks` (changes nothing)
  and sets `ccy_agents_slice_max_mb` / `ccy_agents_slice_high_mb` from it; the assert stays the
  first task and names the extra reserve.
- [x] ✅ **Task 1.4**: `scripts/test-ccy-container-limits.bash` checks the play calls the helper
  with the profile and the library's override setting, and pins the helper tests' floor to the
  library's.
- [x] ✅ **Task 1.5**: docs/ccy.md "Container limits", `localhost.yml.dist`, CLAUDE/QA.md row.
- [x] ✅ **Task 1.6**: Host run queued in `CLAUDE/Plan/meta-deploy.list`
  (`play-claude-yolo.yml`, already listed).
- [ ] ⬜ **Task 1.7**: After the host run, confirm a headless host's `agents.slice` `MemoryMax`
  is its RAM less 2 GiB (the play's own readback task asserts the unit's values).

## Success Criteria

- [x] Helper tests pass for both profiles, the extra reserve and the override.
- [ ] After the host run, a headless host's `agents.slice` `MemoryMax` is its RAM less 2 GiB.

## Delivery & Milestones

- Delivery commit: see `git log -- helpers/agents_slice`.
