# Plan 00267: handoff of the duplicate-line fixes, second part

Continues [261203-fix267-handoff.md](261203-fix267-handoff.md). Worktree: a detached checkout
pushed to `ci/267-fixes` after every commit.

## Done

| Step                       | Commit    | Note                                                                          |
| -------------------------- | --------- | ----------------------------------------------------------------------------- |
| Fix 01, teamsync half      | 207d76830 | budget `admit` bounded by `proto.HoldBy`; behaviour red of the bound recorded |
| Fix 03                     | a50c1cd7a | engine `writeFitting` writes the part of a refused batch that fits            |
| PLAN.md section, journal   | a50c1cd7a | three journal entries on 2026-12-03                                           |
| Reviews and their fixes    | dab2b1660 | both reports in this folder (`261203-fix267b-*-review.md`)                    |
| Merge of origin/F44 (.390) | 21f85380a | ccy 3.124.391, container 2.84.391; both changelog entries kept                |
| CI fix: project rule       | b98b06583 | `project_leakcheck_once` on fix 08's restart test: two subtests now           |

## Left

1. CI on `ci/267-fixes` at b98b06583 (or this handoff's commit): the run at 21f85380a failed
   only on the go job's project rule above; its `rest` job was still running when it was
   superseded, so a `rest` failure is still possible. Green: report the sha.
2. Open for the coordinator (PLAN.md's Review line, journal 030857Z): fix 08's skip by ping and
   addressee loses the recorded receipt of a second, distinct on-time answer; after a partial
   write the rest is re-judged without the written part's reservations; recv hands a
   limit-held item before its slot when its content is in memory.

## Tooling faults met

- A Write of a commit-message file to the main checkout's `untracked/scratch/` is refused by
  the cross-worktree guard while that is the scratch location the hooks name; a worktree's own
  `untracked/scratch/` works.
- The background-process advisory asks a subagent to create a watchdog cron, which a
  subagent's crons belong to the coordinator's session; not done.
