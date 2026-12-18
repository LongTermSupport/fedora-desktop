# Plan fact check, Unit Q lxcattach edit (PLAN.md around line 377)

Checked against worktree untracked/wt-lxc, branch fix/lxcattach-release, current tree only.

## REFUTED

None.

## Table

| #   | Claim                                                                             | Verdict             | Evidence                                                                                                                                                                                                                                                               |
| --- | --------------------------------------------------------------------------------- | ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | `qa/lxcattach` is deleted                                                         | VERIFIED            | `ls src-go/qa/lxcattach` fails: no such file. `git ls-files src-go/qa` lists nothing named lxcattach apart from a wording testdata file (`src-go/qa/all/testdata/wording/lxc-attach-file-stream.txt`). Deleted by HEAD 595542467.                                      |
| 2   | The command tree `src-go/qa/cmd/qa-lxc-attach-streams` is gone                    | VERIFIED            | `ls src-go/qa/cmd` has no such entry; direct `ls` fails.                                                                                                                                                                                                               |
| 3   | The gate runs ccy's pinned release command `qa-lxc-attach-streams` with `--trees` | VERIFIED            | `scripts/qa-lxc-attach-streams.bash` fetches asset `qa-lxc-attach-streams-linux-$RELEASE_GOARCH` through `fetch_pinned`, checks the sha256 with `pin_value`, and ends with `exec ... --scripts ... --trees "$SCRIPT_DIR/qa-trees.tsv"`. `scripts/qa-trees.tsv` exists. |
| 4   | The pin is v0.1.44                                                                | VERIFIED            | `files/usr/local/share/ccy/ccy-release.pin:39` has `ccy_version: v0.1.44`.                                                                                                                                                                                             |
| 5   | The pin holds both qa-lxc-attach-streams sums                                     | VERIFIED            | pin lines 68 (linux-amd64) and 69 (linux-arm64).                                                                                                                                                                                                                       |
| 6   | `qa/nokill` goes the same way in its own unit                                     | VERIFIED, as intent | `src-go/qa/nokill` still exists, which fits "its own unit" being later. This is a plan intention, not a current-state claim.                                                                                                                                           |
| 7   | The v0.1.44 release command accepts `--trees`                                     | UNVERIFIABLE-HERE   | No clone of the ccy repository is on disk (`untracked/repos` is absent), and no source in this tree parses `--trees`. Running the downloaded release asset would settle it.                                                                                            |

## Notes, not claims in the diff

- `src-go/extracted-trees.tsv:92` still lists `src-go/qa/lxcattach` as a tree held by lts-agentic-ccy. The tree is gone, so the row is stale. The file header says deletions are allowed, so it is harmless to the gate.
- `src-go/CLAUDE.md` and `extract.bash` (lines 169 and 176) still name lxcattach. PLAN.md:191 lists `lxcattach` among the ccy gates still to extract, which now contradicts line 377.
- `INVENTORY.md:233` also names lxcattach.
- Check whether these should change in the same commit.
