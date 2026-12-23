## 11:49 · finding · — — entry kept until install confirmed

Correction to the 11:41 entry: the `00276-lightning-local-build` entry is back in
`meta-deploy.list`. Its pass does not say whether the run installed `58b90b7e` or only built it
("installs on the next run with Lightning closed" is a pass too), and its own description said to
keep it until a run installs. The next run's "==> LIGHTNING" line settles it; with the build
already installed that run installs nothing. `look.bash` stays out: its next useful run waits on
Task 2.4's host_vars.
