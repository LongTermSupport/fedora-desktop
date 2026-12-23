## 22:43 · action · —

qa-reviewer pass on a66594495 (report filed as subagent-reports/261202-phase3e-qa-review.md): verdict fix-before-merge, two should-fix findings.

- Finding 1, proven red: `TestAFailedRecheckDropsAndBounces/stale` (a forge-held answer gone stale while held, which `Refetch` judges Record) failed with "drops []": the common rejudge deleted it with no ledger entry and no bounce. Fixed in `forgeRecheck`: any verdict other than Deliver at a forge recheck is a drop (`stale` when it names no reason), into the ledger with its bounce.
- Finding 2: no test drove the delivery loop's recheck (prepare with the team's roster). Added `TestTheDeliveryLoopRechecksAForgeHeldItem`.
- The full race run found `TestTheBudgetKeepsAForgeHold` order dependent: past `proto.ForgeChecksPerSender` a check answers forge-rate, in an order the goroutines choose. It now accepts either transient reason.
- The review's notes (no deadline when the ledger refuses a drop; a restored waiting-only ping dropped `expired` with no bounce after the replayed judge; an older link cannot read a forge hold) are recorded in PLAN.md's Phase 3 open decisions.
