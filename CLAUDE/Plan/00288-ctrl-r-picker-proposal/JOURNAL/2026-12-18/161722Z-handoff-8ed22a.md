## 16:17 · handoff · — — Wind-down: second ci/ merge pushed, landing left for CI

Wind-down hand-off (home server power-down). Task 2.1's code is reviewed and approved
(fd.7, review 3 at a0a0bb553: tmux suite 46/0, hidden-bindings and bash-limits gates
green; the meta-deploy entry for play-basic-configs.yml was already queued).

Landing state: the first signed merge on ci/plan-288-ctrl-r-picker (1ec304612, first
parent F44 1385c8dcf) was red in CI's full go-qa: project_repo_boundary had no
repoGroups row for cmd/bash-history-pick and internal/historypick. 7bc3e672c adds both
to the stays group; a second signed merge 14b2fd077 (parents 1ec304612, 7bc3e672c) is
pushed to the same ci/ branch, so F44 can move by merge commits only, no force push.

Local go-qa on 7bc3e672c: every detector passes; the test stage fails only qa/cmd/qa-js's
real-tool tests, which need extensions/node_modules (absent in this container; CI
installs it).

Next: read the CI run for 14b2fd077; if green and F44 is still 1385c8dcf, push
14b2fd077 to F44, remove the ci/ branch and worktrees, mark Task 2.1's last subtask.
If F44 moved, build a new merge on its tip on a new ci/ branch.
