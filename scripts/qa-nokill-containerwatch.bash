#!/usr/bin/env bash
# qa-nokill-containerwatch.bash — L0 no-kill safety gate for the container-watch watchdog
# (Plan 00055 Phase 5, Plan 00132 Phase 6).
#
# The watchdog must never signal a process, and must never end a container, with ONE audited
# exception: helpers/containerwatch/containment.py may build a graceful `stop`. The gate fails when
# an executable termination call site (os.kill, send_signal, .kill(), a kill/pkill argv, a
# `podman stop` argv ...) appears in helpers/containerwatch/**/*.py or the panel's
# containerReport.js and sections/containers.js, or when containment.py learns a verb beyond stop.
# It matches call-site syntax, so the word "kill" stays free in guidance strings and prose.
#
# The tool is ccy's release command qa-nokill-containerwatch, at the version
# files/usr/local/share/ccy/ccy-release.pin names and refused unless its sha256 is the pinned one
# (scripts/lib/ccy-test-release-pin.bash); this repository holds none of its source.
# Specification: CLAUDE/Plan/00192-.../SPEC-qa-nokill-containerwatch.md.
#
# Exit codes: 0 clean, 1 a forbidden call site, 2 bad usage or the run could not complete (a
# declared JavaScript target missing, no Python, an unreadable file, git failing, no release
# command to run).

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RELEASE_PIN="$SCRIPT_DIR/../files/usr/local/share/ccy/ccy-release.pin"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/ccy-test-release-pin.bash
source "$SCRIPT_DIR/lib/ccy-test-release-pin.bash"
exec_release_gate qa-nokill-containerwatch --scripts "$SCRIPT_DIR" "$@"
