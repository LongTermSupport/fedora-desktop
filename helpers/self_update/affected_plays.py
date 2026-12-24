"""Which plays a set of changed paths touches, split by the unattended allowlist (Plan 00137).

A play's own file is not all it deploys: a commit that changes the ccy lib or the `cc`
launcher changes what `play-claude-yolo.yml` puts on the host. This maps changed paths to
the plays that deploy them, from the play text itself. `changed_plays.judge`, the one
judgement of which plays have to run again (for `run.bash --changed` and the health
report), reads its inputs from here.

**No YAML parser.** Helpers are stdlib-only (helpers/CLAUDE.md), so references are read
with regexes over the play text. The idioms recognised are the ones this repo uses:

- `{{ root_dir }}/<path>` anywhere on a non-comment line, and the same with root_dir's own
  definition, `{{ lookup('ansible.builtin.config', 'CONFIG_FILE') | dirname }}`, and the
  Jinja joins `root_dir ~ '/<path>'` and `root_dir + '/<path>'`. A literal path is an exact
  input, or a directory input when it ends in `/` or is a directory in the checkout. A
  rooted path whose tail is one template and a literal suffix is the paths the play text
  fills it in with (Plan 00229, Task 1.5): `{{ item }}` or `{{ item.<key> }}` under the
  task's `loop:` / `with_items:` of literals, given inline or as a list variable a walked
  file sets, and `{{ var }}` a walked file sets to a literal. Any other template or glob in
  the tail (a loop built by a filter, a renamed loop_var, `.../*.bash`, a join that goes on
  `~ var`) is an input on its literal prefix: conservative, because a regex cannot
  evaluate it.
- A reference to a Go module root (a directory holding `go.mod`, src-go) is a Go build:
  `tasks/build-go-command.yml` builds `<module>/cmd/<go_command_name>`. The play's inputs
  are then every package that command imports, transitively, within the module and from
  its vendor tree (each package's own files, test files aside, plus any directory it
  embeds), and the module's go.mod, go.sum and vendor/modules.txt. A `go_command_name`
  written `{{ var }}` is resolved through the `var:` the walked files set. A command
  built from a pinned external module (`go_command_module`) brings nothing from src-go.
- The files those references name are followed transitively when they are YAML (task
  files, vars files, imported plays). So an `include_tasks` of a task file makes that
  file's own `src:` paths inputs of the play.
- `import_playbook: <relative>`, relative to the importing file.
- `helpers.<pkg>.<module>` (`python3 -m helpers.<pkg>.x` in an argv), or a rooted path to a
  helper module: that module, plus every helper module it can run, transitively (its
  imports anywhere in it, relative ones, and a `helpers.x.y` a non-docstring string names, as
  a child's `-m` argv). Not its package whole: a module beside it that nothing it runs
  imports does not change what the play does (rule play-helper-input-unreachable,
  `tests/helpers/self_update/test_helper_reach_rule.py`). A name or path that stops at a
  directory is every module in it.
- `lookup('<name>', ...)`, `query`, `q` or a `with_<name>:` loop, where
  `lookup_plugins/<name>.py` is in the checkout: Ansible runs that plugin while it templates
  the play, so it is followed as a helper module is. Any other lookup is Ansible's own.
- What the programs a play runs read from the checkout (rule play-program-read-dropped,
  `tests/helpers/self_update/test_program_read_rule.py`). In a helper package: a path built
  from `__file__` and literal segments (`Path(__file__).parents[2] / "vars" / "x.yml"`, or
  `os.path.join` of a `dirname` climb), and a string literal naming an existing checkout path
  outside the package (a path with a `/`, or a root dot-file), unless `NOT_PLAY_INPUTS` lists it
  for that module. A bare climb (a `--repo-root` default) is not a read. In a bash file that
  is an input: the file it sources beside itself, and the Go command it builds and runs from
  the checkout (`run_go_tool` / `run_go_command` of scripts/lib/go-tool.bash), whose packages
  are inputs and whose non-test sources' literals naming checkout paths are too; and, in a
  script the play runs (named off a `src:` line), a helper module it runs with `python3 -m`
  (agent-bus-install's helpers.pingbus.bundle, which packages helper code into a zipapp). A path read
  this way is an input as content: a YAML file read is not walked as a play.

**A reference it cannot follow is reported, never dropped.** A `src:`, `file:`,
`include_*` or `vars_files` value that is not rooted, not a host path or URL, not a loop
`item`, not a variable the file defines as rooted or as a host path, not a host-only
variable, not a registered result, and not a `src` the managed host reads (slurp, fetch, a
file module's link target, or beside a true `remote_src`), is UNRESOLVED. A host-only variable is one every
walked file sets to an inventory variable falling back to an absolute path
(`{{ git_signing_key | default('/home/' + user_login + '/.ssh/id') }}`) that no walked file
and not the inventory's group_vars sets: only host_vars, outside the checkout, can, so the
path is never a checkout file and no checkout change can change it. So is a join with no literal path (`root_dir ~ '/' ~ var`), a Go
module built with no `go_command_name`, a name no walked file sets, a command the module
does not have, and a `__file__` form, a sourced file or a run Go command a program names
that cannot be read. The rule play-input-dropped (CLAUDE/QA.md,
`tests/helpers/self_update/test_dropped_input_rule.py`) holds every host play to this for
the play text, and play-program-read-dropped for the programs it runs. A missed dependency is a play that silently never re-runs, which
is the defect this helper exists to remove.

Run it:
  python3 -m helpers.self_update.affected_plays --old SHA --new SHA
  python3 -m helpers.self_update.affected_plays --changed PATH [PATH ...]

stdout carries only marker lines: `RUN <play>`, `SKIP-NOT-ALLOWED <play>`,
`UNRESOLVED <play> <where>: <value>`. A skipped play that reads a changed release pin
(`PIN_FILE`) a play that runs reads too, itself or through a pin coupled with it by value
(`value_coupled_pins`), is `SKIP-NOT-ALLOWED <play> coupled-pin <pin> ...`:
the host is left with two releases of it (rule coupled-pin-skipped-silently). Exit: 0 answered; 1 answered, but an allowlisted
play has a reference that could not be followed; 2 no answer (bad allowlist, git failed).
"""

from __future__ import annotations

import argparse
import ast
import json
import os
import posixpath
import re
import subprocess
import sys
from dataclasses import dataclass, field
from typing import TextIO

#: Repo-relative, next to the only code that reads it, as helpers/play_ledger does with
#: retired-plays.json: vars/ is Ansible's YAML, which this stdlib-only helper cannot parse.
ALLOWLIST_PATH = "helpers/self_update/unattended-plays.json"
CANDIDATE_DIR = "playbooks/imports"
#: A release pin: one file per tool directory under files/usr/local/share/ (rule
#: coupled-pin-skipped-silently, `helpers/self_update/coupled_pins.py`).
PIN_FILE = re.compile(r"files/usr/local/share/[^/]+/[^/]+\.pin")
#: The inventory's one checkout vars file; host_vars beside it is not in the checkout.
INVENTORY_GROUP_VARS = "environment/localhost/group_vars/desktop.yml"
#: Per helper module, the checkout-looking literals it names that no play running it depends
#: on, each with why. Kept in data beside this module, not in the modules (some are baked into
#: the ccy image, where an edit costs a version bump) nor in this file (whose literals it scans).
NOT_PLAY_INPUTS_FILE = os.path.join(os.path.dirname(os.path.realpath(__file__)), "not-play-inputs.json")


def _load_not_inputs(path: str) -> dict[str, dict[str, str]]:
    with open(path, encoding="utf-8") as handle:
        data = json.load(handle)
    if not isinstance(data, dict) or not all(
        isinstance(literals, dict) and all(isinstance(why, str) and why for why in literals.values())
        for literals in data.values()
    ):
        raise ValueError(f"{path} must map each module to {{literal: why}}")
    return data


NOT_PLAY_INPUTS = _load_not_inputs(NOT_PLAY_INPUTS_FILE)

EXIT_OK = 0
EXIT_UNRESOLVED = 1
EXIT_ERROR = 2

