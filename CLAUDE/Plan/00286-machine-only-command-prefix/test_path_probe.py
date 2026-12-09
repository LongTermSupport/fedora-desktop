"""Tests of path_probe.py, the PATH listing and its judgement against the class table."""

import os
import stat
import tempfile
import unittest
from pathlib import Path

import path_probe

TABLE = """# header
# path\tclass\tfamily\texempt\truntime
~/.local/bin/_ccy-token-usable\tMACHINE\tccy\t-\t-
~/.local/bin/_fd-clean-paste\tMACHINE\tfd\t-\t-
~/.local/bin/clean-paste\tMACHINE\tfd\ta forwarding shim to _fd-clean-paste\t-
~/.local/bin/ccy-sessions\tBOTH\tccy\t-\t-
~/.local/bin/{{ item.name }}-push\tHUMAN\trclone\t-\t-
/usr/local/bin/_fd-abrt-prune-stale.bash\tMACHINE\tfd\t-\t-
/usr/local/bin/update-only\tHUMAN\t-\t-\t-
image:/usr/local/bin/_ccy-start-claude\tMACHINE\tccy\t-\t-
image:/usr/local/bin/wl-paste\tMACHINE\tccy\ta wrapper\t-
"""

HOME = "/home/u"


def listing(*rows):
    return [path_probe.Entry(path=p, owned=o) for p, o in rows]


class ParseTableTest(unittest.TestCase):
    def test_rows_are_split_by_side_and_home_expanded(self):
        rows = path_probe.parse_table(TABLE, HOME)
        host = {r.path for r in rows if r.side == "host"}
        image = {r.path for r in rows if r.side == "image"}
        self.assertIn("/home/u/.local/bin/_ccy-token-usable", host)
        self.assertIn("/usr/local/bin/_ccy-start-claude", image)
        self.assertNotIn("/usr/local/bin/_ccy-start-claude", host)

    def test_a_short_row_is_refused(self):
        with self.assertRaises(ValueError):
            path_probe.parse_table("~/.local/bin/x\tHUMAN\n", HOME)


class OldNamesTest(unittest.TestCase):
    def test_both_spellings_of_the_old_name(self):
        row = path_probe.Row(path="/usr/local/bin/_fd-abrt-prune-stale.bash", klass="MACHINE",
                             family="fd", exempt="-", side="host")
        self.assertEqual(path_probe.old_names(row), [
            "/usr/local/bin/fd-abrt-prune-stale.bash", "/usr/local/bin/abrt-prune-stale.bash"])

    def test_an_unprefixed_or_human_row_has_none(self):
        human = path_probe.Row(path="/usr/local/bin/update-only", klass="HUMAN", family="-",
                               exempt="-", side="host")
        self.assertEqual(path_probe.old_names(human), [])


class JudgeTest(unittest.TestCase):
    def judge(self, side, entries):
        return path_probe.judge(path_probe.parse_table(TABLE, HOME), side, entries)

    def test_an_old_name_past_its_window_is_a_finding(self):
        result = self.judge("host", listing(
            ("/home/u/.local/bin/_ccy-token-usable", False),
            ("/home/u/.local/bin/ccy-token-usable", False),
        ))
        self.assertEqual(result.findings, ["/home/u/.local/bin/ccy-token-usable"])

    def test_an_old_name_with_a_shim_row_is_in_its_window(self):
        result = self.judge("host", listing(
            ("/home/u/.local/bin/_fd-clean-paste", False),
            ("/home/u/.local/bin/clean-paste", False),
        ))
        self.assertEqual(result.findings, [])
        self.assertEqual(result.in_window, ["/home/u/.local/bin/clean-paste"])

    def test_unclassified_and_absent_are_reported_not_findings(self):
        result = self.judge("host", listing(
            ("/home/u/.local/bin/_ccy-token-usable", False),
            ("/home/u/.local/bin/pipx-tool", False),
            ("/usr/bin/ls", True),
        ))
        self.assertEqual(result.findings, [])
        self.assertEqual(result.unclassified, ["/home/u/.local/bin/pipx-tool"])
        self.assertIn("/usr/local/bin/update-only", result.absent)
        self.assertNotIn("/home/u/.local/bin/{{ item.name }}-push", result.absent)
        self.assertEqual(result.templated, ["/home/u/.local/bin/{{ item.name }}-push"])

    def test_the_image_side_reads_only_image_rows(self):
        result = self.judge("image", listing(
            ("/usr/local/bin/_ccy-start-claude", False),
            ("/usr/local/bin/ccy-start-claude", False),
            ("/usr/local/bin/wl-paste", False),
        ))
        self.assertEqual(result.findings, ["/usr/local/bin/ccy-start-claude"])
        self.assertEqual(result.present, 2)


class OwnershipParseTest(unittest.TestCase):
    def test_rpm_unowned_lines(self):
        out = "bash\nfile /usr/local/bin/x is not owned by any package\ncoreutils\n"
        self.assertEqual(path_probe.rpm_unowned(out), {"/usr/local/bin/x"})

    def test_rpm_error_line_is_refused(self):
        with self.assertRaises(RuntimeError):
            path_probe.rpm_unowned("error: rpmdb open failed\n")

    def test_dpkg_owned_lines(self):
        out = "coreutils: /bin/ls\ndiffutils, other: /usr/bin/diff\n"
        self.assertEqual(path_probe.dpkg_owned(out), {"/bin/ls", "/usr/bin/diff"})

    def test_candidates_include_the_merged_usr_twin(self):
        self.assertEqual(path_probe.candidates("/usr/bin/ls", "/usr/bin/ls"), ["/usr/bin/ls", "/bin/ls"])
        self.assertEqual(path_probe.candidates("/sbin/x", "/usr/sbin/x"), ["/sbin/x", "/usr/sbin/x"])


class ListDirsTest(unittest.TestCase):
    def test_regular_files_and_links_to_them_listed_once_per_real_directory(self):
        with tempfile.TemporaryDirectory() as tmp:
            bindir = Path(tmp, "bin")
            bindir.mkdir()
            tool = bindir / "tool"
            tool.write_text("#!/bin/sh\n")
            tool.chmod(stat.S_IRWXU)
            (bindir / "link").symlink_to(tool)
            (bindir / "dangling").symlink_to(Path(tmp, "gone"))
            (bindir / "sub").mkdir()
            os.symlink(bindir, Path(tmp, "alias"))
            got = path_probe.list_dirs([str(bindir), str(Path(tmp, "alias")), str(Path(tmp, "none"))])
            self.assertEqual(sorted(p for p, _ in got), [str(bindir / "link"), str(bindir / "tool")])


class FormatTest(unittest.TestCase):
    def test_round_trip_of_the_listing_file(self):
        entries = listing(("/usr/bin/a", True), ("/usr/bin/b", False))
        self.assertEqual(path_probe.read_listing(path_probe.format_listing(entries)), entries)

    def test_a_bad_listing_line_is_refused(self):
        with self.assertRaises(ValueError):
            path_probe.read_listing("/usr/bin/a\tmaybe\n")


if __name__ == "__main__":
    unittest.main()
