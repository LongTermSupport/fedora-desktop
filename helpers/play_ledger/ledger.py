"""Pure logic for the host play-run ledger (Plan 00109, Task 1.2).

The ledger answers the one question the repo cannot answer about itself: which
plays have actually been run on this host, and against which version of
themselves. Every drift check in Phase 2 is a comparison against that answer, so
a ledger that is silently wrong makes every check downstream silently wrong —
which is why nothing here skips a malformed record, and why a reader refuses a
schema it does not understand rather than misreading it.

Design and the reasoning behind each field:
CLAUDE/Plan/00109-desktop-drift-detection-and-fedora-desktop-panel/DESIGN-play-ledger.md

No I/O. The side-effecting half — the append, the sentinel, the callback plugin
that drives them — is `store.py`.
"""

from __future__ import annotations

import json
import os
import re
import shlex
from collections.abc import Iterable, Iterator, Mapping
from typing import Any

SCHEMA = 1

#: What a play run can have ended as. Anything else is a caller bug, not a state.
OUTCOMES = frozenset({"ok", "failed", "unreachable"})

_COMMIT_RE = re.compile(r"^[0-9a-f]{40}$")
_TIMESTAMP_RE = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$")
_SHA256_RE = re.compile(r"^[0-9a-f]{64}$")

_RUN_FIELDS = (
    "schema",
    "play",
    "name",
    "commit",
    "dirty",
    "dirty_paths",
    "dirty_paths_truncated",
    "narrowed",
    "play_sha256",
    "outcome",
    "changed",
    "started",
    "finished",
)


#: The directory name under `$XDG_STATE_HOME`. Named rather than inline because the panel
#: is a second process in a second language computing the same path from `GLib`, so this
#: is interface, and `helpers/gnome/check_panel_contract.py` compares the two halves. A
#: disagreement here does not announce itself: the panel would read an absent document and
#: report `unavailable` for ever, which by design reads exactly like a producer that has
#: never run.
STATE_DIR_NAME = "fedora-desktop"


def state_dir(environ: dict[str, str] | Any, home: str) -> str:
    """This host's `fedora-desktop` state directory: `$XDG_STATE_HOME/fedora-desktop`.

    Host state, never repo state — it must not be committable, and it must
    survive a re-clone, because a re-clone must not reset the host's memory of
    what has been run on it.

    The ledger is one thing kept here; `host_health.status_document` is another. Both
    resolve the location through this function rather than each spelling out the XDG
    rule, so a host cannot end up with two state trees because one of them fell back
    differently.
    """
    state_home = (environ.get("XDG_STATE_HOME") or "").strip()
    if state_home and not state_home.startswith("/"):
        raise ValueError(
            f"XDG_STATE_HOME={state_home!r} is not absolute; this host's state location "
            "would then depend on the cwd of whoever ran the play"
        )
    if not state_home:
        state_home = os.path.join(home, ".local", "state")
    return os.path.join(state_home, STATE_DIR_NAME)


def ledger_dir(environ: dict[str, str] | Any, home: str) -> str:
    """The ledger directory: `$XDG_STATE_HOME/fedora-desktop/play-ledger`."""
    return os.path.join(state_dir(environ, home), "play-ledger")


def runs_path(base: str) -> str:
    """The append-only record file."""
    return os.path.join(base, "runs.jsonl")


def sentinel_path(base: str) -> str:
    """The marker that says the ledger has a hole and must not be trusted.

    A callback cannot fail an Ansible run — Ansible catches exceptions raised
    inside one and carries on — so a write failure is RECORDED here instead, and
    Phase 2's checks refuse to answer while it exists. That turns an unfailable
    hook into a failable check.
    """
    return os.path.join(base, "BROKEN")


def cleared_path(base: str) -> str:
    """The marker that says a hole was CLEARED, and so the record set is a lower bound.

    Clearing the sentinel above stops the ledger being *known-broken*. It does not
    recover the rows that were never written, and nothing can — so from that moment
    "this play has no record" stops meaning "this play has never run here" and starts
    meaning "no record, and some records are missing".

    Without this, clearing silently turned an OPEN question into a confident wrong
    answer: `plays_run_here` went from None to a partial set, and every pin whose play
    was in the hole was then skipped rather than reported. The sentinel was the
    declaration that the question was open, and deleting a declaration is not the same
    as answering it.

    This is deliberately permanent and the cost is bounded in the safe direction: it
    only ever means MORE pins are reported, never fewer.
    """
    return os.path.join(base, "CLEARED")


#: The `ansible-playbook` options that narrow a run to part of a play, each with the flag
#: that spells it. A run with any of them did not cover the whole play, so it never decides
#: the play's state (issue #278). List-valued options are the tag lists; `step` (which lets
#: the operator skip any task) is a switch, recorded as True.
NARROWING_FLAGS = {
    "tags": "--tags",
    "skip_tags": "--skip-tags",
    "limit": "--limit",
    "start_at_task": "--start-at-task",
    "step": "--step",
}
_NARROWING_LISTS = frozenset({"tags", "skip_tags"})
_NARROWING_SWITCHES = frozenset({"step"})


