# Fact check: Task 4.1 note and Task 4.3 pin text (ccy v0.1.19)

## REFUTED / qualified (most consequential first)

1. "The 70 Go units that are in that release ... frozen ... `git diff 3ef0a1afa..` over them empty."
   The row `src-go/qa/internal/testchild` freezes a path that does not exist in this repository, now
   or at `3ef0a1afa` (`git ls-tree -d 3ef0a1afa src-go/qa/internal/` lists no `testchild`). The ccy
   release holds it at `qa/internal/testchild`. The diff is empty only because there is nothing to
   diff, so 69 units are checked by the diff and 1 is a vacuous row. Plan change: say 69 here plus
   one release-only row, or drop the row.
2. "container 2.84.721 is pinned in `ccy-release.pin`". The pin file holds `ccy_version`,
   `ccy_source_commit`, `ccy_sha256`, `ccy_libs` and `ccy_lib_commands`. It has no container
   version (`grep 2.84` finds nothing). 2.84.721 is the release's own version (ccy
   `docs/ccy-changelog.md`, "0.1.19 - container 2.84.721"). Plan change: reword so the pin carries
   version, commit and sha256, and the release carries container 2.84.721.

## Claims

| #   | Claim                                                         | Verdict                 | Evidence                                                                                                                                     |
| --- | ------------------------------------------------------------- | ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | ccy v0.1.19 exists at commit `395c56a`                        | VERIFIED                | `git rev-parse v0.1.19^{commit}` gives 395c56a3fd49f537bf599ea3dd6f3e0334487a7d; the pin has the same `ccy_version` and `ccy_source_commit`  |
| 2   | Re-import is from this repository's `3ef0a1afa`               | VERIFIED                | tag message: "re-imported from fedora-desktop 3ef0a1afa (Plan 00270 Task 4.1)"                                                               |
| 3   | Container 2.84.721                                            | VERIFIED (release)      | v0.1.19 changelog and tag message; see REFUTED 2 on the pin                                                                                  |
| 4   | 70 Go units in `src-go/extracted-trees.tsv`                   | VERIFIED as a row count | `git diff 3ef0a1afa` shows 70 added `src-go` rows, all for the ccy repository; one is vacuous (REFUTED 1)                                    |
| 5   | `git diff 3ef0a1afa..` over the frozen trees is empty         | VERIFIED for 69         | `git diff --stat 3ef0a1afa -- <the 70 paths>` printed nothing; `testchild` caveat above                                                      |
| 6   | The release dropped `internal/hostgit`                        | VERIFIED                | `git ls-tree -r v0.1.19` has 0 paths with hostgit                                                                                            |
| 7   | The ccy repository's `internal/ccygit` replaces it            | VERIFIED (existence)    | `git ls-tree v0.1.19 internal/` lists `ccygit`; the replacement itself is not read                                                           |
| 8   | `internal/hostgit` is still here only and not frozen          | VERIFIED                | `src-go/internal/hostgit/hostgit.go` is tracked; no `hostgit` row in the tsv; Go files here still import it                                  |
| 9   | The tag verified as a GitHub-verified signed tag on `395c56a` | UNVERIFIABLE-HERE       | The tag object is SSH-signed and points at 395c56a. GitHub's verified flag needs the API or `ssh-keygen -Y verify` against `release-signers` |
| 10  | sha256 per asset, "10 commands for both architectures"        | NOT CHECKED             | outside the claims named by the caller                                                                                                       |

Notes: the ccy clone's working tree is at `00548f6` (not the tag), so every check used `git ls-tree`
and `git show` on `v0.1.19`. A temporary scratch file under `untracked/` was created and removed.
