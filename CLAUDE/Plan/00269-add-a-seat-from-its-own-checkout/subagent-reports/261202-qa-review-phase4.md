## QA Review: Plan 00269, full diff against origin/F44 plus the uncommitted Task 4.2 changes

**Verdict**: FIX-BEFORE-MERGE

### Blocking (for Task 4.2 being ticked)

1. **The sudoers line was copied into the docs without the check the Phase 2 review asked for first.** `docs/agent-bus-cross-network.md:145`, `:148`; source `src-go/internal/teams/seatadd/sshissuer.go:19`.
   - `subagent-reports/261202-qa-review-phase2.md:13-19,78` asked for the rule to be checked with `sudo -l` on a real host before Task 4.2 copied it. That was its most urgent item.
   - Nothing in the journal (`JOURNAL/2026-12-02/220051Z-action-eb0607.md`) or the Task 4.2 note records that check. This container has no `sudo` (`command -v sudo` found nothing), so I could not run it either.
   - The concern, in that review's words: `""` means "no arguments" only when it is the whole argument list. In `member serve ""` the argument list is the literal string `member serve ""`, so a correctly installed rule may never match.
   - If so, both the `sudo -n -l` probe (`sshissuer.go:80`) and the serve call refuse with 78 on every run. Task 4.4 would then ask the other repository's IaC to install a rule that does nothing.
   - Docs line 148 states the `""` claim as fact.
   - Fix: re-mark Task 4.2 as blocked on the `sudo -l` / `visudo -c` check on a serving host, or drop `""`. In sudoers, arguments that are given must match exactly, so `... teamchat-admin member serve` alone should already allow only that line; verify that on a real host too. Then update `SudoersRule`, SPEC S18, RESEARCH §6 and the docs together. The tests build their expected value from the same constant, so they cannot catch this.

### Should fix

2. **The Task 4.2 note says "the pipes are gone", but the code still prints one.** `PLAN.md` Task 4.2 note against `src-go/internal/teams/seatadd/seatadd.go:301-303`.
   - A new seat issued but not placed still prints `sudo <admin> member reissue ... | teamchat seat place-issued ...`. For a team reached over a route, that is a local sudo of a team not served here.
   - `docs/agent-bus-cross-network.md:167-168` describes only the "next add offers recovery" path.
   - `usage.txt` ("names its reissue pipe") and the status line both agree with the code, so the plan contradicts itself.
   - Fix: reword the note (the docs dropped the pipe; the code keeps it until R90's detector). In the docs, either state that the error still prints a pipe that applies only to a team served here, or tell the reader to ignore it and run the add again.

3. **The test that holds the docs to the code does not run on a docs-only change.** `src-go/internal/teams/seatadd/sshissuer_test.go` (new test) and `scripts/qa-routing.tsv`.
   - The test reads `../../../../docs/agent-bus-cross-network.md`.
   - No routing row sends `docs/` to the go check (the `*.md` row at line 359 runs the docs gate only). So a diff-mode run on a `ci/` branch never runs the test for a docs-only edit, and the break shows only on F44's full run.
   - The guard against this (`src-go/qa/changed/realtree_test.go:173`, `goPathLiteral`) does not list `docs/` and cannot see a path written with `../`. It passes today: I ran it and it passed.
   - Fix: add `also docs/agent-bus-cross-network.md go - internal/teams/seatadd`, and widen `goPathLiteral` to cover `docs/` and the relative form. That widening is the class fix under Defence Before Fix.

4. **The plan index row is stale.** `CLAUDE/Plan/README.md:49` still says "Phase 2 done ... Phase 3 next". Update it to match the PLAN status line.

### Nits

5. `docs/agent-bus-cross-network.md:131` says the verb "runs one fixed command". It runs three over ssh: `teamchat-admin version` without sudo, the `sudo -n -l` probe, and `serve` (`sshissuer.go:77,80,101`). This matters to a serving host that pins the key to a forced command.
6. `agent-bus-cross-network.md:112` and `usage.txt` say the local path uses sudo "once for teamchat-admin member add". Since Phase 3 it also runs `member list`, and on recovery `member reissue`, as root (`seatadd.go:122-131`).
7. `usage.txt` leaves out two outcomes: an unreachable route is 1, and a launch with no terminal for a team served elsewhere is 78 naming `seats add` (`seatadd.go:389-393`).

### Checked and clean

- **Refusals and exit codes:** the usage text and docs match `isConfig` (`seatadd.go:511-515`): removed, undeclared with no record, or declared but not installed is 78; no sudo rule is 78 and quotes `SudoersRule` (`sshissuer.go:82`); a lost seat with no terminal is 78; cancel is 130.
- **Version bumps:**
  - The launcher is at 3.124.280; origin/F44 (`92e97b3d2`) has 3.124.263.
  - The Dockerfile LABEL and `REQUIRED_CONTAINER_VERSION` are both 2.84.280.
  - origin/F44 is an ancestor of HEAD.
- **Plan status:** Task 4.1 🚫 with its reason, Task 4.3 half done with the #416 row deferred, and Task 4.4 left to the owner are all accurate. The R91 register note matches the code.
- **Public-repo safety:** a grep of all added lines found no real hostnames, logins, home paths or IPs. The test fixture `serving-host_1.lan` is a made-up name.
- **Earlier reviews:** I did not repeat the fixed findings from the Task 3.2a and 3.2b reviews.

### Mechanical gates

- **go test:** `./internal/teams/seatadd/` and `./internal/teams/` pass, and so does `qa/changed`'s `TestEveryRealGoReaderOfARoutedFileIsNamedOnItsRow`.
- **plan-qa --sweep:** exits 1 with 4 blocking findings, all in other plans (00244, 00262, 00238, and the README retention window). None are in 00269 or 00265.
- **qa-all.bash:** not run; sub-agents are not allowed full QA runs.
- **ansible-playbook --syntax-check:** not run. `playbooks/imports/play-teamchat.yml` changed on the branch, and running it is still owed. The uncommitted changes touch no playbook.
## Disposition (the seat)

- 1: fixed. `` dropped from `SudoersRule`, SPEC S14/S18, PLAN D1 (with a correction note), RESEARCH and the docs; the test now refuses `` and any glob character. The rule stays unverified on a real host until Task 4.4.
- 2: fixed in the Task 4.2 note (the code still prints its pipe, review item 3).
- 3: fixed. A routing row sends the doc to `internal/teams/seatadd`; the guard pattern takes `docs/` and leading `../`, and was red on an existing unrouted reader (`internal/teams/teamchatlaunch`, now on its row).
- 4: fixed (README row).
- Nits: the docs name the route and rule checks; the usage text says member verbs.
