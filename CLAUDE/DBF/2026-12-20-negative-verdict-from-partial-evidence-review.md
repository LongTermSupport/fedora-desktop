# Conformance review: negative verdict from partial evidence (issue #711)

Reviewer: conformance-reviewer (Defence Before Fix 0.3.0), against method specification 1.1.0
sections 2, 3, 4, 7 and 8. Range reviewed: `b3fab14fe~1..8375d6fa2`. Inputs: the draft report
`2026-12-20-negative-verdict-from-partial-evidence.md`, the search file
`2026-12-20-negative-verdict-from-partial-evidence-search.md`, and issues #711 and #719.

**Verdict: does not conform yet.** No rule was built, so there is no defence to conform; the
question is whether the no-detector route, the class split and the per-site fixes meet the
specification. The tests reproduce red and green as claimed. Three findings are about the work
(one site left half-fixed, one referral the practitioner could have done, the no-detector
attempt and its record) and four are about the report.

## Reproduction

Runs made in a detached scratch worktree, one suite at a time, by `python3 -m unittest <file>`,
the two run.bash suites by `bash`, and `go test ./internal/nvidiastatus/` (GOFLAGS=-p=4).

| Commit            | Suites                                                         | Result                                                                  |
| ----------------- | -------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `ad5227910~1`     | changed_plays, check_freshness, play_runner, run.bash x2       | all pass (control)                                                      |
| `ad5227910` red   | same                                                           | 12 failures, 43 errors; both run.bash suites exit 1. Matches the report |
| `7d74f66a6` green | same                                                           | all pass                                                                |
| `20d237267` red   | bridge, agent_bus health, fetch_clock, qa_env verdicts, vmtest | 6 failures across the 5 modules. Matches                                |
| `195083393` green | same                                                           | all pass                                                                |
| `ce5102a30` red   | check_pins                                                     | 8 failures. Matches                                                     |
| `7549a24bf` green | check_pins                                                     | pass                                                                    |
| `101a79ee1` red   | nvidiastatus                                                   | `TestModules` fails. Matches                                            |
| `6b165b836` green | nvidiastatus                                                   | pass                                                                    |
| `8375d6fa2` final | all of the above                                               | all pass                                                                |

The fix commits `7d74f66a6` and `7549a24bf` also touch tests: one attribute rename
(`.never` to `.unseen`) and docstring wording. Neither weakens an assertion the red commit
added.

**Entry point.** `./scripts/qa-changed.bash --base b3fab14fe~1` at `8375d6fa2`: the result is
recorded under "Entry point run" at the end. As the brief says, its ansible-syntax gate cannot
run in a linked worktree (no vault password file), so `be14beb0e` (play-nvidia.yml) is not
syntax-checked by this review; the template change was read, not rendered. Finding 10's
display therefore rests on the report's hand rendering alone, and is unverified.

**Originating symptom.** Reproduced as a unit: `TestNoEvidenceIsNotAbsence` fails at
`ad5227910` and passes at `7d74f66a6`. The host-level symptom (play-nvidia on a host with the
driver) needs a host and was not rerun.

## Findings, by severity

### 1. Probe-failure instances moved out of the class with a sentence that is not a Part B sentence (REPORT, with an owner referral owed). Clauses 3.3 Part B, section 2, section 4

The report places findings 11-20, 22 and 24-27 outside the class, quoting Part B: "Can the
[Practitioner] write down why the [Hazard] cannot arise in the code being excluded?" The
sentence it gives does not answer that question. It says these sites have a different
mechanism (the probe failed, not a route the check cannot see). The hazard it was asked about,
"a reader or a later task takes the label as fact and acts on it", plainly arises at them: the
search file's own rows show a removal skipped (#13, #14), a firewall rule skipped (#16) and a
recursive chown of live data (#12). Part B is explicit: "If the excluded code **carries the
[Hazard]**, the exclusion is [Suppression] and is forbidden to the [Practitioner]". The class
sentence as written ("produced from a check whose evidence cannot establish it") also still
literally covers a failed probe, and the searcher's class, which the search was run against,
named "a probe that failed for another reason" in its first paragraph.

The split itself is defensible, and is within the practitioner's authority, but by a
different route: section 4 gives the practitioner "What [Class] the [Defect] belongs to, and
where its bounds sit (clause 3.1)". The honest form is two classes, not a narrowing of one:

- restate class A's sentence so its bounds are drawn by mechanism (the check does not observe
  every route by which the negative could be false, while the probe itself succeeded), which
  is what the Calibration line in the Toolchain section already says;
