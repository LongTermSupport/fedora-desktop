# Independent search: negative verdict from partial evidence (issue #711)

Searcher: independent-searcher (Defence Before Fix, SPEC clause 3.1). The detector's rule and
configuration directories (`.semgrep/`, `src-go/qa/rules/`) were not opened, and no detector or
linter was run. The dispatch prompt held no rule or pattern, only the class and hazard.

## Class as searched

A status, verdict, message or branch decision that asserts a negative fact about the system
("not run", "never", "absent", "not installed", "not running", "missing", "up to date", "did not
run") when the check behind it looked at only part of the evidence. A route the check cannot see,
or a probe that failed for another reason, then reads as evidence of absence. The hazard is that
a reader or a later task takes the label as fact and acts on it: deploys, skips, stops, chowns,
leaves something unremoved.

Widening found while searching: the commonest form outside play_ledger is **a probe whose every
failure is read as the negative answer** (`failed_when: false` on `rpm -q`, `podman container inspect`, `systemctl is-active`; Go `LookPath` with any error; `pgrep`/`lsmod`/`rpm -qa | grep`
failing). In those cases "the tool could not say" becomes "it is not there". Issue #640 fixed one
such case in play-unifi-controller.yml, and the same pattern is still present elsewhere (#11, #12).

## Forms looked for (written before searching)

- Python/Go state constants and labels: `never`, `absent`, `missing`, `not installed`, `not run`,
  `unchanged`, `clean`, `up to date`, `in sync`, `gone`, `stale`, `dead`, `orphan`
- "no record / no file found / not on PATH" mapped to "did not happen / not installed"
- `except FileNotFoundError` / `OSError` -> None/False/"absent"
- `rpm -q`, `systemctl is-*`, `podman inspect|exists`, `pgrep`, `modinfo`, `lsmod`, `command -v`
  probes with `failed_when: false`, `--quiet`, `2>/dev/null`, `|| echo NONE` sentinels
- Go `exec.LookPath` errors not narrowed to `exec.ErrNotFound`
- docstrings and comments that state the negative as a settled fact

## Instances

Tech: T = text search, R = reading code a match pointed at.

| #   | File:line                                                                           | Form                                                                                                                                                                                                                                                                                                     | Tech | Confidence                                         |
| --- | ----------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---- | -------------------------------------------------- |
| 1   | helpers/play_ledger/changed_plays.py:28-29, 50-56, 91-101, 483-485, 646-648         | NEVER ("not run") from ledger records plus resolvable copy/template `dest:` files only. Package installs, services and in-place edits are not seen. A packages-only play goes to UNJUDGED, but a play that also deploys files lands on NEVER (the reported defect)                                       | T+R  | confident                                          |
| 1b  | helpers/play_ledger/changed_plays.py:303-307, 314, 532-533                          | `package_state` UNKNOWN (rpm could not answer; non-root cannot read the digest) and PRISTINE files are dropped from the evidence, so "rpm could not tell" also ends in NEVER                                                                                                                             | R    | confident                                          |
| 1c  | helpers/play_ledger/changed_plays.py:255-268, 520-521                               | Templated `dest:` (`{{ item }}`, directory vars) are dropped as "no evidence". A play counts as NEVER when its few literal dests are missing, even if its templated ones are present                                                                                                                     | R    | confident                                          |
| 2   | helpers/play_ledger/check_freshness.py:205-213                                      | Health-report sentence for NEVER: "... shows that it ran here, so it is not run"                                                                                                                                                                                                                         | T    | confident (a second place #1 is reported)          |
| 3   | run.bash:2143, 2154, 2210                                                           | `--changed` warning and `--rerun` menu show NEVER plays as "not run" / "none of its files shows it ran here"                                                                                                                                                                                             | R    | confident (a third place #1 is reported)           |
| 4   | helpers/play_ledger/ledger.py:251-254; helpers/host_health/login_report.py:347-350  | Docstrings state "a play with no record has never been run here" as settled (Task 1.3). helpers/play_ledger/store.py:31-35 says no consumer reads the genesis `at` that could tell that apart from "ran before the ledger"                                                                               | T    | confident (stated fact; it causes harm through #5) |
| 5   | helpers/version_pins/check_pins.py:311-317, 364-367, 404-405                        | `ran_here` = ledger record only. With no record, a pin's ABSENT verdict is dropped and a DKMS pin is counted not applicable. A play run before the ledger, or not through run.bash, has no record, so a vanished install goes unreported                                                                 | R    | confident                                          |
| 6   | helpers/version_pins/check_pins.py:47-51, 490-506 (compare.py:89)                   | `NotInstalled` is raised whenever the binary is not on PATH; `_command_version` then returns None, which becomes ABSENT "pinned X, nothing installed". The check runs at login, and helpers/host_health/probe_results.py:56-62 itself notes that a user unit's PATH is narrower than an operator's shell | R    | confident                                          |
| 6b  | helpers/version_pins/check_pins.py:160, 505                                         | `.strip() or None`: empty version output from `rpm -q --queryformat` or `--version` also becomes ABSENT                                                                                                                                                                                                  | R    | unsure                                             |
| 7   | helpers/version_pins/check_pins.py:333-352                                          | `no_dkms_subsystem` reads a PATH miss (`NotInstalled`) as "no DKMS subsystem" and drops the pin from the population (also requires `registry.present is False`)                                                                                                                                          | R    | unsure                                             |
| 8   | src-go/internal/nvidiastatus/report.go:28-29, 493-496; sections.go:50-56, 255-268   | Verdict "NVIDIA DRIVER NOT INSTALLED" rests on `rpm -q akmod-nvidia` alone. A driver loaded from another package (prebuilt kmod, another repository's naming) without a working nvidia-smi gets this verdict                                                                                             | R    | confident on wording; unsure how often it happens  |
| 9   | src-go/internal/nvidiastatus/sections.go:280-281; report.go:190-191                 | `modinfo nvidia` saying "not found" (running kernel's module tree only) becomes "Not found (module not built yet)" and the "building" verdict                                                                                                                                                            | R    | unsure                                             |
| 10  | playbooks/imports/optional/hardware-specific/play-nvidia.yml:422-428, 461-474       | `modinfo` at one path (`extra/nvidia/`), with any failure becoming `NONE`. The display then says "Built on disk: NONE" and "UPGRADE — REBOOT ... to NONE"                                                                                                                                                | T    | confident (report only)                            |
| 11  | playbooks/imports/optional/common/play-unifi-firmware.yml:42-48, 55-56, 73, 158-163 | Any `podman container inspect` failure is read as "not running"; the `always:` block then runs `podman compose down` on a controller that may have been running. The same defect was fixed for MongoDB in play-unifi-controller.yml:575-595 (issue #640)                                                 | T+R  | confident                                          |
| 12  | playbooks/imports/optional/common/play-unifi-controller.yml:147-163                 | MongoDB probe before the reclaim: any inspect failure means "not running", the assert passes, and a recursive chown of live data follows                                                                                                                                                                 | T    | confident                                          |
| 13  | playbooks/imports/optional/common/play-photography.yml:60-78                        | `rpm -q darktable`: "rc != 0 means not installed" for any failure, so a locally built `.ai` darktable is left unremoved                                                                                                                                                                                  | T    | confident                                          |
| 14  | playbooks/imports/optional/common/play-cloudflare-warp.yml:105-128                  | `rpm -q cloudflare-warp`: any failure counts as not installed, so the removal is skipped                                                                                                                                                                                                                 | T    | confident                                          |
| 15  | playbooks/imports/optional/common/play-cli-tools.yml:277-292                        | `rpm -q ncompress`: any failure counts as not installed, so the conflict preflight passes                                                                                                                                                                                                                | T    | confident (low impact)                             |
| 16  | playbooks/imports/optional/common/play-nordvpn-openvpn.yml:166-181                  | Any non-zero `systemctl is-active firewalld` means "no firewall running", so the OpenVPN rule is skipped                                                                                                                                                                                                 | T    | confident                                          |
| 17  | playbooks/imports/play-network-wait-tuning.yml:93-114                               | Any non-zero `systemctl is-failed` means "healthy", so `reset-failed` is skipped                                                                                                                                                                                                                         | T    | unsure (low impact)                                |
| 18  | src-go/internal/sysupdate/sysupdate.go:203-205                                      | Any `LookPath("flatpak")` error prints "flatpak not installed, skipping." and Flatpak updates are skipped                                                                                                                                                                                                | T    | confident                                          |
| 19  | src-go/internal/sysupdate/sysupdate.go:232-238                                      | Any non-zero exit of `sudo -u <user> bash -lc 'command -v X'` (a sudo or login-shell failure included) prints "X not installed for <user>, skipping."                                                                                                                                                    | R    | confident                                          |
| 20  | src-go/internal/convert/app.go:170-171                                              | Any LookPath error is reported as `notInstalled(engine)`                                                                                                                                                                                                                                                 | T    | unsure (it fails rather than skips)                |
| 21  | helpers/agent_bus/bridge.py:47-55, 81-83                                            | A missing `lxcbr0` is reported as "LXC not installed", and teams then admit only their declared `allow_from`. A bridge that is down (lxc-net stopped, early boot) is not the same as LXC being absent                                                                                                    | T+R  | confident on wording; moderate hazard              |
| 22  | helpers/agent_bus/checkout.py:496-505                                               | Any non-zero `ip addr show dev <bus>` becomes "<bus> is absent"                                                                                                                                                                                                                                          | T    | unsure (error path anyway)                         |
| 23  | helpers/vmtest/verdict.py:262-270                                                   | A malformed heartbeat document becomes state `absent`, "treating the bridge as not installed"; a missing one becomes "not installed or never ran"                                                                                                                                                        | T    | confident (malformed case)                         |
| 24  | files/var/local/claude-yolo/lib/docker-health.bash:56-62                            | "Zombie" (no terminal attached) means no `pgrep -f "<engine> run.*--name..."` match. A container attached another way (`start -a`, compose, another argv spelling), or a pgrep error, reads as detached and is offered for stopping in the TUI                                                           | R    | unsure-to-confident (a human confirms)             |
| 25  | scripts/check-displaylink-status.sh:76-80, 86-88, 122-128                           | A failing `rpm -qa \| grep` gives "Not installed"; driver source is looked for in `/usr/src` only; a failing `lsmod` gives "evdi not loaded"                                                                                                                                                             | T+R  | confident (report)                                 |
| 26  | files/var/local/docker-in-lxc:216-219                                               | Any `systemctl is-active lxc` failure gives "LXC service is not running"                                                                                                                                                                                                                                 | T    | unsure                                             |
| 27  | files/usr/local/sbin/agent-bus-install:871-874                                      | Team removal: a failing `is-enabled --quiet` is read as "not enabled", which can skip `disable --now`                                                                                                                                                                                                    | R    | unsure                                             |
| 28  | helpers/qa_environment/verdicts.py:206-209                                          | A stage whose lines were not recognised is rendered "(did not run)"; the unrecognised lines show up only in the coverage line                                                                                                                                                                            | T    | unsure                                             |
| 29  | scripts/check-pinned-versions.bash:137-148, 180-181                                 | "up-to-date" is judged against `releases/latest`, else `tags[0]`, and GitHub's tag order is not version order                                                                                                                                                                                            | T+R  | unsure                                             |
| 30  | helpers/play_ledger/fetch_clock.py:62-81                                            | An unreadable stamp (OSError) becomes "has never successfully reached the remote"                                                                                                                                                                                                                        | T    | unsure (it errs toward raising a finding)          |
| 31  | helpers/agent_bus/health.py:247-249                                                 | A missing health record becomes "the health check has never run"                                                                                                                                                                                                                                         | T    | unsure (the record loader was not traced)          |

## Examined and judged not instances (counter-examples)

These are the class done right. They mark the boundary a rule should leave alone:

- helpers/host_health/probe_results.py (the `missing` flag is worded for what `exec` established)
- helpers/play_ledger/ledger_presence.py (an OSError gives "unchecked", not "empty")
- src-go/qa/deployeddrift/run.go:484-514 (an absent deployed path is counted as "not installed on this host", which is accurate for that path)
- play-AB-dnf-upgrade.yml:130-148 (asserts the exact not-installed shape)
- play-claude-yolo.yml:1757 (`rc not in [0, 1]`)
- play-unifi-controller.yml:575-595 (issue #640 fix)
- tasks/nvidia-boot-image.yml:75 (the NONE sentinel is refused by an assert)
- tasks/podman-store-busy-guard.yml
- src-go/internal/open/\*, wsi/prepare.go onPath, chatclientinfo, tmuxccy/gone.go, containerimages/stale.go
- helpers/rpm_keys/subkeys.py
- helpers/play_ledger/health_refresh.py (systemd `LoadState=not-found`)
- files/var/local/docker-in-lxc lsmod branch

## What each technique found that the other could not have checked

- **Text search only** (literal phrasings; the claim is in a string or a FAIL-FAST-OK comment):
  #2, #10, #12-#18, #20, #22, #23, #26, #28, #30, #31. The probe-failure forms in YAML (#11-#17)
  surfaced only by searching the annotation text ("means not installed", "missing container is
  the not running answer"). No reading path led to those playbooks.
- **Reading only** (no negative word at the site; the claim is made through control flow or a
  dropped evidence path): #1b, #1c (UNKNOWN/PRISTINE and templated dests silently leave the
  evidence), #3 (run.bash consumers), #5 and #7 (`ran_here` returns a bool that suppresses a
  finding, with no message), #6 (PATH miss -> None -> ABSENT across three functions), #8 and #9
  (the verdict enum is chosen from one rpm name), #19, #24, #27. A text search for negative
  phrases cannot see a negative that is never spelled out at the decision point.
- **Both:** #1, #11, #21, #25, #29.

## Searches run

01. Read issue #711 and helpers/play_ledger/changed_plays.py in full.
02. grep of `never|unjudged|STATE_NEVER|not run` over helpers/play_ledger, run.bash, scripts,
    files/home/.local/bin; then read ledger.py, store.py, check_freshness.py, fetch_clock.py,
    ledger_presence.py, health_refresh.py.
03. grep of quoted literals matching `not installed|not deployed|never ran|never run|never been| not run here|is absent|are absent|not present|up to date|in sync|no drift|nothing changed| not enabled|not configured` over helpers, src-go/cmd, src-go/internal, scripts, files,
    playbooks, run.bash (\*.py, \*.go, \*.bash, \*.sh, \*.yml).
04. Read each hit that drives a verdict: check_pins.py, login_report.py, agent_bus/health.py,
    qa_environment/verdicts.py, vmtest/verdict.py, gnome/verify_extension.py, probe_results.py,
    nvidiastatus/*, chatclientinfo, open/*, wsi/prepare.go, sysupdate.go, deployeddrift/run.go.
05. grep of `FAIL-FAST-OK.*(not installed|absent|missing|not present|never|not found|not running| not exist)` over playbooks, tasks, files; read play-nvidia, unifi-firmware, unifi-controller,
    photography, fast-file-manager.
06. grep of probes (`container inspect|exists`, `is-active|is-enabled|is-failed`, `pgrep`,
    `rpm -q`, `command -v`, `which`) next to `failed_when: false|rc` in playbooks and tasks; read
    each.
07. grep of bash probes with `--quiet`, `>/dev/null`, `pgrep -q`, `rpm -q --quiet` over scripts,
    files, run.bash; read agent-bus-install, docker-health.bash, docker-in-lxc, rdt,
    check-displaylink-status.sh.
08. Listed status/check/diagnostic tools; read collect-diagnostics.bash and
    check-pinned-versions.bash.
09. grep of Go state constants named Never|Absent|Missing|NotInstalled|NotRun|Unchanged|Clean|
    UpToDate|InSync|NotFound|Unused|Orphan|Stale|Gone|Dead; read containerimages/stale.go,
    restore/verdict.go, tmuxccy/gone.go.
10. grep of Go `LookPath(` whose error branch is not narrowed by `exec.ErrNotFound`.
11. grep of Python/Go presence predicates (`def is_installed|has_|present|running|...`); read
    checkout.py, matrix_clients.py, rpm_keys/subkeys.py, bridge.py.
12. grep of shell sentinel fallbacks `|| echo NONE|NOT_|MISSING|none|0`; read the nvidia probes.
13. Consumer reading: run.bash's handling of NEVER/UNJUDGED, the GNOME panel's plays.js and
    health.js, status_document.py. This found nothing beyond #3, so it was the saturating pass.

Saturation: the last pass (13, reading the consumers of the play_ledger states and of the ledger's
"no record" answer) added no instance the earlier passes had missed. Passes 5-7, run before it,
were still adding instances.
