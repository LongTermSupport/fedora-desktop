"""The status document rendered for a terminal (Plan 00109, Task 3.2; Plan 00136).

The second consumer of `status_document`, and the one every interactive shell gets on
both profiles. It began as the **server** delivery — no session bus for `notify-send`,
`graphical-session.target` never activates — and Plan 00136 made it the primary reading
surface on a desktop too: the clear text a login shell prints, over SSH or in a local
terminal, is what a panel menu cannot be. Both deliveries come from
`play-host-health-login-report.yml`, which is `scope: general` for the reason its own
header sets out: only the delivery was ever profile-specific.

Two modes on top of the plain render, both Plan 00136's. `--once-a-day` is the login
shell's: a short notice (`short`) the first time a given report is seen on a given day, and
a one-line reminder naming `fedora-desktop-health` after that, because every tmux pane is
a new interactive shell and the same wall of findings on each is how a report gets muted.
`--on-demand` is that command's: every finding, the changed plays by name (`by_play`), and a
positive sentence on a clean host, because silence is the right reply at login and the
wrong one to a direct question.
When plays have to run again, the report and the reminder both end with the command that
runs them, this checkout's own `run.bash --changed` (Plan 00214, issue #110).

What makes this affordable is that the checks no longer run here. They run on their own
schedule and leave the document behind; this prints what they left. A `git fetch` at every
SSH login would add latency to every login and can hang on an unreachable remote.

Two rules, and they pull against each other:

* **Silent when clean**, because a message on every login gets ignored and then it is not
  a report.
* **Silent is a claim.** A clean document nobody has updated for a month describes a host
  as it was a month ago. The worst outcome available is a host that quietly stops being
  checked, which is this plan's subject in its purest form.

Both are kept by treating the document's own age as a finding past a declared bound —
the same shape `DESIGN-host-health.md` §8 settled for the fetch clock, for the same
reason.

Age is not the only way a fresh document can fail to describe this host. The producer
runs on a timer here, so a document can outlive a **reboot**: collected minutes ago,
`ok`, and entirely about the kernel that is no longer running. A kernel mismatch is
therefore reported in its own right, independently of age.

**Nothing here raises.** It is called from a login shell, so a traceback costs the user
their prompt, and that is worse than any report it might have printed. Every branch ends
in a string.

Design: CLAUDE/Plan/00109-desktop-drift-detection-and-fedora-desktop-panel/DESIGN-panel.md
"""

from __future__ import annotations

import argparse
import datetime
import hashlib
import os
import pathlib
import shlex
import sys
from typing import TextIO

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from helpers.host_health import probe, status_document
from helpers.play_ledger import check_freshness, freshness, ledger, repo

#: The command that prints this report on demand (Plan 00136). Installed by
#: `play-host-health-login-report.yml` into the user's `~/.local/bin`; the panel builds
#: the same path from the same name to open it in a terminal, and
#: `helpers/gnome/check_panel_contract.py` compares the two declarations.
ON_DEMAND_COMMAND = "fedora-desktop-health"

#: Beside the status document: the day and the message last shown in full, so a
#: login shell can tell "the same findings, again" from "something changed".
STAMP_FILE_NAME = "host-health-shown"

#: How old the document may be before its age is itself reported. Declared, not buried in
#: a branch, because it is a judgement about how often a host is expected to be checked
#: and a reader has to be able to find it. Generous: the desktop producer runs once per
#: graphical login, so a laptop left shut over a long weekend must not cry stale.
STALE_AFTER_DAYS = 14

#: How far ahead of now the document's stamp may sit before the clock itself is reported.
#: Deliberately not zero. `(now - then).days` floors, so any stamp between one second and
#: one day ahead reads as -1 — and the producer and consumer are the same host, so an NTP
#: correction of a few seconds landing between the write and the read would otherwise cry
#: "wrong clock" at every login on a perfectly healthy machine. A stamp more than a full
#: day ahead cannot be ordinary skew. Declared next to the staleness bound because it is
#: the same kind of judgement, and a reader comparing the two has to find both.
FUTURE_TOLERANCE_DAYS = 1

_HEADER = "fedora-desktop: this machine needs attention"
_NOT_CHECKED = "Not checked — these are NOT clean results, nothing is known about them:"
_RUNS_CHANGED = "every play that changed or failed since it ran here"

#: How many findings the login shell names before it only counts them.
SHOWN = 3
#: How much of one finding the login shell shows: about a terminal line.
SHOWN_WIDTH = 100
#: How the freshness check words a play that only has to run again.
_CHANGED = f" — {check_freshness.STATE_LABEL[freshness.STALE]}"

