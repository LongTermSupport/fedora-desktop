# The busy team's instance OOM-killed at its 5 GiB cap, 4 Dec 13:34:22Z

Read-only analysis from the repository (F44 content) and the laptop host seat's evidence as
relayed by the coordinator (**unchecked** here). Install-specific names are kept out: "the busy
team's instance".

## Evidence as given (unchecked)

- 13:34:22Z: kernel OOM kill of the busy team's Lightning (local build `lts-local`,
  58b90b7e7b0a) in its app scope, MemoryMax 5 GiB, MemorySwapMax 0; 4.6 GB anon at the kill. The
  capped@ OnFailure unit fired (so Task 1.9 worked as designed).
- `idle trim:` journal lines: RSS 632-637 MB every 5 min, last at 13:30:20Z.
- Up 2 d 4 h (so launched about 2 Dec 09:30Z). Two other instances ~650 MB still run. Host had
  67 of 96 GB free.

## 1. The tripwire: what it does, and why it did not catch this

What the code does:

- Poll interval: `watch.Interval = 15 * time.Second`
  (`src-go/internal/lightning/watch/watch.go:113`), wired by `IntervalWait`
  (`src-go/internal/lightning/lightning.go:220`).
- Which instances it watches: only a `lightning-matrix` process whose argv carries
  `--log-file <Instances>/<team>/cache/<LogName>` (`watch.go:259-295`, W4). That flag is
  added only by a team's `lightning_diagnostics: true`, and only at that instance's **launch**.
  An instance launched without it is invisible to the watch, whatever the host_vars say later.
- Armed only when the team's `lightning-tripwire.conf` exists beside the instance
  (`tripwire.go:164-193`, `watch.go:238-246`), written by `agent-bus-lightning apply` from the
  team's `lightning_tripwire {trip, max}` key (`lightning.go:570-572`, L20). The key is accepted
  only on a team with `lightning_diagnostics: true` (`lightning.go:26`), and the play refuses
  a max above the 5G cap (`play-agent-bus-element.yml:174-188`).
- When armed, each look sets the scope's MemoryMax to `max` and MemoryHigh to halfway between
  trip and max (`tripwire.go:107`, `keepLimits` `tripwire.go:230-251`), logging
  "agent-bus-lightning watch: tripwire on <scope>: trip line ..., MemoryHigh ..., MemoryMax ..."
  on the watch's stderr (`tripwire.go:249`).
- Trip line: memory.stat `anon + shmem` >= trip (`tripwire.go:257-276`); MinMargin 1 GiB
  between trip and max (`tripwire.go:34`, `:98-103`). Suggested values 3G/4G
  (`environment/localhost/host_vars/localhost.yml.dist:291-296`).
- What it records on a trip (`watch.go:64-84`, W17-W20; `tripwire.go:308-335`): a folder
  `<team>/cache/lightning-tripwire-<UTC>-<pid>/` (0700) with summary.txt, status,
  smaps_rollup, maps-counts.txt (all/memfd/QtQml mappings), fds.txt, threads.txt, cgroup.txt,
  log-tail.txt (last 1 MiB of the diagnostic log), slow-lines.txt; then SIGABRT for a core
  (systemd-coredump), SIGKILL after a 15 s grace, end.txt, coredump.txt, and a critical
  desktop notification.
- The unit `files/home/.config/systemd/user/agent-bus-lightning-watch.service` is enabled by
  the play only while some team has `lightning_diagnostics: true` (unit comment lines 4-10;
  `play-agent-bus-element.yml:384-396, 500-502`).

Was it in place for this instance? Almost certainly not armed:

- **The scope's MemoryMax was 5 GiB.** An armed tripwire sets MemoryMax to the team's `max`
  (at most the cap, 4G suggested) and a MemoryHigh below it, every 15 s. A scope reading
  MemoryMax 5 GiB at the kill means `keepLimits` never ran on it (unless `max` was set to
  exactly 5G, which leaves no room above the cap and is not the suggested value). Strong
  inference, not proof: the host seat should confirm MemoryHigh (step 4 below).
- **Deploy timing.** The tripwire was built 3 Dec 05:04Z (commit c4b768dae) and queued in
  `meta-deploy.list`; it ran on the laptop in the meta-deploy run at F44 2172bc9e0, whose
  passed entries were pruned at 3 Dec 11:42Z (commit 337c39ac5). The instance was launched about
  2 Dec 09:30Z, **before** that deploy. The watch reads the tripwire file each look, so it would
  still arm an already-running instance, but only if that instance had been launched with
  `--log-file` (diagnostics on, Task 1.4/1.7 deploy earlier). Whether it was is unknown here.
