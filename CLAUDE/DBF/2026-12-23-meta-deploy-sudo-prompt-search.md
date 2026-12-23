<!--
The independent search for DBF #707, by the defence-before-fix:independent-searcher agent,
dispatched before any rule existed. The agent had no file-writing tool, so its reply was saved
by the hooks daemon and is committed here verbatim. The project's markdown formatter may reflow
the layout on write; no word is changed. The remediation's reconciliation with this search,
including the one finding it overturns (B1), is in 2026-12-23-meta-deploy-sudo-prompt.md.
-->

# Independent search: a meta-deploy unit reaching its own sudo or BECOME password prompt (issue #707)

Class: a unit the meta-deploy batch runs unattended can, on a host where sudo needs a password, reach an interactive sudo or Ansible BECOME prompt of its own. The batch then asks once per unit instead of once for the run.

I searched from the class description alone. I opened no detector rule or rule directory (`.semgrep/`, `src-go/qa/rules/`). I read no environment/, host_vars, encrypted-secrets or untracked/ path, and I ran no detector or linter. Paths are relative to `<checkout>`. Nothing was run on a host, so every verdict comes from reading code and `git grep`.

Confidence key:

- **C**: confident the hazard is carried on a password-sudo host.
- **U**: unsure (depends on cache state, or no queued unit reaches it today).
- **N**: read and found unable to prompt.

## Forms expected before searching

1. `ansible-playbook --ask-become-pass`, `-K`, `become_ask_pass`.
2. A bare `sudo` or `sudo -v` in a shell unit (it prompts on /dev/tty even with stdin closed).
3. `plan_prime_sudo` called from a unit.
4. A `sudo -k` that voids an earlier priming.
5. Go tools asking through the kit's `sudo.Ready`.
6. Play-level `pause:`, `vars_prompt:`, `pkexec`, `become_method: su`.
7. The batch's own priming, which the queue promises.

## Searches run (`git grep` over tracked files)

- `ask-become-pass|ask_become_pass|-K|plan_prime_sudo|sudo\.Ready|sudo -v|sudo -n|BECOME`
- `sudo|prime|prompt` in `src-go/internal/metadeploy`, `src-go/cmd/meta-deploy` and `scripts/lib/go-tool.bash`
- become, headless, tty and `ansible-playbook` call sites in `run.bash`
- `plan_prime_sudo` over every `CLAUDE/Plan/*/*.bash`, split active versus Completed/Archive/Cancelled
- a loop over every non-archived plan `*.bash` counting bare `sudo <word>`, `sudo -k`, and `ansible-playbook`/`run.bash` uses
- `sudo -k` across plan scripts, `scripts`, `src-go` and `files`
- `vars_prompt|pause:|pkexec|become_method|--ask-pass|ansible_become_pass` over playbooks, tasks, roles, files, helpers and scripts
- `sudo.Ready` and `kit/sudo` over `src-go`
- `sudo|become` in `src-go/internal/vmtest`

Files read in full or around each match:

- `CLAUDE/Plan/meta-deploy.list`, `meta-deploy.bash` and `CLAUDE/AgentNotes.md` (180-195)
- `src-go/internal/metadeploy/batch.go` and `list.go`
- `CLAUDE/Plan/_planlib.inc.bash`
- `run.bash` (runner, single-play mode, `play_batch_run`, headless preflight)
- the vendored kit `sudo/sudo.go`
- the queued plan scripts
- `scripts/make-playbooks-executable.bash` (the play shebang)

## Premise: the batch does no priming

- `batch.go:60-63,116-123` runs every unit with stdin from /dev/null and the env `PLAN_ASSUME_YES=1 RUN_BASH_OFFER_ISSUE=0 RUN_BASH_HEADLESS=0`. Closed stdin stops a read on stdin. It does not stop sudo or Ansible, which open /dev/tty.
- No file in `src-go/internal/metadeploy`, `src-go/cmd/meta-deploy` or `scripts/lib/go-tool.bash` mentions sudo or priming.
- So the "run's one sudo priming" that the queue comments promise exists only as a convention (`AgentNotes.md:180-195`: "prime it once, at the start"). It is not code. Text search found the absence and reading `batch.go` confirmed it.
- `RUN_BASH_HEADLESS=0` keeps every playbook unit on run.bash's attended path.

## Findings

### A. run.bash BECOME prompt (playbook and changed-plays entries)

