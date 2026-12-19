# Branch inventory for the removal window of 23 Dec 2026

Every remote work branch not merged into `origin/F44` (read at `0b4ed1a32`, 19 Dec 2026), with
its tip, age, owner role and a verdict, so the window that opens when the removal cap resets
(2026-12-23T13:15Z) runs from a ready list. **Nothing was deleted or parked to make it.** It
extends [BRANCHES-261214.md](BRANCHES-261214.md): a branch that file judged and that is still
open keeps its verdict unless a row below says otherwise.

How the verdicts were reached, read-only:

- Counts are `git rev-list --count --no-merges` (commits) and `--merges` over
  `origin/F44..<branch>`; `+N` is the number of those commits `git cherry origin/F44 <branch>`
  does not find on F44 by patch (`+0` means every patch is on F44).
- A topic's issue state is `gh issue view`; "gone" for a tree means `git ls-tree origin/F44`
  finds no such directory.
- Owners are roles: **a dev seat** (a seat working a Plan 00270 unit or a QA fix), **the landing
  seat** (the seat that pushes `F44`), **the hooks-daemon seat**, **the owner**.

Verdicts:

- **LAND**: it carries work F44 lacks and is on the landing queue.
- **LANDED**: it has landed on F44 since the list was read (the F44 merge is named in the row);
  it is removed as merged by `hooks-daemon delete-branch`, never by the no-value vote.
- **IN-FLIGHT**: live work or a landing branch of live work; leaves by landing.
- **NO-VALUE**: every patch is on F44 (`+0`), or it only carries a park note, or it is
  superseded; it goes by the daemon's no-value route.
- **KEEP**: a protected line or work held for a decision, with the reason.
- **VOTE**: only its value is in doubt, which is a judgment and not an owner choice: it goes to the
  no-value vote in the window (`hooks-daemon branch-reject request`), where the defender keeps
  anything unique.
- **OWNER-DECIDES**: a real owner choice, named in the reason.

