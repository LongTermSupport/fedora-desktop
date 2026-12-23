# Issues #703 and #704: deploy.bash --check runs the gates; console output captured to a file

Brief: two issues of this plan, each test first. Tasks 3.22 and 3.23 of PLAN.md record them.

## #704: rollback.bash output captured to a file was cut and overwritten

**Cause.** Not rollback.bash: the plan library. `plan_start_log` split the run log with
`tee /dev/fd/3 <fifo | awk ... >log`, fd 3 being the operator's console. When the console is a
regular file, `/dev/fd/3` is a new open of that file, with O_TRUNC and an offset of its own:

- the host-check line `plan_require_host` printed before the log opened was truncated away;
- writes through the original descriptor (the closing banner on fd 9) can land at that
  descriptor's offset, over what tee wrote: shown by the probe below. With the host-check line's
  length as that offset, the first line is cut a few dozen bytes in (`untracked/pla`) and the
  banner, longer than a short build list, overwrites it, which matches the report. In the
  container's own runs of a plan script the banner happened to land after tee's output; the lost
  pre-log line reproduced every time. A terminal or a pipe has no offset, so only a file shows it.

Reproduced in the container: a three-line probe (`tee /dev/fd/3 3>&1` then a write through the
original descriptor overwrote the start of the file), and the new `test-planlib.bash` case
(the pre-log line missing from the captured file).

**Fix.** tee's own stdout is the inherited console descriptor; the log branch reads a second
fifo into the ANSI stripper; the background group waits for the stripper, so the drain stays
deterministic (planlib 1.5.1).

**Defence.** Semgrep rule `console-reopened-by-path` (`.semgrep/bash-conventions.yml`, fixture
in `.semgrep/bash-conventions.bash`, CLAUDE/QA.md section): tee onto `/dev/stdout`,
`/dev/stderr` or `/dev/fd/N`, or an unquoted redirect onto one. Red on the F44 planlib line,
nowhere else in the repository (awk's quoted `> "/dev/stderr"` is gawk-internal and set aside).
`qa-patterns` green with the fixture.

**Test.** `scripts/test-planlib.bash`: a logged script with a pre-log line and a stderr line,
run with stdout and stderr to a file; the file must hold the pre-log line, the whole run log in
order, and the closing banner. Red before the fix, 230/230 after. Also fixed in that suite: the
fifo-leftover check looked in a directory that no longer exists (it passed vacuously), and
`RUNNER_RE` made awk warn on every run.

## #703: --check passed a ref the real run refuses

**Fix.** `llb_check_legs` (with `llb_check_build_gates` and `llb_check_finish`) runs, as the
real run's own deploy legs and so with its refusal text, every gate short of the build and the
install: tools, fetch into the source mirror, the upstream floor and #111 gate, the manifest
written and checked, the crate list, the run lock, installed-already, cached build, the
waiting-build gate, and the host_vars reads with the memory and disk checks. The flathub remote,
the builder and a stale build drop-in are read, never changed. The manifest check needs the
builder app: while it is not installed the gate prints `[NOT RUN]` and the run ends with
`NOT OK under --check: not run here: ...` and exit 1, never "all legs OK".

**Decisions.** `--check` now fetches into the mirror and writes the manifest and host_vars
values into the work dir, as a real run does: the upstream gate cannot be judged without the
fetched commits, and both are caches outside the installation. The host_vars reads run their
ad-hoc copy without `--check` (`llb_with_ansible_writing`), or no value would arrive. The
unused `llb_report_source` (ls-remote only) is removed.

**Tests.** `test_build_cycle.py`, harness step `check`, six cases: a ref lacking upstream main
fails with the real run's refusal; a ref lacking the #111 fix fails; a good ref runs every gate
and passes; a missing builder gives `[NOT RUN]` and no OK; an installed commit skips the build
gates; a held run lock stops it. Red (six failures), then green. The harness stubs the tool
check (the container runs as root) and, where the fake repository holds no manifest, the gates
it cannot feed.

## Not tested here

The real `--check` against lightning-lts, flatpak and host_vars runs only on the host.
