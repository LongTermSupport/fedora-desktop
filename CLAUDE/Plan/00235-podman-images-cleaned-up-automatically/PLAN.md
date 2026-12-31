# Plan 00235: podman images cleaned up automatically

**Status**: In Progress (the first prune freed 299G, then broke the store; the repair and timer gate (4.5, 4.6, 4.8) are deployed; Phase 3 built, 3.3 void (ccdt removed); Q6 answered: no reset, old-range items triaged and decided by the host agent (Task 4.7, Decision 4), done on the host; Q7 answered: stale ccy images by label, other images by a four-week TTL (4.12-4.15, built); no play runs podman system reset (4.16))
**Created**: 2026-10-28
**Owner**: joseph
**Priority**: High

## Overview

The host's root filesystem (one btrfs for `/` and `/home`) reached 99%. Half the disk was the
rootless podman store: 694 images, 639 of them dangling (`<none>:<none>`), added at 100-250 a
month since July. Nothing in this repository ever removes an image. ccy builds and commits onto
fixed tags (`claude-yolo:base`, `:latest`, `:<project>`), so every rebuild and every daily
Claude Code update leaves the image the tag used to name behind, and no timer, play or
health check looks at the store. The owner's request: "we MUST have a proper podman cleanup
system ... with automated cleanup procedures"; "DO NOT JUST FIX THIS STUFF MANUALLY"; "the ccy
system itself needs pruning built in"; "and then some kind of catchall in the fedora health
report".

So four layers, each catching what the one before misses: ccy removes what its own build
replaced, the moment it replaces it; a daily user timer, installed by a play, removes dangling
images no container uses from any source; the host-health report says when the disk or the
store is over a threshold anyway; and a QA gate refuses a new image-building path that has no
cleanup. The existing backlog is cleared by that timer's first run on the host, through the
play. No step of this plan is a manual prune.

Supporting documents in this folder:

- [RESEARCH.md](RESEARCH.md): Facts F1-F10, hypotheses H1-H2, unverified premises, precedent
  (research report: [subagent-reports/261028-plan-research.md](subagent-reports/261028-plan-research.md))
- [DECISIONS.md](DECISIONS.md): Questions Q1-Q7 with the owner's answers, Decisions 1-5
- [PHASE-3.md](PHASE-3.md) and [PHASE-4.md](PHASE-4.md): full task detail for those phases

## Goals

- A ccy build or in-place update that replaces an image removes the replaced image when no
  tag names it and no container (running or stopped) uses it, and says so on stderr.
- A daily user timer removes dangling images no container uses, and buildah working containers
  an interrupted build left, logging each removal (id, size, labels) to the journal and to a
  retention log; it never removes a tagged image in use, nor any volume.
- The host-health report (panel and login message) names low disk free and an overgrown store.
- A QA gate fails on any image-building call site that is not paired with the cleanup.
- On the host, after the deploy: the backlog of unused dangling images is gone, and stays gone.

## Non-Goals

- Removing volumes. Dangling volumes are reported; the owner decides (Question Q2).
- Removing `claude-yolo:base` or `:latest`, or any image a container uses.
- Changing what ccy builds or when it rebuilds.
- The interactive `reclaim` tool (Plan 00062, Plan 00192's port): it stays the manual tool for
  everything else; this plan is the automation it lacks.
- Docker's store. The command and the timer hard-code podman, whose store is the subject (Docker is
  compatibility only, and DDEV owns its images).

## Tasks

### Phase 1: Research

- [x] ✅ **Task 1.1**: Every image-building path, the removal paths, the timer's home, the
  health probe's route, the Defence Before Fix rule
  ([report](subagent-reports/261028-plan-research.md))

### Phase 2: Triage on the host

- [ ] ⬜ **Task 2.1**: The host agent runs meta-deploy (this plan's `triage.bash --du`,
  read-only); F1-F4 re-measured, H1 and H2 settled from the report, the facts table updated
  (in [RESEARCH.md](RESEARCH.md))

### Phase 3: ccy removes what its build replaced

Detail: [PHASE-3.md](PHASE-3.md).

