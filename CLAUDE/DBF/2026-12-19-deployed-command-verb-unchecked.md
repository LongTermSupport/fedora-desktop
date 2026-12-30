# Defence Before Fix report: deployed-command-verb-unchecked (issue #709)

## Specification followed

Defence Before Fix method specification **version 1.1.0, published 2026-10-02**, read from the
plugin's cached copy (`defence-before-fix-defence-before-fix/spec/SPEC.md` in the plugin data
directory), with the `defence-before-fix:dbf` skill 0.3.0 and its report template. Every clause
quoted below is quoted from that copy. The remediation's first commits (`828c9eb47`,
`c13f585a6`) were made by a sub-agent; the widenings `f98a23cd3` to `926e7d80a`, and this report,
by the session that dispatched it; the independent search by the skill's searcher; the widenings
it called for (`cbe657b1b` to `58701545c`) by one sub-agent that session dispatched and checked.

## Toolchain

- **Language:** YAML (Ansible). The class is a task of a play or task file; the rule reads
  `playbooks/`, `tasks/`, `vars/`, `environment/` and `roles/` (not `roles/vendor`).
- **Guide:** none for Ansible; the contract was filled from the fallback guide. Rule host: the
  project's own static Ansible gate `src-go/qa/ansible` (Go over `go.yaml.in/yaml/v3` nodes), the
  project's rule host for Ansible, first in the contract's rule-host order after an existing
  rule (none detected the class). It is cross-file, which a per-file semgrep rule could not be.
- **Entry point:** `scripts/qa-ansible.bash`, which `qa-changed.bash`, `qa-all.bash` and CI run.
  A finding fails it (exit 1).
- **Commands:** the single-rule harness is
  `go test ./ansible/ -run DeployedCommandVerb` in `src-go/qa`, over the fixture tree
  `tests/fixtures/ansible-deployed-command-verb-unchecked/` (each `# EXPECT-FINDING` line is a
  finding, no other line is). Listing: `scripts/qa-ansible.bash --help`, built from the
  package's catalogue (`catalogue.go`). Identifier resolution: the rule ID in each finding and
  its `Why and how to fix: CLAUDE/QA.md#deployed-command-verb-unchecked` line.
- **Calibration:** the gate's recorded scope (above), only files git would publish.

## Defect and class

**Originating instance:** `tasks/nvidia-boot-image.yml:47` (at `828c9eb47`): `update-only --newest-kernel`, while `update-only` is installed by `playbooks/imports/play-basic-configs.yml`.
A host whose copy predated `--newest-kernel` (added in `2d912971c`) stopped the play at
`update-only: takes no arguments ...`, rc 64.

**Class** (as named at attribution, in the search file): an Ansible task that runs a command
this repository deploys to the host (Go binaries and scripts in `/usr/local/bin` or
`~/.local/bin`) with a verb or flag a later commit added, while nothing before the call checks
the installed copy has it, so a host whose installed copy predates the verb fails with the
binary's own usage error (rc 64 for the Go commands) instead of a message naming the play to
run first.

**Hazard:** an undiagnosable failure on a host whose installing play last ran at an older
commit.

**Class as redrawn** after the conformance review (its finding 1: the rule judged every verb, so
5 of its 12 matches had verbs as old as every installable copy): an Ansible task that runs a
command this repository deploys, installed by another run, with **any** verb or flag, while
nothing before the call checks the installed copy has it. The hazard holds for every such call:
the play cannot know which copy it meets, so each verb couples it to an installed copy of
unknown age, and a later commit may add, rename or drop that verb (a release bump does all
three). An old verb carries the same latent coupling; it fails on the day the verb changes. The
bounds are the practitioner's to set (section 4, first list: "What [Class] the [Defect] belongs
to, and where its bounds sit (clause 3.1)."). The original sentence's narrower part ("a verb a
later commit added") was a part no static rule can read, so the rule already judged the wider
class.

**What counts as the check.** "Before the call" is the usual form, not the only one: a call whose
own failure is tolerated, followed by an assert on its result that names the play to run, is checked
too. The hazard is a failure that does not say what to do, and that assert is what the run stops
on, with the play named.

## Rule

- **Detector and ID:** `src-go/qa/ansible/deployedverb.go`, rule **deployed-command-verb-unchecked**,
  catalogued as "a call of a command another play installs, with a verb, and no check that the
  installed copy has it". The finding names the command, the verb, the installing play and the
  fix (read `--help`, assert the verb, fail naming the play). Documentation:
  `CLAUDE/QA.md#deployed-command-verb-unchecked` and the package doc above `ruleDeployedVerb`.
- **Width:** any `command`, `shell` or `raw` task running a command some scanned task installs
  (a `build-go-command.yml` or `ccy-release-command.yml` import by its `*command_dest`, or a
  `copy`, `template`, `get_url` or `file` link into a `bin` or `libexec` directory, including a
  loop over literal items into a templated dest and each file a directory copy places there),
  matched by file name after `sudo`, `exec`, `env`, `VAR=value` or an interpreter and through a
  variable the same file sets, with an argument other than `--help`, `-h` or `--version`, the
  argv read from a list, a free-form string or Jinja list literals. Judged: the first argument
  and every later flag.
