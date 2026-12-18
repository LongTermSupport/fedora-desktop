# Plan 00242: consumer install follow ups

**Status**: In Progress (Tasks 1.2, 2.2, 3.1, 3.2, 3.3 done; Task 1.1 built, awaiting a host run; the rest need a host or VM run, or a design decision)
**Created**: 2026-10-30
**Owner**: joseph
**Priority**: Medium

## Overview

Plan 00228 built the consumer install: `./run.bash --consumer` sets up fedora-desktop for
people who do not write code, with no GitHub account, no SSH key on GitHub, no private config
repo and none of the developer tooling. The public repository is fetched anonymously over
HTTPS and only the plays whose `audience` key is `all` are installed. The choice is recorded
in `localhost.yml` as `install_audience: consumer` and honoured by `run.bash`, every play, the
optional-play menu and later runs.

It closed with work it decided on but did not build, and with findings from its final review
([261030-qa-reviewer-final.md](../Completed/00228-consumer-install-without-github/subagent-reports/261030-qa-reviewer-final.md))
that it did not fix. This plan holds them. Each task names where in Plan 00228 it comes from.

## Goals

- A consumer can update without a terminal (Decision 5's launcher).
- A consumer box has a route to becoming a developer one, or the docs say it has none.
- The mixed plays, the `--changed` path and the kickstart treat a consumer box as one.
- The consumer VM scenario's re-run checks the optional play it installed.

## Non-Goals

- A developer box becoming a consumer one (Plan 00228 Decision 6(c): refused).
- Plan 00137's signed self-update timer for consumer desktops (Decision 5(b), raised against
  Plan 00137).

## Tasks

### Phase 1: Updating and changing audience

