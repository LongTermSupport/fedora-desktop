# Plan 00287: vm lab ccy scenarios

**Status**: In Progress
**Created**: 2026-12-09
**Owner**: joseph
**Priority**: Medium

## Overview

The owner wants the VM lab ([docs/vm-acceptance-testing.md](../../../docs/vm-acceptance-testing.md))
to be where a session-start fix is proven, not the owner's laptop. The lab provisions a fresh
Fedora guest from a commit and judges it with a guest checker, but no scenario looks at ccy
beyond "the launcher file is executable". `play-claude-yolo.yml` is in the main playbook, so
every provisioned guest already installs ccy from the pinned release and builds the image; what
is missing is a checker that judges the result.

Unit A adds the scenario `desktop-ccy-consistency`: it needs no Claude login, because it
judges what the install left on disk and in the image. Unit B, the #593 Lightning start check
offscreen in a guest, is deferred (below).

## Goals

- A bridge-reachable scenario on the desktop base, `desktop-ccy-consistency`, whose guest
  checker judges the installed ccy: the Go front is an ELF, `claude-yolo.bash` and `lib/` are
  there, `claude-yolo --version` is the pinned release, the Dockerfile's version label equals the
  launcher's required container version, and `claude-yolo:latest` exists with the matching
  version, Dockerfile-hash and source-commit labels and starts a trivial command.
- The scenario is documented in docs/vm-acceptance-testing.md and judged by
  `qa-vmtest-manifest.bash` (its `planned` count must equal the checker's).

## Non-Goals

- A Claude login, or a running ccy session: out of the lab's reach (a login is a human step).
- Unit B, the Lightning start check in the guest. **Deferred** until a base with the Lightning
  build cached exists: the installed Lightning is a flatpak-builder build of Qt and Rust that
  runs for a long time (Plan 00276: hundreds of build steps), repeated on every throwaway guest, and the host already has Plan
  00276's start check (`start-check.bash`), which touches no team window. Decided with the
  coordinator, 2026-12-09.
- Judging the ccy tree in the checkout: hosts install ccy from the pinned release, so the
  checker reads the installed files only.

## Tasks

### Phase 1: Unit A, the ccy consistency scenario

- [x] ✅ **Task 1.1**: The checker `files/home/.local/share/vmtest/guest-acceptance-desktop-ccy-consistency.bash`
  (the contract of the other checkers: `VMTEST-CHECK-PLANNED`, `VMTEST-CHECK`, evidence, done line),
  the manifest entry in `vars/vm-test-scenarios.yml` with its `planned` count, and the row and
  section in docs/vm-acceptance-testing.md.
- [ ] ⬜ **Task 1.2**: The manifest tests (`tests/helpers/vmtest/test_scenarios.py`) and the
  Python and bash gates pass; the qa-reviewer agent reviews the diff.
- [ ] ⬜ **Task 1.3**: One run on the laptop's lab, through the host seat (queued in
  `meta-deploy.list`, as its own entry, after the ccy v0.1.17 pin has landed): its verdict and
  every check's result are recorded here.

## Success Criteria

- [ ] `vmtest run desktop-ccy-consistency` returns a verdict with every check run, on the lab.
- [ ] A seat in a container can request it through the bridge (it is on the allowlist).

## Delivery & Milestones

Plan 00117 governs how the lab takes a checker from the commit under test: the new checker
reaches the guest the same way as the others, through the deployed lab files. Unit B is the
only follow-up; it needs a decision, not work, until a cached-build base exists.
