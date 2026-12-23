#!/bin/bash
# CCY terminal-death insulation: an interactive session runs inside tmux, on CCY's own
# server, so losing the terminal emulator detaches the session instead of destroying it.
#
# WHY: `podman run -it` allocates the session's pty inside whatever terminal tab ran ccy. When
# the emulator dies — a Wayland protocol error, a GPU reset, an upgrade restarting it, a
# window closed by accident — every tab's pty goes with it, the podman client gets SIGHUP and
# runs its --rm teardown, and with a single-process emulator every session dies at once.
# Container survival does not help: a container whose claude has no pty cannot be reached.
#
# HOW: before the first prompt, the launcher re-executes itself inside a tmux session. The
# tmux SERVER then owns the pty and the emulator only holds a tmux CLIENT, which is
# disposable. Three details make the guarantee unconditional:
#   - a dedicated socket (`tmux -L ccy`), so the server is always one this code started and
#     never one a user happened to start from a plain tab;
#   - the client that creates that server runs under `systemd-run --user --scope`, so the
#     server's cgroup is a ccy-tmux-*.scope under `systemd --user`, not the tab's scope;
#   - a server-wide client-attached hook that detaches any client attaching to a session
#     that already has one. A session is on ONE terminal or none; two terminals mirroring
#     the same claude cannot happen, whoever races whom.
#
# Session names are <launcher>-<project>, then <launcher>-<project>-2, and so on; a launch in
# team seats is named for them instead, <launcher>-<team>-<project>-<role>, or -<seat> where two
# seats share a role (ccy-teams internal session-name), so the tab, which tmux titles with the
# session name, shows the seat. A
# container is not named after its session: it is <project>_yolo, tied to the session by its
# ccy-session label.
# Running ccy in a project that has a detached session — the one a dead terminal left
# behind — offers to re-attach it; a session open in another terminal is never offered
# there. Taking one over from another terminal is the Go ccy-sessions' (Ctrl-T in its picker).
#
# Requires print_error (common-pure.bash, always loaded first) and lib/session-registry.bash:
# every session started here is recorded so a reboot can be undone, and the record's removal
# rides in the pane's trampoline. The interactive parts follow CLAUDE/InteractiveScripts.md:
# strict validation, bounded re-prompt, EOF is a clean exit.

CCY_TMUX_SOCKET="ccy"
# The launcher this library is serving, which names its sessions: ccy-<project> for the
# container launcher, cc-<project> for the host wrapper (cc sets this before calling).
# Both live on the one server, so ccy-sessions shows them side by side.
: "${CCY_TMUX_SESSION_PREFIX:=ccy}"

# The same tmux invocation everywhere, so no call can land on the default server by mistake.
# Each word's final ';' is escaped (\;), so a word ending in one cannot end the command and
# start another (tmuxccy's commandWord is the same escape; rule tmux-command-word-unescaped).
ccy_tmux() {
    tmux -L "$CCY_TMUX_SOCKET" "${@/%;/\\;}"
}

# ccy_tmux_list — every session on CCY's server as "<name> <attached-count> <directory>",
# one per line. No server yet is the normal first-run state and prints nothing; any other
# failure is real.
ccy_tmux_list() {
    local listing
    if listing=$(ccy_tmux list-sessions -F '#{session_name} #{session_attached} #{session_path}' 2>&1); then
        printf '%s\n' "$listing"
        return 0
    fi
    if [[ "$listing" == *"no server running"* || "$listing" == *"No such file or directory"* ]]; then
        return 0
    fi
    print_error "tmux list-sessions failed: $listing"
    return 1
}

# ccy_tmux_project_sessions — the sessions started from THIS directory. Matched on the
# directory, not the session name: two checkouts of one repo share a project name, and
# project "app" would otherwise claim "ccy-app-2", which is project "app-2"'s first session.
# A listing failure is propagated, never read as "no sessions".
ccy_tmux_project_sessions() {
    local listing name attached dir
    listing=$(ccy_tmux_list) || return 1
    while read -r name attached dir; do
        # An empty line has no name, which the prefix match below already refuses.
        if [[ "$dir" == "$PWD" && "$name" == "${CCY_TMUX_SESSION_PREFIX}-"* ]]; then
            printf '%s %s %s\n' "$name" "$attached" "$dir"
        fi
    done <<<"$listing"
}