#: The play states `run.bash --changed` runs, as `play_runner.runnable` writes them into
#: the document.
_RUN_STATES = frozenset({freshness.STALE, freshness.FAILED, freshness.UNRECORDED})


def _checkout() -> str:
    """This file is `<repo>/helpers/host_health/login_message.py`: the checkout the
    command that runs here belongs to, wherever it was cloned."""
    return os.path.dirname(os.path.dirname(os.path.dirname(os.path.realpath(__file__))))


def run_changed_command(document: object, *, checkout: str) -> str:
    """`<checkout>/run.bash --changed`, ready to paste, when the document lists a play
    that command would run; `""` otherwise, or for a `plays` list this cannot read."""
    plays = document.get("plays") if isinstance(document, dict) else None
    if not isinstance(plays, list):
        return ""
    if not any(isinstance(row, dict) and row.get("state") in _RUN_STATES for row in plays):
        return ""
    return f"{shlex.quote(os.path.join(checkout, 'run.bash'))} --changed"


def _age_days(generated_at: object, now: str) -> int | None:
    """Whole days between the two stamps, or None if either cannot be read.

    None means *unknown*, and by this plan's standing rule an unknown age is not a fresh
    one — `render` reports it rather than assuming the document is current. A negative
    answer means the stamp is in the future, which `render` reports too.

    A stamp carrying no timezone designator counts as unreadable. `fromisoformat` accepts
    naive and aware forms alike, so mixing the two raises `TypeError` on the subtraction
    — out of the one function whose entire purpose is that a login shell never sees a
    traceback, and past an `except ValueError` that cannot catch it. The producer always
    writes `Z`, so a naive stamp came from another version, a hand-edit or a truncation;
    assuming UTC for it would invent an age rather than admit to not knowing one.

    `fetch_clock._parse` is immune to this by using a strict `strptime` format, which
    yields a naive datetime on both sides and so cannot mix them.
    """
    if not isinstance(generated_at, str) or not generated_at:
        return None
    try:
        then = datetime.datetime.fromisoformat(generated_at.replace("Z", "+00:00"))
        current = datetime.datetime.fromisoformat(now.replace("Z", "+00:00"))
        if then.tzinfo is None or current.tzinfo is None:
            return None
        return (current - then).days
    except (TypeError, ValueError):
        return None


def _texts(section: object, key: str) -> list[str]:
    """One group's lines, defensively.

    The document is read off disk and may have been written by a different version, or
    truncated, or hand-edited. A wrong type here must degrade to "nothing in this group"
    rather than take down the login shell.
    """
    if not isinstance(section, dict):
        return []
    lines = section.get(key)
    if not isinstance(lines, list):
        return []
    return [line for line in lines if isinstance(line, str)]