- **Owner values never recorded.** The plan's journal (2026-12-03 050415Z) ends "Owner: the
  per-team trip and max (3G/4G suggested)" as owed, and PLAN.md Task 1.8 is still open with "a
  live trip owed on the laptop". Nothing in the repo records that the busy team's host_vars
  entry got `lightning_tripwire` (host_vars is not tracked; the seat must check).

So the likeliest reasons, in order: (a) no `lightning_tripwire` key on the busy team (owner
values still owed); (b) the instance was not launched with `--log-file` (diagnostics not on, or
set after its launch), so the watch never looked at it; (c) the watch service not
enabled/running. Each is checkable read-only (section 4).

Would it have tripped if armed with 3G/4G? Probably, but the margin is thin:

- 4 GB rose in at most 242 s (13:30:20Z to 13:34:22Z), at least ~1 GB/min. The 25 Nov runaway
  grew about 2.7 GB/min (`tripwire.go:30-31`). At 2.7 GB/min, trip line 3G to MemoryHigh 3.5G is
  about 11 s and to the 4G max about 22 s unthrottled. A 15 s poll lands in that window most of
  the time, and MemoryHigh's reclaim throttling (no swap, so anon cannot be reclaimed and the
  task is slowed) stretches it. A faster allocation burst, or a slow look (the capture reads
  smaps_rollup of a process with ~150k mappings before the stop), could lose the race and the
  kernel kill comes first, leaving no core.
- Improvements to consider (not built): poll armed scopes faster (1-2 s; reading three cgroup
  files is cheap), or be woken by the kernel: inotify on the scope's `memory.events` (the kernel
  sends a modify event when the `high` count rises) so the capture starts on the first MemoryHigh
  breach rather than at the next 15 s tick.

## 2. Does this fit the known runaway?

Known (RESEARCH.md section 8, 8.1, 8.3; journal 2026-12-02): not a slow leak. The 25 Nov
instance was flat at 607-672 MB (idle-trim lines, every 300 s) for 12,800 s, then the event loop
stopped after the 17:09:12Z idle trim and memory grew ~74 GB in at most 2,760 s, almost all
QML/JS heap (153,465 `/memfd:unknown-usage:QtQml` mappings, 3,795 JSGCHeap). Leading hypothesis
H8: a synchronous runaway on the GUI thread in QML/JS, triggered by one event shape or UI action
(candidate: a questions-room `m.thread` post plus a read-state change; H8a: work deferred to
idle, i.e. the trim). Healthy instances: 0.4-0.78 GB, busy days up to 2.2 GB.

This incident fits that shape closely: same busiest team, flat ~635 MB, last log reading an
idle trim, then a multi-GB climb in minutes. With the cap at 5 GiB it was simply cut off at
4.6 GB anon instead of reaching 74 GB.

Caution on "no journal line in between": the idle-trim line comes only every 300 s, so the next
one was not due until about 13:35:20Z, after the kill. Silence from 13:30:20Z to 13:34:22Z does
**not** by itself show the event loop stopped. Other lines (thread subscription start/stop,
notification sounds, `qt.qpa.wayland.textinput`, the 300 s search-index sweep, SLOW sync lines
if diagnostics were on) decide it: any line from the GUI thread after the climb began argues
for a burst that completes, none argues for H8.

A burst (not H8) remains possible and must be ruled out: a very large image decoded (a single
20k x 20k RGBA image is 1.6 GB, and Qt may hold several copies), a history backfill of a large
thread root, or a big timeline model rebuild. The discriminator is what the memory was:
QtQml/JSGC (H8) against image buffers or Rust/SDK heap (burst). There is no core (kernel kill),
so the kernel's own OOM report and the bus host's event shapes are the evidence left.

This is a different build (local `lts-local` 58b90b7e7b0a, Plan 00276) from the 25 Nov one
(seat read 0.10.7, app-commit 51e71f77662d), so the bug survived into it, or a new one exists.

Idle trim: `malloc_trim(0)` after 60 s idle, logging `idle trim: resident <before> -> <after> MB` (RESEARCH.md lines 148-152, 434-443). It returns freed heap only; it cannot slow a runaway
and it has no limit. Its 300 s cadence is the only memory curve without diagnostics, which is
why the climb was invisible. It is also H8a's suspect: 25 Nov died right after a trim line; here
the last line is a trim 4 min before the kill (the seat should check whether any trim ran
between, e.g. at 13:31-13:34Z, since trims also run on idle, not only every 300 s).

## 3. Is 5 GiB right? Keep it.

- Healthy instances sit at 0.4-0.78 GB; the busiest day seen was 2.2 GB. 5 GiB is 6-8x steady
  and 2.3x the busiest legitimate peak: no false kill has been reported.
- The runaway has no ceiling (74 GB on 25 Nov). Raising the cap only delays the kill and lets one
  instance take more of the host first; it buys no evidence, because a kernel kill leaves no
  core either way.
