I found 8 instances: 3 likely and 5 unsure. The rest of the tracked Ansible YAML is already guarded by the idioms the sound-list allows. I only read the checkout and ran only `git grep`, `awk` and `cut`. I opened nothing under the KEEP OUT list and ran no git history or diff. I can't write files, so the full list is in this message. It was not committed to `.dbf/reports/`.

Note for the coordinator: the report path is outside what I could write. Please save this message there.

## Findings

**F1 (likely) `tasks/secure-boot-mok-password.yml:20-26` (probe) with its consumers.**
- Probe: `mokutil --sb-state` with `failed_when: false`. The exit status is never read.
- Read: every consumer tests only `'SecureBoot enabled' in secure_boot_state.stdout`. Any failure leaves stdout empty, so the result is read as "Secure Boot is off".
- Consumers that skip on that answer:
  - `tasks/secure-boot-mok-password.yml:44` (skips the MOK password prompt)
  - `play-nvidia.yml:271, 296, 305, 327, 351`
  - `play-displaylink.yml:177, 199, 223, 244`
  - `play-displaylink.yml:455-462` branch on `'SecureBoot disabled'`
- Shared failure: a broken mokutil, a missing or stale binary, or "EFI variables are not supported" all end the same way. The result is an unsigned driver with no error. The nvidia comment at line 280 already names this hazard for a different trigger.
- Technique: text search found the probe. Reading the consumers found the stdout-only read.

**F2 (likely) `play-remote-desktop-toggle.yml:126-150`.**
- Probe: `gnome-extensions list --enabled | grep -q "<name>"` as a shell task with `failed_when: false`. There is no `pipefail`, so the status is grep's.
- Read: `when: extension_enabled.rc == 0` gates the disable and the 2 s unload wait. Any non-zero status means "not enabled" and the force-reload is skipped.
- Shared failure: a missing or broken `gnome-extensions` (no session bus, no shell) gives an empty pipe and grep rc 1, the same as "not enabled".
- Technique: text search found the probe. Reading found that the pipeline hides the first command's status.

**F3 (likely) `play-speech-to-text.yml:967-1022`.**
- Same probe as F2. `extension_enabled.rc == 0 and extension_files_changed` gates the disable, reload and enable tasks at lines 1008, 1015 and 1022.
- Same shared failure as F2: the pipeline status is grep's. A reload needed after a file change is skipped silently.
- Technique: text search plus reading, as F2.

**F4 (unsure) `play-python.yml:230-258`.**
- Probe: `{ruff,semgrep} --version`, looped, with `failed_when: false`.
- Read: `item.rc != 0 or version not in stdout` runs `pipx state: absent`, then installs fresh.
- Shared failure: the comment says "absence is normal", but a broken venv or a python error also gives non-zero. The branch taken is remove and reinstall, a repair in the safe direction.

**F5 (unsure) `play-python.yml:282-288, 327-333, 371-377` (shellcheck, golangci-lint, gitleaks).**
- Probe: `<tool> --version` with `failed_when: false`.
- Read: `rc != 0 or version differs` triggers the download, unpack and overwrite of a `/usr/local/bin` binary.
- Same shared-failure reasoning as F4, and the branch is again a pinned reinstall.

**F6 (unsure) `play-github-cli-multi.yml:535-548`.**
- Probe: `set -e` without `pipefail`, then `gh api user/keys --jq … | while … ssh-keygen -lf -`.
- Read: a failure of `gh api` leaves `installed_fps` empty, so grep finds nothing and the task prints `MISSING:`. Line 568 then runs `gh ssh-key add` for it.
- Shared failure: a network or auth failure and a truly absent key give the same output. In practice the add fails loudly or reports a duplicate, so the damage is low.
- Technique: reading only. There is no `failed_when` and no `.rc` to text-search for.

