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


def fixed(chunk, package):
    done = subprocess.run(["rpm", "-qf", *chunk], capture_output=True, text=True, check=False)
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
    git = subprocess.run(["git", "merge-base", "--is-ancestor", *chunk], check=False)
    # ok: exit-count-read-as-code
    return git.returncode in (0, 1)