_ROOT_EXPR = (
    r"(?:\{\{\s*root_dir\s*\}\}"
    r"|\{\{\s*lookup\(\s*'ansible\.builtin\.config'\s*,\s*'CONFIG_FILE'\s*\)\s*\|\s*dirname\s*\}\})"
)
_ROOTED = re.compile(_ROOT_EXPR + r"/([A-Za-z0-9_.@+\-/]*)(\{\{)?")
_ROOTED_AT_START = re.compile(_ROOT_EXPR + "/")
_JOINED = re.compile(r"\broot_dir\s*[~+]\s*(['\"])/([^'\"]*)\1(\s*[~+])?")
_GLOB = re.compile(r"[*?\[]")
_GO_COMMAND_NAME = re.compile(r"^\s*(?:-\s+)?go_command_name\s*:\s*(.+)$")
_GO_COMMAND_MODULE = re.compile(r"^\s*(?:-\s+)?go_command_module\s*:\s*\S")
_GO_MODULE_LINE = re.compile(r"^module\s+(\S+)", re.MULTILINE)
_GO_IMPORT_BLOCK = re.compile(r"^import\s*\((.*?)^\)", re.MULTILINE | re.DOTALL)
_GO_IMPORT_ONE = re.compile(r'^import\s+(?:[\w.]+\s+)?"([^"]+)"', re.MULTILINE)
_GO_QUOTED = re.compile(r'"([^"]+)"')
_GO_EMBED = re.compile(r"^\s*//go:embed\s+(.+)$", re.MULTILINE)
_LONE_TEMPLATE = re.compile(r"^\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}$")
_KEY = re.compile(
    r"^(\s*)(?:-\s+)?(?:ansible\.builtin\.)?"
    r"(src|file|include_tasks|import_tasks|include_vars|import_playbook|vars_files)\s*:\s*(.*)$"
)
_LIST_ITEM = re.compile(r"^(\s*)-\s+(.*)$")
_HELPER_TOKEN = re.compile(r"(?<![\w.])helpers(?:\.[A-Za-z_][A-Za-z0-9_]*)+")
#: A lookup by its short name, called or run by a `with_<name>:` loop.
_LOOKUP = re.compile(r"""\b(?:lookup|query|q)\(\s*['"]([a-z_]+)['"]|^\s*(?:-\s+)?with_([a-z_]+)\s*:""")
_TEMPLATE_HEAD = re.compile(r"^\{\{\s*([A-Za-z_][A-Za-z0-9_]*)")
_URL = re.compile(r"^[a-z][a-z0-9+.-]*://")
_REGISTER = re.compile(r"^\s*register:\s*([A-Za-z_][A-Za-z0-9_]*)\s*$", re.MULTILINE)
_PY_PATH_LITERAL = re.compile(r"""(['"])([A-Za-z0-9_.@+\-/]+)\1""")
_PATH_CLIMB = re.compile(
    r"Path\(__file__\)(?:\.resolve\(\)|\.absolute\(\))?(?:((?:\.parent\b)+)|\.parents\[(\d+)\])"
    r"((?:\s*/\s*['\"][^'\"]+['\"])*)"
)
_OS_CLIMB = re.compile(
    r"((?:os\.path\.dirname\(\s*)+)os\.path\.(?:realpath|abspath)\(__file__\)[\s)]*"
    r"((?:,\s*['\"][^'\"]+['\"]\s*)*)"
)
_QUOTED = re.compile(r"['\"]([^'\"]+)['\"]")
#: A quoted or backticked span: `__file__` there is text (a docstring, a pattern), not code.
_QUOTED_SPAN = re.compile(r"(['\"`]).*?\1")
_SHEBANG = re.compile(r"^#!\s*(?:/\S*/)?(?:env\s+)?(?:bash|sh)\b")
_BASH_SOURCE = re.compile(
    r"^\s*(?:source|\.)\s+\"?"
    r"(?:\$SCRIPT_DIR|\$\{SCRIPT_DIR\}|\$\(dirname \"\$\{BASH_SOURCE\[0\]\}\"\)|\$\{BASH_SOURCE\[0\]%/\*\})"
    r"/([^\"\s]+)"
)
#: The functions of scripts/lib/go-tool.bash and the module each builds `cmd/<name>` of.
_GO_RUNNERS = {"run_go_tool": "src-go/qa", "run_go_command": "src-go"}
_BASH_GO_RUN = re.compile(r"\b(" + "|".join(_GO_RUNNERS) + r")\s+([A-Za-z0-9_-]+)")
#: A YAML line naming the file a copy or template task deploys.
_SRC_LINE = re.compile(r"^\s*(?:-\s+)?src:")
#: A helper module a script runs: `python3 [flags] -m helpers.<pkg>[.<module>]`.
_BASH_HELPER_RUN = re.compile(r"\s-m\s+(helpers(?:\.[A-Za-z_][A-Za-z0-9_]*)+)")
_GO_STRING = re.compile(r'"((?:[^"\\\n]|\\.)*)"')
#: A templated tail: one template, then the literal rest of the path, then no more template.
_TAIL = re.compile(
    r"\{\{\s*([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?)\s*\}\}([A-Za-z0-9_.@+\-/]*)(?!\{)"
)
_PATH_VALUE = re.compile(r"^[A-Za-z0-9_.@+\-/]+$")
_LIST_VAR = re.compile(r"^\{\{\s*([A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*)\s*\}\}$")
_MAPPING_LINE = re.compile(r"^([A-Za-z_][A-Za-z0-9_-]*)\s*:\s*(.*)$")
_DASH = re.compile(r"^(\s*)-(?:\s+(.*))?$")
#: The module a task's argument block belongs to, from the line that opens the block.
_MODULE_KEY = re.compile(r"^\s*(?:-\s+)?(?:ansible\.builtin\.)?([A-Za-z_][A-Za-z0-9_]*)\s*:\s*$")
#: Modules whose `src` is a file on the managed host, never on the controller: slurp and fetch
#: read it there, and the file module's is the path a link points at.
_HOST_READ_MODULES = frozenset({"slurp", "fetch", "file"})
#: A task argument naming where a module writes on the host.
_DEST_LINE = re.compile(r"^\s*dest\s*:\s*(.*)$")
#: The modules whose `dest` is a file the play puts on the host from the checkout.
_DEPLOY_MODULES = frozenset({"copy", "template"})
_REMOTE_SRC_TRUE = re.compile(r"^\s*remote_src\s*:\s*['\"]?(?:true|True|yes)['\"]?\s*(?:#.*)?$")
#: A value that is an inventory variable falling back to an absolute host path.
_HOST_DEFAULT = re.compile(r"""^\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\|\s*default\(\s*(['"])/""")


def _indent(line: str) -> int:
    return len(line) - len(line.lstrip(" "))


def _skip(line: str) -> bool:
    stripped = line.strip()
    return not stripped or stripped.startswith("#")


def _literal(value: str) -> str | None:
    """A plain path-shaped scalar, unquoted, or None for anything else."""
    value = _unquote(value)
    return value if _PATH_VALUE.match(value) else None


#: A list item: a literal, or a mapping of keys to literals (None where a value is not one).
#: None for the whole list is a list that cannot be read.
Item = str | dict[str, str | None] | None


def _flow_items(value: str) -> list[Item] | None:
    value = value.strip()
    if not (value.startswith("[") and value.endswith("]")):
        return None
    items: list[Item] = [_literal(part) for part in value[1:-1].split(",") if part.strip()]
    return None if None in items else items


def _block_items(lines: list[str], start: int, parent: int) -> list[Item] | None:
    """The block list starting at `lines[start]`, under a key indented `parent`."""
    items: list[Item] = []
    dash = None
    for line in lines[start:]:
        if _skip(line):
            continue
        indent = _indent(line)
        if indent <= parent:
            break
        item = _DASH.match(line)
        if dash is None or (item and indent == dash):
            if item is None or (dash is not None and indent != dash):
                return None
            dash = indent
            content = (item.group(2) or "").split(" #", 1)[0].strip()
            keyed = _MAPPING_LINE.match(content)
            if keyed and not content.startswith(("'", '"')):
                items.append({keyed.group(1): _literal(keyed.group(2))})
            else:
                items.append(_literal(content))
            continue
        current = items[-1]
        if indent < dash + 2 or not isinstance(current, dict):
            return None
        if indent > dash + 2:
            continue
        keyed = _MAPPING_LINE.match(line.strip())
        if keyed is None:
            return None
        current[keyed.group(1)] = _literal(keyed.group(2))
    return items if dash is not None else None


