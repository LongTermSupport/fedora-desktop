# Independent search: a wrapped probe's exit read as absence (#719 part 2)

The `defence-before-fix:independent-searcher` agent ran this search on 2026-12-22, against F44
c805b4dca, before any rule for the class existed. The agent could not write this file itself:
its agent type has no Write tool, and the hook R-ANSIBLE-DIRECT-SYSTEM-CHANGE refused its Bash
heredoc because the text names tools. Its final reply was saved by the daemon, and the
coordinator copied it here unchanged in content, the agent's notes on that refusal excepted.

**Class searched.** In first-party Go (`src-go/`, excluding `src-go/vendor/` and test fixtures),
a probe whose answer is read from its exit status alone, where a non-zero status is taken as the
negative answer ("absent", "not installed", "not running", "skipping"), although the command that
carries the probe can fail for its own reasons with the same status.

**Finding count: 8**, plus about 20 near-misses judged outside the class.

## Independence

- **Rules directory:** the agent did not open `src-go/qa/rules/`, `.semgrep/` or any file under
  `CLAUDE/DBF/`. One absence-word grep over `qa/` did not exclude `qa/rules`, so it printed single
  lines from `qa/rules/foldabsence.go` and `qa/rules/tmuxgone.go`. The agent did not open or use
  them.
- **Scratch file:** the agent wrote one scratch file under `untracked/` and deleted it.

## Findings, all under `src-go/`

1. `internal/sysupdate/sysupdate.go:235-238`, `userTool`, high confidence. The probe is
   `command -v` through `sudo -u -H bash -lc`. Any non-zero prints "not installed, skipping".
   Sudo's own exit 1 and a failing login profile land there too. This is the originating instance.
2. `internal/ftpcamera/teardown.go:105-110`, `firewallHas`, high confidence. The probe is
   `firewall-cmd --query-*` through `sudo -n`. Exit 1 other than the password case means "absent",
   so `closeFirewall` skips the `--remove-*` step. A sudo refusal or command-not-found also exits
   1, so teardown can leave the ftp service or passive ports open and report success.
3. `internal/sysupdate/sysupdate.go:250-263`, `akmodsBuilding`, unsure. The probe is `pgrep`, and
   any non-zero reads as "no build running". Exits 2 and 3 are also non-zero. A unit-state check
   follows, which softens it.
4. `internal/ftpcamera/remote.go:110-116`, `findMount`, unsure. The probe is `findmnt`, and exit 1
   reads as "no mount". Exit 1 is findmnt's generic failure code. The harm is a misleading hint.
5. `internal/rclonerc/mounts.go:30-33`, `Mounts`, unsure. The probe is `findmnt`, and exit 1 with
   empty stdout returns "no mounts". A findmnt failure also gives exit 1 with empty stdout.
6. `internal/lightning/watch/tripwire.go:545-554`, unsure. The probe is `flatpak info <app>.Debug`.
   Any error other than "cannot run" prints "not installed, so the backtrace has no symbols". This
   is a bare `err != nil`, not an exit-code check. It only changes the wording in a crash evidence
   file.
7. `qa/changed/ahead.go:36-42`, unsure. The probe is `git rev-parse --verify --quiet`. Any non-zero
   (1 for missing, 128 for fatal) is read as "line absent on origin" and skipped.
8. `qa/privatenames/publicrepos.go:108-118`, unsure. The probe is `git remote get-url origin`. Any
   non-zero (2 or 128) leaves the owner empty, so the public-names refresh is skipped and the gate
   runs on a stale list.

## Near-misses judged outside the class

- **`exec.LookPath` sites:** those passing a bare program name are not in the class.
- **Exact-code probes:** `getent` exit 2, `podman exists` exit 1, `test -r` over ssh exit 1, the
  `git rev-parse` and `merge-base` probes with an exact code and empty output, and `fwupdmgr` and
  `dnf needs-restarting` are matched exactly.
- **Text-guarded probes:** tmux (`goneAnswer`), `chatclientinfo`, `nvidiastatus` `rpm -q`, and the
  `engine` image inspect also require a stderr phrase.
