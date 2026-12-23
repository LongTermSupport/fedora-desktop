# Correctness review: effd39184..337c39ac5 (Plan 00282 triage fixes, meta-deploy prune)

Review only; nothing edited or committed. Checked by reading, and by running the new test
three ways plus journalctl 257 / jq 1.7 probes in the container (no Ansible).

## 1. HIGH: the journal question fails on any host with no v1 unit in its journal

`probe-state.bash:63-64`. `journalctl -u 'agent-bus*'` with a glob that matches no unit in the
journal exits 1 with `Failed to add filter for units: No data available` (ENODATA). journalctl
returns this so that it does not show every entry. Reproduced: `journalctl -D <empty> -u 'agent-bus*' -o json` gives exit 1. Under the new `set -o pipefail` that exit is the pipeline's
exit, so the question fails and the probe exits 1. The old command failed the same way, so this
is pre-existing. It still breaks Task 0.1's acceptance ("runs on a host with no v1"), and the
same happens on a v1 host whose v1 entries have all rotated out. A clean host would be reported
as "a probe could not be answered".
Fix: list the unit names first, e.g. `journalctl -F _SYSTEMD_UNIT; journalctl -F UNIT`, filtered
with awk for `^agent-bus`. If none match, print "no v1 unit in the journal" and exit 0.
Otherwise pass each name to `-u`. Or treat exactly that ENODATA message as a zero count. Add a
stub case to the test that does this.

## 2. MEDIUM: meta-deploy prune drops entries their own descriptions say to keep

`CLAUDE/Plan/meta-deploy.list:53` (the removed lines).

- `00276-lightning-local-build`: its description said "keep this entry until a run installs".
  The 00276 JOURNAL (b94b89) and PLAN Task 2.1 admit nobody knows whether the run installed
  58b90b7e or deferred it ("built <commit>; installs on the next run", which also counts as a
  pass). The entry was removed against its own rule. Fix: keep it queued until
  `flatpak info --user ...//lts-local` confirms the install. A re-run that is already installed
  passes and does nothing.
- `00276-lightning-local-build/look.bash`: PLAN 00276 Task 2.4 (still open, lines 241-243)
  depends on "the meta-deploy run of look.bash" after the owner sets `lightning_look_from`. With
  no key set, a pass changes nothing, so this pass was not that run. The description also said to
  keep the entry when a team is "skipped: open". Fix: keep it, or reword Task 2.4 so that
  setting the key also means queueing look.bash again.
- The other removed play entries match "passed 11 of 12". The container has no
  `_meta-deploy` capture to confirm this.

## 3. MEDIUM: probe-usage's questions-keys query now fails when no team had a questions room

`probe-usage.bash:75-76`. The export writes `events-<purpose>.jsonl` only for the rooms a team
has (`record.go:117`; the export test's record has only main and reports). If no record holds
`events-questions.jsonl`, the glob stays literal, `cat` fails, and with the new pipefail the
question exits 1. The real answer was "no questions". Fix: `shopt -s nullglob`, an explicit
"no events-questions.jsonl in any record" answer when the array is empty, then `cat` the array.
`*/*/` also counts every stamped export of a team, so a team exported twice is counted twice.
That is pre-existing and low; restrict to the newest stamp per team.

## 4. LOW: per-unit counts put pid1's messages under init.scope

`probe-state.bash:64`. `-u X` also matches entries systemd itself writes about X: Started,
Finished, timer triggers and failures, which carry `UNIT=X` and `_SYSTEMD_UNIT=init.scope`.
Grouping by `._SYSTEMD_UNIT` therefore files every v1 timer's and service's lifecycle lines under
`init.scope`. Timer units only ever show up there. Fix: `(.UNIT // .OBJECT_SYSTEMD_UNIT // .COREDUMP_UNIT // ._SYSTEMD_UNIT // "(no unit)")`.
Coverage gap, pre-existing: v1 also installed user units (`agent-bus-lightning-watch.service`,
`agent-bus-lightning-capped@.service`). Neither `systemctl` question (no `--user`) nor `-u` (no
`--user-unit`) sees them.

## 5. LOW: the test breaks when run as `bash test-probe-state.bash`

`test-probe-state.bash:9`. `here="${BASH_SOURCE[0]%/*}"` leaves the bare file name when there is
no slash, so the probe path becomes `test-probe-state.bash/probe-state.bash`. Confirmed: every
check fails with exit 126. `./test-probe-state.bash` and running it from the parent directory both
pass. Fix: `here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"`.

## 6. LOW: the test misses the host paths that matter

`test-probe-state.bash:37-63`. The `journalctl` stub ignores its arguments and always prints
entries, so the no-match exit 1 (finding 1) is never tested. The `find` stub exits 0 for any
argument list without `sudoers.d`. It ignores `-maxdepth`/`-name`, and a start directory that is
missing or a symlink (`/usr/local/sbin` on bin/sbin-merged Fedora) is never modelled. Under
default `-P`, find does not descend a symlinked start point. That is harmless here because
/usr/local/bin is searched anyway, but nothing tests it. probe-usage.bash's pipefail change has
no test at all. Red-on-old-code holds for the ls/sudo, WARN-cause and raw-journal checks.

## 7. NIT: stale comment

`triage.bash:8` still lists `ls` among the legs' commands; the legs now use `find` under sudo.

## Checked, no defect

jq `tonumber / 1000000 | strftime("%Y-%m-%d")` gives UTC days, and the test's epochs map to
2025-11-20 and 2025-11-21. The quoting inside the `bash -c` double-quoted strings is correct.
`sort | uniq -c` on empty input exits 0. `journalctl _COMM=sudo` with no entries exits 0.
match-all.awk exits 0 on no match. A real `sudo -n` uses secure_path, so the stubs only take
effect in the test. Every `find` start directory exists on Fedora (filesystem and sudo packages).
`${out:0:400}` with folded newlines is correct.

Public-repo check: the plan text, journals and meta-deploy description say "a laptop", "four v1
teams", "one v2 team" and commit ids. None of it identifies an install.

## Resolution (added by the implementing seat)

- HIGH, journal on a host with no v1 unit: fixed. `journal-counts.bash` takes the agent-bus
  units from `journalctl -F _SYSTEMD_UNIT` and answers "no system unit named agent-bus\* has
  ever logged" when there are none; tested (`STUB_NO_V1`).
- MEDIUM, the pruned 00276 entry: put back until a run says it installed.
- MEDIUM, the questions file absent: fixed; the export is read through
  `find -mindepth 3 -maxdepth 3 -name ... -exec cat {} +`, which is exit 0 with nothing found.
- LOW, init.scope: fixed; systemd's lines about a unit count under its `UNIT`. User units stay
  out of scope, as before (v1's units are system units).
- LOW, the test: runs under `bash` and `./`; covers no-v1, init.scope and probe-usage's
  pipefail; `find -H` follows a symlinked start point such as /usr/local/sbin.
- NIT: fixed.
