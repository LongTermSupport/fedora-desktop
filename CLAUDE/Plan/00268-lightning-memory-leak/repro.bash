#!/usr/bin/env bash
# repro.bash — Plan 00268 Task 2.2: Lightning from Flathub in a throwaway guest of the VM test
# lab, signed in to a test team on a local Tuwunel, with a sampler writing its memory every 30 s.
# The guest is a lab MEMBER (vmtest member-up, the server-fast base: a Fedora Cloud guest on
# passt, rootless, driven over `vmtest member-ssh` with the lab's own key), so this adds no VM
# tool of its own. Everything of the reproduction runs INSIDE the guest (repro-guest.bash):
# Tuwunel on the guest's loopback, the load generator, an X display with a window manager, a
# Secret Service, Lightning and the sampler. Nothing is started on this machine but the guest.
#
# Verbs (one per run; each prompts for nothing):
#   up      STATE-CHANGING. Builds teamchat-loadgen from this checkout (static, this machine's
#           architecture, which is the guest's); `vmtest ensure-base server-fast`; `vmtest
#           member-up lightning-repro server-fast` unless that member is up; copies
#           repro-guest.bash, the binary and the Tuwunel pin into the guest's ~/repro; then in
#           the guest: provision (dnf, lingering), server (the pinned Tuwunel, the test team),
#           lightning (Flathub install, display, keyring, VNC on the guest's loopback, Lightning).
#           Ends with how to sign in: one human login over VNC, through an SSH tunnel with the
#           lab key (the guest's VNC listens on its loopback only). The human's user ID and
#           password are written to sign-in.txt (0600) in this run's log folder, never printed.
#   sample  STATE-CHANGING (in the guest only). Starts the sampler; refused until signed in.
#   status  Read-only. Each guest unit's state, the sign-in, the samples so far.
#   fetch   Read-only here. Copies the guest's evidence (samples, Lightning's diagnostic log,
#           the units' journals) into this run's log folder.
#   down    STATE-CHANGING. fetch, then `vmtest member-down lightning-repro`.
# Task 2.3 drives the traffic (`teamchat-loadgen run --tally-file ~/repro/tally.json` in the
# guest); this script stops at a signed-in, sampled Lightning.
#
# WHERE TO RUN: on a HOST with the VM lab deployed (playbooks/imports/optional/common/
# play-vm-test-lab.yml: vmtest, /dev/kvm) and Go (play-golang.yml), as the desktop user, never
# sudo. Network for the guest's dnf, Flathub and the Tuwunel release. The first `up` takes a
# while: a base build if none is fresh, then the KDE runtime from Flathub.
#
# Usage: ./CLAUDE/Plan/00268-lightning-memory-leak/repro.bash up|sample|status|fetch|down
#            [-y|--yes] [-h|--help]
# Idempotent: yes. `up` again keeps the member, the team and every running unit.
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

PLAN_USAGE="usage: repro.bash up|sample|status|fetch|down [-y|--yes] [-h|--help]
  up      the guest, the homeserver and test team, Lightning; then how to sign in
  sample  start the sampler in the guest (once signed in)
  status  the guest's units, the sign-in and the samples
  fetch   copy the guest's evidence into this run's log folder
  down    fetch, then remove the guest
  -y|--yes  accepted for meta-deploy; this script asks nothing"

# shellcheck source-path=SCRIPTDIR
# shellcheck source=_repro.inc.bash
source "${PLAN_SCRIPT_DIR}/_repro.inc.bash"

plan_parse_common_flags "$@"
set -- ${PLAN_REMAINING_ARGS[@]+"${PLAN_REMAINING_ARGS[@]}"}
if [[ "$#" -ne 1 ]]; then
    printf '[FATAL] name one verb\n%s\n' "${PLAN_USAGE}" >&2
    exit 2
fi
verb="$1"
case "${verb}" in
    up | sample | down) plan_mode deploy ;;
    status | fetch) plan_mode gather ;;
    *)
        printf '[FATAL] unknown verb: %s\n%s\n' "${verb}" "${PLAN_USAGE}" >&2
        exit 2
        ;;
esac

plan_require_host "it boots a guest of this host's VM lab"
plan_start_log auto

case "${verb}" in
    up)
        plan_deploy_leg "the VM lab and Go are on this host" check_lab
        plan_deploy_leg "build teamchat-loadgen for the guest" build_loadgen
        plan_deploy_leg "a fresh ${BASE} base" "${VMTEST}" ensure-base "${BASE}"
        plan_deploy_leg "the member ${MEMBER} up" member_up
        plan_deploy_leg "copy the guest script, the binary and the Tuwunel pin in" copy_all
        plan_deploy_leg "guest: packages and lingering" guest_verb provision
        plan_deploy_leg "guest: Tuwunel and the test team" guest_verb server
        plan_deploy_leg "guest: Lightning, its display, keyring and VNC" guest_verb lightning
        plan_deploy_leg "how to sign in" sign_in_note
        ;;
    sample)
        plan_deploy_leg "the sampler in the guest" guest_verb sample
        ;;
    status)
        plan_gather_leg "the guest's units, sign-in and samples" guest_verb status
        ;;
    fetch)
        plan_gather_leg "the guest's evidence" fetch
        ;;
    down)
        plan_deploy_leg "the guest's evidence" fetch
        plan_deploy_leg "remove the member ${MEMBER}" "${VMTEST}" member-down "${MEMBER}"
        ;;
esac
plan_finish
