# Correctness review: Plan 00269 part (e), `e45e33ce2..90077b9cc`

Scope: correctness only, the one commit "asking for help is help, in every Go command and verb".
The worktree HEAD is `e939f90c6`, a merge of origin/F44 on top of 90077b9cc. Findings are about
90077b9cc unless they say otherwise. Tests run at HEAD, all passing (`go test -p 2 -count=1`):
term, teams, teams/hot, teams/seatsweep, teamchat/admin, teamchat/member/cli, teamchat/loadgen,
containerimages, sessions, watchlist, release, nord, checkoutgate, wsimedia, wsi, metadeploy,
cmd/meta-deploy, cmd/checkout-gate, cmd/pingbus-status-line. The helpcheck build-everything test
was not run, because of the time limit.

## Findings

### 1. vmtest member-ssh: a remote command's own `-h`/`--help` now prints vmtest's usage and exits 0 (medium)

- `src-go/internal/vmtest/app.go:232` (`if term.AsksHelp(args)` after the command lookup), and
  `src-go/internal/vmtest/member.go:470-471`: `member-ssh <name> <command> [more words...]`
  passes `args[2:]` straight through to ssh as more words of the remote command.
- Input: `vmtest member-ssh m1 df -h`, or `... free -h`, `... sudo -h`, or the same through
  `x30-lab.bash`'s `gssh() { vmtest member-ssh "$@"; }`.
- What happens: AsksHelp finds the `-h` that belongs to the remote command. vmtest prints its
  usage on stdout and exits 0. No ssh runs, and nothing reports a failure, so a script that
  captures the output gets the usage text as if the command had worked.
- What should happen: the command runs in the guest. The fix is to answer help only among
  member-ssh's own words, as checkout-gate's `ownWords` does: `--as <user>` and `<name>`, then
  stop, or stop at the first word after the name. Today's callers pass one quoted string, so
  no call site breaks yet. This is the one command I found where a passed-through argv has no
  `--` guard. netpolicy, ccy-teams `internal cc-run`, `launch-args` and `seat-resume`, and
  teamchat `run` all put `--` first, and checkout-gate limits the check to its own words.

### 2. Post-merge (HEAD `e939f90c6`, not in the commit): `seats forget` is routed but missing from HelpVerbs (low)

- `src-go/internal/teams/seatsweep/seatsweep.go:89-91` against `:98-100`. The F44 merge added a
  `forget` route to `Cmd.Run`, but `Verbs()` still lists only sweep, abandon and units. So
  `teams.HelpVerbs()` and the helpcheck test never ask `ccy-teams seats forget --help`.
- What happens at run time is still correct: the top-level `term.AsksHelp(args[1:])` answers
  it with the `seats` entries of the usage list. Only the detector has the gap, and it is the
  very "routed but not listed" gap the class exists to catch.
- Fix: add `forget` to `Verbs()` and its test, and ideally derive `Verbs()` from the dispatch so
  the two cannot drift again.

### 3. Help after a leading option, or after a bad verb, is still refused (low, consistency)

- `container-images --engine podman --help` (`containerimages/prune.go:215-223`): routedVerb
  finds no verb, so the usage goes to stderr and the exit is 64. `ccy-sessions --list --help`
  and `ccy-teams --list --help` give a usage error. `release-plan bogus --help` and
  `ccy-teams bogus --help` are refused as an unknown command.
- This is the same as before the commit, so nothing regressed. But it breaks the rule the commit
  states ("asking for help is never refused"), and the detector does not catch it because it
  only tries `<verb> --help`.

### 4. pingbus-status-line: doc comments attached to the wrong function (nit)

- `src-go/cmd/pingbus-status-line/main.go` around line 70: `help` was inserted between
  `readInput`'s doc comment and `readInput` itself. As a result `help`'s doc starts with
  readInput's text, and `readInput` has no doc. Behaviour is unaffected.

## Areas checked with no finding

- `term.AsksHelp` (stops at `--`, matches only exact `-h`/`--help`) and its test.
- ccy-teams: `topVerbs` matches the old accept list exactly. seatRoutes, internalRoutes and
  checkoutPinRoutes route the same verbs to the same calls as the old switch, including the
  `checkout-pin` usage fallback. Help is answered before `CcyInstalled`. `ownHelp` targets
  (shutdown, restart, wind-down, session) each print to Payload and exit 0 on `--help`.
  `usageOf` and `usageEntries` cover every listed verb (the per-verb test asserts this). The
  new usage lines for `checkout-pin compose-files` and `dockerfile` are correct.
- hot.Verbs matches its routing. seatsweep.Verbs matched its routing at 90077b9cc.
- teamchat-admin: help comes before the class check and before stdin. Removing the `help` flag
  from `rotate-ca` and `restore-drill` is covered by the `helps` table. HelpVerbs is read from
  verbTable.
- teamchat member: help is answered before `--version` and before parsing. `askedHelp` falls
  back to the help of every verb. `run` keeps the CMD after `--`.
- loadgen: the table dispatch is equivalent to the old switch.
- release, sessions, watchlist, nord, reclaim, netpolicy, lightning, freeze, vaultlist: the table
  refactors route exactly as before. Help comes before any lock, read or exec. The removal of
  forget's and retire's own help check is covered by sessions' top-level check, which handles
  `forget -- -h` correctly.
- containerimages: `routedVerb` accepts and rejects the same lines as the old code path, and
  `--engine X` with prune or old-range is still refused.
- checkout-gate (`ownWords` leaves run.bash's own `--help` alone), meta-deploy (help before
  getenv; Stdout and Stderr now wired), git-fetch-age, git-prompt-fetch, tls-trust-check,
  ccy-token-usable, chat-client-info.
- wsi: help now goes to stdout. wsimedia: the new `Stdout` is set in NewEnv, the only
  constructor outside tests.
- The tests exercise what they claim to: no calls, no stdin read, no files written, exit 0,
  usage on stdout, both `-h` and `--help`, with and without ccy installed.

## Dispositions (worker)

1. Fixed test first: vmtest answers help only among a verb's own words (`ownWords`); for
   `member-ssh` they end at the member name, so `member-ssh m5 df -h` runs `df -h`
   (`TestE1MemberSSHRemoteHelpIsTheCommands`, red: no ssh run).
2. Fixed test first: seatsweep's `Verbs()` lists `forget`; its test now holds every form the
   usage names to be listed (red: "the usage names forget").
3. Fixed test first: `ccy-teams --list|-l|--graph --help` and `container-images --engine podman
   --help` print the usage and exit 0 (`TestBoardFlagsAnswerHelp`, `TestEveryVerbAnswersHelp`);
   the container-images case `--help x` pinned as a usage error is now help, as AsksHelp reads it.
4. Not changed: the misplaced doc comment is in `cmd/pingbus-status-line`, an input of the ccy
   image; moving a comment there would force another container version and image rebuild for no
   behaviour. Left for the next change to that file.
