# Plan 00137 — the cycle's contract

This is the interface between the orchestrator (Tasks 3.3, 3.4 and 4.1) and the IaC that
deploys it (Tasks 0.3, 2.2, 4.2 and 4.6). Both sides build against this file. A change to
it is a change to both sides.

## Names and paths

| Thing           | Where                                                                                                                  | Owner / mode                    |
| --------------- | ---------------------------------------------------------------------------------------------------------------------- | ------------------------------- |
| Entry point     | `/usr/local/sbin/fedora-desktop-self-update` (source: `files/usr/local/sbin/`)                                         | root:root 0700                  |
| Config          | `/etc/fedora-desktop/self-update.conf`, `KEY=value`, read with `read`, never sourced                                   | root:root 0600                  |
| Become password | `/etc/fedora-desktop/self-update.become`, the password's one home (asked for, or host_vars once; Task 6.2)             | root:root 0600                  |
| Vault password  | `/etc/fedora-desktop/self-update.vault` (copied from the checkout the play runs from)                                  | root:root 0600                  |
| Allowed signers | `/etc/fedora-desktop/self-update.allowed_signers` (the owner's signing keys, one line each; Task 4.8)                  | root:root 0644, dir 0755 root   |
| Slack webhook   | `/etc/fedora-desktop/self-update.slack-webhook` (optional, vault-provisioned; present only when declared)              | root:root 0600                  |
| Deploy clone    | `/var/lib/fedora-desktop/deploy` (D4), owned by root                                                                   | never mounted into a container  |
| State           | `/var/lib/fedora-desktop/self-update/` (the last result, the owed post-boot check)                                     | root:root 0700                  |
| Published       | `/var/lib/fedora-desktop/self-update-status/result`, the user's copy of each result (Task 4.3)                         | dir root:<user> 2750, file 0640 |
| Cycle units     | `fedora-desktop-self-update.{service,timer}`, **system** units                                                         | timer: nightly, D9              |
| Post-boot units | `fedora-desktop-self-update-verify.service`, **system**, `After=` the user's restore                                   | runs once per boot when owed    |
| Sudoers         | `/etc/sudoers.d/fedora-desktop-self-update`: the entry point with exactly `run`, `run --dry-run`, `verify` or `status` | validated with `visudo -cf`     |

### Deploy clone and plays

The plays must run from a tree the user can read. The deploy clone is root-owned and
world-readable (0755 dirs, 0644 files), but not writable by the user. The plays run as
the user, from that clone.

Settled by the IaC (`play-self-update.yml`); the orchestrator must match:

- **Vault password.** A root-only copy lives at `/etc/fedora-desktop/self-update.vault`
  (0600). It is copied from the file `ansible.cfg` names in the checkout the play runs
  from. The orchestrator opens it and passes it to the plays on an inherited descriptor:
  `ANSIBLE_VAULT_PASSWORD_FILE=/dev/fd/N`. The clone's own relative path does not
  resolve, because the file is untracked.
- **host_vars.** The play copies `environment/localhost/host_vars/localhost.yml` into the
  clone as `root:<user> 0640`. It is refreshed only when the play runs.
- **Become password.** The cycle reads it only from the root-only `self-update.become`,
  never from host_vars. The play writes that file from `self_update_become_password` when
  a run has one (host_vars, or the answer to its prompt), and otherwise keeps a file
  `helpers/self_update/become_file.py` finds usable. So an install deletes the value from
  host_vars after its first run, and the clone's copy no longer carries it (Task 6.2).
- **git ownership.** The play adds the clone to the user's `safe.directory`. Without it,
  git refuses a root-owned repository, and the ledger callback records nothing.
- **Fact cache (orchestrator's job).** `ansible.cfg` writes `./untracked/facts/`, which is
  root-owned in the clone. The orchestrator must point
  `ANSIBLE_CACHE_PLUGIN_CONNECTION` at a per-run directory the user owns, or set
  `ANSIBLE_CACHE_PLUGIN=memory`. Otherwise the plays fail writing the cache.
- **Code search paths (orchestrator's job, D5).** Ansible's defaults look in
  `~/.ansible` for every plugin kind, modules, module_utils and roles. The plays run as
  the user with `become`, so code found there would run as root. The orchestrator sets
  each of those env vars to the root-owned half of its default
  (`/usr/share/ansible/plugins/<kind>`) and sets `PYTHONNOUSERSITE=1`. The env beats
  `ansible.cfg`, so the two paths that file sets are named as the clone's own:
  `ANSIBLE_CALLBACK_PLUGINS` leads with `<clone>/callback_plugins` (the play ledger) and
  `ANSIBLE_ROLES_PATH` is `<clone>/roles/vendor`. The list is ansible-core 2.19's
  `base.yml`. A release that adds a search path would slip past it, so before any play
  `check_toolchain` runs the system `ansible-config dump --format json` as the user,
  from the clone, with the same env, and refuses with exit 70 if any list-valued
  setting has an element under the user's home. No setting name is trusted to say which
  lists are paths: the inventory (`DEFAULT_HOST_LIST`) is one whose name does not say
  so. `~/…` counts as the home, and a relative element is resolved from the clone, so a
  plugin name or a pattern lands there, not in the home. A bare `~` is not the home:
  ansible expands it in every path it dumps, and the one that survives is the backup
  suffix in `INVENTORY_IGNORE_EXTS` and `MODULE_IGNORE_EXTS`. Only list values are judged. ansible reports every search path as a
  list, and a string names one file or working directory (`DEFAULT_LOCAL_TMP`,
  `GALAXY_TOKEN_PATH`, `PERSISTENT_CONTROL_PATH_DIR`), and these are not judged.
  `DEFAULT_LOCAL_TMP` is one place code is read from, since ansible keeps its module
  cache (`ansiballz_cache`) under it. Ansible makes a fresh directory there for each
  process, so nothing can be planted before a run. Tampering while a play runs is the
  "run as you" caveat in D5. The
  trailing `GALAXY_SERVERS` entry is skipped, and any other shape is refused. On
  ansible-core 2.19 the unpinned dump has 18 findings and the pinned one has none.
- **No stray files in the clone.** Python imports a `.pyc` beside its source without
  checking it against the source. `git status` never lists ignored files, and a nested
  repository shows as one directory. So the wrapper runs
  `git ls-files --others` without `--exclude-standard`, which lists ignored and nested
  entries too, and refuses (20) anything except
  `environment/localhost/host_vars/localhost.yml`. `update.py --anchor` refuses the same
  way (`--allow-untracked` names the one exception) both before and after it moves HEAD.
  Both compare exact paths, so a directory at the host_vars path, and anything in it, is
  refused.
  The play clones with `recursive: false`, because a submodule's commits are not signed
  by the pinned key. Root runs `python3 -E -s -B -X pycache_prefix=<state dir>/pycache`.
  `-B` writes no bytecode into the clone, and the prefix means a pyc in a `__pycache__`
  beside a source is never read. The prefix does not stop a sourceless `.pyc` (one
  standing where a `.py` would, with no source) from being imported: only the stray-file
  check stops that. `-I` cannot be used, because it drops the cwd that `-m` imports from.
- **The two dirty-clone refusals need a fresh clone.** The play clones with
  `update: false` and never touches an existing clone, and the anchor refuses a dirty
  one (11), so re-running the play cannot clear them. The wrapper's message says so: run
  the play once with `self_update_enabled: false`, which removes the clone, then once
  with it true.
- **The child plays' Python needs nothing further.** They run as the user, who cannot
  write the root-owned clone. The wrapper has just proved it holds no stray file, and
  root, running with `-B`, writes none. So no pyc the children could read exists, and
  one they tried to write would fail on permissions, which Python ignores.
- **Post-boot unit.** It runs at every boot with no condition of its own, so `verify`
  exits 0 when no check is owed.

## Config keys

These keys have no defaults. The orchestrator refuses to run if one is missing:

- `USER`
- `BRANCH`
- `CHANNEL`: `tags` or `branch` (Plan 00153; see the CORRECTION under D3 at the end). `tags`
  needs `BRANCH` to be `F<number>`, else the cycle refuses the config (exit 70).
- `REMOTE_URL` (HTTPS for the public repo, Task 2.2)
- `PRINCIPAL`
- `WARN_MINUTES` (default in IaC: 3)
- `ALERT_SINKS`: `slack` or empty, and anything else is refused. The play writes `slack`
  exactly when `self_update_slack_webhook_url` is non-empty. With `slack`, `run` and
  `verify` refuse (exit 70) unless the webhook file is 0600 root-only and holds one
  `https://hooks.slack.com/…` URL. `run --dry-run` and `status` announce nothing and
  never read it. The entry point always passes `--slack-webhook <path>`.
- `ANSIBLE_COLLECTIONS_DIR`: the root-owned collections path for the system
  `ansible-core` (D5 hardening, Task 4.7). The orchestrator refuses, with exit 70, when
  the `ansible-playbook` the child would resolve, or the `ansible-config` beside it, is
  not a root-owned file.

## Subcommands

- `run`: the timer's cycle. It takes the play lock, updates through the trust gate, works
  out the affected plays, and runs them as `USER` via `run.bash --headless <play>`, with
  the become password on an inherited fd. If every play succeeded, it records the owed
  post-boot check, warns with `ccy-sessions notify going-down --minutes WARN_MINUTES` (as
  `USER`), waits, and reboots. On any failure it does not reboot (D8), records the
  result and alerts.
- `run --dry-run`: every step up to the plays, which it prints and does not run. It never
  warns, reboots or moves the clone.
- `verify`: the post-boot check. It runs `ccy-sessions verify-restore --wait` as `USER`,
  then records and alerts on the result. Since Plan 00135 Phase 8 (fedora-desktop#88): a
  failed check stays owed, so the next boot's unit and a by-hand `verify` check again, and
  a pass clears the verify unit's failed state with `systemctl reset-failed`.
- `status`: prints the last result for a human.

## Exit codes

| Code | Meaning                                     |
| ---- | ------------------------------------------- |
| 0    | done, or nothing to do                      |
| 64   | usage                                       |
| 70   | config invalid                              |
| 75   | lock held                                   |
| 20   | the clone is untrusted, or the gate refused |
| 21   | a play failed                               |
| 22   | a session could not be warned               |
| 23   | the verify found a session not OK           |
| 24   | the reboot was refused                      |
| 25   | verify passed; its unit stays marked failed |
| 26   | a recorded session cannot be restored       |
| 77   | not run as root                             |
| 130  | the warning countdown was cancelled         |

## Result record

`state/last-result` holds one line per key: `at`, `phase`, `outcome`, `old`, `new`, `tag`
(the release the commit is, empty on the branch channel), `plays`, `detail`, `alert`. It carries no hostname or username. `plays` holds
repo-relative play paths (`playbooks/imports/...`), and `detail` may name one; no path
outside the repository appears.

**Alerts (Task 4.5).** An announced result goes to the journal, then to each configured
sink (`helpers/self_update/alerts.py`). The Slack message is built from the record's own
fields, so it carries no more than the record does. The result is recorded before any
sink is tried. It is recorded again only when a sink did not accept it, with `alert`
naming each one and why (`slack: HTTP 500`, `slack: not delivered (timed out)`). The
reason never contains the webhook. A lost alert does not change the exit code: the
cycle did what it did, and the report is where the loss shows. `alert` is empty when
every sink accepted, and on a result that was not announced.

Outcomes, as `helpers/self_update/published.py` classifies them (a test reads the cycle's
source and fails on one that is not classified):

- ok: `nothing`, `deployed`;
- in progress: `rebooting`; `coupled-pin-skipped` (issue #763: written and announced at
  phase `plan`, before the first play, when a release pin the plays move, or a pin coupled
  with it by value (rule coupled-pin-skipped-silently in CLAUDE/QA.md), is read by a play
  off the allowlist, a play that compiles a Go module src-go/go.mod requires at the pin's
  version included (the element plays and the teamchat module); its detail is one `SKIP-NOT-ALLOWED <play> coupled-pin <pin>` per such
  play, which is left to the main run; the plays and the countdown follow). The announcement
  is made once: the next result replaces it. So the skip lines are carried in `owed-verify`
  (`skipped`) and repeated in the detail of the `deployed` result after the reboot. A later
  cycle with nothing to run says nothing more, so the host holds the two releases until the
  main run, with that `deployed` result as the last word: the owner's choice (ii), the
  allowlist never widened here. A first cycle (no `deployed` record) runs every allowlisted
  play from no base commit, at HEAD's pins, so it moves every pin they read: it announces the
  whole coupled set, the mapper's answer for a change to every release pin (`decide` over
  every pin file, the set `coupled_pins --sweep` reports), in the same lines and the same way;
- failed: `refused`, `config-invalid`, `play-failed`, `unwarnable`, `cancelled`,
  `reboot-failed`, `verify-failed`, `unrestorable-sessions` (fedora-desktop#108: before
  anyone is warned, `ccy-sessions restore --check` found a recorded session the restore after
  the reboot could not start; no reboot, it stays owed and the next cycle asks again).

## The published copy (Task 4.3)

The host-health report runs as the user and cannot read `state/`. Loosening `state/` was
rejected: `deployed` and `owed-verify` decide what the next root run does, so they stay
root-only. Instead, every `write_result` also writes `self-update-status/result`, which
holds the result keys plus `owed_boot`: the boot id an owed post-boot check was recorded
in, or empty. The cycle never reads it back.

- **Permissions.** The play creates the directory `root:<user's primary group>` mode
  2750\. The setgid bit gives each file the user's group without a chown in the cycle.
  The file is written atomically at 0640, so the user reads it and only root writes it.
- **Enabled or not.** The play creates the directory when `self_update_enabled` is true
  and removes it when false. The report treats "no directory" as "self-update is not on
  this host" and says nothing. The entry point refuses (exit 70) when the directory is
  missing, as it does for `state/`.
- **What the report says** (`helpers/host_health/self_update_check.py`, section
  `self-update`):
  - a failed outcome is a fault, naming when, the phase and the detail;
  - a non-empty `alert` is a fault whatever the outcome, since nobody heard it through the
    sink they rely on. A record from before the key existed reads as `alert` empty;
  - an unknown outcome, an unreadable file or stamp, or a stamp in the future is "not
    checked";
  - a newest result older than 3 days is a fault. Every run that reaches the update
    records one, including "nothing", so 3 days is two whole missed nights of margin.
    With no result yet, the age is taken from the directory's creation;
  - `owed_boot` set to a boot other than this one is a fault once this boot is older
    than 35 minutes: the verify unit's `TimeoutStartSec=30min` plus margin. An unknown
    uptime does not buy the grace, and an unknown boot id is "not checked".
- **The panel.** The section is always in the document, so the section set does not
  depend on the host. The panel hides it while it is clean (`quietWhenOk`), because a
  desktop never runs self-update. A missing section still renders as unavailable.

## The clone's HEAD is always a signed commit

The gate (`update.py`) judges only commits **above** HEAD, and root imports the cycle's own
code from the clone. So HEAD itself must be a commit the pinned key signed. Three places
hold that, each for a different moment:

1. **The play, after cloning** (`update.py --anchor`, run from the owner's checkout, never
   from the clone it judges). A fresh clone sits on the remote's tip, which nobody vouched
   for. The anchor leaves a signed HEAD alone. Otherwise it moves the branch back to the
   newest signed commit in HEAD's first-parent history, or fails the play. It never moves
   forward: that is the cycle's job, and moving forward here would skip the plays.
2. **The entry point, before importing anything.** It checks, in bash with git's signing
   programs pinned on the command line, that HEAD is `G` for `PRINCIPAL` and that the
   tree has no changes. Otherwise it exits 20 having run nothing from the clone. Nothing is
   recorded, because recording would need the code it refused to run. The unit then
   fails, and the host-health report's failed-units check shows it.
3. **The cycle, on a first run** (`verify_head`). With no deployed record, it refuses
   (exit 20, recorded and alerted) when HEAD is not signed. Layer 2 already covers the
   same case; this one also covers a caller that bypasses the entry point, such as the
   tests.

Keeping the helpers in a separate root-owned install, verified once by the play, was
rejected. That copy would drift from the clone the plays run from, and it would need its
own update path through the same gate. Checking in the entry point costs two git calls
and keeps a single tree.

## CORRECTION under D3 (Plan 00153): the credential is now a signed release tag

D3, and the three layers above, describe the **`branch` channel**: the cycle deploys the
newest commit the pinned key signed. That is no longer the default. The default channel,
`tags`, deploys the newest **signed annotated tag** `<fedora-major>.<minor>.<patch>` of the
branch's Fedora major, and its commit must also be signed by the pinned principal, so the
invariant "HEAD is a commit the pinned signer signed" holds unchanged and layers 2 and 3 are
untouched. What differs:

- `CHANNEL` in the config chooses (`tags` by default, `branch` as the explicit opt-in); the
  play passes one variable, `self_update_channel`.
- The anchor (layer 1) in the `tags` channel lands the clone on the newest valid tag's
  commit, wherever HEAD is, or fails the play when there is none. The `branch` channel's
  anchor is as described above.
- Only the newest tag is judged, and an unusable one refuses the cycle (exit 20): never a
  fall back to an older tag or to the tip. A tag moved upstream, or withdrawn while it was
  the deployed one, refuses too, and nothing downgrades by itself.
- `update.py` prints `SELF-UPDATE-TAG <name>`; the result record, the published copy and
  `status` carry it as `tag`.

The full design is `CLAUDE/Plan/00153-release-tags-fedora-major-semver/DESIGN-self-update-tags.md`.
