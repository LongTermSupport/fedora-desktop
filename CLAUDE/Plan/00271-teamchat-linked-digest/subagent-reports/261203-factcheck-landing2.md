# Fact-check: Plan 00271, diff 00271-teamchat-linked-digest.diff

Scope: the added lines of PLAN.md (Task 4.1 checkbox and text, Task 4.3 checkbox and text). Checked against the tree at origin/F44 1f60aff34.

8 claims: 6 VERIFIED, 0 REFUTED, 2 UNVERIFIABLE-HERE.

| #   | Quoted claim                                                           | Verdict           | Evidence                                                                                                                                                                                                         |
| --- | ---------------------------------------------------------------------- | ----------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Task 2.6 (`e1b561cec`) reached F44                                     | VERIFIED          | `git merge-base --is-ancestor e1b561cec origin/F44` succeeds; commit exists                                                                                                                                      |
| 2   | Task 2.6 is "ccy 3.124.169 / container 2.84.141"                       | VERIFIED          | At `e1b561cec`: `files/var/local/claude-yolo/claude-yolo:17` `CCY_VERSION="3.124.169"`, `:108` `REQUIRED_CONTAINER_VERSION="2.84.141"`; `Dockerfile:110` `claude-yolo-version="2.84.141"`                        |
| 3   | `TestThePluginSkillCopiesAreTheKits` reached F44                       | VERIFIED          | Exists at `src-go/internal/teamchat/member/kit/text_test.go`; `65d98f638` is an ancestor of origin/F44                                                                                                           |
| 4   | "the skills on F44 still teach `--digest`'s links and `permalink`"     | VERIFIED          | `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/teamchat/SKILL.md:92` (`permalink`), `:129` (`--digest`); `.../skills/coordinator/SKILL.md:182` (permalink links), `:192` (`questions --digest`) |
| 5   | Both plays queued in `meta-deploy.list`                                | VERIFIED          | `CLAUDE/Plan/meta-deploy.list:299` `playbooks/imports/play-claude-yolo.yml`; `:378` `playbooks/imports/play-teamchat.yml`                                                                                        |
| 6   | "Nothing of this plan's image changes is unbumped or off F44"          | UNVERIFIABLE-HERE | Covers the 2.6 bump and F44 membership (both verified above), but "nothing unbumped" is a repo-wide audit of every image change in the plan's range, which was not run.                                          |
| 7   | Task 4.3: "No findings for this plan (scope 3 of 261203-qa-review.md)" | VERIFIED          | `subagent-reports/261203-qa-review.md:39-41` "### Scope 3: Plan 00271 ... No findings."                                                                                                                          |
| 8   | "the changelog has every bump"                                         | UNVERIFIABLE-HERE | The QA review checks entries for 3.124.88-91 and 3.124.169 only (`261203-qa-review.md:43`); "every bump" across the plan's range was not audited.                                                                |

## REFUTED claims

None.
