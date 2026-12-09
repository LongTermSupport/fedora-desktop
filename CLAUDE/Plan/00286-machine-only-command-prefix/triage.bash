#!/usr/bin/env bash
# triage.bash — Plan 00286 Task 3.2, the completeness proof of the machine-only command name
# gate. The gate reads the plays and the ccy Dockerfile; this lists what is really in the PATH
# directories, on the host and in a fresh container of the ccy image, and diffs it against
# src-go/command-classes.tsv (path_probe.py lists and compares; test_path_probe.py tests it).
#
# The report gives, for each side: the table rows found; any OLD (unprefixed) name of a renamed
# MACHINE command still on PATH with no forwarding-shim row (its window closed); the old names
# still in their window; what is on PATH, owned by no package and in no row; the rows absent.
#
# WHERE TO RUN: on the HOST, after the deploy, through meta-deploy.bash. Enforced by
# plan_require_host (R2). The image is the local claude-yolo:latest, never pulled: it is rebuilt
# at the first ccy launch after a container version bump, so launch ccy once before this run.
#
# EFFECT ON THE HOST: none. rpm -qf on the host's PATH files; one container of the image
# (--rm, --network=none, path_probe.py handed in on stdin) runs dpkg -S on its own.
#
# Usage: ./triage.bash [-h|--help]
#
# EXIT CODES: 0 every leg ran and no old name is on PATH past its window; 1 a leg failed: an
# old name past its window (the report's FINDING section names it) or a probe that could not
# run (its leg names itself); 64 usage error.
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
[[ -e "${repoRoot}/ansible.cfg" ]] || {
    printf '[FATAL] no ansible.cfg above %s\n' "${scriptDir}" >&2
    exit 1
}
# shellcheck source-path=SCRIPTDIR/..
# shellcheck source=_planlib.inc.bash
source "${repoRoot}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${BASH_SOURCE[0]}"

PLAN_USAGE="usage: triage.bash [-h|--help]

Lists the host's PATH directories and those of a fresh claude-yolo:latest container and diffs
them against src-go/command-classes.tsv. Host-only, read-only, safe to re-run. The report lands
in the run directory and is named on completion."

plan_mode gather
plan_parse_common_flags "$@"
if [[ "${#PLAN_REMAINING_ARGS[@]}" -gt 0 ]]; then
    printf '[FATAL] unknown argument(s): %s\n' "${PLAN_REMAINING_ARGS[*]}" >&2
    printf '%s\n' "${PLAN_USAGE}" >&2
    exit 64
fi

plan_require_host "it lists this host's PATH directories and runs this host's ccy image"
plan_start_log auto

REPORT="${PLAN_RUN_DIR}/plan-00286-triage-report.md"
readonly REPORT
PROBE="${PLAN_SCRIPT_DIR}/path_probe.py"
readonly PROBE
ENGINE="${CCY_CONTAINER_ENGINE:-podman}"
readonly ENGINE
{
    printf '# Plan 00286 — PATH triage report\n\n'
    printf 'Written by CLAUDE/Plan/00286-machine-only-command-prefix/triage.bash on the host.\n'
    printf 'Image: claude-yolo:latest through %s. Run directory: %s\n' "${ENGINE}" "${PLAN_RUN_DIR}"
} >"${REPORT}"

plan_gather_leg "host PATH directories, with rpm ownership" \
    python3 "${PROBE}" list --owner rpm --out "${PLAN_RUN_DIR}/host-path.tsv"
plan_gather_leg "host PATH against the class table" \
    python3 "${PROBE}" judge --side host --table "${PLAN_REPO_ROOT}/src-go/command-classes.tsv" \
    --listing "${PLAN_RUN_DIR}/host-path.tsv" --report "${REPORT}"
plan_gather_leg "image PATH directories, in a fresh container, with dpkg ownership" \
    python3 "${PROBE}" image --engine "${ENGINE}" --image claude-yolo:latest \
    --out "${PLAN_RUN_DIR}/image-path.tsv"
plan_gather_leg "image PATH against the class table" \
    python3 "${PROBE}" judge --side image --table "${PLAN_REPO_ROOT}/src-go/command-classes.tsv" \
    --listing "${PLAN_RUN_DIR}/image-path.tsv" --report "${REPORT}"

plan_finish