| branch                           | tip         | newest     | ahead (+unmatched) | owner role            | verdict       | reason                                                                                                                                                                                                    |
| -------------------------------- | ----------- | ---------- | ------------------ | --------------------- | ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| F42                              | `3f1c382d8` | 2026-09-11 | 1/0 (+1)           | the owner             | KEEP          | an old protected release line; its one README commit is why it differs from F44                                                                                                                           |
| F43                              | `4ce03072b` | 2026-09-11 | 6/1 (+3)           | the owner             | KEEP          | an old protected release line                                                                                                                                                                             |
| agent-ab892b1e622d9be8c-23c4c67d | `e5e89a837` | 2026-12-08 | 2/0 (+1)           | Plan 00280            | VOTE          | ten failover draft files absent from F44; judged HAS-VALUE on 14 Dec and unchanged                                                                                                                        |
| ci/624-pinned-setting            | `6eb20f26a` | 2026-12-16 | 1/1 (+1)           | a dev seat            | VOTE          | a stale merge of issue 624's first commit; F44 has the landed fix `f2cd5c523`; the only commit F44 lacks is its park note                                                                                 |
| ci/624-push-guard-pinned         | `3993d8b2a` | 2026-12-16 | 2/0 (+1)           | a dev seat            | VOTE          | `c5d2b01f9`, an unconditional-in-a-container design of issue 624's fix; F44 landed the setting-driven one (`f2cd5c523`) and the two cannot both stand                                                     |
| ci/638-lxc-scope                 | `3a69d6fdd` | 2026-12-16 | 3/1 (+3)           | a dev seat            | NO-VALUE      | issue 638 is closed and `src-go/qa/lxcattach`, the tree its commits edit, is gone from F44                                                                                                                |
| ci/664-say-error-land2           | `5beaab3e3` | 2026-12-19 | 0/1 (+0)           | the landing seat      | NO-VALUE      | every patch is on F44                                                                                                                                                                                     |
| ci/677-team-defaults             | `849f9d8bc` | 2026-12-18 | 19/2 (+19)         | the landing seat      | NO-VALUE      | an earlier ci merge of fix-677-team-defaults-home, superseded by `-2` and by the topic branch                                                                                                             |
| ci/677-team-defaults-2           | `ddcb8144e` | 2026-12-19 | 20/3 (+20)         | the landing seat      | LANDED        | on F44 as `ddcb8144e`; landing branch of issue 677; deleted by the landing flow                                                                                                                           |
| fix-677-team-defaults-home       | `7aec4f2b1` | 2026-12-19 | 20/2 (+20)         | the landing seat      | LANDED        | on F44 as `ddcb8144e`; issue 677's topic branch                                                                                                                                                           |
| ci/687-ci-curl-retry             | `c8d7cec7f` | 2026-12-19 | 2/1 (+2)           | a dev seat            | NO-VALUE      | the first ci merge, failed CI (Permission denied on `ci-fetch.bash`); superseded                                                                                                                          |
| ci/687-ci-curl-retry-2           | `56c9c6694` | 2026-12-19 | 3/1 (+3)           | the landing seat      | NO-VALUE      | the second ci merge, failed the qa/changed rule-gate tests; superseded by the remake from `f01fe3d01`                                                                                                     |
| ci/687-ci-curl-retry-3           | `f02ae2913` | 2026-12-19 | 0/1 (+0)           | the landing seat      | NO-VALUE      | the third ci merge, gone stale when issue 677 landed first; remade as `70ffec17f`, so every patch is on F44                                                                                               |
| fix-687-ci-curl-retry            | `f01fe3d01` | 2026-12-19 | 5/0 (+5)           | a dev seat            | LANDED        | on F44 as `70ffec17f` and its follow-up `f1332d3b1`; issue 687 closed                                                                                                                                     |
| ci/691-unicode-edition           | `c4fe82321` | 2026-12-19 | 2/1 (+2)           | the landing seat      | VOTE          | the ci merge of `fix-691-unicode-edition`, refused by the freeze gate (QA run 50448193119); it carries only that branch's two patches, so it shares that row's verdict                                    |
| ci/fix-645-list                  | `56659f9d5` | 2026-12-16 | 1/1 (+0)           | a dev seat            | NO-VALUE      | issue 645 is closed; a stale merge whose patches are on F44                                                                                                                                               |
| ci/fix-645-seat-handles          | `fa0b25560` | 2026-12-15 | 1/1 (+0)           | a dev seat            | NO-VALUE      | the same                                                                                                                                                                                                  |
| ci/land-all                      | `9455b5a5d` | 2026-12-14 | 0/3 (+0)           | the landing seat      | NO-VALUE      | merges fix635 into F44; every patch is on F44                                                                                                                                                             |
| ci/land-pin                      | `9427c0423` | 2026-12-14 | 0/2 (+0)           | the landing seat      | NO-VALUE      | merges the ccy v0.1.30 pin; every patch is on F44                                                                                                                                                         |
| ci/p270-hostgit-group            | `0b0489cbc` | 2026-12-19 | 3/0 (+1)           | a dev seat            | NO-VALUE      | `eea71579b` (hostgit to a non-ccy group) is superseded by `fix-1-2-hostgit` (stays); the rest are park notes                                                                                              |
| hostgit-490                      | `10a46dc77` | 2026-12-19 | 4/1 (+4)           | a dev seat            | VOTE          | its rule commits are superseded by `fix-1-2-hostgit`; `f7d13873e` is an agent-written one-line SecurityRules note (issue 686), not an owner rule, so a value judgment: the defender keeps it if unique    |
| ci/scratch-comment-q155          | `a7111d0c4` | 2026-12-18 | 1/1 (+1)           | the hooks-daemon seat | NO-VALUE      | an earlier ci merge of fix/scratch-comment-q155, superseded by `-2`                                                                                                                                       |
| ci/scratch-comment-q155-2        | `49a31e511` | 2026-12-18 | 1/1 (+1)           | the hooks-daemon seat | IN-FLIGHT     | landing branch of the scratch-comment fix                                                                                                                                                                 |
| fix/scratch-comment-q155         | `e9147261e` | 2026-12-18 | 1/0 (+1)           | the hooks-daemon seat | IN-FLIGHT     | the scratch-comment fix (`scratch-sweep-apply` deletes permanently), awaiting its landing                                                                                                                 |
| ci/tc25-container                | `f8914b683` | 2026-12-19 | 0/1 (+0)           | the landing seat      | NO-VALUE      | every patch is on F44                                                                                                                                                                                     |
| ci/tc25-container2               | `368a67414` | 2026-12-19 | 0/1 (+0)           | the landing seat      | NO-VALUE      | every patch is on F44                                                                                                                                                                                     |
| fix-1-2-ccyenv                   | `92e6b99a7` | 2026-12-19 | 1/0 (+1)           | a dev seat            | LANDED        | on F44 as `b4a2a0422`; Plan 00270 Task 1.2: the ccyenv cut                                                                                                                                                |
| fix-1-2-hostgit                  | `3ab1df37d` | 2026-12-19 | 3/0 (+3)           | a dev seat            | LANDED        | on F44 as `b4a2a0422`; the hostgit cut, stacked on ccyenv and the boundary rule                                                                                                                           |
| fix-4-4-h2                       | this commit | 2026-12-19 | 2/0                | a dev seat            | LAND          | ticks Unit H2 (fact-checked, 5 of 5 claims verified) and carries this file                                                                                                                                |
| fix-686-refresh-note             | `656b38151` | 2026-12-19 | 2/0 (+2)           | a dev seat            | LANDED        | on F44 as `3e777ddd3` (its stale hostgit plan note dropped first); issue 686 closed                                                                                                                       |
| fix-688-ci-wait-by-sha           | `5b4a6e6a8` | 2026-12-19 | 10/0 (+10)         | a dev seat            | LAND          | issue 688 (open): the push gate waits on the merge commit's own CI run; reviewed, handed to the landing seat                                                                                              |
| fix-689-build-tag-guard          | `84f4d1311` | 2026-12-19 | 2/0 (+2)           | a dev seat            | LANDED        | on F44 as `1fb5aa915`; issue 689                                                                                                                                                                          |
| fix-690-exec-bit                 | `affd0fd8e` | 2026-12-19 | 2/0 (+2)           | a dev seat            | LANDED        | on F44 as `c54ab8d72`; issue 690                                                                                                                                                                          |
| fix-691-unicode-edition          | `22d9103d8` | 2026-12-19 | 2/0 (+2)           | a dev seat            | VOTE          | issue 691: the test lives in a tree this repository freezes (the freeze gate refused its merge), and ccy fixed its own copy by recording the differing Unicode editions (ccy issue 205, closed); reviewed |
| fix/ccc-git-readonly             | `c6285a9cb` | 2026-12-18 | 1/0 (+1)           | not recorded          | VOTE          | the work it carried (ccy issue 216) is done in ccy (release 0.1.45, issue closed 18 Dec); a value judgment, the defender keeps anything unique                                                            |
| fix/ccc-release                  | `3fa1fb014` | 2026-12-18 | 4/0 (+4)           | the owner             | KEEP          | held for the owner's ruling on the image-inputs gate (their open Q142); its commits are not on F44                                                                                                        |
| fix563                           | `4359a48bc` | 2026-12-07 | 2/0 (+1)           | a dev seat            | VOTE          | issue 563 (open) fix blocked by the secret guard; the red WIP commit is the only record of the approach                                                                                                   |
| lightning-default-client         | `be6bf1e08` | 2026-11-23 | 2/2 (+1)           | Plan 00254            | OWNER-DECIDES | `f29352f9f` makes Lightning the default Matrix client (held); the owner of the work is gone                                                                                                               |
| p270-qa-retire                   | `807400564` | 2026-12-18 | 3/0 (+1)           | a dev seat            | VOTE          | one WIP commit (qa-seat-text and qa/changed edits, untested) is not on F44; its owner decides to finish or drop                                                                                           |
| plan-293-rust-build-trees        | `d4243c881` | 2026-12-16 | 1/0 (+1)           | a dev seat            | LAND          | a plan journal entry (why the goal stops at Task 2.2); plan-only                                                                                                                                          |
| qa-all-gate-times                | `67ac7fc7c` | 2026-12-14 | 2/0 (+1)           | a dev seat            | LANDED        | on F44 as `74e622a10` (at `8beb352de`, with its four review notes); qa-all prints each gate's time                                                                                                        |
| rescue/plan-xhost-lxc-members    | `f72cb7dc4` | 2026-12-09 | 6/0 (+5)           | the owner             | OWNER-DECIDES | rescue of Plan 00263's work, waiting on its owner decisions                                                                                                                                               |
| rescue/wt-n265                   | `e05ffe9f2` | 2026-12-09 | 2/0 (+1)           | the owner             | VOTE          | rescue: owner decides                                                                                                                                                                                     |
| rescue/wt265                     | `2be050d87` | 2026-12-09 | 2/0 (+1)           | the owner             | VOTE          | rescue: owner decides                                                                                                                                                                                     |
| rescue/wt267                     | `833306deb` | 2026-12-09 | 8/2 (+7)           | the owner             | VOTE          | rescue: owner decides                                                                                                                                                                                     |
| rescue/wt478f44red               | `4e2c73774` | 2026-12-09 | 2/0 (+1)           | the owner             | VOTE          | rescue: owner decides                                                                                                                                                                                     |
| restore-drill                    | `f5e26c32e` | 2026-11-23 | 12/0 (+11)         | not recorded          | VOTE          | a restore-drill for the team admin tool; the owner of the work is gone                                                                                                                                    |
| v1-deactivate-4                  | `10e735314` | 2026-12-09 | 8/8 (+5)           | the landing seat      | KEEP          | an ancestor of the v1 deactivation line, which lands last (Plan 00270 Task 1.5)                                                                                                                           |

