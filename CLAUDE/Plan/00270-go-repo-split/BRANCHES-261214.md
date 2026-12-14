# Branch inventory, 14 Dec 2026

Every open remote work branch, with its owner and a value verdict, for the hooks daemon's
no-value route (v3.80.0) or the owner's batch. Read against `origin/F44` at `164e94c82`.
Nothing unmerged was deleted.

How the verdicts were reached, read-only:

- Counts are `git rev-list --count --no-merges` and `--merges` over `origin/F44..<branch>`.
- Patch equivalence is `git cherry origin/F44 <branch>` (`-` means the patch is on F44).
- No branch tip is an ancestor of F44 (`git merge-base --is-ancestor` is false for all of them),
  so `branch-sweep` can prove none of them merged and none was deleted by it.
- For a merge-only branch, every merge parent was checked to be on F44, and each merge's tree
  compared with `git merge-tree --write-tree <m>^1 <m>^2` (identical means a clean auto-merge,
  with no content made by hand).

The sweep run earlier the same evening (`branch-sweep --apply`) deleted only branches proven
merged: the acceptance-fix branch, the delete-prep branch and the five `ci/` landing branches of
tonight's pins.

Verdicts:

- **NO-VALUE**: everything it carries is on F44, or superseded there. It goes by the no-value
  route.
- **HAS-VALUE**: it carries work F44 lacks and should land.
- **OWNER-DECIDES**: a rescue or a parked branch whose value only the owner can weigh.
- **IN-FLIGHT**: live work, landing in order.

Owners are roles: **the lead** is the seat leading Plan 00270 and landing on F44; **the pin
worker** is the seat that builds the ccy release pins.

