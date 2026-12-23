<!-- The defence-before-fix:independent-searcher agent's report, committed verbatim but for one
change: the checkout path on the "Checkout:" line is replaced by <checkout> (public repository). -->

# Search report: helper files with a `__main__` block that import `helpers.*` by absolute name (issue #708)

Destination: `CLAUDE/DBF/2026-12-23-helper-path-run-search.md`, to be committed verbatim by the coordinator.

I have no Write tool, so this is the full report. Checkout: `<checkout>`, branch `fix-708-helper-path-run`.

## 0. Independence and exclusions

- The dispatch did not contain the rule or its pattern. I searched from the class description alone.
- I did not open `.semgrep/` or `src-go/qa/rules/`, and I ran no detector or linter.
- I did not read `environment/` or host_vars. `environment/localhost/host_vars/localhost.yml.dist` appeared in one grep result (a `-m helpers.agent_bus.declare` mention in a comment, line 283). I used only that line.
- I read `helpers/CLAUDE.md` because the harness attached it. It describes the `-m` form with `chdir:` to the repository root and says helpers are namespace packages with no `__init__.py`.
- Hits under `src-go/**/testdata` and `src-go/**/*_test.go` were mentioned in my greps, not read. They are Go test fixtures and tests that mention helper paths. They are not Python callers.
- `CLAUDE/Plan/**` was read for callers only. Historical plan reports and journals were not audited line by line.
- A few of the greps also hit `.semgrep/*.yml`, `.gitleaks.toml` and `src-go/qa/rules/walkopen.go`. I treated those as mentions only and did not open them.

## 1. Files under `helpers/` with a `__main__` block

62 files have a `__main__` block, by text search (`grep -rl`, counted with `wc -l`). Of the 62, 50 have a module-level `from helpers.…` import and 12 have none.

- None of the 62 uses a relative import (`from . import`, `from .x import`). A grep for `^\s*from +\.+` over all of `helpers/` returned nothing.
- There is no `__init__.py` anywhere under `helpers/`, no `__main__.py`, no `.pth`, no `sitecustomize`. The repository's only `__init__.py` files are `tests/helpers/__init__.py` and `tests/helpers/play_python_pipx/__init__.py`.
- None of the 62 guards a path run. No `sys.path` edit, no `__package__` check, no friendly message. The only `sys.path` use under `helpers/` is `qa_environment/unittest_counts.py:150`, which inserts a test folder. It is not a repository-root guard.
- No file imports `helpers` only inside a function. The function-level `helpers` imports are in `pingbus/statusline.py:338,366,399,477`, which has no `__main__` block. Those lines are not instances, but they are not guarded either.

### 1a. Class instances: `__main__` block plus a module-level `helpers.*` import (50 files)

A run by path fails with `ModuleNotFoundError: No module named 'helpers'` in all of them. I did not run them. The failure follows from `sys.path[0]` being the script's directory when run by path. The file:line is the `__main__` line, then the first `helpers` import.

