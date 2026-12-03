#!/usr/bin/env bash
# Test that ccy's informational options work from any directory, and that everything else
# still refuses to run outside a git repository root.
#
# Runs the real launcher from THIS repo (not the deployed /var/local copy), from a scratch
# directory that is not a repository, with HOME pointed at a scratch home and the container
# engine replaced by a stub on PATH that refuses every call, so no real engine, image or
# token store is touched.
#
# Every case runs against two launchers: the bash launcher as the checkout has it, and the Go
# front (src-go/cmd/claude-yolo, Plan 00191 Task 4.5) built and laid out as play-claude-yolo.yml
# installs it, with a copy of the bash launcher beside it as claude-yolo.bash and lib/. The front
# answers --version and --help itself and hands the rest to that copy, so both must pass alike.
# Last, the bash launcher by its source path from a scratch repository root, under a timeout and
# a process ceiling: it refuses at once rather than ask itself (issue #478).
#
# WHY THIS EXISTS. The repository-root check ran before any option was read, so asking
# `ccy --version` from a home directory failed with "Not in a git repository root
# directory". An option that only prints and exits operates on no project, so it must not
# need one: --version/-v, --help/-h and a bare --list-tokens. Anything that starts or
# changes a session keeps the check, so the refusal cases matter as much as the passes.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
LAUNCHER="$REPO_ROOT/files/var/local/claude-yolo/claude-yolo"
# shellcheck source-path=SCRIPTDIR source=lib/ccy-test-limits.bash
. "$SCRIPT_DIR/lib/ccy-test-limits.bash" || exit 1

if [ ! -f "$LAUNCHER" ]; then
    echo "FAIL: launcher not found at $LAUNCHER" >&2
    exit 1
fi

WANT_VERSION=$(grep -m1 '^CCY_VERSION=' "$LAUNCHER" | cut -d'"' -f2)
if [ -z "$WANT_VERSION" ]; then
    echo "FAIL: could not read CCY_VERSION from $LAUNCHER" >&2
    exit 1
fi

if ! command -v go >/dev/null; then
    echo "FAIL: go is not installed (playbooks/imports/play-golang.yml installs it)" >&2
    exit 1
fi

SCRATCH="$(mktemp -d)"
trap 'rm -rf "$SCRATCH"' EXIT
NOT_A_REPO="$SCRATCH/not-a-repo"
FAKE_HOME="$SCRATCH/home"
STUB_BIN="$SCRATCH/bin"
ENGINE_CALLS="$SCRATCH/engine-calls"
FRONT_DIR="$SCRATCH/front"
mkdir -p "$NOT_A_REPO" "$FAKE_HOME" "$STUB_BIN" "$FRONT_DIR"
ccy_test_limits "$FAKE_HOME" || exit 1

# The front's install: the binary as the play builds it, the bash launcher and lib/ beside it.
cp -r "$REPO_ROOT/files/var/local/claude-yolo/lib" "$FRONT_DIR/lib"
cp "$LAUNCHER" "$FRONT_DIR/claude-yolo.bash"
chmod 755 "$FRONT_DIR/claude-yolo.bash"
if ! build_out="$(cd "$REPO_ROOT/src-go" && go build -trimpath -buildvcs=false \
    -ldflags "-X main.Version=$WANT_VERSION" -o "$FRONT_DIR/claude-yolo" ./cmd/claude-yolo 2>&1)"; then
    echo "FAIL: the Go front did not build:" >&2
    echo "$build_out" >&2
    exit 1
fi

# The engine stub: records each call and refuses it, so --help takes its "image not built"
# branch and nothing ever reaches a real engine.
cat >"$STUB_BIN/podman" <<STUB
#!/usr/bin/env bash
printf '%s\n' "\$*" >>"$ENGINE_CALLS"
exit 1
STUB
chmod 755 "$STUB_BIN/podman"

# One token fixture so --list-tokens has something to list. Only the filename is read.
TOKEN_EXPIRY="$(date -d '+365 days' +%Y-%m-%d)"
mkdir -p "$FAKE_HOME/.claude-tokens/ccy/tokens"
printf 'placeholder-not-a-real-token\n' >"$FAKE_HOME/.claude-tokens/ccy/tokens/fixture.$TOKEN_EXPIRY.token"

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want: %s\n        got:  %s\n' "$label" "$want" "$got"
    fi
}
says() { if grep -qF -- "$1" <<<"$2"; then echo yes; else echo no; fi; }

