#!/usr/bin/env bash
# acceptance-43.bash — Plan 00270 Task 4.3's acceptance on one host: ccy is installed from the
# release files/usr/local/share/ccy/ccy-release.pin names, not from this checkout's trees, and it
# works. Its PASS on one x86_64 host and one aarch64 host is what lets the ccy trees
# (files/var/local/claude-yolo and the rest) be deleted from this repository.
#
# READ-ONLY: it changes nothing on the host (restore --check may refresh ccy's own token-usage
# cache, as any ccy read of the tokens does). No prompt, no sudo. Run on the HOST as the desktop
# user (root is refused), after play-claude-yolo.yml has installed the pinned release.
#
# Checked, against the pin in THIS checkout (whatever version it names when it runs):
#   1. every <command>-linux-<goarch> asset of this host's architecture: the installed file (at
#      the path and under the name the plays give it, ccy_lib_commands applied) has the pinned
#      sha256. A command that is not installed is NOT-CHECKED only where the play that installs it
#      says so: an optional play (podfreeze, lxcfreeze), or one whose scope is the other profile
#      (ccc on a server); any other missing command is a FAIL. The profile is read from
#      `systemctl get-default`, so a host built with -e provisioning_profile= against its own
#      default target is judged by the target, not by that setting;
#      qa-lxc-attach-streams and qa-nokill-containerwatch are NOT-CHECKED always (a QA gate
#      fetches each, no play installs it).
#   2. the release tarball in the play's download cache has the pinned sha256, and the bash
#      launcher, every ccy_libs file and the cc files installed are byte for byte the tarball's;
#      the launcher's CCY_VERSION is the pin's version without the v.
#   3. none of the installed files is a symlink, or lies in this checkout or in the ccy trees of
#      any fedora-desktop checkout (files/var/local/claude-yolo, src-go, ...).
#   4. the verbs answer, each exit code checked and its output on stderr: --version (the release
#      tag) and -v (the front's answer, after it reads the bash launcher), ccy-sessions --list, ccy-sessions
#      restore --check (every record the next boot restores, a --supervise record whose checkout
#      ships no supervisor among them), ccy-teams --list, _ccy-network-policy --help, the front's
#      --network-policy-file (the policy's one read-only question), and the image's ccy-version
#      label (the image carries the session start and the supervisor wrap).
# NOT checked here (a NOT-CHECKED line each, never a PASS):
#   - restore across a reboot: a no-prompt run cannot reboot. A separate owner step: reboot,
#     then ccy-sessions verify-restore --wait 600.
#   - the network policy on a live container: _ccy-network-policy has only launch and refresh,
#     which change state; there is no read-only verb.
#   - the supervisor inside a running session: it runs in the session's container, and the
#     release offers no host-side status verb for it.
#
# stdout carries only PASS, FAIL and NOT-CHECKED lines, then exactly one of
#   acceptance-43 PASS <arch> ccy <version>
#   acceptance-43 FAIL <arch>: <n> check(s) failed        (exit 1)
# Exit 2 (COULD NOT ESTABLISH): the pin is missing or unreadable, the architecture is not one the
# release is built for, or a tool the checks need is missing.
# Usage: ./CLAUDE/Plan/00270-go-repo-split/acceptance-43.bash [-h|--help]
set -euo pipefail
scriptDir="$(dirname "$(realpath "${BASH_SOURCE[0]}")")" # STANDARD-EXCEPTION(R1): the hooks' secret guard refuses a script holding R1's computed cd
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
# shellcheck source-path=SCRIPTDIR
# shellcheck source=_acceptance-43.inc.bash
source "${PLAN_SCRIPT_DIR}/_acceptance-43.inc.bash"

PLAN_USAGE="usage: acceptance-43.bash [-h|--help]  (read-only, no prompt: checks the installed ccy against the pinned release)"
case "${1:-}" in
  -h | --help) printf '%s\n' "${PLAN_USAGE}"; exit 0 ;;
  "") ;;
  *) printf '[FATAL] %s\n' "${PLAN_USAGE}" >&2; exit 1 ;;
esac
plan_require_host 'it checks the ccy installed on the host' >&2

fatal() { printf '[FATAL] %s\n' "$1" >&2; exit 2; }
[[ "${EUID}" -ne 0 ]] || fatal "run this as the desktop user, not root: ccy and its sessions are that user's"
for tool in sha256sum tar cmp realpath timeout getent podman systemctl; do
  command -v "${tool}" >/dev/null || fatal "${tool} is not installed; it is a base tool of the host the plays set up"
done

