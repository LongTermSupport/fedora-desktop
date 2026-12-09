#!/usr/bin/env python3
"""Plan 00286 Task 3.2: the real PATH directories against src-go/command-classes.tsv.

  path_probe.py list --owner rpm|dpkg [--base-manifest FILE] [--out FILE] [DIR...]
      every regular file (a link to one included) in each DIR, once per real directory, with
      whether the system package manager owns it: path<TAB>owned|unowned, one per line. With
      --base-manifest, a file the manifest lists and that is unchanged (same sha256, or a link
      to the same target) is `base` instead; a missing or malformed manifest is exit 2.
  path_probe.py image --engine ENGINE --image IMAGE --out FILE
      the same listing taken in a fresh container of IMAGE (--rm, no network): this file is
      handed to the container's python3 on stdin, so nothing is mounted. The image's own base
      manifest (BASE_MANIFEST, written by its build before anything is installed) is required.
  path_probe.py judge --side host|image --table FILE [--home DIR] --listing FILE --report FILE
      appends the comparison to the report. Exit 1 when an old (unprefixed) name of a renamed
      MACHINE command is still on PATH and the table holds no forwarding-shim row for it (its
      window is closed); every other difference is reported for a person to read, not judged.

Exit codes: 0 judged clean, 1 an old name past its window, 2 could not establish.
"""

from __future__ import annotations

import argparse
import hashlib
import os
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path

HOST_DIRS = ["~/.local/bin", "/usr/local/bin", "/usr/local/sbin", "/usr/bin", "/usr/sbin", "/bin", "/sbin"]
IMAGE_DIRS = ["/usr/local/bin", "/usr/bin", "/bin"]
IMAGE_PREFIX = "image:"
CHUNK = 400


@dataclass(frozen=True)
class Entry:
    path: str
    owned: bool
    base: bool = False


@dataclass(frozen=True)
class Row:
    path: str
    klass: str
    family: str
    exempt: str
    side: str
    runtime: str = "-"


@dataclass
class Result:
    present: int = 0
    findings: list[str] = field(default_factory=list)
    in_window: list[str] = field(default_factory=list)
    unclassified: list[str] = field(default_factory=list)
    absent: list[str] = field(default_factory=list)
    templated: list[str] = field(default_factory=list)
    runtime: list[str] = field(default_factory=list)


def parse_table(text: str, home: str) -> list[Row]:
    rows = []
    for number, line in enumerate(text.splitlines(), 1):
        if not line.strip() or line.startswith("#"):
            continue
        cols = line.split("\t")
        if len(cols) != 5:
            raise ValueError(f"table line {number}: {len(cols)} columns, want 5")
        path, klass, family, exempt, runtime = cols
        side = "host"
        if path.startswith(IMAGE_PREFIX):
            side, path = "image", path[len(IMAGE_PREFIX):]
        elif path.startswith("~/"):
            path = home.rstrip("/") + path[1:]
        rows.append(Row(path=path, klass=klass, family=family, exempt=exempt, side=side, runtime=runtime))
    return rows


def templated(path: str) -> bool:
    return any(mark in path for mark in ("{{", "<", "$"))


def old_names(row: Row) -> list[str]:
    """The names a MACHINE command had before its _<family>- rename, in its own directory."""
    directory, name = os.path.split(row.path)
    if row.klass != "MACHINE" or not name.startswith("_") or templated(row.path):
        return []
    names = [name[1:]]
    prefix = f"_{row.family}-"
    if name.startswith(prefix) and name[len(prefix):] not in names:
        names.append(name[len(prefix):])
    return [os.path.join(directory, n) for n in names]


