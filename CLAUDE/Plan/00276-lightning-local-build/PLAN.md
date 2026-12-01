# Plan 00276: Lightning's fixed build, built and installed locally

**Status**: In Progress (built and queued in meta-deploy; the host run is next)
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
4. Makes a blobless clone of upstream under `untracked/lightning-local-build/` and refuses a
   commit that is not on `main` or predates the fix.
5. Takes the commit's own manifest and crate list, points the lightning module's git source at
   the commit, and checks the rewrite twice (awk replaced one source; `--show-manifest` shows
   exactly that source), then runs the commit's own crate-list check.
6. Builds with `flatpak-builder --user --install-deps-from=flathub`, so the KDE SDK and its
   extensions go into the user installation from the user remote.
7. Refuses while any Lightning runs, then copies `~/.var/app/org.lightning_matrix.Lightning`
   (without `cache/`) to `~/lightning-data-backups/<stamp>-before-<commit>/`.
8. Copies a system override of the app to a user override when there is none (system
   overrides do not reach a user-installed app).
9. Adds the local user remote `lightning-local` and installs `//lts-local` from it, then checks
   the installed deploy's `files/manifest.json` names the commit.

A bare `flatpak run org.lightning_matrix.Lightning`, which the team launchers use, then starts
`lts-local`: flatpak puts the user installation first. The Flathub build stays reachable with
`flatpak run --system org.lightning_matrix.Lightning//stable`. Both share the app data, so one
is quit before the other starts.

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
| running check         | `flatpak ps`                               | covers both installations                                           |
| overrides             | system file copied to user                 | same                                                                |
| remove                | `--user` uninstall and remote-delete       | same, and checks the ref is gone                                    |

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

### Phase 2: Host

- [ ] ⬜ **Task 2.1**: The host run through `meta-deploy.bash`: the build installs and its
  commit verifies.
- [ ] ⬜ **Task 2.2**: The owner opens thread A, then thread B, in `//lts-local`: no freeze.
- [ ] ⬜ **Task 2.3**: When Flathub ships a release containing `4189a7b3`, queue `remove.bash`,
  then complete this plan.

## Success Criteria

- [ ] The meta-deploy run passes, and `flatpak info --user org.lightning_matrix.Lightning//lts-local`
  shows the build of `58b90b7e`.
- [ ] Threads open without a freeze.

## Tested here, and not

This container has no flatpak, so the real build, install and run are untested here. Tested:
`bash -n` and `shellcheck -x` on the three scripts, `ruff` and the checker's tests, and the
git-side legs run against real upstream in an uncommitted harness: `58b90b7e` verifies; the
manifest rewrite's diff is exactly the `tag`, old `commit` and `x-checker-data` lines replaced
by the new commit; upstream's crate check passes (528 crates); the commit before the fix is
refused.

## Delivery & Milestones

- Port, queued in meta-deploy: the commit "Plan 00276: Lightning's fixed build installs
  locally through meta-deploy".