# ccy_tmux_next_name <project> [seats] — "<name>[ yes]": the first free session name for a
# project, or for the seats of a --teams launch (named for them, so the tab shows them), or the
# name of the one stopped record of this directory, launcher and seats (a declared session), which
# the launch then takes over; " yes" when that record is marked fresh-if-no-conversation, a mark
# the new record keeps. ccy-teams internal session-name is the one home of all of it.
ccy_tmux_next_name() {
    ccy-teams internal session-name "$CCY_TMUX_SESSION_PREFIX" "$1" "${2:-}" "$PWD"
}

# ccy_tmux_is_detached <name> — true only if the session exists and no client is on it, as
# list-clients counts them: the single-attach hook's own view. #{session_attached} is not
# used here because it drops a client that has been told to leave but has not yet gone,
# which the hook still counts — attaching in that gap is kicked straight back off.
# A tmux failure is a failure (return 2 after the error), not "gone".
ccy_tmux_is_detached() {
    local clients rc=0
    clients=$(_ccy_tmux_clients "$1") || rc=$?
    case "$rc" in
    0) [[ -z "$clients" ]] ;;
    2) return 1 ;;
    *) return 2 ;;
    esac
}

# The hook that enforces one terminal per session. It runs on the server for every attach;
# if the session then has more than one client, the client that just arrived is detached.
# tmux's own #{session_attached} is not reliable inside this hook, hence list-clients.
# tmux expands the name before sh reads it, so #{q:} shell-quotes it and = makes it exact.
ccy_tmux_single_attach_hook() {
    printf "if-shell 'test \$(tmux -L %s list-clients -t =#{q:session_name} | wc -l) -gt 1' 'detach-client'" \
        "$CCY_TMUX_SOCKET"
}

# ccy_tmux_attach <name> — attach the current terminal to a detached session and, when the
# user detaches again, say what state they left it in. Refuses (return 2) a session that has
# a client at the moment of asking; the hook covers the race after that. Does not return to
# a launcher: attaching IS the session, so the caller exits afterwards. Returns 3 when
# another terminal is on the session afterwards: the hook detached this one on arrival.
ccy_tmux_attach() {
    local name="${1:?ccy_tmux_attach requires a session name}" clients rc=0
    if ! ccy_tmux_is_detached "$name"; then
        print_error "'$name' is open in another terminal, or gone. It can be attached from one terminal only."
        return 2
    fi
    ccy_tmux set-hook -g client-attached "$(ccy_tmux_single_attach_hook)" || return 1
    echo "Attaching to '$name'." >&2
    if ! ccy_tmux attach-session -t "=$name"; then
        print_error "could not attach to '$name'"
        return 1
    fi
    clients=$(_ccy_tmux_clients "$name") || rc=$?
    case "$rc" in
    0) ;;
    2)
        echo "'$name' has ended." >&2
        return 0
        ;;
    *) return 1 ;;
    esac
    if [[ -n "$clients" ]]; then
        print_error "'$name' is open in another terminal, so this terminal was not attached to it."
        return 3
    fi
    echo "Detached. '$name' keeps running; run ccy in its project directory to return to it." >&2
    return 0
}

# _ccy_tmux_clients <name> — the "<tty> <last-activity-epoch>" lines for every client on a
# session, as list-clients — and therefore the single-attach hook — sees them. Returns 2,
# silently, when the session (or the whole server) is gone; 1 after any other error.
_ccy_tmux_clients() {
    local out
    if ! out=$(ccy_tmux list-clients -t "=$1" -F '#{client_tty} #{client_activity}' 2>&1); then
        if [[ "$out" == *"can't find session"* || "$out" == *"no server running"* ||
            "$out" == *"No such file or directory"* ]]; then
            return 2
        fi
        print_error "could not list the terminals on '$1': $out"
        return 1
    fi
    printf '%s\n' "$out"
}

