# Conformance review of part two, fourth round (issue #791)

The reviewer's report on `b449b6159`, word for word, without its lists of programs and scratch folders. It judged only
what changed after the third round. What was done about each finding is in the
[record](2026-12-25-gate-root-not-toplevel-part-2.md).

**Verdict: does not conform yet (spec 1.1.0).** The runs reproduce, and what is left is small: one false sentence and
two limits.

**Findings**

1. Medium, record. `CLAUDE/DBF/2026-12-25-gate-root-not-toplevel-part-2.md:199` says "`ansible-lint` in CI judges the
   plays". No CI step or gate I searched runs it, and `CLAUDE/QA.md:3488-3489` says "no gate runs ansible-lint" (§7).
   Resolve: name what does judge the plays (`qa-ansible`, `qa-ansible-syntax`), or drop the clause.
2. Low, work. `.semgrep/bash-conventions.yml:1374` and `:1400`: a line that runs git can be taken for a message. The
   exclusion rejects only the parenthesised and backtick command substitutions, not Bash 5.3's brace form (§3.1). Read,
   not run; I saw no live instance. Resolve: reject that form too, or list the limit.
3. Low, record. `CLAUDE/QA.md` (both rules) and the record's Bash limits overstate the message handling. Only a line
   starting with `echo` or `printf`, with no separator or file redirect, is left alone. A one-line message through
   another helper, or redirected to a file, is still read as a command (§3.1). Resolve: say so.

**Third-review findings**

1. Resolved for `echo`/`printf` lines, with red and green cases; see 2 and 3 above.
2. Resolved: the untested changes are listed; the closing sentence is finding 1.
3. Resolved: referral 2 gives the variable-name cause.
4. Resolved: two forms fixed, the others listed.
5. Resolved: three commits did follow `cf856952d`.

The proof-table row and the third-round table match the commits.

**Runs**

- `2318776b1`, `qa-patterns.bash`: failed, `plan-kept-repo-by-directory: unexpected lines [1755]`. Also
  `ccy-host-git-unhardened: missed lines [1758]`, a misplaced mark fixed in `706a19afc`.
- `706a19afc`, the Go test: FAIL, three cases (`00001-x/c`, `test-word`, `test-echo`).
- `b449b6159`, the Go test: ok.
- `b449b6159`, `qa-patterns.bash`: 651 files OK (10 parsed in part).
