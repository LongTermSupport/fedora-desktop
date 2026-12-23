# shellcheck shell=bash
# _repro.inc.bash — the legs of repro.bash (Plan 00268 Task 2.2), in their own file for the
# reason PlanScriptStandards.md gives: a leg passed to plan_deploy_leg by name reads as never
# called. Sourced after the plan library's plan_init, never executed: no shell options, no
# `exit`; every function returns non-zero on its first failure. Reads PLAN_REPO_ROOT,
# PLAN_SCRIPT_DIR and PLAN_RUN_DIR.

#: The VM lab's CLI and the member's folder, as play-vm-test-lab.yml deploys them.
readonly VMTEST="${HOME}/.local/bin/vmtest"
readonly MEMBER="lightning-repro"
readonly BASE="server-fast"
readonly MEMBER_DIR="${HOME}/.local/share/vmtest/members/${MEMBER}"
readonly PIN="${PLAN_REPO_ROOT}/files/usr/local/share/teamchat/tuwunel.pin"
readonly LAB_PLAY="playbooks/imports/optional/common/play-vm-test-lab.yml"

# guest <words...> — the words as one command line in the guest, as its cloud user.
guest() {
    "${VMTEST}" member-ssh "${MEMBER}" "$@"
}

# guest_verb <verb> — repro-guest.bash's verb in the guest. A Flathub install can pass the
# member-ssh default bound, so this one allows two hours.
guest_verb() {
    VMTEST_MEMBER_SSH_TIMEOUT=7200 guest bash repro/repro-guest.bash "$1"
}

check_lab() {
    if [[ ! -x "${VMTEST}" ]]; then
        printf '[FAIL] no %s: run %s on this host first\n' "${VMTEST}" "${LAB_PLAY}" >&2
        return 1
    fi
    if ! command -v go > /dev/null; then
        printf '[FAIL] go is not installed: run playbooks/imports/play-golang.yml\n' >&2
        return 1
    fi
}

member_up() {
    if [[ -d "${MEMBER_DIR}" ]]; then
        printf '==> the member %s is up already (%s)\n' "${MEMBER}" "${MEMBER_DIR}"
        return 0
    fi
    "${VMTEST}" member-up "${MEMBER}" "${BASE}"
}

build_loadgen() {
    CGO_ENABLED=0 GOFLAGS=-mod=vendor GOTOOLCHAIN=local \
        go build -C "${PLAN_REPO_ROOT}/src-go" -trimpath -buildvcs=false \
        -o "${PLAN_RUN_DIR}/teamchat-loadgen" ./cmd/teamchat-loadgen
}

# copy_in <local file> <name in ~/repro> <mode> — written to a temporary mktemp creates
# exclusively beside it, then renamed into place.
copy_in() {
    guest "mkdir -p repro && t=\$(mktemp repro/.$2.XXXXXX) && cat > \"\$t\" && chmod $3 \"\$t\" && mv -f \"\$t\" repro/$2" < "$1"
}

copy_all() {
    copy_in "${PLAN_RUN_DIR}/teamchat-loadgen" teamchat-loadgen 0755
    copy_in "${PLAN_SCRIPT_DIR}/repro-guest.bash" repro-guest.bash 0644
    copy_in "${PIN}" tuwunel.pin 0644
}

# sign_in_note — the human's account into sign-in.txt (0600), and the steps on the screen.
sign_in_note() {
    local address port key user note="${PLAN_RUN_DIR}/sign-in.txt"
    address="$("${VMTEST}" member-address "${MEMBER}")"
    if [[ ! "${address}" =~ port=([0-9]+)\ user=([a-z_][a-z0-9_-]*)\ key=([^ ]+) ]]; then
        printf '[FAIL] vmtest member-address said nothing this script can read: %s\n' "${address}" >&2
        return 1
    fi
    port="${BASH_REMATCH[1]}"
    user="${BASH_REMATCH[2]}"
    key="${BASH_REMATCH[3]}"
    (umask 077 && guest "jq -er '\"user: \" + .human.user_id + \"\npassword: \" + .human_password' repro/team/team.json" > "${note}")
    printf '%s\n' \
        "==> Lightning runs in the guest and waits for its one sign-in (a human login):" \
        "    1. ssh -N -i ${key} -p ${port} -o IdentitiesOnly=yes -L 5901:127.0.0.1:5901 ${user}@127.0.0.1" \
        "    2. a VNC viewer to localhost:5901 (no password; the tunnel is the lab key)" \
        "    3. sign in with the user ID and password in ${note}" \
        "       (the homeserver http://127.0.0.1:8008 is preset); if a keyring prompt shows, leave its password empty" \
        "    4. then: ./CLAUDE/Plan/00268-lightning-memory-leak/repro.bash sample"
}

# fetch — each evidence file the guest names, copied into this run's log folder. A name is
# only plain path words under evidence/, never one that climbs out of it. Each guest call
# reads /dev/null: ssh reads its stdin, which here is the list of names, and would take all
# but the first (rule loop-stdin-swallowed-by-ssh).
fetch() {
    local name names
    names="$(guest_verb evidence)"
    mkdir -p "${PLAN_RUN_DIR}/evidence/samples"
    while IFS= read -r name; do
        if [[ ! "${name}" =~ ^[A-Za-z0-9_][A-Za-z0-9._-]*(/[A-Za-z0-9_][A-Za-z0-9._-]*)?$ ]]; then
            printf '[FAIL] the guest named an evidence file this script will not write: %q\n' "${name}" >&2
            return 1
        fi
        guest "cat repro/evidence/${name}" < /dev/null > "${PLAN_RUN_DIR}/evidence/${name}"
    done <<< "${names}"
    printf '==> the evidence is in %s/evidence\n' "${PLAN_RUN_DIR}"
}
