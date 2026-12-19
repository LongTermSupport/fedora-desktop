# Plan 00297: laptop disk upkeep

**Status**: In Progress
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

A laptop with a btrfs root, a small `/boot` and rclone mounts with large caches runs out of
disk in three separate ways, and each has a quiet cause. btrfs allocates its whole device to
chunks and then cannot make a new one, so a filesystem with free space inside its chunks still
fails writes; nothing here rebalances it. The rclone mounts keep up to 100G of cache each for a
year (the owner ruled that cache is left alone: L3 is dropped, see Goals). The system log is
written twice, by journald and by rsyslog. This plan puts the two that are runaway or wasteful
(L1 and L4) under the playbooks, with a floor that warns loudly when it is crossed and no step
that deletes anything on its own.

The specification came from the owner's infrastructure seat. It had four items; this plan holds
three. **L2 (`/boot` headroom: the dracut drop-in that leaves nouveau out of the initramfs and
the kernel-transaction floor) is a separate unit built on its own branch by another seat**, and
is only referred to here. The three items here share one rule from the spec: every play is
idempotent, so a second run reports `changed=0`.

The host runs go through `meta-deploy.bash`, never a list of commands, and nothing in the
container runs Ansible.

## Goals

- **L1, btrfs maintenance.** `btrfsmaintenance` installed and configured so a monthly balance and
  a monthly scrub run on `/`, with the balance's rising usage list as its first-run ramp. A
  floor of 50 GiB unallocated, read from `btrfs filesystem usage -b` ("Device unallocated"),
  warned about loudly by the shutdown tidy report. Nothing deletes anything.
- **L3, rclone cache: DROPPED by the owner (Q161), not built.** The owner ruled: "the 100GB
  cloud drive cache should be left alone please - it is what it is, its inherently stable.
  Target things that are "runaway" usage, wasteful, unoptimal, unconstrained". The rclone
  mounts' cache defaults stay as they are. (The cap proposal that was here: 20G, 336h and a
  50G minimum free space per mount.) The same test applies to anything proposed under this
  plan: runaway, wasteful or unconstrained usage only.
- **L4, logs.** journald stays capped at the existing `SystemMaxUse` default (500M) and gets
  `Storage=persistent`. rsyslog is disabled and stopped (not masked), enforced on every run
  unless `host_vars` sets `rsyslog_disabled: false`. Rotated `/var/log/messages-*` files age
  out through logrotate over its rotate period: the package's stanza has no `notifempty`, so
  logrotate's `ifempty` default keeps rotating the empty file (Fedora's defaults are weekly,
  rotate 4; stated as the default, not as read on every host). The play deletes nothing.
- A stated test and recovery path for each item, and `changed=0` on a second run.

## Non-Goals

- **L2.** The `/boot` work is not in this plan; see the Overview.
- Deleting anything automatically: no balance beyond the maintenance timers, no cache purge, no
  log removal, no kernel removal. The floors only warn.
- Masking rsyslog, or removing its package.
- A trim timer: `fstrim.timer` already runs, and the maintenance package's own trim and defrag
  stay `none`.
- Changing the journald cap value (it is `journald_system_max_use`, Plan 00289).

## Facts established, and what is still open

Read from the tree on the day this plan was written:

- `playbooks/imports/play-basic-configs.yml` already writes
  `/etc/systemd/journald.conf.d/50-fedora-desktop-size.conf` with `SystemMaxUse` from
  `journald_system_max_use` (default `500M`) and restarts journald by handler. It sets no
  `Storage=`. `update-only --tidy` (`internal/sysupdate`, `Tidy`) vacuums to that cap and prints
  each filesystem's free space at each shutdown; it is the natural home of the floors.
- `playbooks/imports/optional/common/play-rclone.yml` templates each mount unit's `ExecStart`
  with `--vfs-cache-max-size {{ item.cache_max_size | default('100G') }}`,
  `--vfs-cache-max-age {{ item.cache_max_age | default('8760h') }}` and
  `--vfs-write-back {{ item.vfs_write_back | default('5s') }}`. It restarts each mount unit.
- Nothing in the playbooks mentions rsyslog or btrfsmaintenance.

Decided in review (the QA reviewer, with a note from another seat that differs on item 1):

