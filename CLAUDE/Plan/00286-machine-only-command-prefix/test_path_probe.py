"""Tests of path_probe.py, the PATH listing and its judgement against the class table."""

import os
import stat
import subprocess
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
~/.local/bin/*-push\tHUMAN\trclone\t-\t-
/usr/local/bin/_fd-abrt-prune-stale.bash\tMACHINE\tfd\t-\t-
/usr/local/bin/update-only\tHUMAN\t-\t-\t-
image:/usr/local/bin/_ccy-start-claude\tMACHINE\tccy\t-\t-
image:/usr/local/bin/wl-paste\tMACHINE\tccy\ta wrapper\t-
image:/usr/local/bin/teamchat\tBOTH\tteamchat\t-\tsrc-go/internal/ccystart/ccystart.go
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

    def test_a_pattern_row_classifies_every_name_it_matches(self):
        rows = path_probe.parse_table("~/.local/bin/*-push\tHUMAN\trclone\t-\t-\n", HOME)
        result = path_probe.judge(rows, "host", listing(
            ("/home/u/.local/bin/a-push", False), ("/home/u/.local/bin/b-push", False),
            ("/home/u/.local/bin/pusher", False)))
        self.assertEqual(result.unclassified, ["/home/u/.local/bin/pusher"])
        self.assertEqual(result.present, 1)
        self.assertEqual(path_probe.judge(rows, "host", []).absent, ["/home/u/.local/bin/*-push"])

    def test_the_known_list_takes_dependency_and_stray_names_out_of_unclassified(self):
        result = self.judge("host", listing(
            ("/home/u/.local/bin/ct2-transformers-converter", False),
            ("/home/u/.local/bin/uvx", False),
            ("/home/u/.local/bin/pingbus", False),
            ("/usr/local/bin/teamchat-admin", False),
        ))
        self.assertEqual(result.unclassified, ["/usr/local/bin/teamchat-admin"])
        self.assertEqual(result.known, [
            "/home/u/.local/bin/ct2-transformers-converter (DEP)",
            "/home/u/.local/bin/pingbus (V1)",
            "/home/u/.local/bin/uvx (OUT)",
        ])

    def test_the_known_list_is_the_host_side_only(self):
        result = self.judge("image", listing(("/usr/local/bin/uvx", False)))
        self.assertEqual(result.unclassified, ["/usr/local/bin/uvx"])


def write(root, rel, text):
    path = Path(root, rel)
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)


PLAY = """- hosts: desktop
  vars:
    tool_dir: "tool-{{ qa_versions.TOOL }}-linux"
    tool_archive: "{{ tool_dir }}.tar.gz"
  tasks:
    - name: Install tool
      ansible.builtin.unarchive:
        src: "/tmp/{{ tool_archive }}"
        dest: /usr/local/bin
        include:
          - "{{ tool_dir }}/tool"
        mode: "0755"
    - name: Freeze
      ansible.builtin.include_tasks: x.yml
      vars:
        freeze_tool: icefreeze
"""


class ExpandTest(unittest.TestCase):
    """A templated table row becomes the names it stands for, read from the repository."""

    def expand(self, line, files):
        with tempfile.TemporaryDirectory() as repo:
            for rel, text in files.items():
                write(repo, rel, text)
            return [r.path for r in path_probe.expand_rows(path_probe.parse_table(line, HOME), Path(repo))]

    def test_freeze_tool_is_each_value_a_play_gives_it(self):
        got = self.expand("~/.local/bin/{{ freeze_tool }}\tHUMAN\t-\t-\t-\n", {
            "playbooks/a.yml": PLAY,
            "playbooks/b.yml": "      vars:\n        freeze_tool: firefreeze\n",
            "tasks/x.yml": "#       freeze_tool: commented\n"})
        self.assertEqual(got, ["/home/u/.local/bin/firefreeze", "/home/u/.local/bin/icefreeze"])

    def test_an_unarchive_row_is_the_command_its_task_includes(self):
        row = "/usr/local/bin/<unarchive tool-{{ qa_versions.TOOL }}-linux.tar.gz>\tHUMAN\t-\t-\t-\n"
        self.assertEqual(self.expand(row, {"playbooks/a.yml": PLAY}), ["/usr/local/bin/tool"])

    def test_an_item_name_row_is_a_pattern(self):
        got = self.expand("~/.local/bin/{{ item.name }}-push\tHUMAN\trclone\t-\t-\n", {})
        self.assertEqual(got, ["/home/u/.local/bin/*-push"])

    def test_a_literal_row_is_kept(self):
        self.assertEqual(self.expand("/usr/local/bin/ouch\tHUMAN\t-\t-\t-\n", {}), ["/usr/local/bin/ouch"])

    def test_a_template_with_no_rule_is_refused(self):
        with self.assertRaisesRegex(ValueError, "no expansion rule"):
            self.expand("image:/usr/local/bin/$name\tHUMAN\t-\t-\t-\n", {})

    def test_a_rule_that_finds_nothing_is_refused(self):
        with self.assertRaisesRegex(ValueError, "freeze_tool"):
            self.expand("~/.local/bin/{{ freeze_tool }}\tHUMAN\t-\t-\t-\n", {"playbooks/a.yml": "- x: 1\n"})
        with self.assertRaisesRegex(ValueError, "unarchive"):
            self.expand("/usr/local/bin/<unarchive other.tar.gz>\tHUMAN\t-\t-\t-\n", {"playbooks/a.yml": PLAY})

    def test_every_templated_row_of_the_real_table_expands(self):
        repo = Path(__file__).resolve().parents[3]
        table = path_probe.parse_table((repo / "src-go/command-classes.tsv").read_text(), HOME)
        paths = {r.path for r in path_probe.expand_rows(table, repo)}
        for want in ("/home/u/.local/bin/lxcfreeze", "/home/u/.local/bin/podfreeze", "/home/u/.local/bin/*-push",
                     "/usr/local/bin/gitleaks", "/usr/local/bin/golangci-lint", "/usr/local/bin/shellcheck"):
            self.assertIn(want, paths)
        self.assertEqual([p for p in paths if path_probe.templated(p)], [])


class UnreadInstallsTest(unittest.TestCase):
    def test_the_rows_parse_and_each_names_a_host_home_command(self):
        rows = path_probe.parse_table(path_probe.UNREAD_INSTALLS, HOME)
        self.assertTrue(rows)
        for row in rows:
            self.assertEqual((row.side, os.path.dirname(row.path)), ("host", "/home/u/.local/bin"))
        names = {os.path.basename(r.path) for r in rows}
        self.assertTrue({"ansible-playbook", "ruff", "claude", "rescrobbled"} <= names)
        declared = {r.path for r in path_probe.parse_table(
            (Path(__file__).resolve().parents[3] / "src-go/command-classes.tsv").read_text(), HOME)}
        self.assertEqual({r.path for r in rows} & declared, set())

    def test_an_unprefixed_machine_row_records_its_exemption(self):
        for row in path_probe.parse_table(path_probe.UNREAD_INSTALLS, HOME):
            if row.klass == "MACHINE" and not os.path.basename(row.path).startswith("_"):
                self.assertNotEqual(row.exempt, "-", row.path)


class JudgeImageTest(unittest.TestCase):
    def judge(self, side, entries):
        return path_probe.judge(path_probe.parse_table(TABLE, HOME), side, entries)

    def test_the_image_side_reads_only_image_rows(self):
        result = self.judge("image", listing(
            ("/usr/local/bin/_ccy-start-claude", False),
            ("/usr/local/bin/ccy-start-claude", False),
            ("/usr/local/bin/wl-paste", False),
        ))
        self.assertEqual(result.findings, ["/usr/local/bin/ccy-start-claude"])
        self.assertEqual(result.present, 2)

    def test_a_row_a_program_links_at_run_time_is_not_absent_from_a_fresh_container(self):
        result = self.judge("image", listing(("/usr/local/bin/_ccy-start-claude", False)))
        self.assertNotIn("/usr/local/bin/teamchat", result.absent)
        self.assertEqual(result.runtime, ["/usr/local/bin/teamchat"])
        on_path = self.judge("image", listing(("/usr/local/bin/teamchat", False)))
        self.assertEqual(on_path.runtime, [])
        self.assertEqual(on_path.present, 1)

    def test_a_row_left_templated_is_refused(self):
        rows = path_probe.parse_table("~/.local/bin/{{ freeze_tool }}\tHUMAN\t-\t-\t-\n", HOME)
        with self.assertRaisesRegex(ValueError, "not expanded"):
            path_probe.judge(rows, "host", [])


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

    def test_dpkg_diversion_lines_are_not_ownership(self):
        out = "diversion by x from: /usr/bin/a\ndiversion by x to: /usr/bin/a.distrib\nx: /usr/bin/a\n"
        self.assertEqual(path_probe.dpkg_owned(out), {"/usr/bin/a"})

    def test_candidates_include_the_merged_usr_twin(self):
        self.assertEqual(path_probe.candidates("/usr/bin/ls", "/usr/bin/ls"), ["/usr/bin/ls", "/bin/ls"])
        self.assertEqual(path_probe.candidates("/sbin/x", "/usr/sbin/x"), ["/sbin/x", "/usr/sbin/x"])


def done(code, stdout="", stderr=""):
    return subprocess.CompletedProcess(["tool"], code, stdout, stderr)


def unowned_line(path):
    return f"file {path} is not owned by any package\n"


class RpmAnswerTest(unittest.TestCase):
    """rpm -qf exits with the number of arguments no package owns, capped at 254."""

    CHUNK = ["/usr/bin/a", "/usr/local/bin/b", "/usr/local/bin/c"]

    def test_two_unowned_exit_2_is_an_answer_not_an_error(self):
        out = "pkg-a-1.0-1.noarch\n" + unowned_line("/usr/local/bin/b") + unowned_line("/usr/local/bin/c")
        self.assertEqual(path_probe.rpm_owned(self.CHUNK, done(2, out)), {"/usr/bin/a"})

    def test_all_owned_exit_0(self):
        self.assertEqual(path_probe.rpm_owned(self.CHUNK, done(0, "p\nq\nr\n")), set(self.CHUNK))

    def test_the_count_is_capped_at_254(self):
        chunk = [f"/usr/local/bin/t{i}" for i in range(300)]
        out = "".join(unowned_line(p) for p in chunk)
        self.assertEqual(path_probe.rpm_owned(chunk, done(254, out)), set())

    def test_an_exit_the_output_does_not_explain_is_refused(self):
        with self.assertRaisesRegex(RuntimeError, "exited 147.*1 unowned"):
            path_probe.rpm_owned(self.CHUNK, done(147, unowned_line("/usr/local/bin/b")))

    def test_anything_on_stderr_is_refused(self):
        with self.assertRaisesRegex(RuntimeError, "No such file"):
            path_probe.rpm_owned(self.CHUNK, done(1, "", "error: file /bin/x: No such file or directory\n"))

    def test_a_signal_is_refused(self):
        with self.assertRaisesRegex(RuntimeError, "signal 9"):
            path_probe.rpm_owned(self.CHUNK, done(-9))

    def test_an_unowned_path_it_was_not_asked_about_is_refused(self):
        with self.assertRaisesRegex(RuntimeError, "not asked"):
            path_probe.rpm_owned(self.CHUNK, done(1, unowned_line("/elsewhere")))


class DpkgAnswerTest(unittest.TestCase):
    """dpkg -S (dpkg-query) exits 1 for any number of misses, each named on stderr."""

    CHUNK = ["/usr/bin/a", "/usr/local/bin/b", "/usr/local/bin/c"]

    def miss(self, path):
        return f"dpkg-query: no path found matching pattern {path}\n"

    def test_misses_on_stderr_with_exit_1_are_an_answer(self):
        err = self.miss("/usr/local/bin/b") + self.miss("/usr/local/bin/c")
        self.assertEqual(path_probe.dpkg_answer(self.CHUNK, done(1, "x: /usr/bin/a\n", err)), {"/usr/bin/a"})

    def test_all_owned_exit_0(self):
        out = "x: /usr/bin/a\ny: /usr/local/bin/b\nz: /usr/local/bin/c\n"
        self.assertEqual(path_probe.dpkg_answer(self.CHUNK, done(0, out)), set(self.CHUNK))

    def test_other_stderr_text_is_refused(self):
        with self.assertRaisesRegex(RuntimeError, "database"):
            path_probe.dpkg_answer(self.CHUNK, done(2, "", "dpkg-query: error: database locked\n"))

    def test_an_exit_that_disagrees_with_the_misses_is_refused(self):
        with self.assertRaises(RuntimeError):
            path_probe.dpkg_answer(self.CHUNK, done(0, "", self.miss("/usr/local/bin/b")))
        with self.assertRaises(RuntimeError):
            path_probe.dpkg_answer(self.CHUNK, done(1, "x: /usr/bin/a\n"))

    def test_a_signal_is_refused(self):
        with self.assertRaisesRegex(RuntimeError, "signal 15"):
            path_probe.dpkg_answer(self.CHUNK, done(-15))


class OwnedSetTest(unittest.TestCase):
    def test_rpm_is_asked_in_the_c_locale_and_its_count_read(self):
        calls = []

        def run(argv, **kwargs):
            calls.append((argv, kwargs["env"]["LC_ALL"]))
            return done(1, "p\n" + unowned_line("/usr/local/bin/b"))

        got = path_probe.owned_set("rpm", ["/usr/bin/a", "/usr/local/bin/b"], run=run)
        self.assertEqual(got, {"/usr/bin/a"})
        self.assertEqual(calls, [(["rpm", "-qf", "/usr/bin/a", "/usr/local/bin/b"], "C")])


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
