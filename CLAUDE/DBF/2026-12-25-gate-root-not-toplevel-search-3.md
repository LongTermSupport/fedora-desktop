# Third search for issue #791: git asked about a directory nobody checked

Tree: branch commit `3c097332d`, read only. Its HEAD was the same and no tracked file was changed when the search ended.
Technique: parsed code (syntax trees), not text matches. Nothing in the tree was run.

## Result

| Group                                         | Unchecked calls | Change a checkout                             |
| --------------------------------------------- | --------------- | --------------------------------------------- |
| Go tools (`src-go/internal`)                  | 3               | none directly; two feed a removal             |
| Go gates (`src-go/qa`)                        | 0               |                                               |
| Python helpers and tools                      | 8               | 1 (`update.py`, every git call of the module) |
| Python in plan folders                        | 9               | none                                          |
| `run.bash`                                    | 13              | 5                                             |
| Shell under `files/`                          | 1               | its answer says where seat files go           |
| Playbooks                                     | 5               | 2                                             |
| Bash in plan folders                          | 75              | 2                                             |
| `scripts/`, git hooks, test suites, workflows | 0               |                                               |
| **Total**                                     | **114**         |                                               |

A further 31 calls are guarded only by a test that a directory or a `.git` entry exists. They are listed apart, because that
test is not one of the checks named in the class.

A call is one source line that runs git. A helper used by several callers is counted once, at the line that starts git.

The five I would look at first:

1. `run.bash:825-849` (`fd_checkout`). The only guard is that the directory exists. A directory at that path without a repository
   of its own, inside another checkout, has the outer repository's origin rewritten, then fetched, pulled or switched.
2. `playbooks/imports/play-git-hooks-security.yml:71`. Sets `core.hooksPath` in whichever repository git finds from the play's root.
3. `src-go/internal/disktriage/worktrees.go:121,138`. The repository is checked; each linked worktree is not. A worktree directory
   that has lost its `.git` file and lies inside the main checkout is judged by the main checkout's state.
4. `helpers/self_update/update.py:171`. Every git call of the module goes through this line, with `fetch`, `merge` and `checkout`
   among them, in whatever directory `--checkout` names.
5. `playbooks/imports/play-github-cli-multi.yml:1296`, the generated `clone-<alias>` function. It goes on after a failed clone, enters
   any folder with the repository's name and sets `origin` there. If that folder is no repository, the one around it is changed.

## The class as searched

A gate, suite, plan script or tool asks git about a directory without first checking that it is the top of the work tree git finds.
Accepted as a check: `checked_top` (both), `gittree.Open`, `hostgit.CheckTop`, a comparison with `--show-toplevel`, `--show-prefix`
required to be empty, or an explicit git directory naming the directory's own `.git`. A root *derived* with `--show-toplevel` counts
as unchecked. A repository made by the same code in a temporary directory cannot show the defect.

## Disclosure

- Not opened: issue #791, `CLAUDE/QA.md`, `CLAUDE/GoProjectRules.md`, the `CLAUDE/DBF/2026-12-23-gate-root-not-toplevel*` files,
  `tests/helpers/test_git_top.py`, and the contents of `.semgrep/`, `src-go/qa/rules/`, `src-go/qa/reportdriver/` and
  `src-go/qa/internal/semgrepreport/`.
- Seen in passing:
  - Two file-name listings (grep `-l`) printed names under `src-go/qa/rules/`, among them `gittree.go` and `testdata/qagittree/`.
  - Comments and docstrings in the helpers I read name two rules, `project_qa_git_tree` and `suite-git-root-unchecked`.
  - A line search printed the first 170 characters of one row of `CLAUDE/Plan/00270-go-repo-split/rule-scopes.tsv`. It says that
    the first of those rules judges git commands built outside `gittree` in the qa module.
  - I listed the notes folder's entry count, not its names.
- Never opened: everything under `environment/` (4 files), one file with `host_vars` in its path, and 23 files whose names
  suggest a secret. The last group includes scripts that may run git and were therefore **not searched**: `vault.bash`,
  `scripts/vault-list.bash`, `files/home/.local/bin/{scp,ssh}-with-password`, `files/home/.local/bin/ssh-copy-id-with-password`,
  `tasks/secure-boot-mok-password.yml` and `playbooks/imports/play-ZZZ-passwordless-sudo.yml`.
