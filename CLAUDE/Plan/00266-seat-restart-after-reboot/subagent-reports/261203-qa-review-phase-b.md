## QA Review: Plan 00266 A.7 + Phase B (f08302e80..9013eee28, worktree wt266b)

**Verdict**: FIX-BEFORE-MERGE

### Should fix
1. **The new restore reasons are missing from the restore docs.** `/workspace/untracked/wt266b/docs/ccy.md:562-564` lists the `NOT-STARTED <reason>` words (`no-conversation` … `start-failed`). It does not list `checkout-refused`, `token-not-a-name` or `claude-config-unapproved`, which this branch adds (`src-go/internal/sessions/restore.go:570-574`). Only the changelog names them. Add the three words there, with one line each on what fixes it.

2. **The sweep only frees a seat when `StartPlan` refuses the record, not when a restore would.** This is the partial-population defect. `src-go/internal/teams/app.go:+662-679` wires `Refusal` to `conversation.StartPlan` only. `planRestore` refuses more than that: `directory-gone`, the new `checkout-refused` and `token-not-a-name` (`restore.go:582`), `launcher-unknown`, and `judgeRestore`'s launch, compose, token and network refusals. A record refused for any of those keeps its seat for ever, which is the exact problem B.4 exists to fix ("a record that cannot restore stops holding its seat"). Journal 052254Z explains why `claude-config-unapproved` is left out, and that is defensible. It does not say why B.2's new refusals, added the same session, are left out too. Either have the judge ask `planRestore` minus the claude-config case, or record the gap in the plan as a decision.

3. **The production wiring of the sweep is untested.** Every `seatsweep` test swaps `Stranded` for a fake judge whose `Record` always returns `Prefix: "cc"` (`stranded_test.go:29-31`, `seatsweep_test.go:78`). The real `teams/app.go` closure (`boottime.Read(boottime.Kernel)`, `reg.Get`, `StartPlan`) runs in no test. Add one `teams`-level test that drives `seats sweep` through `Wire`/`newSweep` with a real registry record that `StartPlan` refuses.

4. **`ccy-teams seats conversation <team>` still reads seat records as ccy only.** `--set` now follows the records' launcher (`seatconversation.go` set → `SeatsLauncher`). The read path does not: `seatconversation.go:52` calls `conversation.ForSeats`, which is ccy-only (`seats.go:60`). So for a cc seat it fails with `other-launcher`, and line 54 then appends `conversation.WaysOn(list)`. `WaysOn` hardcodes `membership.Launch("ccy", …)` (`seatrecord.go:327`), so the advice says "Repair: ccy --teams … --resume" right after a message saying a ccy start never resumes a cc conversation. These are the same class as `project_transcript_launcher` (a launcher named by a constant), but in a shape the rule does not cover, and the Defence Before Fix sweep did not catch them. `teams/seatresume.go:183` is a third such site, but it is on the ccy path, so it is probably correct. Make the read path use `SeatsLauncher`/`forSeatsOf`, and give `WaysOn` the launcher.

5. **PLAN.md status header is stale.** `PLAN.md:3` still says "A.7 (#445, decided 1 Dec) is next; Phase B is cleared to build". A.7, B.1 and B.4 are ticked and B.2 is half done (`PLAN.md:71, 141-151, 161-176`).

6. **The meta-deploy.list entry only describes A.7.** The comment added at `CLAUDE/Plan/meta-deploy.list:299-302` covers A.7 alone. The same `play-claude-yolo.yml` run also ships the B.1, B.2 and B.4 behaviour that changes the host:
   - the per-minute sweep now releases seats;
   - restore refuses `checkout-refused` and `token-not-a-name`;
   - cc seat records are written at cc's end.

   AgentNotes says to keep the list exact, so add these.

### Nits
- **The checkout test accepts any `.git` at or above the directory.** `recordcheck.go:433-444` treats a `.git` name of any type, found anywhere upward, as "a git work tree". So any directory under a HOME that is itself a git repo (a dotfiles repo) passes. The test only covers HOME itself (`recordcheck_test.go:483,489`). If that is intended, say so in the doc comment.
- **`LaunchFile`'s path branch is now unreachable from restore.** `sessions/tokens.go:33-38` still says "a value with a slash is that file", but `recordRefusal` now refuses such a token before `tokenRefusal` runs. Delete the branch or correct the comment.
- **The `checkoutRefusal` home check is skipped when `HOME` is empty** (`recordcheck.go:427`). Today that is a silent skip; it should be a refusal.

### Checked and clean
- **CCY version:** the launcher is bumped once per commit (420, 421, 422, 423, 424), and `docs/ccy-changelog.md` has an entry for each. No image change is claimed, and the container 2.84.402 version is left unchanged, which matches.
- **Defence Before Fix:**
  - `project_claude_start_unpinned` and `project_transcript_launcher` are registered in `table.go`, the rule count in `rules_test.go` is 82, and each has a catalogue row, a section, a red fixture and real-tree red/green proof in `CLAUDE/GoProjectRules.md`.
  - For B.2 and B.4, the journal names each class and states why no analyzer can express it (052254Z, 052639Z).
  - No remaining `transcript.Dir` call passes a constant launcher (`conversation.go:206,263`, `setgoing.go:500` and `seatrecord.go:444,496` all pass a variable).
- **DRY:** `internal/boottime` replaces two separate btime parsers (`setgoing.go`, `ccylaunch/buildlock.go`) and the new sweep uses it too.
- **Tests exercise the production paths for B.2 and A.7-in-restore:** `TestRestoreRefuses*` run `restore --check` and `restore` through the harness and assert nothing is started. `bareDir` gaining `.git/HEAD` is a justified fixture change.
- **`src-go/CLAUDE.md`:** the `ccclaude` entry is updated to C8. `internal/boottime` is not listed there; I did not confirm whether that list is meant to be complete, so this is not reported as a finding.
- **Public-repo safety:** a scan of added lines for home paths, emails, private IPs and long hex IDs found only test fixture values.
- **`--token=` form:** the launcher takes only `--token NAME` (`claude-yolo:803`), so `recordedToken` reading the space form only is correct.

### Mechanical gates
- **`go test`** on sessions, conversation, `teams/...`, `teamchat/sweep`, boottime, checkoutpin, ccclaude and ccylaunch: exit 0.
- **`qa/rules` tests:** started in the background but had not finished when I stopped, so they are unconfirmed.
- **`plan-qa --sweep`:** run from `/workspace` (the other branch) because the hook binary lives there. It reported 2 block findings in plans 00238 and 00244 and none for 00266.
- **`qa-all.bash` and `--syntax-check`:** not run, per the brief (no full suite), and no playbooks changed.
- **`qa-helper-tests` and extension checks:** not triggered, since no `helpers/` or `extensions/` files changed.