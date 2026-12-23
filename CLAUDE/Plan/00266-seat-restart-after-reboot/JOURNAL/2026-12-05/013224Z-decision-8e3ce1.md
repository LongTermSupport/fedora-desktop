## 01:32 · decision · — — meta-deploy.list: main playbook entry done, changed-plays held

`CLAUDE/Plan/meta-deploy.list` tidied on F44:

- **`playbooks/playbook-main.yml` removed**, with its description: it passed on the laptop at
  17:21 on 4 Dec, and a done entry leaves the list.
- **`changed-plays` held**, entry and description taken out for now. It would run
  `play-teamchat.yml`, whose team apply restarts the laptop's `teamchat-server@` and
  `teamchat-tls@` units. The team that shares that host asked for that to wait until its own
  jobs finish. `run.bash --changed` cannot leave one play out, and naming the other plays by
  hand would drop changed-plays' guard of running only plays that have run on the host before,
  so the whole entry waits.
- `00282-v1-agent-bus-removal` is unchanged.

When the hold lifts, put the entry below back into `meta-deploy.list` unchanged, after the
`00282-v1-agent-bus-removal` entry (with a blank line before it). Two things to check then:
its versions (ccy 3.124.674, container 2.84.674) against the launcher at that time, and its
line "in the main playbook entry above", because that entry has left the list. Word for word:

```text
# Issues 533, 531, 528, 525, 524, Plan 00268 Task 1.8 / issue 541, and Plan 00266's stat-error
# sweep with Plan 00269 decision 3.1-a (ccy 3.124.666, container 2.84.666): changed-plays is
# expected to pick up play-teamchat.yml, which builds the host's teamchat and a new member kit
# (LXC seats take the kit through the play's own lxc apply) and whose per-team apply creates each
# team's agents-only meta room, where receipts now go instead of the reports room (528); and
# play-claude-yolo.yml, whose launcher now requires container 2.84.674 (Plan 00270's line
# carries these changes), so the next ccy start rebuilds the image once. Also the plays the sweep's Go reaches: vmtest (play-vm-test-lab),
# ftp-camera, watermarking, speech-to-text, the nord and cli tools. The other changes: `teamchat
# help run` explains --resume-recorded, and a run with it and nothing to resume says on stderr
# that it starts fresh (533); teamchat-admin's lxc start and restart refuse a seat's stale
# .claude/hooks-daemon.env (531); a shutdown keeps the session record for ccy-sessions restore
# (525); the launcher's MemTotal read checks awk's status (524); a path that could not be looked
# at (a loop, no permission above it, an I/O error) is now said or refused, where it was taken for
# one that is not there (00266); ccy-teams seats add's lost-seat question says when a seat was
# last active (00269 3.1-a).
# It also picks up play-agent-bus-element.yml in full where it ran before (a ledger record, or
# files it deploys show it ran; on a host where it never ran, nothing is armed), which ARMS THE
# LIGHTNING MEMORY TRIPWIRE on every Lightning team of the v1 list: each gets diagnostics and a
# tripwire (trip 3G, max 4G, under the 5G cap) unless its entry says otherwise. It rebuilds
# agent-bus-lightning, rewrites each Lightning team's launcher with the traces and --log-file,
# writes lightning-tripwire.conf (mode 0600) in each instance folder, installs gdb and elfutils,
# and enables and starts the user service agent-bus-lightning-watch. Running instances are not
# restarted: each is traced and armed only once it is closed and reopened from its launcher. The
# v2 play-teamchat-element.yml runs too only if it has a record here, or files it deploys show it
# ran. No prompt beyond sudo's priming; nothing in host_vars to edit. Expected afterwards:
# claude-yolo --version prints 3.124.674, `teamchat help run` names --resume-recorded, the
# reports room gets no new receipt lines, and where the v1 element play ran,
# `systemctl --user is-active agent-bus-lightning-watch` says active.
# Issue 555: play-toolbox-install.yml runs again (in the main playbook entry above, or here if
# that one has already left the list). On a host where JetBrains Toolbox is set up (its desktop
# entry exists) it no longer starts Toolbox: expect "Launch JetBrains Toolbox to write its
# desktop entry" skipped, and nothing opening on the desktop. Report its summary and any
# FAILED task.
#
# Plan 00270 Task 1.2 (ccy 3.124.671): play-claude-yolo.yml now writes the checkout to
# /var/local/claude-yolo/checkout (root-owned, 0644) before it builds ccy-teams and
# cc-project-dir, which read it instead of a build flag; and it writes the set-going unit's compact
# floor only when host_vars sets ccy_restore_compact_floor_tokens. Expected afterwards: that file
# holds this checkout's path, `ccy-teams --help` and `cc-project-dir --help` run, and the unit has
# no Environment line unless the override is set. No prompt beyond sudo's priming.
changed-plays
```
