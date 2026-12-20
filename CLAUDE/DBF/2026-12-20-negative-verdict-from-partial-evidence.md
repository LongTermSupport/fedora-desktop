# Defence Before Fix report: negative verdict from partial evidence (issue #711)

## Specification followed

Method specification 1.1.0, read from the **cached** copy the refresh script listed
(`SPEC.md cached 1.1.0`); detector specification 1.0.0 and toolchain specification 0.2.0, also
cached. Skill `defence-before-fix:dbf` 0.3.0.

## Toolchain

Languages the class occurs in, from the search's findings: Python (`helpers/`), Go (`src-go/`),
Bash (`run.bash`, `scripts/`, `files/`) and Ansible YAML (`playbooks/`). Guides used:
`python.md`, `go.md`, `shell.md`; YAML had no guide, and the contract was filled from
`fallback.md`.

- **Manifest declaration:** none. No file declares a Defence Before Fix toolchain or a
  known-gap record (searched `*.toml`, `*.json`, `*.yml`, `.qa-versions`).
- **Entry point:** `./scripts/qa-changed.bash` while iterating, `./scripts/qa-all.bash` on the
  release flow (CLAUDE/QA.md).
- **Rule hosts and listing:** semgrep rules in `.semgrep/*.yml` with fixtures, and Go analyzers
  in `src-go/qa/rules`, catalogued in CLAUDE/GoProjectRules.md (the listing; `go-qa rule-doc <id>` resolves an identifier). Neither lists a rule for this class. The nearest defence is
  `project_error_folded_to_absence` (GoProjectRules.md), which covers the neighbouring
  probe-failure class (issue #719) in Go, and is defined but not yet in `All()`.
- **Calibration:** the project had recorded none for this class. Assumed, and now recorded in
  the listing (see Rule): a label is in the class when the probe behind it succeeded and the
  check does not observe every route by which the negative could be false; a label naming what
  was looked at ("not found in /usr/src/") is not.
- **Rule host chosen:** none. Both hosts were tried and neither can express the class within
  clause 3.1's bounds (see Rule).

## Defect and class

**Originating instance:** `helpers/play_ledger/changed_plays.py` (the module legend at lines
28-29 before the fix, `STATE_NEVER`, and the `--all` output): `never play-nvidia.yml` on a host
with the NVIDIA driver installed, described as "none of the files it deploys shows that it ran
here: not run".

**Class A (this remediation):** a status or verdict label that asserts a negative fact
("NEVER/not run", "ABSENT/nothing installed", "NOT INSTALLED", "never ran", "up-to-date")
where the probe behind it succeeded and the check does not observe every route by which the
negative could be false, so "no evidence found" reads as "evidence of absence".

**Class B (deferred, issue #719):** the same label produced because the probe itself failed
and every failure is read as the negative answer. It is a separate class by mechanism; the
split is the practitioner's under section 4, "What [Class] the [Defect] belongs to, and where
its bounds sit (clause 3.1).", and class B is recorded under section 2 (see Scope decision).

**Hazard:** a reader or a later task takes the label as fact and acts on it. Issue #711: a
deploy decision about the boot-image play was reasoned from NEVER before the driver was found
installed.

**Reported behaviour pinned by a runner check:** yes. Issue #711's own case is
`TestNoEvidenceIsNotAbsence` in `tests/helpers/play_ledger/test_changed_plays.py`. Every fixed
site has a test that runs the label's code path except two: site 4 (two docstrings, which have
no behaviour to pin) and site 10 (a playbook `debug: msg` template; no runner renders playbook
templates under the stdlib-only helper rule, and playbooks are not run in the container).

## Rule

No rule was written. **No pattern exists (section 2):** whether a negative label rests on a
check that observes every route by which it could be false is a fact about what each check
observes, which neither a text search for negative phrases nor a structural search for a
lookup miss returned as the negative could express without matching labels that are accurate.

Section 2: "The [Practitioner] MUST attempt to express the [Class] as a [Rule] rather than
deciding in advance whether it is expressible. Failing to write a [Rule] that satisfies clause
3.1's bounds is itself the evidence that the [Defect] is out of scope". Two independent
techniques were tried, drafted as semgrep rules and run over the tree as it stood before any
fix (`git archive ad5227910~1`, 2872 files for the first, 1189 for the second, scanned with
`--no-git-ignore`, 0 errors):

1. **Text search for negative phrases** (every language; `languages: [generic]`, plus Python
   and Go string literals): `pattern-regex: (?i)(never run|never ran|not run here|not installed|nothing installed|did not run|is absent|are absent|has never)`. Result: **400 sites**.
   It reaches findings 1, 30 and the check_pins strings, and also
   `src-go/qa/deployeddrift/run.go:509` (`"%d not installed on this host; ..."`), which is
   accurate for the path it stat'ed, and the docstrings and comments of every helper that
   discusses the distinction (`fetch_clock.py:19`, `check_pins.py:502`). The upper bound of
   clause 3.1 refuses it: "One report on code that does not carry the [Hazard] is enough; there
   is no tolerated rate."
2. **Structural search for a lookup miss returned as the negative answer** (Python and Go):
   in Python, `try: ... except $E: ... return $NEG` with `$E` one of `OSError`,
   `FileNotFoundError`, `NotInstalled`, `KeyError`, `LookupError`, `CalledProcessError`, and
   `if $K not in $D: ... return $NEG`, with `$NEG` `None`, `False` or a negative state
   constant; in Go, `if errors.Is($ERR, fs.ErrNotExist) { ... return false, nil }` (and
   `os.ErrNotExist`), `if $ERR != nil { ... return false }` and a map miss returning false.
   Result: **95 sites**. It reaches finding 6 (`check_pins.py:504`), finding 30
   (`fetch_clock.py:67`) and finding 31's loader (`agent_bus/health.py:362`), and also
   `src-go/internal/open/desktop.go:183` (`isEntryFile`, one of the search's counter-examples),
   `src-go/qa/changed/collect.go:132` (`isRegular`) and `helpers/play_lock/lock.py:146`
   (`_is_symlink`): each asks whether one path exists and reports exactly that, so the check
   observes the only route it reports on. It misses finding 1 (a comprehension over a
   `found` mapping) and every reading-only finding. **Narrowed** to a named negative state
   (`STATE_*`, `*ABSENT*`, `*NEVER*`, `*MISSING*`, `*UNSEEN*`, no `None` or `False`) it
   matched **0 sites**, none of the findings.

The reading-only findings (1b, 1c, 5, 7, the play state) carry no negative word and no miss
branch at the decision point, so neither technique reaches them. The conclusion is recorded
where the project's decisions are enumerable (clause 8.7): an entry under "Defect classes that
cannot be a rule" in CLAUDE/GoProjectRules.md, linking this report.

**Next wider rule considered:** any user-facing string that states an absence. Not built: it
is the first technique made wider, and matches the accurate counter-examples above.

## Proof

Not applicable: no rule exists to prove. The red commits prove the reproduction tests instead:
`ad5227910` (play_ledger: 12 failures, 43 errors, both run.bash suites red), `20d237267`
(5 modules, 6 failures), `ce5102a30` (version_pins, 8 failures), `101a79ee1` (nvidiastatus,
`TestModules` fails on three lines), `432fc8cfa` (nvidiastatus: `TestModules` misses the
headline "NO NVIDIA MODULE FOUND FOR THE RUNNING KERNEL") and `c8d001101`
(`scripts/test-check-pinned-versions.bash`: 3 of 9 checks fail, the tag-order label is
missing).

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

**Class sentence (class A):** a status or verdict label that asserts a negative fact
("NEVER/not run", "ABSENT/nothing installed", "NOT INSTALLED", "never ran", "up-to-date")
where the probe behind it succeeded and the check does not observe every route by which the
negative could be false, so "no evidence found" reads as "evidence of absence". The first
draft said "produced from a check whose evidence cannot establish it", which also covered a
failed probe; the bounds are now drawn by mechanism, as the Calibration line already did.

**Parts of the sentence:** (a) a label asserting a negative fact, (b) the probe succeeded,
(c) the check does not observe every route. No rule detects any part: (a) alone matches the
accurate counter-examples (technique 1 above), and (b) and (c) are facts about what a check
observes (technique 2 above). Every class A finding is therefore an in-class miss, and the
route is section 2's, not clause 3.2's: a pattern does not exist, and both detectors the
project runs are extensible. Section 2: "There are three ways out of the method and they are
recorded differently. No pattern exists: the [Defect] is out of scope under this section, and
only the sentence above is recorded." The sentence is under Rule, and in the listing.

**Findings, each marked** (the class bounds are the practitioner's under section 4: "What
[Class] the [Defect] belongs to, and where its bounds sit (clause 3.1)."):

| #                    | Site                                          | Marked  | Route                                                  |
| -------------------- | --------------------------------------------- | ------- | ------------------------------------------------------ |
| 1                    | changed_plays NEVER (originating)             | class A | fixed `7d74f66a6`                                      |
| 1b                   | UNKNOWN/PRISTINE dropped, ends in NEVER       | class A | fixed `7d74f66a6` (UNSEEN claims nothing)              |
| 1c                   | templated dests dropped, ends in NEVER        | class A | fixed `7d74f66a6` (as 1b)                              |
| 2                    | check_freshness health sentence               | class A | fixed `7d74f66a6`                                      |
| 3                    | run.bash --changed and --rerun words          | class A | fixed `7d74f66a6`                                      |
| 4                    | ledger.py, login_report.py docstrings         | class A | fixed `195083393`                                      |
| 5                    | check_pins `ran_here` drops ABSENT            | class A | referred to the owner                                  |
| 6                    | check_pins PATH miss renders ABSENT           | class A | fixed `7549a24bf`                                      |
| 6b                   | empty version output renders ABSENT           | class A | fixed `7549a24bf`                                      |
| 7                    | `no_dkms_subsystem` from a PATH miss          | class A | referred to the owner                                  |
| 8                    | nvidiastatus DRIVER NOT INSTALLED             | class A | fixed `6b165b836`                                      |
| 9                    | nvidiastatus "module not built yet" verdict   | class A | fixed `6b165b836` (module line), `ea0f12af8` (verdict) |
| 10                   | play-nvidia "Built on disk: NONE" (display)   | class A | fixed `be14beb0e`                                      |
| 21                   | bridge "LXC not installed"                    | class A | fixed `195083393`                                      |
| 23                   | vmtest malformed heartbeat "not installed"    | class A | fixed `195083393`                                      |
| 24                   | docker-health zombie from a pgrep of one argv | class A | referred upstream: lts-agentic-ccy#233                 |
| 28                   | qa_environment "(did not run)"                | class A | fixed `195083393`                                      |
| 29                   | check-pinned-versions "up-to-date" by tags[0] | class A | fixed `440d94f15`                                      |
| 30                   | fetch_clock unreadable stamp "never reached"  | class A | fixed `195083393`                                      |
| 31                   | agent_bus health "has never run"              | class A | fixed `195083393`                                      |
| 11-20, 22, 25-27     | probe failure read as the negative            | class B | deferred under section 2 (issue #719), owner referral  |
| 10 (probe), 24 (err) | `modinfo ... \|\| echo NONE`; a pgrep error   | class B | as above; 24's goes upstream with 24                   |

**Finding 24 is class A.** `files/var/local/claude-yolo/lib/docker-health.bash:56-62` calls a
TTY container a zombie when no process matches `pgrep -f "<engine> run.*--name[= ]<name>"`. A
container attached by `start -a`, by compose, or by another argv spelling is a route that
check does not observe, while pgrep itself ran; the pgrep-error case is class B.

**Class B: findings 11-20, 22, 25-27, finding 10's probe and finding 24's pgrep error.** These
sites carry the hazard; they are not excluded from it. They are a second class, drawn apart by
mechanism under section 4's bounds bullet quoted above, and deferred under section 2:
"**Deferring the fix is not a fourth.** A [Defect] whose fix is postponed has not left the
method; the attempt this section requires is owed when the fix is taken up. A [Practitioner]
who finds a [Defect] and does not fix it now MUST record it where the project's other
decisions are enumerable under clause 8.7, naming the [Class] where one is already apparent."
The record is issue #719, which names the class and lists findings 11-20 and 24-27; findings
11 and 12 are being fixed on another branch. Two are not in #719 yet (below). Leaving the rest
unfixed meanwhile is the owner's, referred under Decisions referred to the owner.

**To add to #719** (the coordinator adds them; this remediation does not edit issues):

- Finding 22: `helpers/agent_bus/checkout.py:496-505`, any non-zero `ip addr show dev <bus>`
  becomes "<bus> is absent".
- Finding 10's probe: `playbooks/imports/optional/hardware-specific/play-nvidia.yml:422-428`,
  `modinfo` at one path with any failure becoming `NONE` (only its display was fixed here).

**Widening:** none possible, as no rule exists. Under clause 3.1, "If an independent search
finds [Instances] the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be
widened until it catches them"; with no rule, every class A instance is fixed or referred.

## Sweep and count

No rule to run, so no detector sweep. Scope taken as the project's decision: first-party Python,
Go, Bash and Ansible YAML, excluding `src-go/vendor/`, `untracked/`, `.claude/hooks-daemon/`.
The count is the independent search's: **20 class A instances** (1, 1b, 1c, 2, 3, 4, 5, 6, 6b,
7, 8, 9, 10, 21, 23, 24, 28, 29, 30, 31). A consumer sweep for the renamed play state (`git grep`
for `NEVER `, `PLAY never`, `.never`, `never=` over tests, helpers, scripts, docs, run.bash and
the GNOME extension) found the consumers changed in `7d74f66a6` and nothing in the extension.
For finding 9, `git grep` for `STILL BUILDING` and `5-10 minutes` over the tree found the
verdict and its spec line (`SPEC-nvidia-status.md` E25, updated in `ea0f12af8`) and nothing else
outside plan history.

## Fixes

Fixed: 17 of 20, every one examined individually (none by pattern).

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
- **8:** "AKMOD-NVIDIA NOT INSTALLED": only that package was asked about.
- **9:** the module line reads "nvidia module: not found by modinfo for the running kernel"
  (`6b165b836`), and the verdict (`ea0f12af8`) is "NO NVIDIA MODULE FOUND FOR THE RUNNING KERNEL":
  modinfo found nothing in the running kernel's module tree, akmods still compiling it is one
  cause and a failed build looks the same, with how to look again and akmods' own journal. The
  "5-10 minutes" wait and the "When complete, reboot" step are gone, and the verdict constant is
  `moduleNotFound`, not `building`. Verdict selection is unchanged.
- **10:** the display shows where modinfo found nothing, a status of UNKNOWN, and no reboot
  reminder for NONE. No kept test: helpers are stdlib-only with no Jinja renderer and playbooks
  are not run in the container. The template was rendered by hand with the Ansible venv's
  jinja2 for four cases; only NONE changed.
- **21, 23, 28, 30, 31:** each label says what its check saw (commit `195083393`); for 30,
  `last_success` returns None only when no stamp exists.
- **29** (`440d94f15`): a verdict reached through the tag list, because the repository has no
  release, reads "up-to-date (latest by GitHub's tag order)" or ">> OUTDATED (latest by
  GitHub's tag order)", and the LATEST column holds the tag alone. The comparison is unchanged.
  `scripts/check-pinned-versions.bash` did not grow (still within its allowlist row, 137 code
  lines, 3 functions, 127 statements; `qa-bash-limits` passes). Its first suite,
  `scripts/test-check-pinned-versions.bash`, runs the real script against the real manifest with
  a stand-in `gh`, and is the new gate `check-pinned-versions` (`scripts/qa-gates.tsv`,
  CLAUDE/QA.md, `addedAfterPort`).

No instance was satisfied by a suppression, and none is left with the hazard unrecorded.

## Decisions referred to the owner

Fixed 17 of 20 class A instances, remaining 3 (5, 7, 24); and 13 class B instances deferred.

**Class A, under the section 4 bullet "Accepting a known [Instance] as unfixed for any
reason."**

- **5, `check_pins.ran_here`.** With no ledger record, a pin's ABSENT verdict is dropped as "the
  play never ran here", though a run before the ledger leaves no record. What stopped it:
  changing it turns a dropped line into a login-time finding on every server that never ran the
  play, against Plan 00109's requirement that a clean server login is silent
  (`CLAUDE/Plan/00109-desktop-drift-detection-and-fedora-desktop-panel/DESIGN-server-route.md`
  §5; the ABSENT-only scoping is §5.1, a rule a review round drove). The referral rests on that
  silent-server requirement, not on a recorded owner decision about #5 itself. To try: report
  a dropped ABSENT in the coverage statement as "not compared: no ledger record", rather than
  as a fault.
- **7, `no_dkms_subsystem`.** A PATH miss of `dkms` (with no DKMS state directory and no ledger
  run of the pin's play) takes the pin out of the population. That is the owner's decision on
  record: DESIGN-server-route.md §5, "The owner decided on 26-09-24 that on a host with no DKMS
  such a pin is **not applicable**". To try: name the not-applicable pins and why in the
  coverage line.
- **24, `files/var/local/claude-yolo/lib/docker-health.bash:56-62`** (zombie verdict from a
  pgrep that sees one argv spelling). Not fixed here: this tree is no longer deployed (hosts
  install ccy from the pinned lts-agentic-ccy release, `files/usr/local/share/ccy/ccy-release.pin`;
  `.claude/rules/ccy-version-bump.md`), so an edit here reaches no host, and ccy's code is
  changed in its own repository. **Referred to the ccy repository as
  [lts-agentic-ccy#233](https://github.com/LongTermSupport/lts-agentic-ccy/issues/233)**: the zombie scan should ask the engine which containers have a client attached, or call
  a container whose attachment it cannot see "no attached `run` process found", not a zombie;
  the pgrep-error case (class B) goes with it. The copy here is due for deletion under
  "Moved code is deleted" (src-go/CLAUDE.md).

**Class B, under the section 4 bullet "Accepting a known [Instance] as unfixed for any
reason."** 13 instances: findings 13-20, 22, 25, 26, 27 and finding 10's probe (11 and 12
are fixed on F44 by merge d88b16523, branch fix-unifi-probe-live; 24's pgrep error goes
upstream with 24, in lts-agentic-ccy#233). They are deferred to issue #719 (its comment of
2026-12-20 records 22 and 10's probe and the revised class sentence), and #719 asks the owner only about widening `probe-failure-permits`; whether
these 13 stay unfixed meanwhile is the owner's decision. What it would cost: each is a probe
whose non-zero exit must be split into the "not there" answer and a failure that stops, as
issue #640 did for play-unifi-controller.yml.

No rule exists, so there is no rule to leave unmerged.

## Permanence

No rule, so nothing enters the blocking checks. The reproduction tests are permanent: they run
in `./scripts/qa-helper-tests.bash` (helpers), go-qa's test stage (nvidiastatus), the run.bash
suites, and the new `check-pinned-versions` gate, all under `qa-changed.bash` and
`qa-all.bash`.

Entry-point runs, none of which finished: the practitioner's `qa-changed.bash` on the first
fix passed every gate it reached and was stopped by a 590-second timeout; the conformance
review's run (`--base b3fab14fe~1` at `8375d6fa2`, 1200 seconds) passed every gate it reached
(toolchain, bash-syntax, shellcheck, semgrep, ruff, unit-tests, ansible-patterns, docs,
go-qa in diff mode, bash-limits, the rule gates, version-pins, plan-tests, gitleaks,
ccy-version-bump, and the run.bash suites) and was cut off before its summary; this round's
run is under Conformance review. ansible-syntax cannot run in a linked worktree (no vault
password file), so `be14beb0e` (play-nvidia.yml) is not syntax-checked locally, and
ansible-lint is not installed in the container. The run completes in GitHub CI, which runs
`qa-changed.bash` on a `ci/` branch and `qa-all.bash` on the release flow
(`.github/workflows/qa.yml`); not changed here.

## Toolchain and detector gaps

- **The class is undefended, by section 2, not clause 3.2.** No pattern expresses it; the two
  techniques and their results are under Rule, and the decision is listed in
  CLAUDE/GoProjectRules.md. The next instance is caught only by review and by the per-site
  tests.
- **No manifest declaration** and no known-gap record exist; the listing entry is the
  enumerable record.
- **No runner for playbook display templates:** a `debug: msg` template cannot be unit tested
  under the stdlib-only helper rule.

## The original defect

Fixed conventionally in `7d74f66a6`: NEVER is UNSEEN, worded as no evidence either way, in
every place the state is shown. The reproduction is `TestNoEvidenceIsNotAbsence` (red in
`ad5227910`, green from `7d74f66a6`): a play that installs packages and deploys a file, with only
the packages present, is `UNSEEN` / `PLAY unseen`, and the legend says "no evidence either way".

## Conformance review

**Round 1** (`2026-12-20-negative-verdict-from-partial-evidence-review.md`, range
`b3fab14fe~1..8375d6fa2`): **does not conform yet.** Its findings, as returned, and what
resolved each:

| #   | Finding (kind)                                                                                  | Resolved by                                                                                                                                                                                                       |
| --- | ----------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | Class B moved out with a sentence that is not Part B's; 24 is class A (report, and work for 24) | Report: class A restated by mechanism, class B deferred under section 2 and referred with its count, 22 and 10's probe under "To add to #719"; 24 marked class A and referred upstream (its tree is not deployed) |
| 2   | No-detector conclusion routed as clause 3.2, one technique, not enumerable (work)               | Two techniques drafted and run, results under Rule; routed under section 2; listing entry in CLAUDE/GoProjectRules.md (`9eccf96fb`)                                                                               |
| 3   | Finding 9 half fixed: the verdict still claims a build (work)                                   | Red `432fc8cfa`, fixed `ea0f12af8`                                                                                                                                                                                |
| 4   | Finding 29 referred for size (work)                                                             | Red `c8d001101`, fixed `440d94f15`, dropped from the referrals                                                                                                                                                    |
| 5   | "Owner decision on record" for 5 not shown (report)                                             | Decisions referred: document and section cited for 5 and 7; 5 rests on the silent-server requirement                                                                                                              |
| 6   | "Each fixed site has a unit test" contradicts Fixes (report)                                    | Defect and class: sites 4 and 10 named as not pinned, with reasons                                                                                                                                                |
| 7   | Permanence and the entry-point run (report)                                                     | Permanence: which gates passed, ansible-syntax could not run, CI completes the run                                                                                                                                |

This round's entry-point run, `qa-changed.bash --base 14a56e879` over the fixes before they
were committed, passed toolchain, bash-syntax, shellcheck, shell-directives, semgrep,
ready-wait-files, unit-tests (10 modules) and docs, and was cut off in go-qa by its 1500-second
limit (`✗ qa-changed interrupted`). Each gate it had not reached was then run on its own over
the same tree, all passing: `qa-go-qa.bash --changed --base 14a56e879` (fmt, golangci,
analyzers, deadcode, vuln, mod, build, test; exit 0), `qa-bash-limits.bash`, `qa-docs.bash`,
and the suites it routed (`test-check-pinned-versions.bash` 9 of 9, `test-meta-deploy.bash`
47, `test-qa-docs-exit-codes.bash` 6, `test-qa-changed.bash` 199), plus `go test` of
`qa/all`, `qa/gates`, `qa/docs` and `qa/changed`.

**Round 2:** pending, on the new final commit (findings 2, 3 and 4 changed the work).