# ccy_tmux_teams_arg [args...] — the value of the launcher's --teams (`--teams <list>` or
# `--teams=<list>`, before any `--`), printed; nothing when there is none. PURE.
ccy_tmux_teams_arg() {
    local arg next=false
    for arg in "$@"; do
        if [[ "$next" == true ]]; then
            printf '%s\n' "$arg"
            return 0
        fi
        case "$arg" in
        --) return 0 ;;
        --teams) next=true ;;
        --teams=*)
            printf '%s\n' "${arg#--teams=}"
            return 0
            ;;
        esac
    done
}

# ccy_tmux_seats_shared <wanted> <held> — true when the two canonical lists
# (`<seat>@<team>,...`) name a seat in common. PURE.
ccy_tmux_seats_shared() {
    local item wanted=()
    IFS=, read -r -a wanted <<<"$1"
    for item in "${wanted[@]}"; do
        [[ ",$2," == *",$item,"* ]] && return 0
    done
    return 1
}

# ccy_tmux_session_seats <name> — the --teams list a session was started with, read from its
# registry record; nothing for a session with no record or no --teams. A record that cannot
# be read is an error (said, return 1), never "no seats".
ccy_tmux_session_seats() {
    local regdir
    regdir=$(ccy_registry_dir) || return 1
    [[ -e "$regdir/$1" ]] || return 0
    (
        ccy_registry_read "$regdir/$1" || exit 1
        ccy_tmux_teams_arg "${REC_ARGS[@]}"
    )
}

# ccy_tmux_offer <project> [seats] — when the project has detached sessions, ask what to do.
# Prints exactly one line on stdout: "attach <name>", "create", or "quit". Prompts go to
# stderr. It is the same picker as ccy-sessions — one look for the whole human layer — shown
# only when there is something to offer. Esc is "quit" (InteractiveScripts rule 3).
#
# [seats] is the launch's canonical --teams list (Plan 00177 Task 4.6). With it, only the
# sessions that hold one of those seats are offered, each with the seats it holds, so Enter
# never drops --teams into a session that is in other seats or none; when there are detached
# sessions but none holds them, one line says a new session is starting and why.
ccy_tmux_offer() {
    local project="$1" want="${2:-}" listing name attached dir rows="" in_use="" seats skipped=0
    listing=$(ccy_tmux_project_sessions "$project") || return 1
    while read -r name attached dir; do
        [[ -n "$name" ]] || continue
        seats=""
        if [[ -n "$want" ]]; then
            seats=$(ccy_tmux_session_seats "$name") || return 1
            if ! ccy_tmux_seats_shared "$want" "$seats"; then
                [[ "$attached" == "0" ]] && skipped=$((skipped + 1))
                continue
            fi
        fi
        if [[ "$attached" == "0" ]]; then
            rows+="$(ccy_tmux_row "$name" "$attached" "$dir" ${seats:+"seats $seats"})"$'\n'
        else
            in_use+="${in_use:+, }$name"
        fi
    done <<<"$listing"

    if [[ -z "$rows" ]]; then
        if [[ -n "$in_use" ]]; then
            echo "Open in other terminals: ${in_use} (ccy-sessions takes one over: choose it, then Take it over here). Starting a new session." >&2
        elif [[ "$skipped" -gt 0 ]]; then
            echo "No detached session here holds ${want} (${skipped} detached in other seats or none), so a new session is starting in it." >&2
        fi
        printf 'create\n'
        return 0
    fi

    # Starting a new session is a row of its own, never only a key (InteractiveScripts rule 14).
    local header picked
    header="$(ccy_tmux_header "Enter attach the session, or start a new one   Esc or q quit" \
        "Detached sessions started from ${PWD/#${HOME}/\~}${want:+ that hold a seat of ${want}}" \
        "${in_use:+Open in other terminals: ${in_use} — ccy-sessions takes one over}")"
    if ! picked="$(ccy_tmux_pick "${CCY_TMUX_SESSION_PREFIX}: a session is detached here" "$header" <<<"${rows}${CCY_TMUX_NEW_ROW}")"; then
        echo "Nothing started." >&2
        printf 'quit\n'
        return 0
    fi
    if [[ "$picked" == "$CCY_TMUX_NEW_ROW" ]]; then
        printf 'create\n'
        return 0
    fi
    printf 'attach %s\n' "${picked%% *}"
}

