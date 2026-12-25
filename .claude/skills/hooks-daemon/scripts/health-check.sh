#!/bin/bash
#
# DAEMON-OWNED FILE - do not edit. Deployed into your project by the
# claude-code-hooks-daemon installer and refreshed on every upgrade, so local
# changes are discarded. See the daemon clone's CLAUDE/LLM-INSTALL.md,
# "Which Files Under .claude/ Are Yours?", for the full list and the
# linter exclusions.
#
# health-check.sh - Check daemon health and status
#
# Usage:
#   ./health-check.sh
#

set -euo pipefail

# === SELF-BOOTSTRAP BEGIN (Plan 00104 Task 5.1 + Plan 00105 Phase 4) ===
# When this script is older than the latest release, replace ourselves
# with the freshly-downloaded version before doing any work. The
# 2026-05-01 field report (Issue #1) showed that a stale skill script
# ships the user a broken flow that no in-repo fix can save once the
# user already has the bad copy installed. Bootstrap from the GitHub
# release artifact, sha256-verify against the manifest, and re-exec with
# --already-bootstrapped to break recursion. An integrity failure aborts
# loudly (a tampered or corrupted release must not reach production). An
# UNREACHABLE release (network down, or a release published without its
# assets) falls back to the installed local copy with one warning line
# (Plan 00362 Task 1.1): the copy on disk was verified when it was
# installed, and refusing it for want of a staleness check left every
# client wrapper unusable when v3.62.1 shipped with no assets.
#
# Plan 00105 Phase 4: parameterised by `$(basename "$0")` so the same
# stanza serves upgrade.sh, daemon-cli.sh, health-check.sh, and
# init-handlers.sh. A per-(basename, own-sha) marker under
# ${TMPDIR:-/tmp}/hooks-daemon-bootstrap caches verified-current bodies
# so subsequent invocations skip the network round-trip until either
# the script body changes (post-upgrade) or HOOKS_DAEMON_BOOTSTRAP_FORCE=1.
#
# Override base URL for testing via HOOKS_DAEMON_BOOTSTRAP_BASE_URL.
# Disable bootstrapping entirely via HOOKS_DAEMON_SKIP_BOOTSTRAP=1.
_HOOKS_DAEMON_BOOTSTRAP_BASE_URL_DEFAULT="https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon/releases/latest/download"
_HOOKS_DAEMON_BOOTSTRAP_BASE_URL="${HOOKS_DAEMON_BOOTSTRAP_BASE_URL:-$_HOOKS_DAEMON_BOOTSTRAP_BASE_URL_DEFAULT}"
_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME="$(basename "$0")"

if [ "${1:-}" = "--already-bootstrapped" ] || [ "${HOOKS_DAEMON_SKIP_BOOTSTRAP:-0}" = "1" ]; then
    if [ "${1:-}" = "--already-bootstrapped" ]; then
        shift
    fi
