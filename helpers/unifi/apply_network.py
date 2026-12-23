"""Check or apply desired access-point radio state on the local UniFi controller.

Reads the admin password from the first line of stdin and the desired state as JSON
from the rest (a play passes the vaulted password, a newline and `network.yml` through
`to_json`, all on its task's `stdin:`), and talks to the controller's API. Never the
environment: a play's `environment:` is rendered onto a command line any local user can
read (CLAUDE/QA.md "secret-in-argv"). `--check` only reports; `--apply` first adopts each device listed under `adopt`
that is awaiting adoption (the controller then provisions it: a switch may restart its
ports and with them any PoE-powered devices), then sends each changed device's radio
table, which makes the controller re-provision that access point (its radios restart).

Marker lines on stdout, for the play's changed_when/failed_when:
  UNIFI-ADOPT <device> <mac>   (a listed device is awaiting adoption)
  UNIFI-ADOPTED <device>       (apply: adoption sent)
  UNIFI-DIFF <device> <band> <field>: <current> -> <desired>
  UNIFI-PENDING <n>      (check: n devices would change)
  UNIFI-APPLIED <device> (apply: one device sent)
  UNIFI-CHANGED          (apply: at least one device sent)
  UNIFI-NO-CHANGES       (nothing differs)

`--settled` asks whether the devices are RUNNING the desired state, which they are
only once the controller has provisioned them; an apply returns before that. It
exits 0 with UNIFI-SETTLED, or 3 with one UNIFI-UNSETTLED <reason> line per gap,
so a play can retry it until the devices have caught up.

Usage: python3 -m helpers.unifi.apply_network (--check | --apply | --settled)
           [--url URL] [--user NAME] < password-line-then-desired.json
"""

import argparse
import json
import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from helpers.unifi.client import UnifiClient
from helpers.unifi.desired import DesiredStateError, plan_adoptions, plan_changes, unsettled
from helpers.stdin_text import stdin_text

DEFAULT_URL = "https://localhost:8443"
DEFAULT_USER = "unifi-admin"


def main(argv, stdin, stdout, stderr, client_factory=UnifiClient):
    parser = argparse.ArgumentParser(prog="apply_network")
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument("--check", action="store_true", help="report differences only")
    mode.add_argument("--apply", action="store_true", help="send the differences")
    mode.add_argument("--settled", action="store_true",
                      help="exit 0 once the devices are running the desired state, else 3")
    parser.add_argument("--url", default=DEFAULT_URL)
    parser.add_argument("--user", default=DEFAULT_USER)
    args = parser.parse_args(argv)

    password = stdin_text.read_line(stdin, prog=parser.prog).removesuffix("\n")
    if not password:
        print("no UniFi admin password on the first line of stdin; the play passes the vaulted"
              " password there, before the desired state", file=stderr)
        return 2

    desired = json.load(stdin)
    client = client_factory(args.url, args.user, password)
    client.login()
    devices = client.get("stat/device")
    try:
        if args.settled:
            reasons = unsettled(devices, desired)
        else:
            adoptions = plan_adoptions(devices, desired)
            changes = plan_changes(devices, desired)
    except DesiredStateError as error:
        print(f"desired state does not fit the controller's devices: {error}", file=stderr)
        return 1

    if args.settled:
        for reason in reasons:
            print(f"UNIFI-UNSETTLED {reason}", file=stdout)
        if reasons:
            return 3
        print("UNIFI-SETTLED", file=stdout)
        return 0

    if not adoptions and not changes:
        print("UNIFI-NO-CHANGES", file=stdout)
        return 0
    for name, mac in adoptions:
        print(f"UNIFI-ADOPT {name} {mac}", file=stdout)
    for change in changes:
        for band, field, current, wanted in change.diffs:
            print(f"UNIFI-DIFF {change.device_name} {band} {field}: {current} -> {wanted}",
                  file=stdout)
    if args.check:
        print(f"UNIFI-PENDING {len(adoptions) + len(changes)}", file=stdout)
        return 0
    for name, mac in adoptions:
        client.post("cmd/devmgr", {"cmd": "adopt", "mac": mac})
        print(f"UNIFI-ADOPTED {name}", file=stdout)
    for change in changes:
        client.put(f"rest/device/{change.device_id}", {"radio_table": change.radio_table})
        print(f"UNIFI-APPLIED {change.device_name}", file=stdout)
    print("UNIFI-CHANGED", file=stdout)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:], sys.stdin, sys.stdout, sys.stderr))