OUT=""
ERR=""
RC=0
RUN=()
# run_ccy <args...> — runs the launcher under test (RUN) from the non-repo directory under the
# scratch home.
run_ccy() {
    RC=0
    OUT=$(cd "$NOT_A_REPO" && env HOME="$FAKE_HOME" PATH="$STUB_BIN:$PATH" \
        CCY_CONTAINER_ENGINE=podman "${RUN[@]}" "$@" 2>"$SCRATCH/stderr") || RC=$?
    ERR=$(cat "$SCRATCH/stderr")
}
dir_untouched() {
    if [ -z "$(find "$NOT_A_REPO" -mindepth 1 -print -quit)" ]; then echo yes; else echo no; fi
}

# cases <name> — every case, against the launcher RUN names.
cases() {
    local name="$1" flag args label argv
    : >"$ENGINE_CALLS"
    echo ""
    echo "=== [$name] informational options work outside a repository ==="

    for flag in --version -v; do
        run_ccy "$flag"
        check "[$name] ccy $flag exits 0 outside a repository" "0" "$RC"
        check "[$name] ccy $flag prints the launcher's own version" "yes" "$(says "ccy version $WANT_VERSION" "$OUT")"
        check "[$name] ccy $flag prints the integrity hash" "yes" "$(says "Hash: " "$OUT")"
        check "[$name] ccy $flag says nothing about a repository" "no" "$(says "Not in a git repository" "$ERR")"
        check "[$name] ccy $flag writes nothing into the directory" "yes" "$(dir_untouched)"
    done

    for flag in --help -h; do
        run_ccy "$flag"
        check "[$name] ccy $flag exits 0 outside a repository" "0" "$RC"
        check "[$name] ccy $flag prints the usage" "yes" "$(says "Usage: ccy [OPTIONS] [CLAUDE_ARGS...]" "$OUT")"
        check "[$name] ccy $flag reports the image is not built (stub engine)" "yes" "$(says "Container image not built yet" "$OUT")"
        check "[$name] ccy $flag says nothing about a repository" "no" "$(says "Not in a git repository" "$ERR")"
        check "[$name] ccy $flag writes nothing into the directory" "yes" "$(dir_untouched)"
    done

    run_ccy --list-tokens
    check "[$name] ccy --list-tokens exits 0 outside a repository" "0" "$RC"
    check "[$name] ccy --list-tokens lists the fixture token" "yes" "$(says "fixture" "$OUT")"
    check "[$name] ccy --list-tokens says nothing about a repository" "no" "$(says "Not in a git repository" "$ERR")"
    check "[$name] ccy --list-tokens writes nothing into the directory" "yes" "$(dir_untouched)"

    echo ""
    echo "=== [$name] anything that operates on a project still needs a repository root ==="

    # A bare launch, a launch with a claude argument, an option that changes a project, and
    # --list-tokens alongside a launch option: the informational exemption is for the option
    # on its own, so a combined command line goes through the full check as before.
    for args in "" "--rebuild" "--prevent" "--custom" "--list-tokens --engine podman" "fix the bug"; do
        if [ -z "$args" ]; then
            run_ccy
            label="ccy (no arguments)"
        elif [ "$args" = "fix the bug" ]; then
            run_ccy "fix the bug"
            label="ccy \"fix the bug\""
        else
            read -r -a argv <<<"$args"
            run_ccy "${argv[@]}"
            label="ccy $args"
        fi
        check "[$name] $label exits 1 outside a repository" "1" "$RC"
        check "[$name] $label names the repository-root error" "yes" "$(says "Not in a git repository root directory" "$ERR")"
        check "[$name] $label writes nothing into the directory" "yes" "$(dir_untouched)"
    done

    check "[$name] no case reached a container engine beyond --help's image probe" \
        "" "$(grep -v '^image inspect claude-yolo:latest$' "$ENGINE_CALLS")"
}

RUN=(bash "$LAUNCHER")
cases bash
RUN=("$FRONT_DIR/claude-yolo")
cases front

echo ""
echo "=== [bash] run by its source path in a repository root, the launcher never asks itself ==="
# Issue #478. Run by its source path, $SCRIPT_DIR/claude-yolo is the bash launcher itself, not
# the Go front: a front flag it did not refuse would start the same launch again in a child,
# which asks again, a fork chain that fills a container's memory. Each run here is bounded twice,
# by timeout and by a process ceiling a little above what this user runs now, so a regression
# fails the case instead of the machine.
SELF_REPO="$SCRATCH/self-call-repo"
if ! mkdir -p "$SELF_REPO" || ! git -C "$SELF_REPO" init -q; then
    echo "FAIL: could not make the scratch repository $SELF_REPO" >&2
    exit 1