- The cap did its job: one instance died, the host (96 GB, 67 free) and the other two instances
  were untouched, unlike 25 Nov, when systemd-oomd also killed Firefox.
- What is missing is capture, not headroom: arm the tripwire on the busy team with trip 3G, max
  4G (inside the 5G cap, as the play requires), so the next runaway is caught at 3G with its
  maps, threads, log tail and a core. Only if the seat's evidence shows a legitimate, completing
  burst (an image or backfill that peaks and returns) near 4-5 GB should the cap be raised, and
  then the tripwire values with it.

## 4. What to read next (read-only, laptop host seat)

The seat's session refuses commands naming the Flatpak app id, so these use globs and the
journal; anonymise team names, scope numbers and paths before anything reaches a tracked file.
Times are UTC. Replace `<SCOPE>` with the failed scope unit's name from command A.

```bash
# A. The kill and the scope's own accounting (memory peak, CPU used), 4 Dec.
journalctl --user --no-pager -o short-iso --since '2026-12-04 13:25:00 UTC' --until '2026-12-04 13:40:00 UTC' \
  | grep -i -E 'app-flatpak|oom|killed|consumed|memory peak|capped|failed' | cut -c1-260 | cat
# B. The kernel's OOM report: anon-rss / file-rss / shmem-rss and pgtables of the killed task.
#    Large pgtables against anon points at many mappings (the QtQml memfd signature, H8).
journalctl -k --no-pager -o short-iso --since '2026-12-04 13:33:00 UTC' --until '2026-12-04 13:36:00 UTC' \
  | grep -i -E 'oom|killed process|memory cgroup|anon|pgtables' | cut -c1-260 | cat
# C. Every line Lightning wrote in the window (counts by shape, no bodies): any GUI-thread line
#    after about 13:31Z means the event loop kept running (a burst), none fits H8.
journalctl --user --no-pager -o short-iso --since '2026-12-04 13:20:00 UTC' --until '2026-12-04 13:35:00 UTC' \
  | grep -i -E 'lightning|qt\.|qml|idle trim|SLOW|sweep|thread subscription' | cut -c1-160 | cat
# D. Was the tripwire armed, and did the watch run? (unit state, its log, a capture folder)
systemctl --user is-enabled agent-bus-lightning-watch.service | cat
systemctl --user status agent-bus-lightning-watch.service --no-pager | cat
journalctl --user -u agent-bus-lightning-watch.service --no-pager -o short-iso --since '2026-12-02 00:00:00 UTC' | cut -c1-260 | cat
ls -la ~/.var/app/*Lightning*/teams/*/lightning-tripwire.conf 2>&1 | cat
find ~/.var/app/*Lightning*/teams -maxdepth 3 \( -name 'lightning-tripwire-*' -o -name 'lightning-watchdog.log*' -o -name 'lightning-diagnostic.log*' \) -printf '%s %TY-%Tm-%TdT%TH:%TM %P\n' | cat
# E. Whether the surviving instances were launched with --log-file (diagnostics on) and their limits.
for p in $(pgrep -f '[l]ightning-matrix'); do echo "== $p"; tr '\0' ' ' < "/proc/$p/cmdline" | grep -o -E -- '--log-file[= ][^ ]*' | awk -F/ '{print "log under team: " $(NF-2)}'; cat "/proc/$p/cgroup"; done
systemctl --user show 'app-flatpak-*Lightning*.scope' -p Id,MemoryHigh,MemoryMax,MemorySwapMax,MemoryPeak --no-pager | cat
# F. The busy team's diagnostic log, if it exists: its tail window as counts, no bodies.
#    (<log> from D; only lines stamped 13:25-13:35Z)
grep -E '13:(2[5-9]|3[0-5])' <log> | awk '{s=substr($0,1,100); gsub(/[0-9]+/,"N",s); print s}' | sort | uniq -c | sort -rn | awk 'NR<=40'
# G. Any core (none expected after a kernel kill; one would mean the tripwire or a crash fired).
coredumpctl list --since '2026-12-04 13:00:00' --no-pager 2>&1 | cat
```

On the bus host (the admin seat, `bus-host-commands.md`, read-only, no bodies): the event
shapes of the busy team's three rooms from 13:20:00Z to 13:35:00Z on 4 Dec: type, time,
relation (`m.thread`, `m.replace`), thread root, size, and any `m.image` or file with its declared
size and dimensions. Compare with 25 Nov's 8.3 table: a thread post or a large image/thread root
just before 13:31Z names the trigger.

Then, away from the laptop (Plan 00268 Task 2.3): replay that window's shapes against a
Lightning in the reproduction, with the tripwire armed and a faster poll, to catch the climb with
a core.

## 5. Recommendations

