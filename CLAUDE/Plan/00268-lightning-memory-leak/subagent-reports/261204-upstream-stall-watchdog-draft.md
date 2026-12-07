# Draft: upstream ask, GUI-thread stall watchdog (lightning-matrix/lightning)

Not filed. Public text below the line; nothing in it names a host, user, team or path of this
install. Route as Plan 00254 used for #75-#90 and #111: plain facts, version first, what happens,
what is known and what is not, a disclosure line; posted from the account that filed #111, on the
owner's go (Plan 00254 D2 was the owner's yes to post; Plan 00268 Task 4.1 has no recorded owner
decision yet).

Duplicate check (4 Dec, `gh issue list --search 'freeze OR stall OR watchdog OR memory'` and
`'hang OR unresponsive OR "event loop" OR "stall trace" OR runaway OR OOM'`, issues and PRs, all
states): **no duplicate** of the watchdog ask. Related: **#111** (open; same runaway shape; the
maintainer fixed one cause on main and asked whether a build from main is clean: this is the
answer, so the recurrence part could instead go as a comment on #111 with this issue linked).
#98 (steady high memory on Windows, a different shape). #12 (call freeze, closed, unrelated).

Suggested split: a short comment on #111 ("recurred on a build with the fix, details in #NEW"),
and this issue for the feature.

---

**Title:** Log a GUI-thread stall while it is happening (watchdog with JS stack and heap size)

**Version:** built from `main` at `58b90b7e` (27 Nov), which includes `4189a7b3`, the fix for
#111. Flatpak build, KDE runtime 6.11, Qt 6.11, Wayland, Linux.

## Why

The runaway in #111 happened again on a build that carries its fix, and nothing in the app's own
output says where it was. Twice now the GUI thread has stopped returning to the event loop while
memory grew, and each time the only evidence is from outside the process.

**25 Nov (0.10.7, Flathub; the case in #111):**

- The instance sat at about 600 MB for hours; its last log line was a routine idle trim.
- Then every timer-driven log line stopped and memory grew to about 85 GB before the system's
  out-of-memory handling killed it. Almost all of it was QML/JS heap: about 153,000
  `memfd:...QtQml` mappings.

**4 Dec (`58b90b7e`, with the #111 fix):**

- The instance ran under a 5 GiB memory limit and was killed by the kernel at that limit, at
  about 4.8 GB.
- The window was reported unresponsive by the accessibility bus 7 s before the kill, so the
  event loop was blocked rather than busy with a burst that would finish.
- The kernel named the app's main thread (the GUI thread) as the allocating task. A worker
  that never set a thread name would look the same, so this is likely, not proven.
- 4.78 of 4.81 GB was inactive anonymous memory: written once and not read again, which fits a
  loop accumulating data it never uses. This is an inference from the kernel's page lists, not a
  measurement inside Lightning.
- Nothing else on the machine was active at the time. Whether a thread was being opened, or the
  window was in use at all, is not known.
- No stack, no JS frame and no app log line from inside the stall: `LIGHTNING_GUI_STALL_TRACE`
  reports a stall only when it ends, and this one never ended. A kill at a memory limit leaves no
  core.

So the cause of the 4 Dec runaway is unknown. It may be a second path to the same pin loop, or
something unrelated in QML/JS.

## The ask

A watchdog that reports a GUI-thread stall **while it is happening**, opt-in by environment
variable like the other traces (for example `LIGHTNING_GUI_WATCHDOG=<seconds>`):

1. A heartbeat on the GUI thread (a timer bumping an atomic counter) and a helper thread that
   checks it. When the counter has not moved for N seconds, the helper logs once, to stderr and
   the `--log-file`: that a stall began, how long ago, the process RSS and, if it can be read
   safely, the JS heap size. Repeated every N seconds while the stall lasts, so growth is visible.
2. The JS stack at that moment. Reading the QML engine's stack from another thread is not safe as
   far as I know, so one option is an opt-in second stage: after the first report, the helper
   calls `QJSEngine::setInterrupted(true)` (documented as callable from another thread), so the
   running JS throws at its next check, and the thrown error's stack is logged before the flag
   is cleared. That ends the JS loop as a side effect, which is acceptable when the app is
   already lost. It does nothing if the loop is in C++ only (as the ListView refill in #111 was),
   which is why step 1 matters on its own.

If there is a better way to get the JS frames of a stuck engine, I would gladly use that instead.
I can run a build with it on the affected setup and report what it logs.

## What I can provide

- The same evidence in more detail (kernel memory counters at the kill, the log tail before it).
- A run of any branch with such a watchdog, on the setup where this happens.
- An external capture (a SIGABRT core with the debug extension) is being set up on our side, but
  it shows native frames only, and a fast climb can reach the memory limit before it fires.

Disclosure: written with an AI coding agent and reviewed by a human before submission.
