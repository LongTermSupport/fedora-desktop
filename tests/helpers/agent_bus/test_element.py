"""Unit tests for helpers/agent_bus/element.py: the Element Desktop team profiles.

Run from the repo root:

    python3 -m unittest tests.helpers.agent_bus.test_element

Plan 00161's DESIGN.md section 8 is the rule: per team, the Flatpak profile
`~/.var/app/im.riot.Riot/config/Element-<team>/config.json` carrying the locked-down keys
of the clients research (subagent-reports/261006-research-clients-opus-5-5.md §1.4), a
spell-check seed when absent, and a launcher running
`flatpak run im.riot.Riot --profile <team>`; and no profile for a user who has
`~/.config/pingbus/` (an agent user).
"""

from __future__ import annotations

import io
import json
import pathlib
import stat
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.agent_bus import element
from helpers.pingbus import config

BASE_URL = "http://192.0.2.10:8448"
HOME = pathlib.Path("/home/<user>")

#: The clients research §1.4, key for key, for team `team-a` at BASE_URL.
EXPECTED_CONFIG = {
    "default_server_config": {
        "m.homeserver": {"base_url": BASE_URL, "server_name": "team-a.agent-bus.internal"},
    },
    "disable_custom_urls": True,
    "disable_guests": True,
    "disable_3pid_login": True,
    "disable_login_language_selector": True,
    "enable_client_well_known_lookups": False,
    "update_base_url": None,
    "integrations_ui_url": None,
    "integrations_rest_url": None,
    "integrations_widgets_urls": [],
    "bug_report_endpoint_url": None,
    "posthog": None,
    "sentry": None,
    "privacy_policy_url": None,
    "terms_and_conditions_links": [],
    "map_style_url": None,
    "jitsi": {"preferred_domain": "192.0.2.10"},
    "element_call": {"disable": True},
    "features": {
        "feature_video_rooms": False,
        "feature_group_calls": False,
        "feature_element_call_video_rooms": False,
    },
    "room_directory": {"servers": ["team-a.agent-bus.internal"]},
    "show_labs_settings": False,
    "mobile_guide_toast": False,
    "setting_defaults": {
        "UIFeature.urlPreviews": False,
        "UIFeature.voip": False,
        "UIFeature.widgets": False,
        "UIFeature.locationSharing": False,
        "UIFeature.identityServer": False,
        "UIFeature.thirdPartyId": False,
        "UIFeature.registration": False,
        "UIFeature.passwordReset": False,
        "UIFeature.deactivate": False,
        "UIFeature.feedback": False,
        "UIFeature.shareSocial": False,
        "UIFeature.allowCreatingPublicRooms": False,
        "UIFeature.allowCreatingPublicSpaces": False,
        "fallbackICEServerAllowed": False,
    },
}


def profile(**overrides: object) -> element.Profile:
    data = {"team": "team-a", "base_url": BASE_URL}
    data.update(overrides)
    return element.parse_profiles([data])[0]


class TestConfigJson(unittest.TestCase):
    def test_every_key_is_the_research_value(self) -> None:
        self.assertEqual(element.config_json(profile()), EXPECTED_CONFIG)

    def test_no_identity_server_is_named(self) -> None:
        server_config = element.config_json(profile())["default_server_config"]
        self.assertEqual(list(server_config), ["m.homeserver"])

    def test_jitsi_points_at_the_homeserver_host(self) -> None:
        cfg = element.config_json(profile(base_url="https://bus.example.com"))
        self.assertEqual(cfg["jitsi"], {"preferred_domain": "bus.example.com"})

    def test_ipv6_host_has_no_brackets_in_jitsi(self) -> None:
        cfg = element.config_json(profile(base_url="http://[2001:db8::1]:8448"))
        self.assertEqual(cfg["jitsi"], {"preferred_domain": "2001:db8::1"})

    def test_explicit_server_name_is_used_everywhere(self) -> None:
        cfg = element.config_json(profile(server_name="other.agent-bus.internal"))
        self.assertEqual(cfg["default_server_config"]["m.homeserver"]["server_name"],
                         "other.agent-bus.internal")
        self.assertEqual(cfg["room_directory"], {"servers": ["other.agent-bus.internal"]})