**F7 (unsure) `play-github-cli-multi.yml:1485` (generated shell in the `git()` wrapper written into the user's dotfiles).**
- Probe: `if ! detected_alias=$(_git-account-helper detect 2>/dev/null); then detected_alias=""`.
- Read: any non-zero exit means "no account routing needed", so plain `git` runs. The comment says non-zero is the normal no-match case.
- Shared failure: a crash or a missing helper also gives non-zero, and the command runs under the wrong account. Related: `:1307` prints "Not connected" for any failure of `ssh | grep` (display only), and `:1532` falls back to `init.defaultBranch` when `ls-remote` fails.
- Technique: reading only. The text is in an embedded heredoc.

**F8 (unsure) `play-markless.yml:41`.**
- Probe: `markless --version 2>/dev/null | grep -Po '[0-9.]+' || echo ''`.
- Read: a failure of the existing binary gives an empty version, read as "differs", and the play reinstalls over it.
- Same shared-failure reasoning as F4. It is a repair, not a skip. Text search found it through the `|| echo` shape.

## Near-misses judged outside

**Accepts only the documented "no" (rc 1 plus matching text), or fails the play:**
- `rpm -q` / `dnf info` probes with failure on other shapes: `play-cli-tools.yml:285`, `play-cloudflare-warp.yml:112`, `play-photography.yml:70, 192, 366`, `play-AB-dnf-upgrade.yml:136-144`, `play-displaylink.yml:272`.
- `grep` rc [0,1]: `play-nvm-install.yml:56`, `play-docker-overlay2-migration.yml:106`.
- Other rc [0,1] or [0,3] probes: `play-self-update.yml:697` (`git config --get-all`), `play-unifi-controller.yml:312`, `play-nordvpn-openvpn.yml:173-197`, `play-lxc-install-config.yml:123` (`systemctl is-active` rc [0,3]), `play-nvidia.yml:402`, `tasks/podman-store-busy-guard.yml:21`.
- `play-AB-dnf-upgrade.yml:221` (`grep … || test $? -eq 1` under `pipefail`), `play-gnome-shell-extensions.yml:77`, `play-github-cli-multi.yml:208`.
- Podman container probes that fail on anything but "no such container": `play-unifi-controller.yml:154, 595`, `play-unifi-firmware.yml:48`, `play-podman.yml:93`.

**Probes with `failed_when: false` whose registered result is explicitly checked and fails the play:**
- `play-cli-tools.yml:401`, `play-ddev.yml:21`, `play-docker.yml:36`, `play-ftp-camera.yml` (172, 198, 219, 389, 515)
- `play-claude-yolo.yml` (178, 194, 213, 233, 771, 939, 1453, 1471), `play-git-configure-and-tools.yml` (109, 302), `play-git-hooks-security.yml` (130, 161)
- `play-github-cli-multi.yml` (364, 400, 624, including the rc [0,1,124,255] guard), `play-host-health-login-report.yml:238`, `play-self-update.yml` (319, 975)
- `play-speech-to-text.yml:789`, `play-qobuz.yml:364`, `play-teamchat.yml:277`, `play-nvidia.yml` (332), `play-displaylink.yml` (204)
- `play-unifi-controller.yml` (550, 641, 690, 720), `play-unifi-firmware.yml` (103, 127, 156)
- `play-suspend-and-lid-policy.yml:207`, `tasks/flatpak-install.yml`, `tasks/save-secret.yml`, `tasks/nvidia-boot-image.yml` (215, 274)
- `tasks/element-team-ca.yml`, `tasks/lightning-team-ca.yml`, `play-docker-overlay2-migration.yml:317-333`
- `rescue:` blocks in `play-nordvpn-openvpn.yml`, `play-qobuz.yml`, `play-rclone.yml`, `play-self-update.yml` (three), `play-claude-yolo.yml:1327` and `tasks/nvidia-boot-image.yml:298` re-fail with the reason.

**Not an exit-status answer (advisory, a module, or unconsumed):**
- `play-photography.yml:244, 321` and `play-displaylink.yml:76`: GitHub version `uri` checks, skipped via `is succeeded`. They only gate an update warning.
- `play-lxc-install-config.yml:531`: `lxc-checkconfig` is informational.
- `play-cloudflare-warp.yml:81, 89`: best-effort cleanup that only sets `changed_when`.
- `play-fast-file-manager.yml:223`, `play-speech-to-text.yml:87`, `play-ftp-camera.yml` (143, 352, 694): module `failed_when: false` on service or SELinux modules, no probe read.
- `play-qobuz.yml:346`: the "unknown" version label in a generated status function (display only).
- `tasks/nvidia-boot-image.yml:75`: `|| echo NONE`, refused by an assert.
- `play-nvidia.yml:79-94`: `update-only --boot-floor` shares rc 1 between "under the floor" and "cannot judge". It holds the kernel back, the safe direction, so it is borderline but not counted.
- `play-github-cli-multi.yml:588`: the `if ! helper strip; then ssh-keygen -p …` fallback, a similar shape worth a glance.
- `play-unifi-controller.yml:429`: `podman compose ps -q 2>/dev/null | wc -l` read as "not running", which leads only to `up -d`.
- `play-nvidia.yml:299` and `play-displaylink.yml:171`: `mokutil --test-key`, read through `'is not enrolled' in stdout`. A failure skips enrolment, but these are only reachable after F1's Secure Boot gate, so they are folded into F1's hazard.
- `CLAUDE/Plan/00062-disk-reclaim-tui/{podman-store-repair,repair-pass}.yml`: `podman info` rc != 0 is read as "wedged". Deletion is keyed on layer ids that podman names in stderr, so it is guarded by text. The unconditional temp-dir removal is not gated on the probe.

`roles/` and `vars/` hold no probes: 13 non-vendor files, with no `register`, `failed_when` or `ignore_errors`. There is no `ignore_errors` and no `ignore_unreachable` anywhere in scope.

## What each technique found

**Text search alone found:**
- Every `failed_when: false` site, about 87 lines.
- Every `.rc` and `failed_when` read.
- The `|| echo` and `2>/dev/null` sites (F8, and leads to F7).
- The `rescue:` blocks.
- The `secure_boot_state` consumers across plays.
- All 87 `failed_when: false` / `ignore_errors` lines lay in `playbooks/` and `tasks/`.

**Reading found what text search could not:**
- F1: the failure is read through `stdout`, with no `.rc` at all.
- F2 and F3: the pipeline without `pipefail` makes `.rc` grep's.
- F6: a pipeline under `set -e` with no `failed_when` or `.rc` to match.
- F7: shell inside a heredoc.
- Whether each `rc != 0` probe was sound depended on the registered result's consumers. Several, such as `play-docker.yml:36`, `play-suspend-and-lid-policy.yml:207` and `play-git-configure-and-tools.yml:109`, looked unsafe but are guarded by a later `fail`.

**Text search could not check:** whether `failed_when: false` plus a later assert is exhaustive, and whether the `rc not in […]` sets match the program's real "no" codes. I took those codes from the in-file comments and my knowledge of the tools, and did not run them.