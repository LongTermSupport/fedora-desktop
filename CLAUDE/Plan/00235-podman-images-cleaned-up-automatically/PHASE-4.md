# Plan 00235: Phase 4 task detail

Moved out of [PLAN.md](PLAN.md) to keep it under the size limit; PLAN.md keeps each task's
summary and status.

## Phase 4: The daily catch-all

- **Task 4.1**: Tests first, then the same command's `prune [--yes]`: a dry run unless
  `--yes`; removes dangling images used by no container and older than a day (so a build in
  flight is never touched), buildah working containers (command "buildah", never another "storage" container) older than a day; nothing at all while a ccy build lock is held; one --yes run at a time (a run lock); a success stamp `container-images.succeeded`, and Task 3.4's stale project tags; lists dangling volumes (count, names) and removes
  none; never calls `podman system df` (F8); appends each removal to
  `~/.local/state/fedora-desktop/container-images.log` (time, id, size, labels, why) only after
  the removal succeeded, and reports a failed one by name, exiting non-zero. `src-go/cmd/container-images`
  over `src-go/internal/containerimages` (P1-P8 in its package doc) and `internal/engine/store.go`;
  the podman output shapes it reads are in [subagent-reports/261028-prune-timer-built.md](subagent-reports/261028-prune-timer-built.md)

- **Task 4.2**: `play-podman.yml` (Decision 2) imports `play-golang.yml`, builds the
  command with `tasks/build-go-command.yml`, and installs `container-images-prune.service` and
  `.timer` (user scope, daily, `Persistent=true`; podman hard-coded on purpose, see below), modelled on
  `playbooks/imports/optional/common/play-container-watch.yml`; the service runs `prune --yes`. Until a prune has succeeded (its stamp) the play starts the service once, so the deploy itself clears the backlog (Q4).
  The timer prunes podman's store, which this play installs whatever `container_engine` names

- **Task 4.3**: `docs/` and `CLAUDE/ContainerEngines.md`: what is removed, when, where the
  log is, and how to see what the next run would remove (`container-images prune`)

- **Task 4.4**: The orphaned volume (Q2b), removed once by a root step in `play-podman.yml`,
  probe then remove. The probe finds it by its property, never by a hard-coded name: a volume of
  the user's rootless store whose data is owned by a uid that is neither the user's nor inside
  the user's current subuid range (read from `/etc/subuid`), and that no container (`ps -a`)
  mounts. The step removes each such volume's data as root and then its record as the user
  (`podman volume rm`), logs each removal (name, owner uid, size) to the play output and the
  retention log of Task 4.1, and fails on a removal that does not succeed; with no such volume it
  changes nothing. Tests first for the probe's judgement (a volume in range, out of range, in
  use). Acceptance (Task 7.1): `podman system df` exits 0 afterwards. NOT BUILT, and superseded
  by Task 4.7: Plan 00062 found 9 such volumes, one holding real database data, so no rule
  removes them; each is an item of the Task 4.7 triage, which proposes RE-OWN for a volume a
  container mounts, REMOVE for an unmounted empty one and ASK for an unmounted one with data,
  and the host agent decides

- **Task 4.5**: `tasks/podman-store-repair.yml`, imported by play-podman.yml before its
  first podman question and after the first prune: as root, removes each
  `overlay/tempdirs/temp-dir-N` and its `lock-N`, logging path and size; fails instead while a
  podman or buildah of the user removes or builds, or a lock there is held (`/proc/locks`)
  ([report](subagent-reports/261028-store-repair.md))

- **Task 4.6**: P6a: the prune stops at the first removal refused with permission denied
  in c/storage's tempdirs, names the cause and the repair once, and exits 1 (tests first,
  journalled)