def _list_in(lines: list[str], path: list[str], start: int = 0, parent: int = -1) -> list[list[Item] | None]:
    """Every list the dotted `path` names in `lines`, each key inside the block of the last."""
    found: list[list[Item] | None] = []
    key = re.compile(rf"^(\s*)(?:-\s+)?{re.escape(path[0])}\s*:\s*(.*)$")
    for index in range(start, len(lines)):
        line = lines[index]
        if _skip(line):
            continue
        if _indent(line) <= parent:
            break
        match = key.match(line)
        if match is None:
            continue
        indent, value = len(match.group(1)), match.group(2).split(" #", 1)[0].strip()
        if len(path) > 1:
            found.extend(_list_in(lines, path[1:], index + 1, indent))
        elif not value:
            found.append(_block_items(lines, index + 1, indent))
        else:
            found.append(_flow_items(value))
    return found


@dataclass
class Inputs:
    """What a play deploys from the checkout: exact paths, path prefixes, the Go package
    directories it builds from, and the references that could not be followed.

    A Go package directory counts its own files, not its subdirectories (each is a package
    of its own) nor its `_test.go` files. `go_modules` are the Go module roots the play
    builds from and `go_commands` the command directories it builds. `go_builders` names,
    for each package, the commands built from it, which is how a reason names a change.
    `filled` names, for each `<file>:<line>` holding a templated rooted reference the play
    text fills in, the paths it was filled in with (rule play-input-dropped reads it).
    `local` names the directories the play references that hold no checkout content (no file git
    would publish but a `.gitignore`: the scratch tree `untracked/`, a runtime directory): git never
    reports a change there, so they are no input, and nothing walks them (rule
    play-input-tree-untracked).
    `dests` are the host paths the play's copy and template tasks write, as the play text
    spells them (templates unfilled), in walk order: what `changed_plays` looks for on a host
    where the play has no ledger record (issue #323).
    """

    exact: set[str] = field(default_factory=set)
    prefixes: set[str] = field(default_factory=set)
    unresolved: list[str] = field(default_factory=list)
    go_packages: set[str] = field(default_factory=set)
    go_modules: set[str] = field(default_factory=set)
    go_commands: set[str] = field(default_factory=set)
    go_builders: dict[str, set[str]] = field(default_factory=dict)
    filled: dict[str, list[str]] = field(default_factory=dict)
    local: set[str] = field(default_factory=set)
    dests: list[str] = field(default_factory=list)


@dataclass
class Report:
    run: list[str]
    skipped: list[str]
    unresolved: list[tuple[str, str]]
    #: (skipped play, changed pin) for a pin a play in `run` reads too: the host is left with
    #: two releases of it, so the cycle announces each one.
    coupled: list[tuple[str, str]] = field(default_factory=list)


def affects(inputs: Inputs, path: str) -> bool:
    if path in inputs.exact or any(path.startswith(prefix) for prefix in inputs.prefixes):
        return True
    return _go_package_of(inputs, path) is not None


def _go_package_of(inputs: Inputs, path: str) -> str | None:
    """The Go package the play builds that `path` is a file of, or None."""
    package = posixpath.dirname(path)
    if package in inputs.go_packages and not path.endswith("_test.go"):
        return package
    return None


def go_changes(inputs: Inputs, paths: list[str]) -> dict[str, set[str]]:
    """The packages among `paths` the play builds, in the order first seen, each with the
    names of the commands built from it."""
    changes: dict[str, set[str]] = {}
    for path in paths:
        package = _go_package_of(inputs, path)
        if package is not None and package not in changes:
            changes[package] = set(inputs.go_builders.get(package, ()))
    return changes


def _non_comment_lines(text: str) -> list[tuple[int, str]]:
    return [(n, line) for n, line in enumerate(text.splitlines(), 1) if not line.lstrip().startswith("#")]


def _unquote(value: str) -> str:
    """A scalar as YAML reads it: a quoted one up to its closing quote, a comment after it
    dropped; a plain one up to its comment."""
    value = value.strip()
    if value[:1] in ("'", '"'):
        end = value.find(value[0], 1)
        rest = value[end + 1:].strip() if end > 0 else None
        if rest is not None and (not rest or rest.startswith("#")):
            return value[1:end]
    return value.split(" #", 1)[0].strip()


def _safe_relpath(candidate: str) -> str | None:
    """A normalised repo-relative path, or None if it would leave the checkout."""
    if not candidate or candidate.startswith("/"):
        return None
    normal = posixpath.normpath(candidate)
    if normal == ".." or normal.startswith("../"):
        return None
    return normal


def _module_runs(rel: str, source: str) -> list[str]:
    """The dotted names a helper module can run: every `import` and `from ... import`
    anywhere in it (one in a function runs when the function does), a relative one resolved
    against its package, and a `helpers.x.y` named in a string that is not a docstring (a
    child's `[sys.executable, "-m", "helpers.x.y"]`). Read with `ast`, not a regex: an
    import list in parentheses spans lines, and the names in it are modules."""
    tree = ast.parse(source, filename=rel)
    package = rel[: -len(".py")].split("/")[:-1]
    docstrings = set()
    for node in ast.walk(tree):
        if isinstance(node, (ast.Module, ast.ClassDef, ast.FunctionDef, ast.AsyncFunctionDef)):
            first = node.body[0] if node.body else None
            if isinstance(first, ast.Expr) and isinstance(first.value, ast.Constant):
                docstrings.add(id(first.value))
    names: list[str] = []
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            names.extend(alias.name for alias in node.names)
        elif isinstance(node, ast.ImportFrom):
            base = node.module.split(".") if node.module else []
            if node.level:
                base = package[: len(package) - (node.level - 1)] + base
            names.extend(".".join(base + ([] if alias.name == "*" else [alias.name])) for alias in node.names)
        elif isinstance(node, ast.Constant) and isinstance(node.value, str) and id(node) not in docstrings:
            names.extend(_HELPER_TOKEN.findall(node.value))
    return [name for name in names if name.startswith("helpers.")]


def _defined_vars(text: str) -> set[str]:
    """Names the file defines as a rooted path, a host path or a URL: their values are
    already inputs through the rooted scan, or are not checkout files at all."""
    names = set()
    # [ \t], not \s: under MULTILINE \s crosses the newline, and `vars:` would swallow the
    # line below it as its value.
    for match in re.finditer(r"^[ \t]*([A-Za-z_][A-Za-z0-9_]*)[ \t]*:[ \t]*[\"']?(.*)$", text, re.MULTILINE):
        value = match.group(2)
        if _ROOTED_AT_START.match(value) or value.startswith("/") or _URL.match(value):
            names.add(match.group(1))
    return names


