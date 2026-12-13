# Plan 00288: Ctrl+R picker proposal

**Status**: Blocked
**Created**: 2026-12-13
**Owner**: dev
**Priority**: Medium

Blocked on an owner decision about the hidden-bindings rule (Task 2.0). The recommendation
itself goes ahead: the coordinator judged it matches the owner's own words.

## Overview

The owner asked three things about the Ctrl+R history search:

- The first match must never replace what is typed, and one Down must select it.
- Does the search know about history per directory?
- How could a cc or ccy entry carry a richer description?

[PROPOSAL.md](PROPOSAL.md) answers each one, compares fzf, atuin and mcfly, and recommends one
behaviour. This plan tracks that proposal until the owner chooses, then the build.

## Goals

- The owner picks a behaviour from PROPOSAL.md (section 1, and whether to do sections 2 and 3).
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

- [ ] 🚫 **Task 2.0**: Owner decision on `project_hidden_bindings`. Both builds need a key bound to
  more than navigation, and the rule forbids that:

  - Section 1 needs Down and Up bound to `transform` (a conditional move). fzf events alone
    cannot do it: on fzf 0.74.5, Down with one match listed fires no `focus` event, so the only
    match could never be selected.
  - Section 2's scope change is a `reload` on a key.

  Widening what the rule accepts is the owner's call (Defence Before Fix).

- [ ] ⬜ **Task 2.1**: The query is the starting row (PROPOSAL.md section 1).

- [ ] ⬜ **Task 2.2**: The scope action, all, repo or dir (section 2).

- [ ] 🔄 **Task 2.3**: Section 3 asked of ccy as lts-agentic-ccy#186 (the names-only
  per-conversation record and a batch describe verb); the description column follows it.

## Success Criteria

- [ ] With text typed, Enter returns the text typed, and one Down then Enter returns the first
  match.
- [ ] `qa-hidden-bindings.bash` and `qa-bash-limits.bash` pass over the changed files.

## Delivery & Milestones

- Proposal: this plan's first commit.
