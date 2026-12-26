"""Fixture for .semgrep/exit-count.yml (the gate's self-test).

Each "ruleid" line marks the line below it as the start of a finding; each "ok" line marks the
line below it as clean.
"""

import subprocess


def owned_set(chunk):
    # The Plan 00286 Task 3.2 instance, as it was: path_probe.py.
    done = subprocess.run(["rpm", "-qf", *chunk], capture_output=True, text=True, check=False)
    # ruleid: exit-count-read-as-code
    if done.returncode not in (0, 1):
        raise RuntimeError(f"rpm -qf exited {done.returncode}")
    return done.stdout


def other_shapes(packages, run):
    query = run(["/usr/bin/rpm", "-q", *packages], check=False)
    # ruleid: exit-count-read-as-code
    if query.returncode == 1:
        return "one absent"
    verify = subprocess.run(["rpmverify", "--nodeps", *packages], check=False)
    # ruleid: exit-count-read-as-code
    if verify.returncode <= 1:
        return "clean or one"
    keys = subprocess.run(["rpmkeys", "--checksig", *packages], check=False)
    # ruleid: exit-count-read-as-code
    return keys.returncode in [0, 1]


def fixed(chunk, package, repo):
    done = subprocess.run(["rpm", "-qf", *chunk], capture_output=True, text=True, check=False)
    # ok: exit-count-read-as-code
    if done.returncode < 0:
        raise RuntimeError("killed by a signal")
    # ok: exit-count-read-as-code
    if done.returncode != 0 and done.stderr:
        raise RuntimeError(done.stderr)
    # ok: exit-count-read-as-code
    if done.returncode == 0:
        return set()
    misses = done.stdout.count("is not owned by any package")
    # ok: exit-count-read-as-code
    if done.returncode != min(misses, 254):
        raise RuntimeError("the status is not the count the output shows")
    # ok: exit-count-read-as-code
    if done.returncode > 0:
        return misses

    # One subject: its count is 0 or 1, so 1 is the one answer it can mean.
    one = subprocess.run(["rpm", "-q", package], capture_output=True, text=True, check=False)
    # ok: exit-count-read-as-code
    if one.returncode == 1:
        return None

    # Not rpm: git's codes are fixed values, not counts.
    git = subprocess.run(["git", "-C", repo, "merge-base", "--is-ancestor", *chunk], check=False)
    # ok: exit-count-read-as-code
    return git.returncode in (0, 1)


# The Plan 00286 probe's real shape: argv bound before the call, the status read in a function
# the result is handed to.
def check_owned(chunk, done):
    # ok: exit-count-read-as-code
    if done.returncode < 0:
        raise RuntimeError("killed by a signal")
    # ruleid: exit-count-read-as-code
    if done.returncode not in (0, 1):
        raise RuntimeError(f"rpm -qf exited {done.returncode}")
    return done.stdout


def probe_owned(owner, paths, run=subprocess.run):
    owned = set()
    for start in range(0, len(paths), 400):
        chunk = paths[start:start + 400]
        argv = ["rpm", "-qf"] if owner == "rpm" else ["dpkg", "-S"]
        done = run([*argv, *chunk], capture_output=True, text=True, check=False)
        owned |= check_owned(chunk, done) if owner == "rpm" else set()
    return owned


def probe_after(paths):
    argv = ["rpmquery", "-q"]
    result = subprocess.run([*argv, *paths], check=False)
    return read_after(result)


def read_after(result):
    # ruleid: exit-count-read-as-code
    return result.returncode == 1


def same_scope_argv(paths):
    argv = ["rpm", "-V"]
    done = subprocess.run([*argv, *paths], check=False)
    # ok: exit-count-read-as-code
    if done.returncode < 1:
        return True
    # ruleid: exit-count-read-as-code
    return done.returncode < 2


def handed_not_rpm(repo, paths):
    argv = ["git", "-C", repo, "status"]
    done = subprocess.run([*argv, *paths], check=False)
    return read_git(done)


def read_git(done):
    # ok: exit-count-read-as-code
    return done.returncode == 1


# The argv written in the call itself and the result handed on, to a function defined before the
# caller and to one defined after it. The status is read inside another statement there.
def read_nested(done, quiet):
    if not quiet:
        for _ in range(1):
            # ruleid: exit-count-read-as-code
            if done.returncode == 1:
                print("one absent")


def read_in_a_default(done):
    # ruleid: exit-count-read-as-code-in-a-header
    def absent(answer=done.returncode == 1):
        return answer

    return absent


def read_in_a_decorator(done, mark):
    # ruleid: exit-count-read-as-code-in-a-header
    @mark(done.returncode == 1)
    def absent():
        return True

    return absent


def read_in_a_loop_else(done, names):
    for name in names:
        print(name)
    else:
        # ruleid: exit-count-read-as-code-in-a-header
        return done.returncode == 1


def hand_back_and_on(paths, root):
    first = subprocess.run(["rpm", "-q", *paths], check=False)
    read_nested(first, quiet=False)
    third = subprocess.run([f"{root}/usr/bin/rpm", "-q", *paths], check=False)
    read_in_a_default(third)
    fourth = subprocess.run([f"{root:>9}/rpm", "-q", *paths], check=False)
    read_in_a_decorator(fourth, print)
    fifth = subprocess.run(["rpm", "-q", "--quiet", *paths], check=False)
    read_in_a_loop_else(fifth, paths)
    second = subprocess.run(["rpm", "-V", *paths], check=False)
    return read_later(second)


def read_later(second):
    try:
        # ruleid: exit-count-read-as-code
        return second.returncode in (0, 1)
    finally:
        print("read")
