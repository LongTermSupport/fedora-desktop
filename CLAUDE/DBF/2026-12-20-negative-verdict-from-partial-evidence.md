# Defence Before Fix report: negative verdict from partial evidence (issue #711)

## Specification followed

Method specification 1.1.0, read from the **cached** copy the refresh script listed
(`SPEC.md cached 1.1.0`); detector specification 1.0.0 and toolchain specification 0.2.0, also
cached. Skill `defence-before-fix:dbf` 0.3.0.

## Toolchain

Languages the class occurs in, from the search's findings: Python (`helpers/`), Go (`src-go/`),
Bash (`run.bash`, `scripts/`) and Ansible YAML (`playbooks/`). Guides used: `python.md`,
`go.md`, `shell.md`; YAML had no guide, and the contract was filled from `fallback.md`.

- **Manifest declaration:** none. No file declares a Defence Before Fix toolchain or a
  known-gap record (searched `*.toml`, `*.json`, `*.yml`, `.qa-versions`).
- **Entry point:** `./scripts/qa-changed.bash` while iterating, `./scripts/qa-all.bash` in CI
  (CLAUDE/QA.md).
- **Rule hosts and listing:** semgrep rules in `.semgrep/*.yml` with fixtures, and Go analyzers
  in `src-go/qa/rules`, catalogued in CLAUDE/GoProjectRules.md (the listing; `go-qa rule-doc <id>` resolves an identifier). Neither lists a rule for this class. The nearest defence is
  `project_error_folded_to_absence` (GoProjectRules.md), which covers the neighbouring
  probe-failure class (issue #719) in Go, and is defined but not yet in `All()`.
- **Calibration:** the project has recorded none for this class. Assumed: a label is in the
  class when the check behind it cannot see a route by which the negative could be false; a
  label naming what was looked at ("not found in /usr/src/") is not.
- **Rule host chosen:** none. No detector can express the class (see Rule).

## Defect and class

**Originating instance:** `helpers/play_ledger/changed_plays.py` (the module legend at lines
28-29 before the fix, `STATE_NEVER`, and the `--all` output): `never play-nvidia.yml` on a host
with the NVIDIA driver installed, described as "none of the files it deploys shows that it ran
here: not run".

**Class:** a status or verdict label that asserts a negative fact ("NEVER/not run",
"ABSENT/nothing installed", "NOT INSTALLED", "never ran") produced from a check whose evidence
cannot establish it, so "no evidence found" reads as "evidence of absence".

**Hazard:** a reader or a later task takes the label as fact and acts on it. Issue #711: a
deploy decision about the boot-image play was reasoned from NEVER before the driver was found
installed.

**Reported behaviour pinned by a runner check:** yes. Each fixed site has a unit test that runs
the label's code path (Fixes), and issue #711's own case is
`TestNoEvidenceIsNotAbsence` in `tests/helpers/play_ledger/test_changed_plays.py`.

## Rule

No rule was written. The hazard turns on what each check can see, which is domain meaning, not
spelling. "akmod-nvidia is not installed" is true from `rpm -q akmod-nvidia` and false as
"NVIDIA DRIVER NOT INSTALLED" from the same call; deployeddrift's "not installed on this host"
is accurate for the path it stat'ed. A text rule on negative phrases (`never run`, `not installed`, `nothing installed`, `did not run`, `absent`) would match every counter-example in
the search file's "Examined and judged not instances" list, which the upper bound of clause 3.1
forbids: "One report on code that does not carry the [Hazard] is enough; there is no tolerated
rate." The reading-only findings (1b, 1c, 5, 7, the play state) carry no negative word at the
decision point at all, so no syntactic rule reaches them either.

**Next wider rule considered:** any user-facing string that states an absence. Not built for
the same reason: it is wider still and matches the accurate counter-examples.

## Proof

Not applicable: no rule exists to prove. The red commits prove the reproduction tests instead:
`ad5227910` (play_ledger: 12 failures, 43 errors, both run.bash suites red), `20d237267`
(5 modules, 6 failures), `ce5102a30` (version_pins, 8 failures), `101a79ee1` (nvidiastatus,
`TestModules` fails on three lines).

## Independent search

`CLAUDE/DBF/2026-12-20-negative-verdict-from-partial-evidence-search.md`, committed in
`b3fab14fe` before any fix. It searched for negative labels and branch decisions resting on part
of the evidence, by text search (T) and by reading the code a match or a consumer pointed at
(R), to saturation (pass 13, the consumers of the play_ledger states, added nothing).

- **Text search only:** #2, #10, #12-#18, #20, #22, #23, #26, #28, #30, #31 (the claim is in a
  string or a FAIL-FAST-OK comment).
