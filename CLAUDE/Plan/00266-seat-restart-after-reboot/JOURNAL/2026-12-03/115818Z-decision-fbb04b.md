## 11:58 · decision · —

Task A.7 extended by the owner's decision of 3 Dec, question Q10. The owner's answer, verbatim: "1 is fine - though we do need to make sure we have a clear and human friendly escape hatch here".

Option 1 was: extend the claude-config approval to the hook programs the settings run from inside the checkout, the rule, agent, command and skill files and sub-folder CLAUDE.md files claude loads later, the status-line command the status line re-runs, and the wsi-claude-process helper that starts claude -p on the host.

Built (checkoutpin A6-A8):

- A7: every word with a slash of a command or args value in the settings files and .mcp.json, $CLAUDE_PROJECT_DIR read as the checkout, that names a path in it, is pinned (present or not). This covers the hooks, the status line's command file and MCP servers.
- A8: every file under .claude/hooks, rules, agents, commands and skills, and every CLAUDE.md and CLAUDE.local.md in a sub-folder with its imports. The walk skips .git and nested checkouts (a folder holding .git), records an unreadable folder as such, and is bounded. On this repository's main checkout: 160 files, 1.7 s.
- A6, the escape hatch: a refusal lists the changed, new or removed files, each with what it is (a hook program, a skill, a CLAUDE.md in a sub-folder...), and the one command, ccy-teams approve claude-config <checkout>; it prints no content and no digest. The first time it counts the files by kind. The approval lists every changed file, asks whether to show the changed lines, then asks [y/N] and records only a yes.
- wsi-claude-process starts claude through /var/local/claude-code/cc-claude, from ~/.config/speech-to-text.

Decision recorded by the seat, for the lead to confirm: no one-off "start anyway". It would run exactly the unread files an approval would, with nothing recorded, so it is the approval minus the look and the record; a cc flag would be replayed by restore, and an environment variable outlives the one start.

Not covered (recorded as the owner question in PLAN.md): what the programs run in turn (the hooks daemon's own code under .claude/hooks-daemon/, 154 MB in its own checkout), a file changed while claude runs (claude and both status lines read again; the pin is judged at the start), CLAUDE.md files inside nested checkouts, and imports above the checkout.

Defence Before Fix: class "host program starts claude past the approval of the files it loads". The Go rule project_claude_start_unpinned could not see bash; new semgrep rule host-claude-unpinned in .semgrep/bash-conventions.yml (qa-patterns gate), red on exactly files/home/.local/bin/wsi-claude-process:144 at origin/F44 effd39184, green over 611 files after the fix, its fixture cases passing.

Test first: the checkoutpin and ccclaude tests were seen red for the stated reasons (each new kind of file not covered, the refusal still printing the diff), then green; the speech-to-text suite was red on 13 of 14 tests (the stub cc-claude not run) and green after.
