#!/bin/bash
# The launcher's one way to ask a person for a line (rule prompt-loop-read-unchecked).
#
# Requires print_error (common-pure.bash).

# ccy_read <variable> <prompt> — reads one line from stdin into <variable>, showing <prompt>.
# At the end of input (no terminal, a closed pipe, Ctrl-D) it ends the launch with 1, saying so:
# a re-prompt loop would otherwise ask again for ever wherever errexit is suspended (a function
# called on the left of && or ||, or in an if condition), where a failed read is not fatal.
ccy_read() {
    if ! read -r -p "$2" "$1"; then
        echo "" >&2
        print_error "No answer: the input closed (no terminal?), so ccy stops."
        exit 1
    fi
}
