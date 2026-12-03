# Correctness review: 88933376e..98cce1b45 (Plan 00269 Task 4.1)

Read-only review of the diff in the `wt269f` worktree (HEAD 98cce1b45). The targeted tests pass:
`go test -p 2` over `member/guest`, `member/cli` and `member/exits` is green. Every package
`cmd/teamchat` depends on is listed in `image-source-paths` (checked with `go list -deps`).

## Checked and found sound

- Seat choice. `byPlacement` sorts oldest first by `IssuedMS`, and the lower seat number wins a
  tie. `--newest` is the last element and `--oldest` the first. The menu rows and the refusal
  rows are built from the same sorted `candidates`, so menu index i is `candidates[i]`. An index
  out of range is refused, and a `Choose` error is refused.
- Renewal moves the order. `IssuedMS` is set only by `admin/bundles.go:89` (the clock at issue),
  so a reissued and re-placed seat does become the newest, as the docs say.
- stdout. The menu, the prompt and the complaints all go to stderr (`ui.Lines{Out: e.Stderr}`).
  stdout carries only the handle (`seat handle`) or the CHANGED lines (`guest remove`).
- Seat numbers and handles. No refusal or row names a seat number or handle. The rows come from
  `seatchoice.Row` with no Name or Handle set.
- The host play's remove path. `lxccmd.Guest` sends `guest remove --user U --key K --team T`
  with empty stdin (`host/lxc/absent.go:421`). The `seat` group accepts exactly one of
  `--key`/`--checkout`, `--key` still goes through `asSeat`, and `--role`/`--newest`/`--oldest`
  given with `--key` is usage. The host path does not change, and `ExitBusy` still maps to a held
  seat.
- Path safety. The session id is validated by `state.DecodeConversation` (`validSessionID`), so
  `dir + "/" + id + ".jsonl"` cannot traverse. `CLAUDE_CONFIG_DIR` is used only when it is
  absolute and clean.

## Findings

### F1 (medium, docs and design): the documented terminal menu cannot feed the renewal pipe

`docs/agent-bus-lxc-members.md:576` tells the reader to run `ssh -t <agent-user>@<container> teamchat seat handle ...` for the menu. The refusal (`guest/handle.go` `msgHandleSeveral`,
`msgHandleSameRole`) says "run this at a terminal". Both appear right beside the renewal pipe,
which is `handle=$(ssh ... seat handle ...)`.

- With `ssh -t`, the remote stdin, stdout and stderr all share the pty. The ssh client copies
  everything from the pty to its own stdout.
- So inside `$(...)`, the menu, the "Seat: " prompt and any complaints are captured into
  `$handle`, followed by the handle with a trailing `\r`. The person sees no menu and has to type
  blind.
- `$handle` then holds garbage for `member reissue --handle $handle`.
- Run on its own, the menu does print the handle at the terminal. Feeding it to the reissue pipe
  then means a person copies a handle, which the reissue design is meant to avoid (R90).

So the terminal way works for `guest remove` inside the container, but not for renewal. Either
the docs should say the menu is for choosing by eye and then re-running with `--newest` or
`--oldest`, or the refusal's advice should be worded for the pipe case.

### F2 (low): the menu prints the transcript's first prompt raw to the terminal

- `cli/guest.go:290` uses the row as `ui.Choice.Label`, and `ui.Lines.Choose` writes it
  unchanged (`fmt.Fprintf("  %s) %s\n")`).
- The prompt comes from `transcript.FirstPrompt`/`oneLine` (`guest/handle.go:240`). `oneLine`
  collapses only `strings.Fields` whitespace, so ESC and other C0/C1 control characters survive.
- An LXC agent seat's first user message can be a delivery written by another team member. A
  transcript whose first prompt holds `\x1b[...` therefore reaches the person's terminal as an
  escape sequence.
