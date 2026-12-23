## QA Review: Plan 00269 decision 4.1-a (c), 3d19f00d0..145c965c5 (ci/269-renew)

**Verdict**: FIX-BEFORE-MERGE

### Blocking / fix before merge

1. **The LXC renewal pipe calls `seat handle` without `--user`, which the verb requires, so the documented fix always fails.** `src-go/internal/teamchat/reissue/reissue.go:51` and `docs/agent-bus-lxc-members.md:561` both give `teamchat seat handle --team <team> --checkout <checkout>`. But the verb table says otherwise:

   - `src-go/internal/teamchat/member/cli/verbs.go:345` declares `userFlag` for `seat handle`.
   - `verbs.go:218` makes `userFlag` `Required: true`.
   - `runSeatHandle` resolves the caller through `identifyOffHost`, which reads `--user` (`member/cli/guest.go:71-76`).
   - `msgSeatHandle` itself says "takes --user U, --team T and --checkout DIR" (`guest.go:210`), and the CLI test calls it with `--user dev` (`guest_test.go:149`).

   The result: the `$(...)` exits with a usage error, and `member reissue` gets `--handle ""`. This text is the only renewal route for an off-host LXC seat, and rotate-ca's help and stderr, the health view and a member's status all print it. Fix: add `--user <agent-user>` to the `seat handle` call in `LXCPipe`, the doc pipe, the fixture (`qa/rules/testdata/.../reissuetext/reissue.go:18`) and `shapes_test.go:26`.

2. **No test checks that the pipe's text runs.** `TestLXCPipeSuppliesTheHandleFromTheContainer` (`reissue_test.go`) pins the string as written, so it locks the bug in. Add a test that parses each `teamchat ...` step of `LXCPipe` against the member CLI's verb table and its required flags. That would have caught item 1. A test already holds `Verb` to the admin table, so the same idea extends to this pipe.

### Should fix

3. **`seats renew` treats `--help` as an unknown option.** `seatadd/renew.go:254-255` refuses `--help` with exit 64. Check whether `seats add` handles it in `app.go` before the dispatch at `app.go:390`; if not, both verbs miss the "--help always works" rule.
4. **The ambiguous case is left to the owner without a tracked item.** `member/guest/handle.go:18` tells a person to "renew each on the homeserver's host", but no handle-free verb exists for that case. PLAN.md:305-307 records it as "Open for the owner" only in prose. It needs a task line or an owner-list entry so it is not lost.

### Nits

5. The `--seat` sentence in `qa/rules/seatnumbertext.go:58` is now one over-long line, unlike its wrapped neighbours.

### Checked and clean

- **Version bumps:** `CCY_VERSION` is 3.124.500 with an updated comment (`claude-yolo:17`), and the Dockerfile LABEL and `REQUIRED_CONTAINER_VERSION` agree at 2.84.500. The changelog entry is present.
- **Register/plan drift:** R90 (REGISTER.md:2275-2283) and PLAN.md Task 4.1 match the code. Both removed allowances are gone: the `reissue.command` row in `seatnumbertext.go` and the LXC doc row in `allowed.tsv`. A journal entry is present.
- **usage.txt:** documents `seats renew` and the changed recovery wording for `seats add`, which matches `notPlaced` (`seatadd.go:188`).
- **Shape rule:** the new quoted-handle class has red cases in `shapes_test.go:24-25` and a clean `$(...)` case.
- **Placement:** `renew` is in `seatadd` and reuses its Issuer, `reissue` and `placeissued.Place`. No new play or binary was added.
- **Stdout:** `seats renew` prints nothing on stdout (RN6), and `seat handle` prints only the handle.
- **Public-repo safety:** only placeholders (`<bus>`, `<agent-user>`, `<container>`, `/srv/thing`, `alpha`). No real names found.
- **Ansible:** no playbook changes.

### Mechanical gates

- `go test` on the changed packages (internal/teams, teamchat reissue/admin/member cli/guest/engine/health view, qa/seattext, qa/rules): all pass. They pass with the bug in place, because the pinned-string test enshrines it (item 2).
- `qa-all.bash` and `plan-qa --sweep`: not run. A sub-agent is not allowed a full-suite run (R-SUBAGENT-FULL-QA), so the coordinator needs to run them.
- `ansible-playbook --syntax-check` and helper tests: not needed, since the diff touches no playbooks or helpers.

Key files:

- `src-go/internal/teamchat/reissue/reissue.go`
- `docs/agent-bus-lxc-members.md`
- `src-go/internal/teamchat/member/cli/verbs.go`
- `src-go/internal/teams/seatadd/renew.go`

## Disposition (worker)

1. Fixed: `--user <agent-user>` added to `seat handle` in `reissue.LXCPipe`, the LXC doc, the
   rule fixture and the shape test.
2. Fixed: `TestTheLXCPipesTeamchatStepsParse` (member/cli) parses each teamchat step of the pipe
   against the verb table; red on the missing `--user`, green after.
3. Not changed: `seats add --help` answers 64 the same way; help is `ccy-teams --help`, which
   names both verbs. Reported to the coordinator.
4. Recorded in PLAN.md Task 4.1 as open for the owner.
5. Left as is.
