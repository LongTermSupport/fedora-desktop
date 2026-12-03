## QA Review: Plans 00269 (Task 4.1 and full diff), 00271 (Task 4.3), and the range f08302e80..54afbc144

**Verdict**: FIX-BEFORE-MERGE. One item is a hard-rule question, and the owner has to settle it.

### Scope 1: the range f08302e80..54afbc144

**Blocking (HARD RULE: Defence Before Fix)**

1. **Task 4.1 is ticked while two known instances are allowlisted "pending the owner".** The allowances are at `src-go/qa/rules/seatnumbertext.go:26` (`parkCommand`) and `src-go/qa/seattext/allowed.tsv` (the `docs/agent-bus-lxc-members.md:555` row).
   - CLAUDE.md: "Leaving a known instance unfixed, suppressing or narrowing a rule is the owner's decision, never the agent's." Decision 4.1-a is raised but not answered, and the rows already ship. The record is honest about that, but the order is reversed.
   - The allowance is also broader than its stated reason. It is function-level, so it covers `hot/teamchat.go:205` and `:212`, which call `parkCommand(r.team, handle)` with the real handle filled in. The reason only talks about a handle that cannot be found ("has no ccy-teams verb that finds the handle"). At those two lines the handle is known and printed for a person to type.
   - Commit e09aa25f0 also moved `v2ParkNoAdmin`'s own `--handle <handle>` text into the allowed function (`hot/teamchat.go:53,185`), so the allowance now covers one more site than before.
   - Fix: either get the owner's answer before this lands, or set Task 4.1 back to blocked on 4.1-a and note in the plan status that the rows are not yet approved. Either way, make the reason in `seatnumbertext.go:26` name lines 205 and 212.

**Should fix**

2. **The sweep stopped at the rule's tree boundary, but the plan says the class was swept.** The same pipe, `member reissue --team … --handle <handle> … | teamchat seat place-issued`, is printed to a person (a sudo operator) by `src-go/internal/teamchat/admin/rotate.go:32,34,177,182`. `reissue.Command` (`internal/teamchat/reissue/reissue.go:17`) is shown by `health/view/view.go:126` and `member/engine/status.go:406`.
   - These sit outside `seatTextTrees` (`seatnumbertext.go:18-21`), so the gate cannot see them.
   - "Agent-facing (teamchat)" covers the engine status line. It does not obviously cover teamchat-admin's operator output.
   - Fix: add these to decision 4.1-a, or record in the GoProjectRules "Not caught" paragraph (`CLAUDE/GoProjectRules.md` ~4337) that teamchat-admin's operator text is out of scope.
3. **The sweep counts disagree.** The journal (`045349Z-action-98c6b5.md`) says "four Go findings and one doc finding" but lists three Go items. PLAN Task 4.1 says "the sweep found three more". `grep -- --handle` over the non-test files of the rule's trees finds `hot:171`, `seatadd.go:124` (an argv slice, not text) and `memberadmin.go:55` (argv). Fix: name the fourth finding, or correct the number.

**Checked and clean**
- Detector: `TestFindingNamesEachShape` has three red rows plus one negative row (`"the --handle flag takes…"`). The fixture `badseattext/bad.go` gained two `want` lines. The `qa/seattext` and `qa/rules` tests pass. `qa-seat-text.bash` prints `✓ seat-number-text: 92 file(s) … (11 allowed line(s))`.
- `notPlaced` (`seatadd.go:175`) is used by both the add path and the reissue path (`lost.go:197`). Its claim "the next add offers to recover it" matches S30 (`lost.go:65,94`). The test both asserts the new wording and rules out the old one.
- `TestChooseTeamsRecoversALostSeatThroughTheRealAdder` passes. It goes through `app.go:231` to `Adder.NewSeat`. The new-seat row and the no-seat outcome share `chooser/teamchat.go:195`, so one path covers both.
- 00267 `TestQX1APagePartlyWrittenKeepsItsFloodSlots` passes. Its red result (5 of 10 when the call is removed) is recorded in the journal. I did not re-run that mutation, because doing so means editing code.
- Version bump: `qa-ccy-version-bump.bash 3c35b0b06 54afbc144` passed ("the ccy and container versions move with every ccy change"). `hot` and `seatadd` are part of the host `ccy-teams`, and `play-claude-yolo.yml` is queued in `meta-deploy.list`.
- Docs: `GoProjectRules.md` catalogue row and rule text are updated. The `CLAUDE/QA.md:161` row describes the shapes by reference, so no change is owed there.

### Scope 2: Plan 00269 full diff

**Should fix**

4. **The plan index row is stale.** `CLAUDE/Plan/README.md:61` still says "Task 4.1 blocked on Plan 00265 Task 4.2". The PLAN status now says 4.1 is done and 4.1-a is open, so the row has to match. This is the same kind of drift as finding 4 of the earlier review. `plan-qa --sweep` does not catch it.

No new findings against the earlier pass (261202). Its findings 2 and 3 (the code still printing a pipe, and the docs test) are covered here. Finding 2 is closed by `notPlaced`.

### Scope 3: Plan 00271

No findings.
- The Task 4.1 claims check out. `e1b561cec` is on `origin/F44`. `git grep origin/F44` shows `kit/skill.txt:92,129` and `kit/coordinator.txt:182,192` teaching `permalink` and `--digest`.
- The changelog has entries for 3.124.88–91 and 3.124.169.
- `play-claude-yolo.yml` and `play-teamchat.yml` are both queued in `meta-deploy.list`.
- Task 4.2 (the proof run) stays open, which is correct.
- Unrelated to 00271: `docs/ccy-changelog.md` holds two numbering lines with duplicate headings (for example 3.124.91 at lines 341 and 1168).

### Mechanical gates
- **qa-all.bash:** not run. A sub-agent is barred from the full suite (R-SUBAGENT-FULL-QA). I ran the targeted gates instead: `qa-seat-text` passed, the Go tests for `qa/seattext`, `qa/rules`, `teams/seatadd`, `teams/hot`, `teams` and `teamsync` passed, and `qa-ccy-version-bump` passed on the range.
- **plan-qa --sweep:** 37 findings, 2 of them blocking (plans 00244 and 00238). None are in 00267, 00269 or 00271.
- **syntax-check:** not triggered, because no playbook changed.

**One side effect of mine:** I sent the plan-qa output to `/workspace/untracked/scratch/planqa-269.txt` with a shell redirect. That is a write I should not have made. It is a scratch file and can be deleted.