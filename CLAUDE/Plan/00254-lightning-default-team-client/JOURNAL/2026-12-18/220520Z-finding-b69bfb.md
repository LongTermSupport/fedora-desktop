## 22:05 · finding · — — ci/lightning-team-preset stays local; acceptance off the frozen source

The local branch `ci/lightning-team-preset` stays where it is, by the coordinator's direction:
it is not landed and not removed. A commit made from the old worktree that holds it is refused
by the push gate until it is brought onto F44, because the branch does not start at the line's
tip. Anyone picking it up merges it onto the current F44 on a new `ci/` branch first.

#677 also moved this plan's acceptance off the frozen ccy source: the Lightning layout is now
declared in `acceptance_lightning.py` as the pinned ccy release's contract, and the two shared
tables (`client-cases.json`, `exec-lines.json`) are held in this plan's `testdata/`.