- Guard refusals: a write to `/tmp` (dropped), a recursive grep on a variable path (repeated with a literal path, as the message
  says), a hand-written `go.sum` (made by the go command), the Go program before its test (test written first), and a pattern for
  discarded errors (code changed so nothing is discarded).

## What each parser covers

Programs are in `/workspace/untracked/kept-fd4-notes/search3/`.

| Language          | Files or pieces                                            | Parser                                   | git calls                               |
| ----------------- | ---------------------------------------------------------- | ---------------------------------------- | --------------------------------------- |
| Bash              | 648 files, 1 fenced-block set (25 blocks from `.claude/`)  | `mvdan.cc/sh/v3` v3.14.1 syntax tree     | 1108 with the YAML row                  |
| YAML              | 340 files, giving 715 shell pieces and 14 git-module tasks | PyYAML safe loader, then the bash parser | in the row above                        |
| Python            | 458 files, and 100 programs held in bash                   | stdlib `ast`                             | 1032 (886 in tests), and 21 argv lists  |
| Go                | 1211 files                                                 | stdlib `go/ast`                          | 282 rows, some not git (`slices.Clone`) |
| Other, JavaScript | 834 and 37 files                                           | a line pattern only, read by eye         | clones and image builds only            |

There is no `shfmt` here. `src-go/qa/go.mod` requires the shell parser and it is in the module cache, so `search3/bashgit` is a module of
its own that uses it with the network off. The tree and its `go.mod` were not touched.

**Bash** follows `cd` and `pushd` (scoped to subshells and substitutions), `-C`, `--git-dir`, `GIT_DIR=` prefixes, arrays and variables
holding the command, functions that pass `"$@"` on, sourced libraries, a function's directory from its call sites, prefix commands
(`env`, `sudo`, `timeout`, `command`), git given as an argument to another command, strings given to `bash -c`, `su`, `ssh` and `eval`,
and heredocs. Its own test cases cover most of these, and all pass. 100 strings it tried to read as commands are not bash; those I
looked at are messages.
It cannot see: a command name computed at run time; the order of two assignments to one variable (it keeps both); which branch of
an `if` changed directory; or a value coming from a caller in another file.

**Python** follows assignments, `with`, default arguments, and wrapper functions up to three callers away, across modules by name.
It cannot see: an argv built by `append`, a callable passed in as a parameter (`run=`), or a method resolved by type. The injected
runners in `helpers/play_ledger/` appeared as argv lists and I read them. This program has no tests of its own.

**Go** finds argv lists that begin with `git`, constants holding `git`, and calls to every exported method of the kit's `gitx`. It
has no type information, so a git command built in a shape other than these is missed. It has one test case.

**Not parsed:**

- 24 YAML files, all test data under `src-go/internal/bus/declare/testdata/` that is broken on purpose.
- 5 shell pieces in three playbooks where a template hides a quote. None of those files contains the word git.
- 8 documentation snippets in `.claude/`.
- 2 short Python strings that are shell variables.
- Markdown other than `.claude/{agents,skills,plan,rules}`. A person runs those commands, no tool does.
- Files owned by another project, vendored files and keep-out files (1721 together).

## Unchecked sites

"Reads" means the answer is used. "Changes" means git writes to the repository it finds.

### `CLAUDE/Plan`, bash

First kind: the root is derived with `git rev-parse --show-toplevel`, the walk up itself. All read. The script then works in, and mostly
runs a play from, whatever tree came back. Paths are below `CLAUDE/Plan/`.

