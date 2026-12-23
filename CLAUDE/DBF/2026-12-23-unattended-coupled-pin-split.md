# Defence Before Fix report: a coupled pin the unattended self-update skips silently (issue #763)

Addresses #763. Plan 00137 (unattended server self-update). Branch `fix-selfupdate-teamchat-pin`,
19 commits over `origin/F44`, tip `22ab84b53`.

**Status: draft for the conformance reviewer. The conformance review has not run.**

## Specification followed

Method specification 1.1.0 (`SPEC.md`, "This is version 1.1.0 of the specification", its
header), companion to the detector specification 1.0.0 and the toolchain specification 0.2.0.
The copy read is the cached one in the defence-before-fix plugin's data directory (plugin
0.3.0), with the `project-prompt.md` generated from it beside it. The refresh script was not run
for this report; every quotation below is from that cached copy.

## Toolchain

- **Language:** Python. The class lives in which Ansible play reads which release pin, and the
  only reader of that graph is the self-update mapper, `helpers/self_update/affected_plays.py`
  (stdlib Python). The plugin's `references/toolchain/python.md` guide was used.
- **Rule host:** a project-built check script, `helpers/self_update/coupled_pins.py`
  (`python3 -m helpers.self_update.coupled_pins`), the "abstract-syntax-tree check script" row
  of the Python guide's host order ("Classes needing project knowledge no generic host has").
  It is lower in that order than Pylint and Semgrep. It was chosen because the class is a fact
  of the play graph: a play's text, the task files it imports and the vars files it loads. That
  graph is spread over YAML files no Python linter reads, and Semgrep cannot follow
  `import_tasks` or `vars_files` from one file to the next. The mapper already resolves that
  graph (`play_inputs`, `affected_plays.py:1039`), and the cycle trusts it, so the rule reuses it.
- **Entry point:** the rule runs as the test
  `tests/helpers/self_update/test_coupled_pins.py` `TestRealRepo.test_no_coupled_pin_is_skipped_silently`,
  which `scripts/qa-helper-tests.bash` runs (row `helper-tests`, `scripts/qa-gates.tsv:60`).
  `qa-changed.bash` and `qa-all.bash` run that gate, and CI runs both
  (`.github/workflows/qa.yml:472` and `:482`).
- **Listing, identifier resolution, single-rule harness:** the listing is the rule's section in
  `CLAUDE/QA.md` (`### coupled-pin-skipped-silently`), beside the mapper's other rules.
  The identifier resolves to that section. The single-rule harness is the detector run
  directly (exit 1 on a finding, 2 on no answer, `--sweep` for every pin and its readers) or the
  one test module, `python3 -m unittest tests.helpers.self_update.test_coupled_pins`.
- **Manifest declaration:** none. The only tracked file naming the plugin is
  `.claude/settings.json`, which enables it. Nothing declares a spec version.
- **Calibration:** the project records none for Python check scripts. Assumed: the rule judges
  the real checkout, every pin matching the mapper's `PIN_FILE`
  (`files/usr/local/share/<tool>/<name>.pin`, `affected_plays.py:101`), against the allowlist
  `helpers/self_update/unattended-plays.json`.

## Defect and class

**Originating instance.** `files/usr/local/share/teamchat/teamchat-release.pin`
(`teamchat_version`) must equal `ccy_teamchat_version` in
`files/usr/local/share/ccy/ccy-release.pin`, as the Go test ccy-release-drift
(`src-go/qa/toolchain/ccyreleasedrift_test.go`) holds. At F44 only
`playbooks/imports/play-teamchat.yml` installed teamchat, and the unattended cycle runs only the
allowlisted `playbooks/imports/play-claude-yolo.yml`. The F44 cycle's `_plays_to_run`
(`helpers/self_update/cycle.py:373-385` at `origin/F44`) returned only `report.run`, so the
mapper's `SKIP-NOT-ALLOWED` lines reached nobody. A ccy release that moved teamchat left the
host's teamchat behind, and nothing on the host said so. Issue #763 also reports the same
silence for the freeze tools.