def judge(rows: list[Row], side: str, entries: list[Entry]) -> Result:
    mine = [r for r in rows if r.side == side]
    declared = {r.path for r in mine}
    on_path = {e.path for e in entries}
    result = Result()
    for row in mine:
        if templated(row.path):
            result.templated.append(row.path)
        elif row.path in on_path:
            result.present += 1
        elif row.runtime != "-":
            result.runtime.append(row.path)
        else:
            result.absent.append(row.path)
        for old in old_names(row):
            if old in on_path:
                (result.in_window if old in declared else result.findings).append(old)
    result.unclassified = sorted(e.path for e in entries if not e.owned and e.path not in declared)
    for name in ("findings", "in_window", "absent", "templated", "runtime"):
        getattr(result, name).sort()
    return result


def candidates(path: str, real: str) -> list[str]:
    """The paths a package database may record a file under: its own, its target, merged /usr."""
    out = []
    for p in (path, real):
        for twin in (p, merged_twin(p)):
            if twin and twin not in out:
                out.append(twin)
    return out


def merged_twin(path: str) -> str:
    for short, long in (("/bin/", "/usr/bin/"), ("/sbin/", "/usr/sbin/")):
        if path.startswith(short):
            return long + path[len(short):]
        if path.startswith(long):
            return short + path[len(long):]
    return ""


RPM_UNOWNED = ("file ", " is not owned by any package")
DPKG_MISS = "dpkg-query: no path found matching pattern "
RPM_EXIT_CAP = 254


def rpm_unowned(stdout: str) -> set[str]:
    unowned = set()
    for line in stdout.splitlines():
        if line.startswith("error:"):
            raise RuntimeError(f"rpm: {line}")
        if line.startswith(RPM_UNOWNED[0]) and line.endswith(RPM_UNOWNED[1]):
            unowned.add(line[len(RPM_UNOWNED[0]):-len(RPM_UNOWNED[1])])
    return unowned


def dpkg_owned(stdout: str) -> set[str]:
    return {line.rsplit(": ", 1)[1] for line in stdout.splitlines()
            if ": " in line and not line.startswith("diversion by ")}


def refuse_signal(tool: str, done: subprocess.CompletedProcess) -> None:
    if done.returncode < 0:
        raise RuntimeError(f"{tool} was killed by signal {-done.returncode}")


def rpm_owned(chunk: list[str], done: subprocess.CompletedProcess) -> set[str]:
    """The paths of `chunk` a package owns, from one `rpm -qf` run over them.

    rpm exits with the NUMBER of arguments no package owns, capped at 254 (tools/rpm.cc
    RETVAL; lib/query.cc counts one per argument that matched nothing), so the status is a
    count, not a code. Each unowned path is named on stdout; the status is accepted only as
    the count of those lines. Anything on stderr (an rpmdb error, a path that is not there)
    or a signal is a run that did not answer.
    """
    refuse_signal("rpm -qf", done)
    if done.stderr.strip():
        raise RuntimeError(f"rpm -qf exited {done.returncode}: {done.stderr.strip()}")
    unowned = rpm_unowned(done.stdout)
    stray = unowned - set(chunk)
    if stray:
        raise RuntimeError(f"rpm -qf named a path it was not asked about: {sorted(stray)[0]}")
    if done.returncode != min(len(unowned), RPM_EXIT_CAP):
        raise RuntimeError(f"rpm -qf exited {done.returncode}, but its output names {len(unowned)} unowned path(s)")
    return set(chunk) - unowned


def dpkg_answer(chunk: list[str], done: subprocess.CompletedProcess) -> set[str]:
    """The paths of `chunk` a package owns, from one `dpkg -S` run over them.

    dpkg-query exits 1 when any pattern matched nothing (however many) and 0 when every one
    did; each miss is named on stderr. Any other stderr text, an exit other than the one the
    misses imply, or a signal is a run that did not answer.
    """
    refuse_signal("dpkg -S", done)
    misses = set()
    for line in done.stderr.splitlines():
        if not line.startswith(DPKG_MISS) or line[len(DPKG_MISS):] not in chunk:
            raise RuntimeError(f"dpkg -S exited {done.returncode}: {done.stderr.strip()}")
        misses.add(line[len(DPKG_MISS):])
    if done.returncode != (1 if misses else 0):
        raise RuntimeError(f"dpkg -S exited {done.returncode}, but it named {len(misses)} path(s) it found no owner for")
    return dpkg_owned(done.stdout)


