#!/usr/bin/env bash
# Every line marked "# finding" reads a file of a process that can end first, and nothing takes the
# status that says so. qa-proc-read-shell proves its rule on this file on every run.
set -euo pipefail

pid="$1"

cat "/proc/$pid/stat" # finding
readlink "/proc/$pid/exe" # finding
read -r line <"/proc/$pid/stat" # finding
state="$(cat "/proc/$pid/stat")" # finding
args="$(<"/proc/$pid/cmdline")" # finding
tr '\0' '\n' <"/proc/$pid/environ" | sort # finding
[[ -d "/proc/$pid" ]] && cat "/proc/$pid/status" # finding
printf '%s\n' "$(cat "/proc/$pid/comm")" || exit 1 # finding

folder="/proc/$pid"
cat "$folder/comm" # finding

echo "$line $state $args"
