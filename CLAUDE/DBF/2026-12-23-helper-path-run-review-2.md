<!-- The defence-before-fix:conformance-reviewer agent's second review, committed verbatim from the
reply the hooks daemon saved, but for one change: the worktrees directory in its last line is
replaced by <worktrees> (public repository). The project's markdown formatter reflowed the layout
on write; no word changed. The agent has no Write tool, so it returned the
review in its reply. -->

**Verdict: conforming, with one recorded deviation and one minor report inconsistency. The work has no open finding.** The deviation is the Scope decision written after the sweep, which cannot be repaired.

**Reproduction**

I used detached worktrees with literal paths and removed them afterwards. The gate is `scripts/qa-path-run-import.bash` and the command tests are `go test -count=1 ./cmd/qa-path-run-import/`. I ran `qa-changed.bash` and `qa-all.bash` on none of the commits, as instructed.

| Commit                | Run      | Result                                                                           |
| --------------------- | -------- | -------------------------------------------------------------------------------- |
| `ff7bcfb7e` (red 1)   | gate     | Exit 1: "failed its fixture ... missed lines [49]" (`import_before_its_insert`). |
| `0cb7ff2ad` (green 1) | gate     | "proved: path-run-import-unbootstrapped", "passed: 448 failed: 0", exit 0.       |
| `ec90b28e3` (red 2)   | gate     | Exit 1: "missed lines [59]" (`import_after_a_removal`).                          |
| `3c826d5dc` (final)   | gate     | "proved: path-run-import-unbootstrapped", "passed: 448 failed: 0", exit 0.       |
| `3c826d5dc` (final)   | Go tests | `ok ... qa-path-run-import 27.9s`.                                               |

- Each green run shows the rule proven against its fixture in that run, so a green here means the rule ran.
- 0 findings in 448 files at both greens. The tightened rule flags no real file that was silent before, and the two widenings found nothing new in the tree, as the report says.
- The fixture now holds both red cases. `import_before_its_insert` is at lines 46-52 and `import_after_a_removal` at lines 55-61. The rule diff is `pattern-not-inside` of `sys.path.insert(...)` or `sys.path.append(...)` followed by `...`. The function-wide exclusion and the `sys.path.$CALL` credit are both gone.
- Each red is its own commit, with the unchanged rule failing, followed by a separate green commit (clause 3.2/3.3 proof discipline).

**Finding 3 (work), resolved**

- The widening followed the order red, green, red, green.
- `CLAUDE/QA.md` now states what is credited: insert and append only, and a call after the import does not count.
- It also states the files left out on purpose, the unpinned directory (the rule does not check which directory the call adds), and the uncovered executable-without-`__main__` case.
- The documentation shipped with the rule resolves its identifier (clause 3.3).

**Record findings**

- **Finding 1 (report): resolved.** The Original defect section now says the depth test passes at `32e28b5b2`, with the `git archive` explanation. The reproduction test is `test_changed_plays_runs_by_path_from_outside_the_checkout`. This matches my first review.
- **Finding 2 (report): resolved as far as it can be.** The Scope decision opens with an honest statement of when it was written: not before the sweep. The order cannot be repaired now. It stays a recorded deviation from clause 3.1's ordering, with no work consequence, because the sweep covered all 59 files and the later reconciliation changed nothing.
- **Finding 4 (report): resolved.** Referral 2 now says plainly that a known part of the class is unpinned. It quotes the section 4 bullet and gives the count fixed (0), the count remaining (0), what stopped it, and what to try next.
- **Finding 5 (report): resolved.** The 448 reconcile with the 453 tracked files, the fix form is spelt as it appears in the files, and Technique 3 is recorded as chosen after the rule and covering `tests/` only.
- **Quotations (clause 3.1): verified.** I checked all of them against `SPEC.md` 1.1.0, on whitespace-normalised text because the spec wraps lines. Every quotation is verbatim: the clause 3.1 widening sentence, "the next wider [Rule] that was not built, with the reason", the Part B question and sequence, and both section 4 bullets. There is no clause 3.1 reading failure.

**New finding (report, minor): stale statement of what is credited.** The revised report contradicts itself.

- Scope decision, in-class miss (line 186): "The rule credits any earlier `sys.path` call." Decisions, referral 2 (line 280): same wording.
- Rule section (line 59) and `CLAUDE/QA.md` correctly say only `insert` and `append` are credited.
- Fix: say "any earlier `sys.path.insert` or `append`" in both places. The unpinned-directory argument is unchanged.
- Clause 3.1/3.3 do not require more. The report should simply not claim what the commits no longer show.

**Also stale, trivial:** the last line of the Conformance review section says the second review is "pending". It should record this review's outcome when committed.

**What is fine**

- The rule width, the named next wider rule with its reason, the independent search with its technique split, and the referrals are all as in review 1, on unchanged commits. I did not re-run the original reproduction.
- The sweep scope is 448 files, with `--timeout=120` noted.
- All 59 files are fixed by pattern, with checks listed. No suppression, baseline or `noqa` was used.
- The gate is blocking with a stable identifier. The original defect was fixed last, with a reproducing test.
- The Toolchain gaps section records the brief-rule breach (a Python heredoc used for the `checks_test.go` edits).

**Open item for the owner (already in the report):** executable files with no `__main__` block, and a standing check for non-`parents[N]` inserts.

No commits, branches or tags made. The detached worktrees are removed. Two scratch output files remain under `<worktrees>/` (`rev2-seq.out`, `rev2-red.out`). They are untracked and can be deleted.
