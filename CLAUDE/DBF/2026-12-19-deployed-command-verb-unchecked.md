# Defence Before Fix report: deployed-command-verb-unchecked (issue #709)

## Specification followed

Defence Before Fix method specification **version 1.1.0, published 2026-10-02**, read from the
plugin's cached copy (`defence-before-fix-defence-before-fix/spec/SPEC.md` in the plugin data
directory), with the `defence-before-fix:dbf` skill 0.3.0 and its report template. Every clause
quoted below is quoted from that copy. The remediation's first commits (`828c9eb47`,
`c13f585a6`) were made by a sub-agent; the widenings from `f98a23cd3` on, and this report, by the
session that dispatched it.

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

## Rule

- **Detector and ID:** `src-go/qa/ansible/deployedverb.go`, rule **deployed-command-verb-unchecked**,
  catalogued as "a call of a command another play installs, with a verb, and no check that the
  installed copy has it". The finding names the command, the verb, the installing play and the
  fix (read `--help`, assert the verb, fail naming the play). Documentation:
  `CLAUDE/QA.md#deployed-command-verb-unchecked` and the package doc above `ruleDeployedVerb`.
- **Width:** any `command`, `shell` or `raw` task running a command some scanned task installs
  (a `build-go-command.yml` or `ccy-release-command.yml` import by its `*command_dest`, or a
  `copy`, `template`, `get_url` or `file` link into a `bin` or `libexec` directory), matched by
  file name after `sudo`, `exec`, `env`, `VAR=value` or an interpreter and through a variable the
  same file sets, with an argument other than `--help`, `-h` or `--version`. Judged: the first
  argument and every later flag.
- **Deliberately excluded, as not carrying the hazard:** a call after an install of the same
  command earlier in the same file, or, for a task file, after an install in every importer
  before its import (the copy is the one this run built); a call checked by a registered
  `--help` read and asserts or fails that test that register and name every judged verb as a
  whole word and a `play-<name>.yml`; a call whose failure is tolerated and whose register a
  later assert or fail tests, naming the play (the `--boot-floor` pattern in `play-nvidia.yml`).
- **Next wider rule considered, not built:** the same check for a **deployed script or program**
  (bash or Go, installed by one play) that calls a command another play installs, such as a
  wrapper calling `update-only` with a verb. The hazard is the same; it was not built because it
  needs each script's install play linked to its body across languages, and no instance of it
  was looked for. That makes it the owner's under section 4 (below).

## Proof

Red, reproduced by this session in a detached checkout of `828c9eb47` (the rule's own commit,
before any fix), `bash scripts/qa-ansible.bash`, exit 1, two findings:

```text
ERROR (play-ux): playbooks/imports/play-claude-yolo.yml:935: deployed-command-verb-unchecked: this task runs teamchat help, and teamchat is installed by playbooks/imports/play-teamchat.yml, not earlier in this run, ...
ERROR (play-ux): tasks/nvidia-boot-image.yml:47: deployed-command-verb-unchecked: this task runs update-only --newest-kernel, and update-only is installed by playbooks/imports/play-basic-configs.yml, not earlier in this run, ...
```

Each widening was committed red on its own, as a fixture the rule missed, then green:
`f98a23cd3` red (fixture lines 104 and 115) and `cea9eaf49` green; `57d9b31ad` red (line 126)
and `0786add5d` green.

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
  did not follow `teamchat`). **A third, independent technique is owed:** the skill's
  independent searcher, dispatched by a session that can start one, once its usage window
  allows. Until then the count below is a floor.

## Scope decision

The class sentence, unchanged: "an Ansible task that runs a command this repository deploys to
the host (Go binaries and scripts in `/usr/local/bin` or `~/.local/bin`) with a verb or flag a
later commit added, while nothing before the call checks the installed copy has it, so a host
whose installed copy predates the verb fails with the binary's own usage error (rc 64 for the Go
commands) instead of a message naming the play to run first."

Its parts:

| Part                                                            | Detected? | How shown                                                                                                                                                                            |
| --------------------------------------------------------------- | --------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| an Ansible task that runs a command (`command`, `shell`, `raw`) | yes       | fixture `flagged.yml` lines 18, 24, 28 (argv, free form, shell)                                                                                                                      |
| this repository deploys (Go binaries, scripts, `bin`/`libexec`) | yes       | `play-installs.yml`: a `build-go-command` import, a `ccy-release-command` import, a `copy` of a script; `flagged.yml` 34 (on PATH), 43 (via a variable), 48 (via an interpreter), 52 |
| with a verb or flag                                             | yes       | first argument and every later flag: `flagged.yml` 115; a later non-flag word is a value: `clean.yml` (`--limit 5`)                                                                  |
| a verb a later commit added                                     | no        | the rule cannot read a verb's age, so it judges every verb: wider, not narrower (no miss)                                                                                            |
| nothing before the call checks the installed copy has it        | yes       | help read but verb unasserted (69), asserted without a play (80), tolerated without a play (86), asserted outside the help register (104), a longer flag asserted (126)              |
| installed by another run (the copy can be older)                | partly    | same-file and every-importer installs clear the call (`imported-after.yml`, `clean.yml`); see the two misses below                                                                   |
| fails with the usage error instead of a message naming the play | yes       | a check counts only when its message names a `play-<name>.yml`                                                                                                                       |

