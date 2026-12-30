# Search 3: calls of a deployed command whose installed copy may predate a verb

Tree: branch fix-709-update-only-verbs at 6638d17a74f2972d2e536de5b8da0d676a6ce9ea, read only, in a detached worktree; the files under playbooks/, tasks/, vars/ and environment/ (131 files; there is no roles/ directory; no host_vars or vault file exists in that scope, none was opened). Not opened: src-go/qa/ansible/, tests/fixtures/ansible-deployed-command-verb-unchecked/, CLAUDE/QA.md, CLAUDE/DBF/ files of the rule, any report or review. No rule, script or test was run for this search.

Class searched: a task that runs a command this repository deploys (to /usr/local/bin, /usr/local/sbin or ~/.local/bin) with any verb or flag, while nothing before the call in the same run checks that the installed copy has it.

## 1. The two techniques, chosen before starting

A. Follow the deployed names to their calls. Collect every name a task installs (dest, go_command_dest, ccy_command_dest, link path under those directories: 101 names at first), then find every line of the 131 files that names one of them outside a name:/dest:/path:/src: key or a comment. It finds calls written with the command's own name or path, wherever they sit (a task, a shell body, a unit's Exec line, a message). It cannot see a call made through a variable (for instance `{{ podman_store_old_range_bin }}` or a path assembled from a template), nor an install whose destination is itself templated beyond the directory.

B. Read each command task on its own. For every command, shell, argv, cmd or script task: what does it run, is that something this repository deploys (by the name list, but also by a variable, a templated path, or a script of the tree), and if it has a verb or flag, what precedes it. It finds the calls A cannot see (variable-indirected, argv built by a template) and it is the technique that classifies each call. It cannot see a deployed command that is named in no task of the tree but is run by another deployed command: the one such case found is listed below as an indirect call.

What each found that the other could not have checked: A found the calls of `update-only`, `ccy-sessions`, `ccy-teams` and `container-images` written as full paths in argv lists and in messages, and noted that the name list was incomplete (B then built the full set from every go_command_name and ccy_command_name install); B found the variable-indirected calls of `container-images` (old-range) and the calls of the versioned release binaries of the chat tool, which A's name list does not hold.

## 2 and 3. Calls, counts and skips

(The task-by-task read follows as it was returned.)

# searchB: calls of repo-deployed commands, task by task

Paths are relative to the checkout. "Check" means an earlier task that proves the verb or flag exists on the installed copy.
"Same tags" means the install task and the call task carry the same tag set, so no tag selection runs the call without the install.

## (1) Calls of a deployed command with a verb, flag or argument

### CHECKED (a preceding --help run asserted for the verb or flag, or the verb itself probed with an assert naming the play)

- playbooks/imports/play-claude-yolo.yml:1305 ccy-sessions failover enable. Check: --help at :1281, assert at :1287 (failover, boot-units, --ssh-passphrase-file, --compact-floor-tokens).
- playbooks/imports/play-claude-yolo.yml:1314 ccy-sessions failover disable. Same check.
- playbooks/imports/play-claude-yolo.yml:1402 ccy-sessions boot-units enable [--ssh-passphrase-file ..] [--compact-floor-tokens ..]. Same check.
- playbooks/imports/play-claude-yolo.yml:1416 ccy-sessions boot-units disable. Same check.
- playbooks/imports/play-claude-yolo.yml:1609 ccy-teams seats units list. Check: --help at :1591, assert at :1597.
- playbooks/imports/play-claude-yolo.yml:1616 ccy-teams seats units print. Same check.
- playbooks/imports/play-claude-yolo.yml:966 teamchat help notice. This is the probe itself, not a check of a later call: the assert at :978 names play-teamchat.yml, and both tasks run only when ccy_screen_watch is set. Called with a verb and fails with a message naming the play.
- tasks/nvidia-boot-image.yml:50 update-only --help. This is the check for the two calls below.
- tasks/nvidia-boot-image.yml:66 update-only --newest-kernel. Check: :50, assert at :55, preceded by the stat and assert at :33 and :38 (installed and executable).
- tasks/podman-store-old-range.yml:60 container-images --help. This is the check for the calls below.
- tasks/podman-store-old-range.yml:109 container-images old-range scan --user. Check: :60, assert at :65.
- tasks/podman-store-old-range.yml:115 container-images old-range plan --scan --decisions. Same check.
- tasks/podman-store-old-range.yml:131 container-images old-range reown --plan [--yes]. Same check.
- tasks/podman-store-old-range.yml:142 container-images old-range remove --plan [--yes]. Same check.
- playbooks/imports/play-claude-yolo.yml:1281 ccy-sessions --help and :1591 ccy-teams --help. These are the checks themselves.

