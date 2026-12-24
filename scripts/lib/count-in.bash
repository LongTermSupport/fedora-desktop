# shellcheck shell=bash
# Counting for a test suite: how many lines match, with a grep that failed never read as "none".
# Sourced, not run.

# count_in <file|-> <grep options and -e patterns...>: the number of matching lines; "-" reads
# stdin. grep's 1, no match, is 0. Any other failure prints UNREADABLE, which no check expects.
count_in() {
    local file="$1" n rc=0
    shift
    n="$(grep -c "$@" -- "$file")" || rc=$?
    case "$rc" in
    0 | 1) printf '%s\n' "$n" ;;
    *) printf 'UNREADABLE(grep exit %s on %s)\n' "$rc" "$file" ;;
    esac
}
