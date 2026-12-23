# Handoff: Task A.7 extended (the owner's Q10), at the seat's context budget

Branch `ci/266-pin-more`, worktree `untracked/wt266pin` (detached), built on origin/F44
effd39184. The work is a51ff8afa, plus the commit holding this file, which also keeps
`wsi-claude-process` within its bash-limits record (`env -C` and a prefix `PATH` instead of a
`cd` and an assignment: `qa-bash-limits` was red at 114 statements against 112, green after;
the speech-to-text suite green). ccy 3.124.600, container 2.84.572 unchanged (no image input
touched). CI has not been watched yet.

## Done

- `checkoutpin` A6-A8 (`src-go/internal/checkoutpin/claudeconfig.go`, package doc): programs
  the settings run (A7), `.claude/hooks|rules|agents|commands|skills/` and sub-folder CLAUDE.md
  files (A8), the refusal listing files in words and the approval listing, then the changed
  lines on request, then `[y/N]` (A6). Tests first, red then green
  (`claudeconfig_test.go`, `ccclaude/app_test.go`).
- `wsi-claude-process` runs claude through `/var/local/claude-code/cc-claude` from
  `~/.config/speech-to-text`; `tests/speech_to_text/test_claude_process.py` red 13/14, then green.
- Defence Before Fix: semgrep `host-claude-unpinned` in `.semgrep/bash-conventions.yml`, fixture
  cases, QA.md section; red on exactly `wsi-claude-process:144` at effd39184, `qa-patterns`
  green over 611 files.
- Docs: `docs/ccy.md` (the pin section, with the refusal text), `docs/ccy-changelog.md`,
  `CLAUDE/GoProjectRules.md`, `src-go/CLAUDE.md`, ccclaude C8. PLAN.md Task A.7 and the
  residual owner question rewritten; journal `JOURNAL/2026-12-03/115818Z-decision-fbb04b.md`
  holds the decision verbatim.
- No meta-deploy.list change: `play-claude-yolo.yml` and `changed-plays` are already queued.

## Left

1. The two independent reviews over `effd39184..<the commit>`: a general-purpose agent for
   correctness given only the range, and the qa-reviewer; save both here in
   `subagent-reports/`; fix findings test first.
2. Merge origin/F44 if it moved (keep every changelog entry, stay above F44's version within
   3.124.600-609).
3. Watch CI on `ci/266-pin-more` once a minute; report the green sha to the lead.

## Points a reviewer should look at

- The no "start anyway" judgement (PLAN.md Task A.7) is the seat's; the lead may put it to the
  owner.
- The status lines still run the inner command at each draw unchecked; covered only at the
  start (recorded under the residual owner question), because the pingbus status line is held
  to a recorded Python parity oracle.
- After the deploy every checkout is refused once until re-approved (the digest covers more),
  restores of `cc` seats included.
- The sub-folder walk costs about 1.7 s on the main checkout at each start and each restore
  check.

## Tooling faults met (not yet logged)

- `secret_file_guard` refused a fixture Edit naming the token `claude` against glob
  `*.secret*` (a false match), and refused another for content it could not parse as commands
  (`cd "$DIR"` inside a `$(...)` in the fixture text).
- `project_containment` resolved `../x` in a Bash command against the session root, ignoring
  the command's own `cd`.
- The `lint_on_edit` hook reformats a whole markdown file on any edit (GoProjectRules.md and
  QA.md table re-alignment rode along in this diff).
