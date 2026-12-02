# Plan 00277: the owner's Lightning account for the fedora-desktop team

**Status**: Complete (2026-12-02: the owner is signed in to fedora-desktop)
**Created**: 2026-12-02
**Owner**: dev
**Priority**: High

## Overview

The owner talks to this repository's agent team, `fedora-desktop`, through Lightning. Getting
an account there is the job of `shellscripts/owner-lightning.bash` in the **team-admin
checkout**: another repository the owner keeps checked out on the laptop. It installs Lightning,
makes it trust the team's CA, reconciles this checkout's host_vars team lists (`--add-entry`),
and prints the owner's last steps (fetch the password, sign in, run the proof), which it never
runs. It runs on the laptop host only, from its own checkout, never in a container.

This plan makes that one entry in `meta-deploy.list`, so the owner runs
`./CLAUDE/Plan/meta-deploy.bash` and nothing else. The plan-folder scripts find the team-admin
checkout, run the script with this team and this checkout, and end on the sign-in steps.

## Goals

- The owner gets a Lightning account for the `fedora-desktop` team from one meta-deploy run.
- The team-admin checkout is found without its name or path in this public repository.
- The owner's sign-in steps are what the run ends on.

## Non-Goals

- Changing `owner-lightning.bash` or its plays: they belong to the team-admin repository.
- Signing in for the owner, or fetching the password: those steps are the human's.

## How the scripts work

- **Finding the checkout** (`_owner-lightning-team-account.inc.bash`): the one directory one or
  two levels under this checkout's parent (`<parent>/*/` or `<parent>/*/*/`; this checkout and
  anything inside it never count) that holds `shellscripts/owner-lightning.bash`, unless
  host_vars names it with `team_admin_checkout` (an absolute path; documented in
  `localhost.yml.dist`). Zero matches or more than one is refused, naming what to do. The
  variable is read through an Ansible ad-hoc copy, as Plan 00276 reads its host_vars value.
- **triage.bash** (read-only): reports what it found and runs
  `owner-lightning.bash --check --team fedora-desktop --fedora-desktop <this checkout>`. After a
  deploy has passed, it ends by repeating that deploy's sign-in steps, because meta-deploy runs
  triage again after the deploy and its dry run would otherwise bury them.
- **deploy.bash**: the same discovery, then
  `owner-lightning.bash --team fedora-desktop --fedora-desktop <this checkout> -y --add-entry`
  from the team-admin checkout, fail-fast on its exit status. Its output is shown live and kept
  in the run directory; the last thing printed is a box saying to sign in to `fedora-desktop` in
  Lightning as the lines above say.
- Both call `plan_require_host`. The child's own planlib state is not inherited from this run.
- `owner-lightning.bash` needs this checkout's tracked tree clean and pins its HEAD for the run.

## Tasks

### Phase 1: Build

- [x] ✅ **Task 1.1**: the discovery and run logic in `_owner-lightning-team-account.inc.bash`
- [x] ✅ **Task 1.2**: `triage.bash` (read-only, `--check`) and `deploy.bash` (`-y --add-entry`)
- [x] ✅ **Task 1.3**: `test_find_team_admin_checkout.py`: zero matches, one at depth one
  or two, two (at one depth or across both), the override, the run's directory and arguments, a failing script failing the leg
- [x] ✅ **Task 1.4**: `team_admin_checkout` documented in `localhost.yml.dist`
- [x] ✅ **Task 1.5**: the folder queued first in `meta-deploy.list`
- [x] ✅ **Task 1.6**: the first deploy on the laptop stopped in `owner-lightning.bash`'s preflight:
  the team's CA was not installed. Only the first pass of the team-admin checkout's bus-CA play
  installs it, and `owner-lightning.bash` runs only the second pass. `deploy.bash` now runs the
  first pass itself, before `owner-lightning.bash` and with stdin closed, for
  `<user>@<short host name>`. `triage.bash` runs `owner-lightning.bash --check` only once a deploy
  has passed here (its record), saying until then that the deploy installs the CA first. Tested with
  the play stubbed: where and how it runs, that a failure fails the leg, and the legs' order.

### Phase 2: On the owner's laptop

- [x] ✅ **Task 2.1**: the owner runs `./CLAUDE/Plan/meta-deploy.bash`; the deploy passes
  (2 Dec, second run: triage before, deploy and triage after all PASS). Its sign-in steps were
  buried under later units, so meta-deploy now prints a unit's owner steps after its summary.
- [x] ✅ **Task 2.2**: the owner signed in (the proof script was not reported run; Task 2.3's
  evidence stands in for it)
- [x] ✅ **Task 2.3**: the coordinator received the owner's first post in the team's questions
  room, verified as a team human. `teamchat status` lists agent members only, so the post, not
  status, is the evidence.

## Success Criteria

- [x] The owner signs in to the `fedora-desktop` team in Lightning.
- [x] The coordinator sees the owner in the team: a verified human post (status lists agents only).

## Delivery & Milestones

- Scripts and tests: the commit that added this plan.
- The bus-CA first pass: 0138c2feb. The owner's steps after meta-deploy's summary: 47f93e940.
