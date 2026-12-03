No report file was written. My role can't create files: Write isn't available to me and writing through Bash is forbidden, so `CLAUDE/Plan/00269-add-a-seat-from-its-own-checkout/subagent-reports/261202-qa-review-phase2.md` does not exist. The full report is below for you to save there.

## QA Review: Plan 00269 Phases 1–2 (`origin/F44...f1586474f`, 9 commits, focus on Tasks 2.4–2.6)

**Verdict**: FIX-BEFORE-MERGE

### Blocking
No finding meets the BLOCK bar: nothing here breaks other users, loses data, leaks private information or breaks a HARD RULE. Finding 1 does stop the feature from ever working, so treat it as the first fix.

### Should fix

1. **The sudoers rule probably never matches the command the verb runs** (`src-go/internal/teams/seatadd/sshissuer.go:18`, SPEC S14 and S18, PLAN D1).
   - The rule is `... NOPASSWD: /usr/local/sbin/teamchat-admin member serve ""`.
   - In sudoers, `""` means "no arguments" only when it is the whole argument list. Here the argument list is the literal string `member serve ""`.
   - sudo compares that string with the arguments actually given, `member serve`, so it would never match. The `sudo -n -l` probe at `sshissuer.go:60` would then exit non-zero on every host that installed the rule exactly, and every run would end in `ErrNoSudoRule` (78) while quoting the same line back.
   - The right line is `... NOPASSWD: /usr/local/sbin/teamchat-admin member serve`. Arguments without wildcards must already match exactly, so no further arguments are allowed.
   - **Not proven here:** this container has no `sudo` or `visudo` and no sudoers man page (`command -v sudo visudo` printed nothing). The point rests on sudoers semantics, not on a run.
   - `RESEARCH.md` §6 (line 136) cites no source for the `""` form. `TestSudoersRuleIsTheServeArgv` (`sshissuer_test.go:202`) builds its expected value from the same pieces plus a literal `""`, so it cannot catch this.
   - Fix: check the line with `sudo -l` on a real host before Task 4.2 copies it into the docs and Task 4.4 asks the other repository's IaC to install it.

2. **"Nothing was issued" can be false, and the credential is then thrown away** (`sshissuer.go:79`, `seatadd.go:118`; the test pins the false wording at `sshissuer_test.go:164-176`).
   - In `memberWork` (`admin/verbs.go:405-428`), a status-refresh failure after the child issued is joined into the error, and the document is still printed with its `bundle`.
   - `memberVerb` then exits non-zero. SSHIssuer clears stdout and reports "nothing was issued: member serve on <route> failed".
   - The seat is enrolled on the serving host with a credential no machine holds. The owner is told the opposite, and S28's "issued but not placed" path never runs, because `Issue` returned an error before `Add` reaches placement.
   - The test feeds exactly this case (a partial answer with a bundle, "status refresh failed") and asserts the message.
   - Fix: when the failed stdout holds `"bundle"`, return a typed "issued, not delivered" error that `Add` reports under S28's wording, not "nothing was issued".
   - SudoIssuer already had this at `seatadd.go:118`, inherited from F44 (`git show origin/F44:` line 106). SSHIssuer copied it, so fix it as a class.

3. **The issued-not-placed recovery names the wrong machine for a route team** (`seatadd.go:239-240`).
   - The message tells the owner to run `sudo /usr/local/sbin/teamchat-admin member reissue ... | teamchat seat place-issued` on the laptop.
   - Since Task 2.5 the seat may have come from the serving host over `served_by`. On the laptop that team has no homeserver, so the command fails.
   - The pipe itself staying is settled (R90). What is new is that it is now wrong on the path these commits added.
   - Fix: when the issuer was SSHIssuer, give S28's words ("run `ccy-teams seats add A` again") instead of the local pipe.

4. **The play silently skips a misdeclared `served_by` entry** (`playbooks/imports/play-teamchat.yml:118`, `:144`).
   - `tc_teams` drops every entry that has `served_by` defined before anything validates it. `tc_lxc_declaration` (line 144) is built from `tc_teams`.
   - So the Go strict reader, which line 772 says "judges the declaration", never sees served entries in the play.
   - An entry like `{team: x, port: …, served_by: y}`, or `served_by: ""`, installs nothing and is not refused. Only `ccy-teams` refuses it later (S9).
   - That is skip-and-continue on bad input. Fix: assert in the play's existing `assert` that served entries hold only `team`, `state` and a non-empty `served_by`, or hand the full `tc_declared_teams` to the Go reader's validation.

5. **The plan has drifted from the code.**
   - `PLAN.md:3` says "Phase 2: Tasks 2.1 to 2.3 done, 2.4 next", but 2.4, 2.5 and 2.6 are all ticked.
   - "Delivery & Milestones" stops at Task 2.3: there are no lines for 2.4–2.6.
   - The `CLAUDE/Plan/README.md` row still reads "In Progress (Phase 1: the spec, …)".

