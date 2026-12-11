"""Tests of path_probe.py's base-image subtraction: the manifest the image build writes."""

import hashlib
import tempfile
import unittest
from pathlib import Path

import path_probe


def sha(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


class ReadManifestTest(unittest.TestCase):
    def test_files_and_links_are_read(self):
        got = path_probe.read_manifest(f"# header\n/usr/local/bin/node\tfile\t{sha(b'n')}\n/usr/local/bin/npm\tlink\t../lib/npm-cli.js\n")
        self.assertEqual(got, {"/usr/local/bin/node": ("file", sha(b"n")),
                               "/usr/local/bin/npm": ("link", "../lib/npm-cli.js")})

    def test_a_bad_line_or_an_empty_manifest_is_refused(self):
        for bad in ("/x\tdir\tabc\n", "x\tfile\tabc\n", "/x\tfile\n", "/x\tfile\t\n", "# only a comment\n"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                path_probe.read_manifest(bad)

    def test_a_missing_manifest_is_an_error_naming_it(self):
        with tempfile.TemporaryDirectory() as tmp:
            gone = str(Path(tmp, "base-path.manifest"))
            with self.assertRaisesRegex(RuntimeError, "no base-image manifest at " + gone):
                path_probe.load_manifest(gone)


class MarkBaseTest(unittest.TestCase):
    def test_unchanged_files_and_links_are_base_and_an_overwritten_one_is_not(self):
        with tempfile.TemporaryDirectory() as tmp:
            node = Path(tmp, "node")
            node.write_bytes(b"node")
            npm = Path(tmp, "npm")
            npm.symlink_to(node)
            npx = Path(tmp, "npx")
            npx.symlink_to(node)
            over = Path(tmp, "docker-entrypoint.sh")
            over.write_bytes(b"ours")
            mine = Path(tmp, "claude")
            mine.write_bytes(b"claude")
            manifest = {
                str(node): ("file", sha(b"node")),
                str(npm): ("link", str(node)),
                str(npx): ("link", "elsewhere"),
                str(over): ("file", sha(b"theirs")),
            }
            entries = [path_probe.Entry(path=str(p), owned=False) for p in (node, npm, npx, over, mine)]
            marked = path_probe.mark_base(entries, manifest)
            self.assertEqual([e.base for e in marked], [True, True, False, False, False])

    def test_base_survives_the_listing_round_trip(self):
        entries = [path_probe.Entry(path="/usr/local/bin/node", owned=False, base=True),
                   path_probe.Entry(path="/usr/bin/ls", owned=True)]
        self.assertEqual(path_probe.read_listing(path_probe.format_listing(entries)), entries)


class JudgeSubtractsBaseTest(unittest.TestCase):
    def test_base_entries_leave_unclassified_and_are_counted(self):
        with tempfile.TemporaryDirectory() as tmp:
            table = Path(tmp, "table.tsv")
            table.write_text("image:/usr/local/bin/claude\tBOTH\t-\t-\t-\n")
            listing = Path(tmp, "image.tsv")
            listing.write_text("/usr/local/bin/node\tbase\n/usr/local/bin/stray\tunowned\n/usr/local/bin/claude\tunowned\n")
            report = Path(tmp, "report.md")
            code = path_probe.main(["judge", "--side", "image", "--table", str(table), "--listing", str(listing),
                                    "--report", str(report)])
            text = report.read_text()
            self.assertEqual(code, 0)
            self.assertIn("- /usr/local/bin/stray", text)
            self.assertNotIn("- /usr/local/bin/node", text)
            self.assertIn("subtracted: 1", text)

    def test_the_list_verb_fails_without_its_manifest(self):
        with tempfile.TemporaryDirectory() as tmp:
            code = path_probe.main(["list", "--owner", "dpkg", "--base-manifest", str(Path(tmp, "none")),
                                    "--out", str(Path(tmp, "out")), tmp])
            self.assertEqual(code, 2)
            self.assertFalse(Path(tmp, "out").exists())


if __name__ == "__main__":
    unittest.main()
