## 16:52 · decision · — — Three kept worktrees wait for a person

Three detached worktrees made for the organisation split are kept, locked, and nobody may open or
clean them: a guard refused to read their files, because the files could hold a credential.

They wait for a person with the authority of the machine they sit on, who says "remove" or "keep" for
each one. Then the lock comes off and the hooks daemon's reaper takes the ones to remove, one at a time.

The lock stops hooks-daemon v3.81.0 from removing the worktrees. It does not protect what lies in
their `untracked/scratch`: that release's source moves the scratch of every linked worktree, locked or
not, into a folder it empties a day later. This was read, not run. The upgrade here therefore waits for
a release that skips a locked worktree, or for that person's word.
