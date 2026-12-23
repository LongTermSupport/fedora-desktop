#!/usr/bin/env bash
# lxc-podman-proof.bash — the host proof of DESIGN-double-containment.md: a throwaway LXC in
# which an unprivileged user runs rootless podman, with the facts ccy needs checked in order.
# It makes the container, checks, and destroys it on exit, pass or fail; a failure first prints
# the evidence from inside it, and PROOF_KEEP_ON_FAILURE=1 keeps a failed one for inspection.
#
# Checked: the agent's session bus exists and rootless podman uses the systemd cgroup manager;
# /dev/net/tun opens in the agent's user and network namespaces (pasta needs it), each layer
# tried in turn so a denial names its layer; podman runs a container; the storage driver is
# reported; the memory and pids limits are applied; a user namespace can load an nftables table
# (the network policy's mechanism).
# NOT checked here: ccy itself and its restore unit, which need a ccy release to install; they
# are the second half of Plan 00270 Task 5.1.
#
# WHERE TO RUN: on the HOST (it needs lxc and sudo). No prompt: meta-deploy.bash makes sudo's
# credential fresh from its one sudo question before this script runs (issue #707).
# Usage: [PROOF_KEEP_ON_FAILURE=1] ./CLAUDE/Plan/00270-go-repo-split/lxc-podman-proof.bash [-h|--help]
set -euo pipefail
scriptDir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
repoRoot="${scriptDir}"
while [[ "${repoRoot}" != "/" ]] && [[ ! -e "${repoRoot}/ansible.cfg" ]]; do
  if [[ -e "${repoRoot}/.git" ]]; then
    printf '[FATAL] no ansible.cfg between %s and the repo root %s\n' "${scriptDir}" "${repoRoot}" >&2
    exit 1
  fi
  repoRoot="$(dirname "${repoRoot}")"
done
[[ -e "${repoRoot}/ansible.cfg" ]] || { printf '[FATAL] no ansible.cfg above %s\n' "${scriptDir}" >&2; exit 1; }
# shellcheck source-path=SCRIPTDIR
# shellcheck source=../_planlib.inc.bash
source "${repoRoot}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${BASH_SOURCE[0]}"

PLAN_USAGE="usage: [PROOF_KEEP_ON_FAILURE=1] lxc-podman-proof.bash [-h|--help]  (no prompt: running it makes and removes a throwaway LXC)"
case "${1:-}" in
  -h | --help) printf '%s\n' "${PLAN_USAGE}"; exit 0 ;;
  "") ;;
  *) printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2; exit 1 ;;
esac
plan_require_host 'it creates an LXC container' >&2

