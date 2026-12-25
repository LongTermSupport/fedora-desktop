#!/usr/bin/env bash
# Test that ccy's informational options work from any directory, and that everything else
# still refuses to run outside a git repository root.
#
# Runs the real launcher from THIS repo (not the deployed /var/local copy), from a scratch
# directory that is not a repository, with HOME pointed at a scratch home and the container
# engine replaced by a stub on PATH that refuses every call, so no real engine, image or
# token store is touched.
#
# Every case runs against two launchers: the bash launcher as the checkout has it, and the pinned
# ccy release (files/usr/local/share/ccy/ccy-release.pin, Plan 00270 Task 4.3) laid out as
# play-claude-yolo.yml installs it: the release's Go front, downloaded and refused unless its
# sha256 is the pinned one, with the release tarball's launcher and the pin's ccy_libs beside it.
# The front answers --help itself and hands the rest to its bash, so both must pass alike.
# --version differs: the bash prints its version and hash, the release's front prints its tag;
# -v is the bash's answer in both.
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
unset GIT_DIR GIT_WORK_TREE

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
LAUNCHER="$REPO_ROOT/files/var/local/claude-yolo/claude-yolo"
# shellcheck source-path=SCRIPTDIR source=lib/ccy-test-limits.bash
. "$SCRIPT_DIR/lib/ccy-test-limits.bash" || exit 1
# shellcheck source-path=SCRIPTDIR source=lib/ccy-test-release-pin.bash
. "$SCRIPT_DIR/lib/ccy-test-release-pin.bash" || exit 1

if [ ! -f "$LAUNCHER" ]; then
    echo "FAIL: launcher not found at $LAUNCHER" >&2
    exit 1
fi
# The bash launcher sources the lib/ beside it, so this suite judges every file in that tree.
if [ ! -d "$REPO_ROOT/files/var/local/claude-yolo/lib" ]; then
    echo "FAIL: the launcher's lib/ is missing beside $LAUNCHER" >&2
    exit 1
fi

# launcher_version <launcher>: the version it carries, or nothing.
launcher_version() { awk -F'"' '/^CCY_VERSION=/ { print $2; exit }' "$1"; }
WANT_VERSION=$(launcher_version "$LAUNCHER")
if [ -z "$WANT_VERSION" ]; then
    echo "FAIL: could not read CCY_VERSION from $LAUNCHER" >&2
    exit 1
fi

RELEASE_PIN="$REPO_ROOT/files/usr/local/share/ccy/ccy-release.pin"
ccy_release_init || exit 1

SCRATCH="$(mktemp -d)"
trap 'rm -rf "$SCRATCH"' EXIT
NOT_A_REPO="$SCRATCH/not-a-repo"
FAKE_HOME="$SCRATCH/home"
STUB_BIN="$SCRATCH/bin"
ENGINE_CALLS="$SCRATCH/engine-calls"
RELEASE_DIR="$SCRATCH/release"
RELEASE_TREE="$SCRATCH/release-tree"
mkdir -p "$NOT_A_REPO" "$FAKE_HOME" "$STUB_BIN" "$RELEASE_DIR" "$RELEASE_TREE"
ccy_test_limits "$FAKE_HOME" || exit 1

# The release's install: its front and its tarball, each refused unless its sha256 is the pinned
# one, the tarball's launcher beside the front as claude-yolo.bash and its lib/, as the play lays
# them out (tasks/ccy-release-command.yml, tasks/ccy-release-tree.yml).
fetch_pinned "claude-yolo-linux-$RELEASE_GOARCH" "$RELEASE_DIR/claude-yolo" || exit 1
fetch_pinned "ccy-$RELEASE_VERSION.tar.gz" "$SCRATCH/release.tar.gz" || exit 1
if ! tar -xzf "$SCRATCH/release.tar.gz" -C "$RELEASE_TREE"; then
    echo "FAIL: the pinned ccy release tarball did not unpack" >&2
    exit 1
fi
chmod 755 "$RELEASE_DIR/claude-yolo"
cp "$RELEASE_TREE/files/var/local/claude-yolo/claude-yolo" "$RELEASE_DIR/claude-yolo.bash"
chmod 755 "$RELEASE_DIR/claude-yolo.bash"
# The libs exactly as the play installs them: the pin's ccy_libs list, the one list
# tasks/claude-yolo-image.yml loops over. A tarball lib the list leaves out fails here, since the
# play would not install it.
mapfile -t RELEASE_LIBS < <(awk '/^ccy_libs:/ { in_list = 1; next } in_list && /^  - / { print $2; next } in_list { exit }' "$RELEASE_PIN")
if [ "${#RELEASE_LIBS[@]}" -eq 0 ]; then
    echo "FAIL: $RELEASE_PIN gives no ccy_libs" >&2
    exit 1
