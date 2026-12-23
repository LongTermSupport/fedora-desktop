## 05:34 · action · —

Task 1.8 review round (reports: subagent-reports/261203-task-1-8-correctness-review.md and
261203-task-1-8-qa-review.md, over f08302e80..c4b768dae). Fixed:

- A cgroup file that could not be read was an fs.ErrNotExist, which Tick skips as a process that
  ended: an armed tripwire could fail silently. Cgroup read errors no longer wrap it, and every
  failure after a trip is reported (`TestW16AMissingCgroupFileIsAnErrorNotAnEnd`).
- The trip read memory.current or a memory.events high count, both of which count page cache the
  kernel frees: a busy healthy instance could be stopped. It now trips on memory.stat anon plus
  shmem (unreclaimable, no swap), and MemoryHigh sits halfway from the line to the limit, so a
  runaway reaches the line before the kernel slows it (`TestW16PageCacheNeverTrips`).
- coredump.txt: one 30 s bound covered all 60 asks and the flatpak check, which then misreported
  the debug extension; each command now has its own bound, and coredumpctl asks only `--since` the
  trip, so an older core of a reused pid is never taken. notify-send is bounded too.
- The pidfd signaller's start-time mismatch is now "gone", as endState reads it.
- The tripwire file is opened O_NOFOLLOW|O_NONBLOCK and judged by fstat, not Lstat then reopen.
- element.py checks lightning_tripwire after lightning_look_from, in Go's order.

The two new tests were written with their fixes and not seen red first. Recorded in PLAN.md, not
changed: removing the key leaves a running instance's limits until it is closed; a process that
survives SIGKILL is tripped again after the watch restarts. The set-property read-back race the
correctness review raised is unconfirmed (set-property applies before it returns); the live run
owed on the laptop covers it.
