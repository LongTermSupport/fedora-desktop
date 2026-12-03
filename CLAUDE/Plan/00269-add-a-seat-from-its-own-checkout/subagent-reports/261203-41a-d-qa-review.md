## QA Review: 4bc89fc78..01f1db6d6 (Plan 00269 decision 4.1-a part (d))

**Verdict**: FIX-BEFORE-MERGE

### Blocking

None.

### Should fix

1. **The new same-role refusal and the new docs paragraph point to a step nobody can carry out.** See `src-go/internal/teamchat/member/guest/handle.go:21` (`msgHandleSameRole`) and `docs/agent-bus-lxc-members.md:569`. Both say "remove the extra one with `teamchat guest remove`". But that verb only takes `--key K` (`member/cli/verbs.go:358`, `keyFlag` at `:220`). For an LXC seat, the key is `sha256(team, checkout, seat number)` cut to 16 hex characters (`paths/lxc.go:100-108`). Nothing prints that key, and `seat handle` deliberately names no seat. So the only way to follow the instruction is to know the seat number, which is what R90 forbids. `msgHandleSeveral` at `:19` already had this problem; this diff adds a second message and a doc line with it. Fix: provide a way to remove a seat chosen by role (for example `guest remove --checkout DIR --role R`, keeping the same-role ambiguity refusal). Until then, the refusals should not tell a person to do something they cannot do.
2. **The allowed roles are described three different ways.** The checker accepts coordinator, worker or probe (`member/cli/verbs.go:143`), and so do `msgHandleRole` (`handle.go:22`) and the journal. But the verb's Does text (`verbs.go:346`), `msgHandleSeveral`, the docs (`agent-bus-lxc-members.md:566`), the changelog and the PLAN.md note all say "coordinator or worker". Either list probe everywhere or reject it.

### Nits

- `member/cli/guest.go:200-203`: `if !chosen { role = "" }` does nothing, because `inv.Flag` already returns "" when the flag is absent. Use `role, _ := inv.Flag("role")`.
- The Task 4.1 note added to `PLAN.md` has one unwrapped line of about 170 characters ("`seat handle --role coordinator|worker` chooses …"). The rest of the file wraps at about 100.
- `reissue_test.go` `TestLXCPipeFailsFast`: the FAIL_REISSUE case checks only the exit code. It does not check that `place-lxc` got no bundle.

### Checked and clean

- **Version bumps:** `CCY_VERSION` is 3.124.530 with an updated comment; the Dockerfile LABEL and `REQUIRED_CONTAINER_VERSION` are both 2.84.530. The changelog heading matches. The base (origin/F44 = 4bc89fc78) was on 3.124.501 / 2.84.501.
- **Tests exercise the production code:**
  - `TestLXCPipeFailsFast` runs the real `LXCPipe()` string in bash with ssh faked.
  - `TestAnEmptyHandleIsRefusedBeforeTheChild` goes through the real verb parser, covers all four verbs, and checks that the child is never called.
  - `TestHandleOffHostChoosesByRole` writes real roster caches and checks that refusals name roles, never handles (`!Contains "thing."`).
- **Handle check:** `handleArg` uses `proto.ParseHandle` and requires `String()` to give back the same text (`proto/ids.go:120-128`). Only the CLI path (`flagArg`) is affected; the internal callers (`lxc.go`, `drillrig.go`) build their arguments directly.
- **R90:** the new pipe and the docs never ask anyone to type a handle. The pipe shape was added to the seattext fixture (`shapes_test.go:27`) and to the rules testdata. Every role refusal names roles as counts ("a coordinator, 2 workers"). The only R90 gap is should-fix 1.
- **Old pipe text:** the only places still showing the old `--handle "$(ssh …)"` form are the rules-fixture "bad" case, the seattext fixture, and a historical handoff file. No live docs or Go code use it.
- **Plan and docs drift:** the Task 4.1 note, journal entry 075450Z, the handoff (which records the open `--help` class and why no analyzer can detect it), the docs section and the Does text all match the code apart from should-fix 2.
- **Public-repo safety:** the only names are placeholders (`example-org`, `@alice`, `/srv/thing`, `<agent-user>`). No real hosts, users or paths.
- **Placement:** the role choice lives in `guest/handle.go` beside `HandleOffHost`, and the empty-handle check sits at the shared flag parser. Both are in the right owners.

### Mechanical gates

- qa-all / qa-changed: not run, because sub-agents may not.
- Targeted `go test`: all passed on 01f1db6d6. This covered `teamchat/admin`, `member/...`, `reissue` and, in the `qa` module, `seattext` and `rules`.
- plan-qa --sweep: **not established.** In the worktree the binary is missing (exit 127: `.claude/hooks-daemon/bin/hooks-daemon` does not exist under `untracked/wt269`). Run from `/workspace` it exits 1, but that checkout is on a different branch and its output had no 00269 lines. The coordinator should run it on this branch. Separately, the daemon binary missing in the worktree is a tooling fault to log.
- syntax-check: not needed, since no playbooks changed.
- I wrote one scratch file while probing: `/workspace/untracked/scratch/planqa-269.txt`. It holds only the exit-127 error and can be deleted.

## Disposition (worker)

- Should-fix 1 (`guest remove` needs a key nobody is shown): the advice is gone from every
  refusal and the doc; the same-role case now says nothing yet names one seat without a number,
  and stays open in PLAN Task 4.1 for the coordinator.
- Should-fix 2 (role lists): `--role` takes coordinator or worker only (checker, refusal, Does
  text, doc, changelog agree); a roster's probe role is still counted in the words.
- Nits: the `chosen` guard stays (a bare `_` for the flag's given-bool is denied by the
  error-hiding hook, which reads it as a discarded error: a hook false positive, reported);
  the failed-reissue case now checks nothing was placed; the PLAN line is reflowed by the
  formatter.
- plan-qa sweep and the worktree's missing daemon binary: reported to the coordinator.
