#!/usr/bin/env bash
set -euo pipefail

# triage.bash — FACT-FINDING (+ logging) for the rootless podman store, Plan 00062.
#
# Scope: establish grounded facts. It gathers and logs store state; it renders
# NO pass/fail verdict — confirming the store is OK after a fix is a separate
# gate (acceptance.bash / verify.bash), run post-repair.
#
# Run this in YOUR OWN interactive session on the HOST (NOT via Ansible/sudo -u):
# the store's usability depends on your live user session, so probing it here
# gives the true state an `ansible become_user` probe cannot.
#
# It changes NOTHING — no prune, no reset, no removal. Safe to re-run and safe
# with live CCY sessions. Its whole job is to print + log a report, so its
# stdout IS the payload (CLAUDE/StderrHygiene.md exception for report commands).
#
#   CLAUDE/Plan/00062-disk-reclaim-tui/triage.bash
#
# Pattern: CLAUDE/PlanWorkflow.md → "Plan-Local Scripts & Artifacts";
# mechanics: CLAUDE/PlanScriptStandards.md.
#
# Its whole stdout IS the report, and `plan_start_log auto` (R4) tees that to a
# per-run directory under untracked/plan-runs/ inside the repo tree. That tree is
# bind-mounted into the CCY container, so the agent assisting on this plan reads
# the log directly at the same repo-relative path — no copy-paste of terminal
# output required. It is per-run, so re-running never clobbers the previous run's
# evidence, and it is UNSCRUBBED: read it in place, never commit it.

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

STORAGE="$HOME/.local/share/containers/storage"
TEMPDIRS="$STORAGE/overlay/tempdirs"

PLAN_USAGE="usage: triage.bash [-h|--help]"
plan_mode gather
plan_parse_common_flags "$@"

plan_start_log auto

# Combined-output capture without hiding errors: prints the command's rc and its
# stdout+stderr. A non-zero rc is DATA here, not a failure — so we branch on it,
# never abort.
probe() {
    local label="$1"; shift
    local out rc
    if out="$("$@" 2>&1)"; then rc=0; else rc=$?; fi
    printf '### %s  (rc=%d)\n%s\n\n' "$label" "$rc" "${out:-(no output)}"
    return 0
}

echo "════════════════════════════════════════════════════════════"
echo " Plan 00062 — rootless podman store triage"
echo " repo: $PLAN_REPO_ROOT"
echo " user: $(id -un) (uid $(id -u))   host: $(uname -n)"
echo "════════════════════════════════════════════════════════════"
echo

probe "disk usage of the containers storage filesystem" df -h "$STORAGE"