- **Reported as a failure:** `findmnt --target`, the `reclaim` "skipping" with the error text, and
  `wsitoken` exit 1 (JSON validated afterwards) report a failure, not absence.
- **Vendored:** the kit's `UnitActive` and `UnitState` read any `ExitError` as inactive. Several
  first-party callers depend on that, but the code is vendored, so it is not counted.

## Technique comparison

- **Text search only:** the qa-module sites (7, and the `.Code` comparisons) and the `findmnt`
  constants (4, 5) turned up from scanning every `ExitedNonZero` and `.Code` comparison.
- **Reading only:**
  - Site 2: the carrier is hidden behind `rootCapture`, so the vendored `sudo` wrapper had to be
    read to see that it shares exit 1.
  - Site 6: the fold is a bare `err != nil`.
  - Site 8: the fold is `err == nil && Code == 0`, with no absence word nearby.
  - The vendored `UnitActive` fold also needed the dependency to be read.
- **Saturation:** after the call-site sweep of every runner, `Capture` and `Sudo.*` caller, the last
  several packages read produced nothing new.

## 2026-12-22, second search: bash, Python and Ansible YAML

Run by the practitioner after the conformance review (finding 1) said the first search covered Go
only. It is not independent of the Go rule, which existed by then, but no rule for these
languages existed, and the search did not open `.semgrep/` or `src-go/qa/ansible/`. The
independent-searcher agent could not be dispatched from a sub-agent seat (the Agent tool is
refused there).

**Class searched**, as the report names it, in every language: a probe whose answer is read from
its exit status alone, any non-zero (or a code the carrier shares) taken as the negative answer,
although the probe or its carrier can fail for its own reasons with the same status; and the bare
form, any failure of the command read as the negative answer.

**Scope:** what git publishes, minus `.claude/`, `untracked/`, `node_modules/`, `src-go/vendor/`,
`roles/vendor/`, `CLAUDE/core/` and `.semgrep/`. 128 Ansible files (`playbooks/`, `tasks/`,
`roles/`, `vars/`, `CLAUDE/Plan/**/*.yml`; no other published YAML registers a result), 601 shell
files by name or shebang (73 tests, 344 under `CLAUDE/Plan/`, 32 under ccy's deployed bash), 423
Python files outside the finished and cancelled plans.

**Triage applied:** a check that accepts only the program's documented "no" code (grep's 1,
`rc == 1`, `rc not in [0, 1]`) is sound; `!= 0`, `> 0`, `is failed`, `if !`, `|| echo NONE` and a
success test whose else is the negative answer are the hazard when the program or its carrier
has another non-zero exit. A builtin run directly (`command -v`, `test`) is outside.

### Findings inside the class

Ansible (a probe with `failed_when: false`):

- A1 `play-cli-tools.yml:278-295` `rpm -q ncompress`: any non-zero is "not installed", the
  conflict preflight passes. rpm also exits 1 for its own errors.
- A2 `play-cloudflare-warp.yml:105-150` `rpm -q cloudflare-warp`: any non-zero skips the removal.
- A3 `play-photography.yml:61-79` `rpm -q --queryformat` darktable: non-zero skips removing the
  locally built RPMs.
- A4 `play-photography.yml:350-373` `dnf info python3-rawpy`: any non-zero is "not in the repos",
  the pip fallback runs (dnf exits 1 for a metadata failure too).
- A5 `play-nordvpn-openvpn.yml:166-194` `systemctl is-active firewalld`: any non-zero is "no
  firewall", the OpenVPN rule is skipped.
- A6 `play-network-wait-tuning.yml:93-114` `systemctl is-failed`: any non-zero is "healthy",
  reset-failed is skipped.