def _require(condition: bool, message: str) -> None:
    if not condition:
        raise ValueError(message)


def _validated_narrowing(narrowed: Mapping[str, Any]) -> dict[str, Any]:
    """`narrowed` checked against NARROWING_FLAGS, with each tag list sorted."""
    checked: dict[str, Any] = {}
    for option, value in narrowed.items():
        _require(option in NARROWING_FLAGS,
                 f"unknown narrowing option {option!r}; expected one of {sorted(NARROWING_FLAGS)}")
        if option in _NARROWING_LISTS:
            _require(isinstance(value, list) and bool(value)
                     and all(isinstance(tag, str) and tag for tag in value),
                     f"{option} must be a non-empty list of tags, got {value!r}")
            checked[option] = sorted(value)
        elif option in _NARROWING_SWITCHES:
            _require(value is True, f"{option} is a switch and is recorded as true, got {value!r}")
            checked[option] = True
        else:
            _require(isinstance(value, str) and bool(value),
                     f"{option} must be a non-empty string, got {value!r}")
            checked[option] = value
    return checked


def is_full_run(record: Mapping[str, Any]) -> bool:
    """Whether a run covered its whole play. A record from before narrowing was kept says
    nothing about it, and reads as full: that is how every such run was judged."""
    return not record.get("narrowed")


def describe_narrowing(narrowed: Mapping[str, Any]) -> str:
    """The narrowing as the command line spelled it, for a person to read."""
    words = []
    for option, flag in NARROWING_FLAGS.items():
        if option not in narrowed:
            continue
        value = narrowed[option]
        if option in _NARROWING_SWITCHES:
            words.append(flag)
        elif option in _NARROWING_LISTS:
            words.append(f"{flag} {','.join(value)}")
        else:
            words.append(f"{flag} {shlex.quote(value)}")
    return " ".join(words)


def build_record(
    *,
    play: str,
    name: str,
    commit: str,
    dirty: bool,
    play_sha256: str,
    outcome: str,
    changed: int,
    started: str,
    finished: str,
    dirty_paths: Iterable[str] = (),
    dirty_paths_truncated: bool = False,
    narrowed: Mapping[str, Any] | None = None,
) -> dict[str, Any]:
    """One validated run record. Every constraint here is a thing Phase 2 relies on.

    `dirty_paths` are the checkout's uncommitted paths (`repo.dirty_state`), and
    `dirty_paths_truncated` says the list was cut. `dirty` stays, so a reader from before
    the paths were kept still reads a dirty run as dirty; it must agree with them.
    `narrowed` holds the options that narrowed the run (NARROWING_FLAGS), empty for a full run.
    """
    narrowing = _validated_narrowing(narrowed or {})
    _require(bool(play) and not play.startswith("/"), f"play must be repo-relative, got {play!r}")
    _require(outcome in OUTCOMES, f"unknown outcome {outcome!r}; expected one of {sorted(OUTCOMES)}")
    _require(bool(_COMMIT_RE.match(commit)), f"commit must be a 40-hex sha, got {commit!r}")
    _require(bool(_SHA256_RE.match(play_sha256)), f"play_sha256 must be a 64-hex sha, got {play_sha256!r}")
    # A string here is truthy, so every run would record as dirty and the reason
    # play_sha256 exists at all would become unreadable.
    _require(isinstance(dirty, bool), f"dirty must be a bool, got {type(dirty).__name__}")
    paths = list(dirty_paths)
    for path in paths:
        _require(isinstance(path, str) and bool(path) and not path.startswith("/"),
                 f"a dirty path must be repo-relative, got {path!r}")
    paths.sort()
    _require(isinstance(dirty_paths_truncated, bool), "dirty_paths_truncated must be a bool")
    # A dirty run naming no path would clear every play; a clean one naming paths is a lie.
    _require(dirty == (bool(paths) or dirty_paths_truncated),
             f"dirty={dirty} disagrees with {len(paths)} dirty paths (truncated={dirty_paths_truncated})")
    _require(isinstance(changed, int) and not isinstance(changed, bool), "changed must be an int")
    for label, value in (("started", started), ("finished", finished)):
        _require(bool(_TIMESTAMP_RE.match(value)), f"{label} must be UTC ISO 8601, got {value!r}")

    return {
        "schema": SCHEMA,
        "play": play,
        "name": name,
        "commit": commit,
        "dirty": dirty,
        "dirty_paths": paths,
        "dirty_paths_truncated": dirty_paths_truncated,
        "narrowed": narrowing,
        "play_sha256": play_sha256,
        "outcome": outcome,
        "changed": changed,
        "started": started,
        "finished": finished,
    }


