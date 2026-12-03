## 10:21 · finding · T4.1 — (A)+(B) reviews: the menu cannot feed the pipe; ui width zero

Task 4.1 (A)+(B) reviews, both saved in subagent-reports with dispositions.

- Both reviews: over `ssh -t` the menu and the handle share one terminal, so the menu cannot feed
  the renewal pipe's `$(...)`. The doc now says the pipe chooses with `--newest`/`--oldest`, and
  the menu, run on its own, marks the oldest and the newest so it says which word to give. Open
  for the coordinator: with three or more seats of one role, a middle one has no pipe word.
- Rows are cleaned of control characters (a transcript prompt may hold an escape); `exits.Said`
  takes up to 1024 bytes. The member stays on the team after `guest remove`: the doc says to
  retire it on the homeserver host.
- Defect class found while fixing (Defence Before Fix): a `ui.Lines` with `Width` unset, which
  its doc calls no limit, wrapped its heading to two cells. Detector: a ui test, red on the
  two-cell heading ("te\\nam\\nch..."). Behaviour, not a code shape, so no go/analysis rule can see
  it; the one heading call in `Lines.askWith` is the only path, so the fix there covers every
  caller that leaves it unset (`ccy-teams`, the ccy build lock, `histclean`, teamchat).
- Tooling: the write-outside-project hook judged `../untracked/...` from `/workspace` rather
  than the command's own `cd`; reported to the coordinator, as this seat files no upstream
  hooks-daemon issue.