## Local-only branches of the shared checkout

Branches that exist only in the checkout the seats share (nothing on `origin` holds them):

| branch                     | tip         | verdict  | reason                                                                                           |
| -------------------------- | ----------- | -------- | ------------------------------------------------------------------------------------------------ |
| ci/616-linker-coverage     | `7f9519e5b` | NO-VALUE | issue 616 is closed; every patch is on F44 (+0)                                                  |
| ci/664-prunable-land       | `7e0aaa3c6` | NO-VALUE | every patch is on F44 (+0)                                                                       |
| ci/664-reclaim-quote-land  | `c00267b73` | NO-VALUE | every patch is on F44 (+0)                                                                       |
| ci/664-reclaim-quote-land2 | `4e55ffd5c` | NO-VALUE | every patch is on F44 (+0)                                                                       |
| ci/664-disk-triage-land2   | `1104d73ee` | NO-VALUE | a stray local merge; its one commit is a park note saying its work is on `origin` as land3       |
| ci/fix-651-start-advice    | `2586541d0` | NO-VALUE | issue 651 is closed; every patch is on F44 (+0)                                                  |
| fix-kit-v0-6-2             | `6d97c0aaf` | KEEP     | the kit bump to v0.6.2, held staged: it needs the owner's ruling on the image-inputs gate (Q142) |

None of these is an ancestor of F44 (`git merge-base --is-ancestor` is false), so
`branch-sweep` cannot prove any merged; each NO-VALUE row goes through the no-value route
(`hooks-daemon branch-reject request <branch>`), which a reviewer decides, never this list.

## Counts

48 remote branches: 9 LANDED since the read, 5 live work (3 LAND, 2 IN-FLIGHT), 14 NO-VALUE, 14 VOTE, 2 OWNER-DECIDES
(`lightning-default-client`: the held product choice of the default Matrix client;
`rescue/plan-xhost-lxc-members`: Plan 00263's owner decisions D1/D3/Phase E, Q64), 4 KEEP; plus 7
local-only rows (6 NO-VALUE, 1 KEEP). The NO-VALUE and VOTE rows are what the window's no-value
route takes once its reviewer has judged each; the LAND and IN-FLIGHT rows leave by landing.