class TestParseProfiles(unittest.TestCase):
    def test_empty_list_is_no_profiles(self) -> None:
        self.assertEqual(element.parse_profiles([]), ())

    def test_default_server_name_is_the_team_files(self) -> None:
        self.assertEqual(profile().server_name, "team-a.agent-bus.internal")

    def test_refusals(self) -> None:
        cases = {
            "not a list": {"team": "team-a", "base_url": BASE_URL},
            "entry not an object": ["team-a"],
            "bad team": [{"team": "Team_A", "base_url": BASE_URL}],
            "team missing": [{"base_url": BASE_URL}],
            "base_url missing": [{"team": "team-a"}],
            "unknown key": [{"team": "team-a", "base_url": BASE_URL, "port": 8448}],
            "duplicate team": [{"team": "team-a", "base_url": BASE_URL},
                               {"team": "team-a", "base_url": "http://192.0.2.11:8448"}],
            "http to a name": [{"team": "team-a", "base_url": "http://bus.example.com:8448"}],
            "a path": [{"team": "team-a", "base_url": BASE_URL + "/_matrix"}],
            "credentials": [{"team": "team-a", "base_url": "http://u:p@192.0.2.10:8448"}],
            "another scheme": [{"team": "team-a", "base_url": "ftp://192.0.2.10"}],
            "server_name not .internal": [{"team": "team-a", "base_url": BASE_URL,
                                          "server_name": "team-a.example.com"}],
        }
        for name, data in cases.items():
            with self.subTest(name), self.assertRaises(element.ElementError):
                element.parse_profiles(data)

    def test_the_client_is_element_unless_named(self) -> None:
        # Plan 00254 DESIGN-client-choice.md: the play gives every entry its resolved client.
        self.assertIn("client", element.PROFILE_KEYS)
        self.assertEqual(profile().client, "element")
        self.assertEqual(profile(client="element").client, "element")
        self.assertEqual(profile(client="lightning").client, "lightning")

    def test_client_refusals(self) -> None:
        for name, value in {"another client": "nheko", "capitals": "Lightning", "empty": "",
                            "not a string": ["lightning"], "null": None}.items():
            with self.subTest(name), self.assertRaisesRegex(element.ElementError, "client"):
                profile(client=value)

    def test_lightning_diagnostics_is_a_boolean_for_a_lightning_team(self) -> None:
        # Plan 00268 Task 1.4: agent-bus-lightning reads it; the list is checked here too.
        self.assertIn("lightning_diagnostics", element.PROFILE_KEYS)
        profile(client="lightning", lightning_diagnostics=True)
        profile(client="lightning", lightning_diagnostics=False)
        profile(lightning_diagnostics=False)

    def test_lightning_diagnostics_refusals(self) -> None:
        cases = {
            "a string": {"client": "lightning", "lightning_diagnostics": "yes"},
            "a number": {"client": "lightning", "lightning_diagnostics": 1},
            "null": {"client": "lightning", "lightning_diagnostics": None},
            "on an element team": {"lightning_diagnostics": True},
            "on a team with no client": {"client": "element", "lightning_diagnostics": True},
        }
        for name, overrides in cases.items():
            with self.subTest(name), self.assertRaisesRegex(element.ElementError,
                                                            "team team-a: lightning_diagnostics"):
                profile(**overrides)

    def test_lightning_tripwire_is_trip_and_max_on_a_traced_team(self) -> None:
        # Plan 00268 Task 1.8: agent-bus-lightning writes it for its watch; checked here as Go does.
        self.assertIn("lightning_tripwire", element.PROFILE_KEYS)
        profile(client="lightning", lightning_diagnostics=True,
                lightning_tripwire={"trip": "3G", "max": "4G"})
        profile(client="lightning", lightning_diagnostics=True,
                lightning_tripwire={"trip": "2560M", "max": "5G"})

    def test_a_bare_lightning_team_reads_the_shared_diagnostics_default(self) -> None:
        # Issue 604: absent lightning_diagnostics is lightning-team-defaults.json's value (true) for a
        # Lightning team, as the Go validator and the plays read it, so a tripwire is accepted.
        self.assertIs(element.default_diagnostics(), True)
        profile(client="lightning", lightning_tripwire={"trip": "3G", "max": "4G"})

    def test_lightning_tripwire_refusals(self) -> None:
        traced = {"client": "lightning", "lightning_diagnostics": True}
        cases = {
            "untraced": ({"client": "lightning", "lightning_diagnostics": False,
                          "lightning_tripwire": {"trip": "3G", "max": "4G"}},
                         "is only for a team whose lightning_diagnostics is true"),
            "on element": ({"lightning_tripwire": {"trip": "3G", "max": "4G"}},
                           "is only for a team whose lightning_diagnostics is true"),
            "a string": ({**traced, "lightning_tripwire": "3G"}, "must be an object of exactly trip and max"),
            "no max": ({**traced, "lightning_tripwire": {"trip": "3G"}}, "must be an object of exactly trip and max"),
            "another key": ({**traced, "lightning_tripwire": {"trip": "3G", "max": "4G", "kill": 1}},
                            "must be an object of exactly trip and max"),
            "a number": ({**traced, "lightning_tripwire": {"trip": 3, "max": "4G"}},
                         "trip must be a whole number of M or G"),
            "in K": ({**traced, "lightning_tripwire": {"trip": "3G", "max": "4000000K"}},
                     "max must be a whole number of M or G"),
            "a leading zero": ({**traced, "lightning_tripwire": {"trip": "03G", "max": "4G"}},
                               "trip must be a whole number of M or G"),
            "a thin margin": ({**traced, "lightning_tripwire": {"trip": "3G", "max": "3584M"}},
                              "max must be at least 1G above trip"),
        }
        for name, (overrides, why) in cases.items():
            with self.subTest(name), self.assertRaisesRegex(
                    element.ElementError, "team team-a: lightning_tripwire " + why):
                profile(**overrides)

    def test_the_unknown_key_refusal_lists_every_key_as_go_does(self) -> None:
        with self.assertRaises(element.ElementError) as caught:
            element.parse_profiles([{"team": "team-a", "base_url": BASE_URL, "port": 8448}])
        self.assertIn("base_url, ca_file, client, lightning_diagnostics, lightning_look_from, "
                      "lightning_tripwire, server_name, team", str(caught.exception))

    def test_lightning_look_from_names_another_lightning_team(self) -> None:
        # Plan 00276: agent-bus-lightning seeds a new team's settings with that team's look.
        self.assertIn("lightning_look_from", element.PROFILE_KEYS)
        element.parse_profiles([
            {"team": "team-b", "base_url": BASE_URL, "client": "lightning",
             "lightning_look_from": "team-a"},
            {"team": "team-a", "base_url": BASE_URL, "client": "lightning"},
        ])

    def test_lightning_look_from_refusals(self) -> None:
        team_a = {"team": "team-a", "base_url": BASE_URL, "client": "lightning"}

        def team_b(**overrides: object) -> dict:
            data = {"team": "team-b", "base_url": BASE_URL, "client": "lightning"}
            data.update(overrides)
            return data

        cases = {
            "not a string": ([team_a, team_b(lightning_look_from=1)], "must name a team"),
            "null": ([team_a, team_b(lightning_look_from=None)], "must name a team"),
            "a bad name": ([team_b(lightning_look_from="Secret_Name")], "must name a team"),
            "on element": ([team_a, team_b(client="element", lightning_look_from="team-a")],
                           "is only for a team whose client is lightning"),
            "itself": ([team_b(lightning_look_from="team-b")], "must name another team"),
            "not listed": ([team_b(lightning_look_from="secret-team")],
                           "must name a team listed for lightning"),
            "an element team": ([{**team_a, "client": "element"}, team_b(lightning_look_from="team-a")],
                                "must name a team listed for lightning"),
        }
        for name, (data, want) in cases.items():
            with self.subTest(name), self.assertRaisesRegex(
                    element.ElementError, "team team-b: lightning_look_from " + want) as caught:
                element.parse_profiles(data)
            self.assertNotIn("ecret", str(caught.exception))

    def test_no_ca_file_is_none(self) -> None:
        self.assertIsNone(profile().ca_file)

    def test_a_ca_file_for_an_https_team_is_kept(self) -> None:
        given = profile(base_url="https://bus.example.com:8448", ca_file="/etc/teamchat/team-a.pem")
        self.assertEqual(given.ca_file, "/etc/teamchat/team-a.pem")

    def test_ca_file_refusals(self) -> None:
        https = "https://bus.example.com:8448"
        cases = {
            "on an http team": {"base_url": BASE_URL, "ca_file": "/etc/teamchat/team-a.pem"},
            "relative": {"base_url": https, "ca_file": "team-a.pem"},
            "home shorthand": {"base_url": https, "ca_file": "~/team-a.pem"},
            "a parent step": {"base_url": https, "ca_file": "/etc/../team-a.pem"},
            "empty": {"base_url": https, "ca_file": ""},
            "not a string": {"base_url": https, "ca_file": ["/etc/team-a.pem"]},
            "a directory": {"base_url": https, "ca_file": "/etc/teamchat/"},
            "a NUL": {"base_url": https, "ca_file": "/etc/team\x00a.pem"},
            "a newline": {"base_url": https, "ca_file": "/etc/team\na.pem"},
        }
        for name, overrides in cases.items():
            with self.subTest(name), self.assertRaises(element.ElementError) as caught:
                profile(**overrides)
            self.assertIn("ca_file", str(caught.exception))

    def test_a_ca_file_refusal_never_quotes_the_path(self) -> None:
        with self.assertRaises(element.ElementError) as caught:
            profile(base_url=BASE_URL, ca_file="/srv/secret-place/private.pem")
        self.assertNotIn("secret-place", str(caught.exception))

    def test_a_ca_file_changes_no_element_config(self) -> None:
        https = "https://bus.example.com:8448"
        self.assertEqual(element.config_json(profile(base_url=https, ca_file="/etc/teamchat/team-a.pem")),
                         element.config_json(profile(base_url=https)))

    def test_a_refusal_never_quotes_the_url(self) -> None:
        secret_url = "http://user:hunter2@192.0.2.10:8448"
        with self.assertRaises(element.ElementError) as caught:
            element.parse_profiles([{"team": "team-a", "base_url": secret_url}])
        self.assertNotIn("hunter2", str(caught.exception))


