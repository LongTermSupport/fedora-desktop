# Plan 00291: remote dir copy cover

**Status**: Complete (2026-12-15)
**Created**: 2026-12-15
**Owner**: dev
**Priority**: Medium
**Issue**: #653

## Overview

The qa-ansible rule `remote-dir-copy` reports a `remote_src` directory copy unless a later
`ansible.builtin.file` task covers its destination with `recurse: true` and a mode. Its test of
"covers" (`modeSetUnder`) accepts repairs that leave the hazard: a mode that leaves the tree
unreadable to others, a templated mode, and a repair that does not run on every run that runs
the copy (a `when`, different tags, and other gates). The copied files then keep their source's
mode, and a rootless build cannot read them.

This plan widens the rule under Defence Before Fix. It proves the rule red on new fixture cases,
sweeps the repository, and fixes every instance it finds. The record is in `dbf/`.

## Goals

- A repair counts as covering only if it runs on every run that runs the copy, and leaves every
  copied file readable and every directory traversable by others.
- Every instance in the repository is fixed, and the rule stays blocking in `qa-ansible.bash`.

## Non-Goals

- Copies whose source cannot be told from a file by reading the task (the rule's known limit).

## Tasks

### Phase 1: Defence

- [x] ✅ **Task 1.1**: Independent search for the class (`dbf/search-remote-dir-copy-cover.md`)
- [x] ✅ **Task 1.2**: Red fixture cases for each way a repair fails to cover, committed red
  (4dea3ec77; the search's ignore_errors cases in 5cf659f0f)
- [x] ✅ **Task 1.3**: Rule widened, green on the fixtures (54a229a59, 1511edbf4); scope decision
  in `dbf/dbf-report-remote-dir-copy-cover.md`

### Phase 2: Sweep and fix

- [x] ✅ **Task 2.1**: Rule run over the repository: 0 findings, nothing to fix
- [x] ✅ **Task 2.2**: `CLAUDE/QA.md` remote-dir-copy section updated

### Phase 3: Review

- [x] ✅ **Task 3.1**: Conformance review (conforms; one recorded deviation), DBF report,
  qa-reviewer (PASS; its run_once finding widened the rule: 2ad274bbc red, fe71865c6 green)

## Success Criteria

- [x] Every fixture case red on the old rule, and green on the new one (three red commits)
- [x] `qa-ansible.bash` passes over the repository with the widened rule
- [x] CI QA green on the merge to F44 (the landing merge's run)

## Delivery & Milestones

- 4dea3ec77, 5cf659f0f, 2ad274bbc: the red fixtures
- 54a229a59, 1511edbf4, fe71865c6: the widened rule
- Owner decisions referred: two wider rules (`dbf/dbf-report-remote-dir-copy-cover.md`)
