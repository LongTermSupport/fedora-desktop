#!/usr/bin/env bash
# repro-up.bash — Plan 00268 Task 2.2: `repro.bash up` as a meta-deploy entry of its own.
# meta-deploy takes no words after a script entry, so the verb is named here. Everything else
# (what it starts, where it runs, the sign-in it ends with) is repro.bash's; see its header.
# Usage: ./CLAUDE/Plan/00268-lightning-memory-leak/repro-up.bash [-y|--yes] [-h|--help]
set -euo pipefail
here="${BASH_SOURCE[0]%/*}"
exec "${here}/repro.bash" up "$@"
