#!/usr/bin/env bash
# Sourced by the commit-msg and pre-commit hooks: grep over stdin where "no line
# matched" is an ANSWER (empty output, return 0) and "grep itself broke" is a
# failure (return 2, the message on stderr). The scanners collect their match lines
# this way, so a bad pattern or an unreadable input stops the hook and never reads
# as "no leak found".
#
# Provides:
#   hook_grep_stdin <grep args>   stdin: text -> stdout: matches; 2 = grep broke

hook_grep_stdin() {
    local out rc=0
    out=$(grep "$@") || rc=$?
    if [ "$rc" -gt 1 ]; then
        echo "ERROR: hook scan failed (grep exit $rc): $*" >&2
        return 2
    fi
    printf '%s' "$out"
}