fi
mkdir -p "$RELEASE_DIR/lib"
for lib in "${RELEASE_LIBS[@]}"; do
    if ! cp "$RELEASE_TREE/files/var/local/claude-yolo/lib/$lib" "$RELEASE_DIR/lib/$lib"; then
        echo "FAIL: the release tarball's lib/ holds no $lib, which ccy_libs names" >&2
        exit 1
    fi
done
for path in "$RELEASE_TREE/files/var/local/claude-yolo/lib"/*; do
    [ -f "$path" ] || continue
    if [ ! -f "$RELEASE_DIR/lib/${path##*/}" ]; then
        echo "FAIL: the release tarball ships lib/${path##*/}, which $RELEASE_PIN's ccy_libs does not name, so the play would not install it" >&2
        exit 1
    fi
done
# Every machine-only command (_ccy-*) the installed libs call is installed under that name: the
# pin's ccy_lib_commands maps the release command to it, and play-claude-yolo.yml installs each
# entry under its mapped name. The release's assets cannot carry the _ (Go skips such cmd/ dirs).
CLAUDE_PLAY="$REPO_ROOT/playbooks/imports/play-claude-yolo.yml"
mapfile -t LIB_COMMANDS < <(awk '/^ccy_lib_commands:/ { in_map = 1; next } in_map && /^  [^ ]+: [^ ]+$/ { sub(":", "", $1); print $1 " " $2; next } in_map { exit }' "$RELEASE_PIN")
if [ "${#LIB_COMMANDS[@]}" -eq 0 ]; then
    echo "FAIL: $RELEASE_PIN gives no ccy_lib_commands" >&2
    exit 1
fi
INSTALLED_NAMES=" "
for entry in "${LIB_COMMANDS[@]}"; do
    if ! grep -qF "ccy_command_dest: \"/home/{{ user_login }}/.local/bin/${entry##* }\"" "$CLAUDE_PLAY"; then
        echo "FAIL: $CLAUDE_PLAY does not install ${entry%% *} under its ccy_lib_commands name" >&2
        exit 1
    fi
    INSTALLED_NAMES+="${entry##* } "
done
# A renamed command's old copy is removed in the same run: the play's removal task deletes
# ~/.local/bin/<release name> for every ccy_lib_commands entry mapped to another name.
REMOVAL_TASK="$(awk '/- name: Remove the Old Name of a ccy Command the Libs Call by Another Name/ { on = 1 } on { print } on && /^$/ { exit }' "$CLAUDE_PLAY")"
for want in 'path: "/home/{{ user_login }}/.local/bin/{{ item.key }}"' 'state: absent' \
    'loop: "{{ ccy_release.ccy_lib_commands | dict2items }}"' 'when: item.key != item.value'; do
    if [[ "$REMOVAL_TASK" != *"$want"* ]]; then
        echo "FAIL: $CLAUDE_PLAY has no removal of a renamed ccy command's old copy with: $want" >&2
        exit 1
    fi
done
for entry in "${LIB_COMMANDS[@]}"; do
    case "${entry##* }" in
    "${entry%% *}" | "_${entry%% *}") ;;
    *)
        echo "FAIL: $RELEASE_PIN maps ${entry%% *} to ${entry##* }: only its own name or _ before it is allowed" >&2
        exit 1
        ;;
    esac
