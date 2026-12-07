#!/bin/bash
# The limits every container ccy runs is started with, passed explicitly on each run and never
# left to the engine's default. Why, and the choice of defaults: docs/ccy.md, "Container limits".
# The rule that holds every ccy run to them: ccy-container-default-pids-limit (CLAUDE/QA.md,
# .semgrep/bash-conventions.yml); the Go copy of the bounds: src-go/internal/ccylimits.
#
# CCY_PIDS_LIMIT and CCY_MEMORY_MAX on the host override the pids and memory limits; the memory
# default is the slice's MemoryMax, which the play writes from host_vars (CCY_AGENTS_SLICE_SETTING)
# or the RAM. Requires print_error (common-pure.bash).

CCY_PIDS_LIMIT_DEFAULT=16384
CCY_PIDS_LIMIT_MIN=256
CCY_PIDS_LIMIT_MAX=32768
CCY_MEMORY_FLOOR_MIB=2048
CCY_MEMORY_SOFT_GAP_MIB=2048
CCY_AGENTS_SLICE=agents.slice
CCY_AGENTS_SLICE_SETTING=ccy_agents_slice_memory_max_mb

# ccy_container_limits — settle CCY_PIDS_LIMIT (the host's value, else the default), check the
# slice is installed, settle CCY_MEMORY_MAX (ccy_memory_limit), and fill CCY_LIMIT_ARGS, the
# limit set every run passes as "${CCY_LIMIT_ARGS[@]}". 1 for a value refused or a missing slice.
# The pids limit stops a fork bomb inside a session before it reaches the user slice's own task
# limit, so there is no way to turn it off: 0 and -1 (no limit to the engine), words such as
# "max", and values past MAX are refused, and anything else would fail only after the session
# was built.
ccy_container_limits() {
    local memory soft
    CCY_PIDS_LIMIT="${CCY_PIDS_LIMIT:-$CCY_PIDS_LIMIT_DEFAULT}"
    if ! [[ "$CCY_PIDS_LIMIT" =~ ^[1-9][0-9]{0,4}$ ]] || [ "$CCY_PIDS_LIMIT" -lt "$CCY_PIDS_LIMIT_MIN" ] || [ "$CCY_PIDS_LIMIT" -gt "$CCY_PIDS_LIMIT_MAX" ]; then
        print_error "CCY_PIDS_LIMIT=$CCY_PIDS_LIMIT is not a pids limit: a whole number from $CCY_PIDS_LIMIT_MIN to $CCY_PIDS_LIMIT_MAX; it cannot be turned off (the default is $CCY_PIDS_LIMIT_DEFAULT; docs/ccy.md, \"Container limits\")."
        return 1
    fi
    ccy_agents_slice_check || return 1
    memory=$(ccy_memory_limit /proc/meminfo "$CCY_AGENTS_SLICE_UNIT") || return 1
    CCY_MEMORY_MAX="${memory}m"
    soft=$((memory / 2 < CCY_MEMORY_SOFT_GAP_MIB ? memory / 2 : CCY_MEMORY_SOFT_GAP_MIB))
    CCY_LIMIT_ARGS=()
    CCY_LIMIT_ARGS+=(--cgroup-parent "$CCY_AGENTS_SLICE" --pids-limit "$CCY_PIDS_LIMIT"
        --memory "${memory}m" --memory-reservation "$((memory - soft))m")
}