class TestPaths(unittest.TestCase):
    def test_profile_dir_is_the_flatpak_config_named_by_profile(self) -> None:
        self.assertEqual(element.profile_dir(HOME, "team-a"),
                         HOME / ".var/app/im.riot.Riot/config/Element-team-a")

    def test_profile_dir_is_inside_what_the_member_refusal_looks_for(self) -> None:
        self.assertTrue(element.profile_dir(HOME, "team-a").is_relative_to(
            HOME / config.ELEMENT_FLATPAK_DIR))

    def test_pingbus_dir_is_the_default_pingbus_home(self) -> None:
        self.assertEqual(element.pingbus_dir(HOME), config.resolve_home({"HOME": str(HOME)}))

    def test_launcher(self) -> None:
        self.assertEqual(element.launcher_path(HOME, "team-a"),
                         HOME / ".local/share/applications/agent-bus-team-a-element.desktop")
        text = element.launcher_text(profile())
        self.assertTrue(text.startswith("[Desktop Entry]\n"))
        self.assertIn("\nExec=flatpak run im.riot.Riot --profile team-a\n", text)
        self.assertIn("\nIcon=im.riot.Riot\n", text)
        # The team comes first: the app grid cuts a long name, and "Element" alone is the
        # plain Element's own entry.
        self.assertIn("\nName=team-a team (Element)\n", text)
        self.assertIn("\nTerminal=false\n", text)
        self.assertTrue(text.endswith("\n"))


