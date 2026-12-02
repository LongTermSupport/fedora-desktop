## 22:07 · decision · —

D1's sudoers rule ended in `""`. In sudoers `""` means "no arguments" only when it is a Cmnd's
whole argument list; after `member serve` it is compared as text and matches nothing, so even a
correctly installed rule would leave every add over the route refused 78. The rule is now
`... NOPASSWD: /usr/local/sbin/teamchat-admin member serve`: with no wildcard sudo matches the
arguments whole, so `member serve` and nothing more. `SudoersRule`, SPEC S14 and S18, PLAN D1,
RESEARCH section 6 and the docs changed together; `TestSudoersRuleIsTheServeArgv` now refuses
`""` and any glob character (red on the old constant). Not run on a real host: no sudo in the
container; Task 4.4 checks it with `sudo -n -l` on the serving host.

The qa-changed routing guard (`goPathLiteral`) did not see `docs/` or a `../`-relative path. Widened,
it was red on an existing reader no row named (`internal/teams/teamchatlaunch` reads
`cc-teams-settings.json`), now on its row; a new row sends `docs/agent-bus-cross-network.md` to
`internal/teams/seatadd`.