else
    _self_sha256() {
        if command -v sha256sum > /dev/null; then
            sha256sum "$1" | awk '{print $1}'
        elif command -v shasum > /dev/null; then
            shasum -a 256 "$1" | awk '{print $1}'
        else
            echo "Error: neither sha256sum nor shasum is available — cannot verify bootstrap integrity" >&2
            exit 1
        fi
    }

    _bootstrap_own_sha="$(_self_sha256 "$0")"
    _bootstrap_marker_dir="${TMPDIR:-/tmp}/hooks-daemon-bootstrap"
    _bootstrap_marker="$_bootstrap_marker_dir/$_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME-$_bootstrap_own_sha.ok"

    if [ "${HOOKS_DAEMON_BOOTSTRAP_FORCE:-0}" != "1" ] && [ -f "$_bootstrap_marker" ]; then
        : # cached: this exact body was already verified against the release manifest
    else
        # A release that cannot be REACHED (network down, or the release
        # carries no assets — v3.62.1 did) is not a reason to refuse the copy
        # already installed: one warning, then the local copy runs, and no
        # cache marker is written so the next invocation retries. A download
        # that IS fetched but fails verification still aborts — that is the
        # tamper case the manifest exists for.
        _bootstrap_local_fallback() {
            # $1 = what could not be fetched, $2 = its URL, $3 = curl exit code
            if [ ! -r "$0" ]; then
                echo "Error: failed to download $1 from $2 (curl exit $3) and no local copy of $_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME is readable at $0" >&2
                echo "Self-bootstrap aborted. Check network connectivity and retry." >&2
                exit 1
            fi
            echo "Warning: failed to download $1 from $2 (curl exit $3) — continuing with the installed local copy $0; self-bootstrap skipped until the release is reachable" >&2
        }

        _bootstrap_verified=0
        _bootstrap_tmp_checksums="$(mktemp)"
        _bootstrap_tmp_fresh="$(mktemp)"
        trap 'rm -f "$_bootstrap_tmp_checksums" "$_bootstrap_tmp_fresh"' EXIT
        _bootstrap_curl_rc=0
        curl -fsL --max-time 30 -o "$_bootstrap_tmp_checksums" \
            "$_HOOKS_DAEMON_BOOTSTRAP_BASE_URL/bootstrap-checksums.txt" || _bootstrap_curl_rc=$?
        if [ "$_bootstrap_curl_rc" -ne 0 ]; then
            _bootstrap_local_fallback "bootstrap-checksums.txt" \
                "$_HOOKS_DAEMON_BOOTSTRAP_BASE_URL/bootstrap-checksums.txt" "$_bootstrap_curl_rc"
        else
            _expected_sha="$(awk -v name="$_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME" '$2 == name {print $1; exit}' "$_bootstrap_tmp_checksums")"
            if [ -z "$_expected_sha" ]; then
                echo "Error: bootstrap-checksums.txt has no entry for $_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME" >&2
                echo "Self-bootstrap aborted. The release manifest is incomplete." >&2
                exit 1
            fi

            if [ "$_bootstrap_own_sha" = "$_expected_sha" ]; then
                _bootstrap_verified=1
            else
                _bootstrap_curl_rc=0
                curl -fsL --max-time 30 -o "$_bootstrap_tmp_fresh" \
                    "$_HOOKS_DAEMON_BOOTSTRAP_BASE_URL/$_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME" || _bootstrap_curl_rc=$?
                if [ "$_bootstrap_curl_rc" -ne 0 ]; then
                    _bootstrap_local_fallback "fresh $_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME" \
                        "$_HOOKS_DAEMON_BOOTSTRAP_BASE_URL/$_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME" "$_bootstrap_curl_rc"
                else
                    _fresh_sha="$(_self_sha256 "$_bootstrap_tmp_fresh")"
                    if [ "$_fresh_sha" != "$_expected_sha" ]; then
                        echo "Error: checksum mismatch for downloaded $_HOOKS_DAEMON_BOOTSTRAP_SCRIPT_NAME" >&2
                        echo "    Expected: $_expected_sha" >&2
                        echo "    Got:      $_fresh_sha" >&2
                        echo "Self-bootstrap aborted. The download was tampered with or the" >&2
                        echo "release manifest is inconsistent — do not run this script." >&2
                        exit 1
                    fi
                    chmod +x "$_bootstrap_tmp_fresh"
                    exec bash "$_bootstrap_tmp_fresh" --already-bootstrapped "$@"
                fi
            fi
        fi

        # Verified-current: cache so subsequent invocations of this exact
        # body skip the network round-trip. Cache write is best-effort —
        # if /tmp is read-only we surface the failure once via stderr but
        # do not abort, because the script body has already been verified.
        # A fallback run is NOT verified and writes no marker.
        if [ "$_bootstrap_verified" -eq 1 ]; then
            if ! mkdir -p "$_bootstrap_marker_dir" 2> /dev/null; then
                echo "Warning: could not create bootstrap cache dir $_bootstrap_marker_dir — will re-verify on next invocation" >&2
            elif ! : > "$_bootstrap_marker" 2> /dev/null; then
                echo "Warning: could not write bootstrap cache marker $_bootstrap_marker — will re-verify on next invocation" >&2
            fi
        fi

        trap - EXIT
        rm -f "$_bootstrap_tmp_checksums" "$_bootstrap_tmp_fresh"
    fi
fi
# === SELF-BOOTSTRAP END ===

# Plan 00122 BUG 4: make any non-zero exit honest. Under `set -euo pipefail` an
# unguarded failure (e.g. sourcing _resolve-venv.sh when venv resolution dies)
# would otherwise terminate the script with NO output, leaving the operator
# nothing to act on (observed on macOS). This trap prints the script, exit
# code, and failing line on a non-zero exit; it stays silent on success.
_health_check_exit_trap() {
    local rc=$?
    if [ "$rc" -ne 0 ]; then
        echo "" >&2
        echo "❌ health-check.sh aborted (exit $rc) at line ${BASH_LINENO[0]:-unknown}." >&2
        echo "   Re-run with 'bash -x \"$0\"' for a full trace, or check the daemon logs." >&2
    fi
}
trap _health_check_exit_trap EXIT

# Detect project root
PROJECT_ROOT="$(pwd)"
while [ "$PROJECT_ROOT" != "/" ]; do
    if [ -f "$PROJECT_ROOT/.claude/hooks-daemon.yaml" ]; then
        break
    fi
    PROJECT_ROOT="$(dirname "$PROJECT_ROOT")"
done

if [ ! -f "$PROJECT_ROOT/.claude/hooks-daemon.yaml" ]; then
    echo "❌ Not in a hooks daemon project (no .claude/hooks-daemon.yaml found)"
    exit 1
fi

DAEMON_DIR="$PROJECT_ROOT/.claude/hooks-daemon"
# In the daemon's own repository that directory holds only a link to bin/hooks-daemon: the
# daemon's scripts and venv are those of the project root (GitHub #1097).
if [ ! -f "$DAEMON_DIR/scripts/lib/resolve_venv.sh" ] \
    && [ -f "$PROJECT_ROOT/scripts/lib/resolve_venv.sh" ]; then
    DAEMON_DIR="$PROJECT_ROOT"
fi

