#!/usr/bin/env python3
"""Print agents.slice's MemoryMax and MemoryHigh in MiB as JSON, for play-claude-yolo.yml.

Thin wrapper around core.py. Invoked as a module from the repo root:

    python3 -m helpers.agents_slice.cli --ram-mb 26000 --profile server

stdout is the payload, one JSON object: {"max_mb": <n>, "high_mb": <n>}. A bad argument
exits 2 with the reason on stderr.
"""

from __future__ import annotations

import argparse
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from helpers.agents_slice import core


def _optional_int(text: str) -> int | None:
    return int(text) if text != "" else None


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--ram-mb", type=int, required=True, help="the machine's RAM (memtotal_mb)")
    parser.add_argument("--profile", required=True, help="provisioning_profile: desktop or server")
    parser.add_argument("--reserve-mb", type=_optional_int, default=None,
                        help="ccy_agents_slice_reserve_mb, or empty for the profile's: MiB kept outside")
    parser.add_argument("--extra-reserve-mb", type=int, default=0,
                        help="ccy_agents_slice_extra_reserve_mb: MiB more kept outside the slice")
    parser.add_argument("--override-mb", type=_optional_int, default=None,
                        help="ccy_agents_slice_memory_max_mb, or empty for none: the max, as given")
    args = parser.parse_args(argv)
    try:
        limits = core.slice_limits(
            args.ram_mb, args.profile, args.extra_reserve_mb, args.override_mb, args.reserve_mb
        )
    except ValueError as exc:
        parser.error(str(exc))
    print(json.dumps(limits._asdict()))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
