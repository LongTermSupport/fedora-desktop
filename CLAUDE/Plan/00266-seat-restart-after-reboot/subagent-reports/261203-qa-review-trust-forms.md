**Verdict: FIX-BEFORE-MERGE.** I reviewed 1c0eb7ebe..5d815bc7b, which is one commit (5d815bc7b).

**Should fix**
1. **The https-login removal for Q14 covers only one fetch path.** The journal entry `121542Z-decision-5e1111.md` (item 3) says "every checkout may be one a container mounts". That reason applies just as much to `FetchUpstream` (`checkoutgate.go:186`) and `FetchAll` (`watchlist/app.go:435`). The watchlist clones sit under `untracked/` inside the checkout a container mounts. Yet PLAN.md says "the other host fetches keep the read-then-refuse check", with no reason given. Either give those two fetches no https login as well, or record why the race is acceptable there.
2. **Two forms for the same list.** The play still writes the default entries as `owner/` (`play-git-configure-and-tools.yml:343-347`), but its assert at line 324 refuses `org/` from host_vars. gitx keeps the "older org/" form only for those default lines. Writing `{{ owner }}/*` there would leave one form everywhere.

**Note for the lead:** trust going back to admin-only organisations is the lead's reading, not the owner's words. The journal records it as that. The owner should confirm it.

**Clean**
- **Version numbers:** gitx is not in `image-source-paths`, and `go list -deps` shows no gitx in ccy-start-claude, pingbus-status-line or teamchat. So CCY 3.124.610 with the container left at 2.84.572 is correct, and the two container version values match.
- **Tests on the real code path:** the real-git tests G8 and G9, plus T4, T6 and the Python test that runs the play's own assert through real ansible, all ran and passed.
- **Docs and plan:** PLAN.md, the journal, `docs/github-multi-account.md`, `localhost.yml.dist`, the meta-deploy.list entry and `src-go/CLAUDE.md` are consistent. The rebuilds of ccc and the ccy launcher are already queued. No stale "active member" text is left.
- **Public repo:** only invented names and example.com.

**Gates**
- Go tests for gitx and promptfetch pass.
- `--syntax-check` could not run here because the vault password file is missing in the container.
- The plan-qa sweep's two blocking findings are in plans 00244 and 00238; none are in 00266.
- I did not run qa-all, since full QA is not allowed in a sub-agent.