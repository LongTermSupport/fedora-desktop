## 21:50 · action · —

Tasks 3.2 (the question) and 3.3 (the reissue run), test first.

Red 1 (build): `recover_test.go` and the fakes' list and reissue answers added first;
`go test ./internal/teams/seatadd/` failed to build: `SSHIssuer` had no `List` or `Reissue`.

Red 2 (behaviour): with the seams built (`Issuer` gains `Reissue` and `List`; `SudoIssuer` runs
`member reissue` and `member list` through the same sudo; `SSHIssuer` sends member serve's
`reissue` and `list` requests, checking the route and probing the rule once per issuer) and `Add`
unchanged, ten tests failed: the four over a route counted one more ssh command than ran, the
"bundle beside it" refusal still said "nothing was issued", and every lost-seat test (no list
read, no question asked, no reissue, no 78 headless).

Green: `Add` lists the prefix's seats, classifies them (`lostHere`), and with a lost seat asks
S31's question at a terminal (`chooseLost`: named rows "Recover that seat" / one row per seat told
apart by enrolment and last sign-in, and "Add a new seat"; hidden tags carry the handle) or
refuses 78 headless in S33's words (`LostHeadless`); "Recover" reissues that handle and places
it. A launch's question has the launch's heading. A failure whose stdout holds a bundle says
S28's words (review item 2). `go test ./internal/teams/...` passes, golangci-lint reports 0
issues on `teams` and `teams/seatadd`, coverage of seatadd 96.9%. The go gate was not run (#426,
arm64).

Decisions: a list that fails or is not this checkout's stops the add before anything is issued,
so a seat is never classified from a list that was not read (an older serving host without
member serve's `list` therefore refuses the add until it is updated). Times are shown in UTC and
named as UTC. A last sign-in that is null reads "when it last signed in is not known" (decision
3.1-a, still open). A reissued seat that cannot be placed says S28's words; a new seat issued but
not placed keeps the reissue pipe until R90's detector is red on it (Task 2.5's open item).
