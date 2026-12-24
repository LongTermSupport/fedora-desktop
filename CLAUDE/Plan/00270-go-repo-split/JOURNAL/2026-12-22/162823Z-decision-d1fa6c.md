## 16:28 · decision · T4.3 — p270-qa-retire waits for the launcher trees to leave

The branch `p270-qa-retire` (its WIP commit c3730e37e, untested) stays as this task's work. It is not parked and not deleted. Its edits retire seat-number-text's scan of the launcher trees (`files/var/local/claude-yolo/`, `files/var/local/claude-code/`). F44 still holds 41 files there, so the edits are not covered by F44 and would drop a scan that still has files to judge. The branch lands with Task 4.3, once those trees leave. Agreed with the team's coordinator in today's branch sweep.
