## 20:04 · decision · #463 — the build gets its own memory limit

Issue #463: the first host run was OOM-killed at build step 48 of 851, because `flatpak build`
puts the build in Lightning's own scope name and Plan 00268's prefix drop-in caps it.

Chose the issue's option 1 from the sources (cited in PLAN.md, "The build's memory limit"): no
documented flatpak or flatpak-builder setting avoids the scope, and a prefix drop-in cannot tell
a build from the app. The build now gets a runtime drop-in, `zz-lightning-local-build-memory.conf`,
which sorts after `agent-bus-memory-cap.conf` (systemd applies differently named drop-ins in
lexicographic order whatever their directory). Its value is `agent_bus_lightning_build_memory_max`
from host_vars (16G by default). It is removed after the build and by a registered cleanup on any
other exit. An OOM-killed build names the variable and the cap.

`test_build_memory_limit.py` was red first (9 failures), then green, with shellcheck clean. The
real build runs only on the desktop.