| Site                                                                               | Asked in                                  |
| ---------------------------------------------------------------------------------- | ----------------------------------------- |
| `00055-container-process-watchdog/acceptance.bash:138`                             | script's folder                           |
| `00055-container-process-watchdog/deploy.bash:16`                                  | script's folder                           |
| `00058-github-version-pin-updates/deploy.bash:18`                                  | caller's directory                        |
| `00061-headless-server-provisioning/acceptance.bash:24`                            | caller's directory                        |
| `00063-headless-run-bash-server-cloud-provisioning/acceptance.bash:20`             | script's folder                           |
| `00203-teams-hot-control-and-robustness/_acceptance-m6.inc.bash:174`               | caller's directory, in a driver it writes |
| `Cancelled/00100-ccy-token-usage-limits/deploy.bash:61`                            | caller's directory                        |
| `Cancelled/00100-ccy-token-usage-limits/triage.bash:296`                           | caller's directory                        |
| `Completed/00057-lxc-net-networkmanager-bridge-race/deploy.bash:19`                | caller's directory                        |
| `Completed/00075-fail-signal-discard-sweep-and-gate/deploy.bash:81`                | caller's directory                        |
| `Completed/00076-bash-gate-coverage-hole-nonexecutable-scripts/acceptance.bash:50` | script's folder                           |
| `Completed/00076-bash-gate-coverage-hole-nonexecutable-scripts/deploy.bash:86`     | script's folder                           |
| `Completed/00077-ansible-inject-facts-as-vars-deprecation/acceptance.bash:84`      | script's folder                           |
| `Completed/00081-secret-scanner-and-qa-gate-coverage-holes/acceptance.bash:96`     | script's folder                           |
| `Completed/00082-run-bash-github-accounts-none/acceptance.bash:22`                 | script's folder                           |
| `Completed/00083-plan-index-hygiene-and-comment-handlers/triage.bash:45`           | script's folder                           |
| `Completed/00094-rclone-rc-auth-instead-of-no-auth/deploy.bash:41`                 | caller's directory                        |
| `Completed/00097-lightweight-agent-browser-engine/acceptance.bash:105,146`         | script's folder                           |
| `Completed/00097-lightweight-agent-browser-engine/triage.bash:123`                 | script's folder                           |
| `Completed/00099-rclone-rc-auth-broke-unmigrated-clients/acceptance.bash:78`       | script's folder                           |
| `Completed/00101-ccy-token-usage-via-ratelimit-headers/acceptance.bash:73`         | caller's directory                        |
| `Completed/00101-ccy-token-usage-via-ratelimit-headers/deploy.bash:88`             | caller's directory                        |

That is 23 calls. `Completed/00083-.../triage.bash` then asks 7 more questions of the derived root: `:139`, `:195`, `:304` (`ls-files`),
`:235` (`check-ignore`), `:272`, `:314`, `:370` (`grep`).

Second kind: the root is found by walking up to `ansible.cfg` (`plan_init`, or the same loop written out). That finds the copy's own root
correctly. git is then asked about that root with no check, and walks on past it. This is 45 calls.

