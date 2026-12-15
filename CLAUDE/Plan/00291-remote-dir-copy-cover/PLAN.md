# Plan 00291: remote dir copy cover

**Status**: In Progress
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

- [ ] ⬜ **Task 1.1**: Independent search for the class (`dbf/search-remote-dir-copy-cover.md`)
- [ ] ⬜ **Task 1.2**: Red fixture cases for each way a repair fails to cover, committed red
- [ ] ⬜ **Task 1.3**: Rule widened; green on the fixtures; scope decision recorded

### Phase 2: Sweep and fix

- [ ] ⬜ **Task 2.1**: Rule run over the repository; every finding fixed
- [ ] ⬜ **Task 2.2**: `CLAUDE/QA.md` remote-dir-copy section updated

### Phase 3: Review

- [ ] ⬜ **Task 3.1**: Conformance review, DBF report, qa-reviewer

## Success Criteria

- [ ] Every fixture case red on the old rule, and green on the new one
- [ ] `qa-ansible.bash` passes over the repository with the widened rule
- [ ] CI QA green on the merge to F44

## Delivery & Milestones

- Not yet delivered
