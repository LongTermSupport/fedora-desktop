#!/usr/bin/env bash
# Unit-test ccy_build_failure_prompt (files/var/local/claude-yolo/lib/build-failure-prompt.bash).
#
# WHY THIS EXISTS. When a project's Dockerfile fails to build, ccy starts the session on its base
# image with a diagnostic first prompt. A team seat started that way joined its team silently,
# without the project's tools (Plan 00265 R25). The prompt now tells such a seat to say so to its
# coordinator before it takes any work; a seat with no team is told nothing about teams.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
LIB="$REPO_ROOT/files/var/local/claude-yolo/lib/build-failure-prompt.bash"

if [ ! -f "$LIB" ]; then
    echo "FAIL: build-failure-prompt.bash not found at $LIB" >&2
    exit 1
fi

# shellcheck source=/dev/null
source "$LIB"

if ! declare -F ccy_build_failure_prompt >/dev/null; then
    echo "FAIL: ccy_build_failure_prompt is not defined after sourcing the library" >&2
    exit 1
fi

passed=0
failed=0
# has <label> <want yes|no> <needle> <text>
has() {
    local label="$1" want="$2" needle="$3" text="$4" got=no
    case "$text" in *"$needle"*) got=yes ;; esac
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want %s: %s\n' "$label" "$want" "$needle" >&2
    fi
}

# shellcheck source=scripts/lib/_suite-work.inc.bash
source "$REPO_ROOT/scripts/lib/_suite-work.inc.bash" || exit 1
work="$(suite_work_make "$REPO_ROOT" test-ccy-build-failure-prompt)" || exit 1
export GIT_CEILING_DIRECTORIES="$REPO_ROOT/untracked"
trap 'rm -rf "$work"' EXIT
log="$work/build.log"
for i in $(seq 1 60); do printf 'build line %s\n' "$i"; done > "$log"

solo="$(ccy_build_failure_prompt "$log" '')"
team="$(ccy_build_failure_prompt "$log" 'alpha,beta')"

# ── what every diagnostic prompt says ────────────────────────────────────────────────
has "the prompt names the Dockerfile" yes ".claude/ccy/Dockerfile failed to build" "$solo"
has "the prompt gives the host log path" yes "$log" "$solo"
has "the prompt carries the last line of the log" yes "build line 60" "$solo"
has "the prompt carries the 50th line from the end" yes "build line 11" "$solo"
has "the prompt does not carry older lines" no "build line 10
" "$solo"
has "the prompt says to re-run ccy after the fix" yes "re-run: ccy" "$solo"

# ── a seat with no team is told nothing about teams ──────────────────────────────────
has "a seat with no team is not told to tell a coordinator" no "coordinator" "$solo"

# ── a team seat says it runs on the fallback image before it takes work (R25) ────────
has "a team seat is told it runs on the base image" yes "ccy's base image" "$team"
has "a team seat is told the project's tools are missing" yes "without this project's tools" "$team"
has "a team seat is told to tell its coordinator first" yes "before you take any work" "$team"
has "a team seat is told how to tell its coordinator" yes "teamchat say --to-coordinator" "$team"
has "a team seat is told to say what it cannot do" yes "what you cannot do" "$team"
has "the team paragraph names the teams" yes "alpha,beta" "$team"
has "a team seat still gets the diagnostic" yes "build line 60" "$team"
has "a team seat is told why: the build failed" yes "because the project's image failed to build" "$team"

# ── a launch that skipped the project image (--disable-custom-docker) says so too ────
skipped="$(ccy_base_image_team_note 'alpha' 'the launch said --disable-custom-docker')"
has "a skipped image tells the team seat it runs without the tools" yes "without this project's tools" "$skipped"
has "a skipped image names its reason" yes "because the launch said --disable-custom-docker" "$skipped"
has "a skipped image tells the seat to tell its coordinator first" yes "before you take any work" "$skipped"
has "a skipped image without teams prints nothing" yes "[]" "[$(ccy_base_image_team_note '' 'any')]"

# ── a missing log is refused: a prompt with no evidence would send the agent guessing ─
if out="$(ccy_build_failure_prompt "$work/absent.log" '' 2>/dev/null)"; then
    has "a missing log is refused" yes "REFUSED" "accepted"
else
    has "a refused prompt prints nothing on stdout" yes "[]" "[$out]"
fi

printf '\npassed: %s failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
