"""Every play the repository has removed or renamed is accounted for in the retired-plays map.

A play the ledger recorded and HEAD no longer has is GONE, and GONE has no remedy of its
own. A play that was RENAMED or moved still exists under its new path, so the ledger's
record of the old path is stale for no reason the judge can see unless the map names the
new path. A play that was deleted outright has no successor, and that is a decision
recorded here, play by play, so a removal can never pass unremarked.

The facts come from git history, so a shallow checkout cannot judge them and fails
instead of passing on the history it happens to hold.
"""

from __future__ import annotations

import os
import subprocess
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", ".."))

from helpers.play_ledger import retired
from tests.helpers.git_top import checked_top

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
PLAYS_TREE = "playbooks/imports"

#: Plays deleted with no play taking over their tasks. They stay GONE by decision.
#: A new removal is not added here to make this test pass: it is either merged into a
#: successor (map entry) or deliberately dropped (an entry here, with the commit that
#: removed it reviewed).
DELETED_WITHOUT_SUCCESSOR = frozenset(
    {
        "playbooks/imports/optional/common/play-bluetooth-headphones-fix.yml",
        "playbooks/imports/optional/common/play-darktable-ai-appimage.yml",
        "playbooks/imports/optional/common/play-darktable-ai-build.yml",
        "playbooks/imports/optional/common/play-distrobox-playwright.yml",
        "playbooks/imports/optional/common/play-firefox.yml",
        "playbooks/imports/optional/common/play-host-health-server-report.yml",
        "playbooks/imports/optional/common/play-install-claude-browser.yml",
        "playbooks/imports/optional/common/play-install-claude-containers.yml",
        "playbooks/imports/optional/common/play-install-rapidraw.yml",
        "playbooks/imports/optional/common/play-install-sonori.yml",
        "playbooks/imports/optional/common/play-nordvpn-cli.yml",
        "playbooks/imports/optional/common/play-nordvpn-gnome-extension.yml",
        "playbooks/imports/optional/common/play-opencode.yml",
        "playbooks/imports/optional/common/play-tmate.yml",
        "playbooks/imports/optional/common/play-vpn.yml",
        "playbooks/imports/optional/experimental/play-claude-code.yml",
        "playbooks/imports/optional/hardware-specific/play-darktable-ai-gpu.yml",
        "playbooks/imports/optional/hardware-specific/play-laptop-lid-power-management.yml",
        "playbooks/imports/optional/play-bluetooth-headphones-fix.yml",
        "playbooks/imports/optional/play-docker.yml",
        "playbooks/imports/optional/play-firefox.yml",
        "playbooks/imports/optional/play-hd-audio.yml",
        "playbooks/imports/optional/play-vpn.yml",
        "playbooks/imports/optional/play-wireguard.yml",
        "playbooks/imports/optional/untested/play-bluetooth-headphones-fix.yml",
        "playbooks/imports/optional/untested/play-hd-audio.yml",
        # The v1 agent bus's deploy route, retired by Plan 00282 (commit 2d8dd9567): v2's
        # teamchat plays replace v1 rather than absorb its tasks.
        "playbooks/imports/play-agent-bus.yml",
        "playbooks/imports/play-claude-state-hygiene.yml",
        "playbooks/imports/play-docker.yml",
        "playbooks/imports/play-lxc-docker-iptables.yml",
        "playbooks/imports/play-podman-store-repair.yml",
    }
)


def _git(*args: str) -> str:
    env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
    env["GIT_CONFIG_GLOBAL"] = os.devnull
    env["GIT_CONFIG_NOSYSTEM"] = "1"
    result = subprocess.run(
        ["git", *args], cwd=checked_top(REPO_ROOT), env=env, capture_output=True, text=True, check=True
    )
    return result.stdout


def _is_play(path: str) -> bool:
    return path.endswith(".yml") and os.path.basename(path).startswith("play-")


def removed_plays() -> dict[str, str | None]:
    """Every play path history has held that HEAD lacks, with where it went (None: nowhere).

    A rename chain is followed to its end, so a play moved twice maps to where it is now.
    """
    if _git("rev-parse", "--is-shallow-repository").strip() == "true":
        raise AssertionError("a shallow checkout cannot judge the history of the plays")
    log = _git("log", "--reverse", "--name-status", "-M", "--format=", "--", PLAYS_TREE)
    renamed: dict[str, str] = {}
    seen: set[str] = set()
    for line in log.splitlines():
        fields = line.split("\t")
        if len(fields) < 2:
            continue
        seen.update(fields[1:])
        if fields[0].startswith("R"):
            renamed[fields[1]] = fields[2]
    gone: dict[str, str | None] = {}
    for path in sorted(p for p in seen if _is_play(p)):
        if os.path.exists(os.path.join(REPO_ROOT, path)):
            continue
        end, hops = path, 0
        while end in renamed and hops < 50:
            end, hops = renamed[end], hops + 1
        exists = end != path and os.path.exists(os.path.join(REPO_ROOT, end))
        gone[path] = end if exists else None
    return gone


class TestEveryRemovedPlayIsAccountedFor(unittest.TestCase):
    def setUp(self) -> None:
        self.mapping = retired.load(REPO_ROOT)
        self.gone = removed_plays()

    def test_a_renamed_play_is_mapped_to_where_it_went(self) -> None:
        wrong = {
            old: (self.mapping.get(old), new)
            for old, new in self.gone.items()
            if new is not None and self.mapping.get(old) != new
        }
        self.assertEqual(
            wrong,
            {},
            "plays moved or renamed in history that retired-plays.json does not send to "
            "where they went (old: (mapped, actual))",
        )

    def test_a_deleted_play_is_mapped_or_deliberately_without_successor(self) -> None:
        unaccounted = sorted(
            old
            for old, new in self.gone.items()
            if new is None and old not in self.mapping and old not in DELETED_WITHOUT_SUCCESSOR
        )
        self.assertEqual(unaccounted, [], "plays removed with neither a map entry nor a recorded decision")

    def test_the_decision_list_holds_only_plays_that_are_gone_and_unmapped(self) -> None:
        stale = sorted(
            old
            for old in DELETED_WITHOUT_SUCCESSOR
            if self.gone.get(old, "absent") is not None or old in self.mapping
        )
        self.assertEqual(stale, [], "entries that are no longer deleted-without-successor")


if __name__ == "__main__":
    unittest.main()
