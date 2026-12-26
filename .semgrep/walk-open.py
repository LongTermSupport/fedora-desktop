# Fixture for .semgrep/walk-open.yml. `ruleid:` marks a line that must fire, `ok:` a line that
# must stay silent.

import contextlib
import glob
import io
import os
import stat
import zipfile
from os import getpid
from pathlib import Path


def _read(path):
    with open(path, encoding="utf-8") as handle:
        return handle.read()


def play_text(repo_root, prefixes):
    # The originating instance in helpers/play_ledger/group_vars.py: walked names gathered into a
    # set and read through a helper of the module's own.
    paths = set()
    for prefix in prefixes:
        for dirpath, _dirs, files in os.walk(os.path.join(repo_root, prefix)):
            paths.update(os.path.relpath(os.path.join(dirpath, name), repo_root) for name in files)
    # ruleid: walk-opens-non-regular-file
    texts = (_read(os.path.join(repo_root, path)) for path in sorted(paths))
    return list(texts)


def walked_and_opened(top):
    out = []
    for dirpath, _dirs, files in os.walk(top):
        for name in files:
            # ruleid: walk-opens-non-regular-file
            with open(os.path.join(dirpath, name), encoding="utf-8") as handle:
                out.append(handle.read())
    return out


def child_of_a_walked_directory(top):
    for name in os.listdir(top):
        # ruleid: walk-opens-non-regular-file
        with io.open(os.path.join(top, name, "stat"), encoding="utf-8") as handle:
            yield handle.read()


def raw_descriptor(top):
    with os.scandir(top) as entries:
        for entry in entries:
            # ruleid: walk-opens-non-regular-file
            yield os.open(entry.path, os.O_RDONLY)


def globbed(top):
    for name in glob.glob(os.path.join(top, "*.yml")):
        # ruleid: walk-opens-non-regular-file
        with open(name, encoding="utf-8") as handle:
            yield handle.read()


def iglobbed(top):
    found = []
    for name in glob.iglob(os.path.join(top, "**"), recursive=True):
        found.append(name)
    # ruleid: walk-opens-non-regular-file
    return [_read(name) for name in found]


def path_walks(top):
    root = Path(top)
    # ruleid: walk-opens-non-regular-file
    texts = [p.read_text(encoding="utf-8") for p in root.rglob("*.yml")]
    # ruleid: walk-opens-non-regular-file
    blobs = [p.read_bytes() for p in root.glob("*.bin")]
    for child in root.iterdir():
        # ruleid: walk-opens-non-regular-file
        with (child / "cmdline").open("rb") as handle:
            blobs.append(handle.read())
    return texts, blobs


def suffix_is_no_check(top):
    # A named pipe can be called anything.yml.
    for dirpath, _dirs, files in os.walk(top):
        for name in files:
            if name.endswith(".yml"):
                # ruleid: walk-opens-non-regular-file
                yield _read(os.path.join(dirpath, name))


def existence_is_no_check(top):
    for name in os.listdir(top):
        path = os.path.join(top, name)
        if os.path.exists(path):
            # ruleid: walk-opens-non-regular-file
            yield _read(path)


def guarded_by_isfile(top):
    out = []
    for dirpath, _dirs, files in os.walk(top):
        for name in files:
            path = os.path.join(dirpath, name)
            if not os.path.isfile(path):
                continue
            # ok: walk-opens-non-regular-file
            with open(path, encoding="utf-8") as handle:
                out.append(handle.read())
    return out


def guarded_in_a_comprehension(top):
    paths = set()
    for dirpath, _dirs, files in os.walk(top):
        paths.update(p for p in (os.path.join(dirpath, n) for n in files) if os.path.isfile(p))
    # ok: walk-opens-non-regular-file
    return [_read(path) for path in sorted(paths)]


def guarded_by_is_file(top):
    # ok: walk-opens-non-regular-file
    return [p.read_text(encoding="utf-8") for p in Path(top).rglob("*.yml") if p.is_file()]


def guarded_dir_entry(top):
    with os.scandir(top) as entries:
        for entry in entries:
            if entry.is_file():
                # ok: walk-opens-non-regular-file
                with open(entry.path, encoding="utf-8") as handle:
                    yield handle.read()


def guarded_by_s_isreg(top):
    for name in os.listdir(top):
        path = os.path.join(top, name)
        if stat.S_ISREG(os.stat(path).st_mode):
            # ok: walk-opens-non-regular-file
            yield _read(path)


def guarded_in_a_compound_condition(top):
    for name in sorted(os.listdir(top)):
        path = os.path.join(top, name)
        if not name.endswith(".go") or not os.path.isfile(path):
            continue
        # ok: walk-opens-non-regular-file
        with open(path, encoding="utf-8") as handle:
            yield handle.read()


def guarded_path_in_a_compound_condition(top):
    for path in sorted(Path(top).iterdir()):
        if path.is_symlink() or not path.is_file():
            continue
        # ok: walk-opens-non-regular-file
        yield path.read_text(encoding="utf-8")


