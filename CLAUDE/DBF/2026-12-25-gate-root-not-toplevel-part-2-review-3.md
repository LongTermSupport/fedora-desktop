# Conformance review of part two, third round (issue #791)

The reviewer's report on `fbb6ac5e0`, word for word, without its lists of programs and scratch folders. What was done
about each finding is in the [record](2026-12-25-gate-root-not-toplevel-part-2.md).

**Verdict: does not conform (spec 1.1.0).** Both red runs and green runs reproduced; what remains is small.

Record = `CLAUDE/DBF/2026-12-25-gate-root-not-toplevel-part-2.md`; yml = `.semgrep/bash-conventions.yml`.

**Findings**

1. Medium, work and record, 3.1 upper bound. yml:1400 still matches a message naming `git clone`, and yml:1374 one
   naming `git -C $repo`; both rules block. Record:298 says round-two finding 3 was fixed "with a case for each"; there
   is no `echo` case and no fix. Resolve: exclude message lines, with cases, and correct the row.
2. Medium, record. Record:29-30 says changes with no test "are named there too". Record:188-189 omits
   `fedora-install/push.bash`, the new checkout check in two plays, and most plan scripts, including this round's eight.
   Resolve: name them.
3. Low, record (goes to the owner). Record:246-248 says rows 34 and 35 were missed because rules judge a file. The plan
   rules that ask about a checkout match lines holding known variable names (yml:1316, 1347); these clones had other
   names. Resolve: state that cause.
4. Low, work and record. yml:1400, read not run, misses `--git-dir "$r" init` (value as a separate word), options from a
   variable or array, and a continued line. A first-column drop line inside a function or here-document counts, as does
   the `plan_init() {` definition line (`_planlib.inc.bash:280`), contrary to `CLAUDE/QA.md` "script-repo-in-caller-git".
   Neither QA.md nor Record:63-65 says these. I saw no live instance. Resolve: widen, or list them.
5. Low, record. Record:290-291 says round two read the tree before the last two commits; three followed it (`cf856952d`,
   `51ba70013`, `fbb6ac5e0`).

**Round two**

- 1 resolved: the rule reads plan scripts; eight fixed.
- 2 resolved: placed as missed; referral 2 names the Go rule.
- 3 partly: see finding 1.
- 4 resolved: `pushd` and the limits; the message match is in finding 1.
- 5 resolved for Python `"."`, with fixture and counts. Shell still accepts `git -C .`; I saw no instance.
- 6 partly: see finding 2.
- 7 resolved.

**Round one, finding 8:** resolved; all rows placed (cause wording, finding 3).

**Other record checks:** the 103 files and their groups match the tree; the `disk-triage` class is right; the SPEC
quotations are verbatim.

**Runs**

| Commit      | Run                             | Result                                                     |
| ----------- | ------------------------------- | ---------------------------------------------------------- |
| `cf856952d` | `qa-patterns.bash`              | 9/651 files failed                                         |
| `cf856952d` | `test_git_top`                  | 24 tests, 1 failure: two lines in `.semgrep/exit-count.py` |
| `fbb6ac5e0` | `qa-patterns.bash`              | 651 files OK                                               |
| `fbb6ac5e0` | `test_git_top`                  | 24 OK                                                      |
| `fbb6ac5e0` | `go test ./cmd/qa-patterns/`    | ok                                                         |
| `4ed4ed50d` | `go test ./rules/ -run GitTree` | FAIL, five lines not reported                              |
| `fbb6ac5e0` | same                            | ok                                                         |
