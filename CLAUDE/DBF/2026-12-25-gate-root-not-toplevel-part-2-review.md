# Conformance review of part two, first round

The reviewer's report as it was returned, on commit `aa47c15f1`. W marks a finding about the work, R one about the
record; P2 is the part-two record as it stood then.

**Verdict: does not conform (spec 1.1.0).**

## Findings

01. Critical, W+R, 3.4/§4. `CLAUDE/Plan/00276-lightning-local-build/_lightning-local-build.inc.bash:358-375,1537-1589`:
    mirror calls (`remote set-url`, fetch, signed tag, push) are still guarded only by `-d`; only :326 changed. P2:30
    says fixed. Resolve: check the mirror is its own repository, with a test; widen the rule or refer it.
02. High, W, §4 last bullet/3.2. P2:55: shell under `files/`, `fedora-install/` and playbooks has no rule because it
    would give false positives. Not referred, no gap recorded, two attempts not named. Resolve: refer it, or build the
    rule.
03. High, W, 3.1/3.4. P2:36-39: the third search found new places, so a fourth technique is owed.
04. High, R. P2:37 "none inside them" (plan folders) is false: the second search set the 00276 mirror outside, and
    lists no `measure-qa-changed-one.bash:19`.
05. High, R. P2:42 is false: no checkout rule's paths include `vault.bash` or `files/home/.local/bin/*-with-password`.
06. High, R, 3.4. P2:13: "68 places" has no list; no Sweep and count section.
07. Medium, R, 3.1. P2:6,44: class "same as part one" (a QA gate), but plan scripts, tools and plays were fixed. No
    widened sentence; no next wider rule named.
08. Medium, R, 3.1/3.3. P2:44-69 does not place every third-search finding, show each part of the class, or quote the
    clause for in-class decisions.
09. Medium, R. Template headings missing: Specification, Independent search (two techniques), Sweep, gaps, Original
    defect, Conformance review. P2:146 quotes no §4 bullet.
10. Low, W, 3.6. `tests/helpers/test_git_top.py:1-2` says it reads `tests/` and `helpers/`; it reads every Python file.

## Runs

- RED `a10d2540a`, `scripts/qa-patterns.bash`: 71 REPORT lines (23+6+42), rc 0 (report-only then).
- GREEN `aa47c15f1`, the same: pass, 651 files, 0 REPORT.
- GREEN `python3 -m unittest -v tests.helpers.test_git_top`: 23 OK.
- GREEN `go test -count=1 -v ./rules/ -run GitTree`: PASS.
- NOT RUN: Python red (`bb57a6cb7`, `5df04651e`, `071ff5985`), Go red (`4ed4ed50d`), behaviour reds.

## Found true

71 lines; 114+31 calls and the group sum; 22 and 25 files; 21 listed files; the sub-agent's three programs are in the
programs file; the one Part B quotation is verbatim; `*.py` routes to the Python rule. Its own search (Ansible
argv/chdir, generated shell functions, deployed files): no further instance.