1. **L1 gets an optional play of its own**, for btrfs hosts, guarded on the root filesystem's
   type. A host whose root is not btrfs runs a debug task saying "skipped: root is not btrfs",
   so the skip is shown and not silent. `play-basic-configs.yml` runs everywhere and stays out
   of it. (The other view was a task file included from `play-basic-configs.yml` behind the same
   guard, to avoid a playbook for four tasks; the reviewer's ruling is the one built, and the
   `qa-reviewer` agent is asked to look at the shape.) The Go floor of Task 1.5 applies to
   every btrfs filesystem the host has and needs no play.
2. **rclone is checked by flag, never by version number.** The play does not install or upgrade
   rclone. A read-only task runs `rclone mount --help` and an assert reads whether it lists
   `--vfs-cache-min-free-space`; the task needs `check_mode: false` and `changed_when: false`
   (without them `--check` skips it and the assert reads an empty result, the class of #693),
   and it runs before any task that writes or restarts. The failure message names the installed
   rclone's version; no version number appears in the logic.
3. **The real risk of restarting an rclone mount** is files written to the mount but not yet
   uploaded (`--vfs-write-back 5s`). Eviction to the new, smaller cache only takes clean files,
   but a stop that times out can drop pending uploads. Task 2.4 holds the guard.

Still open, for the first phase:

4. **How btrfsmaintenance applies a changed sysconfig on Fedora.** The package is believed to
   ship a refresh unit that regenerates the timers from `/etc/sysconfig/btrfsmaintenance`; Task
   1.4 reads the installed package on the host and has the play run or wait for that unit, so
   the new periods take effect. Not yet verified against the real package.

## Tasks

### Phase 1: L1, btrfs maintenance

- [x] ✅ **Task 1.1**: the optional play for btrfs hosts, guarded on the root filesystem's type
  (read from `ansible_mounts`); on a host whose root is not btrfs, a debug task says "skipped:
  root is not btrfs". It is a file in `playbooks/imports/optional/common/` like the other
  optional plays (not imported by `playbook-main.yml`), with its `scope` and `audience` headers.
- [x] ✅ **Task 1.2**: red first (Go tests in `src-go/qa/ansible/btrfsmaintenance_test.go`, seen failing before the play existed). A task asserting the plan's configuration: `btrfsmaintenance`
  present, the sysconfig values below set, both timers enabled. Seen failing on a host without
  them.
- [x] ✅ **Task 1.3**: install `btrfsmaintenance` from the Fedora repository and write
  `/etc/sysconfig/btrfsmaintenance` with: `BTRFS_BALANCE_PERIOD=monthly`,
  `BTRFS_BALANCE_MOUNTPOINTS="/"`, `BTRFS_BALANCE_DUSAGE="0 5 10 20"`,
  `BTRFS_BALANCE_MUSAGE="0 5 10"`, `BTRFS_SCRUB_PERIOD=monthly`,
  `BTRFS_SCRUB_MOUNTPOINTS="/"`, `BTRFS_TRIM_PERIOD=none`, `BTRFS_DEFRAG_PERIOD=none`.
- [x] ✅ **Task 1.4** (built as tasks gated on the sysconfig's register, not handlers; a
  dry run that skips the install skips the unit tasks too, through `btrfs_units_absent`;
  the refresh unit's behaviour is read from the package's upstream sources, still to be
  confirmed on the host's first run): enable `btrfs-balance.timer` and `btrfs-scrub.timer`; start
  `btrfs-balance.service` once, on the run that first writes the configuration (a handler on the
  configuration change), so a second run changes nothing. The service is a oneshot that can run
  for hours on a first balance, so the handler starts it with `no_block: true` and the play does
  not wait for it. Under `--check` a handler that a reported change would notify runs only as a
  preview. The rising `DUSAGE` list is itself the ramp: no separate first-run mode. Open item 4:
  the play also makes the package's refresh unit apply the changed sysconfig to the timers (run
  it, or wait for it), checked against the installed package, or the new periods may not take
  effect.
- [x] ✅ **Task 1.5** (built in `internal/sysupdate/btrfsfloor.go`, with `diskspace.BtrfsMounts`; an
  unreadable mount table is named once, by the free-space step): the floor, built after the `/boot` unit's owner lands it on F44 (it adds `/boot`
  to the same code and a floor package; this task reuses its warning shape so `tidy.go` has one
  way of saying "below the floor"). In `Tidy` (`src-go/internal/sysupdate/tidy.go`), beside
  `freeSpace`'s 10% `Statfs` warning and through the same output path, read
  `btrfs filesystem usage -b` for each btrfs filesystem and warn loudly when "Device
  unallocated" is below 50 GiB, naming the figure and the floor.
  - **Where it runs, and as whom:** `update-only --tidy` runs as root at shutdown, from
    `shutdown-with-update`, after the updates; `btrfs filesystem usage` needs root, which it
    has. It is refused to a non-root caller and never handed to sudo.
  - **Where a person sees it:** the same two places `freeSpace`'s warning goes: stderr, which is
    the shutdown screen and the terminal where `shutdown-with-update` ran, and the journal at
    warning priority (`r.Journal`), which the next login reads. Task 4.2's triage script prints
    it too.
  - **What it tells the owner to do:** the figure alone cannot tell a disk that needs a balance
    from one that is simply full. The warning says: if the data chunks are mostly empty, the
    monthly balance reclaims them (or run `btrfs balance` now); if they are full, `reclaim`
    shows what can go. It deletes nothing.
  - A filesystem that is not btrfs prints nothing for this; a failure to read the figure is an
    error returned in `Failed`, never a quiet pass; the fake has a case for the command
    failing.

