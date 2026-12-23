## 13:18 · decision · —

The lead's decisions on the two questions left open for the owner (3 Dec; engineering calls, reversible), recorded in PLAN.md:

(a) run.bash's FetchUpstream and the watch list's FetchAll follow the same rule as the prompt's fetch: no https logins. They are a follow-up, Task A.8, done by Defence Before Fix and not on this branch.

(b) Automatic trust stays at each account's own user and the organisations it administers. The owner's "trust by org", and then "I'd suggest trust can be org/\* or org/name\* or org/name", are read as describing the explicit git_trusted_remotes entries.

Also, at the lead's request: the play no longer fails on an older entry that ends in /. It reads that entry as org/\*, so the next deploy needs no hand edit of host_vars; gitx already read it that way. Test first: the play test moved https://github.com/<org>/ into the good entries, added the scp-like and ssh:// forms, and failed on the old regex: "refused a good entry". It passes after the regex change. The play still fails on entries that are really malformed, and names them.
