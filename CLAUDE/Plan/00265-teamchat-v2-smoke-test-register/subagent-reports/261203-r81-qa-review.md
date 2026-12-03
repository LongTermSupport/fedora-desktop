STOPPING BECAUSE: the review is finished. I did not write the report file. My rules for this review forbid any change to the repository (no Write, no shell redirection), so `/workspace/untracked/wtsmoke/CLAUDE/Plan/00265-teamchat-v2-smoke-test-register/subagent-reports/261203-r81-qa-review.md` does not exist. The full report is below; please save it there.

## QA Review — 8bdd4ac7f..173cd84c8 (R81 `history --since/--until/--shape`, R87 design)

**Verdict**: FIX-BEFORE-MERGE (the flags are documented in the wrong skill, the window record does not show what it left out, and a design doc still describes the old `history`). Nothing blocks.

### Should fix
1. **The coordinator-only flags are documented in the member skill, which has a size cap. The coordinator skill, which has no cap, does not mention them.**
   - `src-go/internal/teamchat/member/kit/skill.txt:87-90` and its plugin copy describe `--since` and `--shape`.
   - The member skill is held to 8,192 bytes (`kit/text_test.go:27`, `maxSkill`) because every member loads it. To make room, text every worker uses was cut: "a wait is noted on stderr after a second", and "the verbs and flags" became "the verbs".
   - `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/coordinator/SKILL.md` (24,568 bytes, not under `maxSkill`) never mentions `history`.
   - The member skill now sits at 8,190 bytes, which R87 says blocks its own kit line.
   - Fix: move the window/shape line into the coordinator skill and restore the trimmed text.
2. **The window read does not say what it left out.**
   - In `teamsync/history_window.go`, `itemsOf` silently drops events that do not read as their sender's. `records.Window.Items` is only `len(given)`.
   - The changelog and commit message both claim "every message in the window".
   - No test puts a dropped event inside a window.
   - Fix: add events-read and events-left-out counts to the `window` record, so its coverage is stated as a number. Add a test with one dropped event.
3. **The design doc's `history` row is stale.**
   - `CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-v2-B-member.md:383` still says "what this member received and sent… newest first" and has no `--since`, `--until` or `--shape`. Its record examples have no `shape` or `window`.
   - The register's correction (REGISTER R81) fixes the wrong premise but leaves this line, which is the likely source of it.
   - Fix: update that row.

### Nits
4. **Paging can stall.** If more than `--limit` items share one millisecond, `next_since_ms` comes back equal to `--since` every time, so the next page never moves on (`window()`, `next := items[len(given)].ts`). This case is not tested.
5. **The plan points at a branch that will be deleted.** PLAN.md item 16 and the R81 entry in REGISTER.md say "built on ci/265-medium". `ci/` branches are deleted after the move, so cite commit 809201399 or the protected line instead.
6. **One R87 citation names the wrong function.** The "not shown" text comes from `ccSessions` (`internal/sessions/routes.go:200-208`), not `checkProjects`.
7. **Two phrasings got worse to fit the cap:** "bodiless" and "a record a line". Item 1 would fix both.
8. **Tooling fault to log (dogfood rule).** `.claude/hooks-daemon/bin/` is missing in the worktree, so the documented `"$REPO"/.claude/hooks-daemon/bin/hooks-daemon` exits 127 there.

### Checked and clean
- **Version bumps:** `CCY_VERSION` is 3.124.454 with an updated comment. The Dockerfile LABEL and `REQUIRED_CONTAINER_VERSION` agree at 2.84.454. A matching changelog entry is at the top.
- **Skill copies:** `skill.txt` and the plugin `SKILL.md` are byte-identical (`cmp`), at 8,190 bytes.
- **Tests:** they run the real `History` path on the fake homeserver. They cover reads across page boundaries, paging by `next_since_ms`, an empty window, the bound refusal, the worker refusal, and `--shape` with no body (the encoded output is searched for the text).
- **R87:** design only. The code it cites exists: `deliverSignal` (`routes.go:366`), `sidecarProjects` (`:122`), `announce` (`membership.go:115`), `SendMembership` (`deliver.go:415`). The journal entries match the commits.
- **Public-repo safety:** the added lines and commit messages contain no install-specific data.
- **`docs/`:** it does not document teamchat verbs one by one, so the changelog entry is enough there.
- **Not verified:** the numeric exit 64 for the "past the bound" refusal. The code uses `CodeUsage` (`"usage"`), and I did not check which number that maps to.

### Mechanical gates
- `go test` on the six changed member packages (teamsync, kit, cli, client, engine, records): all pass.
- `plan-qa --sweep`: exit 1. Both blocking findings are outside this range (Plans 00244 and 00238); there are none for 00265.
- `qa-all.bash`: not run, because sub-agents are not allowed a full-suite run (R-SUBAGENT-FULL-QA). The coordinator still owes this run.
- `--syntax-check`, helper tests, extension gates: not triggered, since the range touches no playbooks, helpers or extensions.