def a_symlink_test_is_no_check(top):
    for path in sorted(Path(top).iterdir()):
        if path.is_symlink():
            continue
        # ruleid: walk-opens-non-regular-file
        yield path.read_text(encoding="utf-8")


def _reads_key(node):
    return node


def a_name_that_only_starts_with_read(top):
    # ok: walk-opens-non-regular-file
    return [_reads_key(name) for name in os.listdir(top)]


def listed_only(top):
    # ok: walk-opens-non-regular-file
    return sorted(os.listdir(top))


def not_walked(path):
    # ok: walk-opens-non-regular-file
    return _read(path)


def a_check_that_guards_nothing(top):
    # The check runs, but the open is not in its branch.
    for name in os.listdir(top):
        path = os.path.join(top, name)
        if os.path.isfile(path):
            print("regular")
        # ruleid: walk-opens-non-regular-file
        yield _read(path)


def a_bare_check_statement(top):
    for name in os.listdir(top):
        path = os.path.join(top, name)
        os.path.isfile(path)
        # ruleid: walk-opens-non-regular-file
        with open(path, encoding="utf-8") as handle:
            yield handle.read()


def a_check_joined_by_or(top):
    for path in sorted(Path(top).iterdir()):
        if path.is_file() or True:
            # ruleid: walk-opens-non-regular-file
            yield path.read_text(encoding="utf-8")


def skip_and_warn(top):
    # The failed check only warns, then falls through to the open.
    for path in sorted(Path(top).iterdir()):
        if not path.is_file():
            print(f"not a regular file: {path}")
        # ruleid: walk-opens-non-regular-file
        yield path.read_text(encoding="utf-8")


def a_negated_check_joined_by_and(top):
    for path in sorted(Path(top).iterdir()):
        if not path.is_file() and path.suffix == ".yml":
            continue
        # ruleid: walk-opens-non-regular-file
        yield path.read_text(encoding="utf-8")


def a_check_on_another_name(top, other):
    for path in sorted(Path(top).iterdir()):
        if Path(other).is_file():
            # ruleid: walk-opens-non-regular-file
            yield path.read_text(encoding="utf-8")


def the_else_branch_is_not_guarded(top):
    for path in sorted(Path(top).iterdir()):
        if path.is_file():
            pass
        else:
            # ruleid: walk-opens-non-regular-file
            yield path.read_text(encoding="utf-8")


def guarded_branch_with_more_terms(top):
    for path in sorted(Path(top).iterdir()):
        if path.suffix == ".yml" and path.is_file():
            # ok: walk-opens-non-regular-file
            yield path.read_text(encoding="utf-8")


def refused_with_raise(top):
    for path in sorted(Path(top).iterdir()):
        if not path.is_file():
            raise ValueError(f"{path} is not a regular file")
        # ok: walk-opens-non-regular-file
        yield path.read_text(encoding="utf-8")


def left_with_return(top):
    for path in sorted(Path(top).iterdir()):
        if not path.is_file():
            return
        # ok: walk-opens-non-regular-file
        yield path.read_text(encoding="utf-8")


def guarded_in_an_elif(top):
    for path in sorted(Path(top).iterdir()):
        if path.suffix == ".skip":
            continue
        elif path.is_file():
            # ok: walk-opens-non-regular-file
            yield path.read_text(encoding="utf-8")


def zipped(top):
    for path in sorted(Path(top).glob("*.zip")):
        # ruleid: walk-opens-non-regular-file
        with zipfile.ZipFile(path) as archive:
            yield archive.namelist()


def guarded_by_short_circuit(top):
    for name in glob.glob(os.path.join(top, "*/idVendor")):
        # ok: walk-opens-non-regular-file
        if not os.path.isfile(name) or _read(name).strip() != "17e9":
            continue
        product = os.path.join(os.path.dirname(name), "idProduct")
        # ok: walk-opens-non-regular-file
        if os.path.isfile(product) and _read(product).strip() == "4307":
            yield product


def a_short_circuit_the_wrong_way(top):
    for name in os.listdir(top):
        # ruleid: walk-opens-non-regular-file
        if os.path.isfile(name) or _read(name):
            yield name


def guarded_by_a_negated_conjunction(top):
    for name in os.listdir(top):
        status = os.path.join(top, name, "status")
        modes = os.path.join(top, name, "modes")
        if not (os.path.isfile(status) and os.path.isfile(modes)):
            continue
        # ok: walk-opens-non-regular-file
        yield _read(status), _read(modes)


def refused_by_assert(top):
    for path in sorted(Path(top).glob("*.js")):
        assert path.is_file(), f"{path} is not a regular file"
        # ok: walk-opens-non-regular-file
        yield path.read_text()


# Each of these is clean by one form of check alone, so a form lost from the rule shows here.
def guarded_by_and_alone(top):
    for path in sorted(Path(top).iterdir()):
        # ok: walk-opens-non-regular-file
        yield path.is_file() and _read(path)


