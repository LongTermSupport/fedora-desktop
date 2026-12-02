# shellcheck shell=bash
#
# _owner-lightning-team-account.inc.bash — the leg logic of triage.bash and deploy.bash
# (Plan 00277). Sourced after _planlib.inc.bash and plan_init; sets no shell options and never
# exits. A leg runs under plan_*_leg's `if !`, where errexit is off, so every step carries its
# own `|| return 1`.
#
# The work is done by shellscripts/owner-lightning.bash in the team-admin checkout: another
# repository the owner keeps checked out on this machine. It installs Lightning for one bus
# team, makes it trust that team's CA, adds the team to this checkout's host_vars team lists
# (--add-entry) and prints the owner's sign-in steps, which it never runs. It is run from its own
# checkout, on the host, never in a container.
#
# The checkout is found as the one directory under this checkout's parent directory, one or two
# levels down (<parent>/*/ or <parent>/*/*/), that holds that script, unless host_vars names it
# with team_admin_checkout.

readonly oltTeam="fedora-desktop"
readonly oltScriptRel="shellscripts/owner-lightning.bash"
readonly oltOverrideVar="team_admin_checkout"
readonly oltWorkDir="${PLAN_REPO_ROOT}/untracked/owner-lightning-team-account"
readonly oltOverrideFile="${oltWorkDir}/team-admin-checkout"
# The team-admin checkout's bus-CA play; its first pass installs this team's CA on this machine.
readonly oltCaPlay="playbooks/home-server/guests/play-home-server-operator-bus-ca.yml"
# deploy.bash writes here the path of its last successful run's output, so triage.bash, which
# meta-deploy runs again after the deploy, can repeat the sign-in steps at the end.
readonly oltLastOutputRecord="${oltWorkDir}/last-deploy-output"
# The planlib state this script exports. The child sources its own planlib, which must start
# from its own flags, not from this run's.
readonly oltPlanlibEnv=(PLAN_MODE PLAN_CHECK PLAN_ASSUME_YES PLAN_SUDO_PRIMED PLAN_RUN_DIR
    PLAN_RUN_LOG PLAN_SCRIPT_DIR PLAN_REPO_ROOT PLANLIB_VERSION)

oltOverride=""
oltOverrideRead=0
oltCheckout=""

olt_say() {
    printf '%s\n' "$@"
}

olt_refuse() {
    printf '[FAIL] %s\n' "$@" >&2
}

# The value comes from host_vars through Ansible, which owns them: an ad-hoc copy writes the
# templated value to a file, so no output is parsed. The prefix keeps the content non-empty when
# the variable is unset.
olt_read_override() {
    local raw
    mkdir -p "${oltWorkDir}" || return 1
    rm -f "${oltOverrideFile}" || return 1
    plan_ansible_adhoc localhost -m ansible.builtin.copy \
        -a "content='checkout:{{ ${oltOverrideVar} | default(\"\") }}' dest=${oltOverrideFile} mode=0644" \
        || return 1
    raw="$(<"${oltOverrideFile}")" || return 1
    if [[ "${raw}" != checkout:* ]]; then
        olt_refuse "${oltOverrideFile} does not hold what the read wrote: '${raw}'"
        return 1
    fi
    oltOverride="${raw#checkout:}"
    oltOverrideRead=1
    if [[ -n "${oltOverride}" ]]; then
        olt_say "    ${oltOverrideVar} in host_vars: ${oltOverride}"
    else
        olt_say "    ${oltOverrideVar} is not set in host_vars: the checkout is looked for near this one"
    fi
}

