#!/usr/bin/env bash
# tool-versions.bash — which release of our own tools (ccy, teamchat) this host has, and the newest
# one its version range allows: status, check, update, rollback, hold, release (--help shows the
# usage). Run it on the host. It does nothing while vars/tool-ranges.yml is not in the checkout.
#
# The tool is Go (src-go/internal/toolrange, command src-go/cmd/tool-versions; T1-T6 in its package
# doc); lib/go-tool.bash builds it from this checkout on each run, so it needs no play first, and
# the command's exit code is this script's.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/go-tool.bash
source "$SCRIPT_DIR/lib/go-tool.bash"
TOOL_VERSIONS_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
export TOOL_VERSIONS_ROOT
run_go_command tool-versions "$@"
