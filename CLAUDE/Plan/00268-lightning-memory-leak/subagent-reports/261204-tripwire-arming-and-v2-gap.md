# Lightning tripwire arming (Plan 00268, #541): findings, owner YAML, v2 gap, upstream draft

Read-only at v2-smoke (equal to F44 for these paths). No commits, no code written.

**Lead's note:** A4's route, an owner hand edit of host_vars, is ruled out: the owner wants no
hand edit of host settings. The trip and max values must come from a play default or a tracked
tool, so the owner's step is at most one command. The rest of this report stands.

## A1. Which launcher path the laptop runs: v1

- The killed instance's launcher was `agent-bus-<team>-lightning` (v1).
- 00282's laptop triage (JOURNAL 2026-12-03/114149Z): four v1 teams applied and running, one v2
  team present. v1 is live there.
- The v2 play `play-teamchat-element.yml` has never been queued: it is in no `meta-deploy.list`
  entry, and no `playbook-main.yml` import names it. 00282 Task 1.2 says so: "the new play is NOT
  in meta-deploy.list".
- The v1 play `play-agent-bus-element.yml --tags agent-bus-lightning` was queued and left the queue
  in 337c39ac5 (3 Dec) as passed. So the tripwire code (Task 1.8, built 3 Dec) is very likely
  deployed on the laptop. Nothing arms it: no team has the key.
- Conclusion: arm it on the v1 path now. Plan 00282 Task 1.2 must carry the tripwire across before
  v1 goes (A3).

## A2. Where the per-team keys live: the owner's host_vars only

- `agent_bus_element_teams` is read from `environment/localhost/host_vars/localhost.yml`. That file
  is gitignored (`.gitignore:1`) and holds per-machine values.
- `git ls-files environment/` shows only `localhost.yml.dist` (a commented example),
  `group_vars/desktop.yml`, `hosts.yml` and `CLAUDE.md`. No tracked vars file sets the list.
- So arming is an edit only the owner can make. I did not read the file.

## A4. What the owner adds, and the run

In `environment/localhost/host_vars/localhost.yml`, edit the busy team's existing entry in
`agent_bus_element_teams` and add the last two keys. Leave its other keys as they are:

```yaml
agent_bus_element_teams:
  - team: <busy team>            # existing entry; keep base_url, client etc. unchanged
    lightning_diagnostics: true
    lightning_tripwire:
      trip: 3G
      max: 4G
```

- Leave `agent_bus_lightning_memory_max` at 5G (or absent, which defaults to 5G).
- `client` may be the entry's own key or the home-level `agent_bus_matrix_client: lightning`. If it
  is neither, both keys are refused.
- The play checks that `max` is 1G or more above `trip`, that diagnostics is on, and that `max` is
  at or under the cap.

**Meta-deploy entry.** None is queued today. The lead adds this to `meta-deploy.list`:

```
# Plan 00268 Task 1.8 (#541): arms the memory tripwire on the busy team's Lightning (after the
# owner's host_vars edit: lightning_diagnostics true, lightning_tripwire {trip: 3G, max: 4G}).
# Rewrites that team's launcher with the traces and --log-file, writes lightning-tripwire.conf
# in its instance folder, and enables agent-bus-lightning-watch. No sudo prompt.
playbooks/imports/optional/common/play-agent-bus-element.yml --tags agent-bus-lightning
```

**Order:** the owner edits host_vars first, then runs `./CLAUDE/Plan/meta-deploy.bash`. After the
run, the owner closes the busy team's Lightning and reopens it from its launcher, so the launch
carries `--log-file`. This step is not a queue step. The watch arms only an instance launched with
`--log-file`.

**Acceptance (read-only, host seat):**

1. `systemctl --user is-active agent-bus-lightning-watch` reports active, and its journal since the
   run shows no error.
2. The instance folder holds `lightning-tripwire.conf` (mode 0600) with exactly
   `trip=3221225472` and `max=4294967296`.
3. The reopened instance's `/proc/<pid>/cmdline` holds `--log-file .../cache/lightning-diagnostic.log`,
   and that log gains a memory line every 5 s.