- **Task 4.7** (FIX, Q6 answered: case by case, Decision 4): layers and volumes with
  files owned by host uids of the old range (100000+k) cannot be deleted rootless; each prune
  meeting one stops (P6a). The host agent triages them item by item and decides

  - **4.7a**: tests first, then `container-images old-range` (in
    `internal/containerimages`, beside the prune whose removal log it shares, O1-O15 in its
    package doc): `scan` (root, read-only:
    per store directory, the old-range paths, their owners and sizes), `triage` (the user:
    each item grouped by what owns it, with its proposed action, and the proposed decisions
    file), `plan` (the user: a decisions file checked against a fresh scan and podman's view),
    `reown --plan [--yes]` (root: the shift, setuid bits and file capabilities put back, and
    the unattributed paths decided `remove`), `remove --plan [--yes]` (the user: podman's own
    unforced removals, after a fresh look at podman, logged); package coverage 94.7%

  - **4.7b**: `old-range.bash` in this folder: the triage (report and proposed decisions in
    the run directory, under `untracked/`), then, when the decisions file exists at its one fixed
    path `untracked/plan-00235/old-range-decisions.tsv` (it names this install's images and
    volumes), the dry run of it; `old-range-apply.bash` runs play-podman.yml with that file.
    Neither takes an argument, so each is a plain meta-deploy.list entry (meta-deploy cannot
    pass one to a script entry). It builds the command from the checkout into the run
    directory; its read-only legs are `old-range-steps.bash`

  - **4.7c**: `tasks/podman-store-old-range.yml`, imported by play-podman.yml after the
    command is built and before the Task 4.8 probe, only when `podman_store_old_range_decisions`
    is given: the busy guard (factored out of the repair into `tasks/podman-store-busy-guard.yml`,
    which both use, with c/storage's own lock files: the store's, the record stores' and
    tempdirs'), then scan, plan, reown and remove (dry runs unless
    `podman_store_old_range_apply`), the repair in `always:`. The probe then finds nothing,
    writes the marker and starts the timer

  - **4.7d**: on the host: the host agent runs `old-range.bash` through meta-deploy, reads
    the report, copies the proposal to `untracked/plan-00235/old-range-decisions.tsv` and decides
    each ask, runs `old-range.bash` again for the dry run, then `old-range-apply.bash`. Done on
    the host (2026-10-30): the owner approved the decisions (remove 33 images and 8 empty
    volumes, re-own 4 images, 2 orphan layers and the browser-overlay postgres volume); the
    dry run at 784e4dace matched them; the apply at 9bd2a6528 re-owned all and removed 28 images
    and 8 volumes, then stopped on 5 images already gone (4.7e); the rerun at c832a1b2c found
    the rest gone, the probe clean: the store-clean marker written and the timer on. Its first
    prune removed 36 images (+14 GiB) and then failed on a tag already gone, with the play's
    start racing the timer (4.7f)

  - **4.7e** (FIX, host run of 4.7d at 9bd2a6528): re-own did everything; remove took 28
    images and 8 volumes, but 5 images failed "image not known", untagged parents podman had
    removed with an image earlier in the run, so remove exited 1 and the play stopped before the
    Task 4.8 probe. Now (O11, O15) a decided item the store does not have is done, not a failure:
    remove asks podman's `exists` (`engine.StoreHas`) before each removal ("already gone") and
    after a failed one ("removed with an earlier item", logged), never its error text; `plan`
    names a decided remove podman lacks, and a decided reown still present with no old-range
    file, as done, so a rerun of the same decisions plans nothing and passes. A reown podman
    lacks, a leave that is no item, and a remove still present stay refused. Report:
    `subagent-reports/261030-old-range-remove-gone.md`

  - **4.7f** (FIX, host run at c832a1b2c): `prune --yes` exited 1 on an image podman
    lists once per tag (two tags): the second round of its tags met an image its last tag had
    taken ("image not known"), so `container-images-prune.service` failed. Now every removal of
    the package (prune, old-range remove, replaced, stale) goes through one path, `removeItem`
    (P6b): after a failed removal podman's `exists` is asked (a tag by its name); gone is done,
    "removed with an earlier item" and logged; still there, the failure stands. And
    `play-podman.yml` runs the first prune and its repair before the timer is started: a due
    timer fired the service at once, the play's start returned without waiting, and the
    repair's busy guard failed on the running prune. Report:
    `subagent-reports/261030-prune-gone-and-timer-race.md`. Verified on the host at b1f27b22e
    (2026-10-30): the play started the first prune and waited for it, then the timer; the
    prune succeeded (the service is not failed) and the timer is on. In the same run,
    play-claude-yolo's image build and ccy's self-prune, live now that the store-clean marker
    exists, removed 14 project images no container used (3 built by an older ccy, 11 from
    before ccy labelled its images), each logged with its reason. Nothing in use went, and the
    cost is none beyond the rebuild each would make anyway: a project image is rebuilt when its
    base changes (`claude-yolo`, "Base image updated"), and the base had just been rebuilt.

  - **4.7g** (FIX, issue #562, Defence Before Fix): on a guest store, the triage offered
    remove for items with owners outside both ranges, and `plan` refused them. Class: a menu
    offers an action its executor refuses. One rule, `refusal`, now decides both what the
    triage offers and what `plan` refuses. Detector: `TestTriageOffersExactlyWhatThePlannerAccepts`
    runs `plan` on each action of each item and holds the offered set equal to the accepted
    set, a child's refusal refusing its parent's remove. It was red on five instances:

    - unshiftable items offered remove and reown;
    - used images and volumes offered remove;
    - held items offered remove and reown;
    - images whose child is used, or can only be left, offered remove.

    An unshiftable item is now LEAVE, with the reason; a stray directory root removes whole
    keeps remove. A used item keeps reown. The planner gains no remove for unshiftable items:
    root's shift has no place for their owners, and rootless podman cannot remove what it
    cannot map.

  - **4.7h** (FIX, issue #563, Defence Before Fix): after a cleanup, `podman system check`
    failed (rc 125) on a base layer the images of a running service share; its files held
    gids of the old subgid range, and the scan reported 0 items. Cause: the owner was judged
    by its uid alone (`aggregator.add` returned on `!foreignUID(e.uid)`, and `reownDir` did
    the same), so a path whose uid is mapped (container root, the user's own uid) and whose
    gid is not was never seen. Not the cause: the walk reads every path (nested ones too),
    and running containers' layers are attributed and HELD, not skipped. Class: an owner
    judged by its uid alone. The gid matters as much: a capability in a user namespace needs
    both ids mapped, so rootless podman cannot override the permissions of such a path, and
    `podman system check` fails on it.
    Detector: `TestEveryOwnerJudgeAgreesOnTheUidAndTheGid` holds the scan, root's re-own and
    the triage's unshiftable mark to one answer over uid and gid cases (gid only, uid only,
    both, unmapped outside the old range, past the current range's size), on a nested path;
    `TestASharedInUseBaseLayerWithOldGidsIsHeld` and `TestMoveShiftsOnlyTheUnmappedIDs` with
    it. Red on the old code (5 owner cases, 3 moves, the shared layer).
    Sweep: three more of the class. `move` required the uid in the old range (a gid-only path
    could not be re-owned) and kept an unmapped gid outside the old range; the triage's
    unshiftable mark passed over such gids; `tasks/podman-store-ownership-probe.yml` tested
    `-uid` only. Fix: one judge, `Owners.foreign(uid, gid)`; `move` keeps each mapped id and
    shifts each unmapped one; the scan records only unmapped uids and gids; the probe reads
    `/etc/subgid` and tests `-gid` too, and `scripts/test-podman-store-probe-race.bash` gains
    a gid-only case (red on the old probe). The layer is reported, its running image HELD
    and offered leave only, as issue #562's one rule requires.

  - **4.7i** (issue #563, open): the issue asks for a host-side check that the scan and
    `podman system check` agree on which layers hold old-range ids. It needs the check's
    output format (which line names a layer), which this container cannot produce (no real
    store may be touched here); the reporter holds the run's evidence. Proposed: an
    `old-range.bash` leg that runs `podman system check` (no `--repair`) and fails when a
    layer it names is no `overlay/<id>` of the scan.

- **Task 4.8**: `tasks/podman-store-ownership-probe.yml`, imported by play-podman.yml after
  the repair and before the timer: as root, `find -xdev -ignore_readdir_race -quit` looks in the
  store's overlay for a file owned by a uid other than 0, the user's, or the current
  `/etc/subuid` range. If one is found, the timer is stopped and disabled, the first prune is
  not run, and the play fails at its end ("the podman store holds files owned outside your
  subuid range (old range); the daily prune is held off until they are re-owned (Plan 00235
  Q6)"), with the store already repaired. On the host (2026-10-28) the probe never ran: its
  `/etc/subuid` regex was written `\\d` inside a Jinja string in YAML, which reaches the regex as
  a literal backslash, so it found no range and the assert failed the play before the timer was
  held off. The repair file's two regexes (the store-path guard and the held-lock inodes) had
  the same defect and silently never matched. All three now use single backslashes, the form the
  host agent proved on the host's Ansible with a read-only scratch play

- **Task 4.8a** (issue #152, Defence Before Fix): the probe reported a file a running
  container deleted during the walk, because `-ignore_readdir_race` makes every `-uid` test
  false for a vanished entry and so each negated one true. `-links +0` (quoted) now comes before
  the negations; rule [find-race-negated-stat-test](../../QA.md#find-race-negated-stat-test)
  (gate `qa-find-race.bash`, 1 instance in the tree) and `scripts/test-podman-store-probe-race.bash`
  (the probe's argv over a churning tree) defend it. Report: `subagent-reports/261105-find-race-negated.md`

- **Task 4.10** (Defence Before Fix): qa-ansible rule
  [regex-class-escape](../../QA.md#regex-class-escape), a letter escape that reaches the regex as
  a literal backslash (or `\b` as a backspace), counted per YAML style and Jinja context as
  regex-backref-escape counts; fixtures `tests/fixtures/ansible-regex-class-escape/`. Red on the
  tree before 0d1a61321 (the subuid and held-lock regexes), green after and on the live tree (0
  instances; the independent searcher found none more). The store-path guard is an assert
  `that`, which Jinja unescapes, so its `'\\s'` was already right and the rule is silent on it;
  `regex-escape-proof/render_three.py` renders all three on real Ansible for the host to confirm

- **Task 4.11**: triage.bash's "disk free and the store's location" leg failed on the
  host with a complete df output and no error line before its warning, so the failing command
  is not shown: make each leg name the command that failed. Its image count (podman info: 749)
  does not square with the morning's 694 less the 604 removed: count images the same way in
  every leg and run

- **Task 4.9**: the gate on ccy's self-prune and a manual prune. play-podman.yml writes
  `~/.local/state/fedora-desktop/container-images.store-clean` (the user's, 0644, the probe's
  time) when the Task 4.8 probe finds no foreign-owned file and removes it when it finds one.
  Without it `container-images replaced` removes nothing, says so once and exits 0 (R7), and
  `prune --yes` removes nothing and exits 1 (P9); a dry run lists and notes the missing marker
  (tests first, journalled; the lock suite's sandbox gets its own HOME holding the marker, and a
  case without it) ([report](subagent-reports/261028-clean-store-gate.md))

- **Task 4.12** (Q7): every image ccy makes carries `ccy-version=<CCY_VERSION>`: the
  builds of `:base` and `:latest` (`lib/common.bash` `build_container_with_hash`), a project
  image (`run_project_build`), the in-place update (`commit --change LABEL`) and the play's
  build of `:latest` (`tasks/claude-yolo-image.yml`, which now reads `ccy_version` for the label
  and for the Go front). CCY 3.103.0

- **Task 4.13** (Q7): `container-images stale [--lock F] [--yes] <ccy-version>` (S1-S6 in
  `internal/containerimages/stale.go`): a claude-yolo image whose `ccy-version` is older than
  the installed CCY_VERSION, or that has none, is stale; its project tags go when no container
  uses it and no image is built on it, never `:base`/`:latest`; the store-clean marker and the
  other build locks gate it as they gate `replaced`. `lib/image-build-prune.bash` runs it after
  `replaced`, inside the lock, so every launch's build and the play's build of `:latest` (run
  right after it installs a new ccy) apply it; one home, in Go

- **Task 4.14** (Q7, "other images ... a TTL of 4 weeks"): P2 generalised: a tagged image
  no container uses, podman counts none and no image is built on (no other image's RootFS
  layers start with all of its own), created over 28 days ago, is removed by the daily prune;
  Q1's 30 days for project images is now the same 28 (project images also need their last ccy
  launch over 28 days ago). Created is the age: podman records no last use of an image. Never
  `:base`/`:latest`, and an image built here that nothing builds again (`localhost/` other than
  a ccy project image, e.g. `claude-devtools`) is named and kept. Needs `ImageLayers` (one
  `podman image inspect --format json`) in `internal/engine`

- **Task 4.15** (Q7): a stale image a container uses is kept and so is the container; each
  stopped container keeping one is named on stderr and logged as a `held` line in
  `container-images.log`; running ones are named on stderr

- **Task 4.16** (owner: "Remove it"): play-podman.yml's opt-in `podman_storage_reset` block
  (stop every container, `podman system reset --force`) and its variable are gone; no play runs
  `podman system reset`. No QA rule: no existing rule home matches a command inside Ansible
  YAML cheaply (qa-ansible rules are each a spec expectation with fixtures); the owner's rule is
  recorded in Q6 and ContainerEngines.md
