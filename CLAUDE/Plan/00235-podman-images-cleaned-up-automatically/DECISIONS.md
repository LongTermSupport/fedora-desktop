# Plan 00235: Questions and Technical Decisions

Moved out of [PLAN.md](PLAN.md) to keep it under the size limit.

## Questions for the owner

Each has the default this plan proceeds on unless the owner says otherwise.

- **Q1** (SUPERSEDED by Q7's four weeks): How long may a `claude-yolo:<project>` image go
  unused before the timer removes it? Now **28 days** since it was created and last launched,
  never while any container uses it (Task 4.14). Cost of a wrong guess: one rebuild.
- **Q2**: Dangling volumes (30 now): remove automatically, or report only? Default: **report
  only** (count and names, in the timer's log and the health report). A volume is data; a
  dangling one may be a stopped project's only copy.
- **Q3**: Health thresholds. Default: a finding when `/` or `/home` has under **10% or under 50
  GiB** free, or there are over **50** unused dangling images, or the prune timer has not run
  successfully for **3 days**.
- **Q4**: May the deploy's first timer run clear the whole backlog without a dry run being
  read first? Default: **yes**: it removes only dangling, unused, rebuildable images, and the
  triage (Task 2.1) is the dry run's list.
- **Q5**: host_health is Python, and CLAUDE.md ports "a standalone Python CLI ... when it is next
  reworked". Default: **two probes added to the existing function are not a rework**; it stays
  Python. If the owner disagrees, the port is a plan of its own and Phase 5 waits for it.
- **Q6** (ANSWERED 2026-10-28): Old-range files in the store (F10, Task 4.7). The options were
  (A) a root step shifting files owned by 100000+k to the current range's start+k, and (B)
  `podman system reset`. The owner: "reset would nuke ALL podman? that is definitely not
  acceptable, we have lots of running ccy sessions eg this one. re own I guess? but maybe we
  can be a bit more clever than one decision for all - can the desktop level session properly
  triage and decide case by case? crap can be removed". So **B is rejected: no `podman system reset`, ever**. The host agent (the desktop-level session) triages and decides item by item:
  what is junk is removed, what is kept is re-owned (Decision 4, Task 4.7).
- **Q7** (ANSWERED 2026-10-28): A layer under a running container (its own, or one of its
  image's) is HELD: never re-owned or removed while the container runs. The owner: "can we TTL
  these? any ccy session not run for a while - when it is next run, its highly likely to be
  stale and need rebuilding. in fact - can we tag images somehow and auto prune stale images
  when the system ccy moves on? the ccy play itself could handle this action perhaps? ccy
  images are automatically kept up to date - stale image is deterministic in that sense WRT
  ccy. Other images - I'd suggest a TTL of 4 weeks and then we prune". So: HELD stays (a
  running container's layers are never touched); ccy images are labelled with the ccy that
  built them and removed once ccy moves on (Tasks 4.12, 4.13, Decision 5); other images go
  after four weeks unused (Task 4.14); the stopped sessions keeping stale images are reported,
  never removed (Task 4.15). Also on Q6's option B: "Remove it" (Task 4.16).

## Technical Decisions

### Decision 1: one Go command, three uses

**Context**: the self-prune, the timer and the gate's pairing all need "remove what nothing
uses", and the bash under `files/var/local/claude-yolo/` cannot grow (F9).
**Decision**: one Go command (`container-images`, a working name) with `before`, `replaced`
and `prune`; the bash calls it, the timer runs it, the gate recognises it. One rule, one home,
tested through fakes, as Plan 00192 did for vmtest's `prune-runs`.

### Decision 2: the timer lives in play-podman.yml

**Context**: the store is the engine's, shared by ccy, ccc, devtools and unifi.
**Decision**: `play-podman.yml`, which installs the engine for every audience, rather than
`play-claude-yolo.yml`, which a consumer install does not run. It imports `play-golang.yml`
for the build (the order `tasks/build-go-command.yml` requires).

### Decision 3: targeted removal after a build, a filtered prune on the timer

**Context**: `podman image prune` right after a build could take another build's in-flight
images.
**Decision**: after a build, remove only the ids that build's tags named before it; on the
timer, prune dangling images older than a day. Both leave anything a container uses.

### Decision 4: old-range files triaged and decided item by item, never a reset (Q6)

**Context**: the owner rejected `podman system reset` (running ccy sessions) and asked for the
host agent to decide case by case: junk removed, the rest re-owned.
**Decision**: the root half only reads and executes; every judgement is the user's half, in
Go, tested through fakes. `scan` (root) walks the store once (`-xdev`, a file vanishing
mid-walk is not an error) and sums, per store directory (`overlay/<id>`, `volumes/<name>`,
anything else), the paths whose uid is not 0, the user's, or the current subuid range, or
whose gid is not 0, the user's, or the current subgid range (either id unmapped, issue #563):
count,
owners, a few sample paths, size, and whether a volume holds data. `triage` (the user) joins
that with c/storage's records and podman's (`ps -a --external`, each container's volume
mounts, `volume ls`) into items, each with its owners and a proposed action:

- an image whose layers hold old-range files: REMOVE when no container uses it or an image
  built on it that is kept; RE-OWN when one does, or it is `claude-yolo:base`/`:latest`;
  HELD while a running container uses it
- a layer goes with its images (an apt `partial` directory inside it is never an item of its
  own): it is re-owned when any image using it is decided, and HELD while a running
  container's chain holds it
- a container's own layer: RE-OWN when stopped, HELD while running
- a volume: RE-OWN when a container mounts it, REMOVE when none does and it holds no data,
  ASK when none does and it holds data, HELD while a running container mounts it
- anything else (an `overlay/` directory no record names, a recorded layer no image or
  container uses): ASK
- an owner outside both ranges, or in the old range but past the end of the current range once
  shifted: LEAVE, offered leave only (root's shift has no place for it, and rootless podman
  cannot remove a layer it cannot map; re-owning those owners is a separate, deliberate step);
  an unattributed directory root may remove whole stays ASK (issue #562)
- each item is offered only the actions `plan` accepts for it, an image's remove included only
  when every image built on it may be removed too: one rule (`refusal`) decides both, held by
  `TestTriageOffersExactlyWhatThePlannerAccepts`

The host agent writes a decisions file under `untracked/` (one `remove`, `reown` or `leave`
per item, and the old range's start and size); `plan` refuses one that misses an item, keeps
an ASK, or would remove what a container uses or touch what a running container holds.
`reown` shifts each unmapped uid to `uid - old_start + new_start` (unmapped gids likewise;
a mapped id is kept), puts back
the setuid and setgid bits and the `security.capability` the chown cleared, and removes as
root only the unattributed directories decided `remove`; `remove` is podman's own unforced
`image rm`, `rm` and `volume rm`, after the re-own made their files the user's. A removal
always follows the re-own, so the store ends clean whatever podman refuses. The apply is
play-podman.yml's (IaC), behind the repair's busy guard; `old-range.bash` dry-runs the decisions
file at its fixed path and `old-range-apply.bash` applies it.

### Decision 5: a ccy image is stale once ccy moves on (Q7)

**Context**: ccy keeps its own images current (the in-place update, the play's rebuild), so an
image an older ccy made is replaced, not reused, the next time that project launches.
**Decision**: a label `ccy-version` set by every ccy build, and one rule, `container-images stale`, run by the build lock after every build: no age, no guess. It removes only project tags
no container uses; `:base`/`:latest` are ccy's to rebuild; a stopped container is the owner's,
so it is reported, not removed. Dangling stale images are left to the daily prune's P1.
Everything else falls to the four-week TTL, by creation time, since podman records no last use.
