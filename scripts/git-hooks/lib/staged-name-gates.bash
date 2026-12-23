#!/usr/bin/env bash
# The pre-commit hook's two checks of the staged change, run together so the hook (whose bash is
# on a ratchet allowlist) does not grow: install-specific names (qa-private-names.bash) and an
# added untracked/ path or file over 5 MiB (qa-nested-scratch.bash). Diagnostics go to stderr.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
"$SCRIPT_DIR/../../qa-private-names.bash" staged >&2
"$SCRIPT_DIR/../../qa-nested-scratch.bash" staged >&2
