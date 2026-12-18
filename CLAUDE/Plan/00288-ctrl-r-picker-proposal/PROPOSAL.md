# Ctrl+R picker: proposal

Answers the owner's three questions about the Ctrl+R history search
(`files/home/bashrc-includes/history-search.bash`, its recorder `history-record.bash` and its
ranker `files/home/.local/bin/_bash-history-rank`; Plan 00138 built them). Facts are cited to
the file, the fzf manual (`fzf --man`, fzf 0.74.5, the pinned release) or the upstream docs
named. A claim marked *unchecked* was not verified.

## 1. The first match must never replace what is typed

### What happens today

fzf always has a current item, and on opening (and after each keystroke) it is the first match.
Our search adds one rule on top (the comment block in `__history_search`): Enter takes what was
typed until the cursor has *moved*, and a move is seen through fzf's `focus` event. So the first
match is highlighted but Enter does not take it. To take it, the person presses Down (focus moves
to match 2, which records the move) and then Up (back to match 1). That is the two-press defect
the owner reported. The highlight is also misleading: it marks a line that Enter will not take.

### What the others do

- **fzf** has no "nothing selected" state. The cursor always sits on a match, and `first` is
  `pos(1)` (`fzf --man`, ACTIONS). It does give the parts to build one: `--bind` events
  (`start`, `change`, `focus`), `transform(...)`, `change-pointer(...)`, `change-prompt(...)`
  and `pos(...)`. `bg+`/`fg+`/`hl+` colour the current line, and there is no action to change
  them at run time. None of the actions does what we need on its own.
- **atuin** selects the first entry too. Enter runs the selected entry, and Tab "Select item and
  edit" (`docs/docs/configuration/key-binding.md`). `enter_accept` chooses between running at
  once and editing first (`docs/docs/configuration/config.md`). It has the escape we want:
  "↓ (on the first entry): Return original or return query depending on settings"
  (`exit_mode`). In atuin the match does replace what is typed, but stepping off the first
  entry gives back what was typed.
- **mcfly** ranks suggestions by directory, exit status and how often a command was run and
  selected before (README, "Features"). Its README does not say which suggestion is selected on
  opening or what Enter and Tab do (*unchecked*).

None of the three meets the owner's rule as it ships. atuin comes closest: the typed query sits
just before the first entry, one step away from it.

### Recommendation: the query is the starting row

On opening, and after every keystroke, **no match is selected**: the typed query is the
selection. **One Down selects the first match.** Up from the first match goes back to the
query. In detail:

| State         | Pointer | Prompt                         | Enter takes   | Down      | Up                  |
| ------------- | ------- | ------------------------------ | ------------- | --------- | ------------------- |
| query (start) | blank   | `history [Enter: as typed]>`   | what is typed | match 1   | stays on the query  |
| match N       | `▌`     | `history [Enter: this match]>` | match N       | match N+1 | match N−1, or query |

- An empty query keeps today's rule: there is nothing typed to take, so Enter takes match 1.
- A mouse click or scroll selects, as the `focus` binding does today.
- Typing again goes back to the query state, as `change` does today.

**How, with fzf 0.74.5 alone:**

- Remove the line highlight: `--color=bg+:-1,fg+:-1,hl+:<the hl colour>`. The pointer then
  becomes the one sign of a selection, so the highlight can never mark a line Enter will not
  take.
- `start` and `change` run `change-pointer( )` and `first`, and remove the "moved" file (the
  existing private marker).
- Down: `transform:` prints `change-pointer(▌)+change-prompt(…this match…)` and creates the
  marker when the marker is absent; otherwise it prints `down`.
- Up: `transform:` prints `change-pointer( )+change-prompt(…as typed…)` and removes the marker
  when the marker is present and `FZF_POS` is 1; otherwise it prints `up`.
- The `--print-query` and marker hand-back stays as it is.

**Two checks belong to the implementation, not to this proposal:**

- Down and Up become `transform` bindings. The shell half of `project_hidden_bindings`
  (`qa-hidden-bindings.bash`, `CLAUDE/GoProjectRules.md`) must still pass, so the proof runs
  that gate.
