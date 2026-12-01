"""Unit tests for helpers/agents_slice/core.py — agents.slice's memory caps.

Run from the repo root with no third-party deps:

    python3 -m unittest tests.helpers.agents_slice.test_core
"""

from __future__ import annotations

import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.agents_slice import core

GIB = 1024
# The launcher's floor for one container (CCY_MEMORY_FLOOR_MIB in lib/container-limits.bash).
FLOOR_MIB = 2048
RAMS = [3700, 3900, 4096, 6000, 6143, 6144, 6145, 7800, 11900, 16000, 20479, 20480, 20481,
        24000, 26000, 28000, 32000, 65536, 131072]


class TestReserve(unittest.TestCase):
    def test_a_desktop_keeps_16_gib(self):
        self.assertEqual(core.reserve_mb("desktop"), 16 * GIB)

    def test_a_server_keeps_2_gib(self):
        self.assertEqual(core.reserve_mb("server"), 2 * GIB)

    def test_any_other_profile_is_refused(self):
        for profile in ("", "headless", "Desktop", "gnome"):
            with self.subTest(profile=profile), self.assertRaises(ValueError):
                core.reserve_mb(profile)

    def test_a_host_reserve_replaces_the_profile_default(self):
        for profile in core.RESERVE_MB:
            with self.subTest(profile=profile):
                self.assertEqual(core.reserve_mb(profile, 8192), 8192)

    def test_a_host_reserve_of_nothing_is_allowed(self):
        self.assertEqual(core.reserve_mb("desktop", 0), 0)

    def test_a_negative_host_reserve_is_refused(self):
        with self.assertRaises(ValueError):
            core.reserve_mb("server", -1)

    def test_a_host_reserve_does_not_excuse_an_unknown_profile(self):
        with self.assertRaises(ValueError):
            core.reserve_mb("headless", 2048)


class TestHostReserve(unittest.TestCase):
    def test_it_sets_a_desktops_reserve(self):
        self.assertEqual(core.slice_limits(65536, "desktop", reserve_mb=4096).max_mb, 61440)

    def test_it_sets_a_servers_reserve(self):
        self.assertEqual(core.slice_limits(26000, "server", reserve_mb=8192).max_mb, 17808)

    def test_the_extra_reserve_comes_off_it_too(self):
        self.assertEqual(
            core.slice_limits(26000, "server", extra_reserve_mb=4096, reserve_mb=8192).max_mb, 13712
        )

    def test_the_fallback_still_holds_below_it(self):
        self.assertEqual(core.slice_limits(16000, "server", reserve_mb=14000).max_mb, 4096)

    def test_the_override_wins_over_it(self):
        self.assertEqual(
            core.slice_limits(26000, "server", extra_reserve_mb=4096, reserve_mb=8192, override_mb=10000),
            core.Limits(10000, 8976),
        )

    def test_it_only_ever_grows_with_the_ram(self):
        previous = 0
        for ram in RAMS:
            with self.subTest(ram=ram):
                limits = core.slice_limits(ram, "server", reserve_mb=6144)
                self.assertGreaterEqual(limits.max_mb, FLOOR_MIB)
                self.assertLessEqual(limits.max_mb, ram)
                self.assertGreaterEqual(limits.max_mb, previous)
                previous = limits.max_mb


class TestDesktop(unittest.TestCase):
    def test_a_large_desktop_is_the_ram_less_16_gib(self):
        self.assertEqual(core.slice_limits(65536, "desktop"), core.Limits(49152, 48128))

    def test_a_28_gib_desktop_is_the_ram_less_16_gib(self):
        self.assertEqual(core.slice_limits(28000, "desktop").max_mb, 11616)

    def test_a_desktop_under_20_gib_gets_4_gib(self):
        self.assertEqual(core.slice_limits(16000, "desktop").max_mb, 4096)


class TestServer(unittest.TestCase):
    def test_a_headless_26_gib_machine_keeps_only_2_gib(self):
        self.assertEqual(core.slice_limits(26000, "server"), core.Limits(23952, 22928))

    def test_a_headless_8_gib_machine_is_the_ram_less_2_gib(self):
        self.assertEqual(core.slice_limits(7800, "server").max_mb, 5752)

    def test_a_headless_machine_under_6_gib_gets_4_gib(self):
        self.assertEqual(core.slice_limits(6000, "server").max_mb, 4096)

    def test_a_headless_4_gib_machine_gets_three_quarters(self):
        self.assertEqual(core.slice_limits(3900, "server"), core.Limits(2925, 2194))


class TestExtraReserve(unittest.TestCase):
    def test_it_comes_off_a_desktop_default(self):
        self.assertEqual(core.slice_limits(65536, "desktop", extra_reserve_mb=8192).max_mb, 40960)

    def test_it_comes_off_a_server_default(self):
        self.assertEqual(core.slice_limits(26000, "server", extra_reserve_mb=4096).max_mb, 19856)

    def test_it_comes_off_the_4_gib_fallback_too(self):
        """A declared reserve is kept, even where the fallback set the default: the
        workload it is declared for runs whatever the RAM."""
        self.assertEqual(core.slice_limits(6000, "server", extra_reserve_mb=1024).max_mb, 3072)

    def test_it_can_leave_less_than_the_floor_for_the_play_to_refuse(self):
        self.assertLess(core.slice_limits(6000, "server", extra_reserve_mb=3000).max_mb, FLOOR_MIB)

    def test_a_negative_one_is_refused(self):
        with self.assertRaises(ValueError):
            core.slice_limits(65536, "desktop", extra_reserve_mb=-1)


class TestOverride(unittest.TestCase):
    def test_it_wins_over_the_profile_and_the_extra_reserve(self):
        for profile in core.RESERVE_MB:
            with self.subTest(profile=profile):
                self.assertEqual(
                    core.slice_limits(65536, profile, extra_reserve_mb=8192, override_mb=30000),
                    core.Limits(30000, 28976),
                )

    def test_it_is_returned_as_given_for_the_play_to_bound(self):
        self.assertEqual(core.slice_limits(8000, "server", override_mb=9000).max_mb, 9000)

    def test_a_small_one_is_throttled_a_quarter_below(self):
        self.assertEqual(core.slice_limits(65536, "desktop", override_mb=3000), core.Limits(3000, 2250))


class TestThrottle(unittest.TestCase):
    def test_1_gib_below_from_4_gib_up(self):
        self.assertEqual(core.high_mb(4096), 3072)

    def test_a_quarter_below_under_4_gib(self):
        self.assertEqual(core.high_mb(4095), 4095 - 1023)


class TestEveryMachine(unittest.TestCase):
    def test_the_default_fits_from_the_floor_to_the_ram_and_only_grows(self):
        for profile in core.RESERVE_MB:
            previous = 0
            for ram in RAMS:
                with self.subTest(profile=profile, ram=ram):
                    limits = core.slice_limits(ram, profile)
                    self.assertGreaterEqual(limits.max_mb, FLOOR_MIB)
                    self.assertLessEqual(limits.max_mb, ram)
                    self.assertGreaterEqual(limits.max_mb, previous)
                    self.assertLess(limits.high_mb, limits.max_mb)
                    previous = limits.max_mb

    def test_a_server_never_gets_less_than_a_desktop(self):
        for ram in RAMS:
            with self.subTest(ram=ram):
                self.assertGreaterEqual(
                    core.slice_limits(ram, "server").max_mb, core.slice_limits(ram, "desktop").max_mb
                )

    def test_a_ram_of_nothing_is_refused(self):
        with self.assertRaises(ValueError):
            core.slice_limits(0, "server")


if __name__ == "__main__":
    unittest.main()