1. Owner: set `lightning_diagnostics: true` and `lightning_tripwire: {trip: 3G, max: 4G}` on the
   busy team (keep the 5G cap). The tripwire code is already deployed (the 3 Dec run), but the
   host_vars key needs `play-agent-bus-element.yml --tags agent-bus-lightning` queued again in
   `meta-deploy.list`. Then close and reopen that instance (diagnostics take effect only at
   launch).
2. Code (Task 1.8 follow-up, test first): for armed instances, poll faster or wake on the
   scope's `memory.events` change; have the watch log "armed on <scope>" once per instance so the
   journal shows coverage; and consider making the watch warn when a team has a tripwire but its
   running instance has no `--log-file` (the silent gap in reason (b)).
3. Keep the 5 GiB cap.

Posted as the analysis comment on fedora-desktop#541.

## 6. Later evidence from the host seat (unchecked), and what it changes

The seat reports:

- anon was 4.81 GB at the kill, and 4.78 GB of it was `inactive_anon`.

- total-vm was 11.4 GB.

- The faulting task was the app itself, in an anonymous page fault.

- at-spi2 marked the window unresponsive 7 s before the kill.

- Nothing else ran on the laptop from 13:00 to 13:35.

- The dead instance ran the 2 Dec export (upstream 58b90b7e7b0a). The relaunch runs the 3 Dec
  export (given as 20e5bc9e).

- **inactive_anon ≈ anon.** Since Linux 5.9 a new anonymous page starts on the inactive list.
  It moves to the active list only when it is used again. So the 4.8 GB was written once and
  never read again. That looks like a loop piling up data it never uses, which fits H8. A
  working set, such as an image being drawn, would have been used again. This is an inference,
  not a measurement.

- **Faulting task is the app itself.** The OOM record names the faulting thread. The GUI thread
  has the process's name; named workers (`tokio-runtime-w`, `QSGRenderThread`) show their own.
  So the allocating thread was most likely the GUI thread. A worker that never set a name would
  look the same, so this is likely, not proven.

- **Unresponsive 7 s before the kill.** The GUI thread had stopped answering, so the event loop
  was blocked, as on 25 Nov. With the two points above, this is H8 again, cut off at the cap. A
  burst that finishes would leave the loop answering.

- **Nothing else ran.** The trigger is inside the instance: an event, a timer, or idle-deferred
  work (H8a). Whether the window was in use is still unknown, and it matters for H6.

- **total-vm 11.4 GB:** this means little without a healthy instance's `vsz` to compare against.

Upstream between the builds (from `gh api` on the public repo, commit titles only, no code read):

- Plan 00276 pinned `58b90b7e` because it carries `4189a7b3`, upstream's fix for
  lightning-matrix/lightning#111, the thread-open freeze. So the dead build **already had the
  #111 fix**.
- Upstream `main` at 3 Dec 19:19Z is 1,935 commits ahead of `58b90b7e`.
- `20e5bc9e` resolves neither upstream nor in the local fork, so the 3 Dec build's base is
  unconfirmed.
- No title says it fixes a runaway, freeze or leak. These touch the suspect areas, each checked
  as a descendant of `58b90b7e`:
  - `9f5e8fb847` keeps thread views single-owned.
  - `173e7cf47a` keeps several timelines open, each with its own generation.
  - `8ffb1bbc19` and `ea903119e2` cut reply and thread-preview model churn.
  - `be043543b8` skips destroyed rows when a drag selection clears: the `applyDragSelection`
    TypeErrors.
  - `1758d2113f` adds an image compact grid.
  - `01a6225db9` and `87ba38d8b1`/`a9cbd92151` are Rust or account-level memory bounds, unlikely
    to matter for H8.
  - `b2097611f3` adds the opt-in `LIGHTNING_EVENTCACHE_TRACE`.
- Treat the relaunched build as exposed until the tripwire is armed.

Logs the host seat cannot read inside the sandbox:

- Lightning's stderr already reaches the user journal.
- `lightning_diagnostics: true` puts the diagnostic log in the instance's folder under the
  user's home, where the host can read it (with a glob path that does not name the app id). It
  gives a memory line every 5 s and SLOW lines, and the tripwire copies its last 1 MiB.
- Add `LIGHTNING_SCROLL_TRACE=1` and, on builds with `b2097611f3`, `LIGHTNING_EVENTCACHE_TRACE=1`
  to the launcher's diagnostics environment (L16; test first).
- Nothing gives the JS stack during the runaway. The tripwire's core holds the native stacks.
  The real fix is an upstream request, by the Plan 00254 route, for a GUI-thread watchdog: a
  helper thread that notices a stalled event loop and logs the QML engine's JS stack and heap
  size. The stall tracer reports only once a stall ends, and this one never ends.
