# Plan 00276: Lightning's fixed build, built and installed locally

**Status**: In Progress (the build cycle of Phase 3 is built and queued in meta-deploy: it builds lightning-lts's lts, tags each install and keeps three; its first host run is next)
**Created**: 2026-12-01
**Owner**: dev
**Priority**: Urgent

## Overview

The Flathub build of Lightning (`org.lightning_matrix.Lightning`, v0.10.7) freezes when a thread
is opened (`lightning-matrix/lightning#111`). Upstream fixed it on `main` in commit `4189a7b3`
("Follow a thread's newest reply without rebuilding its rows"), and no release carries the fix
yet. Until one does, the owner cannot use Lightning to talk to the agent team.

This plan builds upstream `main` at the pinned commit `58b90b7e` (it contains the fix, and its
crate list matches its `Cargo.lock`) as a Flatpak on the host, and installs it into the **user**
installation as `org.lightning_matrix.Lightning//lts-local`, beside the Flathub build, which
stays installed at system level. It is a port of a local-build installer written in another
repository, with every install-specific detail removed and one defect fixed: that installer
stopped at "flathub remote at user level" on a machine where flathub was configured only at
system level (the usual Fedora setup, and what `play-matrix-clients.yml` makes).

Since 3 Dec the source is the private repository `LongTermSupport/lightning-lts`, whose
branch `lts` is upstream `main` plus our commits; the owner wants to update Lightning
regularly, with a trail of tags and three builds kept to roll back to ("The build cycle",
below).

## Decision: a plan-folder `deploy.bash`, not a play

The two homes considered were tasks under the Matrix clients play's `--tags lightning`, and a
plan-folder `deploy.bash` per [PlanScriptStandards.md](../../PlanScriptStandards.md). The plan
folder is chosen because:

- **It is temporary.** The local build exists only until Flathub ships a release with the fix;
  then `remove.bash` runs and the plan completes. A play would leave permanent IaC for a
  stop-gap, and the play's Flathub install, which updates on every run, stays the lasting route.
- **The build runs for a long time and must stream.** flatpak-builder compiles a Qt and Rust
  app for a long while on the first run. A plan script shows the progress lines live and keeps
  the full compiler log; an Ansible task shows nothing until it ends.
- **It is all user-level, with no root.** Nothing here needs `become`, and the plan scripts
  already run as the desktop user through `meta-deploy.bash`.
- **The tested shape ports as is.** The source was a plan-folder script on the same
  `_planlib.inc.bash` conventions.

Plan-folder scripts are exempt from the bash limits. The one piece of parsing (reading
flatpak-builder's view of the manifest) is the stdlib Python checker beside the scripts, with
its own tests.

## Goals

- One meta-deploy run builds the fixed Lightning and installs it as `//lts-local` (user), after
  copying the app data aside.
- Every flatpak step works when flathub exists only at system level.
- A removal path that leaves app data and the Flathub build untouched.

## Non-Goals

- Publishing a fork or a Flatpak repository. Local only.
- Changing the Matrix clients play: Flathub stays the lasting install.

## What a run does

`deploy.bash`, all at user level, as the desktop user:

1. Checks the tools (`flatpak`, `git`, `python3`, ...), refusing root.
2. Adds the `flathub` remote to the user installation (`flatpak remote-add --user --if-not-exists`), enables it, and checks the user installation lists it.
3. Installs `org.flatpak.Builder` from it into the user installation, and checks it is there.
4. Mirrors `lightning-lts` (all branches and tags) and upstream `main` under
   `${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-00276/lightning-lts.git` (`plan_git_cache`,
   outside the checkout: a repository under `untracked/` keeps a worktree from being removed,
   issue #697; the builder app is run with that directory granted read-only), resolves the ref (`lts` by default,
   `--ref` otherwise), and refuses it unless it contains the latest upstream `main` and the fix.
5. Takes the commit's own manifest and crate list, points the lightning module's git source at
   the commit in that mirror (`file://`), and checks the rewrite twice (awk replaced one source;
   `--show-manifest` shows exactly that source), then runs the commit's own crate-list check.
6. Reads `agent_bus_lightning_build_memory_max` from host_vars (32G by default), stops unless
   `MemAvailable` covers it plus 4G, reads `agent_bus_lightning_build_disk_free` (40G by
   default) and stops unless the build's filesystem has that free above ostree's 3% floor
   (`min-free-space-percent`) and the user installation's filesystem the floor plus 4G (Task
   3.20), places the build's runtime drop-in with that `MemoryMax`
   (see "The build's memory limit" below), then builds with `flatpak-builder --user --install-deps-from=flathub` and no `--repo`, so the KDE SDK and its extensions go into the
   user installation from the user remote and the build is finished but exported nowhere. The
   drop-in is removed when the build ends, and by a cleanup on every other way out of the run.
7. Reads the commit of the installed `//lts-local` from its `files/manifest.json`. When it is
   already the commit just built, the run passes with nothing installed and no data copy,
   whether Lightning is open or not: it tags the commit if no `installed/` tag points at it
   yet, prunes, and opens again any teams an earlier run closed. Otherwise, in this order
   (see "Lightning open during a run" below):
   1. **export**: the build goes to the local repository (`flatpak-builder --export-only --repo=`) as one commit;
   2. **start check**, only when Lightning runs: the new build is started for 20 s, offscreen,
      on a throwaway profile, then waited for until it has quit (up to 10 s; one still there is
      sent TERM, then KILL); a build that does not stay up stops the run with no window closed;
   3. **close**, only when Lightning runs: each team's instance is closed and the teams
      recorded; when one cannot be closed the run FAILS, "IS BUILT BUT NOT INSTALLED", naming
      the step;
   4. **copy**: `~/.var/app/org.lightning_matrix.Lightning` (without `cache/`) to
      `~/lightning-data-backups/<stamp>-before-<commit>/`, and a system override of the app to
      a user override when there is none (system overrides do not reach a user-installed app);
   5. **install**: adds the local user remote `lightning-local` and installs `//lts-local` from it;
   6. **verify**: the installed deploy's `files/manifest.json` names the commit;
   7. **reopen**: each closed team opened again from its launcher, then waited for (up to 90 s)
      until it runs again on the repository commit just installed; a team that does not come
      back fails the run, naming it;
   8. **tag**: the commit gets its signed `installed/` tag ("The build cycle", below);
   9. **prune**: the last three installs are kept.

A bare `flatpak run org.lightning_matrix.Lightning`, which the team launchers use, then starts
`lts-local`: flatpak puts the user installation first. The Flathub build stays reachable with
`flatpak run --system org.lightning_matrix.Lightning//stable`. Both share the app data, so one
is quit before the other starts.

`rollback.bash`, run by hand, lists the kept builds and installs the one named.
`remove.bash` uninstalls `//lts-local` and the `lightning-local` remote from the user
installation. App data, the data copies, the user flathub remote, the builder, the SDK and the
build cache stay.

## User level versus system level: each step checked

| Step                  | Assumption in the source                   | Here                                                                |
| --------------------- | ------------------------------------------ | ------------------------------------------------------------------- |
| flathub remote        | user remote must already exist; else abort | added at user level if missing, enabled, then checked               |
| `org.flatpak.Builder` | installed `--user` from flathub            | same, now from the remote step 2 adds; checked by ref after install |
| runtime of Builder    | none stated                                | a user app may use a system runtime; a missing one comes from user  |
| SDK and extensions    | `--user --install-deps-from=flathub`       | same; works because the user remote now exists                      |
| local remote, install | `--user`                                   | same                                                                |
| verify, report        | `flatpak info --user`                      | same; the report reads `flatpak list --user` refs, not errors       |
| running check         | `flatpak ps`                               | covers both installations; defers the install, never fails the run  |
| overrides             | system file copied to user                 | same                                                                |
| remove                | `--user` uninstall and remote-delete       | same, and checks the ref is gone                                    |

## Two builds side by side: our fork and clean upstream main (issue #474)

The owner's direction: keep using the fork, keep pulling upstream in, and reproduce a fault on a
clean upstream build before raising anything upstream. So `deploy.bash` has two variants of the
same build, each its own flatpak branch in the same user installation and the same local repo:

|                      | `--variant lts` (default)              | `--variant upstream` (`deploy-upstream.bash`)                                                    |
| -------------------- | -------------------------------------- | ------------------------------------------------------------------------------------------------ |
| source               | `lts` of lightning-lts, or `--ref`     | `refs/upstream/main` of the source mirror, no `--ref`                                            |
| branch               | `lts-local`                            | `upstream-local`                                                                                 |
| must contain         | upstream main and the #111 fix         | the #111 fix                                                                                     |
| tag in lightning-lts | `installed/<date>-<n>`, signed, pushed | none (the commit is upstream's)                                                                  |
| running Lightning    | smoke start, close, data copy, reopen  | untouched: a second branch deploys into its own directory and an install does not write app data |
| kept for rollback    | last 3, `installed-builds.tsv`         | last 3, `installed-builds-upstream.tsv`                                                          |

Shared: the source mirror, the flatpak-builder state (a re-run with nothing changed builds
nothing, per variant), the repo and its remote, the memory limit, the app data.

Which one the team launchers start is flatpak's current branch for a bare `flatpak run <app id>`.
Every deploy ends with lts-local current when both are installed (`llb_lts_current`, which calls
nothing on a host with only lts-local), read back from `flatpak info --show-ref`, so installing
upstream never moves the teams. `switch.bash lts|upstream` is the one step that does: it closes
each team's instance, makes the branch current, reads that back, and opens each team again on
the chosen build's repository commit, failing and switching nothing if an instance will not close.
`rollback.bash` and `remove.bash` still act on lts-local only.

**To reproduce a fault on clean upstream before raising it upstream:** `switch.bash upstream`,
reproduce, `switch.bash lts`. An upstream issue or pull request says it was reproduced on
`upstream-local` and which commit that was (`flatpak info --user org.lightning_matrix.Lightning//upstream-local`).

**Not proven here (no flatpak in the container):** that `flatpak make-current` is what a bare
`flatpak run` follows with two branches installed, and what installing the second branch does to
the current one. The scripts read the resolved ref back and fail naming both branches if it is
not the one asked for. The stub-based suite (`test_upstream_variant.py`) proves the sequence and
the refusals; the host proof is a run of `deploy-upstream.bash` (the entry to queue once the
laptop's host agent has the coordinator's go for a full build), then `switch.bash upstream` and
`switch.bash lts`.

## The build's memory limit (issue #463)

The first host run was OOM-killed at build step 48 of 851: `rustc` ran in a scope named
`app-flatpak-org.lightning_matrix.Lightning-*.scope`, which carries Plan 00268's cap.

### Facts, with sources

Read on 2026-12-01 from upstream `main`: flatpak `56e30d62`, flatpak-builder `bd35975d`,
systemd `9518b757`.

- **flatpak-builder runs each build command through `flatpak build`.** flatpak-builder
  `src/builder-module.c`, the build command's argv: `flatpak`, `build`, `--die-with-parent`, ...
- **`flatpak build` puts itself in a scope named after the app being built.** flatpak
  `app/flatpak-builtins-build.c` reads the app id from the build dir's metadata (`id = g_key_file_get_string (metakey, group, FLATPAK_METADATA_KEY_NAME, ...)`), allocates an
  instance id through `flatpak_run_add_app_info_args`, and passes both to
  `flatpak_run_add_environment_args`. That function (`common/flatpak-run.c`) calls
  `flatpak_run_in_transient_unit (app_id, instance_id, ...)` whenever an instance id is given,
  which starts `app-flatpak-<escaped app id>-<escaped instance id>.scope`, the same pattern
  `flatpak run` uses. So the scope suffix is the instance id in current flatpak, not a pid; the
  prefix, which the cap matches, is the same either way.
- **No documented setting avoids the scope.** Neither `flatpak-build(1)` (`doc/flatpak-build.xml`)
  nor `flatpak-builder(1)` (`doc/flatpak-builder.xml`) mentions a scope, systemd or cgroups. In the
  source the only way round it is a missing `/run/user/<uid>/systemd/private`, which is not a
  setting (the failure is then logged at info level and ignored). The issue's option 2 is out.
- **A prefix drop-in cannot tell a build from the app.** Both scopes have the same name up to
  the instance id, so the issue's option 3 is out.
- **Drop-ins of different names apply in lexicographic order, whatever their directory.**
  systemd.unit(5), "Description": "Multiple drop-in files with different names are applied in
  lexicographic order, regardless of which of the directories they reside in." The later file's
  `MemoryMax=` wins. The same section says prefix drop-ins (`foo-.service.d/`) are searched for a
  dashed name, which is how the cap reaches every Lightning scope.
- **A file of the SAME name in `~/.config/systemd/user` beats one in `$XDG_RUNTIME_DIR/systemd/user`.**
  systemd.unit(5), "Unit File Load Path", user table: files in directories listed earlier
  override files with the same name in directories lower in the list, and
  `$XDG_CONFIG_HOME/systemd/user` is listed above `$XDG_RUNTIME_DIR/systemd/user`. So the build's
  drop-in must have a different name that sorts after `agent-bus-memory-cap.conf`, not the
  cap's own name.
- **A scope's limit cannot be read back before a scope exists.** systemd `src/core/scope.c`,
  `scope_load`: "Refuse to load non-transient scope units", so `systemctl --user show` on a
  scope name that is not running gives nothing to check against.
- **A kernel OOM kill in a unit is journalled with a fixed id.** systemd `src/core/cgroup.c`
  logs "The kernel OOM killer killed some processes in this unit." with
  `SD_MESSAGE_UNIT_OUT_OF_MEMORY` (`fe6faa94e7774663a0da52717891d8ef`, `src/systemd/sd-messages.h`),
  prefixed by the unit name.

### The fix: option 1, a runtime drop-in for the build only

- `deploy.bash` reads `agent_bus_lightning_build_memory_max` from host_vars with an ad-hoc
  `ansible.builtin.copy` of the templated value into the work dir (Ansible owns host_vars and
  the vault; no output is parsed). Default 32G (16G before Phase 3), the one default in `_lightning-local-build.inc.bash`;
  `infinity` lifts the limit. Any other value stops the run before anything is placed. Same form
  as the cap's `agent_bus_lightning_memory_max` (whole number and K, M or G), documented beside
  it in `localhost.yml.dist`.
- It writes `$XDG_RUNTIME_DIR/systemd/user/app-flatpak-<app id>-.scope.d/zz-lightning-local-build-memory.conf`
  (`MemoryMax=<value>`, `MemorySwapMax=infinity`) and runs `systemctl --user daemon-reload`
  before the build; `zz-...` sorts after `agent-bus-memory-cap.conf`, so it wins. Under the
  runtime dir it cannot outlive a reboot.
- After the build, whatever its result, it removes the file and reloads before reporting. The
  removal is also registered with `plan_on_cleanup` before the file is placed, so a failed leg or
  a signal (Ctrl-C, TERM, HUP) removes it too. It is idempotent.
- On a failed build it looks for an OOM kill: the journal id above in a Lightning scope since
  the build started, or `SIGKILL` in the build log. If either is there, it says plainly that the
  build was killed for memory, names the limit it had, `agent_bus_lightning_build_memory_max`
  and the app's cap `agent_bus_lightning_memory_max`, and how to raise it.
- **Lightning started during the build** runs under the build's limit, not its cap, because its
  scope is created while the drop-in is in place. It keeps that until it is quit. The install
  decision then defers the install while it runs, and says this; every start after the build
  has the cap. A Lightning already running when the drop-in is placed or removed
  may have its limit changed by the reload (unchecked).
- Side effect: a build scope killed at the limit fails, so the cap's `OnFailure=` raises the
  "Lightning instance stopped" notification for the build as well.

## Lightning open during a run

The owner talks to every team in Lightning, so a run must neither fail nor prompt while it is
open. The 2 Dec run built and exported, then failed on the old "Lightning is not running" leg
although the installed `//lts-local` was already the commit it built.

- **Already installed**: the commit is read from the installed deploy's `files/manifest.json`
  (the same read the verify leg uses). A match means nothing to install or copy: pass.
- **Different commit, Lightning open** (issue #543; owner: "we should just close and repoen
  running lighting sessions"): `teamchat-lightning close --record <file>` (built from the
  checkout; internal/lightning L21-L26) records each running team instance's team and launcher,
  sends each one SIGTERM once through a pidfd (Lightning's first SIGTERM is an orderly quit that
  writes its settings) and waits up to 30 s, never killing. The data copy, install, verify, tag
  and prune follow; then `reopen` opens each recorded team from its launcher with `gio launch`
  (in a user scope of its own, its output and the instance's in the journal through
  `systemd-cat`, as a start from the desktop has it; never a pipe the instance would hold)
  and waits up to 90 s until each runs again, on the repository commit just installed (its
  sandbox's `.flatpak-info` `app-commit`, L26); `gio launch` exiting 0 is not taken as the team
  being back, and a team that is not back fails the run by name and stays in the record.
  reopen launches only a recorded team with no running instance; one already running (an
  earlier reopen launched it, or the owner opened it) is never launched again, only checked
  once against the commit, and on another commit it fails by name. However the run ends with the
  record still there (it stopped before the reopen, or the reopen failed: a launch failed, the
  command could not be built, the desktop or the record was refused, the wait was cancelled, or
  a team is not back), a cleanup runs the reopen once more. So a team no reopen launched is
  retried, a team running on another commit is named again and not relaunched, and a team
  launched but not running is launched and waited for once more. A cancelled reopen wait fails
  with the cancel, blaming no team (L26). A message typed
  and not sent survives in an unencrypted room (team rooms are) and is lost in an encrypted
  one; close says so before it acts.
- **Lightning stays open through everything slow** (owner, 4 Dec: "I cannot tolerate 30 mins
  of no lightning"). The build, the export and a smoke start all run before any window closes.
  The smoke start runs the new build from the build dir (`flatpak-builder --run`) for 20 s,
  offscreen, with its own XDG data, config and cache in a throwaway folder under the app's data.
  That is how each team's instance is kept apart; Lightning has no profile option. An exit
  before 20 s stops the run, closing nothing. Still up at 20 s is timeout's 124, or its 137
  when the build did not quit within 10 s of the TERM and was killed; a 137 before 20 s (the
  OOM killer) is a failure. Any process left with the throwaway profile's `XDG_DATA_HOME`
  (one the signal did not reach) is sent TERM, then KILL, each only once its environment is read
  again just before the signal (a pid the kernel gave a team's window since is skipped), and one
  still there fails the run by pid, before any window closes: it is offscreen, so the owner could not quit it, and `close`
  would refuse every later run over a Lightning that is no team's. Only the data copy, the install and its check
  fall between the close and the reopen; the tag and the prune come after the reopen. The
  smoke start runs only when Lightning is open.
- **When Lightning cannot be closed** (an instance that does not quit in 30 s, one not started
  from a team launcher, no desktop session, or a Lightning still running after the close): the
  run FAILS, never passes: "<commit> IS BUILT BUT NOT INSTALLED", and the step "quit every
  Lightning window, then run ./CLAUDE/Plan/meta-deploy.bash again", also written to
  meta-deploy's owner steps. Until issue #543 a run with Lightning open passed after building
  only; on 4 Dec a build stayed uninstalled all day while every run passed.
- **Workspaces.** A reopened window goes to whichever workspace GNOME gives it. This repository
  has no supported way to place a window on a given workspace (the one workspace extension,
  `workspace-names-overview`, only labels the overview), so none was built.

## The build cycle

The owner (3 Dec): tag each build that builds and installs, keep three to revert to, build
from our repository with the latest upstream, and give the build plenty of memory after
checking it is free.

- **Source.** `LongTermSupport/lightning-lts`, branch `lts` by default, any ref with `--ref`.
  Its URL is this checkout's `origin` with the repository name swapped, so the fetch goes
  through the same ssh host alias, and so the same GitHub account and key, as this checkout
  (`llb_lts_url_from`); a different origin, or a fetch that fails, stops the run naming what is
  missing. The run stops when the ref does not contain the latest upstream `main`: the
  Lightning seat merges upstream in lightning-lts; nothing is merged on the host.
- **Memory.** The build's limit defaults to 32G. Before the drop-in is placed, `MemAvailable`
  from `/proc/meminfo` must cover the limit plus a 4G margin, or the run stops with both numbers
  in kB and the host_vars name. `infinity` checks nothing against.
- **One repository commit per install.** The build runs without `--repo`. Only when it is
  to be installed (a different commit installed, or none) does
  `flatpak-builder --export-only --repo=untracked/lightning-local-build/repo` add it as one
  commit on `lts-local`. The export comes before the start check and the close, so a run that
  cannot close Lightning leaves one exported, uninstalled commit; the next prune bounds it
  (see "Failure leaves the installed and kept builds alone"). The install comes from that
  repository through the `lightning-local` remote, as before.
- **Tag only on success.** After the install verifies, the lightning commit gets the next
  free `installed/<YYYYMMDD>-<n>` tag, signed (`git tag -s`, the user's own signing setup) and
  pushed to lightning-lts. Its message names the upstream `main` included, the repository commit
  and the host. A run that finds the commit already installed tags it if no `installed/` tag
  points at it, so a tag that failed is made by the next run. (`installed/` because
  `build/20261203-1` exists and was never verified, and agents cannot delete tags.)
- **Keep three.** Then `flatpak build-update-repo --prune --prune-depth=2` keeps the head of
  `lts-local` and its two parents, the last three installs. The ledger
  `untracked/lightning-local-build/installed-builds.tsv` (date, lightning commit, repository
  commit, tag) is cut to the commits still in the repository; more than three left fails the
  run. The build installed before the cycle existed (`58b90b7e`, `running/20261203`) is added to
  the ledger before it is replaced, so the first new install can be rolled back.
- **Rollback.** `rollback.bash` lists the kept builds; `rollback.bash <tag or repository commit>` refuses while Lightning runs, copies the data aside, runs `flatpak update --user --commit=<repository commit>` and checks the installed commit. It is run by hand, never
  queued: the choice is the owner's. A later deploy run installs the tip of `lts` again.
- **Failure leaves the installed and kept builds alone.** A failed build exports nothing. A
  failed install happens after its export, so its commit sits in the repository unused, tags
  nothing and prunes nothing; the next successful prune counts it, so one cycle keeps two
  tagged builds instead of three. Undoing the export would need the `ostree` CLI or editing the
  repository's ref by hand, both rejected.

## Tasks

### Phase 1: Port

- [x] ✅ **Task 1.1**: Port the installer into `deploy.bash`, `remove.bash` and
  `_lightning-local-build.inc.bash` on `_planlib.inc.bash`; no change gate (R8), host guard (R2),
  work dir under `untracked/`; nothing install-specific.
- [x] ✅ **Task 1.2**: Add the user flathub remote in the run and check every other step for the
  same user-versus-system assumption (table above).
- [x] ✅ **Task 1.3**: The manifest checker with tests written first
  (`test_lightning_manifest_check.py`).
- [x] ✅ **Task 1.4**: Queue the plan in `meta-deploy.list`.
- [x] ✅ **Task 1.5**: The build's memory limit (issue #463), above. Tests written first
  (`test_build_memory_limit.py`), red before the change: the legs run for real in a copy of the
  repo layout with flatpak, systemctl, journalctl and ansible as recording stubs. They check the
  drop-in is placed and reloaded before the build and removed and reloaded after it, on success,
  on a failed build, and on a TERM mid-build; that the value comes from host_vars and defaults to
  16G; that a bad value stops before anything is placed; that an OOM kill (journal or SIGKILL in
  the log) names the cap and the variable; and that the drop-in's name sorts after the cap's
  name as the play writes it.
- [x] ✅ **Task 1.6**: A run with Lightning open never prompts ("Lightning open during a run",
  above; its pass with the install deferred was replaced by Task 3.9). Tests written first (`test_install_deferred.py`), red before the
  change: `llb_install_legs` runs for real against a flatpak stub holding a fake installed
  deploy. Built commit installed, Lightning open or closed: pass, no install, no data copy.
  Other or no commit installed, Lightning open: pass, the deferral line, nothing changed. Other
  commit, Lightning closed: the data copy exists before the install, then the verify passes.
- [x] ✅ **Task 1.7**: New teams look like the owner's main one. `lightning_look_from: <team>`
  on a lightning team's entry (checked by `agent-bus-lightning` L3 and `element.py`) seeds its
  absent settings file with the allow-listed appearance keys of that team's file (L18); the verb
  `agent-bus-lightning copy-look --from A --to B` copies them into B's existing file only while
  B's instance is closed, as Lightning's own single-instance lock tells (L19). `look.bash` runs
  it through the play's tag `agent-bus-lightning-look`, queued after the element play. The
  allow-list and its sources: `subagent-reports/261202-seed-look.md`. Tests written first.

### Phase 3: The build cycle

Tests written first and seen red (`test_build_cycle.py` and additions to the memory and checker
tests: 23 failures before the change), against real git repositories on disk, an ssh signing key
made for the test, and a flatpak stub that plays the repository by its object and ref files.

- [x] ✅ **Task 3.1**: The source is a lightning-lts ref (`lts` by default, `--ref`), fetched
  through this checkout's origin host; an unreadable repository, an unknown ref, or a ref
  without the latest upstream `main` stops the run, naming why.

- [x] ✅ **Task 3.2**: The build's limit defaults to 32G and the run stops unless `MemAvailable`
  covers it plus 4G (both numbers and the variable in the message).

- [x] ✅ **Task 3.3**: The build exports nothing; an install first exports one repository
  commit; a run that cannot close Lightning installs and tags nothing, and leaves one exported,
  uninstalled commit that the next prune bounds.

- [x] ✅ **Task 3.4**: A signed `installed/<YYYYMMDD>-<n>` tag on the installed commit, pushed,
  only after the install verifies; a commit already installed and untagged is tagged once.

- [x] ✅ **Task 3.5**: The repository is pruned to the last three installs and the ledger cut
  to match; the build installed before the cycle is kept.

- [x] ✅ **Task 3.6**: `rollback.bash` lists the kept builds and installs the one named.

- [x] ✅ **Task 3.7**: Docs (this plan, `localhost.yml.dist`) and the meta-deploy entry.

- [x] ✅ **Task 3.9**: Issue #543: a run never passes with the fork built and not installed.
  With Lightning open it closes each team's instance, installs, and opens the same teams again
  (`teamchat-lightning close` and `reopen`, internal/lightning L21-L25, Go tests first and seen
  red); one it cannot close fails the run, naming the step, on its output and in meta-deploy's
  owner steps. `test_install_deferred.py` and `test_build_cycle.py` changed first and seen red
  (the old pass), then green.

- [x] ✅ **Task 3.15**: Issue #543, Defence Before Fix: semgrep rule `deploy-defers-and-passes` (CLAUDE/QA.md) flags a plan
  script line that leaves work to the next run on a passing run; fixture red on the old wording, no other instance in the repository.

- [x] ✅ **Task 3.16**: Issue #474: `--variant upstream` / `deploy-upstream.bash` builds clean upstream main as
  `upstream-local` beside `lts-local`; `switch.bash lts|upstream` moves the teams; `test_upstream_variant.py`
  (11 cases, all red on the earlier include, then green). Host proof is still to run (above).

- [x] ✅ **Task 3.17**: Issue #542: `teamchat-lightning skew --commit C` reports each running team instance CURRENT or SKEW
  against the installed repository commit (L29, read only); `restart --record F --commit C` closes and opens again only
  the skewed ones (L30); `restart.bash [--check]` is the owner's command, and the deploy reports skew after an install
  (a warning and an owner step, never a restart: an unsent message in an encrypted room is lost by one). Go tests
  through the fakes written with the code; not run here (no Go in the container), CI is the gate.

- [x] ✅ **Task 3.18**: Issue #593 proof: `start-check.bash` runs only the start check on the installed build's cached
  build, on its throwaway profile, with a team's Lightning open: it never closes, signals or opens a team instance and
  installs nothing (`test_install_deferred.py`, five cases). Queued after the deploy entry; acceptance stays the issue's:
  no "outlived it" line.

- [x] ✅ **Task 3.19**: Issue #593, second fix (host run, F44 0e55b7088: the proof failed). `timeout` signals the
  flatpak client, which does not pass the signal into the sandbox, so waiting for the Lightning to quit (Task 3.14)
  could not work, and each look read every process's environ (1.15 s for ~1,220 processes), so the "10 s" wait was
  67 s. Class "a stop signal sent to a wrapper that does not forward it into the sandbox": rule
  `bounded-launch-not-awaited` now flags any `timeout` around `flatpak` (its wait-after exemption was the wrong
  cure), red on a fixture case that waits; no other instance in the repository. The start check runs the client in
  the background, waits `llbSmokeSeconds` itself, stops the sandboxed Lightning directly (`llb_smoke_reap ... expected`, no warning for the normal stop) and then the client; `llb_smoke_left` reads a process's environ only
  when its comm is `lightning-matri*`. `test_install_deferred.py` changed first (client stays up, comm files),
  18/18; `test_build_cycle.py` 22/22 with `LLB_SMOKE_SECONDS=1`. Host proof is a new start-check run: no
  "outlived it" line.

- [x] ✅ **Task 3.10**: Issue #543 review: a reopen counts only once each team runs again on
  the installed repository commit (`reopen --commit`, L26, Go tests first and seen red; the
  build-cycle test pins the `--commit` the include passes). The start check takes timeout's
  137 after its 20 s as still up, and leaves no start-check Lightning running (TERM, KILL, then
  a failure by pid); `test_install_deferred.py` changed first and seen red, then green.

- [x] ✅ **Task 3.11**: Issue #543 review round 3: a cancelled reopen wait fails with the
  cancel, not "not running" (Go test first, seen red); the close and reopen error paths are
  tested (internal/lightning back over the 90% floor). reopen never launches a team already
  running, only checks it (L26, `TestL26ATeamAlreadyRunningIsCheckedNeverLaunched`, seen red),
  so the exit cleanup can run the reopen once more after any failure and retry what no reopen
  launched (`test_a_reopen_whose_launch_failed_…` and `test_a_reopen_that_launched_nothing_…`,
  seen red: no retry). The start
  check reads each pid's environment again just before TERM and KILL
  (`test_a_start_check_pid_given_to_another_process_is_never_killed`, seen red: a KILL sent).

- [x] ✅ **Task 3.12**: The 7 Dec laptop run installed, then stopped before its tag and prune.
  (1) reopen ran `gio launch` with its output captured: the instance held the pipe, the run
  failed on `WaitDelay expired` although every window opened, and the instances were left
  writing into a pipe nobody read. reopen now runs `systemd-cat --identifier=<launcher> systemd-run --user --scope --quiet --collect -- gio launch <launcher>`, given /dev/null
  (`TestL24ReopenLaunchesWithNoCapturedOutput`, seen red); the class has the project rule
  `project_launcher_output_captured` (GoProjectRules.md), whose sweep also fixed ftp-camera's
  geeqie and open's `gio launch`. (2) The start check's scan printed "Permission denied" and
  "No such process" for pids it could not read: such a pid is skipped silently, any other read
  failure fails the run by pid (`test_unreadable_and_ended_pids_are_skipped_silently`,
  `test_any_other_environ_read_failure_fails_by_pid`). (3) A rerun with the build installed
  built it again: the build legs now stop when it is installed, so a rerun runs only the
  reopen, the tag and the prune (`test_a_rerun_with_the_build_installed_builds_nothing`, seen
  red: it built).

- [x] ✅ **Task 3.13**: Issue #587: a reopened team inherited the deploy's shell, an agent's
  (its `CLAUDE_CODE_*` token and `BASH_FUNC_*` helpers in, the session's `QT_IM_MODULE`,
  `XMODIFIERS` and `XDG_SESSION_*` out). reopen now launches with the user manager's
  environment alone (`desktopenv.Read`, `CleanEnv`; L28) and fails a team back with an agent's
  variable. Class rule `project_desktop_launch_caller_env` (GoProjectRules.md); its sweep also
  fixed ccy-teams' client launch and open's `gio launch`.

- [x] ✅ **Task 3.20**: A laptop run built for its whole length, then failed at the export on
  ostree's 3% `min-free-space-percent` floor. The run now stops before the build unless the work
  dir's filesystem holds that floor plus `agent_bus_lightning_build_disk_free` (host_vars, 40G by
  default; declared, because a build's peak, its module trees, is gone when it ends), plus 4G for
  the app when the user installation is on the same filesystem (judged by device, so btrfs
  subvolumes count as one: floor + 44G by default), or the floor plus 4G on the installation's own
  filesystem; the failure names the mount, the free space, the floor and the variable. A first
  install of the KDE SDK into the user installation is not counted; it fails at its own install
  step, before the build. Build logs are pruned to the newest 5. Tests first
  (`test_build_disk_space.py`: 10 of 11 red, then green; after review, 3 more for btrfs, the
  rounded floor and the work dir alone short). The 136 GB of verify build trees that
  filled that disk are lts-verify's, not this script's: it keeps one build dir and three installs.

- [x] ✅ **Task 3.21**: Issue #665. The one build dir and record serve every ref and variant, so a
  run of another commit stops while they hold a finished build its branch never installed (not
  the deploy now, not in its ledger, so a rollback or a remove does not trip it), naming it and how
  to install it, unless `--replace-build` is given. A run lock in `XDG_RUNTIME_DIR` (the user's,
  as the drop-in is, so it holds across checkouts) keeps a second run out of the build legs, and
  under it a build drop-in an earlier run left (one ended by SIGKILL or a power cut, which runs no
  cleanup) is removed first. `--check` reports the cached build and what a run of it, or of
  another commit, does. Tests first (`test_build_only.py`: three red rounds, the second and third
  from the reviews; green with the plan's 117).

  - Review cap (coordinator, 2026-12-17): the third review is the last round. Only nits: land.
    New should-fix points outside the lock and drop-in core: land, and file them as a follow-up
    issue. In that core: stop and take them to the coordinator.

- [x] ✅ **Task 3.22**: Issue #704: `rollback.bash`'s output captured to a file came back with
  its first line cut and its build list gone, while its run log was whole. The cause was the
  plan library's run log, not this plan: `plan_start_log` sent the console branch through tee
  onto `/dev/fd/3`, a new open of the operator's file (O_TRUNC, an offset of its own), so the
  host-check line printed before the log opened was wiped, and the closing banner, written
  through the original descriptor at its own offset, overwrote the run's output. The console
  is now tee's own stdout and the log branch reads a second fifo (planlib 1.5.1). Class "a
  shell command reopens its console by path": semgrep rule `console-reopened-by-path`
  (`.semgrep/bash-conventions.yml`, fixture beside it; CLAUDE/QA.md), red on that line and
  nowhere else. `scripts/test-planlib.bash` captures a logged run to a file and compares it with
  the run log: red, then green.

- [x] ✅ **Task 3.23**: Issue #703: `deploy.bash --check` said "all legs OK" for a ref the real
  run refused, because it described the upstream gate without running it. `--check` now runs,
  as the same deploy legs and so with the real run's refusal, every gate short of the build and
  the install (`llb_check_legs`): the tool check, the fetch into the source mirror, the upstream
  and #111 gate, the manifest written and checked, the crate list, the run lock, the
  installed-already and cached-build checks, the waiting-build gate, and the host_vars reads with
  the memory and disk checks (their ad-hoc copy writes into the work dir even under `--check`).
  The flathub remote, the builder and a stale build drop-in are read, never changed. A gate it
  cannot run (the manifest check while the builder is not installed) is printed `[NOT RUN]` and
  the run fails naming it. The unused `llb_report_source` is gone. Tests first
  (`test_build_cycle.py`, six `check` cases: red, then green).

- [ ] ⬜ **Task 3.8**: The host run builds the tip of `lts`, installs it, tags it and lists the
  kept builds; `rollback.bash` then lists them on the host.

- [x] ✅ **Task 3.14**: Issue #593: the start check did not wait for its Lightning to quit, so
  a passing run could print "a Lightning of the start check outlived it" and kill it. Class
  "a check bounds a sandboxed launcher with timeout and carries on without waiting for the
  program to be gone": semgrep rule `bounded-launch-not-awaited` (`.semgrep/bash-conventions.yml`,
  fixture beside it; CLAUDE/QA.md), red on this one call and nowhere else in the repository. The
  start check now waits (`llb_smoke_wait_gone`, up to `llbSmokeGraceSteps` looks) before the reap,
  which stays as the backstop. `test_install_deferred.py` changed first and seen red (the
  "outlived" line and a kill), then green (14/14). The laptop run that must print no such
  line is queued in `meta-deploy.list`.

### Phase 2: Host

- [ ] ⬜ **Task 2.1**: The host run through `meta-deploy.bash`: the build installs and its
  commit verifies. The first run was OOM-killed at step 48/851 by Plan 00268's cap (issue
  #463); re-run with Task 1.5. Afterwards the cap still reads back on a running Lightning scope
  (`systemctl --user show -p MemoryMax,MemorySwapMax 'app-flatpak-org.lightning_matrix.Lightning-*.scope' | cat`),
  and no `zz-lightning-local-build-memory.conf` is left under `$XDG_RUNTIME_DIR/systemd/user`.
  The 3 Dec run PASSED, but a pass did not say whether it installed or put the install off
  (JOURNAL 2026-12-03); since issue #543 a pass means installed (or already installed), so the
  entry stays queued until a run passes.
- [ ] ⬜ **Task 2.2**: The owner opens thread A, then thread B, in `//lts-local`: no freeze.
- [ ] ⬜ **Task 2.4**: The owner sets `lightning_look_from` on each other lightning team in
  host_vars; the meta-deploy run of `look.bash` copies the look into each team closed at the
  time, and the owner sees it on its next open.
- [ ] ⬜ **Task 2.3**: When Flathub ships a release containing `4189a7b3`, queue `remove.bash`,
  then complete this plan.
- [ ] ⬜ **Task 2.5**: Issue #697 moved the lightning-lts mirror out of the checkout, to
  `${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-00276/lightning-lts.git`, and runs the
  builder app with `--filesystem=<that directory>:ro`. A mirror left under
  `untracked/lightning-local-build/` by an earlier run is moved there by the first run. The
  first host build after this change is the proof that the builder's sandbox reads the mirror
  there: the build clones the lightning source from the new `file://` URL (flatpak-builder
  mirrors it again into its state dir, from local disk). Not testable in the container.

## Success Criteria

- [ ] The meta-deploy run passes, and `flatpak info --user org.lightning_matrix.Lightning//lts-local`
  shows the build of the tip of `lts`, tagged `installed/<YYYYMMDD>-<n>` in lightning-lts.
- [ ] Threads open without a freeze.
- [ ] `rollback.bash` lists up to three kept builds and installs one.

## Tested here, and not

This container has no flatpak, so the real build, install and run are untested here. Tested:
`bash -n` and `shellcheck -x` on the three scripts, `ruff` and the checker's tests, and the
git-side legs run against real upstream in an uncommitted harness: `58b90b7e` verifies; the
manifest rewrite's diff is exactly the `tag`, old `commit` and `x-checker-data` lines replaced
by the new commit; upstream's crate check passes (528 crates); the commit before the fix is
refused.

For the build's memory limit: `test_build_memory_limit.py` drives the real leg functions against
stubs. Not tested here, only on the desktop: that systemd applies the runtime drop-in to the
build's scope over the cap, the journal's OOM record for a user scope, the ad-hoc read of
host_vars, and what a reload does to a Lightning already running.

For the build cycle: `test_build_cycle.py` runs the real legs against real git and a flatpak
stub. Not tested here, only on the desktop: fetching the private repository over the host's
ssh alias; signing with the owner's key (a key that needs a passphrase not held by an agent
would prompt, which meta-deploy must not do); `flatpak-builder --export-only` on the build dir
a run without `--repo` left; flatpak-builder cloning the `file://` mirror inside its sandbox;
the commit-object layout `objects/xx/<rest>.commit` the ledger checks; `--prune-depth=2` keeping
exactly three commits; and `flatpak update --commit=` for the rollback.

## Delivery & Milestones

- Port, queued in meta-deploy: the commit "Plan 00276: Lightning's fixed build installs
  locally through meta-deploy".
