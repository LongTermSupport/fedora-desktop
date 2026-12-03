## 08:44 · action · —

Part (e), the --help class by Defence Before Fix. Class: asking for help is not help (a command or
verb given --help exits non-zero, prints its usage only to stderr or not at all, or takes --help as
an operand and acts). No go/analysis rule can express it: it is behaviour along a call path, so the
detector is a test, internal/helpcheck, which builds every command under cmd/ and runs it and each
verb of its package's HelpVerbs() with --help in a sandbox (empty HOME, PATH with no program, no
stdin), wanting exit 0, the usage on stdout naming the command or verb, and nothing written. A
cmd/ directory missing from its table fails it.

Red on the base tree (e45e33ce2): 104 runs failed across 21 commands, among them ccy-teams rename,
apply, choose-seat and system acting on --help, vmtest fetch and watchlist run rows taking it as an
operand, container-images before asking the engine, teamchat and teamchat-admin exiting 64 (admin
78, its caller check ran first), wsi and wsi-lower-media-volume printing the usage to stderr. The
check that the usage names its command was added after that run (pingbus-status-line printed a
status line and passed the first form). Each package's own table test was seen red for the stated
reason before its fix; reports in subagent-reports/261203-ccy-teams-help-verbs.md,
261203-askshelp-teamchat.md, 261203-help-verbs-six-commands.md and
261203-help-remaining-commands.md. Fix: term.AsksHelp answered by each dispatcher before any parser
or precondition. Green: helpcheck passes; go test, go vet with the project rules and golangci-lint
pass on every changed package. Not held, with the reason in the test: cc-claude, ccy-start-claude,
git-prompt-git (their arguments are another program's), claude-yolo (its own F8 test), ccc (turned
off, issue #452).

The open case (two LXC seats of one team and role in one checkout) is designed in PLAN.md, not
built: choice (A) a chooser in the launch chooser's words or (B) words of order, for the
coordinator.
