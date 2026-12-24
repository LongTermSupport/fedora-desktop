# Search record: wrapped probe exit read as absence, shell and Python slice (2026-12-22)

I did not open the excluded directories. I ran no detector, linter, QA script or semgrep. The dispatch contained the class description and hazard only, no rule or pattern. I opened files only under the paths below.

**Class.** A probe whose answer is read from its exit status alone, where non-zero (any non-zero, or a code its carrier can also produce) is taken as the negative answer, although the carrying command can fail for its own reasons with that status.

**Hazard.** "Could not say" becomes "not there", and the code skips, removes or changes something on that reading.

## Scope

Population: 9,783 tracked files. After the exclusions, 6,855 were candidates.

| Language | Files | Notes |
|---|---|---|
| Shell (`*.bash`, `*.sh`, `*.bash.j2`, shebang files) | 626 | 36 under `files/var/local/claude-yolo/`; 122 under `CLAUDE/Plan/Completed/` or `Cancelled/` |
| Python (`*.py`, Python-shebang files) | 434 | 1 under the ccy tree; 2 under `Completed/` or `Cancelled/`. 187 call subprocess, 65 of them non-test. |
| Embedded shell in YAML | 132 YAML files in `playbooks/`, `tasks/`, `vars/`, `environment/` (non-host_vars), `CLAUDE/Plan/` and `scripts/` | 398 `shell`/`command`/`raw`/`script` tasks parsed; 103 `copy`/`blockinfile`/`template` content blocks parsed |
| Shell `*.j2` | 3 shell-bearing `.j2` files covered by the shell set | `_git-account-helper.j2` is Python, so it went to Python |

**Exclusions.** `.git`, `.ansible`, `.claude/`, `CLAUDE/core`, `CLAUDE/Plan/mkplan.bash`, `roles/vendor`, `src-go/vendor`, `untracked/`, and the four keep-out paths (`.semgrep/`, `src-go/qa/`, `tests/fixtures/ansible-probe-exit-read-as-answer/`, `CLAUDE/DBF/`).

**Techniques.**
- **Technique 1, text search.**
  - Shell: about 25 probe-form regexes over all 626 shell files. These covered `pgrep`, `mountpoint`, `is-active`, `is-enabled`, `rpm -q`, `ssh-add -l`, `gh auth status`, and `sudo test` / `sudo -u … bash -lc` / `podman exec … test`. They also covered `if ! cmd`, `|| echo`, `&& echo … || echo`, `|| var=<default>`, `| grep -q` in files with no `pipefail`, `$?`/`rc=$?`, and `wc -l` / `grep -c` captures.
  - Screening: an absence-word screen, "if/elif condition with absence words in the next 3 lines", gave 364 hits that I screened. Of these, 173 are `scripts/test-*` or `tests/`, and the other 191 are under `CLAUDE/Plan/`. The `|| echo` search gave 153 hits, most of them test assertions.
  - YAML: a parse of every YAML task and content block, plus regexes for `rc`/`stdout` consumers.
  - Python: AST scan of all 434 files for `returncode` tests and `CalledProcessError` handlers (220 sites), plus regexes for `check_output`, `os.system`, and broad `except`.
- **Technique 2, reading.** I opened about 70 files or regions and followed each captured value or exit to its use, in shell, YAML and Python. Where the AST scan pointed at a site, I read its branch body.

Where I stopped: the production trees (`files/`, `fedora-install/`, `run.bash`, `scripts/`, `vault.bash`, `playbooks/`, `tasks/`, `helpers/`) were read to saturation for the shapes above. For `CLAUDE/Plan/**` (acceptance, triage, probe and deploy scripts) I read the sudo-wrapped test, pgrep guard, flatpak-list and `|| default` shapes, and judged the rest from their one-line screen. I read that population less thoroughly than production, and the instances found there suggest more of the same shape exist in it. I read about 25 of the roughly 100 test suites' assertion helpers, in `scripts/test-*` and `tests/`.

