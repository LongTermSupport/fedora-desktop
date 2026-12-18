# Defence Before Fix report: a destructive step run on a failed probe (issue #640)

## Specification followed

Method specification 1.1.0 (`SPEC.md`, published 2026-10-02), the cached copy the
defence-before-fix plugin 0.3.0's refresh script listed, with the project prompt generated from
it. Clauses quoted below are from that copy.

## Toolchain

Language: Ansible YAML (the class lives in a task's `when:` and the task it gates). The project's
own rule host is the first choice of the contract's rule-host order: the static Ansible gate
`qa-ansible` (`src-go/qa/ansible`, Go), whose play-UX family judges a task against its file
(`scanPlayUX`). Harness: the package's Go tests with a kept fixture pair
(`tests/fixtures/ansible-probe-failure-permits/flagged.yml`, lines ending `# EXPECT-FINDING`,
and `clean.yml`). Listing: `qa-ansible --help`, generated from the package's one catalogue
(`checkCatalogue`); identifier resolution: every finding prints
`Why and how to fix: CLAUDE/QA.md#probe-failure-permits`, the rule's section. Entry point:
`./scripts/qa-changed.bash` (and `qa-all.bash`, which runs `scripts/qa-ansible.bash`). No DBF
manifest entry is declared. Calibration assumed where none is recorded: the gate judges what git
would publish under `playbooks/` and `tasks/`, as its other rules do. The toolchain guides
(`references/toolchain/*.md`) cover no Ansible host; the contract was filled from the project's
own gate.

## Defect and class

Originating instance: `playbooks/imports/play-podman.yml`, "Migrate Podman User Namespace State
(post-upgrade fix)": `podman system migrate` ran
`when: podman_running_containers.rc != 0 or (podman_running_containers.stdout_lines | length) == 0`,
the probe being `podman ps --quiet` with `failed_when: false`. A comment called the failure side
deliberate ("the migrate is the repair for that").

Class: a task that stops, removes or resets live state, gated by a `when:` that lets it run when
a probe (a task run with `failed_when: false` or `ignore_errors`) failed, as one alternative among
others.

Hazard: a probe that failed has not answered, so the play does not know the state; reading that
non-answer as one of the safe answers runs the destructive step exactly when the play knows
least. Here, a `podman ps` broken after the dnf upgrade that runs just before would have stopped
every running rootless container on the host, agent sessions included.

## Rule

`probe-failure-permits`, in `src-go/qa/ansible/probefailure.go`, wired into `scanPlayUX` and the
catalogue; documented in `CLAUDE/QA.md` § probe-failure-permits and the qa-ansible.bash row of
its gate table. Message: `this task stops, removes or resets live state, and its when: lets it run when the probe <register> failed, which means the state is unknown; fail the play on a failed probe (or make running anyway an explicit opt-in) and gate the task on the probe having succeeded`.

Drawn as wide as the hazard. The rule reports a task in a play's tasks (blocks, rescues and
`always:` opened) or in a task list, which:

- **stops, removes or resets live state**: since `464a232f9`, anything of a container engine
  (podman, docker, nerdctl and their compose) stopped, killed, restarted, removed, pruned or
  reset, whatever the object; a process signalled (`pkill`, `killall`, `kill`, not `kill -0`); a
  unit stopped, killed, restarted, disabled, masked or isolated, or the machine rebooted, through
  `systemctl` with any flags before the verb; a libvirt domain destroyed, undefined, shut down or
  reset; an LXC container stopped or deleted; since `7d8d4cd30`, a distrobox or toolbox container
  removed or stopped. Since `4da3e89c4`, judged per simple command of the script by its command
  word: `reboot`, `shutdown`, `poweroff` or `halt` on any line; an `rm`, a
  `find -delete`/`-exec rm` or an `xargs rm` of a path that is not the play's own temporary file
  (`/tmp/`, `/var/tmp/`, a variable or Jinja expression named `tmp…`; since `7d8d4cd30`, with no
  `..` segment). Since `7a0537c6f` the script is parsed as bash by `mvdan.cc/sh` (the parser the
  `bashlimits` gate and the `snapshot-dropped` rule use), each Jinja tag made a word or a line
  break first, and an `argv` list is judged as given, with no shell. Every simple command of the
  syntax tree counts, wherever it sits. The command word is taken by its base name after
  assignments, shell keywords and the runners QA.md lists, with their options. A script handed
  to a shell's `-c`, `su -c`, `flock -c`, `find -exec sh -c`, `trap`, `eval`, `ssh`, `watch`, or
  given as a heredoc or here-string to a shell or `ssh` reading stdin, is judged as a script; a
  shell fed its script by a pipe is live. Since `801b8802b` the tool verbs are matched per simple
  command, anchored at its command word, and a Jinja statement tag is a space. A script bash
  cannot parse is judged live: none of the command and shell scripts given as text in
  `playbooks/` and `tasks/` is rejected (202 with handlers, 196 without, by the sixth review's
  count; an earlier count of 187 left out some the rule reads). Since `afce95722`, the command
  after `xargs` or `find -exec` is judged by the tool verbs too. The runner list is
  the set this repository's shell and the review found, not every program that runs another; a
  runner not listed hides its command (referred below). Since `7a0537c6f`, handlers are judged as
  tasks are. As modules: a unit stopped, restarted or masked; a container, pod, volume, image, network, kube
  play, compose project or LXC container made absent, stopped or restarted; a libvirt domain
  destroyed, shut down or paused; a `file` path made absent; any `reboot`. The full list is the
  rule's section of `CLAUDE/QA.md`;
