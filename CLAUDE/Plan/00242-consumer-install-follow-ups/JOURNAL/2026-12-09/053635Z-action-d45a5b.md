## 05:36 · action · —

The qa-reviewer ran over Task 1.1 (branch diff against origin/F44). Verdict: fix before merge; no misplaced IaC, no fail-fast problem, no leak.

Fixed here: Task 1.1 is no longer ticked done (it was built but never seen working); it is marked in progress with what is still unproven (desktop-file-validate, a real launch, whether the terminal stays open after run.bash ends, the developer guest's absent check, removal on an audience change). The plan header and the README row now say In Progress. docs/installation.md no longer states the window behaviour as fact.

Not fixed, and why: the live desktop-consumer-install run has no meta-deploy.list entry kind (the list takes plan folders, plays, plan scripts and changed-plays; a VM scenario is none of them), so the live proof stays with the host seat. The new checks (desktop-file-validate, absent on the developer guest) are open Task 1.1 work.