| #   | File                                                           | `__main__` line | First `helpers` import |
| --- | -------------------------------------------------------------- | --------------- | ---------------------- |
| 1   | `helpers/play_ledger/changed_plays.py` (the reported instance) | 732             | 89                     |
| 2   | `helpers/agent_bus/config_restart.py`                          | 69              | 24                     |
| 3   | `helpers/agents_slice/cli.py`                                  | 45              | 17                     |
| 4   | `helpers/agent_bus/cli.py`                                     | 455             | 31                     |
| 5   | `helpers/agent_bus_lxc/members.py`                             | 1773            | 81                     |
| 6   | `helpers/gnome/check_panel_contract.py`                        | 312             | 42                     |
| 7   | `helpers/unifi/inform_host.py`                                 | 81              | 19                     |
| 8   | `helpers/vmtest/lab_networks.py`                               | 108             | 25                     |
| 9   | `helpers/agent_bus/timer_state.py`                             | 62              | 20                     |
| 10  | `helpers/github_signing/cli.py`                                | 364             | 45                     |
| 11  | `helpers/displaylink_recovery/run_recovery.py`                 | 444             | 31                     |
| 12  | `helpers/ccy_failover_inputs/cli.py`                           | 61              | 24                     |
| 13  | `helpers/containerwatch/cli.py`                                | 1131            | 40                     |
| 14  | `helpers/host_health/probe.py`                                 | 208             | 30                     |
| 15  | `helpers/host_health/play_runner.py`                           | 159             | 35                     |
| 16  | `helpers/github_scopes/cli.py`                                 | 97              | 29                     |
| 17  | `helpers/agent_bus/element.py`                                 | 590             | 56                     |
| 18  | `helpers/github443/cli.py`                                     | 249             | 31                     |
| 19  | `helpers/host_health/login_message.py`                         | 489             | 58                     |
| 20  | `helpers/gnome/verify_extension.py`                            | 160             | 28                     |
| 21  | `helpers/host_health/login_report.py`                          | 636             | 40                     |
| 22  | `helpers/gnome/check_extension_compat.py`                      | 124             | 31                     |
| 23  | `helpers/gnome/apply_enabled_extensions.py`                    | 210             | 54                     |
| 24  | `helpers/suspend_wakeup/cli.py`                                | 104             | 29                     |
| 25  | `helpers/unifi/apply_network.py`                               | 103             | 34                     |
| 26  | `helpers/play_ledger/check_freshness.py`                       | 401             | 30                     |
| 27  | `helpers/vmtest/bridge_run.py`                                 | 428             | 41                     |
| 28  | `helpers/qa_environment/unittest_counts.py`                    | 179             | 70                     |
| 29  | `helpers/ssh_passphrase/cli.py`                                | 93              | 28                     |
| 30  | `helpers/self_update/cycle.py`                                 | 1042            | 64                     |
| 31  | `helpers/self_update/become_file.py`                           | 59              | 25                     |
| 32  | `helpers/pyenv/install_pyenv_versions.py`                      | 129             | 29                     |
| 33  | `helpers/self_update/signers.py`                               | 109             | 26                     |
| 34  | `helpers/self_update/update.py`                                | 642             | 82                     |
| 35  | `helpers/vmtest/freshness_gate.py`                             | 192             | 28                     |
| 36  | `helpers/vmtest/bridge_heartbeat.py`                           | 85              | 24                     |
| 37  | `helpers/unifi/upgrade_firmware.py`                            | 150             | 30                     |
| 38  | `helpers/vmtest/retention.py`                                  | 116             | 30                     |
| 39  | `helpers/vmtest/judge_run.py`                                  | 148             | 31                     |
| 40  | `helpers/version_pins/check_pins.py`                           | 565             | 38                     |
| 41  | `helpers/vmtest/render_kickstart.py`                           | 72              | 19                     |
| 42  | `helpers/vmtest/refresh.py`                                    | 133             | 39                     |
| 43  | `helpers/vmtest/probe_upstream.py`                             | 191             | 38                     |
| 44  | `helpers/vmtest/bridge_watcher.py`                             | 270             | 40                     |
| 45  | `helpers/vmtest/validate_manifest.py`                          | 119             | 31                     |
| 46  | `helpers/agent_bus/declare.py`                                 | 1988            | 155                    |
| 47  | `helpers/vmtest/write_base_record.py`                          | 123             | 24                     |
| 48  | `helpers/pingbus/cli.py`                                       | 3475            | 45                     |
| 49  | `helpers/vmtest/verify_response.py`                            | 80              | 26                     |
| 50  | `helpers/vmtest/request.py`                                    | 231             | 41                     |

Confidence: confident for all 50. The shape is identical to the reported instance.

Docstrings that already name the working form (`python3 -m helpers.x.y`) are not guards. The failure on a path run is still a bare `ModuleNotFoundError`. I did not check every one of the 50. Examples are `play_runner.py:22`, `probe.py:16`, `login_report.py:24`, `check_freshness.py:17`, `lock.py:39`, `check_pins.py:22`, `signers.py:3`, `become_file.py:3`, `become_file.py:52`, `unifi/*:12,20,26` and `vmtest/*` (the docstrings read by text search).

Two notes:

- `agent_bus/config_restart.py:50`, `agent_bus/element.py:565`, `github_scopes/cli.py:66`, `github_signing/cli.py:335` and `pingbus/bundle.py:160` set `argparse` `prog="python3 -m helpers…"`. That only names the working form in `--help`. It does not catch the import failure.
- `helpers/pingbus/cli.py:776` builds a `sys.path.insert(0, …)` inside a generated one-liner string. This is a subprocess `-c` snippet, not a guard on `cli.py` itself.

### 1b. `__main__` block with no `helpers` import (12 files): a path run works

