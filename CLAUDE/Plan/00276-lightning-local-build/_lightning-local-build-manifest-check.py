#!/usr/bin/env -S python3 -I
"""Checks for deploy.bash (Plan 00276), run on the host while it builds Lightning.

  manifest <url> <commit> <json>   <json> holds `flatpak-builder --show-manifest` output; the
                                   lightning module must have exactly one git source, <url> at
                                   <commit>.
  crates <checker> <lock> <list>   runs the upstream commit's own crate-list checker on its
                                   Cargo.lock and crate list (the Flatpak build is offline).
  lightning-commit <json>          <json> is an installed build's files/manifest.json; prints
                                   the commit of the lightning module's one git source.

Exits 1 naming what differs, 2 on bad usage. Tests: test_lightning_manifest_check.py.
"""

import json
import subprocess
import sys
from pathlib import Path


def check_manifest(url: str, commit: str, parsed: str) -> int:
    manifest = json.loads(Path(parsed).read_text(encoding="utf-8"))
    mods = [
        m
        for m in manifest["modules"]
        if isinstance(m, dict) and m.get("name") == "lightning"
    ]
    if len(mods) != 1:
        print(f"expected one lightning module, found {len(mods)}", file=sys.stderr)
        return 1
    git = [
        s for s in mods[0]["sources"] if isinstance(s, dict) and s.get("type") == "git"
    ]
    want = {"type": "git", "url": url, "commit": commit}
    if git != [want]:
        print(
            f"the lightning git source is {git!r}, expected {want!r}", file=sys.stderr
        )
        return 1
    print(f"    flatpak-builder reads the lightning source as {url} at {commit}")
    return 0


def lightning_commit(built: str) -> int:
    manifest = json.loads(Path(built).read_text(encoding="utf-8"))
    commits = [
        s.get("commit")
        for m in manifest["modules"]
        if isinstance(m, dict) and m.get("name") == "lightning"
        for s in m.get("sources", [])
        if isinstance(s, dict) and s.get("type") == "git"
    ]
    if len(commits) != 1 or not isinstance(commits[0], str):
        print(
            f"expected one lightning git source with a commit in {built}, found {commits!r}",
            file=sys.stderr,
        )
        return 1
    print(commits[0])
    return 0


def check_crates(checker: str, lock: str, crate_list: str) -> int:
    return subprocess.run(
        [sys.executable, "-I", checker, lock, crate_list], check=False
    ).returncode


def main() -> int:
    args = sys.argv[1:]
    if len(args) == 4 and args[0] == "manifest":
        return check_manifest(args[1], args[2], args[3])
    if len(args) == 4 and args[0] == "crates":
        return check_crates(args[1], args[2], args[3])
    if len(args) == 2 and args[0] == "lightning-commit":
        return lightning_commit(args[1])
    print(__doc__, file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main())
