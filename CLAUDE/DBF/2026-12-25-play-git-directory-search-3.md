# Third search: git run by a play, by structure and effect (issue #792)

The independent searcher's report on the tree of `ec6f3e19b`, made without sight of the rule, the records or the first
search. Its words, with three changes: what it says about the run's own conduct is left out, a guard's rule name is left out,
and checkout paths are written from the repository's top.

**Independent search, technique three (structure and effect). It is incomplete: two commands were refused.**

**Refusals** (neither line was retried)

1. The effect search (B), a `grep` over the tree. **B was not done.**
2. The Python scan of delivered scripts in `files/`, `helpers/` and `fedora-install/`. **None of those scripts were read.**

**Counts:** 2074 tasks and 13656 strings in `playbooks/` and `tasks/`; 404 exec-like tasks. The second walk also covered `vars/`.

**Instances**

| Site (under `playbooks/imports/`)                                                       | What runs; directory                                     | Why                                                                                                    |
| --------------------------------------------------------------------------------------- | -------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `optional/common/play-vm-test-lab.yml:334`                                              | `git -C root_dir remote get-url origin`                  | Nothing I read shows `root_dir` is a checkout top                                                      |
| same file, `:352`                                                                       | `git -C root_dir rev-parse --abbrev-ref HEAD`            | Same                                                                                                   |
| `play-github-cli-multi.yml:1068-1069` (`gh-update-git-config`, shell written to bashrc) | `git config user.email` / `user.name`; current directory | Writes identity to whatever repository encloses it                                                     |
| same file, `:1295-1296` (`clone-<alias>`)                                               | `cd "$dir_name"; git remote set-url origin`              | Checks only `-d`, even after a failed clone; an existing plain folder changes the enclosing repository |

**Unsure**

| Site                                                                  | Why                                                                                                                                 |
| --------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| `play-github-cli-multi.yml:1172,1184,1220` (`remote-<alias>`)         | `git remote` and `set-url` in the current directory. The user's directory is intended; `-y` skips the confirmation                  |
| same file, `:1532-1583` (`git-*-branch-default`, `-checkout-default`) | Same current-directory design; checkout changes the repository                                                                      |
| `play-git-hooks-security.yml:144`                                     | `scripts/qa-private-names.bash pin`, chdir `root_dir`; the comment says it writes into the git common dir. Script not in the export |
| `optional/common/play-self-update.yml:599`                            | `helpers.self_update.update --checkout <clone>`; helper unread                                                                      |
| same file, `:681-683`                                                 | Comment says a ledger callback asks git for the commit on every play; callback unread                                               |

**Not instances**

- `play-git-hooks-security.yml:71,78`: line 29 checks `repo_path/.git` first.
- `ansible.builtin.git` tasks (git-configure `:210`, lxc `:311`, self-update `:575`, musiccast `:110`): explicit `dest`.
- `git_config` global or file scope, and self-update `:684,700`: no repository involved.
- `tasks/build-go-command.yml:77`: `go build` could run git, but `-buildvcs=false` stops it; the module form runs outside a
  checkout.
- Self-update `:834` (`ansible-galaxy`): chdir is a share directory; `requirements.yml` unread.
- In `play-github-cli-multi.yml`, the `git()` wrapper passes the user's command through, and `git-init-with-account` runs
  `git init` first.
- Git aliases (git-configure `:519`): typed by the user.

**What this technique adds:** walking `blockinfile` strings reaches the bashrc functions, which reading command tasks alone
would miss. A search for "git" would also hit them. I cannot compare with the other two searches, which I have not seen. The
structural leads with no git word on the running line are `:144` and the `go build`.

**Not read**

- Everything in `files/`, `helpers/` and `fedora-install/`, including `_git-account-helper`, `git-prompt-hardened.bash`,
  installed units and every `python3 -m helpers.*` module.
- Scripts run from `scripts/` (not in the export): `collect-diagnostics.bash`, `qa-toolchain.bash`,
  `check-displaylink-status.sh`.
- Third-party installers that may run git (nvm, pyenv).
- I did not open the excluded rule directories.

**Programs run:** `ls`, `find`, `sort`, `uniq`, `awk`, `python3 -I -c` with PyYAML BaseLoader (multi-line, not one line), and
the Read tool. No files written.
