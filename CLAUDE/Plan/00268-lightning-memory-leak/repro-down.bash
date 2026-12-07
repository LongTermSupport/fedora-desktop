#!/usr/bin/env bash
# repro-down.bash — Plan 00268 Task 2.2: `repro.bash down` as a meta-deploy entry of its own.
# meta-deploy takes no words after a script entry, so the verb is named here. down fetches the
# guest's evidence into this run's log folder, then removes the lightning-repro member; see
# repro.bash's header. `repro-up.bash` brings it back.
# Usage: ./CLAUDE/Plan/00268-lightning-memory-leak/repro-down.bash [-y|--yes] [-h|--help]
set -euo pipefail
here="${BASH_SOURCE[0]%/*}"
exec "${here}/repro.bash" down "$@"
