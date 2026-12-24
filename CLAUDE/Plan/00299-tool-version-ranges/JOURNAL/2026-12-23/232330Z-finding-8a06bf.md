## 23:23 · finding · — — Who signs the tags and the sums today

Read for Task 1.2 from the public releases, tags and release workflows of both tools.

- Every listed release of ccy (v0.1.0 to v0.1.74) and teamchat (v0.1.0 to v0.1.72) carries
  `sha256sums.txt` and `sha256sums.txt.sig`. The files were listed; the signatures of all of them
  were not checked.
- ccy v0.1.74 and teamchat v0.1.72 are annotated, signed tags. Both are signed by one key, and it is
  the key that signed ccy's release commit. The sums are signed by other keys, a different one for
  each tool.
- So the plan's "the key is never one that signs commits" was true of the sums and false of the tags.
  Point 3 now names two keys with separate jobs.
- teamchat's sums list four binaries whose names carry no version. ccy's list the versioned tarball.
- ccy's workflow reads the key as a repository secret; teamchat's reads it from a `release`
  environment. Both sign when a version tag is pushed on a commit of `main` that CI passed. Neither
  repository lists a ruleset, so no tag rule was found.
