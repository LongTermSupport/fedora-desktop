# Defence Before Fix report: a coupled pin the unattended self-update skips silently (issue #763)

Addresses #763. Plan 00137 (unattended server self-update). Branch `fix-selfupdate-teamchat-pin`,
code tip `cade36b48` (the conformance review's F1 and F2 work, four commits after `26efcdacb` and
ending at `7dce4d47d`, then the test the second review asked for).

**Status: complete, landing on CI's verdict. Both conformance reviews are done, and the red and green
runs of their commits are independently reproduced (see Conformance review).**

## Specification followed

Method specification 1.1.0 ("**Version**: 1.1.0, published 2026-10-02", the first line under its
title), companion to the detector specification 1.0.0 and the toolchain specification 0.2.0. The
copy read is the **cached** one in the defence-before-fix plugin's data directory (plugin 0.3.0).
The refresh script was not run for this report, so no refresh output is quoted; every quotation
below is from that cached copy.

## Toolchain

- **Language:** Python. The class lives in which Ansible play reads which release pin, and the
  only reader of that graph is the self-update mapper, `helpers/self_update/affected_plays.py`
  (stdlib Python). The plugin's `references/toolchain/python.md` guide was used.
- **Rule host:** a project-built check script, `helpers/self_update/coupled_pins.py`
  (`python3 -m helpers.self_update.coupled_pins`), the "abstract-syntax-tree check script" row of
  the Python guide's host order, below Pylint and Semgrep. The class is a fact of the play graph
  (a play's text, its imported task files, its vars files, and since `b727ec690` the go.mod files
  its Go builds compile). No Python linter reads that graph, and Semgrep cannot follow
  `import_tasks` or `vars_files` across files. The mapper already resolves it (`play_inputs`), and
  the cycle trusts it, so the rule reuses it.
- **Entry point:** the rule runs as the test `tests/helpers/self_update/test_coupled_pins.py`
  `TestRealRepo.test_no_coupled_pin_is_skipped_silently`, which `scripts/qa-helper-tests.bash`
  runs (row `helper-tests` of `scripts/qa-gates.tsv`). `qa-changed.bash` and `qa-all.bash` run
  that gate, and CI runs both (`.github/workflows/qa.yml`).
- **Listing, identifier resolution, single-rule harness:** the listing is the rule's section in
  `CLAUDE/QA.md` (`### coupled-pin-skipped-silently`); the identifier resolves to it. The
  single-rule harness is the detector run directly (exit 1 on a finding, 2 on no answer,
  `--sweep` for every coupling, pin and reader) or the one module,
  `python3 -m unittest tests.helpers.self_update.test_coupled_pins`.
- **Manifest declaration:** none. Only `.claude/settings.json` names the plugin, enabling it.
  Nothing declares a spec version.
- **Calibration:** none recorded for Python check scripts. Assumed: the rule judges the real
  checkout, every pin matching the mapper's `PIN_FILE` (`files/usr/local/share/<tool>/<name>.pin`)
  and every go.mod outside `vendor/` and `testdata/`, against the allowlist
  `helpers/self_update/unattended-plays.json`.

## Defect and class

**Originating instance.** `files/usr/local/share/teamchat/teamchat-release.pin`
(`teamchat_version`) must equal `ccy_teamchat_version` in `files/usr/local/share/ccy/ccy-release.pin`,
as the Go test ccy-release-drift holds. At F44 only `playbooks/imports/play-teamchat.yml` installed
teamchat, and the unattended cycle runs only the allowlisted `playbooks/imports/play-claude-yolo.yml`.
The F44 cycle's `_plays_to_run` (`helpers/self_update/cycle.py` at `origin/F44`) returned only
`report.run`, so the mapper's `SKIP-NOT-ALLOWED` lines reached nobody. A ccy release that moved
teamchat left the host's teamchat behind, and nothing on the host said so. #763 reports the same
silence for the freeze tools.

**Class**, as named at attribution when the detector replaced the first defence (`36075c67f`): "a pin
bump whose coupled play the unattended cycle skips without saying so".

**Hazard:** the host is left with two releases of a pin's tools and nothing says so (the detector's
message: "the host is left with two releases and nothing says so").

**How the class was drawn, in order.** The first defence (`6c8690cca`) drew it as "a coupled pin the
unattended cycle cannot move", as a hand-listed test (`COUPLED_PINS`, two pins), not a detector. It
missed the freeze tools. The owner then chose option (ii): a coupled pin's skipped play is reported
loudly as `SKIP-NOT-ALLOWED` and left to the main run, and nothing new runs unattended. So the split
is accepted by the owner and the silence is the defect. The class was redrawn to the sentence above,
and `36075c67f` built a detector for it. Drawing the class is the practitioner's under section 4
("What [Class] the [Defect] belongs to, and where its bounds sit (clause 3.1)."); it is recorded so
the reviewer can judge it.

