# qa-reviewer: ci/265-medium, f08302e80..5189f6fa5 (R75 forget, #444, R89)

Verdict: FIX-BEFORE-MERGE (documentation drift only; the code is sound).

## Should fix

1. `seats forget` was missing from the agent-bus guide (`docs/agent-bus.md`, beside `seats abandon`): only `usage.txt` and the changelog named it. Fixed: a forget block after abandon's.
2. `seats abandon`'s known-team refusal changed its wording ("If its server will never answer
   again" became "If the team is gone for good") with no changelog line. Fixed: a line in the
   3.124.452 entry.

## Nits

3. "Built on ci/265-medium" was read as wrong (the reviewer took the commits to be on `v2-smoke`).
   Not changed: the commits are on the detached worktree pushed to `ci/265-medium`; `v2-smoke`
   landed on F44 at 9cc09a111 before this work, so the ticked criterion stands.
4. A cc seat record's `dir` was checked only for shape, so a record planted from a container
   could point the host's rows at another project's transcript. Fixed (with the correctness
   review's finding 2): the directory must be in the checkout, read and written.

## Checked and clean (reviewer's words, summarised)

Version bumps and their comments and changelog entries; the downgrade claim backed by
`DisallowUnknownFields`; the tests go through the real code (SyncHostSession then SeatRan with
the ccy transcript removed; forget at store and verb level; the bash check greps the real log
line); fail-fast joins; the stale Phase 4 removal; no install-specific names.