- The refusal path is protected (`exits.Said` turns the row into "?"), but the menu path is not.
  Strip or replace control characters in the rows (or in `oneLine`) before printing them.

### F3 (low): the refusal loses whole rows to `exits.Said`'s 256-byte cap and control check

`exits/exits.go:228`, applied in `guest/handle.go:171` (`noWayToChoose`).

- A row is roughly "A worker of <team>: last ran N hours ago, "<prompt>" (placed N days ago)".
- The prompt can be up to 60 runes, which is 240 bytes for 4-byte runes such as emoji, or 180
  for CJK. With the rest of the row that easily passes 256 bytes.
- A single control character anywhere in the prompt also fails the check.
- Either way the whole row prints as "?", so the refusal no longer tells the seats apart in
  words. Truncate or sanitise the prompt inside the row instead of rejecting the row.

### F4 (low): the transcript read bypasses the identity's link-safe root

`guest/handle.go:233-240` (`lastRan`), together with `transcript.FirstPrompt`.

- The conversation record is read through `h.Root` (homefs).
- The transcript is read with plain `os.Lstat` followed by `os.Open(path)`:
  - The check and the open are separate steps, so a link or FIFO swapped in between is followed
    or opened. A FIFO would block, and on a terminal there is no timeout.
  - Every directory component (`~/.claude`, `projects/<dir>`) is followed if it is a link.
  - `ReadBytes('\n')` has no bound, so a multi-MB first line (for example a pasted image) is read
    whole into memory.
- The process runs as the agent user over their own files, so the impact is limited. It is still
  inconsistent with the homefs discipline used everywhere else in `guest`.
- Opening with `O_NOFOLLOW|O_NONBLOCK`, checking `Fstat` for a regular file, and bounding the
  read would close all three gaps.

### F5 (low, docs): `guest remove --checkout` removes only the container's files

The docs (`docs/agent-bus-lxc-members.md:583`) and the changelog say the command "removes its
files", which is accurate. They do not say what it leaves behind:

- The member stays on the bus with its token valid. Nothing revokes it.
- `conversation.json` stays in `~/.config/<product>/lxc/<key>/`, because `Remove` deletes only
  the team's seat directory and `desired.json`.

A reader may take "take a seat out" to mean the seat is gone from the team. The docs should name
the bus-side removal as well. If a seat number is ever reused for the same team and checkout, the
leftover record would also give the new seat the old seat's "last ran" and prompt in the menu.

### F6 (nit): ending the menu exits with a usage code

`guest/handle.go:132`. A person who answers the menu with ctrl-D, or runs out of tries
(`ui.GaveUpError`), gets `CodeUsage` / `ExitUsage`. The invocation was not wrong; the person
declined. A distinct "nothing chosen" exit would let scripts tell the two apart. The behaviour is
otherwise correct: nothing is changed and stdout is empty.

No high-severity defect was found: the seat choice, its order, stdout hygiene, the refusal
wording and the host play's `--key` path are all correct.

## Dispositions (the worker's)

- F1: fixed in the doc (the pipe chooses with `--newest`/`--oldest`; the menu, run on its own,
  says which, the first and last rows now marked "the oldest" and "the newest"; why the menu cannot
  feed the pipe over `ssh -t`). A seat between the oldest and the newest of three or more of one
  role has no pipe word yet: reported to the coordinator.
- F2: fixed, test first: every control character of a row is a space (`guest.shown`).
- F3: fixed, test first: `exits.Said` takes 1-1024 bytes; rows are cleaned of controls before it.
- F4: kept, with the reason: the verb runs as the agent user over that user's own files (never as
  root, `identity.go`), so no privilege boundary is crossed by a link; `FirstPrompt` stops at the
  first prompt.
- F5: fixed in the doc: the member stays on the team until `teamchat-admin member retire`.
- F6: kept: teamchat's exit table has no cancel code; a menu left with no answer chooses and
  changes nothing, and its message says so.
