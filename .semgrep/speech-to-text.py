# Fixture for .semgrep/speech-to-text.yml (Python rules). `ruleid:` marks a line that must
# fire, `ok:` a line that must stay silent.

import contextlib
import io
import os
import pathlib
import shlex
import shutil
import sys
import typing
from contextlib import redirect_stderr, redirect_stdout
from typing import IO, Optional, Protocol, TextIO


def installed_by_directory(model_dir):
    # The originating instance in wsi-model-manager: any snapshot at all is "installed".
    # ruleid: model-present-without-weights
    snapshots = model_dir / 'snapshots'
    return snapshots.exists() and any(snapshots.iterdir())


def cpu_percent(proc_root):
    # A word, not a cache path: two /proc stat snapshots taken an interval apart.
    # ok: model-present-without-weights
    snapshots = {"before": proc_root, "after": proc_root}
    return snapshots["after"]


def installed_by_weights(model_dir):
    # ok: model-present-without-weights
    snapshots = model_dir / 'snapshots'
    return snapshots.is_dir() and any((rev / 'model.bin').is_file() for rev in snapshots.iterdir())


def test_copy_that_cannot_start_fails_at_once(self, time, copy):
    started = time.monotonic()
    copy()
    # ruleid: test-wall-clock-ceiling-under-a-second
    self.assertLess(time.monotonic() - started, 0.5, "no wait for the deadline")
    # ruleid: test-wall-clock-ceiling-under-a-second
    assert time.monotonic() - started <= 0.9
    # ok: test-wall-clock-ceiling-under-a-second
    self.assertLess(time.monotonic() - started, 1.0, "a second is ten times what it bounds")
    # ok: test-wall-clock-ceiling-under-a-second
    self.assertLess(abs(started), 0.5, "not a difference: no elapsed time")


def test_term_closes_the_microphone_after_the_grace(self, r):
    gap = r["mic_stopped"] - r["terms"][0]
    # ruleid: test-wall-clock-ceiling-under-a-second
    self.assertLess(gap, 0.9, "microphone stayed open after the grace")
    # ruleid: test-wall-clock-ceiling-under-a-second
    self.assertLess(r["mic_stopped"] - r["terms"][1], 0.4)
    # ok: test-wall-clock-ceiling-under-a-second
    self.assertGreaterEqual(gap, 0.25, "a floor: lateness only adds to it")


def test_keepalives_keep_it_recording(self, time):
    # The originating instance: a keepalive every 0.1 s against a 0.3 s heartbeat.
    s = self.start(heartbeat_seconds=0.3)
    for _ in range(5):
        # ruleid: test-deadline-under-ten-steps
        time.sleep(0.1)
        s.keepalive()


def test_keepalives_with_ten_steps_of_heartbeat(self, time):
    s = self.start(heartbeat_seconds=1.0)
    for _ in range(15):
        # ok: test-deadline-under-ten-steps
        time.sleep(0.1)
        s.keepalive()


def wait_until(predicate, time, timeout=0.3):
    # Not a test: a helper's default is judged where a test passes its own value.
    while not predicate():
        # ok: test-deadline-under-ten-steps
        time.sleep(0.1)


# stream-stand-in-not-a-text-stream: the originating instance is login_report's _Sink,
# handed to check_freshness as stdout and stderr; _Locked is pingbus's _LockedStream.
class _Sink:
    def __init__(self):
        self._chunks = []

    def write(self, text):
        self._chunks.append(text)


class _Locked:
    def __init__(self, stream):
        self._stream = stream

    def write(self, text: str) -> None:
        self._stream.write(text)


class _Proper(io.TextIOBase):
    def write(self, text: str) -> int:
        return len(text)


class _Buffer(io.StringIO):
    def write(self, text: str) -> int:
        return super().write(text)


class Writer(Protocol):
    def write(self, text: str) -> int: ...


class Report:
    def __init__(self, path):
        self.path = path

    def write(self, text: str) -> None:
        self.path.write_text(text)


def through_a_tuple(run):
    out, err = _Sink(), _Sink()
    # ruleid: stream-stand-in-not-a-text-stream
    run(stdout=out, stderr=err)


def through_a_name(run):
    sink = _Sink()
    # ruleid: stream-stand-in-not-a-text-stream
    run(stderr=sink)


def direct(run):
    # ruleid: stream-stand-in-not-a-text-stream
    run(stdout=_Sink())
    # ruleid: stream-stand-in-not-a-text-stream
    print("x", file=_Locked(sys.stdout))


def over_an_optional_parameter(helper, err: TextIO | None = None):
    # ruleid: stream-stand-in-not-a-text-stream
    err = _Locked(err)
    helper(err)


def through_other_stream_names(run):
    # ruleid: stream-stand-in-not-a-text-stream
    run(out_stream=_Sink(), err_target=None)
    # ruleid: stream-stand-in-not-a-text-stream
    run(diagnostics=_Sink())