class _Walker:
    def __init__(self, repo_root: str) -> None:
        self.root = repo_root
        self.inputs = Inputs()
        self._seen_files: set[str] = set()
        self._seen_modules: set[str] = set()
        self._texts: dict[str, str] = {}
        self._module_refs: list[tuple[str, str]] = []
        self._go_names: list[tuple[str, str]] = []
        self._external_go_files: set[str] = set()
        self._go_import_cache: dict[str, set[str]] = {}
        #: Templated rooted references, resolved once every file is walked: (file, line, literal, tail, shown).
        self._templated: list[tuple[str, int, str, str, str]] = []
        #: References headed by a variable no file in their context defines, judged once
        #: every file is walked: (where, variable, value).
        self._headed: list[tuple[str, str, str]] = []
        #: Whether the YAML line being walked is a `src:` line (a file the play copies).
        self._copying = True
        self._listed: list[str] | None = None

    def _checkout(self) -> list[str]:
        """The files git would publish (`checkout_files`), listed once per walk."""
        if self._listed is None:
            self._listed = checkout_files(self.root)
        return self._listed

    def _files_in(self, directory: str) -> list[str]:
        """The files git would publish directly in `directory`, that are there."""
        return [rel for rel in self._checkout() if posixpath.dirname(rel) == directory and self._is_file(rel)]

    def _is_dir(self, rel: str) -> bool:
        return os.path.isdir(os.path.join(self.root, rel))

    def _is_file(self, rel: str) -> bool:
        return os.path.isfile(os.path.join(self.root, rel))

    def _add_path(self, rel: str, *, as_dir: bool) -> None:
        if as_dir or self._is_dir(rel):
            self.inputs.prefixes.add(rel.rstrip("/") + "/")
        else:
            self.inputs.exact.add(rel)
            if rel.endswith((".yml", ".yaml")) and self._is_file(rel):
                self.walk_yaml(rel, context="")
            elif self._is_bash(rel):
                self._walk_bash(rel, runs=not self._copying)
        self._maybe_helper_path(rel)

    def _add_read(self, rel: str) -> None:
        """A checkout path a program reads: its content is the input, so a YAML file is not
        walked (a helper that reads a play does not deploy what the play deploys)."""
        if self._is_dir(rel):
            self.inputs.prefixes.add(rel.rstrip("/") + "/")
        elif rel not in self.inputs.exact:
            self.inputs.exact.add(rel)
            if self._is_bash(rel):
                self._walk_bash(rel)
        self._maybe_helper_path(rel)

    def _checkout_literal(self, literal: str) -> str | None:
        """The checkout path a string literal in a program names, if it names one: an existing
        path with a `/`, or a dot-file of the root (`.qa-versions`). A lone dot-directory or
        `.git` is a name under some other directory (`<project>/.claude`)."""
        if literal == ".git":
            return None
        rel = _safe_relpath(literal)
        if rel is None or rel == ".":
            return None
        if "/" in literal:
            return rel if self._is_file(rel) or self._is_dir(rel) else None
        return rel if literal.startswith(".") and self._is_file(rel) else None

    def _is_bash(self, rel: str) -> bool:
        if not self._is_file(rel):
            return False
        if rel.endswith((".bash", ".sh")):
            return True
        try:
            with open(os.path.join(self.root, rel), encoding="utf-8") as handle:
                return bool(_SHEBANG.match(handle.readline()))
        except UnicodeDecodeError:
            return False

    def _walk_bash(self, rel_file: str, *, runs: bool = False) -> None:
        """A bash file's library beside it, and the Go command it builds and runs from the
        checkout (scripts/lib/go-tool.bash) with the checkout files that command names. When
        the play runs the script (`runs`), a helper module it runs with `python3 -m` too:
        agent-bus-install builds the agent-bus zipapp with helpers.pingbus.bundle. A script the
        play only copies runs its helpers later, live from the checkout, which owes no rerun."""
        with open(os.path.join(self.root, rel_file), encoding="utf-8") as handle:
            text = handle.read()
        for line_no, line in _non_comment_lines(text):
            sourced = _BASH_SOURCE.match(line)
            if sourced:
                rel = _safe_relpath(posixpath.join(posixpath.dirname(rel_file), sourced.group(1)))
                if rel is not None and self._is_file(rel):
                    self._add_read(rel)
                else:
                    self.inputs.unresolved.append(f"{rel_file}:{line_no}: {line.strip()}")
            for runner, name in _BASH_GO_RUN.findall(line):
                self._script_go_command(f"{rel_file}:{line_no}", _GO_RUNNERS[runner], name)
            if runs:
                for dotted in _BASH_HELPER_RUN.findall(line):
                    self._add_dotted(dotted)

    def _script_go_command(self, where: str, module: str, name: str) -> None:
        """A Go command a script builds and runs as the play runs: its packages, and the
        checkout files its non-test sources name, are inputs."""
        command = posixpath.join(module, "cmd", name)
        if command in self.inputs.go_commands:
            return
        if not self._is_go_module(module) or not self._is_dir(command):
            self.inputs.unresolved.append(f"{where}: runs Go command {name}, but there is no {command}")
            return
        self.inputs.go_modules.add(module)
        self.inputs.go_commands.add(command)
        self._go_dependencies(module, command)
        for package, builders in sorted(self.inputs.go_builders.items()):
            if name not in builders:
                continue
            for rel_go in self._files_in(package):
                if not rel_go.endswith(".go") or rel_go.endswith("_test.go"):
                    continue
                with open(os.path.join(self.root, rel_go), encoding="utf-8") as handle:
                    source = handle.read()
                for literal in _GO_STRING.findall(source):
                    rel = self._checkout_literal(literal)
                    if rel is not None:
                        self._add_read(rel)

    def _python_reads(self, rel_file: str, source: str) -> None:
        """The checkout paths a helper module names: a path built from `__file__` and literal
        segments, or a literal path, inside its own package or not (the package is not an
        input whole). A bare climb from `__file__` (a `--repo-root` default) is the root a
        program is handed, not a read; a `__file__` form not recognised is UNRESOLVED; a
        literal NOT_PLAY_INPUTS lists for the module is not a read a play depends on."""
        exempt = NOT_PLAY_INPUTS.get(rel_file, {})
        for line_no, line in _non_comment_lines(source):
            if "__file__" in _QUOTED_SPAN.sub("", line):
                self._file_read(f"{rel_file}:{line_no}", rel_file, line)
                continue
            for _quote, literal in _PY_PATH_LITERAL.findall(line):
                rel = self._checkout_literal(literal)
                if rel is not None and literal not in exempt:
                    self._add_read(rel)

    def _file_read(self, where: str, rel_file: str, line: str) -> None:
        climbed = _PATH_CLIMB.search(line)
        if climbed:
            levels = len(climbed.group(1).split(".parent")) - 1 if climbed.group(1) else int(climbed.group(2)) + 1
            segments = _QUOTED.findall(climbed.group(3))
        else:
            climbed = _OS_CLIMB.search(line)
            if climbed is None:
                self.inputs.unresolved.append(f"{where}: {line.strip()}")
                return
            levels = climbed.group(1).count("dirname(")
            segments = _QUOTED.findall(climbed.group(2))
        if not segments:
            return
        base = rel_file
        for _ in range(levels):
            base = posixpath.dirname(base)
        rel = _safe_relpath(posixpath.join(base, *segments))
        if rel is None or not (self._is_file(rel) or self._is_dir(rel)):
            self.inputs.unresolved.append(f"{where}: {line.strip()}")
        else:
            self._add_read(rel)

    def _maybe_helper_path(self, rel: str) -> None:
        """A checkout path under helpers/: a module brings what it runs, a directory every
        module in it. Any other file there is data, already an input as itself."""
        if not rel.startswith("helpers/"):
            return
        if rel.endswith(".py") and self._is_file(rel):
            self._add_module(rel)
        elif self._is_dir(rel):
            self._add_tree(rel)

    def _add_dotted(self, dotted: str) -> None:
        """A `helpers.<pkg>.<module>` name: the longest prefix that is a module, or a
        directory whole (a name that stops at a package reaches all of it)."""
        parts = dotted.split(".")
        for end in range(len(parts), 1, -1):
            rel = "/".join(parts[:end])
            if self._is_file(rel + ".py"):
                self._add_module(rel + ".py")
                return
            if self._is_dir(rel):
                self._add_tree(rel)
                return

    def _add_tree(self, rel_dir: str) -> None:
        tree = rel_dir.rstrip("/") + "/"
        self.inputs.prefixes.add(tree)
        for rel in self._checkout():
            if rel.startswith(tree) and rel.endswith(".py") and self._is_file(rel):
                self._add_module(rel)

    def _add_module(self, rel: str) -> None:
        """A helper module the play runs: itself, what it reads, and every helper module it
        can run in turn (`_module_runs`). Its package is not an input whole: a module beside
        it that it never imports does not change what the play does."""
        if rel in self._seen_modules:
            return
        self._seen_modules.add(rel)
        self.inputs.exact.add(rel)
        with open(os.path.join(self.root, rel), encoding="utf-8") as handle:
            source = handle.read()
        self._python_reads(rel, source)
        for dotted in _module_runs(rel, source):
            self._add_dotted(dotted)

    def _rooted(self, rel_file: str, line_no: int, line: str) -> None:
        where = f"{rel_file}:{line_no}"
        for match in _ROOTED.finditer(line):
            if match.group(2):
                self._templated.append((rel_file, line_no, match.group(1), line[match.start(2):], match.group(0)))
                continue
            self._reference(where, match.group(1), False, match.group(0))
        for match in _JOINED.finditer(line):
            self._reference(where, match.group(2), bool(match.group(3)), match.group(0))

    def _reference(self, where: str, literal: str, templated: bool, shown: str) -> None:
        """One checkout reference: `literal` is its path, `templated` when more follows it."""
        glob = _GLOB.search(literal)
        if glob:
            literal, templated = literal[: glob.start()], True
        if templated:
            prefix = _safe_relpath(literal.rstrip("/")) if literal.rstrip("/") else None
            if prefix is None:
                self.inputs.unresolved.append(f"{where}: {shown}")
            elif self._is_go_module(prefix):
                self._module_refs.append((where, prefix))
            else:
                self.inputs.prefixes.add(literal if literal.endswith("/") else prefix)
                self._maybe_helper_path(prefix)
            return
        rel = _safe_relpath(literal)
        if rel is None or rel == ".":
            self.inputs.unresolved.append(f"{where}: {shown}")
        elif self._is_go_module(rel):
            self._module_refs.append((where, rel))
        else:
            self._add_path(rel, as_dir=literal.endswith("/"))

    def finish_templates(self) -> None:
        """Each templated rooted reference: the paths the play text fills it in with, or its
        literal prefix when it cannot say. A resolved path may walk a file with more."""
        # A templated path is a copy loop's file; a script the play runs is named in full.
        self._copying = True
        while self._templated:
            rel_file, line_no, literal, tail, shown = self._templated.pop(0)
            paths = self._filled_in(rel_file, line_no, literal, tail)
            if paths is None:
                self._reference(f"{rel_file}:{line_no}", literal, True, shown)
                continue
            filled = self.inputs.filled.setdefault(f"{rel_file}:{line_no}", [])
            for rel, as_dir in paths:
                filled.append(rel)
                self._add_path(rel, as_dir=as_dir)

    def _filled_in(self, rel_file: str, line_no: int, literal: str, tail: str) -> list[tuple[str, bool]] | None:
        """The checkout paths `literal` + `tail` stands for, each with whether it is a
        directory, or None when the template is not one the play text fills with literals."""
        tail_match = _TAIL.match(tail)
        prefix = _safe_relpath(literal.rstrip("/")) if literal.rstrip("/") else None
        if tail_match is None or prefix is None or self._is_go_module(prefix):
            return None
        name, suffix = tail_match.group(1), tail_match.group(2)
        if name == "item" or name.startswith("item."):
            items = self._loop_items(rel_file, line_no)
            key = name.partition(".")[2]
            if items is None:
                values = None
            elif key:
                values = [item.get(key) if isinstance(item, dict) else None for item in items]
            else:
                values = items
        elif "." in name:
            return None
        else:
            values = self._scalar_values(name)
        if not values or any(not isinstance(value, str) for value in values):
            return None
        paths = []
        for value in values:
            rel = _safe_relpath(literal + value + suffix)
            if rel is None or not (rel + "/").startswith(prefix + "/"):
                return None
            paths.append((rel, suffix.endswith("/")))
        return paths

    def _loop_items(self, rel_file: str, line_no: int) -> list[Item] | None:
        """The items of the `loop:` / `with_items:` of the task holding line `line_no`."""
        lines = self._texts[rel_file].splitlines()
        index = line_no - 1
        if _DASH.match(lines[index]):
            return None
        own = _indent(lines[index])
        start = next((j for j in range(index - 1, -1, -1)
                      if not _skip(lines[j]) and _DASH.match(lines[j]) and _indent(lines[j]) < own), None)
        if start is None:
            return None
        task = _indent(lines[start])
        key_indent = task + 2
        found: list[list[Item] | None] = []
        for j in range(start + 1, len(lines)):
            line = lines[j]
            if _skip(line):
                continue
            if _indent(line) <= task:
                break
            if _indent(line) != key_indent:
                continue
            keyed = _MAPPING_LINE.match(line.strip())
            if keyed is None:
                continue
            key, value = keyed.group(1), keyed.group(2).split(" #", 1)[0].strip()
            if key == "loop_control" and self._renames_item(lines, j + 1, key_indent):
                return None
            if key not in ("loop", "with_items"):
                continue
            if not value:
                found.append(_block_items(lines, j + 1, key_indent))
            elif value.startswith("["):
                found.append(_flow_items(value))
            else:
                named = _LIST_VAR.match(_unquote(value))
                found.append(self._list_values(named.group(1)) if named else None)
        if len(found) != 1:
            return None
        return found[0]

    @staticmethod
    def _renames_item(lines: list[str], start: int, parent: int) -> bool:
        """Whether the `loop_control:` block starting at `lines[start]` sets a `loop_var`."""
        for line in lines[start:]:
            if _skip(line):
                continue
            if _indent(line) <= parent:
                return False
            if line.strip().startswith("loop_var:"):
                return True
        return False

    def _list_values(self, dotted: str) -> list[Item] | None:
        """Every item of the list variable `dotted`, from every walked file that sets it."""
        lists = [found for text in self._texts.values()
                 for found in _list_in(text.splitlines(), dotted.split("."))]
        if not lists or any(found is None for found in lists):
            return None
        return [item for found in lists for item in found]

    def _scalar_values(self, name: str) -> list[str | None] | None:
        """Every value a walked file sets `name` to; None in place of one that is not a literal."""
        setting = re.compile(rf"^\s*(?:-\s+)?{re.escape(name)}\s*:\s*(.*)$")
        values: list[str | None] = []
        for text in self._texts.values():
            for _line_no, line in _non_comment_lines(text):
                found = setting.match(line)
                if found:
                    values.append(_literal(found.group(1)))
        return values or None

    def finish_headed(self) -> None:
        """Each reference headed by a variable its context does not define: a host path when
        every walked file that sets the variable sets it to a host-only one, else UNRESOLVED."""
        for where, name, value in self._headed:
            if not self._is_host_path_var(name):
                self.inputs.unresolved.append(f"{where}: {value}")

    def _settings(self, name: str, texts: list[str]) -> list[str]:
        setting = re.compile(rf"^\s*(?:-\s+)?{re.escape(name)}\s*:\s*(.*)$")
        return [_unquote(found.group(1)) for text in texts for _line_no, line in _non_comment_lines(text)
                if (found := setting.match(line))]

    def _is_host_path_var(self, name: str) -> bool:
        """Whether a walked file sets `name`, and only ever to an inventory variable falling
        back to an absolute path (`{{ key | default('/home/' ...) }}`), where neither a
        walked file nor the inventory's group_vars sets that inventory variable. It is then
        set only by host_vars, which is not in the checkout, or is the host path: either way
        no checkout change can change the file it names."""
        values = self._settings(name, list(self._texts.values()))
        if not values:
            return False
        group_vars_path = os.path.join(self.root, INVENTORY_GROUP_VARS)
        checkout = list(self._texts.values())
        if os.path.isfile(group_vars_path):
            with open(group_vars_path, encoding="utf-8") as handle:
                checkout.append(handle.read())
        for value in values:
            host = _HOST_DEFAULT.match(value)
            if host is None or self._settings(host.group(1), checkout):
                return False
        return True

    def _is_go_module(self, rel: str) -> bool:
        return self._is_file(posixpath.join(rel, "go.mod"))

    def _go_line(self, rel_file: str, line_no: int, line: str) -> None:
        named = _GO_COMMAND_NAME.match(line)
        if named:
            self._go_names.append((f"{rel_file}:{line_no}", _unquote(named.group(1))))
        if _GO_COMMAND_MODULE.match(line):
            self._external_go_files.add(rel_file)

    def finish_go(self) -> None:
        """Turn each Go module reference into the packages of the commands built from it."""
        for where, module in self._module_refs:
            if not self._go_names:
                self.inputs.unresolved.append(
                    f"{where}: the Go module {module} is built from, but no go_command_name says what"
                )
                continue
            self.inputs.go_modules.add(module)
            for name_at, value in self._go_names:
                for name in self._command_names(name_at, value):
                    self._go_command(name_at, module, name)

    def _command_names(self, where: str, value: str) -> list[str]:
        """The command names a `go_command_name` value stands for: itself, or every literal
        a walked file sets the one variable it is to."""
        if "{{" not in value:
            return [value]
        lone = _LONE_TEMPLATE.match(value)
        names: list[str] = []
        if lone:
            setting = re.compile(
                rf"^\s*(?:-\s+)?{lone.group(1)}\s*:\s*[\"']?([A-Za-z0-9_.-]+)[\"']?\s*(?:#.*)?$"
            )
            for text in self._texts.values():
                for _line_no, line in _non_comment_lines(text):
                    found = setting.match(line)
                    if found and found.group(1) not in names:
                        names.append(found.group(1))
        if not names:
            self.inputs.unresolved.append(f"{where}: go_command_name {value}, which no walked file sets")
        return names

    def _go_command(self, where: str, module: str, name: str) -> None:
        command = posixpath.join(module, "cmd", name)
        if self._is_dir(command):
            self.inputs.go_commands.add(command)
            self._go_dependencies(module, command)
            return
        if where.rsplit(":", 1)[0] in self._external_go_files:
            return
        self.inputs.unresolved.append(f"{where}: go_command_name {name}, but there is no {command}")

    def _go_dependencies(self, module: str, command: str) -> None:
        """Every package `command` imports, transitively, within `module` and its vendor tree.

        Read from the source rather than asked of the Go toolchain, so an answer needs no
        toolchain. Every non-test file counts, whatever its build constraint: a superset of
        one build, never less (the real-repo test holds it to `go list -deps`).
        """
        with open(os.path.join(self.root, module, "go.mod"), encoding="utf-8") as handle:
            declared = _GO_MODULE_LINE.search(handle.read())
        if declared is None:
            raise ValueError(f"{module}/go.mod declares no module")
        module_path = declared.group(1)
        for meta in ("go.mod", "go.sum", "vendor/modules.txt"):
            if self._is_file(posixpath.join(module, meta)):
                self.inputs.exact.add(posixpath.join(module, meta))
        name = posixpath.basename(command)
        pending = [command]
        while pending:
            package = pending.pop()
            builders = self.inputs.go_builders.setdefault(package, set())
            if name in builders:
                continue
            builders.add(name)
            self.inputs.go_packages.add(package)
            if package not in self._go_import_cache:
                self._go_import_cache[package] = self._go_imports(package)
            for imported in self._go_import_cache[package]:
                if imported == module_path or imported.startswith(module_path + "/"):
                    pending.append(module + imported[len(module_path):])
                elif self._is_dir(posixpath.join(module, "vendor", imported)):
                    pending.append(posixpath.join(module, "vendor", imported))

    def _go_imports(self, package: str) -> set[str]:
        """The import paths of a package's non-test files. The directories they embed become
        prefixes as they are read."""
        imports: set[str] = set()
        for rel_go in self._files_in(package):
            if not rel_go.endswith(".go") or rel_go.endswith("_test.go"):
                continue
            with open(os.path.join(self.root, rel_go), encoding="utf-8") as handle:
                source = handle.read()
            for block in _GO_IMPORT_BLOCK.findall(source):
                for line in block.splitlines():
                    imports.update(_GO_QUOTED.findall(line.split("//", 1)[0]))
            imports.update(_GO_IMPORT_ONE.findall(source))
            for patterns in _GO_EMBED.findall(source):
                for pattern in patterns.split():
                    self._go_embed(package, pattern.strip("\"`").removeprefix("all:"))
        return imports

    def _go_embed(self, package: str, pattern: str) -> None:
        """An embedded directory, or a glob that can match one, is a prefix input. A plain
        file of the package's own directory is counted already."""
        glob = _GLOB.search(pattern)
        literal = pattern[: glob.start()] if glob else pattern
        if glob:
            directory = literal.rstrip("/") if literal.endswith("/") else posixpath.dirname(literal)
        elif self._is_dir(posixpath.join(package, literal)):
            directory = literal.rstrip("/")
        else:
            directory = posixpath.dirname(literal)
            if not directory:
                return
        rel = _safe_relpath(posixpath.join(package, directory) if directory else package)
        if rel is None or not rel.startswith(package):
            raise ValueError(f"{package}: //go:embed {pattern} names a path outside the package")
        self.inputs.prefixes.add(rel + "/")

    def _classify(self, rel_file: str, line_no: int, key: str, value: str, context: str) -> None:
        value = _unquote(value)
        if not value or _ROOTED_AT_START.match(value) or value.startswith("/") or _URL.match(value):
            return
        if key == "src" and self._reads_on_host(rel_file, line_no):
            return
        where = f"{rel_file}:{line_no}"
        head = _TEMPLATE_HEAD.match(value)
        if head:
            name = head.group(1)
            if name == "item" or name in _defined_vars(context) or name in _REGISTER.findall(context):
                return
            self._headed.append((where, name, value))
            return
        if "{{" in value:
            self.inputs.unresolved.append(f"{where}: {value}")
            return
        base = posixpath.dirname(rel_file)
        places = [base] if key == "import_playbook" else [base, f"{base}/files", f"{base}/templates"]
        for place in places:
            rel = _safe_relpath(posixpath.join(place, value))
            if rel is not None and (self._is_file(rel) or self._is_dir(rel)):
                self._add_path(rel, as_dir=False)
                return
        self.inputs.unresolved.append(f"{where}: {value}")

    def _reads_on_host(self, rel_file: str, line_no: int) -> bool:
        """Whether the `src:` at `line_no` names a file on the managed host: an argument of a
        module that reads there (slurp, fetch, a file module's link target), or beside a true
        `remote_src`. Such a path is
        never a checkout file; a rooted one is still an input, through the rooted scan."""
        lines = self._texts[rel_file].splitlines()
        own = _indent(lines[line_no - 1])
        parent = self._parent_line(rel_file, line_no)
        if parent is None:
            return False
        module = _MODULE_KEY.match(lines[parent])
        if module and module.group(1) in _HOST_READ_MODULES:
            return True
        for line in lines[parent + 1:]:
            if _skip(line):
                continue
            if _indent(line) < own:
                break
            if _indent(line) == own and _REMOTE_SRC_TRUE.match(line):
                return True
        return False

    def _parent_line(self, rel_file: str, line_no: int) -> int | None:
        """The index of the line opening the block that line `line_no` is an argument of."""
        lines = self._texts[rel_file].splitlines()
        own = _indent(lines[line_no - 1])
        return next((j for j in range(line_no - 2, -1, -1)
                     if not _skip(lines[j]) and _indent(lines[j]) < own), None)

    def _dest(self, rel_file: str, line_no: int, line: str) -> None:
        """Keep the `dest:` of a copy or template task (`Inputs.dests`)."""
        dest = _DEST_LINE.match(line)
        if not dest:
            return
        parent = self._parent_line(rel_file, line_no)
        module = None if parent is None else _MODULE_KEY.match(self._texts[rel_file].splitlines()[parent])
        if module and module.group(1) in _DEPLOY_MODULES:
            self.inputs.dests.append(_unquote(dest.group(1)))

    def walk_yaml(self, rel_file: str, *, context: str) -> None:
        if rel_file in self._seen_files:
            return
        self._seen_files.add(rel_file)
        self.inputs.exact.add(rel_file)
        with open(os.path.join(self.root, rel_file), encoding="utf-8") as handle:
            text = handle.read()
        self._texts[rel_file] = text
        context = context + "\n" + text
        list_key: tuple[str, int] | None = None
        copying_outer = self._copying
        for line_no, line in _non_comment_lines(text):
            # A path on a `src:` line is a file the play copies; anywhere else (an argv, a
            # variable an argv uses) a script there is one the play runs.
            self._copying = bool(_SRC_LINE.match(line))
            self._rooted(rel_file, line_no, line)
            self._go_line(rel_file, line_no, line)
            self._dest(rel_file, line_no, line)
            for dotted in _HELPER_TOKEN.findall(line):
                self._add_dotted(dotted)
            for called, looped in _LOOKUP.findall(line):
                plugin = f"lookup_plugins/{called or looped}.py"
                if self._is_file(plugin):
                    self._add_module(plugin)
            if list_key is not None:
                item = _LIST_ITEM.match(line)
                if item and len(item.group(1)) > list_key[1]:
                    self._classify(rel_file, line_no, list_key[0], item.group(2), context)
                    continue
                if line.strip():
                    list_key = None
            keyed = _KEY.match(line)
            if not keyed:
                continue
            indent, key, value = keyed.group(1), keyed.group(2), keyed.group(3)
            if key == "vars_files" and not value.strip():
                list_key = (key, len(indent))
                continue
            self._classify(rel_file, line_no, key, value, context)
        self._copying = copying_outer