- **Reading only:** #1b, #1c, #3, #5, #6, #7, #8, #9, #19, #24, #27 (the claim is made through
  control flow, with no negative word at the decision point).
- **Both:** #1, #11, #21, #25, #29.

No rule exists, so no finding was "missed by the rule"; every in-class finding is handled below.

## Scope decision

**Class sentence, unchanged:** a status or verdict label that asserts a negative fact
("NEVER/not run", "ABSENT/nothing installed", "NOT INSTALLED", "never ran") produced from a check
whose evidence cannot establish it, so "no evidence found" reads as "evidence of absence".

**Parts of the sentence:** (a) a label asserting a negative fact, (b) produced from a check that
cannot establish it. No rule detects either part: (a) alone matches the accurate
counter-examples, and (b) is a fact about what a check can see. Every in-class finding is
therefore an in-class miss, routed as a toolchain gap under clause 3.2: "Only where a bespoke
[Detector] is not practical either is the [Class] undefended. That is a **[Toolchain] gap and
MUST be recorded as one**, with the reason a bespoke [Detector] was not practical, rather than
treated as the [Defect] being out of scope." A bespoke detector is not practical: it would have
to know, per check, which routes the check observes (packages, PATH, kernel module trees), which
no program can read off the code. Recorded here, and against the class in the next section. The
fix then proceeds as clause 3.2 says: "**What happens next is not waiting.** Once the gap is
recorded, the [Defect] is fixed conventionally under section 2, with its reproduction test, and
the work moves on."

