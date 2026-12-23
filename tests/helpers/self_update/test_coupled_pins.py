"""The rule coupled-pin-skipped-silently (Defence Before Fix; CLAUDE/QA.md, issue #763).

The unattended self-update runs only the plays on its allowlist. A pin file under
`files/usr/local/share/<tool>/` that an allowlisted play reads AND a play off the allowlist
reads is coupled: a change to it runs the one and skips the other, so the host is left with two
releases side by side. The rule finds every such pin from what the plays read (the mapper's
`play_inputs`), with no hand-written list of pins, and reports each coupled pin whose skipped
reader the mapper's `SKIP-NOT-ALLOWED` line does not name with that pin: the cycle announces
only what the mapper names, so an unnamed skip is a silent one.

Two pins are coupled by value too, with no shared reader: a pin whose key records another
pin's (ccy-release.pin's ccy_teamchat_version is teamchat-release.pin's teamchat_version, which
the Go test ccy-release-drift holds equal) moves with it, so the readers of either are readers
of the pair.
"""

from __future__ import annotations

import io
import os
import re
import sys
import unittest
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", ".."))

from helpers.self_update import affected_plays as ap
from helpers.self_update import coupled_pins as cp
from tests.helpers.self_update.test_affected_plays import ROOT, FixtureCase

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
CLAUDE_PLAY = "playbooks/imports/play-claude-yolo.yml"
CCY_RELEASE_PIN = "files/usr/local/share/ccy/ccy-release.pin"
FREEZE_PLAYS = (
    "playbooks/imports/optional/common/play-podfreeze.yml",
    "playbooks/imports/optional/common/play-lxcfreeze.yml",
)

TOOL_PIN = "files/usr/local/share/tool/tool-release.pin"
SOLO_PIN = "files/usr/local/share/solo/solo.pin"
OTHER_PIN = "files/usr/local/share/other/other-release.pin"
TEAMCHAT_PLAY = "playbooks/imports/play-teamchat.yml"
TEAMCHAT_RELEASE_PIN = "files/usr/local/share/teamchat/teamchat-release.pin"
#: The Go test that holds the teamchat pin equal to the ccy pin's record of it
#: (ccy-release-drift, CLAUDE/QA.md), and the package file that names the ccy pin.
DRIFT_TEST = "src-go/qa/toolchain/ccyreleasedrift_test.go"
DRIFT_PACKAGE_PIN = "src-go/qa/toolchain/ccyimagego_test.go"


def _copy_play(src: str) -> str:
    return f"""
        - hosts: desktop
          tasks:
            - ansible.builtin.copy:
                src: "{ROOT}/{src}"
                dest: /tmp/x
    """


class PinFixture(FixtureCase):
    """tool's pin is read by the allowlisted play and by a play off the list; solo's only by a
    play off the list; deep and odd files beside them are not pins."""

    def setUp(self) -> None:
        super().setUp()
        self.fx.file(TOOL_PIN)
        self.fx.file(SOLO_PIN)
        self.fx.file("files/usr/local/share/tool/deeper/x.pin")
        self.fx.file("files/usr/local/share/tool/notes.txt")
        self.allowed = self.fx.play("playbooks/imports/play-allowed.yml", _copy_play(TOOL_PIN))
        self.other = self.fx.play("playbooks/imports/optional/play-other.yml", _copy_play(TOOL_PIN))
        self.solo = self.fx.play("playbooks/imports/play-solo.yml", _copy_play(SOLO_PIN))
        self.fx.allow([self.allowed])


class TestPinFiles(PinFixture):
    def test_a_pin_is_a_pin_file_one_directory_below_the_share_root(self) -> None:
        self.assertEqual(cp.pin_files(self.fx.root), [SOLO_PIN, TOOL_PIN])


class TestReaders(PinFixture):
    def test_each_pin_maps_to_every_play_that_reads_it(self) -> None:
        self.assertEqual(cp.readers(self.fx.root), {
            SOLO_PIN: [cp.Reader(self.solo, allowed=False)],
            TOOL_PIN: [cp.Reader(self.other, allowed=False), cp.Reader(self.allowed, allowed=True)],
        })

    def test_a_pin_read_through_a_vars_file_is_read(self) -> None:
        self.fx.file("vars/tool.yml", f'tool_pin: "{ROOT}/{SOLO_PIN}"\n')
        self.fx.play("playbooks/imports/play-allowed.yml", f"""
            - hosts: desktop
              vars_files:
                - "{ROOT}/vars/tool.yml"
              tasks: []
        """)
        self.assertIn(cp.Reader(self.allowed, allowed=True), cp.readers(self.fx.root)[SOLO_PIN])