I read the import lists of all 12. Imports are stdlib only. These are near-instances and are not defects:

- `helpers/pingbus/bundle.py:176`
- `helpers/play_lock/lock.py:325`
- `helpers/element_ca/nss.py:304`
- `helpers/dconf/staleness.py:128`
- `helpers/agent_bus/bridge.py:103`
- `helpers/rpm_keys/subkeys.py:325`
- `helpers/vmtest/serial_console.py:153`
- `helpers/self_update/affected_plays.py:1195`
- `helpers/qa_environment/verdicts.py:308`
- `helpers/qa_environment/textual_bindings.py:243`
- `helpers/ssh_agent_filter/ssh_agent_filter.py:344`
- `helpers/version_pins/manifest.py:240`

One of them is run by path today. `tasks/element-team-ca.yml:79-81` runs `python3 -I {{ root_dir }}/helpers/element_ca/nss.py place …`. It works because `nss.py` is stdlib only. It would break the moment it gained a `helpers.*` import.

Fragility note: `bridge.py:103` is a stdlib-only `__main__` file that other modules (`declare.py:155`) import as `helpers.agent_bus.bridge`. A path run works today.

## 2. Callers that run a helper

### 2a. By `-m` (the working form), from the root or with `PYTHONPATH`

Production and gate callers, found by text search:

- `run.bash:1942,1948,1953` (`play_lock.lock`), `run.bash:2132,2176` (`changed_plays`), `run.bash:2827,2844,2998` (`github_scopes.cli`) and `run.bash:3090` (`github443.cli`, after `cd`)
- `run.bash:1937` states the requirement: "Must run from the checkout root"
- `scripts/vmtest-request.bash:25`, `scripts/check-pinned-versions.bash:106`, `scripts/qa-gates.tsv:158,159`
- `playbooks/imports/play-github-cli-multi.yml:594,1384`
- `playbooks/imports/optional/hardware-specific/play-displaylink.yml:378` (the unit `ExecStart`)
- `files/etc/systemd/system/displaylink-dock-recovery.service:9`
- `files/home/.config/systemd/user/host-health-collect.service.j2:23`, `host-health.service.j2:23`
- `files/home/.local/bin/fedora-desktop-health.j2:145,168` and `files/home/bashrc-includes/host-health-report.bash.j2:48` (both use `PYTHONPATH=… python3 -P -m`)
- `files/home/.local/bin/container-watch:21` and `files/usr/local/bin/github-ssh-443:25` (both set `PYTHONPATH=/usr/local/lib/ccy-helpers`)
- `files/home/.local/bin/_vmtest-bridge-watcher:33`
- `files/usr/local/sbin/fedora-desktop-self-update:158`, `files/usr/local/sbin/agent-bus-install:396`
- `src-go/internal/vmtest/lab.go:314-326` (sets `PYTHONPATH`)
- `scripts/test-*.bash` callers: `test-agent-bus-install.bash:339`, `test-ccy-ssh-handling.bash:665`, `test-run-bash-ssh-agent-start.bash:48`, `test-self-update-cycle.bash:213,700-964`
- `CLAUDE/GnomeShell.md:342`

I also saw `src-go/qa/changed/suites.go:292` ("python3 -m runs for a .py file"), `src-go/qa/helpertests`, `scripts/qa-helper-tests.bash` (named in `helpers/CLAUDE.md`) and `helpers/self_update/affected_plays.py:169` (a regex for `python3 [flags] -m helpers.<pkg>[.<module>]`). I read these only as mentions of `-m` runs.

Docs and plan scripts: many `python3 -m helpers.…` mentions in `helpers/*` docstrings and in `CLAUDE/Plan/**/*.bash` (see §6).

### 2b. By path (python3 on a path under `helpers/`)

Text search found exactly one live path run of a helper file:

- `tasks/element-team-ca.yml:79-81`: `helpers/element_ca/nss.py`. It has no `helpers` import, so it works. It is not an instance.

The same search also matched four non-runs:

- `files/home/.local/bin/fedora-desktop-health.j2:106` and `files/home/bashrc-includes/host-health-report.bash.j2:32` test that `login_message.py` is readable (`[ ! -r … ]`). They do not run it.
- `files/usr/local/sbin/agent-bus-install:476` is an existence check of `helpers/pingbus/bundle.py`.
- `scripts/test-*.bash` and `scripts/test-run-bash-*.bash` copy `helpers/play_lock/lock.py` into a test checkout for `-m` use.

