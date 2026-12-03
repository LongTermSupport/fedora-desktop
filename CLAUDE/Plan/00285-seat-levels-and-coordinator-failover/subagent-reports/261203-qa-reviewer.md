## QA Review: Plan 00285 (design-only plan folder and README row, uncommitted in wt419)

**Verdict**: FIX-BEFORE-MERGE (no blockers; 4 things to fix, 3 nits)

### Should fix

1. **The dedupe report cites the wrong section.** `subagent-reports/261203-dedupe-scout.md:29` says "DESIGN.md section 8.7 gives the reason" the plan stays separate from 00207. Section 8.7 is the wound-down team; the reason is in **8.9** (`DESIGN.md:431-435`). Fix: change 8.7 to 8.9.

2. **PLAN.md has no `## Dependencies` section, and two different "D4"s are easy to confuse.** The plan waits on three other plans:
   - Plan 00282 D4 (Task 1.13, F6)
   - Plan 00283's wound-down decision (Task 0.4, Task 1.11, F10)
   - Plan 00270 (Task 0.3)

   They are only scattered through the task text. The `PlanWorkflow.md:336` template has a Dependencies section. The wound-down decision is 00283's **D4** (`00283.../PLAN.md:173`), but `DESIGN.md:416` and Task 0.4 only call it "open decision on its wound-down state", next to 00282's D4. Fix: add a Dependencies section naming 00282 D4, 00283 D4 and 00270, and write "00283 D4" in DESIGN 8.7 and F10.

3. **The damper arithmetic is wrong.** `DESIGN.md:202-204` says a primary up six minutes and down fourteen "moves the team twice, not all day". Takeovers are never capped (`:199`, E12), and hand-backs are capped at 2 per 6 hours. In one window that gives takeover, hand-back, takeover, hand-back, takeover: five switches. The cap then resets, so about 8 hand-backs a day. Fix: say "at most two hand-backs, so five switches, in six hours, instead of one cycle every twenty minutes".

   A related gap: the marker goes up at `present_readings` (3) and the hand-back comes at `return_readings` (5) on the same run (`:178-180`). So "write your handover note now" (`:187`) gives the stand-in about 2 minutes. Say so, or make the counts separate, because OQ2 (`:537`) treats the note as the cost of each switch.

4. **Two dedupe candidates are dropped without a word.** The scout named 00211 (questions-room power levels, "same deliverable") and 00196 (coordinator role, In Progress) (`dedupe-scout.md:12-13`). DESIGN 8.9 covers only 00207, 00225, 00283 and 00270. Every switch is a power-levels write on the questions room (E7, `:304-305`), and 00211 R5 reads those back. Fix: add one line each to 8.9 saying how they relate, or why they don't.

### Nits

5. **E11 and E12 are only in the table.** They appear only at `DESIGN.md:653-654`. Every other call is tagged where it is argued. Fix: add "(E11)" at 8.4 (`:359`) and "(E12)" at the damper paragraph (`:199`).
6. **Stale line references in the review report.** `261203-design-review-general-purpose.md` cites `DESIGN.md:118-126`, `:23-31` and so on, which point at the draft it reviewed, not the revised file. Fix: add one line at its head saying the line numbers refer to the pre-revision draft.
7. **"Retired" can't happen.** `DESIGN.md:135` and `:465` treat a "retired" primary or standby as absent at once. But `:223-224` refuses retiring either declared seat, so the case can never occur. Fix: drop "retired", or say it covers a declaration edited first.

### Checked and clean

- **Public-repo leaks:** I grepped all 5 files plus the journal stub for absolute paths, `untracked/`, worktree names, IPs, handles with real values, room IDs and `@`-mentions. Nothing found: only `<repo>`/`<team>` placeholders and the commit hash `effd39184`. `lts-agentic-teamchat` already appears in 8 tracked files.
- **Links and anchors:** every relative link and in-document anchor in the 5 files resolves (checked with a script).
- **Numbering:** OQ1-OQ9, E1-E14 and F1-F10 are all defined and match between PLAN and DESIGN. PLAN Task 0.1's gating set (OQ1, 2, 5, 6, 7; OQ8 and OQ9 asked with them) matches `DESIGN.md:515-517`, and Task 3.1 (OQ3, OQ4) matches too.
- **Review counts:** "four blockers and fifteen further gaps" matches the review (findings 1-4 and 5-19).
- **Claims about other plans:**
  - 00207 is Not Started and has a deployer role.
  - 00225 is Not Started.
  - 00270: the teamchat repository exists and is empty (GitHub API: "This repository is empty"). Source issue #18 is open with that title.
  - 00282 D4 is still open (`00282 PLAN.md:3,572`), as DESIGN and F6 say.
  - 00283 D4-D7 are open.
  - The coordinator skill's "verified word" rule is at `SKILL.md:270`.
  - `hooks-daemon-plan-fact-checker` exists, and the tick's `lxc-online` file exists in `tc/health`.
- **Structure:** status header, Created, Owner (`dev`, as in 00282/00283) and Priority are present. The README row is under Active, with the same status text as the header. All tasks are ⬜. PLAN.md is lean (134 lines). Times in DESIGN are system parameters, not schedules.
- **JOURNAL:** it is not empty as the brief said. It holds the `mkplan.bash` scaffold entry, which is correct.
- **Placement:** design only, no code, nothing for the IaC graph.

### Mechanical gates

Not run, as you instructed: `qa-all.bash`, `plan-qa --sweep`, syntax-check (no playbooks changed). No conditional gates apply: no helpers, extensions or ccy files changed.