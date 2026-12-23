## 13:33 · action · T3.2 — exit-count rule: review faults fixed

An independent qa-reviewer found three faults in `exit-count-read-as-code`, all now fixed.
(1) The rule could not see the fixed probe's real shape: argv bound before the call
(`run([*argv, *chunk])`) and the status read in another function (`rpm_owned(chunk, done)`).
Reverting `rpm_owned`'s check to `not in (0, 1)` stayed green. The rule now also matches an argv
variable bound to a list that starts with rpm (a conditional expression included) and a result
handed to a function of the same file, defined before or after the caller. The fixture gains
three ruleid cases in those shapes, which the old rule missed (red), and a local revert of
`path_probe.py` made the gate red at line 177. It is green on the real file. (2) `< N` and
`<= N` accepted 0, so the signal check `returncode < 0` was flagged. `<` now needs 2 or more and
`<=` needs 1 or more, with `ok` fixture cases for `< 0` and `< 1`. (3) The rule's section of
CLAUDE/QA.md now says it covers rpm in Python only, and that shell and Ansible were swept by hand
with no detector. Report: `subagent-reports/261209-exit-count-rule-fix.md`.

Fault (2) from Task 3.2: an Edit dropped a trailing space and broke a line of
`scripts/qa-exit-count.bash`, which qa-changed caught. Nothing in this repository strips trailing
whitespace from `.bash` files. `scripts/git-hooks/` (pre-commit, commit-msg, pre-merge-commit,
pre-push) holds secret scans, the ccy version gates and the push gates. None of them rewrites a file. The repo has no `.githooks`, no
`.pre-commit-config.yaml` and no `.editorconfig`. The only post-edit rewriter seen is the daemon's
mdformat pass on markdown. Cause not found: most likely the Edit's own old/new strings.
