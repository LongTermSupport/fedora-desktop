#!/usr/bin/env bash
# No line here is a finding: each read of a process's file has something that takes its status, or
# reads the shell's own files or the machine's.
set -euo pipefail

pid="$1"

cat "/proc/$pid/stat" || echo "it has ended"
if state="$(cat "/proc/$pid/stat")"; then
    echo "$state"
fi
args="$(tr '\0' ' ' <"/proc/$pid/cmdline")" || args=""
while read -r line; do
    echo "$line"
done <"/proc/$pid/status" || echo "it has ended"

[[ -d "/proc/$pid" ]] && echo "it runs"

cat /proc/self/stat "/proc/$$/stat" /proc/meminfo
echo "$args"
