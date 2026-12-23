# Fact check: Plan 00277 Task 1.6 (bus-CA first pass), diff-added claims only

Tree: worktree at 0138c2feb. Files: deploy.bash, triage.bash, _owner-lightning-team-account.inc.bash, test_find_team_admin_checkout.py.

## REFUTED
None.

## Table
| # | Claim | Verdict | Evidence |
|---|-------|---------|----------|
| 1 | The first deploy on the laptop stopped in owner-lightning.bash's preflight: the team's CA was not installed | UNVERIFIABLE-HERE | Past event on the owner's machine; the script is in the team-admin repo, which is not on disk (find for owner-lightning.bash outside the worktree found nothing). Settled by the first deploy's run log. |
| 2 | Only the first pass of the team-admin checkout's bus-CA play installs the CA; owner-lightning.bash runs only the second pass | UNVERIFIABLE-HERE | The play and owner-lightning.bash are in the team-admin repo, absent here. This repo only repeats the claim (inc.bash:146-147, 170-171). Settled by reading that checkout's play and script. |
| 3 | deploy.bash runs the first pass itself, before owner-lightning.bash | VERIFIED | deploy.bash:59 (olt_run_bus_ca_first_pass) precedes :61-62 (olt_run_owner_lightning). The play is run from the checkout via ansible-run.bash home-server -- ansible-playbook <play> (inc.bash:161-163). |
| 4 | ... with stdin closed | VERIFIED (wording nit) | inc.bash:163 redirects `</dev/null`. Stdin is redirected from /dev/null, not closed; the effect (no prompt wait) is as described. |
| 5 | ... for `<user>@<short host name>` | VERIFIED | inc.bash:155-157: `id -un`, `hostname -s`, desktop="${user}@${host}", passed as `-e operator_desktop_id=`. |
| 6 | triage.bash runs owner-lightning.bash --check only once a deploy has passed here (its record) | VERIFIED | triage.bash:50-51 calls olt_check_after_a_deploy; inc.bash:173-179 runs the check only if oltLastOutputRecord exists. deploy.bash:63 writes the record (olt_record_output) only after the legs pass (errors fail the leg first). |
| 7 | ... saying until then that the deploy installs the CA first | VERIFIED | inc.bash:175 message: "no deploy has passed here yet: deploy.bash installs the team's CA first (the bus-CA play)...". |
| 8 | Tested with the play stubbed: where and how it runs | VERIFIED | test_find_team_admin_checkout.py:244-259 (cwd is the checkout, exact args, stdin not a terminal, planlib env not leaked) with a stub ansible-run.bash (:62-69, :107). |
| 9 | ... that a failure fails the leg | VERIFIED | test :261-266 (ca_rc=2 gives nonzero, "exited 2"); matches inc.bash:164-167. |
| 10 | ... and the legs' order | VERIFIED (weak) | test :288-292 compares text positions of the two function names in deploy.bash. It is a static source-order check, not a runtime sequence check. It does match the actual order. |
