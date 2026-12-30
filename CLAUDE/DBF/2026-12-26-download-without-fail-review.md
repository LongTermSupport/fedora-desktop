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

## Second review: does not conform yet

A separate agent judged `764a761d0` and `bf8c99ab0`, with the report as it then was. Its findings, as
returned; the forms were traced in the code, not run.

**Reproduction** (the rule's script only): `764a761d0` exit 1, 9 findings in 7 files, 922 and 7;
`bf8c99ab0` exit 1, 1 finding (the Plan 00097 note), 928 and 1. No green run exists (3.5), as recorded.
The three Go test packages pass.

**Earlier findings:** 1 only partly resolved (W1). 2: the listed forms resolved, except the recorded
`-LO "$URL"`. 3 resolved (see W3). 4: third and fourth searches. 5: third referral. 6: the test with the
real curl. 7: order now stated; it cannot be repaired. 8, 9 and 10 resolved in the text.

- **W1. Work, 3.3 B.** `--fail-with-body` saved or held, then run, is passed without `set -e`:
  `curl --fail-with-body -o x URL; bash x`. curl writes the page and it runs. The tests "with body, to a
  file" and "with body, held" assert silence with no `set -e`. The real-curl test tries only the `set -e`
  form. This excludes code that carries the hazard, and referral 1 omits it.
- **W2. Work, 3.1; yours to widen.** Missed, and not in `QA.md`'s limits:
  - `curl URL | grep -v x | bash`, also `head`, `tail`, `awk`, `cut`, `dos2unix`.
  - `curl -o k URL; gpg --dearmor -o /usr/share/keyrings/x.gpg k` (or `gpg --import k`).
  - `curl -o x URL; cat x | bash`, or `bash -c "$(cat x)"`.
  - `curl URL | su - u -c bash`, `| sudo su`.
  - The report says keyrings and pipes are detected. No live instance of the filter or `su` forms seen
    (narrow grep).
- **W3. Work, 3.3 B, minor.** `[[ $a ]] && opts=-f; curl $opts URL | bash` is passed: one conditional
  assignment counts as told. A conditional `arr+=(-f)` does too. This contradicts "What cannot be read
  does not count as told".
- **W4. Work, 3.1 upper bound, minor.** `curl URL | { read -r v; apt-get update; }` is reported, though
  the download is not installed.
- **R1. Record, false statement.** Referral 1: "The curls in Go and Python all carry the option." Two in
  Go do not. Their answers are not run, so they are not instances, but the sentence is wrong.
- **R2. Record, 3.1 and 3.4.** The table "Each finding of the search" omits the third technique's find,
  the Plan 00097 note.
- **R3. Record.** The scope table says "named by a variable" is in the first referral; its "What" does
  not name it.
- **R4. Record.** The finding 1 row and the `--fail-with-body` scope line overstate (W1).

**The known place** is stated as section 4 asks.

**Checked and holding:** the quoted clause passages are verbatim; the numbers of cases; nine real-curl
cases; 62 scenario files; the gate's row; the identifier's heading; `qa-trees.tsv` and the workflow
unchanged.

**Not verified by it:** the planted-fault table, the search's timing, the reports to owners, the toolchain
specification's version.

## Third review: does not conform yet

A separate agent judged `764a761d0` and `41ccccfc7`, with the report as it then was. Its findings, as
returned; the forms were traced in the code, not run.

**Reproduction** (the rule's script only): `764a761d0` exit 1, 9 findings in 7 files, 922 and 7;
`41ccccfc7` exit 1, 1 finding (the Plan 00097 note), 928 and 1. No green run through an entry point
(3.5), as recorded. The three Go test packages pass.

1. **Work, 3.3 B.** An option that is not in effect counts as given, so these pass:
   - `opts=(-f); opts=(-sS); curl "${opts[@]}" U | bash`
   - `curl $opts U | bash` with `opts=-f` only later, in an uncalled function, in `( )`, or as
     `opts=-f true`
2. **Work, 3.1.** Also passed:
   - `curl U | while read -r l; do eval "$l"; done`
   - `echo U | xargs curl | bash`
   - `curl U | $SHELL`
   - `curl -o a U1 -o b U2; bash b`
   - `curl --output-dir d -o x U; bash d/x`
3. **Work, 3.1 upper bound.** Reported with no hazard:
   - `curl -o d.tmp U; mv d.tmp d.json` (data only)
   - a checksum under `set -e` before `bash x`
   - the report's own "might judge it sound" cases: "One report on code that does not carry the
     [Hazard] is enough"
   - minor: `curl -f --fail-with-body` exits 2 here (8.14.1) and writes nothing, so the code comment on
     keeping the later option is wrong
4. **Record, 3.1 and section 4.** Findings 1 and 2 are not in referral 1 or clearly in `QA.md`'s limits.
   The scope table's "Yes" overstates.
5. **Record, 3.4.** "Not judged" omits `yaml`, untagged and other fenced blocks. The two curl-into-bash
   `yaml` examples it saw carry `-f`.

**Earlier findings:** W1, W2, W4 and R1 to R4 resolved; W3 partly (finding 1).

**The known place** is stated as section 4 asks.

**Checked and holding:** the run counts; 129 and 71 cases, twelve with the real curl; 8 fixes in 6 files;
62 and 21 scenarios; the two Go curls; the two unparsed blocks; the four quotations; the fixes on F44.

**Not verified by it:** the planted-fault table, which cases were red first, the intermediate "same one
place", the editing program, the reports to owners. Its search for live places of finding 2's forms
did not run.

## Fourth review: does not conform yet

A separate agent judged `764a761d0` and `175390202`, with the report as it then was. Its findings, as
returned; the forms were traced in the code, not run.

**Reproduction** (the rule's script only): `764a761d0` exit 1, 9 findings in 7 files, 922 and 7;
`175390202` exit 1, 1 finding (the Plan 00097 note), 928 and 1. No green run through an entry point
(3.5), as recorded. The three Go test packages pass.

1. **Work, 3.1.** A form already in the tree is not seen: a `curl` piped to `dd of=` a keyring. The line
   carries `-f` today.
2. **Work, 3.1.** Also passed, and in no limit or referral:
   - `curl U > >(bash)` and `curl U | tee >(bash) >/dev/null`
   - `curl U | sudo sh -c 'cat > /usr/local/bin/x'`
   - `curl -o x U`, then a call of a function made earlier that runs `bash x`
3. **Work, 3.1 and 3.3 B.** Options not in effect still count as given:
   - `opts=(-f); opts[0]=-sS; curl "${opts[@]}" U | bash`
   - `opts=-f; curl ${opts:+-sS} U | bash`
   - `curl -f --no-fail U | bash`
   - `curl -f U1 --next U2 | bash`
4. **Work, 3.1 upper bound.** Reported with no hazard:
   - `curl U | tar t`, `unzip -l x.zip`, `rpm -qp x.rpm`
   - `curl -o /tmp/d.json U; mv /tmp/d.json /srv/app/d.json`
   - `curl U | python3 -mjson.tool`
5. **Work, 3.1, 3.3 B and section 4.** The fourth referral does not settle the known false reports. A
   checksum joined to the run by `&&`, or `curl --fail-with-body -o x U || exit 1; bash x`, keeps the error
   page from running, so that narrowing is the practitioner's. A status comparison may be doubtful.
6. **Record, 3.1 and "Scope decision".** A move or copy to another directory is reported, and the record
   does not say so. `QA.md` omits a download that crosses a function other than by printing or wrapping,
   and does not say that unlisted installing tools are unknown.

**Third review's findings:** 1 partly (finding 3); 2 resolved; 3: the rename partly (finding 4), the checks
not (finding 5), the comment resolved; 4 partly (findings 2 and 6); 5 resolved.

**The known place** is stated as section 4 asks.

**Checked and holding:** the six quotations; 168 and 89 cases; `qa-trees.tsv` and the workflows
unchanged; the fixes on F44.

**Not verified by it:** the planted-fault table, which cases were red first, the intermediate "same one
place", the editing programs, the 62 and 21 scenarios, the reports to owners, the search's timing, the
number of cases with the real curl. It ran none of `qa-all`, `qa-changed` and `go-qa`.

## Fifth review: does not conform yet

A separate agent judged `764a761d0` and `467a71ca6`, with the report as it then was. Its findings, as
returned; the judge's answers were traced in the code, the behaviour of bash and curl was run.

**Reproduction** (the rule's script only): `764a761d0` exit 1, 9 findings in 7 files, 922 and 7;
`467a71ca6` exit 1, 1 finding (the Plan 00097 note), 928 and 1. No green run (3.5), as recorded. The three
Go test packages pass.

1. **Work, 3.3 B, 3.1 and section 4.** Scripts are cleared whose error page runs:
   - `curl --fail-with-body -o x BAD -o y GOOD || exit 1; bash x`: curl exits 0 when only the first address
     is a 404
   - `set -e; out=$(curl --fail-with-body -o x U; bash x)`, also through a function called in `$(…)`
   - at the top level, `… || return 1`, then `bash x`
   - `die() { (exit 1); }` or `die() { return 0; exit 1; }` with `|| die`
   - contrived: a sum made from the file itself, `shopt -uo errexit`, `ssh box exit` in the function
2. **Work, 3.1 upper bound.** Sound scripts still reported:
   - `get || exit 1; bash x`, where `get` is the curl
   - `until curl …; do sleep 1; done; bash x`
   - `(curl …) || exit 1` and `{ curl …; } || exit 1`
   - `code=$(curl … -o x U) || exit 1`
   - `#!/bin/bash -e`
   - `bash -n x` after a plain curl
3. **Record, 3.3 B and 3.1.** "Kept outside", and "A script that stops first" in `QA.md`, are false for
   finding 1. The fourth referral's "the judge follows both" overstates. "Known to be reported" omits
   finding 2. No search confirming the new narrowing is recorded.
4. **Work and record, 3.1, minor.** Not seen, and not clearly in the limits:
   - `trap 'bash x' EXIT`
   - `for f in x; do bash "$f"`
   - `f=x; curl -o "$f" U; bash x`
   - `builtin source x`

**Fourth review's findings:** 1, 2, 3, 4 and 6 resolved; 5 partly (findings 1 and 2), the status comparison
being referred.

**The known place** is stated as section 4 asks.

**Checked and holding:** the six quotations; 229 and 140 cases, 46 with the real curl; 8 fixes in 6 files on
F44; 62 scenarios carry B86; the planted-fault table adds up.

**Not verified by it:** the planted-fault runs, which cases were red first, the 21 scenarios, the search's
line counts, the curls in Go, the editing programs, the reports to owners.

## Sixth review: does not conform yet

A reader who had read the rule twice before judged `764a761d0` and `48520f6b9`, with the report as it then
was: two findings about the work and three about the record, nothing blocking beyond them. As returned, but
for names.

**Reproduction:** `764a761d0` exit 1, 9 findings in 7 files, 922 passed and 7 failed; `48520f6b9` exit 1, 1
finding (the finished plan's note), 928 passed. The three Go test packages pass. The fixes, `e80182110`, are
inside `a731fb0f8`, which is on F44. Of the planted faults 333 of 333 were caught, exit 0. Not run: `qa-all`,
`qa-changed`, CI.

- **W1, the work.** In-class tools and carriers are left out, filed under the wrong reason. The limits name
  `crontab`, `patch`, `git apply`, `dconf load`, `sysctl -p`, `awk -f`, `make -f`, `ansible-playbook`, `lua`,
  `7z`, `flock`, `systemd-run`, `parallel`, `watch`, `script -c`. Referral 1 sends them to the owner as harder
  to build without false positives, but none arises from a name. Add them with a red case each, or move them
  to the next wider rule left unbuilt. No instance is in the tree today.
- **W2, the work.** Sound scripts are reported where the text shows the stop: `set -e` with
  `set -o pipefail`, and `trap … ERR`, are written in the script. Referral 4 gives how the script is started
  as the reason, which fits `#!/bin/bash -e` and `bash -e` only. Follow both, or say what leaves doubt; keep
  the other two reported.
- **R1, the record.** The fault table's last row sits under "A test went red", but one of the 333 was the
  judge calling itself without end. Two columns, and name the run: the whole list at `48520f6b9`, made by a
  reader in a checkout of its own, a different run from the one of 334.
- **R2, the record.** Referrals 1 and 4 quote the right bullet, but "What stopped it" does not match every
  item under them.
- **R3, the record.** The state line and the end of the review table change with this review.

**Checked and holding:** clauses 3.1 to 3.6 but for the above; the quotation in the second
referral is verbatim; no name of any one install is in the
diff. In the new code it found no script that is cleared though its page runs, by reading.

## Seventh review, first part: conforms

The same reader judged `48520f6b9` to `0883dca31` by reading. Not run: tests and gates. Shortened, and without names.

- **W1 is answered.** Each tool the sixth review named is followed, by the file it names or by its stdin, with the
  options that take a word and those that only ask.
- **W2 is answered.** A pipe's failure counts only where `pipefail` surely stands and the page is not run in the same
  pipe. A trap counts only if its text surely exits, until it is taken back; what cannot be read counts as taken back.
- **R1 to R3 are answered** in the record.
- **No new form clears a script whose page would still run,** by reading. A query of the trap is read as taking it
  back, which reports more and never less.
- **Remark, not blocking.** The names of programs that start another are a list that grows; one that is missing is a
  stated limit, not a defect of the rule. A test against a list of such programs would close it further.

## Seventh review, second part: conforms

The same reader judged the changes from `0883dca31` to `5cf8c1f56` by reading, and ran the planted faults at
`ca93210bc`, whose code is the same: 406 of 406 caught, exit 0. Not run: tests and gates. Shortened, and without names.

- A block naming curl that cannot be read now ends the run as one that could not be made, named by its place,
  beside the findings. The test has a finding and an unread block in one run, so neither hides the other.
- The reading of names in angle brackets leaves the start of a here-document alone; the test table holds both
  ends, a finding kept and a safe form kept.
- Nothing is narrowed, and no exclusion is added.
- **Remark 1, no change asked.** The case of a copy with one name must stay in the table of what is not reported.
- **Remark 2, no change asked.** Two redirections written as one in a document are read as words; `QA.md` says so,
  and scripts and plays are never rewritten.
