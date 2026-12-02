# Q20: clues from the OOM, Lightning's logs, and a debug mode

**The incident already gave the big clue.** Lightning logs to stderr, and that lands in the user
journal, where the laptop's host seat found it (RESEARCH.md section 8). Memory was flat at about
650 MB for 12,800 s. Then, at about 17:09Z, the GUI event loop stopped and the QML/JS heap grew by
about 74 GB in at most 2,760 s. This is not a slow leak. It is a runaway on a stuck GUI thread,
most likely set off by one event or one action at 17:09Z.

**What the incident left behind** (the laptop's host seat, 2026-12-02, Task 1.5; detail in
RESEARCH.md 1.1):

- **The journal still holds the killed instance's whole log**, although the laptop has
  rebooted since. Read it by time, not by boot.
- **Its memory curve is there and is flat.** 38 `idle trim:` readings from 13:37:00Z to
  17:09:12Z: 607 to 661 MB after each trim, 811 MB at most before one. The last line is at
  17:09:12Z, then nothing until the kill.
- **oomd's lines are there:** the kill at 18:08:56Z at 84.7G, with pressure 85.55%. Firefox was
  killed 15 min 34 s earlier at 8.5G. oomd gives no breakdown of the memory.
- **No stall or repeat-summary line** from Lightning in the window, as expected: its stall
  tracer was off, and it logs a stall only when the stall ends.
- **No launch log from ccy-teams** exists on the laptop, so the journal is the only log.
- **For comparison, a healthy instance today** holds 0.68 to 0.78 GB, grows under 5 MiB in
  3,600 s, and its QML JS heap is 30 MB. The runaway's 80 GB was that heap.

**NOT COLLECTED:** systemd's CPU and peak accounting of the killed scope, whether "Keep a
diagnostic log" was on, and the event store's size. The seat's session refuses any shell
command that names the Flatpak app id, and it ran unattended. The coordinator puts this to
the owner; the commands are in [laptop-commands.md](laptop-commands.md) section 10.

**Still to read** (read-only):

- **The busy team's room events, 17:00-17:15Z**: now read by the bus host's admin (shapes only).
  The first candidates are a questions-room thread event at 17:06:16Z and its read-state
  marking, or work deferred to the idle trim at 17:09:12Z (RESEARCH.md 8.3).

**Lightning's debug modes.** Each is an environment variable or a flag. None logs message
content or tokens. Detail and costs: RESEARCH.md 7.1.

| Mode                              | Gives                                        | Cost                       |
| --------------------------------- | -------------------------------------------- | -------------------------- |
| `LIGHTNING_SCROLL_MEMORY_TRACE=1` | RSS and timeline rows, every 5 s             | about 2 MiB per 86,400 s   |
| `LIGHTNING_SYNC_TRACE=100`        | a line per event slower than 100 ms (its id) | only on slow events        |
| `LIGHTNING_SCROLL_TRACE=1`        | why each memory trim ran or not              | a line per check, 120 s+   |
| `LIGHTNING_GUI_STALL_TRACE=1`     | GUI stalls, logged only when the stall ends  | only on stalls             |
| `--log-file <path>`               | a copy of the log                            | 32 MiB, then one `.1` file |

Not for live use: `LIGHTNING_RUST_LOG` at debug level and Qt's garbage-collector statistics.
Both are heavy. There is no heap dump.

**Recommendation: yes, run the busy team's instance traced from now on.** Use memory tracing and
a line for each slow event, logged to a file:

```text
LIGHTNING_SCROLL_MEMORY_TRACE=1 LIGHTNING_SYNC_TRACE=100
lightning-matrix --log-file <team>/cache/lightning-diagnostic.log
```

- A line for every event is not possible on the Flathub build: it compiles that line out
  (RESEARCH.md 7.5, read in source, not run). `=100` logs each event slower than 100 ms, the
  likely mark of a trigger. The last memory line dates the stall to within 5 s.
- The log is capped at 64 MiB on 0.10.7 and later only. Whether the laptop runs 0.10.7 is
  still unchecked (step 1 was refused with the rest): read it first (laptop-commands.md step 1).
- Lightning's own stall tracer would have logged nothing on 25 Nov: it reports a stall only once
  it ends. So add a small watchdog outside Lightning (Task 1.7). When the log has been silent for
  60 s while memory climbs, it records the CPU of each thread and a backtrace of every thread,
  once.

**The change, as configuration** (Task 1.4, owner decision D1):

- A per-team key `lightning_diagnostics: true` in that team's `agent_bus_element_teams` entry.
- `src-go/internal/lightning` (`execLine`) then writes the variables and `--log-file` into the
  team's launcher. Both ccy-teams and the app grid launch through that launcher.
- The key is also accepted by `helpers/agent_bus/element.py`.
- Deployed by `play-agent-bus-element.yml` (tag `agent-bus-lightning`) through
  `meta-deploy.bash`. It takes effect at the next launch. The same run starts the watchdog, the
  user service `agent-bus-lightning-watch`, while any team has the key true.
