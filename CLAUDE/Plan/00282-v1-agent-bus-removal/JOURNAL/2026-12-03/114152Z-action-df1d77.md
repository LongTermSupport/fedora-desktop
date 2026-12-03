## 11:41 · action · — — triage defects fixed

Triage defects from the first host run, fixed with a stub test written first
(`test-probe-state.bash`, red on all three, then green):

1. **Unprivileged read of a root-only path.** `probe-state.bash` listed the sudoers drop-ins
   with a plain `ls`; `/etc/sudoers.d` is root-only, so the leg exited 2 on every host, while the
   state-roots question one line above, under `sudo -n`, found the same file. It now asks
   `sudo -n find ... -maxdepth 1 -name 'agent-bus*'`: privileged like its neighbour, and a host
   with nothing to match answers exit 0 instead of `ls`'s exit 2 for an unmatched glob.
2. **A failed question with no cause.** Both probes' `ask` printed `[WARN] <title>: exit N`
   only. It now adds the command's output (newlines folded, first 400 characters).
3. **Unbounded raw output in a report.** The v1 journal question printed every line (142,200
   on the laptop). It now counts entries per UTC day and unit (`journalctl -o json | jq | sort | uniq -c`). No raw capture is kept: the plan needs only whether and how much v1 logged, and
   the lines stay in the host's journal.

Same class as 2, swept in the same files: the five `sh -c` pipelines in `probe-usage.bash`
ran without pipefail, so a failing `cat` or `journalctl` read as an empty count. They now run
under `bash -c 'set -o pipefail; ...'`.

Defence Before Fix: no detector can express these three classes. Whether a path needs root,
whether a warning carries its cause, and whether output is unbounded depend on the host and on
the command's meaning, not on syntax. The sweep for the WARN form found it only in these two
probes.