**Findings, each marked** (the class bounds are the practitioner's under section 4: "What
[Class] the [Defect] belongs to, and where its bounds sit (clause 3.1)."):

| #                | Site                                          | Marked                    | Route                                     |
| ---------------- | --------------------------------------------- | ------------------------- | ----------------------------------------- |
| 1                | changed_plays NEVER (originating)             | inside the class, no rule | fixed `7d74f66a6`                         |
| 1b               | UNKNOWN/PRISTINE dropped, ends in NEVER       | inside the class, no rule | fixed `7d74f66a6` (UNSEEN claims nothing) |
| 1c               | templated dests dropped, ends in NEVER        | inside the class, no rule | fixed `7d74f66a6` (as 1b)                 |
| 2                | check_freshness health sentence               | inside the class, no rule | fixed `7d74f66a6`                         |
| 3                | run.bash --changed and --rerun words          | inside the class, no rule | fixed `7d74f66a6`                         |
| 4                | ledger.py, login_report.py docstrings         | inside the class, no rule | fixed `195083393`                         |
| 5                | check_pins `ran_here` drops ABSENT            | inside the class, no rule | referred (owner decision on record)       |
| 6                | check_pins PATH miss renders ABSENT           | inside the class, no rule | fixed `7549a24bf`                         |
| 6b               | empty version output renders ABSENT           | inside the class, no rule | fixed `7549a24bf`                         |
| 7                | `no_dkms_subsystem` from a PATH miss          | inside the class, no rule | referred (owner decision on record)       |
| 8                | nvidiastatus DRIVER NOT INSTALLED             | inside the class, no rule | fixed `6b165b836`                         |
| 9                | nvidiastatus "module not built yet"           | inside the class, no rule | fixed `6b165b836`                         |
| 10               | play-nvidia "Built on disk: NONE" (report)    | inside the class, no rule | fixed `be14beb0e`                         |
| 21               | bridge "LXC not installed"                    | inside the class, no rule | fixed `195083393`                         |
| 23               | vmtest malformed heartbeat "not installed"    | inside the class, no rule | fixed `195083393`                         |
| 28               | qa_environment "(did not run)"                | inside the class, no rule | fixed `195083393`                         |
| 29               | check-pinned-versions "up-to-date" by tags[0] | inside the class, no rule | referred (unfixed, see below)             |
| 30               | fetch_clock unreadable stamp "never reached"  | inside the class, no rule | fixed `195083393`                         |
| 31               | agent_bus health "has never run"              | inside the class, no rule | fixed `195083393`                         |
| 11-20, 22, 24-27 | probe failure read as the negative            | outside the class         | issue #719                                |

**Outside the class: 11-20, 22, 24-27.** Clause 3.3 Part B: "Can the [Practitioner] write down
why the [Hazard] cannot arise in the code being excluded? If they can, the exclusion is a
[Narrowing], it is theirs to make, and they record that sentence." The sentence, as decided with
the team coordinator: these are a probe whose every failure is read as the negative answer, a
different class, outside #711's; that class is issue #719, a separate unit, and findings 11 and
12 are being fixed on another branch. At these sites the check can see the route it reports on
(`rpm -q`, `podman container inspect`, `systemctl is-active`, `LookPath`); the label is wrong only
when the probe itself failed, which is #719's mechanism, not a route the check cannot see.
Confirmed by search: each row's Form in the search file names a failing probe (`failed_when: false`, any non-zero exit, any `LookPath` error, `rpm -qa | grep` or `lsmod` failing), and the
search's own widening paragraph names this as the separate probe-failure form. Finding 10's probe
(`modinfo ... || echo NONE`) is also #719's; only its display was fixed here.

**Widening:** none possible, as no rule exists. Under clause 3.1, "If an independent search
finds [Instances] the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be
widened until it catches them"; with no rule, every in-class instance is fixed or referred, and
the class is recorded as undefended.

## Sweep and count

No rule to run, so no detector sweep. Scope taken as the project's decision: first-party Python,
Go, Bash and Ansible YAML, excluding `src-go/vendor/`, `untracked/`, `.claude/hooks-daemon/`.
The count is the independent search's: **19 in-class instances** (1, 1b, 1c, 2, 3, 4, 5, 6, 6b,
7, 8, 9, 10, 21, 23, 28, 29, 30, 31). A consumer sweep for the renamed play state (`git grep`
for `NEVER `, `PLAY never`, `.never`, `never=` over tests, helpers, scripts, docs, run.bash and
the GNOME extension) found the consumers changed in `7d74f66a6` and nothing in the extension.

## Fixes

Fixed: 16 of 19, every one examined individually (none by pattern).

- **play_ledger (1, 1b, 1c, 2, 3).** Issue #711 offered two fixes; the rewording was chosen. An
  rpm query for the play's packages would be a second partial check, not proof the play ran: the
  issue itself says the packages may come by another route. It would also move the play into
  UNRECORDED, which `run.bash --changed` runs, on that guess, and `affected_plays.Inputs` carries
  no package list, so a new parse of templated `dnf` tasks would be needed. The state is renamed
  NEVER to UNSEEN everywhere it is shown: the marker, `--all` (`PLAY unseen`), `STATE_UNSEEN`,
  `Judgement.unseen`, the module legend ("no evidence either way"), the blind-spot note, the
  health sentence, run.bash's `--changed` warning and `--rerun` word (run.bash 1.42.0, changelog
  entry), and QA.md's row. Issue #711's required test: `TestNoEvidenceIsNotAbsence`, a play that
  deploys a file and installs packages, on a host where only the packages are present. Such a
  play is still not run.
- **4:** two docstrings no longer state "a play with no record has never been run here".
  No behaviour, so no test can pin them.
