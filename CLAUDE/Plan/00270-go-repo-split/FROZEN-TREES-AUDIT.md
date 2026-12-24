# The six frozen trees live code still imports

Six trees listed in `src-go/extracted-trees.tsv` are still imported as Go by code that is not
frozen. The rule (`CLAUDE.md`, "Moved Code Is Deleted, Not Frozen") says moved code is deleted
and a freeze lasts only "while the last reader is moved". Each row is judged here on one test:
does the repository the row names hold that code at a released version?

- **Yes:** the row is right. Moving the live readers onto that release is a sized task, and the
  copy here goes in the commit that stops using it.
- **No:** the code was never moved, and the row is wrong. It is removed, with this evidence cited
  in the commit.

## How it was checked (2026-12-18)

- The rows: every one of the six names `github.com/LongTermSupport/lts-agentic-ccy`.
- **The release:** ccy v0.1.62, a signed tag object on 746a4e2a0, the version this repository pins.
  Its tree (fetched in full, not truncated) holds these packages at the repository root:
  `qa/discovery`, `qa/internal/{proc,emit,rootargs,cmdmain}` and `matrixclients`.
- **The comparison:** file by file against F44 (0506b803d), first by blob hash, then by `diff`
  with the module path normalised on both sides, so a file that differs only in its import paths
  counts as the same.
- **The other homes:** the plan names two more. Unit Q names `lts-agentic-go-kit` as the single
  home of the QA plumbing; Q1 names `go-qa-ci` for generic gates. Neither holds any of the six:
  the kit at HEAD (latest release v0.6.2; `src-go/go.mod` requires v0.5.0), and `go-qa-ci` at
  HEAD (latest release v0.8.0).
- **Importability:** `src-go/go.mod` does not require the ccy module. Go refuses any import of
  another module's `internal/` packages, so nothing under ccy's `qa/internal/` can be imported
  here at any version.

## Per tree

| Tree (`src-go/`)         | In ccy v0.1.62                                                                                                                                                                                                                                      | Importable from here                                   | Live importers here                                                                               | Verdict                                                                                |
| ------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ | ------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| `qa/internal/emit`       | the same 2 files, byte for byte                                                                                                                                                                                                                     | no: ccy `internal/`                                    | most of `src-go/qa` (every gate's output)                                                         | **Row wrong.** ccy holds a copy for its own QA; fedora-desktop cannot consume it.      |
| `qa/internal/rootargs`   | the same 2 files, byte for byte                                                                                                                                                                                                                     | no: ccy `internal/`                                    | most of `src-go/qa`                                                                               | **Row wrong**, as for `emit`.                                                          |
| `qa/internal/cmdmain`    | `cmdmain.go` the same; `cmdmain_test.go` the same apart from import paths; ccy adds `version.go` and its test                                                                                                                                       | no: ccy `internal/`                                    | every `src-go/qa/cmd/*` main, and `cmdmaintest`                                                   | **Row wrong**, as for `emit`. ccy's copy has moved on.                                 |
| `qa/internal/proc`       | **forked both ways.** `proc.go` differs in 2 lines and `proc_test.go` in 36. Here only: `tree.go` and `tree_test.go`, the whole-process-tree timeout from issue 610 (bcf2c6ee3, 2026-12-09). ccy only: `priority.go` and its test.                  | no: ccy `internal/`                                    | the QA gate runner (`qa/all`, `qa/changed`, the gates that run a child)                           | **Row wrong.** Moving readers onto ccy's copy would drop the issue 610 fix.            |
| `qa/discovery`           | **forked both ways.** `list.go` the same; `run.go` differs in 132 lines, `run_test.go` in 105, `realtree_test.go` in 62. Here only: `trees.go` (d1c4989ab). ccy only: `shebang.go`, `markdown_test.go`, `symlinkroot_test.go`, `treesflag_test.go`. | yes (not `internal/`), but go.mod does not require ccy | 17 non-test files under `src-go/qa` (every gate that discovers files)                             | **Row wrong.** Two different programs share a name; neither is a release of the other. |
| `internal/matrixclients` | at `matrixclients/` (public): the same 3 files; `list.go` is this repository's code plus one function, `AppIDs` (9 lines)                                                                                                                           | yes, once go.mod requires ccy                          | live: `internal/chatclientinfo`, `cmd/chat-client-info`; test only: `internal/matrixclientguards` | **Row right.** ccy holds the code, ahead of the copy here.                             |

## Checked again (2026-12-23), with the rows the first check left out

Against ccy v0.1.70 (the pin) and v0.1.72 (the latest release):

| Tree (`src-go/`)                                  | In ccy's release                                                                                                                    | Verdict                                                                                                                              |
| ------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `qa/internal/rootpath`, `qa/internal/cmdmaintest` | under `qa/internal/`, so not importable from here                                                                                   | **Row wrong**, as for `emit`.                                                                                                        |
| the five of the first check                       | where they were: four under `qa/internal/`, and `qa/discovery` forked, in a nested module with no version tag of its own to require | **Row wrong**, unchanged.                                                                                                            |
| `qa/nokill`, `qa/cmd/qa-nokill-containerwatch`    | the command `qa-nokill-containerwatch` is a release asset for both architectures in v0.1.70 and v0.1.72                             | **Row right.** The gate can fetch the pinned release's command, as `qa-lxc-attach-streams` does, and the copy here is then deleted.  |
| `internal/desktopenv`                             | under `internal/`, so not importable; the kit has a public `desktopenv` on its main branch, in no release yet                       | **Row stays.** The code has a public home that is one kit release away: `internal/open` moves onto it then, and the copy is deleted. |

## What follows

- **The seven wrong rows** (`emit`, `rootargs`, `rootpath`, `cmdmain`, `cmdmaintest`, `proc`,
  `discovery`): Task 4.5 corrects them and cites this file. `emit` and `rootargs` have since moved
  to the kit, so their rows name it; the other five trees go back to being this repository's own
  code until the kit publishes them (Unit Q). Unit Q stays as written, and its first step is now the kit release.
- **Open, later in this plan: which copy of `proc` and `discovery` becomes the one copy.** The
  two repositories now hold different programs under these names: the issue 610 tree reaping
  and `trees.go` exist only here, and `priority.go`, `shebang.go` and `--trees` handling exist
  only in ccy. Removing the rows does not settle the fork. Before Unit Q publishes them from
  the kit, one side's changes are merged into the other and that copy becomes the only one, so
  the fork does not become permanent by default.
- **The right row** (`matrixclients`): Task 4.6 moves its live readers onto ccy's release and
  deletes the copy in the same commit.
