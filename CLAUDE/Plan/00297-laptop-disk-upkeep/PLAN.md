# Plan 00297: laptop disk upkeep

**Status**: Not Started
**Created**: 2026-12-19
**Owner**: dev
**Priority**: Medium

## Overview

A laptop with a btrfs root, a small `/boot` and rclone mounts with large caches runs out of
disk in three separate ways, and each has a quiet cause. btrfs allocates its whole device to
chunks and then cannot make a new one, so a filesystem with free space inside its chunks still
fails writes; nothing here rebalances it. The rclone mounts keep up to 100G of cache each for a
year. The system log is written twice, by journald and by rsyslog. This plan puts each of the
three under the playbooks, with a floor that warns loudly when it is crossed and no step that
deletes anything on its own.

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
- **L3, rclone cache.** Every rclone mount entry gets `--vfs-cache-max-size 20G`,
  `--vfs-cache-max-age 336h` and a new templated `--vfs-cache-min-free-space 50G` by default,
  with `--vfs-write-back 5s` kept. A mount's own host variables still override each value.
- **L4, logs.** journald stays capped at the existing `SystemMaxUse` default (500M) and gets
  `Storage=persistent`. rsyslog is disabled and stopped (not masked), enforced on every run.
  Rotated `/var/log/messages-*` files age out through logrotate.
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

Open, to be settled in the first phase and recorded in the journal before the task that needs
it:

1. **Which play owns L1.** The laptop is btrfs; other hosts are not. The task needs a guard on
   the root filesystem's type, and a host that is not btrfs must skip it with the reason shown,
   not silently. `play-basic-configs.yml` runs everywhere; whether the btrfs items belong in it
   behind that guard or in a play of their own is a decision for the reviewer.
2. **rclone version.** The new flag needs rclone 1.75 or newer. The play should fail fast, naming
   the installed version, when the installed rclone does not list the flag, and not template a
   flag the binary rejects. Whether the play also installs or upgrades rclone is not decided.
3. **First-restart cost of L3.** Lowering the cache from 100G to 20G makes rclone evict down to
   the new size after each mount restarts. The deploy is at a quiet moment, as the spec says;
   how the owner tells that moment is the owner's.

## Tasks

### Phase 1: L1, btrfs maintenance

- [ ] ⬜ **Task 1.1**: settle open item 1 (the owning play and the btrfs guard); record the
  decision in the journal.
- [ ] ⬜ **Task 1.2**: red first. A task asserting the plan's configuration: `btrfsmaintenance`
  present, the sysconfig values below set, both timers enabled. Seen failing on a host without
  them.
- [ ] ⬜ **Task 1.3**: install `btrfsmaintenance` from the Fedora repository and write
  `/etc/sysconfig/btrfsmaintenance` with: `BTRFS_BALANCE_PERIOD=monthly`,
  `BTRFS_BALANCE_MOUNTPOINTS="/"`, `BTRFS_BALANCE_DUSAGE="0 5 10 20"`,
  `BTRFS_BALANCE_MUSAGE="0 5 10"`, `BTRFS_SCRUB_PERIOD=monthly`,
  `BTRFS_SCRUB_MOUNTPOINTS="/"`, `BTRFS_TRIM_PERIOD=none`, `BTRFS_DEFRAG_PERIOD=none`.
- [ ] ⬜ **Task 1.4**: enable `btrfs-balance.timer` and `btrfs-scrub.timer`; start
  `btrfs-balance.service` once, on the run that first writes the configuration (a handler on the
  configuration change), so a second run changes nothing. The rising `DUSAGE` list is itself the
  ramp: no separate first-run mode.
- [ ] ⬜ **Task 1.5**: the floor. In `update-only --tidy` (Go, test first through the fakes),
  read `btrfs filesystem usage -b` for each btrfs filesystem and print a loud warning when
  "Device unallocated" is below 50 GiB, naming the figure and the floor. A filesystem that is
  not btrfs prints nothing for this; a failure to read the figure is an error, never a quiet
  pass. It deletes nothing and exits as before.

### Phase 2: L3, rclone cache

- [ ] ⬜ **Task 2.1**: settle open item 2 (the rclone version check); red first: a test that the
  templated unit carries the three flags, seen failing.
- [ ] ⬜ **Task 2.2**: in `play-rclone.yml`, change the defaults to `cache_max_size` 20G and
  `cache_max_age` 336h, add `--vfs-cache-min-free-space {{ item.cache_min_free_space | default('50G') }}`
  to `ExecStart`, keep `--vfs-write-back`, and update the example comment block that documents
  the defaults.
- [ ] ⬜ **Task 2.3**: a fail-fast check that the installed rclone lists the flag, naming its
  version when it does not.
- [ ] ⬜ **Task 2.4**: the deploy note: the play restarts each mount unit, so it goes at a quiet
  moment (open item 3).

### Phase 3: L4, logs

- [ ] ⬜ **Task 3.1**: add `Storage=persistent` to the existing journald drop-in
  (`50-fedora-desktop-size.conf`); the cap and the handler stay as they are. Red first: a test of
  the drop-in's content.
- [ ] ⬜ **Task 3.2**: disable and stop rsyslog (`enabled: false`, `state: stopped`, never
  masked), on every run, only where the unit exists; read the unit's presence from service facts,
  not from a swallowed error.
- [ ] ⬜ **Task 3.3**: note in the play that rotated `/var/log/messages-*` files are left to
  logrotate and are not removed.

### Phase 4: tests, recovery and review

- [ ] ⬜ **Task 4.1**: `qa-ansible.bash` and the Go gate green. The new tasks follow the dry-run
  rules of [CLAUDE/QA.md](../../QA.md): a write into a directory a task makes is guarded by that
  task's register, and a task reading a file a skipped task would make is skipped too.
- [ ] ⬜ **Task 4.2**: a read-only `triage.bash` in this folder that prints, for the laptop, the
  unallocated figure, the timers' state, the rclone mount units' cache flags, the journald
  settings and rsyslog's state. It changes nothing and is re-runnable.
- [ ] ⬜ **Task 4.3**: a second run of each play reports `changed=0`; a first run on a
  converged host with `--check` previews each change.
- [ ] ⬜ **Task 4.4**: queue the host run in `CLAUDE/Plan/meta-deploy.list` and ask the team's
  host agent to run `./CLAUDE/Plan/meta-deploy.bash`.
- [ ] ⬜ **Task 4.5**: the `qa-reviewer` agent, then go-qa-ci's review of the whole plan.

## Recovery

Each item is reversible without data loss:

- **L1.** Set the maintenance periods to `none` and disable the two timers; a balance that has
  run moved data between chunks and lost none, and there is nothing to restore. If a balance is
  running when the machine must be used, `btrfs balance cancel /` stops it.
- **L3.** Restore the old values in the play's defaults (or override them per mount in the host
  variables) and run the play at a quiet moment; the cache refills as files are read.
- **L4.** Remove the `Storage=persistent` line and restart journald; re-enable rsyslog by
  deleting its task and starting the unit.

(The dracut change of L2 and its recovery path belong to its own plan unit; go-qa-ci reviews that
part with care there.)

## Success Criteria

- [ ] The laptop's btrfs root has a monthly balance and scrub, and the shutdown tidy report warns
  when unallocated space falls below 50 GiB.
- [ ] Every rclone mount unit carries the three cache flags; an override in a mount's host
  variables still wins.
- [ ] journald is persistent and capped; rsyslog is disabled and stopped.
- [ ] A second run of each play changes nothing, and `--check` previews without failing on a first
  run.
- [ ] Nothing in the plan deletes data automatically.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00297-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Plan written; not started.
