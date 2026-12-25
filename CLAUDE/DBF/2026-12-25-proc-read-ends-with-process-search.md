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