- **6, 6b:** ABSENT reads "pinned X, none found (<route>)", naming the PATH, rpm or dkms answer;
  a probe that succeeds and prints no version is unchecked. The old test
  `test_command_version_with_no_output_is_None` pinned the defect and was removed in the red
  commit.
- **8, 9:** "AKMOD-NVIDIA NOT INSTALLED", "nvidia module: not found by modinfo for the running
  kernel", and the building verdict says akmods may still be compiling it. Verdict selection
  is unchanged.
- **10:** the display shows where modinfo found nothing, a status of UNKNOWN, and no reboot
  reminder for NONE. No kept test: helpers are stdlib-only with no Jinja renderer and playbooks
  are not run in the container. The template was rendered by hand with the Ansible venv's
  jinja2 for four cases; only NONE changed.
- **21, 23, 28, 30, 31:** each label says what its check saw (commit `195083393`); for 30,
  `last_success` returns None only when no stamp exists.

No instance was satisfied by a suppression, and none is left with the hazard unrecorded.

## Decisions referred to the owner

Each falls under the section 4 bullet "Accepting a known [Instance] as unfixed for any reason."
Fixed 16, remaining 3.

- **5, `check_pins.ran_here`.** With no ledger record, a pin's ABSENT verdict is dropped as "the
  play never ran here", though a run before the ledger leaves no record. What stopped it: the
  code says the scoping is a design decision (DESIGN-server-route.md §5, Task 1.3), and changing
  it turns a dropped line into a login-time finding on hosts that never ran the play. To try:
  report a dropped ABSENT in the coverage statement as "not compared: no ledger record", rather
  than as a fault.
- **7, `no_dkms_subsystem`.** A PATH miss of `dkms` (with no DKMS state directory) takes the pin
  out of the population. The code comments call this "NOT APPLICABLE, the owner's decision". To
  try: name the not-applicable pins and why in the coverage line.
- **29, `scripts/check-pinned-versions.bash`.** "up-to-date" is judged against
  `releases/latest`, else `tags[0]`, and GitHub's tag order is not version order, so a newer
  tag can be missed. What stopped it: a version sort makes the bash file bigger, and bash past
  the limits is ported to Go (CLAUDE.md "Tooling Is Go"); that port is bigger than this fix.
  To try: port the tool to Go with a semver sort of the tag list, or label a tags-fallback
  verdict "latest by GitHub's tag order".

No rule exists, so there is no rule to leave unmerged.

## Permanence

No rule, so nothing enters the blocking checks. The reproduction tests are permanent: they run
in `./scripts/qa-helper-tests.bash` (helpers), go-qa's test stage (nvidiastatus) and the run.bash
suites, all under `qa-changed.bash` and `qa-all.bash`. A `qa-changed.bash` run on the first fix
passed every gate it reached and was then stopped by a 590-second timeout before its summary
(`✗ qa-changed interrupted`). Its ansible-syntax check cannot run in a linked worktree (no
vault password file), and ansible-lint is not installed in the container. CI runs
`qa-changed.bash` on a `ci/` branch and `qa-all.bash` on the release flow
(`.github/workflows/qa.yml`); not changed here.

## Toolchain and detector gaps

- **The class is undefended (clause 3.2).** No detector can read what a check can see, and a
  phrase rule breaks clause 3.1's upper bound. The next instance is caught only by review and
  by the per-site tests.
- **No manifest declaration** and no known-gap record exist, so this report is the record.
- **No runner for playbook display templates:** a `debug: msg` template cannot be unit tested
  under the stdlib-only helper rule.

## The original defect

Fixed conventionally in `7d74f66a6`: NEVER is UNSEEN, worded as no evidence either way, in
every place the state is shown. The reproduction is `TestNoEvidenceIsNotAbsence` (red in
`ad5227910`, green from `7d74f66a6`): a play that installs packages and deploys a file, with only
the packages present, is `UNSEEN` / `PLAY unseen`, and the legend says "no evidence either way".

## Conformance review

Pending.