def play_inputs(repo_root: str, play: str) -> Inputs:
    """Every checkout path `play` deploys, and every reference it could not follow."""
    walker = _Walker(repo_root)
    walker.walk_yaml(play, context="")
    walker.finish_templates()
    walker.finish_headed()
    walker.finish_go()
    local = untracked_trees(repo_root, walker.inputs.prefixes)
    walker.inputs.prefixes -= local
    walker.inputs.local |= local
    return walker.inputs


def _git_env() -> dict[str, str]:
    """The environment git runs in: no global or system config, which could sign, page or
    redirect it (helpers/CLAUDE.md)."""
    env = {key: value for key, value in os.environ.items()
           if key not in ("GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS")}
    env["GIT_CONFIG_GLOBAL"] = os.devnull
    env["GIT_CONFIG_NOSYSTEM"] = "1"
    return env


def _git(repo_root: str, *args: str) -> str:
    done = subprocess.run(["git", "-C", repo_root, *args], capture_output=True, text=True, check=False, env=_git_env())
    if done.returncode != 0:
        raise ValueError(f"git {args[0]} in {repo_root!r} failed: {done.stderr.strip()}")
    return done.stdout


def checkout_files(repo_root: str) -> list[str]:
    """Every file git would publish from the checkout at `repo_root`, sorted: tracked, and
    untracked but not ignored (a new task file not yet committed counts). These are the only
    files a play's input directory holds; an ignored one (`__pycache__/*.pyc`, build output) is a
    local artefact git never reports a change to (rule play-input-listed-past-git). A tracked
    file deleted from the working tree is still listed; a reader checks the file is there.

    Raises when git cannot answer or `repo_root` is not the top of a checkout: a walk instead
    would count every ignored file."""
    if _git(repo_root, "rev-parse", "--show-prefix").strip():
        raise ValueError(f"{repo_root!r} is inside a git checkout, not the top of one")
    return sorted(path for path in _git(repo_root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").split("\0")
                  if path)


def untracked_trees(repo_root: str, prefixes: set[str]) -> set[str]:
    """The prefixes that hold no checkout content: no file git would publish under them but a
    `.gitignore` (`checkout_files`). A prefix is matched as a string (a templated one can end
    inside a name), so the whole list is read once."""
    if not prefixes:
        return set()
    content = [path for path in checkout_files(repo_root) if posixpath.basename(path) != ".gitignore"]
    return {prefix for prefix in prefixes if not any(path.startswith(prefix) for path in content)}


def candidate_plays(repo_root: str) -> list[str]:
    """Every play file under playbooks/imports/ git would publish, nested optional plays
    included; an ignored one is a local file, no play of the checkout. playbook-main.yml is an
    aggregator of these, and playbooks/dev/ operates on the repo rather than the host, so neither
    is a candidate. A tracked play deleted from the working tree is gone, so no candidate. A play
    name that is not a regular file (a dangling link) is refused, never skipped: skipped, it
    would silently stop being a candidate, and a change it depends on would never run it."""
    found = []
    for rel in checkout_files(repo_root):
        if not rel.startswith(CANDIDATE_DIR + "/") or not rel.endswith((".yml", ".yaml")):
            continue
        path = os.path.join(repo_root, rel)
        if not os.path.lexists(path):
            continue
        if not os.path.isfile(path):
            raise ValueError(f"{rel} is not a regular file, so it cannot be read as a play")
        found.append(rel)
    return found


def load_allowlist(repo_root: str) -> list[str]:
    """The plays the timer may run unattended (D2). Refused, never read around: a bad
    entry would either run a play nobody allowed or silently drop one that was."""
    path = os.path.join(repo_root, ALLOWLIST_PATH)
    try:
        with open(path, encoding="utf-8") as handle:
            data = json.load(handle)
    except (OSError, json.JSONDecodeError) as error:
        raise ValueError(f"the unattended allowlist {ALLOWLIST_PATH} cannot be read: {error}") from error
    if not isinstance(data, list):
        raise ValueError(f"the unattended allowlist {ALLOWLIST_PATH} must be a JSON list of play paths")
    plays: list[str] = []
    for entry in data:
        if not isinstance(entry, str) or _safe_relpath(entry) != entry:
            raise ValueError(f"allowlist entry {entry!r} is not a normalised repo-relative path")
        if not entry.startswith(CANDIDATE_DIR + "/") or not entry.endswith((".yml", ".yaml")):
            raise ValueError(f"allowlist entry {entry!r} is not a play under {CANDIDATE_DIR}/")
        if not os.path.isfile(os.path.join(repo_root, entry)):
            raise ValueError(f"allowlist entry {entry!r} does not exist in the checkout")
        if entry in plays:
            raise ValueError(f"allowlist names {entry!r} twice")
        plays.append(entry)
    return plays


@dataclass(frozen=True)
class ValueCoupling:
    """`pin`'s key `key` records `other`'s key `other_key`: the two hold one value."""

    pin: str
    key: str
    other: str
    other_key: str


#: A top-level `var: value` line of a pin file, the form the plays and check_pins.py read.
_PIN_KEY = re.compile(r"^([A-Za-z_][A-Za-z0-9_]*):(?:\s|$)", re.MULTILINE)


def _pin_tool(pin: str) -> str:
    """The tool directory a pin sits in, as its keys spell it (`agent-bus` as `agent_bus`)."""
    return pin.split("/")[-2].replace("-", "_")


def pin_keys(repo_root: str, pin: str) -> list[str]:
    """The top-level keys of a pin file; a pin deleted from the working tree has none."""
    path = os.path.join(repo_root, pin)
    if not os.path.isfile(path):
        return []
    with open(path, encoding="utf-8") as source:
        return _PIN_KEY.findall(source.read())


def value_coupled_pins(repo_root: str) -> list[ValueCoupling]:
    """Every pair of pins coupled by value, read from the pin files' own key names (rule
    coupled-pin-skipped-silently). A pin's keys are named for its tool (`ccy_version` in
    ccy/ccy-release.pin); a key named for its own tool and then for another pin's key, itself
    named for that pin's tool, is this pin's record of that value: `ccy_teamchat_version` is the
    ccy release's record of teamchat-release.pin's `teamchat_version`, which the image carries
    and the Go test ccy-release-drift holds equal. The two move together, so a play that reads
    either one reads the pair. The same key in two pins (both tuwunel.pin files' tuwunel_version)
    is not a record of one by the other."""
    pins = [path for path in checkout_files(repo_root) if PIN_FILE.fullmatch(path)]
    keys = {pin: pin_keys(repo_root, pin) for pin in pins}
    found = []
    for pin in pins:
        own = _pin_tool(pin) + "_"
        for key in keys[pin]:
            for other in pins:
                other_key = key[len(own):]
                if (other != pin and key.startswith(own) and other_key.startswith(_pin_tool(other) + "_")
                        and other_key in keys[other]):
                    found.append(ValueCoupling(pin, key, other, other_key))
    return found


def partners(couplings: list[ValueCoupling], pin: str) -> set[str]:
    """The pins coupled by value with `pin`, either way round and through any chain: a bump
    of one moves the next, so A-B and B-C make A and C partners."""
    found: set[str] = set()
    pending = [pin]
    while pending:
        current = pending.pop()
        for c in couplings:
            for near, far in ((c.pin, c.other), (c.other, c.pin)):
                if near == current and far != pin and far not in found:
                    found.add(far)
                    pending.append(far)
    return found


@dataclass(frozen=True)
class GoModuleCoupling:
    """`pin`'s key `key` names the version `go_mod` builds `module` at: the two hold one value."""

    pin: str
    key: str
    go_mod: str
    module: str
    version: str


#: A top-level `var: value` scalar line of a pin file; the value ends at a ` #` comment.
_PIN_SCALAR = re.compile(r"""^([A-Za-z_][A-Za-z0-9_]*):[ \t]+['"]?([^'"\s#]+)['"]?[ \t]*(?:#.*)?$""", re.MULTILINE)
_GO_MOD_DIRECTIVE = re.compile(r"^(require|replace)\s*(\()?\s*(.*)$")


def pin_values(repo_root: str, pin: str) -> list[tuple[str, str]]:
    """The top-level scalar `key: value` pairs of a pin file, in file order."""
    path = os.path.join(repo_root, pin)
    if not os.path.isfile(path):
        return []
    with open(path, encoding="utf-8") as source:
        return _PIN_SCALAR.findall(source.read())


def go_mod_builds(text: str) -> list[tuple[str, str]]:
    """The `(module, version)` a go.mod compiles for each module it requires, in file order,
    block and single-line forms alike. A `replace` of the module (of every version, or of the
    required one) decides it: a replacement module's version is compiled, and a replacement by a
    directory (no version) compiles that directory, so the module is left out."""
    required: list[tuple[str, str]] = []
    replaced: dict[tuple[str, str | None], str | None] = {}
    block = None
    for raw in text.splitlines():
        line = raw.split("//", 1)[0].strip()
        if block is not None and line == ")":
            block = None
            continue
        body = line
        if block is None:
            directive = _GO_MOD_DIRECTIVE.match(line)
            if directive is None:
                continue
            if directive.group(2):
                block = directive.group(1)
                continue
            kind, body = directive.group(1), directive.group(3)
        else:
            kind = block
        words = body.split()
        if kind == "require" and len(words) == 2:
            required.append((words[0], words[1]))
        elif kind == "replace" and "=>" in words:
            left, right = words[:words.index("=>")], words[words.index("=>") + 1:]
            replaced[(left[0], left[1] if len(left) > 1 else None)] = right[1] if len(right) > 1 else None
    built = []
    for module, version in required:
        for key in ((module, version), (module, None)):
            if key in replaced:
                version = replaced[key]
                break
        if version is not None:
            built.append((module, version))
    return built


def _module_name(module: str) -> str:
    """The last word of a module path's last element, a major-version suffix dropped:
    `teamchat` for github.com/LongTermSupport/lts-agentic-teamchat."""
    elements = module.split("/")
    if len(elements) > 1 and re.fullmatch(r"v[0-9]+", elements[-1]):
        elements.pop()
    return re.split(r"[-_.]", elements[-1])[-1].lower()


#: A Go pseudo-version, in its three forms (vX.0.0-<time>-<hash>, vX.Y.Z-0.<time>-<hash> and
#: vX.Y.Z-<pre>.0.<time>-<hash>): the 12 hex digits are the start of the commit it builds.
_GO_PSEUDO_VERSION = re.compile(r"v[0-9]+\.[0-9]+\.[0-9]+-(?:[0-9A-Za-z.-]*\.)?[0-9]{14}-([0-9a-f]{12})(?:\+incompatible)?")
_COMMIT = re.compile(r"[0-9a-f]{40}")


def _same_build(value: str, version: str) -> bool:
    """A pin value names the build a go.mod version does: the same version, or the commit a
    pseudo-version's hash starts."""
    if value == version:
        return True
    pseudo = _GO_PSEUDO_VERSION.fullmatch(version)
    return pseudo is not None and _COMMIT.fullmatch(value) is not None and value.startswith(pseudo.group(1))


def go_module_couplings(repo_root: str) -> list[GoModuleCoupling]:
    """Every pin key that names the version a go.mod of the checkout compiles a module at (rule
    coupled-pin-skipped-silently). src-go/go.mod requires the teamchat module at the release
    teamchat-release.pin's `teamchat_version` names (the Go test
    TestTheVendoredTeamchatIsThePinnedRelease holds the two equal), so a bump moves both, and a
    play that compiles the module into a command reads the pin. The key must name the module
    (one of its `_` words is the module's name, `_module_name`) as well as hold its version, so
    ccy_version, equal by chance, is none. A pseudo-version couples with a key holding the full
    commit its hash starts (`_same_build`), as ccy_source_commit would. A go.mod under a `vendor` or `testdata` directory is
    no module of the checkout's own builds."""
    files = checkout_files(repo_root)
    pins = [path for path in files if PIN_FILE.fullmatch(path)]
    values = {pin: pin_values(repo_root, pin) for pin in pins}
    found = []
    for go_mod in files:
        parts = go_mod.split("/")
        if parts[-1] != "go.mod" or "vendor" in parts or "testdata" in parts:
            continue
        if not os.path.isfile(os.path.join(repo_root, go_mod)):
            continue
        with open(os.path.join(repo_root, go_mod), encoding="utf-8") as source:
            builds = go_mod_builds(source.read())
        for module, version in builds:
            name = _module_name(module)
            for pin in pins:
                found.extend(GoModuleCoupling(pin, key, go_mod, module, version) for key, value in values[pin]
                             if _same_build(value, version) and name in key.lower().split("_")[:-1])
    return found


def compiles(inputs: Inputs, coupling: GoModuleCoupling) -> bool:
    """Whether the play compiles the coupled module into a command: it builds a package of the
    module's vendor tree, or, for a module with no vendor tree (built from the module cache,
    which the walk cannot read), it builds a command of that module at all. A play that only
    deploys the go.mod file and builds another module (play-python.yml: src-go/go.mod is among
    its inputs, and it builds src-go/qa's qa-toolchain) compiles nothing of it, and nor does one
    whose build task takes a command from another repository (play-md-viewer.yml's
    go_command_module), which builds no command of this checkout's module."""
    module_dir = posixpath.dirname(coupling.go_mod)
    vendored = posixpath.join(module_dir, "vendor", coupling.module)
    if any(package == vendored or package.startswith(vendored + "/") for package in inputs.go_packages):
        return True
    has_vendor = posixpath.join(module_dir, "vendor", "modules.txt") in inputs.exact
    return not has_vendor and any(posixpath.dirname(posixpath.dirname(cmd)) == module_dir for cmd in inputs.go_commands)


def reads_pin(inputs: Inputs, pin: str, go_couplings: list[GoModuleCoupling]) -> bool:
    """A play reads a pin when it deploys the pin file, or compiles a Go module at the version
    the pin names (`go_module_couplings`)."""
    return affects(inputs, pin) or any(c.pin == pin and compiles(inputs, c) for c in go_couplings)


def decide(repo_root: str, changed: list[str]) -> Report:
    allowed = load_allowlist(repo_root)
    run, skipped, unresolved = [], [], []
    pins = [path for path in changed if PIN_FILE.fullmatch(path)]
    go_couplings = go_module_couplings(repo_root) if pins else []
    pins_read: dict[str, list[str]] = {}
    for play in candidate_plays(repo_root):
        inputs = play_inputs(repo_root, play)
        read = [pin for pin in pins if reads_pin(inputs, pin, go_couplings)]
        hit = bool(read) or any(affects(inputs, path) for path in changed)
        if hit:
            (run if play in allowed else skipped).append(play)
            pins_read[play] = read
        if hit or play in allowed:
            unresolved.extend((play, where) for where in inputs.unresolved)
    moved = {pin for play in run for pin in pins_read[play]}
    if pins:
        couplings = value_coupled_pins(repo_root)
        moved |= {partner for pin in moved for partner in partners(couplings, pin)}
    coupled = [(play, pin) for play in skipped for pin in pins_read[play] if pin in moved]
    return Report(run=run, skipped=skipped, unresolved=unresolved, coupled=coupled)


def changed_between(repo_root: str, old: str, new: str) -> list[str]:
    """Paths changed from `old` to `new`. `--no-renames`, so a moved file names both ends."""
    for ref in (old, new):
        if not ref or ref.startswith("-"):
            raise ValueError(f"{ref!r} is not a commit")
    result = subprocess.run(
        ["git", "-C", repo_root, "diff", "--name-only", "--no-renames", "-z", old, new, "--"],
        capture_output=True,
        text=True,
        check=False,
    )
    if result.returncode != 0:
        raise ValueError(f"git diff {old} {new} failed: {result.stderr.strip()}")
    return [path for path in result.stdout.split("\0") if path]


def _repo_root_default() -> str:
    return os.path.dirname(os.path.dirname(os.path.dirname(os.path.realpath(__file__))))


def main(argv: list[str] | None = None, *, stdout: TextIO | None = None, stderr: TextIO | None = None) -> int:
    out: TextIO = stdout if stdout is not None else sys.stdout
    err: TextIO = stderr if stderr is not None else sys.stderr
    parser = argparse.ArgumentParser(description=(__doc__ or "").split("\n\n", 1)[0])
    parser.add_argument("--repo-root", default=_repo_root_default())
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--changed", nargs="+", metavar="PATH")
    source.add_argument("--old", metavar="SHA")
    parser.add_argument("--new", metavar="SHA")
    args = parser.parse_args(argv)
    if (args.old is None) != (args.new is None):
        parser.error("--old and --new go together")
    try:
        changed = args.changed or changed_between(args.repo_root, args.old, args.new)
        report = decide(args.repo_root, changed)
    except ValueError as error:
        err.write(f"affected-plays: {error}\n")
        return EXIT_ERROR
    for play in report.run:
        out.write(f"RUN {play}\n")
    for play in report.skipped:
        pins = [pin for skipped, pin in report.coupled if skipped == play]
        out.write(f"SKIP-NOT-ALLOWED {play}{' coupled-pin ' + ' '.join(pins) if pins else ''}\n")
    for play, where in report.unresolved:
        out.write(f"UNRESOLVED {play} {where}\n")
    allowed = set(load_allowlist(args.repo_root))
    if any(play in allowed for play, _ in report.unresolved):
        err.write(
            "affected-plays: an allowlisted play has a reference this helper cannot follow, "
            "so a change to it could be missed; see the UNRESOLVED lines\n"
        )
        return EXIT_UNRESOLVED
    return EXIT_OK


if __name__ == "__main__":
    sys.exit(main())