| #   | file:line                                                                                           | form                                                                                                                             | conf. | found by                                                  |
| --- | --------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- | ----- | --------------------------------------------------------- |
| A1  | run.bash:1987-1991 (`run_playbook_with_issue_option`)                                               | `sudo -k -n true` fails on password sudo, so `ansible-playbook "$playbook" --ask-become-pass` runs. Every play goes through it.  | C     | text, then reading the branch order                       |
| A2  | run.bash:2347 (single-play, non-headless branch)                                                    | Calls A1 for each `playbooks/...yml` entry. The batch's HEADLESS=false takes this branch.                                        | C     | reading (gates at 1287-1317 and 2325-2348)                |
| A3  | run.bash:2094-2110, call at 2107 (`play_batch_run`, from `--changed` at 2165 and `--rerun` at 2283) | Calls A1 once per play, so a `changed-plays` unit prompts once per changed play. `--yes` skips only the "Run them now?" confirm. | C     | reading, plus list.go:173-176 for what changed-plays runs |
| A4  | run.bash:2015-2025 (`run_playbook`, optional plays)                                                 | Same A1 call per optional play.                                                                                                  | C     | reading                                                   |
| A5  | run.bash:3581-3585 (main playbook)                                                                  | `--ask-become-pass`, reached only by the full install, not a batch unit.                                                         | N     | text                                                      |
| A6  | run.bash:1986, 2326-2336, 3579 (headless password file or stdin)                                    | No prompt. The batch never reaches it.                                                                                           | N     | reading                                                   |

### B. Priming voided

| #   | file:line                                                           | form                                                                                                                                                                                                                                   | conf. | found by                                        |
| --- | ------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----- | ----------------------------------------------- |
| B1  | run.bash:1987, 3581                                                 | Each play's `sudo -k -n true` discards the timestamp that any earlier priming left. After the first playbook entry, every later `sudo` and every later `plan_prime_sudo` asks again. One priming therefore cannot cover a mixed batch. | C     | text (`sudo -k`), then the comment at 1973-1979 |
| B2  | CLAUDE/Plan/00137-unattended-server-self-update/acceptance.bash:219 | A deliberate `sudo -k` mid-script. It does not prompt itself, but it drops the cache for later units.                                                                                                                                  | U     | text                                            |
| B3  | not in the repo                                                     | sudo's default timestamp life (5 minutes) lapses the priming during a long unit. I did not confirm it on a host.                                                                                                                       | U     | reasoning only                                  |

### C. `plan_prime_sudo` in a unit slot (51 active scripts)

`_planlib.inc.bash:372-416` runs `sudo -n -v`, then `sudo -n true`. If both fail and a tty opens, it runs `sudo -v` on /dev/tty. `PLAN_ASSUME_YES` is not consulted. It asks again whenever the cache is gone (B1, B3).

The 51 callers, as plan folder and script (the call sits on the line shown):

- 00092 deploy:44
- 00098 deploy:66
- 00104 deploy:54
- 00109 deploy:113
- 00134 deploy:95, triage:78
- 00137 deploy:99
- 00139 deploy:179
- 00143 triage:81
- 00144 deploy:53
- 00148 deploy:52
- 00158 deploy:56
- 00160 deploy:55
- 00161 acceptance:180, deploy:121, triage:147
- 00165 deploy:54
- 00169 deploy:73
- 00171 deploy:63
- 00173 deploy:49
- 00192 acceptance:66, deploy:56, deploy-rclone-cache-status:51, deploy-rclone-tail:51
- 00195 deploy:53
- 00196 deploy:59
- 00201 acceptance-consent:101, acceptance:107, chooser-teams-down:68, chooser-teams-up:81
- 00203 lxc-throwaways-down:61, lxc-throwaways-up:68, triage-hs:69
- 00211 acceptance:306, deploy:125
- 00213 acceptance:100, deploy:56
- 00232 acceptance:153, deploy:50
- 00233 deploy:53
- 00235 deploy:78, old-range-apply:61, old-range:59
- 00249 triage:54
- 00257 lxc-no-autostart-acceptance:55
- 00265 r79-private-names:96
- 00276 look:55
- 00282 remove-v1-acceptance:72, remove-v1:64, triage:61
- 032 deploy:80

All are `.bash` files under `CLAUDE/Plan/<folder>/`. Another 23 callers sit in Completed, Archive and Cancelled folders and are not queueable by folder name today.