- record class B as a separate defect deferred under section 2 ("**Deferring the fix is not
  a fourth.** ... MUST record it where the project's other decisions are enumerable under
  clause 8.7, naming the [Class]"), which issue #719 does;
- refer the class B instances left unfixed to the owner under the section 4 bullet "Accepting
  a known [Instance] as unfixed for any reason", with the count. The report records the split
  as "decided with the team coordinator"; a coordinator is not the owner, and #719 asks the
  owner only about widening `probe-failure-permits`, not about leaving the 13 instances
  (15 less #11 and #12, being fixed elsewhere) unfixed meanwhile.

Two of the referred items are not in #719 at all, so they are deferred with no record:
**finding 22** (`helpers/agent_bus/checkout.py`, `ip addr show` failure becomes "<bus> is
absent"; #719 lists "findings 11-20, 24-27") and **finding 10's probe** (`play-nvidia.yml`,
`modinfo ... || echo NONE`, which the report says "is also #719's"; #719 does not mention
play-nvidia). Both must be added to #719 or fixed here.

**Finding 24 is class A, not B.** `docker-health.bash` calls a container a zombie when no
`<engine> run ... --name X` process matches. A container attached by `start -a`, by compose,
or by another argv spelling is a route that check cannot see, which is class A by the report's
own Calibration; the pgrep error case is class B. The report's claim that "at these sites the
check can see the route it reports on" is false for 24. It must be marked inside the class and
fixed or referred. (It is in `files/var/local/claude-yolo/`; whether that tree is still
maintained here, given the ccy extraction, decides which: a fix here with the CCY version
bump, or an upstream report.)

**Resolves:** restate the class sentence; replace the Part B quotation with section 2 and the
section 4 bounds bullet; refer the remaining class B instances with their count; add #22 and
#10's probe to #719; move #24 into the class.

### 2. The no-detector conclusion is routed as a toolchain gap, rests on one technique, and is not enumerable (WORK). Section 2, clause 3.2, clause 8.7

The report's Scope decision routes every in-class finding "as a toolchain gap under clause
3.2". That clause's gap is "The language having no extensible [Detector] and no practical
bespoke one". That is not the situation: semgrep (Python, YAML, Bash) and the Go analyzer host are both
extensible and in use here. The argument the report actually makes, that the hazard "turns on
what each check can see, which is domain meaning, not spelling", is section 2's "no pattern
exists". Section 2 says the three exits "are recorded differently", and this one owes: "stated
in one sentence, naming at least two independent techniques tried at expressing the [Rule], in
the vocabulary clause 3.1 uses for a search, and recorded where the project's other decisions
are enumerable under clause 8.7, not only with the fix."

- **Techniques.** One was named: a text rule on negative phrases. The "next wider rule" (any
  string stating an absence) is the same technique, wider. No structural attempt is recorded,
  for example a semgrep or analyzer pattern for a negative-state constant returned from a
  lookup-miss branch (`if key not in records: return NEVER`, `except FileNotFoundError: return None` feeding an ABSENT verdict), which is how #1, #6 and #30 are spelt.
- **Attempt rather than pre-judge.** No rule was drafted and run. The claim that a phrase rule
  "would match every counter-example" was not executed and is overstated: of the listed
  counter-examples, `src-go/qa/deployeddrift/run.go:509` ("not installed on this host") does
  match, while `probe_results.py` and `ledger_presence.py` speak of "missing" and "unchecked",
  which are not in the phrase list. One false positive is enough under the upper bound, so the
  conclusion about the phrase rule stands, but it should be shown by a run, not asserted.
- **Record.** The report says "No manifest declaration ... so this report is the record."
  `CLAUDE/DBF/` reports are reachable only where `CLAUDE/GoProjectRules.md` (the listing) links
  them from a rule entry; a class with no rule has no entry, so nothing enumerable points here.

**Resolves:** relabel the route as section 2; attempt and record a second, structural
technique with its result; write the one sentence; add it where the project's decisions are
enumerated (a no-detector entry in the listing that links this report).

### 3. Finding 9 is half-fixed: the verdict headline still claims a build in progress (WORK). Clause 3.4, section 4

`6b165b836` rewords the module line and the body ("akmods may still be compiling it"), but the
verdict selection is unchanged and its headline is still "⚠ KERNEL MODULE STILL BUILDING",
followed by "This can take 5-10 minutes after installation" and "When complete, reboot". modinfo
finding nothing for the running kernel establishes neither that akmods is building nor that a
reboot will help (a failed build, or a module in another tree, reads the same). The red test
in `101a79ee1` asserts the old headline, so the residue is pinned. Clause 3.4: "What is
forbidden is a change that turns the [Rule] green whilst leaving the failure mode intact"; the
same standard applies to a per-site test. The wording of a verdict is the practitioner's
(section 4, "What the correct behaviour is at each [Instance]").

**Resolves:** a headline that says what modinfo saw (for example "NVIDIA MODULE NOT FOUND FOR
THIS KERNEL") with the akmods possibility as one hypothesis, its test red first.

### 4. Finding 29 is referred for a reason section 4 does not give (WORK). Section 4, clause 3.4

The referral says a version sort would make `scripts/check-pinned-versions.bash` larger, and
the Go port is "bigger than this fix". Size is work, not a decision: "Fix them all. There is no
count at which a [Practitioner] stops fixing", and section 4 lists no bullet for a fix that is
large. The report's own second option, labelling a tags-fallback verdict "latest by GitHub's
tag order", is a string change that need not grow the file and is plainly within "What the
correct behaviour is at each [Instance]". The referral quotes the "Accepting a known
[Instance] as unfixed" bullet, but that bullet is for an owner deciding to keep an instance,
not for an instance the practitioner could fix.

**Resolves:** fix #29 (the label at least, with a test or a recorded reason none can run), or
port the tool; drop it from the referrals.

### 5. "Owner decision on record" for finding 5 is not shown (REPORT). Section 4

For #7 the owner decision is recorded: `CLAUDE/Plan/00109-.../DESIGN-server-route.md` §5, "The
owner decided on 26-09-24 that on a host with no DKMS such a pin is **not applicable**". For #5
(the ABSENT drop in `ran_here`) the cited §5.1 records a review-derived rule ("Round 2 of the
review drove it ..."), not an owner decision. The referral is still valid under the bullet it
quotes, since changing it would break the owner's "a clean server login is silent", but the
table's "owner decision on record" is a claim the record does not support.

**Resolves:** cite the document and section for each, and say for #5 that the referral rests on
the silent-server decision, not on a recorded decision about #5 itself.

### 6. "Each fixed site has a unit test" contradicts the Fixes section (REPORT). Clause 3.1

The Defect and class section says "Each fixed site has a unit test that runs the label's code
path". The Fixes section then says #4 has none ("No behaviour, so no test can pin them") and
#10 has none ("No kept test"). The clause 3.1 record of whether the behaviour is pinned must
match: issue #711's behaviour is pinned by `TestNoEvidenceIsNotAbsence`; sites 4 and 10 are
not pinned, with the reasons given.

**Resolves:** say so in the Defect and class section.

### 7. Permanence and the entry-point run (REPORT). Clause 3.5, section 7

With no rule, clause 3.5 has nothing to make blocking; the report says so. Its entry-point
evidence is a `qa-changed.bash` run "stopped by a 590-second timeout before its summary". This
review's run (below) got further but was cut off the same way; the report should say which
gates passed, that ansible-syntax could not run, and that CI is where the run completes.

## Checked and found sound

- The independent search (`b3fab14fe`) precedes every test and fix; it names two techniques,
  what each found that the other could not, and a saturating pass (13).
- Each red commit is its own commit with the original code present; each reproduces.
- Every quotation of the specification in the report is verbatim (checked against SPEC.md
  1.1.0): the upper-bound sentence, the clause 3.2 gap and "not waiting" passages, the Part B
  question, the section 4 bounds bullet, the widening sentence, and the "Accepting a known
  [Instance]" bullet. The finding above is about which clause was applied, not about
  misquotation.
- Fixes 1, 1b, 1c, 2, 3, 4, 6, 6b, 8, 21, 23, 28, 30 and 31 change what the label claims, and
  each with a test has a red that fails for the reason it names.
- The issue #711 choice (rewording over an rpm check) is argued and within the practitioner's
  authority.
- No suppression, baseline or `noqa`-style directive was added in the range.

## Entry point run

`./scripts/qa-changed.bash --base b3fab14fe~1` at `8375d6fa2`, under a 1200-second limit. Every
gate it reached passed except ansible-syntax, which could not run (no vault password file in a
linked worktree): toolchain, bash-syntax, shellcheck, semgrep, ruff, unit-tests (26 modules),
ansible-patterns, docs, go-qa in diff mode (test stage 4m1.6s, total 5m39.1s), bash-limits,
the rule gates, version-pins, plan-tests, gitleaks, ccy-version-bump, and every run.bash suite
it reached, including `test-run-bash-changed.bash` (66) and `test-run-bash-rerun.bash` (83).
It was then cut off by the limit (`✗ qa-changed interrupted`) before its summary, as the
practitioner's 590-second run was. So the entry point has not been seen to finish on this
range by either party; GitHub CI's run on the `ci/` branch is the place it will. That a diff
run over 31 files takes more than twenty minutes in the container is a fault in the tool, and
is reported to the coordinator for logging under the dogfooding rule.
