#!/usr/bin/env bash
# qa-lxc-attach-streams.bash — the rule lxc-attach-file-stream: no command that reaches lxc-attach
# (by name, through a variable holding it, or through a function that runs it) may have stdin,
# stdout or stderr on a file. lxc-attach hands each such file to the container's root, so the
# caller can no longer read what it captured. How to fix a finding: CLAUDE/QA.md under the
# identifier; the reason: CLAUDE/AgentNotes.md, "lxc-attach chowns any file".
#
# The tool is ccy's release command qa-lxc-attach-streams, at the version
# files/usr/local/share/ccy/ccy-release.pin names and refused unless its sha256 is the pinned one
# (scripts/lib/ccy-test-release-pin.bash); this repository holds none of its source. It runs
# against our trees table (scripts/qa-trees.tsv).
#
# Usage: scripts/qa-lxc-attach-streams.bash
# Exit: 0 clean, 1 a finding or a rule that failed its fixture, 2 the run could not complete.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RELEASE_PIN="$SCRIPT_DIR/../files/usr/local/share/ccy/ccy-release.pin"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=lib/ccy-test-release-pin.bash
source "$SCRIPT_DIR/lib/ccy-test-release-pin.bash"
ccy_release_init || exit 2
asset="qa-lxc-attach-streams-linux-$RELEASE_GOARCH"
cache="${XDG_CACHE_HOME:-${HOME:?HOME is not set}/.cache}/fedora-desktop-qa/ccy-release-$RELEASE_VERSION"
mkdir -p "$cache" || exit 2
if [[ ! -f "$cache/$asset" ]] || ! sha256sum --check --quiet <<<"$(pin_value "$asset")  $cache/$asset"; then
    part="$(mktemp -p "$cache" ".$asset.XXXXXX")" || exit 2
    if ! fetch_pinned "$asset" "$part"; then
        rm -f "$part"
        exit 2
    fi
    chmod 0755 "$part" && mv -f "$part" "$cache/$asset" || exit 2
fi
exec "$cache/$asset" --scripts "$SCRIPT_DIR" --trees "$SCRIPT_DIR/qa-trees.tsv" "$@"
