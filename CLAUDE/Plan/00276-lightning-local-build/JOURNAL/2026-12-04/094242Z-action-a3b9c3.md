## 09:42 · action · —

The build cycle (Phase 3) is built, tests first: the source is `lts` of the private
lightning-lts (fetched through this checkout's origin host), which must contain the latest
upstream main; the build's limit defaults to 32G and is checked against MemAvailable plus 4G;
a build is exported to the local repository only when it installs; each install gets a signed
`installed/<YYYYMMDD>-<n>` tag after it verifies; the repository is pruned to the last three
installs, which `rollback.bash` lists and installs. The meta-deploy entry now describes this.
Untested here, as flatpak is absent: the export-only run, the sandboxed clone of the `file://`
mirror, the prune depth and the rollback update; the first host run settles them (Task 3.8).
Detail: `subagent-reports/261203-buildcycle.md`.
