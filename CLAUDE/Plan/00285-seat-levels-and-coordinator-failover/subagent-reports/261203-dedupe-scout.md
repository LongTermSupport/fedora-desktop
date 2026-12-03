# Dedupe scout report (hooks-daemon-plan-dedupe-scout)

Saved by the plan's author from the scout's reply; run before the plan folder was scaffolded.
The scout checked 185 live plans (186 with this one, the number the scaffolder printed) and
grepped 77 archived plans under `Completed/`. `Cancelled/` was not searched.

## Candidates it named

| Plan  | Status      | Overlap                                                                                                                                                   | Relationship as the scout put it |
| ----- | ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------- |
| 00207 | Not Started | A role set with written contracts (coordinator, worker, reviewer, outside collaborator, deployer) and a management room. No levels, failover or presence. | superset (partial)               |
| 00211 | In Progress | Its R5 requires the side rooms' power levels and join rules read back from the server: the questions-room power-level subject.                            | same deliverable (power levels)  |
| 00196 | In Progress | The coordinator seat, at most one per team. Written against v1, which Plan 00282 removes.                                                                 | subset                           |
| 00225 | Not Started | A second single-holder role on v2 (the liaison) with its own hand-off from the coordinator.                                                               | subset                           |
| 00283 | In Progress | The same cross-machine reach problem: a command on one machine cannot type into another's session.                                                        | same defect                      |
| 00282 | In Progress | Decision D4: who approves a v2 team's coordinator change. No per-member verb exists today.                                                                | same defect                      |

Plans that constrain presence detection without being candidates: 00266 (seat lock and keeper
liveness), 00203 (keeper; roles in the record), 00251 (presence status message), 00217 (team
colours in the status line).

Prior art in completed plans: 00281 (the coordinator skill).

Nothing in the live tree names a second in command, a standby or a deputy seat.

## The scout's reading, and what was done with it

The scout suggested merging this work into Plan 00207, as one reading and not a verdict. The
plan stays separate, as the team's coordinator briefed a new plan: DESIGN.md section 8.9 gives
the reason and Phase 3 places 00207's and 00225's roles so no role is defined twice.