done
mapfile -t CALLED < <(grep -ohE '(^|[^A-Za-z0-9_-])_ccy-[a-z-]*[a-z]' "$RELEASE_DIR/lib"/* | grep -oE '_ccy-[a-z-]*[a-z]' | sort -u)
for name in "${CALLED[@]}"; do
    if [[ "$INSTALLED_NAMES" != *" $name "* ]]; then
        echo "FAIL: the release's libs call $name, which no ccy_lib_commands entry of $RELEASE_PIN installs" >&2
        exit 1
    fi
done
# Every build-context file the release's Dockerfile COPYs is staged by tasks/claude-yolo-image.yml,
# which copies the context file by file: one it leaves out fails the image build on the host.
IMAGE_TASKS="$REPO_ROOT/tasks/claude-yolo-image.yml"
mapfile -t STAGED < <(awk '$1 == "dest:" { d = $2; gsub(/"/, "", d); sub(/\{\{.*$/, "", d); print d }' "$IMAGE_TASKS")
mapfile -t COPIED < <(awk '$1 == "COPY" && $2 !~ /^--/ { print $2 }' "$RELEASE_TREE/files/var/local/claude-yolo/Dockerfile")
if [ "${#COPIED[@]}" -eq 0 ]; then
    echo "FAIL: the release's Dockerfile COPYs nothing from its build context" >&2
    exit 1
fi
for src in "${COPIED[@]}"; do
    target="/opt/claude-yolo/$src"
    staged=no
    for dest in "${STAGED[@]}"; do
        if [ "$dest" = "$target" ] || { [[ "$dest" == */ ]] && [[ "$target" == "$dest"* ]]; } ||
            { [[ "$target" == */ ]] && [[ "$dest" == "$target"* ]]; }; then
            staged=yes
        fi
    done
    if [ "$staged" = no ]; then
        echo "FAIL: the release's Dockerfile COPYs $src, which $IMAGE_TASKS does not stage at $target" >&2
        exit 1
    fi
done

# The engine stub: records each call and refuses it in podman's words for an image it does not
# have, so --help takes its "image not built" branch and nothing ever reaches a real engine. The
# words matter: ccy tells a missing image from an engine that failed by them.
cat >"$STUB_BIN/podman" <<STUB
#!/usr/bin/env bash
printf '%s\n' "\$*" >>"$ENGINE_CALLS"
echo 'Error: claude-yolo:latest: image not known' >&2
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
yes_no() {
    local rc=0
    "$@" || rc=$?
    case "$rc" in
        0) echo yes ;;
        1) echo no ;;
        *) echo "error: exit $rc from $1" ;;
    esac
}
says() { yes_no grep -qF -- "$1" <<<"$2"; }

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
    local entry
    # A directory find cannot search is an error, never "untouched".
    if ! entry="$(find "$NOT_A_REPO" -mindepth 1 -print -quit)"; then
        echo "error: find could not search $NOT_A_REPO"
    elif [ -z "$entry" ]; then
        echo yes
    else
        echo no
    fi
}
# other_engine_calls — the engine stub's calls beyond --help's image probe; grep's 1 is none,
# any other exit an UNREADABLE line the check does not want.
other_engine_calls() {
    local calls rc=0
    calls="$(grep -v -e '^image inspect claude-yolo:latest$' -- "$ENGINE_CALLS")" || rc=$?
    case "$rc" in
        0 | 1) printf '%s' "$calls" ;;
        *) printf 'UNREADABLE(grep exit %s on %s)' "$rc" "$ENGINE_CALLS" ;;
    esac
}

# version_case <name> <flag> <want text> <yes|no: a Hash: line> — one version option.
version_case() {
    local name="$1" flag="$2"
    run_ccy "$flag"
    check "[$name] ccy $flag exits 0 outside a repository" "0" "$RC"
    check "[$name] ccy $flag prints $3" "yes" "$(says "$3" "$OUT")"
    check "[$name] ccy $flag prints the integrity hash: $4" "$4" "$(says "Hash: " "$OUT")"
    check "[$name] ccy $flag says nothing about a repository" "no" "$(says "Not in a git repository" "$ERR")"
    check "[$name] ccy $flag writes nothing into the directory" "yes" "$(dir_untouched)"
}

# cases <name> <version> <--version's text> <yes|no: --version prints the hash> — every case,
# against the launcher RUN names, whose bash launcher carries CCY_VERSION <version>.
cases() {
    local name="$1" version="$2" flag args label argv
    : >"$ENGINE_CALLS"
    echo ""
    echo "=== [$name] informational options work outside a repository ==="

    version_case "$name" --version "$3" "$4"
    version_case "$name" -v "ccy version $version" yes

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
        "" "$(other_engine_calls)"
}

RUN=(bash "$LAUNCHER")
cases bash "$WANT_VERSION" "ccy version $WANT_VERSION" yes
RUN=("$RELEASE_DIR/claude-yolo")
cases release "$RELEASE_VERSION" "$RELEASE_TAG" no