### Phase 2: L3, rclone cache (dropped by the owner, Q161: the cache is left alone)

None of this phase is built. The tasks stay as the record of what was proposed.

- [x] ❌ **Task 2.1**: red first: a test that the templated unit carries the three flags and
  the kept write-back, seen failing.
- [x] ❌ **Task 2.2**: in `play-rclone.yml`, change the defaults to `cache_max_size` 20G and
  `cache_max_age` 336h, add `--vfs-cache-min-free-space {{ item.cache_min_free_space | default('50G') }}`
  to `ExecStart`, keep `--vfs-write-back`, and update the example comment block that documents
  the defaults.
- [x] ❌ **Task 2.3**: a fail-fast check, placed before any task that writes or restarts: a
  read-only `rclone mount --help` (with `check_mode: false` and `changed_when: false`, so a dry
  run still runs it) and an assert that the output lists `--vfs-cache-min-free-space`; the
  failure names the installed rclone's version. No version number is compared, and rclone is not
  installed or upgraded here.
- [x] ❌ **Task 2.4**: the restart risk (open item 3). Before the play restarts a mount unit, a
  check that no write-back upload is pending (rclone's `vfs/stats` over the remote control
  reports uploads in progress and queued) and a play failure naming the mount if one is; if the
  remote control is not available for a mount, the unit's `TimeoutStopSec` is raised so a stop
  has time to flush. The `vfs/stats` read is a command task with `check_mode: false` and
  `changed_when: false` (the rule of Task 2.3) and uses the remote control's authentication as
  the play already sets it. Unverified until the first run on the host: which `vfs/stats` fields
  report pending uploads, and what rclone does with a stop that times out. The deploy still goes at a quiet moment, and the plan's Recovery section
  says what to do after a restart that dropped an upload.

### Phase 3: L4, logs

- [x] ✅ **Task 3.1**: add `Storage=persistent` to the existing journald drop-in
  (`50-fedora-desktop-size.conf`); the cap and the handler stay as they are. Fedora's default
  `Storage=auto` is persistent where `/var/log/journal` exists (Task 4.2's triage reads whether
  it does on the laptop); the line states the intent and makes the directory, and the plan does
  not claim journald is volatile today. Red first: a test of the drop-in's content.
- [x] ✅ **Task 3.2**: disable and stop rsyslog (`enabled: false`, `state: stopped`, never
  masked), on every run, only where the unit exists; read the unit's presence from service facts,
  not from a swallowed error. Anything that reads `/var/log/messages` stops being fed (the
  journal has the same lines); the play's comment says so.
- [x] ✅ **Task 3.3**: note in the play that rotated `/var/log/messages-*` files are left to
  logrotate and are not removed by the play; they age out over logrotate's rotate period (the
  rsyslog stanza has no `notifempty`, so the empty file keeps rotating).

### Phase 4: tests, recovery and review

