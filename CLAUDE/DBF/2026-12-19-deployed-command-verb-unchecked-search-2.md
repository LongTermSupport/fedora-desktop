# Independent search 2: deployed-command-verb-unchecked (issue #709)

Searcher: the Defence Before Fix independent searcher (SPEC clause 3.1). I did not read the
detector, its fixtures, its QA.md section or the earlier report and search files. The dispatch
prompt did not contain the rule or its pattern. Line numbers are at `828c9eb47^`, the state
before any fix. The files I cite are unchanged since then, except `tasks/nvidia-boot-image.yml`,
where the call is now at line 64.

## Class and hazard (as dispatched)

An Ansible task that runs a command this repository deploys (Go binaries and scripts in
`/usr/local/bin`, `~/.local/bin`) with a verb or flag that a later commit added, where nothing
before the call checks that the installed copy has it. The hazard is that a host whose
installing play last ran at an older commit fails with a bare usage error (rc 64 for the Go
commands), not with a message naming the play to run first.

## Forms I expected before searching

1. Cross-play: play B calls a command that play A installs, and B does not install it.
2. Same play, where a tag or `when` skips the install: the install is tagged X and the call
   is tagged Y, so a documented `--tags Y` run calls the command left by the last full run.
3. A presence-only guard (`stat` exists/executable) in front of a new verb. It proves the file
   is there, not that it has the verb.
4. A probe-then-assert guard whose message does not name the installing play.
5. Spellings: a literal path in `argv`, a bare name found on PATH, a variable holding the path
   (`{{ x_bin }}`, `{{ tc_admin_link }}`), a Jinja-built `argv` list, a `shell:` block, a
   versioned binary path.

## Techniques

**T1. Structural and text enumeration.** I parsed every task in `playbooks/` and `tasks/` at
`828c9eb47^` with a YAML loader and extracted each command, shell, raw and script string,
including `cmd:` and `argv:` and Jinja `argv` expressions: 390 tasks, against 394 module keys
counted by grep. I read all 390. Separately, I built the list of deployed commands from every
install site (`go_command_dest`, `ccy_command_dest`, `freeze_tool`, `copy` to
`/usr/local/bin` and `~/.local/bin`, the teamchat links) and grepped all YAML for each name or
path-variable followed by a verb or flag. For each call I recorded whether the installer is
another play.

**T2. Tracing from each installing play, plus verb history.** For each call to a deployed
command I read the installing task and the call: tags (task, block, `import_playbook`), `when`
conditions, and any guard in between. With `git log -S` I dated when each verb or flag first
appeared in the calling play, or in the command's Go source, against when the install was
introduced. This covered `update-only` (`--boot-floor`, `--newest-kernel`), teamchat-admin
(`--only-teams`, `--phase`, `record-started`, `--no-container-start`, `--purge`), and
agent-bus-lightning and teamchat-lightning (`copy-look`, `unit`).

**T3, owed because T2 found instances T1 had not judged.** I looked for real tag-scoped runs:
every `play-*.yml … --tags X` in plan scripts, scripts, docs and the play headers. For each
one, I checked whether the tagged run reaches a call without its install. Nothing new was
found, so the search is saturated.

## In-class instances (7)

