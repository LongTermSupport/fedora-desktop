<!-- The defence-before-fix:conformance-reviewer agent's first review, committed verbatim from the
reply the hooks daemon saved, but for one change: the checkout path in the "Files:" list is
replaced by <checkout> (public repository). The project's markdown formatter reflowed the layout
(table alignment, wrapping) on write; no word changed. The agent had no Write tool, so it returned the review
in its reply; the files it lists are untracked scratch and are not committed. -->

**Verdict: not yet conforming.** The reproduction passes. Five findings stand, and two of them are about the report.

**The review file is not written.** I had only Read and Bash in this session, with no Write or Edit. The rules forbid file content through Bash, so I did not create `CLAUDE/DBF/2026-12-23-helper-path-run-review.md`. The full review is below for you to put in that file. I made no commits, branches or tags, and I removed my three detached worktrees (red, green, and the red-test commit).

## Reproduction

| Run                                                       | Result                                                                                                                   |
| --------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| Red at `0458f5f0a`, `scripts/qa-path-run-import.bash`     | "proved: path-run-import-unbootstrapped", 91 findings, "passed: 388 failed: 59", exit 1.                                 |
| Green at `7b26ac585` (same gate)                          | "proved: path-run-import-unbootstrapped", "passed: 448 failed: 0", exit 0. The proof line shows the rule was loaded.     |
| Technique 3 script                                        | Red: 167 ran, 7 bad. Tip: 167 ran, 0 bad.                                                                                |
| Original symptom, `tests.helpers.test_path_run_bootstrap` | Both tests pass at `7b26ac585`. At the red-test commit `32e28b5b2`, `changed_plays.py` fails with `ModuleNotFoundError`. |
| Entry point (`qa-changed.bash` / `qa-all.bash`)           | **Unverified.** These runs are held for load, as the report says.                                                        |

At the green commit I used a fresh worktree rather than `git checkout --detach`, because the daemon refused the checkout and I did not rephrase it. The sweep fixes are insert-only and add no suppression.

## Findings

1. **About the report, clause 3.3 Part A.** The report says `test_every_runnable_file_inserts_the_checkout_root` fails at `32e28b5b2` with "no sys.path insert found". It does not. At that commit the output is `.F`: only the by-path test fails. About 85 test files already carry a `parents[N]` insert, so the depth test passes vacuously. Fix the sentence to say that test is not a red proof, and name which test is.

2. **About the report, clause 3.1 and the Scope decision.** The report exists only in the final commit, `7b2f4f4cd`, after the sweep. The commits do not show a Scope decision written before the sweep, and the report doesn't say it was. Either point to an earlier record or state that the section was reconstructed afterwards. All five quotations match the specification verbatim.

3. **About the work, clause 3.3 Part B and clause 3.6.** The exclusions and gaps behind the rule's width are recorded only in the report, not in the rule's Remediation docs (`CLAUDE/QA.md`, "path-run-import-unbootstrapped"). These are:

   - the no-`__main__` exclusion and its sentence;
   - the next wider rule (executable files with no `__main__` block);
   - the fact that any earlier `sys.path` call is credited, even one that does not name the root.

   The docs say the insert must come "before the import". The rule's function-level credit, `def ... sys.path.$CALL ...`, appears to allow a call after the import in the same function, and `$CALL` accepts any method such as `remove`. I could not probe this: probe files could not be written with my tools, so it is **unverified**. Probe it, then either tighten the rule or correct the docs.

4. **About the report, section 4.** The two owner referrals quote the right section 4 bullets. Referral 2 hedges: "Fixed 0, remaining 0" next to a standing gap that no check holds. That is acceptable, but it should say plainly that the gap is a known unpinned class. Referral 1 is correctly the owner's call, since no instance exists today.

5. **About the report, minor.**

   - **Scan count:** the 448 files scanned do not obviously reconcile with 453 tracked `.py` files, 12 of them in `.semgrep/`, so the scope statement should show how the gate arrives at 448. I did not resolve this.
   - **Fix form:** the report says `Path(__file__)`, but many fixes use `pathlib.Path(__file__)`.
   - **Technique 3 timing:** it was chosen after the rule ran, and it covers only `tests/`. It is a valid confirmation, but it is not one of the two pre-rule techniques.

## Checked and fine

- **Red proof:** it is a commit of its own, and the original is fixed last (`7b26ac585`).
- **Fixes:** 59 files fixed across the four fix commits (49, 7, 2 and 1).
- **Search:** the searcher's file was committed before the rule existed. The rule found three instances the search missed, and none the other way round.
- **Identifier:** `CLAUDE/QA.md` has a section for it, and `scripts/qa-gates.tsv` carries the blocking row.

Files:

- `<checkout>/untracked/scratch/s-20261219T115819Z-8487a890/rv708/red.txt`
- `<checkout>/untracked/scratch/s-20261219T115819Z-8487a890/rv708/green.txt`
- `<checkout>/untracked/scratch/s-20261219T115819Z-8487a890/rv708/t3-red.txt`
- `<checkout>/untracked/scratch/s-20261219T115819Z-8487a890/rv708/t3-tip.txt`