class HomeCase(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self._tmp.cleanup)
        self.home = pathlib.Path(self._tmp.name)

    def written(self) -> list[pathlib.Path]:
        return sorted(p for p in self.home.rglob("*") if p.is_file() or p.is_symlink())


class TestRefusal(HomeCase):
    def test_refuses_a_user_with_a_pingbus_dir_and_writes_nothing(self) -> None:
        (self.home / ".config" / "pingbus").mkdir(parents=True)
        with self.assertRaises(element.ElementError) as caught:
            element.apply(self.home, (profile(),))
        self.assertEqual(caught.exception.EXIT_CODE, 78)
        self.assertIn("pingbus", str(caught.exception))
        self.assertFalse((self.home / ".var").exists())
        self.assertFalse((self.home / ".local").exists())

    def test_a_dangling_symlink_counts(self) -> None:
        (self.home / ".config").mkdir()
        (self.home / ".config" / "pingbus").symlink_to(self.home / "nowhere")
        with self.assertRaises(element.ElementError):
            element.check_user(self.home)

    def test_a_pingbus_file_counts(self) -> None:
        (self.home / ".config").mkdir()
        (self.home / ".config" / "pingbus").write_text("")
        with self.assertRaises(element.ElementError):
            element.check_user(self.home)

    def test_no_pingbus_dir_passes(self) -> None:
        element.check_user(self.home)
        (self.home / ".config").mkdir()
        element.check_user(self.home)

    def accepted(self, mode: int = 0o600) -> pathlib.Path:
        """What cc --teams leaves: ~/.config/pingbus holding only the owner's acceptance."""
        directory = self.home / ".config" / "pingbus"
        directory.mkdir(parents=True, mode=0o700)
        record = directory / config.ELEMENT_ACCEPTED_FILE
        record.write_text("accepted 2026-01-01T00:00:00Z\n")
        record.chmod(mode)
        return directory

    def test_the_owners_cc_acceptance_alone_passes(self) -> None:
        self.accepted()
        element.check_user(self.home)

    def test_an_acceptance_beside_bundles_refuses(self) -> None:
        # A team directory here is a dedicated agent user's bundle, which no acceptance covers.
        (self.accepted() / "team-a").mkdir()
        with self.assertRaisesRegex(element.ElementError, "holds pingbus bundles"):
            element.check_user(self.home)

    def test_an_acceptance_others_can_read_does_not_count(self) -> None:
        self.accepted(mode=0o644)
        with self.assertRaisesRegex(element.ElementError, "acceptance record is not valid") as caught:
            element.check_user(self.home)
        self.assertNotIn("holds pingbus bundles", str(caught.exception))

    def test_the_owners_acceptance_naming_its_clients_passes(self) -> None:
        record = self.accepted() / config.ELEMENT_ACCEPTED_FILE
        record.write_text(f"accepted 2026-01-01T00:00:00Z\nclients {' '.join(config.MATRIX_CLIENTS.app_ids())}\n")
        element.check_user(self.home)

    def test_an_acceptance_pingbus_cannot_read_does_not_count(self) -> None:
        record = self.accepted() / config.ELEMENT_ACCEPTED_FILE
        record.write_text("clients not-an-app-id\n")
        with self.assertRaisesRegex(element.ElementError, "consent record pingbus can read"):
            element.check_user(self.home)

    def test_a_symlinked_pingbus_dir_holding_only_the_record_refuses(self) -> None:
        real = self.accepted()
        real.rename(self.home / "elsewhere")
        real.symlink_to(self.home / "elsewhere")
        with self.assertRaises(element.ElementError):
            element.check_user(self.home)

    def test_a_dotfile_beside_the_acceptance_refuses(self) -> None:
        (self.accepted() / ".env").write_text("")
        with self.assertRaisesRegex(element.ElementError, "holds pingbus bundles"):
            element.check_user(self.home)

    def test_the_acceptance_as_a_directory_refuses(self) -> None:
        record = self.accepted() / config.ELEMENT_ACCEPTED_FILE
        record.unlink()
        record.mkdir()
        with self.assertRaises(element.ElementError):
            element.check_user(self.home)

    def test_the_acceptance_as_a_symlink_refuses(self) -> None:
        record = self.accepted() / config.ELEMENT_ACCEPTED_FILE
        record.rename(self.home / "real-record")
        record.symlink_to(self.home / "real-record")
        with self.assertRaises(element.ElementError):
            element.check_user(self.home)

    def test_an_unsearchable_config_refuses(self) -> None:
        denied = PermissionError(13, "Permission denied")
        with mock.patch.object(element.os, "lstat", side_effect=denied):
            with self.assertRaisesRegex(element.ElementError, "cannot be checked"):
                element.check_user(self.home)