readonly name="podman-proof-$$"
readonly agent="agent"
readonly image="docker.io/library/alpine:latest"
inbox() { sudo -n lxc-attach -n "${name}" -- "$@"; }
# The user's systemd instance (lingering) is reached through its bus: without
# DBUS_SESSION_BUS_ADDRESS podman falls back to the cgroupfs manager, which cannot apply the
# memory and pids limits checked below.
asAgent() {
  local run
  run="/run/user/$(inbox id -u "${agent}")"
  inbox runuser -u "${agent}" -- env "XDG_RUNTIME_DIR=${run}" "DBUS_SESSION_BUS_ADDRESS=unix:path=${run}/bus" "$@"
}
# A container this script made is removed through lxc, and when lxc cannot (a config it rejects
# makes every lxc command fail) by deleting its own directory, whose name this script built.
remove_container() {
  local victim="$1" state
  [[ "${victim}" == podman-proof-* ]] || { printf '[FATAL] refusing to remove %s\n' "${victim}" >&2; return 1; }
  if sudo -n lxc-destroy -n "${victim}" -f >&2; then
    return 0
  fi
  # lxc could not. The directory goes only when nothing of the container can be running: lxc
  # itself says it is not RUNNING (or cannot read its config at all), and no lxc monitor holds it.
  if state="$(sudo -n lxc-info -n "${victim}" -s -H)" && [[ "${state}" != "STOPPED" ]]; then
    printf '[FATAL] %s is %s and lxc-destroy failed: left in place\n' "${victim}" "${state}" >&2
    return 1
  fi
  if pgrep -f "[l]xc monitor /var/lib/lxc ${victim}" >&2; then
    printf '[FATAL] an lxc monitor still holds %s: left in place\n' "${victim}" >&2
    return 1
  fi
  sudo -n rm -rf -- "/var/lib/lxc/${victim}" >&2
}
# Read inside the container on a failure, before it is removed: the agent's user manager, its
# journal, and the boot's warnings. Each is read whatever the one before it did.
readEvidence() {
  printf '[INFO] --- %s\n' "$*" >&2
  if ! inbox "$@" >&2; then
    printf '[INFO] (%s exited non-zero; its output is above)\n' "$1" >&2
  fi
}
evidence() {
  # Not "uid": that global is readonly once set, and a local of that name would then fail and
  # abort this trap before the container is removed.
  local agentUid
  if agentUid="$(inbox id -u "${agent}")"; then
    readEvidence systemctl --no-pager --full status "user@${agentUid}.service"
    readEvidence journalctl --no-pager -u "user@${agentUid}.service"
  fi
  readEvidence journalctl --no-pager -b -p warning
}
# A failed run prints that evidence; with PROOF_KEEP_ON_FAILURE=1 it also leaves the container
# running for inspection and says how to remove it (the next run removes it too).
proofEnd() {
  local status=$?
  if ((status != 0)); then
    printf '[INFO] the run failed (exit %s); evidence from inside %s:\n' "${status}" "${name}" >&2
    evidence
    if [[ "${PROOF_KEEP_ON_FAILURE:-}" == 1 ]]; then
      printf '[INFO] PROOF_KEEP_ON_FAILURE=1: %s is kept. Inspect: sudo lxc-attach -n %s -- journalctl --no-pager -b. Remove: sudo lxc-destroy -n %s -f\n' "${name}" "${name}" "${name}" >&2
      return
    fi
  fi
  remove_container "${name}"
}
trap proofEnd EXIT

# Containers an earlier run of this script left behind (it was killed, or its config was bad).
for leftover in /var/lib/lxc/podman-proof-*; do
  [[ -e "${leftover}" && "${leftover##*/}" != "${name}" ]] || continue
  # The suffix is the pid of the run that made it: a run still alive owns its container.
  [[ -d "/proc/${leftover##*-}" ]] && continue
  printf '[INFO] removing leftover %s\n' "${leftover##*/}" >&2
  remove_container "${leftover##*/}"
done

# The image is the host's own architecture, named as the lxc download index names it.
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
  *) printf '[FATAL] no Fedora LXC image is known for the architecture %s\n' "$(uname -m)" >&2; exit 1 ;;
esac
readonly arch
printf '[INFO] creating %s (%s)\n' "${name}" "${arch}" >&2
sudo -n lxc-create -n "${name}" -t download -- -d fedora -r 44 -a "${arch}" >&2
# The nesting keys written out, not LXC's nesting.conf: that file sets an AppArmor profile, which
# an LXC built without AppArmor (Fedora's) refuses to start with. The /dev/fuse pair is for the
# fuse-overlayfs fallback of rootless podman; the /dev/net/tun pair is for pasta, which rootless
# podman's networking opens and which fails without it.
sudo -n tee -a "/var/lib/lxc/${name}/config" >&2 <<'EOF'
lxc.mount.auto = proc:rw sys:rw cgroup:rw
lxc.cgroup2.devices.allow = c 10:229 rwm
lxc.mount.entry = /dev/fuse dev/fuse none bind,create=file 0 0
lxc.cgroup2.devices.allow = c 10:200 rwm
lxc.mount.entry = /dev/net/tun dev/net/tun none bind,create=file 0 0
EOF
sudo -n lxc-start -n "${name}" >&2
sudo -n lxc-wait -n "${name}" -s RUNNING -t 60 >&2
for _ in $(seq 1 30); do
  [[ "$(sudo -n lxc-info -n "${name}" -s -H)" == "RUNNING" ]] || { printf '[FATAL] the container stopped\n' >&2; exit 1; }
  inbox getent hosts mirrors.fedoraproject.org >&2 && break
  sleep 2