- [x] ✅ **Task 3.1**: Tests first, then the Go command `container-images` (Decision 1) with
  `before` and `replaced`; a failed self-prune never fails the launch
  - [x] ✅ cases: two containers of one project, a stopped container, `:base` under `:latest`,
    a failed build, an id another tag names
- [x] ✅ **Task 3.2**: `ccy_image_build_locked` records before the build and calls `replaced`
  after it, inside the lock (covers B1-B6); CCY 3.102.0, 3.102.1
- [x] 🚫 **Task 3.3**: B7: `play-claude-devtools.yml` runs `before`/`replaced` around its build.
  VOID: the owner decided on 1 Dec to remove ccdt and claude-devtools completely (commit
  119176f20: the play now only removes the old install), so B7 no longer exists
- [x] ✅ **Task 3.4**: Stale project images removed by the timer (rule P2), now 28 days (Task 4.14)

### Phase 4: The daily catch-all

Detail of every task: [PHASE-4.md](PHASE-4.md).

- [x] ✅ **Task 4.1**: Tests first, then `container-images prune [--yes]` (dry run unless
  `--yes`): dangling unused images over a day old, buildah leftovers, stale project tags, volumes
  listed never removed; nothing while a ccy build lock is held; each removal logged to
  `~/.local/state/fedora-desktop/container-images.log`
- [x] ✅ **Task 4.2**: `play-podman.yml` installs the daily user timer and service, builds the
  command, and runs the first prune itself (Q4)
- [x] ✅ **Task 4.3**: `docs/` and `CLAUDE/ContainerEngines.md` say what is removed and when
- [ ] ⬜ **Task 4.4**: The orphaned volume. NOT BUILT, superseded by Task 4.7 (each such volume
  is an item of its triage; the host agent decides)
- [x] ✅ **Task 4.5**: `tasks/podman-store-repair.yml` removes c/storage tempdirs as root
- [x] ✅ **Task 4.6**: P6a: the prune stops at the first permission-denied removal and names the
  repair
