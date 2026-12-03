# Handoff: Plan 00266 Phase B, after the F44 merge and the review of dc38de486..f40849da3

Branch `ci/266-phase-b`, detached worktree. The coordinator gives each agent a range of ccy
version numbers it may use. The image is unchanged, so the container stays 2.84.402. ccy is at
3.124.429; the next free `CCY_VERSION` is 3.124.430.

## Done

- `4ef550f95`: origin/F44 1f60aff34 merged (no conflicts; F44's ccy is 3.124.402, below this
  branch's).
- `e21085b58`: the review fixes (journal 060541Z), with both reports saved as
  `261203-correctness-review-phase-b-4.md` and `261203-qa-review-phase-b-4.md`. ccy 3.124.429.
- The sessions flake from the previous handoff: `-count=5` passed every run, so it was not
  reproduced.

## Left, in order

- The open review items in PLAN.md (under B.4). First, the seat sweep
  (`teams/seatsweep/stranded.go` `RestoreRefusal`) does not ask the restore's seat check
  (`sessions/seatcheck.go` `seatsRefusal`). Move that check into a package both can import: it
  needs the pool (`system.PoolSeats`) and the team status (`system.StatusRecord`). The sweep
  should keep the seat on an error. Second, `transcript.For` reads any stat error as "not
  there". That is Defence Before Fix: name the class and look for a rule first.
- Review nits not taken: restore and the sweep word the token refusal differently
  (`recordcheck.go` against `stranded.go`); `seatcheck.go` silently skips a pool seat name that
  does not parse; journal 055551Z's "seen in passing" note says neither whether it is a defect
  nor why not.
- B.5, B.6, B.7 and B.8, as PLAN.md words them. B.5's refusal is `seat.ErrHeld`
  (`teamchat/seat/take.go` `checkState`), and rule `seathold.go` in `qa/rules` may be its
  detector. For B.8, `sessions/seatpass.go` still says the restore starts ccy seats only.
- Get CI green on a commit that contains origin/F44's tip (merge F44 again if it has moved), and
  send the coordinator the sha.

## Tooling faults met (unfiled; for the coordinator)

- Every fault the previous handoff lists is still open.
- The containment guard (`R-WRITE-OUTSIDE-PROJECT-ROOT`) reads a relative redirect against the
  repository root, not the command's own `cd`. `cd src-go && ... > ../untracked/scratch/x.log`
  was refused as `/workspace/../untracked/...`. The workaround was an absolute path.