class TestApply(HomeCase):
    def test_writes_profile_seed_and_launcher(self) -> None:
        changed = element.apply(self.home, (profile(),))
        pdir = self.home / ".var/app/im.riot.Riot/config/Element-team-a"
        launcher = self.home / ".local/share/applications/agent-bus-team-a-element.desktop"
        marker = pdir / "agent-bus-team"
        self.assertEqual(changed, [pdir / "config.json", pdir / "electron-config.json", marker, launcher])
        self.assertEqual(json.loads((pdir / "config.json").read_text()), EXPECTED_CONFIG)
        self.assertEqual(marker.read_text(), "team-a\n")
        self.assertEqual(stat.S_IMODE(marker.stat().st_mode), 0o600)
        self.assertEqual(json.loads((pdir / "electron-config.json").read_text()),
                         {"spellCheckerEnabled": False})
        self.assertEqual(launcher.read_text(), element.launcher_text(profile()))
        self.assertEqual(stat.S_IMODE(pdir.stat().st_mode), 0o700)
        self.assertEqual(stat.S_IMODE((pdir / "config.json").stat().st_mode), 0o600)
        self.assertEqual(stat.S_IMODE(launcher.stat().st_mode), 0o644)

    def test_second_run_changes_nothing(self) -> None:
        element.apply(self.home, (profile(),))
        self.assertEqual(element.apply(self.home, (profile(),)), [])

    def test_existing_spellcheck_store_is_left_alone(self) -> None:
        pdir = self.home / ".var/app/im.riot.Riot/config/Element-team-a"
        pdir.mkdir(parents=True)
        (pdir / "electron-config.json").write_text('{"spellCheckerEnabled": true}')
        changed = element.apply(self.home, (profile(),))
        self.assertNotIn(pdir / "electron-config.json", changed)
        self.assertEqual((pdir / "electron-config.json").read_text(),
                         '{"spellCheckerEnabled": true}')

    def test_a_changed_address_rewrites_config_only(self) -> None:
        element.apply(self.home, (profile(),))
        moved = profile(base_url="http://192.0.2.11:8448")
        pdir = self.home / ".var/app/im.riot.Riot/config/Element-team-a"
        self.assertEqual(element.apply(self.home, (moved,)), [pdir / "config.json"])
        self.assertEqual(
            json.loads((pdir / "config.json").read_text())["default_server_config"]
            ["m.homeserver"]["base_url"], "http://192.0.2.11:8448")

    def test_a_symlinked_config_is_refused(self) -> None:
        pdir = self.home / ".var/app/im.riot.Riot/config/Element-team-a"
        pdir.mkdir(parents=True)
        target = self.home / "elsewhere"
        (pdir / "config.json").symlink_to(target)
        with self.assertRaises(element.ElementError):
            element.apply(self.home, (profile(),))
        self.assertFalse(target.exists())


