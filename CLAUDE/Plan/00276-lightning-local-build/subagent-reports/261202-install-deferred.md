# Plan 00276: a run with Lightning open neither fails nor prompts

## The defect

On the 2 Dec meta-deploy run every build leg passed (cache hits, export, the build's memory
drop-in placed and removed), then the leg "Lightning is not running" (`llb_check_not_running`)
failed the run with exit 1 because the owner's Lightning was open, although the installed
`//lts-local` was already at the commit just built (`58b90b7e7b0a`).

## The change

The legs after the build moved from `deploy.bash` into `llb_install_legs` in
`_lightning-local-build.inc.bash`, called as one top-level statement, as `llb_build_legs` is.
Its first leg, `llb_decide_install`, replaces `llb_check_not_running`:

1. `llb_read_installed` reads the installed `//lts-local` deploy's `files/manifest.json` (from
   disk, no Lightning process) and sets whether it names the commit just built. A flatpak error
   fails the leg; it is not read as "not installed". `llb_verify` now uses the same read.
2. Built commit installed: the run passes, "<commit> is the installed lts-local ... nothing to
   install, no data copy taken", whether Lightning is open or not. This is the owner's current
   case.
3. Otherwise, Lightning running (`flatpak ps`, both installations): the run passes and prints
   "built <commit>; installs on the next run with Lightning closed". No data copy, no override
   copy, no install; the installed branch is unchanged.
4. Otherwise: the data copy, the overrides, the install and the verify, as before.

No prompt and no waiting loop anywhere.

## Design choice: the next run, not a deferred systemd unit

A deferred install when Lightning's app scope exits needs a trigger systemd does not have for a
transient scope's exit, so it would mean a long-lived waiter service, a second copy of the
backup and install legs running outside the run's log and fail-fast legs, and an install the
owner never sees reported. Leaving it to the next meta-deploy run keeps the data copy before
every install in one place (the same leg order), is idempotent (a re-run with the commit
installed does nothing), and the re-run is fast because the build is cached. Cost: the plan
stays in `meta-deploy.list` until a run actually installs; its list comment now says so.

## Tests (red, then green)

`test_install_deferred.py` runs `llb_install_legs` for real in a copy of the repo layout, with a
flatpak stub on PATH that holds a fake installed deploy and records each call; the install stub
records whether a data copy existed when it ran.

Red, after the pure refactor and before the change (`python3 -m unittest test_install_deferred`):
4 of 5 failed. Built commit installed with Lightning open, other commit with Lightning open, and
nothing installed with Lightning open all exited 1 at "Lightning is not running"; built commit
installed with Lightning closed reinstalled and took a data copy. The fifth (other commit,
Lightning closed: data copy before install, verify passes) passed, as the existing behaviour.

Green after the change: all three plan test modules pass (`test_install_deferred`,
`test_build_memory_limit`, `test_lightning_manifest_check`). `shellcheck -x` on the scripts and
`ruff check` / `ruff format --check` on the plan folder are clean.

## A QA rule fault met on the way (for the coordinator to log)

`qa-changed.bash`'s `checker-copies-cited-constant` sweep
(`tests/helpers/plan_acceptance/test_cited_constant_copy_rule.py`) flagged the first wording of
the "nothing to do" line, "<commit> is already installed as lts-local". The match came from an
OWNED text with placeholders, `Nothing to do: %s is already in %s as seat %s.`: its fixed part
`is already in` (13 characters, over `MIN_TEXT_HEAD`) is matched as a substring with no word
boundary, so it also matches "is already installed". That is an over-match in the rule, not a
copy of the product's text. Narrowing the rule is not this seat's call; the line was reworded
to "<commit> is the installed lts-local" and the fault is reported to the coordinator.

## triage and acceptance

The plan has no `triage.bash` or `acceptance.bash`. The read-only `--check` mode's step list
(step 6) now describes the three outcomes.

## Not tested here

No flatpak in the container: the real `flatpak ps`, `flatpak info --show-location` and the
installed manifest's content are exercised only on the host. The host run is the existing
meta-deploy entry; with `58b90b7e` installed, it should now pass with nothing to install.
