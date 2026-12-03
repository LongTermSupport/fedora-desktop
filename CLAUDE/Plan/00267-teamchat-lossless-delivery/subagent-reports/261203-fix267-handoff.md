# Plan 00267: handoff of the duplicate-line fixes (01-09)

The brief: the nine test-first fixes at the end of
[261203-check-duplicate-findings.md](261203-check-duplicate-findings.md). Item 10 (#13, #24) is
the owner's decision and is not touched. The work is in a detached worktree at origin/F44
9cc09a111 and is pushed to `ci/267-fixes` after every commit. Paths below are relative to
`src-go/internal/teamchat/`.

## Done (each test seen red for the stated reason, then green)

| Fix             | Finding                      | Commit                              | Test                                                                                |
| --------------- | ---------------------------- | ----------------------------------- | ----------------------------------------------------------------------------------- |
| 05              | #6 held items sent early     | 1ba4f83b1                           | `engine` TestADueItemsDeliveryLeavesAHeldItemForItsSlot                             |
| 07              | #11 redaction of a seen item | 1ba4f83b1                           | `engine` TestARedactionSparesAnItemTheSessionSaw (handed, missed)                   |
| 08              | #9 recorded owed again       | 8d3c507b8                           | `engine` TestARecordedReceiptIsNotOwedAgainAfterARestart                            |
| 09              | #14 refused forge bounce     | 8d3c507b8                           | `engine` TestARefusedForgeBounceBacksOffToItsNextCheck                              |
| 02              | #2 full share stalls sync    | 98d6f5158                           | `engine` TestAFullAgentShareDoesNotStallOnAnUnheldItem                              |
| 04              | #5 overflowed answer settles | 98d6f5158                           | `engine` TestAnAnswerThatOverflowsLeavesItsPingOpen                                 |
| 06              | #7 Record at re-judge        | ea4a5fdf8                           | `engine` TestARejudgedRecordedAnswerIsSettled (forge-held, restored)                |
| 01 (proto half) | #1, #4                       | see the next commit after ea4a5fdf8 | `proto` TestReserveByRefusesASlotPastItsBound, TestHoldBy, TestVerdictHoldIsBounded |

Extra defects found on the way, fixed in the same commits:

- 09: `bounce` left its drop-ledger entry in a re-judge copy when the receipt was refused, so
  the retry would have dropped the item with no receipt. It now removes the entry again.
  `recv`'s plan re-fetched an unproven ping before its next check (a forge check per recv);
  it now waits.
- 02: `state.reserved` is exported as `state.Reserved`. Two tests that pinned "an agent item
  refuses the batch" now fill the reserve with HUMAN items.

Residual to record: 08 covers on-time answers only. A late answer (origin past the deadline) is
never written to the ping, so it has no durable mark without a new store field. Its duplicate
is dropped on the wire by the deterministic `ReceiptTxn` while the device is kept.

The version is bumped on every commit, because the image gate compares with HEAD: ccy 3.124.370
to .373 and container 2.84.370 to .373 so far (the next is .374). `docs/ccy-changelog.md` holds
one entry under the latest number.

## Left

1. **01, teamsync half.** `member/teamsync/budget.go` `admit` still uses `Reserve`. It should
   use `ReserveBy` with `proto.HoldBy(v.Content, v.Event.OriginTs, j.now, limits)`. On refusal,
   `take` (`session.go` around :964) must turn the Deliver into a drop with
   `proto.HoldRefusal(deadline)`: add the bounce through `jr.judge.Bounce` of the dropped
   verdict, call `j.drop`, and skip `answered`. Test first in teamsync: a budget-held `run-qa`
   ping past its timeout bounces `expired`, and a sustained budget flood has a bounded maximum
   `NotBefore`. The proto test TestVerdictHoldIsBounded was red only at compile (new API). A
   behaviour red (set the bound to MaxInt64 temporarily) is still to be recorded.
2. **03, fit a batch to the queues (#3).** Not started. A batch of more than 256 held or
   bounced agent items (owed cap 256, dropped cap 512) is refused on every fetch. The report
   suggests smaller pages or splitting the filled-back batch (`teamsync/session.go:28-29`,
   `:405-426`, `:636-640`). Test: one batch of more than 256 such items, filled back after a
   gap, advances.
3. PLAN.md: a "duplicate-line findings" section listing each fix. Journal entries via
   `./CLAUDE/Plan/mkplan.bash --journal 00267 <category> <body-file>` (body under
   `untracked/scratch/`). Each must say that the defect is a logic defect no `src-go/qa/rules`
   analyzer can express.
4. An independent review: a general-purpose agent given only the diff range
   `9cc09a111..HEAD`, and the qa-reviewer over the same range. Fix the findings and save both
   reports here.
5. CI green on `ci/267-fixes`, containing origin/F44's tip. Then send the sha to the lead.

## Tooling faults met (for the coordinator to log)

- The secret-path guard (R-SECRET-BASH-MENTION) matched `*.vault-password` on a Python
  heredoc that names no secret path. It blocked a plain test edit.
- The error-hiding guard (R-ERROR-HIDING) rejects `x, _ :=` where the discarded value is a
  `[]string` or a `bool`, not an error.
- The CCY image gate wants a version bump on every commit of a branch, not once per branch,
  so a series of fixes burns one version number per commit.
