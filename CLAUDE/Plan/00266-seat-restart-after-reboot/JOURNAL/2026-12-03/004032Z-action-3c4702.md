## 00:40 · action · —

v2-smoke landing, part 3 (worktree tip 3e333f1c6 on ci/v2-smoke-land).

- The last CI red was run 47004544203 on 59b845a62. Its first job ("picks the protected line") failed because origin/F44 had moved, so QA never ran there. The checkout-gate cases of `scripts/test-run-bash-single-play.bash` also fail locally, so the handoff's "passes locally" was stale. The cause is that gitx (Plan 00266 B2) refuses a remote that is a local path, and the fixture's upstream was a bare repository named by path. Every gated run in the suite was therefore refused with "the fetch failed".
- Fix (3e333f1c6): the fixture now names this repository's own ssh remote, which gitx trusts with no list, and a fake ssh on the suite's PATH serves git-upload-pack and git-receive-pack from the local bare repository. The real hardened gate runs end to end. Locally the suite passes with no failures.
- Merging origin/F44 (8b01f0dba) is blocked on a decision. F44 carries a second, independent implementation of Plan 00267 Phases 2-4 (cc89d7f06..54ab8329c). It conflicts with v2-smoke's own 00267 Phases 2-7 in 30 teamchat Go files (proto/bounce.go and engine/forgehold_test.go are add/add), plus the 00267 PLAN.md, the changelog, the version files and meta-deploy.list. I aborted the merge and asked the coordinator to choose.