- [ ] ⬜ **Task 4.1**: `qa-ansible.bash` and the Go gate green. The new tasks follow the dry-run
  rules of [CLAUDE/QA.md](../../QA.md) (the two rules of #694 landing B, on F44 before any
  task here lands): a write into a directory a task makes is guarded by that task's register,
  and a task reading a file a skipped task would make is skipped too.
- [ ] ⬜ **Task 4.2**: a read-only `triage.bash` in this folder that prints, for the laptop, the
  unallocated figure, the timers' state, the rclone mount units' cache flags, the journald
  settings and rsyslog's state. It changes nothing and is re-runnable.
- [ ] ⬜ **Task 4.3**: a second run of each play reports `changed=0`; a first run on a
  converged host with `--check` previews each change.
- [ ] ⬜ **Task 4.4**: queue the host run in `CLAUDE/Plan/meta-deploy.list` and ask the team's
  host agent to run `./CLAUDE/Plan/meta-deploy.bash`.
- [ ] ⬜ **Task 4.5**: the `qa-reviewer` agent, then the QA reviewer's review of the whole plan.

## Recovery

Each item is reversible without data loss:

- **L1.** Set the maintenance periods to `none` and disable the two timers; a balance that has
  run moved data between chunks and lost none, and there is nothing to restore. If a balance is
  running when the machine must be used, `btrfs balance cancel /` stops it. A balance that
  stops on ENOSPC (a later pass found no unallocated space) is not a failure of the play and
  loses nothing; `journalctl -u btrfs-balance.service` says how it ended. The play sets only its
  eight keys of the sysconfig, in place, and the balance starts again whenever any of them
  changes; it starts at deploy whatever the power state, after the play prints
  `btrfs filesystem usage -b /` and fails on a root mounted read-only.
- **L3.** Dropped, so nothing to recover.
- **L4.** Remove the `Storage=persistent` line and run the play (the handler restarts
  journald). To bring rsyslog back, flip its task to `enabled: true` and `state: started` and
  run the play: a change to the playbook, never a manual `systemctl` (strict IaC).

(The dracut change of L2 and its recovery path belong to its own plan unit; the QA reviewer reviews that
part with care there.)

### L2 notes: the boot-image play

A dry run of the first L2 landing on the laptop showed it could not be deployed: play-nvidia's
system upgrade ran before the L2 tasks (a pending kernel would land in a `/boot` with 143M free),
its CUDA section had never run there (a real run would install the toolkit as a side effect),
`--check` failed at the CUDA install (the #694 class: a package from a repository `--check` only
simulates), and the room assert sized by the largest current image (170M) against 143M free,
though the new image is about 60M. The agreed design, on branch `fix-l2-boot-image-play`:

- The L2 tasks are `tasks/nvidia-boot-image.yml`, run by play-nvidia and, alone, by
  `play-nvidia-boot-image.yml` (no package task, no upgrade, no CUDA, no akmods).
- The kernel is the newest installed set (`update-only --newest-kernel`, the floor's rule); the
  tasks refuse, writing nothing, when grubby's default is another kernel.
- dracut builds into a temporary file under `/var/tmp`; `/boot`'s room is judged by that image's
  size plus 8 MiB; the image is copied into `/boot` under a temporary name, checked, and renamed
  over the old one. Both temporaries are removed on every path; a failure before the rename
  leaves `/boot` as it was. The reverse path puts the drop-in back on failure so the next run
  retries.
- play-nvidia's upgrade excludes `kernel*` while `update-only --boot-floor` exits 1; any exit but
  0 and 1 stops the play, naming `play-basic-configs.yml`.
- qa-ansible's read-of-skipped-write-in-check-mode now reports a package install after a
  repository task; its sweep fixed 17 installs in 9 plays.
- Not proven until the host run: dracut writing to an explicit output path, the copy's SELinux
  label in `/boot` (the copy module's default for the path, kept by the rename), and the
  `--check` run of play-nvidia end to end.

## Success Criteria

- [ ] The laptop's btrfs root has a monthly balance and scrub, and the shutdown tidy report warns
  when unallocated space falls below 50 GiB.
- [x] The rclone mounts' cache defaults are unchanged (L3 dropped by the owner, Q161).
- [ ] journald is persistent and capped; rsyslog is disabled and stopped.
- [ ] A second run of each play changes nothing, and `--check` previews without failing on a first
  run.
- [ ] Nothing in the plan deletes data automatically.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00297-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Plan written; not started.