readonly pin="${PLAN_REPO_ROOT}/files/usr/local/share/ccy/ccy-release.pin"
[[ -f "${pin}" && -r "${pin}" ]] || fatal "the pin ${pin} is missing or unreadable"
arch="$(uname -m)"
goarch="$(a43_goarch "${arch}")" || exit 2
version="$(a43_pin_scalar "${pin}" ccy_version)" || exit 2
[[ "${version}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || fatal "the pin's ccy_version ${version} is not vX.Y.Z"
readonly plain="${version#v}"
libmap="$(a43_pin_entries "${pin}" ccy_lib_commands)" || exit 2
libs="$(a43_pin_entries "${pin}" ccy_libs)" || exit 2
assets="$(a43_arch_assets "${pin}" "${goarch}")" || exit 2
[[ -n "${assets}" ]] || fatal "the pin names no *-linux-${goarch} asset"
readonly tarballName="ccy-${plain}.tar.gz"
tarballSum="$(a43_pin_sum "${pin}" "${tarballName}")" || exit 2
login="$(id -un)"
home="$(getent passwd "${login}" | awk -F: '{print $6}')"
[[ -n "${home}" && -d "${home}" ]] || fatal "no home directory for ${login}"
defaultTarget="$(systemctl get-default)" || fatal "systemctl get-default failed, so desktop or server is not known"
profile="$(a43_profile "${defaultTarget}")"
readonly front=/var/local/claude-yolo/claude-yolo
printf '[INFO] checking ccy %s (%s) for %s against %s\n' "${version}" "${goarch}" "${login}" "${pin}" >&2

failed=0
pass() { printf 'PASS %s\n' "$1"; }
fail() { printf 'FAIL %s\n' "$1"; failed=$((failed + 1)); }
notChecked() { printf 'NOT-CHECKED %s\n' "$1"; }

# placed PATH: empty when PATH is a regular file, not a symlink, resolving to itself and outside
# every checkout's ccy trees; otherwise why not.
placed() {
  local path="$1" resolved
  [[ -e "${path}" || -L "${path}" ]] || { printf 'it is not installed'; return 0; }
  [[ ! -L "${path}" ]] || { printf 'it is a symlink to %s' "$(readlink "${path}")"; return 0; }
  [[ -f "${path}" ]] || { printf 'it is not a regular file'; return 0; }
  resolved="$(realpath "${path}")"
  [[ "${resolved}" == "${path}" ]] || { printf 'it resolves to %s, through a symlinked directory' "${resolved}"; return 0; }
  [[ -z "$(a43_in_checkout "${resolved}" "${PLAN_REPO_ROOT}")" ]] || printf 'it lies in a fedora-desktop checkout'
  return 0
}

# 1 and 3: the release's commands.
while read -r command sum; do
  if a43_qa_tool "${command}"; then
    notChecked "${command}: a QA tool, fetched and sha256-checked by its gate on each run; no play installs it"
    continue
  fi
  path="$(a43_install_path "${command}" "${home}" "${libmap}")" || { fail "${command}-linux-${goarch}: no known install path"; continue; }
  absent="$(a43_why_absent "${command}" "${profile}" "${PLAN_REPO_ROOT}")" || exit 2
  if [[ -n "${absent}" && ! -e "${path}" && ! -L "${path}" ]]; then
    notChecked "${command}: ${path} is not installed (${absent})"
    continue
  fi
  why="$(placed "${path}")"
  if [[ -n "${why}" ]]; then
    fail "${command}: ${path}: ${why}"
    continue
  fi
  actual="$(sha256sum "${path}")"
  actual="${actual%% *}"
  if [[ "${actual}" == "${sum}" ]]; then
    pass "${command}: ${path} is ${command}-linux-${goarch} of ${version}"
  else
    fail "${command}: ${path} has sha256 ${actual}, the pin's ${command}-linux-${goarch} is ${sum}"
  fi
done <<<"${assets}"

# 2 and 3: the files the play copies from the tarball, compared with the tarball itself.
readonly tarball="${home}/.cache/ccy-release/${version}/${tarballName}"
tarballOk=0
if [[ ! -f "${tarball}" ]]; then
  fail "the release tarball ${tarball} is not in the play's cache, so the launcher and libs cannot be compared with it"
else
  actual="$(sha256sum "${tarball}")"
  actual="${actual%% *}"
  if [[ "${actual}" == "${tarballSum}" ]]; then
    pass "${tarball} is ${tarballName} of ${version}"
    tarballOk=1
  else
    fail "${tarball} has sha256 ${actual}, the pin's ${tarballName} is ${tarballSum}"
  fi
fi
# The installed path and the tarball member it is copied from, one pair a line.
copies="$(
  printf '%s %s\n' /var/local/claude-yolo/claude-yolo.bash files/var/local/claude-yolo/claude-yolo
  while read -r lib; do
    printf '/var/local/claude-yolo/lib/%s files/var/local/claude-yolo/lib/%s\n' "${lib}" "${lib}"
  done <<<"${libs}"
  for file in cc cc-teams.bash cc-teams-settings.json; do
    printf '/var/local/claude-code/%s files/var/local/claude-code/%s\n' "${file}" "${file}"
  done
)"
# The tarball's member names, so a "./"-prefixed archive is read as well as a bare one.
members=""
((tarballOk == 0)) || members="$(tar -tzf "${tarball}")"
while read -r path member; do
  if grep -qxF "./${member}" <<<"${members}"; then
    member="./${member}"
  fi
  why="$(placed "${path}")"
  if [[ -n "${why}" ]]; then
    fail "${path}: ${why}"
  elif ((tarballOk == 0)); then
    fail "${path}: not compared, the tarball is not the pinned one"
  elif ! grep -qxF "${member}" <<<"${members}"; then
    fail "${path}: the tarball has no member ${member}"
  elif tar -xOzf "${tarball}" "${member}" | cmp - "${path}" >&2; then
    pass "${path} is ${member} of ${version}"
  else
    fail "${path} differs from ${member} of ${version}"
  fi
done <<<"${copies}"
launcherVersion="(unreadable)"
if [[ -r /var/local/claude-yolo/claude-yolo.bash ]]; then
  launcherVersion="$(awk -F'"' '/^CCY_VERSION=/ {print $2; exit}' /var/local/claude-yolo/claude-yolo.bash)"
fi
if [[ "${launcherVersion}" == "${plain}" ]]; then
  pass "the bash launcher's CCY_VERSION is ${plain}"
else
  fail "the bash launcher's CCY_VERSION is '${launcherVersion}', the pin's is ${plain}"
fi

# 4: the verbs, as this user, from this checkout. verb LABEL WANT COMMAND...: the exit code must
# be 0 and, when WANT is not empty, the first line of stdout WANT; the output goes to stderr.
verb() {
  local label="$1" want="$2" out rc=0
  shift 2
  printf '[INFO] running %s\n' "$*" >&2
  out="$(cd "${PLAN_REPO_ROOT}" && timeout 600 "$@")" || rc=$?
  printf '%s\n' "${out}" >&2
  if ((rc != 0)); then
    fail "${label}: exit ${rc} (its output is above on stderr)"
  elif [[ -n "${want}" && "${out%%$'\n'*}" != "${want}" ]]; then
    fail "${label}: printed '${out%%$'\n'*}', not '${want}'"
  else
    pass "${label}"
  fi
}
# A release answers --version with its tag before anything else runs (ccy's version package,
# cmd/claude-yolo/main.go); -v reaches the Go front, which reads the bash launcher beside it and
# prints "ccy version <version without v>". scripts/test-ccy-info-flags.bash pins both answers.
verb "ccy --version answers the release tag ${version}" "${version}" "${front}" --version
verb "ccy -v answers ${plain} (the Go front, with the bash launcher beside it)" "ccy version ${plain}" "${front}" -v
verb "ccy-sessions --list" "" "${home}/.local/bin/ccy-sessions" --list
verb "ccy-sessions restore --check (every record restorable, the supervisor among the checks)" "" \
  "${home}/.local/bin/ccy-sessions" restore --check
verb "ccy-teams --list" "" "${home}/.local/bin/ccy-teams" --list
policyCommand="$(a43_install_path ccy-network-policy "${home}" "${libmap}")"
verb "_ccy-network-policy --help (the policy command answers)" "" "${policyCommand}" --help
verb "ccy --network-policy-file (where this checkout's policy file is)" "" "${front}" --network-policy-file
# podman: the plays build the image with container_engine, whose default (and the only engine
# ccy runs on) is podman.
verb "the claude-yolo:latest image is ccy ${plain}'s (its ccy-version label)" "${plain}" \
  podman image inspect --format '{{ index .Labels "ccy-version" }}' claude-yolo:latest

notChecked "restore across a reboot: a separate owner step (reboot, then ccy-sessions verify-restore --wait 600)"
notChecked "the network policy on a live container: _ccy-network-policy has no read-only verb (launch and refresh change state)"
notChecked "the supervisor inside a running session: the release has no host-side status verb for it"

if ((failed > 0)); then
  printf 'acceptance-43 FAIL %s: %d check(s) failed\n' "${arch}" "${failed}"
  exit 1
fi
printf 'acceptance-43 PASS %s ccy %s\n' "${arch}" "${version}"
