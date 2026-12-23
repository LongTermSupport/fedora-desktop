I could not write the report to `/workspace/untracked/wt-v2-local/CLAUDE/Plan/00266-seat-restart-after-reboot/subagent-reports/261203-stat-sweep-qa-review.md`. I have no Write tool, and I am not allowed to write files through Bash. That file does not exist; the full report is below for you to save.

**Summary:** BLOCK. The original defect is still live: `transcript.For` now returns a distinct error, but every caller in `internal/conversation` still turns it back into "no transcript". So the ticked plan item, the journal entry, the commit message and the changelog all claim a fix the code does not deliver. Separately, `vmtest`'s `readable` was reshaped only to satisfy the rule, and `meta-deploy.list` has no note for this sweep.

## QA Review — 987d14320..5f561ee8c (stat-error sweep, Plan 00266)

**Verdict**: BLOCK

### Blocking
1. **`RepairLauncher` still takes an unreadable transcript for an absent one** — `src-go/internal/conversation/seatrecord.go:658-661`.
   - `TranscriptOf` replaces any error from `transcript.For` with "has no transcript on this host: … is not there".
   - `RepairLauncher` (`:555-567`) then counts that launcher as missing. If the other launcher has a transcript, it picks that one. This is exactly the defect the plan item says is fixed.
   - `git diff --stat 987d14320..5f561ee8c -- src-go/internal/conversation` is empty, and no test drives `RepairLauncher` with an unreadable transcript. `TestForTakesAnUnreadable…` only tests `For` itself.
   - The same collapse is at `seatrecord.go:711-714` (`fromSeatRecords` reports a looped transcript as `CaseNoTranscript` "is not there").
2. **An unreadable transcript is still `errNoTranscript`, which can start a session fresh or free its seat** — `src-go/internal/conversation/conversation.go:267-268`.
   - Any error from `For` is wrapped as `errNoTranscript`.
   - `StartPlan` (`start.go:75`) then starts a `FreshIfNoConversation` record fresh, which abandons a conversation that exists but could not be read.
   - `Unresumable` (`start.go:96`) calls it a lasting refusal, so the seat sweep frees the seat.
   - These are the "start fresh, free a seat" hazards that the new `GoProjectRules.md` section names. The rule cannot see them because they do not call `os.Stat` directly; they discard an error returned from a stat further down.
   - **Fix:** in `conversation.go:267` and `seatrecord.go:658/711`, treat only an `fs.ErrNotExist` from `For` as "no transcript" and pass every other error through. Add tests through `RepairLauncher` and `StartPlan` using the self-link fixture.
   - Under Defence Before Fix, the wider class ("a function that passes on a stat's error, whose caller then takes it for absence") goes to the owner as a rule gap.
3. **Plan, journal, commit message and changelog claim the fix** — `PLAN.md` item `[x] ✅ … transcript.For fails…`, `JOURNAL/2026-12-03/102946Z-action-23efaa.md:5` and the 5f561ee8c commit message ("so RepairLauncher no longer takes it for an absent one"), `docs/ccy-changelog.md:24-25`. Correct each once items 1 and 2 are fixed, or reopen the item.

### Should fix
4. **The `vmtest` `readable` change only reshapes the code to pass the rule; the error is still discarded** — `src-go/internal/vmtest/lab.go:136`.
   - `readableErr`'s only production caller is `readable`, and `readable` keeps only `== nil`. About 20 callers still treat "could not look" as "not there" (grep output).
   - Several of them act on that, for example `build.go:176 if readable(existing)`, `freshness.go:243/391` and `run.go:95`.
   - `GoProjectRules.md` then writes this wrapping up as the way to fix a violation ("A predicate that answers a yes-or-no … wraps `readableErr`"). That teaches a way around the rule. Group D judged this site a false alarm, so under your instructions it should have been listed for the owner, not silenced.
   - **Fix:** have the callers that make a decision on absence use `readableErr`, or list the site for the owner, and remove that "how to fix" sentence.
5. **`meta-deploy.list` has no note for 3.124.560** — `CLAUDE/Plan/meta-deploy.list`, not touched by this diff.
   - This change rebuilds ccy-sessions, ccy-teams, the claude-yolo front, vmtest, ftp-camera, watermark, wsi, nord, reclaim, the lightning and teamchat-lightning commands, and the ccy image (`matrixclients` and `teamchat/member/kit` are in `image-source-paths`).
   - The list's own header (line 43) asks for each change's expected plays to be written in the `changed-plays` description. Add a note covering play-claude-yolo, the image rebuild, play-vm-test-lab, play-ftp-camera, play-image-watermarking, play-speech-to-text, play-cli-tools, play-nordvpn-openvpn and play-agent-bus-element / play-teamchat-element.
6. **The rule misses the same class in `err == nil` form**: `ftpcamera/sort.go:86-94` (`isRegular`, `isDir`) and `vmtest/lab.go` `isDir`. The journal lists these for the owner, which is correct. The catalogue's "Not flagged / Known limit" text should name this form too, so the owner sees the gap in the rule as well as the instances.

### Checked and clean
- **Version bump:** `CCY_VERSION` is 3.124.560, `REQUIRED_CONTAINER_VERSION` is 2.84.560 and the Dockerfile LABEL is 2.84.560; all three agree. The changelog entry is present. The container bump is justified: `matrixclients` and `kit` are image sources. The PLAN status change 540 → 541 is a correction, since 3.124.541 exists (144c409db).
- **Rule registration:** `StatErrorDropped` is added to `All()` and the count test goes 84 → 85. No `staterror*.go` rule source changed, so the rule was not narrowed in this diff. No `nolint`, `_ =` or `_ :=` appears in the added lines. The catalogue row and section are present (`GoProjectRules.md:119`, `:5083`).
- **`directory-unreadable`:** the only list of reasons outside the plan files is `docs/ccy.md:563`, and it is updated. No help text or code consumes `whyDirectoryGone` in a way that needs the new reason. `refusals_test.go:93` covers it.
- **Other sites reviewed** (gitx, restart, tokens, ccylaunch, kit, matrixclients, ftpcamera sizeText): each reads the error and separates "not there" from "could not look", with tests.
- **Public-repo leaks:** none in the diff (placeholder paths only).

### Mechanical gates
- **qa-all.bash:** not run. A full QA run is blocked inside a sub-agent (R-SUBAGENT-FULL-QA); the coordinator runs it.
- **go test:** `transcript`, `sessions`, `conversation`, `vmtest`, `matrixclients` and `kit` pass (cached). `qa/rules -run 'StatError|TestAllIsValid'` passes. These passes show only that items 1 and 2 have no test, not that the code is right.
- **plan-qa --sweep:** the worktree has no `.claude/hooks-daemon` (exit 127). Running `/workspace`'s copy reports only "00266: 7 days since last journal entry", which probably reflects the main checkout rather than this worktree.
- **syntax-check:** not needed; no playbooks changed.