| Site                                                                                             | Command                                                                   | Directory                     | Effect                                 |
| ------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------- | ----------------------------- | -------------------------------------- |
| `00109-desktop-drift-detection-and-fedora-desktop-panel/acceptance.bash:893,898`                 | `remote get-url`, `ls-remote`                                             | `PLAN_REPO_ROOT`              | reads                                  |
| `00161-agent-team-bus-matrix/_acceptance-steps.inc.bash:121,125,126,137,139,144,540`             | `symbolic-ref`, `config --get`, `remote get-url`, `rev-parse`, `cat-file` | `PLAN_REPO_ROOT`              | reads                                  |
| `00161-agent-team-bus-matrix/_acceptance-u20.inc.bash:391,392,703`                               | `status`, `rev-parse`, `check-ignore`                                     | `PLAN_REPO_ROOT`              | reads                                  |
| `00169-ccy-image-keeps-its-tools-current/triage-probe.bash:53,56`                                | `config --get`, `--get-regexp`                                            | root given as an argument     | reads                                  |
| `00171-stt-insert-never-ignored-icon-in-sync/acceptance.bash:117`                                | `ls-files`                                                                | `repoRoot`                    | reads                                  |
| `00194-agent-bus-live-delivery-supervisor-plugin/_acceptance-goodbye.inc.bash:303`               | `remote get-url`                                                          | `PLAN_REPO_ROOT`              | reads                                  |
| `00201-ccy-teams-.../_acceptance-consent.inc.bash:141`                                           | `remote get-url`                                                          | `PLAN_REPO_ROOT`              | reads                                  |
| `00201-ccy-teams-.../_acceptance-m7.inc.bash:376`                                                | `remote get-url`                                                          | `PLAN_REPO_ROOT`              | reads                                  |
| `00203-teams-hot-control-and-robustness/_acceptance-m3.inc.bash:233`                             | `remote get-url`                                                          | `PLAN_REPO_ROOT`              | reads                                  |
| `00203-teams-hot-control-and-robustness/_acceptance-m4.inc.bash:183`                             | `remote get-url`                                                          | `PLAN_REPO_ROOT`              | reads                                  |
| `00203-teams-hot-control-and-robustness/_acceptance-m6.inc.bash:209`                             | `remote get-url`                                                          | `PLAN_REPO_ROOT`              | reads                                  |
| `00262-split-tool-repos/measure-qa-changed.bash:72`                                              | `merge-base`                                                              | `PLAN_REPO_ROOT`              | reads                                  |
| `00262-split-tool-repos/measure-qa-changed.bash:89`                                              | `worktree add --detach`                                                   | `PLAN_REPO_ROOT`              | **changes**                            |
| `00262-split-tool-repos/measure-qa-changed-one.bash:19`                                          | `worktree remove --force`                                                 | the worktrees' parent folder  | **changes**                            |
| `00265-teamchat-v2-smoke-test-register/r79-private-names.bash:64`                                | `rev-parse --git-common-dir`                                              | `PLAN_REPO_ROOT`              | reads; names the file it then works on |
| `00276-lightning-local-build/_lightning-local-build.inc.bash:325`                                | `remote get-url`                                                          | `PLAN_REPO_ROOT`              | reads                                  |
| `Completed/00124-chrome-install-gpg-failure-on-upgraded-host/probe-chrome.bash:301,302`          | `log`, `status`                                                           | `PLAN_REPO_ROOT`              | reads                                  |
| `Completed/00125-ci-qa-gate-red-and-machine-dependent/probe-qa-verdicts.bash:82,103,104`         | `rev-parse`, `status`                                                     | root given as an argument     | reads                                  |
| `Completed/00142-qa-tool-pin-does-not-converge-under-pipx-uv/reproduce-pipx-uv.bash:150`         | `show`                                                                    | `REPO_ROOT`                   | reads                                  |
| `Completed/00157-cc-desktop-launcher-broken/triage.bash:180,182`                                 | `log`                                                                     | `PLAN_REPO_ROOT`              | reads                                  |
| `Completed/00183-prompt-shows-stale-tracking-ref/triage-probe.bash:80,84,85,94,95,96,97,117,118` | `rev-parse`, `remote`, `rev-list`, `for-each-ref`, `reflog`, `ls-remote`  | checkout given as an argument | reads                                  |
| `Completed/00228-consumer-install-without-github/acceptance.bash:78,79`                          | `rev-parse`, `branch -r`                                                  | `PLAN_REPO_ROOT`              | reads                                  |

`measure-qa-changed-one.bash:19` looks wrong in a second way. The folder it names is the plain temporary folder that holds the
worktrees, not a repository. Outside any checkout git finds nothing there and the removal fails. Inside one it asks that checkout.
I judged this by reading and did not run it.

### `CLAUDE/Plan`, Python

All read, and all take old file text from history. 9 calls.

| Site                                             | Command             | Directory                                             |
| ------------------------------------------------ | ------------------- | ----------------------------------------------------- |
| `00192-.../golden-capture/capture.py:181,185`    | `show`              | four levels above the file                            |
| `00192-.../qa-all-golden/capture.py:309,324`     | `show`, `rev-parse` | root worked out from the file's path                  |
| `00192-.../qa-changed-golden/capture.py:353,363` | `show`, `rev-parse` | root worked out from the file's path                  |
| `00192-.../reclaim-parity/parity.py:57`          | `show`              | four levels above the file                            |
| `00201-.../sweep_red_at.py:15,24`                | `ls-tree`, `show`   | inherited; the docstring says to run it from the root |

### `files/`

