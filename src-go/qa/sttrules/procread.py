"""Judge for the rule proc-read-ends-with-process in Python (CLAUDE/QA.md; issue #797).

A program that reads a file under /proc/<pid> must take the process's end as an answer: the path is
gone when the file is opened (FileNotFoundError), or the open file has no process behind it any
more (ProcessLookupError). A look that reads nothing (os.stat and its family) meets only the first.

Usage: python3 -I - FILE...   (the program on stdin)
Prints one line "PATH:LINE" for each read that does not take both ends, and "ERROR PATH: reason"
for a file that is not Python. Exit 0, or 1 when a file could not be read.
"""

import ast
import re
import string
import sys

FNF = "FileNotFoundError"
PLE = "ProcessLookupError"
OS_ERRORS = {"OSError", "IOError", "EnvironmentError", "os.error", "socket.error", "select.error"}
ANY_ERRORS = {"Exception", "BaseException"}

PROC_NAME = re.compile(r"^_?proc(_?(root|dir|path|fs))?$", re.IGNORECASE)
READ_NAME = re.compile(r"^_?(read|load|slurp|open)(_\w*)?$")
GLOB_FIRST = re.compile(r"^\d*[\[*?]")
SEP = "/"

DYN = ("dyn", False)
OWN = ("dyn", True)
ROOT = ("root",)

READ_CALLS = {"open", "io.open", "os.open", "os.readlink", "os.listdir", "os.scandir"}
READ_METHODS = {"open", "read_text", "read_bytes", "readlink", "iterdir"}
LOOK_CALLS = {
    "os.stat", "os.lstat", "os.path.getatime", "os.path.getctime", "os.path.getmtime",
    "os.path.getsize", "os.path.samefile",
}
HANDLE_READS = {"read", "readline", "readlines"}
LOOK_METHODS = {"stat", "lstat", "owner", "samefile"}


class Tpl:
    """A path or a text as the items it is made of: literals, unknown parts and the /proc root."""

    def __init__(self, items):
        self.items = tuple(items)


class Listing:
    """What a directory listing, a scan or a glob gives: each entry as a template."""

    def __init__(self, entry):
        self.entry = entry


def dotted(node):
    """The name an expression is spelt as, `os.path.join`, or None."""
    if isinstance(node, ast.Name):
        return node.id
    if isinstance(node, ast.Attribute):
        head = dotted(node.value)
        return None if head is None else head + "." + node.attr
    return None


def is_own_call(node):
    return isinstance(node, ast.Call) and dotted(node.func) in {"os.getpid", "getpid"}


class Scope:
    """The names bound in one function or module, and the scope around it."""

    def __init__(self, node, outer):
        self.node = node
        self.outer = outer
        self.bindings = {}
        self.params = {}

    def bind(self, name, kind, value):
        self.bindings.setdefault(name, []).append((kind, value))


