# Plan 00293: Rust build trees: stale ones reclaimed behind a person

**Status**: In Progress
**Created**: 2026-12-16
**Owner**: dev
**Priority**: High (the owner has made disk a priority)
**Issue**: fedora-desktop #655

## Overview

Every git worktree of a Rust project carries its own `target/` build tree, and on a machine
with several worktrees of two Rust projects those trees add up to about 80 GB. Issue #655
weighs four remedies. This plan records the choice and builds the part that lives in this
repository.

## Decision

Taken on the evidence in the design note on #655, settled by the team's coordinator:

- **No shared `CARGO_TARGET_DIR`** (option 1). Agents build different branches of one project
  at once; one tree would queue them on cargo's build lock and keep invalidating each other's
  artefacts, trading disk for a lot of build time.
- **No sccache as the disk fix** (option 2). It saves compile time, not disk: every worktree
  still writes a full `target/`, and the cache adds a volume of its own.
- **Removal is already git's** (option 3). `git worktree remove` deletes a worktree's ignored
  files, `target/` included. What leaves trees behind is the hooks daemon refusing that removal
  while `target/` matches no regenerable glob. That is fixed upstream:
  [hooks-daemon #754](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon/issues/754)
  (a per-project `branches.cleanup_after_merge.regenerable` entry is the fallback if it is
  declined).
- **Smaller debug trees belong to the ccy image's own repository.** This checkout's ccy tree is
  not deployed (`CLAUDE/ContainerRules.md`), so a `CARGO_PROFILE_DEV_DEBUG=line-tables-only`
  setting made here would reach no container. It is handed to the coordinator for
  lts-agentic-ccy.
- **Here: stale trees reclaimed behind a person** (the rest of option 4). `reclaim` gets a
  cleanup item that lists each Rust build tree with its size and when it was last built, and
  removes the stale ones behind its default-no confirmation. Not a timer: a tree in use must
  never be pulled from under a running build.

## Goals

- `reclaim` lists every Rust build tree under the scanned directories, with its size and age,
  and removes the ones not built in 14 days, only after the person confirms.
- The total size of build trees is measured before and after on a machine with several
  worktrees, and both totals are recorded here.

## Non-Goals

- Changing how cargo builds (a shared target directory, sccache, profile settings).
- Any automatic deletion without a person confirming.
- The disk-usage alert (#654): that one reports, this one reduces.

## Tasks

### Phase 1: The reclaim item

- [x] ✅ **Task 1.1**: Spec the item (E31; E11/E12 for item 11) as numbered expectations in `SPEC-reclaim.md` (Plan 00192):
  what counts as a Rust build tree (a `target/` directory holding cargo's `CACHEDIR.TAG`, beside
  a `Cargo.toml`), where it looks, how age is read, what is listed and what is removed.
- [x] ✅ **Task 1.2**: Tests first, through the package's fakes, seen red (`buildtrees_test.go`; the clock is `Env.Now`).
- [x] ✅ **Task 1.3**: The menu item in `src-go/internal/reclaim` (reclaim 2.1.0), green, with `qa-changed` passing.
- [x] ✅ **Task 1.4**: The independent review's findings fixed: a tree's age is its newest entry
  (cargo rewrites `.rustc_info.json` only when the toolchain changes), a tree not fully measured
  or holding a mount is never offered, each tree is measured again and cargo's lock asked just
  before it is removed, and `reclaim build-trees` (E31a) lists without removing.

### Phase 2: Measurement

- [x] ✅ **Task 2.1**: A plan-local `triage.bash`: `reclaim build-trees` built from the checkout,
  then the home filesystem's free space (read-only), so it measures exactly what reclaim removes.
- [ ] ⬜ **Task 2.2**: Before-and-after totals recorded here, from a run on the machine with the
  worktrees (SPEC-reclaim.md H6). That run is a laptop step, sent to its seat through the
  coordinator, after the play that installs `reclaim` has run there.

## Success Criteria

- [ ] The item is installed by the play that installs `reclaim`, not by hand.
- [ ] A stale build tree is removed only after a confirmation, and a recent one is never offered.
- [ ] The before-and-after totals are recorded in this plan.

## Delivery & Milestones

- Decision recorded on #655.
