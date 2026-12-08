## 12:13 · decision · —

The Lightning launcher no longer sets `LIGHTNING_GUI_STALL_DUMP` for a diagnostics team (Task
2.6). `LIGHTNING_GUI_STALL_TRACE=1000`, the memory and sync traces and the log file stay.

Why: the Lightning seat's captures from the laptop today show the dump doing harm. After 6 s of
a silent GUI thread the fork's tracer calls `QJSEngine::setInterrupted(true)`, and while that
flag holds every JavaScript evaluation aborts. The window then logged thousands of "Unable to
assign [undefined]" lines and "roomId of null", the main timeline was reset to 0 rows, and some
of the day's process deaths followed. The diagnostic turned a long stall into a wrecked or dead
window. The stall itself is real and separate; this change does not address it, and the stall
trace still records each one.

Changed: `src-go/internal/lightning` (L16, `diagnosticEnv`) and its test, which now also holds
that the launcher never names the dump. Deploy: `play-agent-bus-element.yml --tags agent-bus-lightning` queued in `meta-deploy.list` ahead of changed-plays, which rebuilds the
command and rewrites the launchers; a window picks the new environment up when it is next opened
from its launcher. The v2 play takes the same change through changed-plays where it runs.
