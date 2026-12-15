#!/usr/bin/env python3
"""Print the laptop's ccy failover input files as JSON, for play-claude-yolo.yml.

Thin wrapper around core.py. The private input (ccy_failover_tokens and ccy_failover_sessions)
arrives as one JSON object in the environment variable named by INPUT_VARIABLE, so no session or
token name is on a command line. Invoked as a module from the repo root:

    CCY_FAILOVER_INPUT='{"tokens": {...}, "sessions": [...]}' \
        python3 -m helpers.ccy_failover_inputs.cli --pool-dir ~/.claude-tokens/ccy/tokens

stdout is the payload, one JSON object: {"lists": "<file text>", "declarations": "<file text>"}.
Only the pool's file names are read, never a token's value. Bad input exits 2 with the reason
on stderr.
"""

from __future__ import annotations

import argparse
import json
import os
import pathlib
from collections.abc import Mapping

from helpers.ccy_failover_inputs import core

INPUT_VARIABLE = "CCY_FAILOVER_INPUT"


def main(argv: list[str] | None = None, env: Mapping[str, str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--pool-dir",
        required=True,
        help="the ccy token pool, ~/.claude-tokens/ccy/tokens",
    )
    args = parser.parse_args(argv)
    env = os.environ if env is None else env
    if INPUT_VARIABLE not in env:
        parser.error(
            f"{INPUT_VARIABLE} is not set: the play passes ccy_failover_tokens and ccy_failover_sessions in it"
        )
    try:
        config = json.loads(env[INPUT_VARIABLE])
    except json.JSONDecodeError as exc:
        parser.error(f"{INPUT_VARIABLE} is not JSON: {exc}")
    if not isinstance(config, dict):
        parser.error(f"{INPUT_VARIABLE} must be a JSON object with tokens and sessions")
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
