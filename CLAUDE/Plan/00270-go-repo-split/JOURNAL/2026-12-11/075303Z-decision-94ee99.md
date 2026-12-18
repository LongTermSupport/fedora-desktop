## 07:53 · decision · — — Closing task for the branch cap; task detail moved out

Added Task 8.2, the plan's closing task: lower `branches.wip.cap` from 20 back to 10 once the
extraction is done, after first bringing the open branches to 10 or fewer. The coordinator
queued it; the cap was raised to 20 for the extraction.

PLAN.md was at 42,672 bytes, past the 35,000-byte limit, so the plan QA gate refused any edit to
it. The detail of Tasks 1.2, 3.1 and 3.3 moved word for word into TASK-DETAIL.md, and each task
now links to it. PLAN.md is now about 34.3 KB, still near the limit: the next edit that adds text
should move more detail out first.

The parked ci/p270-pin-v0124 branch edits Tasks 4.1 and 4.3, which this change leaves alone, so
it still merges without conflict.