- `files/var/local/claude-code/cc-teams.bash:112`: `rev-parse --show-toplevel` in the caller's directory. A derived root. Reads, and the
  answer is the checkout the session's seat files belong to.

### `helpers/`

| Site                                    | Command                                                                       | Directory                                | Effect      |
| --------------------------------------- | ----------------------------------------------------------------------------- | ---------------------------------------- | ----------- |
| `helpers/agent_bus/checkout.py:578`     | `rev-parse --show-toplevel`, a derived root                                   | working directory                        | reads       |
| `helpers/agent_bus/checkout.py:599,628` | `check-ignore`, `remote`                                                      | that derived root                        | reads       |
| `helpers/pingbus/cli.py:539,550`        | `rev-parse --show-toplevel`, `remote get-url`                                 | working directory, then the derived root | reads       |
| `helpers/pingbus/cli.py:588,601`        | `rev-parse @{upstream}`, `remote get-url`                                     | working directory                        | reads       |
| `helpers/self_update/update.py:171`     | every git call of the module, with `fetch`, `merge` and `checkout` among them | `--checkout`                             | **changes** |

- `checkout.py` starts git at line 555 for all three of its rows. The rows name the callers, because each asks a different question.
- `update.py` is safe where it is deployed, since its clone has a fixed path under `/var/lib`. The command itself takes any path.

### `playbooks/`

| Site                                                         | Command                                                       | Directory               | Effect                                            |
| ------------------------------------------------------------ | ------------------------------------------------------------- | ----------------------- | ------------------------------------------------- |
| `playbooks/imports/play-git-hooks-security.yml:71`           | `community.general.git_config`, local scope, `core.hooksPath` | folder of `ansible.cfg` | **changes**                                       |
| `playbooks/imports/play-git-hooks-security.yml:78`           | `git config core.hooksPath`                                   | the same, by `chdir`    | reads; confirms the write in the same wrong place |
| `playbooks/imports/optional/common/play-vm-test-lab.yml:334` | `remote get-url origin`                                       | folder of `ansible.cfg` | reads                                             |
| `playbooks/imports/optional/common/play-vm-test-lab.yml:352` | `rev-parse --abbrev-ref HEAD`                                 | folder of `ansible.cfg` | reads                                             |

- `playbooks/imports/play-github-cli-multi.yml:1296`: `git remote set-url origin` in a folder named after the repository, below the
  caller's directory. The only guard is that the folder exists. **Changes.**

### `run.bash`

| Site                      | Command                                      | Directory                   | Effect                                             |
| ------------------------- | -------------------------------------------- | --------------------------- | -------------------------------------------------- |
| `:825`                    | `remote get-url`                             | `fd_checkout`'s directory   | reads                                              |
| `:827`                    | `remote set-url origin`                      | the same                    | **changes**                                        |
| `:832`                    | the caller's words: `pull`, `pull --ff-only` | the same                    | **changes**                                        |
| `:836`                    | `fetch`                                      | the same                    | **changes**                                        |
| `:839`, `:847`            | `checkout --detach`, `checkout -B`           | the same                    | **changes**                                        |
| `:844`, `:849`            | `show-ref`, `rev-parse`                      | the same                    | reads                                              |
| `:1342`                   | `status`                                     | the same, called first      | reads; stops only when the tree git found is dirty |
| `:1772`, `:1787`, `:1788` | `rev-parse --git-dir`, `branch`, `rev-parse` | working directory           | reads; the answers go into a GitHub issue          |
| `:3500`                   | `remote get-url`                             | `~/Projects/fedora-desktop` | reads                                              |

`fd_checkout` is called at `:1380`, `:2731`, `:2796`, `:2804`, `:3085`, `:3092` and `:3500`. The call at `:2804` cannot show the defect,
because the directory is deleted just before and cloned afresh.

### `src-go/`

| Site                                          | Command                    | Directory                   | Effect                            |
| --------------------------------------------- | -------------------------- | --------------------------- | --------------------------------- |
| `src-go/internal/bus/seat/seat.go:75`         | `TopLevel`, a derived root | working directory           | reads                             |
| `src-go/internal/disktriage/worktrees.go:121` | `Dirty`                    | each linked worktree's path | reads; feeds the removal decision |
| `src-go/internal/disktriage/worktrees.go:138` | `ListFiles`                | the same                    | reads; feeds the removal decision |

