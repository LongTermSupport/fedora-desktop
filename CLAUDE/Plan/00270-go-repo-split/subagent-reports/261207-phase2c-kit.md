# Plan 00270 Task 2.6: the kit trees deleted

This seat took over from the second Phase 2 seat ([its handoff](261207-phase2b-kit.md)). The
work branch is the same one, with that seat's report commit `bfd7c33ce` in its history.

## What changed

- **The deletion** (`d33ef4a11`): the 21 trees of `src-go/extracted-trees.tsv` are removed in
  one plain `git rm -r`. Their 21 freeze rows stay, so the freeze gate still covers them.

- **The repo-boundary rule:** the 21 `groupKit` rows of `repoGroups` (`src-go/qa/rules/table.go`)
  are removed, because `TestRepoGroupRowsExist` requires every row to be a directory. Nothing
  replaces them (see the decision below). The `groupKit` value stays.

- **The extract scripts:** `extract.bash` and `_extract-steps.inc.bash` are not touched. Their
  kit check reads `table.go` at the source commit, so a kit run still works on any commit before
  this deletion. The Phase 3 seat can merge with no conflict from this branch.

- **The freeze table** (`src-go/extracted-trees.tsv`) is not touched.

- **Prose:** docs, comments and tests that described a deleted tree as a live package now name
  the kit's package. That covers `src-go/CLAUDE.md`, `CLAUDE/GoProjectRules.md`, `CLAUDE/QA.md`,
  `docs/playbooks.md`, the QA twins' package docs, `selfchildstderr.go`, `secret-screen.bash`,
  `stdin_text.py`, and Go comments in about 20 files. History was left alone: old plans,
  journals, the changelogs, `CLAUDE/WatchlistRuns`, and red/green records citing a file and line.
  Fixture worlds that build their own trees were also left alone: the `qa/changed`,
  `extractedtrees` and `importrewrite` tests, and the play-ledger helper tests.

## Decision: grouping kit imports in the repo-boundary rule

No kit rows, and no rule replaces them. An import of the kit module is outside src-go, so the
rule never judges it, and it needs no judging:

- Kit is the bottom of the order, so every group may import it.
- A kit package cannot import a fedora-desktop one. Every package of src-go that another module
  could import is under `internal/`, which Go refuses, and src-go holds only `cmd/`,
  `internal/`, `qa/` and `vendor/`.

Mapping the kit module's path onto `groupKit` was considered and dropped, because it could only
ever answer "allowed". The decision is written in the rule's doc, in its `GoProjectRules.md`
entry and in PLAN.md Task 2.6.

## Defence Before Fix: hollow tests

The qa-reviewer found two tests that had gone hollow. Both still named a kit package by its old
in-module path, so neither could match any more and both passed while checking nothing:

- `teamchat/member/kit` `imports_test.go`, matching `module+"/internal/reexec"`;
- `teamchat/seat` `remote_test.go`, matching `"internal/systemd"` and `"internal/execx"`.

A sweep exclusion in `checkoutguards/unitsandbox_test.go` also named a deleted tree.

- **The class:** a Go literal that names an extracted tree by its old path.
- **The detector:** `TestNoLiteralNamesAnExtractedTree` in `src-go/internal/checkoutguards`. It
  sweeps every tracked Go file of the src-go module, reads the trees from the freeze table, and
  matches the bare, `/`-led and module-prefixed spellings. It excludes `vendor/`, `testdata/` and
  the nested qa module, whose fixtures build their own worlds.
- **Why a test, not an analyzer:** the check needs the freeze table and the git listing, as the
  package's other sweeps do. `TestTheExtractedTreeCheckDiscriminates` proves the matching.
- **Red, then fixed:** run against the tree, the detector reported exactly four literals in those
  three files. The fixes:
  - the import guards now name the kit paths;
  - each guard gained a test proving it can fail (`TestTheReexecHelperIsTestOnly`,
    `TestTheUnitAskerCheckDiscriminates`);
  - the dead exclusion is gone, because the kit's `UnjudgedRenderers` already skips `vendor/`.
- **Green after the fix:** the detector passes, and so does every test, vet and golangci-lint run
  on the touched packages.

## Acceptance

- **Freeze gate:** `scripts/qa-extracted-trees.bash --files src-go/internal/clock/x.go`, with the
  file recreated, exits 1: "src-go/internal/clock was extracted to
  github.com/LongTermSupport/lts-agentic-go-kit (src-go/extracted-trees.tsv line 11)".
- **The kit at its pin:**
  `go list -deps -f '{{with .Module}}{{.Path}} {{.Version}}{{end}}' ./...` names
  `github.com/LongTermSupport/lts-agentic-go-kit v0.1.0`.
- **Build:** `go build ./...` and `go vet ./...` are clean in `src-go/` and in `src-go/qa/`.
  `go test ./rules/ ./extractedtrees/` passes in the qa module.
- **Image inputs:** regenerating `image-source-paths` gives the committed file unchanged, so no
  ccy version bump is needed.
- **`qa-changed.bash`:** every check passes except the Go stage. That stage cannot install
  ast-grep on arm64, which is
  [#426](https://github.com/LongTermSupport/fedora-desktop/issues/426), so CI judges it.
- **Plan:** Task 2.5 is marked done, and Task 2.6 records its state and the decision.

## Versions

- The ci run on `674d925e9` (47921844464) failed in go-qa's `mod` stage: once the trees were
  gone, `go.mod` was no longer tidy, because the Charm modules are now required only through the
  kit. `go mod tidy` moves them to indirect and `vendor/` is unchanged (`qa-go-deps` passes).
- `go.mod` is a ccy image input, so this bumps the versions: CCY 3.124.706 and container
  2.84.706, with an entry in `docs/ccy-changelog.md`.
- The same commit also fixes six comments that had been held back to avoid a bump for a
  comment-only edit: `teams/teamsystemd` and five teamchat member files.
- The Phase 3 seat bumps the same lines, so whichever branch lands second takes the higher
  versions.

## Gate state

- **F44:** the full QA run on `9dd09a206`, 47916707771, passed in every part.
- **This branch:** run 47924818281 on `ci/p270-kit-delete` at `bb7cb5131` (diff-mode QA against
  F44) passed in every part. The earlier run 47921844464 on `674d925e9` failed only in go-qa's
  `mod` stage, which `bb7cb5131` fixes.
- **F44-arm:** its tip `589acbba6` is from 2 November and has diverged from F44. Its last QA run,
  41400075124, failed. Its arm64 install run, 41400075079, passed. Task 2.6's gate "CI green on
  F44-arm" is therefore **not met**, and this seat does not move F44-arm.

## Faults logged

- The QA module's three twins of kit packages could now be the kit itself:
  [#577](https://github.com/LongTermSupport/fedora-desktop/issues/577).
- The local Go gate cannot run on arm64: already open as
  [#426](https://github.com/LongTermSupport/fedora-desktop/issues/426).
