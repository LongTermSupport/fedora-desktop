# Fixing the exit-count-read-as-code rule after review

An independent qa-reviewer found three faults in the rule `exit-count-read-as-code` on branch
`ci/286-triage-rpm-count` (tip 1b4ce32e2). All three are fixed in `.semgrep/exit-count.yml`, its
fixture `.semgrep/exit-count.py` and `CLAUDE/QA.md`.

## 1. The rule could not see the probe's real shape

The rule needed the rpm literal as the call's first argv element, and the `.returncode`
comparison in the same scope as the call. The fixed `path_probe.py` builds `argv` before the call
(`run([*argv, *chunk], ...)` in `owned_set`) and reads the status in `rpm_owned(chunk, done)`.
So a reverted `rpm_owned` stayed green.

The rule now has six sources in a `pattern-either`. In each one, the argv is either the rpm
literal or a variable `$ARGV = <... [$TOOL, ...] ...>`, which covers a list or a conditional
expression holding one. The status is read in one of three places:

- the scope of the call;
- a function `$F` defined before the caller, whose parameter receives the result
  (`<... $F(..., $DONE, ...) ...>`, a call inside a ternary included);
- the same, with `$F` defined after the caller.

Proof:

- **Fixture with the old rule:** three new `ruleid` cases (the probe's two-function shape, a
  handed result defined after the caller, and a same-scope argv variable) were missed, which is
  red. The old rule also wrongly flagged the new `< 0` `ok` case.
- **Fixture with the new rule:** `semgrep --test` passes.
- **Gate on a local revert:** `path_probe.py` line 177 was set to `if done.returncode not in (0, 1):`, and `qa-exit-count.bash` failed with one finding at `path_probe.py:177`. The revert
  was undone by Edit and is not committed.
- **Gate on the real file:** passes.
- **Whole tree:** 446 files scanned, 0 findings.

## 2. A false positive on `< 0`

`<` and `<=` accepted `^\d+$`, which includes 0. Now `<` needs 2 or more (`< 1` reads only
success, the same as `<= 0`), and `<=` needs 1 or more. The fixture has `ok` cases for `< 0` (in
the literal-argv scope and in the handed-function scope) and for `< 1`.

## 3. Coverage is documented

The rule's section of `CLAUDE/QA.md` now has a "What it sees" paragraph. "What it does not see"
now says the rule covers rpm in Python only, and that shell and Ansible were swept by hand with
no detector. In Python it lists what the rule still misses: an argv passed whole, a wrapper, and a
result passed across files or through more than one function.

## Coordinator question: the dropped trailing space in Task 3.2

Nothing in this repository strips trailing whitespace from `.bash` files:

- `scripts/git-hooks/` (pre-commit, commit-msg, pre-merge-commit, pre-push) holds secret scans,
  the ccy version gates and the push gates, and none of them rewrites a file.
- The repo has no `.githooks`, `.pre-commit-config.yaml` or `.editorconfig`.
- The only post-edit rewriter seen is the daemon's mdformat pass on markdown.

Cause not found: most likely the Edit's own old/new strings.