- **Deliberately excluded, as not carrying the hazard:** a call after an install of the same
  command earlier in the same run (the same file, a task file the play imports before the call,
  or every importer of a task file before its import), **when that install runs under every tag
  selection the call runs under** (the copy is the one this run built); a call checked by a
  registered `--help` read of the same command (resolved through the file's variables) and
  asserts or fails that test that register and name every judged verb as a whole word and a
  `play-<name>.yml`; a call whose failure is tolerated and whose register a later assert or fail
  tests, naming the play (the `--boot-floor` pattern in `play-nvidia.yml`).
- **Next wider rule considered, not built:** the same check for a **deployed script or program**
  (bash or Go, installed by one play) that calls a command another play installs, such as a
  wrapper calling `update-only` with a verb. The hazard is the same; it was not built because it
  needs each script's install play linked to its body across languages. The independent search
  has since found 13 such calls (issue #715). It is the owner's under section 4 (below).

## Proof

Red, reproduced by this session in a detached checkout of `828c9eb47` (the rule's own commit,
before any fix), `bash scripts/qa-ansible.bash`, exit 1, two findings:

```text
ERROR (play-ux): playbooks/imports/play-claude-yolo.yml:935: deployed-command-verb-unchecked: this task runs teamchat help, and teamchat is installed by playbooks/imports/play-teamchat.yml, not earlier in this run, ...
ERROR (play-ux): tasks/nvidia-boot-image.yml:47: deployed-command-verb-unchecked: this task runs update-only --newest-kernel, and update-only is installed by playbooks/imports/play-basic-configs.yml, not earlier in this run, ...
```

Each widening was committed red on its own, as a fixture the rule missed, then green:
`f98a23cd3` red (fixture lines 104 and 115) and `cea9eaf49` green; `57d9b31ad` red (line 126)
and `0786add5d` green; `cbe657b1b` red and `ba0f9dadc` green (tags); `deb292da1` red and
`58701545c` green (Jinja list argv); `62126e755` red and `d6c7c5caf` green (loop and directory
installs); `0c2205e7e` red and `69d798aa4` green (the two false reports: a `--help` check naming
the command through a variable, issue #714, and an install in a task file imported earlier, each
a fixture the rule wrongly reported); `57c8c2411` red and `c7f4ed3a0` green (`unarchive`,
`with_list`, list-variable loops, relative directory copies); `b720f8742` (an unreadable copied
directory is a finding; it has no red commit of its own: `c7f4ed3a0` failed the project's Go rule
`project_stat_error_dropped`, and `b720f8742` is the fix, with a unit test over a file system that
refuses every open). Rounds after the third review (Scope decision, "Rounds 5 and 6"):
`c163acfed` red and `407288e9b` green (an assert reading its own task vars, a false report);
`07fbe6a0a` red and `78176f5ad` green (lists in `vars_files` and `vars/`); `da1a929ba` red and
`2ae214be5` green (importer directories searched, an unplaced directory a finding); `f43e2b57a`
red and `f9961d6e3` green (the unreadable-argv record); `40e2abc0d` red and `73e01e9c5` green
(`--tags never`); `3ba919d36` red and `11c18d93b` green (each conditional argv its own call);
`6342cd35a` red and `25b4b6d77` green (finding order, copied symlinks); `5656dedfa` red and
`914af1246` green (`--tags untagged`); `4ec9c0391` red and `8e67a6bf8` green (lists an importer
sets). Round 7 (the fourth review's N9 to N11, the standing reviewer's asks): `e75d2c9a1` red and
`d2f52a6a9` green (a `~`-built command path); `38dd58db5` red and `363d29ccd` green (flags in a
list variable); `7cb5caed0` red and `3ded4033b` green (lists through importers transitively);
`b1b484483` red and `c8815384c` green (importer lists paired per importer); `801766c08` red and
`d5e0fa1c5` green (a templated directory `src` gives no finding); `44290fb7b` (docs). Round 8:
`c3c55c293` red and `addc40e15` green (an install two imports deep clears a later call). Round 9:
`e3f945d9c` red and `d76c3bc58` green (a call in a task file is cleared by an install up its
importer chain), both false reports closed (Scope decision). The standing reviewer's round 3:
`e8ad78983` (the old-range assert names each flag with its verb; the finding says imports are
followed 8 deep). Round 10 (the fifth review's N14 and N15): `02f87d5fe` (the bare-flag record);
`a8d15e0a3` red and `d17567767` green (a directory `src` read through the run's variables and its
loop); `32681fde4` red and `74839ef19` green (a `remote_src` directory copy is no finding, not a
"could not be found" false report). Round 11 (the sixth review's N18 and N19): `42fc44d92` red and
`442f53447` green (an install's `dest` through the run's variables); `e38e2bdb8` red and
`040154159` green (`remote_src` through the run's variables). Round 12 (the seventh review's N21
and N22): `538fc5325` red and `cad17226b` green (each call judged per run through its
variables); `6f6d6789b` red and `b60173f76` green (`loop_var`, a single file into a commands
directory, fileglob loops, `get_url` into a directory). `bcacfa0f2` records N23's four call forms
(referral 4). Round 13 (the eighth review's N26 to N28): `5da714cc5` red and `1367b4770` green
(a call's verb taken from its loop item is judged per item, closing a false report);
`50642848b` records N26's and N27's forms (referral 4). `0283362a2` added a fileglob record that
the ninth review found wrong (N32); the final round removed it. The final round (the ninth
review's N29 to N32, the team coordinator's last): `13991ec28` red and `828fb240f` green (a
looped assert read per item); `0c26133a6` red and `e312bc665` green (a templated argument read
through the task's and run's variables); `eff8d5b1b` red and `59f5d4935` green (a fileglob
matched as Python's glob does); `9c24408cb` red and `e2fb32930` green (calls over the loops the
gate reads judged again, restoring what `1367b4770` had dropped). `a04f8a92a`, `7cb328987` and
`02f87d5fe` add the left-out records (Scope decision). The conformance reviews, the tenth the last
of them, reproduced the red and green runs up to `e2fb32930` (Conformance review, below).

After the tenth review the branch was merged with F44 (`442555fe4`, `425417108`), and one more round
took its findings N34 to N36, tests first: `c9f29c14c` red (6 failing test functions: this rule's 5
new ones, with 33 failing checks, and the census test named below) and `75236c49d`, where those 5
pass. The retained fixtures of these forms, and the
wider expectations of two existing tests of the template reader, are in that commit; the red is the
unit tests'. The package as a whole (`go test ./ansible/`) is not green at `75236c49d`: another
rule's census test, `TestProbeCensusClassifiesEveryRegisterAndReadOfTheTree`, fails at both commits
until `583ae87c6` classifies the registers this branch adds or changes. An earlier text of this
report called `75236c49d` green; the session's run had the census rows in its work tree, not yet
committed. A run of each commit in a checkout of its own, by a seat that did not write them, found
it. The package is green at `25093ef29`, in that run too.

For a bisect of this branch with the package's tests: `442555fe4` does not build, and `c9f29c14c`,
`75236c49d` and `c6ebcdb68` fail as said here, so they are to be skipped. A bisect of the protected
line by its merge commits (`--first-parent`) does not meet them.

Two readers then asked how the rule reads a call with many choices. `c6ebcdb68` red (two tests, 11
rows) and `25093ef29` green: every choice is judged with every other, up to 1024, and a call or an
install past that is a finding. A third test, of a command a template names, is green on both, and
was seen red with a fault planted in a copy. The round's three fixture files were seen red the same
way, one fault each: a loop's own variable name ignored (fixture `loop-nested.yml`), a conditional
read as one value (fixture `play-loop-calls.yml`), a class handed to the regular expression as
written (fixture `clean.yml`). The unit tests catch those three faults as well. `a6e4efafb` adds three
rows on what the rule already did, each seen red with its own planted fault: a command line past the
bound dropped, a command's name past it dropped, and a filter ignored in a command's name. The
eleventh review had this round's reds and its green rerun (Conformance review).

Three departures in these rounds. The three fixtures of the round after the tenth review arrived in
`75236c49d`, the commit that makes the rule read them, not in the red `c9f29c14c`, so their own red
is only the planted faults above, which no commit holds. The unit tests carry the red: they are red
in a commit of their own and catch the same three faults. `0eb9f3622` (the copy-look assert change) left the entry point
red: the rule reported both copy-look calls, a false report its next pair `c163acfed`/`407288e9b`
fixed. And `914af1246` holds both the `--tags untagged` widening and the fix of the 9 calls it
found, so no commit carries the widened rule over the unfixed tree (clause 3.3 Part A: "Where the
[Defence] and the fix share a commit, the red run can only be reconstructed by hand-reverting
lines the reviewer has to guess at, and the proof rests on that guess"). No hand revert is needed to reproduce it: the parent `5656dedfa` is the unfixed tree,
and the rule built at `914af1246` run over it with `--root` reports the 9 (the fourth review
reproduced this). Its fixture red `5656dedfa` is a commit of its own. The same holds for
`363d29ccd`, which holds both the list-variable widening and the `--yes` it found added to the
old-range assert: its rule run with `--root` over its parent `38dd58db5` reports the 2 calls (the
fifth review reproduced this), and its fixture red `38dd58db5` is a commit of its own.

## Independent search

`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-search.md`, written before the rule. Two
techniques: a text search (every `update-only` mention, every deployed path under `/usr/local/bin`
and `.local/bin`, every path variable followed to its uses, every `src-go/cmd/*` name and the
release commands as a word followed by a flag, and `git log -S` for each verb's first commit), and
a reading of each candidate (which play installs the command, whether it runs before the call,
whether a guard follows).

- Text search alone could enumerate every deployed path and command name; reading alone could
  tell the unguarded `--newest-kernel` call from the guarded `--boot-floor` call, and whether an
  install ran earlier in the same play.
- **It is not independent and not saturated.** It was run by the agent that then wrote the rule,
  because that agent was itself a sub-agent and could not dispatch the skill's searcher. And it
  missed an instance the rule found: the `teamchat help notice` probe in
  `play-claude-yolo.yml:935`, a command `play-teamchat.yml` installs. Clause 3.1: "Where a later
  technique shows that two earlier checks shared a blind spot, they were one technique, and a
  third is owed." The rule is not a technique, but the miss shows the two shared a blind spot
  (the search classed `play-claude-yolo.yml`'s calls by the ccy commands that play installs and
  did not follow `teamchat`). **A third, independent technique was owed**, and was run.

**Departure from clause 3.1, not conformance:** the clause requires the techniques to be "chosen
and run **before** the [Rule] is run against the codebase". The only search made before the rule
is the one above, which is not independent; the independent one below was run after the rule,
its red run and three widenings. It was kept blind to the rule and run over the tree before any
fix, and it was reconciled in its favour, but the ordering cannot be repaired afterwards, and
this report claims no conformance with that part of clause 3.1 (section 7: "Partial
[Conformance] MUST NOT be described as [Conformance]").

`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-search-2.md` (committed in `5a9b0ae09`):
the skill's independent searcher, dispatched by the session itself, kept out of the rule, its
fixture, its documentation and both earlier records, over the tree before any fix (`828c9eb47^`).
Three techniques: T1, a structural read of all 390 command, shell, raw and script tasks with every
deployed name and path followed to its calls (cross-play calls); T2, tracing outward from each
installing play with each verb dated by `git log -S`, and the tags of the install and the call read
(same-play calls a documented `--tags` run reaches without the install); T3, the scripts and docs
that run a play with `--tags`, to confirm T2's paths are used. It found 7 in-class instances: the 2
above, and 5 new same-play ones a `--tags` run reaches without the install. T1 alone found the
`teamchat help notice` call; T2 alone the five tag-skipped calls (T1's cross-play filter rated
them safe); T3 added none, so the search stopped. It also lists the wider class (deployed
programs calling another play's command with a verb): 6 callers, 13 call sites.

`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-search-3.md`: a third search, asked for by
the eleventh review (N40), over the fixed tree at `6638d17a7`, by a searcher given the class, the
hazard and the scope, not the rule or its widening. Two techniques, chosen first: every deployed
name followed to its calls, and every command task read on its own. It read the 131 files of the
scope, about 398 command lines, and lists 49 calls in the class. It names 4 for a decision, taken in
the Scope decision: none is a call the rule missed. The file is as returned and does not say why the
searcher stopped after the second technique. Asked, the searcher answered that the second found
calls the first had missed (the two `copy-look` calls and those of the versioned release binaries),
because the first one's list of names was incomplete; that the first alone found nothing the second
had not; and that no third technique was run, so it cannot say a third would add nothing. Clause
3.1 owes a third where "A second technique [...] turns up new [Instances]". The calls the second
added are not instances: the `copy-look` calls are checked, and the release binaries are run by the
play that just placed them. So by that clause none is owed. That is this report's reading, not the
searcher's. The search stops here because it added no instance to those the first two searches and
the rule had found, and its one new item is outside the class; the claim that none is left rests on
the three searches together, not on this one.

## Scope decision

The class sentence, unchanged: "an Ansible task that runs a command this repository deploys to
the host (Go binaries and scripts in `/usr/local/bin` or `~/.local/bin`) with a verb or flag a
later commit added, while nothing before the call checks the installed copy has it, so a host
whose installed copy predates the verb fails with the binary's own usage error (rc 64 for the Go
commands) instead of a message naming the play to run first." It is redrawn above (Defect and
class) to any verb or flag; the parts below are judged against the redrawn class.

Its parts:

| Part                                                            | Detected? | How shown                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           |
| --------------------------------------------------------------- | --------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| an Ansible task that runs a command (`command`, `shell`, `raw`) | partly    | fixture `flagged.yml` lines 18, 24, 28 (argv, free form, shell); an argv written as Jinja list literals, plain and `+`-joined: `tasks/flagged.yml` 137, 142, 153 (`58701545c`); a call's command, flags and check read through each run's variables (`538fc5325`/`cad17226b`); a call over a loop judged per item the gate reads (a literal list, a YAML list variable, a Jinja list literal or a variable holding one, `dict2items` over a literal dict, a fileglob, an `include_tasks` loop: `5da714cc5`/`1367b4770`, `9c24408cb`/`e2fb32930`), a templated argument read through the task's and run's variables (`0c26133a6`/`e312bc665`), a looped assert read per item (`13991ec28`/`828fb240f`); a verb or item a template writes from string literals, a conditional's branches or variables a scanned file sets is read as each text it can be, and an item by the loop that names it (`c9f29c14c`/`75236c49d`); one whose text only a run gives (a registered fact, a filter's or lookup's result, a variable no scanned file sets) is a value, a clause 3.2 gap; not read, recorded and referred (referral 4, issue #716): `sudo`/`env` with options, a wrapper command, a shell keyword, a play's `handlers:` (`bcacfa0f2`), backquotes, `bash -c`, a loop of command lines, `args: {cmd: ...}`, `expect`, a `pipe` lookup (`50642848b`) |
| this repository deploys (Go binaries, scripts, `bin`/`libexec`) | partly    | `play-installs.yml`: a `build-go-command` import, a `ccy-release-command` import, a `copy` of a script; `flagged.yml` 34 (on PATH), 43 (via a variable), 48 (via an interpreter), 52; loops over literal items or a same-file list variable (`loop`, `with_items`, `with_list`), directory copies, `unarchive` members by `include` (`62126e755`/`d6c7c5caf`, `57c8c2411`/`c7f4ed3a0`); a loop over a `host_vars` list and an `unarchive` with no `include` are toolchain gaps (miss 7), as are a directory copy whose `src` has no static value and a copy whose `remote_src` is true once the run's variables are read (its `src` is on the host); a `dest` or `remote_src` an importer sets is read per run (`42fc44d92`/`442f53447`, `e38e2bdb8`/`040154159`); a `loop_var`, a single file into a commands directory, a fileglob loop over the repository and a `get_url` into a directory by its url's file name are read (`6f6d6789b`/`b60173f76`), and a `get_url` url or fileglob pattern with no static value is a toolchain gap; a fileglob is matched as Python's glob matches it for Ansible (dotfiles, `[!...]`: `eff8d5b1b`/`59f5d4935`); an install by a command task (`go build -o`, `install -m`) is not read, recorded and referred (referral 4, `50642848b`)                                                                     |
| with a verb or flag                                             | yes       | first argument and every later flag: `flagged.yml` 115; flags read through a list variable: `flagged.yml` 250, 255; a later non-flag word is a value: `clean.yml` (`--limit 5`)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| any verb (redrawn; was "a verb a later commit added")           | yes       | every verb is judged whatever its age; the review's 5 old-verb calls are among the 12 matches                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       |
| nothing before the call checks the installed copy has it        | yes       | help read but verb unasserted (69), asserted without a play (80), tolerated without a play (86), asserted outside the help register (104), a longer flag asserted (126)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| installed by another run (the copy can be older)                | partly    | an earlier install clears the call only when it runs under every tag selection the call runs under (own, block-inherited and import tags; `never`; `always`; `untagged`): fixture cases in `cbe657b1b`, green `ba0f9dadc`; an install behind a `when:` still counts as done (miss 5 below)                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          |
| fails with the usage error instead of a message naming the play | yes       | a check counts only when its message names a `play-<name>.yml`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      |

Search findings:

- `tasks/nvidia-boot-image.yml:46-51` (`update-only --newest-kernel`): **caught** (the red run).
- `play-nvidia.yml:73-88` (`update-only --boot-floor`, tolerated, then an assert on rc naming
  `play-basic-configs.yml`): in class and already checked; the rule's tolerated-call route
  clears it (`clean.yml` 26-38 is the same shape). **Caught as checked**, not reported.
- Every call the search listed as installed by the same play earlier in the run, or with no
  verb, or of a third-party command: **outside the class**. The sentence clause 3.3 Part B asks
  for (this report's own words, not the specification's), for the same-run case: the copy the call
  meets is the one the same run installed from the same commit, so it cannot predate the verb;
  confirmed by the search's reading of each (its
  "Calls examined and found outside the class") and by the rule's same-run route.
- Found by the rule and missed by the search: `play-claude-yolo.yml:935` (`teamchat help notice`). In class; fixed (below).

The independent search's findings (search-2, lines at `828c9eb47^`):

- Rows 1 and 2 (`nvidia-boot-image.yml:46` `update-only --newest-kernel`; `play-claude-yolo.yml:934`
  `teamchat help notice`): **caught** (the red run at `828c9eb47`).
- Rows 3 and 7 (`play-agent-bus-element.yml:382` `copy-look` under `--tags agent-bus-lightning-look`;
  `play-teamchat.yml:895` teamchat-admin `lxc record-started` under `--tags teams`): **inside the
  class and missed by the rule** (the same-file install excused them). Widened: `cbe657b1b` red,
  `ba0f9dadc` green. Caught.
- Rows 4, 5 and 6 (`play-teamchat.yml:662` `units print --no-container-start` under `--tags units`;
  `:843` and `:881` `lxc apply --phase absent|present --only-teams` under `--tags teams`): **inside
  the class and missed by the rule** twice over: the tags, and an argv written as a Jinja list
  literal the rule did not read. Widened: `deb292da1` red, `58701545c` green. Caught: on the tree
  before the fixes (`ba0f9dadc`) the rule now reports these, among 10 calls in all.
- The search's rows with a verb as old as the command (teamchat-admin `units list`,
  `team approve`, `team apply`, `team remove --team` under a tagged run that skipped the install;
  teamchat-lightning `copy-look` under its look tag): outside the class as first drawn, **inside
  the redrawn class**, and caught (they are 5 of the 12 matches); fixed with the others.
- The search's other out-of-class rows: a call whose install shares its tags or runs untagged in
  the same play, a digest-named file the play just placed, a call with no verb, a third-party
  program, a script run from the checkout. The Part B sentence (this report's words) for the
  shared-tag and untagged case: the copy the call meets is the one the same run installed from
  the same commit, so it cannot predate the verb; for the digest-named file: the play runs the
  file it just placed and checksummed, never an older copy; for the rest: no command this
  repository deploys is called with a verb. Confirmed by the search's reading of each. Outside
  the class.
- Its wider-class list (6 deployed programs, 13 call sites): the next wider rule, below.

The third search's four entries (search-3, lines at `6638d17a7`):

- Entries 1 and 2 (`play-teamchat-element.yml:451` and `play-agent-bus-element.yml:390`, the
  Lightning commands' `copy-look`): **in class and already checked**, by the tolerated-call route.
  They are two of the instances this remediation fixed (Fixes): the call's failure is tolerated,
  and the assert after it says that exit 64 is an older copy's usage error and names the play to
  run. The hazard is a failure that does not say that, so it cannot arise there. The searcher
  notes the same assert, and reads the class sentence's "before the call" strictly.
- Entry 3 (`play-nvidia.yml:74`, `update-only --boot-floor`): **in class and already checked**, the
  same route, as the first two searches found. The searcher left one question open: whether an
  older `update-only` could answer with exit 1, which the play reads as an answer. It cannot: in
  every commit that changed its argument handling, from the first (`ec23aa534`), an argument it does
  not know returns the usage exit, 64, and the assert takes only 0 and 1. Read in the source of
  each commit, not run.
- Entry 4 (`tasks/claude-yolo-image.yml:567`): **outside this rule's class**. The task gives
  `container-images` no verb; the deployed build library it sources does. That is a deployed program
  calling a command, the next wider class (referral 1, where it is added). In the play itself the
  library and the command are installed under the same tags, so a run that skips one skips both;
  but `play-podman.yml` installs the command too, so the two can come from different runs.

In-class misses (parts the rule does not check), each with its route:

1. **Verb tied by substring, not to the help read.** Widened: `f98a23cd3` red, `cea9eaf49`
   green (the check must test the `--help` task's register).
2. **Only the first argument judged.** Widened in the same commits (every later flag judged).
3. **A verb matched as a prefix of a longer flag.** Widened: `57d9b31ad` red, `0786add5d` green
   (whole-word match).
4. **A sub-verb taken as a value** (`user-tool seats list`: `list` is not judged). Not widened:
   judging every later non-flag word would demand that values (counts, paths, names) appear in
   the help text, a false report on every call that passes one. Owner route, section 4: "Leaving
   a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the
   reason is that the wider check is harder to build without [False positives] rather than that
   the [Hazard] is absent from what it would add." No instance found.
5. **An install behind a tag or a `when:` counts as done.** The tag half was found in class by
   the independent search (rows 3 to 7) and is **widened** (`cbe657b1b` red, `ba0f9dadc` green):
   an install counts only under every tag selection the call runs under. Still not checked: a
   `when:` on the install that the call does not share, and a run with `--skip-tags`. Not
   widened: deciding whether two `when:` expressions select the same runs is not decidable in
   general, and treating every conditional install as absent would report most same-play calls;
   `--skip-tags` is not a documented way to run any play here. Same owner route and bullet. No
   instance found by either search. The tags an `import_playbook` (or an importer's importer)
   gives are not read either, but that is outside the class, not a miss: those tags reach every
   task of the imported play alike, the install and the call together, so they cannot select a
   call without its install, and a run they select meets the copy it installed. Kept as a
   `# LEFT-OUT:` record (`7cb328987`).
6. **An argv written as a Jinja list literal was not read** (rows 4 to 6). Widened: `deb292da1`
   red, `58701545c` green (every list literal in order; the first element is the command, quoted
   literals are words, other elements values; an expression it cannot read gives no call).
7. **A command installed by a loop or a directory copy was unseen** (review finding 2; the tree
   installs this way at `play-collaboration.yml`, `play-network-tools.yml` and `play-rclone.yml`,
   none called with a verb today). Widened for a loop over literal items and a directory copy:
   `62126e755` red, `d6c7c5caf` green. The second review (N1) found four more install forms
   unseen: `unarchive` into a bin directory (`play-python.yml`'s shellcheck, golangci-lint and
   gitleaks, called only with `--version` today), `with_list`, a loop over a list variable the
   same file sets, and a directory copy with a relative `src`. All four widened: `57c8c2411` red,
   `c7f4ed3a0` green (an `unarchive` installs the members its `include` names). `b720f8742`
   makes a copied directory the rule cannot read a finding rather than an install of nothing.
   Still not read, as toolchain gaps under clause 3.2, not as narrowings: a loop over a list none
   of the installing file's variables holds, since rounds 5 and 6 only a `host_vars` list
   (`play-rclone.yml`'s `<name>-push` helpers, whose names exist only in
   each install's own `host_vars`, outside this public repository), and an `unarchive` with no
   `include` (its members are known only by opening an archive downloaded at run time). A
   detector reads code, not a host's private variables or a release archive, so no bespoke
   detector of this repository can know those names. Clause 3.2: "Only where a bespoke
   [Detector] is not practical either is the [Class] undefended. That is a **[Toolchain] gap and
   MUST be recorded as one**, with the reason a bespoke [Detector] was not practical". Recorded
   in `CLAUDE/QA.md`'s "What it leaves out, and why" (where the project's QA gaps are read) and
   under Toolchain and detector gaps below. Neither search found a call of either with a verb.

Two records are kept as fixtures the rule must not report, each marked `# LEFT-OUT:` with its
reason (`a04f8a92a`): the sub-verb (miss 4) and the `when:` install (miss 5). `7cb328987` adds
four more: a loop over a `host_vars` list, an `unarchive` with no `include`, an
install `--skip-tags` would skip, and tags an `import_playbook` gives; the harness fails if fewer
than 6 remain. `CLAUDE/QA.md#deployed-command-verb-unchecked` has a "What it leaves out, and why"
part listing each form, with the same-run sentence and "anything the rule cannot read gives no
call" (`78fe1b851`, `7cb328987`).

**Rounds 5 and 6** (the third review's N5 to N7, and the standing reviewer's notes on the
branch): every gap they named was widened, none recorded as a narrowing:

- Lists set in a play's `vars_files` and in scanned `vars/` files, and lists an importer sets for
  the task file it imports, are read for loops (`07fbe6a0a`/`78176f5ad`,
  `4ec9c0391`/`8e67a6bf8`). What stays unread is a list none of the installing file's variables
  holds (a `host_vars` list): the clause 3.2 gap of miss 7, now worded so in `CLAUDE/QA.md`.
- A relative directory `src` is searched in each importer's directory and its `files/`, as
  Ansible searches, and one the rule still cannot place is a finding, as an unreadable one is
  (`da1a929ba`/`2ae214be5`).
- `--tags never` and `--tags untagged` are judged (`40e2abc0d`/`73e01e9c5`,
  `5656dedfa`/`914af1246`): an untagged call is covered only by an install that is untagged too or
  `always`. This found **9 further instances** (Sweep and count), all fixed.
- Each list literal of a conditional argv is its own call (`3ba919d36`/`11c18d93b`); copied
  symlinks count as installs and findings come in task order (`6342cd35a`/`25b4b6d77`).
- An assert whose `that` reads a list its own task's `vars` build from the register is a check:
  the rule wrongly reported the copy-look asserts once their list moved into task vars
  (`0eb9f3622`), a false report fixed in `c163acfed`/`407288e9b`.
- An argv the rule cannot read (a template that is not Jinja list literals) gives no call, a
  clause 3.2 gap like miss 7 (its value exists only when the play runs), now with a `# LEFT-OUT:`
  record (`f43e2b57a`/`f9961d6e3`). `CLAUDE/QA.md` no longer says a task file imported through a
  variable gives no call: that call is reported.

**Rounds 7 and 8** (the fourth review's N9 to N11, the standing reviewer's asks), again all
widenings:

- A command path built with `~` whose last part is a string literal is read as that path's file
  name (`e75d2c9a1`/`d2f52a6a9`), so `play-claude-yolo.yml`'s `boot-units enable` call is now a
  call the rule sees; the `ccy-sessions --help` assert before it already checks it.
- A flag held in a list variable the file sets is resolved and judged (`38dd58db5`/`363d29ccd`).
  It found that `tasks/podman-store-old-range.yml`'s assert did not check `--yes`, which the
  `reown` and `remove` calls pass; the assert now requires it. No host fails today without it:
  `--yes` came in the same commit as `reown` and `remove`.
- Loop lists resolve through importers transitively (`7cb5caed0`/`3ded4033b`) and per importer:
  an install counts for a call only through an importer whose run makes it and reaches the call
  (`b1b484483`/`c8815384c`). Rounds 8 and 9 make the same-run install pairing transitive in both
  directions, up to eight imports deep with the tags of every import on the chain, closing two
  false reports: an install two imports deep did not clear a later call (`c3c55c293`/`addc40e15`),
  and a call in a task file was not cleared by an install made further up its importer chain
  (`e3f945d9c`/`d76c3bc58`). An import through a variable the rule cannot resolve is not followed,
  so a call after it is reported: a finding where one may not be needed, never a miss.
- A directory copy whose `src` is a template other than `root_dir` gives no finding and is a
  `# LEFT-OUT:` record (its value exists only at run time, a clause 3.2 gap); a literal relative
  `src` that resolves nowhere stays a finding, as Ansible fails on it too (`801766c08`/`d5e0fa1c5`).
  The fifth review (N15) found that this also left out two forms the gate can read; round 10
  resolves a `src` through the scalars each run sets (the importers' included) and `{{ item }}`
  over a loop's list (`a8d15e0a3`/`d17567767`), so only a `src` with no static value stays out.
  A `remote_src` copy, whose `src` is on the managed host, is no finding either, where it had been
  a "could not be found" false report (`32681fde4`/`74839ef19`).
- Round 11 (the sixth review's N18 and N19): an install's `dest` is read through each run's
  variables, an importer's included (`42fc44d92`/`442f53447`); `remote_src` is read the same way
  before the copy is judged, and only a value that comes out true leaves it out, while false or a
  value still a template is a repository copy, the strict direction (`e38e2bdb8`/`040154159`).
  `74839ef19` had left out any `remote_src` it could not read as false, an exclusion resting on
  doubt; that is gone.
- `CLAUDE/QA.md` says none of the real-tree fixes was made for the `--tags never` selection
  (`44290fb7b`).
- Two readings of the round after the tenth review can report a call that does not carry the
  hazard. Neither has an instance in the tree, and both are referred (referral 5):
  - **The same template.** A command written with the very template an install's `dest` names it by
    is judged as that install's command. Where the two plays give the variable different values, it
    is another command. The rule cannot exclude that: the value is not in a file it reads, or it
    would have judged the value instead of the template.
  - **More than 1024 texts.** A command line, or a command's own name, with more possible texts than
    that is a finding whatever it runs, because the rule stops before it knows which command it is.
    Reading part of the texts and staying silent on the rest would be a miss nobody sees.

Twenty-seven `# LEFT-OUT:` records remain, and the harness requires all of them: the `when:`
install and `--skip-tags` (miss 5), `import_playbook` tags (outside the class), the sub-verb
(miss 4), a flag asserted bare (referral 3), the call and install forms of referral 4 (N23's
`sudo`/`env` with options, a wrapper command, a shell keyword and a play's `handlers:`; N26's
backquotes, `bash -c`, a loop of command lines, `args: {cmd: ...}`, `expect` and a `pipe`
lookup; N27's installs by `go build -o` and `install -m`), and the clause 3.2 gaps: a
`host_vars` loop and an `unarchive` with no `include` (miss 7), an argv with no static command
name, a call's loop item known only at run time and an argument through a variable no scanned
file sets (each a value, not a verb), a directory `src` with no
static value, two `remote_src` directory copies (literal, and one the play sets true), a
`get_url` url and a fileglob pattern with no static value.

The two false reports the review named (finding 5), a `--help` check whose task names the
command through a variable (issue #714) and an install in a task file the same play imports
before the call, are fixed (`0c2205e7e` red as fixtures wrongly reported, `69d798aa4` green).
The `copy-look` fixes in `3e68c1747` had been written in the tolerate-then-assert form to avoid
the first of them; that form is a correct check either way, so they stay.

Clause relied on for widening: "If an independent search finds [Instances] the [Rule] missed,
the [Class] was drawn too narrowly and the [Rule] MUST be widened until it catches them."

## Sweep and count

Scope: the gate's recorded scope (every published `*.yml` and `*.yaml` under `playbooks/`,
`tasks/`, `vars/`, `environment/`, `roles/`, not `roles/vendor`); the rule reads all of them
together, because an install and a call are in different files. Run at `828c9eb47`: **2
instances** (the red output above). With the rule widened to tags (`ba0f9dadc`), over the tree
before the new fixes: **6 instances**; widened again to Jinja list argv (`58701545c`), over that
same tree: **10 instances** (the 6, and teamchat-admin `units print --no-container-start`,
`lxc apply --phase absent` and `--phase present`, `team remove --team`). In all, **12 instances**
found by the rule, all in the redrawn class: 7 in the class as first drawn (exactly the
independent search's 7) and 5 with a verb as old as the command. Run at `58701545c` and again at
`78fe1b851` (loop and directory installs read) and `c7f4ed3a0` (the four further install forms
read) over the fixed tree: none. The `--tags untagged` widening (`914af1246`) reports **9 more
instances** over the tree before their fix: `ccy-sessions failover enable` and `disable`,
`boot-units disable` and `ccy-teams seats units list` and `print` in `play-claude-yolo.yml`, and
`container-images old-range scan`, `plan`, `reown` and `remove` in
`tasks/podman-store-old-range.yml`. So **21 instances** found by the rule, every one fixed. A
tenth call, `ccy-sessions boot-units enable`, was fixed alongside them by the same assert while
the rule could not yet read its `~`-built path; since `d2f52a6a9` the rule sees it, and it is
checked. The list-variable widening (`363d29ccd`) found one further unchecked flag, `--yes` on
`old-range reown` and `remove`, fixed in the same commit by adding it to the assert. In total the
rule found **23 instances**: 21 calls with an unchecked verb, and 2 calls (`old-range reown`,
`remove`) with an unchecked flag; all fixed. `e8ad78983` then made that `--yes` assert name its
verbs (`old-range reown --plan FILE [--yes]`), as `prune`'s usage also prints `[--yes]` (the
standing reviewer's finding; see referral 3 for why the rule cannot require it). Over the fixed
tree at `e2fb32930`: none; the sweep with the rule as `25093ef29` widened it, over the tree merged
with F44, at `a6e4efafb`: none. No narrowing was applied to reduce the count.

## Fixes

Both examined individually, in `c13f585a6`:

- `tasks/nvidia-boot-image.yml`: reads `update-only --help` into `nvidia_update_only_help`
  (`changed_when: false`, `check_mode: false`) and asserts `--newest-kernel` is in its stdout,
  failing with "The installed update-only predates --newest-kernel: run
  playbooks/imports/play-basic-configs.yml first ... Nothing was written." Every `update-only`
  since its first commit `ec23aa534` prints its usage to stdout with exit 0 on `--help` before any
  other argument check (`src-go/internal/sysupdate/app.go` lines 34-38), so an older copy reaches
  the assert. Wording extended in `42befe1e7`.
- `playbooks/imports/play-claude-yolo.yml`: the `teamchat help notice` probe was already
  tolerated and asserted, but the message named no play; it now names `play-teamchat.yml`.

Neither was satisfied by suppressing the rule; each now carries the check the rule asks for. The
later widenings found no further instance (qa-ansible green at `cea9eaf49` and `0786add5d`).

The order, as it happened (review finding 4): the original was fixed in `c13f585a6`, straight
after the first red and before the independent search and the later widenings had run, where the
method fixes it last. `3e68c1747` then fixed the 6 calls the tag widening (`ba0f9dadc`) reported,
and with them, as a side effect of the same install change, 4 more calls no rule caught yet:
`units print --no-container-start`, `lxc apply --phase absent|present --only-teams` (search-2 rows
4 to 6) and `team remove --team`. The Jinja argv widening came after (`deb292da1` red on fixtures,
`58701545c` green); its proof for those 4 is that fixture red and the rule's run over the tree
before the fix (`ba0f9dadc`), which reports all 10. So for those 4 the fix came before the
defence. These are departures from the method's order, recorded here, not claimed as conformance.

The 10, all fixed in `3e68c1747`, examined in two groups:

- `play-teamchat.yml`, 8 calls of the teamchat-admin link under `--tags units` (`units list`,
  `units print --no-container-start`) and `--tags teams` (`team approve`, `team apply`,
  `team remove --team`, `lxc apply --phase absent|present --only-teams`, `lxc record-started`): one
  fix for all, the install made to run under the calls' tags. The release download, its checksum
  and version checks, the stray-command removal and the admin link now carry `units` and `teams`
  too, so a tagged run installs, checks and links the pinned admin program before calling it. A
  release already in place downloads nothing, so it stays idempotent; the play header's tag list
  says so. Each of the 8 calls checked to be reached under one of those tags.
- `play-agent-bus-element.yml` and `play-teamchat-element.yml`, the Lightning command's `copy-look`
  under its never-run look tag, examined individually: adding the look tag to the install would
  rebuild the binary while the diagnostics watchdog stays on the old one, and pull the Go toolchain
  play into a light look run. So each call is a probe in the shape of `play-nvidia.yml`'s
  `--boot-floor`: its failure tolerated (`FAIL-FAST-OK`, read by the next task), then an assert that
  every team's exit is 0, naming the failing teams, their stderr, that exit 64 is the usage error of
  a copy predating `copy-look`, and the play to run first. (The teamchat-element call has a verb
  as old as the command, inside the redrawn class.)

The 9 `--tags untagged` calls (and `boot-units enable` beside them, see Sweep and count), fixed
in `914af1246` with the rule commit that found them (the fixture red `5656dedfa` came first, a
departure recorded under Proof), examined in three groups, one per command: before the first
call in each file, a `--help` read (`changed_when: false`, `check_mode: false`) and an assert
that each verb and flag the calls use is in it, failing with the play to run first and that
nothing was written, as in `tasks/nvidia-boot-image.yml`. Retagging the calls was rejected: they
need untagged setup tasks before them. Each command's `--help` prints its usage with exit 0 on
every version that can be installed (the pinned ccy release's `ccy-sessions` and `ccy-teams`, and
every `container-images` since `old-range`), so an older copy reaches the assert.

The standing reviewer's note on the copy-look asserts: with `failed_when: false`, a result with no
rc (an unreachable host, a module error) passed them. Both now count every call not skipped that
did not exit 0 (`0eb9f3622`), with `tests/helpers/agent_bus/test_play_lightning_look_assert.py`
templating each assert through the real ansible: red on the earlier assert, green now.

qa-ansible: no finding at `58701545c`, `78fe1b851`, `c7f4ed3a0`, `8e67a6bf8`, `74839ef19`, `040154159`, `bcacfa0f2`, `50642848b` or `e2fb32930` ("no
violation of the 38 checks").

## Decisions referred to the owner

1. **The next wider class, undefended for now:** deployed scripts and programs that call a
   command another play installs, with a verb and no check. The independent search found 6 such
   programs making 13 calls (search-2, "Wider class"), among them `shutdown-with-update` calling
   `ccy-sessions notify ...` and `helpers/self_update/cycle.py` calling
   `ccy-sessions wind-down --wait`, checked for presence only or not at all. Recorded as issue
   #715, where the project's decisions are listed. A rule for it is achievable, so not building
   it is the owner's: "Deciding that a [Class] will not be defended at all, where a [Rule] for it
   is achievable." The 13 calls are outside this rule's class (a deployed program, not an Ansible
   task), and fixing them belongs with that decision: "Accepting a known [Instance] as unfixed for
   any reason." Fixed 0, remaining 13. The third search adds one more program: the ccy release's
   image-build library, which the untagged build task of `tasks/claude-yolo-image.yml` sources and
   which calls `container-images`, a command `play-podman.yml` also installs. The library is in
   another repository, so its calls are not counted in the 13. What it would take: link each deployed program to its
   installing play, judge its calls in bash (`mvdan.cc/sh`), Python and Go, and give each of the
   13 a version check that names the play.

2. **Misses 4 and 5 (its `when:` and `--skip-tags` half)**, left narrower.
   Bullet: "Leaving a [Rule] narrower than an independent search under clause 3.1 showed it
   should be, where the reason is that the wider check is harder to build without
   [False positives] rather than that the [Hazard] is absent from what it would add." Fixed 0,
   remaining 0 known. What to try: for 4, a sub-verb list per command read from its own `--help`;
   for 5, a finding only where the install's `when:` is not one the call also carries, and
   reading `--skip-tags` selections as `--tags` ones are read.

3. **A flag asserted bare counts as checked** (the fifth review's N14). The rule clears a flag
   when an assert naming the play contains it anywhere, so an assert of `'[--yes]'` passed a
   `container-images` that has `prune` (whose usage also prints `[--yes]`) but predates
   `old-range reown` and `remove`. The wider check, a flag counted only where the asserted string
   also names its verb, would wrongly report correct asserts wherever a command prints its flags
   on lines below the verb: `ccy-sessions` does (pinned usage, `internal/sessions/usage.txt`
   lines 325, 336 and 339). Same bullet as referral 2. Fixed 1 (`e8ad78983`), remaining 0 known:
   the one other bare-flag pair in the tree, `--ssh-passphrase-file` and `--compact-floor-tokens`
   for `ccy-sessions boot-units enable` in `play-claude-yolo.yml`, is no false pass, since each
   appears once in the pinned release's usage, under `boot-units` (checked against tag v0.1.67's
   source). Kept as a `# LEFT-OUT:` record (`02f87d5fe`), with `CLAUDE/QA.md` telling an author to assert a
   flag with its verb where its usage prints them on one line. What to try: an assert that
   checks the flag inside the verb's own usage block, read by the rule from the help text's
   layout.

4. **Call and install forms not read** (the seventh review's N23, the eighth's N26 and N27),
   all referred in issue #716, none occurring in the tree (each review's search found none before
   a deployed command). Fixed 0, remaining 0 known. They are recorded as `# LEFT-OUT:` fixtures
   (`bcacfa0f2`, `50642848b`) and a `CLAUDE/QA.md` bullet. They fall into two groups, and only
   the first rests on the quoted bullet:

   - **Forms the wider check would misread.** Bullet: "Leaving a [Rule] narrower than an
     independent search under clause 3.1 showed it should be, where the reason is that the wider
     check is harder to build without [False positives] rather than that the [Hazard] is absent
     from what it would add." A command behind `sudo` or `env` with options, or behind a wrapper
     (`timeout`, `nice`, `setsid`, `flock`, `runuser`, `xargs`): each takes its own options
     (`timeout -k 5 30`, `flock -n file`, `sudo -u root`), so reading its command needs a grammar
     per program that misreads any form it does not know. An install by a command task (`go build -o`, `install -m`): the destination word depends on each program's argument grammar the same
     way. `bash -c` and a `pipe` lookup: the nested string is a shell program of its own, whose
     words are read only as far as the rule reads shell, so a wider reading carries this rule's
     shell-reading limits into a second level. A play's `handlers:`: a handler runs at the end of
     its play or at a flush, not where it is written, so pairing it with the installs before it
     needs a model of when it runs; read in place, it would be reported or cleared against
     installs it does not follow.
   - **Forms left for the owner by the coordinator's direction alone.** No false-report
     difficulty is claimed for these, and the bullet above does not cover them: a command after
     a shell keyword (`if`, `!`, `while`), inside backquotes, the items of a loop of command lines,
     the module's `args: {cmd: ...}` form, and `ansible.builtin.expect`. The team's coordinator
     directed recording them rather than further rounds of widening, since none occurs in the
     tree; whether to widen for them is the owner's decision in #716.

   What to try: skip the options of `sudo` and `env`; a table of wrappers and installers with
   their option grammar; the word after a shell keyword; split backquotes as `$(...)` is split;
   read a `-c` string and `args.cmd`; judge each item of a command-line loop; treat `expect` and
   `pipe` as calls; handlers paired at their flush points.

5. **Two readings that can report a call without the hazard** (the eleventh review's N38): the same
   template, and more than 1024 texts, both described in the Scope decision. Clause 3.1 sets the
   bound: "One report on code that does not carry the [Hazard] is enough; there is no tolerated
   rate." No bullet of section 4's list names this case; it is referred because the review asks for
   it and the practitioner cannot exclude the report. Reports in the tree 0, so nothing to fix. The
   choice: keep both as built (a report an author can answer by writing the name plainly), or drop
   either, which leaves such a call unjudged and unreported.

The rule will merge at the width above with no known instance of its class unfixed.

## Permanence

`deployed-command-verb-unchecked` is one of the 40 checks of `scripts/qa-ansible.bash` (in its
catalogue and pass line), which fails on a finding. Green through that entry point at
`0786add5d`, at `58701545c` and at `e2fb32930` ("no violation of the 38
checks", the rule named among them), and over the tree merged with F44 at `a6e4efafb` ("no
violation of the 40 checks", the rule named among them), whose rule files are those of
`25093ef29`, the last change to the rule. CI runs it: the
`qa-ansible` gate of `scripts/qa-gates.tsv`, run by `qa-changed.bash` on a change under its
scope and by `qa-all.bash`; this remediation did not change CI.

The whole diff-scoped run (`scripts/qa-changed.bash --base origin/F44`) had not been made since the
merge with F44 until the head `f24b3bd6c`. It found one fault of this branch:
`TestEveryTestThatListsFilesSaysWhatItLists` (package `qa/changed`), because the rule's own test
walks its fixture tree and was not declared among the tests that walk files. The routing already ran
the package on a fixture change; the declaration is added, in the list whose claim is tested against
the routing. Of the run's 46 checks and suites, 44 passed. Red with it in the Go stage: four tests
of the JavaScript gate that need a dependency this checkout does not have (issue #208). The
playbook syntax check could not run here (issue #676). CI judges both. With the row added, all 311
tests of the package pass.

The run by stage (highest 5-minute load read: 11.2):

- **Red:** `go` (the five tests above; its format, lint, analyzer, dead code, vulnerability, module
  and build parts passed); `ansible-syntax` (could not run).
- **Green, checks:** toolchain, ready-wait-files, stt-rules-files, hook-handler-rules-files,
  walk-open-files, stdin-wait-files, ruff, unit-tests, ansible-patterns, docs,
  teamchat-keeps-off-v1, command-class, ansible-pause, arch-pin, argv-leak, place-issued-token,
  boot-hold, gh-poll, secret-screen, temp-exclusive, prompt-git, hidden-bindings, exit-count,
  statvfs-size, path-run-import, version-pins, plan-tests, vmtest-manifest, gitleaks,
  nested-scratch, ccy-version-bump, hooks-path.
- **Green, suites:** planlib, meta-deploy, teamchat-play-jinja, agent-browser-session-guard,
  ccy-container-version-hook, ccy-agent-bus, ccy-info-flags, ccy-container-limits,
  ccy-token-failover-play, shutdown-with-update, ccy-restore-unlock-wiring, self-update-cycle.

## Toolchain and detector gaps

- No Ansible toolchain guide in the skill; the contract was filled from the fallback guide.
- The skill's independent searcher could not be dispatched from a sub-agent, and later not from
  the dispatching session while its usage window was at its spawn cutoff. It ran once that
  window reset (search-2, above).
- The rule did not recognise a `--help` check whose task names the command through a variable
  (issue #714); fixed in `69d798aa4`.
- Clause 3.2 toolchain gaps (miss 7, and the unreadable argv): a command installed by a loop over
  a list none of the installing file's variables holds (an install's own `host_vars`, outside
  this repository) or by an `unarchive` with no `include` (members known only from the downloaded
  archive) has no name a detector reading this repository can see, and an argv built by an
  arbitrary template has a value only when the play runs; so does a directory copy's `src` that
  no scanned file or importer gives a value (a registered fact), and a `remote_src` copy's `src`
  is on the managed host. Recorded in `CLAUDE/QA.md`'s left-out
  part, each with a `# LEFT-OUT:` fixture.
- `qa-ansible-syntax` cannot run in this container (no vault password file for the checkout's
  `ansible.cfg`); CI's run on the merge covers the changed plays.

## A miss found by the first CI syntax check

The fixture plays did not define `root_dir`, which every real play does, so ansible could not
load them. With it defined, the fixture test lost findings: the rule put the variable's value in
its place, could no longer read a path written under `{{ root_dir }}`, and left that install
unread. The proof had run on a tree unlike the real one. The rule now never substitutes
`root_dir`. Red at `45e2293ec` (the fixtures), green after it; the real tree has no new finding.

`root_dir` is the one variable taken by name, because it is the anchor every play writes its
repository paths under ([AnsibleStyle.md](../AnsibleStyle.md)) and the rule reads those paths from
the root of the tree it scans. A limit: a play that set `root_dir` to another folder would be read
as if it named the root.

## The original defect

`tasks/nvidia-boot-image.yml` now refuses an older `update-only` with the play to run, before
the `--newest-kernel` call (`c13f585a6`). The test is the rule's red and green run over the real
tree (the originating line is a finding at `828c9eb47` and not at `c13f585a6`) and
`TestDeployedCommandVerbUncheckedCatchesTheIssue709Shape`, which holds the issue's shape as a
finding. `play-basic-configs.yml` also tags the `update-only` install, its dnf hook tasks and the
Go toolchain import `update-only`, so `--tags update-only` installs the binary alone
(`c13f585a6`, `52026cf44`). It was fixed before the sweep was complete (see Fixes), a departure
from the method's order.

Whether the reported behaviour (the play stopping at rc 64 against an older `update-only`) is
pinned by a check a runner executes: no. Such a check needs a host with an old `update-only`
installed and the play run against it, which only the VM lab could do, as a scenario that installs
an older release first; none is offered, because the rule now refuses every unchecked call of
this shape statically before any run, and the assert it requires is exercised on every run of
the play on a current host. The rule's red and green runs and
`TestDeployedCommandVerbUncheckedCatchesTheIssue709Shape` hold the shape.

## Conformance review

**First review**, on the work commits `828c9eb47` to `58701545c`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review.md`. Verdict: does not conform. It
reproduced every red and green run and the 6, 10 and 12 counts. Findings and their resolution:

1. Rule wider than the class (5 old-verb matches): class redrawn to any verb (Defect and class);
   counts restated. Report revision.
2. Loop and directory installs unseen: widened (`62126e755`, `d6c7c5caf`); a loop over a host
   variable recorded as miss 7 and referred.
3. Independent search after the rule: recorded as a departure from clause 3.1 (Independent search).
4. Original and 4 instances fixed before their defence: recorded as departures (Fixes).
5. Known false reports: fixed (`0c2205e7e`, `69d798aa4`).
6. No retained fixtures, no narrowing sentences: `a04f8a92a` and `78fe1b851`.
7. Wider class not recorded, wrong bullet: issue #715; the bullets now quoted fit (referral 1).
8. Runner check: stated why none is offered (The original defect).
9. Proof's missing reds and "merged": corrected; Part B sentences labelled as this report's own.

**Second review**, on the work commits to `78fe1b851`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-2.md`. Verdict: conforms once its
four new findings are closed; all nine earlier findings resolved; the new reds and the green
reproduced. Its findings and their resolution:

- N1, four more install forms unseen: widened (`57c8c2411` red, `c7f4ed3a0` green); the two
  forms no detector here can read are recorded as clause 3.2 toolchain gaps (miss 7).
- N2, narrowings without a fixture: four `# LEFT-OUT:` records, minimum raised to 6
  (`7cb328987`).
- N3, miss 7 on the wrong ground and the `import_playbook` tags missing: miss 7 rerouted to clause
  3.2; the `import_playbook` tags stated as outside the class, with the reason (miss 5).
- N4, wording: the records counted as two plus four; the table row names every unread form.

**Third review**, on the work to `2190e3a2b`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-3.md`. Verdict: conforms, with the
departures recorded, once its findings are closed; N1 to N4 resolved; the red at `57c8c2411` and
the green reproduced. Its findings and their resolution:

- N5, lists in other scanned files unread and misfiled as a clause 3.2 gap: widened
  (`07fbe6a0a`/`78176f5ad`, and importer lists `4ec9c0391`/`8e67a6bf8`); only `host_vars` lists
  stay a clause 3.2 gap, worded so.
- N6, an unplaced relative directory installs nothing in silence: importers searched, and an
  unplaced one is a finding (`da1a929ba`/`2ae214be5`).
- N7, the unreadable argv had no record and a wrong clause: record added (`f43e2b57a`/`f9961d6e3`),
  routed as a clause 3.2 gap, the imported-through-a-variable clause corrected.
- N8, record errors: referral 2 no longer mentions miss 7; `b720f8742`'s missing red is stated
  (Proof); Permanence names the final work commit.

**Fourth review**, on the work to `8e67a6bf8`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-4.md`. Verdict: conforms, with the
departures recorded, once its findings are dealt with; N5 to N8 resolved; the reds at
`5656dedfa` and `da1a929ba`, the green, and the rule's 9 findings on the unfixed tree reproduced.
Its findings and their resolution:

- N9, a `~`-built command path unread and `boot-units enable` miscounted: widened
  (`e75d2c9a1`/`d2f52a6a9`); the count now says 9 found plus that call fixed alongside.
- N10, a flag in a list variable never judged: widened (`38dd58db5`/`363d29ccd`); `--yes` added
  to the old-range assert.
- N11, a list two imports away unread: widened transitively and per importer
  (`7cb5caed0`/`3ded4033b`, `b1b484483`/`c8815384c`).
- N12, `914af1246` holds the widening and the fix: recorded as a departure with its reproduction
  (Proof).
- N13, `untagged` missing from the table row and `0eb9f3622`'s red entry point unstated: both
  corrected.

**Fifth review**, on the work to `e8ad78983`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-5.md`. Verdict: conforms, with the
departures recorded, once N14 and N15 are fixed; N9 to N13 resolved; the reds at `38dd58db5` and
`e3f945d9c` and the greens at `d76c3bc58` and `e8ad78983` reproduced. Its findings and their
resolution:

- N14, a flag asserted bare counts as checked: not widened, because the wider check wrongly
  reports correct asserts (`ccy-sessions` prints its flags below the verb); referred (referral 3)
  with a `# LEFT-OUT:` record (`02f87d5fe`). The one other bare-flag pair in the tree was checked
  against the pinned ccy usage: no false pass.
- N15, two readable directory sources unread since `d5e0fa1c5`: widened (`a8d15e0a3`/`d17567767`);
  a `remote_src` copy's false report closed too (`32681fde4`/`74839ef19`); `CLAUDE/QA.md` and the
  package doc corrected.
- N16, `363d29ccd` holds a widening and its fix: recorded as a departure with its reproduction
  (Proof).
- N17, stale final-commit references, the instance total and the list-variable row: corrected
  (Sweep and count, Permanence, Proof, the Scope decision table).

**Sixth review**, on the work to `74839ef19`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-6.md`. Verdict: conforms, with the
departures recorded, once N18 and N19 are dealt with; N14 to N17 resolved; the new reds and greens
reproduced through the entry point. Its findings and their resolution:

- N18, a `dest` an importer's variable names unread: widened (`42fc44d92`/`442f53447`).
- N19, a templated `remote_src` left out on doubt: widened, only a value true once the run's
  variables are read is left out (`e38e2bdb8`/`040154159`).
- N20, the Scope decision table's row omitted two left-out directory-copy forms: added, with the
  round 11 widenings.

**Seventh review**, on the work to `040154159`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-7.md`. Verdict: does not yet
conform; N18 to N20 resolved; the reds at `42fc44d92` and `e38e2bdb8` and the green at
`040154159` reproduced. A probe tree found nine in-class forms unread, none in today's tree. Its
findings and their resolution:

- N21, the call side not read through the run's variables (and the check side, a possible false
  report): widened (`538fc5325`/`cad17226b`).
- N22, install forms unseen (`loop_var`, a single file into a commands directory, fileglob loops,
  `get_url` into a directory): widened (`6f6d6789b`/`b60173f76`), with a `get_url` url and a
  fileglob pattern that have no static value recorded as clause 3.2 gaps.
- N23, four call forms unseen: recorded and referred (referral 4, issue #716, `bcacfa0f2`), by
  the coordinator's direction to stop widening for forms the tree does not hold.
- N24, the Scope decision table and Proof's reproduction note: corrected.

**Eighth review**, on the work to `bcacfa0f2`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-8.md`. Verdict: does not yet
conform; N21, N22 and N24 resolved and N23 on a recorded route; the reds at `538fc5325` and
`6f6d6789b` and the greens reproduced. Its findings and their resolution:

- N25, referral 4's reason fits only half its forms: referral 4 now splits them, giving the
  false-report difficulty where there is one (wrappers, `sudo`/`env` options, `handlers:`, and
  N26's and N27's grammar-bound forms) and saying plainly which are left by the coordinator's
  direction alone.
- N26 and N27, call and install forms neither seen nor recorded: recorded (`50642848b`) and
  added to referral 4 and issue #716.
- N28, a verb taken from the call's loop item reported though checked (a false report): fixed,
  each readable item judged as its own call (`5da714cc5`/`1367b4770`); the ninth review found
  the fix incomplete (N29, N30), completed in the final round.

**Ninth review**, on the work to `0283362a2`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-9.md`. Verdict: does not yet
conform; N25 to N27 resolved; the red at `5da714cc5` and the green reproduced. The team
coordinator ruled this round the last: the false reports fixed, the narrowing restored, then
review 10, and no further round whatever it finds. Its findings and their resolution:

- N29, `1367b4770` stopped judging calls over loops the gate reads, labelled a clause 3.2 gap on
  a false reason: restored by fix-forward, not recorded (`9c24408cb`/`e2fb32930`); the gap
  was then kept for items said to be known only at run time, which the tenth review found too wide
  (N35) and the round after it corrected.
- N30, a call checked by a looped assert reported (a false report): fixed
  (`13991ec28`/`828fb240f`).
- N31, a verb given through a variable judged as its template (a false report): fixed
  (`0c26133a6`/`e312bc665`).
- N32, the fileglob matcher's difference a false report, not the lenient miss `0283362a2`
  recorded: fixed, matched as Python's glob does, the wrong record removed
  (`eff8d5b1b`/`59f5d4935`).
- N33, the Scope decision rows and the round account: corrected.

**Tenth review**, on the work to `e2fb32930`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-10.md`. Verdict: does not conform.
N29 to N33 resolved; every new red and green reproduced; the entry point green at `e2fb32930`.
None of its findings had an instance in the tree it read. The team coordinator had ruled the ninth
review's round the last, and has since directed one more round for these four. Its findings and
their resolution, which no review has confirmed yet:

- N34 (work, a false report), `{{ item }}` inside a loop with its own `loop_var` given that loop's
  items, so a checked call was reported under the wrong verb: fixed, an item is read by the loop
  that gives it its name (`c9f29c14c`/`75236c49d`).
- N35 (work, unrecorded forms and a wrong statement), verbs the gate could read (a conditional
  template, `{{ 'scan' }}`, a list element or YAML item naming a play variable) taken as values
  since `e312bc665`: widened, each text a template can be is judged (`c9f29c14c`/`75236c49d`), with
  fixtures; a verb a filter makes stays a value, with a `# LEFT-OUT:` record.
- N36 (work, a false report, low), a fileglob character class Python reads but Go's regexp refuses
  (`[z-a]`) reported as an unreadable directory: fixed, classes are matched as Python's `fnmatch`
  matches them (`c9f29c14c`/`75236c49d`).
- N37 (report), a stale reproduction sentence and the clause 3.2 gap stated as widely as N35's
  wrong statement: corrected here (Proof, the Scope decision table), in `CLAUDE/QA.md` and in the
  package doc.

The standing reviewer's YES on the same commit (its fourth) carries four notes, none blocking,
left as they stand: a wildcard in a fileglob's directory part gives no items (a lenient
miss); an argument still a template after the run's variables is a value, so a verb from a
variable no scanned file sets is no longer reported (a lost report, the trade for N31's false
reports); task `vars` rank above `set_fact`, the reverse of Ansible's order; and the variable
lookup runs before the module check.

Two readers' notes on the round after the tenth, and their resolution:

- (work) past 64 choices the rule read each choice once but not every pair of them: every pair is
  judged, up to 1024, and more is a finding (`c6ebcdb68`/`25093ef29`), so nothing is left out.
- (work) no test held what the rule does with a command name that stays a template: added.
- (work) the round's fixtures had not been seen red: seen red with planted faults (Proof).

**Eleventh review**, on the work to `a6e4efafb` and the record at `5cf6e7ffa`:
`CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review-11.md`. Verdict: does not conform yet.
N34 to N37 resolved; both reds and the green at `25093ef29` reproduced, each commit in a checkout of
its own, by an agent that neither wrote the work nor the review; the entry point green at
`5cf6e7ffa`. All four findings are of this report, none of the code, and none has an instance in the
tree:

- N38, two readings that can report a call without the hazard, not recorded as decisions: stated in
  the Scope decision and referred (referral 5).
- N39, the round's fixtures in the green commit, not listed as a departure: listed (Proof).
- N40, no independent count after the round's widening: the third search was run and recorded
  (Independent search), and its four entries decided (Scope decision): no call the rule missed, so
  the count over the merged tree stays at none.
- N41, `75236c49d` called green: corrected (`6638d17a7`), and the count of failing test functions at
  `c9f29c14c` given as the run shows it (Proof).

Its final verdict, at `bc4b0058f`, with N38 to N41 resolved: **partial conformance, not
conformance**. Section 7: "Partial [Conformance] MUST NOT be described as [Conformance]". What is
missing, and cannot be repaired afterwards:

- clause 3.1's ordering: the one search made before the rule was not independent (Independent
  search);
- clause 3.3 Part A, in the three places listed under Proof.

Whether the codebase keeps this remediation with those departures is the owner's decision, as are
the five referrals (Decisions referred to the owner).
