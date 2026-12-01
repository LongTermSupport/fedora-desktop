# sec-prompt2: the prompt hardening's test finished

Follows 16eed867b ("the host git prompt runs hardened git"), whose agent was lost with three
files uncommitted.

## What was left, and what became of it

- `scripts/test-git-prompt-hardened.bash`: the lost edit sources `gitprompt.sh` and the hook on
  one line (a prompt drawn between the two lines ran the unhardened `setGitPrompt`, so the
  hardened case saw the fsmonitor run), but dropped a space, gluing `":"` to the next line
  (`:printf ...`), so no `PS1:` line was printed and two cases failed. Fixed.
- semgrep `bash-test-discards-status` at the stand-in `gitprompt.sh`'s
  `PS1="[$(gitstatus.sh 2>/dev/null)] "`: the brackets were a literal in a string, but the code
  is rewritten, not suppressed: the status goes into a variable and the prompt is `(branch) `.
- The interactive test shell now runs under `timeout 20`, so a prompt that hangs fails a case
  instead of stalling the suite (the way the previous lane was lost).
- `files/var/local/claude-yolo/claude-yolo` and `docs/ccy-changelog.md`: the uncommitted edits
  took HEAD's 3.124.143 back to 3.124.142 and removed its changelog entry. They did not belong:
  the launcher's Go front builds from `internal/gitx` (`go list -deps ./cmd/claude-yolo`), so
  16eed867b's bump is owed, and is already in HEAD. Both are restored to HEAD; no new bump is
  needed, as nothing ccy builds from changed here.

## What the suite proves

Six cases pass: a planted `core.fsmonitor` runs from the unhardened prompt (control, red) and
does not run with the hook; the prompt still shows the branch; the shell's own git is the real
one after the prompt; a `.git` link to another repository runs nothing of it and the prompt is
marked `(git refused)`.

## Faults met

- The markdown formatter run after every edit of `docs/ccy-changelog.md` joins a code span that
  the committed text wraps (`teamchat recv`), so any edit to the file carries an unrelated
  reflow of the 3.124.141 entry. Filed as #456; the entry is rewrapped with the span whole on
  one line, which the formatter leaves as it is.
