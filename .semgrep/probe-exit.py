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


def authenticated(login):
    token = subprocess.run(["gh", "auth", "token", "--user", login], capture_output=True, text=True, check=False)
    # ruleid: probe-exit-read-as-answer-python
    if token.returncode != 0 or not token.stdout.strip():
        return f"NOT-AUTHENTICATED {login}"
    return token.stdout


def upstream_branch(cwd):
    upstream = subprocess.run(["git", "-C", cwd, "rev-parse", "@{upstream}"], capture_output=True, text=True, check=False)
    remote = upstream.stdout.strip()
    # ruleid: probe-exit-read-as-answer-python
    if remote != "origin" or upstream.returncode != 0:
        return None
    return remote


def origin_url(cwd):
    url = subprocess.run(["git", "-C", cwd, "remote", "get-url", "origin"], capture_output=True, text=True, check=False)
    # ruleid: probe-exit-read-as-answer-python
    return url.stdout.strip() if url.returncode == 0 else None


def git_head(cwd):
    # ruleid: probe-exit-read-as-answer-python
    try:
        done = subprocess.run(["git", "-C", cwd, "rev-parse", "HEAD"], capture_output=True, text=True, check=False)
    except FileNotFoundError:
        return None
    return done.stdout


def image_state(image):
    # ruleid: probe-exit-read-as-answer-python
    exists = subprocess.run(["podman", "image", "exists", image], check=False).returncode == 0
    return "present" if exists else "absent"


def authenticated_or_raise(login):
    token = subprocess.run(["gh", "auth", "token", "--user", login], capture_output=True, text=True, check=False)
    # ok: probe-exit-read-as-answer-python
    if token.returncode != 0 or not token.stdout.strip():
        raise RuntimeError(token.stderr)
    return token.stdout


def git_head_or_raise(cwd):
    # ok: probe-exit-read-as-answer-python
    try:
        done = subprocess.run(["git", "-C", cwd, "rev-parse", "HEAD"], capture_output=True, text=True, check=False)
    except FileNotFoundError:
        raise SystemExit("git is not installed") from None
    return done.stdout


def image_state_split(image):
    done = subprocess.run(["podman", "image", "exists", image], check=False)
    if done.returncode not in (0, 1):
        raise RuntimeError(f"podman image exists: exit {done.returncode}")
    # ok: probe-exit-read-as-answer-python
    exists = done.returncode == 0
    return "present" if exists else "not present"


def config_text(path):
    # ok: probe-exit-read-as-answer-python
    try:
        text = open(path).read()
    except FileNotFoundError:
        return None
    return text


def origin_split(cwd):
    url = subprocess.run(["git", "-C", cwd, "remote", "get-url", "origin"], capture_output=True, text=True, check=False)
    if url.returncode not in (0, 2):
        raise RuntimeError(url.stderr)
    # ok: probe-exit-read-as-answer-python
    return url.stdout.strip() if url.returncode == 0 else None


def clone_remote_problem(clone):
    result = subprocess.run(["git", "-C", clone, "config", "--get", "remote.origin.url"], check=False)
    # ok: probe-exit-read-as-answer-python
    if result.returncode != 0:
        return f"git config --get exited {result.returncode}: no remote url was read"
    return None
