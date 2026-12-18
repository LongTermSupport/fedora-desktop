# Plan 00290: statfs block size

**Status**: Complete (2026-12-15)
**Created**: 2026-12-15
**Owner**: dev
**Priority**: Medium
**Issue**: #657

## Overview

statfs counts a filesystem's blocks (`f_blocks`, `f_bfree`, `f_bavail`) in units of the
fragment size `f_frsize`; `f_bsize` is only the preferred I/O size. The speech-to-text recorder's
free-space check (`freeKB` in `src-go/internal/wsi/app.go`) multiplies `Bavail` by `Bsize`, so on
a filesystem where the two differ it misjudges the room left for a recording. The other statfs
readers in `src-go` use `Frsize` (`internal/diskspace`, `internal/vmtest/prune.go`).

The defect is fixed as a class (Defence Before Fix): a project rule in `src-go/qa/rules` that
refuses a statfs block count sized by anything but the fragment size, and its Python half, the
semgrep gate `statvfs-block-size` (`scripts/qa-statvfs-size.bash`), each proven red, swept over
the repository, then the fix of every instance, `freeKB` last.

## Goals

- A blocking project rule for the class, catalogued in `CLAUDE/GoProjectRules.md`, proven red on
  a fixture and on `freeKB`.
- Every instance an independent search or the rule finds, in every language, fixed.
- `freeKB` reading through `internal/diskspace`, with a test that reproduces the defect.

## Non-Goals

- Changing what the recorder does with the free space it measures.

## Tasks

### Phase 1: Defence

- [x] ✅ **Task 1.1**: Independent search before the rule (`dbf/search-statfs-block-size.md`):
  1 instance (`freeKB`), 3 correct readers
- [x] ✅ **Task 1.2**: The rule (`project_statfs_block_size`) and its fixtures, committed red: 9
  fixture findings, 1 real (`internal/wsi/app.go:89`)
- [x] ✅ **Task 1.3**: Scope decision against the search (in the report); widened to decimal
  units (`b332c30bd`), the cross-function extension referred to the owner

### Phase 2: Sweep and fix

- [x] ✅ **Task 2.1**: Sweep every language the class can occur in, fix every instance: 1
  instance, Go only; one more in vendored lts-agentic-teamchat (`internal/health/host.go`),
  filed upstream as lts-agentic-teamchat issue #138 and referred to the owner in the report
- [x] ✅ **Task 2.2**: Rule green and blocking through `scripts/qa-go-qa.bash`, and the Python
  rule `statvfs-block-size` through `scripts/qa-statvfs-size.bash`: CI's QA (full scope, every
  job green) on the merge commit `c443c9041`
- [x] ✅ **Task 2.3**: `freeKB` fixed with a reproducing test (`cf8e283a2`)

### Phase 3: Review

- [x] ✅ **Task 3.1**: DBF conformance review and report (`dbf/`): five passes, the work
  conforms on `787e3374f`
- [x] ✅ **Task 3.2**: qa-reviewer pass (its block, the rules package's scope row and count,
  fixed in `c125d8f05`), landed on F44 as the signed merge `c443c9041`

## Success Criteria

- [x] The rule fails the Go gate on the originating code and passes on the fixed tree (the
  `qa/rules` package's own tests green once its scope row and rule count were added)
- [ ] No in-class instance left in the repository: none in first-party code; the vendored one
  waits on lts-agentic-teamchat issue #138 and the owner's decision
- [x] Conformance review returns no unresolved finding about the work

## Delivery & Milestones

- F44 merge `c443c9041` (CI run 49612783137, green); work commits `4f07f1388` (rule, red),
  `cf8e283a2` (fix), `b332c30bd`, `16e8b5897` (Go widenings), `69be37f45` (Python gate),
  `2f1894dbc`, `a0a0168fc`, `787e3374f` (Python widenings), `2dbb79864` (report),
  `c125d8f05` (scope row).