**Class**, as named when the detector replaced the first defence (`36075c67f`): a pin bump whose
coupled play the unattended cycle skips without saying so.

**Hazard:** the host is left with two releases of a pin's tools and nothing says so. The
detector's message says this: "the host is left with two releases and nothing says so".

**How the class was drawn, in order.** The first defence (`6c8690cca`) drew the class as "a
coupled pin the unattended cycle cannot move" (the search file's title: "unattended-moved pin
whose coupled partner is deployed by a non-allowlisted play"). It was a hand-listed test
(`COUPLED_PINS`, two pins), not a detector. The coordinator found it would miss a new coupled
pin, and that the freeze tools were in the class. The owner then chose option (ii): a coupled
pin's skipped play is reported loudly as `SKIP-NOT-ALLOWED` and left to the main run, and
nothing new runs unattended. So the split is accepted and the silence is the defect. The class
was redrawn to that sentence, and `36075c67f` built a detector for it. The redraw follows the
owner's choice. It is recorded here so the reviewer can judge it, and under Decisions referred.

**Reported as a behaviour.** Yes: the skip is silent. A check a Runner executes pins the
behaviour: `tests/helpers/self_update/test_cycle.py` `TestCoupledPinSkip` (`:923`) holds that
every coupled skip reaches the journal and an alert, and that the deployed record repeats it
(`:963`). These tests were added with this remediation.

## Rule

- **Detector:** `helpers/self_update/coupled_pins.py`. **Identifier:**
  `coupled-pin-skipped-silently`. **Documentation:** `CLAUDE/QA.md` `### coupled-pin-skipped-silently`
  (what it is, its limits, why it exists, how to fix a finding).
- **Message** (`coupled_pins.py:177`, one line per finding):
  `coupled-pin-skipped-silently <pin> <skipped play>: the unattended cycle runs <allowlisted play> on a change to this pin and skips this play, and the mapper's SKIP-NOT-ALLOWED line does not name the pin, so the host is left with two releases and nothing says so`.
  A value-coupled finding also names its partner (`(value coupled to <pin>)`).
- **Width.** No pin is listed by hand. The rule takes every pin file. For each pin it finds every
  play that reads it, through the mapper's `play_inputs` (the play text, included task files and
  loaded vars files). A pin is coupled when an allowlisted play reads it and a play off the list
  reads it too. Two pins are also coupled by value: `affected_plays.value_coupled_pins`
  (`:1167`) derives a coupling from the pins' own top-level key names. A key named
  `<own tool>_<K>`, where `K` is another pin's top-level key and starts with that pin's tool, is
  this pin's record of that value. Couplings chain transitively (`partners`, `:1190`). The rule
  asks the mapper's CLI about every coupled pin. A coupled skip is silent unless the mapper's
  line is `SKIP-NOT-ALLOWED <play> coupled-pin <pin> ...` and names that pin (`silent`,
  `coupled_pins.py:118`).