- **has a `when:`** (its own or an enclosing block's, inline or one item of a list) that either
  has a top-level `or` with a failure test on a probe, or needs true a fact a `set_fact` derived
  from such an `or` (read through `bool` and `default` filters). A failure test, since
  `464a232f9`: `r.rc` above zero, equal to a non-zero code, or not in `[0]`, on either side of the
  comparison and piped through `int`, `bool` or `default(n)`; `not r.rc == 0`; `r is failed`/
  `failure`; `r.failed`, piped to `bool` or compared with `true`; `r is not`, or `not r is`,
  `succeeded`/`success`/`successful`;
- **where `r` is a probe**: registered with `failed_when: false` or `ignore_errors: true` in the
  same file, or, for a register the file never sets, in any file the scan reads.

Excluded as not carrying the hazard, each confirmed by the search (Scope decision): a failure
test standing alone or in an `and` (a reaction to a known failure); a gated task that installs,
starts or reports; a package removal; a register that is not a probe; a command that only asks
or undoes a stop (`kill -0`, `systemctl unmask`, `daemon-reload`, `status`, listings); `rmdir`,
which removes only an empty directory; an `rm` of the play's own temporary files, which it made
for its own run and nothing running depends on; `git rm` and `dnf rm`, and `rm` as a word in a
quoted string no shell runs (`printf`, `echo`), which are not an `rm` command.

The temporary-file exclusion is a naming convention, not a proof the path is the play's own: a
variable named `tmp…` is trusted (an unset `$tmpdir` would make `rm -rf $tmpdir/` remove `/`), and
a scratch directory under another name (`work="$(mktemp -d)"`, a download in the working
directory) is judged live. The first is referred to the owner below; the second makes the stop
side wider than the hazard, and costs nothing while the gate side is not met (the 14 command or
shell tasks, handlers included, the stop side reports in `playbooks/` and `tasks/` are listed in
this report's record of the fourth review (11) and of the fifth (3 more); none is gated on a
failed probe). A parameter with a modifier other
than a temporary default, and a brace list, are not trusted as temporary (since `801b8802b`).

Next wider rules considered:

- Every `when:` disjunction with a failure test on a probe, whatever the gated task does. Not
  built: the search found 13 such tasks that install, start or report, and on a failed probe
  none of them changes anything that was running (Scope decision, findings 3-9), so the wider
  rule adds only code without the hazard.
- Every side of an `or` that can be true when the probe failed, judged by evaluating the Jinja
  expression over the values a failed probe can hold (`r.rc not in [0, 1]`, `r.rc in bad_codes`, a test through a variable). The spellings above are the ones Ansible's own docs
  and this repository use; an evaluator is a Jinja interpreter of its own. Not built: no
  instance exists (the reviewer's destructive-side search and the widened sweep both found
  none), which is the owner's decision under section 4; referred below with the multi-hop rule.

## Proof

- `e86757693`, the rule committed red on its own: `./scripts/qa-ansible.bash` on that tree
  reported exactly two findings, `play-unifi-controller.yml:699` and `play-podman.yml:93`
  (`ERROR (play-ux): …: probe-failure-permits: …` with the pointer line). The fixture test
  (`TestProbeFailurePermitsProvesItselfAgainstTheFlaggedFixture`) holds every flagged line.
- `dc0634c86`, the first widening, committed red on its own: the tree's unifi fix of `546c2ab2b`
  gates its stop on a fact derived from `rc != 0 or stdout != 'true'`.
- That red proof failed: scanning a read-only checkout of `dc0634c86` came back green, because
  the stop's `when:` reads the fact as `fact | default(false) | bool`. The rule was widened in
  `08c4f0e69`. With it, the same scan of the `dc0634c86` tree exits 1 with
  `play-unifi-controller.yml:716: probe-failure-permits` (the `always:` stop), and the fixture
  carries the case. So `dc0634c86` is labelled red but scans green with its own rule, and no
  commit holds the `default | bool` case red on its own: the proof of that part is the scan of
  the `dc0634c86` tree with the final rule, from a checkout of the final commit,
  `./scripts/qa-ansible.bash --root <a read-only checkout of dc0634c86>` (exit 1, the line
  above). The conformance review reproduced it (finding 4).
- `7df37345b`, the third widening's cases committed red on their own, after the conformance
  review found the rule narrower than the class sentence (findings 1 and 2):
  `go test -count=1 -run ProbeFailure ./ansible/` fails 39 table rows of `failureTestOn` and
  `stopsLiveCommand` and the flagged fixture (13 new `EXPECT-FINDING` lines); the clean fixture
  stays silent. `464a232f9` widens the rule; the same run passes, and `./scripts/qa-ansible.bash`
  on the live tree stays green (no instance of the wider class exists).
- `e3685ec6a`, the second review's cases committed red on their own (its findings A and B):
  the same run fails 12 table rows of `stopsLiveScript` (a reboot on a later line, `sudo -n reboot`, `sudo -u root poweroff`, `find -delete`, and the temporary-file, `git rm`, `dnf rm` and
  quoted `rm` that must stay silent) and both fixtures (2 new flagged lines; 2 new clean cases
  that the bare-word `rm` reported). `4da3e89c4` judges `rm` and halting by command word; the run
  passes and the live sweep stays green.
- `d22716659` and `61e0f1144`, the third review's cases committed red on their own (its findings
  1 to 5, and a remote command and a substitution in double quotes, kin to finding 3): the same
  run fails 27 table rows of `stopsLiveScript` and both fixtures (3 new flagged lines; 1 new
  clean case, a temporary file removed with its errors redirected). `7d8d4cd30` reads the script as
  the shell does; the run passes and the live sweep stays green.