def owned_set(owner: str, paths: list[str], run=subprocess.run) -> set[str]:
    """`run` is the test seam. The C locale, because the answers are read by their English text."""
    env = {**os.environ, "LC_ALL": "C"}
    owned: set[str] = set()
    for start in range(0, len(paths), CHUNK):
        chunk = paths[start:start + CHUNK]
        argv = ["rpm", "-qf"] if owner == "rpm" else ["dpkg", "-S"]
        done = run([*argv, *chunk], capture_output=True, text=True, check=False, env=env)
        owned |= rpm_owned(chunk, done) if owner == "rpm" else dpkg_answer(chunk, done)
    return owned


def list_dirs(dirs: list[str]) -> list[tuple[str, str]]:
    """(path, real path) of each regular file, or link to one, in each directory once."""
    seen_dirs: set[str] = set()
    out = []
    for d in dirs:
        if not os.path.isdir(d):
            continue
        real_dir = os.path.realpath(d)
        if real_dir in seen_dirs:
            continue
        seen_dirs.add(real_dir)
        with os.scandir(d) as it:
            for entry in it:
                if entry.is_file(follow_symlinks=True):
                    out.append((entry.path, os.path.realpath(entry.path)))
    return sorted(out)


def take_listing(owner: str, dirs: list[str]) -> list[Entry]:
    files = list_dirs([os.path.expanduser(d) for d in dirs])
    # Only spellings that exist: rpm and dpkg report a missing path on stderr, which is an error.
    asked = sorted({c for p, r in files for c in candidates(p, r) if os.path.lexists(c)})
    owned = owned_set(owner, asked)
    return [Entry(path=p, owned=any(c in owned for c in candidates(p, r))) for p, r in files]


def format_listing(entries: list[Entry]) -> str:
    return "".join(f"{e.path}\t{'base' if e.base else 'owned' if e.owned else 'unowned'}\n" for e in entries)


def read_listing(text: str) -> list[Entry]:
    entries = []
    for number, line in enumerate(text.splitlines(), 1):
        path, _, state = line.partition("\t")
        if state not in ("owned", "unowned", "base") or not path.startswith("/"):
            raise ValueError(f"listing line {number}: {line!r}")
        entries.append(Entry(path=path, owned=state == "owned", base=state == "base"))
    return entries


BASE_MANIFEST = "/opt/claude-yolo/base-path.manifest"
MANIFEST_KINDS = ("file", "link")


def read_manifest(text: str) -> dict[str, tuple[str, str]]:
    """path -> (kind, value): `file` with its sha256, or `link` with its target. # is a comment."""
    manifest = {}
    for number, line in enumerate(text.splitlines(), 1):
        if not line or line.startswith("#"):
            continue
        cols = line.split("\t")
        if len(cols) != 3 or cols[1] not in MANIFEST_KINDS or not cols[0].startswith("/") or not cols[2]:
            raise ValueError(f"base manifest line {number}: {line!r}")
        manifest[cols[0]] = (cols[1], cols[2])
    if not manifest:
        raise ValueError("the base manifest lists no file")
    return manifest


def load_manifest(path: str) -> dict[str, tuple[str, str]]:
    try:
        text = Path(path).read_text()
    except FileNotFoundError:
        raise RuntimeError(
            f"no base-image manifest at {path}: the image's build must write it before it installs "
            "anything (Plan 00286 Task 3.2, a request to lts-agentic-ccy); rebuild from a ccy release "
            "that does") from None
    return read_manifest(text)


def unchanged(path: str, kind: str, value: str) -> bool:
    """Whether `path` is still what the base image shipped: the same link target, or content."""
    if kind == "link":
        return os.path.islink(path) and os.readlink(path) == value
    if os.path.islink(path):
        return False
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for block in iter(lambda: handle.read(1 << 20), b""):
            digest.update(block)
    return digest.hexdigest() == value