- [ ] 🔄 **Task 1.1**: The desktop launcher "Update fedora-desktop" (Plan 00228 Decision 5,
  its default (a): "re-run `run.bash` (or a desktop launcher that runs it), HTTPS pull ... in
  this plan, with a desktop launcher entry named 'Update fedora-desktop'"). Built:
  `play-basic-configs.yml` deploys `update-fedora-desktop.desktop` (a terminal running the
  checkout's `run.bash`) on a consumer box only; the consumer VM checker gained
  `update-launcher-present` (21 checks, which proves only that the file exists with the right
  `Exec` and `Terminal`); `docs/installation.md` names it. Built, not yet seen working: still
  to prove are that GNOME accepts the entry (`desktop-file-validate`), that it launches, and
  whether the terminal stays open after `run.bash` ends (`consumer/app.go` exits with no
  pause). A non-consumer run now removes the entry (so an audience change
  cleans up); the developer desktop checker now proves it absent (`update-launcher-absent`, 17 checks). The live check is the next `desktop-consumer-install`
  run on the host: `rerun-consumer-install.bash` (this folder) is queued in `meta-deploy.list`.
- [x] ✅ **Task 1.2**: DECIDED B, refuse and document, as a reversible decision (the owner may
  reverse it; journal entry in this plan's JOURNAL). `docs/installation.md` now says a consumer
  install stays one. A consumer box becoming a developer one (Plan 00228 Decision 6(a)). The
  decision says it is "supported by re-running with the developer flag", but no such flag
  exists, and the `CONSUMER_BOX` branch of `run.bash` sends every plain run on a box whose `localhost.yml` holds
  `install_audience: consumer` back to the consumer install. Decide: build the route (a flag
  that runs the GitHub steps and moves origin to SSH), or refuse it and say so in
  `docs/installation.md`.
  - **The decision, in plain words.** A consumer box is a desktop set up from a public
    checkout over HTTPS with no GitHub login, no developer tools and no linger. Plan 00228 said
    such a box can later become a developer one by re-running with a developer flag, but that
    flag was never built, and today every plain re-run sends the box back to the consumer
    install. Two ways out:
    - **Option A, build the route.** Add one flag (for example `run.bash --developer`) that
      switches the box's audience to developer, runs the GitHub login and SSH key steps, moves
      the checkout's origin to SSH and turns the developer parts on. Cost: a new flag with its
      own tests, a path on a real box that changes the remote, and a second route to keep working.
    - **Option B, refuse it and say so.** Keep consumer boxes consumer. `docs/installation.md`
      says that becoming a developer machine means a fresh developer install, and Plan 00228's
      Decision 6(a) is amended to match. Cost: a consumer who later wants to develop reinstalls.
    - **Recommendation: B**, because no one has asked for the route and a half-converted box (an
      HTTPS remote with developer tools) is the failure to avoid; build A when a real need
      appears. Taken as B on the coordinator's direction (an engineering trade-off), after an
      independent review agreed; the one correction it made is in the docs wording: a fresh
      developer install on the same computer would still find the consumer marker, so the docs
      say to start from a fresh Fedora install.

### Phase 2: Moved from Plan 00228 Phase 6

- [ ] ⬜ **Task 2.1** (Plan 00228 Task 6.1): run.bash fully becomes a thin wrapper over Go, as
  its own plan: a fresh box has no Go and no checkout until the bash bootstrap has run, so
  that plan owns the bootstrap's shape. This may become its own plan; Task 2.3 depends on it.
- [x] ✅ **Task 2.2** (Plan 00228 Task 6.2): Gate the developer parts of mixed plays on a
  consumer box: linger (`play-systemd-user-tweaks.yml`) and any developer-only GNOME
  extension. Linger and the user-manager start in `play-systemd-user-tweaks.yml` now run
  only when `install_audience` is `developer`; the oomd tasks and the account lookup stay
  for every audience. No developer-only GNOME extension is installed by an `audience: all`
  play (not re-surveyed in this pass).
- [ ] ⬜ **Task 2.3** (Plan 00228 Task 6.3): A consumer `--changed` path in Go (today
  `--changed` on a consumer box runs run.bash's own play runner, which offers no GitHub issue
  there).
- [ ] ⬜ **Task 2.4** (Plan 00228 Task 6.4): A consumer choice in the kickstart
  (`fedora-install/ks.cfg`).
  - **The decision, in plain words.** The kickstart installs Fedora and, at the first login,
    its autostart wrapper runs a plain `./run.bash`, which is the developer install (it asks
    for a GitHub login). So a person who installs from the kickstart cannot get the everyday
    (consumer) install: the plain run makes the box a developer one, and a developer box
    refuses `--consumer` afterwards.
    - **Option A, ask once in the kickstart.** Add one question (who is this for: developer or
      everyday use), default developer, saved with the other kickstart answers, and have the
      first-boot wrapper run `./run.bash --consumer` when everyday is chosen. Cost: one new
      question in the installer, changes in `ks.cfg` and its two VM variants, and a VM run to
      prove the first login (a host run).
    - **Option B, leave the kickstart alone.** The everyday install stays a separate route
      (the `--consumer` command in `docs/installation.md`); a kickstart install is always a
      developer machine. Cost: no everyday route for a kickstart install.
    - **Recommendation: A** with the default staying developer, so nothing changes for anyone
      who just presses Enter. Not started: it changes what the installer asks, so it waits for
      the coordinator's word, and the VM run needs the host.

### Phase 3: The final review's open findings

- [x] ✅ **Task 3.1** (review finding 6; the limit is now said in the pass line): The consumer VM scenario's `rerun-changed-nothing`
  covers only the main playbook: the checker's re-run answers Enter at the app menu
  (`guest-acceptance-desktop-consumer-install.bash`), so a second run of the speech-to-text
  play is never checked, though eca1621dd rewrote how that play enables its extension. Pick
  the play again on the re-run, or say the limit in the pass line.
- [x] ✅ **Task 3.2** (review finding 7; `play-rclone.yml` is now `developer`, with the audience guard): `play-rclone.yml` is `audience: all`, so the consumer
  menu offers it, and when rclone is not configured its closing message tells the user to run
  `ansible-vault encrypt_string` and edit host_vars, a developer workflow. Make it
  `developer`, or give it consumer wording.
- [x] ✅ **Task 3.3** (review nit; every `run.bash` call site already uses `fedora_desktop_https_url`): `run.bash:1296` repeats the HTTPS URL that
  `fedora_desktop_https_url` already holds (defined later in the file). Use the one value;
  this changes run.bash, so it takes a `RUN_BASH_VERSION` bump.

### Phase 4: Review

- [ ] ⬜ **Task 4.1**: `qa-reviewer` over the plan diff; every BLOCK and FIX-BEFORE-MERGE
  finding resolved.

## Success Criteria

- [ ] Each task above is built, or decided against with the reason recorded here.
- [ ] `desktop-consumer-install` passes in the VM lab with the changes in.
- [ ] `./scripts/qa-all.bash` passes and `qa-reviewer` has no open BLOCK finding.

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00242-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Plan filed.
