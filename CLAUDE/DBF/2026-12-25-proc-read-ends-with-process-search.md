# Independent search: a process's /proc file read without taking its end as an answer (issue #797)

Made on commit 50ec046197, before the fixes, by a searcher that was given the class and the hazard and not told a rule
was being written. It reports what it read; the record that uses it is
[2026-12-25-proc-read-ends-with-process.md](2026-12-25-proc-read-ends-with-process.md).

## Found in Python

Nine reads in four files:

| Where                                                           | Reads | Found by text                     | Settled by reading                                       |
| --------------------------------------------------------------- | ----- | --------------------------------- | -------------------------------------------------------- |
| `.claude/hooks/handlers/session_start/tests/test_plan_drift.py` | 1     | the path as a literal             | there is no `try` at all                                 |
| `helpers/ssh_agent_filter/ssh_agent_filter.py`                  | 1     | the path as a literal             | the `except` names one of the two errors                 |
| `helpers/containerwatch/core.py`                                | 4     | the names of the files in `/proc` | they are opened through two small readers                |
| `helpers/agent_bus_lxc/derive.py`                               | 3     | the names of the files in `/proc` | the program is a string, and opens relative to a held fd |

One place it was not sure of: a checker in Plan 00201 reads two such files with no handler of its own; a handler further
out takes `OSError` and reports a failed check.

## Judged sound in Python

- Caught as `OSError`: `.claude/ccy/claude-supervise.py` (four places), `helpers/displaylink_recovery/run_recovery.py`,
  the init-process reader in `derive.py`, and three plan scripts.
- Both errors named: `helpers/containerwatch/cli.py`, `files/home/.local/bin/wsi-stream`,
  `tests/helpers/pingbus/test_statusline.py`.
- The reader's own `/proc/self`: `derive.py`, and two tests.
- No process's file: `/proc/stat`, `/proc/uptime`, `boot_id`.

## Other languages

Not judged deeply by the searcher. It named the Go packages, the shell scripts and the one JavaScript file that read
under `/proc`, for the remediation to read. The shell reads it looked at test one failure status, which covers both ends.

## How it searched

Fixed strings: `/proc`, the common names of a variable that holds it, the names of the files under a process, `psutil`,
`ProcessLookupError`, `ESRCH`. Patterns: Python by its first line, Python embedded in shell and in playbooks, and the
calls that ask about or signal a process. Then each file with a hit was read around it. No extensionless Python file, and
no Python inside shell or a playbook, had an unsound read.

What reading alone found: which `except` clauses were too narrow, the readers behind another name, and that one program
is a string.

## A second search, by what is read and who asks

Made after the third review, on the same commit, by another searcher, because the first search read only the files its
text search had named. This one did not start from `/proc`. It started from the names of the files a process has, joined
to anything, and from every place that holds a process number (a signal of 0, `getppid`, `$!`, `pgrep`, a pidfd), and
followed the number to a read.

- **Python:** 20 places judged. It found the same reads in the same files, the plan checker's two among them, and none
  in a file the first search had not named.
- **Go:** 26 places judged. No file that the first reading had not named.
- **Shell:** six places judged. One the first reading had missed: `insulation-steps.bash` of Plan 00111, line 177.
- **JavaScript:** two places, both sound.

Every Python and Go file with a finding also holds the text `/proc`, so the first search's way of naming files had lost
none there. It was unsure of `derive.py`'s opening of the init process's directory; that takes every failure and says
so.

Its limits. One of its searches, for the file names behind a shell variable or a format mark, was refused by the harness and
not run. Its text searches showed it some lines of the rule files, which it did not open. It did not read most of the
tests.

## A third search, by the syntax tree

Made after the fourth review, on the same commit, by a third searcher who was told of the first two techniques and not of
what they found. It listed every call that opens, reads, lists or resolves a path, whatever the path says, with the
handlers around it, and judged those whose path can lead under `/proc`.

- **Python:** 1712 calls in 386 of 461 files, programs held in strings among them. The same reads in the same files as
  before, the plan checker's two included, and no other.
- **Go:** 526 calls in 256 of 1302 files. The files known before, and one in a vendored module, which is not this
  repository's code; its owner was told.
- **Shell:** 759 files and 449 blocks in playbooks, 65 lines that read by a process. No new script. It did not name the
  read the second search had added. One more line it was unsure of, in ccy's `tmux-session.bash`, is sound: the process
  read there is the terminal server the script itself runs in, and to stop is right when it cannot be read.

What it could show that the others could not: that no reader in Python stands behind a path that never says `/proc`.

Its limits. In test and plan files only calls with an argument that looked like a process path were judged. 87 shell
pieces did not parse and were searched as text, and 22 test data files did not load. One script was left unread for its
name, and nothing was run to reproduce a finding.
