## 22:39 · finding · — — acceptance Exec line drifted from L16; shared table

Task 5.5: the laptop's meta-deploy run (8 Dec) failed the acceptance on the Lightning launcher Exec checks only. `agent-bus-lightning` (L16) adds `LIGHTNING_SCROLL_MEMORY_TRACE=1`, `LIGHTNING_SYNC_TRACE=100`, `LIGHTNING_GUI_STALL_TRACE=1000` and `--log-file <team>/cache/lightning-diagnostic.log` for a team with `lightning_diagnostics: true`; `acceptance_lightning.py` `exec_line()` rebuilt the line by hand without them.

Class (Defence Before Fix): an acceptance check that re-derives by hand what a generator writes, so the two drift. Defence: a shared table, `src-go/internal/lightning/testdata/exec-lines.json` (one team with diagnostics off, one on), the pattern `bus/declare/testdata/client-cases.json` already set. `TestL16TheLaunchersAreTheSharedTable` runs the real `apply` and holds every launcher path and Exec line to the table (seen red on a one-character change to the table); `SharedExecLinesTest` in `test_acceptance_lightning.py` holds `exec_line` and a full `check` to the same table. Red on the old code: the builder had no way to say diagnostics (TypeError), and `check` over a launcher apply wrote failed on the diagnostics team only, as on the laptop. The hand-copied expected line in `CheckTest` was removed, as it was a second copy of the same class.

Fix: `exec_line(home, team, *, diagnostics)` adds the traces (`diagnosticEnv`, read from lightning.go like the other constants) and the log file (`diagnosticLogName`); `resolve` carries each team's `lightning_diagnostics`. All 28 plan tests pass.

Sweep of the plan's other hand-derived expected values: the launcher's file name (now in the table), the client resolution (already shared through client-cases.json), the https-team decision (a copy of `tasks/https-team-ca.yml`, Jinja that cannot run here; checked by reading, it agrees) and the `tls-trust-check` folder (a copy of `tasks/lightning-team-ca.yml`'s `lightning_team_ca_check_dir`; agrees). None drifts.

meta-deploy.list: the 00276 entry leaves the queue (it passed on the laptop); this plan's acceptance stays queued to run again.
