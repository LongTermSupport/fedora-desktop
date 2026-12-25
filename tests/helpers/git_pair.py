"""Two repositories for a test of a helper that asks git about a directory it is given (issue #791).

The helper answers for its own directory when the environment names the other repository, and refuses a
plain directory inside the other one.
"""

from __future__ import annotations

import contextlib
import os
import subprocess
from collections.abc import Iterator, Mapping
from unittest import mock

#: A test's git reads no config of the machine (helpers/CLAUDE.md).
NO_CONFIG = {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}
_LEFT_OUT = ("GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "GIT_DIR", "GIT_WORK_TREE")


def environment() -> dict[str, str]:
    return {**{name: value for name, value in os.environ.items() if name not in _LEFT_OUT}, **NO_CONFIG}


def git(root: str, *args: str) -> str:
    return subprocess.run(["git", "-C", root, *args], check=True, capture_output=True, text=True,
                          env=environment()).stdout.strip()


class GitPair:
    """`own` and `other`, each with two commits (`commits`, by root), and `copy`, a plain directory in
    `other`. The first commit holds `files`; the second changes `own.txt` or `other.txt`."""

    def __init__(self, base: str, files: Mapping[str, str] | None = None) -> None:
        self.own, self.other = os.path.join(base, "own"), os.path.join(base, "other")
        self.copy = os.path.join(self.other, "copy")
        self.commits: dict[str, tuple[str, str]] = {}
        for root in (self.own, self.other):
            os.mkdir(root)
            git(root, "init", "-q")
            mark = f"{os.path.basename(root)}.txt"
            self.commits[root] = (self._commit(root, {**(files or {}), mark: "one\n"}), self._commit(root, {mark: "two\n"}))
        self.commits[self.copy] = self.commits[self.other]
        os.mkdir(self.copy)

    @staticmethod
    def _commit(root: str, files: Mapping[str, str]) -> str:
        for rel, text in files.items():
            path = os.path.join(root, rel)
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "w", encoding="utf-8") as handle:
                handle.write(text)
        git(root, "add", "-A")
        git(root, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
            "commit", "-q", "-m", "commit")
        return git(root, "rev-parse", "HEAD")

    def environments(self) -> tuple[dict[str, str], ...]:
        """Nothing named, then the other repository named in each way."""
        named = {"GIT_DIR": os.path.join(self.other, ".git")}
        return {}, named, {**named, "GIT_WORK_TREE": self.other}

    @contextlib.contextmanager
    def named(self, variables: Mapping[str, str]) -> Iterator[None]:
        with mock.patch.dict(os.environ, {**environment(), **variables}, clear=True):
            yield
