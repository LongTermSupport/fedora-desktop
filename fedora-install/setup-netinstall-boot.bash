#!/usr/bin/bash
# Set up a GRUB boot entry for Fedora install via local ISO partition
#
# Creates a 4GB ext4 partition (labeled FDINST) by shrinking the LUKS
# container from the end, downloads the Fedora netinstall ISO and
# Workstation Live ISO, extracts squashfs.img from the Live ISO (then
# deletes it), extracts vmlinuz + initrd to /boot from the netinstall
# ISO, and creates a GRUB menu entry.
#
# Anaconda boots from the netinstall ISO (inst.stage2=hd:LABEL=FDINST:/netinstall.iso)
# and deploys the Workstation Live filesystem via liveimg (squashfs.img).
# The base install is fully offline — WiFi is only needed for the dnf
# install in %post and the firstboot Ansible run.
# No USB key or PXE server required.
#
# Usage: sudo bash ./fedora-install/setup-netinstall-boot.bash
#
# Uses the Fedora version from vars/fedora-version.yml to match
# the branch.
#
# After running, reboot and select "Fedora XX Install (ISO)" from GRUB.
# The kickstart TUI will prompt for WiFi, LUKS, and user details.
#
# To remove: sudo bash ./fedora-install/setup-netinstall-boot.bash --remove

set -euo pipefail

# --- constants ---

BOOT_DIR="/boot/fedora-netinstall"
GRUB_ENTRY="/etc/grub.d/40_fedora_netinstall"
BASE_URL="https://download.fedoraproject.org/pub/fedora/linux/releases"
FDINST_LABEL="FDINST"
FDINST_MOUNT="/mnt/fedora-install"
# Fedora publishes x86_64 and aarch64 ISOs under the same layout; an architecture with none
# fails at discovery, naming the directory it looked in.
ARCH="$(uname -m)"
NETINSTALL_PREFIX="Fedora-Everything-netinst-${ARCH}"
# 4 GiB partition — holds netinstall.iso (~1.1GB) + squashfs.img (~2GB) = ~3.1GB
# Workstation ISO is downloaded to /tmp (root fs) during extraction, not to FDINST
SHRINK_SIZE_GIB=4
SHRINK_SIZE_SECTORS=8388608  # 4 * 1024 * 1024 * 1024 / 512
MIN_BTRFS_FREE_GIB=7
MIN_ISO_SIZE=$((500 * 1024 * 1024))        # 500MB minimum for ISO downloads
MIN_SQUASHFS_SIZE=$((500 * 1024 * 1024))   # 500MB — squashfs.img is ~1.8GB

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../scripts/lib/probe.bash
source "${REPO_DIR}/scripts/lib/probe.bash" || { echo "probe.bash missing" >&2; exit 1; }
KS_SOURCE="${SCRIPT_DIR}/ks.cfg"
VERSION_FILE="${REPO_DIR}/vars/fedora-version.yml"
NONINTERACTIVE=0  # Set to 1 by --non-interactive: dies if any interactive prompt would be needed

# --- helpers ---

die() {
    echo "ERROR: $*" >&2
    exit 1
}

# Best-effort teardown/rollback step: run the command and, if it fails, report
# the failure to stderr and continue. Force-release and rollback sequences must
# attempt every step even when an individual step is inapplicable (e.g. a mount
# that is already gone). This replaces the error-hiding trailing or-true idiom
# with a visible, non-fatal note so a genuine failure is never silently hidden.
attempt() {
    if ! "$@" 2>/dev/null; then
        echo "  note: best-effort step failed (continuing): $*" >&2
    fi
}

get_version_from_file() {
    if [[ ! -f "$VERSION_FILE" ]]; then
        die "Version file not found: $VERSION_FILE"
    fi
    local version
    version=$(grep -E '^fedora_version:' "$VERSION_FILE" | awk '{print $2}' | tr -d "\"'")
    if [[ -z "$version" ]]; then
        die "Could not read fedora_version from $VERSION_FILE"
    fi
    echo "$version"
}

# Detect the host's VC keymap for vconsole.keymap= kernel parameter
detect_host_vconsole_keymap() {
    local keymap
    keymap=$(localectl status 2>/dev/null | awk '/VC Keymap:/{print $3}')  # FAIL-FAST-OK: absence falls through to /etc/vconsole.conf below, then to the ${keymap:-us} default
    if [[ -z "$keymap" ]] || [[ "$keymap" == "n/a" ]]; then
        keymap=$(grep '^KEYMAP=' /etc/vconsole.conf 2>/dev/null | cut -d= -f2 | tr -d '"')  # FAIL-FAST-OK: last link in the chain; an empty result becomes the documented ${keymap:-us} default
    fi
    echo "${keymap:-us}"
}

# Detect the host's X11 layout for kickstart keyboard --xlayouts=
detect_host_x11_layout() {
    local layout
    layout=$(localectl status 2>/dev/null | awk '/X11 Layout:/{print $3}')  # FAIL-FAST-OK: absence falls through to the vconsole keymap below, then to the ${layout:-us} default
    if [[ -z "$layout" ]] || [[ "$layout" == "n/a" ]]; then
        layout=$(detect_host_vconsole_keymap)
    fi
    echo "${layout:-us}"
}

# --- device detection ---

# Find the device-mapper path for the root filesystem (e.g. /dev/mapper/luks-<uuid>)
find_root_dm_path() {
    local root_source
    root_source=$(findmnt -no SOURCE / 2>/dev/null) || die "Cannot determine root filesystem device"
    # Strip Btrfs subvolume suffix (e.g. /dev/mapper/luks-xxx[/root] → /dev/mapper/luks-xxx)
    root_source="${root_source%%\[*}"
    if [[ ! "$root_source" =~ ^/dev/mapper/ ]]; then
        die "Root filesystem is not on device-mapper (LUKS required). Got: $root_source"
    fi
    echo "$root_source"
}

# Extract dm name from path (e.g. /dev/mapper/luks-xxx → luks-xxx)
find_dm_name() {
    basename "$1"
}

# Find the physical partition backing a LUKS device (e.g. /dev/nvme0n1p3)
find_luks_backing_partition() {
    local dm_name="$1"
    local backing
    backing=$(cryptsetup status "$dm_name" 2>/dev/null | awk '/device:/{print $2}')  # FAIL-FAST-OK: empty is checked on the next line and dies; the value is never used unchecked
    if [[ -z "$backing" ]]; then
        die "Cannot determine backing device for LUKS: $dm_name"
    fi
    echo "$backing"
}

# Find the parent disk of a partition (e.g. /dev/nvme0n1p3 → /dev/nvme0n1)
find_parent_disk() {
    local partition="$1"
    local parent
    # lsblk may return multiple lines (e.g. partition then disk); take the last
    parent=$(lsblk -no PKNAME "$partition" 2>/dev/null | tail -1)  # FAIL-FAST-OK: empty is checked on the next line and dies; the value is never used unchecked
    if [[ -z "$parent" ]]; then
        die "Cannot determine parent disk for: $partition"
    fi
    echo "/dev/${parent}"
}

# Get the partition number from a partition device (e.g. /dev/nvme0n1p3 → 3)
find_partition_number() {
    local partition="$1"
    local part_num
    part_num=$(cat "/sys/class/block/$(basename "$partition")/partition" 2>/dev/null) \
        || die "Cannot determine partition number for: $partition"
    echo "$part_num"
}