done
inbox getent hosts mirrors.fedoraproject.org >&2 || { printf '[FATAL] the container has no network\n' >&2; exit 1; }

inbox dnf -y install podman nftables shadow-utils util-linux dbus-broker >&2
inbox useradd -m "${agent}" >&2
printf '%s\n' "${agent}:100000:65536" | inbox tee -a /etc/subuid /etc/subgid >&2
inbox loginctl enable-linger "${agent}" >&2
uid="$(inbox id -u "${agent}")"
readonly uid
# /run/user/<uid> appears before the user's manager and its bus are up; starting the manager
# (Type=notify) returns only once it is, so podman's first run finds the bus.
inbox systemctl start "user@${uid}.service" >&2
inbox test -S "/run/user/${uid}/bus" ||
  { printf '[FATAL] the agent user has no session bus at /run/user/%s/bus\n' "${uid}" >&2; exit 1; }
# The cgroup manager decides whether the limits below can be applied at all.
manager="$(asAgent podman info --format '{{.Host.CgroupManager}}')"
[[ "${manager}" == "systemd" ]] ||
  { printf '[FATAL] rootless podman uses the %s cgroup manager, not systemd: the user session is not reachable\n' "${manager}" >&2; exit 1; }
printf 'PASS rootless podman uses the systemd cgroup manager\n'
asAgent podman unshare unshare -n true ||
  { printf '[FATAL] the agent cannot enter its user namespace with a new network namespace (subuid map or unshare)\n' >&2; exit 1; }

# pasta, rootless podman's network, opens /dev/net/tun from the agent's user and network
# namespaces. Each layer is tried in turn, so that a failure names the layer that denies it
# instead of surfacing as pasta's own "Permission denied".
if [[ -r /sys/fs/selinux/enforce ]]; then
  selinux="SELinux enforce=$(cat /sys/fs/selinux/enforce) on the host"
else
  selinux="SELinux not enabled on the host"
fi
readonly selinux
readonly tunOpen='exec 3<>/dev/net/tun'
inbox ls -l /dev/net/tun >&2
inbox sh -c "${tunOpen}" ||
  { printf '[FATAL] root in the LXC cannot open /dev/net/tun: the device cgroup allow or the bind mount (%s)\n' "${selinux}" >&2; exit 1; }
asAgent sh -c "${tunOpen}" ||
  { printf '[FATAL] the agent user cannot open /dev/net/tun: its mode inside the LXC (%s)\n' "${selinux}" >&2; exit 1; }
asAgent podman unshare unshare -n sh -c "${tunOpen}" ||
  { printf '[FATAL] /dev/net/tun cannot be opened in the agent user namespace with a new network namespace (%s)\n' "${selinux}" >&2; exit 1; }
printf 'PASS /dev/net/tun opens in the agent user and network namespaces\n'

asAgent podman run --rm "${image}" true >&2
printf 'PASS podman runs a container\n'
printf 'storage driver: %s\n' "$(asAgent podman info --format '{{.Store.GraphDriverName}}')"
mem="$(asAgent podman run --rm --memory 64m "${image}" cat /sys/fs/cgroup/memory.max)"
[[ "${mem}" == "67108864" ]] || { printf '[FATAL] memory limit not applied: %s\n' "${mem}" >&2; exit 1; }
pids="$(asAgent podman run --rm --pids-limit 50 "${image}" cat /sys/fs/cgroup/pids.max)"
[[ "${pids}" == "50" ]] || { printf '[FATAL] pids limit not applied: %s\n' "${pids}" >&2; exit 1; }
printf 'PASS memory and pids limits applied\n'
asAgent podman unshare unshare -n nft add table inet proof >&2
printf 'PASS a user namespace loads an nftables table\n'
printf 'host proof passed: rootless podman and the network policy mechanism work in a throwaway LXC\n'
