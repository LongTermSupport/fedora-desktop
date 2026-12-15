# Search: remote_src directory copies and their repair coverage

Independent search from the class description alone. The dispatch did not contain the rule. The detector, its fixtures and the QA.md section were not opened.

## Instances (remote_src tree copies)

Two. Both are in tasks/claude-yolo-image.yml, which is imported by playbooks/imports/play-claude-yolo.yml:345 and playbooks/imports/play-claude-code-consumer.yml:50. Neither import line has tags, when, loop or block. The file has no block, check_mode or ignore_errors.

1. tasks/claude-yolo-image.yml:117-127. `copy` of `supervisor-plugins/` (src ends in `/`, remote_src true) to /opt/claude-yolo/supervisor-plugins/. No mode on the copy. Tags: scripts, dockerfile. Found by text search (`remote_src`), then by reading (trailing-slash src).
   Repair: lines 129-140, `file` on /opt/claude-yolo/supervisor-plugins, state directory, recurse true, mode `u=rwX,go=rX`. It has no when, loop, check_mode or ignore_errors. It sits directly after the copy, on the same path, with the same tags (scripts, dockerfile). Covered on every run: yes, confident.
2. tasks/claude-yolo-image.yml:142-152. `copy` of `plugins/` (the PHPantom LSP plugin) to /opt/claude-yolo/plugins/. No mode. Tags: scripts, dockerfile. Found by text search, then by reading.
   Repair: lines 154-165, `file` on /opt/claude-yolo/plugins, recurse true, mode `u=rwX,go=rX`. Same tags, no when, loop, check_mode or ignore_errors. Covered on every run: yes, confident.

Residual notes (not hazards in the class as described):
- The repair's mode is symbolic `u=rwX,go=rX`. `X` gives execute to directories and to already-executable files, and o+r to all. This is fine.
- The source tree is made by tasks/ccy-release-tree.yml:78-89 (`unarchive`, remote_src, `mode: u=rwX,go=rX`, tag always). It is not a `copy`, but it is the source of the copies above. Covered.
- tasks/claude-yolo-image.yml:485-505 adds a read-back assert that finds unreadable context files and directories under /opt/claude-yolo. It has no tags, so it runs on every run. It is a detective net, not a repair.

## Other remote_src copies: single file, not a tree (not the class)

- tasks/claude-yolo-image.yml: lines 41, 54, 79, 91, 183, 195, 223 (loop of single files into a dir), 268, 281, 343, 394, 476. Each sets a mode.
- playbooks/imports/play-claude-yolo.yml:335, 541, 556 (single files, mode set).
- tasks/ccy-release-command.yml:68, tasks/build-go-command.yml:113 (single binary; mode is a variable).
- playbooks/imports/play-teamchat.yml:393, 607; play-basic-configs.yml:296, 579; play-self-update.yml:490, 663; play-speech-to-text.yml:926.

Unsure for play-teamchat.yml:393 (loop over a program list), tasks/ccy-release-command.yml:68 and tasks/build-go-command.yml:113: I did not check what each variable resolves to. The names suggest one binary each.

## Similar tree extractions (unarchive remote_src; not `copy`, listed for completeness)

Each sets a mode on the unarchive itself, so no later repair is needed:
- tasks/ccy-release-tree.yml:78 (`u=rwX,go=rX`)
- play-network-tools.yml:71 (`u=rwX,go=rX`)
- play-nvidia.yml:185 (`u=rwX,go=rX`)
- tasks/install-fzf.yml:57 (`0755`; single binary)
- play-cli-tools.yml:306 (`0755`)
- play-python.yml:215, 259, 301 (single included files, `0755`)
- play-toolbox-install.yml:91 and play-virtualbox-windows-vm-setup.yml:63 (no mode; scratch dir and Downloads dir). Unsure: I did not trace whether another user reads either tree. Not a `copy`.

## Shell and command tree copies

- play-markless.yml:60 and play-qobuz.yml:62: `tar -x` of one binary in a temp or Downloads directory, then `mv` of that file. Not a served tree.
- No `cp -r`, `cp -a`, `rsync` or `synchronize` task in playbooks/, tasks/, vars/ or files/. play-displaylink.yml:155 is only a comment.
- No roles/ directory exists.

## What text search found that reading could not

- Completeness of the `remote_src` list across playbooks/ and tasks/, and the absence of `rsync`, `synchronize` and `cp -r`.

## What reading found that text search could not

- That the two trees are copied with `src` ending in `/` and no `mode`, which is how a directory copy is told from a file copy.
- That the repair tasks match the copies in tags, path and conditions.
- That the import sites carry no tags or when, and that the read-back assert has no tags.

## Searches run

- `grep remote_src` over yml, yaml, j2 and py, excluding the detector and fixture directories.
- `grep -E "cp|rsync|install|tar|synchronize|unzip|bsdtar"` over yml, j2 and bash in playbooks, tasks, vars and files.
- `grep 'src: .*/$'` after `ansible.builtin.copy`.
- `grep -l 'copy:'` in YAML outside playbooks and tasks.
- `grep` for `block:`, `check_mode`, `ignore_errors` and `diff` in the three files holding the instances.
- Reads of tasks/claude-yolo-image.yml, tasks/ccy-release-tree.yml and the two import sites.

Forms looked for: copy remote_src with a directory src; `copy` looped over directories; `unarchive`; `cp -r`/`-a`; `rsync`; `synchronize`; `tar -x`; `unzip`; and a repair with a differing when, tag, loop or check_mode, or placed before the copy.
