# Plan 00296: ccy screen watch rollout

**Status**: Not Started (blocked on teamchat's host-side `notice` verb, teamchat issue 132)
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

ccy's screen watch (ccy issue 188) is a user unit that tells a team's coordinator, once, when a
session has sat on a dialog, a prompt or a limit screen. `play-claude-yolo.yml` already installs
its command (`_ccy-session-screen-watch`) and enables the unit with `ccy-sessions screen-watch enable` where `ccy_screen_watch: true` is set; the switch is off by default. This plan turns it
on where a team's coordinator can be told, and settles how and in what order. Read-only research
settled the facts below; no host has been touched.

The one blocker is outside this repository. The detector tells a coordinator through
`teamchat notice`, a host-side verb that does not exist: teamchat issue 132 is open, and its Plan
00019 is a design note with nothing built, so no teamchat release has the verb (the pinned
release is v0.1.25, and the installed teamchat refuses `help notice` as no verb). `ccy-sessions screen-watch enable` refuses a host whose teamchat lacks it, and the play's probe fails the run
with the reason. Nothing here can run end to end before teamchat ships it.

## Findings

- **Verb and pins.** No teamchat release has `notice` yet. F44 pins teamchat v0.1.25 and ccy
  v0.1.66 (`ccy-release.pin`: `ccy_version`, `ccy_teamchat_version`; `teamchat-release.pin`
  holds the same teamchat, and the `ccy-release-drift` test keeps the two equal, so a teamchat
  bump is a ccy release that carries it, then both pins together).
- **ccy side is ready.** The command is in the pinned release (v0.1.31 and later), the
  failed-delivery feed (`enable --feed`, needs teamchat's `failures` verb, released in teamchat
  v0.1.22) is in ccy v0.1.51 and later. A plain `enable` needs only `notice`.
- **The play is ready and fail-fast.** It asserts tmux 3.2 or newer (a restored session starts
  `tmux new-session -e`), probes `teamchat help notice` only where `ccy_screen_watch` is true,
  and fails with the reason rather than skipping; a second run reports no change. The opt-in is
  held by a test in `scripts/test-ccy-token-failover-play.bash`.
- **Stale promise to fix whichever way.** The play's comment and `docs/ccy.md` say the commit
  that pins a teamchat with `notice` flips the default to on. This plan decides that differently
  (below), so both texts change in the same commit.

## Route: per-host `host_vars`, default stays off (recommended)

Two routes: flip `ccy_screen_watch` to default true when a teamchat with `notice` is pinned, or
set `ccy_screen_watch: true` in `host_vars` for the hosts that run a team (the two dev VMs
first, the laptop after).

Recommend `host_vars`, and leave the default off:

- The unit's whole output is a notice to a coordinator. Only a host that belongs to a team has
  one. The default reaches every host that runs `play-claude-yolo.yml`, consumer hosts
  included, where the unit has nobody to tell and `enable` refuses.
- The play fails on a host missing the verb, tmux or the install. A default of on turns a gap on
  one host into a failed main play on every host not yet ready, whichever order they update in.
- A per-host switch gives a first live run on one VM, then the second, then the laptop, each
  checked before the next. A default flip is all hosts at the next run.
- Cost: one untracked `host_vars` line per team host (host_vars are per-host and never
  committed), and the stale comment and docs text changes to say the switch stays opt-in.

Revisit the flip only once every team host has the switch on and a consumer host's behaviour is
decided; that is the owner's call and not needed to roll out.

## Per-host facts a host seat must check

The hosts cannot be seen from the container, so each host seat reads these before its run and
reports the answers; nothing below is assumed. Host A and host B are dev VMs, host C is the
laptop.

| Fact                                                        | Command (read-only)                           | Needed                                              |
| ----------------------------------------------------------- | --------------------------------------------- | --------------------------------------------------- |
| tmux version                                                | `tmux -V`                                     | 3.2 or newer (the play fails on older)              |
| teamchat has the `notice` verb                              | `teamchat help notice`; exit 0                | the release that ships issue 132                    |
| teamchat has the `failures` verb (only for `enable --feed`) | `teamchat-admin help failures`; exit 0        | v0.1.22 or newer, absent only if the feed is wanted |
| ccy release                                                 | `ccy --version`; the pinned play installs it  | the pin's version (v0.1.66 now)                     |
| the command is installed                                    | `ls ~/.local/bin/_ccy-session-screen-watch`   | present after the play's install task               |
| the user manager runs                                       | `systemctl --user is-system-running`          | `running` or `degraded`, never offline              |
| the host belongs to a team with a coordinator               | `teamchat status`                             | a team record; a host with none stays off           |
| the switch                                                  | `host_vars/<host>.yml` has `ccy_screen_watch` | true on the hosts being rolled out only             |

## Run order

1. teamchat builds and releases the `notice` verb (teamchat issue 132; not this repository).
2. ccy cuts a release whose image carries that teamchat.
3. This repository bumps `ccy-release.pin` and `teamchat-release.pin` together to those
   releases, the stale comment and docs text corrected, one reviewed commit. Landed by the
   release-landing flow; nothing runs on a host yet.
4. Host A: the host seat reads the table, sets `ccy_screen_watch: true` in its `host_vars`, runs
   `play-claude-yolo.yml` through `meta-deploy.bash`, then confirms the unit is active and that
   a notice reaches the coordinator for a session left on a dialog.
5. Host B, then host C (the laptop), each after the one before reported clean.

Live runs go through lts-infra's devops seat, not this plan's authors; this plan stops at
step 3 and the checklist.

## Goals

- Screen watch running on every team host, off elsewhere, with the one proof that a stuck screen
  reaches a coordinator.

## Non-Goals

- Building the `notice` verb (teamchat's repository) or any ccy change.
- Flipping the default, or enabling the unit on a host with no team.
- Running a play, or a deploy, from this plan.

## Tasks

### Phase 1: Wait for the verb

- [ ] ⬜ **Task 1.1**: teamchat ships `notice` (issue 132); record the release here.
- [ ] ⬜ **Task 1.2**: ccy releases a version whose image carries that teamchat; record it.

### Phase 2: Pin and correct the texts

- [ ] ⬜ **Task 2.1**: bump `ccy-release.pin` and `teamchat-release.pin` together; correct the
  play comment and `docs/ccy.md` to say the switch stays opt-in; keep the opt-in test green.

### Phase 3: Hosts, in order (host seats, through lts-infra)

- [ ] ⬜ **Task 3.1**: host A: table read, switch set, play run, unit active, notice received.
- [ ] ⬜ **Task 3.2**: host B, same.
- [ ] ⬜ **Task 3.3**: host C (the laptop), same.

## Success Criteria

- [ ] The unit is active on host A, B and C and a session left on a dialog yields one notice
  at its coordinator.
- [ ] A host with no team has no unit and its play run is unchanged.

## Delivery & Milestones

- Research and this plan: the commit that adds it. No delivery yet.
