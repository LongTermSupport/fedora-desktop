## 07:03 · finding · —

Decision 4.1-a (c): the two reviews of 3d19f00d0..145c965c5 and their fixes.

- Both found the LXC renewal pipe's `teamchat seat handle` without its required `--user`, so the
  printed pipe could never run; the string-pinning test had locked it in. Class: a command text
  printed for a person that its own binary would refuse. Detector: a test in member/cli that
  parses each teamchat step of `reissue.LXCPipe` against the verb table (red: "seat handle needs
  --user"; green after `--user <agent-user>` in the pipe, the doc, the rule fixture and the shape
  test). No `qa/rules` analyzer can parse a printed shell line against a verb table, so the
  detector is that test.
- The correctness review found a seat taken while the question waited could still be renewed:
  the seats are now read again before each reissue (red then green).
- Not changed, reported to the coordinator: `seats renew --help` is 64 as `seats add --help` is;
  fix texts send a held seat's owner to end its session first; restorable sessions are called
  "running now" (seatchoice's words); an unreadable seat record fails the run; a `$(...)` after
  `--handle` passes the shape; several LXC seats for one checkout make `seat handle` refuse.
- Reports: subagent-reports/261203-41a-c-correctness-review.md, 261203-41a-c-qa-review.md.
