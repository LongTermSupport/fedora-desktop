## 12:26 · decision · —

R43 decided by the owner (a question in another team's room, 2 Dec 12:23Z, recorded on issue #472): the ccy merge-commit
gate judges only the merge at the tip of a run, not merges buried in a work branch. The owner's
standing rule from the same answer: "We should always fix a stricter than purpose problem".

`scripts/qa-ccy-merge-commits.bash` now judges the range's tip when it is a merge, and nothing
else. The tip's tree is judged against its parent on the protected line, so it holds what the
merges under it brought; the range check (qa-changed's ccy-version-bump in diff mode,
`qa-ccy-version-bump.bash` in a full run) still judges the end state of the whole range.
`scripts/test-qa-ccy-merge-commits.bash` covers a buried unbumped back-merge under a landing merge
above F44's version (passes, the buried merge not judged), a tip that is not a merge (passes), and
an unbumped merge at the tip (still refused). 9 passed, 0 failed, in this container.

Next: v2-smoke can reach F44 by a real merge once this is on F44, so the unit branches show as
merged.