def render(document: object, *, now: str, running_kernel: str, command: str = "") -> str:
    """The message, or `""` to say nothing.

    Known faults first — something broken now outranks something merely unknown — then
    `command` (`run_changed_command`'s answer) when there is one, then the not-checked
    group under a heading that says in terms that these are not clean
    results. Keeping those two apart is the whole value of the report; a list that mixes
    them and distinguishes neither reads like a complete picture of a machine, which is
    how this plan's incident happened.
    """
    sections = document.get("sections") if isinstance(document, dict) else None
    if not isinstance(sections, dict):
        sections = {}

    # Established BEFORE the sections are read, because it decides how one of them is
    # read. See the block below the loop for why a mismatch is a finding at all; here it
    # decides whether the boot-scoped section's faults are still faults.
    #
    # The predicate itself belongs to the document, not to this consumer: the panel is
    # the other declared reader and asks the same question of the same file.
    collected_under = status_document.collected_kernel(document)
    rebooted = status_document.is_boot_stale(document, running_kernel=running_kernel)

    broken: list[str] = []
    # A SHAPE THIS CANNOT READ IS REPORTED, not quietly substituted with nothing. Every
    # `_texts` guard below answers "not a dict", "key missing", "not a list" and
    # "genuinely empty" identically — and on this surface empty means healthy, so a
    # malformed document carrying a current timestamp and a known schema read as a clean
    # host. `status_document.read` refuses to do that for an absent or unparseable file;
    # this is the same rule one layer in.
    unchecked: list[str] = list(status_document.unreadable_reasons(document))
    for name, section in sections.items():
        findings = _texts(section, "findings")
        if rebooted and name == status_document.BOOT_SCOPED_SECTION:
            # DEMOTED, not repeated. These read as present tense — "no DKMS module
            # installed for the running kernel 7.1.9" — but the text was written at
            # collection time and 7.1.9 is not what is running now. Left in the fault
            # list they put two different values for "the running kernel" on consecutive
            # lines of the same report, one of them wrong, in exactly the scenario this
            # rule exists for. Unchecked is what they now are: nobody has looked at the
            # kernel this host is on.
            unchecked.extend(findings)
        else:
            broken.extend(findings)
        unchecked.extend(_texts(section, "unchecked"))

    age = _age_days(
        document.get("generated_at") if isinstance(document, dict) else None, now
    )
    # A future stamp past the tolerance is reported unconditionally, unlike an unknown
    # one. A negative age can never reach STALE_AFTER_DAYS, so without this branch a
    # clock that ran backwards buys unlimited silence — and a wrong clock invalidates
    # every age in the document, which is worth saying even alongside real findings.
    # `fetch_clock` rejects the same condition on the sibling clock for the same reason.
    #
    # No day count in the message: `.days` floors, so the number here is a lower bound
    # rather than a measurement, and this report does not print figures it cannot stand
    # behind.
    if age is not None and age < -FUTURE_TOLERANCE_DAYS:
        unchecked.append(
            "the host status is stamped in the future, so this host's clock cannot be "
            "trusted and the age of these results is unknown"
        )
    # An unknown age is reported only when the document is otherwise silent. A document
    # that already says `unavailable` has explained itself — `status_document.read` puts
    # the reason in the self section — and adding "its age cannot be read" to that would
    # describe the same absence twice.
    elif age is None and not broken and not unchecked:
        unchecked.append(
            "the host status file gives no readable collection time, so it is not known "
            "how old these results are"
        )
    elif age is not None and age >= STALE_AFTER_DAYS:
        unchecked.append(
            f"the host status was last collected {age} days ago, so nothing here "
            f"describes this machine as it is now"
        )

    # A document can outlive a reboot on the SERVER route, where the producer runs on a
    # timer rather than at every login. A document collected under the previous kernel is
    # still fresh and can still say `ok` while every DKMS module on the box is unbuilt for
    # the kernel that actually booted — this plan's founding incident, and staleness does
    # not cover it: the document can be minutes old and still be about a different kernel.
    #
    # Both sides must be known before this is a finding. The `unavailable` shape carries
    # `kernel: ""`, and an empty running kernel means "could not tell"; neither is evidence
    # of a mismatch, and manufacturing one out of ignorance is the inverse of this plan's
    # rule and just as wrong. Read defensively for the same reason every other field here
    # is: the document may have been written by another version, or truncated.
    if rebooted:
        # FIRST in the not-checked group, because it explains the demoted lines that
        # follow it. Scoped to what it can actually claim: the ledger, play freshness
        # and installed-vs-pinned all survive a reboot unchanged, so "nothing here
        # describes the running kernel" would be an overclaim about three of the four
        # sections. Both kernels come first: the login notice cuts a finding at SHOWN_WIDTH.
        unchecked.insert(
            0,
            f"collected under kernel {collected_under}, now running {running_kernel}: "
            "the post-boot checks describe a different boot and nothing has looked at the "
            "kernel you are on",
        )

    if not broken and not unchecked:
        return ""

    lines = [_HEADER]
    lines.extend(f"  - {text}" for text in broken)
    if command:
        # Not a `  - ` line, so `item_counts` does not count the remedy as a finding.
        lines.append(f"  To run {_RUNS_CHANGED}: {command}")
    if unchecked:
        lines.append(f"  {_NOT_CHECKED}")
        lines.extend(f"  - {text}" for text in unchecked)
    return "\n".join(lines)


def read_and_render(path: str, *, now: str, running_kernel: str) -> str:
    """The whole login-shell job: read the document, render it.

    `status_document.read` already turns absent, unparseable and unknown-schema into an
    `unavailable` document rather than an empty one, so this cannot accidentally report a
    missing file as a healthy host.
    """
    return render(status_document.read(path), now=now, running_kernel=running_kernel)


def clean_statement(document: object, *, now: str) -> str:
    """What a person who ASKED is told about a clean host (Plan 00136, on demand).

    Silence is the right answer at login and the wrong one to a direct question: a
    command that prints nothing looks broken. The age is stated because "clean" is a
    claim about the moment of collection, not about now.
    """
    age = _age_days(
        document.get("generated_at") if isinstance(document, dict) else None, now
    )
    # `render` reports an unreadable age as a finding, so a clean message never reaches
    # here with `None`; a stamp inside the future tolerance floors to -1 and is today.
    if age is None or age <= 0:
        when = "today"
    elif age == 1:
        when = "yesterday"
    else:
        when = f"{age} days ago"
    return f"fedora-desktop: nothing needs attention; the host status was collected {when}."


