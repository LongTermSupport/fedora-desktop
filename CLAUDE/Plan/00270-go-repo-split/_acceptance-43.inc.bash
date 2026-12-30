#!/usr/bin/env bash
# _acceptance-43.inc.bash — the pure logic of acceptance-43.bash, sourced by it and by
# test-acceptance-43.bash: the architecture mapping, the reading of
# files/usr/local/share/ccy/ccy-release.pin (its format is documented at its top), and where the
# plays install each release command. Nothing here reads the host or runs a command of ccy.
# Each function prints its answer on stdout and returns non-zero, naming why on stderr, when it
# has none.

# a43_goarch UNAME_M: the release's goarch for a uname -m, as vars/ccy-arch.yml maps it.
a43_goarch() {
  case "$1" in
    x86_64) printf 'amd64\n' ;;
    aarch64) printf 'arm64\n' ;;
    *)
      printf '[FATAL] the ccy release is built for x86_64 and aarch64, not for the architecture %q\n' "$1" >&2
      return 1
      ;;
  esac
}

# a43_pin_scalar PIN KEY: the value of a top-level `KEY: value` line, quotes removed.
a43_pin_scalar() {
  local value
  value="$(awk -v key="$2" '
    index($0, key ":") == 1 {
      v = substr($0, length(key) + 2)
      sub(/^[[:space:]]+/, "", v); sub(/[[:space:]]+#.*$/, "", v); sub(/[[:space:]]+$/, "", v)
      gsub(/"/, "", v)
      print v
      exit
    }' "$1")" || return 1
  if [[ -z "${value}" ]]; then
    printf '[FATAL] %s gives no %s\n' "$1" "$2" >&2
    return 1
  fi
  printf '%s\n' "${value}"
}

# a43_pin_entries PIN KEY: the block under a top-level `KEY:` line, one entry a line: a map's
# `  name: value` as `name value`, a list's `  - item` as `item`. An empty or missing block fails.
a43_pin_entries() {
  local entries
  entries="$(awk -v key="$2" '
    /^[^ #]/ { inblock = ($0 == key ":"); next }
    inblock && /^  - / { item = substr($0, 5); gsub(/"/, "", item); print item; next }
    inblock && /^  [^ #]/ {
      line = substr($0, 3)
      name = line; sub(/:.*$/, "", name)
      value = line; sub(/^[^:]*:[[:space:]]*/, "", value); gsub(/"/, "", value)
      print name " " value
    }' "$1")" || return 1
  if [[ -z "${entries}" ]]; then
    printf '[FATAL] %s has no %s block, or an empty one\n' "$1" "$2" >&2
    return 1
  fi
  printf '%s\n' "${entries}"
}

# a43_arch_assets PIN GOARCH: `command sha256` for every <command>-linux-GOARCH asset pinned.
a43_arch_assets() {
  local entries name sum suffix="-linux-$2"
  entries="$(a43_pin_entries "$1" ccy_sha256)" || return 1
  while read -r name sum; do
    [[ "${name}" == *"${suffix}" ]] && printf '%s %s\n' "${name%"${suffix}"}" "${sum}"
  done <<<"${entries}"
  return 0
}

# a43_pin_sum PIN ASSET: the sha256 the pin gives one asset.
a43_pin_sum() {
  local entries name sum
  entries="$(a43_pin_entries "$1" ccy_sha256)" || return 1
  while read -r name sum; do
    if [[ "${name}" == "$2" ]]; then
      printf '%s\n' "${sum}"
      return 0
    fi
  done <<<"${entries}"
  printf '[FATAL] %s pins no sha256 for %s\n' "$1" "$2" >&2
  return 1
}

# a43_install_path COMMAND HOME LIBMAP: where the plays install a release command.
# playbooks/imports/play-claude-yolo.yml puts the front in /var/local/claude-yolo, the cc
# commands in /var/local/claude-code and the user's commands in HOME/.local/bin;
# tasks/deploy-freeze.yml puts podfreeze and lxcfreeze in HOME/.local/bin, and
# playbooks/imports/play-claude-code-consumer.yml puts ccc there and
# playbooks/imports/play-podman.yml puts container-images there. LIBMAP is the pin's
# ccy_lib_commands as `release-name installed-name` lines: a command the libs call by another
# name is installed under that name. ccy-session-token-failover, ccy-session-screen-watch and
# ccy-session-usage-snapshot are each installed under their name with a leading underscore by the
# play itself (the libs do not call them). A command this does not know fails, so a release that
# adds one is never passed unchecked; a QA tool (a43_qa_tool) has no install path.
a43_install_path() {
  local command="$1" home="$2" libmap="$3" name release installed
  case "${command}" in
    claude-yolo) printf '/var/local/claude-yolo/claude-yolo\n' ;;
    cc-project-dir | cc-claude | cc-token) printf '/var/local/claude-code/%s\n' "${command}" ;;
    ccy-session-token-failover | ccy-session-screen-watch | ccy-session-usage-snapshot)
      printf '%s/.local/bin/_%s\n' "${home}" "${command}"
      ;;
    ccy-sessions | ccy-teams | ccy-token-usable | ccy-network-policy | ccy-ssh-alias | ccc | podfreeze | lxcfreeze | container-images)
      name="${command}"
      while read -r release installed; do
        [[ "${release}" == "${command}" ]] && name="${installed}"
      done <<<"${libmap}"
      printf '%s/.local/bin/%s\n' "${home}" "${name}"
      ;;
    *)
      printf '[FATAL] the pin names a command %s that acceptance-43 does not know the install path of: add it to a43_install_path from the play that installs it\n' "${command}" >&2
      return 1
      ;;
  esac
}

# a43_install_play COMMAND: the play that installs a release command, from the repository root.
a43_install_play() {
  case "$1" in
    ccc) printf 'playbooks/imports/play-claude-code-consumer.yml\n' ;;
    container-images) printf 'playbooks/imports/play-podman.yml\n' ;;
    podfreeze | lxcfreeze) printf 'playbooks/imports/optional/common/play-%s.yml\n' "$1" ;;
    *) printf 'playbooks/imports/play-claude-yolo.yml\n' ;;
  esac
}

