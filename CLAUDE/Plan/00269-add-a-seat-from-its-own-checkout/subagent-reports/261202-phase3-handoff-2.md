# Plan 00269 Phase 3 handoff (fifth seat, after Task 3.1)

The worktree is `untracked/wt269`, detached at the tip of `ci/269-seat-add`. Task 3.1 is done
(`teamchat-admin member list`, `admin/memberlist.go`, reading the roster file as root, owner-
checked, as `restore` and `team seal` do; `member serve`'s `list` runs it, and `serve` now
judges the carry gate on the verb it runs). Its review is `261202-qa-review-task31.md`; its
findings 1-3 are fixed in the same commit. This seat stops at its context budget before writing
Task 3.2. CCY_VERSION was not touched by Task 3.1 (no file under
`files/var/local/claude-yolo/` changed).

## Open decision 3.1-a (in PLAN.md)

`member list` answers `enrolled_ms` from the roster's `since_ms` (enrolled handles only) and
`last_login_ms` as null. The last sign-in needs the account's devices' `last_seen_ts`, which only
the `teamchat-ctl` child reaches (it holds the admin token); `health/view/view.go`'s watch
already fetches each enrolled or parked member's devices. Two ways to carry it to root, both
widening the child's answer, left for the owner:

1. an optional field on the view's member answer (encode in `answerops.go`, decode, and the
   status record's `members` too, since it shares `status.Member` and its validation in
   `status/status.go`);
2. a new child op (`member.list`) answering just this, with its own `answerFits` shape.

Task 3.2 must word a null as "not known", never "never signed in" (SPEC S29 now says so).

## Task 3.2: what the survey found

- **Asking the list.** Over a route: a new `SSHIssuer` method sending
  `{"v":1,"op":"list","team":T,"prefix":P}` to the same argv (`sshServeArgv`) after the same route
  check and rule probe; the answer holds no secret, so it can be decoded freely. Here: `SudoIssuer`
  runs `teamchat-admin member list --team T --prefix P` through `Sudo.Capture`. Put both behind an
  interface beside `Issuer` (e.g. `Lister`), chosen by `Adder.issuer`'s same switch.
- **Classification (S30).** "In this checkout's pool": `system.PoolSeats(store, key, team)`
  (`teams/system/system.go:170`). "In another checkout's pool on this machine": the v2 pools are
  `store.PoolCheckout(k)` for every checkout key under `store.Pool()` (`teamchat/paths/paths.go:709- 738`); a seat a running session holds has moved to `store.SessionSeat(n, t)`, so the sessions
  dir must be read too, or a seat in use reads as lost. `teams/seatcheckouts` lists v1 checkouts
  (`.claude/ccy/pingbus/seats/`), not the v2 store; check before relying on it. Only `enrolled`
  handles in none of these are lost here.
- **The question (S31).** `Adder.Pick` (as `askFetch` uses, `seatadd.go:315`) with `flow.Here`
  crumbs for `seats add` and `flow.LaunchTeam` for a launch; rows "Recover that seat" and "Add a
  new seat", one recover row per lost seat told apart by its times (null today: decision 3.1-a).
  Headless with a lost seat: 78 with S33's words; with none, add as now.
- **Review items in the same task.** (2) `SudoIssuer.Issue` and `SSHIssuer.Issue` prefix every
  failure "nothing was issued", but `memberVerb` prints the issued document and fails when the
  status refresh fails after the issue (`admin/verbs.go:196-205`), so a failure whose stdout holds
  a `"bundle"` was issued: say so (S28), never "nothing was issued". (3) The issued-not-placed
  error (`seatadd.go:239`) prints a local `sudo ... member reissue` pipe even for a route team;
  S28's words replace it, and R90's detector (Plan 00265 Task 4.2) must be red on it first (PLAN.md
  Task 2.5's open note).
- **Task 3.3** then sends `{"v":1,"op":"reissue","team":T,"handle":H}` the same way and places it
  (`Place`, which quarantines an old pool record).

## Tool faults met (for the coordinator to log)

- The brief said to write journal bodies under `/workspace/untracked/scratch/`; the
  `subagent_worktree_write_guard` refuses a Write there from a worktree seat ("another checkout").
  The body went to the worktree's own `untracked/scratch/`, which `mkplan.bash --journal` accepted.
- `qa-changed.bash` waits on another worktree's QA run through the shared QA lock; expected, but
  it made a small diff's run wait several minutes.