Deploy-by-copy (not a run):

- `playbooks/imports/optional/hardware-specific/play-displaylink.yml:333-343` copies `recovery.py` and `run_recovery.py` under `/usr/local/lib/displaylink-recovery/helpers/displaylink_recovery/`, to be run as `-m`.
- `playbooks/imports/optional/common/play-vm-test-lab.yml:194-195` copies `stdin_text.py` into `/usr/local/lib/ccy-helpers/helpers/stdin_text/`.
- `files/etc/systemd/system/displaylink-dock-recovery.service:3` has `Documentation=file:///usr/local/lib/displaylink-recovery/helpers/displaylink_recovery/run_recovery.py`. This is a Documentation URL, not an `ExecStart`.

I found no path run of any of the 50 failing files in playbooks, tasks, scripts, `run.bash`, systemd units, hooks or Go code. The failing form is a latent defect, not a live caller. This rests on the greps in §6 (`python`-prefixed lines containing `helpers/`, `./helpers/`, `sh|bash helpers/`, `runpy`, subprocess calls). Path runs built from a variable could slip past a text search. I found none by reading the callers above.

### 2c. Path run documented in prose (not a helper)

- `tests/helpers/pyenv/test_resolver.py:7` documents `python3 tests/helpers/pyenv/test_resolver.py`. It works because of the `sys.path.insert` at line 20 (see §3).
- `CLAUDE/Plan/00109-…/subagent-reports/260915-qa-reviewer-00109-ledger-opus-5.md:94` and `…/00211-…/261022-room-id-dbf-report.md:71` record `python3 tests/helpers/…/test_*.py` runs.

## 3. Same shape outside `helpers/`

### 3a. `tests/` (shape: `__main__` block plus `helpers.*` import)

`tests/` has about 196 files with `__main__` blocks (counted from the listing). The sample I read, `tests/helpers/pyenv/test_resolver.py:20`, inserts the repository root on `sys.path` before importing `helpers`. `helpers/CLAUDE.md` sets that as the convention. `grep -L "sys.path|__file__"` over `tests/` found 10 files with neither.

Five of the 10 have both a `from helpers.…` import and a `__main__` block, with no guard:

- `tests/helpers/containerwatch/test_restartpolicy.py:22` (main 174)
- `tests/helpers/dconf/test_staleness.py:21` (main 165)
- `tests/helpers/containerwatch/test_crashloop.py:23` (main 587)
- `tests/helpers/containerwatch/test_cpu_sampler.py:24` (main 120)
- `tests/helpers/containerwatch/test_containment.py:18` (main 426)

A run by path of any of these fails the same way (bare `ModuleNotFoundError`). Each is run by `qa-helper-tests` by module name, so none is a live caller. The `unittest` form (`python3 -m unittest tests.helpers…`) works from the root. Confidence: confident on shape. Whether it counts as the class (the rule says "under `helpers/`") is the coordinator's call.

The other 5 files from that `grep -L` are not instances. Reasons:

- `tests/clip_scan/test_clip_scan.py`, `tests/fixtures/hidden-bindings/fixture.py`, `tests/helpers/pingbus/fake_gh.py`, `tests/helpers/pingbus/fake_admin_api.py` and `tests/helpers/play_python_pipx/__init__.py` have no `helpers` import, or no `__main__` block, or both. I did not read each.

I did not audit the other ~190 test files for a `__file__`-based guard that is wrong. They carry `sys.path` or `__file__` text. Reading would be needed to confirm each guard is sufficient.

### 3b. Plan folders (`CLAUDE/Plan/**`, shape: `__main__` plus `helpers` import)

- `CLAUDE/Plan/00211-agent-bus-reports-and-questions-rooms/spike_probe.py:40-41` has module-level `from helpers.agent_bus import admin` and `from helpers.pingbus import protocol, syncer`, no `sys.path` edit, and `__main__` at 314. Fails on path run. Confident.
- `CLAUDE/Plan/00201-ccy-teams-many-teams-per-session-descriptions-and-a-picker/consent_check.py:198` imports `helpers.pingbus.matrix_clients` inside a function, after `sys.path.insert(0, str(_checkout_root()))` at line 197. `__main__` at 247. This is guarded and is not an instance (a near-instance in shape).
- `CLAUDE/Plan/00161-agent-team-bus-matrix/test_acceptance_check.py:99,110,415` has function-level `helpers` imports. It has a `__main__` block. I did not check for a guard. Unsure.

