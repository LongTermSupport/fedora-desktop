# Branch inventory, 14 Dec 2026

Read from `hooks-daemon branch-sweep --json` and git, against `origin/F44` at `af03696dc`, after
`branch-sweep --clean --remote` (dry run, twice) proposed no deletion. The open pool is 22 against
a cap of 20 (a stack of dependent branches counts once).

What was done before the list was read:

- The worktrees of `p270-go-readers` and `p270-ratchet` were removed with a plain
  `git worktree remove`. Both were clean, and their branch tips are ancestors of F44.
- `p270-qa-retire` was left alone: its worktree holds 32 uncommitted changes.

Columns:

- **state** says where the branch's work stands:
  - **merged**: its tip is an ancestor of F44.
  - **landed**: it adds no commit F44 lacks, and its topic (a merge's second parent) is on F44.
  - **unmerged N**: N commits are not on F44 by patch.
- **pool** is the sweep's group.
- **owner** is the seat the work is known to belong to, or "not recorded".

## Open pool: live branches

| branch                   | state                          | owner        | note                                                                                                  |
| ------------------------ | ------------------------------ | ------------ | ----------------------------------------------------------------------------------------------------- |
| p270-dprep               | unmerged 1                     | fd.4         | Task 4.4 units A/B/C; its merge on ci/dprep is green, held until the reboot                           |
| ci/dprep                 | unmerged 1 (topic p270-dprep)  | fd.4         | lands p270-dprep                                                                                      |
| ci/p270-pins-ccy-notes   | unmerged 1                     | fd.7         | changelog fix fb6606ef4, reviewed; lands after dprep                                                  |
| ci/p270-pins-kit         | unmerged 1                     | fd.7         | pin 1 a098a087d, CI green; lands after the notes                                                      |
| fix635                   | unmerged 3                     | fd.4         | held until Unit T goes (owner Q116)                                                                   |
| ci/fix635                | unmerged 2 (topic fix635)      | fd.4         | stack under ci/land-1340                                                                              |
| ci/land-1340             | unmerged 2 (fix635's)          | fd.4         | its own topic landed; only fix635's commits remain                                                    |
| ci/land-all              | unmerged 3 (fix635's)          | fd.4         | the same fix635 commits again                                                                         |
| ci/land-all2             | unmerged 3 (fix635's)          | fd.4         | the same fix635 commits again                                                                         |
| p270-delete              | unmerged 3                     | fd.4         | Plan 00282/00270 deletion work, after Unit T                                                          |
| ci/p270-delete           | unmerged 2 (topic p270-delete) | fd.4         | an older merge of p270-delete                                                                         |
| p270-tests-out           | unmerged 1                     | fd.4         | Task 4.3 A1, deletes the 12 ccy tests; waits on Unit T                                                |
| p270-qa-retire           | landed (tip on F44)            | fd.4         | worktree dirty (32 changes) — to read, not to delete                                                  |
| p270-go-readers          | landed (tip on F44)            | fd.4         | empty branch; the sweep's grace window for a new branch holds it                                      |
| p270-ratchet             | landed (tip on F44)            | fd.4         | empty branch, same                                                                                    |
| ci/p270-t43-ccy-pin      | unmerged 13                    | fd.4         | superseded by the v0.1.30 pin (p270-t43-ccy-pin is parked as superseded); content judged by the route |
| ci/v1-deactivate-15      | unmerged 8                     | Plan 00282   | the v1 switch-off; lands last                                                                         |
| ci/vmlab-ccy-scenarios   | unmerged 4                     | Plan 00287   | not recorded which seat                                                                               |
| ci/624-push-guard-pinned | unmerged 1                     | not recorded | private-names: a push with no pinned list fails closed                                                |
| ci/p-kit-v041            | unmerged 1                     | not recorded | go-kit v0.4.0 to v0.4.1, superseded by v0.4.3 in pin 1                                                |
| ci/p270-names-writer     | unmerged 1                     | not recorded | private-names term list format header (#490)                                                          |
| ci/batch-0763            | landed                         | not recorded | a merge whose topic is on F44; no value                                                               |
| ci/fix629                | landed                         | not recorded | same                                                                                                  |
| ci/fix629-b              | landed                         | not recorded | same                                                                                                  |
| ci/land-pin              | landed                         | fd.4         | same                                                                                                  |
| ci/p270-accept           | landed                         | fd.4         | same                                                                                                  |
| ci/p270-proof2           | landed                         | fd.4         | same                                                                                                  |
| p286-25                  | landed by patch                | Plan 00286   | in a Claude-owned agent worktree                                                                      |

The seven **landed** `ci/` and empty branches carry no work F44 lacks. Their tips are not ancestors of F44, so the sweep cannot prove them merged and the guard refuses them. They wait for the no-value delete route (v3.80.0). The three empty `p270-*` branches leave once the grace window ends and their worktrees are gone (`p270-qa-retire` first needs its 32 changes read).

## Parked pool

| branch                        | state      | owner        | park reason (abridged)                                  |
| ----------------------------- | ---------- | ------------ | ------------------------------------------------------- |
| fix563                        | unmerged 1 | not recorded | blocked: the secret guard denies the path the fix needs |
| qa-all-gate-times             | unmerged 2 | not recorded | waits for a dev seat to run the qa-all tests            |
| v1-deactivate-4               | unmerged 5 | Plan 00282   | ancestor of ci/v1-deactivate-15; leaves with it         |
| p270-t43-ccy-pin              | unmerged 1 | fd.4         | superseded by the v0.1.30 pin                           |
| p270-t43b                     | local, 4   | fd.4         | superseded acceptance-43 draft                          |
| ci/254-team-lightning-queue   | unmerged 1 | not recorded | superseded; owner deletes                               |
| ci/p270-hostgit-group         | unmerged 2 | fd.4         | superseded; owner deletes                               |
| ci/batch-0753                 | local, 3   | not recorded | superseded; owner deletes                               |
| lpfix-tmp                     | local, 2   | not recorded | superseded rename                                       |
| p286-other                    | local, 2   | Plan 00286   | content covered by plan286-land; owner deletes          |
| plan286-land                  | local, 1   | Plan 00286   | landing via the 0310 batch                              |
| rescue/plan-xhost-lxc-members | unmerged 5 | owner        | Plan 00263 decisions not yet on F44                     |
| rescue/wt-n265                | unmerged 1 | owner        | rescue: owner decides                                   |
| rescue/wt265                  | unmerged 1 | owner        | rescue: owner decides                                   |
| rescue/wt267                  | unmerged 7 | owner        | rescue: owner decides                                   |
| rescue/wt478f44red            | unmerged 1 | owner        | rescue: owner decides                                   |

Six agent branches in Claude-owned worktrees are parked or patch-equivalent; the sweep leaves those trees to Claude Code.

## Merged, not in the open pool

Twelve local agent branches are merged into F44, ten of them at one tip. The sweep keeps nine of
those ten by a kept note: "worktree is in use by the go127b agent on fix/go127-ccy". None of those
nine has a worktree any more, so the note is stale. Clearing a kept note is its writer's call.
Six more merged branches (`ci/286-triage-rpm-count`, `ci/lightning-team-preset`, `p286-task34`,
`w286-update`, `w286merge` and `work`) sit in Claude-owned worktrees.
