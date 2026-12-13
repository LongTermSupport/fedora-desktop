# Plan 00288: Ctrl+R picker proposal

**Status**: Blocked
**Created**: 2026-12-13
**Owner**: dev
**Priority**: Medium

Blocked on the owner's choice between the options in [PROPOSAL.md](PROPOSAL.md).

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
- [ ] ⬜ **Task 1.2**: The owner's choice is recorded here.

### Phase 2: Build (after the choice)

- [ ] ⬜ **Task 2.1**: The query is the starting row (PROPOSAL.md section 1).
- [ ] ⬜ **Task 2.2**: The scope action, all, repo or dir (section 2), if chosen.
- [ ] ⬜ **Task 2.3**: The ask to lts-agentic-ccy for the per-conversation record and the
  describe verb, then the description column (section 3), if chosen.

## Success Criteria

- [ ] With text typed, Enter returns the text typed, and one Down then Enter returns the first
  match.
- [ ] `qa-hidden-bindings.bash` and `qa-bash-limits.bash` pass over the changed files.

## Delivery & Milestones

- Proposal: this plan's first commit.
