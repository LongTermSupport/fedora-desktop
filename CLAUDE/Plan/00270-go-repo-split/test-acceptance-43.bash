#!/usr/bin/env bash
# test-acceptance-43.bash — the pure logic of acceptance-43.bash (_acceptance-43.inc.bash): the
# architecture mapping, the pin parsing and the asset-to-installed-path mapping. Touches nothing
# outside a temporary directory; runs anywhere.
#
# Usage: ./CLAUDE/Plan/00270-go-repo-split/test-acceptance-43.bash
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
# shellcheck source=_acceptance-43.inc.bash
source "${scriptDir}/_acceptance-43.inc.bash"

failures=0
check() {
  local what="$1" want="$2" got="$3"
  if [[ "${want}" == "${got}" ]]; then
    printf 'ok   %s\n' "${what}"
  else
    printf 'FAIL %s\n  want: %q\n  got:  %q\n' "${what}" "${want}" "${got}"
    failures=$((failures + 1))
  fi
}
# A refusal is a non-zero return; what the function said is shown when it wrongly accepts.
refuses() {
  local what="$1" said
  shift
  if said="$("$@" 2>&1)"; then
    printf 'FAIL %s: accepted, saying %q\n' "${what}" "${said}"
    failures=$((failures + 1))
  else
    printf 'ok   %s\n' "${what}"
  fi
}

tmp="$(mktemp -d)"
cleanup() { rm -rf -- "${tmp}"; }
trap cleanup EXIT

# The architecture mapping.
check "x86_64 is amd64" amd64 "$(a43_goarch x86_64)"
check "aarch64 is arm64" arm64 "$(a43_goarch aarch64)"
refuses "an unknown architecture is refused" a43_goarch riscv64
refuses "an empty architecture is refused" a43_goarch ""

# The pin parsing, on a pin in the documented shape.
pin="${tmp}/ccy-release.pin"
cat >"${pin}" <<'EOF'
# a comment naming ccy_version: v9.9.9 that must not be read
ccy_version: v1.2.3
ccy_image_go: "1.27.4"
ccy_sha256:
  foo-linux-amd64: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
  foo-linux-arm64: bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb
  ccy-1.2.3.tar.gz: cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc
ccy_lib_commands:
  ccy-network-policy: _ccy-network-policy
ccy_libs:
  - common.bash
  - ssh_agent_filter.py
EOF
check "the version is read" v1.2.3 "$(a43_pin_scalar "${pin}" ccy_version)"
check "a quoted scalar loses its quotes" 1.27.4 "$(a43_pin_scalar "${pin}" ccy_image_go)"
refuses "a missing scalar is refused" a43_pin_scalar "${pin}" ccy_source_commit
check "a map is read as key value lines" \
  "$(printf '%s\n' 'foo-linux-amd64 aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa' \
    'foo-linux-arm64 bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb' \
    'ccy-1.2.3.tar.gz cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc')" \
  "$(a43_pin_entries "${pin}" ccy_sha256)"
check "the lib command map is read" "ccy-network-policy _ccy-network-policy" "$(a43_pin_entries "${pin}" ccy_lib_commands)"
check "a list is read as items" "$(printf '%s\n' common.bash ssh_agent_filter.py)" "$(a43_pin_entries "${pin}" ccy_libs)"
refuses "a missing block is refused" a43_pin_entries "${pin}" ccy_nothing
check "the assets of one architecture" "foo bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" \
  "$(a43_arch_assets "${pin}" arm64)"
check "the tarball's sum" cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc \
  "$(a43_pin_sum "${pin}" ccy-1.2.3.tar.gz)"
refuses "an asset the pin does not name is refused" a43_pin_sum "${pin}" bar-linux-arm64

# The name mapping: where play-claude-yolo.yml and tasks/deploy-freeze.yml install each command.
libmap="$(printf '%s\n' 'ccy-network-policy _ccy-network-policy' 'ccy-token-usable _ccy-token-usable' 'ccy-ssh-alias _ccy-ssh-alias')"
home='/home/<user>'
check "the Go front" /var/local/claude-yolo/claude-yolo "$(a43_install_path claude-yolo "${home}" "${libmap}")"
check "a cc command" /var/local/claude-code/cc-token "$(a43_install_path cc-token "${home}" "${libmap}")"
check "a user command" ${home}/.local/bin/ccy-teams "$(a43_install_path ccy-teams "${home}" "${libmap}")"
check "a lib command takes its mapped name" ${home}/.local/bin/_ccy-network-policy \
  "$(a43_install_path ccy-network-policy "${home}" "${libmap}")"
check "the token failover takes the machine-only name" ${home}/.local/bin/_ccy-session-token-failover \
  "$(a43_install_path ccy-session-token-failover "${home}" "${libmap}")"
check "the ssh alias takes its mapped name" ${home}/.local/bin/_ccy-ssh-alias \
  "$(a43_install_path ccy-ssh-alias "${home}" "${libmap}")"
check "the screen watch takes the machine-only name" ${home}/.local/bin/_ccy-session-screen-watch \
  "$(a43_install_path ccy-session-screen-watch "${home}" "${libmap}")"
check "the usage snapshot takes the machine-only name" ${home}/.local/bin/_ccy-session-usage-snapshot \
  "$(a43_install_path ccy-session-usage-snapshot "${home}" "${libmap}")"
