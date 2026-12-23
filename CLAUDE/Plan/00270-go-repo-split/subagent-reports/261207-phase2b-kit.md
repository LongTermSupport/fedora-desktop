# Plan 00270 Phase 2 (kit), second seat: seat report

## The CI failures, and their causes

- Run 47882972548 on `565851726` (Task 2.1) failed in "QA (diff, go)" on one test,
  `TestAChangeUnderAnExtractedTreePlansTheFreezeGate`: it assumed the shipped
  `src-go/extracted-trees.tsv` holds no row, and Task 2.1 gave it the 21 kit rows. The first
  seat fixed it (`2ae4735f9`, the test writes its own empty table).
- Run 47893170002 on `2ae4735f9` failed in its scope job: the branch held no protected tip,
  because F44 had moved. Fixed by merging origin/F44 `709e53b65` (`e69e944cd`, `--no-ff`, no
  conflict, no kit tree touched by the merge).

## CCY version

F44 is at 3.124.703; `ci/v1-deactivate-2` also claims 3.124.704, so this branch takes
3.124.705 (`fba63e6db`). The container stays 2.84.704, claimed by no other ci branch.

## Defence Before Fix sweep

Class: a test that copies a shipped data table into its world and relies on what that table
holds. Two more instances beside the one `2ae4735f9` fixed:

- `src-go/qa/changed/golden_test.go` copied the real freeze table into the recorded world on
  the stated assumption that it lists no tree; the world now writes its own empty table.
- `src-go/qa/extractedtrees/table_test.go` said the shipped table has no row until Task 2.6;
  the comment now says no test may depend on its row count.

The tests that still read the real table (`newRunWorld`'s planning in `rulegate_test.go`, the
rules' `TestKitHomesAreTheExtractedKitTrees`) name no file under a kit tree, or assert the
kit rows on purpose. No detector can express "relies on a shipped table's contents" in
general, so the class is fixed by sweep only.

## Run 47893808165 on `fba63e6db`

Three checks failed:

- helpers and rest: the same class again, this time for Task 2.5. Two tests prove that a change
  to a shared package reaches the packages that import it, and both used
  `src-go/internal/ui`. Since 2.5 the commands import the kit's `ui` from `vendor/`, so the
  frozen copy reaches nothing. `tests/helpers/self_update/test_affected_plays.py` and
  `scripts/test-qa-changed.bash` now name the vendored kit `ui` (and
  `src-go/internal/freeze/shared.go` where any Go file would do). The production routing was
  already right: a vendored kit change maps to podfreeze, lxcfreeze and the ccy-teams suite.
  A sweep of tests and scripts for paths under the 21 kit trees found no other case that reads
  the real repository. The rest are fixture worlds or injected inputs. Commit `69611ff4b`.
- go: `TestAFailedProofWriteIsProvenByTheNextRound` failed once in the failpoints stage. It
  passes 30 out of 30 runs on its own, and this change only rewrote import paths in that
  package. Logged as issue #575.

## State

- Run 47904060286 on `69611ff4b` stopped in its scope job because F44 had moved. `0eed1f185`
  merges origin/F44 `f7854426e` (no conflict, no kit tree touched).
- Run 47905372444 on `0eed1f185` passed in full: gitleaks, scope, helpers, rest and go.
- F44 `9dd09a206` already contains `0eed1f185`, through the Phase 3 branch's merge of this
  one. Tasks 2.1 and 2.5 are on F44 and there is nothing left to land from this branch except
  this report.
- Task 2.6 (deleting the frozen kit trees) has not been started.

## Handoff for Task 2.6

This seat's context is spent, so it stops here and leaves Task 2.6 to a fresh seat. The work
branch has origin/F44 `9dd09a206` merged in (`1129c66bd`), so 2.6 can start from it.

Facts already checked at `1129c66bd`:

- No Go file outside the 21 trees imports their old `fedora-desktop/src-go/internal/...`
  paths, so a `git rm -r` of the trees should build. Verify it with `go build ./...` and
  `go vet ./...` in `src-go/` and in `src-go/qa/`.
- The plan's gate for 2.6 is CI green on F44 and on F44-arm. Check both runs on the new F44
  before landing.
- Keep the 21 rows of `src-go/extracted-trees.tsv`. The acceptance needs the freeze gate to
  refuse a commit that recreates a deleted path, and `kitHomes` (`qa/rules/table.go`) is held
  to those rows by `TestKitHomesAreTheExtractedKitTrees`.
- `TestRepoGroupRowsExist` (`qa/rules/repoboundary_test.go`) requires each `repoGroups` row to
  be a directory, so the 21 `groupKit` rows in `qa/rules/table.go` (lines 610 to 687) must go.
  Still to decide: how the repo-boundary rule should group an import of the kit module once
  its rows are gone. Phase 3's teamchat tree may import `groupKit`, so do not delete the enum
  value without a replacement. Read `qa/rules/repoboundary.go` first.
- `extract.bash`'s `KIT_UNITS` check (lines 14 to 15 and 95 to 98) and
  `_extract-steps.inc.bash` lines 72 to 73 compare `KIT_UNITS` with the `groupKit` rows.
  Phase 3 shares these scripts.
- Prose that names the deleted paths and should be repointed at the kit module:
  `src-go/CLAUDE.md` (the shared-adapter list), `CLAUDE/GoProjectRules.md:2233`,
  `qa/rules/selfchildstderr.go:32`, the QA twins' package docs
  (`qa/internal/{fifotest,stdinread,testchild}`), `scripts/secret-screen.bash:14`,
  `helpers/stdin_text/stdin_text.py:47`, `docs/playbooks.md:59,67` and `CLAUDE/QA.md:3372`.
  Old plans, journals and the changelog are history; leave them alone.
- `image-source-paths` names no deleted tree, so the image's inputs should not change. Confirm
  this by regenerating it with `scripts/git-hooks/lib/ccy-image-source-paths.bash`.