| #   | file:line                                                        | command                                                | verb/flag                                                                                     | installing play                             | install earlier in same run?                                                                                                                                                  | guard on installed copy?                                                                                                                                                              | judgement                                                                                                                                                            |
| --- | ---------------------------------------------------------------- | ------------------------------------------------------ | --------------------------------------------------------------------------------------------- | ------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | tasks/nvidia-boot-image.yml:46                                   | `/usr/local/bin/update-only`                           | `--newest-kernel` (2d912971c, 2026-12-19)                                                     | play-basic-configs.yml                      | No. Included by play-nvidia.yml:453 and play-nvidia-boot-image.yml:25, neither of which installs it                                                                           | Presence only (stat at :33-44): an old copy passes and then exits 64                                                                                                                  | **In class**, form 1+3. Found by T1 and T2. Confident                                                                                                                |
| 2   | playbooks/imports/play-claude-yolo.yml:934                       | `teamchat` (/usr/local/bin/teamchat)                   | `help notice` (needs the `notice` verb)                                                       | play-teamchat.yml                           | No                                                                                                                                                                            | A probe and assert exist (:947), but the message only says to pin a newer release. A host whose pin has the verb but whose play-teamchat ran at an older commit is told the wrong fix | **In class (borderline)**, form 1+4. The guard detects it but does not name play-teamchat.yml. Found by T1. Confident it is cross-play; the earlier search missed it |
| 3   | playbooks/imports/optional/common/play-agent-bus-element.yml:382 | `{{ agent_bus_lightning_command }}`                    | `copy-look --from --to` (b260fe82b, 2026-12-02; the install dates from c0077f655, 2026-11-15) | same play (:323, tag `agent-bus-lightning`) | No under `--tags agent-bus-lightning-look`: the call is tagged `[never, agent-bus-lightning-look]` and the install is not. Plan 00276 `look.bash:59-60` runs exactly that tag | None                                                                                                                                                                                  | **In class**, form 2. Found by T2 and confirmed by T3. Confident                                                                                                     |
| 4   | playbooks/imports/play-teamchat.yml:662                          | `{{ tc_admin_link }}` (/usr/local/sbin/teamchat-admin) | `units print --no-container-start` (7366a5787, 2026-11-26)                                    | same play (link at :547, tag `admin`)       | No under `--tags units`, which the play header (:40-49) documents as runnable alone                                                                                           | None. The version check at :438-465 is tagged `admin, member` and checks the digest-named file, not the link                                                                          | **In class**, form 2. Found by T2. Confident (path is sbin, not bin)                                                                                                 |
| 5   | playbooks/imports/play-teamchat.yml:843                          | `{{ tc_admin_link }}`                                  | `lxc apply --phase absent --only-teams` (0f8587ea7, 2026-11-17)                               | same play                                   | No under `--tags teams` (documented)                                                                                                                                          | None                                                                                                                                                                                  | **In class**, form 2. Found by T2. Confident                                                                                                                         |
| 6   | playbooks/imports/play-teamchat.yml:881                          | `{{ tc_admin_link }}`                                  | `lxc apply --phase present --only-teams` (0f8587ea7)                                          | same play                                   | No under `--tags teams`                                                                                                                                                       | None                                                                                                                                                                                  | **In class**, form 2. Found by T2. Confident                                                                                                                         |
| 7   | playbooks/imports/play-teamchat.yml:895                          | `{{ tc_admin_link }}`                                  | `lxc record-started` (4fd4e5714 / 93d048c0c, 2026-11-26)                                      | same play                                   | No under `--tags teams`                                                                                                                                                       | None                                                                                                                                                                                  | **In class**, form 2. Found by T2. Confident                                                                                                                         |

Instances 3 to 7 are in class only if the class covers a same-play call whose install a
documented `--tags` run skips. Fix commit c13f585a6 tags the update-only install so that it can
run alone, which suggests the coordinator already treats tags as part of the mechanism. If the
class is meant to be cross-play only, these five are the next wider rule.

## Candidates judged out of class