Search findings:

- `tasks/nvidia-boot-image.yml:46-51` (`update-only --newest-kernel`): **caught** (the red run).
- `play-nvidia.yml:73-88` (`update-only --boot-floor`, tolerated, then an assert on rc naming
  `play-basic-configs.yml`): in class and already checked; the rule's tolerated-call route
  clears it (`clean.yml` 26-38 is the same shape). **Caught as checked**, not reported.
- Every call the search listed as installed by the same play earlier in the run, or with no
  verb, or of a third-party command: **outside the class**. Clause 3.3 Part B's sentence for the
  same-run case: "the copy the call meets is the one the same run installed from the same
  commit, so it cannot predate the verb"; confirmed by the search's reading of each (its
  "Calls examined and found outside the class") and by the rule's same-run route.
- Found by the rule and missed by the search: `play-claude-yolo.yml:935` (`teamchat help notice`). In class; fixed (below).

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
5. **An install behind a `when:` or a tag counts as done** (a run with `--skip-tags` or a false
   condition meets an older copy). Not widened: treating every tagged or conditional install as
   absent would report nearly every same-play call in the repository, since most installs carry
   a tag. Same owner route and bullet. No instance found; the search's residual note records it.

The opposite fault, an install in another task file the same play imports earlier being unseen,
is a false report, not a miss: it is cleared by a `--help` check, and none is in the tree.

Clause relied on for widening: "If an independent search finds [Instances] the [Rule] missed,
the [Class] was drawn too narrowly and the [Rule] MUST be widened until it catches them."

## Sweep and count

Scope: the gate's recorded scope (every published `*.yml` and `*.yaml` under `playbooks/`,
`tasks/`, `vars/`, `environment/`, `roles/`, not `roles/vendor`); the rule reads all of them
together, because an install and a call are in different files. Run at `828c9eb47`: **2
instances** (the red output above). Run at each later commit: none. No narrowing was applied to
reduce the count. The count is a floor until the owed independent search (above) is done.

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

## Decisions referred to the owner

1. **The next wider rule, unbuilt:** deployed scripts and programs that call a command another
   play installs. Bullet: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the
   [Practitioner] to name, where it was rejected because no [Instance] of it exists today rather
   than because the [Hazard] cannot arise there." Strictly, no instance was looked for. Fixed 0,
   remaining unknown. What it would take: link each deployed script to its installing play, and
   judge its calls the same way, in bash (semgrep or `mvdan.cc/sh`) and Go.
2. **Misses 4 and 5 above**, left narrower. Bullet: "Leaving a [Rule] narrower than an independent
   search under clause 3.1 showed it should be, where the reason is that the wider check is
   harder to build without [False positives] rather than that the [Hazard] is absent from what it
   would add." Fixed 0, remaining 0 known. What to try: for 4, a sub-verb list per command read
   from its own `--help`; for 5, a finding only where the call's tags differ from the install's.

The rule is merged at the width above with no known instance unfixed.

## Permanence

`deployed-command-verb-unchecked` is one of the 38 checks of `scripts/qa-ansible.bash` (in its
catalogue and pass line), which fails on a finding. Green through that entry point at
`0786add5d` ("no violation of the 38 checks", the rule named among them). CI runs it: the
`qa-ansible` gate of `scripts/qa-gates.tsv`, run by `qa-changed.bash` on a change under its
scope and by `qa-all.bash`; this remediation did not change CI.

## Toolchain and detector gaps

- No Ansible toolchain guide in the skill; the contract was filled from the fallback guide.
- The skill's independent searcher could not be dispatched from a sub-agent, and later not from
  the dispatching session while its usage window was at its spawn cutoff. The search is
  therefore owed (above), not waived.

## The original defect

`tasks/nvidia-boot-image.yml` now refuses an older `update-only` with the play to run, before
the `--newest-kernel` call (`c13f585a6`). The test is the rule's red and green run over the real
tree (the originating line is a finding at `828c9eb47` and not at `c13f585a6`) and
`TestDeployedCommandVerbUncheckedCatchesTheIssue709Shape`, which holds the issue's shape as a
finding. `play-basic-configs.yml` also tags the `update-only` install, its dnf hook tasks and the
Go toolchain import `update-only`, so `--tags update-only` installs the binary alone
(`c13f585a6`, `52026cf44`).

## Conformance review

Pending. It needs a new sub-agent, which this session cannot start until its usage window
resets; it will be written to `CLAUDE/DBF/2026-12-19-deployed-command-verb-unchecked-review.md`.
The owed independent search comes first, so that the review sees it.