def stamp_path(state_dir: str) -> str:
    """Where the once-a-day stamp lives: beside the status document."""
    return os.path.join(state_dir, STAMP_FILE_NAME)


def item_counts(message: str) -> tuple[int, int]:
    """`(faults, unchecked)` in a rendered message.

    Counted apart because the report's whole thesis is that they are different things:
    a line under the not-checked heading is something nobody looked at, and a reminder
    that folded it into "needs attention" would make the claim the report refuses to.
    """
    faults, unchecked = _items(message)
    return len(faults), len(unchecked)


def _items(message: str) -> tuple[list[str], list[str]]:
    """The faults and the unchecked items of a rendered message, without their bullets."""
    faults: list[str] = []
    unchecked: list[str] = []
    group = faults
    for line in message.split("\n"):
        if line.strip() == _NOT_CHECKED:
            group = unchecked
        elif line.startswith("  - "):
            group.append(line[4:])
    return faults, unchecked


def _plural(count: int, noun: str) -> str:
    return f"{count} {noun}" if count == 1 else f"{count} {noun}s"


def _is_play(fault: str) -> bool:
    return fault.startswith("playbooks/")


def _changed_play(fault: str) -> bool:
    """Whether a finding says only that a play changed since it ran, as `check_freshness`
    words it: a play to run again, and not one that failed."""
    return _is_play(fault) and _CHANGED in fault


def _play_name(fault: str) -> str:
    return pathlib.PurePosixPath(fault.partition(" — ")[0]).stem


def _notice_line(finding: str) -> str:
    """One finding on one line, a play under its bare name rather than its path."""
    if _is_play(finding):
        finding = f"{_play_name(finding)}: {finding.partition(' — ')[2]}"
    if len(finding) > SHOWN_WIDTH:
        finding = f"{finding[:SHOWN_WIDTH - 1].rstrip()}…"
    return f"  - {finding}"


def _changed_count(count: int) -> str:
    return f"{_plural(count, 'play')} changed since {'it' if count == 1 else 'they'} last ran here"


def short(message: str, *, command: str = "") -> str:
    """The login shell's notice for the full report `message`: the findings that matter most,
    a count of the rest, and the commands that show and clear them.

    Faults of the machine first, then plays that failed or are gone, then what could not be
    checked, each cut to one line. A play that only changed since it ran is counted and never
    named: there are often dozens. So the notice fits one screen whatever the report holds.
    """
    faults, unchecked = _items(message)
    changed = sum(map(_changed_play, faults))
    ranked = sorted((fault for fault in faults if not _changed_play(fault)), key=_is_play)
    ranked += [f"not checked: {text}" for text in unchecked]
    lines = [_HEADER, "", *map(_notice_line, ranked[:SHOWN])]
    if len(ranked) > SHOWN:
        lines.append(f"  - and {len(ranked) - SHOWN} more")
    if changed:
        lines.append(f"  - {_changed_count(changed)}")
    lines += ["", f"  See it all:     {ON_DEMAND_COMMAND}"]
    if command:
        lines.append(f"  Run the plays:  {command}")
    return "\n".join(lines)


def by_play(message: str) -> str:
    """The full report with its changed plays gathered under one heading, a name a line.

    Every other line stays as it is. Which files changed is left to `run.bash --changed`,
    which names them before it asks to run anything, and to the status document.
    """
    lines = message.split("\n")
    changed = [line for line in lines if line.startswith("  - ") and _changed_play(line[4:])]
    if not changed:
        return message
    kept = [line for line in lines if line not in changed]
    top = 1 + len(_items("\n".join(kept))[0])
    group = [f"  {_changed_count(len(changed))}:", *(f"    {_play_name(line[4:])}" for line in changed)]
    return "\n".join([*kept[:top], *group, *kept[top:]])


def reminder(message: str, *, command: str = "") -> str:
    """The one line a later shell gets on a day the message has already been shown,
    naming `command` too when plays have to run again, so one paste clears them."""
    faults, unchecked = item_counts(message)
    parts = []
    if faults:
        parts.append(_plural(faults, "fault"))
    if unchecked:
        parts.append(_plural(unchecked, "unchecked item"))
    line = (
        f"fedora-desktop: {' and '.join(parts)} in the health report (shown "
        f"earlier today) — run {ON_DEMAND_COMMAND} for the details"
    )
    if command:
        line += f", or {command} to run {_RUNS_CHANGED}"
    return line