def guarded_by_or_alone(top):
    for path in sorted(Path(top).iterdir()):
        # ok: walk-opens-non-regular-file
        yield not path.is_file() or _read(path)


def guarded_in_a_generator(top):
    # ok: walk-opens-non-regular-file
    return "".join(path.read_text() for path in Path(top).iterdir() if path.is_file())


def guarded_in_a_set(top):
    # ok: walk-opens-non-regular-file
    return {path.read_text() for path in Path(top).iterdir() if path.is_file()}


def left_with_break(top):
    for path in sorted(Path(top).iterdir()):
        if not path.is_file():
            break
        # ok: walk-opens-non-regular-file
        yield path.read_text(encoding="utf-8")


def left_with_a_result(top):
    for path in sorted(Path(top).iterdir()):
        if not path.is_file():
            return None
        # ok: walk-opens-non-regular-file
        return path.read_text(encoding="utf-8")
    return None


def refused_by_a_plain_assert(top):
    for path in sorted(Path(top).glob("*.js")):
        assert path.is_file()
        # ok: walk-opens-non-regular-file
        yield path.read_text()


class Refused:
    def assertTrue(self, condition, message=None):
        if not condition:
            raise AssertionError(message)

    def refused_by_assert_true(self, top):
        for path in sorted(Path(top).glob("*.js")):
            self.assertTrue(path.is_file(), f"{path.name} is not a regular file")
            # ok: walk-opens-non-regular-file
            yield path.read_text()


# A reader named for regular files (the hooks-daemon supervisor's pattern, issue #191's class):
# the open is non-blocking, so a FIFO cannot hang it, and the descriptor's own fstat refuses
# anything that is not a regular file. Its callers are no sink; its own body is judged by
# regular-read-helper-unchecked.
def _read_regular_text(path):
    descriptor = os.open(path, os.O_RDONLY | os.O_NONBLOCK)
    try:
        if not stat.S_ISREG(os.fstat(descriptor).st_mode):
            raise OSError("not a regular file")
        os.set_blocking(descriptor, True)
        with os.fdopen(descriptor, closefd=False) as handle:
            return handle.read()
    finally:
        os.close(descriptor)


def read_through_the_regular_helper(top):
    for path in Path(top).iterdir():
        # ok: walk-opens-non-regular-file
        yield _read_regular_text(path)


# ruleid: regular-read-helper-unchecked
def _read_regular_bytes(path):
    with open(path, "rb") as handle:
        return handle.read()


# A blocking open checked afterwards is too late: the open itself hangs on a FIFO.
# ruleid: regular-read-helper-unchecked
def _read_regular_late(path):
    descriptor = os.open(path, os.O_RDONLY)
    try:
        if not stat.S_ISREG(os.fstat(descriptor).st_mode):
            raise OSError("not a regular file")
        return os.read(descriptor, 4096)
    finally:
        os.close(descriptor)


# Non-blocking, but nothing checks the kind: a socket or device is read as if it were a file.
# ruleid: regular-read-helper-unchecked
def _read_regular_unchecked(path):
    descriptor = os.open(path, os.O_RDONLY | os.O_NONBLOCK)
    try:
        return os.read(descriptor, 4096)
    finally:
        os.close(descriptor)


def read_through_a_helper_named_regular(top):
    for path in Path(top).iterdir():
        # The name exempts the call; regular-read-helper-unchecked judges the body.
        # ok: walk-opens-non-regular-file
        yield _read_regular_bytes(path)


# The open inside a try, and fstat on the handle's descriptor (pingbus's inbox reader).
def _read_regular_capped(path, max_bytes):
    try:
        fd = os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK)
    except OSError:
        raise
    with os.fdopen(fd, "rb") as handle:
        if not stat.S_ISREG(os.fstat(handle.fileno()).st_mode):
            raise OSError("not a regular file")
        return handle.read(max_bytes)


def read_through_the_capped_helper(top):
    for path in Path(top).iterdir():
        # ok: walk-opens-non-regular-file
        yield _read_regular_capped(path, 4096)


def looked_then_read(pid):
    # ruleid: proc-read-ends-with-process
    return not Path(f"/proc/{pid}").exists() or "Z" in Path(f"/proc/{pid}/stat").read_text()


def only_the_missing_path(pid):
    try:
        # ruleid: proc-read-ends-with-process
        with open(f"/proc/{pid}/stat", encoding="ascii") as handle:
            return handle.read()
    except FileNotFoundError:
        return None


def through_a_reader(proc_root, entry):
    stat_path = os.path.join(proc_root, entry, "stat")
    try:
        # ruleid: proc-read-ends-with-process
        return _read(stat_path)
    except (FileNotFoundError, ValueError):
        return None


def by_percent(pid):
    # ruleid: proc-read-ends-with-process
    return open("/proc/%d/stat" % pid, encoding="ascii")


def by_joined_text(pid):
    # ruleid: proc-read-ends-with-process
    return io.open("/proc/" + str(pid) + "/stat", encoding="ascii")


