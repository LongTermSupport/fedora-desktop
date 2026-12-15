# Conformance review: remote-dir-copy repairs that do not cover

Specification 1.1.0, sections 3, 4, 7, 8. Reviewed commits 4dea3ec77 (red 1), 54a229a59 (green 1),
5cf659f0f (red 2), 1511edbf4 (final). Reproduction was in a detached worktree of my own.

## Reproduction

- **Red 1, 4dea3ec77** (fixtures only; the rule is unchanged from its parent). `go test ./ansible/
  -run RemoteDirCopy` fails: got 15 finding lines, want 29. The 14 new flagged cases (lines 151 to
  322) are unreported. Reproduced.
- **Red 2, 5cf659f0f.** Fails: want ends `... 322 335 348 361`, got ends at 322. Reproduced.
- **Green, 1511edbf4.** `go test ./ansible/ ./cmd/qa-ansible/` ok. `scripts/qa-ansible.bash` exits 0.
  Reproduced.
- **Rule loaded.** The pass line of the entry point does not name `remote-dir-copy` (issue #659,
  open, which I confirmed exists). The evidence that the rule ran is the fixture firing in the
  `go test` run, not in the entry-point run. I did not run the report's throwaway proof tree
  through the entry point: that claim is unverified. The report's claim that the entry point was
  green at 54a229a59 is also unverified (not run).

## Verdict

Not ready to issue as written. One finding about the work's scope (Medium), two about the record
(Low). The rule, its proof, the search and the quotations are sound.

## Findings

1. **Medium, work and report. An in-class miss is routed as a clause 3.2 toolchain gap, and no
   owner referral exists.** The Scope decision says the rule does not detect a directory tree
   copied with a `src` that has neither a trailing slash nor `directory_mode`, and calls this a
   clause 3.2 gap. Clause 3.2 gaps are for a class no detector can express. Here a detector exists
   and the rule is narrower than the class sentence the practitioner named. Clause 3.1 requires
   widening; clause 4, last bullet, sends "Leaving a [Rule] narrower than an independent search
   under clause 3.1 showed it should be, where the reason is that the wider check is harder to
   build without [False positives]" to the owner. The report's reason (about 30 single-file
   copies would be flagged) is a false-positive reason, which is that bullet, yet "Decisions
   referred to the owner" lists only the next-wider-rule item. The searcher read every other copy
   as single-file and all of them set a `mode`, so a widening (a `remote_src` copy with no `mode`,
   no trailing slash and no `directory_mode`) may have no current false positives. Resolve: widen
   it, or add the referral quoting that bullet with counts and say why it was not widened.
   Clauses 3.1, 3.2, 4.
2. **Low, report. The Scope decision's ordering is not shown.** The clause requires it to be
   written before the sweep. The report is uncommitted, so the commits cannot show it. Commit it so
   the order is visible, or state where the sentences were first recorded. Clauses 3.1, 3.3.
3. **Low, report. The `ignore_errors` widening is attributed to the search, but the search file
   records no such finding.** The searcher listed no instance with `ignore_errors` (it grepped for
   it in three files only). The report says "the search counted `ignore_errors` among the ways a
   repair can miss". That gap was found in reconciling, not by an instance. The widening is right;
   reword the attribution. Clause 3.1.

## Checked and passing

- Red proof survives as its own commit; commits reachable; the second widening has its own red
  (5cf659f0f) before green (1511edbf4). Clause 3.3 Part A.
- The search was committed with red 1, before any rule change, from the class description alone,
  names two techniques and what each found that the other could not. Clause 3.1.
- Every quotation in the Scope decision and the referral (clause 3.1 widening sentence, clause 3.3
  Part B sentence, section 4 first bullet, section 4 next-wider-rule bullet) is verbatim in the
  specification at the path given. Every search finding is placed. Each part of the class sentence
  is addressed.
- The next-wider rule is named with a reason and correctly referred under the section 4 bullet.
- Sweep scope covers the Ansible directories, exclusions carry no hazard, count 0, nothing
  suppressed or baselined. The rule is in the permanent blocking gate; its identifier resolves to
  CLAUDE/QA.md. Gap #659 is reported, not worked around.

## Confirmation of record findings (revision cebaac512)

Commits 4dea3ec77..1511edbf4 are unchanged, so the reproduction stands. Not re-run.

1. **Finding 1, resolved.** Decision 2 refers the directory-`src` limit to the owner, quotes
   section 4's last bullet (verbatim, allowing for line wrap), and gives counts (0 fixed, 0
   remaining), what stopped it and what to try next. The Toolchain-gaps entry no longer cites
   clause 3.2.
2. **Finding 2, not resolved, and honestly recorded.** The report states the commit order and that
   the Scope decision came after the sweep. It cannot be changed now. Stands as a recorded
   deviation from clauses 3.1 and 3.3.
3. **Finding 3, resolved.** The `ignore_errors` widening is credited to the reconciliation, not to
   an instance the search found, with section 4's "where its bounds sit" as basis.

No new claim in the revision goes beyond what the commits show.

## Second review (fe71865c6)

- **Red 3, 2ad274bbc** (fixture against the unchanged rule): reproduced. `go test ./ansible/ -run
  RemoteDirCopy` fails; got ends `... 348 361`, want ends `... 361 367 380`.
- **Green, fe71865c6**: reproduced. `go test ./ansible/ ./cmd/qa-ansible/` ok;
  `scripts/qa-ansible.bash` exits 0 (the pass line still does not name the rule, issue #659).
- **Report against commits**: red 3 and green 3 figures, the added gates (`run_once`,
  `ignore_unreachable`) in the Rule width and Scope decision lists, the sweep at fe71865c6, and the
  "Later change to the work" note all match the commits. The widening is a reconciliation with the
  qa-reviewer's finding and has its own red before green (clause 3.3 Part A).
- **Findings**: none new. Earlier finding 2 (Scope decision ordering) stays recorded as not
  resolved. Verdict: conforms apart from that recorded deviation.
