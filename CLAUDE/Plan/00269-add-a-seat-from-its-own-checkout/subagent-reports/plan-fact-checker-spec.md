# Fact check: SPEC-seat-add.md, PLAN.md, RESEARCH.md (Plan 00269)

Judged against the current tree only. Claims about what the plan will build are not judged;
only the existing-code claims inside them are.

## REFUTED

1. SPEC S24 cites CV3 for the failure document `{"v":1,"changed":[...],"error":{...}}`. CV3
   (SPEC-n2d.md:121) gives only the success document `{"v":1,"changed":[...]}`. Root's document
   builder (`admin/verbs.go:372-389`) has no `error` member. CC5/CC6 (SPEC-n2a.md:82-95) say the
   child's error object is exactly `class` and `message`. S24 widens both, so the sentence should
   say it amends CC5/CC6/CV3 and mark it **Departure** (minor).

No other claim about existing code was refuted.

## VERIFIED (file:line)

- seatadd: `Verb`/`ErrNotHere`/`Request`/`Issuer`/`SudoIssuer`/`Adder.Add`/`Adder.NewSeat`/`freeHandle`
  (`teams/seatadd/seatadd.go:46,49,52,79,91,131,191,255`). `NewSeat(team, memberType)` takes no
  human text (`:205`). The argv matches S17's `member add` flags (`:99-102`).
- Usage errors give 64 with the usage line and "See ccy-teams --help" (`:302`). ErrNotHere and
  ErrTeamGone give 78 (`:303`). Other failures give 1. A stderr write failure fails the run at its
  end (`:327`).
- Today's refusal prints a `member add ... | teamchat seat place-issued` pipe (`:147-149`). The
  issued-not-placed error prints `member reissue --handle` (`:175`). The first note prints the seat
  number and handle (`:163`). A race is reported as member add's words (no retry).
- `RepoName` and `DefaultSite="local"` (`guestfacts.go:33,340`). No hostname is read (`site.go`).
- `system.Life` has four answers and a fifth is plausible (`lifecycle.go:25-36`). `ErrTeamGone`
  and `NotDeclared` return nil, so "keeps today's answer" holds (`:70-72`). `Declared` has three values.
- `paths.ParseTeamID` (`ids.go:102`), `proto.ParsePrefix`/`ParseHandle`/`Prefix.Numbered`
  (`ids.go:120,161,172`), `proto.ProbeHandle`/`IsProbe` (`ids.go:146,151`),
  `paths.AdminBinaryPath=/usr/local/sbin/teamchat-admin` (`paths.go:63`).
- Exit codes: 64, 78, 130 (`term/term.go:26-30`). 69/70/75 (`admin/run.go:23-25`). So 70 is a refusal.
- `ClassRoot` verbs add/return/park/retire/reissue/set (`admin/run.go:158`). `version` is `ClassAny`
  (`:176`). No `member serve`, `member list`, `--seat next` or `--avoid` exists yet (they are planned).
  Flags: `memberFlags` (`verbs.go:130`). The seat flag is a number (`verbs.go:299`). Duplicate flags
  are refused (`:325`).
- apply MO3 refusals (`apply/member.go:300-331`): enrolled, parked/lost, retired, and "default" for
  claimed. The return/reissue/park/retire/set state refusals and "not a member" exist. All use
  `refusedf`, no typed refusal yet. `fromStates` (`:65-70`).
- Child error classes are failed/refused/retired/unreachable/config (`admin/child.go:304-314`).
  `state` does not exist yet.
- `stdinread.PipedGiveUp` (`stdinread.go:33`). `project_child_exit` and `project_stdin_seam` are in
  `CLAUDE/GoProjectRules.md:80,92`.
- `placeissued.Place(ctx, Deps, io.Reader)` takes the allocation lock (`place.go:82,110`). `seatcheckouts`
  lists checkouts holding seats. `flow.Here` (`teams/flow/kit.go:56`). `declare` keys
  `team, state, port, networks, humans, coordinator` (`declare.go:44-47`); `StatePresent/Absent`.
  `HostVarsTeams`/`HostVarsSite` (`seatadd/site.go`). `HostVarsTeams` returns Absent or Present only.
- Spec refs: MO3 (SPEC-n2d.md:56), MO4 incl. "no `--seat next`" (`:65-71`), n2d-D3 (`:153`),
  CC5/CC6 (SPEC-n2a.md:82,88), CV3 (SPEC-n2d.md:121), n3b-D2 (SPEC-n3.md:1207, which says `lxc apply`
  never uses `--seat next`).
- Docs: "A member on another machine" (`docs/agent-bus-cross-network.md:123`): password `sudo -S -p ''`,
  never `ssh -t`, no NOPASSWD, "the play installs none" (`:129-149`). `tc_admin_link`
  (`play-teamchat.yml:102,559`). `play-teamchat.yml` has no sudoers task. `joinOf`
  (`host/lxc/apply.go:1163`). `src-go/qa/privatenames` and `localhost.yml.dist` exist.
- RESEARCH line cites `seatadd.go:94-109,165-170,147-149,175,191-217` and `apply/member.go:319`: correct.

## Notes

- n2d-D3/D15 and SPEC-n2d.md:81 still mention `--seat next` as if live. S20's Departure covers MO4
  only; the plan should amend D3, D15 and D21 too.
- Not checkable here: sudo behaviour (`sudo -n -l` exit codes), ssh exit 255 semantics.