def by_path(pid):
    # ruleid: proc-read-ends-with-process
    return (Path("/proc") / str(pid) / "stat").read_text()


def both_kinds(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/status").read_text()
    except (FileNotFoundError, ProcessLookupError):
        return None


def both_kinds_and_more(proc_root, entry):
    try:
        # ok: proc-read-ends-with-process
        with open(os.path.join(proc_root, entry, "stat"), encoding="utf-8") as handle:
            return handle.read()
    except (ProcessLookupError, FileNotFoundError, PermissionError):
        return None


def any_failure(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text(encoding="utf-8")
    except (OSError, ValueError, IndexError):
        return None


def both_kinds_by_name(pid, note):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (FileNotFoundError, ProcessLookupError) as exc:
        note(exc)
        return None


def both_kinds_by_name_in_the_other_order(pid, note):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (ProcessLookupError, FileNotFoundError) as exc:
        note(exc)
        return None


# The except of a try covers its body, not its else, its finally or its handlers.
def read_in_the_else(pid, first):
    try:
        first()
    except OSError:
        return None
    else:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()


def read_in_the_finally(pid, first):
    try:
        first()
    except OSError:
        first(pid)
    finally:
        # ruleid: proc-read-ends-with-process
        first(Path(f"/proc/{pid}/stat").read_text())


# Nor is one in a handler.
def read_in_the_handler(pid, first):
    try:
        return first()
    except (FileNotFoundError, ProcessLookupError):
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()


# A handler that ends by raising the same error again gives no answer.
def raised_again(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (FileNotFoundError, ProcessLookupError):
        raise


def noted_and_raised_again(pid, note):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        note(exc)
        raise


def raised_again_unless_gone(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        if exc.errno not in (2, 3):
            raise
        return None


def under_a_root_with_another_name(procfs, pid):
    # ruleid: proc-read-ends-with-process
    return (procfs / str(pid) / "stat").read_text()


def not_a_process_under_another_name(procfs):
    # ok: proc-read-ends-with-process
    return (procfs / "stat").read_text()


def not_a_process(proc_root):
    # ok: proc-read-ends-with-process
    with open(os.path.join(proc_root, "stat"), encoding="utf-8") as handle:
        return handle.read()


def its_own(fd):
    # ok: proc-read-ends-with-process
    return os.open(f"/proc/self/fd/{fd}", os.O_RDONLY)


# The other ways a path to a process's file is built.
def by_format(pid):
    # ruleid: proc-read-ends-with-process
    return open("/proc/{}/stat".format(pid), encoding="ascii")


def by_path_parts(pid):
    # ruleid: proc-read-ends-with-process
    return Path("/proc", str(pid), "stat").read_text()


def by_join_with_a_slash(pid):
    # ruleid: proc-read-ends-with-process
    return open(os.path.join("/proc/", str(pid), "stat"), encoding="ascii")


def by_a_root_in_an_f_string(proc_root, pid):
    # ruleid: proc-read-ends-with-process
    return Path(f"{proc_root}/{pid}/stat").read_text()


def under_a_root_named_proc(proc, pid):
    # ruleid: proc-read-ends-with-process
    return (proc / str(pid) / "stat").read_text()


KERNEL_TEXT = "/proc"
KERNEL_PATH = Path("/proc")


# A root the file itself shows is followed by its value, whatever its name.
def under_a_constant_text(pid):
    # ruleid: proc-read-ends-with-process
    return open(os.path.join(KERNEL_TEXT, str(pid), "stat"), encoding="ascii")


def under_a_constant_path(pid):
    # ruleid: proc-read-ends-with-process
    return (KERNEL_PATH / str(pid) / "stat").read_text()


def under_a_local_path(pid):
    base = Path("/proc")
    # ruleid: proc-read-ends-with-process
    return (base / str(pid) / "stat").read_text()


def under_a_constant_path_in_an_f_string(pid):
    # ruleid: proc-read-ends-with-process
    return open(f"{KERNEL_PATH}/{pid}/stat", encoding="ascii")


def under_a_constant_path_joined_by_os(pid):
    # ruleid: proc-read-ends-with-process
    return open(os.path.join(KERNEL_PATH, str(pid), "stat"), encoding="ascii")


def under_a_local_path_joined(pid):
    base = Path("/proc")
    # ruleid: proc-read-ends-with-process
    return base.joinpath(str(pid), "stat").read_text()


def under_a_local_path_listed():
    base = Path("/proc")
    for entry in base.iterdir():
        # ruleid: proc-read-ends-with-process
        yield os.readlink(entry / "exe")


def under_a_local_path_in_two_steps(pid):
    base = Path("/proc")
    task = base / str(pid) / "task"
    # ruleid: proc-read-ends-with-process
    return os.listdir(task)


def a_fixed_name_under_a_constant_path():
    # ok: proc-read-ends-with-process
    return (KERNEL_PATH / "meminfo").read_text()


def a_fixed_name_further_under_a_constant_path():
    # ok: proc-read-ends-with-process
    return (KERNEL_PATH / "sys" / "kernel").read_text()


# Not seen: a root that comes in under a name that does not say what it is.
def under_a_root_passed_in(base, pid):
    # todoruleid: proc-read-ends-with-process
    return (base / str(pid) / "stat").read_text()


def each_process():
    for entry in Path("/proc").iterdir():
        # ruleid: walk-opens-non-regular-file, proc-read-ends-with-process
        yield (entry / "stat").read_text()


def each_process_under(proc_root):
    for entry in proc_root.iterdir():
        # ruleid: walk-opens-non-regular-file, proc-read-ends-with-process
        yield (entry / "stat").read_text()


# A link and a listing under a process end with it as a file does.
def its_link(pid):
    # ruleid: proc-read-ends-with-process
    return os.readlink(f"/proc/{pid}/exe")


def its_link_as_a_path(pid):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/{pid}/exe").readlink()


def its_open_files(pid):
    # ruleid: proc-read-ends-with-process
    return os.listdir(f"/proc/{pid}/fd")


def the_list_of_processes():
    # ok: proc-read-ends-with-process
    return os.listdir("/proc")


def raised_again_by_name(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        raise exc


# Not seen: the condition of a raise is not read.
def raised_when_gone(pid):
    try:
        # todoruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        if exc.errno == 2:
            raise
        return None


# Not seen: the end between an open inside the try and a read after it.
def opened_inside_and_read_after(pid):
    try:
        handle = open(f"/proc/{pid}/stat", encoding="ascii")
    except OSError:
        return None
    # ruleid: proc-read-ends-with-process
    return handle.read()


# The other sound ways to take the end as an answer.
def both_kinds_suppressed(pid):
    with contextlib.suppress(FileNotFoundError, ProcessLookupError):
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    return None


def any_failure_suppressed(pid):
    with contextlib.suppress(OSError):
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    return None


def each_kind_on_its_own(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except FileNotFoundError:
        return None
    except ProcessLookupError:
        return ""


def each_kind_on_its_own_in_the_other_order(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except ProcessLookupError:
        return ""
    except FileNotFoundError:
        return None


def every_failure(pid, note):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except Exception as exc:
        note(exc)
        return None


def by_a_raw_f_string(pid):
    # ruleid: proc-read-ends-with-process
    return Path(rf"/proc/{pid}/stat").read_text()


def by_a_long_f_string(pid):
    # ruleid: proc-read-ends-with-process
    return Path(f"""/proc/{pid}/stat""").read_text()


def by_percent_i(pid):
    # ruleid: proc-read-ends-with-process
    return open("/proc/%i/stat" % pid, encoding="ascii")


def by_percent_with_a_root(proc_root, pid):
    # ruleid: proc-read-ends-with-process
    return open("%s/%d/stat" % (proc_root, pid), encoding="ascii")


def by_joinpath(pid):
    # ruleid: proc-read-ends-with-process
    return Path("/proc").joinpath(str(pid), "stat").read_text()


def by_joinpath_under_a_root(proc_root, pid):
    # ruleid: proc-read-ends-with-process
    return proc_root.joinpath(str(pid), "stat").read_text()


def given_by_name(pid):
    # ruleid: proc-read-ends-with-process
    return open(file=f"/proc/{pid}/stat", encoding="ascii")


def each_process_by_a_pattern():
    for path in glob.glob("/proc/[0-9]*/stat"):
        if os.path.isfile(path):
            # ruleid: proc-read-ends-with-process
            yield open(path, encoding="ascii")


def each_process_by_scandir():
    for entry in os.scandir("/proc"):
        # ruleid: proc-read-ends-with-process
        yield os.readlink(os.path.join(entry.path, "exe"))


def no_process_by_a_pattern():
    for path in glob.glob("/proc/sys/net/*"):
        if os.path.isfile(path):
            # ok: proc-read-ends-with-process
            yield open(path, encoding="ascii")


def a_kernel_setting(name):
    # ok: proc-read-ends-with-process
    return (Path("/proc") / "sys" / "kernel" / name).read_text()


def a_kernel_setting_under_a_root(proc_root, name):
    # ok: proc-read-ends-with-process
    return (proc_root / "sys" / name).read_text()


def its_own_by_number():
    # ok: proc-read-ends-with-process
    return Path(f"/proc/{os.getpid()}/stat").read_text()


def a_third_kind_after_both(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (FileNotFoundError, ProcessLookupError):
        return None
    except PermissionError:
        return ""


def a_third_kind_between_the_two(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except FileNotFoundError:
        return None
    except PermissionError:
        raise
    except ProcessLookupError:
        return ""


def missing_then_any_failure(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except FileNotFoundError:
        return None
    except OSError:
        return ""


def each_kind_by_name(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except FileNotFoundError as exc:
        return str(exc)
    except ProcessLookupError as exc:
        return repr(exc)


def one_kind_by_name(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except ProcessLookupError:
        return None
    except FileNotFoundError as exc:
        return str(exc)


# The older names of OSError are OSError.
def any_failure_by_an_older_name(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except IOError:
        return None


def any_failure_by_an_older_name_among_others(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (os.error, ValueError) as exc:
        return str(exc)


def every_exception(pid, note):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except BaseException as exc:
        note(exc)
        return None


# An else or a finally beside the handler changes nothing for the body.
def any_failure_with_an_else(pid):
    try:
        # ok: proc-read-ends-with-process
        text = Path(f"/proc/{pid}/stat").read_text()
    except OSError:
        return None
    else:
        return text.split()


def both_kinds_with_a_finally(pid, done):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (FileNotFoundError, ProcessLookupError):
        return None
    finally:
        done()


def raised_as_an_answer(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        raise RuntimeError(f"process {pid} ended") from exc


def raised_again_without_its_cause(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        raise exc from None


def raised_again_beside_a_condition(pid, strict):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except PermissionError:
        if strict:
            raise
        return None
    except OSError:
        raise


GONE = (FileNotFoundError, ProcessLookupError)


# Reported though it is sound: the value of a name after `except` is not followed.
def both_kinds_held_in_a_name(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except GONE:
        return None


def one_kind_held_out_and_one_in(pid):
    try:
        try:
            # ok: proc-read-ends-with-process
            return Path(f"/proc/{pid}/stat").read_text()
        except FileNotFoundError:
            return None
    except ProcessLookupError:
        return ""


def raised_again_into_an_answer(pid):
    try:
        try:
            # ok: proc-read-ends-with-process
            return Path(f"/proc/{pid}/stat").read_text()
        except OSError:
            raise
    except OSError:
        return None


# Raised again under any of the names, whatever stands beside the handler.
def raised_again_under_an_older_name(pid, note):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except IOError:
        note()
        raise


def raised_again_among_others(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (IOError, ValueError) as exc:
        raise exc


def every_exception_raised_again(pid, note):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except BaseException:
        note()
        raise


def raised_again_with_a_finally(pid, note):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (ProcessLookupError, FileNotFoundError) as exc:
        note(exc)
        raise exc
    finally:
        note(None)


def the_ended_process_raised_again(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except ProcessLookupError:
        raise
    except FileNotFoundError:
        return None


def the_missing_path_raised_again(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except FileNotFoundError:
        raise
    except ProcessLookupError:
        return None


def one_end_raised_again_above_any_failure(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except ProcessLookupError:
        raise
    except OSError:
        return None


def another_failure_raised_again_below_both(pid, note):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except (FileNotFoundError, ProcessLookupError):
        return None
    except OSError as exc:
        note(exc)
        raise


# A root held in a name, or passed in, in the other ways to build a path.
def held_in_an_f_string(pid):
    # ruleid: proc-read-ends-with-process
    return open(f"{KERNEL_TEXT}/{pid}/stat", encoding="ascii")


def held_by_format(pid):
    # ruleid: proc-read-ends-with-process
    return open("{}/{}/stat".format(KERNEL_TEXT, pid), encoding="ascii")


def held_by_percent(pid):
    base = "/proc"
    # ruleid: proc-read-ends-with-process
    return open("%s/%d/stat" % (base, pid), encoding="ascii")


def held_by_plus(pid):
    # ruleid: proc-read-ends-with-process
    return open(KERNEL_TEXT + "/" + pid + "/stat", encoding="ascii")


def passed_in_by_plus(proc_root, pid):
    # ruleid: proc-read-ends-with-process
    return open(proc_root + "/" + str(pid) + "/stat", encoding="ascii")


def passed_in_by_format(proc_root, pid):
    # ruleid: proc-read-ends-with-process
    return open("{}/{}/stat".format(proc_root, pid), encoding="ascii")


def not_a_process_by_plus(proc_root):
    # ok: proc-read-ends-with-process
    return open(proc_root + "/stat", encoding="ascii")


def its_open_files_by_name(pid):
    # ruleid: proc-read-ends-with-process
    return os.listdir(path=f"/proc/{pid}/fd")


def its_link_by_name(pid):
    # ruleid: proc-read-ends-with-process
    return os.readlink(path=f"/proc/{pid}/exe")


def some_processes_by_a_pattern():
    for path in glob.glob("/proc/1*/stat"):
        if os.path.isfile(path):
            # ruleid: proc-read-ends-with-process
            yield open(path, encoding="ascii")


def each_process_by_scandir_in_a_with():
    with os.scandir("/proc") as entries:
        for entry in entries:
            # ruleid: proc-read-ends-with-process
            yield os.readlink(os.path.join(entry.path, "exe"))


def its_own_by_a_held_number():
    pid = os.getpid()
    # ok: proc-read-ends-with-process
    return Path(f"/proc/{pid}/stat").read_text()


def its_own_by_a_held_number_and_percent():
    pid = os.getpid()
    # ok: proc-read-ends-with-process
    return open("/proc/%d/stat" % pid, encoding="ascii")


def its_own_by_a_held_number_and_format():
    pid = os.getpid()
    # ok: proc-read-ends-with-process
    return open("/proc/{}/stat".format(pid), encoding="ascii")


def its_own_by_a_held_number_and_a_slash():
    pid = os.getpid()
    # ok: proc-read-ends-with-process
    return (Path("/proc") / str(pid) / "stat").read_text()


def its_own_by_a_held_number_and_join():
    pid = os.getpid()
    # ok: proc-read-ends-with-process
    return open(os.path.join("/proc", str(pid), "stat"), encoding="ascii")


def its_own_by_a_held_number_and_a_held_root():
    base = Path("/proc")
    pid = os.getpid()
    # ok: proc-read-ends-with-process
    return (base / str(pid) / "stat").read_text()


def another_beside_its_own(pid):
    own = os.getpid()
    # ruleid: proc-read-ends-with-process
    return own, open(f"/proc/{pid}/stat", encoding="ascii")


def its_own_by_held_text():
    own = str(os.getpid())
    # ok: proc-read-ends-with-process
    return Path(f"/proc/{own}/stat").read_text()


def its_own_by_held_text_and_a_slash():
    own = str(os.getpid())
    # ok: proc-read-ends-with-process
    return (Path("/proc") / own / "stat").read_text()


def its_own_by_held_text_and_join():
    own = str(os.getpid())
    # ok: proc-read-ends-with-process
    return open(os.path.join("/proc", own, "stat"), encoding="ascii")


def its_own_by_held_text_and_plus():
    own = str(os.getpid())
    # ok: proc-read-ends-with-process
    return open("/proc/" + own + "/stat", encoding="ascii")


def another_beside_its_own_text(pid):
    own = str(os.getpid())
    # ruleid: proc-read-ends-with-process
    return own, open(f"/proc/{pid}/stat", encoding="ascii")


def another_joined_beside_its_own_text(pid):
    own = str(os.getpid())
    # ruleid: proc-read-ends-with-process
    return own, (Path("/proc") / pid / "stat").read_text()


def its_own_by_percent():
    # ok: proc-read-ends-with-process
    return open("/proc/%d/stat" % os.getpid(), encoding="ascii")


def its_own_by_a_slash():
    # ok: proc-read-ends-with-process
    return (Path("/proc") / str(os.getpid()) / "stat").read_text()


def its_own_by_join():
    # ok: proc-read-ends-with-process
    return open(os.path.join("/proc", str(os.getpid()), "stat"), encoding="ascii")


def its_own_by_joinpath():
    # ok: proc-read-ends-with-process
    return Path("/proc").joinpath(str(os.getpid()), "stat").read_text()


def its_own_as_text():
    # ok: proc-read-ends-with-process
    return Path(f"/proc/{str(os.getpid())}/stat").read_text()


def its_own_by_an_imported_name():
    # ok: proc-read-ends-with-process
    return Path(f"/proc/{getpid()}/stat").read_text()


OWN = os.getpid()


def its_own_by_a_constant():
    # ok: proc-read-ends-with-process
    return Path(f"/proc/{OWN}/stat").read_text()


# Reported though it is sound: the reader's own number held in an attribute.
class HoldsItsOwn:
    def __init__(self):
        self.pid = os.getpid()

    def text(self):
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{self.pid}/stat").read_text()


# A thread of the reader ends as a process does.
def its_own_thread(tid):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/self/task/{tid}/stat").read_text()


def its_own_thread_by_number(tid):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/{os.getpid()}/task/{tid}/stat").read_text()


# Not seen: the same thread, joined to the root part by part.
def its_own_thread_by_a_slash(tid):
    # ruleid: proc-read-ends-with-process
    return (Path("/proc") / str(os.getpid()) / "task" / tid / "stat").read_text()


def a_kernel_setting_by_plus(proc_root, name):
    # ok: proc-read-ends-with-process
    return open(proc_root + "/sys/" + name, encoding="ascii")


def a_kernel_setting_by_format(proc_root, name):
    # ok: proc-read-ends-with-process
    return open("{}/sys/{}".format(proc_root, name), encoding="ascii")


def a_kernel_setting_by_percent(proc_root, name):
    # ok: proc-read-ends-with-process
    return open("%s/sys/%s" % (proc_root, name), encoding="ascii")


def a_log_named_after_a_program(proc, code):
    # ok: proc-read-ends-with-process
    return open("{}-{}.log".format(proc, code), encoding="ascii")


# A raise at the handler's end is reached whatever an if before it did.
def raised_under_an_if_and_at_the_end(pid, note):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        if exc.errno == 2:
            note(exc)
            raise
        raise


def raised_under_an_if_and_by_name_at_the_end(pid, strict):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        if strict:
            raise
        raise exc


def one_end_raised_under_an_if_and_at_the_end(pid, strict):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except ProcessLookupError:
        if strict:
            raise
        raise
    except OSError:
        return None


# An if that answers on one side does.
def answered_after_two_ifs(pid, strict, other):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        if strict:
            raise
        if other:
            raise exc
        return None


def raised_in_the_else(pid, known):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        if exc.errno in known:
            return None
        else:
            raise


def answered_then_raised(pid, known):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError as exc:
        if exc.errno in known:
            return None
        raise


def skipped_then_raised(pids, known):
    for pid in pids:
        try:
            # ok: proc-read-ends-with-process
            yield Path(f"/proc/{pid}/stat").read_text()
        except OSError as exc:
            if exc.errno in known:
                continue
            raise


# Reported though it is sound: the outer handler raises for its other read alone.
def answered_inside_one_that_raises(pid, settings):
    try:
        wanted = Path(settings).read_text()
        try:
            # ok: proc-read-ends-with-process
            return Path(f"/proc/{pid}/stat").read_text() == wanted
        except (FileNotFoundError, ProcessLookupError):
            return None
    except FileNotFoundError:
        raise


# Not seen: a generator made in the try and read after it.
def read_by_a_generator(pids):
    try:
        # ruleid: proc-read-ends-with-process
        texts = (Path(f"/proc/{pid}/stat").read_text() for pid in pids)
    except OSError:
        return []
    return list(texts)


def _claude_processes(proc_root):
    return [entry for entry in proc_root.iterdir() if entry.name.isdigit()]


# Not seen: a path handed back by another function.
def under_a_path_from_a_function(proc_root):
    first = _claude_processes(proc_root)[0]
    # todoruleid: proc-read-ends-with-process
    return (first / "environ").read_bytes()


# Not seen: a path put together without naming /proc in one piece.
def by_joined_parts(pid):
    # ruleid: proc-read-ends-with-process
    return Path("/".join(["", "proc", str(pid), "stat"])).read_text()


# Reported though it is sound: the value of a name that is handed in is not known.
def a_kernel_file(name):
    # todook: proc-read-ends-with-process
    return Path(f"/proc/{name}").read_text()


def _kernel_file(name):
    # ok: proc-read-ends-with-process
    return Path(f"/proc/{name}").read_text()


def kernel_files_by_literal_names():
    return _kernel_file("meminfo"), _kernel_file("uptime")


def _process_file(name):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/{name}").read_text()


def process_file_by_a_number(pid):
    return _process_file(pid), _process_file("meminfo")


# A look at what a path names reads nothing, so it meets only the missing path.
def its_owner(pid):
    # ruleid: proc-read-ends-with-process
    return os.stat(f"/proc/{pid}").st_uid


def its_owner_without_following(pid):
    # ruleid: proc-read-ends-with-process
    return os.lstat(f"/proc/{pid}/exe").st_uid


def its_owner_by_a_method(proc_root, pid):
    # ruleid: proc-read-ends-with-process
    return (proc_root / str(pid)).stat().st_uid


def its_link_by_a_method(pid):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/{pid}/exe").lstat()


def its_start_by_the_folder(pid):
    # ruleid: proc-read-ends-with-process
    return os.path.getmtime(f"/proc/{pid}")


def its_program_compared(pid, program):
    # ruleid: proc-read-ends-with-process
    return os.path.samefile(f"/proc/{pid}/exe", program)


def its_program_compared_the_other_way(pid, program):
    # ruleid: proc-read-ends-with-process
    return os.path.samefile(program, f"/proc/{pid}/exe")


def its_owner_by_name(pid):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/{pid}").owner()


def its_owner_with_the_wrong_end(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return os.stat(f"/proc/{pid}").st_uid
    except ProcessLookupError:
        return None


def its_owner_raised_again(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return os.stat(f"/proc/{pid}").st_uid
    except FileNotFoundError:
        raise
    except OSError:
        return None


def its_owner_or_nothing(pid):
    try:
        # ok: proc-read-ends-with-process
        return os.stat(f"/proc/{pid}").st_uid
    except FileNotFoundError:
        return None


def its_owner_or_nothing_by_a_method(pid):
    try:
        # ok: proc-read-ends-with-process
        return Path(f"/proc/{pid}").stat().st_uid
    except FileNotFoundError:
        return None


def its_owner_or_any_failure(pid):
    try:
        # ok: proc-read-ends-with-process
        return os.stat(f"/proc/{pid}").st_uid
    except OSError:
        return None


# An answer in itself: these say no where the path is missing.
def whether_it_is_there(pid):
    # ok: proc-read-ends-with-process
    return os.path.exists(f"/proc/{pid}") and Path(f"/proc/{pid}").is_dir()


def its_own_descriptor(fd, path):
    # ok: proc-read-ends-with-process
    return os.path.samefile(f"/proc/self/fd/{fd}", path)


# Not seen: a read written in the try and run after it.
def read_later(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return lambda: Path(f"/proc/{pid}/stat").read_text()
    except OSError:
        return None


# A handler for the end that a look does not meet changes nothing.
def its_owner_raised_for_the_ended_process(pid):
    try:
        # ok: proc-read-ends-with-process
        return os.stat(f"/proc/{pid}").st_uid
    except ProcessLookupError:
        raise
    except OSError:
        return None
