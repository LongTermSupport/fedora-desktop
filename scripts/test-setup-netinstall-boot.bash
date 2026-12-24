#!/usr/bin/env bash
# Drive the places where setup-netinstall-boot.bash asks whether something is mounted, and how much
# room / has, before it touches a disk.
#
# WHY THIS EXISTS. `mountpoint -q` exits 32 for "not a mountpoint" and another status when it could
# not look; read as "not mounted", a failed look let a partition be removed under a mounted
# filesystem and an unmount be skipped with no word. A btrfs that failed fell back to df, whose
# number means something else on btrfs (issue 719). The functions are cut out of the script and run
# under errexit with every program that touches a disk a recording stand-in. Nothing here needs
# root, and nothing is mounted.
#
# `set -e` is deliberately NOT used here: every case must run so the summary reports the full
# picture, and each result is checked explicitly.

set -uo pipefail

REPO_ROOT="$(realpath "$(dirname "${BASH_SOURCE[0]}")/..")"
SETUP="$REPO_ROOT/fedora-install/setup-netinstall-boot.bash"
work="$(mktemp -d)" || exit 1
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin" "$work/mnt" "$work/boot/grub2" "$work/etc/grub.d" || exit 1

passed=0
failed=0
check() {
    local label="$1" want="$2" got="$3"
    if [ "$got" = "$want" ]; then
        passed=$((passed + 1))
        printf '  PASS  %s\n' "$label"
    else
        failed=$((failed + 1))
        printf '  FAIL  %s\n        want: %s\n        got:  %s\n        output: %s\n' "$label" "$want" "$got" "$out" >&2
    fi
}
# says <text> — whether the last run's output holds it.
says() { [[ "$out" == *"$1"* ]] && echo yes || echo no; }

: >"$work/functions.bash"
for fn in die attempt preflight_checks remove_fdinst_partition release_device unmount_fdinst; do
    awk -v fn="$fn" '$0 == fn "() {" {p = 1} p {print} p && $0 == "}" {found = 1; exit} END {exit !found}' "$SETUP" >>"$work/functions.bash" ||
        { echo "FAIL: could not cut $fn out of $SETUP" >&2; exit 1; }
done
# The functions as written, but for the root check and the machine's own /boot and /etc/grub.d.
functions="$(<"$work/functions.bash")"
root_check='$EUID -ne 0' boot=/boot grub=/etc/grub.d
functions="${functions//"$root_check"/1 -eq 0}"
functions="${functions//"$boot"/"$work$boot"}"
functions="${functions//"$grub"/"$work$grub"}"
printf '%s\n' "$functions" >"$work/functions.bash"

cat >"$work/bin/recorder" <<'EOF'
#!/usr/bin/env bash
echo "ran: ${0##*/} $*"
EOF
for tool in curl grub2-mkconfig blkid lsblk parted mkfs.ext4 cryptsetup mount umount partprobe blockdev fuser udevadm losetup sync sleep rmdir; do
    cp "$work/bin/recorder" "$work/bin/$tool"
done
# mountpoint answers TEST_MOUNTPOINT (32 is "not a mountpoint"); findmnt gives / a LUKS source and
# finds no device mounted; pgrep finds nothing; btrfs and df give / the room the case names.
printf '#!/usr/bin/env bash\nexit "${TEST_MOUNTPOINT:-32}"\n' >"$work/bin/mountpoint"
printf '#!/usr/bin/env bash\n[[ "$*" != *SOURCE* ]] || { echo /dev/mapper/luks-x; exit 0; }\nexit 1\n' >"$work/bin/findmnt"
printf '#!/usr/bin/env bash\nexit 1\n' >"$work/bin/pgrep"
cat >"$work/bin/btrfs" <<'EOF'
#!/usr/bin/env bash
if [ "$2" = usage ]; then
    [ -z "${TEST_BTRFS_RC:-}" ] || { echo "ERROR: cannot access /" >&2; exit "$TEST_BTRFS_RC"; }
    printf 'Overall:\n    %s\n' "${TEST_BTRFS_SAYS:-Free (estimated):  99999999999  (min: 1)}"
    exit 0