### INSTALLED-BEFORE-IN-SAME-RUN

- playbooks/imports/play-claude-yolo.yml:998 ccy-sessions screen-watch enable. Install: :813 (ccy-release-command.yml, pinned release). Same tags (scripts, launchers). The install has no when:. Skipped only by --skip-tags. The later --help assert at :1287 does not cover screen-watch, but the install is certain to run whenever the call does.
- playbooks/imports/play-claude-yolo.yml:567 (tasks/claude-yolo-image.yml:567) container-images, called indirectly. The build runs the release lib (ccy_image_build_locked), which calls container-images by the path in CCY_CONTAINER_IMAGES. Install: tasks/claude-yolo-image.yml:417 (tags scripts, launchers). The build task is untagged, so see INSTANCE 3.
- tasks/teamchat-release-install.yml:164 teamchat-admin version, :172 teamchat --version, :198 teamchat-member kit assemble. These run the versioned binaries just downloaded in the same file (:105-:125, tags admin, member, units, teams). The assert at :179 compares the printed version to the pin. They call the new copy, not an old one.
- playbooks/imports/play-teamchat.yml:437 teamchat-admin units list, :445 units print [--no-container-start], :609 team approve --team, :626 lxc apply --phase absent --only-teams, :635 team remove --team [--purge], :645 team apply, :664 lxc apply --phase present --only-teams, :678 lxc record-started. Install: the import at :353 (tasks/teamchat-release-install.yml, tags admin, member, units, teams), which ends with the link at tasks/teamchat-release-install.yml:294 after the version assert. The calls are tagged units or teams only, so every tag selection that runs them also runs the install. No when: on the install import.
- playbooks/imports/optional/common/play-teamchat-element.yml:402 teamchat-lightning apply, :544 and :570 teamchat-lightning unit. Install: :388 (build-go-command.yml from this checkout). Same tag teamchat-lightning. The only skip is the build's own `when: not ansible_check_mode`, and the calls carry the same condition.
- playbooks/imports/optional/common/play-agent-bus-element.yml:341 agent-bus-lightning apply. Install: :327. Same tag agent-bus-lightning. Same check-mode condition on both.
- tasks/lightning-team-ca.yml:171 tls-trust-check --url (run inside flatpak). Install: :158 (same file, same when: https_team_ca_https | length > 0). The check task is skipped only under check mode.
- playbooks/imports/optional/common/play-speech-to-text.yml:608 \_wsi-stop-grace (no argument), :621 \_wsi-setting server-idle-timeout-minutes, :639 \_wsi-resolve-model --gpu-count, :658 \_wsi-resolve-model --suggest --mode --language, :688 wsi-model-manager --download-realtime. Install: copy tasks at :355 (wsi-model-manager), :560, :570 and :594. No tags or when: on either side, same play.
- playbooks/imports/optional/common/play-speech-to-text.yml:983 wsi --paste-rule. Install: :478 (build-go-command.yml, untagged). The call is skipped in check mode and so is the install.
- playbooks/imports/optional/common/play-ftp-camera.yml:431 ftp-camera --new-hotspot-password. Install: :415 (build-go-command.yml, no tags). A failure message follows the call (:443).
- playbooks/imports/optional/common/play-md-viewer.yml:111 md-viewer --version. Install: :97, same tag md-viewer. The assert at :121 compares the version to the pin.
- tasks/install-fzf.yml:80 fzf --version. Install: :71 (link) in the same file, with the pin assert at :85.
- playbooks/imports/optional/common/play-network-tools.yml:94 speedtest --version. Install: :86 (link), with the pin assert at :99.
- playbooks/imports/play-basic-configs.yml:1051 \_fd-abrt-prune-stale.bash <days> (positional argument, not a verb or flag). Install: copy at :1009 in the same block, same tags.
- playbooks/imports/play-lxc-install-config.yml:447 \_fd-lxc-docker-user-iptables-reconcile.bash (no argument). Install: copy at :428. Same tag lxc_iptables and same when: docker_daemon_check.stat.exists.

### INSTANCE (nothing earlier checks the verb or flag)