echo ""
echo "=== [release] the pin and the release agree ==="
check "[release] the tarball's VERSION is the pinned version" "$RELEASE_VERSION" "$(cat "$RELEASE_TREE/VERSION")"
check "[release] the tarball's launcher carries the pinned version" "$RELEASE_VERSION" \
    "$(launcher_version "$RELEASE_TREE/files/var/local/claude-yolo/claude-yolo")"
check "[release] the tarball's source-commit is the pinned commit" "$(pin_value ccy_source_commit)" \
    "$(cat "$RELEASE_TREE/files/var/local/claude-yolo/source-commit")"

# cc's deny rules live in the release, which this checkout holds no copy of: the guard test of the
# Matrix client list (CLAUDE/QA.md, matrix-client-guard-uncovered) reads them from the unpacked
# tree it is given, and skips where it is given none, so this is the run that judges them. Its
# inputs are named here so that qa-changed picks this suite for a change to either, not only
# the go check where the guard skips: src-go/internal/matrixclientguards/guards_test.go and
# helpers/pingbus/matrix_clients.json.
echo ""
echo "=== [release] cc's deny rules cover every Matrix client ==="
deny_guard() { # deny_guard <unpacked release tree>: the guard test's whole output
    CCY_RELEASE_TREE="$1" go -C "$REPO_ROOT/src-go" test ./internal/matrixclientguards \
        -run '^TestTheDenyRulesCoverEveryClient$' -v -count=1 2>&1
}
guard_out="$(deny_guard "$RELEASE_TREE")"
check "[release] the deny-coverage guard ran on the release's file and passed" yes \
    "$(says '--- PASS: TestTheDenyRulesCoverEveryClient' "$guard_out")"
check "[release] the guard was not skipped" no "$(says '--- SKIP' "$guard_out")"
# The same guard on a copy of the release's file with one rule removed must fail.
MUTANT_TREE="$SCRATCH/mutant-release-tree"
mkdir -p "$MUTANT_TREE/files/var/local/claude-code"
awk '/"Read\(~\// && !done { done = 1; next } { print }' \
    "$RELEASE_TREE/files/var/local/claude-code/cc-teams-settings.json" \
    >"$MUTANT_TREE/files/var/local/claude-code/cc-teams-settings.json"
guard_mutant_out="$(deny_guard "$MUTANT_TREE")"
check "[release] the guard fails on a release file with a deny rule removed" yes \
    "$(says '--- FAIL: TestTheDenyRulesCoverEveryClient' "$guard_mutant_out")"
check "[release] ...and names the rule it is missing" yes "$(says 'matrix-client-guard-uncovered' "$guard_mutant_out")"
# Every command the plays install from the release is pinned for both architectures.
mapfile -t release_commands < <(cd "$REPO_ROOT" && {
    awk '$1 == "ccy_command_name:" && $2 !~ /[{]/ { print $2 }' playbooks/imports/play-claude-yolo.yml \
        playbooks/imports/play-claude-code-consumer.yml
    awk '$1 == "freeze_tool:" { print $2 }' playbooks/imports/optional/common/play-podfreeze.yml \
        playbooks/imports/optional/common/play-lxcfreeze.yml
})
check "[release] the plays install the release's commands" 15 "${#release_commands[@]}"
for cmd in "${release_commands[@]}"; do
    for arch in amd64 arm64; do
        check "[release] $cmd-linux-$arch is pinned" yes \
            "$([[ "$(pin_value "$cmd-linux-$arch")" =~ ^[0-9a-f]{64}$ ]] && echo yes || echo no)"
    done
done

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
echo "=== [release] the way back ==="

# The release's --version is its tag, answered before anything else (its version package), so
# under CCY_LEGACY it is -v that the bash answers.
RUN=(env CCY_LEGACY=1 "$RELEASE_DIR/claude-yolo")
run_ccy -v
check "[release] CCY_LEGACY=1 ccy -v exits 0 (the bash answers)" "0" "$RC"
check "[release] CCY_LEGACY=1 ccy -v prints the bash's version, not the tag" "yes no" \
    "$(says "ccy version $RELEASE_VERSION" "$OUT") $(says "$RELEASE_TAG" "$OUT")"
run_ccy --version
check "[release] CCY_LEGACY=1 ccy --version still prints the release's tag" "$RELEASE_TAG" "$OUT"

echo ""
echo "Summary: $passed passed, $failed failed"
echo "passed: $passed   failed: $failed"
if [ "$failed" -gt 0 ]; then
    exit 1
fi