class TestPrune(HomeCase):
    """Plan 00177 Task 11.4: a team no longer declared loses its launcher and its profile."""

    def test_an_undeclared_teams_launcher_and_profile_are_removed(self) -> None:
        element.apply(self.home, (profile(), profile(team="team-b")))
        gone_dir = element.profile_dir(self.home, "team-b")
        gone_launcher = element.launcher_path(self.home, "team-b")
        changed = element.apply(self.home, (profile(),))
        self.assertEqual(changed, [gone_launcher, gone_dir])
        self.assertFalse(gone_launcher.exists() or gone_dir.exists())
        self.assertTrue(element.launcher_path(self.home, "team-a").is_file())
        self.assertTrue((element.profile_dir(self.home, "team-a") / "config.json").is_file())
        self.assertEqual(element.apply(self.home, (profile(),)), [])

    def test_no_profile_left_removes_every_one_of_ours(self) -> None:
        element.apply(self.home, (profile(),))
        element.apply(self.home, ())
        self.assertFalse(element.launcher_path(self.home, "team-a").exists())
        self.assertFalse(element.profile_dir(self.home, "team-a").exists())

    def test_a_profile_without_our_launcher_is_never_touched(self) -> None:
        # The human's own Element profiles (Element-work) have no agent-bus launcher.
        own = element.profile_dir(self.home, "work")
        own.mkdir(parents=True)
        (own / "config.json").write_text("{}")
        apps = self.home / element.APPLICATIONS_DIR
        apps.mkdir(parents=True)
        (apps / "agent-bus-notes-element.desktop").write_text("[Desktop Entry]\nExec=something else\n")
        (apps / "other.desktop").write_text("[Desktop Entry]\n")
        self.assertEqual(element.apply(self.home, ()), [])
        self.assertTrue((own / "config.json").is_file())
        self.assertTrue((apps / "agent-bus-notes-element.desktop").is_file())

    def test_a_declared_team_is_never_pruned(self) -> None:
        self.assertEqual(element.stale_teams(self.home, ("team-a",)), [])
        element.apply(self.home, (profile(),))
        self.assertEqual(element.stale_teams(self.home, ("team-a",)), [])
        self.assertEqual(element.stale_teams(self.home, ()), ["team-a"])

    def test_a_symlinked_profile_of_a_stale_team_is_refused(self) -> None:
        element.apply(self.home, (profile(team="team-b"),))
        pdir = element.profile_dir(self.home, "team-b")
        target = self.home / "elsewhere"
        pdir.rename(target)
        pdir.symlink_to(target)
        with self.assertRaisesRegex(element.ElementError, "not a directory"):
            element.apply(self.home, ())
        self.assertTrue((target / "config.json").is_file())