`Worktrees` checks the repository but not each worktree. The kit looks for the repository itself and also walks up
(`gitx/repo.go`, the loop at line 198), and it reads past git's `prunable` mark. The removal goes through git, without force, and I
expect git to refuse a worktree with no `.git` file. The wrong verdict would still be printed.

## Guarded only by an existence test

31 calls. A missing `.git` is caught. A `.git` that is there but damaged or empty is not, and git then walks up. Whether that is
enough is your decision.

| Site                                                                                                                                                                                     | Guard                                               | Effect                                                                                        |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| `helpers/pyenv/install_pyenv_versions.py:78,79`                                                                                                                                          | `.git` is a directory                               | **changes**: `fetch`, then `reset --hard`                                                     |
| `files/var/local/docker-in-lxc:163,307`                                                                                                                                                  | `.git` is a directory, tested at `:147` before both | reads                                                                                         |
| `fedora-install/push.bash:525`                                                                                                                                                           | the directory was found by its `.git`               | reads                                                                                         |
| `CLAUDE/Plan/00276-lightning-local-build/_lightning-local-build.inc.bash:364,365,369,373,374,400,416,420,425,429,430,431,444,458,462,474,475,516,517,1535,1536,1548,1553,1568,1573,1582` | the mirror directory exists                         | **changes** at `:364,365,369,1536,1548,1553,1568,1573,1582` (some only read tags), else reads |

## An inherited `GIT_DIR`

`-C` does not override it. These calls would obey one:

- **Checked, but still redirected:** `helpers/self_update/affected_plays.py:1072` tests `--show-prefix`, but keeps `GIT_DIR` in the
  environment. With it set, git calls any directory the top and the test passes. `helpers/play_ledger/repo.py`,
  `git_history.py` and the `hooks_path.py` session handler remove it first.
- **Unchecked, and also redirected:** every Python, bash and playbook call listed above, `run.bash` included.
- **Not affected:** the Go tools (the kit unsets the repository variables), the Go gates (`gittree` compares), and every script that
  uses `checked_top` (it compares).

## Judged "cannot arise"

