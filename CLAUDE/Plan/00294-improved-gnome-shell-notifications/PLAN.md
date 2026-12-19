# Plan 00294: improved gnome shell notifications

**Status**: Research done, recommendation awaits the owner
**Created**: 2026-12-18
**Owner**: dev
**Priority**: Medium

## Overview

A chat client's notifications bundle in the GNOME notification system and cope badly with large
numbers of them. GNOME Shell 50 keeps at most 10 notifications per application (the oldest is
destroyed silently) and shows at most 3 banners at once; a burst from many rooms therefore loses
cards and shows a dot. This plan asks whether anything is better than that and whether the sender
can be fixed instead. The research is in [RESEARCH.md](RESEARCH.md).

The finding: the shell owns the notification service, so a second daemon is not possible on
GNOME. The cheapest fix is at the source (a digest card when many room cards arrive in a window;
the Lightning digest design (private) covers it). Shell extensions are the fallback, led by
Notification Configurator. Nothing is built by this plan yet: the owner picks the route.

## Goals

- A ranked shortlist with a recommendation, backed by the shell's own source (done: RESEARCH.md).
- The owner's answer on which failure they see, so the route is chosen on evidence.
- If a shell-side route is chosen: install it through Ansible with a pinned release and checksum.

## Non-Goals

- Replacing the notification daemon (not possible on GNOME).
- Changing the sender's code from this repository: that belongs to the sender's team.

## Tasks

### Phase 1: Research

- [x] ✅ **Task 1.1**: Read GNOME Shell 50 `messageTray.js` for the limits that apply.
- [x] ✅ **Task 1.2**: Establish what the sender sends (one card per room, replace by room, no stack hint).
- [x] ✅ **Task 1.3**: List the candidate extensions and the settings already present.

### Phase 2: Decide

- [ ] ⬜ **Task 2.1**: Confirm on the real Fedora 44 shell: `rpm -q gnome-shell`, how many cards stack, whether per-app stacks show.
- [ ] ⬜ **Task 2.2**: Owner answers which failure they see: banners missing, list full, or oldest messages gone.
- [x] ✅ **Task 2.3**: Read the shortlisted extensions' repositories (last commit, Shell 50 issues, licence); read Notification Configurator's rate-limit code first. Result: [SHORTLIST.md](SHORTLIST.md), scored against the owner's three problems.

### Phase 3: Build (only if a shell-side route is chosen)

- [ ] ⬜ **Task 3.1**: Ansible task installing the chosen extension from a pinned release with sha256; enable via dconf; verify on the laptop.

## Success Criteria

- [x] A ranked shortlist and recommendation are committed (RESEARCH.md section 4).
- [ ] The owner has chosen a route, or decided the source-side digest is enough.

## Delivery & Milestones

- Research committed with this plan; build waits on the owner's answer (Task 2.2).