- `history-search.bash` must stay inside the tooling-is-Go bash limits. If the new bindings
  push it over, the picker's flow moves to Go and is unit tested there.

## 2. Does Ctrl+R know about history per directory?

**Yes, as ranking, not as a filter.** The recorder writes, for every command, the directory it
started in and its exit status, to `~/.local/state/bash/context` (`history-record.bash`). The
ranker shows every command in three tiers: commands run in this directory first, then commands
run anywhere in this directory's git repository, then everything else. Within a tier, commands
whose every run failed sink, and the rest go newest first. Nothing is filtered out
(`_bash-history-rank`, header). History from before the recorder existed has no directory, so it
is always in the third tier.

atuin (`filter_mode = directory` and `workspace`, a git repository; `config.md`) and mcfly
(`MCFLY_RESULTS_FILTER=CURRENT_DIRECTORY`, toggled with F3; README) also let a person
**narrow** the list to one tier with a key. This section first proposed the same: a scope
argument for the ranker and a key that reloads it.

**Decided: no scope key, ranking only.** The owner (questions room, Q151, 2026-12-18, event
`$kH3mhauoh5j2v-t2FW37m9eAw-bRMJwHh6NkdeuZptU`): "I cant see me using a scope key tbh - the
scope should just skew the results and what is top ranked. I dont see anything beyond that
tbh". So the picker keeps one list, with nothing on screen to switch and no `reload` on a key.
The scope only orders it: commands run in this directory, then in this repository, above the
rest of history. That is the ranking described above; what is left is to check it holds for
the cases the owner meets (Task 2.2), not a new feature.

## 3. Richer descriptions for cc and ccy entries

**Goal:** a `cc`/`ccy` line in the list carries a short, plain description beside the command.
For example, a ccy resume shows `seat fedora-desktop.4 · team fedora-desktop · repo fedora-desktop · token work`. It shows names only, never a token, secret or path that holds one.

**Display (this repository's side):**

- The ranker emits `command<TAB>description` for each entry, with an empty description for
  anything else.
- fzf shows both, but searches and returns only the command: `--delimiter='\t'`,
  `--nth=1` (search), `--accept-nth=1` (what Enter hands back; in the 0.74.5 manual). The
  description is dimmed through the `--with-nth` template.
- The **repository** name needs nothing from ccy: the recorder already stores the directory
  each command ran in, and the ranker already resolves its repository.

**What ccy must expose (an ask to lts-agentic-ccy, which owns ccy; names only):**

1. **A durable record per conversation**, written when ccy starts or resumes one, in the
   registry's own `key=value` format, under ccy's state directory. It holds:

   - `conversation=` (the id a resume names)
   - `project=` (the checkout's repository name)
   - `team=` and `seat=` (the seat handle) when the session is a team seat
   - `token=`, the token's **name** in the token pool, never its value
   - `started=`

   The live session registry (`files/var/local/claude-yolo/lib/session-registry.bash`) cannot
   serve: it removes a session's record when the session ends, by design.

2. **One read verb** that takes many conversation ids in one process and prints one
   tab-separated line per id: id, then the description fields. For example
   `ccy-sessions describe --conversation ID…`. fedora-desktop never parses ccy's files itself,
   because the format is ccy's. The verb refuses to print anything from the token pool except a
   name.

**Rules for the picker:**

- The ranker calls the verb **once** per Ctrl+R, with every id found in the cc/ccy lines, under
  a short bound (proposed 300 ms), so opening the picker stays quick.
- If the verb fails or times out, the list still opens and the footer says the descriptions
  are missing and why. A missing description is never silent.
- A ccy line that is not a resume is described from what the line and the recorder already know:
  the repository from its directory, and the token name if the line names one. Which flags carry
  a conversation id or a token name comes from ccy's own `--help` (*unchecked*; the
  implementation reads it, not this proposal).

## Related plans

- **Plan 00247** (shell history clean and skip) owns `histclean` and `nohist`. It does not
  touch the selection or the scope, so it does not overlap.
- **Plan 00138** (Completed) built the recorder and the ranker.
