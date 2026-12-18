# Independent search: probe-failure-permits (issue #640)

Made before any rule for the class existed, by text search and by reading. The DBF skill's
`independent-searcher` agent could not be dispatched: the hooks daemon's branch-pool guard
refuses every sub-agent dispatch while the open pool is over its cap (R-BRANCH-WIP-CAP), and
opening this remediation's own work branch put it there. The search was made by the
remediating session instead, before the rule, and is recorded unchanged here.

## Class and hazard, as searched

A task whose `when:` lets it run when a registered probe failed, as one alternative among
others (a top-level `or` with a failure test on a register: `R.rc != 0`, `R.rc > 0`,
`R is failed`, `R.failed`, `R is not succeeded`, `not R is succeeded`), where the register is a
probe run with `failed_when: false` or `ignore_errors`. The hazard: a failed probe means the play
does not know the state, yet the condition treats it as a safe answer, so the gated step runs
exactly when the play knows least. That is harmful when the gated step stops, removes or resets
live state (running containers or services, data); originating instance
`playbooks/imports/play-podman.yml`, `podman system migrate` (which stops every rootless
container) gated on `podman ps` having failed or listed nothing.

## Technique 1: text search

Scope: every `*.yml`/`*.yaml` under `playbooks/` and `tasks/` (the trees Ansible loads; vault
files under `environment/` are protected and carry no tasks). Pattern for a failure test:
`rc *(!=|>) *0|is +failed|\.failed\b|is +not +succeeded|not +[a-z_]+ +is +succeeded`: 66
lines. Those with `or` on the same line were read; for the rest, each hit's surrounding five
lines were read for a multi-line (`>-`) disjunction, which a line search alone misses (the
originating instance is one).

## Technique 2: reading

Every hit's task was read in full, with the probe that registers its variable and what the
gated task does. `failed_when:` disjunctions (play-browsers 111/155, play-basic-configs 602,
play-qobuz 74, play-speech-to-text 611/627/645/671, play-teamchat 885, play-unifi-controller
178\) make a failure fail and are the opposite of the class; they were set aside.

## Findings (`when:` disjunctions with a failure test)

| #   | Where                                                        | Gated task                                                                 | Probe                                                              | Verdict                                                                                                                                                                                                       |
| --- | ------------------------------------------------------------ | -------------------------------------------------------------------------- | ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | play-podman.yml:94-97                                        | `podman system migrate` (stops every running rootless container)           | `podman ps --quiet`, `failed_when: false`                          | **in the class** (originating)                                                                                                                                                                                |
| 2   | optional/common/play-unifi-controller.yml:701 (in `always:`) | `podman stop unifi-mongodb` ("Stop UniFi MongoDB if This Play Started It") | `podman container inspect ... unifi-mongodb`, `failed_when: false` | **in the class**: an inspect that failed for any reason but a missing container (a podman error) is read as "this play started it", so a MongoDB already running is stopped                                   |
| 3   | optional/common/play-unifi-controller.yml:581                | `podman compose up -d mongodb`                                             | same probe                                                         | out: it starts a service; `up -d` on a running one changes nothing, so a failed probe costs nothing                                                                                                           |
| 4   | optional/experimental/play-docker-overlay2-migration.yml:337 | `ansible.builtin.fail`                                                     | two start results                                                  | out: a reaction to a known failure, both sides failure tests                                                                                                                                                  |
| 5   | optional/common/play-qobuz.yml:411                           | a block that prints setup instructions and re-checks                       | credentials probe                                                  | out: informational; changes nothing                                                                                                                                                                           |
| 6   | play-python.yml:167                                          | pipx `state: absent` of a QA tool not at its pin                           | `<tool> --version` loop, `failed_when: false`                      | out: the removed venv is a pinned, reproducible install the next task (177) reinstalls; a failed `--version` means the tool is unusable, the state the removal repairs; nothing live or unrecoverable is lost |
| 7   | play-python.yml:177, 212, 229, 256, 273, 298, 313            | installs and downloads at the pin                                          | version probes                                                     | out: constructive installs; the failed probe means "absent or broken", which an install repairs                                                                                                               |
| 8   | play-claude-yolo.yml:1495-1499                               | `ansible.builtin.fail` with a readback diagnosis                           | `systemctl --user` readbacks                                       | out: a reaction to a failed readback                                                                                                                                                                          |
| 9   | optional/common/play-speech-to-text.yml:802                  | `ansible.builtin.fail` with a readback diagnosis                           | `systemctl --user list-dependencies`                               | out: a reaction to a failed readback                                                                                                                                                                          |

Count: 2 instances in the class (1, 2); 7 groups out of it.

## What each technique found that the other could not

- The text search found the candidates; on its own it missed the originating instance, whose
  `or` sits on the next line of a folded scalar, until the context read was added.
- Reading decided every verdict: whether the gated step destroys live state (2) or merely
  installs, starts or reports (3-9) is not visible in the condition text.

## Consequence for the rule

A rule keyed on the condition alone would report the 13 constructive and diagnostic tasks
above, which carry no hazard. The rule must also judge the gated task: it reports a task that
stops, removes or resets live state (a command or shell running a stop, kill, rm, migrate,
reset, prune or down of podman, docker or systemctl, or a recursive rm; a systemd or service
task stopping or restarting a unit; a container module making a container absent or stopped;
a file task making a path absent). Package removals (pipx, dnf `state: absent`) are left out:
reinstallable, no live state.
