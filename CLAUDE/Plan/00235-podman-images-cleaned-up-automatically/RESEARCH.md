# Plan 00235: Context & Background

Moved out of [PLAN.md](PLAN.md) to keep it under the size limit. Research, with file:line for
every claim: [subagent-reports/261028-plan-research.md](subagent-reports/261028-plan-research.md).

## Facts

| #   | Fact                                                                                                                                                                                                                | Source                  |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------- |
| F1  | One btrfs for `/` and `/home`, 1.6T; 146G free (91%) after the VM lab's prune freed 107.5 GiB; it had been at 99%                                                                                                   | host agent, 2026-10-28  |
| F2  | Rootless overlay storage 769G; 694 images, 639 dangling, 628 used by no container; 14 containers; 35 volumes, 30 dangling                                                                                           | host agent              |
| F3  | Dangling by month: 2025-12 1, 2026-01 4, 02 13, 03 7, 04 3, 05 4, 06 10, 07 85, 08 249, 09 141, 10 122                                                                                                              | host agent              |
| F4  | Of the 400 newest dangling: 314 carry no `org.opencontainers.image.title`, 84 are one project's custom-Dockerfile base (a PHP server image), 2 the unifi controller's                                               | host agent              |
| F5  | Eight image-making paths (B1-B8); B1-B6 all run inside `ccy_image_build_locked`; B7 (devtools build) and B8 (unifi `compose pull`) do not; none removes the replaced image                                          | research §1             |
| F6  | Nothing in `playbooks/`, `tasks/`, `files/` prunes images; no prune timer exists                                                                                                                                    | research §2, host agent |
| F7  | `helpers/host_health` has no disk or podman probe; a failed user unit is already a finding                                                                                                                          | research §4             |
| F8  | An orphaned volume owned outside the current subuid range makes `podman system df` exit 125; reclaim 2.0.x copes by listing as JSON                                                                                 | host agent; research §2 |
| F9  | `lib/image-build-lock.bash` has 57 code lines (limit 60); the launcher is on the bash-limits ratchet (`scripts/bash-limits.allowlist:50`)                                                                           | research §1             |
| F10 | The first prune removed 639 things (299G freed), then left 3 c/storage temp dirs holding files owned by old-range uids; c/storage retries them on every layer store load and fails, so every image operation failed | host agent, 2026-10-28  |

`triage.bash` re-measures F1-F4 and F6 (`./triage.bash --du` for the store's size on disk).

## Hypotheses

- **H1**: most dangling images are ccy's own, chiefly B5 (the daily in-place Claude Code
  update commits onto each image a launch uses). Confirmed if triage's `labels` leg shows most
  newest-dangling images carry a `claude-yolo-version` label (project images inherit it from
  the base); refuted if most carry none.
- **H2**: `podman image prune` (dangling, unused) frees most of F2's 769G. Confirmed by the
  `images` leg's summed size (an upper bound: shared layers counted again) and by `--du`
  before and after the first timer run.

## Unverified premises

- That a stopped container's image is reported by `podman ps -a --format {{.ImageID}}` (the
  probe and the timer both rely on it; the Go fake must mirror the real output, Task 3.1).
- That `podman image rm <id>` refuses, rather than forces, an image a container uses (the
  self-prune leans on podman's own refusal as a second guard, never as the first).
- That c/storage's records are `overlay-layers/layers.json` (`id`, `parent`),
  `overlay-images/images.json` (`id`, `names`, `layer`, `mapped-layers`) and
  `overlay-containers/containers.json` (`id`, `names`, `image`, `layer`), each with a
  `volatile-` twin when present, and that a layer's files are under `overlay/<id>/` (Task 4.7a
  reads them; no vendored c/storage was reachable). The host triage shows it: an old-range
  directory under `overlay/` that no record names is reported as unattributed, never guessed.
- That chown on a lower layer of a running container's overlay is unsafe (the kernel calls a
  change under a mounted overlay undefined), so such a layer is HELD, never re-owned, until its
  containers stop.
- That an image podman calls a parent of another (it refuses to remove it) is one whose RootFS
  layers are all the first layers of the other's (P2 and S3 keep such an image; a wrong guess
  is a refused removal, which fails the prune run by name)
- That `podman commit --change 'LABEL k=v'` and `build --label` set an image label docker
  and podman both read (`images --format json` Labels)
- That no running container holds one of c/storage's lock files (storage.lock, the record
  stores' locks) for as long as it runs: the old-range busy guard fails on a held one, so if a
  running ccy session does hold one, the apply waits for the sessions to stop (the safe side).

## Precedent

Plan 00192 Task 3.10: the VM lab kept every failed run's overlay for ever. Its fix had the
shape this plan follows: a Go rule with one home, a dry run unless `--yes`, live things
(libvirt domains, `run.lock`) left, every eviction logged once it has happened, the evidence
the plans cite kept.