- `0e12bd080`, the fourth review's cases committed red on their own (its findings A to G): the
  same run fails 16 table rows of `stopsLiveScript` and the flagged fixture (2 new lines: a
  removal after a comment holding an apostrophe, and a handler). `7a0537c6f` parses the script as
  bash and reads handlers; the run passes and the live sweep stays green. The flagged marker of
  the comment case moved, in `7a0537c6f`, from the `rm` line to the task's module line, where the
  rule reports a task.

## Independent search

`CLAUDE/DBF/2026-12-16-probe-failure-permits-search.md`, committed as `f6be715f2` before any
rule existed. The plugin's `independent-searcher` agent could not be dispatched: the hooks
daemon's branch-pool guard refuses sub-agent dispatch while the open pool is over its cap
(R-BRANCH-WIP-CAP), and this remediation's own work branch put it there. The remediating session
made the search itself before writing the rule, and the file says so. That is a weaker
independence than the method intends; it is recorded under Toolchain and detector gaps.

Two techniques: a text search for every spelling of a failure test across `playbooks/` and
`tasks/` with each hit's context read (it found the candidates, but on its own missed the
originating instance, whose `or` sits on the next line of a folded scalar, until the context
read was added); and reading every hit's task, its probe and what it gates (it decided every
verdict, which the condition text cannot show). Instances the rule initially missed: none of
the search's findings, but the reconciliation below found parts of the class the first rule did
not check, and the rule was widened twice.

The conformance review found (finding 3) that these two techniques shared a blind spot: the
second read only what the first hit, and the first used the rule's own spelling list, so a
failure spelling or a destructive form outside that list was invisible to both. Under clause
3.1 they were one technique. A third technique started from the destructive side: every task
under `playbooks/` and `tasks/` that stops, removes, migrates, masks or makes something absent,
read for a `when:` with an `or`. The reviewer ran it and found no instance the rule misses
(`play-python.yml:167` is the excluded pipx removal). The widened rule of `464a232f9`, run over
the same tree through the entry point, agrees: no finding.

## Scope decision

Class sentence, unchanged: a task that stops, removes or resets live state, gated by a `when:`
that lets it run when a probe (a task run with `failed_when: false` or `ignore_errors`) failed,
as one alternative among others.

Parts of the sentence, and whether the rule detects each:

| Part                                                                | Detected | How shown                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| ------------------------------------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| stops, removes or resets live state: command/shell forms            | yes      | widened in `464a232f9` (red `7df37345b`); fixture: migrate, shell stop, docker rm, rm -rf and rm -f, podman restart, systemctl restart and mask, image and network rm, pkill, podman-compose down, virsh destroy; `stopsLiveCommand` table (engines, objects, kill forms, systemctl verbs and flags, virsh, lxc); since `4da3e89c4` (red `e3685ec6a`), `stopsLiveScript` table and fixture for halting on any line and through `sudo` with options, `find -delete`, `-exec rm`, `xargs rm`, and temporary-file `rm` clean |
| the same: module forms                                              | yes      | widened in `464a232f9`; fixture: systemd stopped and masked, podman_container, podman_volume, podman_image and podman_network absent, lxc_container stopped, virt destroyed, reboot, file absent                                                                                                                                                                                                                                                                                                                          |
| a probe: `failed_when: false`                                       | yes      | fixture probe `running`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| a probe: `ignore_errors`                                            | yes      | fixture probe `dockerps`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| a probe registered in another file                                  | yes      | widened in `dc0634c86`; `TestTheScanFindsAProbeRegisteredInAnotherFile`                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| lets it run when the probe failed: the spellings listed under Rule  | yes      | widened in `dc0634c86` and `464a232f9` (red `7df37345b`); `TestProbeFailurePermitsKnowsAFailureTestFromOtherSides`, fixture. Not every spelling: an expression the list does not name is an in-class miss, below                                                                                                                                                                                                                                                                                                          |
| as one alternative: inline, folded scalar, list item, Jinja-wrapped | yes      | fixture                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| through an enclosing block's `when:`                                | yes      | fixture block case                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| through a fact derived from the failure                             | yes      | widened in `dc0634c86` and `08c4f0e69`; `TestProbeFailurePermitsFollowsAFactDerivedFromTheFailure`, fixture                                                                                                                                                                                                                                                                                                                                                                                                               |