| Site                                                                                                                                           | Reason                                                                                                                                                                                                                              |
| ---------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Calls in directories the code makes with `mktemp`, `TemporaryDirectory`, `t.TempDir` or `tmp_path`, in the suites and plan scripts             | The code runs `git init`, `clone` or `worktree add` there first. No bash file asks a temporary directory without one, apart from `qa-ccy-merge-commits.bash`, whose root is checked.                                                |
| `scripts/git-hooks/*` and `scripts/git-hooks/lib/*`                                                                                            | git starts a hook at the top of the work tree it is committing to. `qa-ccy-version-bump.bash` runs some of them itself, after `checked_top`.                                                                                        |
| `.github/workflows/*`, `.github/actions/release-key/action.yml`                                                                                | The job's own fresh checkout, with nothing around it.                                                                                                                                                                               |
| `files/usr/local/sbin/fedora-desktop-self-update:126,131,143`, `helpers/self_update/cycle.py:899`, `CLAUDE/Plan/00137-.../acceptance.bash:341` | One fixed clone under `/var/lib`, where no checkout lies above.                                                                                                                                                                     |
| `helpers/self_update/affected_plays.py:1384`                                                                                                   | The same run then calls `candidate_plays`, which refuses a root that is not the top, before any answer is printed.                                                                                                                  |
| `helpers/play_ledger/changed_plays.py:213,221,251`, `git_history.py:69`, `group_vars.py:121,129`                                               | They ask before any check, but `judge` always goes on to `candidate_plays` (through `_unrecorded`, `:456`), which refuses a root that is not the top, so no judgement comes out. An inherited `GIT_DIR` defeats that check (above). |
| `helpers/play_ledger/repo.py:46` for `dirty_state`                                                                                             | Its only caller asks `head_commit` first, which refuses such a root.                                                                                                                                                                |
| `files/var/local/claude-yolo/lib/{common,ssh-handling,network-management}.bash`                                                                | The launcher requires `.git` here (`:461`), then runs `ls-files` with an explicit git directory (`:471`) and exits if git cannot read it. The other calls come after.                                                               |
| `files/var/local/claude-yolo/entrypoint.sh:52`                                                                                                 | The mount point of a container, with nothing above it.                                                                                                                                                                              |
| Image builds: `files/var/local/claude-yolo/Dockerfile`, `CLAUDE/Plan/00254-.../build-test-inner.bash:53,63`                                    | Repositories made or mounted at a fixed path in the container.                                                                                                                                                                      |
| `files/home/.local/share/vmtest/guest-acceptance-*.bash`                                                                                       | A throwaway guest's home, which holds no other repository.                                                                                                                                                                          |
| `files/home/.local/bin/_bash-history-rank:42`, `_git-account-helper.j2:74,77`, the other shell functions in `play-github-cli-multi.yml`        | They ask which repository the person is in, from any folder. The walk up is the answer wanted.                                                                                                                                      |
| `src-go/internal/promptgit/promptgit.go:66`, `src-go/internal/promptfetch/promptfetch.go:90,101`                                               | The same: a prompt describes and refreshes the repository around the current folder.                                                                                                                                                |
| `.claude/hooks/handlers/pre_tool_use/hidden_git_mutation.py:258`                                                                               | It asks whether one file is committed in the repository that holds it.                                                                                                                                                              |
| `CLAUDE/Plan/00270-go-repo-split/_extract-steps.inc.bash`                                                                                      | Checked: every call sets `GIT_DIR` to the directory's own `.git`.                                                                                                                                                                   |
| `ansible.builtin.git` tasks (`play-musiccast.yml`, `play-git-configure-and-tools.yml`, `play-lxc-install-config.yml`, `play-self-update.yml`)  | As I know the module, it looks for the destination's own git directory and clones when there is none. I did not read its source.                                                                                                    |
| `git config --global`, `--system`, `--file`, `clone`, `init`, `--version`                                                                      | No repository is asked.                                                                                                                                                                                                             |
| `tests/fixtures/**`                                                                                                                            | Input for a rule, never run.                                                                                                                                                                                                        |

## Checked

- `scripts/`: `mark-branches-superseded.bash`, `qa-ccy-merge-commits.bash`, `qa-ccy-version-bump.bash`, `qa-gitleaks.bash`,
  `release.bash`, `test-ccy-container-version-hook.bash` and `test-secret-scan.bash` use `checked_top`. The Python in
  `scripts/git-hooks/lib/secret-scan.bash:243` compares the top itself.
- Python suites that read the real checkout: `test_retired_history.py`, `test_input_tree_rule.py`, `test_listed_past_git_rule.py`,
  `test_vaulting_plays.py`, `test_path_run_bootstrap.py`.
- Go: every git command the parser found in non-test code under `src-go/qa` is built in `gittree`. `checkoutgate`, `release`,
  `watchlist` and `disktriage` (for the repository) call `CheckTop`.

## What this technique adds

- **The directory, not just the command.** `measure-qa-changed-one.bash:19` reads as an ordinary worktree removal. Only its call site,
  followed from the other script, shows that the directory is not a repository.
- **Calls with no `git` on the line:** the words passed to `fd_checkout` and run at `run.bash:832`, git given to `plan_gather_leg`
  (`measure-qa-changed.bash:89`), the `GIT` array in the self-update program, and the `sh([...])` calls in the golden captures.
- **Code held in other code:** the driver script inside a heredoc (`_acceptance-m6.inc.bash:174`), Python inside a hook library, and
  argv lists and module arguments in YAML.
- **Order.** Following callers showed that `changed_plays.py` and `affected_plays.py` check only after they ask, and that no answer
  leaves either before the check.
- **A bounded "none".** Every bash file parsed, so "no unchecked call in `scripts/`" covers every call shape the parser follows.

Its weak side is judgement. The parsers find a call and where its directory comes from. Whether a checkout can lie above that directory
was decided by reading.