def over_other_annotations(a: typing.TextIO, b: Optional[TextIO], c: "TextIO", d: IO[str]):
    # ruleid: stream-stand-in-not-a-text-stream
    a = _Locked(a)
    # ruleid: stream-stand-in-not-a-text-stream
    b = _Locked(b)
    # ruleid: stream-stand-in-not-a-text-stream
    c = _Locked(c)
    # ruleid: stream-stand-in-not-a-text-stream
    d = _Locked(d)
    return a, b, c, d


def bare_redirects(work):
    # ruleid: stream-stand-in-not-a-text-stream
    with redirect_stdout(_Sink()):
        work()
    # ruleid: stream-stand-in-not-a-text-stream
    with redirect_stderr(_Sink()):
        work()


def through_the_other_names(run, first, second, third):
    # ruleid: stream-stand-in-not-a-text-stream
    run(log=_Sink())
    # ruleid: stream-stand-in-not-a-text-stream
    run(errors=_Sink())
    # ruleid: stream-stand-in-not-a-text-stream
    run(err_target=_Sink())
    a, b, c, err = first, second, third, _Sink()
    # ruleid: stream-stand-in-not-a-text-stream
    run(a, b, c, stderr=err)


def through_names_ending_in_stream_or_sink(run):
    # ruleid: stream-stand-in-not-a-text-stream
    run(log_stream=_Sink())
    # ruleid: stream-stand-in-not-a-text-stream
    run(event_sink=_Sink())
    # ok: stream-stand-in-not-a-text-stream
    run(streamer=_Sink())


def over_a_parameter(err: TextIO, helper):
    # ruleid: stream-stand-in-not-a-text-stream
    err = _Locked(err)
    helper(err)


def onto_sys():
    # ruleid: stream-stand-in-not-a-text-stream
    sys.stderr = _Sink()
    # ruleid: stream-stand-in-not-a-text-stream
    sys.stdout = _Sink()


def redirected(work):
    # ruleid: stream-stand-in-not-a-text-stream
    with contextlib.redirect_stdout(_Sink()):
        work()
    # ruleid: stream-stand-in-not-a-text-stream
    with contextlib.redirect_stderr(_Sink()):
        work()


def through_longer_tuples(run, first, second):
    a, b, out = first, second, _Sink()
    # ruleid: stream-stand-in-not-a-text-stream
    run(a, b, stdout=out)
    c, err = first, _Sink()
    # ruleid: stream-stand-in-not-a-text-stream
    run(c, stderr=err)


def proper(run, err: TextIO):
    # ok: stream-stand-in-not-a-text-stream
    run(stdout=_Proper(), stderr=_Buffer())
    # ok: stream-stand-in-not-a-text-stream
    err = _Proper()
    run(stderr=err)


def not_a_stream(path, helper):
    # ok: stream-stand-in-not-a-text-stream
    report = Report(path)
    helper(report)


class FileJobMarkerLast:
    # The originating instance in _wsi-stream-server: FILE_PROGRESS reads _state, so a poller
    # told "done" can still find the marker that says the job runs, and the late unlink can
    # delete the marker of a job started in the gap.
    def _run(self, marker, update_activity):
        state, error = "done", None
        with self._lock:
            self._state, self._error = state, error
        # ruleid: completion-published-before-cleanup
        marker.unlink(missing_ok=True)
        # ruleid: completion-published-before-cleanup
        update_activity()


class FileJobMarkerFirst:
    def _run(self, marker, update_activity):
        state, error = "done", None
        # ok: completion-published-before-cleanup
        marker.unlink(missing_ok=True)
        # ok: completion-published-before-cleanup
        update_activity()
        with self._lock:
            self._state, self._error = state, error


class SessionAbortedFirst:
    def abort(self):
        with self._lock:
            self.state = "aborted"
        # ruleid: completion-published-before-cleanup
        self._proc.kill()
        with self._lock:
            # ruleid: completion-published-before-cleanup
            shutil.rmtree(self.session_dir)


class SessionFinishedEvent:
    def end(self):
        self._finished.set()
        # ruleid: completion-published-before-cleanup
        os.remove(self.pid_path)


class SessionCleanedFirst:
    def fail(self):
        with self._lock:
            # ok: completion-published-before-cleanup
            self._proc.terminate()
            self.state = "failed"
        self._finished.set()


class StopRequested:
    # A stop REQUEST, not a completion: the thread it stops is joined before the file goes.
    def close(self):
        self.stop.set()
        self.thread.join(5)
        # ok: completion-published-before-cleanup
        self.path.unlink(missing_ok=True)


class OtherAttribute:
    def rotate(self):
        self.count = 0
        # ok: completion-published-before-cleanup
        self.path.unlink(missing_ok=True)