def genesis_record(*, commit: str, at: str) -> dict[str, Any]:
    """The record written when the ledger is created.

    Nothing is backfilled: a play with no record has not been run here since this
    record was written, which is all "no record" says. It may have run before that, or
    not through run.bash (issue #711); `changed_plays` looks at its deployed files for
    those runs. This record's `at` is when the ledger's evidence begins.
    """
    _require(bool(_COMMIT_RE.match(commit)), f"commit must be a 40-hex sha, got {commit!r}")
    _require(bool(_TIMESTAMP_RE.match(at)), f"at must be UTC ISO 8601, got {at!r}")
    return {"schema": SCHEMA, "kind": "genesis", "commit": commit, "at": at}


def forget_record(*, play: str, at: str) -> dict[str, Any]:
    """The record that drops a play's runs up to `at` from every fold (issue #278).

    The operator's route out for a play whose last run failed on a host where it cannot
    apply: without it the play stays due for ever. Appended, never a rewrite of the file,
    so the history it sets aside is still there to read.
    """
    _require(bool(play) and not play.startswith("/"), f"play must be repo-relative, got {play!r}")
    _require(bool(_TIMESTAMP_RE.match(at)), f"at must be UTC ISO 8601, got {at!r}")
    return {"schema": SCHEMA, "kind": "forget", "play": play, "at": at}


def serialise(record: dict[str, Any]) -> str:
    """One record as one line. Keys sorted so two runs diff cleanly."""
    return json.dumps(record, sort_keys=True, separators=(",", ":")) + "\n"


def fold_latest(lines: Iterable[str]) -> dict[str, dict[str, Any]]:
    """The most recent run record per play, full or narrowed: what has run here.

    Decided by `finished`, not by position: the file is appended to by concurrent
    runs, so its order is not run order. A play's runs up to a `forget_record` of it
    are dropped.

    A corrupt line or an unknown schema raises. Skipping either would let the
    fold answer from a history it knows is incomplete, which is precisely the
    silently-wrong-check failure this ledger exists to prevent.
    """
    return _fold(lines, full_only=False)


def fold_latest_full(lines: Iterable[str]) -> dict[str, dict[str, Any]]:
    """The most recent FULL run record per play: what decides whether a play is current.

    A run narrowed by --tags, --limit and the like covered part of the play, so it says
    nothing about the rest (issue #278). A play only ever run narrowed is absent here.
    """
    return _fold(lines, full_only=True)


def recorded_plays(lines: Iterable[str]) -> frozenset[str]:
    """Every play any run or forget record names, narrowed or forgotten as it may be: the
    plays the ledger knows of here, which `changed_plays` never judges as unrecorded
    (issue #323). Raises as the folds do."""
    return frozenset(record["play"] for record in _records(lines))


def _fold(lines: Iterable[str], *, full_only: bool) -> dict[str, dict[str, Any]]:
    latest: dict[str, dict[str, Any]] = {}
    forgotten: dict[str, str] = {}
    for record in _records(lines):
        play = record["play"]
        if record.get("kind") == "forget":
            forgotten[play] = max(forgotten.get(play, ""), record.get("at", ""))
            continue
        if full_only and not is_full_run(record):
            continue
        seen = latest.get(play)
        if seen is None or record.get("finished", "") > seen.get("finished", ""):
            latest[play] = record
    return {play: record for play, record in latest.items()
            if play not in forgotten or record.get("finished", "") > forgotten[play]}


def _records(lines: Iterable[str]) -> Iterator[dict[str, Any]]:
    """Every run and forget record, validated; genesis records and blank lines skipped."""
    for number, line in enumerate(lines, start=1):
        stripped = line.strip()
        if not stripped:
            continue
        try:
            record = json.loads(stripped)
        except json.JSONDecodeError as error:
            raise ValueError(
                f"ledger line {number} is not valid JSON ({error}); the ledger has a "
                "hole and cannot be read as complete"
            ) from error

        schema = record.get("schema")
        if schema != SCHEMA:
            raise ValueError(
                f"ledger line {number} declares schema {schema!r}, this reader "
                f"understands {SCHEMA}; refusing to misread it"
            )
        if record.get("kind") == "genesis":
            continue

        play = record.get("play")
        if not isinstance(play, str) or not play:
            raise ValueError(f"ledger line {number} has no 'play'")
        yield record


def recorded_dirty_paths(record: dict[str, Any]) -> tuple[str, ...] | None:
    """The paths a run's checkout had uncommitted: none for a clean run, or None when the
    record cannot name them all.

    The one reader of a record's `dirty`: a play is stale for dirtiness only when one of
    these paths is among its own inputs, so a stray file no play reads stales nothing. None
    is the cautious answer, read as "any input may have been dirty": a record from before the
    paths were kept (`dirty: true` alone), a list cut at the limit, or one it cannot read.
    """
    dirty = record.get("dirty")
    if dirty is False:
        return ()
    paths = record.get("dirty_paths")
    if (dirty is not True or record.get("dirty_paths_truncated") is not False
            or not isinstance(paths, list) or not paths
            or not all(isinstance(path, str) and path for path in paths)):
        return None
    return tuple(paths)


def run_fields() -> tuple[str, ...]:
    """The field names of a run record, for callers asserting the shape."""
    return _RUN_FIELDS
