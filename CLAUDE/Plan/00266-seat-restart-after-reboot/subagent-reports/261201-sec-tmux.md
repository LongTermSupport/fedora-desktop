# sec-tmux: review findings 2 and 12 (report)

This lane finishes findings 2 and 12 of
[261126-phase-a-security-review.md](261126-phase-a-security-review.md). An earlier lane wrote
most of the code and was stopped (the session was killed for memory) before it committed. This
lane checked each of its hunks, re-numbered the release, and committed from a temporary index
holding HEAD plus this work only.

## Fixed (ccy 3.124.129, container unchanged at 2.84.111)

- **Finding 2.** Class "words handed to tmux's command parser unescaped". There is one escape:
  `tmuxccy.commandWord` (and `commandWords` for a list) adds a backslash before a word's final
  `;`. In bash it is spelled `"${w/%;/\\;}"`, and `ccy_tmux` applies it to every word.
  - `StartDetached`, `Run`, `Attach` and the detach in `TakeOver` use the escape.
  - In `lib/tmux-session.bash`, `ccy_tmux`, the start, the attach and the pane query use it.
  - `scripts/test-bash-history-search.bash` uses it too.
- **Finding 12.** `ccyReplayRefusal` refuses a value flag followed by `--`. The launcher's
  argument loop (`claude-yolo:672`) reads `--` before it reads any flag's value, so the two
  parsers now agree.
- The image is not rebuilt. None of `ccy-start-claude`, `pingbus-status-line` or `teamchat`
  depends on `internal/tmuxccy` or `internal/registry` (`go list -deps`).

## Defence Before Fix, verified in this lane

- **Go rule red.** `project_tmux_command_word` is registered in `rules.All()` (77 rules), so it
  blocks. Built from this tree, the driver run over HEAD's `src-go` flagged nine words at four
  sites: `start.go:82-84`, `tmuxccy.go:101`, `:230` and `takeover.go:91`. That matches
  GoProjectRules.md.
- **Go rule green.** The driver finds nothing in the working tree. The `analysistest` fixture
  `fix/word` passes, and so does `TestAllIsValid`.
- **semgrep rule red.** `tmux-command-word-unescaped` was red on HEAD's copies of
  `tmux-session.bash` (lines 45, 440, 476 and 491) and `test-bash-history-search.bash` (lines
  341 and 347). That matches QA.md.
- **semgrep rule green.** A sweep of `files/` and `scripts/` finds nothing, and
  `semgrep --test` passes 17/17.
- **Real tmux 3.5a, at HEAD's code.** All three new `tmuxccy` tests fail:
  - `TestStartDetachedWithRealTmuxHandsEveryWordOverVerbatim`
  - `TestRunWithRealTmuxKeepsAWordEndingInASemicolon`
  - `TestStartDetachedEscapesTheWordsItDidNotSpell`
- **Real tmux 3.5a, now.** All three pass. Every server is killed in the test's cleanup, and
  none was left running.
- **Other suites.** `go test` passes on `internal/tmuxccy`, `internal/registry` and `qa/rules`.
  `scripts/test-ccy-tmux-targets.bash` passes 29/29; it includes the shell library's start
  with the same words on a real tmux. `scripts/test-bash-history-search.bash` passes 37/37.
- **bash limits.** `qa-bash-limits.bash` passes, and no allowlist row rose.
- **Lint.** golangci-lint reports 0 issues on `tmuxccy`, `registry` and `qa/rules`.

## Left

- `qa-changed.bash` was not run: the worktree is shared with other lanes. Only the targeted
  checks above were run.
- PLAN.md has another lane's uncommitted Task B.4/B.5 edits. Only this lane's hunk was staged.
- Not caught by either rule: a tmux command line built as text, tmux run through a variable,
  and a word escaped into a variable before the call. GoProjectRules.md and QA.md say so.
