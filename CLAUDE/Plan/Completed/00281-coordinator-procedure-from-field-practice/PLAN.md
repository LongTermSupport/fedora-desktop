# Plan 00281: coordinator procedure from field practice

**Status**: Complete (2026-12-02: the skill is on F44 and fedora-desktop's layer passed review)
**Created**: 2026-12-02
**Owner**: dev
**Priority**: High

## Overview

This repository ships the teamchat kit, and with it the standard coordinator procedure: the
`teamchat:coordinator` skill, held in `files/opt/claude-yolo/optional/teamchat/plugin/teamchat/skills/coordinator/SKILL.md`
and kept equal to what the Go kit assembler writes. Every team's coordinator loads it at
launch. The owner, 2 Dec: this repository is dogfooding the coordinator and teamchat, the
most mature team's working procedures must be distilled into the standard docs teamchat gives
coordinators, and threads must be closed when they are done.

The most mature team's coordinator sent its coordinator layer, its standing-rules register and
its conventions (in its own repository, read at a pinned commit and never copied here), plus
seven lessons the shipped skill leaves out: never send the owner an unchecked cause; where an
answer to an un-numbered human post lands and how it is tracked; what `ping fetch` accepts as
a reference; a seat's deny list known before dispatch; naming the checkout an owner command
runs in; acting on a peer's relay of another team's human within the team's own work;
re-arming a merge-on-green wait instead of polling.

The skill has a slot for each project's own layer (section 14). fedora-desktop has none.

## Goals

- The shipped coordinator skill carries every procedure that has proved itself in the field,
  generic and in plain words, with nothing estate-specific.
- fedora-desktop has its own coordinator layer, pointed at from its agent instructions.

## Non-Goals

- Copying another estate's documents or names into this public repository.
- Changing teamchat's verbs: a gap in the binary found here becomes an issue or plan of its own.

## Tasks

### Phase 1: the standard skill

- [x] ✅ **Task 1.1**: Read the sources and list each procedure missing from the skill or
  contradicting it, with the skill section it belongs in: [distil-261202.md](distil-261202.md).
- [x] ✅ **Task 1.2**: Write the additions into the skill, in the kit's Go source and the
  tracked copy together, with the kit equality test green; ccy version bump (on F44: ccy
  3.124.92, container 2.84.101).
- [x] ✅ **Task 1.3**: The source team's coordinator checks the result; its corrections taken
  (all generic, into the skill; see [distil-261202.md](distil-261202.md); ccy 3.124.93,
  container 2.84.102).
- [x] ✅ **Task 1.4**: Review, CI, F44; the next image build carries it (review passed, CI run
  46923580281 green, F44 at dfa402d2d).

### Phase 2: fedora-desktop's own layer

- [x] ✅ **Task 2.1**: Write fedora-desktop's coordinator layer (section 14's headings: the
  human and their register, the seats, where work goes, brief rules, hazards) and point
  `CLAUDE.md` at it: [CLAUDE/Coordinator.md](../../Coordinator.md), from the distillation's
  P1-P10. Where this repository records nothing, the layer says so rather than inventing it: P9,
  no reboot window or untouchable machine, so its Hazards hold this repository's own; P6, no
  standing authorisation to restart sessions or upgrade the hooks daemon, so the layer says ask;
  P4, no seat reads the vault password file, and anything that asks for a secret is owner-run.

## Success Criteria

- [x] The skill on F44 holds the distilled procedures and the source team's coordinator has
  checked them.
- [x] fedora-desktop's coordinator layer exists and is linked from `CLAUDE.md`.

## Delivery & Milestones

- This plan's tracking commit.
