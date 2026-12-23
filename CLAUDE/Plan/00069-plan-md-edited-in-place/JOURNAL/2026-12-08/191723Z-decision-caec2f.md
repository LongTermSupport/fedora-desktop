## 19:17 · decision · —

The qa-reviewer pass found the DEFERRED check missed "Deferred" and "deferred", so the gate was widened to any case (red test first: a "Deferred" box was not flagged). That surfaced 18 more boxes in 15 plans; each was reworded to say what the plan really means (blocked, optional, moved to a later phase, left out) rather than "deferred", and the gate is clean over 265 plans.

Cancelled plans stay skipped on purpose. An open box in a cancelled plan agrees with the plan's status, so skipping them is the meaning of the rule and not a way to hide a red result; the gate's doc comment says so. The coordinator will list it for the owner as information.

The criterion that re-running the checks reproduces D26, D27 and D28 stays open: D27 and D28 are carried by the parked and in-progress icons, which the gate deliberately does not treat as open or done.
