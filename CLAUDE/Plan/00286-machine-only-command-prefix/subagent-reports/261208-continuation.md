# Plan 00286 continuation (8 Dec): landing and phase 2, with a handoff

## Where the state is

- Line: `plan286-land` on origin, which is the same as `ci/plan286-p2` at 65bf991. It holds:

  - phase 1 (dc8699a);
  - F44 52449b58e (batch 1), merged;
  - Task 2.2 (0aa07c3bc);
  - Task 2.4 (8d076477d);
  - three QA fault fixes: 80b3197bc, 7071f8770 and the routing row.

  CI is running on 65bf991. Phase 1 lands with it, as the coordinator agreed. c8c9f29 on
  ci/plan286 had no run of its own, because the docs-only path filter starts none.

- Task 2.3 (wsi) is on branch `p286-wsi`, from bc8268d, done by a sub-agent. Its report is
  `subagent-reports/261208-wsi.md`.

## Done

- **Task 2.2:** `_git-fetch-age`, `_git-prompt-fetch`, `_gh-print-auth-url` (family gh),
  `_bash-history-rank` (family bash) and `_git-account-helper`. Each old name is a silent
  forwarding shim; the class table lists the shims.
- **Task 2.4:** `_vmtest-bridge-watcher` and `_fd-` for abrt-prune-stale.bash,
  lxc-docker-user-iptables-reconcile.bash, manage-kernel-versions.py, ssh-suspend-guard and
  clean-paste. The old names are removed in the same run, with no shim.
- **Task 3.3 added:** remove the shims in the release after the renames.
- **meta-deploy.list:** the changed-plays entry names every play these tasks change.
- **Journal:** 171551Z-action-94a961.

## Faults met and fixed (Defence Before Fix, tests red first)

- The bash-limits ratchet read a renamed allowlisted file as a new entry.
- `shell-snapshot-dropped-name` took a `_` PATH command for a dropped single-underscore function.
- Phase 1's suite isolation hid every class-table host command, including upstream fzf, so
  test-bash-history-search failed locally. It now hides MACHINE rows only.
- test-qa-changed's scratch repository lacked the class table.
- qa/commandclass reads the Dockerfile, but its routing row did not name it.
- Also met, not fixed: one merge commit's pre-commit failed with "teamchat status exited 4",
  and the retry passed. It is unlogged; whoever takes this on should file it.

## Left (handoff)

1. When CI is green on 65bf991, send the sha to the coordinator. If F44 has moved, merge it
   first; only meta-deploy.list and plan files conflict.
2. Merge `p286-wsi`, after checking its report and that `qa-command-class` drops to 0
   findings.
3. Add the wsi plays (play-speech-to-text.yml) to the changed-plays entry of meta-deploy.list.
   The wsi agent was told not to edit that file.
4. Task 2.5: move `ccy-network-policy where` to `ccy`. ccy may now live in the extraction
   repository; check with the coordinator.
5. Run the qa-reviewer agent on the phase-2 diff (from dc8699a) and fix must-fix findings.
6. Task 3.1: make the gate blocking with a row in scripts/qa-gates.tsv, routing in
   scripts/qa-routing.tsv, and CI. Task 3.2: triage.bash.
7. Plan 00280's `_ccy-session-token-failover`: not on F44 at the time of writing, so no row.
8. After landing, delete ci/plan286, ci/plan286-p2 and agent-adb511b66d0525bb5-5a70d27c, or
   leave that to the coordinator.
