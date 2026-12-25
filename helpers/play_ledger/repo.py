"""Git and filesystem facts for one play-ledger record (Plan 00109, Task 1.2).

Some of a record's fields describe the checkout the play ran from rather than
the play itself: `commit`, `dirty` with the paths that were dirty, and `play_sha256`. They are gathered here so
the Ansible callback plugin stays a pure adapter — `ansible` is not importable
by the interpreter that runs the tests, so anything left in the plugin is
untested by construction.

Every git call names the repo root with `-C`. A callback's working directory is
wherever the operator happened to be, and asking git about that would answer
about a different repository or none.

Design: CLAUDE/Plan/00109-desktop-drift-detection-and-fedora-desktop-panel/DESIGN-play-ledger.md
"""

from __future__ import annotations

import datetime
import hashlib
import os
import re
import subprocess
from collections.abc import Callable, Mapping
from typing import NamedTuple

#: How many dirty paths a record names. Past it the list is cut and flagged as cut, and a
#: cut list clears no play: the missing paths could be any play's inputs.
DIRTY_PATHS_LIMIT = 50

#: Read size for hashing. A play file is small; this just avoids assuming so.
CHUNK_BYTES = 65536

_COMMIT_RE = re.compile(r"^[0-9a-f]{40}$")

Runner = Callable[..., subprocess.CompletedProcess]


def own_repository_env(env: Mapping[str, str] | None = None) -> dict[str, str]:
    """`env`, by default the process's own, without GIT_DIR and GIT_WORK_TREE. With either set git answers
    for the repository it names and calls any directory the top, whatever `-C` says (issue #752)."""
    return {name: value for name, value in (os.environ if env is None else env).items()
            if name not in ("GIT_DIR", "GIT_WORK_TREE")}


def require_top(repo_root: str, *, run: Runner = subprocess.run, env: Mapping[str, str] | None = None,
                timeout: float | None = None) -> None:
    """Raise ValueError unless `repo_root` is the top of a git checkout of its own."""
    asked = run(["git", "-C", repo_root, "rev-parse", "--show-prefix"], check=False, capture_output=True,
                text=True, timeout=timeout, env=own_repository_env(env))
    if asked.returncode != 0:
        raise ValueError(f"git rev-parse in {repo_root!r} failed: {asked.stderr.strip()}")
    if asked.stdout.strip():
        raise ValueError(f"{repo_root!r} is inside a git checkout, not the top of one")


def _git(repo_root: str, arguments: list[str], run: Runner) -> str:
    result = run(
        ["git", "-C", repo_root, *arguments],
        check=True,
        capture_output=True,
        text=True,
        env=own_repository_env(),
    )
    return result.stdout


def head_commit(repo_root: str, *, run: Runner = subprocess.run) -> str:
    """The full 40-hex HEAD sha.

    Abbreviated output is refused rather than accepted: Phase 2 joins records to
    commits by exact match, and a short sha would fail every one of those joins
    while looking like a valid value.

    A `repo_root` inside another checkout is refused the same way: git would answer with that
    checkout's HEAD, and `--show-prefix` then prints a line before the sha (issue #752).
    """
    commit = _git(repo_root, ["rev-parse", "--show-prefix", "HEAD"], run).strip()
    if not _COMMIT_RE.match(commit):
        raise ValueError(f"git rev-parse HEAD in {repo_root!r} gave {commit!r}, not a 40-hex sha (a line before the "
                         "sha is the path from the top of the checkout git found)")
    return commit


class DirtyState(NamedTuple):
    """The checkout's uncommitted paths, sorted, and whether the list was cut at the limit."""

    paths: tuple[str, ...]
    truncated: bool

    @property
    def dirty(self) -> bool:
        return bool(self.paths) or self.truncated


def dirty_state(repo_root: str, *, run: Runner = subprocess.run,
                limit: int = DIRTY_PATHS_LIMIT) -> DirtyState:
    """Which paths the checkout has uncommitted: modified, staged or untracked.

    The paths, not one flag for the whole checkout: a stray file no play reads must not make
    every play's run read as dirty (the judge asks whether a dirty path is among a play's own
    inputs). Untracked counts deliberately: a play file that exists only in the working tree
    is exactly the case `play_sha256` was added to catch. Every untracked file is listed, never
    its folder, and renames are off, so each entry is one path. An entry it cannot read raises.
    """
    output = _git(repo_root, ["status", "--porcelain=v1", "-z", "--no-renames",
                              "--untracked-files=all"], run)
    paths = set()
    for entry in output.split("\0"):
        if not entry:
            continue
        if len(entry) < 4 or entry[2] != " ":
            raise ValueError(f"git status in {repo_root!r} gave an entry it cannot read: {entry!r}")
        paths.add(entry[3:])
    ordered = sorted(paths)
    return DirtyState(paths=tuple(ordered[:limit]), truncated=len(ordered) > limit)


def sha256_file(path: str) -> str:
    """The play file's hash, as executed. A missing file raises."""
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        while chunk := handle.read(CHUNK_BYTES):
            digest.update(chunk)
    return digest.hexdigest()


def utc_now() -> str:
    """Now, in the one timestamp format `ledger.build_record` accepts."""
    return datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