## Findings inside the class

Confidence is "likely" or "unsure". **Ccy** marks a file under `files/var/local/claude-yolo/` (ccy's deployed tree). **C/C** marks `CLAUDE/Plan/Completed/` or `Cancelled/`.

### Shell (H)

| id | file:line | probe | non-zero misread, and what the code does | conf. | found by |
|---|---|---|---|---|---|
| H1 | `files/var/local/docker-in-lxc:328-335` (`container_is_running`); consumers 771, 834 | `[ "$(sudo lxc-info -n N -s 2>/dev/null \| awk …)" = RUNNING ]`, annotated FAIL-FAST-OK | `sudo`'s own failure, `lxc-info` failure and "absent" all read as "not running". At 771 the stop command prints "already stopped" and returns without stopping. At 834 `--destroy` skips the stop before destroying. | likely | read (text found the annotation; the consumers were found by reading) |
| H2 | **ccy** `lib/docker-health.bash:59-60` | `! pgrep -f "<engine> run…" >/dev/null 2>&1 && ! pgrep …` | A `pgrep` error (exit 2/3) with stderr discarded reads as "no run process", so the container is listed as a zombie. `find_zombie_containers` feeds the stop and cleanup menu (call at 232). | likely | text, then read |
| H3 | **ccy** `lib/docker-health.bash:369` | same `pgrep` form | A `pgrep` error labels the container `orphan?` (display only). | unsure | text |
| H4 | **ccy** `lib/network-management.bash:811` (use at 839) | `container_cmd network inspect … 2>/dev/null \|\| container_count=0` | A failed inspect reads as 0 containers, so "no running containers": the code offers to start compose services. The comment acknowledges that the failure becomes 0. | likely | text, then read |
| H5 | **ccy** `lib/network-management.bash:36,44,62` | `container_cmd network ls … \| grep -q "^net$"`, no pipefail | A failed `network ls` reads as "no such network", so `get_expected_network_name` returns 1 (network absent). The callers then create or offer a network. | unsure | text (no-pipefail file list), then read |
| H6 | **ccy** `lib/network-management.bash:1130,1141` (`_compose_already_running`) | `compose ps -q 2>/dev/null`, `container_cmd inspect … 2>/dev/null` | Failures read as "compose not running", so the code offers to start compose. | unsure | read |
| H7 | **ccy** `lib/tmux-session.bash:110` | tmux hook `test $(tmux … list-clients \| wc -l) -gt 1` | A tmux failure gives count 0, which reads as "no second client", so the extra client is not detached. | unsure | read |
| H8 | **ccy** `lib/ssh-handling.bash:54-64` (`get_project_remote_url`); `lib/network-management.bash:55` | `git -C … config --get remote.origin.url 2>&1 \|\| url=""` | Git errors (128) read as "no remote". The comment says an empty URL is a valid outcome, and the consumers pick key and network from it. | unsure | read |
| H9 | `files/usr/local/bin/shutdown-with-update:328` | `sudo -u "$SUDO_USER" -H bash -lc "command -v pipx\|rustup"` under `if !` | `sudo`'s 1, or a login-shell failure, reads as "not installed for $SUDO_USER, skipping", so that update is skipped. | likely | text, then read |
| H10 | `fedora-install/push.bash:456` | `gh auth switch --hostname github.com --user U 2>/dev/null \|\| continue` | Any switch failure skips that account. Its orgs go unmapped, so repos are pushed under the wrong key (the comment at 457 names this exact hazard for the next call). | likely | text, then read |
| H11 | `fedora-install/push.bash:531` | `git -C repo remote get-url origin 2>/dev/null` under `if !` | Exit 128 (fatal, for example safe.directory) reads as "No origin remote — skipping", so the repo is silently left out of the pushed manifest. | likely | text |
| H12 | `fedora-install/push.bash:212,223` | `gh repo view …`, `gh api …/README.md` with `2>/dev/null` | Network or auth failure reads as "repo not found — creating" and "README absent", so it creates the repo and the README. | unsure | text |
| H13 | `fedora-install/setup-netinstall-boot.bash:542,554,576` | `pgrep -q "jbd2/dev" 2>/dev/null` | The `pgrep` option error or an `/proc` error (2/3) reads as "no stale journal thread". This skips the journal-close fix at 542 and the loop mount at 576. | unsure | text |
| H14 | same file `:476,511,587` | `mountpoint -q "$FDINST_MOUNT" 2>/dev/null` | `mountpoint`'s own failure (32) reads as "not mounted", so the unmount at 476 and 511 and the unmount in `unmount_fdinst` (587) are skipped. | unsure | text |
| H15 | `files/home/bashrc-includes/usb-audio-fix.bash:23,25,32,47,49` | `systemctl --user list-units \| grep -q pipewire`, `lsmod \| grep -q snd_usb_audio` (no pipefail) | A failing producer reads as "pipewire absent", so the audio service restart and module reload are skipped. | likely | text (no-pipefail list) |
| H16 | same file `:16` | `! sudo fuser -k /dev/snd/*` | `sudo`'s failure reads as "No processes were using the audio devices" (message only). | unsure | text |
| H17 | `files/usr/local/sbin/agent-bus-install:871` (check-only parts 342, 753, 1160 in near-misses) | `systemctl is-enabled --quiet $hs \|\| … is-enabled --quiet $timer \|\| [[ $(unit_state …) == active ]]` | When `systemctl` cannot answer, all three read false, so the remove path skips `disable --now`. | unsure | read |
| H18 | `scripts/release.bash:193,267` | `git show-ref --quiet …`, `gh release view …` | Exit 128 or a network failure reads as "branch absent" and "release absent", so the release flow proceeds. | unsure | text |
| H19 | `vault.bash:161` | `grep -q "^var:" "$VAULT_FILE"` under `cmd_set` | A missing or unreadable file (grep 2) reads as "variable not set", so it appends (creating the file). | unsure | text |
| H20 | `CLAUDE/Plan/Completed/00076-…/deploy.bash:208`; `Completed/00099-…/deploy.bash:101`; `Completed/00094-…/deploy.bash:60` | `if raw_pids=$(pgrep -f '…ftp-camera…')` (and `pgrep -af … >/dev/null`) as a guard before restarting rclone mounts | `pgrep` error reads as "no camera process", so the deploy restarts the mounts mid-copy. The guard exists to refuse that. | likely | text, then read (C/C) |
| H21 | `CLAUDE/Plan/00276-lightning-local-build/_lightning-local-build.inc.bash:1776,1781,1784,1526` (also 1624, 1753, 278, 288) | `llb_has_line "$(llb_user_app_refs)" ref`, `$(llb_user_remotes)` (capture's status dropped; same file uses `\|\| return 1` elsewhere) | A failing `flatpak list` gives empty output, read as "not installed". At 1776/1781 uninstall and remote-delete are skipped, and the verify at 1784 reads the same failure as "gone". At 1526 the previous-build record is skipped before replacement. | likely | read |
| H22 | `CLAUDE/Plan/00249-agent-bus-retention/probe-storage.bash:91` (also 57, 70, 73, 76, 108) | `sudo -n test -d "$root"` under `! … ; exit 0` | `sudo -n`'s 1 (password needed) reads as "absent (not installed here)", so the run ends with that conclusion. | likely at 91; unsure at the others | text |
| H23 | `CLAUDE/Plan/00194-…/_acceptance-goodbye.inc.bash:257,261,789`; `Plan/00201-…/_acceptance-m7.inc.bash:329,333,885`; `Plan/00203-…/_acceptance-robust.inc.bash:123,131`; `_acceptance-m3.inc.bash:215`; `_acceptance-m4.inc.bash:76`; `Plan/00143-…/probe-pointer.bash:390` | `sudo -n test -e/-d …` as an existence answer | `sudo`'s own failure reads as "absent". The after-removal checks at 789 and 885 then pass falsely. The leftover-team checks at 257, 261, 329 and 333 treat the team as not installed. In the teardown at robust:123 and 131 the purge or `clean` is skipped. At probe-pointer:390 the `rmdir` is skipped. | likely (789, 885, 123, 131); unsure (the rest) | text, then read |
| H24 | `CLAUDE/Plan/00203-…/m2-check.bash:145,182` | `if podman exec "$ctr" test -e X; then fail …` | An exec failure (container gone) reads as "flag absent", which passes a negative assertion. | unsure | text |
| H25 | `CLAUDE/Plan/Completed/00132-…/triage.bash:322`; `Completed/00057-…/triage.bash:64`; `Cancelled/00066-…/triage.bash:186,191,413,467,499` | `sudo test -f/-d/-r …`, `sudo grep -q` under `if !` | `sudo`'s failure reads as "absent". At 00132:322 the code concludes "nothing outranks system-db:gdm, so no lock is needed". The others are report lines. | likely (00132); unsure (the rest) | text (C/C) |
| H26 | `scripts/test-run-bash-config-repo.bash:195`; `scripts/test-run-bash-ssh-agent-start.bash:104,109,116` | `check … "no" "$(grep -qF … FILE && echo yes \|\| echo no)"`; `ssh-keygen -y -P '' -f key … && echo yes \|\| echo no` | A missing or unreadable file (grep 2, `ssh-keygen` error) reads as "no", which is the expected value, so the check passes falsely. Negative-expectation assertions only. | unsure | text |

### Embedded shell in YAML (E)

| id | file:line | probe | misread and action | conf. | found by |
|---|---|---|---|---|---|
| E1 | `playbooks/imports/play-github-cli-multi.yml:1172` (generated alias function) | `&& ! command git remote \| grep -qxF -- "$remote"` | A `git remote` failure gives no match, so it reads as "not a remote name" and treats the argument as `owner/repo`. | unsure | read of content blocks |
| E2 | same file `:1081` (`gh-get-default`) | `gh auth status 2>&1 \| grep … \| awk` | A failure gives an empty default account, which is returned as the default. | unsure | read |
| E3 | `playbooks/imports/optional/common/play-lastpass.yml` (alias `copy` content) | `lpass status 2>&1 \| grep -oP … \|\| echo "Not logged in"` | Any `lpass` failure shows "Not logged in" (display only). | unsure | text |

The task-level `command`/`shell` tasks with `failed_when: false` are not findings: every one I read is followed by a fail task or an assert that distinguishes the exit code.

### Python (Y)

| id | file:line | probe | misread and action | conf. | found by |
|---|---|---|---|---|---|
| Y1 | `files/home/.local/lib/clean-paste/register-shortcut.py:83-86` and `136-142` | `gsettings get` caught as `CalledProcessError`, then `return ""` / `have = ""` | Any `gsettings` failure (no bus, schema problem) reads as "empty value". `slot_command` makes the slot look free for reuse, and the loop at 140 calls `gsettings_set` on any mismatch, so it overwrites. | likely | AST scan, then read |
| Y2 | `files/usr/local/bin/_fd-manage-kernel-versions.py:178-189` (use at 212; also 378-384) | `dnf versionlock list` with `check=False`, `if returncode != 0: return False` | A `dnf` failure reads as "not locked". `unlock_kernel` prints "Already unlocked" and skips the unlock. The status display prints "(no kernel locks)". | likely | AST scan, then read |
| Y3 | `files/home/.local/bin/wsi-server-manager:66-74` (use at 102) | `pgrep -f pw-record`, `if returncode == 0 … except: pass; return []` | A `pgrep` error or exception reads as "no recorder process", shown in the status output. | unsure | AST scan, then read |
| Y4 | `helpers/gnome/verify_extension.py:73-92` | `[*bus.prefix, "gnome-extensions", "list"]`, `return returncode == 0` | When the prefix is `dbus-run-session --`, that wrapper's own failure reads as "no GNOME session". Verification then reports no session instead of an unknown. | unsure | read |

## Near-misses judged outside

Each is a probe-shaped site where the hazard cannot arise.

- `fedora-install/pull-projects.bash:67` and `push.bash:91`: `gh auth status` read as "not authenticated". The only action is `die`, the same fail-closed action for every reading.
- `fedora-install/push.bash:414`, `docker-in-lxc:585,767,829` (`container_exists`): non-zero leads only to `die`/`error`.
- `docker-in-lxc:216` (`systemctl is-active --quiet lxc`) and `:210,233,239,261`: they build an error and remedy list that is printed. Nothing is skipped or changed. The `lsmod` failure is separately captured and reported.
- `fedora-install/setup-netinstall-boot.bash:214,1127`: `die` or a FAIL count. Fail-closed.
- `files/home/.local/bin/ssh-agent-start:77` and `ssh-with-agent.bash:154`: label or message only. `ssh-agent-start:77` under `pipefail` can also report a false "not loaded" (a producer SIGPIPE).
- `files/home/.local/bin/rdt:63,74`: a wrong "not on" leads to `start` or `add-rich-rule`, which would fail loudly with the same cause.
- `files/usr/local/sbin/agent-bus-install:342,753,1160`: a wrong answer leads to `dnf install` or `systemctl enable` (idempotent and loud), or to a reported missing rule in check mode.
- `files/home/.local/bin/_fd-clean-paste:44`, `rclone-cache-warm:73,105`, `run.bash:692`, `release.bash:175`: they test the exact code (`-gt 1`, `-eq 1`).
- `ssh-handling.bash:1893-1925` and `common.bash:607`: they split rc 1 from rc>1 and error.
- `tmux-session.bash:95-102`: explicitly returns 2 ("A tmux failure is a failure, not gone").
- `docker-health.bash:30,47-54`: a failed listing or inspect returns 1 or re-lists. This is deliberate.
- `entrypoint.sh:124,165` and `ssh-handling.bash:985`: each non-zero leads to exit, or to a check on the output text.
- `shutdown-with-update:341-347`: reads `systemctl status` output and states that the exit code is not used.
- `play-unifi-controller.yml:594-612` and `play-unifi-firmware.yml:43-60`: a fail task distinguishes "no such container" from other podman failures (the earlier fix for issue #640).
- `play-claude-yolo.yml:230-246`, `play-cli-tools.yml:395-407`, `play-ftp-camera.yml:166-182`, `play-docker.yml:39-52`, `play-suspend-and-lid-policy.yml:187-247`, `play-cloudflare-warp.yml:108-115`, `play-host-health-login-report.yml:223-248`: probe-then-fail with the rc consumed explicitly.
- `tasks/nvidia-boot-image.yml:75`: `|| echo NONE` is refused by the assert that follows.
- `play-markless.yml` (`--version … || echo ''`): wrong result leads to an idempotent reinstall.
- `play-python.yml:253-263`: the tool's own `--version` failing leads to a reinstall.
- `play-git-configure-and-tools.yml` (ssh-agent prompt `if ! ssh-add -l`): rc 1 and rc 2 both lead to the same prompt.
- `play-github-cli-multi.yml:1240,1365`: `gh auth switch` or `status` failure leads to a refusal (`return 1`).
- `00269`/`00099 acceptance:154` and `00097 acceptance:389`: a count of 0 or a failed `pgrep` leads to ABORT or FAIL. Fail-closed.
- `CLAUDE/Plan/00138 acceptance:131`, `00169 acceptance:192`, `00232 triage-enforce:101`, `00235 check-prune:69`, `00066 triage:241`: a "missing" misreading fails the check or the script.
- `CLAUDE/Plan/00203 _acceptance-m3.inc.bash:283`: `grep -c … || n=0` after an existence check. A wrong 0 returns 3 ("not yet") and the poll retries.
- `CLAUDE/Plan/00270 _extract-steps.inc.bash:96,254`: `git cat-file -e` failure aborts the script.
- Test assertions of the form `check … "0" "$(grep -c … FILE)"`: a missing file prints nothing, which is not "0", so it fails closed.
- Test assertions of the form `[ -e … ]`: this is a direct builtin, so the only non-zero is its answer.
- `helpers/containerwatch/cli.py:199-274`: returns `None` (unknown) distinctly from empty. Documented as such.
- `helpers/displaylink_recovery/run_recovery.py:192-232,255-267`: an unreadable state counts as locked or no sessions, and the only effect is skipping a cosmetic repaint. Same action for every reading.
- `helpers/self_update/cycle.py:813,840` and `update.py:337`: a wrong "absent" leads to a refusal.
- `helpers/agent_bus/checkout.py:629`, `helpers/pingbus/cli.py:552-554,642-649`, `helpers/self_update/update.py:181`, `helpers/play_ledger/changed_plays.py:304-312`: they accept only exact codes and raise on any other.
- `helpers/gnome/verify_extension.py:59-70`: `gnome-shell --version` non-zero is its own answer (no carrier).
- Python `raise`-on-nonzero sites (about 100 of the 220 AST hits: `github_signing`, `agent_bus`, `play_ledger`, `wsi-*`): the non-zero fails the call.
- `files/home/.local/bin/_git-account-helper.j2:189`: `gh api /users/U --jq .email` non-zero leads to `None` ("no public email"). A wrong answer chooses no email and changes nothing.

## Technique comparison

**Found by text search that reading would not have reached.** The reading budget (~70 regions) covers a small part of the 626 shell files and 3,000+ probe-like lines.
- The `pgrep`/`mountpoint -q`/`rpm -q` sites in the setup scripts: H13, H14, H15 (and the structurally identical `pgrep` guards in H20, which the same search led to).
- The `sudo … test` population (H22–H25) was found only by the wide probe regex, because those sites sit in large acceptance includes.
- The `grep -q FILE … && echo yes || echo no` negative assertions (H26) were found only by regex.
- The no-`pipefail` list (files with `| grep -q` and no `pipefail`) found H5 and H15.

**Found by reading that text search could not.**
- H1: the predicate is wrapped in a function with a FAIL-FAST-OK annotation, so the misreading shows only at its callers (771, 834).
- H4: the `|| container_count=0` fallback is only a misreading once you see 839 treats the value as "no containers".
- H6, H7, H8, H17: the probe is inside a helper or an embedded tmux hook string.
- H21: the flatpak capture is inside a command substitution passed as an argument to a function, so the pattern is `$(flatpak …)` with no visible exit test.
- Y1, Y2, Y3, Y4 (the AST scan found the call site; reading its branch body found the consequence).
- H10 (the comment at line 457 describes the hazard for the next call, not this one).
- Reading also cleared the near-misses: about 25 sites that text search flags (the earlier-hardened ccy and unifi code) fail closed, so their text shapes match without the hazard.

## Counts

| | Count |
|---|---|
| Shell findings (H), ids | 26 |
| Embedded-YAML findings (E) | 3 (all unsure) |
| Python findings (Y) | 4 (2 likely, 2 unsure) |
| Total ids | 33 |
| Likely | 13 ids (H1, H2, H4, H9, H10, H11, H15, H20, H21, H22, H23, H25, Y1; plus Y2 makes 14) |
| Unsure | 19 ids |
| Under `files/var/local/claude-yolo/` (ccy) | 7 ids (H2, H3, H4, H5, H6, H7, H8) |
| Under `CLAUDE/Plan/Completed/` or `Cancelled/` | H20, H25 |

Correcting the likely count: H1, H2, H4, H9, H10, H11, H15, H20, H21, H22 (at line 91), H23, H25 (at 00132:322), Y1 and Y2 give 14 likely and 19 unsure.

Near-miss groups judged outside: about 45 sites across the list above.