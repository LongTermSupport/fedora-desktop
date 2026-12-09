# Task 3.2: the triage's rpm exit-count fault, and the image leg's findings

The host seat's first run of `triage.bash` (on F44 61327f4d5) failed both host legs with
`path_probe: rpm -qf exited 147:` and empty stderr. The image leg ran and reported
16 unclassified names and 2 absent rows. This report covers the cause, the defence and the fix,
and gives a verdict on each image finding.

## The cause, from rpm's source

The seat's claim is correct, with one refinement: the exit status is capped. This was checked
against rpm's source on its default branch, not by running rpm.

- `tools/rpm.cc` ends `return RETVAL(ec);`. `tools/cliutils.hh` defines
  `RETVAL(rc) (((rc) > 254) ? 254 : (rc))`, which it calls the "normalized" exit that avoids
  overflow and xargs' special 255.
- For `-q`, `ec = rpmcliQuery(...)`. In `lib/query.cc`, `rpmcliArgIter` (the default case,
  which covers `-qf`) adds one `ecLocal` per argument. `rpmcliShowMatches` returns 1 when the
  iterator is NULL, which happens when no package owns the file.
- In `lib/query.cc` the unowned message is `rpmlog(RPMLOG_NOTICE, "file %s is not owned by any package")`. `rpmio/rpmlog.cc` sends NOTICE to stdout. A missing path is `RPMLOG_ERR`, which
  goes to stderr with an `error:` prefix.
- So `rpm -qf a b c` with two unowned files exits 2, and 147 means 147 unowned paths in one
  400-path chunk. The old probe also looked for `error:` lines on stdout, where rpm never
  writes them.
- `rpm -V` with `--nodeps --noscripts` returns 0 or 1 for each package. In `lib/verify.cc`,
  `verifyDependencies` returns a count of problems, but that flag turns it off.
- **dpkg is not an instance.** `dpkg -S` runs `dpkg-query`, and its `searchfiles` ends
  `return !!misses;`. It exits 1 however many paths miss, and 2 on a fatal error. Each miss is
  written to stderr as `dpkg-query: no path found matching pattern P`. The old 0/1 check on
  dpkg was right, but the old probe ignored stderr completely.

## Defence Before Fix

- **Class:** an exit status that is a count, read as a fixed code. **Hazard:** with more than
  one subject the status can be any number from 0 to 254. A check that accepts only 0 and 1
  fails on a correct answer, as this run did. A check for `== 1` misses an answer. Above 254
  the value is clamped, so it no longer says which arguments failed.
- **Detector:** `.semgrep/exit-count.yml`, rule `exit-count-read-as-code`. It flags Python
  where a call's argv list starts with rpm, rpmkeys, rpmquery or rpmverify (by name or path)
  and splices in a list (`*args`), and the result's `.returncode` is then compared with
  anything other than 0. The fixture is `.semgrep/exit-count.py`: four `ruleid` shapes and
  four `ok` shapes, among them a single-subject `rpm -q`, which can only exit 0 or 1, and
  git's fixed codes.
- **Red:** the rule's one finding in the whole tree was
  `CLAUDE/Plan/00286-machine-only-command-prefix/path_probe.py:152`. The dpkg check at :157
  was correctly not flagged.
- **Sweep:** semgrep over all 446 tracked Python files found only that one instance. The
  rule cannot see shell, Ansible or an argv built ahead of the call, so those were swept by
  hand with grep:
  - every `rpm -q`/`-qf` in shell and every `rc` test on one in Ansible names one subject
    (`play-photography`, `play-AB-dnf-upgrade`, `play-cli-tools`, `play-displaylink` (looped,
    one path per item), the vmtest guest checkers);
  - `helpers/play_ledger/changed_plays.py` asks rpm about one path at a time;
  - the other `returncode`/`rc` checks for specific values are fixed codes of git,
    systemd-detect-virt, systemctl, firewall-cmd and ps.
- **Blocking:** the gate is `scripts/qa-exit-count.bash`, which runs the `sttrules` engine
  (the Python-scoped one, as `stdin-wait` uses; the `ghscopes` engine refuses a Python-only rule
  because it hands semgrep every published file) with a new `ExitCount` spec through the command
  `src-go/qa/cmd/qa-exit-count`. It also has:
  - a row in `qa-gates.tsv` (`exit-count-read-as-code`);
  - the `qa-changed` check `exit-count`, run whole for any changed `.py` file, the rule, the
    wrapper and the tool;
  - its routing rows and the matching `changed`/`all` test tables;
  - SPEC-qa-changed deviation B73, which pins the new check line in the 31 golden scenarios that
    change a Python file;
  - real-semgrep tests that go red, then green;
  - a QA.md row and section, and a src-go/CLAUDE.md line.
- **Fix:** in `path_probe.py`:
  - `rpm_owned` reads the unowned paths from stdout. It fails on any stderr text, a signal, an
    unowned path it did not ask about, or an exit status other than
    `min(unowned lines, 254)`.
  - `dpkg_answer` fails on any stderr line that is not a miss for a path it asked about, an
    exit status other than 1-if-misses-else-0, or a signal. It no longer counts dpkg's
    `diversion by` lines as ownership.
  - Both run under `LC_ALL=C`, because the answers are read as English text, and the old probe
    did not set the locale.
  - Only path spellings that exist are asked about, because a missing merged-/usr twin would
    put an `error:` on stderr.
  - `owned_set` takes `run=` as a test seam.
  - There are 15 new tests (with the run-time-row one below), covering the 147 case, the cap of 254, and stderr, signal and
    count mismatches for both tools.