1. playbooks/imports/optional/common/play-teamchat-element.yml:451 teamchat-lightning copy-look --from --to.
   - What precedes it: nothing. The tag [never, teamchat-lightning-look] deliberately runs no install, and the comment says "the command in place may predate copy-look (issue #709)".
   - What follows it: failed_when: false, then an assert at :480-:492 whose fail_msg says "Exit 64 is the usage error of a teamchat-lightning that predates copy-look: run play-teamchat-element.yml without tags". So the failure is turned into a message naming the play after the call, not by a check before it.
   - Strictly this is an instance of the class. It is mitigated by the post-call assert.
2. playbooks/imports/optional/common/play-agent-bus-element.yml:390 agent-bus-lightning copy-look. Same shape. The assert at :419-:430 names play-agent-bus-element.yml. Strictly an instance, mitigated by the post-call assert.
3. playbooks/imports/optional/hardware-specific/play-nvidia.yml:74 update-only --boot-floor.
   - What precedes it: nothing. There is no stat, no --help run and no install earlier in the play. update-only is installed by play-basic-configs.yml, another play.
   - What follows it: failed_when: false, then the assert at :81 (rc in [0,1]) whose fail_msg names play-basic-configs.yml.
   - The assert only catches a usage exit code outside 0 and 1. If an older update-only exits 1 for an unknown flag, it reads as "under the floor" and the kernel is excluded from the upgrade silently. I did not verify the usage exit code of update-only, so this is unverified.
   - The same play later includes tasks/nvidia-boot-image.yml, which does check --newest-kernel, but that is after this call.
4. Indirect, weaker: tasks/claude-yolo-image.yml:567 (the build task, untagged) calls container-images through the release lib. The install at :417 is tagged scripts, launchers. Under `--tags untagged` (the case issue #709 describes) the install is skipped and the build runs, so an older container-images could be called with the verbs the lib uses. Nothing in the play checks it. The call is inside the release lib, which I did not read.

## (2) Counts and skips

- Command, shell, argv, cmd and script tasks read: about 398 key lines across 131 YAML files, covering inline commands and argv blocks (a grep count of the module keys; a few are `shell:` user-module lines such as /usr/sbin/nologin).
- In class (deployed command with a verb, flag or argument): 49 task calls, listed above (4 under INSTANCE, 1 indirect).
- Out of class: about 349. They run only OS or third-party tools, or run from the checkout:
  - OS and third-party tools: systemctl, dnf, rpm, git, podman, docker, flatpak, nmcli, gsettings, firewall-cmd, find, grubby and similar.
  - Third-party installs: ouch, markless, pandoc, yq, ansible-playbook and ansible-galaxy from the self-update venv, and `claude --version` / `claude install` (play-claude-yolo.yml:455 and :730, the vendor installer's CLI, not deployed by this repo's tasks).
  - Checkout runs: `python3 -m helpers.*` (25 argv tasks) and `{{ root_dir }}/scripts/*.bash` (gh-account-setup, secret-screen, qa-toolchain, qa-private-names, collect-diagnostics, check-displaylink-status). They run from the checkout, so there is no installed copy to be stale.
- Not calls, only text: nord, vmtest, unifi-controller, watermark, docker-in-lxc, podfreeze and lxcfreeze appear in debug messages, unit Exec lines or blockinfile text, never as a task call. The ssh-agent-start --all in play-git-configure-and-tools.yml:266 is text written into a bashrc block, not a task.
- Skipped files: none opened under host_vars or vault, and none exist in scope (the find returned none). I did not open the excluded paths.
- The names list f709-names2.txt is incomplete. It lacks ccc, ftp-camera, md-viewer, markless, podfreeze, lxcfreeze, cc-claude, cc-token, cc-project-dir, chat-client-info, tls-trust-check, teamchat-lightning and agent-bus-lightning. I built the full set from every go_command_name and ccy_command_name install.

## 4. What the searcher had already seen of the rule

I ran the rule's package tests at four commits of the branch, in their own checkouts, and saw only the names of the failing tests, their counts and exit codes (6, 2, 1 and 0 failing; the script at the head exit 0); I did not read the rule's source, its fixtures, its documents, the report or the review. I was told by the branch's author where the round turns green (that note, and the brief of this search, are all I know of the rule's width). The searcher of the second technique was a fresh reader given only the class, the hazard and the scope above.
