# Plan 00288: Ctrl+R picker proposal

**Status**: In Progress
**Created**: 2026-12-13
**Owner**: dev
**Priority**: Medium

## Overview

The owner asked three things about the Ctrl+R history search:

- The first match must never replace what is typed, and one Down must select it.
- Does the search know about history per directory?
- How could a cc or ccy entry carry a richer description?

[PROPOSAL.md](PROPOSAL.md) answers each one, compares fzf, atuin and mcfly, and recommends one
behaviour. This plan tracks that proposal until the owner chooses, then the build.

## Goals

- ✅ The owner picks a behaviour from PROPOSAL.md (section 1, and whether to do sections 2 and 3).
- What is chosen is built, test first, with the hidden-bindings gate and the bash limits held.

## Non-Goals

- Changing `histclean` or `nohist` (Plan 00247).
- Anything that prints a token value or a secret in the picker.

## Tasks

### Phase 1: Proposal

- [x] ✅ **Task 1.1**: Write PROPOSAL.md: today's behaviour, fzf, atuin and mcfly compared with
  sources, one recommendation; per-directory history answered from the code; a names-only design
  for cc and ccy descriptions and what ccy must expose.
- [x] ✅ **Task 1.2**: Decided: build sections 1 and 2; section 3 starts as an ask to ccy. The
  coordinator judged the recommendation matches the owner's own words, so no separate choice was
  needed.

### Phase 2: Build

- [x] ✅ **Task 2.0**: Owner decision on `project_hidden_bindings`. Section 1 needs Down and Up
  bound to `transform` (on fzf 0.74.5, Down with one match listed fires no `focus` event, so
  events alone could never select the only match). Decided 2026-12-14, option A (event
  `$TfVtgLsoSixnjzFDtk7tpKuj7JdGbBPAxGt5X1ETDkw`): exactly one named helper may be a key's
  transform, only if its tests prove every output is a move, a prompt or the pointer.
  `fzfbind.AllowedHelpers` holds it by full path; `reload` stays hidden.

- [ ] 🔄 **Task 2.1**: The query is the starting row (PROPOSAL.md section 1).

  - [x] ✅ The rule exception, tests first (`src-go/qa/internal/fzfbind`).
  - [x] ✅ `_bash-history-pick` (`internal/historypick`, `cmd/bash-history-pick`), tests first;
    `TestEveryOutputIsAMoveOrAPrompt` is the owner's condition.
  - [x] ✅ Built and installed by `play-basic-configs.yml`; the picker binds Down, Ctrl+J,
    Ctrl+N, Up, Ctrl+K and Ctrl+P to it, and the footer names Down and Up. Driven end to end
    in tmux by `test-bash-history-search.bash`. No run-time presence check: the include is on
    the bash-limits ratchet, and the play installs the helper before the include.
  - [ ] 🔄 The pointer and no line highlight (PROPOSAL.md section 1): the typed row has a
    blank pointer, the first Down puts `▌` on match 1, Up from match 1 blanks it again, and no
    row is highlighted. `--pointer=' '` and `--color=bg+:-1,fg+:-1` in the fzf call; the
    `change` and `focus` bindings and `_bash-history-pick` print `change-pointer(...)`; the
    helper's tests allow a pointer as an output, and the tmux suite checks it.
  - [ ] ⬜ Reviewed by fd.7, landed, deployed through `meta-deploy.list`.

- [x] ✅ **Task 2.2**: Ranking only, no scope key and no `reload` (owner, Q151, 2026-12-18,
  event `$kH3mhauoh5j2v-t2FW37m9eAw-bRMJwHh6NkdeuZptU`; PROPOSAL.md section 2): commands run in
  this folder, then this repository, rank above the rest of history, in one list. Nothing to
  build: that is the ranking `_bash-history-rank` already does (Plan 00138), proven by the tier
  cases of `scripts/test-bash-history-search.bash` (this directory first, then the same
  repository, then everything else, the symlink and no-repository cases). The ranker is
  unchanged, so its bash-limits ratchet entry is untouched.

- [ ] 🔄 **Task 2.3**: Section 3 asked of ccy as lts-agentic-ccy#186 (the names-only
  per-conversation record and a batch describe verb); the description column follows it.

## Success Criteria

- [ ] With text typed, Enter returns the text typed, and one Down then Enter returns the first
  match.
- [ ] `qa-hidden-bindings.bash` and `qa-bash-limits.bash` pass over the changed files.

## Delivery & Milestones

- Proposal: this plan's first commit.
