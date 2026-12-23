# QA review: Plan 00269 Task 4.1, two LXC seats told apart (88933376e..98cce1b45)

The qa-reviewer agent is read-only; its reply is saved here as given, its dispositions after.

**Verdict**: FIX-BEFORE-MERGE

The code is sound. The problems are in what the doc promises for the terminal menu, and a tool
fault that was only noted in the journal.

## Should fix

1. **The terminal menu can't feed `seat handle`'s handle into the renewal pipe.**
   `docs/agent-bus-lxc-members.md:576` says to run `ssh -t … teamchat seat handle` at a terminal.
   The pipe at :565 reads that handle with `handle=$(ssh …)`, and :560 promises "none is typed".
   With `-t`, the remote stderr shares the pty with stdout, so `$(ssh -t …)` would capture the
   menu text and the handle together, with CRLF line endings. The CLI test uses separate stdout
   and stderr buffers, so it cannot catch this. Fix: say plainly that the pipe uses
   `--newest`/`--oldest` (with `--role`), and that the menu is for `guest remove` and for finding
   out which seat is which.
2. **A tool fault is in the journal only.** The write-outside-project hook judged the path from
   `/workspace` instead of the command's own `cd`. The Dogfood rule needs a GitHub issue or a
   plan for it, not just a journal note.

## Nits

3. Duplicate message: `msgPickOrder` (cli) repeats guest's `msgHandleOrder`.
4. Menu rows are not filtered for control bytes (`transcript.oneLine` keeps ESC; `ui.Lines` has
   no control filter).
5. Look-alike rows: two free seats placed on the same day get identical rows; nothing says the
   list is oldest first.
6. Long rows become `?`: `Said` caps a row at 256 bytes.

## Checked and clean

Version bumps (3.124.550 / 2.84.550, changelog present); image-source-paths regenerated and
identical; stdout hygiene; choosing logic; `guest remove` one-of and refusals; identity (never
root); plan and doc drift; public-repo safety. Targeted tests ok.

## Dispositions

1. Fixed. The doc says the pipe chooses with `--newest`/`--oldest`, that the menu (run on its
   own) tells which of the two words to give, and why the menu cannot feed the pipe. The rows
   now mark the first and last placed "the oldest" and "the newest" (test first:
   `TestPickAsksAtATerminal`, `TestSeatHandleChoosesAmongSeveral`). A seat between the oldest
   and newest of three or more of one role still has no pipe word: reported to the coordinator.
2. Reported to the coordinator (this seat files no upstream hooks-daemon issue; the handler is
   the daemon's own).
3. Kept: guest's check guards its own API (a caller other than the CLI), the CLI's names the two
   flags given. Not a defect.
4. Fixed: each control character of a row is shown as a space (`guest.shown`), test first
   (`TestPickRowsHoldNoControl`, red with the escape in the row).
5. Fixed with 1 (oldest/newest marked).
6. Fixed: `Said` takes 1-1024 bytes (test first: a 512-rune two-byte row red at 256).

Found while fixing 1: a `ui.Lines` with no `Width` (documented as no limit) wrapped its heading
two cells wide (the CLI test's menu showed "te\\nam\\nch..."). Class: a zero width taken as a width.
Detector: `ui.TestAZeroWidthDoesNotWrapTheHeading` (red on the two-cell heading); the one heading
call in `Lines.askWith` is the only path, so the fix there covers every caller that leaves it
unset (`ccy-teams`, the ccy build lock, `histclean`, teamchat).