### 3c. Other roots

- `callback_plugins/play_ledger.py:38-42` imports `helpers.play_ledger…` at module level, but guards it with `sys.path.insert(0, _REPO_ROOT)`. It has no `__main__` block (an Ansible plugin). It is not an instance. It is a working precedent in the repository for the guard form.
- `.claude/ccy/claude-supervise.py`, `files/usr/local/bin/_fd-manage-kernel-versions.py`, `files/home/.local/lib/clean-paste/register-shortcut.py`, `scripts/config_merge.py` and the other Plan-folder Python with a `__main__` block do not import `helpers` or `tests`. Not instances.

## 4. What makes some path runs work today

Nothing in the tracked tree makes a path run of the 50 work:

- No `sitecustomize`, `usercustomize`, `.pth`, `pyproject.toml`, `setup.py` or `conftest.py` at the repository root. (The one `conftest.py` is `tests/clip_scan/conftest.py`.)
- No wrapper script sets `PYTHONPATH` for a path run of a `helpers/*.py` file. Every `PYTHONPATH` setting I found precedes a `-m` run (§2a).
- The `-m` forms work because the working directory is the repository root. Three callers set it by `cd`/`chdir`. Others set `PYTHONPATH` to the checkout or to `/usr/local/lib/ccy-helpers`.
- A caller that sets `PYTHONPATH` is `helpers/host_health/login_message.py:463` (comment) and `helpers/vmtest/bridge_watcher.py:142-143` (passes `PYTHONPATH` through).
- `helpers/play_ledger/plugin_support.py:24-34` documents the same hazard: `python3 -m helpers.…` "is a ModuleNotFoundError from anywhere but the repo root". Its `CLEAR_COMMAND` now prefixes `cd <checkout> &&`. So the repository has already met this failure for the `-m` form run from the wrong directory. That is a different failure from a path run. It is a cousin and could be mentioned in the report.

I could not check the machine's own environment (a user `PYTHONPATH` or a system `.pth` in site-packages). Tracked files cannot show it.

## 5. Count summary

| Group                                                                   | Count                                        | Confidence                                           |
| ----------------------------------------------------------------------- | -------------------------------------------- | ---------------------------------------------------- |
| `helpers/` files with `__main__`                                        | 62                                           | n/a                                                  |
| of those, class instances (module-level `helpers.*` import, no guard)   | 50                                           | confident                                            |
| of those, stdlib-only (path run works)                                  | 12                                           | confident                                            |
| relative-import cases under `helpers/`                                  | 0                                            | confident                                            |
| `helpers/` files with a path-run guard                                  | 0                                            | confident                                            |
| live path-run callers of a failing file                                 | 0                                            | confident (text search plus reading callers)         |
| live path-run callers of a working file                                 | 1 (`tasks/element-team-ca.yml:81`, `nss.py`) | confident                                            |
| `tests/` files with `__main__` plus an unguarded `helpers` import       | 5                                            | confident on shape, class membership for coordinator |
| Plan-folder files with the same shape, unguarded                        | 1 (`spike_probe.py`)                         | confident                                            |
| Plan-folder files with the shape, guarded                               | 1 (`consent_check.py`)                       | confident                                            |
| Plan-folder file with the shape, not checked                            | 1 (`test_acceptance_check.py`)               | unsure                                               |
| non-`helpers/` modules importing `helpers` with a guard (no `__main__`) | 1 (`callback_plugins/play_ledger.py`)        | confident                                            |

## 6. Searches run and forms looked for

Forms I expected before searching:

- `from helpers.x import …`, `import helpers.x`, `from helpers import x`
- relative `from . import` and `from .x import`
- imports inside a function
- `if __name__ == "__main__":` in single and double quotes
- `__package__` checks, `sys.path` edits, `runpy`, `importlib` loaders
- `python3 helpers/x/y.py`, `./helpers/x/y.py`, `sh|bash helpers/…`, `python3 -m helpers.…`
- `PYTHONPATH` and `.pth`/`sitecustomize` environment help
- subprocess calls built from variables

Searches (text, all with `grep -rn` or `grep -rl`/`-rL`/`-c`):