# ── the shared picker: one look for ccy, cc and ccy-sessions ─────────────────────────────

# ccy_tmux_row <name> <attached> <dir> [extra] — one aligned picker row. The state words are
# what the pickers test for, so they are defined once here. [extra] adds a column before the
# directory (the seats a session holds); a column not given is left out altogether rather
# than padded.
ccy_tmux_row() {
    local state="detached" extra=""
    if [[ "$2" != "0" ]]; then
        state="open elsewhere"
    fi
    [[ -z "${4:-}" ]] || printf -v extra '%-22s  ' "$4"
    printf '%-28s  %-15s  %s%s' "$1" "$state" "$extra" "${3/#${HOME}/\~}"
}

# ccy_tmux_header <keys line> [more lines...] — the picker header: the key legend first,
# then any context lines; empty ones are dropped.
ccy_tmux_header() {
    local line out="↑↓ choose   $1"
    shift
    for line in "$@"; do
        [[ -n "$line" ]] && out+=$'\n'"$line"
    done
    printf '%s' "$out"
}

# ccy_tmux_pick <title> <header> — run fzf over the rows on stdin with the house style: a
# bordered, padded box with the title on its frame, the legend above the rows, and an "Exit"
# row always present as the last row so leaving is a visible choice, not only a key (q
# quits as well as Esc). Every action is a row: no key does anything a row does not offer
# (project_hidden_bindings, CLAUDE/GoProjectRules.md). Prints the row chosen; non-zero on
# Esc, q or Exit.
ccy_tmux_pick() {
    if ! command -v fzf >/dev/null; then
        print_error "fzf is not installed; playbooks/imports/play-claude-yolo.yml installs it."
        return 1
    fi
    local rows out
    rows=$(cat -)
    # --ansi: a row or the header may carry colour; fzf hands the chosen row back as plain
    # text, so a caller matches it against its rows without their colour. --color: the
    # terminal's own colours (16 base, -1 its default), with one accent, amber (3), for what
    # is active; the same accent as ccy-teams' questions. The long --bind is Esc: fzf reads an
    # Esc and the key typed just after it as that key with Alt, so each is bound to abort but
    # fzf's word editing (alt-b, alt-f, alt-d, alt-bs) (project_esc_joined, CLAUDE/GoProjectRules.md).
    out=$(printf '%s\n%s\n' "${rows%$'\n'}" "$CCY_TMUX_EXIT_ROW" | fzf --ansi --height=~70% --layout=reverse --no-multi --no-sort --no-info \
        --color='16,fg:-1,bg:-1,fg+:-1:bold,bg+:-1,hl:3,hl+:3:bold,gutter:-1,pointer:3,marker:3,prompt:3,spinner:3,info:-1,header:-1,border:-1,label:3:bold' \
        --border=rounded --border-label=" $1 " --border-label-pos=3 \
        --margin=1,2 --padding=1,2 --header-first --pointer='▶' --gutter=' ' \
        --prompt="filter > " --header="$2"$'\n' --bind='q:abort' --bind='alt-up:abort,alt-down:abort,alt-left:abort,alt-right:abort,alt-enter:abort,alt-space:abort,alt-a:abort,alt-c:abort,alt-e:abort,alt-g:abort,alt-h:abort,alt-i:abort,alt-j:abort,alt-k:abort,alt-l:abort,alt-m:abort,alt-n:abort,alt-o:abort,alt-p:abort,alt-q:abort,alt-r:abort,alt-s:abort,alt-t:abort,alt-u:abort,alt-v:abort,alt-w:abort,alt-x:abort,alt-y:abort,alt-z:abort,ctrl-alt-a:abort,ctrl-alt-b:abort,ctrl-alt-c:abort,ctrl-alt-d:abort,ctrl-alt-e:abort,ctrl-alt-f:abort,ctrl-alt-g:abort,ctrl-alt-h:abort,ctrl-alt-i:abort,ctrl-alt-j:abort,ctrl-alt-k:abort,ctrl-alt-l:abort,ctrl-alt-m:abort,ctrl-alt-n:abort,ctrl-alt-o:abort,ctrl-alt-p:abort,ctrl-alt-q:abort,ctrl-alt-r:abort,ctrl-alt-s:abort,ctrl-alt-t:abort,ctrl-alt-u:abort,ctrl-alt-v:abort,ctrl-alt-w:abort,ctrl-alt-x:abort,ctrl-alt-y:abort,ctrl-alt-z:abort,alt-0:abort,alt-1:abort,alt-2:abort,alt-3:abort,alt-4:abort,alt-5:abort,alt-6:abort,alt-7:abort,alt-8:abort,alt-9:abort') || return $?
    if [[ "$out" == "$CCY_TMUX_EXIT_ROW" ]]; then
        return 1
    fi
    printf '%s\n' "$out"
}
CCY_TMUX_EXIT_ROW="Exit"
CCY_TMUX_NEW_ROW="Start a new session here"

