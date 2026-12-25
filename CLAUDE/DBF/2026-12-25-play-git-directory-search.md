# Independent search: git run by a play in an unchecked directory (issue #792)

The independent searcher's report, made before the rule was in the tree and without sight of the
rules or the earlier records. Its words, with three changes: checkout paths are written from the
repository's top, a guard's rule name is left out, and the tables are laid out again.

**Counts:** 0 certain instances, 12 unsure rows. By the literal wording ("given by the current
directory", nothing established), the shell rows are in the class. I leave them unsure because
their author appears to mean "the repository you are in".

GH = `playbooks/imports/play-github-cli-multi.yml`, GC =
`playbooks/imports/play-git-configure-and-tools.yml`.

| path:line                                                                | runs git                    | verdict, reason                                    |
| ------------------------------------------------------------------------ | --------------------------- | -------------------------------------------------- |
| GH:1068-1069                                                             | set identity, cwd           | unsure                                             |
| GH:1172,1184,1220                                                        | remote list/read/set, cwd   | unsure                                             |
| GH:1305                                                                  | `-C` cloned folder, set-url | unsure: rests on clone succeeding, no prefix check |
| GH:1487,1507,1517                                                        | `git` wrappers              | unsure: pass-through                               |
| GH:1501,1598,1603 → `files/home/.local/bin/_git-account-helper.j2:68-79` | config read, `-C` or cwd    | unsure                                             |
| GH:1540-1566                                                             | default-branch queries, cwd | unsure                                             |
| GH:1576,1587                                                             | checkout, cwd               | unsure                                             |
| GC:469-470                                                               | prompt hooks, cwd           | unsure: answers for the surrounding repo           |
| GC:527-529 (530 commit)                                                  | aliases                     | unsure                                             |
| GH:1300,1658-1659                                                        | clone, init, `--git-dir`    | not                                                |
| GC:29,141,160                                                            | global/file config          | not                                                |
| GC:214; musiccast:115; lxc:316; self-update:579                          | git module                  | not: ceiling                                       |
| git-hooks-security:76, vm-test-lab:338                                   | prefix check itself         | not                                                |
| git-hooks-security:89,97; vm-test-lab:356,374                            | after that check            | not                                                |
| self-update:692,708                                                      | global config               | not                                                |
| `ks.cfg`:627,684; `pull-projects.bash`:217,224,234                       | clone                       | not                                                |
| `push.bash`:525                                                          | `--git-dir`                 | not                                                |

Other playbooks above are under `playbooks/imports/`; the three shell files are under
`fedora-install/`.

**Non-template files under `files/`** (outside scope; matched lines only):

- Unsure: `home/.local/bin/_bash-history-rank:42` (asks toplevel);
  `var/local/claude-code/cc-teams.bash:112` (asks toplevel; the play deploys a release copy);
  `var/local/git-prompt-hardened.bash:46` (wrapper);
  `etc/profile.d/zz_lts-fedora-desktop.bash:92` (alias).
- Not: `usr/local/sbin/fedora-desktop-self-update:120` (ceiling);
  `var/local/docker-in-lxc:163,307` and the `vmtest/guest-acceptance-*` checkers (`--git-dir` or
  global config).

**Technique differences**

- Text only: the `files/` scripts above, and Python helpers that run git.
- Reading: whether a check precedes a command or a ceiling covers it; git behind calls not named
  git (self-update:603 anchor helper; GH:763,841 signing helper; git-hooks-security:163 script;
  host-health units running Python). These are not judged.

**Not read**

- `helpers/` (matched lines only), `scripts/`, `run.bash`: outside the listed places.
  `scripts/qa-*` kept out.
- host_vars, group_vars, `claude-yolo/`, `tasks/ask-and-save-secret.yml`: excluded.
- Files mentioning only GitHub or similar: matched lines checked, not read whole.
- My error: I opened `tasks/save-secret.yml` in the non-git sample despite the secret-name rule.
  It holds task definitions; I saw no values. The sample also covers tlp, container-watch,
  image-watermarking, rpm-fusion, teamchat-element, laptop-thermal, fonts, boot-kernel-version,
  https-team-ca and ensure-jq.

**Guard refusal:** a stray redirect of mine to a path outside the repository was refused. I
dropped the write and ran the read-only listing without it.

**Run**

- Programs: `git ls-files`, `git grep`, `awk`, `cat`, Read (including one saved tool output).
- Patterns: word `git`; `-i git`; `ansible.builtin.git|git_config`;
  `rev-parse|hookspath|ls-files|ls-remote|symbolic-ref|show-toplevel|show-prefix|git-dir|GIT_*|/bin/git|git_bin`;
  git verbs without "git"; command-position `git`; `"${GIT[@]}"`; helper/script names;
  `make|Makefile`; `git|WorkingDirectory` in units.
- No file changed by me, no Ansible, no network. Instruction files were auto-loaded by the harness.