**Reported as a behaviour.** Yes: the skip is silent. A check a Runner executes pins the behaviour:
`tests/helpers/self_update/test_cycle.py` `TestCoupledPinSkip` holds that every coupled skip reaches
the journal and an alert, and that the deployed record repeats it. Added with this remediation.

## Rule

- **Detector:** `helpers/self_update/coupled_pins.py`. **Identifier:** `coupled-pin-skipped-silently`.
  **Documentation:** `CLAUDE/QA.md` `### coupled-pin-skipped-silently` (what it is, Limits, why it
  exists, how to fix a finding).

- **Message** (one line per finding):
  `coupled-pin-skipped-silently <pin> <skipped play>: the unattended cycle runs <allowlisted play> on a change to this pin and skips this play, and the mapper's SKIP-NOT-ALLOWED line does not name the pin, so the host is left with two releases and nothing says so`.
  A value-coupled finding also names its partner (`(value coupled to <pin>)`).

- **Width.** No pin is listed by hand. For each pin file the rule takes every play that reads it.
  A pin is read in three ways:

  - **through the play graph:** the mapper's `play_inputs` (the play text, included task files,
    loaded vars files);
  - **by value:** `affected_plays.value_coupled_pins` derives a coupling from the pins' own
    top-level key names. A key `<own tool>_<K>`, where `K` is another pin's key and starts with
    that pin's tool, records that value. Couplings chain transitively (`partners`);
  - **through a Go module** (`affected_plays.go_module_couplings`, `b727ec690`): a go.mod of the
    checkout (not under `vendor/` or `testdata/`) that requires a module at the version a pin's
    top-level key holds, where one `_` word of the key before its last is the module's name,
    couples the two. Its readers are the plays whose commands compile a package of that module's
    vendor tree, by the mapper's Go walk; for a module with no vendor tree, every play that builds
    a command of it. A `replace` decides what is compiled.

  A pin is coupled when an allowlisted play reads it and a play off the list reads it (or its
  partner) too. The rule asks the mapper's CLI about every coupled pin. A coupled skip is silent
  unless the mapper's line is `SKIP-NOT-ALLOWED <play> coupled-pin <pin> ...` naming that pin.