# Sets oltCheckout, or refuses naming what to do. Never guesses between two candidates.
olt_find_checkout() {
    local parent candidate
    local found=()
    oltCheckout=""
    if [[ "${oltOverrideRead}" != "1" ]]; then
        olt_refuse "${oltOverrideVar} was not read from host_vars, so the checkout is not looked for (the leg above says why)"
        return 1
    fi
    if [[ -n "${oltOverride}" ]]; then
        if [[ "${oltOverride}" != /* ]] || [[ ! -f "${oltOverride}/${oltScriptRel}" ]]; then
            olt_refuse "${oltOverrideVar} in host_vars is '${oltOverride}', which is not an absolute path to a directory holding ${oltScriptRel}." \
                "Set it to the team-admin checkout's absolute path, or remove it to have the checkout found near this one."
            return 1
        fi
        oltCheckout="$(cd "${oltOverride}" && pwd -P)" || return 1
        olt_say "    the team-admin checkout, from ${oltOverrideVar}: ${oltCheckout}"
    else
        parent="$(dirname "${PLAN_REPO_ROOT}")"
        # One and two levels down; this checkout and anything inside it never count.
        for candidate in "${parent}"/*/ "${parent}"/*/*/; do
            candidate="${candidate%/}"
            if [[ "${candidate}" -ef "${PLAN_REPO_ROOT}" ]] || [[ "$(dirname "${candidate}")" -ef "${PLAN_REPO_ROOT}" ]]; then
                continue
            fi
            if [[ -f "${candidate}/${oltScriptRel}" ]]; then
                found+=("${candidate}")
            fi
        done
        if [[ "${#found[@]}" -eq 0 ]]; then
            olt_refuse "no directory in ${parent}/*/ or ${parent}/*/*/ holds ${oltScriptRel}." \
                "Check out the team-admin repository there, or set ${oltOverrideVar} in host_vars to its absolute path."
            return 1
        fi
        if [[ "${#found[@]}" -gt 1 ]]; then
            olt_refuse "${#found[@]} directories in ${parent}/*/ and ${parent}/*/*/ hold ${oltScriptRel}, and the run will not guess:" \
                "${found[@]/#/    }" \
                "Set ${oltOverrideVar} in host_vars to the absolute path of the one to use."
            return 1
        fi
        oltCheckout="$(cd "${found[0]}" && pwd -P)" || return 1
        olt_say "    the team-admin checkout, the one under ${parent} holding ${oltScriptRel}: ${oltCheckout}"
    fi
    if [[ ! -x "${oltCheckout}/${oltScriptRel}" ]]; then
        olt_refuse "${oltCheckout}/${oltScriptRel} is not executable; update that checkout so it is, then run again."
        oltCheckout=""
        return 1
    fi
}

# olt_run_owner_lightning <output file> <extra args...> — run the script from its checkout, its
# output shown live and kept in <output file>. Its exit status is the leg's.
olt_run_owner_lightning() {
    local output="$1"
    shift
    local args=(--team "${oltTeam}" --fedora-desktop "${PLAN_REPO_ROOT}" "$@")
    local unsetArgs=() name statuses
    if [[ -z "${oltCheckout}" ]]; then
        olt_refuse "the team-admin checkout was not found (the leg above says why), so ${oltScriptRel} is not run"
        return 1
    fi
    for name in "${oltPlanlibEnv[@]}"; do
        unsetArgs+=(-u "${name}")
    done
    olt_say "==> in ${oltCheckout}:" "    ./${oltScriptRel} ${args[*]}" ""
    (cd "${oltCheckout}" && exec env "${unsetArgs[@]}" "./${oltScriptRel}" "${args[@]}") 2>&1 | tee -- "${output}"
    statuses=("${PIPESTATUS[@]}")
    if [[ "${statuses[0]}" -ne 0 ]]; then
        olt_refuse "${oltScriptRel} exited ${statuses[0]}; its output above says why (kept in ${output})"
        return 1
    fi
    if [[ "${statuses[1]}" -ne 0 ]]; then
        olt_refuse "the script passed, but its output could not be kept in ${output}"
        return 1
    fi
}

# The bus-CA play's first pass, from the team-admin checkout: it installs the team's CA, which
# owner-lightning.bash's preflight needs and its own second pass of the same play only checks. The desktop id is the play's key for this machine in operator_desktops:
# <user>@<short host name>. stdin is closed, so a play that asked anything would fail, not wait.
olt_run_bus_ca_first_pass() {
    local user host desktop unsetArgs=() name rc=0
    if [[ -z "${oltCheckout}" ]]; then
        olt_refuse "the team-admin checkout was not found (the leg above says why), so the bus-CA play is not run"
        return 1
    fi
    user="$(id -un)" || return 1
    host="$(hostname -s)" || return 1
    desktop="${user}@${host}"
    for name in "${oltPlanlibEnv[@]}"; do
        unsetArgs+=(-u "${name}")
    done
    local args=(home-server -- ansible-playbook "${oltCaPlay}" -e "operator_desktop_id=${desktop}")
    olt_say "==> in ${oltCheckout}:" "    ./shellscripts/ansible-run.bash ${args[*]}" ""
    (cd "${oltCheckout}" && exec env "${unsetArgs[@]}" ./shellscripts/ansible-run.bash "${args[@]}") </dev/null || rc=$?
    if [[ "${rc}" -ne 0 ]]; then
        olt_refuse "the bus-CA play exited ${rc}; its output above says why"
        return 1
    fi
}

# triage.bash: owner-lightning.bash --check stops in preflight until the team's CA is installed,
# and only the deploy's first leg installs it. Until a deploy has passed here (its record is
# absent), there is nothing to check yet; after one, the check runs and a missing CA fails it.
olt_check_after_a_deploy() {
    if [[ ! -f "${oltLastOutputRecord}" ]]; then
        olt_say "    no deploy has passed here yet: deploy.bash installs the team's CA first (the bus-CA play), so owner-lightning.bash --check is not run"
        return 0
    fi
    olt_run_owner_lightning "$1" --check
}

# deploy.bash, after a run that passed: the output's path, for triage.bash to repeat.
olt_record_output() {
    mkdir -p "${oltWorkDir}" || return 1
    printf '%s\n' "$1" >"${oltLastOutputRecord}" || return 1
}

# The last box of a deploy, and of a triage that follows one.
olt_sign_in_box() {
    olt_say "" \
        "############################################################" \
        "#" \
        "#  NOW SIGN IN to ${oltTeam} in Lightning as the lines above say:" \
        "#  open its launcher, fetch the password, sign in." \
        "#  Then run the proof the lines name, and tell the coordinator:" \
        "#  it checks you are seen in teamchat status --team ${oltTeam}." \
        "#" \
        "############################################################"
}

# triage.bash: after a deploy has passed, repeat its sign-in steps, so the dry run meta-deploy
# runs after the deploy does not leave them buried above.
olt_repeat_sign_in() {
    local output
    if [[ ! -f "${oltLastOutputRecord}" ]]; then
        return 0
    fi
    output="$(<"${oltLastOutputRecord}")" || return 1
    if [[ ! -f "${output}" ]]; then
        olt_say "" "==> a deploy passed earlier, but its output ${output} is gone; deploy.bash prints the sign-in steps again"
        return 0
    fi
    olt_say "" "==> the sign-in steps of the last deploy that passed (its output: ${output}):" ""
    olt_sign_in_steps "${output}"
}

# The owner's steps from a saved owner-lightning.bash output: from its 'NEXT, by hand' line to
# the end (its WHAT YOU DO NOW box), then this plan's box; or where to read them.
olt_sign_in_steps() {
    if ! grep -q 'NEXT, by hand' "$1"; then
        olt_say "    the sign-in steps are at the end of $1 (it has no 'NEXT, by hand' line)"
        return 0
    fi
    awk '/NEXT, by hand/ { on = 1 } on { print }' "$1" || return 1
    olt_sign_in_box
}

# deploy.bash under meta-deploy: the steps go to meta-deploy's owner-steps directory too, which
# its summary prints last, after every other unit's output.
olt_hand_steps_to_meta_deploy() {
    if [[ -z "${META_DEPLOY_OWNER_STEPS:-}" ]]; then
        return 0
    fi
    olt_sign_in_steps "$1" >"${META_DEPLOY_OWNER_STEPS}/00277-owner-lightning-sign-in.txt" 2>&1 || return 1
}