- **In the queue:** only `00282-v1-agent-bus-removal/triage.bash:61` (queue line 130). The folder has no deploy.bash, so triage runs once. It is **C** in this queue order, because the playbook entries above it have already dropped the cache (B1). The first caller in a batch would be the intended "one priming", which is U.
- **Folders with both triage and deploy that prime (00134, 00161):** triage runs before and after the deploy, so the entry can ask twice if the cache lapses between them. **U.**
- **Related, not a prompt:** `plan_ansible_playbook` (`_planlib.inc.bash:669-688`) runs `ansible-playbook </dev/null` with no become option. On a password host a become task fails instead of asking. The same holds for 00055 deploy:22, 00062 deploy:43, 00058 deploy:46 and 00054 update:54-58. **N** for this class.

### D. Bare `sudo` (no `-n`) in plan scripts

| #   | file:line                                                                                             | form                                                                                                                                               | conf.       | found by              |
| --- | ----------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- | ----------- | --------------------- |
| D1  | 00055-container-process-watchdog/acceptance.bash:192,194,224,227,429,440,446,463,480,520,522,569      | Bare `sudo lxc-*` and `sudo cat`. `have_lxc` (263) first requires `sudo -n id`, but later calls can ask if the cache lapses. No `plan_prime_sudo`. | U           | text, reading 255-270 |
| D2  | 00235-podman-images-cleaned-up-automatically/old-range-steps.bash:18,28                               | `sudo "$1" old-range scan/reown`. The sourcing scripts prime first (C), so it asks only on a lapse.                                                | U           | text, reading         |
| D3  | 00246-agent-bus-v2-landing-and-cross-network/x30-lab.bash:471                                         | `sudo cat` in a lab leg with no priming.                                                                                                           | U           | text                  |
| D4  | 00201-ccy-teams-…/acceptance-consent.bash:101 (prompt text at `_acceptance-consent.inc.bash:382,418`) | By design waits for a person to type sudo's password in a tmux pane, and exits 2 if nobody does. Nothing stops it being queued.                    | C if queued | text, reading         |
| D5  | 00073 acceptance:81,109; 00063 acceptance:34; 00268 repro-guest:81,83                                 | `sudo -u` drop-user sandboxes and guest-only installs.                                                                                             | N           | text, reading         |
| D6  | Cancelled/00066-…/triage.bash:176-401                                                                 | Many bare `sudo`, but in a Cancelled folder.                                                                                                       | N           | text                  |

### E. Go tools asking through the kit's `sudo.Ready`

The kit's `Ready` runs `sudo -n -v`, then `sudo -n true`, then `sudo -v` with the tty. None of these is run by a queued unit. The plays only build and install them.

| #   | file:line                                 | tool                                                 | conf. |
| --- | ----------------------------------------- | ---------------------------------------------------- | ----- |
| E1  | src-go/internal/consumer/app.go:414       | consumer-install                                     | U     |
| E2  | src-go/internal/ftpcamera/app.go:292      | ftp-camera                                           | U     |
| E3  | src-go/internal/reclaim/actions.go:312    | reclaim                                              | U     |
| E4  | src-go/internal/sysupdate/sysupdate.go:62 | update-only (`sudo.New` only, no `Ready` call found) | N     |

Reached by text search (`sudo.Ready`, `kit/sudo`). Whether a queued unit reaches them came from reading each command's entry point and each queued unit's body.

### F. Read and ruled out

- `play_preflight` and `checkout_gate` (run.bash:2063-2090) call no sudo.
- The `_sudo` uses (run.bash:1377, 2618-2764, 3943-3950) belong to the full install and consumer path only.
- Plays have no `vars_prompt`, `pkexec`, `become_method`, `--ask-pass` or `ansible_become_pass`. Bare `sudo` text in plays is message text or sits in a become task. One to confirm: `playbooks/imports/optional/experimental/play-virtualbox-windows-vm-setup.yml:52` (experimental, not queued).
- vmtest's sudo strings run in the guest, where sudo is NOPASSWD. `src-go/internal/vmtest/consumer.go:40` refuses a `[sudo] password for` prompt. I found no host-side sudo.
- The queued 00117 and 00242 vmtest scripts call no host sudo.

## Queue entries that promise "no prompt beyond the run's (one) sudo priming"

Line numbers are in `meta-deploy.list`.

