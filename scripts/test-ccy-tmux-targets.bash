#!/usr/bin/env bash
# Test the tmux targets ccy names its sessions by against a REAL tmux server (Plan 00135
# Task 7.1, fedora-desktop#69).
#
# WHY THIS EXISTS. `ccy-sessions verify-restore` once captured a pane with `-t "=name"`.
# Real tmux refuses that ("can't find pane: =name"): `=name` is a SESSION target, and a
# pane command needs `=name:`. The suites that cover ccy-sessions run it under a fake tmux,
# and that fake stripped the `=`, so they passed while every verify-restore on a host
# failed on its first session. A fake can only be as right as its author's idea of tmux;
# this suite asks tmux itself.
#
# HOW. A private tmux server, on a label of its own under a socket directory of its own
# (never the server a user or a ccy session is running on), holds one session with `cat`
# in its pane. Every `-t`/`-s` target in lib/tmux-session.bash and the Go port's pane-target
# function is read out of the source, not retyped here, and run through the library's own ccy_tmux against
# that server: a pane command's form must reach the pane, a session command's form the
# session. The bare `=name` pane form must be refused, so the #69 defect cannot come back
# with this suite green. The library's own readers (ccy_tmux_list, _ccy_tmux_clients) are
# run too, because they recognise tmux's error wording and only real tmux has it.
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
LIB_DIR="$REPO_ROOT/files/var/local/claude-yolo/lib"
# ccy-sessions is a Go binary (Plan 00191), so there is no tool source text to scan: the
# targets are read from the library, which the launchers still use, and from tmuxccy's one
# pane-target function, and the built binary is run against the same real server.
PANES_GO="$REPO_ROOT/src-go/internal/tmuxccy/panes.go"
SOURCES=("$LIB_DIR/tmux-session.bash")

for f in "${SOURCES[@]}" "$LIB_DIR/common-pure.bash" "$PANES_GO"; do
    if [ ! -f "$f" ]; then
        echo "FAIL: $f does not exist" >&2
        exit 1
    fi
done
if ! command -v tmux >/dev/null; then
    echo "FAIL: tmux not found — this suite drives a real tmux server and cannot pass without it." >&2
    echo "  In a ccy session it comes from .claude/ccy/Dockerfile: start ccy again so the project image is rebuilt." >&2
    echo "  On the host, play-claude-yolo.yml installs it; in CI, the QA workflow does." >&2
    exit 1
fi

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want: %q\n        got:  %q\n' "$label" "$want" "$got" >&2
    fi
}

# ── the private server ────────────────────────────────────────────────────────────────
# mktemp's default directory, not the repo: a unix socket path is limited to 107 bytes, and
# a checkout can sit deep enough to pass that.
SOCK_DIR="$(mktemp -d)"
export TMUX_TMPDIR="$SOCK_DIR"
unset TMUX TMUX_PANE

# shellcheck source=/dev/null
source "$LIB_DIR/common-pure.bash"
# shellcheck source=/dev/null
source "$LIB_DIR/tmux-session.bash"
# A directory of its own keeps this suite off every real server. The Go binary cannot be
# pointed at another label, so the server is the one ccy uses, CCY_TMUX_SOCKET as the library
# just sourced sets it (never a copy; were it to differ from the Go binary's, the cases that
# drive both would fail), alone in this private directory.
BUILD_DIR="$(mktemp -d)"

cleanup() {
    tmux -L "$CCY_TMUX_SOCKET" kill-server 2>/dev/null
    rm -rf "$SOCK_DIR" "$BUILD_DIR"
}
trap cleanup EXIT

NAME="ccy-target-test"
WORK="$SOCK_DIR/project"
mkdir -p "$WORK"

# Before the server exists: the library reads "no server" as an empty list, not a failure.
rc=0
out="$(ccy_tmux_list 2>&1)" || rc=$?
check "ccy_tmux_list with no server: empty, status 0" "0:" "$rc:$out"

if ! out="$(ccy_tmux -f /dev/null new-session -d -s "$NAME" -c "$WORK" -x 80 -y 24 cat 2>&1)"; then
    echo "FAIL: the private tmux server could not start: $out" >&2
    exit 1
