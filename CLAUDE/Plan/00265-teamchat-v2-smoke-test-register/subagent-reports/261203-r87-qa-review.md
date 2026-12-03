## QA Review: Plan 00265 range 8d5be11bb..15b5867c3 (merge 1c7c4ed25, R87 8f47eb447, handoff 15b5867c3)

**Verdict**: FIX-BEFORE-MERGE

I could not save the report to `subagent-reports/261203-r87-qa-review.md`: Write is withheld from me and Bash writes are forbidden. It is returned here in full, so the caller needs to save it.

**Summary:** The version bumps are right and the code path is sound. Five things need fixing first: two commits are on no remote, `docs/ccy.md` still says the opposite of R87, PLAN.md still says "Not built", the countdown reports 0 warned on a seats-only machine, and the failure and seats-only branches have no tests.

### Blocking
None.

### Should fix
1. **8f47eb447 and 15b5867c3 are not pushed.** `git ls-remote` puts `ci/265-medium` at 1c7c4ed25, and `git branch -r --contains 15b5867c3` returns nothing. The R87 work exists only in this worktree. Push `ci/265-medium`.

2. **`docs/ccy.md:640-645` is stale.** It says "**A `cc` session is never shown the warning.** … Every warning names each `cc` session on stderr as one it is not shown in". After R87, a cc session that holds a team seat is "told by teamchat" (`seatsignal.go:101-102`), and only a cc session with no seat stays "not shown". Rewrite the paragraph. It should also say that the seat's project is still signalled through its hooks daemon, so a seat can be warned twice (the handoff raises this itself).

3. **PLAN.md is out of step with the register.** `PLAN.md:192-195` (item 21) still says "Designed … Not built". REGISTER R87 now says "Built on ci/265-medium; the host step is open". Update item 21 to "built, host step owed".

4. **The countdown under-reports who was warned.** `routes.go:374-376` returns 0 when only host seats are live. `reboot.go:158` then prints "Rebooting in N minute(s); 0 project(s) warned." after it has just printed "told cc-x … by teamchat". In a mixed run the count also leaves out seats. Count the seat entries in `reached`, or name them in that line. The handoff notes the gap, but nothing fixes it.

5. **The tests skip the failure and seats-only paths.** I ran `go test -coverprofile ./internal/sessions/`. These blocks show 0 hits:
   - The case with only host seats and no ccy project (`routes.go:367-376`). This is the normal state of a machine that runs only cc.
   - The seat-write failure on a warning, which should abort (`seatsignal.go:126-132`).
   - A withdrawal that carries on after a failure (`seatsignal.go:136`).
   - The "not shown … could not be read" branch (`seatsignal.go:99-100`).
   - Every error return in `seatSignalFile` and `readBounded`.

   `tellHostSeats` is at 68.4%. Both new tests also put the seats in a project that has a working CLI, so neither drives the seats-only path. No test covers `reboot --in N` (`rebootSteps`/`secondWarning`) with a seat, and `scripts/test-ccy-sessions-reboot.bash` was not changed.

6. **A warning can be lost silently when the link restarts.** In `keeper/seats.go:302-309`, `signalTold` is set when the signal is handed to the link, not when it is delivered. In `link/opsignal.go:434`, the owed signal lives only in the link's memory. If the link restarts before the socket or a prompt takes the signal, it is gone and the keeper will not send it again. Either re-tell it when a link becomes ready, or record this as a known gap in REGISTER R87. Right now only the handoff mentions it.

### Nits
- When a seat's `desired.json` cannot be read, `ccSessions` lists the session as "not shown" with the cause and carries on (`seatsignal.go:98-100`). That matches how cc sessions were treated before. But the doc comment on `checkProjects` (`routes.go:209-213`) says every reason a session cannot be signalled is found first. A seat whose membership cannot be read arguably counts, and should be refused there.

### Checked and clean
- **Version and changelog:**
  - 3.124.511 / 2.84.511: the LABEL and `REQUIRED_CONTAINER_VERSION` agree, the changelog entry is present, and the comment is updated.
  - Merge 1c7c4ed25 sits above F44's 3.124.491 / 2.84.491, keeps both sides' changelog entries, and adds a 510 entry on top.
  - origin/F44 has not moved past b1edc954c.
- **Path contract:** the writer uses `Store.OperatorSignalFile(session)`. The host keeper is launched with `--desired store.Control(name)` (`teamchatlaunch/ccrun.go:295`) and reads `Layout.OperatorSignalFile()`, which is the same file. Both sides build the store from `StateHome` + `SeatStore`.
- **Kinds and bounds:** `going-down` is resolved before the write (`notify.go:96`). The 7-day cap matches `maxMinutes`. Wire, state and proto tests use the same grammar.
- **Skill:** the kit `skill.txt` and the deployed teamchat `SKILL.md` changed together.
- **Naming:** clear (OperatorSignal, `seatsignal.go`, `tellHostSeats`).
- **Public-repo safety:** no new names, hosts or secrets in the code, journal, register or handoff. The `/workspace/untracked/wtsmoke` path follows existing practice (14 plan files already use it).
- **meta-deploy.list:** already queues `play-claude-yolo.yml` and `play-teamchat.yml`.

### Mechanical gates
- **qa-all.bash:** not run, as you asked.
- **plan-qa --sweep:** no findings for 00265. The 2 block findings are in 00244 and 00238, which predate this range and are outside it.
- **syntax-check:** no playbooks changed.
- **Targeted:** `go test ./internal/sessions/` passes, 92.5% coverage.