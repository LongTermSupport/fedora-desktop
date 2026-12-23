I couldn't write the report file because I'm read-only here: I have no Write tool, and Bash redirects are off-limits to me. The full review is below so you can save it to `/workspace/CLAUDE/Plan/00271-teamchat-linked-digest/subagent-reports/261201-qa-review.md`.

**Short version (under 800 chars):** No blocking findings. Verdict FIX-BEFORE-MERGE; both phases are already on F44, so fix forward. The main problem: `digestFits` checks only the hourly report allowance, not the send-rate limit or the duplicate check. So a digest can still be left half-posted for a reason the verb could have seen coming, which PLAN.md Task 2.3 says cannot happen. The permalinks are tested only in the plain body, never in the HTML version the human taps. The digest shows raw URLs full of ids, against the skill's "no ids". The Plan 00209 design doc still says the digest is cut. Dropping `teamchat link` was never recorded. No leaks, and the version bumps are correct.

## QA Review — Plan 00271 (ddbc96b63..51e7edf01 on v2-smoke; F44 ports 49d119aa5, 88793fb2f)

**Verdict**: FIX-BEFORE-MERGE

### Blocking
None.

### Should fix
1. **The allowance refusal checks only part of the rate limiting** — `src-go/internal/teamchat/member/engine/digest.go:67-99`
   - It looks only at the report window. But every report also passes `c.Gate.Admit`, which applies the send bucket and the duplicate check (`proto/send.go:415`).
   - The bucket is shared with `say` and `ping`. `send_burst` defaults to 10 and a roster can set it as low as 1 (`proto/limits.go:32`).
   - So a coordinator who has just sent a few messages can get part 1 posted and part 2 refused with rate. PLAN.md:79-81 says "the room never holds half a digest from a refusal the verb could foresee", which is not true. `questionsNotes` and `phase2.md` blame partial posts only on a race.
   - Fix: check the bucket's tokens from `Outbox.Gate` in `digestFits`, and add a test with `send_burst: 1`.
2. **Permalinks are never tested in the HTML the human taps** — `digest_test.go:58`, `:148`
   - The tests read `.Body` only. The link reaches the human through `richtext.safeHref`, which rebuilds the URL via `url.Parse` and `u.String()` (`richtext/richtext.go:279-289`).
   - Fix: add an engine test that checks `formatted_body` holds an `<a href="https://matrix.to/#/!…/$…?via=…">` for each line. Task 4.2's live proof is still open.
3. **Human-facing text breaks the skill's own shape rule** — `digest.go:125`
   - The autolink makes the visible text the raw URL, with room and event ids in it. The skill's Shape says "a title in plain words (no ids)", and its closing paragraph says `--digest` posts "in this shape".
   - Fix: use an inline link such as `[open thread](url)`, which `richtext` supports (R7).
4. **Design doc still describes the old cut** — `CLAUDE/Plan/00209-agent-bus-v2-in-go/DESIGN-questions-v2.md:147`
   - It still says "cut at 1500 bytes with `and K more`", while `digest.go:28` cites section 2.6 of that doc.
   - Fix: update 2.6 to describe numbered parts.
5. **A dropped goal was not recorded**
   - The original PLAN.md (a962ba9e3, lines 25 and 41) promised `teamchat link '<id>'` and a grouped digest. The revision dropped both, and the 193037Z journal entry gives no reason.
   - The skill now tells coordinators to build links by hand with no guidance on encoding, while the verb percent-encodes them.
   - Fix: record the decision in the journal.

### Nits
6. **The tests were only shown failing to compile, never failing an assertion.** `phase2.md` cites `undefined: digestLine` as the failing run. The "run again in N seconds" value (`digest.go:97`) and the `(not posted yet)` line are both untested.
7. **F44 has nothing guarding the skill copies.** `TestThePluginSkillCopiesAreTheKits` does not exist at 88793fb2f, though Task 1.1 cites it as the guard. The copies do match today (md5 checked on both branches).
8. **PLAN.md:111 says "(done: 49d119aa5)" next to an unticked box.**
9. **Fact-check row 10 is wrong.** It says the new skill section ends with "Nothing for you to do". It actually ends with the `--digest` paragraph.

### Checked and clean
- **Version bumps:** each commit's Dockerfile LABEL matches `REQUIRED_CONTAINER_VERSION`, and each has a changelog entry.
- **Placement:** the work sits in the engine and in `status`, and no new play was added.
- **Public-repo safety:** placeholders only; no room ids, hosts or team names.
- **Plan housekeeping:** the README row is there, and `play-claude-yolo` and `play-teamchat` are queued in `meta-deploy.list` on both branches.

### Mechanical gates
- **qa-all:** not run. Full QA is barred inside a sub-agent and wouldn't finish under the 25-second limit.
- **Targeted Go checks:** `go test` passes for `engine` (Digest, MatrixLink, Questions), `cli`, `kit` and `records`; `go vet` on `engine` is clean.
- **plan-qa --sweep:** nothing for 00271. It reports 2 blocks, both in other plans (00244, 00238).
- **Not triggered:** `syntax-check` (no playbooks changed), helper tests and ESLint.
- **CI:** runs 46735316324 and 46747039619 both succeeded. The full QA run on F44 for 88793fb2f was still in progress when I checked. Branch hygiene failed on F44, but that job judges the whole repository, not this change.