Parts the rule does not check, handled as in-class misses:

- **A failure carried through more than one hop** (a fact derived from a failure fact, a
  failure stored by `register` of a later task, a `vars:` expression). The class part is
  "lets it run when a probe failed"; one `set_fact` hop is covered, and the search found no
  deeper chain. Building a general data-flow over Jinja is the next wider rule here. It is left
  unbuilt because no instance exists today, which section 4 makes the owner's decision; referred
  below.
- **A failure test the spelling list does not name** (`r.rc not in [0, 1]`, `r.rc in bad_codes`, a test through a variable): the same class part. The list covers the spellings
  Ansible's docs and this repository use; judging any other expression needs an evaluator of
  Jinja over a failed probe's values, the second next wider rule under Rule. No instance exists
  (the destructive-side search and the widened sweep found none); referred below.
- **A probe the scan cannot see** (a register set in a role or file outside `playbooks/` and
  `tasks/`): the gate's scope is the project's recorded scope, and the repository has no tasks
  elsewhere; nothing to refer.

Every finding of the search file:

| #   | Finding                                                      | Verdict                                                                                    |
| --- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------ |
| 1   | play-podman.yml migrate                                      | caught by the rule (`e86757693` red run)                                                   |
| 2   | play-unifi-controller.yml `always:` stop                     | caught by the rule (`e86757693` red run)                                                   |
| 3   | play-unifi-controller.yml:581 `podman compose up -d`         | outside: a start; on a running service it changes nothing, so a failed probe stops nothing |
| 4   | play-docker-overlay2-migration.yml:337 `fail`                | outside: a reaction to a known failure that stops the play                                 |
| 5   | play-qobuz.yml:411 instructions block                        | outside: it prints and re-checks; it changes no state                                      |
| 6   | play-python.yml:167 pipx `state: absent`                     | outside: a pinned install the next task reinstalls; no running work or data                |
| 7   | play-python.yml installs (177, 212, 229, 256, 273, 298, 313) | outside: constructive installs; a failed probe means "absent or broken", which they repair |
| 8   | play-claude-yolo.yml:1495 `fail`                             | outside: a reaction to a failed readback                                                   |
| 9   | play-speech-to-text.yml:802 `fail`                           | outside: a reaction to a failed readback                                                   |