# Construct partition device path from disk + number
# NVMe: /dev/nvme0n1 + 4 → /dev/nvme0n1p4
# SATA: /dev/sda + 4 → /dev/sda4
partition_device_path() {
    local disk="$1"
    local num="$2"
    if [[ "$disk" =~ [0-9]$ ]]; then
        echo "${disk}p${num}"
    else
        echo "${disk}${num}"
    fi
}

# Find FDINST partition by label, with positional fallback.
# The label can be lost if a previous --clean was interrupted between dd and mkfs.
find_fdinst_partition() {
    # Primary: find by filesystem label
    local dev
    probe_capture dev 2 -e '^$' blkid -L "$FDINST_LABEL" && [[ -n "$dev" ]] && echo "$dev" && return

    # Fallback: partition right after LUKS (where create_fdinst_partition puts it)
    local dm_path dm_name luks_part disk luks_part_num
    dm_path=$(find_root_dm_path 2>/dev/null) || return
    dm_name=$(find_dm_name "$dm_path")
    luks_part=$(find_luks_backing_partition "$dm_name" 2>/dev/null) || return
    disk=$(find_parent_disk "$luks_part" 2>/dev/null) || return
    luks_part_num=$(find_partition_number "$luks_part" 2>/dev/null) || return
    local next_part
    next_part=$(partition_device_path "$disk" "$(( luks_part_num + 1 ))")
    if [[ -b "$next_part" ]]; then
        echo "$next_part"
    fi
}

# --- preflight ---

preflight_checks() {
    local mode="$1"

    if [[ $EUID -ne 0 ]]; then
        die "This script must be run as root (use sudo)"
    fi

    local required_cmds=(curl grub2-mkconfig blkid lsblk findmnt)
    if [[ "$mode" == "setup" ]]; then
        required_cmds+=(parted mkfs.ext4 cryptsetup btrfs mount umount partprobe blockdev fuser)
    elif [[ "$mode" == "remove" ]]; then
        required_cmds+=(parted cryptsetup btrfs partprobe blockdev)
    fi

    for cmd in "${required_cmds[@]}"; do
        if ! command -v "$cmd" &>/dev/null; then
            die "Required command not found: $cmd"
        fi
    done

    if [[ ! -d /etc/grub.d ]]; then
        die "/etc/grub.d does not exist. Is GRUB installed?"
    fi

    if [[ ! -d /boot/grub2 ]] && ! probe_ok 32 mountpoint -q /boot; then
        die "/boot does not appear to be mounted or configured"
    fi

    if [[ "$mode" == "setup" ]]; then
        # Verify LUKS root exists
        local root_source
        root_source=$(findmnt -no SOURCE / 2>/dev/null) || root_source=""
        if [[ ! "$root_source" =~ ^/dev/mapper/ ]]; then
            die "Root filesystem is not on LUKS (device-mapper). Got: ${root_source:-unknown}"
        fi

        # Check Btrfs free space (need MIN_BTRFS_FREE_GIB before attempting SHRINK_SIZE_GIB shrink)
        local btrfs_avail_bytes
        btrfs_avail_bytes=$(btrfs filesystem usage -b / \
            | awk '/Free \(estimated\):/{print $3}') || die "The free space of / could not be read (btrfs's words are above)"
        # Not df's number instead: on btrfs it counts space a shrink cannot take.
        if [[ ! "$btrfs_avail_bytes" =~ ^[0-9]+$ ]]; then
            die "btrfs filesystem usage gives no free space for / (no 'Free (estimated)' number)"
        fi
        local min_bytes=$(( MIN_BTRFS_FREE_GIB * 1024 * 1024 * 1024 ))
        if [[ "$btrfs_avail_bytes" -lt "$min_bytes" ]]; then
            die "Btrfs has less than ${MIN_BTRFS_FREE_GIB}GiB free ($(( btrfs_avail_bytes / 1024 / 1024 / 1024 ))GiB). Need ${MIN_BTRFS_FREE_GIB}GiB minimum."
        fi

        # Remove previous boot files before /boot space check
        if [[ -d "$BOOT_DIR" ]]; then
            rm -rf "$BOOT_DIR"
        fi

        # Check /boot has enough space (~300MB for vmlinuz + initrd.img + ks.cfg)
        local boot_avail_kb
        boot_avail_kb=$(df --output=avail /boot | tail -1 | tr -d ' ')
        if [[ "$boot_avail_kb" -lt 307200 ]]; then
            die "/boot has less than 300MB free ($(( boot_avail_kb / 1024 ))MB available). Need ~300MB."
        fi
    fi
}

# --- partition operations ---

# Shrink Btrfs→LUKS→partition from the end, create new FDINST partition in freed space
prompt_luks_passphrase() {
    local dm_name="$1"
    local passphrase
    read -r -s -p "Enter LUKS passphrase for ${dm_name}: " passphrase
    echo "" >&2
    # Verify the passphrase works
    if ! printf '%s' "$passphrase" | cryptsetup open --test-passphrase "/dev/mapper/${dm_name}" --type luks2 2>/dev/null; then
        # --test-passphrase on the dm path may not work; try the backing device.
        #
        # This used to read `backing=$(cryptsetup status … | awk …)` guarded by
        # `if [[ -n "$backing" ]]`, with no else. So when cryptsetup could not
        # report — the awk pipeline hid its status, and an empty result was
        # indistinguishable from success — BOTH verification attempts were
        # skipped and the function returned the passphrase as though it had been
        # checked. Verifying the passphrase is the entire purpose of this
        # function; "could not verify" must never read as "verified".
        local status_out backing
        if ! status_out=$(cryptsetup status "$dm_name" 2>&1); then
            die "Cannot verify the LUKS passphrase: cryptsetup could not report on ${dm_name}." \
                "cryptsetup said: ${status_out}"
        fi
        backing=$(printf '%s\n' "$status_out" | awk '/device:/{print $2}')
        if [[ -z "$backing" ]]; then
            die "Cannot verify the LUKS passphrase: no backing device listed for ${dm_name}."
        fi
        if ! printf '%s' "$passphrase" | cryptsetup open --test-passphrase "$backing" 2>/dev/null; then
            die "Invalid LUKS passphrase"
        fi
    fi
    printf '%s' "$passphrase"
}