# a43_profile TARGET: the provisioning_profile of a host whose `systemctl get-default` is TARGET,
# as environment/localhost/group_vars/desktop.yml decides it.
a43_profile() {
  if [[ "$1" == graphical.target ]]; then printf 'desktop\n'; else printf 'server\n'; fi
}

# a43_why_absent COMMAND PROFILE ROOT: why a host of PROFILE may rightly lack COMMAND, or nothing
# when it must have it. Read from the play that installs it, never from a list of commands: an
# optional play may not have run, and a play whose scope is the other profile ends without
# installing anything. A play that cannot be read, or states no known scope, is a failure.
a43_why_absent() {
  local play line scope
  play="$(a43_install_play "$1")"
  line="$(grep -m1 -E '^    scope: ' "$3/${play}")" || {
    printf '[FATAL] no scope could be read from %s, which installs %s\n' "${play}" "$1" >&2
    return 1
  }
  read -r _ scope _ <<<"${line}"
  case "${scope}:$2" in
    gnome:server | server:desktop)
      printf '%s has scope %s and installs nothing on a %s host\n' "${play##*/}" "${scope}" "$2"
      ;;
    general:desktop | general:server | gnome:desktop | server:server)
      [[ "${play}" != */optional/* ]] || printf 'its optional play %s has not run on this host\n' "${play##*/}"
      ;;
    *)
      printf '[FATAL] scope %s of %s or profile %s is not known\n' "${scope}" "${play}" "$2" >&2
      return 1
      ;;
  esac
}

# a43_qa_tool COMMAND: true for a release command no play installs, because a QA gate fetches it
# from the release and checks its sha256 on each run (scripts/qa-lxc-attach-streams.bash and
# scripts/qa-nokill-containerwatch.bash, through scripts/lib/ccy-test-release-pin.bash). A host has
# no installed copy of it to compare. By name, never by the qa- prefix: a new one is refused as a
# command with no known install path until it is listed here.
a43_qa_tool() {
  [[ "$1" == qa-lxc-attach-streams || "$1" == qa-nokill-containerwatch ]]
}

# a43_in_checkout PATH CHECKOUT: prints `inside` when a resolved installed path lies in CHECKOUT,
# or in the ccy trees of any fedora-desktop checkout (files/var/local/claude-yolo,
# files/var/local/claude-code, files/opt/claude-yolo, src-go); nothing otherwise.
a43_in_checkout() {
  case "$1" in
    "$2"/* | */files/var/local/claude-yolo/* | */files/var/local/claude-code/* | */files/opt/claude-yolo/* | */src-go/*)
      printf 'inside\n'
      ;;
  esac
  return 0
}
