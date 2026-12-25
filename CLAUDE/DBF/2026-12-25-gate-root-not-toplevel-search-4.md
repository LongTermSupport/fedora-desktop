# Search 4 for issue 791: by repository

Tree: commit aa47c15f1. Found by reading; no case below was reproduced by running it.
Result: 27 repositories, 35 places with no check (28 outside the plan folders, 7 inside).

This is the searcher's report with two things taken out: how each place goes wrong, and the rows of 13 places in
code owned elsewhere, which were reported to the owners. The other rows keep their numbers. What was done about each
is in the [record](2026-12-25-gate-root-not-toplevel-part-2.md).

## Technique

Every repository the project makes, keeps, is handed or finds was listed first, from clone, init, worktree and
`ansible.builtin.git` uses. Each was then followed to the programs that later run git in it, in bash, YAML, Python,
Go, kickstart and hooks. The code before each use was read for a check by the brief's definition.

## Repositories

| #   | Repository                               | Made by                                         | Lives                                      | Persists         | Can lie inside another               |
| --- | ---------------------------------------- | ----------------------------------------------- | ------------------------------------------ | ---------------- | ------------------------------------ |
| 1   | The project's own checkout               | run.bash `fd_checkout`, ks.cfg, a person        | /home/<user>/Projects/fedora-desktop       | yes              | yes, a home under git                |
| 2   | A project ccy is started in              | a person                                        | anywhere; /workspace in the container      | yes              | yes on the host; no in the container |
| 3   | A docker-in-lxc project                  | a person                                        | the working directory                      | yes              | yes                                  |
| 4   | Linked worktrees                         | a person or an agent                            | often untracked/ of a checkout             | yes              | yes                                  |
| 5   | Banner worktree                          | mark-branches-superseded.bash                   | mktemp                                     | no               | no                                   |
| 6   | Scopes cache clone                       | run.bash, removed and cloned again              | /home/<user>/.cache/fedora-desktop-scopes  | until next use   | yes                                  |
| 7   | Self-update deploy clone                 | play-self-update.yml                            | the play's `self_update_clone`, root-owned | yes              | unlikely                             |
| 8   | bash-git-prompt                          | play-git-configure-and-tools.yml                | /home/<user>/.bash-git-prompt              | yes              | yes                                  |
| 9   | lxc-bash                                 | play-lxc-install-config.yml                     | /home/<user>/Projects/lxc-bash             | yes              | yes                                  |
| 10  | gyrc                                     | play-musiccast.yml                              | the play's `gyrc_dir`                      | yes              | yes                                  |
| 11  | pyenv                                    | the upstream installer                          | /home/<user>/.pyenv                        | yes              | yes                                  |
| 12  | Watch-list clones                        | the watchlist Go tool                           | under untracked/ of the checkout           | yes              | always                               |
| 13  | Private reference clones                 | a person; read through the hooks daemon         | untracked/repos/                           | yes              | always                               |
| 14  | Hooks-daemon clone                       | the hooks daemon                                | .claude/hooks-daemon                       | yes              | always                               |
| 15  | Hooks-daemon stage clone                 | the hooks daemon                                | a stage folder                             | replaced per run | location not read                    |
| 16  | Projects saved and restored              | push.bash finds, pull-projects.bash clones      | /home/<user>/Projects/\*\*                 | yes              | yes                                  |
| 17  | Repositories made by the account helpers | clone-<alias>, git-init-with-account            | the working directory                      | yes              | yes                                  |
| 18  | Image build repositories                 | the ccy Dockerfile                              | /build, /teamchat, /repo                   | build only       | no                                   |
| 19  | Version-gate scratch clones              | qa-ccy-version-bump, qa-ccy-merge-commits       | mktemp                                     | no               | no                                   |
| 20  | Signing scratch repository               | helpers/github_signing                          | a temporary directory                      | no               | no                                   |
| 21  | Test fixtures                            | bash, Python and Go suites                      | mktemp; three suites use untracked/        | no               | those three, bounded by a ceiling    |
| 22  | The checkout in a VM guest               | run.bash or vmtest                              | the guest's home                           | the guest's life | no                                   |
| 23  | The CI checkout                          | actions/checkout                                | the runner's workspace                     | no               | no                                   |
| 24  | The repository a person stands in        | anyone                                          | anywhere                                   | yes              | yes                                  |
| 25  | Checkouts found in LXC containers        | anyone                                          | the container's file system                | yes              | yes; read as files, git is never run |
| 26  | Repositories kept by `plan_git_cache`    | plan scripts                                    | XDG_CACHE_HOME, else /home/<user>/.cache   | yes              | yes                                  |
| 27  | nvm                                      | the upstream installer, by play-nvm-install.yml | the installer's choice                     | yes              | yes. Upstream code not read          |

