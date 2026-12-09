# Plan 026: Repository Spring Cleaning (Non-CCY)

**Status**: In Progress
**Created**: 2026-04-03
**Type**: Refactoring / Cleanup
**Priority**: Medium
**Related**: Plan 025 (CCY spring cleaning — separate, in-progress)

## Overview

The full repository (excluding CCY files covered by Plan 025) has accumulated technical debt across bash scripts, Ansible playbooks, and repo structure. A comprehensive audit identified 18 bash script issues, 19 Ansible playbook issues (one finding was a false alarm), and minor repo structure problems (orphaned documentation).

The most notable findings are: 7 playbooks with duplicate shebangs, 3 playbooks piping curl to bash, 2 status scripts missing `set -e`, and tracked backup directories that should have been gitignored.

This plan addresses all findings systematically, ordered by impact and risk. Each phase is self-contained and independently committable.

## Goals

- Remove tracked backup files and orphaned documentation from git
- Fix all high-severity bash script issues (missing `set -e`, dead code)
- Fix all high-severity Ansible issues (duplicate shebangs, curl-to-bash, `state: latest`)
- ~~Address personal information exposure in `localhost.yml`~~ — false alarm, file not tracked
- Fix medium-severity issues where practical
- Maintain identical runtime behaviour throughout

## Non-Goals

- CCY files (covered by Plan 025)
- Adding new features or changing UX
- Rewriting playbooks from scratch
- Fixing low-severity cosmetic issues unless in files already being edited
- Modifying `entrypoint.sh` patterns (different execution context)

## Context & Background

The repository consists of:

| Area                   | Files       | Role                                      |
| ---------------------- | ----------- | ----------------------------------------- |
| Bash scripts (non-CCY) | ~15         | QA scripts, status checks, profile tweaks |
| Ansible playbooks      | ~50         | System configuration and deployment       |
| Environment/vars       | ~5          | Inventory, host vars, version vars        |
| Repo structure         | 278 tracked | Project files, docs, plans                |

Key finding: The QA scripts (`qa-*.bash`, `run.bash`) are clean — all shellcheck passes. Issues are concentrated in status scripts (`nvidia-status.bash`, `check-displaylink-status.sh`), profile scripts (`zz_lts-fedora-desktop.bash`), and several playbooks.

## Tasks

### Phase 1: Repo Structure Cleanup

Lowest risk — removing tracked backups and reorganising orphaned files.

- [x] ~~**1.1: Remove tracked backup directories from git**~~ — FALSE ALARM

  - Backup files exist on disk but are already gitignored by `.claude/*.bak` rule
  - They were never tracked in git. Research agent incorrectly assumed they were committed.

- [x] ✅ **1.2: Remove orphaned documentation**

  - [x] ✅ Deleted `CCY-EXTRACTION-PLAN.md` from repo root (never executed, outdated)

- [x] ✅ **1.3: Fix plan directory organisation**

  - [x] ✅ Verified Plan 012 is at `012-fix-plugin-handlers/` and correctly listed as "Cancelled" in README — no fix needed

- [x] ✅ **1.4: Verify and commit Phase 1**

  - [x] ✅ QA passed
  - [x] ✅ Committed

### ~~Phase 2: Security — Personal Information Review~~ — CANCELLED

`localhost.yml` is NOT tracked in git — false alarm from the research agent. No action needed.

### Phase 3: Bash Script Fixes

Fix issues in non-CCY bash scripts. All changes are to deployed files — require Ansible deployment on host.

- [ ] ⬜ **3.1: Add `set -e` to status scripts**

  - [x] ✅ `scripts/nvidia-status.bash` — already `set -euo pipefail` (and ported to Go, `src-go/cmd/nvidia-status`)
  - [ ] ⬜ `scripts/check-displaylink-status.sh` — add `set -e` after shebang (still missing on F44, checked 2026-12-09). **Decision for the owner, not done:** the script is a status reporter whose probes are meant to find nothing (`rpm -qa | grep`, `lsmod | grep`, `pgrep`, `dkms status | grep evdi`), and `set -e` would end it at the first absent component instead of reporting it. Doing this item means rewriting each probe as an explicit exit-code check (as its `systemctl is-active` lines already are, with `FAIL-FAST-OK`), a rewrite, not a one-line add. Better as a Go port or a rewrite when the script is next reworked.
  - [ ] ⬜ Verify scripts still work with fail-fast (some status checks may need `if/else` refactoring)

- [x] ✅ **3.2: Remove dead code from status scripts**

  - [x] ✅ `nvidia-status.bash` — removed unused `PACKAGES_OK` and `VAAPI_OK`
  - [x] ✅ `check-displaylink-status.sh` — removed unused `DKMS_OK` (3 locations)

