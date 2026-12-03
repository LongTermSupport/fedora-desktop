## 12:20 · decision · —

Decision 3.1-a built: the owner's decision as the coordinator read it, recorded in PLAN.md.

Design, after three rounds with the coordinator:

1. A custom profile field was ruled out. Anyone can read it, and Tuwunel support is not verified.
2. A member-written `teamchat.active` state event in main was ruled out. It would open a type in
   main's power levels, loosen I3, which every seat enforces, and need a lock-step rollout.
3. Chosen: presence. Every link sync already sets its member online (HC-A1), and the homeserver
   keeps `last_active_ago` up to date. `team.view` reads it through the client API
   (`LastActiveAgo`, M54a) for each enrolled member and dates it with the view's clock
   (`apply.Deps.Now`). It is carried as `last_active_ms` on status.json's member row, which is
   optional on the child's wire, and `member list` reads that row. The field was renamed from
   last_login_ms. S31 now says "no record yet" for a null.

Red then green for each step: the matrix client's LastActiveAgo (red: undefined method, then
not found on fakehs), the fakehs model (red: no last_active_ago), status.Member (red: undefined
field), the view (red: Input.Now undefined), the team.view wire (red: the field dropped on
encode), member list (red: last_login_ms on the wire, and a broken record not refused), and seatadd
(red: undefined field).

This is not a defect, so Defence Before Fix does not apply. Tooling fault met: the lint-on-edit
hook reports "parallel golangci-lint is running" as a lint FAILURE, which blocks the edit while
another agent's lint holds golangci-lint's lock. A lock wait is not a finding.

Open: the Tuwunel check (`presenceCycle`, tag tuwunel) has not been run here because no binary is
available.
