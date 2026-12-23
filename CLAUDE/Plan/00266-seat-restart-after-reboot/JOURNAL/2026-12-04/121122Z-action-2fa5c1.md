## 12:11 · action · — — Stat sweep merged with F44 90f24cd44

The stat sweep (ci/266-stat-sweep-2, 18db3d352) merged with F44 90f24cd44.

Conflicts, each kept both sides: `qa/rules/table.go` (F44 dropped `ClaudeStartUnpinned` and added
`MessagesLoop`; the sweep's `StatErrorDropped` stays: 85 rules, as `rules_test.go` counts);
`sessions/restore.go` (F44 removed the claude-config refusal and the `io` import; the sweep's
`directory-unreadable` and `io/fs` stay); `qa/hookhandlers` (F44's `Open` field beside the sweep's
`IsDir` returning an error); the catalogue rows and sections of `GoProjectRules.md` (both); the
plan status; the ccy changelog (a 3.124.651 entry, F44's entries, then the sweep's 3.124.581). F44
deleted no file the sweep changed.

The catalogue had 83 rows for F44's 84 rules: `project_secret_scrollback` had a section and no
row. The row is added, so the 85 registered rules have 85 rows; `project_error_folded_to_absence`
stays a section only, unregistered by the owner question above.

After the merge every registered rule finds nothing in either module. Class 2, run alone, found the
`keeper/seats.go` pair and one new instance in F44's `qa/plandrift`: a failed `rev-parse` of
origin/HEAD's target said as "does not exist". Red first (`TestAFailedResolveOfTheDefaultIsNotAbsence`),
then the message says git could not resolve it, with the cause.