- **What it deliberately excludes** (no hazard):
  - A pin read only by allowlisted plays: every reader moves.
  - A pin read only by plays off the list: nothing moves it unattended.
  - The same key in two pins (both `tuwunel.pin` files' `tuwunel_version`): that names a shared
    upstream, and neither pin records the other's value.
- **What it does not check, and what holds it instead.** The rule checks that the mapper names
  the skip, not that the cycle announces it. The announcement is held by
  `test_cycle.py::TestCoupledPinSkip`.
- **Next wider rule considered:** a value coupling declared anywhere, by any name. That would
  mean reading every equality a test holds between two pins (today only the Go drift test's one
  pair) rather than deriving couplings from the naming convention. It was not built because no
  such coupling exists today. Two tests hold the gap shut on this tree:
  `test_the_equality_the_drift_test_holds_between_two_pins_is_a_value_coupling` ties the Go
  test's constants to a derived pair, and
  `test_the_value_couplings_of_this_checkout_are_exactly_the_teamchat_pair` holds the list to
  that one pair. It was not rejected because the hazard cannot arise. Referred below.

## Proof

Every red is a commit of its own, followed by its green. The shas below were checked against
`git log --oneline origin/F44..HEAD`.

| Step                                               | Red                                                                                                                                                                   | Green                                                                                      |
| -------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| First defence (hand-listed), the teamchat pin      | `6c8690cca`: `decide` for `teamchat-release.pin` gives `report.run == []`                                                                                             | `683094d9a`: the claude play installs the pinned teamchat                                  |
| Main-run order (a defect the first fix introduced) | `dd2704e11`: `test_the_main_run_provisions_teamchat_before_the_claude_play_installs_it`, "30 not less than 20"                                                        | `bfb5bcfda`: the claude play imported after `play-teamchat.yml`                            |
| The detector                                       | `36075c67f`: exit 1, four findings (lxcfreeze, podfreeze, claude-code-consumer on the ccy pin; play-teamchat on the teamchat pin); gate `failures=1` of 14            | `87a9c5799`: no output, exit 0; the mapper's four lines name the pin                       |
| Value coupling                                     | `5acb566b5`: 27 tests, `failures=5, errors=9`; the detector is silent on a value-coupled skip (`0 != 1`)                                                              | `6a3f24e20`                                                                                |
| Review F0: the derivation held to the tree         | none: `9f26e1bd8` adds the exact-pair test, proven to bite in a throwaway run with `pin_keys` patched (key renamed: `[] != [...]`; second coupling: one more element) | `9f26e1bd8`                                                                                |
| Review F4: a chain of value couplings              | `53ee97f4c`: `partners(TOOL)` lacks `SOLO`                                                                                                                            | `891b19b19`                                                                                |
| Review F1: a skipped play the rule cannot see into | `d8ea143d1`: `FAILED (failures=2, errors=1)`, no `survey()`, no `UNFOLLOWED` line                                                                                     | `e06dcd00d` (also fixes the red commit's test fault: `TestUnfollowed` inherited `TestCli`) |
| Review F2: the deployed record repeats the skip    | `2146a1770`: the `SKIP-NOT-ALLOWED ... podfreeze.yml coupled-pin ...` line not found in `every restored session is running`                                           | `22ab84b53`: `test_cycle` 127 tests OK                                                     |

**The detector's red, as run** at `36075c67f` (mapper unchanged): `python3 -m helpers.self_update.coupled_pins`
from the worktree root, exit 1:

```
coupled-pin-skipped-silently files/usr/local/share/ccy/ccy-release.pin playbooks/imports/optional/common/play-lxcfreeze.yml: the unattended cycle runs playbooks/imports/play-claude-yolo.yml on a change to this pin and skips this play, and the mapper's SKIP-NOT-ALLOWED line does not name the pin, so the host is left with two releases and nothing says so
coupled-pin-skipped-silently files/usr/local/share/ccy/ccy-release.pin playbooks/imports/optional/common/play-podfreeze.yml: (same text)
coupled-pin-skipped-silently files/usr/local/share/ccy/ccy-release.pin playbooks/imports/play-claude-code-consumer.yml: (same text)
coupled-pin-skipped-silently files/usr/local/share/teamchat/teamchat-release.pin playbooks/imports/play-teamchat.yml: (same text)
```

The gate form, `python3 -m unittest tests.helpers.self_update.test_coupled_pins`, ran 14 tests
with `FAILED (failures=1)`, the failure being `test_no_coupled_pin_is_skipped_silently`.

**The value coupling's red on the real tree.** This was a temporary local change, never
committed and undone, with `git diff` empty afterwards. The line
`- "{{ root_dir }}/vars/teamchat-release.yml"` was removed from the claude play's `vars_files`.
The detector at `87a9c5799`, run from `git archive`, was then silent (exit 0), and the old
mapper printed a plain `SKIP-NOT-ALLOWED playbooks/imports/play-teamchat.yml`. The committed
gate for this case is
`test_the_teamchat_skip_stays_coupled_if_the_claude_play_stopped_reading_its_pin`.

**The rule was loaded** in each red: each one fired, on the real tree or on its fixtures, in the
run that judged it. The fixtures are kept as the rule's own tests in
`tests/helpers/self_update/test_coupled_pins.py` and `test_affected_plays.py`
(`TestValueCoupledPins`).

## Independent search

**File:** `CLAUDE/DBF/2026-12-23-unattended-coupled-pin-split-search.md`, committed in
`6c8690cca`. It was written before any rule existed, by a searcher that was given the class and
hazard and not the rule. It ran no linter or detector. It ran
`affected_plays --changed` only as existing behaviour. The detector came eight commits later.

**Technique 1, text search:** grep over the tree for the pin and release names and version
variables, `must match`, `SKIP-NOT-ALLOWED` and its readers, and `git ls-files` for pin files.
It found instance 1 (the pin lines, the drift test, the pin headers) and instance 3 (the freeze
import in `tasks/deploy-freeze.yml`). It also showed that the F44 cycle code had no reader of
`SKIP-NOT-ALLOWED`, which reading alone could not prove for the whole tree.

**Technique 2, reading:** the claude and teamchat plays, the ccy release tasks, the freeze task,
the consumer play, the version and Go vars, both pin files, the drift tests and
`cycle.py _plays_to_run`. Reading found what text search could not:

- instance 2, an assert on a host tool another play owns, with no shared string;
- instance 4, an ldflag fed from a slurped launcher line;
- the judgements that `play-golang.yml` is imported by the allowlisted play and that fzf is one
  shared binary.

**Saturation.** Reading added instances 2 and 4, which text search had missed. Clause 3.1 says
"A second technique that turns up new [Instances] means a third is owed". No third technique is
on the record. This is a gap in this remediation, stated under Toolchain and detector gaps.

**Instances the rule initially missed, and the widening.** The first defence (`6c8690cca`)
missed instance 3, the freeze tools, because its hand list held only two pins. It was replaced
by a detector that finds coupled pins itself (`36075c67f`), and that detector catches instances
1, 3 and 4. The detector at first saw a coupling only through a shared reader. It was widened
to value coupling (`5acb566b5` and `6a3f24e20`) so that instance 1 stays caught if the claude
play stops reading the teamchat pin. The search wins over the rule. Every in-class finding is
now caught (Scope decision).

## Scope decision

**Class sentence, unchanged from its attribution at `36075c67f`:** "a pin bump whose coupled
play the unattended cycle skips without saying so". The earlier sentence and why it was redrawn
are under Defect and class.

**Parts, and whether the rule detects each:**

| Part                                                              | Detected | Shown by                                                                                                                                                 |
| ----------------------------------------------------------------- | -------- | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| "a pin": every release pin file, none listed by hand              | yes      | `TestPinFiles`; the `--sweep` lists all four pin files                                                                                                   |
| "coupled", through a play that reads it (text, tasks, vars files) | yes      | `TestReaders` (`test_a_pin_read_through_a_vars_file_is_read`); real red at `36075c67f` (freeze plays through `tasks/deploy-freeze.yml`)                  |
| "coupled", by value, with no shared reader                        | yes      | `TestValueCoupled`; real-tree red with the claude play's read removed; `test_the_teamchat_skip_stays_coupled_if_the_claude_play_stopped_reading_its_pin` |
| "coupled", by value through a chain                               | yes      | `TestPartners.test_partners_are_followed_through_a_chain` (red `53ee97f4c`)                                                                              |
| "coupled", by value under a key name that breaks the convention   | no       | in-class miss, the next wider rule; held on this tree by the exact-pair test (`9f26e1bd8`) and the Go tie test                                           |
| "coupled", through a reference the mapper cannot follow           | no       | in-class miss; such a play is named on an `UNFOLLOWED` line, and `TestRealRepoUnfollowed` holds the list (`d8ea143d1`, `e06dcd00d`)                      |
| "the unattended cycle skips"                                      | yes      | the rule asks the mapper's own `decide`, the function the cycle calls                                                                                    |
| "without saying so", at the mapper's line                         | yes      | `TestSilent`; real red at `36075c67f`                                                                                                                    |
| "without saying so", in the cycle's journal, alert and record     | no       | not the detector's: held by `test_cycle.py::TestCoupledPinSkip`, a Runner check (`87a9c5799`, `22ab84b53`)                                               |
| "without saying so", on a first cycle (no `deployed` record)      | no       | in-class miss: `_plays_to_run` (`cycle.py:385`) computes no skipped set when `deployed is None`; stated (review F3), not fixed                           |

**Every finding in the searcher's file:**

| Search finding                                                                    | Marked                                                                                                                                                        |
| --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. teamchat pin vs ccy pin (originating)                                          | caught by the rule (red `36075c67f`, `play-teamchat.yml` on `teamchat-release.pin`), by reader and by value                                                   |
| 2. host teamchat `notice` probe in the claude play                                | inside the class, caught through the same pin as 1 (the probe's tool is the teamchat pin's); its own fault was fixed by `683094d9a` and the order `bfb5bcfda` |
| 3. freeze tools from `ccy-release.pin`                                            | caught by the rule (red `36075c67f`, both freeze plays)                                                                                                       |
| 4. ccc `RequiredVersion` vs the ccy image                                         | caught by the rule (red `36075c67f`, `play-claude-code-consumer.yml`); #763 judged the mismatch harmless, and it is still reported                            |
| `ccy_image_go` vs `ccy_image_go_floor`                                            | outside the class, sentence (a) below                                                                                                                         |
| host Go (`golang_min_version`) vs Go builds in the claude play                    | outside the class, sentence (b)                                                                                                                               |
| `ccy_container_version` vs launcher, `ccy_libs`, `ccy_lib_commands`, `ccy_sha256` | outside the class, sentence (c)                                                                                                                               |
| fzf (`vars/fzf-pin.yml`)                                                          | outside the class, sentence (d)                                                                                                                               |
| agent-bus `tuwunel.pin` vs teamchat `tuwunel.pin`                                 | outside the class, sentence (e)                                                                                                                               |
| `vars/ccy-arch.yml`                                                               | outside the class, sentence (f)                                                                                                                               |
| no report of skipped plays (`cycle.py` reads no `SKIP-NOT-ALLOWED`)               | the class itself, as redrawn: the silence every finding above shares, fixed by `87a9c5799`                                                                    |

**Outside the class: the clause 3.3 Part B sentence and its confirmation.**

- (a) "The floor is read by no play, and `ccy_image_go` and the Dockerfile ARG it must match
  move together in the one allowlisted play." Confirmed by the searcher's reading
  (`ccyimagego_test.go:57-70`; `tasks/ccy-release-tree.yml` refuses a mismatch).
- (b) "The claude play imports `play-golang.yml`, so the toolchain moves with it." Confirmed by
  the searcher's reading of `play-claude-yolo.yml` (line 8).
- (c) "All come from one tarball deployed by one play, which checks them against each other."
  Confirmed by the searcher's reading of `tasks/ccy-release-tree.yml`.
- (d) "One shared pin installs one `/opt/fzf-<version>` with one link for every play, so there
  is no partner to fall behind." Confirmed by the searcher's reading of the four importers.
- (e) "Neither pin is read by an allowlisted play, so nothing moves one unattended." Confirmed by
  text search (`agent-bus-install` only in `play-agent-bus-v1-removal.yml`) and by the `--sweep`
  (both pins: no allowlisted reader).
- (f) "One file read by the same command task for every play; there is no second pin."
  Confirmed by the searcher's reading.

**In-class misses and their routes.**

1. **A value coupling under a key that breaks the naming convention.** This is the next wider
   rule. Route: an owner decision under section 4, because it was rejected since no instance
   exists today. The exact-pair test fails on any new or renamed coupling, so a person looks.
2. **A play off the list that reads a pin through a reference the mapper cannot follow** (review
   F1). The rule cannot say such a play reads a pin. As a finding, it would turn the gate red on
   the one such play today, `play-self-update.yml:486`, the password file path read from
   `ansible.cfg`, which is not a pin. That would be a false positive. Instead it is named on an
   `UNFOLLOWED` line, and the exit code is unchanged. Route: an owner decision under section 4,
   because the wider check cannot be built without false positives. The hazard is not absent.
3. **The cycle's announcement** is outside what the detector reads. Route: held by a Runner
   check (`TestCoupledPinSkip`), as clause 3.1 allows for a behaviour. That check is not a rule,
   so it is stated here.
4. **A first cycle** (review F3). With no base commit there is no changed set, so "which skipped
   plays read a pin the run moves" is undefined. Stated in `DESIGN-cycle.md` and in the QA.md
   Limits paragraph, and not fixed. Route: an owner decision under section 4. Every play off the
   list is owed to the main run on a fresh host anyway, but that is a judgement, not a proof
   that the hazard is absent.

**Clauses relied on, quoted verbatim from the copy named above:**

- 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn too
  narrowly and the [Rule] MUST be widened until it catches them. Fixing those [Instances] by hand
  does not discharge the widening: they are still [Instances] the [Rule] missed, and where the
  [Practitioner] leaves the [Rule] unwidened because the wider check is harder to build without
  [False positives], that is the [Owner]'s decision under section 4 and is recorded as one."
- 3.1: "A second technique that turns up new [Instances] means a third is owed; a second that
  turns up nothing new means the search is done."
- 3.3 Part B: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision
  and is required by clause 3.1's upper bound."
- 3.3 Part B: "If the [Practitioner] **is not sure which**, the exclusion is [Suppression], and it
  goes to the [Owner] with the doubt stated."
- Section 4: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner]
  to name, where it was rejected because no [Instance] of it exists today rather than because
  the [Hazard] cannot arise there."
- Section 4: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it
  should be, where the reason is that the wider check is harder to build without \[False
  positives\] rather than that the [Hazard] is absent from what it would add. The [Instances] the
  search found are fixed regardless; what stays with the [Owner] is the [Class] left partly
  undefended."

## Sweep and count

**Scope:** every release pin file (`files/usr/local/share/<tool>/<name>.pin`) and every candidate
play the mapper knows (`candidate_plays`, `affected_plays.py:1094`), against the real allowlist.
The class can occur only where a play reads a pin the cycle may move, which is first-party
Ansible. No other language deploys a pin. No vendored or generated tree holds a play.

**Run:** `python3 -m helpers.self_update.coupled_pins --sweep` at `87a9c5799` and again at the
tip. It reports four pin files and one value coupling (`ccy-release.pin` `ccy_teamchat_version`
to `teamchat-release.pin` `teamchat_version`). **Count: 4 coupled skips**:

- `play-lxcfreeze.yml`, `play-podfreeze.yml` and `play-claude-code-consumer.yml` on
  `ccy-release.pin`;
- `play-teamchat.yml` on `teamchat-release.pin`.

Both `tuwunel.pin` files have no allowlisted reader. At the tip the run also prints one
`UNFOLLOWED` line, for `play-self-update.yml` (in-class miss 2).

**Narrowing:** the three exclusions under Rule, each excluding hazard-free code only. No
exclusion was made because of the count.

## Fixes

All 4 coupled skips are fixed by one change that applies to every coupled pin, in `87a9c5799`:

- `affected_plays.decide` (`:1205`) returns `Report.coupled`, and the CLI line names the pin
  (`:1268`).
- `cycle._announce_split` (`cycle.py:402`) writes each line to the journal. It then writes and
  alerts an in-progress result, outcome `coupled-pin-skipped` at phase `plan`, which names each
  play and pin and the main run. That outcome is classified in `published.IN_PROGRESS_OUTCOMES`
  (`published.py:41`).
- The allowlisted plays then run as before. A dry run prints the lines, and a skip with no
  coupled pin announces nothing.

Later changes extend it:

- `6a3f24e20` names the skipped reader of a value-coupled pin, both ways round.
- `891b19b19` follows a chain of value couplings.
- `22ab84b53` carries the skip lines across the reboot in `owed-verify` (`Owed.skipped`,
  `cycle.py:218`) and repeats them in the `deployed` result's detail (`cycle.py:599-602`).

Each of the four was examined individually: does leaving the play to the main run keep the host
working? The freeze tools stay at the old release until the main run, and the alert says so. On
ccc, #763 judged the mismatch harmless, and it is still reported. For teamchat, `683094d9a` made
the allowlisted play install the pinned teamchat programs, so the programs move unattended. The
rest of `play-teamchat.yml` (the group and the teams) is still skipped, and that skip is
announced.

No instance was satisfied by suppressing the rule. None was satisfied by adding a play to the
allowlist: `helpers/self_update/unattended-plays.json` still holds only
`playbooks/imports/play-claude-yolo.yml`, unchanged against `origin/F44`
(`git diff --quiet origin/F44 HEAD -- helpers/self_update/unattended-plays.json`). The two-release
state itself remains by the owner's choice (ii) (below).

## Decisions referred to the owner

1. **The split is left in place, and only the silence is fixed.** Bullet: "Accepting a known
   [Instance] as unfixed for any reason." The owner chose option (ii): a loud
   `SKIP-NOT-ALLOWED`, the play left to the main run, no allowlist change. Count: 4 coupled
   skips announced, and 4 two-release states that last until the main run. Fixing the split
   would mean adding the freeze, ccc and teamchat plays to the unattended allowlist, or the
   teamchat pattern (a shared task file the allowlisted play imports). What runs unattended is
   the owner's to decide.
2. **The next wider rule**, a value coupling under any name. The bullet is quoted above
   (section 4, next wider rule). Count fixed 0, remaining 0. Building it would mean declaring
   pin equalities in one data file that the Go drift test and the mapper both read, in place of
   the naming convention.
3. **A play off the list the rule cannot see into** (in-class miss 2). The bullet is quoted above
   (section 4, narrower rule). Count 1 named (`play-self-update.yml`, not a pin read), 0 known to
   read a pin. Fixing it would mean the mapper resolving that reference, or the owner accepting
   the `UNFOLLOWED` listing as the defence.
4. **A first cycle announces no split** (in-class miss 4, review F3). The same bullet. Count 0
   known. Fixing it would need a new rule for what counts as moved on a fresh host.
5. **The redrawn class.** The class changed from "cannot move" to "skips silently" after the
   owner's choice. It is recorded so the owner can confirm the redraw.

The rule is merged at full width on this branch, and nothing is weakened. The branch is not
merged to F44.

## Permanence

The rule is the test `test_no_coupled_pin_is_skipped_silently`, run by `qa-helper-tests.bash`,
which `qa-changed.bash` and `qa-all.bash` run and which fails on any finding. CI runs both
(`.github/workflows/qa.yml:472`, `:482`). This branch does not change that configuration.

Runs on the final tree, by the agents that did the work (not re-run for this report):

- Every `tests.helpers.self_update.test_*` module by name (the `qa-helper-tests` form):
  `Ran 552 tests`, `OK`.
- `scripts/test-self-update-cycle.bash`: `passed: 227 failed: 0`.
- `python3 -m helpers.self_update.coupled_pins`: exit 0, with one line,
  `UNFOLLOWED playbooks/imports/optional/common/play-self-update.yml playbooks/imports/optional/common/play-self-update.yml:486: root_dir ~ '/' ~`.
  That line is not a finding.
- `ruff check` on the five changed Python files: `All checks passed!`.
- `ruff format --check` on the same five files **fails** (exit 1 on all five). Three of them
  (`affected_plays.py`, `cycle.py`, `test_cycle.py`) already fail it on `origin/F44`, as do most
  files of `helpers/self_update/`. The two new files follow the same long-line style. No QA gate
  runs `ruff format`. They were not reformatted: that would rewrap whole files, 778 diff lines
  for `affected_plays.py` alone.
- `scripts/qa-extracted-trees.bash --base origin/F44`, re-run for this report:
  `EXTRACTED-TREES-OK: 29 changed file(s) judged against 91 extracted tree(s), none touched; 0 only remove lines under a frozen tree`.

**Not run:**

- The green run through the entry point: `qa-changed.bash` was not run on the final tree. The
  last recorded `qa-changed` pass is on `bfb5bcfda`'s tree, before the detector. This is owed.
- `ansible-syntax`: it cannot run in a worktree, which has no password file (#676).
- `qa-all`.
- No CI run on a `ci/` branch yet.

## Toolchain and detector gaps

- **No third search technique.** Clause 3.1 owes one, because reading found instances that text
  search missed. None is on the record.
- **No listing of Python check-script rules.** The project's Python rules have no listing like
  the Go catalogue. The `CLAUDE/QA.md` section is the only enumeration.
- **The value coupling has no declared source.** The repository states the ccy/teamchat equality
  only in Go test constants. No data file declares it, so the rule derives couplings from a
  naming convention.
- **The detector is slow.** It takes more than 20 s on the real tree.
- **`ansible-syntax` cannot run in a worktree** (#676).
- **Two faults met during the work**, reported to the coordinator for logging. These are not
  gaps of this rule:
  - `qa-command-class` silently drops a dest that is only a template with no `/`.
  - `lint_on_edit` lints a scratch file as if it were project code.

## The original defect

**The conventional fix.** `683094d9a` moves the teamchat program install whole into
`tasks/teamchat-release-install.yml`, with its values in `vars/teamchat-release.yml`. Both
`play-teamchat.yml` and the claude play import it. The claude play imports it as root under the
main playbook's teamchat gate (`play-claude-yolo.yml:78`, `:937`). The task file creates no
group or directory. It checks that they exist, and fails naming `play-teamchat.yml` if they do
not.

**A second defect introduced by that fix.** The claude play ran before `play-teamchat.yml` in
the main run, so the claude play would refuse on a fresh host. `bfb5bcfda` reorders the main
run, and the Plan 00137 journal entry `JOURNAL/2026-12-23/111623Z-decision-b6ac1b.md` records the
new order. Its test `test_the_main_run_provisions_teamchat_before_the_claude_play_installs_it`
was red at `dd2704e11` ("30 not less than 20") and is green from `bfb5bcfda`. No class was
attributed to this order defect. It was handled test-first, as a fault of the fix.

**The test that reproduced the original defect** was
`test_every_coupled_pin_moves_with_the_unattended_play`, red at `6c8690cca` and green at
`683094d9a`. It was **removed** in `36075c67f`, together with `COUPLED_PINS`, when the detector
replaced it. No test on the tip asserts that a change to `teamchat-release.pin` runs the claude
play. If the claude play stopped installing teamchat, the detector would see a loud coupled
skip, which is not a finding, so nothing would go red. Stated for the reviewer.

**Out of order against the method.** The original fix (`683094d9a`) came before the detector
(`36075c67f`), not after it. History is not rewritten.

**Not reproduced on a host.** No host run is recorded, and no `meta-deploy.list` entry was
added. The change is to the cycle code, which the self-update play deploys at its next run.

## Conformance review

Pending. The conformance review has not run on these commits.

**An earlier code review.** It is recorded here because its findings shaped the last seven
commits. An independent code reviewer, a separate agent working read-only, reviewed the tip
`6a3f24e20`. It ran nothing, and it did not read `test_coupled_pins.py`, the `test_cycle` hunk
or the docs. Its verdict was "YES, with 4 findings, none blocking". It also offered a "cheap
close" on the key-name derivation, recorded here as F0. Each item, and what resolved it:

| Item                                                                                       | Resolution                                                                                                                                                             |
| ------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| F0. the detector and mapper both call `value_coupled_pins`, so a derivation miss is unseen | fixed, `9f26e1bd8`: the exact-pair test over the real checkout                                                                                                         |
| F1. a skipped play read through an unfollowable reference is invisible                     | fixed as an `UNFOLLOWED` line, not a finding (`d8ea143d1`, `e06dcd00d`), with the QA.md Limits paragraph; the mapper's `decide` unchanged                              |
| F2. the announcement is one-shot                                                           | fixed, `2146a1770` / `22ab84b53`: the deployed record repeats the skip; `DESIGN-cycle.md` states the rest is one-shot by owner choice (ii)                             |
| F3. a first run computes no split                                                          | stated, not fixed (`DESIGN-cycle.md`, QA.md Limits): with no base commit the changed set is undefined, and fixing it needs a new rule for a fresh host; referred above |
| F4. `partners()` is one hop; a spacing nit in `decide()`                                   | fixed, `53ee97f4c` / `891b19b19`                                                                                                                                       |