check "a freeze tool" ${home}/.local/bin/podfreeze "$(a43_install_path podfreeze "${home}" "${libmap}")"
check "ccc, which play-claude-code-consumer.yml installs" ${home}/.local/bin/ccc "$(a43_install_path ccc "${home}" "${libmap}")"
check "container-images, which play-podman.yml installs" ${home}/.local/bin/container-images \
  "$(a43_install_path container-images "${home}" "${libmap}")"
check "the play that installs container-images" playbooks/imports/play-podman.yml "$(a43_install_play container-images)"
refuses "a command with no known install path is refused" a43_install_path brand-new "${home}" "${libmap}"
refuses "a QA tool has no install path" a43_install_path qa-lxc-attach-streams "${home}" "${libmap}"
if a43_qa_tool qa-lxc-attach-streams; then check "the attach-streams gate is a QA tool" yes yes; else check "the attach-streams gate is a QA tool" yes no; fi
if a43_qa_tool qa-nokill-containerwatch; then check "the no-kill gate is a QA tool" yes yes; else check "the no-kill gate is a QA tool" yes no; fi
refuses "an unlisted qa- command is not a QA tool" a43_qa_tool qa-brand-new
refuses "ccy-teams is not a QA tool" a43_qa_tool ccy-teams
refuses "ccc is not a QA tool" a43_qa_tool ccc

# Which commands a host may lack, read from the play that installs each.
check "a graphical host is a desktop" desktop "$(a43_profile graphical.target)"
check "any other host is a server" server "$(a43_profile multi-user.target)"
# a43_profile repeats the plays' own rule, so a change of that rule fails here.
check "the plays decide the profile the same way" \
  "provisioning_profile: \"{{ 'desktop' if _systemd_default_target == 'graphical.target' else 'server' }}\"" \
  "$(grep -E '^provisioning_profile:' "${repoRoot}/environment/localhost/group_vars/desktop.yml")"
check "a server may lack ccc" \
  "play-claude-code-consumer.yml has scope gnome and installs nothing on a server host" \
  "$(a43_why_absent ccc server "${repoRoot}")"
check "a desktop must have ccc" "" "$(a43_why_absent ccc desktop "${repoRoot}")"
for profile in desktop server; do
  check "a ${profile} must have ccy-teams" "" "$(a43_why_absent ccy-teams "${profile}" "${repoRoot}")"
  check "a ${profile} may lack a freeze tool" \
    "its optional play play-lxcfreeze.yml has not run on this host" \
    "$(a43_why_absent lxcfreeze "${profile}" "${repoRoot}")"
done
refuses "an unknown profile is refused" a43_why_absent ccc laptop "${repoRoot}"
refuses "a play that cannot be read is refused" a43_why_absent ccc server "${tmp}"

# The checkout test: an installed path that resolves into a checkout's trees is refused.
check "an install path outside the checkout" "" "$(a43_in_checkout /var/local/claude-yolo/lib/common.bash ${home}/fedora-desktop)"
check "an install path inside the checkout" inside "$(a43_in_checkout ${home}/fedora-desktop/files/var/local/claude-yolo/lib/common.bash ${home}/fedora-desktop)"
check "a files/var/local tree of any checkout" inside "$(a43_in_checkout /srv/other/files/var/local/claude-yolo/claude-yolo ${home}/fedora-desktop)"
check "a src-go tree of any checkout" inside "$(a43_in_checkout /srv/other/src-go/cmd/ccy-teams/ccy-teams ${home}/fedora-desktop)"

# The real pin: both architectures carry assets, and every one has an install path, so a release
# that adds a command fails here until acceptance-43.bash knows where the play puts it.
realPin="${repoRoot}/files/usr/local/share/ccy/ccy-release.pin"
realMap="$(a43_pin_entries "${realPin}" ccy_lib_commands)"
for arch in amd64 arm64; do
  assets="$(a43_arch_assets "${realPin}" "${arch}")"
  [[ -n "${assets}" ]] || { printf 'FAIL the real pin has no %s asset\n' "${arch}"; failures=$((failures + 1)); }
  while read -r command sum; do
    [[ "${sum}" =~ ^[0-9a-f]{64}$ ]] || { printf 'FAIL %s-linux-%s: sha256 %q\n' "${command}" "${arch}" "${sum}"; failures=$((failures + 1)); }
    if a43_qa_tool "${command}"; then
      printf 'ok   the real pin: %s-linux-%s is a QA tool, fetched per run, never installed\n' "${command}" "${arch}"
    elif path="$(a43_install_path "${command}" "${home}" "${realMap}" 2>&1)"; then
      printf 'ok   the real pin: %s-linux-%s installs as %s\n' "${command}" "${arch}" "${path}"
      play="$(a43_install_play "${command}")"
      # The variable each install import is given, whole line: a comment or a task about the
      # command does not count.
      if grep -q -E "^        (ccy_command_name|freeze_tool): ${command}\$" "${repoRoot}/${play}"; then
        printf 'ok   the real pin: %s installs %s\n' "${play##*/}" "${command}"
      else
        printf 'FAIL the real pin: %s is said to install %s and has no install import for it\n' "${play}" "${command}"
        failures=$((failures + 1))
      fi
    else
      printf 'FAIL the real pin: %s-linux-%s has no install path: %s\n' "${command}" "${arch}" "${path}"
      failures=$((failures + 1))
    fi
  done <<<"${assets}"
done
[[ "$(a43_pin_scalar "${realPin}" ccy_version)" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] ||
  { printf 'FAIL the real pin has no vX.Y.Z ccy_version\n'; failures=$((failures + 1)); }

if ((failures > 0)); then
  printf '%d failure(s)\n' "${failures}"
  exit 1
fi
printf 'all passed\n'
