#!/usr/bin/env python3
"""Print a host's ccy failover input files as JSON, for play-claude-yolo.yml.

Thin wrapper around core.py. The private input (ccy_failover_tokens and ccy_failover_sessions)
arrives as one JSON object on stdin: the play's command module passes it with `stdin:`, which
travels in the module's arguments. An `environment:` value would be put on the /bin/sh line
Ansible runs, where `ps` shows it. Invoked as a module from the repo root:

    python3 -m helpers.ccy_failover_inputs.cli --pool-dir ~/.claude-tokens/ccy/tokens < input.json

stdout is the payload, one JSON object: {"lists": "<file text>", "declarations": "<file text>"}.
Only the pool's file names are read, never a token's value. Bad input exits 2 with the reason
on stderr, naming only the item that is wrong.
"""

from __future__ import annotations

import argparse
import json
import pathlib
import sys
from typing import TextIO

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from helpers.ccy_failover_inputs import core


def main(argv: list[str] | None = None, stdin: TextIO | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--pool-dir",
        required=True,
        help="the ccy token pool, ~/.claude-tokens/ccy/tokens",
    )
    args = parser.parse_args(argv)
    text = (sys.stdin if stdin is None else stdin).read()
    if not text.strip():
        parser.error(
            "stdin is empty: the play passes ccy_failover_tokens and ccy_failover_sessions on it"
        )
    try:
        config = json.loads(text)
    except json.JSONDecodeError as exc:
        parser.error(f"the input on stdin is not JSON: {exc}")
    if not isinstance(config, dict):
        parser.error(
            "the input on stdin must be a JSON object with tokens and sessions"
        )
    pool = pathlib.Path(args.pool_dir)
    if not pool.is_dir():
        parser.error(f"the token pool {pool} is not a directory")
    try:
        rendered = core.render(
            config, sorted(p.name for p in pool.iterdir() if p.is_file())
        )
    except ValueError as exc:
        parser.error(str(exc))
    print(json.dumps(rendered._asdict()))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