class Judge:
    def __init__(self, tree):
        self.tree = tree
        self.parent = {}
        self.scope_of = {}
        self.module = Scope(tree, None)
        self.calls_of = {}
        self.refs_of = {}
        self.active = set()
        self.overflow = False
        self.class_attrs = {}
        self.depth = 0
        self.index(tree, self.module, None)

    # ---- indexing -------------------------------------------------------------------------

    def index(self, node, scope, cls):
        for child in ast.iter_child_nodes(node):
            self.parent[child] = node
            inner, inner_cls = scope, cls
            if isinstance(child, (ast.FunctionDef, ast.AsyncFunctionDef, ast.Lambda)):
                inner = Scope(child, scope)
                self.scope_of[child] = inner
                self.bind_parameters(child, inner)
                if not isinstance(child, ast.Lambda):
                    scope.bind(child.name, "def", child)
            elif isinstance(child, ast.ClassDef):
                inner_cls = child
            self.record(child, scope, cls)
            self.index(child, inner, inner_cls)

    @staticmethod
    def bind_parameters(func, scope):
        args = func.args
        ordered = args.posonlyargs + args.args
        for position, arg in enumerate(ordered):
            scope.params[arg.arg] = (func, position)
            scope.bind(arg.arg, "param", None)
        for arg in args.kwonlyargs:
            scope.params[arg.arg] = (func, None)
            scope.bind(arg.arg, "param", None)
        for extra in (args.vararg, args.kwarg):
            if extra is not None:
                scope.params[extra.arg] = (func, None)
                scope.bind(extra.arg, "param", None)

    def record(self, node, scope, cls):
        if isinstance(node, ast.Assign):
            for target in node.targets:
                self.bind_target(target, "assign", node.value, scope, cls)
        elif isinstance(node, ast.AnnAssign) and node.value is not None:
            self.bind_target(node.target, "assign", node.value, scope, cls)
        elif isinstance(node, (ast.For, ast.AsyncFor)):
            self.bind_target(node.target, "for", node.iter, scope, cls)
        elif isinstance(node, ast.comprehension):
            self.bind_target(node.target, "for", node.iter, scope, cls)
        elif isinstance(node, (ast.With, ast.AsyncWith)):
            for item in node.items:
                if item.optional_vars is not None:
                    self.bind_target(item.optional_vars, "with", item.context_expr, scope, cls)
        elif isinstance(node, ast.AugAssign):
            self.bind_target(node.target, "unknown", None, scope, cls)
        elif isinstance(node, ast.NamedExpr):
            self.bind_target(node.target, "assign", node.value, scope, cls)
        elif isinstance(node, ast.Name) and isinstance(node.ctx, ast.Load):
            self.refs_of.setdefault(node.id, []).append(node)
        elif isinstance(node, ast.Attribute) and isinstance(node.ctx, ast.Load):
            self.refs_of.setdefault(node.attr, []).append(node)
        elif isinstance(node, ast.Call):
            name = None
            if isinstance(node.func, ast.Name):
                name = node.func.id
            elif isinstance(node.func, ast.Attribute):
                name = node.func.attr
            if name is not None:
                self.calls_of.setdefault(name, []).append(node)

    def bind_target(self, target, kind, value, scope, cls):
        if isinstance(target, ast.Name):
            scope.bind(target.id, kind, value)
        elif isinstance(target, ast.Attribute) and isinstance(target.value, ast.Name) and target.value.id == "self":
            if cls is not None:
                self.class_attrs.setdefault((cls, target.attr), []).append((kind, value))
        elif isinstance(target, (ast.Tuple, ast.List)):
            for element in target.elts:
                self.bind_target(element, "unknown", None, scope, cls)

    # ---- values ---------------------------------------------------------------------------

    def lookup(self, name, scope):
        while scope is not None:
            if name in scope.bindings:
                return scope, scope.bindings[name]
            scope = scope.outer
        return None, []

    def enclosing_class(self, node):
        while node is not None:
            if isinstance(node, ast.ClassDef):
                return node
            node = self.parent.get(node)
        return None

    def ev(self, node, scope):
        """The value of an expression: a Tpl, a Listing, or an unknown part."""
        self.depth += 1
        try:
            if self.depth > 40:
                self.overflow = True
                return Tpl([DYN])
            return self.value(node, scope)
        finally:
            self.depth -= 1

    def tpl(self, node, scope):
        value = self.ev(node, scope)
        return value if isinstance(value, Tpl) else Tpl([DYN])

    def value(self, node, scope):
        if isinstance(node, ast.Constant):
            return Tpl([("lit", node.value)]) if isinstance(node.value, str) else Tpl([DYN])
        if isinstance(node, ast.JoinedStr):
            items = []
            for part in node.values:
                if isinstance(part, ast.Constant):
                    items.append(("lit", part.value))
                elif isinstance(part, ast.FormattedValue):
                    items.extend(self.tpl(part.value, scope).items)
            return Tpl(items)
        if isinstance(node, ast.Name):
            return self.name(node, scope)
        if isinstance(node, ast.Attribute):
            return self.attribute(node, scope)
        if isinstance(node, ast.BinOp):
            return self.binop(node, scope)
        if isinstance(node, ast.Call):
            return self.call(node, scope)
        return Tpl([DYN])

    def name(self, node, scope):
        found, binds = self.lookup(node.id, scope)
        key = (node.id, id(found))
        if key in self.active:
            return Tpl([DYN])
        self.active.add(key)
        try:
            return self.name_from(node, found, binds)
        finally:
            self.active.discard(key)

    def name_from(self, node, found, binds):
        values = []
        for kind, value in binds:
            if kind == "param":
                values.append(self.parameter(node.id, found))
            elif kind in {"assign", "with"}:
                values.append(self.ev(value, found))
            elif kind == "for":
                values.append(self.entry(self.ev(value, found)))
            else:
                values.append(Tpl([DYN]))
        for value in values:
            if isinstance(value, Tpl) and self.of_a_process(value):
                return value
        if values and all(same(values[0], other) for other in values):
            return values[0]
        if values:
            if all(isinstance(v, Tpl) and v.items == (OWN,) for v in values):
                return values[0]
            return Tpl([ROOT]) if PROC_NAME.match(node.id) and not self.has_value(values) else Tpl([DYN])
        if PROC_NAME.match(node.id):
            return Tpl([ROOT])
        return Tpl([DYN])

    @staticmethod
    def has_value(values):
        return any(isinstance(v, (Tpl, Listing)) and v.items != (DYN,) for v in values if isinstance(v, Tpl))

    def parameter(self, name, scope):
        """A parameter is a root by its name; a private function's is what its callers give."""
        if PROC_NAME.match(name):
            return Tpl([ROOT])
        func, position = scope.params.get(name, (None, None))
        if func is None or isinstance(func, ast.Lambda) or not func.name.startswith("_"):
            return Tpl([DYN])
        for ref in self.refs_of.get(func.name, []):
            parent = self.parent.get(ref)
            if not (isinstance(parent, ast.Call) and parent.func is ref):
                return Tpl([DYN])
        given = []
        for call in self.calls_of.get(func.name, []):
            args = list(call.args)
            position_here = position
            if isinstance(call.func, ast.Attribute):
                base = call.func.value
                if not (isinstance(base, ast.Name) and base.id in {"self", "cls"}):
                    return Tpl([DYN])
                if position is not None:
                    position_here = position - 1
            if position_here is not None and 0 <= position_here < len(args):
                given.append(args[position_here])
                continue
            keyed = [k.value for k in call.keywords if k.arg == name]
            if not keyed:
                return Tpl([DYN])
            given.append(keyed[0])
        if given and all(self.kernel_name(g) for g in given):
            return Tpl([("lit", given[0].value)])
        return Tpl([DYN])

    @staticmethod
    def kernel_name(node):
        """Whether a call's argument is a text that names a file no process owns: its first part
        is not a number, a glob that matches numbers, or empty."""
        if not (isinstance(node, ast.Constant) and isinstance(node.value, str)):
            return False
        first = next((part for part in node.value.split(SEP) if part), "")
        return bool(first) and not first.isdigit() and not GLOB_FIRST.match(first)

    def attribute(self, node, scope):
        text = dotted(node)
        if text is not None and PROC_NAME.match(text.removeprefix("self.")) and text.startswith("self."):
            return Tpl([ROOT])
        if node.attr == "path":
            inner = self.ev(node.value, scope)
            if isinstance(inner, Tpl):
                return inner
        if isinstance(node.value, ast.Name) and node.value.id == "self":
            cls = self.enclosing_class(node)
            held = self.class_attrs.get((cls, node.attr), [])
            if held and all(kind == "assign" and is_own_call_text(value) for kind, value in held):
                return Tpl([OWN])
        return Tpl([DYN])

    def binop(self, node, scope):
        if isinstance(node.op, ast.Div):
            return self.join([self.tpl(node.left, scope), self.tpl(node.right, scope)])
        if isinstance(node.op, ast.Add):
            return Tpl(list(self.tpl(node.left, scope).items) + list(self.tpl(node.right, scope).items))
        if isinstance(node.op, ast.Mod) and isinstance(node.left, ast.Constant) and isinstance(node.left.value, str):
            args = node.right.elts if isinstance(node.right, ast.Tuple) else [node.right]
            return self.percent(node.left.value, args, scope)
        return Tpl([DYN])

    def percent(self, text, args, scope):
        items = []
        index = 0
        for piece in re.split(r"(%[-#0 +]*\d*(?:\.\d+)?[a-zA-Z%])", text):
            if piece.startswith("%") and len(piece) > 1:
                if piece.endswith("%"):
                    items.append(("lit", "%"))
                    continue
                if index < len(args):
                    items.extend(self.tpl(args[index], scope).items)
                else:
                    items.append(DYN)
                index += 1
            elif piece:
                items.append(("lit", piece))
        return Tpl(items)

    def call(self, node, scope):
        name = dotted(node.func)
        args = node.args
        if is_own_call(node):
            return Tpl([OWN])
        if name in {"str", "os.fspath", "fspath", "os.fsdecode", "bytes"} and len(args) == 1:
            return self.tpl(args[0], scope)
        if name in {"Path", "PurePath", "PosixPath", "pathlib.Path", "pathlib.PurePath", "pathlib.PosixPath"}:
            return self.join([self.tpl(a, scope) for a in args]) if args else Tpl([DYN])
        if name == "os.path.join" and args:
            return self.join([self.tpl(a, scope) for a in args])
        if name in {"os.scandir", "os.listdir"} and args:
            return self.listing(self.tpl(args[0], scope))
        if name in {"glob.glob", "glob.iglob"} and args:
            return Listing(self.tpl(args[0], scope))
        if isinstance(node.func, ast.Attribute):
            method = node.func.attr
            base = node.func.value
            if method == "join" and isinstance(base, ast.Constant) and isinstance(base.value, str):
                if len(args) == 1 and isinstance(args[0], (ast.List, ast.Tuple)):
                    parts = [self.tpl(e, scope) for e in args[0].elts]
                    items = []
                    for number, part in enumerate(parts):
                        if number:
                            items.append(("lit", base.value))
                        items.extend(part.items)
                    return Tpl(items)
            if method == "joinpath":
                return self.join([self.tpl(base, scope)] + [self.tpl(a, scope) for a in args])
            if method == "format" and isinstance(base, ast.Constant) and isinstance(base.value, str):
                return self.format(base.value, args, scope)
            if method in {"iterdir"}:
                return self.listing(self.tpl(base, scope))
            if method in {"glob", "rglob"} and args:
                return Listing(self.join([self.tpl(base, scope), self.tpl(args[0], scope)]))
        return Tpl([DYN])

    def listing(self, base):
        return Listing(self.join([base, Tpl([DYN])]))

    def format(self, text, args, scope):
        items = []
        auto = 0
        for literal, field, _spec, _conv in string.Formatter().parse(text):
            if literal:
                items.append(("lit", literal))
            if field is None:
                continue
            key = field.split(".")[0].split("[")[0]
            if key == "":
                at = auto
                auto += 1
            elif key.isdigit():
                at = int(key)
            else:
                at = None
            if at is not None and at < len(args):
                items.extend(self.tpl(args[at], scope).items)
            else:
                items.append(DYN)
        return Tpl(items)

    def entry(self, value):
        """What a name takes from a loop over a value."""
        if isinstance(value, Listing):
            return value.entry
        return Tpl([DYN])

    @staticmethod
    def join(parts):
        items = []
        for number, part in enumerate(parts):
            if number:
                items.append(("lit", SEP))
            items.extend(part.items)
        return Tpl(items)

    # ---- paths ----------------------------------------------------------------------------

    @staticmethod
    def components(tpl):
        """The parts of a path under the /proc root, or None for a path that is not under it."""
        items = []
        for item in tpl.items:
            if items and item[0] == "lit" and items[-1][0] == "lit":
                items[-1] = ("lit", items[-1][1] + item[1])
            else:
                items.append(item)
        if items and items[0] == ROOT:
            rest = items[1:]
            if rest and not (rest[0][0] == "lit" and rest[0][1].startswith(SEP)):
                return None
        elif items and items[0][0] == "lit" and (
            items[0][1] == "/proc" or items[0][1].startswith("/proc/")
        ):
            rest = [("lit", items[0][1][len("/proc"):])] + items[1:]
        else:
            return None
        text = ""
        for kind in rest:
            if kind[0] == "lit":
                text += kind[1]
            elif kind == OWN:
                text += "\x01"
            else:
                text += "\x00"
        comps = []
        for part in text.split(SEP):
            if part == "":
                continue
            if part == "\x01":
                comps.append(OWN)
            elif "\x00" in part or "\x01" in part:
                comps.append(DYN)
            else:
                comps.append(("lit", part))
        return comps

    def of_a_process(self, tpl):
        comps = self.components(tpl)
        if not comps:
            return False
        first = comps[0]
        if first == DYN:
            return True
        if first == OWN or first == ("lit", "self"):
            return len(comps) >= 3 and comps[1] == ("lit", "task") and comps[2][0] == "dyn"
        return first[0] == "lit" and bool(GLOB_FIRST.match(first[1]))

    # ---- handlers -------------------------------------------------------------------------

    def names_of(self, node, scope):
        """The error names an `except` clause or `suppress` argument spells, or None."""
        if node is None:
            return None
        if isinstance(node, ast.Tuple):
            names = set()
            for element in node.elts:
                inner = self.names_of(element, scope)
                if inner is None:
                    return set()
                names |= inner
            return names
        text = dotted(node)
        if text is None:
            return set()
        if isinstance(node, ast.Name):
            found, binds = self.lookup(node.id, scope)
            if len(binds) == 1 and binds[0][0] == "assign" and isinstance(binds[0][1], (ast.Tuple, ast.Name, ast.Attribute)):
                return self.names_of(binds[0][1], found)
        return {text}

    @staticmethod
    def catches(names, end):
        if names is None:
            return True
        return end in names or bool(names & OS_ERRORS) or bool(names & ANY_ERRORS)

    def answers(self, handler):
        """Whether some path through a handler ends without raising the error again."""
        ends, through = self.flow(handler.body, handler.name)
        return through or "other" in ends

    def flow(self, body, name):
        """How a list of statements can end: the ways it ends it ("raise" the same error again,
        "other") and whether control can reach its end."""
        ends = set()
        for stmt in body:
            if isinstance(stmt, ast.Raise):
                again = stmt.exc is None or (isinstance(stmt.exc, ast.Name) and stmt.exc.id == name)
                ends.add("raise" if again else "other")
                return ends, False
            if isinstance(stmt, (ast.Return, ast.Continue, ast.Break)):
                ends.add("other")
                return ends, False
            if not self.statement(stmt, name, ends):
                return ends, False
        return ends, True

    def breaks(self, body):
        """Whether a `break` in these statements leaves the loop they are the body of."""
        for stmt in body:
            if isinstance(stmt, ast.Break):
                return True
            if isinstance(stmt, (ast.For, ast.AsyncFor, ast.While, ast.FunctionDef, ast.AsyncFunctionDef, ast.ClassDef)):
                continue
            for field in ("body", "orelse", "finalbody"):
                if self.breaks(getattr(stmt, field, [])):
                    return True
            for handler in getattr(stmt, "handlers", []):
                if self.breaks(handler.body):
                    return True
        return False

    def statement(self, stmt, name, ends):
        """Adds the ways a compound statement ends to `ends`; whether control can go on after it."""
        if isinstance(stmt, ast.If):
            here, through_here = self.flow(stmt.body, name)
            other, through_other = self.flow(stmt.orelse, name)
            ends |= here | other
            return through_here or through_other
        if isinstance(stmt, (ast.With, ast.AsyncWith)):
            here, through = self.flow(stmt.body, name)
            ends |= here
            return through
        if isinstance(stmt, (ast.For, ast.AsyncFor, ast.While)):
            for part in (stmt.body, stmt.orelse):
                here, _through = self.flow(part, name)
                ends |= here
            forever = isinstance(stmt, ast.While) and isinstance(stmt.test, ast.Constant) and bool(stmt.test.value)
            return not (forever and not self.breaks(stmt.body))
        if isinstance(stmt, (ast.Try, getattr(ast, "TryStar", ast.Try))):
            here, through = self.flow(stmt.body, name)
            ends |= here
            if through and stmt.orelse:
                here, through = self.flow(stmt.orelse, name)
                ends |= here
            for handler in stmt.handlers:
                here, through_here = self.flow(handler.body, name)
                ends |= here
                through = through or through_here
            if stmt.finalbody:
                here, through_final = self.flow(stmt.finalbody, name)
                ends |= here
                through = through and through_final
            return through
        return True

    def settled(self, read, needs, scope):
        """Whether the errors in `needs` are answered around a read; the try blocks around it, inside out."""
        remaining = set(needs)
        child = read
        node = self.parent.get(child)
        while node is not None and remaining:
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.Lambda, ast.GeneratorExp, ast.ClassDef, ast.Module)):
                break
            if isinstance(node, (ast.Try, getattr(ast, "TryStar", ast.Try))) and child in node.body:
                for end in sorted(remaining):
                    for handler in node.handlers:
                        names = self.names_of(handler.type, scope) if handler.type is not None else None
                        if self.catches(names, end):
                            if self.answers(handler):
                                remaining.discard(end)
                            break
            elif isinstance(node, (ast.With, ast.AsyncWith)) and child in node.body:
                for item in node.items:
                    call = item.context_expr
                    if isinstance(call, ast.Call) and dotted(call.func) in {"contextlib.suppress", "suppress"}:
                        names = set()
                        for argument in call.args:
                            inner = self.names_of(argument, scope)
                            names |= inner if inner is not None else set()
                        for end in list(remaining):
                            if self.catches(names, end):
                                remaining.discard(end)
            child = node
            node = self.parent.get(child)
        return not remaining

    # ---- reads ----------------------------------------------------------------------------

    def reads_of(self, call):
        """The path expressions a call reads or looks at: (expression, ends it must take)."""
        name = dotted(call.func)
        both = {FNF, PLE}
        found = []
        if name in READ_CALLS and call.args:
            found.append((call.args[0], both))
        elif name in READ_CALLS:
            for key in call.keywords:
                if key.arg in {"file", "path"}:
                    found.append((key.value, both))
        elif isinstance(call.func, ast.Name) and READ_NAME.match(call.func.id) and call.args:
            found.append((call.args[0], both))
        elif name in LOOK_CALLS:
            for argument in call.args[:2] if name == "os.path.samefile" else call.args[:1]:
                found.append((argument, {FNF}))
            for key in call.keywords:
                if key.arg == "path":
                    found.append((key.value, {FNF}))
        elif isinstance(call.func, ast.Attribute):
            method = call.func.attr
            if method in READ_METHODS:
                found.append((call.func.value, both))
            elif method in HANDLE_READS and isinstance(call.func.value, ast.Name):
                opened = self.opened_from(call.func.value, call)
                if opened is not None:
                    found.append((opened, {PLE}, call))
            elif method in LOOK_METHODS:
                found.append((call.func.value, {FNF}))
                if method == "samefile" and call.args:
                    found.append((call.args[0], {FNF}))
        return found

    def opened_from(self, name, call):
        """The path a handle was opened on, when the handle is opened once, and not in a with."""
        found, binds = self.lookup(name.id, self.scope_at(call))
        if len(binds) != 1 or binds[0][0] != "assign":
            return None
        value = binds[0][1]
        if isinstance(value, ast.Call) and dotted(value.func) in {"open", "io.open"} and value.args:
            return value.args[0]
        return None

    def findings(self):
        lines = set()
        for call in [n for n in ast.walk(self.tree) if isinstance(n, ast.Call)]:
            for item in self.reads_of(call):
                expression, needs = item[0], item[1]
                anchor = item[2] if len(item) > 2 else expression
                scope = self.scope_at(call)
                self.depth = 0
                self.overflow = False
                value = self.ev(expression, scope)
                if self.overflow and not self.settled(call, needs, scope):
                    lines.add(anchor.lineno)
                elif isinstance(value, Tpl) and self.of_a_process(value) and not self.settled(call, needs, scope):
                    lines.add(anchor.lineno)
        return sorted(lines)

    def scope_at(self, node):
        while node is not None:
            if node in self.scope_of and isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef, ast.Lambda)):
                return self.scope_of[node]
            node = self.parent.get(node)
        return self.module


def same(a, b):
    if isinstance(a, Tpl) and isinstance(b, Tpl):
        return a.items == b.items
    return a is b


def is_own_call_text(node):
    if is_own_call(node):
        return True
    return (
        isinstance(node, ast.Call)
        and dotted(node.func) == "str"
        and len(node.args) == 1
        and is_own_call(node.args[0])
    )


def judge(source):
    return Judge(ast.parse(source)).findings()


def main(paths):
    status = 0
    for path in paths:
        try:
            with open(path, encoding="utf-8") as handle:
                source = handle.read()
            lines = judge(source)
        except (OSError, SyntaxError, ValueError) as err:
            print(f"ERROR {path}: {err}")
            status = 1
            continue
        for line in lines:
            print(f"{path}:{line}")
    return status


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
