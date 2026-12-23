# Handoff: Plan 00266 Task A.7 done, Phase B not started

Branch `ci/266-phase-b`, built on F44 f08302e80. ccy 3.124.420 and 3.124.421 are used (the range
given was 3.124.420-3.124.439, container 2.84.420-2.84.439; the image is unchanged so far, so
the container stays 2.84.402).

## Done

- 100534904: Task A.7 (issue #445, the owner's pin). `checkoutpin.CheckClaudeConfig` and
  `ccy-teams approve claude-config`, cc-claude's C8, rule `project_claude_start_unpinned` (red on
  f08302e80 at `internal/ccclaude/app.go:79`, sweep clean), docs, changelog, the
  `play-claude-yolo.yml` entry of `meta-deploy.list` extended (no new entry).
- 67cf4642a: both reviews' fixes (reports `261203-review-a7-correctness.md`,
  `261203-qa-review-a7.md`). The residuals are an unticked owner question in PLAN.md under A.7.

## Left: Phase B (B.1, B.2, B.4-B.8), cleared to build (journal 2026-11-26 191831Z)

What the code says, read on f08302e80:

- **B.1 / B.4 go together.** `conversation.StartPlan` (`internal/conversation/start.go`) falls
  back to `bySeats` only for `membership.KindCcy`. A host `cc --teams` session's own record does
  resolve (`read` uses `transcript.Dir(rec.Prefix, ...)`, which knows `cc`), but once a teamchat
  session ends cleanly its own state is gone, and the seat records never name a cc conversation:
  `SyncSeats` (`seatrecord.go` near 551) builds a `KindCcy` record, so a cc session's
  conversation is never found and nothing is carried (`errNothingToSync`). `SeatRan` and
  `TranscriptOf` (near 411 and 436) look only at the ccy transcript directory. Suggested shape:
  the seat record gains the launcher that ran the seat (`ccy` or `cc`; an old record without it
  is `ccy`), `RecordSeats` takes it, `SyncSeats` takes it from the session (the teamchat verbs'
  `SyncSeats` seam in `teams/teamchatlaunch/verbs.go` knows whether it is cc's `cc-run`),
  `TranscriptOf`/`SeatRan` use `transcript.Dir(launcher, checkout, where.ClaudeHome)`, and
  `bySeats` accepts `KindCC` only for seats whose record names `cc` (never a ccy transcript for a
  cc start). `ccy-teams seats conversation --set` keeps an existing record's launcher.
- **B.4's second half** ("a record that cannot restore stops holding its seat"): find where the
  per-minute sweep keeps a seat a recorded session still wants (`ccy-teams seats sweep`), and let
  a record that `StartPlan` refuses stop counting.
- **B.5**: issue #448 defect 2 (a hold by `cc-<oldteam>-<seat>` refuses `cc-<team>-<oldteam>-<seat>-<n>`);
  needs the seat-hold code (search for "the seat is held").
- **B.6**: the same refusal, in plain words, naming the holding session, its tmux session and
  attach command.
- **B.2, B.7, B.8**: as PLAN.md says.

Each defect by Defence Before Fix: a rule in `src-go/qa/rules` (or the reason none can express
it, in the journal) before the fix.

## How to continue

Work in `/workspace/untracked/wt266b` (detached), push to `ci/266-phase-b`. Every commit that
touches a ccy-tracked Go package needs its own `CCY_VERSION` bump (next: 3.124.422) and a
changelog entry; the pre-commit hook says so.

Tooling faults met (reported to the coordinator): the containment hook resolved a relative
`../untracked/...` redirect against `/workspace`, not the command's `cd`, and refused it.
