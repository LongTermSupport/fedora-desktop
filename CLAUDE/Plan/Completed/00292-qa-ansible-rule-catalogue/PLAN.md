# Plan 00292: qa ansible rule catalogue

**Status**: Complete (2026-12-15)
**Created**: 2026-12-15
**Owner**: dev
**Priority**: Medium

## Overview

`scripts/qa-ansible.bash` closes a clean run with a pass line that lists what it checked, and
its `--help` lists the rules it applies. Both lists are written by hand, apart from the rules
the scan runs, and both have fallen behind it (issue #659). The pass line names none of the
rule IDs: it leaves out `remote-dir-copy`, `probe-before-install`,
`module-built-for-running-kernel`, `command-always-changed` and others. The help leaves out
`ccy-tree-from-checkout` and `hardening-in-optional-play`. Someone confirming that a rule ran
(Defence Before Fix step 8) cannot tell from the output.

The fix is done by Defence Before Fix. The class is **a list of the gate's rules written
apart from the rules the scan can report, which can leave a rule out**. Its hazard: a rule the
scan runs looks absent, or a rule that was removed still looks present. The detector is a test
in the package. It reads the package's own source and holds that every rule ID the scan can
report is in one rule catalogue. The pass line and the help are then both built from that
catalogue.

## Goals

- One catalogue of the gate's rule IDs, with what each one checks.
- The pass line and the `--help` rule list are built from the catalogue.
- A test fails when a rule ID the scan can report is not in the catalogue.
- The failure count line and the JSON report name each check by its catalogue ID. Each report
  failure's `error` is `<id>: <what>`, and the audience and guessed-uid findings get report keys
  of their own (`checks.audience`, `checks.guessedUid`) rather than sharing `scope` and
  `factVars`. No consumer in the repository reads the old keys.

## Non-Goals

- Changing what any rule detects.
- The other QA gates' pass lines. The wider class is considered in the DBF report.

## Tasks

### Phase 1: Defence

- [x] ✅ **Task 1.1**: Independent search for the class, before the detector exists
  (`dbf/search-qa-ansible-rule-lists.md`)
- [x] ✅ **Task 1.2**: The catalogue test, committed red against the hand-written lists
  (`16bbe7819`; widened to the docs, red at `8873235cf` and `6a2eca4fa`)

### Phase 2: Fix

- [x] ✅ **Task 2.1**: The catalogue, with the pass line and the help built from it (green)
- [x] ✅ **Task 2.2**: Reconcile with the search, settle the scope, sweep (the Scope decision in
  `dbf/2026-12-15-qa-ansible-rule-lists.md`)

### Phase 3: Review

- [x] ✅ **Task 3.1**: Conformance review, DBF report, qa-reviewer. The qa-reviewer's findings
  were fixed in `c7d99f7d5`. The first conformance review's finding about the work widened the
  defence (test 8, red at `84577f43b`, green at `99fd1ea81`). The second review found the work
  conforms; its two report findings are resolved in the report (see its "Conformance review"
  section).

## Success Criteria

- [x] The test is red on the hand-written lists and green once they are built from the catalogue
- [x] A clean `scripts/qa-ansible.bash` run names every rule ID on its pass line
- [x] CI QA green on the merge to F44 (the landing moves F44 only to a merge commit CI passed)

## Delivery & Milestones

- Delivered 2026-12-15: the catalogue, the pass line, `--help`, the count line and the report
  built from it, and the eight-test defence, landed on F44 by a signed merge (issue #659).
