#!/usr/bin/env bash
set -euo pipefail

# triage.bash — FACT-FINDING for Plan 00298 Task 3.1 (issue 723): why vsftpd's SELinux domain
# was denied on the ftp-camera upload directory while the uploads still succeeded.
#
# It READS and prints. It sets nothing: no setenforce, no setsebool, no semanage, no restorecon.
# It renders no verdict; the plan decides the boolean and the file context from what this prints.
# Run it on the HOST that ran the camera, in your own session, and tell the agent the log path.
# Reading the audit log needs root: with passwordless sudo it is read, otherwise that section
# says it was not read and why (the other sections need no root).
#
#   CLAUDE/Plan/00298-ftp-camera-polish/triage.bash
#
# Mechanics: CLAUDE/PlanScriptStandards.md.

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

UPLOAD_DIR="/srv/ftp-camera"

PLAN_USAGE="usage: triage.bash [-h|--help]"
plan_mode gather
plan_parse_common_flags "$@"

plan_require_host "it reads this machine's SELinux mode, labels and audit log"

plan_start_log auto

# A non-zero rc is data here (an absent tool, a refused read), so it is printed, never fatal.
probe() {
    local label="$1"; shift
    local out rc
    if out="$("$@" 2>&1)"; then rc=0; else rc=$?; fi
    printf '### %s  (rc=%d)\n%s\n\n' "$label" "$rc" "${out:-(no output)}"
}

echo "Plan 00298 Task 3.1 — SELinux and the vsftpd domain (read only)"
echo

probe "mode now (Enforcing / Permissive / Disabled)" getenforce
probe "mode configured for the next boot" grep -E '^SELINUX=' /etc/selinux/config
probe "sestatus" sestatus
probe "upload directory and its subtree: labels" ls -dZ "$UPLOAD_DIR" "$UPLOAD_DIR"/photos
probe "what the policy says the directory should be" matchpathcon "$UPLOAD_DIR"
probe "file context rules naming the upload directory (needs root)" bash -c "sudo -n semanage fcontext -l | grep -F ftp-camera"
probe "booleans for the ftpd domain" bash -c "getsebool -a | grep -E '^ftpd_'"
probe "vsftpd process context, if a session is running" bash -c "ps -eZ | grep -E '[v]sftpd'"
probe "domains set permissive on their own (needs root)" sudo -n semanage permissive -l

echo "### AVC denials for vsftpd (needs root; each line's permissive= says whether it was only logged)"
if sudo -n true 2>/dev/null; then
    probe "ausearch, vsftpd, this year" sudo -n ausearch -m avc -c vsftpd -ts this-year
    probe "the booleans or contexts those denials would want (audit2why)" bash -c \
        "sudo -n ausearch -m avc -c vsftpd -ts this-year | audit2why"
else
    echo "(not read: sudo needs a password here; run 'sudo ausearch -m avc -c vsftpd | audit2why' yourself)"
    echo
fi

probe "policy: may ftpd_t write public_content_rw_t, and under which boolean" \
    sesearch -A -s ftpd_t -t public_content_rw_t -c file -p write
probe "what the tool's runtime config file is labelled, and what the policy says it should be" \
    bash -c "ls -dZ /run/vsftpd-camera.conf; matchpathcon /run/vsftpd-camera.conf"
probe "policy: may ftpd_t read a var_run_t file, and a ftpd_var_run_t file" \
    bash -c "sesearch -A -s ftpd_t -t var_run_t -c file -p read; sesearch -A -s ftpd_t -t ftpd_var_run_t -c file -p read"
