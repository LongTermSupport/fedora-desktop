#!/usr/bin/env python3
"""Verify a deployed GNOME Shell extension is healthy, Wayland-reload-aware.

Thin side-effecting wrapper around the pure classifier in extension_state.py.
It gathers three facts and lets the classifier decide:

  1. on-disk metadata `shell-version` (what the deployed extension claims),
  2. the running GNOME Shell major version (`gnome-shell --version`),
  3. the live State from `gnome-extensions info <uuid>`.

Why a helper and not a shell block: the decision is non-trivial (distinguish a
genuine version mismatch / load ERROR — which must fail the play — from the
benign "fixed on disk, pending a Wayland logout" case — which must not), and
this repo's rule is that complex logic goes in a tested helper, not inline YAML
(see helpers/CLAUDE.md). Invoked from the play as a module from the repo root:

    python3 -m helpers.gnome.verify_extension --uuid <uuid>
"""

from __future__ import annotations

import argparse
import json
import os
import pathlib
import subprocess
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from helpers.gnome import extension_state, session_bus


def _metadata_shell_versions(extensions_dirs: list[str], uuid: str) -> list[str]:
    """The `shell-version` list from the first directory holding this extension.

    The search path is a list because the play verifies BOTH the user's extensions
    and the DNF-installed system ones, which live in different directories.
    """
    for extensions_dir in extensions_dirs:
        path = os.path.join(extensions_dir, uuid, "metadata.json")
        if os.path.isfile(path):
            with open(path, encoding="utf-8") as handle:
                data = json.load(handle)
            versions = data.get("shell-version", [])
            # metadata may list integers or strings; normalise for comparison.
            return [str(v) for v in versions]

    # No remedy is named on purpose. This helper is run over every UUID the play
    # deploys, from three different install routes, so any single "run step X"
    # instruction would be wrong for most of them — it said "run the Deploy Custom
    # Extension play step" while covering seven extensions that step never touches.
    searched = ", ".join(extensions_dirs)
    sys.exit(
        f"ERROR: {uuid}/metadata.json not found under any of: {searched} — the "
        "extension is not deployed, so its runtime state cannot be verified."
    )


# gnome-extensions' words (C locale) for its two "no" answers.
_NO_SHELL = "Failed to connect to GNOME Shell"
_NO_SUCH_EXTENSION = "doesn't exist"


def _c_locale(env: dict[str, str]) -> dict[str, str]:
    """`env` with gnome-extensions' messages untranslated, so its answers can be read."""
    return {**env, "LC_ALL": "C"}


def _shell_major(env: dict[str, str]) -> str | None:
    """Running GNOME major (e.g. "50"). Called only once a session is known to exist,
    so gnome-shell is there: a failure of `--version` has no "no" to give and stops the
    verification instead of leaving the running major unknown."""
    result = subprocess.run(
        ["gnome-shell", "--version"], text=True, capture_output=True, env=env, check=True
    )
    if not result.stdout.strip():
        sys.exit("ERROR: gnome-shell --version printed nothing; the running major is unknown.")
    # "GNOME Shell 50.1" -> "50"
    token = result.stdout.strip().split()[-1]
    return token.split(".")[0] or None


def _session_available(bus: session_bus.SessionBus, env: dict[str, str]) -> bool:
    """Whether a GNOME Shell is there to answer at all.

    An INDEPENDENT probe, and the reason this function exists. `gnome-extensions
    info <uuid>` exits non-zero for two completely different reasons — there is no
    session, and the shell has no record of that UUID — and reading the second as
    the first is what let a fresh install report "no session" for eight extensions
    that were sitting on disk in a live session (Plan 00110's finding, Plan 00112's
    fix). `list` takes no UUID, so it can only fail for the first reason.
    """
    # check=False is deliberate: `list` exits 2 with "Failed to connect to GNOME Shell"
    # (extensions-tool command-list.c) when there is no shell, and that is the answer
    # "no session". The same 2 comes with other words for its own failures, and
    # dbus-run-session has failures of its own, so only those words are "no".
    result = subprocess.run(
        [*bus.prefix, "gnome-extensions", "list"],
        text=True,
        capture_output=True,
        env=_c_locale(env),
        check=False,
    )
    if result.returncode == 0:
        return True
    if result.returncode == 2 and _NO_SHELL in result.stderr:
        return False
    sys.exit(
        f"ERROR: gnome-extensions list failed (exit {result.returncode}) without saying "
        f"there is no GNOME Shell: {result.stderr.strip()}"
    )


def _live_state(
    uuid: str, bus: session_bus.SessionBus, env: dict[str, str]
) -> tuple[bool, str | None]:
    """Return (known_to_shell, state). Call only once a session is known to exist."""
    # check=False is deliberate: `info` exits 2 with 'Extension "UUID" doesn't exist'
    # (extensions-tool command-info.c) when the shell has no record of the UUID, which
    # is a RESULT. Any other failure is raised.
    result = subprocess.run(
        [*bus.prefix, "gnome-extensions", "info", uuid],
        text=True,
        capture_output=True,
        env=_c_locale(env),
        check=False,
    )
    if result.returncode == 2 and _NO_SUCH_EXTENSION in result.stderr:
        return False, None
    if result.returncode != 0:
        sys.exit(
            f"ERROR: gnome-extensions info {uuid} failed (exit {result.returncode}) "
            f"without saying the shell has no such extension: {result.stderr.strip()}"
        )
    state: str | None = None
    for line in result.stdout.splitlines():
        stripped = line.strip()
        if stripped.startswith("State:"):
            state = stripped.split(":", 1)[1].strip()
            break
    return True, state


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--uuid", required=True, help="Extension UUID to verify.")
    parser.add_argument(
        "--extensions-dir",
        action="append",
        metavar="DIR",
        help=(
            "Directory to search for the extension; repeatable, searched in order. "
            "Defaults to the user's local extensions dir."
        ),
    )
    args = parser.parse_args(argv)

    bus = session_bus.current()
    env = session_bus.env_for(bus, os.environ)
    extensions_dirs = args.extensions_dir or [
        os.path.expanduser("~/.local/share/gnome-shell/extensions")
    ]
    metadata_versions = _metadata_shell_versions(extensions_dirs, args.uuid)

    session_available = _session_available(bus, env)
    known_to_shell, live_state = (
        _live_state(args.uuid, bus, env) if session_available else (False, None)
    )
    shell_major = _shell_major(env) if session_available else None

    verdict = extension_state.classify(
        uuid=args.uuid,
        session_available=session_available,
        live_state=live_state,
        shell_major=shell_major,
        metadata_shell_versions=metadata_versions,
        known_to_shell=known_to_shell,
    )

    prefix = "EXT-FAIL" if verdict.is_failure else "EXT-OK"
    print(f"{prefix} [{verdict.verdict.value}] {verdict.message}")
    return verdict.exit_code


if __name__ == "__main__":
    raise SystemExit(main())
