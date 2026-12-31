#!/usr/bin/env bash
# Test what the plays set up for the ccy containers' limits: the agents slice every container
# is started in, and the user manager's slices left without a memory-pressure kill
# (docs/ccy.md, "Container limits").
#
# `set -e` is deliberately NOT used: every case must run so the summary reports the full
# picture, and each result is checked explicitly.
set -uo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        echo "  PASS: $label"
    else
        failed=$((failed + 1))
        echo "  FAIL: $label → '$got' (wanted '$want')"
    fi
}
# shellcheck source=scripts/lib/count-in.bash
source "$REPO_ROOT/scripts/lib/count-in.bash" || exit 1

# What ccy's launcher, in ccy's repository, reads of this host: the smallest cap it gives one
# container, and the host_vars setting its warning names.
MEMORY_FLOOR_MIB=2048
SLICE_SETTING=ccy_agents_slice_memory_max_mb

echo "=== the slice's unit, as the play renders it ==="
SLICE_TEMPLATE="$REPO_ROOT/files/home/.config/systemd/user/agents.slice.j2"
PLAY="$REPO_ROOT/playbooks/imports/play-claude-yolo.yml"
# The play's two values, rendered into the template by name: what Ansible writes for a machine
# whose facts give memtotal_mb 65536 (64 GiB) and no override.
rendered=""
if [ -f "$SLICE_TEMPLATE" ]; then
    rendered=$(<"$SLICE_TEMPLATE")
    rendered=${rendered//"{{ ccy_agents_slice_max_mb }}"/49152}
    rendered=${rendered//"{{ ccy_agents_slice_high_mb }}"/48128}
fi
check "the unit caps the slice at the max, and throttles 1 GiB below it" \
    "[Unit]|Description=ccy containers, capped together (docs/ccy.md, Container limits)|[Slice]|MemoryMax=49152M|MemoryHigh=48128M" \
    "$(awk '!/^(#|$)/ { printf "%s%s", sep, $0; sep = "|" }' <<<"$rendered")"
check "the unit sets nothing for systemd-oomd" "0" "$(count_in - -e '^ManagedOOM' <<<"$rendered")"
check "the template holds no other placeholder" "0" "$(count_in - -e '{{' <<<"$rendered")"
# The slice's max is a lone container's default cap (the launcher reads it). The play gets it
# from helpers/agents_slice (tested in tests/helpers/agents_slice): the host's override, else the
# RAM less what the provisioning profile keeps, less the declared extra reserve. Each default
# here must suit the launcher's floor and the RAM.
check "the play's RAM is the host's facts" "1" \
    "$(count_in "$PLAY" -x -F -e "    ccy_agents_slice_ram_mb: \"{{ ansible_facts['memtotal_mb'] | int }}\"")"
check "the play works the caps out with the helper" "1" \
    "$(count_in "$PLAY" -x -F -e "          - helpers.agents_slice.cli")"
check "the helper is given the provisioning profile" "1" \
    "$(count_in "$PLAY" -x -F -e "          - \"{{ provisioning_profile }}\"")"
check "the helper is given the host's reserve and extra reserve" "2" \
    "$(count_in "$PLAY" -x -E -e "          - \"[{][{] ccy_agents_slice_(reserve_mb [|] default\(''\)|extra_reserve_mb [|] default\(0\)) [}][}]\"")"
check "the helper is given the host's override (the setting the launcher names)" "1" \
    "$(count_in "$PLAY" -x -F -e "          - \"{{ $SLICE_SETTING | default('') }}\"")"
check "the play's max and throttle are the helper's" "2" \
    "$(count_in "$PLAY" -E -e '^        ccy_agents_slice_(max|high)_mb: "[{][{] [(]ccy_agents_slice_caps[.]stdout [|] from_json[)][.](max|high)_mb [|] int [}][}]"$')"
# The helper's tests prove every default from 4 GiB up, either profile, at or over this floor.
check "the helper's tests hold the defaults to the launcher's floor" "1" \
    "$(count_in "$REPO_ROOT/tests/helpers/agents_slice/test_core.py" -x -F -e "FLOOR_MIB = $MEMORY_FLOOR_MIB")"
check "the play refuses a max under the launcher's floor" "1" \
    "$(count_in "$PLAY" -x -F -e "          - ccy_agents_slice_max_mb | int >= $MEMORY_FLOOR_MIB")"
check "the play refuses a max over the RAM" "1" \
    "$(count_in "$PLAY" -x -F -e "          - ccy_agents_slice_max_mb | int <= ccy_agents_slice_ram_mb | int")"
