# Plan 00284: plan drift detector

**Status**: In Progress
**Created**: 2026-12-03
**Owner**: dev
**Priority**: Medium

## Overview

Plans live in `CLAUDE/Plan/NNNNN-name/` in the same branches as the code, so each long-lived
line carries its own copy of a plan. Two lines held a copy of one plan; the default line's copy
showed phases open that the other line had built, a coordinator dispatched from the default
line's copy, and agents rebuilt the work. Plan QA judges one tree at a time, so nothing flagged
the disagreement (hooks-daemon issue #342).

This plan builds the smallest safe detector the owner approved (3 Dec: "if a detector can
provide defence safely and easily then yes lets get that done"): it compares each plan folder in
the checked-out tree with the same plan on the tips of the long-lived remote lines and warns,
never blocks, when another line has journal entries this tree lacks or a task ticked that is
open here. It is a Go tool shaped so the generic version can later move into the hooks daemon.

## Goals

- A coordinator is told, at session start and before dispatching a plan, which plans another
  line holds a newer copy of, naming the plan and the line.
- Silent when the lines agree; loud (exit 2, a warning at session start) when git fails.
- Git plumbing only: no checkout, no fetch, fast enough for every session start.

## Non-Goals

- Fetching: it reads the remote-tracking refs as they are.
- Merging or reconciling plan copies; deciding which copy is right.
- Plans that exist on only one line (a new plan on a work branch is not drift).
- Blocking anything.

## Tasks

### Phase 1: detector and wiring

- [x] ✅ **Task 1.1**: Go package `src-go/qa/plandrift`, test first: red on a fixture repository
  reproducing the incident (a second line ticks a phase and adds journal entries), green when
  the lines agree, exit 2 on a git error. Rules D1-D5 in its package doc.
- [x] ✅ **Task 1.2**: Command `src-go/qa/cmd/plan-drift` and wrapper `scripts/plan-drift.bash`
  (the coordinator's pre-dispatch command).
- [x] ✅ **Task 1.3**: Session-start project handler
  `.claude/hooks/handlers/session_start/plan_drift.py` running the wrapper, with tests.
- [x] ✅ **Task 1.4**: One paragraph in `CLAUDE/Coordinator.md`.

### Phase 2: review

- [x] ✅ **Task 2.1**: Correctness review of the diff range and the qa-reviewer, saved in
  `subagent-reports/`; findings fixed test first. The qa-reviewer found the handler was never
  registered with the daemon: Defence Before Fix rule K9 in `qa-hook-handlers` (every handler
  module has a `plugins.plugins` entry, CI's exempt run included), proven red on this branch,
  then the entry added; a handler test now loads it through the daemon's own loader. The
  correctness review's findings (journal day files, older copies, code-block checkboxes,
  archived copies, timeouts) are fixed by comparing from the merge base (D3).

## Success Criteria

- [ ] The fixture reproducing the incident is reported, naming plan and line; agreeing lines
  print nothing.
- [ ] CI green on `ci/plan-drift-detector`.

## Delivery & Milestones

- <!-- delivery commit hash -->