fi
echo "ran: btrfs $*"
EOF
printf '#!/usr/bin/env bash\nprintf "Avail\\n%%s\\n" "${TEST_DF_KB:-99999999}"\n' >"$work/bin/df"
chmod 755 "$work"/bin/* || exit 1

# call <function> [args...]
call() {
    out="$(PATH="$work/bin:$PATH" bash -c '
        set -euo pipefail
        . "$1/scripts/lib/probe.bash"
        . "$2/functions.bash"
        FDINST_MOUNT="${TEST_MOUNT:-$2/mnt}" FDINST_LOOP="" BOOT_DIR="$2/none" MIN_BTRFS_FREE_GIB=7
        find_partition_number() { echo 4; }
        "${@:3}"
        echo went-on' _ "$REPO_ROOT" "$work" "$@" 2>&1 </dev/null)"
    rc=$?
}

echo "=== unmounting ==="
TEST_MOUNTPOINT=0 call unmount_fdinst
check "mounted: unmounted" "0 yes" "$rc $(says "ran: umount $work/mnt")"
TEST_MOUNTPOINT=32 call unmount_fdinst
check "not mounted: nothing to do" "0 no yes" "$rc $(says "ran: umount") $(says went-on)"
TEST_MOUNT="$work/no-such" TEST_MOUNTPOINT=1 call unmount_fdinst
check "no such directory: nothing to do" "0 no yes" "$rc $(says "ran: umount") $(says went-on)"
TEST_MOUNTPOINT=1 call unmount_fdinst
check "a look that failed: stops and says so" "yes no yes" \
    "$([ "$rc" -ne 0 ] && echo yes || echo no) $(says went-on) $(says "failed with status 1")"

echo ""
echo "=== releasing a device ==="
TEST_MOUNTPOINT=0 call release_device /dev/no-such-device
check "mounted: unmounted first" "0 yes" "$rc $(says "ran: umount $work/mnt")"
TEST_MOUNTPOINT=1 call release_device /dev/no-such-device
check "a look that failed: stops before the device is touched" "yes no" \
    "$([ "$rc" -ne 0 ] && echo yes || echo no) $(says "ran: fuser")"

echo ""
echo "=== removing the partition ==="
remove() { call remove_fdinst_partition /dev/no-such-device4 /dev/no-such-device 3 luks-x pass; }
TEST_MOUNTPOINT=32 remove
check "not mounted: removed" "0 yes" "$rc $(says "ran: parted -s /dev/no-such-device rm 4")"
TEST_MOUNTPOINT=1 remove
check "a look that failed: no partition is removed" "yes no" "$([ "$rc" -ne 0 ] && echo yes || echo no) $(says "ran: parted")"

echo ""
echo "=== the checks before setup ==="
call preflight_checks setup
check "enough room: goes on" "0 yes" "$rc $(says went-on)"
TEST_BTRFS_SAYS="Free (estimated):  1000  (min: 1)" call preflight_checks setup
check "too little room: refused" "1 yes" "$rc $(says "Btrfs has less than 7GiB free")"
TEST_BTRFS_RC=1 call preflight_checks setup
check "btrfs fails: stops with its words, never df's number instead" "1 yes no" "$rc $(says "cannot access /") $(says went-on)"
TEST_BTRFS_SAYS="no such line" call preflight_checks setup
check "a btrfs without that line: stops, never df's number instead" "1 yes no" \
    "$rc $(says "gives no free space for /") $(says went-on)"
rmdir "$work/boot/grub2"
TEST_MOUNTPOINT=32 call preflight_checks remove
check "/boot neither mounted nor set up: refused" "1 yes" "$rc $(says "does not appear to be mounted or configured")"
TEST_MOUNTPOINT=0 call preflight_checks remove
check "/boot mounted: goes on" "0 yes" "$rc $(says went-on)"
TEST_MOUNTPOINT=1 call preflight_checks remove
check "a look at /boot that failed: stops, and does not call it unmounted" "yes no no" \
    "$([ "$rc" -ne 0 ] && echo yes || echo no) $(says "does not appear") $(says went-on)"

echo ""
echo "RESULT: passed: $passed failed: $failed"
[ "$failed" -eq 0 ]