- A7 `play-nvm-install.yml:52-71` `grep -q NVM_DIR ~/.bashrc`, `when: rc != 0`: grep's 2 (an
  unreadable or missing file) is "not configured" (the reviewer's example).
- A8 `play-github-cli-multi.yml:200-216` `gh auth status`: any non-zero ends the play as "not
  authenticated" (gh exits 1 for a network or token failure too).
- A9 `play-github-cli-multi.yml:235-249` `gh auth status | grep -q <login> && echo authenticated || echo needs_auth`: a gh that cannot run reports every account "Needs authentication".
- A10 `play-qobuz.yml:357-415` `hifi-rs api search`: any non-zero sends the owner to configure
  credentials (a network failure included); the verify after it stops a wrong run.
- A11 `play-docker-overlay2-migration.yml` (experimental): `grep -q overlay /proc/modules`
  (100-112), `systemctl --user is-active docker.socket` (120-132), `docker info` read as
  "not_running" (143-154), `docker images -q` and `docker ps -aq` counted as none on failure
  (168-190, the counts shown before the data is deleted), `docker stop ... || note "already stopped"` (265-270), `is-active` for the stops' changed state (279-297).
- A12 `play-nvidia.yml:422-427` and `nvidia_kmod_poll` (380-420): `modinfo ... || echo NONE`
  reports a modinfo that could not run as no module; the poll's own failure is read as the
  timeout.
- A13 `play-lastpass.yml:224` (generated bash) `lpass status | grep || echo "Not logged in"`.
- A14 `play-git-configure-and-tools.yml:252-262` (generated bashrc) `if ! ssh-add -l`: exit 1
  (an agent with no keys) is read as no working agent.

Shell:

- S1 `files/usr/local/bin/shutdown-with-update:328-329` `sudo -u ... bash -lc "command -v X"`:
  any non-zero is "not installed, skipping" (the bash twin of the originating Go instance).
- S2 `files/usr/local/bin/shutdown-with-update:341` `pgrep -f akmods`: pgrep's 2 and 3 are "not
  building" (the twin of Go finding 3).
- S3 `files/usr/local/sbin/agent-bus-install:871-872` team removal: a failing `is-enabled --quiet` or an empty `$(unit_state)` is "not enabled, not active", and `disable --now` is
  skipped.
- S4 `files/var/local/docker-in-lxc:216` `is-active --quiet lxc` and `:261` `ip link show lxcbr0`: a failure is reported as "not running" and "does not exist".
- S5 `scripts/check-displaylink-status.sh:76` `rpm -qa | grep` and `:122` `lsmod | grep`: a
  failing rpm or lsmod reports "Not installed" and "evdi not loaded".
- S6 `files/home/bashrc-includes/usb-audio-fix.bash:32` `lsmod | grep -q`: the module reload is
  skipped when lsmod fails.
- S7 `files/usr/local/bin/debug-pipewire.bash:32` `pgrep -f hifi-rs`: pgrep's error prints "not
  running".
- S8 `fedora-install/setup-netinstall-boot.bash`: `mountpoint -q` (exit 1 is its error, 32 is "not
  a mountpoint") read as not mounted at 476, 511 and 587, and `pgrep -q jbd2/...` at 542, 554, 576.
- S9 `files/var/local/claude-yolo/lib/docker-health.bash:59-60, 369` `pgrep -f`: pgrep's error is
  "no attached run process" (a zombie or `orphan?`). ccy's deployed bash.
- S10 tests whose expected value is "no" read from a grep of a file that may be missing (grep's
  2 is "no", so the check passes on a file never written): `scripts/test-run-bash-config-repo.bash:195`,
  `scripts/test-run-bash-ssh-agent-start.bash:104` (the file is removed just before) and `:109`,
  `scripts/test-ccy-container-version-hook.bash:569-570`; and
  `scripts/test-self-update-cycle.bash:484-485`, where a `cat` that fails leaves the text empty.
- S11 plan scripts: `CLAUDE/Plan/00232-.../acceptance-checks.bash:144, 301-302` and
  `triage-enforce-probes.bash:101`, `00235-.../check-prune.bash:69` (`podman ... exists`, whose
  125 is "absent"), `00246-.../x30-guest.bash:62` (`nmcli | grep -qx`), `00161-.../_acceptance-u23.inc.bash:120`
  (`getent passwd`), `00270-.../lxc-podman-proof.bash:67` (`pgrep`).

Python:

- P1 `helpers/github_scopes/cli.py:41-48` any failure of `gh auth token` is `SCOPES-NOT-AUTHENTICATED`.
- P2 `helpers/agent_bus/checkout.py:494-504` any non-zero `ip addr show dev <bus>` raises
  "<bus> is absent" (an error, but the reason it names is a guess).
- P3 `helpers/pingbus/cli.py:571-587` any failure of `git rev-parse @{upstream}` or `git remote get-url origin` (a git that cannot run included) is "no upstream", and the ping names the
  default branch.
- P4 `files/usr/local/bin/_fd-manage-kernel-versions.py:178-189` a failing `dnf versionlock list` is "not locked" (an unlock is then skipped as "Already unlocked"); `:376-384` prints "(no
  kernel locks)"; `:140-149` a failing rpm query is no kernels, and management is skipped as
  "Only 0 kernel(s) installed".
- P5 `files/home/.local/lib/clean-paste/register-shortcut.py:82-86, 136-139` a failing
  `gsettings get` is an empty value, so a slot running the helper can be passed over for a new one.
- P6 `CLAUDE/Plan/00161-.../triage_probe.py:815` `podman image exists` 125 reported "absent".

Finished and cancelled plans, listed apart: `CLAUDE/Plan/Cancelled/00066-.../triage.bash:241`
(`is-active --quiet vsftpd`).

### Near-misses judged outside

- A non-zero that fails the task (`ansible.builtin.fail` or `assert` on it, `failed_when: rc != 0`):
  about 40 sites (ddev, play-docker's D-Bus probe, ccy's engine checks, ftp-camera, unifi, the
  speech-to-text readbacks, every `failed_when: X.rc != 0 or ...`).
- A non-zero guarded by text the carrier cannot print: `play-AB-dnf-upgrade.yml`'s kernel-modules
  probe, displaylink's `rpm -qf` owner check, the unifi inspect probes, git's signing-key probe.
- Best-effort cleanup whose result only sets its own `changed_when` (warp-cli disconnect and
  deregister): no other task reads it.
- A probe whose every failure leads to installing or rebuilding what it probed, which fails
  loudly itself: play-python's `--version` probes (each `rc != 0 or <version> not in stdout`),
  play-markless's version, agent-bus-install's `rpm -q --quiet` and `is-enabled` before enabling,
  play-git's `rpm -q --whatprovides` before `dnf install`.
- `gnome-extensions list` probes before a reload (play-speech-to-text, play-remote-desktop-toggle,
  `helpers/gnome/verify_extension.py`): `list` takes no UUID, so it fails only when no shell
  answers, and with no shell there is nothing to reload (the helper's documented reading, Plans
  00110 and 00112).
- `helpers/displaylink_recovery/run_recovery.py`: an unreadable session list is read as locked
  (the repaint is blocked), and the message is always printed and journalled.
- `ssh -T ... | grep || echo "Not connected"`: a failed ssh is the "not connected" it reports.
- Plan 00062's store-repair probes: the question is whether `podman info` loads the store, so its
  failure is the answer.
- Tests whose expected value is "yes" (about 30 `&& echo yes || echo no` captures): a grep error
  gives "no" and fails the check. A grep of a here-string cannot exit 2.
- `CLAUDE/Plan/mkplan.bash` is daemon-owned.

### Technique comparison

- **Text search only:** the shell probe forms (`if ! pgrep`, `mountpoint -q`, `|| echo NONE`,
  the test captures), and the `rc != 0` and `rc == 0` conditions across every play.
- **Reading only:** every probe register followed to each use (a script listing each `failed_when: false` or `ignore_errors` task's register and every line naming it), which found the success
  tests whose else is the negative answer (A1-A6, no `!= 0` anywhere), the docker data counts
  shown before deletion (A11), the unlock skipped by `is_kernel_locked` (P4) and the ssh-agent
  exit 1 (A14).
- **Saturation:** every soft probe of the 128 Ansible files was followed; for shell and Python the
  last plan folders and helpers read gave nothing new.

**Counts:** Ansible 14 findings (A11 holds six probes), shell 11 (S8 holds six sites, S10 five
tests, S11 seven plan sites), Python 6.
