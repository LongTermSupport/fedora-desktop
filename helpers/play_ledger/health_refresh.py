"""Ask the host-health collector to run again, once a play run has been ledgered.

The Fedora Desktop panel and the terminal report both read one document, written only
by `helpers.host_health.login_report`. Its `play-freshness` section compares the ledger
against git, so a play run that fixes a finding leaves the document — and the icon —
describing the host as it was before the fix until something regenerates it. The ledger
write is the moment that fact changes, so this is the trigger, called by the callback
plugin after the records are on disk. A timer is the backstop for drift that no play run
announces (a `git pull`).

**It cannot fail a play, and that is a decision rather than a dodge.** Ansible discards an
exception raised inside a callback, so a raise here would be silence, not a failed run.
And the refresh is reporting-only: nothing it does changes the host, and a missed trigger
costs bounded staleness (the timer's next run, with the document's `generated_at`
showing its age), not a wrong answer. So failure is a returned line the plugin prints to
stderr — loud, named, never swallowed — and never an exception.

Stdlib only; `subprocess` is injected so the decisions are testable.

Design: CLAUDE/Plan/00109-desktop-drift-detection-and-fedora-desktop-panel/DESIGN-panel.md §4
"""

from __future__ import annotations

import os
import subprocess
from collections.abc import Callable, Mapping

#: The systemd --user unit that regenerates the status document. Deployed by
#: `play-host-health-login-report.yml` (its `collect_service` var), on both profiles; a
#: test pins the two spellings together.
COLLECT_UNIT = "host-health-collect.service"

#: Printed to stderr when the refresh could not be requested.
FAILURE_MARKER = "HEALTH-REFRESH-FAILED"

#: `systemctl` against an unreachable bus can hang, and this runs inside the operator's
#: playbook run.
_TIMEOUT_SECONDS = 10

#: The wait for the collection itself: longer than the unit's `TimeoutStartSec=120`, by
#: the stop of a collection the restart ends first. A test pins it above the unit's.
_COLLECT_TIMEOUT_SECONDS = 180

Runner = Callable[..., subprocess.CompletedProcess]


def _failure(detail: str) -> str:
    return (
        f"{FAILURE_MARKER}: {detail} — the host status document was not refreshed after "
        f"this run, so the Fedora Desktop panel may show a stale result until the next "
        f"scheduled collection"
    )


def _bus_environment(environ: Mapping[str, str], uid: int) -> dict[str, str]:
    """A copy of `environ` that names the user bus, filling only what is unset.

    Ansible runs the callback from a shell with no login session, where
    XDG_RUNTIME_DIR and DBUS_SESSION_BUS_ADDRESS can be missing and `systemctl --user`
    then cannot find the bus. A variable that is missing or empty counts as unset; a
    value the caller set is never overridden.
    """
    env = dict(environ)
    if not env.get("XDG_RUNTIME_DIR"):
        env["XDG_RUNTIME_DIR"] = f"/run/user/{uid}"
    if not env.get("DBUS_SESSION_BUS_ADDRESS"):
        env["DBUS_SESSION_BUS_ADDRESS"] = f"unix:path={env['XDG_RUNTIME_DIR']}/bus"
    return env


def _systemctl(
    run: Runner, env: dict[str, str], *args: str, timeout: int = _TIMEOUT_SECONDS
) -> subprocess.CompletedProcess | str:
    """One `systemctl --user` call; the completed process, or the failure line."""
    argv = ["systemctl", "--user", *args]
    try:
        completed = run(
            argv, capture_output=True, text=True, check=False, timeout=timeout, env=env
        )
    except FileNotFoundError:
        return _failure("systemctl: command not found")
    except subprocess.TimeoutExpired:
        return _failure(f"systemctl: no answer after {timeout}s")
    except OSError as error:
        return _failure(f"systemctl: {error}")
    if completed.returncode != 0:
        detail = " ".join(completed.stderr.split()) or f"exit status {completed.returncode}"
        return _failure(f"{' '.join(argv)}: {detail}")
    return completed


def request(
    run: Runner = subprocess.run,
    environ: Mapping[str, str] | None = None,
    getuid: Callable[[], int] = os.getuid,
) -> str | None:
    """Restart the collector and wait for it to finish; the failure line, or None.

    `restart`, not `start`: a collection begun before the ledger write (by the timer, or
    by the previous play of a batch) has already read the old ledger, and `start` on a
    running unit does nothing — the document would keep the pre-run answer for another
    interval. `restart` ends it and collects again, after the records.

    Waited for, never `--no-block`. Queued and left, the run returned before its own
    collection had written anything: the shell `run.bash --changed` handed back read the
    document collected while the batch's last play was still running, and listed that
    play as stale. Nor was a collection that then failed reported to anyone, so that
    document stood until the next timer run. Waiting costs a collection per playbook run;
    it buys a document that describes the run by the time the run ends, or a line here
    saying it does not.

    A host that never deployed the unit is skipped silently. The report is an optional
    play, and with no unit there is no document this run could have left stale.
    """
    env = _bus_environment(os.environ if environ is None else environ, getuid())
    probed = _systemctl(run, env, "show", "--property=LoadState", "--value", COLLECT_UNIT)
    if isinstance(probed, str):
        return probed
    if probed.stdout.strip() == "not-found":
        return None
    restarted = _systemctl(
        run, env, "restart", COLLECT_UNIT, timeout=_COLLECT_TIMEOUT_SECONDS
    )
    return restarted if isinstance(restarted, str) else None