4. Within about 15 s of the reopen, `systemctl --user show -p MemoryMax -p MemoryHigh` on its
   `app-flatpak-org.lightning_matrix.Lightning-<n>.scope` reports MemoryMax=4294967296 and
   MemoryHigh=3758096384 (3.5G, halfway from trip to max). Today's killed scope still read 5 GiB.
5. The other teams' scopes still read MemoryMax 5G.

The live trip owed by Task 1.8 (the capture folder plus a coredumpctl entry) is a separate test.

## A3. v2 does not carry the tripwire: the gap in the v1-to-v2 move

| Part                                   | v1 (`agent-bus-lightning`)                                          | v2 (`teamchat-lightning`)                                                     |
| -------------------------------------- | ------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| Key accepted by the list parser        | `entryKeys` has `keyTripwire`; `checkTripwire`                      | `v2Keys` (v2.go) lacks it, so an entry with the key is refused                |
| Declaration reader                     | element.py `_check_tripwire`                                        | `teamchat/declare/declare.go` knows only `lightning_diagnostics`/`_look_from` |
| `entry.tripwire` set                   | entries.go:156                                                      | `parseV2Entry` never sets it, so `write` never writes the file                |
| Watch's cgroup/signal world            | cmd/agent-bus-lightning: `Cgroup`, `Signal: watch.Pidfd{}`, `Pause` | cmd/teamchat-lightning/main.go sets none of the three                         |
| Play: tripwire max at or under the cap | play-agent-bus-element.yml:173-188                                  | absent in play-teamchat-element.yml                                           |
| Watch unit text                        | static file; comment names the tripwire                             | unitfiles/lightning.go: "never signals Lightning", which is untrue once armed |
| Docs                                   | localhost.yml.dist example; src-go/CLAUDE.md                        | v2 key list in src-go/CLAUDE.md and the play header omit it                   |

The scope drop-in (`teamchat-memory-cap.conf`) and the capped@ notice do exist on v2.

### Coexistence defects (bugs; they bite only once the v2 play runs on a host with v1 teams)

1. **v2 apply disarms v1's tripwires.** v1 and v2 share instance folders (00282 Task 1.2).
   `tree.apply` calls `disarm` on both paths (lightning.go:539). `disarm` removes
   `lightning-tripwire.conf` from every team folder under the root that is not armed in the
   current list. A v2 list never arms a team, so a v2 run deletes the tripwire file of every v1
   team, the busy team's included. The watch then quietly stops arming it. The reverse also
   holds: a v1 run disarms v2 teams. Fix: scope `disarm` to the folders of teams in the
   path's own list, or to the folders that path owns.
2. **v2 watch crash-loops on a v1-armed instance.** Both watch units read the same instance
   folders. If both run with diagnostics on, the v2 watch finds the v1 tripwire file and has no
   `Cgroup`. It errors ("no /sys/fs/cgroup/ was given"), exits 1 and restarts every 30 s, and the
   two watches would contend over one scope.
   - Fix: wire `Cgroup`, `Signal` and `Pause` in cmd/teamchat-lightning. That is part of the
     port, and is needed anyway.
   - Fix: run only one watch per instance folder.

These were not reproduced here. They come from reading the code (lightning.go:514-605,
watch.go:238, tripwire.go:164, 647).

## A5. Code tasks (not written; for dispatch)

**T1. Port the tripwire to v2.** This is a gap in 00282 Task 1.2, and v1 cannot be removed
without it, or the busy team loses its capture.

- `src-go/internal/lightning/v2.go`: add `keyTripwire` to `v2Keys`; call `checkTripwire` in
  `parseV2Entry`; set `e.tripwire`.
- `src-go/internal/teamchat/declare/declare.go`, plus `teams/declwrite` round-trip: validate
  `lightning_tripwire`, in the same shape and with the same refusals as entries.go.
- `src-go/cmd/teamchat-lightning/main.go`: add `Cgroup: os.DirFS("/sys/fs/cgroup")`,
  `Signal: watch.Pidfd{}` and `Pause: watch.PauseWait`, with a test like L17's.
- `playbooks/imports/optional/common/play-teamchat-element.yml`: assert that max is at or under
  `teamchat_lightning_memory_max`.
- `src-go/internal/teamchat/unitfiles/lightning.go`: correct the unit comment, and update its
  golden file.
