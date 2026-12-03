# Handoff: Plan 00266 Phase B, after the B.5-B.7 review fixes

Branch `ci/266-phase-b`, detached worktree. The branch is at ccy 3.124.496, container 2.84.493,
green in CI at eee748d10 (containing F44 3d19f00d0). F44 has since moved to 4bc89fc78 (ccy
3.124.501 / 2.84.501), and Plan 00265 lands on F44 next: the coordinator names the F44 tip to
merge before the next green run. That merge sets ccy and container inside 3.124.502 to 3.124.509
/ 2.84.502 to 2.84.509 (the coordinator's range), keeping every changelog entry from both sides,
and regenerates `image-source-paths` if the hook asks.

## Done

- `5c0ef1c29`: the correctness review of 781325d5f..bc60ad1b0 acted on (journal
  `JOURNAL/2026-12-03/065558Z-action-fdaa7b.md`): finding 1 (`sessionname.Predates`, N8: a rename
  needs an earlier name), findings 2, 3 and 5 (seatchoice S11, `boottime.ReadMS`, the chooser's
  and the launch's `BootMS`), and CI's two project-rule findings on seatchoice
  (`project_seat_number_text`, `project_homeabbrev`; `term.HomeWord`). Findings 4 and 6 left
  (see the journal). PLAN.md records the stat-error decision (b).

- `2e8cecde5`: origin/F44 3d19f00d0 merged (Plan 00269's 3.124.492 landed there; both changelog
  entries kept, F44's marked). The project rules (`TestAllIsValid` still 83) and vet over the
  changed packages pass after the merge.

- CI on 4673b4f17 (before these): every job green but `QA (diff, go)`, whose only findings were
  the two project rules fixed in 5c0ef1c29; the askpass suite fix is proven.

- CI on d33441070: every job green but `QA (diff, go)`, one test: `cmd/cc-claude`
  `TestRunDispatchesThroughTheApp` ran Task A.7's claude-config check in this repository's own
  checkout (it ran because `internal/term` changed). Fixed in 70b853b58 (its own temporary
  checkout and state directory); journal `073427Z-finding-95ec84.md`.

## Left, in order

- CI on the pushed tip (this handoff's commit): watch it (at most once a minute); green means
  send the coordinator the sha at once.
- Task B.8, test first: a recent-seats command (`ccy-teams seats recent` fits beside
  `seats conversation` in `internal/teams/app.go`'s `subSeats` dispatch) that lists this
  checkout's pool seats of both kinds that last ran here, newest first, in words
  (`seatchoice.Row`; last ran and first prompt from `conversation.SeatRan` / the chooser's
  `Teamchat.LastRan`), lets the person pick one (`ui.Picker` with a heading, rule 15), and
  resumes it with its own launcher (`seatchoice.Launcher(kind)`: `ccy` for a podman seat, `cc`
  for a host one) as `<launcher> --teams <seat>@<team>` run in the checkout, whose plain launch
  resumes the seat's recorded conversation (`internal seat-resume`). A held seat is not offered
  for a resume; it shows its re-attach or restore (S11). The command must not print a seat to
  type (`project_seat_number_text`). `sessions/seatpass.go:133` still says the restore starts
  ccy seats only: B.8's command is the way on to name there for a host seat.
- Then the reviews over f08302e80..HEAD: a general-purpose correctness review given only the
  diff, and the qa-reviewer; fix; save both reports here; CI green; sha to the coordinator.

## Tooling faults met (unfiled; for the coordinator)

- The lint-on-edit hook runs golangci-lint and go vet only; it never runs the project rules
  (`qa/driver` as go vet's tool), so two findings reached CI. Local run:
  `go build -o <scratch>/driver ./driver` in `src-go/qa`, then
  `go vet -vettool=<scratch>/driver <packages>` in `src-go`.
- `mkplan.bash --journal` names its categories only after refusing one; its usage text could
  list them.