fi
socket="$(ccy_tmux display-message -p -t "=${NAME}:" '#{socket_path}')"
case "$socket" in
"$SOCK_DIR"/*) ;;
*)
    echo "FAIL: the test server's socket is $socket, outside $SOCK_DIR; stopping before touching it." >&2
    exit 1
    ;;
esac

# ── the library's readers, against real tmux wording ──────────────────────────────────
check "ccy_tmux_list names the session, unattached, in its directory" \
    "$NAME 0 $WORK" "$(ccy_tmux_list)"
rc=0
out="$(_ccy_tmux_clients "$NAME" 2>&1)" || rc=$?
check "_ccy_tmux_clients on a session with no terminal: none, status 0" "0:" "$rc:$out"
rc=0
out="$(_ccy_tmux_clients "$NAME-gone" 2>&1)" || rc=$?
check "_ccy_tmux_clients on a session that does not exist: silent status 2" "2:" "$rc:$out"

# ── every target in the source ────────────────────────────────────────────────────────
# One record per call: "<file>:<line> <subcommand> <target template>".
# D is a literal dollar sign, so the source's own variable references can be spelt here.
D='$'
TARGET_RE="(ccy_tmux|tmux -L \"[${D}]CCY_TMUX_SOCKET\") ([a-z-]+) .*-[ts] \"([^\"]*)\""
calls=()
for f in "${SOURCES[@]}"; do
    n=0
    while IFS= read -r line; do
        n=$((n + 1))
        if [[ "$line" =~ $TARGET_RE ]]; then
            calls+=("${f#"$REPO_ROOT"/}:$n ${BASH_REMATCH[2]} ${BASH_REMATCH[3]}")
        fi
    done <"$f"
done

# the template with the session's name in it; a template naming anything else is refused.
fill() {
    local t="$1" name="$2"
    # A name with its final ';' escaped for tmux's parser (tmux-command-word-unescaped).
    t="${t//"${D}{name/%;/\\\\;}"/$name}"
    t="${t//"${D}{name}"/$name}"
    t="${t//"${D}name"/$name}"
    t="${t//"${D}1"/$name}"
    case "$t" in
    *"$D"*) return 1 ;;
    esac
    printf '%s\n' "$t"
}

pane_template=""
for call in "${calls[@]}"; do
    read -r where sub template <<<"$call"
    if ! target="$(fill "$template" "$NAME")"; then
        check "$where: $sub's target $template names the session" "a session name" "$template"
        continue
    fi
    rc=0
    case "$sub" in
    capture-pane)
        out="$(ccy_tmux capture-pane -p -t "$target" 2>&1)" || rc=$?
        pane_template="$template"
        ;;
    send-keys)
        out="$(ccy_tmux send-keys -t "$target" -l " " 2>&1)" || rc=$?
        ;;
    list-clients)
        out="$(ccy_tmux list-clients -t "$target" 2>&1)" || rc=$?
        ;;
    kill-session)
        ccy_tmux new-session -d -s "$NAME-kill" -c "$WORK" cat
        target="$(fill "$template" "$NAME-kill")"
        out="$(ccy_tmux kill-session -t "$target" 2>&1)" || rc=$?
        if ccy_tmux has-session -t "=$NAME-kill" 2>/dev/null; then
            rc=99 out="the session outlived kill-session"
        fi
        ;;
    attach-session | detach-client)
        # Needing a terminal (attach) or an attached one (detach), these are resolved the
        # way tmux resolves every target-session, through has-session.
        out="$(ccy_tmux has-session -t "$target" 2>&1)" || rc=$?
        ;;
    *)
        rc=98 out="a tmux command this suite does not know; add it to the case above"
        ;;
    esac
    check "$where: $sub -t $template reaches the session (real tmux)" "0" "$rc${out:+ ($out)}"
done
# capture-pane, send-keys and kill-session are issued by the Go port only, and every pane
# target it builds comes from one function; its form is read from there.
if grep -qF 'return "=" + name + ":"' "$PANES_GO"; then
    pane_template="=${D}name:"
fi
have_calls=no
if [ "${#calls[@]}" -gt 0 ]; then
    have_calls=yes
fi
check "the source still holds tmux targets to test" "yes" "$have_calls"
have_pane=no
if [ -n "$pane_template" ]; then
    have_pane=yes
fi
check "a capture-pane target was among them" "yes" "$have_pane"

# ── the pane form reaches the pane, and the bare form is refused (#69) ────────────────
if [ -n "$pane_template" ]; then
    pane_target="$(fill "$pane_template" "$NAME")"
    marker="typed-through-$$"
    ccy_tmux send-keys -t "$pane_target" -l "$marker"
    ccy_tmux send-keys -t "$pane_target" Enter
    seen=no
    for _ in $(seq 50); do
        screen="$(ccy_tmux capture-pane -p -t "$pane_target")"
        if [[ "$screen" == *"$marker"* ]]; then
            seen=yes
            break
        fi
        sleep 0.1
    done
    check "keys sent to $pane_template show on the screen captured from it" "yes" "$seen"

    bare="${pane_target%:}"
    for sub in capture-pane send-keys; do
        rc=0
        if [ "$sub" = capture-pane ]; then
            out="$(ccy_tmux capture-pane -p -t "$bare" 2>&1)" || rc=$?
        else
            out="$(ccy_tmux send-keys -t "$bare" -l x 2>&1)" || rc=$?
        fi
        # tmux's refusal is the expected output, so it is shown only when the answer was not one.
        refused=no
        if [ "$rc" -ne 0 ] && [[ "$out" == *"can't find pane"* ]]; then
            refused=yes
        elif [ -n "$out" ]; then
            refused="no ($out)"
        fi
        check "$sub -t $bare (no colon) is refused: can't find pane" "yes" "$refused"
    done
fi

echo ""
echo "== which session a launcher IS, from inside real panes (ccy_tmux_current_session)"
# A launcher takes a session's name (its label, membership and record) only when its pane was
# started for it. One run from a shell inside another session's pane, as an agent's command
# there is, inherits that pane's TMUX and TMUX_PANE and must come out nameless.
WHO="$SOCK_DIR/who.bash"
cat >"$WHO" <<'EOF'
source "$1/common-pure.bash"
source "$1/tmux-session.bash"
out=$(ccy_tmux_current_session 2>&1)
rc=$?
tmp=$(mktemp -- "$2.tmp.XXXXXXXXXX") || exit 1
printf '%s rc=%s\n' "$out" "$rc" >"$tmp"
mv "$tmp" "$2"
EOF
# The registry's own trampoline, which every ccy session's pane runs the launcher under.
tramp="$(
    # shellcheck source=/dev/null
    source "$LIB_DIR/session-registry.bash"
    ccy_registry_trampoline "$SOCK_DIR/who-record" who-record ccy
)"
check "the registry built its trampoline" "yes" "$([[ "$tramp" == 'rm -f -- '*' CCY_UNATTENDED_STOP_FILE='*' "$@";'* ]] && echo yes || echo "no: $tramp")"
# who <session> <pane command...> — what the probe printed from a pane running the command.
who() {
    local name="$1" got=""
    shift
    ccy_tmux new-session -d -s "$name" -c "$WORK" -- "$@"
    for _ in $(seq 50); do
        if [ -f "$SOCK_DIR/$name.out" ]; then
            got="$(cat "$SOCK_DIR/$name.out")"
            break
        fi
        sleep 0.1
    done
    printf '%s\n' "${got:-no answer in 5 s}"
}
check "the launcher is the pane's own process: that session's name" "who-direct rc=0" \
    "$(who who-direct bash "$WHO" "$LIB_DIR" "$SOCK_DIR/who-direct.out")"
check "the launcher is the registry trampoline's child: that session's name" "who-tramp rc=0" \
    "$(who who-tramp bash -c "$tramp" ccy-tmux bash "$WHO" "$LIB_DIR" "$SOCK_DIR/who-tramp.out")"
check "a launcher run by a shell inside the pane (an agent's command): no name" " rc=0" \
    "$(who who-nested bash -c "bash -c 'bash $WHO $LIB_DIR $SOCK_DIR/who-nested.out; :'; :")"

echo ""
echo "== words ending in ';' reach tmux as words, never as a command separator (Plan 00266 finding 2)"
# A replayed word 'x;' ended new-session, and the words after it ran as tmux commands,
# run-shell among them. The REAL ccy_tmux_start_detached, with systemd stood in for (it runs
# what follows its `--`), starts a pane that writes its directory and every argument it was
# handed; none of the words may run as a tmux command.
SHIM="$SOCK_DIR/word-bin"
mkdir -p "$SHIM"
cat >"$SHIM/systemd-run" <<'EOF'
#!/usr/bin/env bash
while [ "$#" -gt 0 ] && [ "$1" != "--" ]; do shift; done
shift
exec "$@"
EOF
cat >"$SHIM/systemd-escape" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "${!#}"
EOF
# The pane: its directory, then each argument after the output path, one per line.
cat >"$SHIM/pane.sh" <<'EOF'
out="$1"
shift
tmp=$(mktemp -- "$out.tmp.XXXXXXXXXX") || exit 1
{ pwd; printf '%s\n' "$@"; } >"$tmp" && mv "$tmp" "$out"
exec sleep 60
EOF
chmod 755 "$SHIM/systemd-run" "$SHIM/systemd-escape"
WORD_DIR="$SOCK_DIR/dir;"
mkdir -p "$WORD_DIR" "$SOCK_DIR/state"
words=("word;" set-option -g @injected "yes;" run-shell "touch $SOCK_DIR/ran" ";" "\\;" "a\\;" "b\\\\;" "c\\" "#{session_name}" plain)
rc=0
out="$(
    # shellcheck source=/dev/null
    source "$LIB_DIR/session-registry.bash"
    PATH="$SHIM:$PATH" CCY_STATE_DIR="$SOCK_DIR/state" ccy_tmux_start_detached "ccy-semi;" "$WORD_DIR" sh \
        "$SHIM/pane.sh" "$SOCK_DIR/words" "${words[@]}" 2>&1
)" || rc=$?
check "ccy_tmux_start_detached starts a session whose name, directory and words end in ';'" "0" "$rc${out:+ ($out)}"
for _ in $(seq 100); do
    [ -f "$SOCK_DIR/words" ] && break
    sleep 0.05
done
check "the pane is handed its directory and every word as given" \
    "$(printf '%s\n' "$WORD_DIR" "${words[@]}")" "$(cat "$SOCK_DIR/words" 2>&1)"
check "no word ran as run-shell" "no" "$([ -e "$SOCK_DIR/ran" ] && echo yes || echo no)"
check "no word ran as set-option" "" "$(ccy_tmux show-options -gqv @injected 2>&1)"
check "the single-attach hook after the words is installed" "yes" \
    "$([[ "$(ccy_tmux show-hooks -g 2>&1)" == *client-attached* ]] && echo yes || echo no)"
check "ccy_tmux sets and reads back a value ending in ';' whole" "v;" \
    "$(ccy_tmux set-option -g @word 'v;' 2>&1 && ccy_tmux show-options -gv @word 2>&1)"
ccy_tmux kill-session -t '=ccy-semi;' 2>/dev/null

echo ""
echo "== the Go binary, on this real server"
TOOL="$BUILD_DIR/ccy-sessions"
check "the Go binary builds" "" "$(cd "$REPO_ROOT/src-go" && go build -trimpath -buildvcs=false -o "$TOOL" ./cmd/ccy-sessions 2>&1)"
HOME_GO="$SOCK_DIR/home"
STATE_GO="$SOCK_DIR/state"
mkdir -p "$HOME_GO"
printf 'target-test-boot\n' >"$SOCK_DIR/boot_id"
go_tool() {
    HOME="$HOME_GO" CCY_LIB="$LIB_DIR" CCY_STATE_DIR="$STATE_GO" CCY_BOOT_ID_FILE="$SOCK_DIR/boot_id" \
        CCY_CPU_SAMPLE_SECONDS=0 CCY_SESSIONS_SUBMIT_DELAY=0.1 "$TOOL" "$@" </dev/null
}
listed=""
if ! listed="$(go_tool --list 2>&1)"; then
    check "--list exits 0 on the real server" "0" "failed: $listed"
fi
check "--list shows the session, detached, as the real server reports it" "$NAME detached" \
    "$(awk -v n="$NAME" '$1 == n { print $1, $2 }' <<<"$listed")"

# A second session whose pane draws Claude's empty input box and then echoes what it is typed.
rule="$(printf '─%.0s' $(seq 1 20))"
ccy_tmux new-session -d -s "$NAME-go" -c "$WORK" -x 80 -y 24 \
    bash -c "printf '%s\n❯ \n%s\n' '$rule' '$rule'; exec cat"
drawn=no
for _ in $(seq 50); do
    if [[ "$(ccy_tmux capture-pane -p -t "=$NAME-go:")" == *"❯"* ]]; then
        drawn=yes
        break
    fi
    sleep 0.1
done
check "the prompt session drew its input box" "yes" "$drawn"
conv="$(
    # shellcheck source=/dev/null
    source "$LIB_DIR/session-registry.bash"
    ccy_transcript_dir cc "$WORK" "$HOME_GO/.claude"
)/conversation.jsonl"
mkdir -p "$(dirname "$conv")"
printf '%s\n' '{"type":"assistant","message":{"model":"m","usage":{"input_tokens":2,"cache_creation_input_tokens":0,"cache_read_input_tokens":98}}}' >"$conv"
(
    # shellcheck source=/dev/null
    source "$LIB_DIR/session-registry.bash"
    CCY_STATE_DIR="$STATE_GO" CCY_BOOT_ID_FILE="$SOCK_DIR/boot_id" ccy_restore_manifest_write \
        "$NAME" cc "$WORK" "" no none "" "" "" \
        "$NAME-go" cc "$WORK" "" no pending "" "" ""
)
rc=0
report="$(go_tool verify-restore 2>/dev/null)" || rc=$?
check "verify-restore captures each pane with =name: on real tmux, and names the states" \
    "$NAME OK|$NAME-go SETTING-GOING:1" "${report//$'\n'/|}:$rc"
rc=0
CCY_SESSIONS_SET_GOING_WAIT=10 go_tool set-going 2>/dev/null || rc=$?
check "set-going types into the pane through =name: and exits 0" "0" "$rc"
typed=no
for _ in $(seq 50); do
    if [[ "$(ccy_tmux capture-pane -p -t "=$NAME-go:")" == *"continue"* ]]; then
        typed=yes
        break
    fi
    sleep 0.1
done
check "what set-going typed shows on the real screen" "yes" "$typed"
# The Go port's own real-tmux tests: the same targets through its Tmux type, kill-session
# included, and the bare =name form refused.
#
# `go test -run` that matches nothing still prints "ok", so a renamed test would pass this
# check by running nothing: require a PASS line for a RealTmux test in the verbose output.
go_run_pattern="${CCY_TMUX_TARGETS_GO_RUN:-RealTmux}"
go_real="$(cd "$REPO_ROOT/src-go" && go test -count=1 -v -run "$go_run_pattern" ./internal/tmuxccy/ 2>&1)" || go_real="FAILED: $go_real"
go_real_verdict=ok
[[ "$go_real" == FAILED:* ]] && go_real_verdict="$go_real"
[[ "$go_real_verdict" == ok && "$go_real" != *"--- PASS: "*RealTmux* ]] && go_real_verdict="no RealTmux test ran: $go_real"
check "tmuxccy's real-tmux tests pass, and at least one ran" "ok" "$go_real_verdict"

echo ""
echo "ccy tmux targets, against $(tmux -V)"
printf 'passed: %d   failed: %d\n' "$passed" "$failed"
if [ "$passed" -eq 0 ]; then
    echo "ERROR: zero tests ran — discovery is broken, not the code clean" >&2
    exit 1
fi
if [ "$failed" -ne 0 ]; then
    exit 1
fi
echo "OK"
