## 11:56 · decision · — — Owner approves the five --help test exclusions (Q15)

Owner decision, 3 Dec, on Q15 "May the --help is safe test leave out five commands that hand their words to another program?" (part (e): cc-claude and ccy-start-claude, whose words are claude's; git-prompt-git, git's; claude-yolo, held by its own F8 test; ccc, turned off, issue #452). Options were 1 (recommended) approve, 2 refuse.

Owner's answer, verbatim: "1 is fine, also lets ensure that "binaries not intended for humans" are moved to the \_ccy etc prefix"

Recorded: the five exclusions are approved; GoProjectRules.md's "Asking for help is not help" entry states them as an accepted limit (with the two side notes: the sandbox-only write check, and `--` before a literal `-h` operand), and the helpcheck test's table doc says each notOurs entry is owner-approved and a new one needs approval.

To be planned: the second half, moving the commands not meant for a person to a `_ccy`-style prefix. The lead is planning it; nothing is built here.