def _day_of(now: str) -> str:
    return now[:10]


def _digest(message: str) -> str:
    return hashlib.sha256(message.encode("utf-8")).hexdigest()


def _read_stamp(path: str) -> tuple[str, str] | None:
    """`(day, digest)` from the stamp, or None for absent, unreadable or malformed.

    A stamp this cannot read is the same as no stamp: the cost of being wrong that way
    is one repeated report, and the cost of the other way is a finding nobody saw.
    """
    try:
        with open(path, encoding="utf-8") as handle:
            fields = handle.read().split()
    except OSError:
        return None
    if len(fields) != 2 or len(fields[1]) != 64:
        return None
    return fields[0], fields[1]


def _write_stamp(path: str, *, day: str, digest: str) -> None:
    """Record what was just shown. Failure is swallowed HERE and only here, by design:
    the caller has already printed the full report, which is the safe outcome, and a
    traceback over an unwritable state directory would cost the shell its prompt."""
    try:
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as handle:
            handle.write(f"{day} {digest}\n")
    except OSError:
        return


def once_a_day(message: str, *, stamp: str, now: str, command: str = "") -> str:
    """The short notice the first time today, the reminder after that.

    Keyed on the full message's bytes as well as the day: a document rewritten with
    different findings is news, whatever the clock says, though the notice may only count
    them, and the same findings collected again are not. A clean message is returned as is
    and leaves the stamp alone — there is nothing to be reminded of.
    """
    if not message:
        return message
    day = _day_of(now)
    digest = _digest(message)
    if _read_stamp(stamp) == (day, digest):
        return reminder(message, command=command)
    _write_stamp(stamp, day=day, digest=digest)
    return short(message, command=command)


def main(
    argv: list[str] | None = None,
    *,
    stdout: TextIO | None = None,
    now: str | None = None,
    running_kernel: str | None = None,
) -> int:
    """What the login shell runs. **Always exits 0.**

    That is not laziness about error reporting — it is the contract. A non-zero status
    from a snippet sourced by a profile can trip `set -e` in the surrounding shell, and
    a health reporter that costs the user the login to the host it reports on is worse
    than no reporter. Everything it has to say, it says on stdout.

    The whole text is the payload here, which is the documented exception to
    CLAUDE/StderrHygiene.md: nothing captures this in a `$(...)`, a human reads it.

    `now` and `running_kernel` are injection seams, defaulting to the real clock and the
    real kernel. They exist because without them this was the ONE entry point that could
    not be given the two host facts every other function here takes as arguments — so
    the tests that drive it compared a fixture stamped with one kernel against whatever
    kernel the machine happened to be running, and a fixture stamped with a fixed date
    against the real clock. That passed on the machine the fixture was written on and
    failed on a CI runner, and the date half would have failed EVERYWHERE once the
    fixture aged past STALE_AFTER_DAYS.
    """
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--state-dir",
        default=None,
        help="this host's fedora-desktop state directory; resolved from XDG by default",
    )
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument(
        "--once-a-day",
        action="store_true",
        help="login shell: a short notice once a day per report, a one-line "
        "reminder after that",
    )
    mode.add_argument(
        "--on-demand",
        action="store_true",
        help=f"{ON_DEMAND_COMMAND}: always answer, with a positive statement when clean",
    )
    parser.add_argument(
        "--stamp-dir",
        default=None,
        help="where the once-a-day stamp is kept; the state directory by default",
    )
    arguments = parser.parse_args(argv)
    out = stdout if stdout is not None else sys.stdout

    state_dir = arguments.state_dir or ledger.state_dir(
        os.environ, os.path.expanduser("~")
    )
    current = now if now is not None else repo.utc_now()
    document = status_document.read(status_document.path(state_dir))
    # The checkout this code runs from, not one written in: the login snippet and
    # `fedora-desktop-health` both run it with PYTHONPATH set to the checkout.
    command = run_changed_command(document, checkout=_checkout())
    message = render(
        document,
        now=current,
        # One definition of "the running kernel", shared with the producer, rather than a
        # second `os.uname()` here that could drift from it.
        running_kernel=(
            running_kernel if running_kernel is not None else probe.running_kernel()
        ),
        command=command,
    )
    if arguments.on_demand:
        message = by_play(message) if message else clean_statement(document, now=current)
    elif arguments.once_a_day:
        message = once_a_day(
            message,
            stamp=stamp_path(arguments.stamp_dir or state_dir),
            now=current,
            command=command,
        )
    if message:
        out.write(f"{message}\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
