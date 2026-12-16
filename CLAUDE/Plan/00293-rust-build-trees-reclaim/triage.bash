#!/usr/bin/env bash
set -euo pipefail

# triage.bash — FACT-FINDING for Plan 00293: how much disk the cargo build trees under the
# home directory take, and how much of it is stale (not built for 14 days).
#
# Read-only: it removes nothing. Run it as the desktop user on the machine with the
# worktrees, once before `reclaim` (menu item 11) and once after; the two totals go into
# PLAN.md. A build tree is what reclaim counts as one (SPEC-reclaim.md E31): a `target`
# directory holding cargo's CACHEDIR.TAG, with a Cargo.toml beside it; the same directories
# are skipped. Its stdout is the report (StderrHygiene.md exception for report commands),
# teed by plan_start_log to untracked/plan-runs/.
#
#   CLAUDE/Plan/00293-rust-build-trees-reclaim/triage.bash
#
# The script's directory comes from realpath, not the usual cd-and-pwd form: the hooks
# daemon's secret guard refuses to write that form (hooks-daemon issue 739).

scriptDir="$(dirname "$(realpath -- "${BASH_SOURCE[0]}")")"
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
plan_start_log auto

readonly signature='Signature: 8a477f597d28d172789f06886806bc55'
now="$(date +%s)"
total=0
stale=0
count=0
staleCount=0

echo "== cargo build trees under ${HOME} =="
while IFS= read -r -d '' tag; do
  target="$(dirname "${tag}")"
  [[ -f "$(dirname "${target}")/Cargo.toml" ]] || continue
  [[ "$(awk 'NR == 1' "${tag}")" == "${signature}" ]] || continue
  bytes="$(du -sxb -- "${target}" | cut -f1)"
  stamp="${target}/.rustc_info.json"
  [[ -f "${stamp}" ]] || stamp="${target}"
  days=$(( (now - $(stat -c %Y -- "${stamp}")) / 86400 ))
  mark=""
  if (( days >= 14 )); then
    mark=" (stale)"
    stale=$((stale + bytes))
    staleCount=$((staleCount + 1))
  fi
  total=$((total + bytes))
  count=$((count + 1))
  printf '%10s  built %dd ago  %s%s\n' "$(numfmt --to=iec --suffix=B "${bytes}")" "${days}" "${target}" "${mark}"
done < <(find "${HOME}" -xdev \( -name .git -o -name node_modules -o -path "${HOME}/.cache" \
  -o -path "${HOME}/.cargo" -o -path "${HOME}/.rustup" -o -path "${HOME}/.local" \) -prune \
  -o -path '*/target/CACHEDIR.TAG' -type f -print0)

echo
printf 'TOTAL %d tree(s), %s; STALE %d tree(s), %s\n' "${count}" "$(numfmt --to=iec --suffix=B "${total}")" \
  "${staleCount}" "$(numfmt --to=iec --suffix=B "${stale}")"
echo "== free space on the home filesystem =="
df -h --output=size,used,avail,pcent "${HOME}"
