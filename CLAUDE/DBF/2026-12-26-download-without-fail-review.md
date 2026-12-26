# Conformance review: a download that is run or installed is told to fail on an HTTP error (issue #798)

## First review: does not conform yet

A separate agent judged `764a761d0` (the defence alone) and `f666b9ac9` against the method
specification, with the report as it then was. Its findings, as returned; what resolved each is in the
[report](2026-12-26-download-without-fail.md).

**Reproduction** (the rule's script only):

- `764a761d0`: exit 1, 9 findings in 7 files, 922 passed and 7 failed. This is the red run.
- `f666b9ac9`: exit 1, 1 finding (the Plan 00097 note), 928 and 1. The rule ran. No green run exists
  through any entry point (3.5).
- The Go tests for `fetchfail`, `downloadfail` and the command pass.
- The original download failure was not re-run.

**Findings**, most serious first. Forms marked * were traced in the code, not run.

01. **Work: `--fail-with-body` carries the hazard (3.3 B, 3.1).** It exits 22 but still writes the error
    page. The clean fixture holds it as sound in a pipe, and the report's "with the option curl writes no
    error page" is false for it. No live instance seen.

02. **Work: common in-class forms are missed\* (3.1).** Widen the rule; this is within your authority.

    - `bash < <(curl …)` and `bash <<<"$(curl …)"`
    - `bash -lc "$(curl …)"` and `-ec`
    - `curl … | (cd /opt && tar xz)`
    - `curl … | sudo gpg --dearmor -o /usr/share/keyrings/x.gpg`
    - `| source /dev/stdin`, `| bash /dev/stdin`, `| bash -euo pipefail`
    - `| sudo -iu user bash`
    - `curl -LO "$URL" && bash x`

03. **Work: false positive\* (3.1 upper bound).** `opts=-fsSL; curl $opts URL | bash` is reported although
    curl is told to fail. `QA.md` says so; the report's "reported although sound" list omits it.

04. **Work and record: the search was not saturated (3.1, 3.4).** Reading each hit reads only what text
    search surfaced, so the two share a blind spot. The rule then found an instance both missed. A third,
    independent technique is owed. The report also does not say what each found that the other could not.

05. **Record: the five remaining instances are not referred (section 4).** They have no bullet, blocked
    decision, stopping reason or next step. Two are in a file tracked here; "owned by another project"
    needs that explained.

06. **Record: clause 3.1's fifth item is absent.** Nothing says whether a runner check pins the reported
    behaviour. "The rule's cases hold the piped form" is not a reproducing test of the defect.

07. **Record: scope decision (3.3 B).** It was committed after the fixes, so nothing shows it preceded the
    sweep. The "outside" verdicts carry no confirming search. Referral 1 omits the misses in finding 2.

08. **Record: "No narrowing" overstates (3.4).** Workflows, units, cron, `argv` and plain text are not
    judged, and the daemon's files are excluded.

09. **Record: smaller points.** The red run's "Judged sound: not recorded" is 922. The column counts files,
    not places. The listing and identifier-resolution commands are missing. The two unparsed blocks are not
    said to have been examined (the reviewer read them: no hazard seen).

10. **Record: the known place.** Bullet, count and default are stated correctly. The option "keep archived
    documents out of the rule" should be called a suppression, since that text carries the hazard.

**Checked and holding:** the red commit stands alone and is reachable; the fixes are on F44; 8 places in 6
files were fixed; 62 scenario files changed; `qa-trees.tsv` and the workflow are untouched; the three
quotations of the specification are verbatim.

**Not verified by it:** the planted-fault table, the 14 added cases, the "red before" claims, the search's
timing, the second reader and the reports to owners.
