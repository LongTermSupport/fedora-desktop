package proto

import "time"

// FenceAfter is how long a coordinator's sync may fail, while the team declares a standby, before
// its link tells its session to treat itself as not the coordinator (Plan 00002 Task 1.8c). The
// standby takes over only after the primary has been absent for many health ticks, so the fence
// fires well inside the shortest takeover; internal/failover's test holds the two together.
const FenceAfter = 3 * time.Minute