6. **CI has not run on the head commit.** `gh run list --branch ci/269-seat-add` shows green runs only for `5c00b18bf` (Task 2.1) and `f48c97cf6`. The play change (Task 2.2) and all of Tasks 2.3–2.6 have no CI verdict yet.

### Nits
- S35 and S34 are not met yet. The notes still name the seat number: "Seat 1@alpha is in this checkout's pool" and "Launch it here: ccy --teams 1@alpha" (`seatadd.go:246`, `:457`). S35's wording is "The seat is in this checkout; start it with: ccy --teams A". If R90's detector is meant to hold this, say so in PLAN.md.
- SSHIssuer opens three separate ssh connections (`version`, the probe, `serve`) without `BatchMode`. Without an agent, the owner can be asked for a passphrase or host key three times. That is allowed, but D1's "no password is asked" reads more strongly than the code delivers.
- `lts-agentic-ccy#61` appears for the first time in this repo (0 hits on `origin/F44`). It is a public sibling repo (`gh repo view` reports `PUBLIC`), so it is not a leak. It does differ from the plan's "the other repository" wording, including in a Go test comment at `system_test.go`.

### Checked and clean
- **Secrets in argv:** the ssh argv is exactly S13's and never uses `-t`. The request goes on `Cmd.Stdin` and holds no secret. With a nil `Stdin`, `execx.Run` passes nil to the child, so the probes don't read the terminal. The answer is cleared by `defer clear(doc)` in `Add` and on SSHIssuer's failure paths.
- **Route validation:** `declare.ValidRoute` refuses a value starting with `-` (`declare.go:277-285`), so no ssh option can be injected.
- **`Adder.Add` routing (S8, S11, S36):** here goes to SudoIssuer, a route to SSHIssuer, and undeclared to `ErrNotHere`. Removed and declared-not-installed teams get `ErrTeamGone` (78). A missing sudo rule is 78 and an unreachable route is 1. Tests cover each case.
- **NewSeat (S37, S38):** it asks only for a route team, with "Fetch a seat" and "Cancel"; leaving or cancelling gives 130. Headless gives 78 naming `ccy-teams seats add`. A team served here is not asked.
- **`system.Life.Where` and `Resolve`'s `Served`:** both tested; the wiring is asserted in `teams/seatadd_test.go`.
- **`member serve`:** takes no arguments and one strict request of at most 4 KiB; only podman or host types; credential always `password`; refuses everything else before doing any work.
- **Version bump:** `CCY_VERSION` is 3.124.201, above `origin/F44` (3.124.93) and `origin/v2-smoke` (3.124.171), with changelog entries for .200 and .201. No container bump is needed: `go list -deps` shows none of the image's three binaries import the changed packages, and `image-source-paths` lists none of them.
- **Host run:** `meta-deploy.list` already queues `play-claude-yolo.yml` and `play-teamchat.yml`.
- **Placement:** no new playbook; the edit is in the play that owns `teamchat_teams`.

### Mechanical gates
- **`qa-all.bash`:** not run. Sub-agents are barred from full QA (R-SUBAGENT-FULL-QA), and CI has not run on this head.
- **`go test -count=1`** on `teams/seatadd`, `teams/system`, `teams`, `teamchat/admin`, `teamchat/declare` and `teamchat/apply`: all pass. **`go vet`** over the same packages: exit 0.
- **`plan-qa --sweep`:** the worktree's own daemon binary is missing (exit 127). Using `/workspace`'s binary gave 3 block findings, none in 00269. That sweep may have judged the main checkout, not the worktree.
- **`ansible-playbook --syntax-check playbooks/imports/play-teamchat.yml`:** could not run in the worktree (the vault password file is missing), so it is unverified until CI runs.
- **`qa-helper-tests`, extension compat, ESLint:** not triggered; the diff has no `helpers/` or `extensions/` changes.

Relevant files:
- `/workspace/untracked/wt269/src-go/internal/teams/seatadd/sshissuer.go`
- `/workspace/untracked/wt269/src-go/internal/teams/seatadd/seatadd.go`
- `/workspace/untracked/wt269/src-go/internal/teamchat/admin/verbs.go`
- `/workspace/untracked/wt269/playbooks/imports/play-teamchat.yml`
- `/workspace/untracked/wt269/CLAUDE/Plan/00269-add-a-seat-from-its-own-checkout/PLAN.md`

**Summary of blocking findings:** none meet the BLOCK bar, so the verdict is FIX-BEFORE-MERGE. The most urgent fix is the sudoers line `... teamchat-admin member serve ""` (`sshissuer.go:18`): the `""` probably makes it never match `member serve`, so even a correctly installed rule would get 78 on every run. It needs a `sudo -l` check on a real host, because this container has no sudo. Next most urgent: a failure after issue gets reported as "nothing was issued" and the credential is discarded (`sshissuer.go:79`, pinned by its test).