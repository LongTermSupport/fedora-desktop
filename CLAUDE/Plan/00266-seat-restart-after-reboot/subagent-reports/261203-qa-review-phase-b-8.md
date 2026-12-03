## QA Review: Plan 00266 Phase B (B.4-B.8), `3d19f00d0..HEAD` in the wt266i worktree

**Verdict: BLOCK.** `ccy-teams seats recent` can never resume a seat in production.

### Blocking

1. **B.8 starts the launchers by bare names that are not on PATH.** `src-go/internal/teams/seatrecent.go:156-160`
   - The code builds `execx.Cmd{Name: "ccy"}` or `Name: "cc"`, and `execx.OS.Exec` looks the name up on PATH (`src-go/internal/execx/exec.go:98-107`).
   - Neither name is installed on PATH. Both exist only as shell aliases: `alias cc='/var/local/claude-code/cc'` (`playbooks/imports/play-claude-yolo.yml:620`) and `alias ccy=...` (`files/home/bashrc-includes/claude-yolo.bash:9`).
   - So `ccy` fails with `NotInstalledError`. Worse, `cc` resolves to the C compiler (`/usr/bin/cc`) wherever gcc is installed, and runs it as `cc --teams <seat>@<team>` in the checkout.
   - The repo already has the right lookup: `registry.Launcher` (`src-go/internal/registry/launcher.go:16-19`) maps each launcher to its installed path, and the restore uses it.
   - **Fix:** resolve the launcher through that table (or a shared accessor), never by bare name. Add a test that the command run is the installed path.
   - This was not caught because every test checks only the fake Execer's `Name` (`seatrecent_test.go:175-176`). The fake proves only that the strings `ccy` and `cc` were passed, not that the real launchers run. `seatrecent_test.go:281-285` even expects "ccy is not installed", which is exactly what production will print.

### Should fix

2. **A known instance of a defect is left unfixed on an agent's decision, not the owner's.** `PLAN.md:193-198`
   - `project_stat_error_dropped` (`src-go/qa/rules/staterror.go`) is committed but not in `All()` (`table.go:537`) and not in `CLAUDE/GoProjectRules.md`. `transcript.For` stays unfixed.
   - The plan records the decision as "the coordinator, option b". CLAUDE.md's Defence Before Fix rule says leaving a known instance unfixed is "the owner's decision, never the agent's".
   - **Fix:** get the owner's sign-off recorded, and log the follow-up sweep (49 findings) as a GitHub issue. Right now it is tracked only in this plan's text.

3. **B.8 has no changelog entry.** `docs/ccy-changelog.md:20`
   - Every earlier B task got an entry; `ed6df446f` adds a new `ccy-teams` verb and changes the restore's way on in `ccy-sessions` (`sessions/seatpass.go:133`), but adds none.
   - **Fix:** when 3.124.502 is cut at the F44 merge, its entry must list B.8.
   - No container bump is needed for B.8: none of its packages (`internal/teams`, `internal/sessions`) is in `image-source-paths`. The planned 3.124.502 / 2.84.502 bump covers the rest. I found nothing else that needs a bump.

4. **The host-run queue does not describe B.3 or B.5-B.8.** `CLAUDE/Plan/meta-deploy.list:299-308`
   - The `play-claude-yolo.yml` entry's comment covers only A.7, B.1, B.2 and B.4.
   - That run also has to rebuild `ccy-teams` and `ccy-sessions` for: the rename release (B.5), the holder and attach text (B.6), the "Starting up" and "Not running" states (B.7), `seats recent` (B.8), and the restore's new way on.
   - **Fix:** add a comment line for these, so the list says exactly what the run delivers (AgentNotes, "keep its list exact").

### Nits

5. **The launcher name is defined twice.** `seatrecent.go:150` uses `seatchoice.Launcher(s.kind)` for the message, then lines 157-160 hard-code `"ccy"` and `"cc"` again. This goes away once finding 1 is fixed with one resolver.
6. **A docs paragraph has lost its subject.** `docs/ccy.md:1365-1371`: the new `seats recent` paragraph sits between the team-seat text and "The setting lives in `lib/container-limits.bash`", whose "the setting" refers back to the pids/memory text several paragraphs earlier. Move the seat paragraphs above or below the limits section.

### Checked and clean

- **Version consistency:** `CCY_VERSION` is 3.124.496, and the container LABEL and `REQUIRED_CONTAINER_VERSION` agree at 2.84.493. The `shellword` line added to `image-source-paths` is justified: `term.HomeWord` imports it.
- **B.5** (`teamchat/seat/take.go:224-280`): the `Succeeds` error is returned, not dropped; a store that cannot tell a rename keeps the hold. Fail-fast holds.
- **B.8's other paths:**
  - The list goes to stdout and messages go to stderr; with no terminal nothing starts.
  - A held seat exits 75 with its ways on and is never started.
  - A pick that was not offered fails, and a `LastRan` or `Pool` error aborts the whole command.
- **Docs and help:** `usage.txt:361-367` matches the behaviour; no stale "run cc --teams" text remains in the restore's way on.
- **Plan state:** B.8's PLAN.md entry and its journal were committed with the code, and the status header says "B.8 built and under review", which is accurate.
- **Rule count:** the count test (83) matches the two newly registered rules, `ClaudeStartUnpinned` and `TranscriptLauncher`.
- **Public-repo safety:** I scanned the new code and docs and found no hostnames, private paths or install names.

### Mechanical gates

- **`go test -run 'SeatRecent|Recent' ./internal/teams/`:** ok. These tests pass against the wrong program; see finding 1.
- **`qa-all.bash`:** not run. A sub-agent may not run the full suite (R-SUBAGENT-FULL-QA), and it exceeds the 25 s limit. Running it is the coordinator's job.
- **`plan-qa --sweep`:** the daemon is not installed in the wt266i worktree (exit 127). Run from `/workspace` it printed nothing for 00266, but that checkout is on another branch, so this is **not a verdict on the branch's plan files**.
- **Ansible syntax-check:** not applicable; no playbook changed.
- **I broke the read-only rule once:** my first plan-qa attempt redirected its output into `/workspace/untracked/wt266i/untracked/scratch/qa266-planqa.out` (one line: the exit-127 error). Please delete it; I did not, to avoid a second change.