# ccy_tmux_insulate <project> <command> [args...] — the launcher's entry point.
#
# Returns 0, doing nothing, only when insulation does not apply: already inside a tmux
# session (whichever server — the user is protected either way), or no terminal on
# stdin/stdout. Returns 1 when a required tool is missing. Otherwise it never returns to the
# caller: it attaches, or exec's tmux to run <command>, or exits 0 on "quit".
#
# A command that fails inside the session would take its error message with it when the
# session closed, so a non-zero exit holds the window open until Enter is pressed.
ccy_tmux_insulate() {
    local project="${1:?ccy_tmux_insulate requires a project name}"
    shift
    if [[ $# -eq 0 ]]; then
        print_error "ccy_tmux_insulate requires a command to run"
        return 1
    fi

    if [[ -n "${TMUX:-}" ]]; then
        # Inside tmux already. On the ccy server that is the re-exec landing: nothing to
        # do. On another server, what matters is where THAT server lives: one forked from
        # a terminal tab sits in the tab's *-spawn-*.scope and dies with the tab — exactly
        # the exposure this exists to remove — so wrapping is refused with the way out.
        # Nesting tmux inside it would only hide the problem.
        local socket="${TMUX%%,*}" server_pid server_cgroup
        if [[ "$(basename "$socket")" == "$CCY_TMUX_SOCKET" ]]; then
            return 0
        fi
        server_pid="${TMUX#*,}"
        server_pid="${server_pid%%,*}"
        if ! server_cgroup=$(<"/proc/${server_pid}/cgroup"); then
            print_error "cannot read the cgroup of this tmux server (pid ${server_pid})"
            return 1
        fi
        if [[ "$server_cgroup" == *-spawn-*.scope* ]]; then
            print_error "this tmux server was started from a terminal tab and dies with it, so a session here would not survive the terminal."
            echo "Detach (F12 then Detach, or Ctrl-b d) and run ccy from the plain shell: it starts a session on its own protected server." >&2
            return 1
        fi
        echo "Already inside a tmux server outside any terminal's scope; not wrapping again." >&2
        return 0
    fi
    if [[ ! -t 0 ]]; then
        return 0
    fi
    if [[ ! -t 1 ]]; then
        echo "stdout is not a terminal (for example under --debug), so this session is NOT insulated from its terminal." >&2
        return 0
    fi
    local tool decision action name teams fresh
    for tool in tmux systemd-run ccy-teams; do
        if ! command -v "$tool" >/dev/null; then
            print_error "$tool is not installed, so this session could not be insulated from its terminal."
            echo "Deploy it with playbooks/imports/play-tmux-sessions.yml and play-claude-yolo.yml (both part of playbook-main.yml)." >&2
            return 1
        fi
    done

    # A launch with --teams is offered only the sessions in its seats (ccy_tmux_offer). By here
    # the launcher has replaced the list with its canonical form, every seat named.
    teams=$(ccy_tmux_teams_arg "${@:2}")
    decision=$(ccy_tmux_offer "$project" "$teams") || return 1
    read -r action name <<<"$decision"
    case "$action" in
    quit)
        exit 0
        ;;
    attach)
        # A refusal here means the session was taken between the offer and the answer.
        # Not a retry loop: the honest move is to show the offer again from the top. Return 3
        # (another terminal holds it after the attach) has already been reported, and
        # the user may well have worked in it first, so it is not shown the offer again.
        local attach_rc=0
        ccy_tmux_attach "$name" || attach_rc=$?
        if [[ "$attach_rc" -eq 0 || "$attach_rc" -eq 3 ]]; then
            exit 0
        fi
        # The GitHub token hand-off file's path (lib/token-handoff.bash), never the token.
        CCY_GH_TOKEN_HANDOFF="${CCY_GH_TOKEN_HANDOFF:-}" exec "$@"
        ;;
    esac

    decision=$(ccy_tmux_next_name "$project" "$teams") || return 1
    read -r name fresh <<<"$decision"
    echo "Starting session '$name' under tmux. If this terminal dies, run ${CCY_TMUX_SESSION_PREFIX} here again to re-attach." >&2

    # THE registry write that creates a record: this is the single place a session is
    # created from a terminal, so the record cannot drift from the session. (The launcher
    # later adds a chosen --ssh-key to the same record through lib/session-registry.bash.) `--no-restore` is the
    # registry's opt-out and never reaches the launcher; what is recorded for replay is the
    # launch argv with the one-shot arguments removed (see lib/session-registry.bash).
    local launcher="$1" restore=yes args_text
    shift
    local -a launch=() replay=()
    ccy_registry_wants_restore "$@" || restore=no
    # Each builder's own status (#295): one that stopped part way leaves an argv that looks whole.
    # Captured, not read from < <(...), whose wait "$!" can fail falsely under load (#321). One
    # line per argument, and last arguments each builder always prints whole, so $() keeps
    # trailing empty arguments: "." for the launch builder, "-- ." for the replay one (it
    # prints "--" whatever came before, and every argument after it). The tail is cut; alone
    # (no arguments) it is skipped (-s).
    args_text=$(ccy_registry_launch_args "$@" .) || { echo "Could not build the launch arguments for session '$name'." >&2; return 1; }
    mapfile -s $((${#args_text} == 1)) -t launch <<<"${args_text%$'\n.'}"
    args_text=$(ccy_registry_replay_args "$CCY_TMUX_SESSION_PREFIX" "${launch[@]}" -- .) || { echo "Could not build the replay arguments for session '$name'." >&2; return 1; }
    mapfile -s $((${#args_text} == 4 ? 2 : 0)) -t replay <<<"${args_text%$'\n--\n.'}"
    ccy_registry_write --fresh "$fresh" "$name" "$PWD" "$launcher" "$CCY_TMUX_SESSION_PREFIX" "$restore" "${replay[@]}" || return 1

    # A record with no session behind it would be restored at the next boot as a session
    # that was never running, so a failed start takes its record with it. A GitHub token
    # hand-off (lib/token-handoff.bash) goes on the pane's command as the file's path alone,
    # so it reaches this session's launcher and not tmux's environment, which every later
    # session would inherit. So does a harness's CCY_TEAMS_HOST_VARS, which the ccy-teams calls
    # of the launch inside the session (the launch block) read: a server already running would
    # not give it to the pane. The settled pids and memory limits (lib/container-limits.bash) go
    # the same way, and ccy_tmux_start_detached starts tmux without them, so a host export
    # reaches this session and no later one.
    if ! ccy_tmux_start_detached "$name" "$PWD" ${CCY_GH_TOKEN_HANDOFF:+env "CCY_GH_TOKEN_HANDOFF=$CCY_GH_TOKEN_HANDOFF"} ${CCY_TEAMS_HOST_VARS:+env "CCY_TEAMS_HOST_VARS=$CCY_TEAMS_HOST_VARS"} ${CCY_PIDS_LIMIT:+env "CCY_PIDS_LIMIT=$CCY_PIDS_LIMIT"} ${CCY_MEMORY_MAX:+env "CCY_MEMORY_MAX=$CCY_MEMORY_MAX"} "$launcher" "${launch[@]}"; then
        ccy_registry_remove "$name"
        return 1
    fi
    # Attaching IS the session from here: this client is the terminal's, and disposable.
    exec tmux -L "$CCY_TMUX_SOCKET" attach-session -t "=${name/%;/\\;}"
}

# ccy_tmux_start_detached <name> <dir> <launcher> [args...] — create a session on CCY's
# server running <launcher> in <dir>, detached, and return. Shared by the interactive start
# above and by the boot-time restore (ccy-sessions restore), so both produce the same
# session: same scope, same hook, same trampoline, and therefore the same record lifecycle.
#
# The scope keeps the server out of the caller's cgroup — a terminal tab's, or the restore
# unit's, which would otherwise take the server with it when the oneshot ended. --collect
# lets systemd forget the scope once empty, whatever its exit status. The session is created
# detached and the single-attach hook installed in one server round trip, so no client can
# reach the session before the hook exists. The pane runs the registry's trampoline, which
# removes the session's record when <launcher> returns and holds the window on a failure.
ccy_tmux_start_detached() {
    local name="${1:?ccy_tmux_start_detached requires a session name}"
    local dir="${2:?ccy_tmux_start_detached requires a directory}"
    local launcher="${3:?ccy_tmux_start_detached requires a launcher}"
    shift 3
    local tool regdir trampoline hook
    if ! command -v tmux >/dev/null; then
        print_error "tmux is not installed, so session '$name' cannot be started. Deploy it with playbooks/imports/play-tmux-sessions.yml (part of playbook-main.yml)."
        return 1
    fi
    for tool in systemd-run systemd-escape; do
        if ! command -v "$tool" >/dev/null; then
            print_error "$tool is not available, so session '$name' cannot be started. It ships with systemd, which this host is expected to run; a user manager is what keeps the session out of the terminal's cgroup."
            return 1
        fi
    done
    regdir=$(ccy_registry_dir) || return 1
    trampoline=$(ccy_registry_trampoline "$regdir/$name" "$name" "$CCY_TMUX_SESSION_PREFIX") && hook=$(ccy_tmux_single_attach_hook) || return 1
    # The unit name carries the session name (escaped) as well as this pid: a restore starts
    # several sessions from one process, and two scopes may not share a name. Every word
    # after tmux's options that this function does not spell has its final ';' escaped, as in
    # ccy_tmux: a replayed word 'x;' would otherwise end new-session (Plan 00266 finding 2).
    systemd-run --user --scope --quiet --collect \
        --unit "ccy-tmux-$$-$(systemd-escape -- "$name")" --description "CCY tmux session $name" \
        -- env -u CCY_PIDS_LIMIT -u CCY_MEMORY_MAX tmux -L "$CCY_TMUX_SOCKET" \
        new-session -d -s "${name/%;/\\;}" -c "${dir/%;/\\;}" -- bash -c "${trampoline/%;/\\;}" ccy-tmux "${launcher/%;/\\;}" "${@/%;/\\;}" \; \
        set-hook -g client-attached "${hook/%;/\\;}"
}

# ccy_tmux_current_session — the name of the CCY session this launcher IS, printed: the pane
# it runs in is on ccy's server and was started for it, so the pane's first process is this
# one (tmux ran it) or its parent (the registry's trampoline). Nothing otherwise: no tmux, a
# user's own tmux, or a launch from a shell inside another session's pane (an agent's
# command there), which inherits that pane's TMUX and must not take that session's name,
# label, membership or record. tmux is asked only on ccy's server.
ccy_tmux_current_session() {
    local socket="${TMUX:-}"
    socket="${socket%%,*}"
    if [[ -n "${TMUX_PANE:-}" && "${socket##*/}" == "$CCY_TMUX_SOCKET" ]]; then
        tmux display-message -p -t "${TMUX_PANE/%;/\\;}" "#{?#{==:#{pane_pid},$$},#S,#{?#{==:#{pane_pid},$PPID},#S,}}"
    fi
}

# ccy_tmux_banner — inside a CCY session, one line on how to leave and come back. Silent in
# a user's own tmux, whose sessions ccy does not manage.
ccy_tmux_banner() {
    local name
    name=$(ccy_tmux_current_session) || return 1
    [[ -n "$name" ]] || return 0
    echo "tmux session '$name': F12 then Detach leaves it running; ${CCY_TMUX_SESSION_PREFIX} here or ccy-sessions brings it back." >&2
}
