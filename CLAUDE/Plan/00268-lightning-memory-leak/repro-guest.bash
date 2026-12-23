#!/usr/bin/env bash
# repro-guest.bash — Task 2.2's half that runs INSIDE the reproduction's lab guest (a vmtest
# member of the server-fast base), as its cloud user. repro.bash copies it, the teamchat-loadgen
# binary and the Tuwunel pin into ~/repro and runs one verb at a time over `vmtest member-ssh`.
# Never run it on a real machine: it installs packages and starts a homeserver.
#
#   provision  dnf installs Flatpak, Xvfb, x11vnc, openbox, gnome-keyring and zstd; lingering on,
#              so the user units below outlive the ssh session.
#   server     the pinned Tuwunel (files/usr/local/share/teamchat/tuwunel.pin, its sha256
#              checked) on 127.0.0.1:8008 as server name repro.test, the user unit repro-tuwunel;
#              then, once, `teamchat-loadgen setup` (4 agents and a human) into ~/repro/team.
#   lightning  Lightning from Flathub (user installation), its own instance folders under
#              ~/.var/app/<id>/repro with the homeserver preset, and the user units
#              repro-xvfb (:1), repro-wm (openbox), repro-keyring (Secret Service, an empty
#              keyring password), repro-vnc (x11vnc on the guest's loopback 5901, no password:
#              reached only through the lab's SSH key) and repro-lightning (with the diagnostics
#              traces and log file of agent-bus-lightning L16).
#   signed-in  exit 0 when Lightning holds the team human's account (the folder it makes at
#              sign-in, as agent-bus-lightning L15 reads it), 1 when not.
#   sample     refuses unless signed in; starts the user unit repro-sampler:
#              `teamchat-loadgen sample` into ~/repro/evidence/samples/<UTC stamp>.csv every
#              30 s, its event counts from ~/repro/tally.json (a run's --tally-file, Task 2.3).
#   status     each unit's state, the sign-in, the samples files and their row counts.
#   evidence   gathers Lightning's diagnostic log and the units' journals beside the samples in
#              ~/repro/evidence and prints each file's name under it (never the team file: it
#              holds the accounts' tokens); repro.bash fetch copies them out one by one.
#
# Every verb is safe to repeat: what is in place is kept, a unit already running is left.
# Diagnostics go to stderr; `status` and `evidence` print their answer on stdout.
set -euo pipefail

readonly R="${HOME}/repro"
readonly APP="org.lightning_matrix.Lightning"
readonly INST="${HOME}/.var/app/${APP}/repro"
readonly PORT=8008
readonly SERVER_NAME="repro.test"
readonly BASE_URL="http://127.0.0.1:${PORT}"
readonly AGENTS=4
readonly UNITS=(repro-tuwunel repro-xvfb repro-wm repro-keyring repro-vnc repro-lightning repro-sampler)

say() { printf 'repro-guest: %s\n' "$*" >&2; }
die() {
    say "FAILED: $*"
    exit 1
}

# start_unit <unit> <command...> — the command as a transient user unit, unless the unit runs;
# a unit left failed by an earlier start is reset first, so its name can be used again.
start_unit() {
    local unit="$1" state
    shift
    state="$(systemctl --user show -P ActiveState "${unit}.service")"
    case "${state}" in
        active | activating)
            say "${unit} already runs"
            return 0
            ;;
        failed) systemctl --user reset-failed "${unit}.service" ;;
    esac
    systemd-run --user --quiet --unit="${unit}" --collect "$@"
    say "${unit} started"
}

# wait_for <seconds> <what> <command...> — until the command passes, at most <seconds>. A
# try's stderr is kept, not printed: an early miss is expected, and only the last one's is
# shown, when the wait gives up.
wait_for() {
    local limit="$1" what="$2" tries=0 err="${R}/wait_for.err"
    shift 2
    until "$@" 2> "${err}"; do
        tries=$((tries + 1))
        if [[ "${tries}" -ge "${limit}" ]]; then
            cat "${err}" >&2
            die "${what} not within ${limit} s"
        fi
        sleep 1
    done
}