# Plan 00285: resolve the canonical venv library via DAEMON_DIR, not via
# this script's own directory. After the self-bootstrap re-exec above, this
# script may be running from a mktemp copy with no sibling shim on disk at
# all — but DAEMON_DIR is derived from PROJECT_ROOT (walked up from $(pwd)),
# which survives the re-exec intact. DAEMON_DIR is a full checkout of the
# daemon repo, so its scripts/lib/resolve_venv.sh is always present.
RESOLVE_LIB="$DAEMON_DIR/scripts/lib/resolve_venv.sh"
if [ ! -f "$RESOLVE_LIB" ]; then
    # A linked worktree has the tracked config and not the ignored daemon: the install is
    # fine, and it is in the main checkout (GitHub #953).
    if [ -f "$PROJECT_ROOT/.git" ] \
        && COMMON_DIR="$(git -C "$PROJECT_ROOT" rev-parse --git-common-dir)" \
        && MAIN_ROOT="$(cd "$PROJECT_ROOT" && cd "$COMMON_DIR/.." && pwd -P)" \
        && [ -f "$MAIN_ROOT/.claude/hooks-daemon/scripts/lib/resolve_venv.sh" ]; then
        echo "❌ $PROJECT_ROOT is a linked git worktree and holds no daemon of its own." >&2
        echo "   The daemon of this project is in the main checkout: run it from $MAIN_ROOT" >&2
        exit 5
    fi
    echo "❌ venv resolver missing at $RESOLVE_LIB" >&2
    echo "   Reinstall or upgrade the daemon to restore scripts/lib/." >&2
    exit 5
fi
# shellcheck disable=SC1090  # path is computed at runtime from DAEMON_DIR
source "$RESOLVE_LIB"

if ! PYTHON="$(resolve_venv_python "$DAEMON_DIR")"; then
    echo "❌ could not resolve a usable venv under $DAEMON_DIR" >&2
    echo "   Run the installer/upgrade to rebuild it." >&2
    exit 5
fi

echo "Claude Code Hooks Daemon - Health Check"
echo ""

# The resolver already gated this path; ask the gate again so a venv whose
# interpreter drifted after resolution is never run (Plan 00555).
if ! venv_python_usable "$PYTHON"; then
    echo "❌ Python venv not usable: $PYTHON"
    echo ""
    echo "Daemon installation may be corrupted. Try reinstalling."
    exit 1
fi

# Get daemon status
echo "═══════════════════════════════════════"
echo "DAEMON STATUS"
echo "═══════════════════════════════════════"

"$PYTHON" -m claude_code_hooks_daemon.daemon.cli status 2>&1 || {
    echo ""
    echo "❌ Daemon status check failed"
    echo ""
    echo "Try restarting the daemon:"
    echo "  $DAEMON_DIR/bin/hooks-daemon restart"
    exit 1
}

echo ""
echo "═══════════════════════════════════════"
echo "CONFIGURATION"
echo "═══════════════════════════════════════"

CONFIG_FILE="$PROJECT_ROOT/.claude/hooks-daemon.yaml"
if [ -f "$CONFIG_FILE" ]; then
    echo "✓ Config file: $CONFIG_FILE"

    # Validate config
    if "$PYTHON" -m claude_code_hooks_daemon.daemon.cli config-validate "$CONFIG_FILE" 2>&1 | grep -q '"valid": true'; then
        echo "✓ Config validation: PASSED"
    else
        echo "⚠️  Config validation: FAILED"
        echo ""
        echo "Run for details:"
        echo "  $DAEMON_DIR/bin/hooks-daemon config-validate $CONFIG_FILE"
    fi
else
    echo "❌ Config file missing: $CONFIG_FILE"
fi

echo ""
echo "═══════════════════════════════════════"
echo "HANDLERS"
echo "═══════════════════════════════════════"

# Count handlers via the daemon's own machine-readable count flag (Plan 00101
# niggles report Issue 2): scraping the human-formatted handler list with grep
# was fragile and broke silently when the display format added a [T]/[-] column.
HANDLER_COUNT=$("$PYTHON" -m claude_code_hooks_daemon.daemon.cli handlers --count)
HANDLER_COUNT_RC=$?
if [ $HANDLER_COUNT_RC -ne 0 ] || [ -z "$HANDLER_COUNT" ]; then
    echo "✗ Failed to query handler count (exit=$HANDLER_COUNT_RC)"
else
    echo "✓ Loaded handlers: $HANDLER_COUNT"
fi

echo ""
echo "═══════════════════════════════════════"
echo "RECENT ACTIVITY"
echo "═══════════════════════════════════════"

# Show last 5 log lines
echo "Last 5 log entries:"
"$PYTHON" -m claude_code_hooks_daemon.daemon.cli logs 2>/dev/null | tail -5 || echo "(no logs available)"

echo ""
echo "═══════════════════════════════════════"
echo ""
echo "✓ Health check complete"
echo ""
echo "For detailed logs:"
echo "  $DAEMON_DIR/bin/hooks-daemon logs"
echo ""
echo "To restart daemon:"
echo "  $DAEMON_DIR/bin/hooks-daemon restart"