prompt_grub_install_password() {
    # Prompt for the GRUB install entry password and return the PBKDF2 hash.
    # grub2-mkpasswd-pbkdf2 reads two lines from stdin (password + confirmation).
    local pass1 pass2 hash
    echo "" >&2
    echo "--- GRUB Install Entry Password ---" >&2
    echo "This password protects the install boot entry in the GRUB menu." >&2
    echo "Normal Fedora boot entries are NOT affected." >&2
    echo "" >&2
    # The loop's condition is its read: at the end of input it ends the function, never spins.
    while read -r -s -p "GRUB install password (min 6 chars): " pass1 || { echo "No answer: the input closed." >&2; return 1; }; do
        echo "" >&2
        if [[ ${#pass1} -lt 6 ]]; then
            echo "Password must be at least 6 characters." >&2
            continue
        fi
        read -r -s -p "Confirm GRUB install password: " pass2
        echo "" >&2
        [[ "$pass1" == "$pass2" ]] && break
        echo "Passwords do not match. Try again." >&2
    done
    hash=$(printf '%s\n%s\n' "$pass1" "$pass1" | grub2-mkpasswd-pbkdf2 2>&1 \
        | grep -oP 'grub\.pbkdf2\.\S+')
    if [[ -z "$hash" ]]; then
        echo "Warning: grub2-mkpasswd-pbkdf2 failed to generate hash." >&2
        return 1
    fi
    printf '%s' "$hash"
}

prompt_install_auth_code() {
    # Prompt for the %pre authorization code and return its sha256 hash.
    # This hash is substituted into the deployed ks.cfg on /boot.
    local code1 code2
    echo "" >&2
    echo "--- Kickstart Authorization Code ---" >&2
    echo "This code is required in the installer itself (second security layer)." >&2
    echo "Use a different secret from the GRUB install password." >&2
    echo "" >&2
    # The loop's condition is its read: at the end of input it ends the function, never spins.
    while read -r -s -p "Installation authorization code (min 4 chars): " code1 || { echo "No answer: the input closed." >&2; return 1; }; do
        echo "" >&2
        if [[ ${#code1} -lt 4 ]]; then
            echo "Code must be at least 4 characters." >&2
            continue
        fi
        read -r -s -p "Confirm authorization code: " code2
        echo "" >&2
        [[ "$code1" == "$code2" ]] && break
        echo "Codes do not match. Try again." >&2
    done
    printf '%s' "$code1" | sha256sum | cut -d' ' -f1
}

set_grub_font() {
    # Generate a larger GRUB font for readability on HiDPI/laptop displays.
    # Tries multiple source font paths (soft-fail: cosmetic only).
    local target=/boot/grub2/fonts/unicode-large.pf2
    local font_src
    for font_src in \
        /usr/share/grub/unicode.pf2 \
        /usr/share/fonts/dejavu-sans-fonts/DejaVuSans.ttf \
        /usr/share/fonts/google-noto/NotoSans-Regular.ttf \
        /usr/share/fonts/liberation-sans/LiberationSans-Regular.ttf; do
        if [[ -f "$font_src" ]] && grub2-mkfont \
                --output="$target" --size=32 "$font_src" 2>/dev/null; then
            echo "  GRUB font: generated unicode-large.pf2 (32px) from $(basename "$font_src")"
            # Set GRUB_FONT so font survives future grub2-mkconfig runs
            if probe_ok 1 grep -q '^GRUB_FONT=' /etc/default/grub; then
                sed -i "s|^GRUB_FONT=.*|GRUB_FONT=${target}|" /etc/default/grub
            else
                echo "GRUB_FONT=${target}" >> /etc/default/grub
            fi
            echo "  GRUB font: GRUB_FONT set in /etc/default/grub"
            return 0
        fi
    done
    echo "  GRUB font: could not generate large font (soft-fail — cosmetic only)"
    return 0
}

create_fdinst_partition() {
    local disk="$1"
    local luks_part_num="$2"
    local dm_name="$3"
    local luks_pass="$4"
    local new_part_num=$(( luks_part_num + 1 ))

    # Verify no partition exists after the LUKS partition
    local max_part
    max_part=$(parted -ms "$disk" unit s print 2>/dev/null \
        | grep -E '^[0-9]+:' | tail -1 | cut -d: -f1)
    if [[ "$max_part" -gt "$luks_part_num" ]]; then
        die "Partition ${max_part} already exists after LUKS partition ${luks_part_num}. Cannot create FDINST."
    fi

    # Get current LUKS partition end sector
    local part_line
    part_line=$(parted -ms "$disk" unit s print 2>/dev/null | grep "^${luks_part_num}:")  # FAIL-FAST-OK: empty is checked on the next line and dies before any partition is touched
    if [[ -z "$part_line" ]]; then
        die "Cannot find partition ${luks_part_num} in parted output"
    fi
    local old_end
    old_end=$(echo "$part_line" | cut -d: -f3 | tr -d 's')

    local new_end=$(( old_end - SHRINK_SIZE_SECTORS ))
    local new_start=$(( new_end + 1 ))

    echo "  Partition layout change:"
    echo "    Partition ${luks_part_num}: end ${old_end}s -> ${new_end}s (shrink ${SHRINK_SIZE_GIB}GiB)"
    echo "    Partition ${new_part_num}: ${new_start}s -> end of disk (new, ${SHRINK_SIZE_GIB}GiB, ext4)"

    # Step 1: Shrink Btrfs (innermost layer)
    echo "  Step 1/5: Shrinking Btrfs by ${SHRINK_SIZE_GIB}GiB..."
    if ! btrfs filesystem resize "-${SHRINK_SIZE_GIB}g" /; then
        die "Failed to shrink Btrfs filesystem"
    fi

    # Step 2: Shrink LUKS dm device (requires passphrase)
    echo "  Step 2/5: Shrinking LUKS container..."
    local current_dm_sectors
    current_dm_sectors=$(blockdev --getsz "/dev/mapper/${dm_name}")
    local new_dm_sectors=$(( current_dm_sectors - SHRINK_SIZE_SECTORS ))
    if ! printf '%s' "$luks_pass" | cryptsetup resize "$dm_name" --size "$new_dm_sectors"; then
        echo "  ROLLBACK: Restoring Btrfs size..."
        attempt btrfs filesystem resize max /
        die "Failed to shrink LUKS container"
    fi

    # Step 3: Shrink partition (outermost layer)
    echo "  Step 3/5: Shrinking partition ${luks_part_num}..."
    if ! parted "$disk" resizepart "$luks_part_num" "${new_end}s"; then
        echo "  ROLLBACK: Restoring LUKS and Btrfs..."
        if ! printf '%s' "$luks_pass" | cryptsetup resize "$dm_name" 2>/dev/null; then
            echo "  note: LUKS restore failed during rollback (continuing to die)" >&2
        fi
        attempt btrfs filesystem resize max /
        die "Failed to shrink partition ${luks_part_num}"
    fi

    # Step 4: Create new partition in freed space
    echo "  Step 4/5: Creating partition ${new_part_num}..."
    if ! parted -s "$disk" mkpart "$FDINST_LABEL" ext4 "${new_start}s" 100%; then
        echo "  ROLLBACK: Restoring partition, LUKS, and Btrfs..."
        attempt parted -s "$disk" resizepart "$luks_part_num" "${old_end}s"
        if ! printf '%s' "$luks_pass" | cryptsetup resize "$dm_name" 2>/dev/null; then
            echo "  note: LUKS restore failed during rollback (continuing to die)" >&2
        fi
        attempt btrfs filesystem resize max /
        die "Failed to create partition ${new_part_num}"
    fi
    partprobe "$disk"
    udevadm settle

    # Step 5: Format as ext4 with FDINST label
    local new_part_dev
    new_part_dev=$(partition_device_path "$disk" "$new_part_num")
    echo "  Step 5/5: Formatting ${new_part_dev} as ext4 (label=${FDINST_LABEL})..."
    if ! mkfs.ext4 -L "$FDINST_LABEL" -q "$new_part_dev"; then
        echo "  ROLLBACK: Removing partition and restoring..."
        attempt parted -s "$disk" rm "$new_part_num"
        attempt partprobe "$disk"
        attempt parted -s "$disk" resizepart "$luks_part_num" "${old_end}s"
        if ! printf '%s' "$luks_pass" | cryptsetup resize "$dm_name" 2>/dev/null; then
            echo "  note: LUKS restore failed during rollback (continuing to die)" >&2
        fi
        attempt btrfs filesystem resize max /
        die "Failed to format ${new_part_dev}"
    fi

    echo "  FDINST partition created: ${new_part_dev}"
}

# Remove FDINST partition and grow LUKS back to fill the disk
remove_fdinst_partition() {
    local fdinst_dev="$1"
    local disk="$2"
    local luks_part_num="$3"
    local dm_name="$4"
    local luks_pass="$5"

    local fdinst_part_num
    fdinst_part_num=$(find_partition_number "$fdinst_dev")

    echo "  Removing FDINST partition (${fdinst_dev})..."

    # Unmount if mounted
    if [[ -d "$FDINST_MOUNT" ]] && probe_ok 32 mountpoint -q "$FDINST_MOUNT"; then
        umount "$FDINST_MOUNT"
    fi
    if probe_ok 1 -e '^$' findmnt -rno TARGET "$fdinst_dev" >/dev/null; then
        attempt umount "$fdinst_dev"
    fi

    # Step 1: Remove FDINST partition
    echo "  Step 1/4: Removing partition ${fdinst_part_num}..."
    parted -s "$disk" rm "$fdinst_part_num"
    partprobe "$disk"

    # Step 2: Grow LUKS partition to fill disk
    echo "  Step 2/4: Growing partition ${luks_part_num} to fill disk..."
    parted -s "$disk" resizepart "$luks_part_num" 100%
    partprobe "$disk"

    # Step 3: Grow LUKS dm device to fill partition (requires passphrase)
    echo "  Step 3/4: Growing LUKS container..."
    printf '%s' "$luks_pass" | cryptsetup resize "$dm_name"

    # Step 4: Grow Btrfs to fill LUKS
    echo "  Step 4/4: Growing Btrfs filesystem..."
    btrfs filesystem resize max /

    echo "  Disk space restored."

    attempt rmdir "$FDINST_MOUNT"
}

# Fully release a block device: unmount, detach loop devices, kill holders, settle udev
release_device() {
    local dev="$1"
    sync
    # Unmount from expected mountpoint
    if [[ -d "$FDINST_MOUNT" ]] && probe_ok 32 mountpoint -q "$FDINST_MOUNT"; then
        echo "  Releasing: unmounting ${FDINST_MOUNT}..."
        attempt fuser -mk "$FDINST_MOUNT"
        attempt umount "$FDINST_MOUNT"
    fi
    # Unmount device wherever it appears in /proc/mounts
    if probe_ok 1 grep -q "$dev" /proc/mounts; then
        echo "  Releasing: ${dev} in /proc/mounts, unmounting..."
        attempt umount -f "$dev"
    fi
    # Detach stale loop devices backed by files on FDINST (e.g. from a
    # previous run that died mid-ISO-extraction). These hold the partition
    # busy at the kernel level even after the mount is gone.
    local loop_dev back_file
    for loop_dev in /dev/loop*; do
        [[ -f "/sys/block/${loop_dev#/dev/}/loop/backing_file" ]] || continue
        back_file=$(<"/sys/block/${loop_dev#/dev/}/loop/backing_file")
        if [[ "$back_file" == "${FDINST_MOUNT}/"* ]]; then
            echo "  Releasing: detaching stale loop device ${loop_dev} (${back_file})"
            attempt losetup -d "$loop_dev"
        fi
    done
    # Kill anything holding the raw device open
    attempt fuser -mk "$dev"
    # Check for stale ext4 journal thread (jbd2). A lazy unmount (umount -l)
    # detaches the mount from the namespace but leaves the jbd2 kernel thread
    # running, keeping the filesystem "alive" in kernel memory. This causes
    # EBUSY on mkfs and stale data on mount. Fix: remove the partition from the
    # kernel (kills jbd2), then re-add it.
    local bdev=${dev##*/}
    if probe_ok 1 pgrep "jbd2/${bdev}" >/dev/null; then
        echo "  Releasing: stale jbd2/${bdev} thread detected, forcing journal close..."
        # Mount read-only to force ext4 to commit and close the journal (stops jbd2),
        # then unmount cleanly. This clears stale kernel state from lazy unmounts.
        local tmp_mnt
        tmp_mnt=$(mktemp -d)
        if mount -o ro "$dev" "$tmp_mnt" 2>/dev/null; then
            # Remount ro forces journal flush if it was rw
            attempt umount "$tmp_mnt"
        fi
        attempt rmdir "$tmp_mnt"
        sleep 1
        if probe_ok 1 pgrep "jbd2/${bdev}" >/dev/null; then
            echo "  Warning: jbd2/${bdev} persists — reboot may be needed for clean state"
        fi
    fi
    # Flush device buffers and wait for udev
    attempt blockdev --flushbufs "$dev"
    attempt udevadm settle
}

FDINST_LOOP=""  # Tracks loop device if used (for cleanup in unmount_fdinst)

mount_fdinst() {
    local fdinst_dev="$1"
    mkdir -p "$FDINST_MOUNT"
    release_device "$fdinst_dev"

    # If a stale jbd2 kernel thread exists for this device (from a previous lazy
    # unmount), mounting directly would reuse the cached stale filesystem instead
    # of reading fresh data from disk. Mounting via a loop device creates a fresh
    # block layer path that bypasses the stale kernel cache.
    local bdev=${fdinst_dev##*/}
    if probe_ok 1 pgrep "jbd2/${bdev}" >/dev/null; then
        echo "  Stale jbd2/${bdev} detected — mounting via loop device..."
        FDINST_LOOP=$(losetup --find --show "$fdinst_dev")
        mount "$FDINST_LOOP" "$FDINST_MOUNT"
    else
        FDINST_LOOP=""
        mount "$fdinst_dev" "$FDINST_MOUNT"
    fi
}

unmount_fdinst() {
    [[ -d "$FDINST_MOUNT" ]] || return 0
    probe_ok 32 mountpoint -q "$FDINST_MOUNT" || return 0
    sync
    if ! umount "$FDINST_MOUNT" 2>/dev/null; then
        # Kill processes holding the mount, then retry
        echo "  FDINST busy — killing processes using ${FDINST_MOUNT}..."
        attempt fuser -mk "$FDINST_MOUNT"
        sleep 1
        if ! umount "$FDINST_MOUNT" 2>/dev/null; then
            die "Cannot unmount ${FDINST_MOUNT}. Check 'fuser -v ${FDINST_MOUNT}' and retry."
        fi
    fi
    # Clean up loop device if one was used
    if [[ -n "${FDINST_LOOP:-}" ]]; then
        attempt losetup -d "$FDINST_LOOP"
        FDINST_LOOP=""
    fi
}

# --- ISO operations ---

discover_netinstall_url() {
    local version="$1"
    local dir_url="${BASE_URL}/${version}/Everything/${ARCH}/iso/"

    echo "Discovering netinstall ISO for Fedora ${version}..." >&2

    local filename
    filename=$(curl -sfL --max-time 30 "$dir_url" 2>/dev/null \
        | grep -oP "${NETINSTALL_PREFIX}-${version}-[0-9.]+\.iso" \
        | head -1)

    if [[ -z "$filename" ]]; then
        die "Cannot find netinstall ISO in: $dir_url"
    fi

    echo "  Found: $filename" >&2
    echo "${dir_url}${filename}"
}

discover_workstation_url() {
    local version="$1"
    local dir_url="${BASE_URL}/${version}/Workstation/${ARCH}/iso/"

    echo "Discovering Workstation Live ISO for Fedora ${version}..." >&2

    local filename
    # Workstation Live naming: Fedora-Workstation-Live-<version>-<compose>.<arch>.iso
    filename=$(curl -sfL --max-time 30 "$dir_url" 2>/dev/null \
        | grep -oP "Fedora-Workstation-Live-${version}-[0-9.]+\.${ARCH}\.iso" \
        | head -1)

    if [[ -z "$filename" ]]; then
        die "Cannot find Workstation Live ISO in: $dir_url"
    fi

    echo "  Found: $filename" >&2
    echo "${dir_url}${filename}"
}

download_file() {
    local url="$1"
    local dest="$2"
    local min_size="$3"
    local description="$4"
    local temp="${dest}.partial"

    echo "Downloading ${description} (skips if local copy is current)..."
    rm -f "$temp"

    # curl -z: sends If-Modified-Since header based on local file timestamp
    # If server returns 304 Not Modified, output file is empty (or not written)
    local curl_args=(-fL --progress-bar -o "$temp")
    if [[ -f "$dest" ]]; then
        curl_args+=(-z "$dest")
    fi
    if ! curl "${curl_args[@]}" "$url"; then
        rm -f "$temp"
        die "Failed to download ${description} from: $url"
    fi

    if [[ -s "$temp" ]]; then
        # New file downloaded — verify minimum size
        local size
        size=$(stat -c%s "$temp")
        if [[ "$size" -lt "$min_size" ]]; then
            rm -f "$temp"
            die "Downloaded ${description} too small (${size} bytes). Possible download error."
        fi
        mv "$temp" "$dest"
        echo "  Downloaded ${description}: $(( size / 1024 / 1024 ))MB"
    else
        rm -f "$temp"
        if [[ -f "$dest" ]]; then
            echo "  ${description} is up to date (not modified on server)"
        else
            die "${description} download produced no output and no local copy exists"
        fi
    fi
}

# Verify a downloaded ISO against Fedora's signed CHECKSUM file.
#
# Fedora publishes a GPG clearsigned "*-CHECKSUM" file next to each ISO. It
# contains BSD-style lines: `SHA256 (<iso>) = <hex>`. We:
#   1. download the CHECKSUM file from the same release directory,
#   2. GPG-verify the clearsignature against the Fedora release keys shipped in
#      the distribution-gpg-keys package (best-effort — if the keys are not
#      installed we proceed to the hash check with a loud warning rather than
#      failing the whole setup over a missing optional package),
#   3. extract the expected SHA-256 for this ISO and compare it against the
#      sha256sum of the file on disk (this step is mandatory — a mismatch dies).
#
# Args: <iso_path> <iso_url> <description>
verify_iso() {
    local iso_path="$1"
    local iso_url="$2"
    local description="$3"
    local iso_name dir_url checksum_url checksum_file
    iso_name="$(basename "$iso_path")"
    dir_url="${iso_url%/*}/"

    echo "Verifying ${description} checksum..."

    # Find the CHECKSUM file in the release directory listing.
    local checksum_name
    checksum_name=$(curl -sfL --max-time 30 "$dir_url" 2>/dev/null \
        | grep -oP '[A-Za-z0-9._-]+-CHECKSUM' \
        | sort -u \
        | head -1)
    if [[ -z "$checksum_name" ]]; then
        die "Cannot find a *-CHECKSUM file in ${dir_url} — refusing to use unverified ${description}"
    fi

    checksum_url="${dir_url}${checksum_name}"
    checksum_file="${iso_path%/*}/${checksum_name}"
    if ! curl -fL --max-time 60 --progress-bar -o "$checksum_file" "$checksum_url"; then
        die "Failed to download CHECKSUM (${checksum_url}) — cannot verify ${description}"
    fi

    # GPG verification of the clearsigned CHECKSUM (best-effort on key presence).
    local gpg_keydir="/usr/share/distribution-gpg-keys/fedora"
    local gpg_bin=""
    if command -v gpg2 >/dev/null; then
        gpg_bin="$(command -v gpg2)"
    elif command -v gpg >/dev/null; then
        gpg_bin="$(command -v gpg)"
    fi

    if [[ -z "$gpg_bin" ]]; then
        echo "  WARNING: gpg not available — skipping signature check, doing hash check only" >&2
    elif [[ ! -d "$gpg_keydir" ]]; then
        echo "  WARNING: ${gpg_keydir} not found (install 'distribution-gpg-keys' for signature verification) — doing hash check only" >&2
    else
        local gnupg_home
        gnupg_home=$(mktemp -d)
        chmod 700 "$gnupg_home"
        local imported=0
        local _key
        for _key in "$gpg_keydir"/*.asc "$gpg_keydir"/RPM-GPG-KEY-fedora*; do
            [[ -f "$_key" ]] || continue
            if "$gpg_bin" --homedir "$gnupg_home" --import "$_key" >/dev/null 2>>"${gnupg_home}/import.log"; then
                imported=$((imported + 1))
            fi
        done
        if [[ "$imported" -eq 0 ]]; then
            echo "  WARNING: no Fedora GPG keys could be imported from ${gpg_keydir} — skipping signature check, doing hash check only" >&2
        elif "$gpg_bin" --homedir "$gnupg_home" --verify "$checksum_file" >/dev/null 2>"${gnupg_home}/verify.log"; then
            echo "  GPG signature on CHECKSUM verified (${imported} Fedora key(s) imported)"
        else
            echo "  --- gpg --verify output ---" >&2
            cat "${gnupg_home}/verify.log" >&2
            rm -rf "$gnupg_home"
            die "GPG signature verification FAILED for ${checksum_name} — possible tampering, refusing ${description}"
        fi
        rm -rf "$gnupg_home"
    fi

    # Mandatory hash check: extract the expected SHA-256 for this exact ISO from
    # the (now signature-verified, where possible) CHECKSUM file and compare.
    local expected actual
    expected=$(grep -E "SHA256 \(${iso_name}\) = " "$checksum_file" 2>/dev/null \
        | grep -oE '[0-9a-fA-F]{64}' \
        | head -1)
    if [[ -z "$expected" ]]; then
        die "CHECKSUM file ${checksum_name} has no SHA256 entry for ${iso_name} — cannot verify"
    fi
    echo "  Computing SHA-256 of ${iso_name} (this can take a moment)..."
    actual=$(sha256sum "$iso_path" | cut -d' ' -f1)
    if [[ "${expected,,}" != "${actual,,}" ]]; then
        die "SHA-256 MISMATCH for ${iso_name}: expected ${expected}, got ${actual} — refusing ${description}"
    fi
    echo "  SHA-256 verified for ${iso_name}"
}

extract_squashfs() {
    local workstation_iso="$1"
    local squashfs_dest="$2"
    local iso_mount
    iso_mount=$(mktemp -d)

    echo "Extracting squashfs.img from Workstation Live ISO..."
    if ! mount -o loop,ro "$workstation_iso" "$iso_mount"; then
        rmdir "$iso_mount"
        die "Failed to loop-mount Workstation ISO: $workstation_iso"
    fi

    local squashfs_src="${iso_mount}/LiveOS/squashfs.img"
    if [[ ! -f "$squashfs_src" ]]; then
        umount "$iso_mount"
        rmdir "$iso_mount"
        die "squashfs.img not found in Workstation ISO at LiveOS/squashfs.img"
    fi

    cp "$squashfs_src" "$squashfs_dest"

    umount "$iso_mount"
    rmdir "$iso_mount"

    # Delete the Workstation ISO (only squashfs.img is needed)
    rm -f "$workstation_iso"

    # Verify squashfs.img
    if [[ ! -s "$squashfs_dest" ]]; then
        die "Extracted squashfs.img is empty"
    fi
    local squashfs_size
    squashfs_size=$(stat -c%s "$squashfs_dest")
    if [[ "$squashfs_size" -lt "$MIN_SQUASHFS_SIZE" ]]; then
        die "Extracted squashfs.img too small (${squashfs_size} bytes, expected >= 500MB)"
    fi

    echo "  squashfs.img: $(( squashfs_size / 1024 / 1024 ))MB"
    echo "  Workstation ISO deleted (no longer needed)"
}

extract_boot_files() {
    local iso_path="$1"
    local iso_mount
    iso_mount=$(mktemp -d)

    # Clean and recreate boot directory
    rm -rf "$BOOT_DIR"
    mkdir -p "$BOOT_DIR"

    echo "Extracting vmlinuz and initrd.img from ISO..."
    if ! mount -o loop,ro "$iso_path" "$iso_mount"; then
        rmdir "$iso_mount"
        die "Failed to loop-mount ISO: $iso_path"
    fi

    local vmlinuz_src="${iso_mount}/images/pxeboot/vmlinuz"
    local initrd_src="${iso_mount}/images/pxeboot/initrd.img"

    if [[ ! -f "$vmlinuz_src" ]]; then
        umount "$iso_mount"
        rmdir "$iso_mount"
        die "vmlinuz not found in ISO at images/pxeboot/vmlinuz"
    fi
    if [[ ! -f "$initrd_src" ]]; then
        umount "$iso_mount"
        rmdir "$iso_mount"
        die "initrd.img not found in ISO at images/pxeboot/initrd.img"
    fi

    cp "$vmlinuz_src" "${BOOT_DIR}/vmlinuz"
    cp "$initrd_src" "${BOOT_DIR}/initrd.img"

    umount "$iso_mount"
    rmdir "$iso_mount"

    # Verify copies are non-empty
    if [[ ! -s "${BOOT_DIR}/vmlinuz" ]]; then
        die "Extracted vmlinuz is empty"
    fi
    if [[ ! -s "${BOOT_DIR}/initrd.img" ]]; then
        die "Extracted initrd.img is empty"
    fi

    local vmlinuz_size initrd_size
    vmlinuz_size=$(stat -c%s "${BOOT_DIR}/vmlinuz")
    initrd_size=$(stat -c%s "${BOOT_DIR}/initrd.img")
    echo "  vmlinuz: $(( vmlinuz_size / 1024 / 1024 ))MB"
    echo "  initrd.img: $(( initrd_size / 1024 / 1024 ))MB"
}

# --- main actions ---

do_setup() {
    local target_version="$1"

    # Detect disk layout: root dm → LUKS backing partition → parent disk
    local dm_path dm_name luks_part disk luks_part_num
    dm_path=$(find_root_dm_path)
    dm_name=$(find_dm_name "$dm_path")
    luks_part=$(find_luks_backing_partition "$dm_name")
    disk=$(find_parent_disk "$luks_part")
    luks_part_num=$(find_partition_number "$luks_part")

    echo "Detected layout:"
    echo "  Root DM:    $dm_path"
    echo "  LUKS part:  $luks_part (partition ${luks_part_num} on ${disk})"
    echo ""

    # Find or create FDINST partition
    local fdinst_dev
    fdinst_dev=$(find_fdinst_partition)

    if [[ -n "$fdinst_dev" ]]; then
        echo "FDINST partition found: $fdinst_dev (skipping creation)"
    else
        if [[ "$NONINTERACTIVE" -eq 1 ]]; then
            die "FDINST partition not found. Creation requires LUKS passphrase (interactive). Run without --non-interactive first."
        fi
        echo "FDINST partition not found. Creating..."
        local luks_pass
        luks_pass=$(prompt_luks_passphrase "$dm_name")
        create_fdinst_partition "$disk" "$luks_part_num" "$dm_name" "$luks_pass"
        fdinst_dev=$(find_fdinst_partition)
        if [[ -z "$fdinst_dev" ]]; then
            die "FDINST partition was created but cannot be found by label"
        fi
    fi

    # Mount FDINST partition (forces clean remount to reclaim space from stale handles)
    mount_fdinst "$fdinst_dev"

    # Versioned filenames — ensures version change (e.g. F43→F44) replaces stale files
    local squashfs_name="squashfs-${target_version}.img"
    local netinstall_name="netinstall-${target_version}.iso"

    # Remove stale files: other versions + unversioned legacy files from earlier runs
    for old in "${FDINST_MOUNT}"/squashfs*.img; do
        [[ -f "$old" ]] && [[ "$(basename "$old")" != "$squashfs_name" ]] && rm -f "$old" && echo "Removed stale: $(basename "$old")"
    done
    for old in "${FDINST_MOUNT}"/netinstall*.iso "${FDINST_MOUNT}"/fedora-install.iso "${FDINST_MOUNT}"/workstation*.iso; do
        [[ -f "$old" ]] && [[ "$(basename "$old")" != "$netinstall_name" ]] && rm -f "$old" && echo "Removed stale: $(basename "$old")"
    done

    # Fail fast: verify FDINST has enough space for final files (~3.1GB)
    # squashfs (~2GB) + netinstall (~1.1GB) — existing files are excluded from the check
    local fdinst_avail_kb needed_kb=0
    fdinst_avail_kb=$(df --output=avail "$FDINST_MOUNT" | tail -1 | tr -d ' ')
    [[ ! -f "${FDINST_MOUNT}/${squashfs_name}" ]] && needed_kb=$(( needed_kb + 2200 * 1024 ))
    [[ ! -f "${FDINST_MOUNT}/${netinstall_name}" ]] && needed_kb=$(( needed_kb + 1200 * 1024 ))
    if [[ "$needed_kb" -gt 0 ]] && [[ "$fdinst_avail_kb" -lt "$needed_kb" ]]; then
        die "FDINST has $(( fdinst_avail_kb / 1024 ))MB free, need ~$(( needed_kb / 1024 ))MB. Run: sudo bash $0 --clean"
    fi
    echo "FDINST free: $(( fdinst_avail_kb / 1024 ))MB"

    # squashfs is extracted from the Workstation Live ISO. The ISO is large
    # (~2.6GB) so we download it to ~/Downloads to avoid filling FDINST.
    # Only squashfs.img (~2GB) lands on FDINST. The ISO persists in ~/Downloads
    # for idempotent re-runs (deleted after successful extraction).
    if [[ -f "${FDINST_MOUNT}/${squashfs_name}" ]]; then
        echo "${squashfs_name} already present (skipping Workstation download)"
    else
        local real_home
        real_home=$(eval echo "~${SUDO_USER:-$USER}")
        local download_dir="${real_home}/Downloads"
        mkdir -p "$download_dir"

        local workstation_url workstation_iso
        workstation_url=$(discover_workstation_url "$target_version")
        workstation_iso="${download_dir}/$(basename "$workstation_url")"
        download_file "$workstation_url" "$workstation_iso" "$MIN_ISO_SIZE" "Workstation Live ISO"
        verify_iso "$workstation_iso" "$workstation_url" "Workstation Live ISO"
        extract_squashfs "$workstation_iso" "${FDINST_MOUNT}/${squashfs_name}"
    fi

    # Download netinstall ISO directly to FDINST (curl -z checks freshness if file exists)
    local netinstall_url
    netinstall_url=$(discover_netinstall_url "$target_version")
    download_file "$netinstall_url" "${FDINST_MOUNT}/${netinstall_name}" "$MIN_ISO_SIZE" "netinstall ISO"
    verify_iso "${FDINST_MOUNT}/${netinstall_name}" "$netinstall_url" "netinstall ISO"

    # Extract vmlinuz + initrd.img from netinstall ISO to /boot
    extract_boot_files "${FDINST_MOUNT}/${netinstall_name}"

    # Copy kickstart file to /boot
    if [[ ! -f "$KS_SOURCE" ]]; then
        die "Kickstart file not found: $KS_SOURCE"
    fi
    echo "Copying kickstart file..."
    cp "$KS_SOURCE" "${BOOT_DIR}/ks.cfg"
    sed -i "s/^SETUP_BRANCH=.*/SETUP_BRANCH=\"F${target_version}\"/" "${BOOT_DIR}/ks.cfg"
    sed -i "s|squashfs-FEDORA_VERSION\.img|${squashfs_name}|" "${BOOT_DIR}/ks.cfg"

    # Detect keyboard layout from host and substitute into kickstart
    local vconsole_keymap x11_layout
    vconsole_keymap=$(detect_host_vconsole_keymap)
    x11_layout=$(detect_host_x11_layout)
    echo "Detected keyboard: VC=${vconsole_keymap}, X11=${x11_layout}"
    sed -i "s/^keyboard --xlayouts=.*/keyboard --xlayouts='${x11_layout}'/" "${BOOT_DIR}/ks.cfg"

    # Prompt for %pre authorization code and substitute hash into deployed ks.cfg.
    # This is a second security layer: checked in the installer itself before any disk ops.
    local install_auth_hash=""
    if [[ "$NONINTERACTIVE" -eq 0 ]]; then
        install_auth_hash=$(prompt_install_auth_code)
        sed -i "s|INSTALL_AUTH_HASH='PLACEHOLDER'|INSTALL_AUTH_HASH='${install_auth_hash}'|" \
            "${BOOT_DIR}/ks.cfg"
        echo "  Kickstart authorization code set."
    else
        echo "  Warning: non-interactive mode — kickstart authorization check disabled (PLACEHOLDER kept)."
    fi

    # Detect /boot UUID for inst.ks= (Anaconda needs hd:UUID= to find local files)
    local boot_source boot_uuid
    boot_source=$(findmnt -no SOURCE /boot 2>/dev/null) || die "Cannot determine /boot device"
    boot_uuid=$(blkid -s UUID -o value "$boot_source" 2>/dev/null) || die "Cannot determine /boot UUID"

    # Prompt for GRUB install entry password (first security layer).
    # On Fedora with BLS, normal kernel entries have grub_arg --unrestricted in
    # /boot/loader/entries/*.conf — they remain accessible without any password.
    local grub_install_hash=""
    if [[ "$NONINTERACTIVE" -eq 0 ]]; then
        if grub_install_hash=$(prompt_grub_install_password); then
            echo "  GRUB install entry password set."
        else
            echo "  Warning: GRUB password hash generation failed — install entry will be unprotected."
            grub_install_hash=""
        fi
    else
        echo "  Warning: non-interactive mode — GRUB install entry will be unprotected."
    fi

    # Create GRUB entry
    echo "Creating GRUB entry..."
    if [[ -n "$grub_install_hash" ]]; then
        # Password-protected: superuser definition + --users "" restricts to superusers only.
        # Normal Fedora boot entries are unaffected (BLS grub_arg --unrestricted).
        cat > "$GRUB_ENTRY" << GRUBEOF
#!/bin/bash
cat << 'EOF'
set superusers="grub-install"
password_pbkdf2 grub-install ${grub_install_hash}

menuentry "Fedora ${target_version} Install (ISO)" --users "" {
    linux /fedora-netinstall/vmlinuz inst.stage2=hd:LABEL=${FDINST_LABEL}:/${netinstall_name} inst.ks=hd:UUID=${boot_uuid}:/fedora-netinstall/ks.cfg inst.text vconsole.keymap=${vconsole_keymap} vconsole.font=latarcyrheb-sun32
    initrd /fedora-netinstall/initrd.img
}
EOF
GRUBEOF
    else
        # No password: unprotected entry (non-interactive mode or hash generation failed)
        cat > "$GRUB_ENTRY" << GRUBEOF
#!/bin/bash
cat << 'EOF'
menuentry "Fedora ${target_version} Install (ISO)" {
    linux /fedora-netinstall/vmlinuz inst.stage2=hd:LABEL=${FDINST_LABEL}:/${netinstall_name} inst.ks=hd:UUID=${boot_uuid}:/fedora-netinstall/ks.cfg inst.text vconsole.keymap=${vconsole_keymap} vconsole.font=latarcyrheb-sun32
    initrd /fedora-netinstall/initrd.img
}
EOF
GRUBEOF
    fi
    chmod +x "$GRUB_ENTRY"

    # Ensure GRUB menu is visible (not auto-hidden)
    echo "Disabling GRUB menu auto-hide..."
    grub2-editenv - unset menu_auto_hide
    grub2-editenv - unset menu_hide_ok

    # Set larger GRUB font for readability on HiDPI/laptop displays
    echo "Setting GRUB menu font..."
    set_grub_font

    echo "Regenerating GRUB config..."
    grub2-mkconfig -o /boot/grub2/grub.cfg 2>/dev/null

    # Unmount FDINST
    unmount_fdinst

    # Verify everything is actually readable before declaring success
    echo "Verifying setup..."
    local errors=0

    # Re-mount read-only to verify FDINST files
    mount_fdinst "$fdinst_dev"

    local netinstall_path="${FDINST_MOUNT}/${netinstall_name}"
    local squashfs_path="${FDINST_MOUNT}/${squashfs_name}"

    # Check netinstall ISO: exists, readable, minimum size, valid ISO magic
    if [[ ! -f "$netinstall_path" ]]; then
        echo "  FAIL: ${netinstall_name} not found on FDINST" >&2; errors=$(( errors + 1 ))
    elif ! stat -c%s "$netinstall_path" >/dev/null 2>&1; then
        echo "  FAIL: ${netinstall_name} inode unreadable (filesystem corruption)" >&2; errors=$(( errors + 1 ))
    else
        local iso_size iso_type
        iso_size=$(stat -c%s "$netinstall_path")
        if [[ "$iso_size" -lt "$MIN_ISO_SIZE" ]]; then
            echo "  FAIL: ${netinstall_name} too small (${iso_size} bytes)" >&2; errors=$(( errors + 1 ))
        else
            iso_type=$(file "$netinstall_path" 2>/dev/null)  # FAIL-FAST-OK: a validator: empty fails the ISO 9660 check below and is reported as FAIL, which is the correct verdict when the type cannot be read
            if ! echo "$iso_type" | grep -qi "ISO 9660"; then
                echo "  FAIL: ${netinstall_name} not a valid ISO (file says: ${iso_type})" >&2; errors=$(( errors + 1 ))
            else
                echo "  OK: ${netinstall_name} ($(( iso_size / 1024 / 1024 ))MB, valid ISO)"
            fi
        fi
    fi

    # Check squashfs: exists, readable, minimum size, valid squashfs magic
    if [[ ! -f "$squashfs_path" ]]; then
        echo "  FAIL: ${squashfs_name} not found on FDINST" >&2; errors=$(( errors + 1 ))
    elif ! stat -c%s "$squashfs_path" >/dev/null 2>&1; then
        echo "  FAIL: ${squashfs_name} inode unreadable (filesystem corruption)" >&2; errors=$(( errors + 1 ))
    else
        local sq_size sq_type
        sq_size=$(stat -c%s "$squashfs_path")
        if [[ "$sq_size" -lt "$MIN_SQUASHFS_SIZE" ]]; then
            echo "  FAIL: ${squashfs_name} too small (${sq_size} bytes)" >&2; errors=$(( errors + 1 ))
        else
            sq_type=$(file "$squashfs_path" 2>/dev/null)  # FAIL-FAST-OK: a validator: empty fails the squashfs/erofs check below and is reported as FAIL, which is the correct verdict when the type cannot be read
            # Accept squashfs or erofs — Fedora switched Live images from squashfs to erofs
            if ! echo "$sq_type" | grep -qiE "(squashfs|erofs)"; then
                echo "  FAIL: ${squashfs_name} not a valid filesystem image (file says: ${sq_type})" >&2; errors=$(( errors + 1 ))
            else
                echo "  OK: ${squashfs_name} ($(( sq_size / 1024 / 1024 ))MB, valid: ${sq_type%%,*})"
            fi
        fi
    fi

    unmount_fdinst

    # Check boot files
    for f in vmlinuz initrd.img ks.cfg; do
        local path="${BOOT_DIR}/${f}"
        if [[ ! -s "$path" ]]; then
            echo "  FAIL: ${path} missing or empty" >&2; errors=$(( errors + 1 ))
        else
            echo "  OK: ${path} ($(( $(stat -c%s "$path") / 1024 ))KB)"
        fi
    done

    # Check GRUB entry exists and references the right files
    if [[ ! -x "$GRUB_ENTRY" ]]; then
        echo "  FAIL: GRUB entry missing: ${GRUB_ENTRY}" >&2; errors=$(( errors + 1 ))
    elif ! grep -q "$netinstall_name" "$GRUB_ENTRY"; then
        echo "  FAIL: GRUB entry does not reference ${netinstall_name}" >&2; errors=$(( errors + 1 ))
    else
        echo "  OK: GRUB entry references correct ISO"
    fi

    if [[ "$errors" -gt 0 ]]; then
        die "Setup verification failed with ${errors} error(s). Do not reboot — fix above issues first."
    fi

    printf '\n%s\n' "=== Setup complete ==="
    echo "Fedora ${target_version} install boot entry is ready."
    echo ""
    echo "FDINST partition (${fdinst_dev}):"
    echo "  ${netinstall_name}  — Anaconda installer (inst.stage2)"
    echo "  ${squashfs_name}    — Workstation Live filesystem (liveimg)"
    echo ""
    echo "Boot files:"
    echo "  ${BOOT_DIR}/vmlinuz     — kernel"
    echo "  ${BOOT_DIR}/initrd.img  — initial ramdisk"
    echo "  ${BOOT_DIR}/ks.cfg      — kickstart"
    echo ""
    echo "Next steps:"
    echo "  1. Reboot your system"
    echo "  2. In GRUB menu, select 'Fedora ${target_version} Install (ISO)'"
    echo "  3. The kickstart TUI will prompt for WiFi, LUKS, and user details"
    echo "  4. Installation proceeds automatically after the prompts"
    echo ""
    echo "To remove this boot entry and reclaim disk space:"
    echo "  sudo bash $0 --remove"
}

do_remove() {
    preflight_checks "remove"

    echo "Removing install boot entry..."

    # Remove boot files
    if [[ -d "$BOOT_DIR" ]]; then
        rm -rf "$BOOT_DIR"
        echo "  Removed $BOOT_DIR"
    else
        echo "  $BOOT_DIR not found (already clean)"
    fi

    # Remove GRUB entry script
    if [[ -f "$GRUB_ENTRY" ]]; then
        rm -f "$GRUB_ENTRY"
        echo "  Removed $GRUB_ENTRY"
    else
        echo "  $GRUB_ENTRY not found (already clean)"
    fi

    # Remove FDINST partition and reclaim space
    local fdinst_dev
    fdinst_dev=$(find_fdinst_partition)

    if [[ -n "$fdinst_dev" ]]; then
        local dm_path dm_name luks_part disk luks_part_num
        dm_path=$(find_root_dm_path)
        dm_name=$(find_dm_name "$dm_path")
        luks_part=$(find_luks_backing_partition "$dm_name")
        disk=$(find_parent_disk "$luks_part")
        luks_part_num=$(find_partition_number "$luks_part")

        local luks_pass
        luks_pass=$(prompt_luks_passphrase "$dm_name")
        remove_fdinst_partition "$fdinst_dev" "$disk" "$luks_part_num" "$dm_name" "$luks_pass"
    else
        echo "  FDINST partition not found (already clean)"
    fi

    # Regenerate GRUB config
    grub2-mkconfig -o /boot/grub2/grub.cfg 2>/dev/null
    echo "  GRUB config regenerated"

    echo ""
    echo "Done. Install entry removed and disk space reclaimed."
}

# --- entry point ---

case "${1:-}" in
    --remove|-r)
        do_remove
        ;;
    --clean|-c)
        preflight_checks "setup"
        fdinst_dev=$(find_fdinst_partition)
        if [[ -z "$fdinst_dev" ]]; then
            die "FDINST partition not found — nothing to clean"
        fi
        release_device "$fdinst_dev"
        echo "Cleaning FDINST partition (${fdinst_dev})..."
        # mkfs.ext4 directly on the block device may fail with EBUSY if the
        # kernel holds a stale jbd2 reference (e.g. from a previous lazy unmount).
        # The BLKBSZSET ioctl refuses when any opener exists. Workaround:
        # create the filesystem in a temp file (always works), then dd it
        # onto the device (raw writes bypass the block device ioctl).
        dev_size=$(blockdev --getsize64 "$fdinst_dev")
        img=$(mktemp)
        truncate -s "$dev_size" "$img"
        mkfs.ext4 -L "$FDINST_LABEL" -q "$img"
        echo "  Writing fresh filesystem to ${fdinst_dev}..."
        dd if="$img" of="$fdinst_dev" bs=4M conv=fsync 2>/dev/null
        rm -f "$img"
        attempt blockdev --flushbufs "$fdinst_dev"
        attempt udevadm settle
        echo "  Clean. Re-run without --clean to repopulate."
        ;;
    --non-interactive|-n)
        NONINTERACTIVE=1
        preflight_checks "setup"

        TARGET_VERSION=$(get_version_from_file)
        echo "Target version: Fedora ${TARGET_VERSION} (non-interactive)"
        echo ""

        do_setup "$TARGET_VERSION"
        ;;
    --help|-h)
        printf '%s\n' "Usage: sudo bash $0" \
          "       sudo bash $0 --non-interactive" \
          "       sudo bash $0 --clean" \
          "       sudo bash $0 --remove" \
          "" \
          "Sets up a GRUB boot entry for Fedora install from local ISOs." \
          "Creates a 4GB partition for the netinstall ISO + squashfs.img," \
          "extracts boot files to /boot, and configures GRUB." \
          "No USB key or PXE server needed." \
          "" \
          "  -n, --non-interactive" \
          "            Dies if any step would require interactive input" \
          "            (e.g. LUKS passphrase). FDINST partition must exist." \
          "  --clean   Reformat FDINST partition (keep partition, wipe files)" \
          "  --remove  Remove FDINST partition and reclaim disk space" \
          "" \
          "Uses the version from vars/fedora-version.yml."
        exit 0
        ;;
    *)
        if [[ -n "${1:-}" ]]; then
            die "Unknown argument: $1 (use --help for usage)"
        fi

        preflight_checks "setup"

        TARGET_VERSION=$(get_version_from_file)
        echo "Target version: Fedora ${TARGET_VERSION} (from vars/fedora-version.yml)"
        echo ""

        do_setup "$TARGET_VERSION"
        ;;
esac
