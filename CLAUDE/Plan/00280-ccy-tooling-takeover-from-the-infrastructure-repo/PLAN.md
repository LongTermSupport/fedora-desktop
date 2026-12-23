# Plan 00280: ccy and teamchat client tooling comes home from the infrastructure repository

**Status**: In Progress (inventory received; the order of moves is proposed, nothing moved yet)
**Created**: 2026-12-02
**Owner**: dev
**Priority**: High

## Overview

The owner, 2 Dec, on a ccy session-token failover timer installed on the dev machines: it is ccy
tooling and belongs in this repository, or in the repositories the Go split creates
([Plan 00270](../00270-go-repo-split/PLAN.md)), not in the estate's infrastructure repository.
They suspect that repository has taken on more that is not its own.

That repository's coordinator agreed and sent an inventory (kept there, in its own plan's
report). It lists, besides the failover tool: the dev machines' ccy session, project-env and
restart plays; token copying to the machines; the seat issuing and placing scripts (each says
its intended home is this repository, issues #415 and #416); the human client (Lightning) install
and trust scripts; and ccy on the CI runners. The estate's own decisions (which sessions, which
tokens, which machines) stay there as inventory; the code that acts on them moves.

The owner, later the same day: the list of misplaced tooling and each item's state are tracked
on the infrastructure repository's side, in one plan there that pushes the tooling here. Its
coordinator re-swept and keeps that hand-off plan: 18 items, each with a state ladder (not
started, ported, deployed and proven, removed there), the failover tool first. Beyond the first
inventory it adds the dev machines' container-keeping pieces, the CI runners' ccy image builds,
and the upgrade and teardown plays that call `ccy-sessions`. This plan is the receiving end: it
ports and installs what that list names, and tells that coordinator each item's commit here so
the item's state moves there.

## Goals

- Each ccy or teamchat client tool runs from this repository's code (or the split
  repositories'), fed by the estate's inventory, and the infrastructure repository keeps only
  what names the estate.
- No gap: each tool is removed there only after ours is deployed and proven on the machines.

## Non-Goals

- The bus guests' server side (homeserver, firewall, accounts): estate infrastructure, stays.
- Estate inventory (session and token declarations, machine lists): stays as input.

## Rules every move keeps

- **New tooling is Go.** The failover tool is about 1800 lines of bash; it is ported to Go
  (with its behaviour suite as the parity oracle), not copied. The same holds for every other
  script over the bash limits.
- **Machine-facing names take `_ccy-`** ([#484](https://github.com/LongTermSupport/fedora-desktop/issues/484)):
  the failover tool arrives as `_ccy-session-token-failover`. A rename on a machine needs the
  old unit stopped, disabled and removed, proved `not-found`; the two cannot run at once (they
  share one lock), so retire-then-install is safe. The `_` name is the installed name only:
  its Go source directory takes a name without `_`, because the Go tool skips `_` directories
  ([Plan 00286](../00286-machine-only-command-prefix/PLAN.md) holds the convention).
- **Nothing install-specific** comes across: the infrastructure repository's estate names stay
  there as inventory passed in.

## Tasks

### Phase 1: the failover tool

- [x] ✅ **Task 1.1**: Port the failover tool to a Go command `_ccy-session-token-failover`, its
  behaviour suite carried over as tests (parity first, then the Go rules). Done in
  `lts-agentic-ccy` (its issue 149, since the ccy trees moved there: Plan 00270): the command
  `ccy-session-token-failover` (logic in `internal/tokenfailover`), installed as
  `_ccy-session-token-failover`, shipped in release v0.1.7 and every release since. It keeps
  each declared session, and its restore record, on a token its declaration permits that has
  usage left, and a session with no such token is exit 1 with a line naming the cause. It
  never reads a token's value and shares its state directory with the bash tool it replaces.
  The ccy side confirmed this from the code and its tests, not from a live run. Two cases the
  tool does not cover, neither in this plan's contract (the port of the bash tool's
  behaviour): a rejected token as a trigger (it moves a session on usage headroom only), and an
  acceptance run of a swap on a live session; Task 1.2's run on the machines is the
  acceptance.

- [x] ✅ **Task 1.2**: Install it, its user service and timer from this repository's ccy play,
  taking the session and token declarations as input; retire the old names on the machine.
  `play-claude-yolo.yml` installs `_ccy-session-token-failover` from the pinned release
  (`tasks/ccy-release-command.yml`, each architecture's sha256 in the pin) and writes its user
  service and timer. The timer is enabled only where `ccy_token_failover` is declared, at
  `ccy_token_failover_interval`. The old names (script and units) are retired only behind
  `ccy_token_failover_retire_old`, which defaults off while the infrastructure repository's
  play still installs and asserts them. `scripts/test-ccy-token-failover-play.bash` (gate
  `ccy-token-failover-play`) holds this. The run on the machines, and the switch of the retire
  flag, wait for the matching change on the infrastructure side. The tool's contract is
  `SPEC-ccy-session-token-failover.md` in this folder.

- [ ] ⬜ **Task 1.3**: The infrastructure repository's sessions task calls the installed copy
  for its usage verdicts (its one hard coupling), then removes its own tool once ours is proven.

- [ ] 🔄 **Task 1.4**: On a host the infrastructure repository's sessions play does not manage,
  this repository writes the failover's two inputs (C2), one writer per host.
  `play-claude-yolo.yml` renders both through the tested helper `helpers/ccy_failover_inputs`
  from the private host_vars `ccy_failover_tokens` and `ccy_failover_sessions` (an example
  with placeholders is in `localhost.yml.dist`) and writes them 0600. The helper refuses
  anything ccy's reader would refuse, and any listed token the host's pool does not hold. It
  checks only that a token file exists: an expired token passes here, and ccy finds it unusable
  at run time. The names reach the helper on stdin, never on a command line. The play's output
  shows none of them, except that a refusal names the one item that is wrong, on the operator's
  own console. The owner's order:

  - a seat outside the group: the shared token, then the group's tokens;
  - a group seat: the group's tokens only;
  - the reserve: listed nowhere.

  The host's own seat fills the gitignored host_vars from the order the estate gives, and
  re-orders the group by hand after each weekly reset, as the estate does. The play only
  renders. The failover stays off on such a host (no `ccy_token_failover`) until the pinned
  ccy picks the token whose limit resets soonest and has a reserve token. The same two
  host_vars entries feed the private-name guard: `play-git-hooks-security.yml` hands them to
  `qa-private-names pin`, which pins every token name (reserve included) and each session's
  name, whole and without its `ccy-` prefix, by the rule every learned name is held to. Left:
  the host seat's run of both plays, and a read-back of both files.

### Phase 2: the rest of the inventory

- [ ] ⬜ **Task 2.1**: Agree with the infrastructure repository's coordinator, item by item, what
  moves (sessions/restore client state, token copy, seat issue/place as seat verbs per #415 and
  #416, the Lightning client install, the runners' ccy shim and image tools) and in what order.
- [ ] ⬜ **Task 2.2**: One task per agreed move, each ending on the old copy's removal there.

## Success Criteria

- [ ] The failover timer on the machines is this repository's `_ccy-session-token-failover`,
  and the old one is gone.
- [ ] The infrastructure repository holds no ccy or teamchat client code, only its inventory.

## Delivery & Milestones

- This plan's tracking commit.