| branch                           | ahead: commits/merges | owner                              | verdict       | reason (proof)                                                                                                                                                                                                             |
| -------------------------------- | --------------------- | ---------------------------------- | ------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| agent-ab892b1e622d9be8c-23c4c67d | 2/0 (1 empty park)    | Plan 00280                         | HAS-VALUE     | `+346838e21`: ten `failover-test-drafts/*.draft` files absent from F44 (the SPEC is on F44, newer). Destination: the Plan 00280 folder, or ccy's repository as research                                                    |
| ci/254-team-lightning-queue      | 1/0                   | not recorded                       | NO-VALUE      | `+05e523302` queues the v1 `play-agent-bus-element.yml --tags agent-bus-lightning`; F44's list already queues `play-teamchat-element.yml --tags teamchat-lightning` and the same acceptance. The v1 route is being retired |
| ci/624-push-guard-pinned         | 1/0                   | not recorded (issue #624)          | HAS-VALUE     | `+c5d2b01f9`: the private-names push fails closed with no pinned list; F44 `main.go:268` only warns. Waits for the launcher to mount the host list                                                                         |
| ci/batch-0763                    | 0/1                   | not recorded                       | NO-VALUE      | merge bd2938fa7, both parents on F44. F44 landed the same topic via a77476662 with a better resolution (`git diff bd2938fa7 a77476662`)                                                                                    |
| ci/fix629                        | 0/1                   | not recorded                       | NO-VALUE      | merge d8d49529e, both parents on F44, merge-tree identical, three-dot diff empty                                                                                                                                           |
| ci/fix629-b                      | 0/1                   | not recorded                       | NO-VALUE      | merge fa47c4637, both parents on F44, merge-tree identical, three-dot diff empty                                                                                                                                           |
| ci/fix635                        | 2/1                   | the lead (issue 635)               | IN-FLIGHT     | fix635's first two commits; its landing branch                                                                                                                                                                             |
| ci/land-1340                     | 2/3                   | the lead                           | IN-FLIGHT     | its own merges are on F44; only fix635's two commits remain. Goes when fix635 lands                                                                                                                                        |
| ci/land-all                      | 3/3                   | the lead                           | IN-FLIGHT     | only fix635's three commits are unlanded. Goes when fix635 lands                                                                                                                                                           |
| ci/land-all2                     | 3/1                   | the lead                           | IN-FLIGHT     | only fix635's three commits are unlanded. Goes when fix635 lands                                                                                                                                                           |
| ci/land-pin                      | 0/2                   | the lead                           | NO-VALUE      | merges 9427c0423 and 3d36ce41d: all parents on F44, both merge-trees identical                                                                                                                                             |
| ci/p-kit-v041                    | 1/0                   | not recorded                       | NO-VALUE      | `+7e9e1e3d0` (go-kit v0.4.0 to v0.4.1); F44's `src-go/go.mod` is at v0.4.3. See the caveat on `src-go/qa/go.mod`                                                                                                           |
| ci/p270-accept                   | 0/1                   | the lead                           | NO-VALUE      | merge 2f4b9fc4d, both parents on F44, merge-tree identical                                                                                                                                                                 |
| ci/p270-delete                   | 2/1                   | the lead                           | IN-FLIGHT     | an older merge of p270-delete; goes when p270-delete lands                                                                                                                                                                 |
| ci/p270-hostgit-group            | 2/0 (1 park)          | the lead                           | OWNER-DECIDES | moves `internal/hostgit` from groupCcy to groupStays in `rules/table.go`; F44 still groups it as ccy while desktop packages import it. Parked as superseded, but nothing found that supersedes it                          |
| ci/p270-names-writer             | 1/0                   | Plan 00270, issue #490             | HAS-VALUE     | `+d50bcde97`: the writer emits the `# private-terms format 1` header; F44 `terms.go:273` writes format 0. Lands once every live worktree runs the reader                                                                   |
| ci/p270-proof2                   | 0/1                   | the lead                           | NO-VALUE      | merge 6ffa891d4, both parents on F44, merge-tree identical, three-dot diff empty                                                                                                                                           |
| ci/p270-t43-ccy-pin              | 13/4                  | the lead                           | NO-VALUE      | superseded: F44 pins ccy v0.1.30, has the gitleaks pin allowlist and the old-command-name removal in later form                                                                                                            |
| ci/v1-deactivate-15              | 10/11                 | Plan 00282 (Task 0.4, decision D5) | HAS-VALUE     | eight commits not on F44, including `src-go/internal/teams/deactivated/`. Lands last per Plan 00282; far behind F44, and Unit T deleted the trees it edits, so redoing Task 0.4 on F44 may cost less than rebuilding it    |
| ci/vmlab-ccy-scenarios           | 4/0                   | Plan 00287                         | HAS-VALUE     | creates Plan 00287, a guest acceptance checker and a scenarios entry; none is on F44                                                                                                                                       |
| fix563                           | 1/0 (+1 park)         | Plan 00235, issue 563              | HAS-VALUE     | `+e9bfa717c` (work in progress: the find-owner-uid-only semgrep rule, its fixture, a relabel test); not on F44. Parked: blocked on a secret-guard fix                                                                      |
| fix635                           | 3/0                   | the lead (issue 635)               | IN-FLIGHT     | held until Unit T lands (owner Q116)                                                                                                                                                                                       |
| p270-delete                      | Unit T                | the lead (Plans 00282/00270)       | IN-FLIGHT     | Unit T: the deletion of the frozen ccy trees and their tests                                                                                                                                                               |
| p270-pins-ccy                    | pin 4                 | the pin worker (Plan 00270)        | IN-FLIGHT     | ccy v0.1.31 and #642, reviewed clean at 5ba795134; held until after 15 Dec, rebuilt on F44 after Unit T                                                                                                                    |
| p270-t43-ccy-pin                 | 1/0                   | the lead                           | NO-VALUE      | `+e679846de`: its journal file is on F44 identical; its PLAN bullet is superseded                                                                                                                                          |
| p270-tests-out                   | 1/0                   | the lead (Task 4.3 A1)             | IN-FLIGHT     | deletes 12 ccy tests; re-judge after Unit T, which deletes most of the same                                                                                                                                                |
| qa-all-gate-times                | 1/0 (+1 park)         | not recorded                       | IN-FLIGHT     | `+7581952a5` (qa-all per-gate times, `gatetime_test.go` absent from F44); waits for a seat to run the Go tests                                                                                                             |
| rescue/plan-xhost-lxc-members    | 5/0 (+1 park)         | owner                              | OWNER-DECIDES | Plan 00263 D1/D3 edits, part already on F44, plus a Plan 00257 semgrep draft and a search report not on F44                                                                                                                |
| rescue/wt-n265                   | 1/0 (+1 park)         | owner                              | OWNER-DECIDES | only deletions and a ccy version step back in Plan 00265 docs: a stale worktree state, a regression if merged                                                                                                              |
| rescue/wt265                     | 1/0 (+1 park)         | owner                              | OWNER-DECIDES | Plan 00265 sessions work; on F44 identical or in later form                                                                                                                                                                |
| rescue/wt267                     | 7/1 (+1 park)         | owner (Plan 00267)                 | OWNER-DECIDES | Plan 00267 Phase 5 under a teamchat tree F44 no longer has (teamchat is vendored from its own repository, which has `redeliver`); the plan and journal docs may still matter                                               |
| rescue/wt478f44red               | 1/0 (+1 park)         | owner                              | OWNER-DECIDES | an info-flags test and a selfcall test, both on F44 in later form                                                                                                                                                          |
| v1-deactivate-4                  | 7/9 (+1 empty park)   | Plan 00282                         | NO-VALUE      | an ancestor of ci/v1-deactivate-15 with an empty park commit; no value only while ci/v1-deactivate-15 survives                                                                                                             |

## Counts

- Merged (sweepable): 0
- NO-VALUE: 11
- HAS-VALUE: 6
- OWNER-DECIDES: 6
- IN-FLIGHT: 10

## Caveats

- **v1-deactivate-4** has no value only relative to ci/v1-deactivate-15, not to F44.
- **ci/p-kit-v041**: F44's `src-go/qa/go.mod` still requires go-kit v0.4.0 while `src-go/go.mod` is
  at v0.4.3. A fresh bump of the qa module is better than this commit, but the lag is worth a look.
- **ci/254-team-lightning-queue** was judged superseded by the teamchat lightning entry, not checked
  against what a second team needs.
- **Rescues** were spot-checked by path presence and diffstat, not line by line.
- **Owners** marked "not recorded" have no seat named in a park note or the earlier inventory.
- Six agent branches in Claude-owned worktrees, and the merged agent branches kept by a stale note,
  are left to Claude Code and their note's writer.

## Seat handles on this branch

Checked with `git log -S` and `git log --grep` over `origin/F44..p270-delete`, and with
`git grep` on `origin/F44`, on 14 Dec 2026.

- **Added by this branch:** commit `34e0bae5f` (this file's first version) named two seats by
  their short handles in the owner column. Commit `82b8d40d3` replaced them with roles. Its
  message describes this file's first version, not that change; it could not be amended.

- **Removed by this branch:** commit `9edb864a7` deletes three Go files that carried a full seat
  handle, as part of the frozen-tree deletion.

- **Commit messages on this branch:** none carries a seat handle or a host name.

- **Already on F44:** seat handles or host names appear in seven files and one commit message:

  - full handles in three Plan 00265 documents, the Plan 00288 proposal and the same three Go
    files;
  - short handles in a Plan 00270 report and a Plan 00282 journal entry.

  So this branch adds no new kind of leak, only two more instances of one F44 already carries.

- **Decided:** Unit T lands from this branch as it is. Issue #645 scrubs the live files with a
  normal commit and extends the private-names scan to catch seat handles. Whether history is
  rewritten (these commits, the one message, and the append-only journal entry) is the owner's
  decision. The option without a force push was to re-make this branch's commits without the
  handles and land from a fresh branch; it was not taken.