- **What it deliberately excludes** (no hazard):

  - a pin read only by allowlisted plays: every reader moves;
  - a pin read only by plays off the list: nothing moves it unattended;
  - the same key in two pins (both `tuwunel.pin` files): a shared upstream, not a record of the
    other's value;
  - a Go build that imports nothing of the coupled module, a play that only deploys the go.mod
    (`play-python.yml`), and a build of a command from another repository
    (`play-md-viewer.yml`'s `go_command_module`): none can fall out of step with the module;
  - an equal value under a key that does not name the module: `ccy_version` is `v0.1.69`, the
    teamchat version, by chance, a coupling that vanishes when the two versions part.

- **Limits** (from `CLAUDE/QA.md`): a play off the list that reads a pin through a reference the
  mapper cannot follow is no finding but is named on an `UNFOLLOWED <play> <where>` line, and a
  real-tree test holds that list (today `play-self-update.yml`, the password file path read from
  `ansible.cfg`). The cycle's first run (no `deployed` record) has no base commit, so it
  announces the whole coupled set instead: the mapper's answer for a change to every pin file,
  the set `--sweep` reports (`TestFirstCycleCoupledPinSkip`). A Go module coupling is read only
  from a go.mod `require` and a pin's key name: a pin holding a module's version under a key that
  does not name the module, or a version a command takes some other way (an ldflag set from a
  pin, a value read from a release's files at play time), is not seen. A require at a Go
  pseudo-version couples with a key naming the module that holds the full commit its 12 hex
  digits start (`_same_build`). Such an ldflag is
  caught only when the play also reads the pin file, as `play-claude-code-consumer.yml` does for ccc.

- **What it does not check, and what holds it instead.** The rule checks that the mapper names the
  skip, not that the cycle announces it; `test_cycle.py::TestCoupledPinSkip` holds the
  announcement.

- **Next wider rule considered:** a coupling by equal value under any key name, between two pins or
  a pin and a go.mod require. **Why not built:** it fires a false positive on this tree at once:
  `ccy_version` and the teamchat module are both `v0.1.69` by chance, and that "coupling" would
  vanish the moment the two versions part. The key-name check is what tells a recorded value from a
  coincidence. Two tests hold the derived set to the tree, so a renamed key or a new coupling under
  the convention fails and a person looks: the exact-couplings test (one `VALUE`, two `GOMOD`) and
  the exact coupled-skips test. An earlier draft of this report gave "no such coupling exists
  today" as the reason; the false positive found in the Go module round is the reason recorded now.

## Proof

Every red is a commit of its own, followed by its green (shas from `git log --oneline origin/F44..HEAD`).

| Step                                               | Red                                                                                                                                                                                                                                                         | Green                                                                                      |
| -------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| First defence (hand-listed), the teamchat pin      | `6c8690cca`: `decide` for `teamchat-release.pin` gives `report.run == []`                                                                                                                                                                                   | `683094d9a`: the claude play installs the pinned teamchat                                  |
| Main-run order (a defect the first fix introduced) | `dd2704e11`: "30 not less than 20"                                                                                                                                                                                                                          | `bfb5bcfda`: the claude play imported after `play-teamchat.yml`                            |
| The detector                                       | `36075c67f`: exit 1, four findings; gate `failures=1` of 14                                                                                                                                                                                                 | `87a9c5799`: exit 0; the mapper's four lines name the pin                                  |
| Value coupling                                     | `5acb566b5`: `failures=5, errors=9`; detector silent on a value-coupled skip (`0 != 1`)                                                                                                                                                                     | `6a3f24e20`                                                                                |
| Review F0: the derivation held to the tree         | none: `9f26e1bd8` adds the exact-pair test, proven to bite in a throwaway run with `pin_keys` patched (`[] != [...]`; one more element)                                                                                                                     | `9f26e1bd8`                                                                                |
| Review F4: a chain of value couplings              | `53ee97f4c`: `partners(TOOL)` lacks `SOLO`                                                                                                                                                                                                                  | `891b19b19`                                                                                |
| Review F1: a skipped play the rule cannot see into | `d8ea143d1`: `FAILED (failures=2, errors=1)`                                                                                                                                                                                                                | `e06dcd00d` (also fixes the red commit's test fault: `TestUnfollowed` inherited `TestCli`) |
| Review F2: the deployed record repeats the skip    | `2146a1770`: the `SKIP-NOT-ALLOWED ... podfreeze.yml coupled-pin ...` line not found in `every restored session is running`                                                                                                                                 | `22ab84b53`: `test_cycle` 127 tests OK                                                     |
| Search 3: a pin a Go module build reads            | `8b77c4982`: `Ran 45 tests`, `FAILED (failures=8, errors=9)`; no `go_module_couplings`; `('…play-agent-bus-element.yml', '…teamchat-release.pin') not found in [('playbooks/imports/play-teamchat.yml', '…')]` and the same for `play-teamchat-element.yml` | `b727ec690`: the 15 self-update modules `Ran 573 tests`, `OK`                              |
| Conformance review F1: a first cycle announces     | `38d03fc19`: `test_cycle` `Ran 131 tests`, `FAILED (failures=3)`; `'every_pin_plays' not found in [...]`, the skip line `not found in 'every restored session is running'`                                                                                  | `b4805edc2`: `test_cycle` `Ran 131 tests`, `OK`                                            |
| Conformance review F2: a pseudo-version as a hash  | `3c97d7041`: `TestPseudoVersionCoupling` `Ran 4 tests`, `FAILED (failures=3)`; `[] != [GoModuleCoupling(... key='ccy_source_commit' ...)]` for each form                                                                                                    | `7dce4d47d`: `Ran 4 tests`, `OK`; the real tree's `--sweep` couplings unchanged            |
| The original defect's reproduction                 | `d2281ea7a` on the pre-fix tree `683094d9a^`: `'playbooks/imports/play-claude-yolo.yml' not found in []`                                                                                                                                                    | `d2281ea7a` on the tip: passes                                                             |

**The detector's red, as run** at `36075c67f` (mapper unchanged), `python3 -m helpers.self_update.coupled_pins`, exit 1:

```
coupled-pin-skipped-silently files/usr/local/share/ccy/ccy-release.pin playbooks/imports/optional/common/play-lxcfreeze.yml: the unattended cycle runs playbooks/imports/play-claude-yolo.yml on a change to this pin and skips this play, and the mapper's SKIP-NOT-ALLOWED line does not name the pin, so the host is left with two releases and nothing says so
coupled-pin-skipped-silently files/usr/local/share/ccy/ccy-release.pin playbooks/imports/optional/common/play-podfreeze.yml: (same text)
coupled-pin-skipped-silently files/usr/local/share/ccy/ccy-release.pin playbooks/imports/play-claude-code-consumer.yml: (same text)
coupled-pin-skipped-silently files/usr/local/share/teamchat/teamchat-release.pin playbooks/imports/play-teamchat.yml: (same text)
```

**The value coupling's red on the real tree** was a temporary, uncommitted change (the claude play's
`vars/teamchat-release.yml` line removed from `vars_files`, `git diff` empty afterwards): the detector
at `87a9c5799` was silent and the old mapper printed a plain `SKIP-NOT-ALLOWED playbooks/imports/play-teamchat.yml`.
The committed gate for it is `test_the_teamchat_skip_stays_coupled_if_the_claude_play_stopped_reading_its_pin`.

**The Go module widening's red on the real tree** is in `8b77c4982` itself: the real-tree test
`test_a_teamchat_pin_change_names_the_element_plays_skip_with_the_pin` and the exact coupled-skips
test fail there with the source unchanged. One test, `test_the_detector_is_green_when_the_mapper_names_it`,
passed at red only because the old detector found no pairs to check.

**The rule was loaded** in each red: each one fired, on the real tree or on its fixtures, in the
run that judged it. The fixtures are the rule's own tests in `test_coupled_pins.py` and
`test_affected_plays.py`.

## Independent search

Four techniques, each in its own committed file under `CLAUDE/DBF/`, none invoking the detector:

| Technique                | File                                                  | Found that the others could not                                                                                                                         |
| ------------------------ | ----------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. text search           | `2026-12-23-unattended-coupled-pin-split-search.md`   | instance 1 and instance 3 (the freeze import in `tasks/deploy-freeze.yml`); that the F44 cycle had no reader of `SKIP-NOT-ALLOWED` anywhere in the tree |
| 2. reading               | the same file                                         | instance 2 (an assert on a host tool another play owns, no shared string); instance 4 (an ldflag fed from a slurped launcher line)                      |
| 3. change history        | `2026-12-23-unattended-coupled-pin-split-search-3.md` | the vendored teamchat module: it moves with the pin only in commits (`aeb8dbd52`, `38da1e198`, `4715334f9`), in no pin file or play                     |
| 4. asking the two owners | `2026-12-23-unattended-coupled-pin-split-search-4.md` | nothing new in class: the ccy repository's seat named six commands, the teamchat repository's seat none                                                 |

Techniques 1 and 2 were written in `6c8690cca`, before any rule existed, by a searcher given the
class and hazard and not the rule. Technique 3 was run after the detector existed, by a searcher that
did not open the rule's files or run the mapper. Technique 4 asked the seats that own the ccy and
teamchat repositories. Stated plainly (conformance review F5): searches 3 and 4 were run after the
rule existed and after its first sweep, not before it; neither invoked the detector, and search 3's
outcome widened the rule (red `8b77c4982`). Search 4 records the seats' answers in substance, not
verbatim.

**Saturation.** Reading added instances 2 and 4, so a third was owed; change history added the Go
module coupling, so a fourth was owed; asking the owners added no in-class instance the rule now
misses. The search is saturated at the fourth technique.

**Instances the rule initially missed, and the widenings.** The hand-listed first defence missed the
freeze tools; the detector (`36075c67f`) replaced it. The detector at first saw a coupling only through
a shared reader; it was widened to value coupling (`5acb566b5`, `6a3f24e20`) and its chains
(`53ee97f4c`, `891b19b19`). Search 3's Go module coupling was missed by the rule; the rule was widened
to it (red `8b77c4982`, green `b727ec690`). The search wins over the rule: every in-class finding of the
four searches is now caught.

## Scope decision

**Class sentence, unchanged from attribution at `36075c67f`:** "a pin bump whose coupled play the
unattended cycle skips without saying so".

**Parts, and whether the rule detects each:**

| Part                                                                  | Detected | Shown by                                                                                                             |
| --------------------------------------------------------------------- | -------- | -------------------------------------------------------------------------------------------------------------------- |
| "a pin": every release pin file, none listed by hand                  | yes      | `TestPinFiles`; the `--sweep` lists all four pin files                                                               |
| "coupled", through a play that reads it (text, tasks, vars files)     | yes      | `TestReaders`; real red at `36075c67f` (freeze plays through `tasks/deploy-freeze.yml`)                              |
| "coupled", by value, with no shared reader                            | yes      | `TestValueCoupled`; the real-tree red with the claude play's read removed                                            |
| "coupled", by value through a chain                                   | yes      | `TestPartners.test_partners_are_followed_through_a_chain` (red `53ee97f4c`)                                          |
| "coupled", through a Go module a play compiles                        | yes      | the go.mod fixtures and the real-tree tests (red `8b77c4982`, green `b727ec690`)                                     |
| "coupled", through a value a play reads from a release at play time   | partly   | caught when the play also reads the pin file (ccc); otherwise an in-class miss, below                                |
| "coupled", under a key that does not name the coupled value or module | no       | in-class miss: the next wider rule, excluded for a false positive (Rule)                                             |
| "coupled", by a pseudo-version a pin spells as a commit hash          | yes      | `TestPseudoVersionCoupling` (review F2: red `3c97d7041`, green `7dce4d47d`)                                          |
| "coupled", through a reference the mapper cannot follow               | no       | in-class miss: named on an `UNFOLLOWED` line, and `TestRealRepoUnfollowed` holds the list (`d8ea143d1`, `e06dcd00d`) |
| "the unattended cycle skips"                                          | yes      | the rule asks the mapper's own `decide`, the function the cycle calls                                                |
| "without saying so", at the mapper's line                             | yes      | `TestSilent`; real red at `36075c67f`                                                                                |
| "without saying so", in the cycle's journal, alert and record         | no       | not the detector's: held by `test_cycle.py::TestCoupledPinSkip`, a Runner check (`87a9c5799`, `22ab84b53`)           |
| "without saying so", on a first cycle (no `deployed` record)          | yes      | `test_cycle.py::TestFirstCycleCoupledPinSkip`, a Runner check (review F1: red `38d03fc19`, green `b4805edc2`)        |

**Every finding of the four searches:**

| Finding                                                                                          | Search  | Marked                                                                                |
| ------------------------------------------------------------------------------------------------ | ------- | ------------------------------------------------------------------------------------- |
| 1. teamchat pin vs ccy pin (originating)                                                         | 1, 3    | caught (red `36075c67f`, `play-teamchat.yml`), by reader and by value                 |
| 2. host teamchat `notice` probe in the claude play                                               | 2       | caught through the same pin as 1; its own fault fixed by `683094d9a` and `bfb5bcfda`  |
| 3. freeze tools from `ccy-release.pin`                                                           | 1       | caught (red `36075c67f`, both freeze plays)                                           |
| 4. ccc `RequiredVersion` vs the ccy image                                                        | 2, 3, 4 | caught through the play's pin read (red `36075c67f`, `play-claude-code-consumer.yml`) |
| vendored teamchat module in the Lightning commands (agent-bus-lightning, teamchat-lightning)     | 3, 4    | caught after widening (red `8b77c4982`, green `b727ec690`; `GOMOD` couplings)         |
| no report of skipped plays (`cycle.py` reads no `SKIP-NOT-ALLOWED`)                              | 1       | the class itself: the silence every finding shares, fixed by `87a9c5799`              |
| `ccy_image_go` vs `ccy_image_go_floor`                                                           | 2       | outside, sentence (a)                                                                 |
| host Go (`golang_min_version`) vs Go builds in the claude play                                   | 2       | outside, sentence (b)                                                                 |
| `ccy_container_version` vs launcher, `ccy_libs`, `ccy_lib_commands`, `ccy_sha256`                | 2       | outside, sentence (c)                                                                 |
| fzf (`vars/fzf-pin.yml`)                                                                         | 2       | outside, sentence (d)                                                                 |
| agent-bus `tuwunel.pin` vs teamchat `tuwunel.pin`                                                | 1, 3    | outside, sentence (e)                                                                 |
| `vars/ccy-arch.yml`                                                                              | 2       | outside, sentence (f)                                                                 |
| ccy pin vs the checkout launcher's `CCY_VERSION`, `REQUIRED_CONTAINER_VERSION`, Dockerfile LABEL | 3       | outside, sentence (g)                                                                 |
| container-images                                                                                 | 4       | outside, sentence (h)                                                                 |
| ccy-start-claude                                                                                 | 4       | outside, sentence (i)                                                                 |
| pingbus-status-line                                                                              | 4       | outside, sentence (j)                                                                 |

**Outside the class: the clause 3.3 Part B sentence and its confirmation.**

- (a) "The floor is read by no play, and `ccy_image_go` and the Dockerfile ARG it must match move
  together in the one allowlisted play." Confirmed by reading (`ccyimagego_test.go`;
  `tasks/ccy-release-tree.yml` refuses a mismatch).
- (b) "The claude play imports `play-golang.yml`, so the toolchain moves with it." Confirmed by
  reading `play-claude-yolo.yml`.
- (c) "All come from one tarball deployed by one play, which checks them against each other."
  Confirmed by reading `tasks/ccy-release-tree.yml`.
- (d) "One shared pin installs one `/opt/fzf-<version>` with one link for every play, so there is no
  partner to fall behind." Confirmed by reading the four importers.
- (e) "Neither pin is read by an allowlisted play, so nothing moves one unattended." Confirmed by
  text search (`agent-bus-install` only in `play-agent-bus-v1-removal.yml`), by change history (the
  two never moved together) and by the `--sweep` (no allowlisted reader).
- (f) "One file read by the same command task for every play; there is no second pin." Confirmed by
  reading.
- (g) "The checkout's launcher is not deployed; the deployed one comes from the release the pin
  names, so only one side reaches a host." Confirmed by change history (`fe5df6b0e`) and reading.
- (h) "No pinned value is compiled into it, so it drifts with this repository's source only, never
  with a pin." Confirmed by reading its build (no ldflags) and imports (go-kit only).
- (i) "Its only builder is the image build of the allowlisted claude play, which runs whenever the
  pin moves, so there is no skip to report." Confirmed by reading the Dockerfile builder stage.
- (j) "Nothing in this repository deploys it, so nothing here can be skipped." Confirmed by a text
  search of `playbooks/`, `tasks/` and `files/home/`.

**When this section was written.** It was first written in `f66568163`, after the detector
(`36075c67f`) and its first sweep, and after the value-coupling widenings; it was not a scope
decided before the sweep. Its "Detected: yes" rows rest on the rule's own tests, not on a decision
made first. (Conformance review F3.)

**In-class misses and their routes.** None was found by any of the four searches; each is a part of
the sentence the rule does not check. Two further parts the first review named (a pseudo-version
spelt as a commit hash, and a first cycle) are now detected and announced, in the table above.

1. **A key that does not name the coupled value or module.** The next wider rule. Not built because
   it fires a false positive on this tree (Rule). Held on this tree by the exact-couplings and exact
   coupled-skips tests.
2. **A value a play reads from a release's files at play time without reading the pin.** The value
   lives in the release tarball, not in the checkout, so no static reader can see it: a detector gap
   under clause 3.2, recorded under Toolchain and detector gaps. The one such command, ccc, is
   caught through its pin read.
3. **A reference the mapper cannot follow** (item F1 of the earlier code review, not the
   conformance review's F1, which is the first cycle). As a finding it would turn the gate
   red on `play-self-update.yml`, which reads the password file path, not a pin: a false positive.
   It is named on an `UNFOLLOWED` line instead, with the list held by a test.
4. **The cycle's announcement** is outside what the detector reads; a Runner check holds it.

**Clauses relied on, quoted verbatim from the copy named above:**

- 3.1: "Use at least two independent techniques, and the search is complete when the last technique
  added found nothing the earlier ones had missed. A second technique that turns up new [Instances]
  means a third is owed; a second that turns up nothing new means the search is done."
- 3.1: "A text search for the token and a reading of the code paths that consume the value are
  independent; two text searches for two spellings of the same token are one technique; asking
  someone who knows the system is a third."
- 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn too
  narrowly and the [Rule] MUST be widened until it catches them."
- 3.1: "A technique counts only if it does not invoke the [Detector] under proof in any
  configuration and would exist unchanged had the [Rule] never been written".
- 3.2: "Only where a bespoke [Detector] is not practical either is the [Class] undefended. That is a
  **[Toolchain] gap and MUST be recorded as one**".
- 3.3 Part B: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision and
  is required by clause 3.1's upper bound."
- 3.3 Part B: "If the [Practitioner] **is not sure which**, the exclusion is [Suppression], and it
  goes to the [Owner] with the doubt stated."
- Section 4: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to
  name, where it was rejected because no [Instance] of it exists today rather than because the
  [Hazard] cannot arise there."
- Section 4: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it
  should be, where the reason is that the wider check is harder to build without [False positives]
  rather than that the [Hazard] is absent from what it would add."

## Sweep and count

**Scope:** every release pin file, every go.mod outside `vendor/` and `testdata/`, and every
candidate play the mapper knows (`candidate_plays`), against the real allowlist. The class occurs
only where a play reads a pin the cycle may move: first-party Ansible and the Go builds it runs. No
vendored or generated tree holds a play; vendored go.mod files are excluded as the module's own
copy, not a build this repository deploys.

**Run:** `python3 -m helpers.self_update.coupled_pins --sweep` at `b727ec690`, exit 0. Couplings:
1 `VALUE` (`ccy-release.pin` `ccy_teamchat_version` to `teamchat-release.pin` `teamchat_version`)
and 2 `GOMOD` (each of those keys to `src-go/go.mod`'s `lts-agentic-teamchat v0.1.69`).
**Count: 8 coupled skips** (pin, skipped play), held exactly by a test:

- `ccy-release.pin`: `play-agent-bus-element.yml`, `play-lxcfreeze.yml`, `play-podfreeze.yml`,
  `play-teamchat-element.yml`, `play-claude-code-consumer.yml`;
- `teamchat-release.pin`: `play-agent-bus-element.yml`, `play-teamchat-element.yml`,
  `play-teamchat.yml`.

The detector's first run at `36075c67f` counted 4; the Go module widening added the 4 element-play
skips. Both `tuwunel.pin` files have no allowlisted reader. The run also prints one `UNFOLLOWED`
line, for `play-self-update.yml` (in-class miss 3).

**Narrowing:** the exclusions under Rule, each excluding hazard-free code only; two of them
(`play-python.yml`, `play-md-viewer.yml`) were found as false positives on the real tree and each
has a fixture test. No exclusion was made because of the count.

## Fixes

All 8 coupled skips are fixed by one change that applies to every coupled pin, under the owner's
choice (ii): the skip is reported loudly and the play left to the main run. **No allowlist change.**

- `87a9c5799`: `affected_plays.decide` returns `Report.coupled`, and the CLI line names the pin;
  `cycle._announce_split` writes each line to the journal and alerts an in-progress result, outcome
  `coupled-pin-skipped`, naming each play, pin and the main run.
- `6a3f24e20` names the skipped reader of a value-coupled pin; `891b19b19` follows chains;
  `22ab84b53` carries the skip lines across the reboot (`Owed.skipped`) and repeats them in the
  `deployed` result's detail.
- `b727ec690`: `decide` counts a Go module read as a hit, so a change to either pin alone puts each
  element play on a `SKIP-NOT-ALLOWED <play> coupled-pin <pin>` line, which the cycle passes on
  unchanged. Mapper on `--changed files/usr/local/share/teamchat/teamchat-release.pin`:
  `RUN play-claude-yolo.yml`, then a `coupled-pin` skip line for each of the three plays, exit 0.
- `b4805edc2`: a first cycle (no `deployed` record) asks the mapper about a change to every pin
  file (`Host.every_pin_plays`) and announces that whole coupled set the same way; on this tree
  it is the 8 coupled skips of the sweep exactly.
- `7dce4d47d`: a go.mod require at a Go pseudo-version couples with a pin key naming the module
  that holds the full commit its hash starts; no pin is spelt so today, so the set is unchanged.

Each was examined individually. The freeze tools and the Lightning commands stay at the old release
until the main run, and the alert says so. On ccc, #763 judged the mismatch harmless; it is still
reported. For teamchat, `683094d9a` made the allowlisted play install the pinned teamchat programs;
the rest of `play-teamchat.yml` (group, teams) is still skipped, and announced.

No instance was satisfied by suppressing the rule. None was satisfied by adding a play to the
allowlist: `helpers/self_update/unattended-plays.json` is unchanged against `origin/F44`
(`git diff --quiet origin/F44 HEAD -- helpers/self_update/unattended-plays.json`). The two-release
state lasting until the main run is the owner's choice (ii).

Noted, not fixed here (the separate pin-move unit): `src-go/go.mod` requires teamchat v0.1.69,
while ccy v0.1.70 is built on teamchat v0.1.70. On this tree both pins are at v0.1.69, so it is not
an instance.

## Decisions referred to the owner

**None is referred.** Each section 4 bullet, checked against this work:

- "Accepting a known [Instance] as unfixed for any reason." The owner took this decision already, as
  choice (ii), before the class was redrawn; it is recorded, not pending. Under the class as drawn
  every instance is fixed (announced).
- "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to name, where
  it was rejected because no [Instance] of it exists today rather than because the [Hazard] cannot
  arise there." Not this case: the next wider rule was rejected for a false positive shown on this
  tree, not for want of an instance (Rule).
- "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where
  the reason is that the wider check is harder to build without [False positives] rather than that
  the [Hazard] is absent from what it would add." Not this case: every in-class finding of the four
  searches is caught.
- Baselines, suppressions, an undefended class: none.

The rule is merged at full width on this branch, and nothing is weakened. The branch is not merged
to F44.

## Permanence

The rule is the test `test_no_coupled_pin_is_skipped_silently`, run by `qa-helper-tests.bash`, which
`qa-changed.bash` and `qa-all.bash` run and which fails on any finding. CI runs both
(`.github/workflows/qa.yml`). This branch does not change that configuration.

Runs at `7dce4d47d`, the last commit of the review F1 and F2 work, by the agent that did it (one test,
`cade36b48`, and the merge with F44 came after):

- The 15 `tests.helpers.self_update.test_*` modules by name (the `qa-helper-tests` form):
  `Ran 581 tests`, `OK` (573 before, and the 8 new tests).
- `scripts/test-self-update-cycle.bash`: `passed: 227 failed: 0`.
- `python3 -m helpers.self_update.coupled_pins`: exit 0, printing only the `UNFOLLOWED` line for
  `play-self-update.yml:486`, which is not a finding. `--sweep`: exit 0, the same one `VALUE` and
  two `GOMOD` couplings and the same readers as at `b727ec690`.
- `ruff check` on the changed Python files: `All checks passed!`.
- `ruff format --check` **fails**. Three of the files (`affected_plays.py`, `cycle.py`,
  `test_cycle.py`) already fail it on `origin/F44`, as do most of `helpers/self_update/`; the files
  new on this branch follow the same long-line style. **No QA gate runs `ruff format`.** They were
  not reformatted (778 diff lines for `affected_plays.py` alone).
- `scripts/qa-extracted-trees.bash --base origin/F44`: `EXTRACTED-TREES-OK`, 33 changed files,
  none under an extracted tree.

**The green run through the entry point is CI's**, `qa-changed.bash` on the merge commit that lands
this branch: F44 cannot move to that commit without it. This file is part of that commit, so it cannot
name the run. The last local pass is on `bfb5bcfda`'s tree, before the detector. **Not run here:**
`qa-all`, and `ansible-syntax`, which cannot run in a worktree (#676).

## Toolchain and detector gaps

- **A value read from a release at play time is not readable statically** (clause 3.2): the value is
  in the release tarball, not the checkout. Caught only through the play's pin read.
- **The coupling has no declared source.** The ccy/teamchat equality is stated only in Go test
  constants; no data file declares it, so the rule derives couplings from key names.
- **No listing of Python check-script rules** like the Go catalogue; the `CLAUDE/QA.md` section is
  the only enumeration.
- **The detector is slow:** more than 20 s on the real tree.
- **`ansible-syntax` cannot run in a worktree** (#676).
- **Tooling faults met**, reported to the coordinator for logging, not gaps of this rule:
  `qa-command-class` silently drops a dest that is only a template with no `/`; `lint_on_edit` lints
  a scratch file as project code, and fails an edit that uses a constant defined later in the file;
  `R-SECRET-BASH-MENTION` refuses a recursive grep with a reason that is hard to act on.

## The original defect

**The conventional fix.** `683094d9a` moves the teamchat program install into
`tasks/teamchat-release-install.yml` (values in `vars/teamchat-release.yml`), imported by both
`play-teamchat.yml` and the claude play, as root under the main playbook's teamchat gate. The task
file creates no group or directory; it checks they exist and fails naming `play-teamchat.yml` if not.

**A second defect introduced by that fix.** The claude play ran before `play-teamchat.yml` in the
main run, so it would refuse on a fresh host. `bfb5bcfda` reorders the main run (Plan 00137 journal
`JOURNAL/2026-12-23/111623Z-decision-b6ac1b.md`); its test was red at `dd2704e11` and is green from
`bfb5bcfda`. Handled test-first as a fault of the fix; no class attributed.

**The test that reproduces the defect:** `d2281ea7a`,
`TestRealRepo.test_a_teamchat_release_pin_change_runs_the_claude_play` in `test_affected_plays.py`.
It asserts over the real checkout that a change to `teamchat-release.pin` maps to `RUN` of
`play-claude-yolo.yml`, and that `tasks/teamchat-release-install.yml` is an input of that play. Red
on the pre-fix tree `683094d9a^`: `'playbooks/imports/play-claude-yolo.yml' not found in []`. Green on
the tip. (The first reproduction test, `test_every_coupled_pin_moves_with_the_unattended_play`, was
removed in `36075c67f` with `COUPLED_PINS`; `d2281ea7a` restores the coverage.)

**Out of order against the method.** The original fix (`683094d9a`) came before the detector
(`36075c67f`), not after it. History is not rewritten.

**Not reproduced on a host.** No host run is recorded and no `meta-deploy.list` entry was added; the
self-update play deploys the cycle code at its next run.

## Conformance review

**First review.** Its findings (F1 to F7) are in `2026-12-23-unattended-coupled-pin-split-review.md`.

**Second review**, of the F1 and F2 work up to `7dce4d47d`, by an independent reviewer. It was done by
reading: the reviewer ran nothing and did not reproduce the commits. Verdict: F1 and F2 conform on the
read, with no blocking finding. It named one test gap, that no test ran the check against the real
host's every-pin plays; `cade36b48` adds that test, which fails when the pin files are emptied.

**Reproduction of the second review's commits.** Section 7 rests the verdict on reproduction, which a
reading does not replace, so the same reviewer then ran the three modules `test_cycle`,
`test_affected_plays` and `test_coupled_pins` in a fresh clone at each commit:

| Commit      | What it is         | Result                                                                                   |
| ----------- | ------------------ | ---------------------------------------------------------------------------------------- |
| `38d03fc19` | F1, red            | `Ran 298`, `FAILED (failures=3)`: the three tests of `TestFirstCycleCoupledPinSkip` only |
| `b4805edc2` | F1, green          | `Ran 298`, `OK`                                                                          |
| `3c97d7041` | F2, red            | `Ran 302`, `FAILED (failures=3)`: the three pseudo-version forms of one test only        |
| `7dce4d47d` | F2, green          | `Ran 302`, `OK`                                                                          |
| `cade36b48` | the real-host test | `Ran 303`, `OK`                                                                          |

The verdict stands, now reproduced for F1, F2 and the added test. The reviewer did not judge this
report or a `qa-changed.bash` run.

**The merge with F44 after the reviews.** F44 had meanwhile changed the stray-command tasks (#769)
that this branch had moved from `play-teamchat.yml` to `tasks/teamchat-release-install.yml`. The merge
carries that change into the shared file and its variable into `vars/teamchat-release.yml`, and points
`test_play_teamchat_command_links.py` at both. Unchanged, that test failed on the merged tree (4 of 4),
so the loss could not have passed unseen. The reviews above did not cover this merge.

**An earlier code review**, recorded because its findings shaped seven commits. An independent,
read-only code reviewer reviewed `6a3f24e20`. Verdict: "YES, with 4 findings, none blocking", plus a
"cheap close" recorded as F0.

| Item                                                                                       | Resolution                                                                                                        |
| ------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------- |
| F0. the detector and mapper both call `value_coupled_pins`, so a derivation miss is unseen | fixed, `9f26e1bd8`: the exact-pair test, extended in `b727ec690` to the two `GOMOD` couplings                     |
| F1. a skipped play read through an unfollowable reference is invisible                     | fixed as an `UNFOLLOWED` line, not a finding (`d8ea143d1`, `e06dcd00d`), with the QA.md Limits                    |
| F2. the announcement is one-shot                                                           | fixed, `2146a1770` / `22ab84b53`: the deployed record repeats the skip; the rest is one-shot by owner choice (ii) |
| F3. a first run computes no split                                                          | fixed after the conformance review's F1, `38d03fc19` / `b4805edc2`: a first cycle announces the whole coupled set |
| F4. `partners()` is one hop; a spacing nit in `decide()`                                   | fixed, `53ee97f4c` / `891b19b19`                                                                                  |