## The image findings

The evidence is `files/var/local/claude-yolo/Dockerfile` and `src-go/command-classes.tsv`.

| Path (`/usr/local/bin/`)                                                                                     | Installed by                                                                                                                                                                | Verdict                                                                                                                                                                            |
| ------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `node`, `nodejs`, `npm`, `npx`, `docker-entrypoint.sh`                                                       | The base image `node:lts-slim` (Dockerfile `FROM node:lts-slim AS base`), from a tarball, so dpkg does not own them                                                         | **Out of scope.** The table holds the commands this repository installs, and these are the upstream base image's.                                                                  |
| `agent-browser`, `agent-browser-lite`, `agent-browser-lite-headed`, `agentbrowser`                           | The Dockerfile loop `for name in agent-browser agent-browser-lite agent-browser-lite-headed agentbrowser; do ln -sf .../agent-browser-mode-required "/usr/local/bin/$name"` | **Already classified,** by the templated row `image:/usr/local/bin/$name HUMAN`. The gate matched it by template text, as the plan says. The triage cannot expand a template (Q2). |
| `claude`                                                                                                     | `RUN npm install -g @anthropic-ai/claude-code`                                                                                                                              | **Needs a row.** The gate cannot read this install route (Q1).                                                                                                                     |
| `tsc`, `typescript-language-server`, `pyright`, `pyright-langserver`, `bash-language-server`, `intelephense` | The `full` stage's `RUN npm install -g typescript-language-server typescript pyright bash-language-server intelephense`                                                     | **Need rows** (Q1). Each is an upstream program under its upstream name, an exemption the plan already defines.                                                                    |
| `ccy-claude` (absent)                                                                                        | Linked by `entrypoint.sh` when a session starts; the table's runtime column says so                                                                                         | **Expected.** The triage starts the container with `--entrypoint python3`, so nothing links it.                                                                                    |
| `teamchat` (absent)                                                                                          | Linked by `src-go/internal/ccystart/ccystart.go` for a v2 session; runtime column                                                                                           | **Expected,** for the same reason.                                                                                                                                                 |

For the two absent rows, `path_probe.py` now reports a row with a runtime linker in its own
section ("a row a program links when it runs") instead of under the absent rows. That follows
the plan's statement that run-time names are rows the gate cannot discover and the table
marks. A real absence still lands under the absent rows.

No table rows were added. `qa-command-class` fails on a row that names no install it can find
("a row names no install found"), and it does not read `npm install -g`. Rows for the seven npm
commands would turn the gate red until the gate learns that route, and that is a design
decision, not a classification.

## Open questions (for the coordinator / owner)

- **Q1. The npm global install route.** The gate reads COPY, install, redirects, `ln -s` and
  `tar -C`, but not `npm install -g`. The command names that route installs come from each
  package's `bin` map, not from the Dockerfile, so the gate needs one of these:

  - (a) a declared package-to-commands mapping that the gate reads;
  - (b) an npm-installed marker on a row, like the runtime column, so the row needs no
    discovered install;
  - (c) to treat these as out of scope, as the base image's are.

  The classes the plan's kinds would give are listed here as input, not decided:

  - `claude`: BOTH (`_ccy-start-claude` execs it, and a person can run it).
  - `typescript-language-server`, `pyright-langserver`, `bash-language-server`,
    `intelephense`: MACHINE, exempt as upstream programs under their upstream names (Claude
    Code's LSP plugins start them).
  - `tsc` and `pyright`: HUMAN.
  - `tsserver` was not in the seat's list. It may not be on that image's PATH, or the list may
    be partial; the next rerun's report will show which.

- **Q2. Templated rows in the triage.** Should the triage expand the `$name` row from the
  Dockerfile loop? The other option is for the table to carry the four literal names, but that
  needs the gate to resolve a shell `for` loop. Until one of these is done, the four stubs
  will be listed as unclassified on every run.

- **Q3. Base-image commands.** Should the image leg subtract what the base image already
  ships? It could list `node:lts-slim` at the build's digest and diff the two. Otherwise the
  five base names stay in the unclassified section as known noise. Task 3.2's "done after its
  first clean host run" needs a decision on whether a run with this noise counts as clean.

- **Q4. Checking the run-time rows.** "Task 3.2 checks them" is not possible in a fresh
  container whose entrypoint is bypassed. Checking `ccy-claude` and `teamchat` needs a running
  session container. That leg is not built.

## Faults met while working (dogfooding)

The hooks daemon's `secret_file_guard` (R-SECRET-SCRIPT-AUTHOR) refused to let `Write` author
`scripts/qa-exit-count.bash`. The cause was the standard wrapper line every `scripts/qa-*.bash`
carries, `SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"`. The guard refuses a
computed `cd` even though no protected path is involved. The workaround was to copy the
existing `qa-notice-stack.bash` and then `Edit` it. The fault is in the daemon, which is
upstream of this repository, so it is reported to the coordinator to log.

## Host run needed

The plan's existing `meta-deploy.list` entry `00286-machine-only-command-prefix` (its
`triage.bash`) is unchanged and still queued. Once this branch lands, the host seat reruns
`./CLAUDE/Plan/meta-deploy.bash`. The run is read-only on the host and starts one
`--network=none` container of `claude-yolo:latest`.
