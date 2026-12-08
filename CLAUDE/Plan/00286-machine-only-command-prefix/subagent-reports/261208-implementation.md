# Plan 00286 implementation, first phase (8 Dec)

## Done

- **Task 0.1**: Q1 to Q5 recorded as decided by the coordinator on the plan's recommendation
  (option (a) each). #484 moved to lts-agentic-ccy#96 with the ccy extraction; the answers are a
  comment there.
- **Tasks 1.1, 1.2**: the class table `src-go/command-classes.tsv` and the gate
  `scripts/qa-command-class.bash` (Go `src-go/qa/commandclass`, command
  `src-go/qa/cmd/qa-command-class`), tests first. Discovery reads every play and task file
  (go_command_dest, copy, template, get_url, unarchive, file links, with file and task vars and
  literal loops resolved) and the ccy Dockerfile (COPY, install, redirect, ln -s, tar -C). Red
  on the tree before the sweep: 24 findings, `COVERAGE: 104 of 104`. Documented in
  `CLAUDE/QA.md` under "Gates waiting on a sweep", pointed to from the bash and Ansible rules.
  Not in `scripts/qa-gates.tsv` yet.
- **Task 2.1** and the rename half of **Task 3.1**: `ccy-token-usable` installs as
  `~/.local/bin/_ccy-token-usable` (old name removed in the same run, no shim: every caller is
  the launcher, deployed by the same play); the image's start command is
  `/usr/local/bin/_ccy-start-claude`. ccy 3.124.712, container 2.84.709, changelog entry.
  Host run: the `changed-plays` entry of `meta-deploy.list` (play-claude-yolo.yml).
- After merging F44 the gate caught F44's new `go` and `gofmt` image links at once; both are
  HUMAN rows now. The gate holds 22 findings, none in the ccy family.

## Review and QA

- qa-reviewer (`261208-qa-reviewer.md`): two should-fix findings, both fixed (suite isolation
  now hides commands by their installed `_` names; the `COVERAGE` line counts what the gate
  cannot place), and the doc nits fixed.
- `qa-changed --base origin/F44`: every check passed but `ansible-syntax`, which could not run
  in this worktree (no vault password file, #215); CI runs it. The five changed bash suites,
  the ccylaunch harness and the isolation tests pass.

## Remaining

- Task 2.2 (git, ssh, shell: git-fetch-age, git-prompt-fetch, gh-print-auth-url,
  bash-history-rank, git-account-helper), with shims for the prompt and shell-function callers.
- Task 2.3 (wsi: eleven helpers and faster-whisper-transcribe.py), shims for the loaded GNOME
  extension's three callers.
- Task 2.4 (abrt-prune-stale.bash, lxc-docker-user-iptables-reconcile.bash,
  manage-kernel-versions.py, ssh-suspend-guard, clean-paste, vmtest-bridge-watcher).
- Task 2.5 (`ccy-network-policy where` moves to `ccy`), Task 3.1's wiring (qa-gates.tsv,
  qa-routing.tsv, CI) once the gate is empty, Task 3.2 (triage.bash on the machines).
- Plan 00280's `_ccy-session-token-failover` needs its row when it lands.

## Faults met

- Edit-time Ansible lint fails in a linked worktree (no vault password file): already #215 and
  #294.
