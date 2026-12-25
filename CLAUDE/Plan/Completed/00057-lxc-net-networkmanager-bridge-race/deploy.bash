#!/usr/bin/env bash
#
# Plan 00057 — deploy: apply the lxc-net / NetworkManager bridge-race fix.
#
# HOST-ONLY. Never run inside the CCY container (it has no lxc, no systemd
# target state). Fail-fast throughout (this is a non-interactive deploy wrapper,
# not a human-prompted script).
#
# What it runs: only `play-lxc-install-config.yml`. That single play carries the
# whole fix — it marks lxcbr0 NetworkManager-unmanaged, drops the nmcli-zone
# tasks, enables lxc-net, restarts lxc-net (recovering a broken host without
# bouncing containers), and asserts DHCP actually came up.
#
# Vault: the repo's ansible.cfg points at ./vault-pass.secret, so no
# --ask-vault-pass is needed on a configured host. Extra args are passed through
# (e.g. `-K` for a sudo password, `--check` for a dry run).
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
while [[ "$REPO_ROOT" != "/" && ! -e "$REPO_ROOT/ansible.cfg" ]]; do
    if [[ -e "$REPO_ROOT/.git" ]]; then
        printf '[FATAL] no ansible.cfg between this script and the repo root %s\n' "$REPO_ROOT" >&2
        exit 1
    fi
    REPO_ROOT="$(dirname "$REPO_ROOT")"
done
[[ -e "$REPO_ROOT/ansible.cfg" ]] || { printf '[FATAL] no ansible.cfg above this script\n' >&2; exit 1; }
cd "$REPO_ROOT"

# CCY container guard — deploying Ansible from the container is forbidden.
if [ -d /workspace ] && [ "$REPO_ROOT" = /workspace ]; then
    echo "ERROR: this looks like the CCY container (/workspace). Deploy on the HOST." >&2
    exit 1
fi

PLAY="playbooks/imports/play-lxc-install-config.yml"
TRIAGE="$REPO_ROOT/CLAUDE/Plan/00057-lxc-net-networkmanager-bridge-race/triage.bash"

echo "== Plan 00057 deploy: applying the lxc-net / NetworkManager bridge-race fix =="
echo

# Pre-deploy triage is informational: on a broken host it exits non-zero, which
# is expected — capture it without aborting this script.
echo "-- pre-deploy triage (informational; failures here are the state we fix) --"
if "$TRIAGE"; then
    echo "   pre-deploy state already healthy."
else
    echo "   pre-deploy state degraded (expected) — proceeding with the fix."
fi
echo

echo "-- running: ansible-playbook $PLAY $* --"
ansible-playbook "$PLAY" "$@"
echo

# Post-deploy triage MUST end green. After lxc-net restarts, dnsmasq is up
# immediately but containers only re-lease on their own DHCP backoff (which can
# be tens of seconds), so we retry the triage for up to ~90s rather than
# hard-failing on the first pass. set -e still fails the deploy if it never goes
# green — so a fix that did not actually restore DHCP is reported loudly.
echo "-- post-deploy triage (retrying up to ~90s for containers to re-lease) --"
deadline=$((SECONDS + 90))
while :; do
    if "$TRIAGE"; then
        break
    fi
    if [ "$SECONDS" -ge "$deadline" ]; then
        echo "ERROR: LXC networking still degraded 90s after deploy — see triage above." >&2
        exit 1
    fi
    echo "   ...not fully green yet; waiting for container leases, retrying in 10s" >&2
    sleep 10
done
echo
echo "== Plan 00057 deploy complete: LXC DHCP healthy =="