echo "### stale temp dirs under overlay/tempdirs"
if [ -d "$TEMPDIRS" ]; then
    # Count top-level entries with a glob (no external command → set -e safe).
    shopt -s nullglob dotglob
    _tempentries=("$TEMPDIRS"/*)
    shopt -u nullglob dotglob
    echo "present — ${#_tempentries[@]} top-level entr(y/ies) at $TEMPDIRS"
else
    echo "absent — no overlay/tempdirs directory (already cleared, or never wedged)"
fi
echo

# The critical probe: does the store load in THIS session? Capture the output
# into a var too, so the incomplete-layer ownership check below can reuse it.
DF_OUT=""; DF_RC=0
if DF_OUT="$(podman system df 2>&1)"; then DF_RC=0; else DF_RC=$?; fi
printf '### podman system df  (rc=%d)\n%s\n\n' "$DF_RC" "${DF_OUT:-(no output)}"

probe "podman info" podman info
probe "podman images" podman images
probe "podman ps (running containers)" podman ps

# Cause-finding for the "permission denied" wedge: it happens when stored layer
# files are owned by UIDs OUTSIDE the user's current /etc/subuid map. Dump the
# map and the ACTUAL owning UIDs of any incomplete layer podman named, so the
# two can be compared (in-range vs out-of-range) instead of guessed.
_me="$(id -un)"
probe "/etc/subuid entry for $_me (start:count the map covers)" grep -E "^${_me}:" /etc/subuid
probe "/etc/subgid entry for $_me" grep -E "^${_me}:" /etc/subgid

echo "### ownership of incomplete overlay layers named by podman"
mapfile -t _incomplete < <(printf '%s\n' "$DF_OUT" | grep -oE '[0-9a-f]{64}' | sort -u)
if [ "${#_incomplete[@]}" -eq 0 ]; then
    echo "(podman named no incomplete layer in its df output)"
else
    for _id in "${_incomplete[@]}"; do
        echo "-- layer $_id"
        # ls -n prints NUMERIC owner/group UIDs; compare to the subuid map above.
        probe "  layer dir" ls -land "$STORAGE/overlay/$_id"
        probe "  layer diff top-level" ls -lan "$STORAGE/overlay/$_id/diff"
    done
fi
echo

# Blast radius: bucket every overlay layer dir by owning UID. UIDs inside the
# subuid map above (e.g. 524288..) are current; UIDs from an OLD mapping
# (e.g. 100000..) are orphaned and only real root can remove them. Only the
# top-level dir is stat'd (no descent), so no permission-denied noise.
echo "### overlay layer-dir ownership (owner UID → count of layer dirs)"
echo "    compare to the /etc/subuid map above: in-range = current, others = orphaned"
_ovl="$STORAGE/overlay"
if [ -d "$_ovl" ]; then
    if _owners="$(find "$_ovl" -mindepth 1 -maxdepth 1 -type d -printf '%U\n' | sort -n | uniq -c)"; then
        printf '%s\n' "$_owners"
    else
        echo "(enumeration failed — see find errors above)"
    fi
else
    echo "(no overlay directory)"
fi
echo

# Identify the orphans by id: layer dirs NOT owned by the host user (uid 1000)
# are the out-of-map ones. List id, owner UID, mtime, and whether a completion
# marker / diff exists — so each can be classified (incomplete vs complete)
# WITHOUT descending into sub-UID-owned content.
echo "### orphaned layer dirs (owner UID or GID != host user $(id -u):$(id -g)) — id · owner · mtime · has-diff"
if [ -d "$_ovl" ]; then
    if _orphans="$(find "$_ovl" -mindepth 1 -maxdepth 1 -type d \( ! -uid "$(id -u)" -o ! -gid "$(id -g)" \) \
                    -printf '%f  uid=%U gid=%G  %TY-%Tm-%Td\n' | sort)"; then
        if [ -n "$_orphans" ]; then
            printf '%s\n' "$_orphans"
        else
            echo "(none — every layer dir is owned by the host user)"
        fi
    else
        echo "(enumeration failed — see find errors above)"
    fi
fi
echo

# Out-of-map VOLUMES: `podman system df` walks each volume's _data to size it and
# aborts on a volume owned by an out-of-map sub-UID (open _data: permission
# denied) — even when the store itself loads fine (podman info/images/run are
# unaffected). Bucket volume _data dirs by owner UID, then list any not owned by
# the host user. These hold REAL data and are NOT deleted by the repair play;
# reconciling them is a deliberate subuid migration (Plan 00062 Task 4.8).
echo "### volume _data ownership (owner UID → count) — out-of-map volumes break 'podman system df'"
echo "    compare to the /etc/subuid map above: in-range = current, others = orphaned"
_vol="$STORAGE/volumes"
if [ -d "$_vol" ]; then
    if _vowners="$(find "$_vol" -mindepth 2 -maxdepth 2 -name _data -printf '%U\n' | sort -n | uniq -c)"; then
        printf '%s\n' "${_vowners:-(no volume _data dirs found)}"
    else
        echo "(enumeration failed — see find errors above)"
    fi
else
    echo "(no volumes directory)"
fi
echo

echo "### out-of-map volumes (owner UID or GID != host user $(id -u):$(id -g)) — volume-dir · owner · mtime"
if [ -d "$_vol" ]; then
    if _vorphans="$(find "$_vol" -mindepth 2 -maxdepth 2 -name _data \( ! -uid "$(id -u)" -o ! -gid "$(id -g)" \) \
                    -printf '%h  uid=%U gid=%G  %TY-%Tm-%Td\n' | sort)"; then
        if [ -n "$_vorphans" ]; then
            printf '%s\n' "$_vorphans"
        else
            echo "(none — every volume _data is owned by the host user)"
        fi
    else
        echo "(enumeration failed — see find errors above)"
    fi
fi
echo

echo "════════════════════════════════════════════════════════════"
echo " Facts captured"
echo "════════════════════════════════════════════════════════════"
echo " podman system df exit code: $DF_RC   (0 = the store loaded)"
echo " overlay/tempdirs: $([ -d "$TEMPDIRS" ] && echo present || echo absent)"
echo
echo " This whole report is the run log; its path is printed as this run ends."
echo " It sits under untracked/plan-runs/ inside the repo, so the agent reads it"
echo " directly at the same repo-relative path — no need to copy-paste anything."