## Uses with no check, outside the plan folders: 28

### Can change a repository that was not meant

| #   | Place                                                               | Command                                            | Repo |
| --- | ------------------------------------------------------------------- | -------------------------------------------------- | ---- |
| 1   | scripts/qa-ccy-version-bump.bash:47-48, 58                          | read-tree --reset -u; update-ref HEAD; the hook    | 19   |
| 2   | scripts/qa-ccy-merge-commits.bash:58, 69-71, 74, 80                 | read-tree --reset -u; update-ref HEAD; MERGE_HEAD  | 19   |
| 3   | scripts/mark-branches-superseded.bash:234, 256, 260, 266            | diff; add; commit; push HEAD to the retired branch | 5    |
| 4   | playbooks/imports/play-git-configure-and-tools.yml:211              | ansible.builtin.git, update: true                  | 8    |
| 5   | playbooks/imports/optional/hardware-specific/play-musiccast.yml:111 | ansible.builtin.git, update: true                  | 10   |
| 6   | playbooks/imports/play-github-cli-multi.yml:1658-1659               | git init; git remote add origin                    | 17   |

### Can take a wrong answer for the right one

| #   | Place                                                                                          | Command                                     | Repo |
| --- | ---------------------------------------------------------------------------------------------- | ------------------------------------------- | ---- |
| 11  | playbooks/imports/play-lxc-install-config.yml:312                                              | ansible.builtin.git, update: false          | 9    |
| 12  | playbooks/imports/optional/common/play-self-update.yml:576                                     | ansible.builtin.git, update: false          | 7    |
| 18  | files/usr/local/sbin/fedora-desktop-self-update:119, used at 126, 131, 143                     | log; status; ls-files                       | 7    |
| 19  | helpers/play_ledger/git_history.py:66, called from changed_plays.py:412                        | ls-tree                                     | 1    |
| 24  | files/home/.local/share/vmtest/guest-acceptance-server.bash:67                                 | rev-parse HEAD                              | 22   |
| 25  | files/home/.local/share/vmtest/guest-acceptance-desktop.bash:59                                | rev-parse HEAD                              | 22   |
| 26  | files/home/.local/share/vmtest/guest-acceptance-desktop-consumer-install.bash:81, 100, 263     | rev-parse HEAD; remote get-url; branch name | 22   |
| 27  | files/home/.local/share/vmtest/guest-acceptance-server-github-token.bash:132, 147              | rev-parse HEAD; remote get-url              | 22   |
| 28  | files/home/.local/share/vmtest/guest-acceptance-server-host-health-kernel-change.bash:406, 410 | remote get-url; fetch --dry-run             | 22   |

Rows 4, 5, 11 and 12 rest on general knowledge of the Ansible git module, whose source is not in this tree.

## Uses with no check, in the plan folders: 7 (35 in all)

`276` is CLAUDE/Plan/00276-lightning-local-build/\_lightning-local-build.inc.bash. Rows 29 and 30 can change another
repository, and so can 31; rows 32 to 35 can take a wrong answer.

| #   | Place                                                                                                | Command                                                             | Repo |
| --- | ---------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- | ---- |
| 29  | 276:364, 366, 367, 371                                                                               | remote set-url origin; fetch --prune; fetch into refs/upstream/main | 26   |
| 30  | 276:1550, 1570, 1575                                                                                 | fetch; tag -s; push of the tag                                      | 26   |
| 31  | CLAUDE/Plan/00192-bash-line-in-the-sand-go-for-tooling/qa-changed-golden/capture.py:249-255, 265-269 | init; add -A; commit                                                | 21   |
| 32  | 276:375-376, 402-477, 518-519, 1537-1538, 1555, 1584                                                 | rev-parse; show; cat-file; merge-base; log; rev-list; tag --list    | 26   |
| 33  | CLAUDE/Plan/00161-agent-team-bus-matrix/\_acceptance-steps.inc.bash:551-553, 561                     | symbolic-ref; rev-parse; for-each-ref; merge-base                   | 21   |
| 34  | CLAUDE/Plan/00137-unattended-server-self-update/acceptance.bash:341                                  | rev-parse --short HEAD                                              | 7    |
| 35  | CLAUDE/Plan/Completed/00183-prompt-shows-stale-tracking-ref/triage-probe.bash:60, 61, 63             | log -1; rev-parse; status                                           | 8    |