# ccy_memory_limit <meminfo> <slice unit> — a container's memory cap in MiB, printed:
# CCY_MEMORY_MAX (bytes, or a number with k, m or g), else the slice unit's last MemoryMax=<n>M.
# 1 for an override not in that form or a slice with no MemoryMax: the cap cannot be turned off
# (0, -1 and "max" are refused). One under the floor is raised to it and one over the RAM used as
# it is, each with a warning on stderr: the slice still caps every container together, and a
# ballooning VM's RAM moves under a fixed cap (issue #524).
ccy_memory_limit() {
    local total kib="" number line fd what fix ram
    # An unreadable MemTotal is warned of, never refused (issue #524): only the RAM check is skipped.
    # total is MemTotal in KiB (0 for not known) and ram the words for it; awk reads the file in
    # BEGIN, so a file that cannot be opened is no MemTotal rather than a fatal error.
    line="$(awk -v f="$1" 'BEGIN {
        while ((getline l < f) > 0) { split(l, a); if (a[1] == "MemTotal:" && a[2] ~ /^[1-9][0-9]*$/) t = a[2] }
        if (!t) { print "WARNING: could not read MemTotal from " f ", so a container\047s memory cap is not checked against this machine\047s RAM; the agents slice still caps every container together." > "/dev/stderr" }
        print t + 0 "\t" (t ? "this machine\047s " int(t / 1024) " MiB of RAM" : "this machine\047s RAM (not known)") }')" || { print_error "could not run awk on $1, so no memory cap can be set for a ccy container."; return 1; }
    IFS=$'\t' read -r total ram <<<"$line"
    if [ -z "${CCY_MEMORY_MAX:-}" ]; then
        exec {fd}<"$2" || { print_error "could not read $2, so no memory cap can be set for a ccy container."; return 1; }
        while IFS= read -r -u "$fd" line || [ -n "$line" ]; do
            if [[ "$line" =~ ^MemoryMax=([1-9][0-9]{0,8})M$ ]]; then kib=$((BASH_REMATCH[1] * 1024)); fi
        done
        exec {fd}<&-
        [ -n "$kib" ] || { print_error "$CCY_AGENTS_SLICE has no MemoryMax=<MiB>M line, so it caps nothing and a container's default memory cap has no value. Deploy it with playbooks/imports/play-claude-yolo.yml, then launch again (or set CCY_MEMORY_MAX on this host)."; return 1; }
        what="$CCY_AGENTS_SLICE's MemoryMax" fix="Set $CCY_AGENTS_SLICE_SETTING in this host's host_vars to the MiB all ccy containers together may use and run playbooks/imports/play-claude-yolo.yml"
    elif [[ "$CCY_MEMORY_MAX" =~ ^([1-9][0-9]{0,11})([bkmgBKMG]?)$ ]]; then
        what="CCY_MEMORY_MAX=$CCY_MEMORY_MAX" fix="Set CCY_MEMORY_MAX within them, or unset it" number="${BASH_REMATCH[1]}"
        case "${BASH_REMATCH[2]}" in
        '' | b | B) kib=$((number / 1024)) ;;
        k | K) kib=$number ;;
        m | M) kib=$((number * 1024)) ;;
        *) kib=$((number * 1048576)) ;;
        esac
    fi
    [ -n "$kib" ] || { print_error "CCY_MEMORY_MAX=$CCY_MEMORY_MAX is not a memory cap: bytes, or a number with k, m or g, from ${CCY_MEMORY_FLOOR_MIB}m to $ram; it cannot be turned off (docs/ccy.md, \"Container limits\")."; return 1; }
    kib=$((kib / 1024))
    if ((kib < CCY_MEMORY_FLOOR_MIB || (total > 0 && kib * 1024 > total))); then
        echo "WARNING: $what is $kib MiB, outside a container's memory cap's bounds: from the $CCY_MEMORY_FLOOR_MIB MiB floor to $ram. One under the floor is raised to it; one over the RAM is used as it is, and caps nothing until the RAM grows (a VM's RAM can move). $fix (docs/ccy.md, \"Container limits\")." >&2
        kib=$((kib < CCY_MEMORY_FLOOR_MIB ? CCY_MEMORY_FLOOR_MIB : kib))
    fi
    printf '%s\n' "$kib"
}

# ccy_agents_slice_check — 0 when the slice's user unit is installed where the play puts it,
# with CCY_AGENTS_SLICE_UNIT set to its path; else 1, naming the play. Every container runs in
# the slice, which caps them all together, and without its unit systemd would make an empty
# slice with no cap at all.
ccy_agents_slice_check() {
    CCY_AGENTS_SLICE_UNIT="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user/$CCY_AGENTS_SLICE"
    [ ! -f "$CCY_AGENTS_SLICE_UNIT" ] || return 0
    print_error "$CCY_AGENTS_SLICE is not installed ($CCY_AGENTS_SLICE_UNIT is missing): every ccy container runs in it, so that all of them together cannot take the host's memory. Deploy it with playbooks/imports/play-claude-yolo.yml, then launch again."
    return 1
}
