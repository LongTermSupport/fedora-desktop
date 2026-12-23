## 12:58 · decision · —

Q13 (#471) and Q14, as recorded for Plan 00266. The owner's words, verbatim, in order:

1. Q13: "trust by org"
2. Q13 follow-up: "I'd suggest trust can be org/\* or org/name\* or org/name"
3. Q14: "1" (the prompt's background fetch gives the host's https logins to no checkout a
   container can reach; ssh keys only).

The lead's decision on how to build it (3 Dec), which replaces the credential-helper gate of
121542Z-decision-5e1111.md: no helper wrapper. An https org/name\* entry is refused by the play
("org/name\* is matched only for ssh remotes; list each https repo, or use org/*") and by gitx
(errHTTPSNamePrefix, so a hand-written list line fails as a bad list). A wrapper is built only
if a real need appears. Over https an entry is org/* or org/name (with and without .git),
scoped by git's own credential.<url>.helper match; over ssh all three forms, matched in the
gate. The host's own credential-helper resets stay applied in Go and are never named again
(G10, now an org/\* entry beside org/name entries).

Test first: the tests changed before the code. T4 gained https://example.com/team/tool\* as a
bad line, which failed: the gate accepted it. T1 and the hardening test went back to the
unwrapped helper values with no useHttpPath, and both failed against the gate. G9 now tests
https without a name prefix. Green after the gate was removed. The play test now judges every
assert that loops over git_trusted_remotes and names the failing message. It refuses
https://github.com/<org>/tool\* with the ssh-only words, and accepts org/name\* over ssh and
scp-like remotes. It was edited in the same step as the play, so I did not see its red run on
its own.
