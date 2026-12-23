## 18:12 · decision · —

D5 route for ccy (Tasks 1.5 and 4.1 re-scoped). The owner, 7 Dec: "i said for now we skip removal and just "deactivate"" (Plan 00282 D5, Task 0.4). v1 is not removed before the ccy extraction, so Task 1.5 and Task 4.1 can no longer wait for v1 to be deleted.

Decided: the whole `stays-v1` group (`agentbus`, `bus`, `declare`, `marker`, `pingbus`, `cmd/pingbus-status-line`) moves with ccy as a dormant group, at the same paths under `internal/` and `cmd/`. It is deleted later in the ccy repository. No v1 Go stays in fedora-desktop.

Why the whole group and not only what ccy imports: ccy imports `agentbus`, `bus/{declare,pycompat,seat}`, `declare`, `marker` and `pingbus/pyjson`. But `pingbus/statusline` imports `pingbus/pyjson` and ccy's `matrixclients`. Leaving it here would split `pingbus` and make fedora-desktop import ccy for v1 code. Moving all six rows is no harder, and `extract.bash` checks the list against table.go's `groupStaysV1`.

Routes weighed:

- Cut the dormant v1 flows out of ccy-teams first. That is the removal the owner has deferred.
- Keep v1 here and have ccy import it. A fedora-desktop module would then be a dependency of the public ccy repository, which runs against the order kit, teamchat, ccy, stays.

Neither is simpler.

Consequences:

- The 37 v1 ratchet rows stay until the ccy repository deletes the dormant code.
- Q4's "v2 only" holds for kit and teamchat, but not yet for ccy. That is the owner's D5.
- The "v1 name" refusal planned for Task 4.1 is dropped. A list check against table.go replaces it.
- The v1 Python helpers, plays and docs stay in fedora-desktop (Ansible's side), dormant.
- `files/var/local/claude-code/` (cc) joins the ccy trees, because `teams/teamchatlaunch`'s test reads it.
- `ccyenv`, `matrixclients` and `playlock` go to the module root, because desktop tools import them.
- ccy's freeze rows land after the import, as `src-go/extracted-trees.tsv` says, not before it as the kit's script required.

Proof: `extract.bash ccy origin/F44 --check` at 29504b903 passed. It found:

- 74 units, 2262 files;
- 2246 import paths, each one either carried or allowed;
- private-names against 27 terms, with 0 findings;
- gitleaks over 10.7 MB, with no leaks.
