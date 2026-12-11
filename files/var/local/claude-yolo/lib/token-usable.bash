#!/bin/bash
# The token a ccy launch starts on, or makes instead of starting one.
#
# Whether a ccy session may start on a token: the Go command _ccy-token-usable answers it
# (internal/ccylaunch F15, installed by play-claude-yolo.yml into ~/.local/bin), from the
# token's 5-hour and 7-day usage. Used by the launch (claude-yolo, for the token it is about to
# start on) and by select_token (token-management.bash, for the token picked and for each row's
# used-up mark).
#
# Requires print_error and ccy_launch_unattended (common-pure.bash), and ccy_unattended_stop
# (unattended-stop.bash).

# ccy_token_usable [--mark] -- <token-file> — 0 when the session may start on the token (usage
# left, or it could not be read: said on stderr); 3 when it has no usage left (said on stderr,
# naming the window and when it clears) and a person can choose another. When it has none left
# and nobody attends the launch (headless, a restore, a restart) the launch ends with
# ccy_unattended_stop token-used-up, which keeps the session's record; 1 when the check itself
# could not run. With --mark, the chooser's mark on stdout and 0.
ccy_token_usable() {
    local rc=0
    _ccy-token-usable "$@" || rc=$?
    case "$rc" in
    0) return 0 ;;
    3)
        if ccy_launch_unattended; then
            print_error "Nobody is here to choose another token (a headless launch, a restore, a restart, or no terminal), so ccy stops."
            ccy_unattended_stop token-used-up "the token has no usage left (see above): restore it once the window clears, or declare it with another token"
        fi
        return 3
        ;;
    127) print_error "_ccy-token-usable is not installed, so ccy cannot check a token's usage: run play-claude-yolo.yml" ;;
    *) print_error "_ccy-token-usable failed (exit $rc), so the token's usage was not checked" ;;
    esac
    exit 1
}

# ccy_token_mode_check <create: true|false> <renew: true|false> <name to renew> <--teams given:
# true|false> — for --create-token and --update-token NAME, which make a token and start no
# session. 0 and silent when neither is given. Ends the launch with 64 for both, or either with
# --teams (there is no session for a team to join), and with 1 for a renewal with no name.
# Otherwise 0, having said on stderr, as the first thing the person sees, which token it makes.
ccy_token_mode_check() {
    [ "$1" = true ] || [ "$2" = true ] || return 0
    if [ "$1" = "$2" ] || [ "$4" = true ]; then
        print_error "--create-token and --update-token make one token and start no session: give one of them, and no --teams (a team is joined by the launch that uses the token)."
        exit 64
    elif [ "$2" = true ] && [ -z "$3" ]; then
        print_error "--update-token requires a token name (e.g. --update-token=personal)"
        exit 1
    fi
    local what="Creating a token"
    [ -z "$3" ] || what="Renewing token $3"
    echo "$what: no session starts; only the SSH key for the GitHub step is asked." >&2
}

# ccy_token_mode_done <renewing: true|false> — after a token mode's create_token: names the token
# it made (CREATED_TOKEN_FILE) and how to launch with it, 0; 1 when it made none (declined).
ccy_token_mode_done() {
    local name="${CREATED_TOKEN_FILE##*/}" made=created
    if [ -z "$name" ]; then
        echo "No token was made." >&2
        return 1
    fi
    [ "$1" != true ] || made=renewed
    echo "✓ Token ${name%%.*} $made. Launch with it: ccy --token ${name%%.*}" >&2
}
