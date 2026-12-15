# Plan 00289: shutdown cleans regenerable data

**Status**: In Progress
**Created**: 2026-12-15
**Owner**: dev
**Priority**: High

## Overview

A laptop's `/home` reached 99% because regenerable data piled up with nothing trimming it. The
owner asked: "we should add this kind fo cleanup to the shutdwn-with-update command so its done
on shutdown after updates and before shutdown". The coordinator's brief listed the journal,
dnf's caches, old unused podman images, lts-verify's build trees, and the retired
`~/.cache/ccy/<project>/go` caches.

Checked one by one, two already have an owner that trims them and one needs nothing, so the
always-on part of the fix is two play changes. The shutdown step then only calls what already
exists, so the owner's words hold literally without a second rule anywhere. The coordinator
chose this design (direction recorded in the journal).

## What each item needs

| Item                   | Already trimmed by                                                                                                                                                               | This plan adds                                                           |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| podman images          | Plan 00235's daily user timer, `Persistent=true` (`container-images prune --yes`: dangling images, project images past 28 days, never one a container uses)                      | the shutdown step starts that same unit                                  |
| lts-verify build trees | lightning-lts's own `lts-prune-builds.sh`, which `lts-verify.sh` runs on every build, keeping the newest 3 and the current one (branch `ci/verify-prune-builds`, not landed yet) | nothing; its landing is lightning-lts's                                  |
| systemd journal        | nothing: no `SystemMaxUse` anywhere, so journald takes up to 10% of the filesystem (4G at most)                                                                                  | a journald drop-in with a size cap; the shutdown step vacuums to the cap |
| dnf caches             | dnf5 itself: `keepcache` is off, so downloaded packages go after each transaction                                                                                                | nothing; the metadata left is what the next update reads                 |
| retired ccy Go caches  | nothing: the pinned ccy (v0.1.30, `ccy-release.pin`) no longer binds `~/.cache/ccy/<project>/go`, so they only take space                                                        | one removal by the play that installs ccy                                |

## The shutdown step

`shutdown-with-update` is at its bash-limits ceiling (286 code lines, 295 statements) and may
not grow, so the step is Go: `update-only --tidy`, in `src-go/internal/sysupdate`, called once
by the bash after the update steps and before the countdown, with one line trimmed elsewhere to
keep the count. It runs as root with `SUDO_USER` naming the desktop user, as the update steps do.

1. Starts `container-images-prune.service` in the user's own manager
   (`systemctl --user -M <user>@ start`), which waits for the oneshot to finish; bounded.
2. `journalctl --vacuum-size=<cap>`, the cap read from the journald drop-in the play writes.
3. Prints free space for each local filesystem, and a loud warning for any under 10% free.

Each failure is said and journalled under the update steps' tag, and never stops the shutdown.
No sudo rule changes: the shutdown run is already root and calls the binary directly, and
`update-only --tidy` run by a user who is not root is refused rather than handed to sudo, since
the sudoers rule admits `update-only` only without arguments and widening it is the owner's
call.

## Goals

- The journal cannot grow past a fixed cap, and is vacuumed to it at each shutdown.
- A shutdown through the command prunes unused images by Plan 00235's rule and ends with a
  free-space line per filesystem, warning loudly under 10%.
- The retired ccy Go caches are gone from every host after its next play run.
- `shutdown-with-update` does not grow.

## Non-Goals

- Application data, repositories, checkouts, ccy session state, Flatpak app data.
- A second podman rule, or lightning-lts's verify retention, here.
- `dnf clean all`.

## Tasks

### Phase 1: Plan

- [x] ✅ **Task 1.1**: This plan; checked against the live plans by the dedupe scout. It named
  Plan 00235 (podman, covered there), Plan 00062 (the blocked disk-reclaim menu; `reclaim`
  already ships its journal and dnf steps) and Plan 00276 (the lts-verify trees are lts-verify's).
- [x] ✅ **Task 1.2**: The coordinator's direction: this design plus the shutdown step.

### Phase 2: The tidy step

- [ ] ⬜ **Task 2.1**: Tests first through `execx`'s fake: the three parts in order, the unit
  started in the user's manager, the vacuum to the drop-in's cap, a filesystem under 10% warned,
  a failed or missing part listed while the next still runs.
- [ ] ⬜ **Task 2.2**: `Tidy` in `sysupdate`, run by `update-only --tidy` (root only); the
  usage text follows. No sudoers change.
- [ ] ⬜ **Task 2.3**: `shutdown-with-update` calls it after the updates, staying within its
  allowlist row; `scripts/test-shutdown-with-update.bash` covers the call.

### Phase 3: The play changes

- [ ] ⬜ **Task 3.1**: A journald drop-in `SystemMaxUse=` from host_vars (500M by default,
  documented in `localhost.yml.dist`), deployed by `play-basic-configs.yml`, journald restarted
  by a handler.
- [ ] ⬜ **Task 3.2**: `play-claude-yolo.yml` removes the retired `~/.cache/ccy/*/go` and
  `go.lock`, refusing a match that is a link.
- [ ] ⬜ **Task 3.3**: Independent review (`qa-reviewer`), land on F44, queue the play runs in
  `meta-deploy.list`.

### Phase 4: Host

- [ ] ⬜ **Task 4.1**: The host seat runs the queue; at the next `shutdown-with-update` the
  journal shows the tidy step's lines (the unit ran, the vacuum, a free-space line per
  filesystem); no `~/.cache/ccy/*/go` remains.

## Success Criteria

- [ ] `journalctl --disk-usage` stays under the cap.
- [ ] A tidy run prints the prune, the vacuum and one free-space line per filesystem, and a
  failed part never stops it.
- [ ] No `~/.cache/ccy/*/go` on a host after its play run, and nothing else under it removed.
- [ ] `shutdown-with-update`'s allowlist row is unchanged or smaller.

## Delivery & Milestones

- Plan: this commit.
