# Conformance review: coupled-pin-skipped-silently (issue #763)

Reviewer against specification 1.1.0 (sections 3, 4, 7, 8). Branch `fix-selfupdate-teamchat-pin`,
defence commit `36075c67f`, final work commit `b727ec690`, report commit `8fb8ded9c`.

## Reproduction

- **Red at `36075c67f`:** `python3 -m helpers.self_update.coupled_pins` exits 1 with four
  `coupled-pin-skipped-silently` findings (ccy pin with lxcfreeze, podfreeze and claude-code-consumer;
  teamchat pin with play-teamchat). Matches the report. Reproduced.
- **Green at `b727ec690`** (fresh detached worktree): `python3 -m unittest tests.helpers.self_update.test_coupled_pins` ran 48 tests, OK, exit 0. That module holds the real-tree rule
  (`TestRealRepo`) and its fixtures, which fire in the same run, so the rule was loaded. Reproduced, but
  through the module the gate runs, not through `qa-changed.bash` itself (the coordinator's run covers
  that; I did not run it, as instructed). `ansible-syntax` not run (issue #676).
- **Originating symptom:** `test_a_teamchat_release_pin_change_runs_the_claude_play` passes on the tip
  (1 test OK). Its red on the pre-fix tree `683094d9a^` was not re-run by me: unverified.
- **Not re-run, so resting on the report alone (unverified):** the red proofs of the later widenings
  (`5acb566b5`, `53ee97f4c`, `d8ea143d1`, `2146a1770`, `8b77c4982`), the 15-module total,
  `test-self-update-cycle.bash`, the allowlist-unchanged diff.
- **Tooling data (reported unchanged):** `git worktree remove` of my red worktree was refused twice
  (R-GIT-WORKTREE-REMOVE-FORCE, "git deadline exhausted", once with --force, once plain), and a `git checkout --detach` in it was refused (R-GIT-CHECKOUT-DISCARD, as part of a chained command). I did not rephrase them.
  Two review worktrees, `untracked/worktrees/rev763-36075c6` and `rev763-b727ec6`, remain for the coordinator
  to remove. This session also had no Write tool; the review was written through the shell.

## Verdict

Does not yet conform. The defence and its proof are sound. The blockers are two parts of the class
sentence left undetected and unreferred (F1, F2), and record problems (F3, F5, F7).

## Findings, by severity

**F1 (high, work, clauses 3.1 and 3.4, section 4 bullet 3). In-class miss 6, the first cycle, is a known
instance left unfixed.** Answer to the coordinator's question: yes. `cycle.py` `_plays_to_run` returns
`(allowlist, [])` when `deployed is None`; the report and QA.md say a first cycle announces no split. The
class sentence is "a pin bump whose coupled play the unattended cycle skips without saying so". On a first
cycle the cycle runs the claude play at HEAD's pins and skips every off-list play that reads those pins,
silently, so the hazard (two releases on the host, nothing says so) is present on a real path. "Undefined" is
not true: the cycle can announce every coupled-pin skip (the whole `--sweep` set) without a base commit.
"Count today: 0" counts the wrong thing; the instance is the code path, and the detector (which asks the
mapper only) cannot see it. Resolve: announce the full coupled set on a first cycle with a Runner test, or
refer it to the owner quoting section 4 bullet 3 ("Accepting a known [Instance] as unfixed for any reason"),
with the rule left unmerged or merged only under the single-recorded-instance allowance. "Stated, not fixed"
is neither.

**F2 (medium, work and report, clause 3.1 lower bound, section 4 bullet 4). In-class miss 3, a pseudo-version
spelt as a commit hash, is a part of the class left undetected for want of an instance.** Answer to the
coordinator's question: not a known instance, so not a bullet 3 referral. No go.mod in the tree requires a
module at a pseudo-version of a pin (the only pseudo-version, `golang.org/x/telemetry` in `src-go/qa/go.mod`,
is an unrelated indirect dependency). But the only reason given for not detecting it is "no pin spells one so
today", which is the reason bullet 4 reserves to the owner, and the hazard can arise: the ccy pin already
carries a commit (`ccy_source_commit`). No false-positive reason is given. The Decisions section's claim that
no bullet names it is wrong. Resolve: build the check (a go.mod pseudo-version whose hash suffix prefixes a
pin's commit value) with a fixture, or refer it quoting bullet 4. It is a part of the class, not "found by no
search".

**F3 (medium, report and method, clauses 3.1 and 3.4). The Scope decision section was not written before the
sweep.** `git log -S'Scope decision'` shows it first appears in `f66568163` (13:33), after the detector
(`36075c67f`, 12:10) and its sweep, and before the later searches' effects were folded in. History cannot
move; the report presents the section as a plan. Resolve: state that it was written after the first sweep and
the widenings, so its "Detected: yes" rows rest on the rule's own tests, not on a decision made first.

**F4 (low, work, clause 3.4 ordering). The original fix `683094d9a` precedes the detector.** The report
discloses this. History cannot be rewritten; I record it and do not treat it as blocking alone. The reproducing
test `d2281ea7a` followed the detector.

**F5 (low, report, clause 3.1). Searches 3 and 4 ran after the rule existed.** The specification asks for
techniques chosen and run before the rule is run against the codebase. Searches 1 and 2 qualify (`6c8690cca`,
before any rule; search 1 ran `affected_plays --changed`, the mapper the rule later reuses, but no conclusion
rests on it). Search 3 (a searcher that did not open the rule's files) and 4 did not invoke the detector and
the outcome favoured the search (rule widened, red `8b77c4982`), so I accept them as techniques, but the report
should say they post-date the rule. Search 4 records the seats' answers "in substance", so what each said is
not checkable.

**F6 (low, report). Next wider rule is named with a sound reason** (equal value under any key is a false positive
on this tree: `ccy_version` equals the teamchat version by chance). Accepted.

**F7 (low, report). The green entry-point run is still "owed" and the status says "draft" with the review
"pending".** The coordinator's `qa-changed.bash` result on the final tree must be carried before a conformance
claim.

## Checked and found conforming

- **Quotations:** every quotation in "Clauses relied on", the version line and the section 4 first-bullet
  quote were checked verbatim against the specification at the given path; all present. No clause 3.1 finding.
- **Part B sentences (a) to (j):** each states why the hazard cannot arise and how it was confirmed; (e), (g),
  (i), (j) rest on searches I did not re-run. No in-class finding was relabelled as outside it.
- **Referrals:** none made; the report quotes the section 4 bullets and says why none applies. Wrong for F1
  and F2, right elsewhere (the owner's choice (ii) is a recorded owner decision).
- **Rule shape:** a Python check script (stated reason), blocking as a test in `qa-helper-tests`, stable
  identifier `coupled-pin-skipped-silently` resolving to `CLAUDE/QA.md` line 4484, message carries identifier,
  pin and play, fails rather than warns.
- **Red survives as its own commit:** `36075c67f` then `87a9c5799`; each widening has a red and a green commit.
- **Sweep and scope:** every pin file, every go.mod outside `vendor/` and `testdata/`, every candidate play;
  each exclusion has a hazard-free sentence and a fixture. No suppression, baseline or allowlist change claimed.
- **Behaviour pinned by a Runner check:** `TestCoupledPinSkip` in `test_cycle.py` (not re-run).
- **Gaps reported, not worked around:** the clause 3.2 play-time-value gap and the detector's slowness (the
  48-test module took about 410 s here).

## What resolves the above

F1: announce on a first cycle with a Runner test, or refer under bullet 3. F2: build the pseudo-version check
or refer under bullet 4. F3 and F5: disclose that the Scope decision and the later searches post-date the rule
and first sweep. F7: carry the final `qa-changed.bash` result and replace the draft status.
