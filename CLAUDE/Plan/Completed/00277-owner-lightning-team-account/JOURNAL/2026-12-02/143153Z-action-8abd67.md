## 14:31 · action · —

The owner's meta-deploy run on 2 Dec failed this plan's deploy and triage. Both stopped in owner-lightning.bash's preflight, because the team's CA file was not installed on the laptop.

The cause, confirmed by the other team's coordinator in the team-admin repository: the laptop was already registered for the team. Only the first pass of that repository's bus-CA play had never run. owner-lightning.bash runs only the second pass, and expects the first to have been done by hand from that repository's client runbook.

The owner's rule, passed on by that coordinator: no ad hoc lines; meta-deploy is the only command. So deploy.bash now runs the first pass itself, from the team-admin checkout, before owner-lightning.bash, with stdin closed. The play's desktop id is taken at run time as <user>@<short host name>, so nothing install-specific is in the repository.

triage.bash, which meta-deploy runs before the deploy, runs owner-lightning.bash --check only once a deploy has passed here, and says until then that the deploy installs the CA first. A first version keyed this on the CA's path. Review found that path names the other install's estate, so it was rebuilt from F44's tip without it, and that version never reached F44.

Tests (test_find_team_admin_checkout.py, with the play stubbed): the new cases went red first, and all sixteen now pass, including one that pins the legs' order in deploy.bash.