def mark_base(entries: list[Entry], manifest: dict[str, tuple[str, str]]) -> list[Entry]:
    """Each entry the base image shipped and nothing since changed, marked `base`."""
    return [Entry(path=e.path, owned=e.owned, base=True)
            if e.path in manifest and unchanged(e.path, *manifest[e.path]) else e
            for e in entries]


def render(side: str, result: Result) -> str:
    lines = [f"\n## The {side} PATH against the class table\n",
             f"- table rows found on PATH: {result.present}"]
    for title, items in (
        ("FINDING: an old name still on PATH after its window (no forwarding-shim row)", result.findings),
        ("an old name in its window (a forwarding-shim row; Task 3.3 removes it)", result.in_window),
        ("on PATH, owned by no package and in no table row (classify or explain)", result.unclassified),
        ("a table row not on this PATH (its play has not run here)", result.absent),
        ("a row a program links when it runs (its runtime column), not on this PATH", result.runtime),
        ("a templated table row, not judged here", result.templated),
    ):
        lines.append(f"\n### {title}: {len(items)}\n")
        lines.extend(f"- {i}" for i in items)
    return "\n".join(lines) + "\n"


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(prog="path_probe.py")
    sub = parser.add_subparsers(dest="verb", required=True)
    lst = sub.add_parser("list")
    lst.add_argument("--owner", choices=["rpm", "dpkg"], required=True)
    lst.add_argument("--out")
    lst.add_argument("--base-manifest", help="mark the unchanged files this manifest lists as base")
    lst.add_argument("dirs", nargs="*", help="default: the host's PATH directories")
    img = sub.add_parser("image")
    img.add_argument("--engine", required=True)
    img.add_argument("--image", required=True)
    img.add_argument("--out", required=True)
    jdg = sub.add_parser("judge")
    jdg.add_argument("--side", choices=["host", "image"], required=True)
    for name in ("--table", "--listing", "--report"):
        jdg.add_argument(name, required=True)
    jdg.add_argument("--home", default=str(Path.home()), help="what ~/ in the table means (default: this user's)")
    args = parser.parse_args(argv)
    try:
        if args.verb == "list":
            entries = take_listing(args.owner, args.dirs or HOST_DIRS)
            if args.base_manifest:
                entries = mark_base(entries, load_manifest(args.base_manifest))
            text = format_listing(entries)
            if args.out:
                Path(args.out).write_text(text)
            else:
                sys.stdout.write(text)
            return 0
        if args.verb == "image":
            done = subprocess.run(
                [args.engine, "run", "--rm", "-i", "--pull=never", "--network=none", "--entrypoint", "python3",
                 args.image, "-", "list", "--owner", "dpkg", "--base-manifest", BASE_MANIFEST, *IMAGE_DIRS],
                input=Path(__file__).read_text(), capture_output=True, text=True, check=False)
            if done.returncode != 0:
                print(f"path_probe: {args.engine} run of {args.image} exited {done.returncode}: {done.stderr.strip()}",
                      file=sys.stderr)
                return 2
            read_listing(done.stdout)
            Path(args.out).write_text(done.stdout)
            return 0
        rows = parse_table(Path(args.table).read_text(), args.home)
        entries = read_listing(Path(args.listing).read_text())
        result = judge(rows, args.side, entries)
        base = {e.path for e in entries if e.base}
        result.unclassified = [p for p in result.unclassified if p not in base]
        with Path(args.report).open("a") as report:
            report.write(render(args.side, result))
            if args.side == "image":
                report.write(f"\n### shipped by the base image and unchanged (its manifest), subtracted: {len(base)}\n")
        print(f"{args.side}: {len(result.findings)} old name(s) past their window, "
              f"{len(result.unclassified)} unclassified, {len(result.absent)} row(s) absent", file=sys.stderr)
        return 1 if result.findings else 0
    except (OSError, ValueError, RuntimeError) as err:
        print(f"path_probe: {err}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