provision() {
    sudo -n dnf install -y --setopt=install_weak_deps=False \
        flatpak xorg-x11-server-Xvfb x11vnc openbox gnome-keyring dbus-broker zstd jq curl >&2
    sudo -n loginctl enable-linger "${USER}"
    say "packages in place, lingering on for ${USER}"
}

tuwunel_binary() {
    local version="$1" arch asset sum url
    arch="$(uname -m)"
    case "${arch}" in
        x86_64) asset="x86_64-v1" ;;
        aarch64) asset="aarch64-v8" ;;
        *) die "no Tuwunel release asset for ${arch} (vars/teamchat-arch.yml)" ;;
    esac
    sum="$(awk -F': *' -v k="tuwunel_sha256_${arch}" '$1 == k {print $2}' "${R}/tuwunel.pin")"
    [[ "${sum}" =~ ^[0-9a-f]{64}$ ]] || die "the Tuwunel pin has no sha256 for ${arch}"
    url="https://github.com/matrix-construct/tuwunel/releases/download/${version}/${version}-release-all-${asset}-linux-gnu-tuwunel.zst"
    curl -fsSL --retry 3 -o "${R}/tuwunel.zst" "${url}"
    printf '%s  %s\n' "${sum}" "${R}/tuwunel.zst" | sha256sum -c --quiet - || die "the Tuwunel download does not match its pinned sha256"
    zstd -q -d -f -o "${R}/tuwunel-${version}.part" "${R}/tuwunel.zst"
    chmod 0755 "${R}/tuwunel-${version}.part"
    mv -f "${R}/tuwunel-${version}.part" "${R}/tuwunel-${version}"
    rm -f "${R}/tuwunel.zst"
}