fi
# user_procs — how many processes the kernel counts against this user's ceiling, found by
# trying ceilings: it counts processes /proc here does not show (the same user elsewhere).
user_procs() {
    local lo=0 hi n
    hi=$(ulimit -u)
    [ "$hi" != unlimited ] || hi=4194304
    while [ $((hi - lo)) -gt 1 ]; do
        n=$(((lo + hi) / 2))
        # timeout forks once and fails at once; bash's own fork would retry with back-off.
        if (ulimit -u "$n" 2>/dev/null && exec timeout 5 true 2>/dev/null); then hi=$n; else lo=$n; fi
    done
    echo "$lo"
}
CEILING=$(($(user_procs) + 200))
# run_bounded <args...> — the checkout's bash launcher, by its source path, from the scratch
# repository root, under the process ceiling and the timeout.
# A setup step that fails (the directory, the ceiling) exits SETUP_FAILED and is reported on its
# own, never read as the launcher's exit 1.
SETUP_FAILED=97
run_bounded() {
    RC=0
    : >"$SCRATCH/stderr"
    OUT=$(cd "$SELF_REPO" || exit "$SETUP_FAILED"
        ulimit -u "$CEILING" || exit "$SETUP_FAILED"
        exec env HOME="$FAKE_HOME" PATH="$STUB_BIN:$PATH" CCY_CONTAINER_ENGINE=podman \
            timeout -k 5 20 bash "$LAUNCHER" "$@" 2>"$SCRATCH/stderr") || RC=$?
    ERR=$(cat "$SCRATCH/stderr")
    if [ "$RC" -eq "$SETUP_FAILED" ]; then
        failed=$((failed + 1))
        printf '  FAIL  [bash] the bounded run of ccy %s could not be set up (directory or process ceiling %s)\n' "$*" "$CEILING"
    fi
}
# The questions the launcher itself asks the front.
for flag in --read-launch-config --claude-versions --check-network; do
    run_bounded "$flag"
    check "[bash] ccy $flag exits 1 at once (not 124, the timeout)" "1" "$RC"
    check "[bash] ccy $flag says the Go front answers it" "yes" "$(says "ccy $flag is answered by the Go front" "$ERR")"
    check "[bash] ccy $flag says the launcher is not that front" "yes" "$(says "claude-yolo is this bash launcher itself" "$ERR")"
    check "[bash] ccy $flag says how to run ccy, not CCY_LEGACY" "yes no" \
        "$(says "Run ccy through the Go front" "$ERR") $(says "CCY_LEGACY" "$ERR")"
done
for flag in --checkout-files --checkout-file --env-local-copy; do
    run_bounded "$flag" "$SELF_REPO" gitignore
    check "[bash] ccy $flag exits 1 at once (not 124, the timeout)" "1" "$RC"
    check "[bash] ccy $flag says the Go front answers it" "yes" "$(says "ccy $flag is answered by the Go front" "$ERR")"
    check "[bash] ccy $flag says how to run ccy, not CCY_LEGACY" "yes no" \
        "$(says "Run ccy through the Go front" "$ERR") $(says "CCY_LEGACY" "$ERR")"
done
run_bounded
check "[bash] a launch by the source path exits 1 at once (not 124, the timeout)" "1" "$RC"
check "[bash] it says the launcher is its own front" "yes" "$(says "claude-yolo is this bash launcher itself" "$ERR")"
check "[bash] it says how to run ccy instead" "yes" "$(says "Run ccy through the Go front" "$ERR")"
check "[bash] it writes nothing into the repository" "" "$(cd "$SELF_REPO" && find . -mindepth 1 -maxdepth 1 ! -name .git)"

echo ""
echo "=== [front] the way back and the failure that is never silent ==="

# CCY_LEGACY sends even --version to the bash launcher beside the front: same answer.
RUN=(env CCY_LEGACY=1 "$FRONT_DIR/claude-yolo")
run_ccy --version
check "[front] CCY_LEGACY=1 ccy --version exits 0 (the bash answers)" "0" "$RC"
check "[front] CCY_LEGACY=1 ccy --version prints the version" "yes" "$(says "ccy version $WANT_VERSION" "$OUT")"

# With the bash launcher gone, a hand-over fails and names the path.
rm "$FRONT_DIR/claude-yolo.bash"
RUN=("$FRONT_DIR/claude-yolo")
run_ccy --token work
check "[front] with no bash launcher beside it a launch exits 1" "1" "$RC"
check "[front] the error names the missing bash launcher" "yes" "$(says "$FRONT_DIR/claude-yolo.bash" "$ERR")"

echo ""
echo "Summary: $passed passed, $failed failed"
echo "passed: $passed   failed: $failed"
if [ "$failed" -gt 0 ]; then
    exit 1
fi
