## 14:48 · decision · — — R84 decided: fix forward, no history rewrite

R84, the owner's call on the private name in one 25 Nov journal entry and in older history: decided, fix forward.

The owner decided "fix forwards - redact" (Q7 in the lts-ops questions room, 9 Dec 14:43Z, verified there). So there is no history rewrite and no force push: older commits stay as they are.

State at the F44 tip when this entry was written: the 25 Nov journal entry's three lines already carry placeholders (the commit "Plan 00265 journal: a client name and a team name replaced by placeholders", made before this decision), and a case-insensitive search of every tracked text file at the tip finds the name in 0 files. The repository's own private-names scan of that tip's tree also reports 0 findings. Nothing in a tracked file needed a further edit, so the plan journal guard was not met. The name remains only in commits older than that placeholder commit, which the decision leaves alone.