01. `__name__ == "__main__"` over `helpers/*.py` (62). Repeated over `tests/` and the rest of the tree (outside `helpers/`, `.git`, `node_modules`, `.semgrep`).
02. `^\s*(from|import) +helpers\b` over `helpers/` (column-0 and indented). The `-l` variant gave the 50 versus 12 split.
03. `^\s*from +\.+` over `helpers/` (relative imports, none).
04. `sys\.path|__package__|ModuleNotFoundError|PYTHONPATH|importlib|runpy|__spec__` over `helpers/`.
05. `find` for `__init__.py`, `__main__.py`, `*.pth`, `sitecustomize*`, `conftest.py`, `setup.py`, `pyproject.toml`.
06. `helpers/[A-Za-z0-9_/]+\.py` across the tree, excluding `.md`, Plan, tests, testdata, `.semgrep` (comments, deploys, tests). Repeated on `.bash`/`.sh`/`.py`/`.yml` under Plan.
07. `python3?[...] +[^ ]*helpers/….py` (path run, tree-wide, markdown and Plan included, `.git` excluded).
08. `python3? … -m +helpers` and `PYTHONPATH` (the `-m` callers).
09. `\./helpers/`, `sh|bash helpers/`, `runpy`, `run_path`, `subprocess.*helpers/`, `"helpers"` (path-built runs).
10. `(from|import) +(helpers|tests)\b` over non-`helpers/`, non-`tests/` Python.
11. `grep -rLE "sys\.path|__file__" tests` (tests without a guard), then a per-file check of those with a `helpers` import.
12. Reads: `tasks/element-team-ca.yml`, `helpers/play_ledger/plugin_support.py`, `helpers/play_ledger/changed_plays.py` (imports, `main`), `helpers/version_pins/check_pins.py` (ModuleNotFoundError mention), `tests/helpers/dconf/test_staleness.py`, `helpers/CLAUDE.md`, and the imports of the 12 stdlib-only files.

Gaps:

- I did not chase `-m` callers through every Plan acceptance include or every `CLAUDE/**/*.md` page (hundreds of mentions). They show `-m`, not path runs.
- I did not read the `src-go/**` call sites beyond `lab.go:314-326`. Text search of Go for `python3 … helpers/….py` found only comments.
- GitHub Actions workflows under `.github/` were not searched separately. A tree-wide grep for path runs covered them only if they match the patterns above.

## 7. What text search found that reading could not have checked

- The census of all 62 `__main__` files and the 50/12 split by import. Reading all of `helpers/` for it would not have been feasible.
- Absence results: zero relative imports, zero `__init__.py` under `helpers/`, zero `sys.path`/`__package__` guards, zero `.pth`/`sitecustomize` in the tracked tree. Text search is the only way to establish those across the tree.
- Every caller line using `-m helpers…` (about 20 production sites) and the absence of any path caller of a failing file.
- The set of tests lacking a guard (`grep -L`).
- The unusual spellings I did not expect, found because the greps were broad: `-P`, `-E`, `-B`, `-s` flags before `-m`, `env PYTHONPATH=… python3 -m`, `exec python3 …`.

## 8. What reading found that text search could not

- `tasks/element-team-ca.yml` runs `nss.py` by path. It is a live path run of a helper. I judged it safe only by reading `nss.py`'s imports (stdlib only). A search for "path runs" cannot say whether the target imports `helpers`.
- Which `__main__` files are safe: reading the import lists of the 12 stdlib-only files.
- That `callback_plugins/play_ledger.py` and `CLAUDE/Plan/.../consent_check.py` do have a guard, and that the guard sits on a nearby line (`sys.path.insert` at 197 and 38-40). A grep for `helpers` imports alone matches them as instances.
- That `plugin_support.py:24-34` records an earlier, related failure (a `-m` run from the wrong directory) and the fix (a `cd` prefix). That is the nearest precedent and an alternative form of the same hazard.
- That the `argparse` `prog="python3 -m helpers…"` strings and the docstring "Run it:" lines name the working form but do not catch the failure.
- That the hits for `helpers/…/x.py` in `fedora-desktop-health.j2:106`, `host-health-report.bash.j2:32` and `agent-bus-install:476` are readability or existence checks, not runs, and that `play-displaylink.yml:333-343` and `play-vm-test-lab.yml:194` are file deploys whose runs are `-m`.
- That `tests/helpers/pyenv/test_resolver.py` documents a path run and makes it work with its own `sys.path.insert`, which is the repository's existing guarded form for tests (`helpers/CLAUDE.md` tells authors to do this).