class TestCoupled(PinFixture):
    def test_a_pin_with_a_reader_on_and_a_reader_off_the_list_is_coupled(self) -> None:
        self.assertEqual(cp.coupled(cp.readers(self.fx.root), []), [cp.Coupled(TOOL_PIN, self.other, (self.allowed,))])

    def test_a_pin_read_only_on_or_only_off_the_list_is_not_coupled(self) -> None:
        """With solo's play allowlisted instead, solo's pin has no reader off the list and
        tool's pin no reader on it."""
        self.fx.allow([self.solo])
        self.assertEqual(cp.coupled(cp.readers(self.fx.root), []), [])


class ValueFixture(FixtureCase):
    """Two pins coupled by value alone: tool's pin records other's `other_version` as
    `tool_other_version`, the allowlisted play reads only tool's pin, and the play off the
    list only other's, so no play reads both."""

    def setUp(self) -> None:
        super().setUp()
        self.fx.file(TOOL_PIN, "tool_version: v1\ntool_other_version: v2\n")
        self.fx.file(OTHER_PIN, "other_version: v2\n")
        self.allowed = self.fx.play("playbooks/imports/play-allowed.yml", _copy_play(TOOL_PIN))
        self.other = self.fx.play("playbooks/imports/play-other.yml", _copy_play(OTHER_PIN))
        self.fx.allow([self.allowed])

    def _main(self, *argv: str) -> tuple[int, str, str]:
        out, err = io.StringIO(), io.StringIO()
        code = cp.main(["--repo-root", self.fx.root, *argv], stdout=out, stderr=err)
        return code, out.getvalue(), err.getvalue()


class TestValueCoupled(ValueFixture):
    def test_a_value_coupled_pin_is_coupled_with_no_shared_reader(self) -> None:
        found = cp.readers(self.fx.root)
        self.assertEqual(cp.coupled(found, ap.value_coupled_pins(self.fx.root)), [
            cp.Coupled(OTHER_PIN, self.other, (self.allowed,)),
        ])

    def test_a_value_coupled_skip_the_mapper_does_not_name_is_a_finding(self) -> None:
        """The mapper as it was before value coupling: a plain skip line, so the cycle says nothing."""
        lines = [f"RUN {self.allowed}", f"SKIP-NOT-ALLOWED {self.other}"]
        with mock.patch.object(cp, "mapper_lines", return_value=lines) as asked:
            code, out, _ = self._main()
        self.assertEqual(code, cp.EXIT_FINDING)
        self.assertEqual([line.split(":")[0] for line in out.splitlines()], [f"{cp.RULE_ID} {OTHER_PIN} {self.other}"])
        self.assertIn(f"value coupled to {TOOL_PIN}", out)
        self.assertEqual(asked.call_args.args[1], [OTHER_PIN, TOOL_PIN], "the mapper is asked about both pins of the pair")

    def test_the_mapper_names_a_value_coupled_skip(self) -> None:
        self.assertEqual(self._main()[:2], (cp.EXIT_OK, ""))

    def test_a_sweep_prints_each_value_coupling(self) -> None:
        _, out, _ = self._main("--sweep")
        self.assertIn(f"VALUE {TOOL_PIN} tool_other_version {OTHER_PIN} other_version", out.splitlines())


class TestPartners(unittest.TestCase):
    """A bump moves every pin a chain of value couplings joins, however long the chain."""

    def test_partners_are_followed_through_a_chain(self) -> None:
        chain = [
            ap.ValueCoupling(TOOL_PIN, "tool_other_version", OTHER_PIN, "other_version"),
            ap.ValueCoupling(OTHER_PIN, "other_solo_version", SOLO_PIN, "solo_version"),
        ]
        self.assertEqual(ap.partners(chain, TOOL_PIN), {OTHER_PIN, SOLO_PIN})
        self.assertEqual(ap.partners(chain, SOLO_PIN), {OTHER_PIN, TOOL_PIN})
        self.assertEqual(ap.partners(chain, OTHER_PIN), {TOOL_PIN, SOLO_PIN})

    def test_a_pin_is_never_its_own_partner(self) -> None:
        loop = [
            ap.ValueCoupling(TOOL_PIN, "tool_other_version", OTHER_PIN, "other_version"),
            ap.ValueCoupling(OTHER_PIN, "other_tool_version", TOOL_PIN, "tool_version"),
        ]
        self.assertEqual(ap.partners(loop, TOOL_PIN), {OTHER_PIN})