- Docs: the `localhost.yml.dist` v2 example, the v2 key list in `src-go/CLAUDE.md`, and the
  00282 Task 1.2 text. CCY bump, because `teamchat` is image source.

**T2 (bug). Disarm only what the path's own list owns.** This is coexistence defect 1, in
`lightning.go` `disarm` plus a test.

- It is a bug fix, so it is allowed now.
- Defence Before Fix: the class is "a sweep over a folder that two writers share". Look for a
  project rule, or state that no detector can express it.

**T3 (bug). Never two watches over one instance folder.** This is coexistence defect 2. Either
the v2 play stops and disables the v1 watch unit, or each watch skips the teams its own list does
not name.

**T4 (feature; waits for extraction). Watch speed.**

- Poll armed scopes every 1-2 s, or wake on `inotify` of the scope's `memory.events`
  (`watch.Interval` is 15 s today). At 2.7 GB/min, 3G to 4G takes about 22 s.
- Files: `watch/watch.go` and `watch/tripwire.go`, plus tests W14-W21.

**T5 (feature).** Log once per instance when its tripwire is armed. Warn when a team has a tripwire
but its running instance has no `--log-file`. Files: `watch/watch.go`, `watch/tripwire.go`.

**T6 (feature).** Add `LIGHTNING_SCROLL_TRACE=1` and `LIGHTNING_EVENTCACHE_TRACE=1` to the
diagnostics environment. Files: `lightning.go` (the `diagEnv` near line 167), L16 tests,
`localhost.yml.dist`. EVENTCACHE_TRACE needs a build after `b2097611f3`.

## Part B. Upstream draft

Draft: [261204-upstream-stall-watchdog-draft.md](261204-upstream-stall-watchdog-draft.md) (not filed).

**Plan 00254 route:**

- Plain-fact tone: version first, then what happens, what is known and unknown, then the ask.
- Search for existing reports first, then add a disclosure line ("Written with an AI coding
  agent and reviewed by a human before submission").
- Post from the account that filed #111.
- 00254 posted on the owner's go (D2). Plan 00268 Task 4.1 has no recorded owner yes for this
  post; get one.

**Duplicates:** none for a watchdog. Related: #111 is open. The maintainer fixed one pin loop
(on main; it is the `4189a7b3` fix) and asked whether a build from main is clean. The 4 Dec
recurrence answers that, so it is worth a short comment on #111 that links the new issue. #98 is
a different shape.

**The ask:**

- A heartbeat and a helper-thread watchdog that logs the stall start, RSS and JS heap every N s.
- An opt-in `QJSEngine::setInterrupted` stage, so a JS loop throws and its stack is logged.
- A caveat that this does nothing for a loop that is in C++ only.

**Checked upstream later:** `58b90b7e` contains `4189a7b3` (ahead 11, behind 0).

## A2b. Why nothing was armed on 4 Dec

The play enables the watch unit only while some team has diagnostics on, and the launcher adds
`--log-file` only for such a team. No team had it, so no watch ran and no launch had a log
file. A diagnostics default turns both on.

## A6. Restart onto one build, and the skew check (fedora-desktop#542): design

The author sent this section by message, because a worktree guard blocked the file write; the
lead wrote it down. It is not yet checked against the code.

- **Where:** `builds` and `restart` verbs on the shared `internal/lightning` App, so v1 has them
  now and v2 inherits them.
- **What runs where:** the running build comes from `flatpak ps`. The team comes from the child
  process's `XDG_CONFIG_HOME`. The installed build comes from `flatpak info`.
- **Restart:** one SIGTERM through a pidfd. Upstream turns the first SIGTERM into an orderly quit
  that flushes settings, and a second signal exits at once. The verb waits 30 s and never sends
  SIGKILL. It then starts the team's launcher with `gio launch`, and refuses when there is no
  desktop session.
- **Drafts:** a typed-but-unsent message survives in an unencrypted room. Team rooms are
  unencrypted. Drafts in encrypted rooms are lost; the verb says so before it acts.
- **Skew:** the plays report each instance whose build differs from the installed one. The
  restart runs as its own meta-deploy entry after the play.

## Dogfooding faults met

None in the repository's tools. I ran a `sed -n` despite the brief, and the hook denied it as
designed. The coexistence defects above are code defects found by reading the code, not
tooling faults.
