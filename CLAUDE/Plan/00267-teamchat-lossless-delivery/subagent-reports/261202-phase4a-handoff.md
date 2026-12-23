# Plan 00267 Phase 4: handoff after Task 4.1a and most of 4.1c

Branch `ci/267-phase2`, worktree `untracked/wt267`.

## Done

- CI on fcf2a4210 was still in progress at the start (run 46988133588); `go test -race ./internal/teamchat/...` on it passed.
- **4.1a delivered** (`state.Store.Delivered`, `OutgoingRoom`, `AddBounce`; engine `receipt`
  in `prove`/`findLate`, `handTo`, recv `choose` and `Ack`, settle's per-item func now returns
  an error). Red runs journalled.
- **4.1c bounced, three of four points** (`state.Store.Lost`; `redact` in `apply`,
  `unrendered` in deliverloop, `loseRestored`/`dropRestored` in recv). Red runs journalled.
- PLAN.md: Task 4.1 split into 4.1a-d with status; new "Open decisions (Phase 4)" section.
- ccy 3.124.294, container 2.84.294, changelog entry (both slices).

## Left

- CI on this commit: check `qa.yml` runs by head_sha.
- 4.1c removal: an owner decision first (PLAN.md Phase 4 open decisions: Remove deletes the
  store and its owed receipts).
- 4.1b held (C2's list: not live, missing, rate/budget, full; once per reason, after N minutes),
  4.1d recorded (row 37).
- qa-reviewer pass on Phase 4, then Phase 5.

## Tooling faults met (for the coordinator to log)

- The post-edit Go lint denies every interim edit of a multi-edit change (a signature change
  across files is reported as a failure per edit).
- The comment guard reads "no longer passes" (a judgement) as changelog narrative.
- The background-process advisory and the plan-edit advisory again tell a sub-agent to manage
  session crons.
- `mkplan.bash --journal` still prints "wrote a action entry".
- Two background test runs written to the same log file interleave silently (my error, but no
  guard notices a second writer).