- **Playbook entries (21), each C, one prompt each through A1:**
  - 65 play-claude-yolo
  - 70 play-claude-code-consumer
  - 95 play-podman
  - 100 play-podfreeze
  - 105 play-lxcfreeze
  - 139 play-clean-paste
  - 151 play-teamchat-element (`--tags teamchat-lightning`, guarded)
  - 163 play-teamchat-element (guarded)
  - 182 play-teamchat (`--tags admin,member`)
  - 194 play-teamchat (`--tags teams`, guarded)
  - 236 play-basic-configs
  - 241 play-git-configure-and-tools
  - 246 play-github-cli-multi
  - 251 play-lxc-install-config
  - 256 play-prevent-ssh-suspend
  - 262 play-advanced-kernel-management
  - 272 play-vm-test-lab
  - 305 play-nvidia-boot-image
  - 316 play-systemd-user-tweaks (`--tags disk-alert`)
  - 377 play-btrfs-maintenance
  - 387 play-speech-to-text
- **Changed-plays entry (1), C:** 396 `changed-plays-containerwatch-coverage`. It prompts once per changed play (A3).
- **Plan-folder entry (1), C:** 130 `00282-v1-agent-bus-removal`, via `triage.bash:61`.
- **Named script (1), N:** 363 `00270-go-repo-split/lxc-podman-proof.bash`.
  - Its header (line 15) says "meta-deploy.bash primes sudo", but nothing does (see Premise).
  - It uses only `sudo -n` (lines 44-139), so it fails on a lapsed cache and does not prompt.
- **"No prompt" with no sudo promise, N:** named scripts 339, 346, 351 and 357 (00117 and 00242 vmtest). I found no host sudo in them.
- **Read-only or no-sudo entries, N:** 117 (00270 `acceptance-43.bash`), 171 (00254 `acceptance.bash`), 286 (00286 triage), and 322 and 329 (00276). I found no sudo call in any of them.
- **Playbook entries with no promise comment:** 203 play-git-hooks-security and 333 play-rclone. Both are **C** by form, because they take the same A1 path.

## Counts

- **A, run.bash BECOME prompt:** 4 sites (A1-A4, C). They are reached by 21 playbook entries, 1 changed-plays entry, and the 2 unpromised playbook entries (203, 333) in the queue. A5 and A6 are N.
- **B, priming voided:** 1 C, 2 U.
- **C, `plan_prime_sudo` in a unit slot:** 51 active scripts, 1 in the queue.
- **D, bare sudo:** 1 C if queued (D4), 3 U (D1-D3), 2 N.
- **E, Go `sudo.Ready`:** 3 U, 1 N.
- **Queue entries promising the priming:** 24 (21 playbook, 1 changed-plays, 1 plan folder, 1 named script).

## What each technique found that the other could not

**Text search only**

- The whole populations: 51 active and 23 archived `plan_prime_sudo` callers, the `sudo -k` sites, the `sudo.Ready` sites, and every bare `sudo` in plan scripts. Reading the queue's units alone could not have found these.
- That nothing in the metadeploy package or `go-tool.bash` mentions sudo. Text search gave the absence, and reading `batch.go` confirmed it.
- Which queue entries make the promise, by line number.

**Reading only**

- That A1 prompts at all. `--ask-become-pass` sits in a runner that looks fine. Only the branch order (headless branches first, then the `sudo -k -n true` probe) together with the batch's `RUN_BASH_HEADLESS=0` shows the prompt branch is the one taken.
- That `sudo -k` in the probe discards the priming (B1). The comment at `run.bash:1973-1979` says so, and no text pattern for "prompt" finds it.
- That `play_batch_run` repeats A1 per play, so one `changed-plays` unit prompts N times.
- That closed stdin does not stop these prompts, because sudo and Ansible open /dev/tty (`_plan_tty_openable`, the kit's `OpenTTY` comment, AgentNotes).
- That `plan_ansible_playbook` passes no become option, so it fails instead of prompting.
- That `lxc-podman-proof.bash` relies on a priming that does not exist.
- That E4 has no `Ready` call, and that vmtest's sudo is guest-only and NOPASSWD.

**Checked by neither**

- Any live behaviour, since no host run was made.
- The 5-minute sudo timestamp default on a given host (B3).
- That Ansible's getpass reads /dev/tty when stdin is /dev/null. I took that from Ansible's documented behaviour and AgentNotes, and did not run it.
