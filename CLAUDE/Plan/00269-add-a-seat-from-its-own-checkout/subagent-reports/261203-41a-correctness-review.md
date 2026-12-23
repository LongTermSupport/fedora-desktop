# Correctness review: 1f60aff34..e62f84f98 (Plan 00269 decision 4.1-a)

Scope: correctness only. Tests run: `go test -p 2 ./internal/teams/hot/ ./internal/teamchat/reissue/ ./internal/teamchat/admin/` at e62f84f98, all pass.

## Findings

### 1. A second `remove --park` after a successful park fails, and its message says to run it again (loop) — important

`src-go/internal/teams/hot/teamchat.go:347-377` (`parkLeftV2`), `src-go/internal/teams/teamchatlaunch/hotseats.go:316-333` (`Left`).

`Left` returns the last `released` farewell of the team. Nothing clears or marks that farewell once the member is parked, so for a session out of the team `--park` re-parks the same handle every time it is run. `teamchat-admin member park` is not idempotent: `apply/member.go:69` takes a member to park only from `MemberEnrolled`, so a parked member is a state refusal. Result: `remove <s> <team> --park` run after a park that succeeded (the plain case of someone re-running the command, or a park that succeeded on the admin side but whose sudo Capture reported an error) exits failure and `parkV2` (teamchat.go:333-334) says "is removed from <team> but not parked: run ccy-teams session remove ... --park again to park it." Running that again fails the same way forever. The docs (agent-bus.md, hot.go help) promise "the same command again finishes it". Fix: treat a parked-state refusal as done ("already parked"), or record the park against the farewell. No test covers a re-run after success.

### 2. After a relaunch the way on is lost silently — important

`teamchat.go:353-354` (`case !found: return x.removeV2(...)`), `teamchatlaunch/launch.go:200-204` (`firstGeneration` writes `Farewell: []`).

A launch writes generation 1 of desired.json with no farewells. A session whose park failed (the message tells the person to re-run `--park`) and that is relaunched before they do has no `released` farewell for the team, so `--park` prints only "Nothing to do: <s> is not in <team>." and exits 0. The member stays enrolled with a live token, and nothing says so. The old code at least said the member may still be unparked. The same happens when the left seat is no longer in the pool (`hotseats.go:336-338`). The "found=false" outcome cannot tell "never left a seat" from "the record of what it left is gone". At minimum the not-found case under `--park` should not claim there is nothing to do, or the failed park should be recorded somewhere a relaunch does not reset.

### 3. The "last left" seat may since have been used by another session — moderate

`hotseats.go:321-332`, `teamchat.go:355-358`.

The refusal only covers a seat another session holds now. If session A left seat X (plain remove), B took X and later released it, then `A remove --park` finds A's farewell for X, `heldBy == ""`, and parks X's member: the member B used last (and the seat B or any later launch is likely to take again from the pool). The docs say it refuses "one another session now holds", but the hazard (parking a member another session depends on) also applies to one another session held after A left. A check of the seat's last holder (or the farewell's time against the seat's later take) is needed for "the seat it left" to mean A's seat.

### 4. An incomplete holding counts as free — low

`hotseats.go:627-631`: only `held.Complete` holdings set `heldBy`. A seat with a `held/` but no readable held.json (a take in progress, or a broken record a release quarantines) reads as free, so `parkLeftV2` parks a member another session may be taking right now. It would be safer to refuse on an incomplete holding of that seat ("held, owner unknown").

### 5. Test gaps in parkLeftV2 — low (tests do not exercise all claims)

`src-go/internal/teams/hot/v2role_test.go:452-530`.

- No test for the `Members.Ready` failure in `parkLeftV2` (teamchat.go:364-367: "nothing was changed"), nor for the `Release` failure branch (teamchat.go:369-373), whose message is the second `parkAgain` text and is not checked by `noHandleToType`.
- No test runs `--park` after a successful park (finding 1), nor after a relaunch (finding 2).
- `TestAV2ParkAfterAPlainRemoveParksTheSeatItLeft` sets `v2.released = nil` and never reads it (dead line). `TestAV2ParkOfASessionThatLeftNoSeatOfTheTeamDoesNothing` passes trivially because the fake has no farewell for `beta`; it does not check the not-found branch against a reset farewell list.
- The fake `Left` (teamchat_test.go:121-133) builds the handle from the farewell's seat part with no pool or kind check, so the hot tests cannot catch a `Left` that finds the wrong pool seat; only `hotseats_test.go` covers that, with one seat of one kind (no test with two pool seats sharing a seat part of different kinds, which `leftInPool`'s kind filter exists for).

### 6. Text checks — no defect found

- `parkAgain` (teamchat.go:288-290) and `v2ParkNoAdmin` name no handle or seat; the old `parkCommand` and its allowance are gone; the hot tests assert no `--handle`/`member park` in output.
- `rotate.go` help and next steps still print `member reissue --team ... --handle <handle>`. This is intended by decision 4.1-a and now comes from the one allowed function `reissue.command`. `reissue.Command`/`Usage` text is unchanged byte for byte (reissue_test.go pins it).
- The seat-text rule's widened trees and the `reissue.command` allowance agree with GoProjectRules.md; the fixtures carry `want` lines in both new trees.
- `parkAgain` text "run ccy-teams session remove <s> <team> --park again" reads ambiguously (`--park again` could be read as an argument `again`), but this is wording, not correctness.

## Ordering checks that hold

- `parkLeftV2` reads `Left`, refuses a seat another session holds, confirms, checks `Members.Ready`, then releases (only when the session itself holds it) and parks: nothing changes before sudo is ready, and the release is of the session's own holding (`Release` filters by `seat.HeldBy(..., h.session)`).
- `removeParkV2`'s `removed.left && code != OK` path now points at a re-run that does release-then-park via `parkLeftV2`, since `Leave` wrote the released farewell before the failed release.

## Disposition (the worker)

1. Fixed: a finished park marks the farewell parked (`HotSeats.Parked`); `Left` names released
   farewells only, so the same command again says "Nothing to park"
   (`TestAV2ParkAgainAfterAParkThatFinishedParksNothing`, `TestLeftIsTheSeatTheSessionLeftAndWhoHoldsItNow`).
2. Kept, said: a launch writes no farewells, so a park left unfinished across a relaunch is not
   found; the "Nothing to park" line now says "since it was launched" instead of claiming nothing
   is owed. Persisting farewells across launches is a change to the launch's desired.json, not
   made here.
3. Kept, said in `parkLeftV2`'s doc: a seat another session took and released meanwhile is the
   same member, free in the pool; parking it is what was asked.
4. Kept: an incomplete holding is a take in progress or a leftover the next take clears, as
   `system.PoolState` judges it.
5. Fixed in part: `TestAV2ParkAgainThatCannotProceedParksNothing` covers sudo not ready and a
   failed release on the re-run; a seat the pool no longer has is now an error
   (`TestLeftOfASeatThePoolNoLongerHasFails`).