# The originating instance in _wsi-stream-server: read as raw s16 PCM, it was an AU stream.
# ruleid: pw-record-stdout-not-raw
CAPTURE_CMD = ["pw-record", "--rate", "16000", "--channels", "1", "--format", "s16", "-"]

# ok: pw-record-stdout-not-raw
RAW_CAPTURE_CMD = ["pw-record", "--raw", "--rate", "16000", "--channels", "1", "--format", "s16", "-"]

# ok: pw-record-stdout-not-raw
SHORT_RAW_CMD = ["pw-record", "-a", "--rate", "16000", "-"]

# A named file: its extension chooses the container, and the reader understands it.
# ok: pw-record-stdout-not-raw
FILE_CMD = ["pw-record", "--rate", "44100", "--channels", "2", "/dev/shm/recording.wav"]

PW_RECORD = "pw-record"


def prebuffer_capture():
    # The wsi-stream instance: one element a line, the binary named by a constant.
    # ruleid: pw-record-stdout-not-raw
    pw_record_cmd = [
        PW_RECORD,
        "--rate", "16000",
        "--format", "s16",
        "/dev/stdout",
    ]
    return pw_record_cmd


def cat_capture():
    # ruleid: pw-record-stdout-not-raw
    return ["pw-cat", "--record", "--format", "s16", "/dev/fd/1"]


def shell_capture():
    # ruleid: pw-record-stdout-not-raw
    return "pw-record --rate 16000 --format s16 - | sox -t raw -r 16000 - out.wav"


def shell_raw_capture():
    # ok: pw-record-stdout-not-raw
    return "pw-record --raw --rate 16000 --format s16 - | sox -t raw -r 16000 - out.wav"


def shell_capture_alone():
    # ruleid: pw-record-stdout-not-raw
    return "pw-record --rate 16000 --format s16 -"


def mic_close_message(log):
    # A message, not a command: the dash is prose (_wsi-stream-server's stop path).
    # ok: pw-record-stdout-not-raw
    log("pw-record did not close its output in 3 s - killing it", "WARN")


# The Python form of issue #182's wait: the leader's Z read as the process's end.
def assert_gone(pid):
    state = pathlib.Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()[0]
    # ruleid: proc-zombie-taken-as-exit
    return state in ("Z", "X")


def zombie_by_join(pid):
    fields = (pathlib.Path("/proc") / str(pid) / "stat").read_text().split()
    # ruleid: proc-zombie-taken-as-exit
    return fields[2] == "Z"


def zombie_by_format(pid):
    with open("/proc/%d/stat" % pid, encoding="ascii") as handle:
        rest = handle.read().rsplit(")", 1)[1]
    # ruleid: proc-zombie-taken-as-exit
    return rest.strip().startswith("Z")


def group_ended(pid):
    # The whole group's end: State Z and no thread left but the leader.
    fields = dict(line.split(":", 1) for line in pathlib.Path(f"/proc/{pid}/status").read_text().splitlines())
    # ok: proc-zombie-taken-as-exit
    return fields["State"].split()[0] == "Z" and fields["Threads"].strip() == "1"


def stat_and_threads(pid):
    state = pathlib.Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()[0]
    status = pathlib.Path(f"/proc/{pid}/status").read_text()
    threads = [line.split(":", 1)[1].strip() for line in status.splitlines() if line.startswith("Threads:")]
    # ok: proc-zombie-taken-as-exit
    return state == "Z" and threads == ["1"]


def stopped(pid):
    state = pathlib.Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()[0]
    # ok: proc-zombie-taken-as-exit
    return state == "T"


def grade(letter):
    # A Z that is not a process state, in a function that reads no stat file.
    # ok: proc-zombie-taken-as-exit
    return letter == "Z"


class ShortTokenAbsent:
    # The original (Plan 00279): "-y" looked for in the whole record, scratch path included.
    def test_never_yes(self):
        events = pathlib.Path("events").read_text()
        # ruleid: test-short-token-absent-from-text
        self.assertNotIn("-y", events)

    def test_never_force_with_message(self):
        text = pathlib.Path("out").read_text()
        # ruleid: test-short-token-absent-from-text
        assert "-f" not in text, text

    def test_never_minus_one(self, text):
        # ruleid: test-short-token-absent-from-text
        self.assertNotIn("-1", text)

    def test_args_line_split(self):
        events = pathlib.Path("events").read_text()
        line = next(line for line in events.splitlines() if line.startswith("args="))
        # ok: test-short-token-absent-from-text
        self.assertNotIn("-y", line.removeprefix("args=").split())

    def test_argv_list(self, argv, build_args):
        # ok: test-short-token-absent-from-text
        self.assertNotIn("-f", argv)
        # ok: test-short-token-absent-from-text
        self.assertNotIn("-f", build_args)
        # ok: test-short-token-absent-from-text
        assert "-f" not in shlex.split("stop --time 10 id")

    def test_a_phrase(self, text):
        # ok: test-short-token-absent-from-text
        self.assertNotIn("-1 day", text)