| file:line                                                                                                                                  | command and verb                                                                                                                                                                          | why out                                                                                                                                                                                                                                                        |
| ------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| play-nvidia.yml:73                                                                                                                         | `update-only --boot-floor`                                                                                                                                                                | Cross-play, but probe then assert (:81-88): any rc not 0 or 1 fails, naming play-basic-configs.yml. Guarded                                                                                                                                                    |
| play-teamchat.yml:654, 826, 852, 862                                                                                                       | admin `units list`, `team approve --team`, `team remove --team [--purge]`, `team apply`                                                                                                   | Same tag-scoped path as 4 to 7, but the verbs are as old as the play (ea6dd1b3b), so any linked admin has them. Same hazard if a release ever renames a verb                                                                                                   |
| play-teamchat.yml:438, 446, 472                                                                                                            | `teamchat-admin-<digest> version`, `teamchat-member-<digest> --version`, `kit assemble --into`                                                                                            | Runs the digest-named file the play just placed and checksummed: it cannot predate the pin                                                                                                                                                                     |
| play-teamchat-element.yml:282, 330, 397, 423                                                                                               | teamchat-lightning `apply`, `copy-look`, `unit …`                                                                                                                                         | `apply` and `unit` share the install's tag. `copy-look` under `--tags teamchat-lightning-look` skips the install, but teamchat-lightning was created (d6e3ce7db, 2026-12-03) after `copy-look` existed, so every installed copy has it                         |
| play-agent-bus-element.yml:334                                                                                                             | `apply`                                                                                                                                                                                   | Same tag as the install (:323)                                                                                                                                                                                                                                 |
| play-claude-yolo.yml:964, 1246, 1255, 1343, 1357, 1531, 1538                                                                               | ccy-sessions `screen-watch enable`, `failover enable/disable`, `boot-units enable --ssh-passphrase-file --compact-floor-tokens`, `boot-units disable`; ccy-teams `seats units list/print` | Installed from the pinned release earlier in the same play (:808-922). :964 shares tags with the install; the rest are untagged, so they run only when the install runs too. Only `--skip-tags scripts/launchers` would split them, and nothing documents that |
| tasks/podman-store-old-range.yml:79, 87, 102, 114                                                                                          | container-images `old-range scan/plan/reown/remove`                                                                                                                                       | Imported by play-podman.yml after its install (:152). The install is tagged `container-images` and the import is untagged, so `--tags container-images` skips both. old-range-apply.bash runs the play untagged                                                |
| tasks/claude-yolo-image.yml:567                                                                                                            | sources the deployed `lib/image-build-lock.bash`, `ccy_image_build_locked`                                                                                                                | Libs and container-images are installed earlier in the same import (:417, :430)                                                                                                                                                                                |
| play-speech-to-text.yml:604, 618, 636, 655, 685                                                                                            | `_wsi-stop-grace`, `_wsi-setting server-idle-timeout-minutes`, `_wsi-resolve-model --gpu-count` / `--suggest --mode --language`, `wsi-model-manager --download-realtime`                  | Deployed earlier in the same untagged play (:355, :560-597)                                                                                                                                                                                                    |
| play-ftp-camera.yml:380                                                                                                                    | `ftp-camera --new-hotspot-password`                                                                                                                                                       | Built at :365, untagged, same play                                                                                                                                                                                                                             |
| tasks/lightning-team-ca.yml:120                                                                                                            | `tls-trust-check --url`                                                                                                                                                                   | Built at :110 under the same `when`                                                                                                                                                                                                                            |
| play-basic-configs.yml:1042                                                                                                                | `_fd-abrt-prune-stale.bash <days>`                                                                                                                                                        | Positional argument, same tagged `abrt` block as the install                                                                                                                                                                                                   |
| play-advanced-kernel-management.yml:101; play-lxc-install-config.yml:442                                                                   | `_fd-manage-kernel-versions.py`, `_fd-lxc-…-reconcile.bash`                                                                                                                               | No verb or flag                                                                                                                                                                                                                                                |
| play-md-viewer.yml:109; play-network-tools.yml:93; install-fzf.yml:79; play-markless.yml:71; play-python.yml:145; play-claude-yolo.yml:449 | `--version`, `claude install`                                                                                                                                                             | Third-party programs (pinned upstream), and each is checked right after its own install                                                                                                                                                                        |
| play-git-hooks-security.yml:144; play-python.yml:329; play-displaylink.yml:457; play-collect-diagnostics.yml:61                            | `scripts/*.bash`                                                                                                                                                                          | Run from the checkout, not a deployed copy                                                                                                                                                                                                                     |

## What each technique found that the others could not

