# Fixture for the judge of the rule proc-read-ends-with-process (src-go/qa/sttrules/procread.py).
# `ruleid:` marks a line that must be reported, `ok:` one that must not; `todoruleid:` and
# `todook:` mark what the judge is known to miss or to report wrongly.

import contextlib
import glob
import io
import os
import threading
from os import getpid
from pathlib import Path

# A module that does not exist: a fixture is never run. `_read` is a reader whose body the
# judge cannot see, so it knows it by its name alone.
import another_module
from another_module import _read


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
        # ruleid: proc-read-ends-with-process
        yield (entry / "stat").read_text()


def each_process_under(proc_root):
    for entry in proc_root.iterdir():
        # ruleid: proc-read-ends-with-process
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


# The end between an open inside the try and a read after it: the read is judged on its own.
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


# A tuple of errors held in a name and named after `except`.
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


# The reader's own number held in an attribute.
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


# The same thread, joined to the root part by part.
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


# The outer handler raises for its other read alone.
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


# A generator made in the try and read after it.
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


# A path put together by a join of a list written out, without naming /proc in one piece.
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


# A read written in the try and run after it.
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


# A parameter of a lambda is a number given to it, and nothing a caller of a name can show.
def sorted_by_a_lambda(pids):
    # ruleid: proc-read-ends-with-process
    return sorted(pids, key=lambda pid: Path(f"/proc/{pid}/stat").read_text())


# A handler whose raise sits inside another statement still raises the error again.
def raised_again_inside_a_with(pid, lock):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError:
        with lock:
            raise


def raised_again_through_a_finally(pid, cleanup):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError:
        try:
            raise
        finally:
            cleanup()


# A name given to a private function counts only from its calls: a reference that hands it on
# (a thread's target, a partial) may give it a number.
def _file_handed_on(name):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/{name}").read_text()


def one_literal_call():
    return _file_handed_on("meminfo")


def one_reference(pid):
    return threading.Thread(target=_file_handed_on, args=(pid,))


# A call through a module is not a method: its first argument is not left out.
def _file_from_a_module(first, name):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/{name}").read_text()


def called_through_a_module():
    return another_module._file_from_a_module("meminfo", "1234")


# A value that cannot be followed to its end is reported, never passed over.
def through_a_long_chain(pid):
    link_0 = f"/proc/{pid}/stat"
    link_1 = link_0
    link_2 = link_1
    link_3 = link_2
    link_4 = link_3
    link_5 = link_4
    link_6 = link_5
    link_7 = link_6
    link_8 = link_7
    link_9 = link_8
    link_10 = link_9
    link_11 = link_10
    link_12 = link_11
    link_13 = link_12
    link_14 = link_13
    link_15 = link_14
    link_16 = link_15
    link_17 = link_16
    link_18 = link_17
    link_19 = link_18
    link_20 = link_19
    link_21 = link_20
    link_22 = link_21
    link_23 = link_22
    link_24 = link_23
    link_25 = link_24
    link_26 = link_25
    link_27 = link_26
    link_28 = link_27
    link_29 = link_28
    link_30 = link_29
    link_31 = link_30
    link_32 = link_31
    link_33 = link_32
    link_34 = link_33
    link_35 = link_34
    link_36 = link_35
    link_37 = link_36
    link_38 = link_37
    link_39 = link_38
    link_40 = link_39
    link_41 = link_40
    link_42 = link_41
    link_43 = link_42
    link_44 = link_43
    link_45 = link_44
    # ruleid: proc-read-ends-with-process
    return Path(link_45).read_text()


# A name is judged by any value it holds: a path built up in steps, or chosen by a branch.
def path_built_up_in_steps(pid):
    path = f"/proc/{pid}"
    path = path + "/stat"
    # ruleid: proc-read-ends-with-process
    return Path(path).read_text()


def path_chosen_by_a_branch(pid, other):
    if pid:
        path = f"/proc/{pid}/stat"
    else:
        path = other
    # ruleid: proc-read-ends-with-process
    return Path(path).read_text()


# A loop that never ends by itself does not fall through to the end of the handler.
def raised_again_in_a_loop_with_no_end(pid):
    try:
        # ruleid: proc-read-ends-with-process
        return Path(f"/proc/{pid}/stat").read_text()
    except OSError:
        while True:
            raise


# Every call counts: a later call may give a glob that matches every process.
def _file_given_a_glob_later(name):
    # ruleid: proc-read-ends-with-process
    return Path(f"/proc/{name}").read_text()


def first_call_names_a_kernel_file():
    return _file_given_a_glob_later("meminfo")


def second_call_gives_every_process(pids):
    return _file_given_a_glob_later("[0-9]*"), pids