# A refused machine is left as it was: the assert is the play's first task, before any install.
check "the play asserts the slice's size before its first task changes anything" \
    "- name: Assert The Agents Slice Leaves Room For A Container" \
    "$(awk '/^  tasks:$/ {t=1; next} t && /^    - name: / {sub(/^    /, ""); print; exit}' "$PLAY")"
check "the play installs the unit where the launcher looks for it" "1" \
    "$(count_in "$PLAY" -x -F -e '        dest: "/home/{{ user_login }}/.config/systemd/user/agents.slice"')"

echo "=== the user manager: no memory-pressure kill ==="
# Fedora's systemd-oomd-defaults gives user@.service ManagedOOMMemoryPressure=kill (50% for
# 20 s) in user@.service.d/10-oomd-user-service-defaults.conf; oomd then kills the leaf cgroup
# with the highest reclaim rate anywhere under user@UID.service, desktop apps included, and the
# slice's MemoryHigh throttle is pressure that rolls up to it. The drop-in turns that off.
OOMD_DROPIN_NAME=50-no-memory-pressure-kill.conf
OOMD_DROPIN="$REPO_ROOT/files/etc/systemd/system/user@.service.d/$OOMD_DROPIN_NAME"
check "the drop-in sets user@.service's ManagedOOMMemoryPressure to auto" "[Service]|ManagedOOMMemoryPressure=auto" \
    "$(awk '!/^(#|$)/ { printf "%s%s", sep, $0; sep = "|" }' "$OOMD_DROPIN")"
check "it is read after Fedora's 10-oomd-user-service-defaults.conf, so it wins" "yes" \
    "$(LC_ALL=C; [[ "$OOMD_DROPIN_NAME" > 10-oomd-user-service-defaults.conf ]] && echo yes || echo no)"
TWEAKS="$REPO_ROOT/playbooks/imports/play-systemd-user-tweaks.yml"
check "the play installs it beside the system's user@.service" "1" \
    "$(count_in "$TWEAKS" -x -F -e "        dest: /etc/systemd/system/user@.service.d/$OOMD_DROPIN_NAME")"
check "the play no longer writes the user manager's user.slice drop-in, which no cgroup reads" "0" \
    "$(count_in "$TWEAKS" -F -e 'blockinfile')"
check "the play reads the value back from user@UID.service" "1" \
    "$(count_in "$TWEAKS" -F -e "- \"user@{{ ansible_facts['getent_passwd'][user_login][1] }}.service\"")"

echo "=== the user manager's slices: no memory-pressure kill over ccy containers ==="
# Fedora's /usr/lib/systemd/user/slice.d/10-oomd-per-slice-defaults.conf gives every slice of the
# user manager ManagedOOMMemoryPressure=kill, which the user@.service drop-in above never reaches.
# The play turns it off on the manager's root slice, agents.slice and every agents-*.slice.
SLICE_DROPIN="$REPO_ROOT/files/home/.config/systemd/user/agents.slice.d/$OOMD_DROPIN_NAME"
check "the slice drop-in sets ManagedOOMMemoryPressure to auto" "[Slice]|ManagedOOMMemoryPressure=auto" \
    "$(awk '!/^(#|$)/ { printf "%s%s", sep, $0; sep = "|" }' "$SLICE_DROPIN")"
check "it is read after Fedora's 10-oomd-per-slice-defaults.conf, so it wins" "yes" \
    "$(LC_ALL=C; [[ "$OOMD_DROPIN_NAME" > 10-oomd-per-slice-defaults.conf ]] && echo yes || echo no)"
check "the play installs it for the root slice, agents.slice and every agents-*.slice, and no other" "1" \
    "$(count_in "$PLAY" -x -F -e '    ccy_agents_oomd_dropin_dirs: ["-.slice.d", "agents.slice.d", "agents-.slice.d"]')"
check "the play reads the live value back on each, a child of agents.slice included" "1" \
    "$(count_in "$PLAY" -x -F -e '    ccy_agents_oomd_checked_slices: ["-.slice", "agents.slice", "agents-oomd-check.slice"]')"
check "the play makes each directory, copies the drop-in into it, and reads back each slice" "3" \
    "$(count_in "$PLAY" -x -E -e '      loop: "[{][{] ccy_agents_oomd_(dropin_dirs|checked_slices) [}][}]"')"
check "the play asserts each live value is auto" "1" \
    "$(count_in "$PLAY" -x -F -e "          - item.stdout == 'auto'")"
check "the play leaves app.slice and session.slice to the owner's decision" "0" \
    "$(count_in "$PLAY" -E -e '^    ccy_agents_oomd_.*(app|session)[.]slice')"

echo
printf 'passed: %s  failed: %s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
