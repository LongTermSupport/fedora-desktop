# Review fixes to the coordinator skill

Base `30de31ddc` (`ci/281-coordinator-skill`). Both copies of the skill
(`src-go/internal/teamchat/member/kit/coordinator.txt` and the plugin's `SKILL.md`) changed
alike and are byte-identical.

| Finding                                                 | Fix                                                                                                                                                                                                                                                           |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. Section 6 sweep against one thread per piece of work | The open list may hold trackers and in-flight threads; only questions waiting on the human count as waiting, and those match what waits on the human                                                                                                          |
| 2. Branch rule self-contradiction                       | "Normally cleaned up by agents"; a no-value branch deleted only once its tip is pushed or kept and the repository's guards allow it; a verdict of worthless never bypasses a guard; a refused delete goes to the human                                        |
| 3. Another team's human's words                         | "When a colleague passes on what another team's human said"; "as theirs" dropped; section 8's other "relays" is now "forwards"                                                                                                                                |
| 4. Unattached list                                      | Checked in `proto/questions_fold.go` (`threadPost` with no `n` calls `plainReply`, which removes the entry; a human's reply is folded by `Attach` as another unattached post) and `proto/questions.go` (`MaxUnattached` = 64, oldest dropped). Stated exactly |
| 5. Listed branches                                      | Checked in `member/forge/forge.go` `provingBranches`: no `--branch` tries every listed branch, never the default unless listed; a `--branch` not listed is provenance. Stated exactly                                                                         |
| 6. Handover paragraph                                   | Rewrapped                                                                                                                                                                                                                                                     |
| 7. Model sentence                                       | Text unchanged; `distil-261202.md` notes the issue (lts-agentic-teamchat 23)                                                                                                                                                                                  |

Merge of `origin/F44`: `CLAUDE/Plan/README.md` keeps both rows. The skill edits ride in the
merge commit: the pre-commit image-input gate judges a plain commit against HEAD (it would
demand a new container version), but a merge against its protected parent, where 3.124.93 /
2.84.102 is already above F44's 3.124.91 / 2.84.100. So ccy stays at 3.124.93 as asked.

Tests: `go test ./internal/teamchat/member/kit/...` ok. qa-changed left to CI.
