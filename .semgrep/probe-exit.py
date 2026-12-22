"""Fixture for .semgrep/probe-exit.yml (the gate's self-test).

Each "ruleid" line marks the line below it as the start of a finding; each "ok" line marks the
line below it as clean.
"""

import subprocess


def is_locked(run, kernel):
    # The shape of _fd-manage-kernel-versions.py: a dnf that failed reads as "not locked".
    returncode, stdout, _ = run(["dnf", "versionlock", "list"], check=False)
    # ruleid: probe-exit-read-as-answer-python
    if returncode != 0:
        return False
    return kernel in stdout


def remote_url(repo):
    done = subprocess.run(["git", "-C", repo, "remote", "get-url", "origin"], check=False)
    # ruleid: probe-exit-read-as-answer-python
    if done.returncode:
        return None
    return done.stdout


def slot_command(path):
    # ruleid: probe-exit-read-as-answer-python
    try:
        return subprocess.check_output(["gsettings", "get", path, "command"], text=True)
    except subprocess.CalledProcessError:
        return ""


def recorder_pids():
    r = subprocess.run(["pgrep", "-f", "pw-record"], capture_output=True, text=True, check=False)
    # ruleid: probe-exit-read-as-answer-python
    if r.returncode == 0:
        return r.stdout.split()
    return []


def session_available(prefix):
    result = subprocess.run([*prefix, "gnome-extensions", "list"], capture_output=True, check=False)
    # ruleid: probe-exit-read-as-answer-python
    return result.returncode == 0


def slot_free(path, want):
    # ruleid: probe-exit-read-as-answer-python
    try:
        have = subprocess.check_output(["gsettings", "get", path], text=True)
    except subprocess.CalledProcessError:
        have = ""
    return have != want


def show_locks(run):
    returncode, stdout = run(["dnf", "versionlock", "list"])
    # ruleid: probe-exit-read-as-answer-python
    if returncode == 0 and stdout.strip():
        print(stdout)
    else:
        print("(no kernel locks)")


def recorder_pids_guarded():
    # ruleid: probe-exit-read-as-answer-python
    try:
        r = subprocess.run(["pgrep", "-f", "pw-record"], capture_output=True, text=True, check=False)
        if r.returncode == 0:
            return r.stdout.split()
    except OSError as exc:
        print(exc)
    return []


def failure_raises(repo):
    done = subprocess.run(["git", "-C", repo, "rev-parse", "HEAD"], capture_output=True, check=False)
    # ok: probe-exit-read-as-answer-python
    if done.returncode != 0:
        raise RuntimeError(done.stderr)
    return done.stdout


def exact_code(name):
    done = subprocess.run(["getent", "passwd", name], capture_output=True, check=False)
    # ok: probe-exit-read-as-answer-python
    if done.returncode == 2:
        return None
    if done.returncode != 0:
        raise RuntimeError(done.stderr)
    return done.stdout


def stderr_read(unit):
    done = subprocess.run(["systemctl", "is-active", unit], capture_output=True, text=True, check=False)
    # ok: probe-exit-read-as-answer-python
    if done.returncode != 0 and "inactive" in done.stdout:
        return False
    return True


def failure_reported(path):
    # ok: probe-exit-read-as-answer-python
    try:
        return subprocess.check_output(["gsettings", "get", path], text=True)
    except subprocess.CalledProcessError as exc:
        raise SystemExit(f"gsettings failed: {exc}") from exc