server() {
    local version
    version="$(awk -F': *' '$1 == "tuwunel_version" {print $2}' "${R}/tuwunel.pin")"
    [[ "${version}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "the Tuwunel pin has no version"
    [[ -x "${R}/tuwunel-${version}" ]] || tuwunel_binary "${version}"
    if [[ ! -s "${R}/registration-key" ]]; then
        (umask 077 && od -An -tx1 -N32 /dev/urandom | tr -d ' \n' > "${R}/registration-key")
    fi
    mkdir -p "${R}/tuwunel-db"
    (umask 077 && cat > "${R}/tuwunel.toml" <<EOF
server_name = "${SERVER_NAME}"
address = ["127.0.0.1"]
port = ${PORT}
database_path = "${R}/tuwunel-db"
allow_registration = false
allow_guest_registration = false
registration_shared_secret_file = "${R}/registration-key"
grant_admin_to_first_user = false
allow_federation = false
allow_encryption = false
allow_room_creation = true
auto_accept_invites = false
default_room_version = "12"
max_request_size = 10000000
log = "warn"
EOF
    )
    start_unit repro-tuwunel --setenv=TUWUNEL_CONFIG="${R}/tuwunel.toml" "${R}/tuwunel-${version}"
    wait_for 120 "Tuwunel answering on ${BASE_URL} (journalctl --user -u repro-tuwunel)" \
        curl -fsS -o /dev/null "${BASE_URL}/_matrix/client/versions"
    if [[ -f "${R}/team/team.json" ]]; then
        say "the test team is already set up (${R}/team/team.json)"
        return 0
    fi
    "${R}/teamchat-loadgen" setup --homeserver "${BASE_URL}" --server-name "${SERVER_NAME}" \
        --registration-key-file "${R}/registration-key" --agents "${AGENTS}" --dir "${R}/team" > /dev/null
}

lightning() {
    flatpak remote-add --user --if-not-exists flathub https://dl.flathub.org/repo/flathub.flatpakrepo >&2
    flatpak install --user -y --noninteractive flathub "${APP}" >&2
    flatpak info --user "${APP}" >&2
    mkdir -p "${INST}/data" "${INST}/config/MatrixClient" "${INST}/cache"
    chmod 0700 "${INST}"
    local settings="${INST}/config/MatrixClient/matrix-client.conf"
    if [[ ! -e "${settings}" ]]; then
        (umask 077 && printf '[homeserver]\nurl=%s\n' "${BASE_URL}" > "${settings}")
    fi
    start_unit repro-xvfb Xvfb :1 -screen 0 1600x1000x24 -nolisten tcp
    wait_for 30 "the display :1 (journalctl --user -u repro-xvfb)" test -S /tmp/.X11-unix/X1
    start_unit repro-wm --setenv=DISPLAY=:1 openbox
    start_unit repro-keyring --setenv=DISPLAY=:1 gnome-keyring-daemon --foreground --replace --unlock --components=secrets
    start_unit repro-vnc x11vnc -display :1 -localhost -rfbport 5901 -forever -shared -nopw -quiet
    start_unit repro-lightning --setenv=DISPLAY=:1 flatpak run --command=env "${APP}" \
        "XDG_DATA_HOME=${INST}/data" "XDG_CONFIG_HOME=${INST}/config" "XDG_CACHE_HOME=${INST}/cache" \
        LIGHTNING_SCROLL_MEMORY_TRACE=1 LIGHTNING_SYNC_TRACE=100 \
        lightning-matrix --log-file "${INST}/cache/lightning-diagnostic.log"
}

# account_dir — the folder Lightning makes for the human at sign-in (agent-bus-lightning L15).
account_dir() {
    local user
    user="$(jq -er '.human.user_id' "${R}/team/team.json")"
    user="${user#@}"
    printf '%s/data/MatrixClient/matrix-client/%s\n' "${INST}" "${user//:/_}"
}

signed_in() {
    local dir
    [[ -f "${R}/team/team.json" ]] || return 1
    dir="$(account_dir)"
    [[ -d "${dir}" ]]
}

# evidence — gathers the evidence in ~/repro/evidence (the samples are written there) and prints
# each file's name under it, one a line: Lightning's diagnostic log and each unit's journal. The
# team file, which holds the accounts' tokens and the password, is never in it.
evidence() {
    local unit
    mkdir -p "${R}/evidence/samples"
    for unit in "${UNITS[@]}"; do
        journalctl --user --no-pager -u "${unit}.service" > "${R}/evidence/${unit}.txt"
    done
    if [[ -f "${INST}/cache/lightning-diagnostic.log" ]]; then
        cat "${INST}/cache/lightning-diagnostic.log" > "${R}/evidence/lightning-diagnostic.txt"
    fi
    find "${R}/evidence" -type f -printf '%P\n'
}

sample() {
    signed_in || die "Lightning is not signed in as the team's human yet: sign in over VNC first (repro.bash prints how)"
    mkdir -p "${R}/evidence/samples"
    start_unit repro-sampler "${R}/teamchat-loadgen" sample \
        --out "${R}/evidence/samples/$(date -u +%Y%m%dT%H%M%SZ).csv" --tally "${R}/tally.json"
}

status() {
    local unit file rows
    for unit in "${UNITS[@]}"; do
        printf '%-16s %s\n' "${unit}" "$(systemctl --user show -P ActiveState "${unit}.service")"
    done
    if signed_in; then
        printf 'signed in        yes\n'
    else
        printf 'signed in        no\n'
    fi
    for file in "${R}"/evidence/samples/*.csv; do
        [[ -e "${file}" ]] || continue
        rows="$(wc -l < "${file}")"
        printf 'samples          %s (%d rows)\n' "${file}" "$((rows - 1))"
    done
}

case "${1:-}" in
    provision) provision ;;
    server) server ;;
    lightning) lightning ;;
    signed-in) signed_in ;;
    sample) sample ;;
    status) status ;;
    evidence) evidence ;;
    *)
        say "usage: repro-guest.bash provision|server|lightning|signed-in|sample|status|evidence"
        exit 64
        ;;
esac