class TestSilent(unittest.TestCase):
    """Loud or silent is read from the mapper's own marker lines, the ones the cycle consumes."""

    PAIR = cp.Coupled(TOOL_PIN, "playbooks/imports/play-other.yml", ("playbooks/imports/play-allowed.yml",))

    def test_a_skip_line_without_the_pin_is_silent(self) -> None:
        lines = ["RUN playbooks/imports/play-allowed.yml", "SKIP-NOT-ALLOWED playbooks/imports/play-other.yml"]
        self.assertEqual(cp.silent([self.PAIR], lines), [self.PAIR])

    def test_a_skip_line_naming_the_pin_is_loud(self) -> None:
        lines = [f"SKIP-NOT-ALLOWED playbooks/imports/play-other.yml coupled-pin {SOLO_PIN} {TOOL_PIN}"]
        self.assertEqual(cp.silent([self.PAIR], lines), [])

    def test_the_pin_named_for_another_play_is_still_silent(self) -> None:
        lines = [f"SKIP-NOT-ALLOWED playbooks/imports/play-third.yml coupled-pin {TOOL_PIN}"]
        self.assertEqual(cp.silent([self.PAIR], lines), [self.PAIR])

    def test_no_skip_line_at_all_is_silent(self) -> None:
        self.assertEqual(cp.silent([self.PAIR], []), [self.PAIR])


class TestCli(PinFixture):
    def _main(self, *argv: str) -> tuple[int, str, str]:
        out, err = io.StringIO(), io.StringIO()
        code = cp.main(["--repo-root", self.fx.root, *argv], stdout=out, stderr=err)
        return code, out.getvalue(), err.getvalue()

    def test_a_sweep_prints_every_pin_and_its_readers(self) -> None:
        code, out, _ = self._main("--sweep")
        self.assertEqual(code, cp.EXIT_OK)
        self.assertEqual(out.splitlines(), [
            f"READS {SOLO_PIN} not-allowlisted {self.solo}",
            f"READS {TOOL_PIN} not-allowlisted {self.other}",
            f"READS {TOOL_PIN} allowlisted {self.allowed}",
        ])

    def test_a_pin_no_play_reads_is_swept_too(self) -> None:
        self.fx.file("files/usr/local/share/idle/idle.pin")
        _, out, _ = self._main("--sweep")
        self.assertIn("READS files/usr/local/share/idle/idle.pin - -", out.splitlines())

    def test_a_bad_allowlist_is_an_error_not_a_pass(self) -> None:
        self.fx.file(ap.ALLOWLIST_PATH, "nope")
        code, out, err = self._main()
        self.assertEqual((code, out), (cp.EXIT_ERROR, ""))
        self.assertIn("allowlist", err)


BLIND_PLAY = "playbooks/imports/optional/play-blind.yml"
BLIND_BODY = """
    - hosts: desktop
      tasks:
        - ansible.builtin.copy:
            src: "{{ mystery }}"
            dest: /tmp/x
"""


class TestUnfollowed(PinFixture):
    """A play off the list with a reference the mapper cannot follow may read a coupled pin
    through it, unseen by the rule and by the mapper, which collects such a reference only for
    a play it runs or would run. The rule cannot say it reads one, so it is no finding; it is
    named on a line of its own, and the real-tree test below holds the list."""

    def setUp(self) -> None:
        super().setUp()
        self.blind = self.fx.play(BLIND_PLAY, BLIND_BODY)

    def _main(self, *argv: str) -> tuple[int, str, str]:
        out, err = io.StringIO(), io.StringIO()
        code = cp.main(["--repo-root", self.fx.root, *argv], stdout=out, stderr=err)
        return code, out.getvalue(), err.getvalue()

    def test_a_play_off_the_list_with_an_unfollowed_reference_is_named(self) -> None:
        code, out, _ = self._main()
        self.assertEqual(code, cp.EXIT_OK, "it is not known to read a coupled pin")
        lines = [line for line in out.splitlines() if line.startswith("UNFOLLOWED ")]
        self.assertEqual(len(lines), 1, out)
        self.assertTrue(lines[0].startswith(f"UNFOLLOWED {self.blind} {self.blind}:"), lines[0])
        self.assertIn("{{ mystery }}", lines[0])

    def test_the_sweep_names_it_too(self) -> None:
        _, out, _ = self._main("--sweep")
        self.assertTrue(any(line.startswith(f"UNFOLLOWED {self.blind} ") for line in out.splitlines()), out)

    def test_with_no_allowlisted_reader_of_any_pin_nothing_can_be_coupled(self) -> None:
        none = self.fx.play("playbooks/imports/play-none.yml", _copy_play("files/usr/local/share/tool/notes.txt"))
        self.fx.allow([none])
        self.assertEqual(self._main()[:2], (cp.EXIT_OK, ""))