- [ ] 🔄 **Task 4.7** (FIX, Q6, Decision 4): old-range files triaged and decided item by item
  - [x] ✅ **4.7a**: `container-images old-range` (scan, triage, plan, reown, remove)
  - [x] ✅ **4.7b**: `old-range.bash` and `old-range-apply.bash` in this folder
  - [x] ✅ **4.7c**: `tasks/podman-store-old-range.yml` and the shared busy guard
  - [x] ✅ **4.7d**: run on the host (owner approved the decisions); store-clean marker written,
    timer on
  - [x] ✅ **4.7e** (FIX): a decided item the store no longer has is done, not a failure
  - [x] ✅ **4.7f** (FIX): one removal path (`removeItem`, P6b); the first prune finishes before
    the timer starts
  - [x] ✅ **4.7g** (FIX, issue #562, DBF): the triage offers only what `plan` accepts (one rule,
    `refusal`; test `TestTriageOffersExactlyWhatThePlannerAccepts`): an item owned outside both
    ranges is LEAVE; held items are offered leave only; used items, and images with a child
    that may not be removed, are no longer offered remove (they keep reown)
  - [x] ✅ **4.7h** (FIX, issue #563, DBF): a path is old-range when its uid OR its gid is
    unmapped (one judge, `Owners.foreign`, for scan, reown, move and the triage); a shared base
    layer under a running container's image is reported HELD; the ownership probe tests gids
    too. Detectors `TestEveryOwnerJudgeAgreesOnTheUidAndTheGid` and the probe test's gid case.
    Review fixes: the subgid range is read by login or uid, as subgid(5) keys it
    (`TestScanReadsTheSubgidRangeByLoginOrUid`); a scan of the old format is refused; the UniFi
    play's orphan check and Plan 00062's triage test the gid side too
  - [ ] ⏳ **4.7h-ccy** (issue #563, DBF): the same class in ccy's relabel
    preflight, which read the uid map only, so a workspace entry with a mapped uid but an
    unmapped gid still blocks the `:z` relabel. The code is ccy's and is fixed there
    (lts-agentic-ccy#287, released in v0.1.77); the pin is at v0.1.119, so a host has the fix once
    the first entry of `meta-deploy.list` has run there.
    The preflight's suite is ccy's too, so its copy here is deleted (Plan 00270 Task 4.4).
    Root problem: a check that asks who owns a file by its uid alone passes a file only whose
    gid is unmapped. What stops it coming back: the semgrep rule `find-owner-uid-only`
    (`scripts/qa-find-race.bash`), blocking and clean on this tree. It leaves out its own
    fixture and the plan records, as the rule beside it does: the owner agreed that a new blocking
    rule may skip its own examples and the old plan records.
  - [ ] ⬜ **4.7i** (issue #563): a host-side check that the scan and `podman system check`
    name the same layers (needs the check's output format from the reporter's evidence)
- [x] ✅ **Task 4.8**: `tasks/podman-store-ownership-probe.yml` holds the timer off while
  old-range files remain; its regexes fixed
- [x] ✅ **Task 4.8a** (issue #152, DBF): the probe no longer reports a file deleted mid-walk;
  rule `find-race-negated-stat-test`
- [x] ✅ **Task 4.10** (DBF): qa-ansible rule `regex-class-escape`
- [ ] ⬜ **Task 4.11**: triage.bash's disk-free leg must name the command that failed, and every
  leg must count images the same way
- [x] ✅ **Task 4.9**: the store-clean marker gates ccy's self-prune and a manual prune
- [x] ✅ **Task 4.12** (Q7): every ccy image carries `ccy-version`; CCY 3.103.0
- [x] ✅ **Task 4.13** (Q7): `container-images stale` removes project images an older ccy made
- [x] ✅ **Task 4.14** (Q7): the four-week TTL for other tagged, unused images (P2 generalised)
- [x] ✅ **Task 4.15** (Q7): a stale image a container uses is kept; stopped containers named
  and logged as `held`
- [x] ✅ **Task 4.16** (owner: "Remove it"): no play runs `podman system reset`

### Phase 5: The health report says so

- [ ] ⬜ **Task 5.1**: Tests first (`tests/helpers/host_health/test_probe.py`, a fake runner),
  then two findings in `helpers/host_health/probe.py` `collect`: free space on `/` and `/home`
  under Q3's thresholds; unused dangling images over Q3's count, or the prune timer not run
  successfully for three days. Counted with `podman images`/`ps`, never `system df`; a probe that
  cannot run is an `unchecked` finding, never silence. A failing prune service is already a
  failed-user-unit finding (F7)
- [ ] ⬜ **Task 5.2**: play-host-health-login-report.yml installs them; the panel and the login
  message show them like the other findings

### Phase 6: Defence Before Fix

- [ ] ⬜ **Task 6.1**: DBF: the rule `image-build-without-cleanup` (QA.md entry, in the patterns
  gate under `src-go/qa`): every `build`/`commit`/`bud`/`compose pull` of a container engine in
  tracked non-plan bash, YAML, Jinja or Go either runs inside `ccy_image_build_locked` or is
  followed in the same task or function by the command's `replaced`; red on the fixture and on
  B8 before Task 6.2 (B7 is gone with Task 3.3), green after; the independent searcher
  dispatched before the rule is written
- [ ] ⬜ **Task 6.2**: B8: the unifi play's `compose pull` paired with `before`/`replaced` (or, if
  `compose` re-tags across repositories the command cannot name, recorded in the rule as the
  timer's to sweep, with why)
- [ ] ⬜ **Task 6.3**: Plan 00192's defect-classes catalogue: class 17 gets this narrower rule
  as its defence for images

### Phase 7: On the host

- [ ] ⬜ **Task 7.1**: (`deploy.bash` runs play-podman.yml and `acceptance.bash` judges the timer
  parts; both queued) `deploy.bash` (changed-plays for play-podman.yml, play-claude-yolo.yml,
  play-host-health-login-report.yml) and
  `acceptance.bash`, queued in meta-deploy.list; acceptance: the timer is enabled with a next
  run; its first run succeeded and logged its removals; unused dangling images older than a day
  are 0; every container that existed before still has its image; `claude-yolo:base`/`:latest`
  exist; a `--rebuild=claude` launch of one project leaves no new unused dangling image; the
  health report's new findings are present or clean, judged against Q3; free space recorded
  before and after
- [ ] ⬜ **Task 7.2**: `triage.bash --du` again a week after Task 7.1: the dangling count stays
  near zero (F3's rate absorbed)

### Phase 8: Review

- [ ] ⬜ **Task 8.1**: qa-reviewer over the branch diff; every BLOCK and FIX-BEFORE-MERGE resolved
- [ ] FOLLOW-UP (review U3): acceptance prints podman's `until=24h` count beside a `before=` count, to confirm the filter's meaning
- [ ] FOLLOW-UP (review U5): decide whether a dead-code change to a shared package needs a CCY version bump
- [ ] FOLLOW-UP: the `StoreContainer.External` comment in engine/store.go names only buildah (left so as not to bump CCY here)
- [ ] FOLLOW-UP (self-prune review U2): on docker an in-place update's old `:latest` is the new one's parent, so every daily update prints "could not remove" and the image stays until a full rebuild; decide whether `replaced` should say so once instead of as a refusal

## Questions for the owner

Full text and the owner's answers: [DECISIONS.md](DECISIONS.md#questions-for-the-owner).
Defaults stand unless the owner says otherwise.

- **Q1** (superseded by Q7): project-image age, now 28 days
- **Q2**: dangling volumes are reported only, never removed
- **Q3**: health thresholds: under 10% or 50 GiB free, over 50 unused dangling images, timer
  not run for 3 days
- **Q4**: the deploy's first timer run clears the backlog without a prior dry run
- **Q5**: host_health stays Python
- **Q6** (answered): no `podman system reset`; old-range items decided case by case
- **Q7** (answered): ccy images removed once ccy moves on; other images after four weeks

## Technical Decisions

Full text: [DECISIONS.md](DECISIONS.md#technical-decisions).

1. One Go command, three uses (`before`, `replaced`, `prune`)
2. The timer lives in `play-podman.yml`
3. Targeted removal after a build, a filtered prune on the timer
4. Old-range files triaged and decided item by item, never a reset (Q6)
5. A ccy image is stale once ccy moves on (Q7)

## Success Criteria

- [ ] The tests above pass, and `./scripts/qa-all.bash` passes with the new rule
- [ ] `image-build-without-cleanup` red on its fixture and on B8 before its fix, green after
- [ ] `acceptance.bash` ACCEPTED on the host (Task 7.1), and Task 7.2's triage shows the count held
- [ ] No container lost its image; agent teams still launch (acceptance's container check)
- [ ] qa-reviewer findings resolved (Task 8.1)

## Risks & Mitigations

| Risk                                                         | Impact | Probability | Mitigation                                                                                                                                                                               |
| ------------------------------------------------------------ | ------ | ----------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| An image an agent-team member needs is removed               | H      | L           | `ps -a` checked first, podman's own refusal second; tests with two containers on one image                                                                                               |
| A build in flight loses its intermediate images to the timer | M      | L           | the timer's one-day age filter; nothing removed while a build lock is held                                                                                                               |
| A prune meets an old-range layer and breaks the store        | H      | M           | P6a stops at once; play-podman.yml repairs as root before and after, and holds the timer off (stopped, disabled) and fails while any such file remains (Task 4.8); Q6 is the lasting fix |
| The orphaned volume breaks the timer or the probe            | M      | M           | `system df` never called (F8); a test with that error shape                                                                                                                              |
| The lock's bash passes the 60-line limit                     | L      | M           | the Go command takes the logic; the lock's lines shrink if needed (Task 3.2)                                                                                                             |

## Delivery & Milestones

<!-- Curated milestones + delivery commit hashes only (git is the SSoT for
     "when" — do not add dates). The blow-by-blow activity log lives in
     JOURNAL/00235-Journal-YY-MM-DD.md — see CLAUDE/PlanJournalling.md. -->

- Plan, research and triage: branch `plan/podman-cleanup`