- [x] ✅ **3.3: Fix shellcheck warnings in status scripts**

  - [x] ✅ `nvidia-status.bash:192-194` — quoted variables in nvidia-smi output (SC2086)
  - [x] ✅ `nvidia-status.bash:186` — replaced indirect `$?` check with direct `if cmd` (SC2181)
  - [x] ✅ `check-displaylink-status.sh:83` — glob now an array and `-d` test (already fixed on F44, checked 2026-12-09)
  - [x] ✅ `check-displaylink-status.sh:84,154,161` — no `ls` left (already fixed on F44)

- [ ] ⬜ **3.4: Fix shellcheck warnings in profile script** (now `files/etc/profile.d/zz_lts-fedora-desktop.bash`)

  - [x] ✅ SC2027 nested quoting in docker args — already fixed on F44
  - [x] ✅ SC2086 — already fixed on F44 (`# shellcheck disable=SC2086`, the unquoted `$dp` is intended)
  - [ ] ⬜ SC2120 function argument passing — the old lines 78-91 are now prompt settings, not functions; settle with a shellcheck run

- [x] ✅ **3.5: Clean up dead code in profile script**

  - [x] ✅ `zz_lts-fedora-desktop.bash:44-55` — removed commented-out 12-line prompt block

- [x] ✅ **3.6: Fix `ls` usage in GNOME script**

  - [x] ✅ `extensions/scripts/gnome-shell-extract-js.bash` — no `ls` call left (uses `find`); already fixed on F44

- [ ] ⬜ **3.7: Verify and commit Phase 3**

  - [ ] ⬜ Run `./scripts/qa-all.bash`
  - [ ] ⬜ Run `shellcheck -x` on all modified scripts — confirm zero warnings
  - [ ] ⬜ Commit: "fix(scripts): add set -e, remove dead code, fix shellcheck warnings"

### Phase 4: Ansible — Duplicate Shebangs

Mechanical fix across 7 playbooks. Low risk.

- [x] ✅ **4.1: Remove duplicate shebangs**

  - [x] ✅ `playbooks/imports/play-claude-yolo.yml`
  - [x] ✅ `playbooks/imports/play-podman.yml`
  - [x] ✅ `playbooks/imports/play-python.yml`
  - [x] ✅ `playbooks/imports/play-vscode.yml`
  - [x] ✅ `playbooks/imports/play-gnome-shell.yml`
  - [x] ✅ `playbooks/imports/play-systemd-user-tweaks.yml`
  - [x] ✅ `playbooks/imports/play-github-cli-multi.yml`

- [x] ✅ **4.2: Verify and commit Phase 4**

  - [x] ✅ QA passed
  - [x] ✅ Committed (bundled with Phase 1 and 3 zero-risk fixes)

### Phase 5: Ansible — Curl-to-Bash and State Latest

Higher-risk fixes — changes to installation behaviour.

- [ ] ⬜ **5.1: Fix curl-piped-to-bash installations**

  - [ ] ⬜ `play-nvm-install.yml:31` — download script with `get_url`, then execute (checked 2026-12-09: still a curl pipe)
  - [ ] ⬜ `play-python.yml:346` — download pyenv-installer with `get_url`, then execute (still a curl pipe)
  - [ ] ⬜ `optional/common/play-rust-dev.yml:116` — cargo-binstall installer (still a curl pipe; rustup at line 50 also pipes to sh)

- [ ] ⬜ **5.2: Fix `state: latest` to `state: present`** (decision needed: these three look deliberate)

  - [ ] ⬜ `play-python.yml:334` — pipx pdm (a comment at line 335 says latest is intended)
  - [ ] ⬜ `play-python.yml:341` — pipx huggingface_hub
  - [ ] ⬜ `optional/hardware-specific/play-nvidia.yml:68` — "Update system packages", `name: "*"`: an update step on purpose
  - [x] ✅ `optional/common/play-cloudflare-warp.yml` — only a commented-out `state: latest` left

- [ ] ⬜ **5.3: Verify and commit Phase 5**

  - [ ] ⬜ Run `./scripts/qa-all.bash`
  - [ ] ⬜ Commit: "fix(ansible): replace curl-pipe-bash with get_url, fix state:latest"

### Phase 6: Ansible — Medium-Severity Fixes

- [ ] ⬜ **6.1: Add missing file permissions to copy/blockinfile tasks**

  - [ ] ⬜ Audit all `blockinfile` and `copy` tasks for missing `owner:`, `group:`, `mode:`
  - [ ] ⬜ Add explicit permissions where missing

- [x] ✅ **6.2: Fix non-idempotent shell commands** (all three already fixed on F44, checked 2026-12-09)

  - [x] ✅ `play-basic-configs.yml` — `grub2-editenv` is probed first and the unset is guarded by `when:`
  - [x] ✅ `play-git-configure-and-tools.yml` — no `git clone` left (uses the `git_config` module)
  - [x] ✅ `play-vscode.yml` — the shell task has `creates: /usr/bin/code`

- [x] ✅ **6.3: Fix incorrect `changed_when` usage**

  - [x] ✅ `play-basic-configs.yml` — `changed_when` is now computed from the probe (already fixed on F44)