## Uses judged checked

- **Plan scripts on the project's own checkout:** `checked_top` first, in every plan script found asking about it:
  plans 00083, 00109, 00124, 00125, 00142, 00157, 00161, 00169, 00171, 00192, 00194, 00201, 00203, 00228, 00262, 00265,
  00276, and the checkout named to 00183's probe.
- **Plan 00270 extract:** `src_git` and `clone_git` name the git directory (\_extract-steps.inc.bash:18-32), so the
  clone kept by `plan_git_cache` never walks up; its origin is also compared (271).
- **Plan libraries:** \_planlib.inc.bash and meta-deploy.bash never run git. \_git-cache.inc.bash gives a path and
  checks no repository: that is left to the caller. go-tool.bash builds with -buildvcs=false.
- **Plan scratch repositories under PLAN_GIT_TMP:** made by the same run (00081, 00111, 00138, 00139, 00167, 00169,
  00183, 00194, 00201, 00232, 00254). Not counted, as with the other fixtures below.
- **run.bash:** GIT_DIR and GIT_WORK_TREE are unset (957). `fd_checkout` needs an empty `--show-prefix` before it
  changes anything (824), and so does `create_github_issue` (1768). Line 3494 reads the origin before the check, but the
  check inside `fd_checkout` then refuses.
- **Plays:** play-git-hooks-security.yml (73) and play-vm-test-lab.yml (334) need an empty `--show-prefix`.
- **Python `require_top` with GIT_DIR and GIT_WORK_TREE dropped:** changed_plays, git_history.fetch, group_vars,
  affected_plays, self_update cycle and update, install_pyenv_versions. `head_commit` asks for the prefix itself, and
  the callback calls it before `dirty_state`, which has no check of its own.
- **Hook handlers:** hooks_path.py (empty prefix, clean environment).
- **Go QA gates:** `gittree.Open` compares the top level and refuses a foreign GIT_DIR.
- **Go tools:** `hostgit.CheckTop` in checkout-gate, disk-triage, watchlist, release-plan. gitx pins GIT_DIR itself.
- **Named by git directory:** common.bash:459, 671, 677; docker-in-lxc:163, 307; push.bash:525.
- **Scripts using `checked_top` in the checkout itself:** release.bash, qa-gitleaks.bash, and the root (not the scratch
  repository) in the scripts of rows 1 to 3.
- **secret-scan.bash:242:** compares the top level, variables dropped.
- **provision.sh sync preflight (553-572):** compares the top level, then requires the fixed origin.
- **Made by the same run:** the Dockerfile's repositories, vmtest's guest clone, github_signing's scratch repository,
  clone-<alias> (which returns if the clone failed), the CI checkouts.
- **Suites asking about the project's own checkout:** `checked_top` (bash and Python); staticunits_test.go compares.
- **Fixture repositories in fresh temporary directories:** checked by the definition. Not counted.

### The repository is whichever one the person stands in

Here the walk upward is the intended meaning, so these are not counted: \_bash-history-rank, \_git-account-helper, the
git, remote-<alias> and gh-update-git-config shell functions, the prompt commands, cc-teams.bash:112,
agent_bus/checkout.py:576, pingbus/cli.py:540 and 589, bus/seat/seat.go:75, hidden_git_mutation.py:274. The commit
hooks answer for the repository git started them in.

## Not read

- **Plan-folder scripts:** every line in a `*.bash` or `*.py` file that calls git was listed; the code around it was
  read where the repository is not the project's own checkout. Whole scripts were not read.
- **Refused in the first pass:** one command that listed CLAUDE/Plan/\*.bash with `ls` (rule R-PLAN-NUMBER-DISCOVERY),
  and the write of this file to a folder outside this worktree (rule R-SUBAGENT-CROSS-WORKTREE-WRITE). Neither was
  retried; the coordinator then named another way to read, and this path. No refusal in the second pass.
- **Kept out as told:** CLAUDE/DBF/, .semgrep/, src-go/qa/rules/, tests/helpers/test_git_top.py, the named headings.
- **environment/:** not opened.
- **Partly read:** test suites were judged from how they make their repositories, not line by line. Three
  files owned elsewhere were read around their git calls only.
- **Outside this tree:** the hooks-daemon package, ccy-teams and the Go front, teamchat, the nvm and pyenv installers,
  the Ansible modules.
