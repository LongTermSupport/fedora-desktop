# Independent search: deployed-command-verb-unchecked (issue #709)

## How this search was made

The dbf skill's independent searcher could not be dispatched: the remediation ran as a
sub-agent, and the harness refuses a further sub-agent there ("the Agent tool (starting a
further sub-agent) is refused in a sub-agent"). The practitioner ran the search instead,
before any rule existed and before opening `.semgrep/` rule bodies, `src-go/qa/` or the QA
docs. Only the file names under `.semgrep/` and `src-go/qa/` were listed (to name the
directories to keep out of). The search is therefore earlier than the rule but not
independent of the person who wrote it; the report records this as a gap.

## Class and hazard searched for

Class: an Ansible task that runs a command this repository deploys to the host (Go binaries
and scripts in `/usr/local/bin` or `~/.local/bin`) with a verb or flag a later commit added,
while nothing before the call checks the installed copy has it, so a host whose installed copy
predates the verb fails with the binary's own usage error (rc 64 for the Go commands) instead
of a message naming the play to run first.

Hazard: an undiagnosable failure on a host whose installing play last ran at an older commit.

## Forms expected before searching

1. `ansible.builtin.command` with `argv: [<deployed path>, <verb>, ...]`.
2. `ansible.builtin.command: <deployed path> <verb>` (free form).
3. A `shell:` body naming a deployed command with a flag.
4. The path held in a variable (`<x>_bin`, `<x>_command`) and the call through `{{ var }}`.
5. The command reached through `PATH` by bare name.
6. An environment variable handing the path to a script the task runs.
7. A task file under `tasks/` included by a play that does not install the command.

The question for each call: is the command installed by the same play run, before the call
(the installed copy then comes from the same commit), or by another play (the copy can be
older than the verb)?

## Searches run

- `grep -rn "update-only\|update_only"` over `playbooks tasks files templates` (`*.yml`, `*.j2`).
- Every `/usr/local/bin/<name>` and `.local/bin/<name>` mentioned in `playbooks/` and `tasks/`,
  counted by name, then filtered to `argv:`/`command:`/`shell:`/`cmd:` lines.
- Each path variable found (`lxcfreeze_binary`, `md_viewer_bin`, `ccc_bin`,
  `ftp_camera_command`, `podfreeze_binary`, `clean_paste_binary`,
  `podman_store_old_range_bin`, `CCY_CONTAINER_IMAGES`, `teamchat_lightning_command`,
  `hifiRsPath`, `marklessPath`) followed to every use.
- Every `src-go/cmd/*` name, plus `shutdown-with-update`, `ccy-sessions`, `ccy-teams`,
  `teamchat-admin`, `cc-project-dir`, `ccy-token-usage`, `ccy-network-policy`, as a word
  followed by a flag or a verb, over `playbooks tasks files/etc files/usr` (`*.yml`, `*.j2`).
- `git log -S` for `--newest-kernel`, `--boot-floor` and `--tidy` in `src-go/internal/sysupdate`
  and `src-go/cmd/update-only`, against the command's first commit (ec23aa534, 2026-12-08).

## Instances

| #   | File:line                                                           | Form | Found by | Installed by                     | Verb newer than first install?           | Guarded?                                                                            | Verdict                           |
| --- | ------------------------------------------------------------------- | ---- | -------- | -------------------------------- | ---------------------------------------- | ----------------------------------------------------------------------------------- | --------------------------------- |
| 1   | `tasks/nvidia-boot-image.yml:46-51` (`update-only --newest-kernel`) | 1, 7 | text     | `play-basic-configs.yml` (other) | yes: 2d912971c (2026-12-19) vs ec23aa534 | no: only a `stat` that the file exists and is executable                            | in class, confident (originating) |
| 2   | `play-nvidia.yml:73-88` (`update-only --boot-floor`)                | 1    | text     | `play-basic-configs.yml` (other) | yes: d012716ef (2026-12-19) vs ec23aa534 | yes: `failed_when: false`, then an assert on rc in [0, 1] naming play-basic-configs | in class, guarded                 |

Both are reached from two plays: instance 1 from `play-nvidia.yml` (line 453) and
`play-nvidia-boot-image.yml` (line 25); instance 2 from `play-nvidia.yml` only.

## Calls examined and found outside the class

Installed by the same play, earlier in the same run, so the installed copy is the one the same
commit built:

- `play-claude-yolo.yml` 966, 1248, 1257, 1346, 1359 (`ccy-sessions` verbs) and 1533, 1540
  (`ccy-teams seats units`): installed at 808 and 822 from the pinned release in the same play.
  The `screen-watch` call is further guarded by a pin-version assert (around 955).
- `tasks/podman-store-old-range.yml` 82-116 (`container-images old-range ...`): imported only
  by `play-podman.yml` (184), which builds the command at 152.
- `tasks/claude-yolo-image.yml` 569 (`CCY_CONTAINER_IMAGES` handed to the ccy build lib):
  the command is built at 417 in the same task file.
- `play-teamchat-element.yml` 286, 401, 427 (`teamchat-lightning apply|unit`): built at 272.
- `play-teamchat.yml` 440, 448 (`teamchat-admin version`, `teamchat --version`): the
  digest-named copies the same play downloads.
- `play-speech-to-text.yml` 608, 623, 641, 660, 690 (`_wsi-*`, `wsi-model-manager`): each
  deployed earlier in the same play.
- `play-md-viewer.yml` 113 (`md-viewer --version`) and `play-ftp-camera.yml` 383
  (`ftp-camera --new-hotspot-password`): built just before in the same play.
- `play-markless.yml` 41, 72 (`markless --version`): installed by the same play.

No verb (argv is the command alone), so no verb can postdate the install:

- `play-lxc-install-config.yml` 443 (`_fd-lxc-docker-user-iptables-reconcile.bash`),
  `play-basic-configs.yml` 1045 (`_fd-abrt-prune-stale.bash`, a unit's ExecStart list),
  `play-advanced-kernel-management.yml` 102 (`python3 _fd-manage-kernel-versions.py`): all
  installed by the same play as well.

Not this repository's command (third-party, `--version` long-standing):

- `tasks/install-fzf.yml` 80 (`fzf --version`), `play-network-tools.yml` 94
  (`speedtest --version`).

Text only (messages, `debug` usage lists, unit file text, comments): `play-lxcfreeze.yml`,
`play-nordvpn-openvpn.yml`, `play-image-watermarking.yml`, `play-cli-tools.yml`,
`play-ftp-camera.yml` 592-680, `play-photography.yml` 159 (a removal list).

## Residual note (same-play calls)

A same-play call is safe only while the install task runs in the same run. A run with
`--skip-tags` naming the install's tag but not the call's (for example `play-podman.yml`
with `--skip-tags container-images`) runs the call against whatever copy is installed. That is
the general Ansible tag-dependency question, not one this class's rule can settle from the
task text; it is recorded here, not counted as an instance.

## What each technique found

- Text search found both instances and every candidate call; it alone could enumerate every
  deployed path and command name across all plays and task files.
- Reading was needed to decide each candidate: which play installs the command and whether it
  runs before the call, whether the verb postdates the first install (git history), and that
  instance 2's `failed_when: false` is followed by an assert that names the installing play.
  Text search could not tell instance 1 (unguarded) from instance 2 (guarded).

## Count

2 instances in class (1 unguarded, confident; 1 already guarded). No unsure instances.