- [ ] ⬜ **6.4: Fix socket permissions**

  - [ ] ⬜ `optional/common/play-speech-to-text.yml:102` — change `socket-perm=0666` to `0660` (still 0666; the ydotool socket must stay reachable by the desktop user, so check which group that user is in before narrowing)

- [ ] ⬜ **6.5: Verify and commit Phase 6**

  - [ ] ⬜ Run `./scripts/qa-all.bash`
  - [ ] ⬜ Commit: "fix(ansible): add missing permissions, fix idempotency, fix changed_when"

## Dependencies

- Plan 025 (CCY spring cleaning) — independent, can run in parallel
- No other dependencies

## Technical Decisions

### Decision 1: Phase ordering — structure cleanup first

**Context**: Repo structure cleanup (removing backups) is zero-risk and makes the repo cleaner for all subsequent work.
**Decision**: Phase 1 handles structure, then security, then code fixes.

### Decision 2: Security finding was false alarm

**Context**: Research agent flagged `localhost.yml` as containing personal info in a public repo. Investigation confirmed the file is NOT tracked in git — it exists only locally. No action needed.
**Decision**: Phase 2 cancelled.

### Decision 3: Status scripts need careful `set -e` addition

**Context**: Adding `set -e` to status scripts that check hardware state could cause premature exits if hardware isn't present (e.g., `nvidia-smi` failing on non-NVIDIA systems).
**Decision**: Phase 3 may need to wrap some commands in `if/else` to maintain correct behaviour with `set -e`. Each script needs testing on the target system.

## Success Criteria

- [x] ~~Zero tracked backup files in `.claude/`~~ — were never tracked
- [x] No orphaned documentation in repo root
- [ ] All bash scripts pass shellcheck (excluding SC1090/SC1091 source-following)
- [ ] All bash scripts have `set -e`
- [x] Zero duplicate shebangs in playbooks
- [ ] No curl-piped-to-bash patterns in playbooks
- [ ] No `state: latest` in package installation tasks
- [x] ~~Security decision documented for `localhost.yml`~~ — not tracked in git, no action needed
- [ ] `./scripts/qa-all.bash` passes

## Risks & Mitigations

| Risk                                                       | Impact   | Probability | Mitigation                                                      |
| ---------------------------------------------------------- | -------- | ----------- | --------------------------------------------------------------- |
| `set -e` breaks status scripts on systems without hardware | Medium   | Medium      | Wrap hardware checks in `if/else`; test on target system        |
| Removing curl-to-bash breaks installer scripts             | Medium   | Low         | Download-then-execute pattern is equivalent; test installations |
| `state: present` leaves outdated packages                  | Low      | Low         | Users can manually update; `dnf upgrade` handles this           |
| ~~Removing backup files loses useful reference~~           | N/A      | N/A         | FALSE ALARM — files were never tracked                          |
| ~~BFG history rewrite for localhost.yml~~                  | ~~High~~ | N/A         | CANCELLED — file not tracked in git                             |

## Notes & Updates

### 2026-04-03

- Plan created based on comprehensive audit by three research agents
- Bash scripts: 18 findings (2 High, 10 Medium, 6 Low) across 4 files
- Ansible: 19 findings (3 High, 5 Medium, 4 Low, 7 Informational) — H4 (personal info) was false alarm
- Repo structure: 5 backup items to remove, 1 orphaned doc, 1 plan location issue
- Supporting analysis: [bash-audit.md](bash-audit.md), [ansible-audit.md](ansible-audit.md), [repo-structure-audit.md](repo-structure-audit.md)
- FALSE ALARMS: H4 (localhost.yml not tracked), Phase 1.1 (backup files already gitignored) — research agents didn't verify `git ls-files`
- Zero-risk fixes committed: deleted CCY-EXTRACTION-PLAN.md, removed dead variables (PACKAGES_OK, VAAPI_OK, DKMS_OK), quoted nvidia-smi vars, fixed indirect $? check, removed commented-out prompt block, removed duplicate shebangs from 7 playbooks
- Shellcheck issues reduced from 454 to 447 across repo

### 2026-12-09

- Every unticked item checked against F44 (the plan was 107 days stale). Fixed or moved, now ticked with their new paths: 3.3, 3.6, 6.2, 6.3, 3.1 for nvidia-status (also ported to Go), the SC2027 and SC2086 parts of 3.4, and 5.2 for cloudflare-warp. Optional plays now live under `playbooks/imports/optional/`; the profile script is `files/etc/profile.d/zz_lts-fedora-desktop.bash`.
- Still real: `check-displaylink-status.sh` has no `set -e`; three curl-to-bash installers (nvm, pyenv, cargo-binstall; rustup in the same play also pipes to sh); `socket-perm=0666` in the speech-to-text play; 6.1 has no detector yet and no instance count, so by Defence Before Fix it needs a rule first. The three `state: latest` lines look deliberate, so 5.2 is a decision. SC2120 needs a shellcheck run.
- This note is here, not in a JOURNAL entry, because `mkplan.bash --journal` cannot address a plan whose folder number has three digits (it looks for `00026`).
