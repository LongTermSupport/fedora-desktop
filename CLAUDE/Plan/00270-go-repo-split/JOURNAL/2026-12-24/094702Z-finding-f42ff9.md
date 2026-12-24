## 09:47 · finding · — — The old rescue branch holds no work of its own

`rescue/wt267` (tip 833306deb) was compared with F44 and with the teamchat repository's main on 24 December. No work was found that is held only there:

- **Status by id, all-open, judged kits.** F44 rebuilt them, and the port check in Plan 00267's `subagent-reports/261203-wsendstate.md` found that F44 already had all three of the branch's review fixes.
- **Dropped and redeliver.** The fix and its tests are in the teamchat repository; Plan 00267's journal names them (2026-12-23, finding 8de426).
- **Two tests it had that nothing else had** are teamchat commit 14014523, pushed on that repository's `ci/redeliver-owed-tests`. That is one commit ahead of its main and has not landed.
- **Plan 00267's files.** Every one the branch has is on F44.
- **The rest** is changelog entries and version lines of container images since replaced.

The branch stays for now. The daemon refuses a new vote, because vote 3 answered "complete" for this tip and is final for it. Merging it with F44's version of every file was considered and turned down: such a merge would finish nothing. It goes once the two tests have landed in the teamchat repository. Until then the Branch hygiene workflow is red on F44, because the branch has had no commit for 14 days.