- **T1 only:** instance 2 (`teamchat help notice`). It is cross-play and its installer is not
  the calling play, so tracing outward from installers misses it unless every consumer of
  teamchat is enumerated. The 390-task read also showed that the remaining cross-play calls are
  `update-only` (two) and `teamchat` (one).
- **T2 only:** instances 3 to 7. Each name is installed in the same play, so T1's cross-play
  filter rated them safe. Only reading the tags and dating the verbs (`git log -S`) shows that a
  documented `--tags` run reaches a later-added verb without the install. T2 also cleared
  play-nvidia.yml:73 as guarded and the teamchat-lightning `copy-look` as pre-existing; text
  search cannot judge either.
- **T3:** confirmed instance 3 is exercised by a real script (Plan 00276 look.bash) and found
  no further tag-scoped instance. T1 and T2 shared a blind spot (tags) that T3 checked, and it
  added nothing, so the search stops.

## Searches run

- Structural extraction of every command, shell, raw, script, `argv` and `cmd` task in
  playbooks/ and tasks/ at `828c9eb47^`. All 390 tasks were read.
- `git grep` for every install site (`go_command_dest`, `ccy_command_dest`, `freeze_tool`,
  `dest: …/usr/local/bin/…`, `…/.local/bin/…`, teamchat links).
- `git grep` of all YAML for each deployed name or path variable followed by a verb or flag.
- `git grep` for `lookup('pipe')`, cron and expect modules: none relevant.
- `git log -S` for each verb or flag named above, in the calling play and in `src-go`.
- `git grep` for `play-*.yml … --tags` across plans, scripts, docs and src-go.
- Tag readout of every relevant play.

## Wider class (not counted): deployed programs that call another play's command with a verb or flag

| deployed caller (installing play)                                                                                          | callee (installing play)                                             | verb/flag                                                                    | check before the call                                                                                                            |
| -------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- | ---------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| files/usr/local/bin/shutdown-with-update:105, :136, :265 (play-basic-configs)                                              | `~/.local/bin/ccy-sessions` (play-claude-yolo)                       | `notify reboot-cancelled`; `notify going-down --minutes N`; `… --dry-run`    | Only `-x` presence (:261)                                                                                                        |
| helpers/self_update/cycle.py:892, :898, :903, :906, run by `/usr/local/sbin/fedora-desktop-self-update` (play-self-update) | ccy-sessions (play-claude-yolo)                                      | `notify …`, `wind-down --wait`, `verify-restore --wait N`, `restore --check` | Not checked here                                                                                                                 |
| .bashrc block from play-git-configure-and-tools.yml:259                                                                    | `ssh-agent-start` (play-basic-configs)                               | `--all`                                                                      | `command -v` only                                                                                                                |
| files/home/.local/bin/\_wsi-claude-process:147 (play-speech-to-text)                                                       | `/var/local/claude-code/cc-claude` (play-claude-yolo, ccy release)   | `-p --model`                                                                 | `-x` only (:91)                                                                                                                  |
| extensions/fedora-desktop@fedora-desktop sections/plays.js:36, sections/health.js:141 (play-fedora-desktop-panel)          | `~/.local/bin/fedora-desktop-health` (play-host-health-login-report) | `--rerun`, `--hold`                                                          | Not checked                                                                                                                      |
| ccy release programs installed by play-claude-yolo (ccy-sessions `screen-watch enable`, ccy-teams, the launcher libs)      | `teamchat` (play-teamchat)                                           | `notice` and other verbs                                                     | ccy's `enable` refuses without `notice` (per the comment at play-claude-yolo.yml:930-933); the source is outside this repository |

Same-play deployed callers, recorded but not wider-class: the dnf actions hook →
`update-only --boot-floor` and shutdown-with-update:368 → `update-only --tidy` (both
play-basic-configs); container-images-prune.service → `container-images prune --yes`;
fd-disk-alert.service → `_fd-disk-alert --threshold`; rclone-cache-warm →
`rclone-cache-status --label`; cc-teams.bash → `ccy-teams describe-seats --block` (both
play-claude-yolo).

Count: 6 cross-play callers, 13 call sites.