class TestLightningTeams(HomeCase):
    """Plan 00254 DESIGN-client-choice.md: a team declared for Lightning gets nothing from
    Element; its Element profile, the human's signed-in session, is kept, and its Element
    launcher removed, because one team gets one launcher."""

    def test_a_lightning_team_gets_no_profile_or_launcher(self) -> None:
        self.assertEqual(element.apply(self.home, (profile(client="lightning"),)), [])
        self.assertFalse((self.home / ".var").exists())
        self.assertFalse(element.launcher_path(self.home, "team-a").exists())

    def test_switching_to_lightning_keeps_the_profile_and_removes_the_launcher(self) -> None:
        element.apply(self.home, (profile(), profile(team="team-b")))
        launcher = element.launcher_path(self.home, "team-a")
        changed = element.apply(self.home, (profile(client="lightning"), profile(team="team-b")))
        self.assertEqual(changed, [launcher])
        self.assertFalse(launcher.exists())
        self.assertTrue((element.profile_dir(self.home, "team-a") / "config.json").is_file())
        self.assertTrue(element.launcher_path(self.home, "team-b").is_file())
        self.assertEqual(element.apply(self.home, (profile(client="lightning"), profile(team="team-b"))), [])

    def test_switching_back_finds_the_profile(self) -> None:
        element.apply(self.home, (profile(),))
        (element.profile_dir(self.home, "team-a") / "session").write_text("signed in")
        element.apply(self.home, (profile(client="lightning"),))
        changed = element.apply(self.home, (profile(),))
        self.assertEqual(changed, [element.launcher_path(self.home, "team-a")])
        self.assertTrue((element.profile_dir(self.home, "team-a") / "session").is_file())

    def test_an_undeclared_team_last_on_lightning_keeps_its_element_profile(self) -> None:
        # Prune finds a team by the launcher this module wrote; a team last declared for
        # Lightning has none, so its Element profile, a session, is left for the owner.
        element.apply(self.home, (profile(),))
        element.apply(self.home, (profile(client="lightning"),))
        self.assertTrue(element.profile_dir(self.home, "team-a").is_dir())
        element.apply(self.home, ())
        self.assertTrue(element.profile_dir(self.home, "team-a").is_dir())

    def test_a_launcher_the_human_wrote_is_never_touched(self) -> None:
        apps = self.home / element.APPLICATIONS_DIR
        apps.mkdir(parents=True)
        own = apps / "agent-bus-team-a-element.desktop"
        own.write_text("[Desktop Entry]\nExec=something else\n")
        self.assertEqual(element.apply(self.home, (profile(client="lightning"),)), [])
        self.assertTrue(own.is_file())

    def test_a_symlinked_launcher_is_never_followed(self) -> None:
        target = self.home / "elsewhere.desktop"
        target.write_text(element.launcher_text(profile()))
        apps = self.home / element.APPLICATIONS_DIR
        apps.mkdir(parents=True)
        (apps / "agent-bus-team-a-element.desktop").symlink_to(target)
        self.assertEqual(element.apply(self.home, (profile(client="lightning"),)), [])
        self.assertTrue(target.is_file())


