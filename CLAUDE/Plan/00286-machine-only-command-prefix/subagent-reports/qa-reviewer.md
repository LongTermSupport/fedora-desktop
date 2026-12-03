# Plan 00286: qa-reviewer report (first draft of the plan)

Saved from the qa-reviewer agent's inline reply; the agent has no Write tool.

**Verdict**: FIX-BEFORE-MERGE (structure and README row fine; three design problems).

## Should fix

1. **Detector coverage** (PLAN.md detector section). Reading `go_command_dest`, copy/template
   tasks and Dockerfile `COPY` misses links: Dockerfile:587 (`pingbus-status-line`),
   Dockerfile:479 (agent-browser names), `ccystart.go:60,66` (pingbus, teamchat),
   `entrypoint.sh:476` (`ccy-claude`), and playbook `file: state: link` tasks. An unseen
   command passes silently. Fix: add these routes; print `COVERAGE: n of m`.
2. **Defence Before Fix order.** The plan renamed #484's commands in Phase 2 and made the rule
   blocking in Phase 3; the rule is red, sweep, blocking, then the original. Fix: #484's renames
   last, with or after the blocking step, or record an owner waiver.
3. **Count "28 on PATH" is wrong.** `pingbus-status-line` is linked onto the image's PATH
   (Dockerfile:587): 29 in all. Fix the count and the off-PATH list ("host only").

## Nits

4. Task 1.2 "GoProjectRules.md or QA.md": the gate is a repo QA gate, so QA.md.
5. Plan 00280 Task 1.1 names a Go command `_ccy-session-token-failover`; Go skips `_`
   directories, so cross-reference 00280 so its source directory is not `_`-named.
6. Plan 00270 does not mention #484's ordering; add the dependency there too.
7. JOURNAL holds only the scaffold; record the inventory method and the 3 Dec request.

## Checked and clean

Plan structure, README row, no time estimates; no install-specific names; section totals add
to 123; Task 2.1 takes both ccy and container bumps (and `lib/token-usable.bash:19` means the
launcher bump for `ccy-token-usable`); meta-deploy via `deploy.bash` is right; agrees with
#484 and Plan 00280. `plan-qa --sweep`: no findings for 00286. qa-all not run (sub-agent).

## Response (plan author)

1. Fixed: detector section lists `get_url`, `file: state: link`, Dockerfile `RUN` redirects
   and `ln -s`, templated dests need a row naming play and task, run-time links are marked
   rows, `COVERAGE: n of m`, and `triage.bash` diffs the real PATH as the completeness proof.
2. Fixed: `ccy-token-usable` moves to Task 3.1, the commit that makes the gate blocking.
3. Fixed: 29 per install location; with `wl-paste` and `entrypoint.sh` exempt by kind and two
   v1 tools left to Plan 00282, 25 to rename. Inventory note added.
4. Fixed: QA.md.
5. Fixed: one-line note in Plan 00280's rules section.
6. Not changed in 00270 in this round: the ordering is recorded in this plan's Coordination
   section and in #484. Adding it to 00270 is left to the coordinator (other seats are editing
   00270), and is reported to them.
7. Fixed: journal entry added.