Each "outside" sentence was confirmed by reading the gated task in full during the search (the
search file's table names what each does). The clause relied on, 3.3 Part B: "If the excluded
code **does not carry the [Hazard]**, the exclusion is precision and is required by clause 3.1's
upper bound."

The widenings rely on clause 3.1: "If an independent search finds [Instances] the [Rule] missed,
the [Class] was drawn too narrowly and the [Rule] MUST be widened until it catches them." No
finding of the search was missed; each widening came from a part of the class sentence the first
rule did not check, which the runbook treats the same way.

What each technique found that the other could not have checked: the text search reached every
file and spelling, which reading alone could not cover; reading decided whether each gated step
destroys live state, which the condition text does not show.

## Sweep and count

Scope: every YAML file git would publish under `playbooks/` and `tasks/`, the trees Ansible
loads (vault files under `environment/` are protected and carry no tasks); the gate's own scope,
recorded here as the project's decision. `qa-ansible.bash` reads every file in it, and a file it
cannot parse is a finding, not a skip. Count on the tree before any fix: 2 (`e86757693` red run).
No narrowing beyond the exclusions above.

## Fixes

Both instances examined individually; none received a change by pattern.

- **play-podman.yml (`546c2ab2b`)**: a failed `podman ps` now fails the play, naming its rc and
  stderr. The migrate runs only when the probe succeeded and listed nothing, or when
  `-e podman_migrate_unknown_state=true` opts in to running it as the repair for broken storage
  (default off). The comment calling the failure side deliberate is replaced.
- **play-unifi-controller.yml (`546c2ab2b`, `a606d8f84`)**: only "no such container" from
  `podman container inspect` now means MongoDB is not running; any other podman failure fails the
  play before anything starts. The `always:` stop is gated on a fact recorded after that check,
  from `stdout != 'true'` alone, so a podman error can no longer stop a MongoDB this play did not
  start.

No instance was satisfied by suppressing the rule or leaving the hazard in place.

## Decisions referred to the owner

- **The next wider rule, a failure carried through more than one hop, is not built.** Section 4:
  "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to name,
  where it was rejected because no [Instance] of it exists today rather than because the
  [Hazard] cannot arise there." Fixed: 2 of 2 known instances; remaining: 0. What stops it: a
  general data-flow over Jinja expressions, `vars:` and later registers is a parser of its own.
  What to try next: extend `failureFacts` to a fixed point over `set_fact` and `vars:`. The rule
  is merged at its present width with no known instance left.
- **The next wider rule, a failure test of any spelling, is not built.** The same section 4
  bullet: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to
  name, where it was rejected because no [Instance] of it exists today rather than because the
  [Hazard] cannot arise there." Fixed: 2 of 2 known instances; remaining: 0. The rule names the
  spellings listed under Rule (widened in `464a232f9` after the conformance review's finding 2).
  What stops it: an expression outside the list (`r.rc not in [0, 1]`, `r.rc in bad_codes`, a
  test through a variable) can be judged only by evaluating Jinja over the values a failed
  probe can hold. What to try next: evaluate each side of the `or` with the probe bound to a
  failed result (rc 1, failed true) and to a succeeded one, and report a side true only on the
  failed one.
- **The temporary-file exclusion rests on a name.** An `rm` whose every path is under `/tmp/` or
  `/var/tmp/`, or is a variable or Jinja expression named `tmp…`, is not reported (since
  `4da3e89c4`; a `..` segment is refused since `7d8d4cd30`). It stays in doubt for a variable: an
  unset or empty `$tmpdir` makes `rm -rf $tmpdir/` remove `/`. Section 4: "Where the
  [Practitioner] is not confident that code they are about to exclude is free of the [Hazard],
  that exclusion is a [Suppression] and belongs to the [Owner], whatever it is called." The
  bullet it falls under: "Suppressing an [Instance], or removing or disabling an existing [Rule]
  (clauses 3.4 and 3.5)." Fixed: no instance of the excluded form is gated on a failed probe;
  remaining: 0. What stops it: without the exclusion, every play's cleanup of its own scratch
  would be reported, the false positives the second review's finding A named. What to try next:
  trust a variable only when the same script assigns it from `mktemp` and runs under `set -u`.
- **The runner list is a list.** The command word is found after the runners the rule names
  (QA.md's section); a program not named that runs its arguments as a command (`unshare`,
  `prlimit`, `cgexec`, `capsh -- -c`, and the like) hides it. Section 4: "Leaving
  a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the
  reason is that the wider check is harder to build without [False positives] rather than that
  the [Hazard] is absent from what it would add. The [Instances] the search found are fixed
  regardless; what stays with the [Owner] is the [Class] left partly undefended." Fixed: every
  runner the reviews named is now named; remaining: none known in this repository. What stops
  it: treating every unknown command's first plain operand as a command word would report
  `cp`, `ln` and every other program whose operand is named `rm` or `reboot`. What to try next:
  a list of programs from the distribution's packages whose manual says they run a command.
- **A shell running a substituted script is not judged live (issue #667).** A shell fed its
  script by a pipe is live, but `bash <(curl …)`, `sh -c "$(curl …)"`, `. <(curl …)` and
  `curl … | python3 -` are not (the sixth review's finding 4). Section 4: "Leaving unbuilt the
  next wider [Rule] that clause 3.1 required the [Practitioner] to name, where it was rejected
  because no [Instance] of it exists today rather than because the [Hazard] cannot arise there."
  Fixed: no instance in `playbooks/` or `tasks/`; remaining: 0. What stops it: the review
  cap the coordinator set (a further round only for a live instance or a wrong result). What to
  try next: judge a shell whose script is a process substitution, or whose `-c` script is a
  command substitution, as live.
- **A tool's global options before its verb, and `kill --`, are missed (issue #668).**
  `podman --remote stop c`, `docker -H h stop c`, `kill -9 -- {{ pid }}` and a command word that
  is a Jinja expression (`{{ engine }} stop c`) are not reported, in every version of the rule
  (the sixth review's finding 5). The same section 4 bullet: "Leaving unbuilt the next wider
  [Rule] that clause 3.1 required the [Practitioner] to name, where it was rejected because no
  [Instance] of it exists today rather than because the [Hazard] cannot arise there." Fixed: no
  instance in `playbooks/` or `tasks/`; remaining: 0. What to try next: allow each tool's global
  options, with their values, between the tool and its verb.
- **An `argv:` given as one Jinja expression is read as empty (issue #669).** Fifteen command
  tasks give `argv:` as an expression built at run time; the rule cannot see what they run and
  judges them not live (the seventh review's finding B; F44's rule read no `argv` at all). The
  same section 4 bullet: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the
  [Practitioner] to name, where it was rejected because no [Instance] of it exists today rather
  than because the [Hazard] cannot arise there." Fixed: no instance known (three of the fifteen
  read, none a stop); remaining: twelve unread. What to try next: judge such an `argv:` as
  live, as a piped script is, so the gate side decides.

## Permanence

The rule is in the qa-ansible catalogue (`qa-ansible --help` lists it; the gate's pass line
counts 32 checks) and runs on every `qa-ansible.bash` run, which fails on any finding. Green
through the entry point: `./scripts/qa-ansible.bash` on the live tree reports no violation of the
32 checks. `./scripts/qa-changed.bash` passed every check it could run; `ansible-syntax` could not
run in this container, which holds no vault password file (exit 2, "could not run"). CI runs it.
CI (`.github/workflows/qa.yml`) runs `qa-changed.bash` in diff mode on a `ci/` branch and on a
protected branch's push, and `qa-all.bash` on the release flow; both run qa-ansible. Not changed.

## Toolchain and detector gaps

- The independent searcher could not be dispatched while the branch pool was over its cap
  (R-BRANCH-WIP-CAP refuses every sub-agent dispatch), so the search was the remediating
  session's own. The pool guard makes no exception for a method's required reviewer or searcher.
- The conformance reviewer was blocked the same way. It ran once the pool allowed, under the
  owner's standing approval to raise the cap for a moment to clear branches; the plugin's agent
  type was not loaded in that session, so it ran as a general agent with the plugin's role
  definition.
- The toolchain guides have no Ansible entry; the contract was filled from the project's gate.

## The original defect

Fixed in `546c2ab2b` as above. The reproduction is the rule's red run on `e86757693` (the
podman migrate reported at `play-podman.yml:93`) and its green run on the fixed tree. The defect
was reported as a behaviour (a migrate that stops every container on a failed probe), and no
runner-executed check pins that behaviour: no play-level test of `play-podman.yml` exists, and
the play cannot run in this container (Ansible runs on the host only). The static rule is the
only check, and it holds the condition, not the play's run.

## Conformance review

First review, of the work up to `1a41e583f`, in
`CLAUDE/DBF/2026-12-16-probe-failure-permits-review.md`: **not yet conforming**. It reproduced
the red run on `e86757693` (exactly the two findings), the green run on `1a41e583f` (no
violation of the 32 checks), the `dc0634c86` scans and the Go tests. Its findings, and what
resolved each:

| #   | Finding                                                                                  | Kind            | Resolved by                                                                                                                   |
| --- | ---------------------------------------------------------------------------------------- | --------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| 1   | destructive forms missed (image and network rm, pkill, compose down, mask, virsh, rm -f) | work            | `7df37345b` (red) and `464a232f9` (rule widened); Rule, Proof, Scope decision revised                                         |
| 2   | failure spellings missed (`rc == 1`, `default(1)`); "every failure spelling" overclaimed | work and report | `7df37345b` and `464a232f9`; the Scope decision row now claims only the listed spellings, the rest an in-class miss, referred |
| 3   | the search's two techniques shared the rule's spelling list                              | work            | a third, destructive-side technique (the reviewer's), recorded under Independent search; its result, no instance, stands      |
| 4   | the `default \| bool` widening has no red commit of its own; `dc0634c86` is green        | work, disclosed | accepted as recorded; Proof now gives the `--root` scan command that reproduces it                                            |
| 5   | clause 3.1 record silent on whether a check pins the behaviour                           | report          | The original defect now says none does, and why                                                                               |
| 6   | this section was Pending; the referral should carry the widths findings 1 and 2 name     | report          | this section; a second referral under Decisions referred to the owner                                                         |

The work changed after this review (`7df37345b`, `464a232f9`), so the reviewer was dispatched
again on the new final commit.

Second review, of the work up to `cc79e928b`, in
`CLAUDE/DBF/2026-12-16-probe-failure-permits-review-2.md`: **not yet conforming, narrowly**. It
reproduced the red run on `7df37345b` and the green on `cc79e928b`, and found every finding of
the first review resolved. Its own findings, and what resolved each:

| #   | Finding                                                                            | Kind   | Resolved by                                                                                           |
| --- | ---------------------------------------------------------------------------------- | ------ | ----------------------------------------------------------------------------------------------------- |
| A   | `\brm\s` wider than the hazard: temporary files, `git rm`, `dnf rm`, `rm` in prose | work   | `e3685ec6a` (red) and `4da3e89c4`: `rm` judged by command word and operand; the exclusion is recorded |
| B   | a reboot on a later line of a script, and `sudo -n reboot`, missed                 | work   | `e3685ec6a` and `4da3e89c4`: halting judged per simple command, after `sudo` and its options          |
| C   | Proof said 14 new flagged lines; the diff adds 13                                  | report | Proof now says 13                                                                                     |
| D   | this section promised a verdict below that was not there                           | report | this record                                                                                           |

The work changed after this review (`e3685ec6a`, `4da3e89c4`), so the reviewer was dispatched a
third time on the new final commit.

Third review, of the work up to `59e84ac8f`, in
`CLAUDE/DBF/2026-12-16-probe-failure-permits-review-3.md`: **not yet conforming, narrowly**: five
findings about the work, one about the report. Its findings, and what resolved each:

| #   | Finding                                                                                   | Kind   | Resolved by                                                                                                       |
| --- | ----------------------------------------------------------------------------------------- | ------ | ----------------------------------------------------------------------------------------------------------------- |
| 1   | `distrobox rm` no longer detected                                                         | work   | `d22716659` (red) and `7d8d4cd30`: distrobox and toolbox `rm`/`stop`/`kill` in `stopsLiveCommand`                 |
| 2   | the temporary-path test satisfied by `..` or by a variable merely named `tmp…`            | work   | `d22716659` and `7d8d4cd30`: a `..` segment refused; the naming convention referred to the owner                  |
| 3   | a script in quotes hidden: `bash -c`, `sh -c`, `trap`, `ssh`                              | work   | `d22716659`, `61e0f1144` and `7d8d4cd30`: the script a shell, trap, eval or ssh runs, and `"$(…)"`, judged nested |
| 4   | wrappers and path forms hide the command word                                             | work   | `d22716659` and `7d8d4cd30`: base name; runners with their options dropped                                        |
| 5   | redirections read as operands; `find -L`; a line continuation                             | work   | `d22716659` and `7d8d4cd30`: the lexer leaves redirections out and joins lines; find's leading options skipped    |
| 6   | report claims too strong: the exclusion called the play's own files; a drop not disclosed | report | Rule and Excluded now say it is a naming convention, list the stop side's 11 live reports, and name the change    |

The list of live reports this record gave was wrong; the fourth review's record below corrects
it.

The work changed after this review (`d22716659`, `61e0f1144`, `7d8d4cd30`), so the reviewer was
dispatched a fourth time on the new final commit.

Fourth review, of the work up to `1a5657a8a`, in
`CLAUDE/DBF/2026-12-16-probe-failure-permits-review-4.md`: **not yet conforming, narrowly**: six
findings about the work, two about the report. Its findings, and what resolved each:

| #   | Finding                                                                                 | Kind   | Resolved by                                                                                                      |
| --- | --------------------------------------------------------------------------------------- | ------ | ---------------------------------------------------------------------------------------------------------------- |
| A   | a quote in a comment, or a heredoc body, hides what follows or reads as commands        | work   | `0e12bd080` (red) and `7a0537c6f`: the hand lexer replaced by the bash parser; a heredoc a shell reads is judged |
| B   | an assignment whose value holds a `/` taken as the command word                         | work   | `0e12bd080` and `7a0537c6f`: an assignment is a valid name then `=`                                              |
| C   | `su -c`, `systemd-run`, `taskset`, `nsenter`, `watch`, `flock -c`, `find -exec /bin/rm` | both   | `0e12bd080` and `7a0537c6f`: each added; the list's bound stated under Rule and referred                         |
| D   | an operand that is a substitution counted as no operand                                 | work   | `0e12bd080` and `7a0537c6f`: a substitution operand is a word, not temporary                                     |
| E   | a Jinja block tag on the same line hides the command                                    | work   | `0e12bd080` and `7a0537c6f`: a statement tag is a line break                                                     |
| F   | `command -v reboot` reported                                                            | work   | `0e12bd080` and `7a0537c6f`: `command -v`/`-V` runs nothing                                                      |
| G   | the count of 11 live reports wrong: 9 seen, 2 in handlers the rule never read           | report | `0e12bd080` and `7a0537c6f` widen the rule to handlers (a handler gated on a failed probe carries the hazard)    |
| H   | "read as the shell reads it" claimed more than the lexer did                            | report | Rule now names the parser and its bounds                                                                         |

Every command or shell task the stop side reports in `playbooks/` and `tasks/` at `7a0537c6f`,
listed by running the rule's own `ruleTasks` and `stopsLive` over the tree, none of them gated
on a failed probe:

- the `rm` of a download in `play-qobuz.yml` (lines 47 and 134), and of a `mktemp -d` directory
  in `play-markless.yml:38` (a scratch name not `tmp…`, so judged live);
- the stop of `play-unifi-controller.yml:718` (the original defect's, gated since its fix on the
  probe's stdout alone);
- `docker stop` and two `systemctl --user stop` in `play-docker-overlay2-migration.yml`;
- `distrobox rm` in `play-claude-yolo.yml:1742`;
- `podman system migrate` in `play-podman.yml:108` (the issue's other instance);
- the handlers: the `pkill` of `play-speech-to-text.yml:1022`, and the `systemctl restart` of
  `play-virtualbox-windows.yml:64`.

All 11 are what each says. A first run of the parser version also reported 15 probes and
listings. They came from parsing an argv list as a script, and from cutting `{{ '{{' }}` short.
Both are fixed in `7a0537c6f`, with a table row and a clean fixture case.

The work changed after this review (`0e12bd080`, `7a0537c6f`), so the reviewer was dispatched a
fifth time on the new final commit.

Fifth review, of the work up to `1a5e7d9c0`, in
`CLAUDE/DBF/2026-12-16-probe-failure-permits-review-5.md`: **not yet conforming, narrowly**:
findings A to H of the fourth review resolved and its count of 11 confirmed; four new findings
about the work (two of them also about the report), one about the report. None has an instance
on the real tree. Its findings, and what resolved each:

| #   | Finding                                                                                           | Kind   | Resolved by                                                                                            |
| --- | ------------------------------------------------------------------------------------------------- | ------ | ------------------------------------------------------------------------------------------------------ |
| 1   | a Jinja block tag in the middle of a command cuts it, hiding its operands                         | work   | `35c955c58` (red) and `801b8802b`: a statement or comment tag is a space                               |
| 2   | `${tmp%/*}`, `${tmpdir:-/}` and `/tmp/{a,../etc}` trusted as temporary                            | work   | `35c955c58` and `801b8802b`: a modifier (but a temporary default) or a brace list is no temporary path |
| 3   | a script piped to a shell, a here-string, `ssh` stdin, `sudo -nu root`, `find -exec sh -c`        | both   | `35c955c58` and `801b8802b`: each judged; a shell fed by a pipe is live; Rule and QA.md say so         |
| 4   | tool verbs matched on the raw text: a comment, quoted string or heredoc written to a file reports | both   | `35c955c58` and `801b8802b`: the verbs matched per simple command, anchored at the command word        |
| 5   | the count of scripts the parser rejects not recorded                                              | report | Rule and QA.md: none of 187 in `playbooks/` and `tasks/`                                               |

A command named by a variable (`cmd=reboot; $cmd`) is left to the runner-list referral: its
command word is not known until the script runs.

Every command or shell task the stop side reports in `playbooks/` and `tasks/` at `801b8802b`,
listed the same way, none gated on a failed probe: the 11 above, and three installers piped into
a shell, whose script the rule cannot see: `play-nvm-install.yml:29` (nvm), `play-python.yml:344`
(pyenv) and `play-rust-dev.yml:113` (cargo-binstall).

The work changed after this review (`35c955c58`, `801b8802b`), so the reviewer was dispatched a
sixth time on the new final commit.

Sixth review, of the work up to `a839fed28`, in
`CLAUDE/DBF/2026-12-16-probe-failure-permits-review-6.md`: **not yet conforming, narrowly**:
the fifth review's findings resolved and the count of 14 confirmed; five findings about the work,
one about the report. The coordinator capped the rounds here: a further round only for a live
instance or a wrong result. Findings 1 to 3 are wrong results (1 and 2 were brought in by
`801b8802b`'s anchoring, and the rule on F44 still catches them), so they are fixed; 4 and 5 have
no live instance and are referred above, each with its issue. Its findings, and what resolved
each:

| #   | Finding                                                                       | Kind   | Resolved by                                                                                           |
| --- | ----------------------------------------------------------------------------- | ------ | ----------------------------------------------------------------------------------------------------- |
| 1   | `xargs` and `find -exec` of a stop verb missed                                | work   | `435903e66` (red) and `afce95722`: the command after either judged by the tool verbs too              |
| 2   | `pkexec`, `runuser`, `flatpak-spawn --host` hide a verb the old match saw     | work   | `435903e66` and `afce95722`: each a runner                                                            |
| 3   | `{J}` makes `{{ tmp_dir.path }}/{{ item }}` live                              | both   | `435903e66` and `afce95722`: only a brace list or range (`{a,b}`, `{1..3}`) is refused, not any brace |
| 4   | a shell running a substituted script not judged live                          | work   | referred to the owner above; issue #667                                                               |
| 5   | a tool's global options before its verb, and `kill --`, missed (pre-existing) | work   | referred to the owner above; issue #668                                                               |
| 6   | the count of 187 not reproducible; the list of 14 pointed at the wrong review | report | Rule: the count and what it counts; Excluded: both records named                                      |

At `afce95722` the stop side still reports the same 14 command or shell tasks in `playbooks/` and
`tasks/`, none gated on a failed probe; the live sweep is clean. The work changed after this
review (`435903e66`, `afce95722`), so the reviewer was dispatched a seventh time, on that change
only: whether findings 1 to 3 are resolved and the change brings in no wrong result.

Seventh review, of the work up to `23a5cdc15`, in
`CLAUDE/DBF/2026-12-16-probe-failure-permits-review-7.md`: **conforming for landing under the
coordinator's cap**. The sixth review's findings 1 to 3 are resolved, and `afce95722` drops
nothing that `801b8802b` caught. The live list is the same 14, handlers included. The section 4
quotation of the two new referrals is verbatim, and the counts 202 and 196 are right. Its
findings, and what resolved each:

| #   | Finding                                                                            | Kind | Resolved by                                                                     |
| --- | ---------------------------------------------------------------------------------- | ---- | ------------------------------------------------------------------------------- |
| A   | `runuser -l u -c '…'` and `runuser u -c '…'` missed; F44's rule catches them       | work | `4f4b03a1c` (red) and `6a793530f`: runuser without `-u` is judged as `su`       |
| B   | an `argv:` given as one Jinja expression is read as empty (15 tasks, pre-existing) | work | a gap with no known live instance: issue #669                                   |
| C   | `xargs rm` of a temporary path is reported                                         | work | wider than the hazard, costs nothing while the gate side is not met; left as is |

Finding A was a wrong result, so it is fixed. That fix (`4f4b03a1c`, `6a793530f`) is 14 lines, red
then green, with tests, lint, the live sweep and the Go gate passing, and the same 14 live
tasks. Under the coordinator's cap, which ended the rounds at the seventh, it is not reviewed
again. That departure from section 7 (the report issuing on a review of every work commit it
describes) is the owner's to accept or overrule.