class TestKeptProfiles(HomeCase):
    """Issue #299: the Element profile of a team last declared for another client, then dropped,
    has no launcher for prune to find. It may hold a signed-in session, so it is kept and named,
    never removed; a profile is this module's only when it holds the marker naming its team."""

    def moved_then_dropped(self, team: str = "team-a") -> pathlib.Path:
        element.apply(self.home, (profile(team=team),))
        element.apply(self.home, (profile(team=team, client="lightning"),))
        element.apply(self.home, ())
        return element.profile_dir(self.home, team)

    def test_a_dropped_teams_kept_profile_is_named(self) -> None:
        pdir = self.moved_then_dropped()
        self.assertTrue(pdir.is_dir())
        self.assertEqual(element.kept_profiles(self.home, ()), [pdir])

    def test_a_declared_team_is_never_named(self) -> None:
        element.apply(self.home, (profile(),))
        element.apply(self.home, (profile(client="lightning"),))
        self.assertEqual(element.kept_profiles(self.home, ("team-a",)), [])

    def test_the_humans_own_profile_is_never_named(self) -> None:
        own = element.profile_dir(self.home, "work")
        own.mkdir(parents=True)
        (own / "config.json").write_text("{}")
        self.assertEqual(element.kept_profiles(self.home, ()), [])

    def test_a_marker_naming_another_team_does_not_count(self) -> None:
        pdir = self.moved_then_dropped()
        (pdir / "agent-bus-team").write_text("team-b\n")
        self.assertEqual(element.kept_profiles(self.home, ()), [])

    def test_a_symlinked_marker_or_profile_does_not_count(self) -> None:
        pdir = self.moved_then_dropped()
        marker = pdir / "agent-bus-team"
        marker.rename(self.home / "real-marker")
        marker.symlink_to(self.home / "real-marker")
        self.assertEqual(element.kept_profiles(self.home, ()), [])
        other = self.moved_then_dropped("team-b")
        other.rename(self.home / "real-profile")
        other.symlink_to(self.home / "real-profile")
        self.assertEqual(element.kept_profiles(self.home, ()), [])

    def test_a_profile_from_before_the_marker_is_adopted_when_it_is_ours(self) -> None:
        # A profile written before the marker existed, then moved: its config.json is exactly
        # the one this module writes for the team, so the move adopts it.
        element.apply(self.home, (profile(),))
        pdir = element.profile_dir(self.home, "team-a")
        (pdir / "agent-bus-team").unlink()
        changed = element.apply(self.home, (profile(client="lightning"),))
        self.assertIn(pdir / "agent-bus-team", changed)
        element.apply(self.home, ())
        self.assertEqual(element.kept_profiles(self.home, ()), [pdir])

    def test_a_profile_whose_config_is_not_ours_is_not_adopted(self) -> None:
        pdir = element.profile_dir(self.home, "team-a")
        pdir.mkdir(parents=True)
        (pdir / "config.json").write_text("{}")
        self.assertEqual(element.apply(self.home, (profile(client="lightning"),)), [])
        self.assertFalse((pdir / "agent-bus-team").exists())


class TestMain(HomeCase):
    def run_main(self, argv: list[str], stdin: str) -> tuple[int, str, str]:
        out, err = io.StringIO(), io.StringIO()
        with mock.patch.object(element, "_running_home", return_value=self.home), \
                mock.patch.object(element.os, "geteuid", return_value=1000), \
                mock.patch("sys.stdin", io.StringIO(stdin)), \
                mock.patch("sys.stdout", out), mock.patch("sys.stderr", err):
            code = element.main(argv)
        return code, out.getvalue(), err.getvalue()

    def test_apply_prints_changed_markers(self) -> None:
        data = json.dumps([{"team": "team-a", "base_url": BASE_URL}])
        code, out, _ = self.run_main(["apply"], data)
        self.assertEqual(code, 0)
        lines = out.splitlines()
        self.assertEqual(len(lines), 4)
        self.assertTrue(all(line.startswith("CHANGED\t") for line in lines))
        code, out, _ = self.run_main(["apply"], data)
        self.assertEqual((code, out), (0, ""))

    def test_apply_names_each_kept_profile(self) -> None:
        element.apply(self.home, (profile(),))
        element.apply(self.home, (profile(client="lightning"),))
        code, out, _ = self.run_main(["apply"], "[]")
        self.assertEqual((code, out), (0, f"KEPT\t{element.profile_dir(self.home, 'team-a')}\n"))

    def test_check_writes_nothing(self) -> None:
        data = json.dumps([{"team": "team-a", "base_url": BASE_URL}])
        code, out, _ = self.run_main(["check"], data)
        self.assertEqual((code, out), (0, ""))
        self.assertEqual(self.written(), [])

    def test_refusal_exits_78_on_stderr(self) -> None:
        (self.home / ".config" / "pingbus").mkdir(parents=True)
        code, out, err = self.run_main(["check"], "[]")
        self.assertEqual((code, out), (78, ""))
        self.assertIn("pingbus", err)

    def test_bad_json_exits_78(self) -> None:
        code, out, _ = self.run_main(["apply"], '[{"team": "a", "team": "b"}]')
        self.assertEqual((code, out), (78, ""))
        self.assertEqual(self.written(), [])

    def test_root_is_refused(self) -> None:
        with mock.patch.object(element, "_running_home", return_value=self.home), \
                mock.patch.object(element.os, "geteuid", return_value=0), \
                mock.patch("sys.stdin", io.StringIO("[]")), \
                mock.patch("sys.stdout", io.StringIO()), mock.patch("sys.stderr", io.StringIO()):
            self.assertEqual(element.main(["check"]), 78)


if __name__ == "__main__":
    unittest.main()
