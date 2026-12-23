# Small fixes batch, 1 Dec: R33, R88, R83, R32

The first four items of PLAN.md's "Open work, by size". Each is its own commit on `v2-smoke`,
red test first. The decided behaviour and the Defence Before Fix outcome are in each REGISTER
entry.

| Item | Commit    | Versions                          | What changed                                                                                                                                                    |
| ---- | --------- | --------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| R33  | cb18dc27f | ccy 3.124.153, container 2.84.129 | `ask-human --skeleton`'s `Context:` placeholder and `help ask-human` say the questions room renders markdown; the skeleton stays a form `QuestionForm` accepts. |
| R88  | ae53533f2 | none (host tool)                  | The reboot countdown keeps the set of left-out and not-shown sessions it has named; the one-minute check names only new ones.                                   |
| R83  | 47db357f3 | ccy 3.124.154, container 2.84.130 | The stdin waiting notice speaks by kind of stdin: ctrl-D advice to a terminal only; a pipe or file is told its bound, or that the read waits for its end.       |
| R32  | 4acee8d8e | ccy 3.124.155, container 2.84.131 | `close` on a non-terminal stdin waits 0.9 s for its optional note, then closes with none and one stderr line (exit 0), not a 60 s wait and 64.                  |

## Defence Before Fix

- **R83 (swept):** `project_stdin_seam` (Go) and semgrep's `stdin-read-unbounded` (Python)
  already confine the notice to three readers. The sweep found the same text in all three, and
  all three are fixed: `src-go/internal/stdinread`, its QA-module twin
  `src-go/qa/internal/stdinread` (which gains `Options.IsTerminal`, by default a
  character-device test), and `helpers/stdin_text`.
- **R33, R88, R32: no detector possible.** Whether a text should name its renderer, whether two
  runs of one check repeat their output, and whether an input is optional are facts about
  meaning or about the path a run takes, not code patterns. The red tests hold each instance,
  and the REGISTER says why. For R88, the countdown is the only flow that checks twice. For R32,
  the only other optional note (`bump`'s) is a flag, not stdin.

## Verification

- Every new test was seen red first: R33 and R88 as failures, R83's QA twin as a build failure
  and then a failure, R32 as a hang (no 0.9 s wait was armed).
- All 21 packages with a stdin pipe test pass. So do `internal/ui`, the client, cli, kit and
  sessions packages, `tests/helpers/stdin_text`, and `tests/helpers/pingbus/test_cli_rooms.py`.
- `go vet` with the project-rules driver is clean, and golangci-lint is clean on every changed
  package. It found an existing `unparam` (the QA twin's test helper `armed`) and a new
  `errcheck` in R32; both are fixed.
- The pre-commit hook passed on each commit's index. `qa-changed.bash` was not run: the Go
  slot is per job, and CI's diff QA judges the branch.

## Deploy

`CLAUDE/Plan/meta-deploy.list` notes each one under the queued `play-claude-yolo.yml` run, which
rebuilds the image (R33, R83, R32) and ccy-sessions (R88). All four still need a live check.

## Not reached

R28 onward in the list. R28's cause is recorded in its entry: `proto/questions_fold.go`, an
edit listed as its own unattached entry.
