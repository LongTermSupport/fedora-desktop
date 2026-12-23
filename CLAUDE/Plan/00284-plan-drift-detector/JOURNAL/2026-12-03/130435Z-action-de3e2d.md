## 13:04 · action · —

Lead's follow-up from the prior-art research (the nearest precedent is Backlog.md's active-branch check): the detector now fetches origin before comparing, and a failed fetch is exit 2 with "could not fetch origin, so drift is unknown", never "no drift"; --no-fetch compares the refs as they are (the fixtures use it). The fetch is bounded at 30 s with terminal and askpass prompts off; the session-start handler's bound rose to 45 s to sit above it. Each report now gives the newest journal entry's time on both sides, read from the entry file names (JOURNAL/<date>/<HHMMSS>Z-..., or a <date>.md day file), so the warning says how far ahead the line is. The verdict stays a plain exit status (0 none, 1 drift, 2 unknown) a caller could act on if the owner later wants a block at dispatch; it stays advisory for now.

Tests first: a real bare origin with a line pushed since the last fetch (seen only after the fetch), a remote that does not exist (exit 2, drift unknown), entry-time parsing, and the newest-time wording in the incident test. Red was the compile failure (entryTime undefined) plus the new assertions; then green.

Also: the project rule project_realtime_bound rejected a timeout chosen at run time; each bound is now a constant context of its own.