class TestRealRepoUnfollowed(unittest.TestCase):
    def test_the_plays_off_the_list_the_rule_cannot_see_into_are_exactly_these(self) -> None:
        """Each is a play off the allowlist holding a reference the mapper cannot follow, read
        by a person as not naming a release pin. A new one fails here so a person reads it.
        play-self-update.yml: its one is the vault password file path from ansible.cfg."""
        self.assertEqual(sorted(cp.survey(REPO_ROOT).unfollowed), [
            "playbooks/imports/optional/common/play-self-update.yml",
        ])


class TestRealRepo(unittest.TestCase):
    """The rule over this checkout, and the instance it was proven red on."""

    def test_the_freeze_plays_share_the_ccy_pin_with_the_claude_play(self) -> None:
        coupled = cp.coupled(cp.readers(REPO_ROOT), ap.value_coupled_pins(REPO_ROOT))
        for play in FREEZE_PLAYS:
            with self.subTest(play=play):
                self.assertIn(cp.Coupled(CCY_RELEASE_PIN, play, (CLAUDE_PLAY,)), coupled)

    def test_the_teamchat_pin_is_value_coupled_to_the_ccy_pin(self) -> None:
        self.assertIn(
            ap.ValueCoupling(CCY_RELEASE_PIN, "ccy_teamchat_version", TEAMCHAT_RELEASE_PIN, "teamchat_version"),
            ap.value_coupled_pins(REPO_ROOT),
        )

    def test_the_value_couplings_of_this_checkout_are_exactly_the_teamchat_pair(self) -> None:
        """The detector and the mapper both read `value_coupled_pins`, so nothing else holds
        the derivation to the tree. A new coupling or a renamed key fails here, and a person
        looks at whether it is one before this list changes."""
        self.assertEqual(ap.value_coupled_pins(REPO_ROOT), [
            ap.ValueCoupling(CCY_RELEASE_PIN, "ccy_teamchat_version", TEAMCHAT_RELEASE_PIN, "teamchat_version"),
        ])

    def test_the_equality_the_drift_test_holds_between_two_pins_is_a_value_coupling(self) -> None:
        """The Go test ccy-release-drift is where the repository holds the teamchat pin equal to
        the ccy pin's record of it. Its constants and the YAML tag it reads the teamchat pin
        with name the pair; the coupling derived from the pin files' own key names must be it,
        so the two can never name different pairs."""

        def const(path: str, name: str) -> str:
            with open(os.path.join(REPO_ROOT, path), encoding="utf-8") as source:
                found = re.findall(rf'^\s*{name}\s*=\s*"([^"]+)"', source.read(), re.MULTILINE)
            self.assertEqual(len(found), 1, f"{path} declares {name} once")
            return found[0]

        with open(os.path.join(REPO_ROOT, DRIFT_TEST), encoding="utf-8") as source:
            tags = re.findall(r'yaml:"([^"]+)"', source.read())
        self.assertEqual(len(tags), 1, f"{DRIFT_TEST} reads one key of the teamchat pin")
        held = ap.ValueCoupling(
            const(DRIFT_PACKAGE_PIN, "ccyReleasePin"), const(DRIFT_TEST, "ccyTeamchatKey"),
            const(DRIFT_TEST, "teamchatReleasePin"), tags[0],
        )
        self.assertIn(held, ap.value_coupled_pins(REPO_ROOT))

    def test_the_teamchat_skip_stays_coupled_if_the_claude_play_stopped_reading_its_pin(self) -> None:
        """The claude play reads the teamchat pin today (vars/teamchat-release.yml). Without that
        read, the teamchat play's skip is still coupled, through the ccy pin's value."""
        found = cp.readers(REPO_ROOT)
        found[TEAMCHAT_RELEASE_PIN] = [r for r in found[TEAMCHAT_RELEASE_PIN] if r.play != CLAUDE_PLAY]
        self.assertIn(
            cp.Coupled(TEAMCHAT_RELEASE_PIN, TEAMCHAT_PLAY, (CLAUDE_PLAY,)),
            cp.coupled(found, ap.value_coupled_pins(REPO_ROOT)),
        )

    def test_no_coupled_pin_is_skipped_silently(self) -> None:
        out, err = io.StringIO(), io.StringIO()
        code = cp.main(["--repo-root", REPO_ROOT], stdout=out, stderr=err)
        findings = [line for line in out.getvalue().splitlines() if line.startswith(cp.RULE_ID)]
        self.assertEqual((code, findings), (cp.EXIT_OK, []), err.getvalue())


if __name__ == "__main__":
    unittest.main()
