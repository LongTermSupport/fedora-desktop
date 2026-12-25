#!/usr/bin/env bash

## Setup
## !! BUMP THIS VERSION ON EVERY CHANGE TO THIS FILE — NO EXCEPTIONS !!
## !! If you forget, there is NO WAY to tell which version is running !!
# Version history lives in docs/run-bash-changelog.md — NOT here. This comment reached 4,791
# characters on one line before Plan 00074 moved it out: a changelog wearing a comment's
# clothes, unreadable in an editor and unreviewable in a diff. Add new entries to that file.
RUN_BASH_VERSION="1.42.2"

# ── Sourced-shell pollution guard (H4) ───────────────────────────────────────
# The documented install is `(source <(curl ... run.bash))` — sourced INSIDE a
# subshell (the parens). The parens are LOAD-BEARING: they contain set -e / IFS /
# trap / exit so they never leak into or kill the user's interactive shell.
#
# The whole executable body is wrapped in main() (see end of file) and only runs
# when main "$@" is called on the last line. main() runs everything in an explicit
# subshell ( ... ) of its own, so set -e / IFS / trap / exit are contained there
# regardless of how the file was loaded. That makes the bare-source case
# (`source <(curl ...)` without the documented parens) safe too: nothing escapes
# into the caller's interactive shell. The documented parenthesised path keeps
# working unchanged. set -e / IFS / pipefail are therefore set INSIDE main(), not
# at top level, so they never touch a sourcing shell.

## Colors and formatting (constants — safe at top level even if sourced)
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
MAGENTA='\033[0;35m'
CYAN='\033[0;36m'
BOLD='\033[1m'
NC='\033[0m' # No Color

## Unicode symbols
CHECK="✓"
CROSS="✗"
ARROW="➜"
INFO="ℹ"
WARN="⚠"
BUG="🐛"

# ── Headless / unattended helpers (Plan 00063) ───────────────────────────────
# Defined at TOP LEVEL (before main) so they are available in the early
# flags/preflight region, which runs before main()'s nested functions exist.
# They depend only on the colour/symbol constants above. Fail-fast rule 11:
# a headless run never hangs — a missing/unsafe input aborts with a specific,
# actionable message on stderr.

# headless_fail <what-is-wrong> <how-to-fix> — abort a headless run (exit 1).
# MUST be called directly (never inside $(...)) so exit ends the whole script.
headless_fail() {
  echo -e "\n${RED}${BOLD}${CROSS} Headless run cannot proceed${NC}" >&2
  echo -e "${RED}  ${1}${NC}" >&2
  echo -e "${YELLOW}${ARROW} ${2}${NC}" >&2
  echo -e "${YELLOW}${ARROW} Full contract: ./run.bash --help-run-headless${NC}" >&2
  exit 1
}

# hl_abort <step> <what-failed> [how-to-debug] — BIG LOUD, unmissable abort for a
# headless EXECUTION failure (after preflight, during actual provisioning). The
# whole point of headless is an unattended run the operator is NOT watching live, so
# any failure must SCREAM: a red banner naming the exact step, the concrete reason,
# and a debug pointer — then exit non-zero so the run never limps on or hangs.
# MUST be called directly (never inside $(...)) so exit ends the whole script.
hl_abort() {
  local _step="$1" _what="$2" _debug="${3:-}"
  {
    echo -e "\n${RED}${BOLD}╔════════════════════════════════════════════════════════════════╗${NC}"
    echo -e "${RED}${BOLD}║  HEADLESS PROVISIONING FAILED — run.bash v${RUN_BASH_VERSION}${NC}"
    echo -e "${RED}${BOLD}╚════════════════════════════════════════════════════════════════╝${NC}"
    echo -e "${RED}${BOLD}  STEP :${NC} ${_step}"
    echo -e "${RED}${BOLD}  WHY  :${NC} ${_what}"
    if [[ -n "$_debug" ]]; then
      echo -e "${YELLOW}${BOLD}  DEBUG:${NC} ${_debug}"
    fi
    echo -e "${YELLOW}${ARROW} Headless mode is unattended — fix the above and re-run. Full contract:${NC}"
    echo -e "${YELLOW}${ARROW} ./run.bash --help-run-headless${NC}\n"
  } >&2
  exit 1
}

# fatal <step> <what-failed> [how-to-debug] — abort a run that cannot honestly continue, in
# whichever mode it is in. hl_abort covers headless; interactive had only `error`, which is
# `echo -e` and RETURNS — so a fatal condition reachable from both paths had no correct call,
# and the interactive half degraded into skip-and-warn by accident rather than by choice.
# MUST be called directly (never inside $(...)) so exit ends the whole script.
fatal() {
  local _step="$1" _what="$2" _debug="${3:-}"
  if [[ "${HEADLESS:-}" == "true" ]]; then
    hl_abort "$_step" "$_what" "$_debug"   # exits
  fi
  {
    error "${_step}: ${_what}"
    if [[ -n "$_debug" ]]; then
      echo -e "${YELLOW}${ARROW} ${_debug}${NC}"
    fi
  } >&2
  exit 1
}

# hl_is_cloud — true if this looks like a cloud-init-provisioned box, where a
# literal secret in the environment persists in user-data + the metadata service.
hl_is_cloud() {
  [[ -d /var/lib/cloud/instance ]]
}

# hl_resolve_secret <BASENAME> <OUT_VAR> — resolve a secret from
# RUN_BASH_<BASENAME>_FILE (preferred) or the literal RUN_BASH_<BASENAME>, applying
# the V3.10 guardrails, and assign the secret bytes to the global named <OUT_VAR>
# via printf -v (NOT echoed — so it never lands in a captured/logged stdout, and so
# headless_fail runs in the caller's shell and exits cleanly). Empty when neither
# is set — the caller decides required-ness.
#   both file+literal set      -> fail fast (ambiguous; the literal still leaks)
#   *_FILE set but unreadable   -> fail fast (never fall back)
#   literal on a cloud box      -> fail fast (user-data / metadata persistence)
#   literal elsewhere           -> loud stderr warning, allowed
hl_resolve_secret() {
  local _base="$1" _out="$2"
  local _lit="RUN_BASH_${_base}" _file="RUN_BASH_${_base}_FILE"
  local _litval="${!_lit:-}" _fileval="${!_file:-}"
  local _result=""
  if [[ -n "$_fileval" && -n "$_litval" ]]; then
    headless_fail "Both ${_file} and ${_lit} are set (ambiguous, and the literal still leaks)." \
      "Set exactly one — prefer the *_FILE form (the secret bytes never enter the environment)."
  fi
  if [[ "$_fileval" =~ ^/dev/fd/([0-9]+)$ ]]; then
    # An inherited descriptor is READ, never reopened by its /dev/fd path. Opening that
    # path re-checks the target's permissions, so a user handed a root-only 0600 file by
    # a root caller gets EACCES from the path while the descriptor itself reads fine.
    local _fd="${BASH_REMATCH[1]}"
    if ! { true <&"$_fd"; } 2>/dev/null; then
      headless_fail "${_file}=${_fileval} is not an open, readable descriptor." \
        "The caller must open the secret and pass that descriptor to this process (e.g. 3<file)."
    fi
    _result="$(cat <&"$_fd")"
  elif [[ -n "$_fileval" ]]; then
    if [[ ! -r "$_fileval" ]]; then
      headless_fail "${_file}=${_fileval} is not a readable file." \
        "Point it at a 0600 file containing the secret; there is no fallback to a literal."
    fi
    # cat strips the trailing newline that echo>file / here-strings add.
    _result="$(cat -- "$_fileval")"
  elif [[ -n "$_litval" ]]; then
    if hl_is_cloud; then
      headless_fail "${_lit} is set as a LITERAL on a cloud-init box." \
        "Literal secrets persist in cloud-init user-data + the metadata service (world-readable). Use ${_file} with an out-of-band-fetched 0600 file."
    fi
    echo -e "${YELLOW}${WARN} ${_lit} passed as a literal env value — it is inherited by child processes via /proc/PID/environ. Prefer ${_file}.${NC}" >&2
    _result="$_litval"
  fi
  printf -v "$_out" '%s' "$_result"
}

# _sudo — the ONE way this script runs a privileged command (Plan 00073 D2).
# HL_SUDO_OPTS is EMPTY on every pre-existing path (interactive, and headless with
# NOPASSWD:ALL), so those runs emit byte-identical sudo argv and this wrapper is inert.
# It becomes (-A) only when a headless run resolved a sudo password in preflight,
# routing sudo to the askpass helper instead of a prompt there is no TTY to answer.
#
# NOT `sudo "${HL_SUDO_OPTS[@]:-}"`: on an empty array that expands to one EMPTY STRING
# argument — `sudo "" dnf …` — which fails. The array is initialised in main before any
# call site, so the plain expansion is already set -u-safe (bash 4.4+; Fedora ships 5.x).
_sudo() {
  sudo "${HL_SUDO_OPTS[@]}" "$@"
}

# check_legacy_grub_cgroup — remove the legacy systemd.unified_cgroup_hierarchy kernel args
# if present, and prove the outcome. Four states, four distinct results:
#
#   grubby ran, no legacy args    -> success       grubby ran, removal FAILED -> fatal
#   grubby ran, args removed      -> success       grubby could not run       -> fatal
#
# Top-level so it is testable — inline in main's body nothing could reach it. The plan's
# acceptance.bash extracts this text and drives all four states against a stub `grubby`.
# `success`/`warning`/`fatal` resolve at call time, so calling them from here is fine.
# History: docs/run-bash-changelog.md 1.12.0; reasoning: Plan 00074.
check_legacy_grub_cgroup() {
  local _legacy_arg="systemd.unified_cgroup_hierarchy"
  local _info _rm_out _v

  # CAPTURE — never `grubby … 2>/dev/null | grep -q`. After that pipe, "grubby failed" and
  # "no match" are the same non-zero, so a grubby that could not run was reported as "no
  # legacy config found". pipefail does not separate them either.
  #
  # Only a NON-ZERO exit is fatal: exit 0 with no legacy args is a real negative answer, and
  # keeping that non-fatal is what stops this becoming a new way to fail an install on a box
  # with unusual boot entries.
  if ! _info="$(_sudo grubby --info=ALL 2>&1)"; then
    fatal "check legacy grub configuration" \
      "grubby --info=ALL failed, so whether this box carries legacy cgroup kernel args is UNKNOWN" \
      "grubby said: ${_info}"
  fi

  if ! grep -q "${_legacy_arg}" <<< "${_info}"; then
    success "No legacy cgroup configuration found"
    return 0
  fi

  warning "Found legacy cgroup configuration, removing..."
  for _v in 0 1; do
    if ! _rm_out="$(_sudo grubby --update-kernel=ALL --remove-args="${_legacy_arg}=${_v}" 2>&1)"; then
      fatal "remove legacy grub configuration" \
        "grubby --update-kernel failed removing ${_legacy_arg}=${_v}" \
        "grubby said: ${_rm_out}"
    fi
  done

  # Same capture discipline on the verify: a grubby that fails HERE must not be read as
  # "the removal worked".
  if ! _info="$(_sudo grubby --info=ALL 2>&1)"; then
    fatal "verify legacy grub removal" \
      "grubby --info=ALL failed after the removal, so whether it worked is UNKNOWN" \
      "grubby said: ${_info}"
  fi
  if grep -q "${_legacy_arg}" <<< "${_info}"; then
    # `fatal`, not `error` — error() is echo and does NOT exit, so this branch used to let
    # the installer finish and exit 0 having proven the box is misconfigured.
    fatal "remove legacy grub configuration" \
      "${_legacy_arg} is still present after removal — this box would boot with legacy cgroups" \
      "run: sudo grubby --update-kernel=ALL --remove-args='${_legacy_arg}=0' (and =1), then re-run"
  fi
  success "Legacy cgroup configuration removed successfully"
}

# hl_sudo_askpass_start — make this user's sudo password available NON-INTERACTIVELY via
# a 0600 password file plus a 0700 SUDO_ASKPASS helper that reads it (D1). This is the
# sudo twin of hl_ssh_agent_start: `sudo -A` consumes SUDO_ASKPASS exactly as ssh-add
# consumes SSH_ASKPASS, so the mechanism is one this script already relies on. Both temp
# files are registered in HL_SECRET_FILES and unlinked by the existing hl_cleanup EXIT
# trap — D4 needs no new cleanup. (Unlinked, not shredded; hl_cleanup says why.)
#
# DELIBERATE DIFFERENCE from hl_ssh_agent_start: the helper is written with the file PATH
# interpolated (printf %q) rather than reading an exported variable at askpass RUNTIME.
# The path is not secret — the password never enters the helper's text either way, which
# is the property the quoted heredoc exists to buy. What interpolating buys instead is
# independence from whether sudo propagates the caller's environment to the askpass child.
# That is unverifiable in a container, and getting it wrong would fail SILENTLY: an unset
# var means `cat ""`, an empty password, and a wrong-password error that blames the
# operator's file. ssh-add's env propagation is proven on this path; sudo's is not, so
# this does not assume it.
hl_sudo_askpass_start() {
  HL_SUDO_PW_FILE="$(mktemp)" && chmod 600 "$HL_SUDO_PW_FILE"
  printf '%s' "$HL_SUDO_PASSWORD" > "$HL_SUDO_PW_FILE"
  HL_SUDO_ASKPASS="$(mktemp)" && chmod 700 "$HL_SUDO_ASKPASS"
  printf '#!/usr/bin/env bash\ncat -- %q\n' "$HL_SUDO_PW_FILE" > "$HL_SUDO_ASKPASS"
  HL_SECRET_FILES+=("$HL_SUDO_PW_FILE" "$HL_SUDO_ASKPASS")
  export SUDO_ASKPASS="$HL_SUDO_ASKPASS"
}

# hl_sudo_probe_password — PROVE the supplied password actually authenticates, HERE in
# preflight, rather than discovering it at the first dnf. For an unattended run this is
# not optional: a wrong password with no probe means sudo asks the helper, gets the same
# wrong answer three times, and the run dies mid-provision with the operator not watching.
#
# What it proves and no more (D5): that the password AUTHENTICATES. Not that this user may
# run dnf — a command-scoped sudoers rule passes `true` and fails `dnf`, which is exactly
# the weakness Plan 00063 V3.7 recorded for the NOPASSWD probe. The new probe inherits it
# rather than fixing it, and says so instead of letting a reader assume otherwise.
hl_sudo_probe_password() {
  local _out
  if ! _out="$(sudo -k -A true 2>&1)"; then
    headless_fail "RUN_BASH_SUDO_PASSWORD did not authenticate (sudo said: ${_out:-no reason given})." \
      "Check the file holds THIS user's login password and that the user has ALL-scoped sudo (a command-scoped rule is not supported)."
  fi
}

# hl_sudo_probe_password_stdin — the same proof with the password on sudo's stdin, for the
# single-play route, which never writes the password to a file: a 0600 file is readable by
# any process running as this user, while a variable and a pipe are not once ptrace is
# restricted (play-basic-configs.yml sets kernel.yama.ptrace_scope=1 on every install).
hl_sudo_probe_password_stdin() {
  local _out
  if ! _out="$(printf '%s\n' "$HL_SUDO_PASSWORD" | sudo -k -S -p '' true 2>&1)"; then
    headless_fail "RUN_BASH_SUDO_PASSWORD did not authenticate (sudo said: ${_out:-no reason given})." \
      "Check the file holds THIS user's login password and that the user has ALL-scoped sudo (a command-scoped rule is not supported)."
  fi
}

# headless_preflight — validate every precondition + resolve every RUN_BASH_* value
# BEFORE any provisioning action, so an unattended run fails fast (never hangs) on a
# missing/unsafe input. Populates HL_* globals (non-exported: not visible to child
# processes via the environment) consumed by the execution path.
headless_preflight() {
  echo -e "${CYAN}${INFO} Headless mode — validating RUN_BASH_* configuration${NC}" >&2

  # Non-root: cloud-init runcmd is root; run.bash must run as the target user
  # (matches the interactive root refusal). Checked here with headless guidance.
  if [[ "$(whoami)" == "root" ]]; then
    headless_fail "Headless run is executing as root." \
      "Run as the non-root target user (cloud-init: sudo -u <user> -i env RUN_BASH_...=... ./run.bash)."
  fi

  # Required identity.
  HL_USER_EMAIL="${RUN_BASH_USER_EMAIL:-}"
  [[ -n "$HL_USER_EMAIL" ]] || headless_fail "RUN_BASH_USER_EMAIL is required." \
    "Set it to the git email for this box, e.g. RUN_BASH_USER_EMAIL=name@example.com."
  [[ "$HL_USER_EMAIL" == *@*.* ]] || headless_fail "RUN_BASH_USER_EMAIL='${HL_USER_EMAIL}' is not a valid email." \
    "Use a form like name@example.com."
  HL_USER_LOGIN="${RUN_BASH_USER_LOGIN:-$(whoami)}"
  HL_USER_NAME="${RUN_BASH_USER_NAME:-$HL_USER_LOGIN}"

  # GitHub is mandatory to CONFIGURE — accounts, or the literal 'none' to skip it.
  HL_GITHUB_ACCOUNTS="${RUN_BASH_GITHUB_ACCOUNTS:-}"
  [[ -n "$HL_GITHUB_ACCOUNTS" ]] || headless_fail "RUN_BASH_GITHUB_ACCOUNTS is required." \
    "Set it to a single GitHub account, or 'none' to provision without a GitHub identity."

  # v1 supports a SINGLE account; multiple need one token file per alias (D5).
  # ('none' has no comma, so this never fires for the empty path.)
  if [[ "$HL_GITHUB_ACCOUNTS" == *,* ]]; then
    headless_fail "Multiple GitHub accounts ('${HL_GITHUB_ACCOUNTS}') are not supported in headless v1." \
      "Use a single account, or 'none' to skip GitHub."
  fi

  # RUN_BASH_GITHUB_ACCOUNTS=none (Plan 00082): provision with no GitHub identity —
  # clone fedora-desktop over HTTPS, skip gh install/auth/SSH-key-upload entirely
  # (see the HL_GITHUB_ACCOUNTS=none branches later in this file). CONFIG_SOURCE
  # (pulls from a private per-account config repo) and RESTORE_PROJECTS (restores
  # via a GitHub-hosted manifest) both need a GitHub identity, so combining either
  # with an empty GitHub identity is a contradiction — catch it here, not partway
  # through execution.
  if [[ "$HL_GITHUB_ACCOUNTS" == "none" ]]; then
    local _cfg_src="${RUN_BASH_CONFIG_SOURCE:-none}"
    if [[ -n "$_cfg_src" && "$_cfg_src" != "none" ]]; then
      headless_fail "RUN_BASH_CONFIG_SOURCE='${_cfg_src}' was set together with RUN_BASH_GITHUB_ACCOUNTS=none." \
        "Importing a saved config needs a GitHub identity to pull it from — set a real RUN_BASH_GITHUB_ACCOUNTS, or drop RUN_BASH_CONFIG_SOURCE (or set it to 'none')."
    fi
    if [[ "${RUN_BASH_RESTORE_PROJECTS:-0}" == "1" ]]; then
      headless_fail "RUN_BASH_RESTORE_PROJECTS=1 was set together with RUN_BASH_GITHUB_ACCOUNTS=none." \
        "Restoring projects needs a GitHub identity to clone them from — set a real RUN_BASH_GITHUB_ACCOUNTS, or drop RUN_BASH_RESTORE_PROJECTS."
    fi
  fi

  # RUN_BASH_GITHUB_SSH_443 (Plan 00119): 1 = the fresh localhost.yml declares
  # `github_ssh_over_443: true`, so play-github-cli-multi.yml installs the always-on
  # ssh.github.com:443 route (docs/github-ssh-over-443.md §2) in the same unattended run.
  # For a box whose egress blocks port 22: the key upload is HTTPS and would succeed, and
  # every later SSH use of the key would then hang on a firewalled port. Strictly 0 or 1.
  # Meaningless without a GitHub identity — refused with 'none', not silently ignored.
  HL_GITHUB_SSH_443="${RUN_BASH_GITHUB_SSH_443:-0}"
  case "$HL_GITHUB_SSH_443" in
    0|1) ;;
    *) headless_fail "RUN_BASH_GITHUB_SSH_443='${HL_GITHUB_SSH_443}' is not 0 or 1." \
         "Set 1 to route GitHub SSH over ssh.github.com:443 always-on, 0 (default) to leave port 22." ;;
  esac
  if [[ "$HL_GITHUB_SSH_443" == "1" && "$HL_GITHUB_ACCOUNTS" == "none" ]]; then
    headless_fail "RUN_BASH_GITHUB_SSH_443=1 was set together with RUN_BASH_GITHUB_ACCOUNTS=none." \
      "The 443 route applies to the GitHub account's SSH key; with no identity there is nothing to route — set a real RUN_BASH_GITHUB_ACCOUNTS, or drop RUN_BASH_GITHUB_SSH_443."
  fi

  # The RUN_BASH_* 0|1 inputs that declare a boolean localhost.yml key: validated now,
  # applied after the file is written (hl_reconcile_bools).
  hl_reconcile_bools

  # Vault password: must be PROVIDED (either form, file preferred), NEVER
  # auto-generated headless (V3.3/D6). Resolved here for both paths — ansible.cfg
  # sets vault_password_file, so ansible-playbook needs a readable vault-pass.secret
  # to even START, whether or not anything ends up vault-encrypted.
  hl_resolve_secret VAULT_PASSWORD HL_VAULT_PASSWORD

  # Empty path: nothing downstream defers this the way the configured path's
  # hl_reconcile_vault does for the (here, nonexistent) github_ssh_passphrase — so
  # require it explicitly, in preflight, right beside this path's other checks
  # above. Scoped to 'none' only: the configured path's requirement is still
  # enforced later, in hl_reconcile_vault, unchanged by this plan.
  if [[ "$HL_GITHUB_ACCOUNTS" == "none" && -z "$HL_VAULT_PASSWORD" ]]; then
    headless_fail "RUN_BASH_VAULT_PASSWORD_FILE is required." \
      "Ansible needs a readable vault-pass.secret to start at all (ansible.cfg sets vault_password_file) — provide a 0600 file holding the vault password, even though the empty path encrypts nothing."
  fi

  # Scoped token + SSH passphrase are only needed to CONFIGURE GitHub — not
  # required at all in the empty path (Plan 00082).
  HL_GITHUB_TOKEN=""
  HL_GITHUB_SSH_PASSPHRASE=""
  if [[ "$HL_GITHUB_ACCOUNTS" != "none" ]]; then
    # Scoped token is required for non-interactive gh auth (`gh auth login --with-token`).
    hl_resolve_secret GITHUB_TOKEN HL_GITHUB_TOKEN
    [[ -n "$HL_GITHUB_TOKEN" ]] || headless_fail "RUN_BASH_GITHUB_TOKEN_FILE is required when RUN_BASH_GITHUB_ACCOUNTS is not 'none'." \
      "Provide a 0600 file holding a PAT carrying every scope in vars/github-required-scopes.yml, or set RUN_BASH_GITHUB_ACCOUNTS=none."
    hl_resolve_secret GITHUB_SSH_PASSPHRASE HL_GITHUB_SSH_PASSPHRASE
    # Decision 6: the login SSH key stays passphrase-protected (this mirrors the
    # interactive flow, which forbids an empty passphrase — run.bash:1278-1284).
    # Headless v1 provisions the key non-interactively (ssh-agent + SSH_ASKPASS,
    # D5/V3.12-V3.13) whenever GitHub is configured, so the passphrase MUST be
    # supplied up front — there is no TTY to prompt for it during the clone/pull
    # later. Not needed at all in the empty path — no login key is generated.
    [[ -n "$HL_GITHUB_SSH_PASSPHRASE" ]] || headless_fail "RUN_BASH_GITHUB_SSH_PASSPHRASE_FILE is required when RUN_BASH_GITHUB_ACCOUNTS is not 'none' (the login SSH key must stay passphrase-protected)." \
      "Provide a 0600 file holding the SSH key passphrase (loaded via ssh-agent for the clone; never passed on argv to a child), or set RUN_BASH_GITHUB_ACCOUNTS=none."
  fi

  # Sudo password (Plan 00073) — OPTIONAL, and only one of the two sudo credentials.
  # Resolved through the same machinery as the other three secrets so it inherits every
  # V3.10 guardrail (file-precedence, both-set, unreadable, literal-on-cloud) for free.
  # Resolved BEFORE the unset below, which drops the literal form.
  hl_resolve_secret SUDO_PASSWORD HL_SUDO_PASSWORD

  # V3.10(e): drop any LITERAL secret env vars so children (dnf, gh, ansible) do not
  # inherit them via /proc/PID/environ. The *_FILE path vars are not secret and stay.
  unset RUN_BASH_VAULT_PASSWORD RUN_BASH_GITHUB_TOKEN RUN_BASH_GITHUB_SSH_PASSPHRASE \
    RUN_BASH_SUDO_PASSWORD

  hl_sudo_credential
  echo -e "${GREEN}${CHECK} Headless preflight OK${NC} — user=${HL_USER_LOGIN} (${HL_USER_NAME}) email=${HL_USER_EMAIL} github=${HL_GITHUB_ACCOUNTS} sudo=${HL_SUDO_CRED}" >&2
}

# hl_sudo_credential — decide HOW this unattended run gets root, from HL_SUDO_PASSWORD
# (already resolved by the caller), and set HL_SUDO_OPTS plus HL_SUDO_CRED, the label that
# says which credential was proven. Shared by the full headless preflight and the
# single-play one, so the two can never disagree about what counts as a usable credential.
hl_sudo_credential() {
  # Sudo credential (D1): this run must hold ONE of two — NOPASSWD:ALL, or a password
  # from RUN_BASH_SUDO_PASSWORD_FILE. Asserted, not summarised. Probe with -k so a cached
  # timestamp cannot yield a false pass, and capture stderr (no error-hiding redirect) so
  # the real reason is reported. Last precondition, after the cheaper config checks, so
  # the most common mistake (missing env) still reports first.
  #
  # HL_SUDO_OPTS is an option set decided ONCE — not a skip-gate. Nothing anywhere says
  # `if <flag>; then <do the work>`: every privileged call site runs unconditionally
  # through _sudo, and the array only decides HOW sudo is invoked. There is no `:-`
  # default on the password either, so an unset value raises rather than silently
  # becoming empty.
  #
  # V3.7 CARRIED FORWARD EXPLICITLY (D5): `sudo -k -n true` is a WEAK probe — a
  # command-scoped NOPASSWD rule passes `true` and still fails `dnf`. The password probe
  # is exactly as weak: it proves the password authenticates, not that this user may run
  # dnf. ALL-scoped sudo remains the documented requirement for BOTH credentials; a
  # command-scoped rule is unsupported, now stated rather than implied.
  local _sudo_probe
  if _sudo_probe="$(sudo -k -n true 2>&1)"; then
    HL_SUDO_OPTS=()
  elif [[ -n "$HL_SUDO_PASSWORD" && "${1:-}" == "single-play" ]]; then
    # One play never calls _sudo, so it needs no askpass helper and no password file:
    # Ansible gets the password from a pipe at the moment the play starts.
    hl_sudo_probe_password_stdin
    HL_SUDO_OPTS=()
    HL_SUDO_BY_PASSWORD=true
  elif [[ -n "$HL_SUDO_PASSWORD" ]]; then
    hl_sudo_askpass_start
    hl_sudo_probe_password
    HL_SUDO_OPTS=(-A)
    HL_SUDO_BY_PASSWORD=true
  else
    headless_fail "This user has neither passwordless sudo nor a supplied sudo password (sudo: ${_sudo_probe:-a password is required})." \
      "Either grant NOPASSWD:ALL (the default cloud user has it), or set RUN_BASH_SUDO_PASSWORD_FILE to a 0600 file holding this user's sudo password."
  fi

  # Report WHICH sudo credential was proven, not just that preflight passed — the two
  # paths are indistinguishable from the outside and this is the only place the choice
  # is visible in an unattended run's log.
  HL_SUDO_CRED="NOPASSWD:ALL"
  if [[ "$HL_SUDO_BY_PASSWORD" == "true" ]]; then
    HL_SUDO_CRED="password (RUN_BASH_SUDO_PASSWORD_FILE)"
  fi
}

# headless_play_preflight — the preflight for plays run unattended on a provisioned box:
# one play (`--headless <play>.yml`, Plan 00137 T2.1), `--changed --yes` or
# `--optional-only`. They need none of the provisioning contract: no identity, no GitHub,
# no vault secret (the checkout already holds its vault password file, as it does for an
# interactive play), and none of the first-install steps. They need exactly one thing, a
# sudo credential that works without a prompt, so that is all this checks. One play takes
# a sudo password on a pipe; a batch goes through the shared runner, which needs the 0600
# password file. RUN_BASH_SUDO_PASSWORD_FILE may name /dev/fd/N: a root caller that opened
# a root-only password file hands it over as an inherited descriptor, read once, here.
headless_play_preflight() {
  if [[ "$(whoami)" == "root" ]]; then
    headless_fail "An unattended play is executing as root." \
      "Run it as the user whose plays these are; a root caller drops privileges first (runuser -u <user> -- …)."
  fi
  hl_resolve_secret SUDO_PASSWORD HL_SUDO_PASSWORD
  unset RUN_BASH_VAULT_PASSWORD RUN_BASH_GITHUB_TOKEN RUN_BASH_GITHUB_SSH_PASSPHRASE \
    RUN_BASH_SUDO_PASSWORD
  hl_sudo_credential "${PLAY_PATH:+single-play}"
  echo -e "${GREEN}${CHECK} Unattended play preflight OK${NC} — sudo=${HL_SUDO_CRED}" >&2
}

# hl_cleanup — EXIT-trap cleanup for a headless run: unlink every 0600 secret file and,
# as a BACKSTOP, tear down the ssh-agent if it is still up (V3.11/V3.12). The agent is
# normally killed right after the last git op (hl_ssh_agent_stop); this only catches an
# abnormal exit. set -u-safe: every var is expanded with `:-` and the array with
# "${arr[@]:-}", so it is a harmless no-op on an interactive run or an early abort.
#
# `rm -f`, NOT `shred -u`, and deliberately. coreutils' own caution: "shred assumes the
# file system and hardware overwrite data in place. Although this is common, many
# platforms operate otherwise." Neither platform here is one of the common ones — these
# files come from `mktemp`, and on Fedora /tmp is tmpfs (pages returned to RAM, no
# on-disk block to rewrite), while the default root filesystem is btrfs, which is
# copy-on-write and so never overwrites in place either. `shred` would rewrite blocks
# that are not where the secret is, then report success.
#
# So the protection these files actually have is 0600 plus a short lifetime, and that is
# what the surrounding comments say. Calling `shred` to make the word true while the
# effect stayed false would be worse than the mismatch it replaced.
hl_cleanup() {
  rm -f "${HL_SECRET_FILES[@]:-}"
  if [[ -n "${HL_SSH_AGENT_PID:-}" ]]; then
    local _o
    if ! _o="$(SSH_AGENT_PID="$HL_SSH_AGENT_PID" ssh-agent -k 2>&1)"; then
      echo "  (cleanup) ssh-agent already gone: ${_o}" >&2
    fi
  fi
}

# hl_ssh_agent_start — start an ssh-agent and load the passphrase-protected login key
# (~/.ssh/id) non-interactively via a transient SSH_ASKPASS helper (D5/V3.13). There is
# NO file/stdin passphrase flag for ssh-add — SSH_ASKPASS (+SSH_ASKPASS_REQUIRE=force)
# is the ONLY non-interactive path. The passphrase is written to a 0600 file the helper
# reads at runtime (the helper carries only the non-secret PATH, never the passphrase),
# and both temp files are unlinked by hl_cleanup. Fails LOUD on any error.
# With no ~/.ssh/id it first makes the key through the same helper, so the passphrase is
# never on ssh-keygen's command line (CLAUDE/QA.md secret-in-argv); `keygen` stops there.
hl_ssh_agent_start() {
  HL_SSH_PP_FILE="$(mktemp)" && chmod 600 "$HL_SSH_PP_FILE"
  printf '%s' "$HL_GITHUB_SSH_PASSPHRASE" > "$HL_SSH_PP_FILE"
  HL_ASKPASS="$(mktemp)" && chmod 700 "$HL_ASKPASS"
  # Quoted heredoc: the helper body is written VERBATIM (the $HL_SSH_PP_FILE reference
  # is resolved at askpass RUNTIME from the inherited env, not expanded here) — so the
  # passphrase never enters the helper's own text, only the non-secret path does.
  # It answers ONLY the first question for the key (and ssh-keygen's confirmation of a new
  # one). ssh-add asks a wrong answer "Bad passphrase, try again" for ever, so answering
  # that too turns a wrong passphrase into a run that never ends; refusing it fails at once.
  # The delimiter has no underscore: one blinds semgrep's bash parser to the rest of the file (#317).
  cat > "$HL_ASKPASS" <<'ASKPASS'
#!/usr/bin/env bash
case "$1" in
"Enter passphrase for "*|"Enter same passphrase again:"*) exec cat -- "$HL_SSH_PP_FILE" ;;
esac
echo "run.bash askpass: not answering: $1" >&2
exit 1
ASKPASS
  HL_SECRET_FILES+=("$HL_SSH_PP_FILE" "$HL_ASKPASS")
  export HL_SSH_PP_FILE
  local _agent_out _kg_out
  if [[ ! -f ~/.ssh/id ]]; then
    if ! _kg_out="$(SSH_ASKPASS="$HL_ASKPASS" SSH_ASKPASS_REQUIRE=force ssh-keygen -t ed25519 -f ~/.ssh/id 2>&1 </dev/null)"; then
      hl_abort "generate login SSH key" "ssh-keygen failed creating ~/.ssh/id" "ssh-keygen said: ${_kg_out}"
    fi
    success "Login SSH key generated"
  fi
  [[ "${1:-}" != keygen ]] || return 0
  if ! _agent_out="$(ssh-agent -s)"; then
    hl_abort "ssh-agent start" "could not start ssh-agent to load the login SSH key" \
      "ssh-agent -s failed: ${_agent_out}"
  fi
  eval "$_agent_out"                # sets+exports SSH_AUTH_SOCK, SSH_AGENT_PID
  HL_SSH_AGENT_PID="${SSH_AGENT_PID:-}"
  local _add_out
  if ! _add_out="$(SSH_ASKPASS="$HL_ASKPASS" SSH_ASKPASS_REQUIRE=force ssh-add ~/.ssh/id 2>&1)"; then
    hl_abort "load login SSH key into ssh-agent" \
      "the login SSH key (\$HOME/.ssh/id) could not be loaded — the supplied RUN_BASH_GITHUB_SSH_PASSPHRASE is probably wrong for this key" \
      "ssh-add said: ${_add_out}"
  fi
}

# hl_ssh_agent_stop — kill the ssh-agent immediately after the LAST git op (V3.12), so
# the unlocked key is not left reachable via $SSH_AUTH_SOCK across ansible-galaxy, the
# main playbook, optional playbooks, and reboot. hl_cleanup is only a backstop.
hl_ssh_agent_stop() {
  [[ -n "${HL_SSH_AGENT_PID:-}" ]] || return 0
  local _o _pid="$HL_SSH_AGENT_PID"
  if ! _o="$(SSH_AGENT_PID="$_pid" ssh-agent -k 2>&1)"; then
    # One non-zero exit, two states that are not alike: the agent was ALREADY GONE
    # (harmless — this function is idempotent and hl_cleanup may have got there
    # first), or the kill FAILED and it is still running with an unlocked key
    # reachable through $SSH_AUTH_SOCK for every remaining step of this run —
    # ansible-galaxy, the main playbook, each optional playbook, the reboot. That
    # is the exact exposure this function exists to close, so it must not be
    # reported as the harmless one and carried past.
    #
    # `/proc` is the discriminator rather than a second `kill`: it answers without
    # signalling anything and without a redirect that would hide the answer.
    #
    # HL_SSH_AGENT_PID is deliberately NOT unset before failing — the hl_cleanup
    # EXIT trap reads it, and it should get its attempt at the agent this one
    # could not kill.
    if [[ -d "/proc/${_pid}" ]]; then
      headless_fail \
        "ssh-agent ${_pid} survived teardown and still holds an unlocked key: ${_o}" \
        "Kill it before re-running; continuing would leave that key reachable to every remaining step of the run."
    fi
  fi
  unset SSH_AUTH_SOCK SSH_AGENT_PID HL_SSH_AGENT_PID
}

# hl_pull_config_source <localhost_yml> <hosts/name.yml> — headless: pull a saved
# config from the PRIVATE per-user config repo (RUN_BASH_CONFIG_SOURCE path). Refuses
# a non-private repo (localhost.yml carries PII + the vault) and fails LOUD if the repo
# or file is missing. Called only when RUN_BASH_CONFIG_SOURCE is set and != none.
hl_pull_config_source() {
  local yml="$1" path="$2"
  local repo="${primary_gh_username}/fedora-desktop-config" _priv _content
  if ! _priv="$(gh_primary api "repos/${repo}" --jq '.private' 2>&1)"; then
    hl_abort "pull config source" \
      "config repo github.com/${repo} not found or not accessible" \
      "gh said: ${_priv}; set RUN_BASH_CONFIG_SOURCE=none to configure fresh from RUN_BASH_* instead"
  fi
  if [[ "$_priv" != "true" ]]; then
    hl_abort "pull config source" \
      "config repo github.com/${repo} is NOT private (.private='${_priv}') — it would hold PII + your Ansible vault" \
      "make it private (gh repo edit ${repo} --visibility private), or use RUN_BASH_CONFIG_SOURCE=none"
  fi
  if ! _content="$(gh_primary api "repos/${repo}/contents/${path}" --jq '.content' 2>&1)"; then
    hl_abort "pull config source" \
      "config file '${path}' not found in github.com/${repo}" \
      "gh said: ${_content}; set RUN_BASH_CONFIG_SOURCE to a valid hosts/<name>.yml or 'none'"
  fi
  printf '%s' "$_content" | base64 -d > "$yml"
  success "Headless: pulled config ${path} from github.com/${repo}"
}

# hl_render_github_block — the GitHub half of a headless localhost.yml, rendered from
# RUN_BASH_GITHUB_ACCOUNTS and RUN_BASH_GITHUB_SSH_443. stdout is the payload. One
# renderer for the fresh write AND the reconcile, so the two can never disagree.
hl_render_github_block() {
  if [[ "$HL_GITHUB_ACCOUNTS" == "none" ]]; then
    # Empty-GitHub path (Plan 00082): an explicit empty map, not an omitted key —
    # play-github-cli-multi.yml's `github_accounts is defined and length > 0` guard
    # reads {} as "not configured".
    printf '# No GitHub identity configured (RUN_BASH_GITHUB_ACCOUNTS=none). To add one later:\n'
    printf '# scripts/gh-account-setup.bash --add=alias:username\n'
    printf 'github_accounts: {}\n'
    return 0
  fi
  local _alias _user
  if [[ "$HL_GITHUB_ACCOUNTS" == *:* ]]; then
    _alias="${HL_GITHUB_ACCOUNTS%%:*}"; _user="${HL_GITHUB_ACCOUNTS##*:}"
  else
    _alias="personal"; _user="$HL_GITHUB_ACCOUNTS"
  fi
  printf '# GitHub CLI accounts — to add more later: scripts/gh-account-setup.bash --add=alias:username\n'
  printf 'github_accounts:\n'
  printf '  %s: "%s"\n' "$_alias" "$_user"
  if [[ "${HL_GITHUB_SSH_443:-0}" == "1" ]]; then
    printf '# GitHub SSH always-on over ssh.github.com:443 (RUN_BASH_GITHUB_SSH_443=1 at provisioning)\n'
    printf 'github_ssh_over_443: true\n'
  fi
}

# hl_strip_github_block <localhost_yml> — everything in the file EXCEPT the GitHub half
# hl_render_github_block owns: the `github_accounts` key and its indented children, the
# `github_ssh_over_443` key, and the two comment lines the renderer writes. Vaulted values,
# identity and anything a play appended are passed through untouched. stdout is the payload.
hl_strip_github_block() {
  _hl_github_block_filter keep "$1"
}

# hl_extract_github_block <localhost_yml> — the exact complement of hl_strip_github_block:
# only the GitHub half, in file order, so it can be compared with the renderer's output.
hl_extract_github_block() {
  _hl_github_block_filter github "$1"
}

# _hl_github_block_filter keep|github <file> — ONE classifier, two views. Each line is
# either part of the GitHub half or not; `keep` prints the rest, `github` prints the half.
# A single classifier is what makes strip and extract exact complements. Never a diff:
# diff exits 1 on a difference, which `set -e` reads as a failure.
_hl_github_block_filter() {
  awk -v mode="$1" '
    function emit(is_github) { if ((mode == "github") == is_github) print }
    /^github_accounts:/ { in_accounts = 1; emit(1); next }
    in_accounts && /^[[:space:]]+/ { emit(1); next }
    { in_accounts = 0 }
    /^github_ssh_over_443:/ { emit(1); next }
    /^# No GitHub identity configured \(RUN_BASH_GITHUB_ACCOUNTS=none\)/ { emit(1); next }
    /^# scripts\/gh-account-setup\.bash --add=alias:username$/ { emit(1); next }
    /^# GitHub CLI accounts — to add more later:/ { emit(1); next }
    /^# GitHub SSH always-on over ssh\.github\.com:443/ { emit(1); next }
    { emit(0) }
  ' "$2"
}

# hl_reconcile_bools [localhost_yml] — each RUN_BASH_* input below is 0|1 and declares the
# localhost.yml key named for it (RUN_BASH_CCY_RESTORE_SESSIONS -> ccy_restore_sessions:
# true|false). Persisted, not extra-vars, because later single-play runs never see these
# variables and would re-decide the state. Unset leaves the key alone; any other value
# aborts. Without a file it only validates (preflight); with one it makes the file declare
# exactly one line per set input, rewritten only when it differs (byte-identical repeat).
hl_reconcile_bools() {
  local yml="${1:-}" input key want have tmp bool=(false true)
  for input in RUN_BASH_CCY_RESTORE_SESSIONS RUN_BASH_SHUTDOWN_WITH_UPDATE_SUDOERS; do
    key="${input#RUN_BASH_}" key="${key,,}"
    [[ "${!input:-0}" == [01] ]] || headless_fail "${input}='${!input}' is not 0 or 1." \
      "Set 1 to declare ${key}: true in localhost.yml, 0 for false, or leave it unset to keep what localhost.yml declares."
    [[ -n "${!input:-}" && -n "$yml" ]] || continue
    want="${key}: ${bool[${!input}]}"
    have=$(grep "^${key}:" "$yml") || [[ $? -eq 1 ]] || headless_fail "${yml} could not be read (grep's words are above)." "Make it readable by this user, then run again."
    if [[ "$have" == "$want" ]]; then
      info "Headless: localhost.yml already declares ${want}"
    else
      tmp=$(mktemp "${yml}.XXXXXX")
      {
        grep -v "^${key}:" "$yml" || [[ $? -eq 1 ]]
        printf '%s\n' "$want"
      } > "$tmp"
      mv "$tmp" "$yml"
      success "Headless: localhost.yml now declares ${want}"
    fi
  done
}

# hl_write_localhost_yml <localhost_yml> — headless replacement for the interactive
# config-import menu. With RUN_BASH_CONFIG_SOURCE set, an existing configured file is kept
# and a missing one is pulled from the private config repo. With the default 'none', the
# RUN_BASH_* inputs ARE the declaration: a missing file is written fresh from identity +
# github_accounts, and an existing file has its GitHub half RECONCILED to the inputs —
# rewritten only when it differs, everything else in the file (vaulted values, identity,
# what a play appended) preserved. Without that, a box first provisioned with
# RUN_BASH_GITHUB_ACCOUNTS=none never picks up an account declared on a later run.
hl_write_localhost_yml() {
  local yml="$1" src="${RUN_BASH_CONFIG_SOURCE:-none}" configured=""
  # A file that cannot be read stops here: read as "not configured", it would be written over.
  [[ ! -f "$yml" ]] || configured=$(grep -m1 -E '(!vault|github_accounts)' "$yml") || [[ $? -eq 1 ]] || headless_fail "${yml} could not be read (grep's words are above)." "Make it readable by this user, then run again."
  if [[ -n "$src" && "$src" != "none" ]]; then
    if [[ -n "$configured" ]]; then
      info "Headless: keeping existing configured localhost.yml"
      return 0
    fi
    info "Headless: importing saved config '${src}' from the config repo"
    hl_pull_config_source "$yml" "$src"
    return 0
  fi
  if [[ -n "$configured" ]]; then
    local want have tmp
    want=$(hl_render_github_block)
    # The file's CURRENT GitHub half, in the renderer's shape.
    have=$(hl_extract_github_block "$yml")
    if [[ "$have" == "$want" ]]; then
      info "Headless: existing localhost.yml already declares the GitHub inputs — kept"
      return 0
    fi
    info "Headless: reconciling localhost.yml's GitHub half to RUN_BASH_GITHUB_ACCOUNTS / _SSH_443"
    tmp=$(mktemp "${yml}.XXXXXX")
    {
      hl_strip_github_block "$yml"
      printf '%s\n' "$want"
    } > "$tmp"
    if ! grep -q '^github_accounts:' "$tmp"; then
      rm -f "$tmp"
      error "localhost.yml reconcile produced no github_accounts key — refusing to replace the file"
      exit 1
    fi
    mv "$tmp" "$yml"
    success "Headless: localhost.yml GitHub half reconciled (everything else preserved)"
    return 0
  fi
  info "Headless: writing fresh localhost.yml (identity + github_accounts)"
  {
    printf 'user_login: "%s"\n' "$HL_USER_LOGIN"
    printf 'user_name: "%s"\n' "$HL_USER_NAME"
    printf 'user_email: "%s"\n' "$HL_USER_EMAIL"
    hl_render_github_block
  } > "$yml"
  if [[ "$HL_GITHUB_ACCOUNTS" == "none" ]]; then
    success "Headless: localhost.yml written (fresh, no GitHub identity)"
  else
    success "Headless: localhost.yml written (fresh)"
  fi
}

# hl_reconcile_vault <localhost_yml> <vault_pass_file> — headless vault reconciliation
# (D6): the password must be PROVIDED (RUN_BASH_VAULT_PASSWORD[_FILE], resolved in
# preflight into HL_VAULT_PASSWORD), verified against any encrypted values, and NEVER
# auto-generated over a !vault (that would silently orphan the encrypted data). A vault
# password is genuinely required because ansible.cfg sets vault_password_file — every
# ansible-playbook invocation needs a readable vault-pass.secret to even start, whether
# or not localhost.yml actually holds a vault-encrypted value. Every failure aborts LOUD.
hl_reconcile_vault() {
  local yml="$1" vpf="$2" has_vault=false
  if grep -qF '!vault' "$yml"; then has_vault=true; fi

  if [[ -n "$HL_VAULT_PASSWORD" ]]; then
    printf '%s' "$HL_VAULT_PASSWORD" > "$vpf"
    chmod 600 "$vpf"
    if [[ "$has_vault" == "true" ]]; then
      if ! verify_vault_password "$HL_VAULT_PASSWORD" "$yml"; then
        hl_abort "vault reconcile" \
          "RUN_BASH_VAULT_PASSWORD does not decrypt the vault-encrypted values in localhost.yml" \
          "check it matches the vault this config was encrypted with — headless never auto-generates over encrypted values (D6)"
      fi
      success "Headless: vault password verified against encrypted config"
    else
      success "Headless: vault password set"
    fi
    return 0
  fi

  # No password provided.
  if [[ "$has_vault" == "true" ]]; then
    if [[ -f "$vpf" && -s "$vpf" ]] && verify_vault_password "$(cat "$vpf")" "$yml"; then
      success "Headless: existing vault-pass.secret verified against encrypted config"
    else
      hl_abort "vault reconcile" \
        "localhost.yml has vault-encrypted values but no working vault password" \
        "provide RUN_BASH_VAULT_PASSWORD_FILE matching the vault this config was encrypted with"
    fi
  elif [[ -f "$vpf" && -s "$vpf" ]]; then
    success "Headless: using existing vault-pass.secret"
  else
    hl_abort "vault reconcile" \
      "Ansible needs a readable vault-pass.secret (ansible.cfg sets vault_password_file) but RUN_BASH_VAULT_PASSWORD[_FILE] was not provided and no vault-pass.secret exists" \
      "set RUN_BASH_VAULT_PASSWORD_FILE to a 0600 file holding the vault password"
  fi
}

# fd_checkout <dir> <origin-url> [git update args...] — the one way run.bash obtains or
# updates a fedora-desktop checkout (#225). Clones when absent; an existing checkout being
# updated or pinned is checked clean and its origin moved to <origin-url>. With
# RUN_BASH_GIT_REF set (Plan 00106) the checkout is put on that ref INSTEAD of the update: a
# branch name tracks that branch's origin tip, a 40-hex commit is a detached, reproducible
# pin, so a caller that verified a commit gets exactly that commit and no branch tip's code
# runs. A ref that does not resolve aborts LOUD, never falling back to what was checked out.
# All output goes to stderr: gh_scopes_repo's stdout is a path. Defended by
# scripts/test-run-bash-git-ref.bash.
# Callers that verify a commit before handing it to run.bash match the next line exactly
# (column 0, once): never reword, move into code, or duplicate it.
# run-bash-capability: git-ref-account-mode
fd_checkout() {
  local dir="$1" url="$2" ref="${RUN_BASH_GIT_REF:-}" _out
  shift 2
  if [[ ! -d "$dir" ]]; then
    mkdir -p "$(dirname "$dir")"
    command git clone "$url" "$dir" >&2 || fatal "clone fedora-desktop" "git clone ${url} ${dir} failed" "see git's error above"
  elif [[ -n "$ref" || $# -gt 0 ]]; then
    if ! _out="$(command git -C "$dir" rev-parse --show-prefix 2>&1)" || [[ -n "$_out" ]]; then
      fatal "use ${dir}" "${dir} exists and is not the top of a git checkout of its own" "git said: ${_out}; move the directory away and run again"
    fi
    assert_clean_worktree "$dir" >&2
    if [[ "$(command git -C "$dir" remote get-url origin)" != "$url" ]]; then
      info "Setting the origin of ${dir} to ${url}" >&2
      command git -C "$dir" remote set-url origin "$url"
    fi
  fi
  if [[ -z "$ref" ]]; then
    if [[ $# -gt 0 ]]; then
      command git -C "$dir" "$@" >&2 || fatal "update fedora-desktop" "git $* in ${dir} failed" "see git's error above"
    fi
    return 0
  fi
  _out="$(command git -C "$dir" fetch --quiet origin 2>&1)" ||
    fatal "fetch fedora-desktop" "git fetch failed while resolving RUN_BASH_GIT_REF=${ref}" "git said: ${_out}"
  if [[ "$ref" =~ ^[0-9a-f]{40}$ ]]; then
    _out="$(command git -C "$dir" checkout --quiet --detach "$ref" 2>&1)" ||
      fatal "check out ${ref:0:12}" "RUN_BASH_GIT_REF names a commit that is not in origin" "git said: ${_out}"
    info "Checkout pinned at commit ${ref:0:12} (detached, RUN_BASH_GIT_REF)" >&2
    return 0
  fi
  command git -C "$dir" show-ref --verify --quiet "refs/remotes/origin/${ref}" ||
    fatal "check out ${ref}" "RUN_BASH_GIT_REF=${ref} is neither a 40-hex commit nor a branch on origin" \
      "name a branch that exists upstream, or a full commit sha"
  _out="$(command git -C "$dir" checkout --quiet -B "$ref" "origin/${ref}" 2>&1)" ||
    fatal "check out ${ref}" "git checkout -B ${ref} origin/${ref} failed" "git said: ${_out}"
  info "Checkout on branch ${ref} at its origin tip $(command git -C "$dir" rev-parse --short HEAD) (RUN_BASH_GIT_REF)" >&2
}

# hl_run_optional_playbooks — headless replacement for the interactive optional-playbook
# menu. Runs exactly the plays named in RUN_BASH_OPTIONAL_PLAYBOOKS (space/comma list of
# play-foo.yml | foo | play-foo), in order; 'none'/unset skips the whole section. The
# reserved token 'server-recommended' expands to the curated, generic dev/server bundle in
# playbooks/imports/optional/server-recommended.bundle (composes with explicit tokens).
# An unknown name aborts LOUD before anything runs; a failing play is recorded and the next
# runs, and optional_summary then names it and fails the run (no silent under-provisioning).
hl_run_optional_playbooks() {
  local spec="${RUN_BASH_OPTIONAL_PLAYBOOKS:-none}"
  if [[ -z "$spec" || "$spec" == "none" ]]; then
    info "Headless: RUN_BASH_OPTIONAL_PLAYBOOKS=none — skipping optional playbooks"
    return 0
  fi
  if [[ ! -d ~/Projects/fedora-desktop ]]; then
    hl_abort "optional playbooks" "$HOME/Projects/fedora-desktop not found — the repo was not cloned" \
      "run the full headless install (it clones the repo) before requesting optional playbooks"
  fi
  cd ~/Projects/fedora-desktop || hl_abort "optional playbooks" "cannot cd into ~/Projects/fedora-desktop" "check the clone succeeded"
  local _optional_text _all_optional=()
  # find's status (#295): a failed scan would read as "no such play" for every request. Captured
  # first, since a wait "$!" after < <(...) can fail falsely under load (#321).
  _optional_text=$(find playbooks/imports/optional -name "*.yml" -type f | sort)
  ! IFS=$'\n' read -r -d '' -a _all_optional <<<"$_optional_text"
  local -a _reqs
  IFS=' ,' read -ra _reqs <<< "$spec"

  # Expand the server-recommended bundle keyword (Plan 00065 Phase 5) into its
  # manifest-listed plays, then de-dup so a play named by both the bundle and an
  # explicit token only runs once. Expansion happens BEFORE the per-token resolution
  # loop below, so composing with explicit tokens ("server-recommended play-ddev.yml")
  # and the unknown-token abort are both inherited for free — nothing below changes.
  local _bundle_file="playbooks/imports/optional/server-recommended.bundle"
  local -a _expanded=()
  local req _line _bundle_lines=()
  for req in "${_reqs[@]}"; do
    [[ -z "$req" ]] && continue
    if [[ "$req" == "server-recommended" ]]; then
      if [[ ! -f "$_bundle_file" ]]; then
        hl_abort "optional playbooks" \
          "RUN_BASH_OPTIONAL_PLAYBOOKS requested 'server-recommended' but ${_bundle_file} is missing" \
          "the ~/Projects/fedora-desktop checkout may be stale/corrupt — re-clone, or drop 'server-recommended' from the list"
      fi
      # mapfile, not `while read`: it keeps a final manifest line with NO trailing
      # newline (a bare `while read` would silently DROP that last play), and its
      # status says whether the file could be read at all.
      mapfile -t _bundle_lines <"$_bundle_file" || hl_abort "optional playbooks" "${_bundle_file} cannot be read, so the 'server-recommended' plays it lists are unknown" "check the file's permissions in the checkout, or re-clone"
      for _line in "${_bundle_lines[@]}"; do
        [[ -z "$_line" || "$_line" == \#* ]] && continue
        _expanded+=("$_line")
      done
    else
      _expanded+=("$req")
    fi
  done

  # De-dup, preserving first-seen order.
  local -a _reqs_deduped=()
  local -A _seen=()
  for req in "${_expanded[@]}"; do
    [[ -n "${_seen[$req]:-}" ]] && continue
    _seen[$req]=1
    _reqs_deduped+=("$req")
  done
  _reqs=("${_reqs_deduped[@]}")

  # Every name is resolved before any play runs, so a typo provisions nothing. (_reqs holds no
  # empty name: the bundle expansion above skips them.)
  local pb base found _resolved=()
  for req in "${_reqs[@]}"; do
    found=""
    for pb in "${_all_optional[@]}"; do
      base="$(basename "$pb")"
      if [[ "$base" == "$req" || "$base" == "$req.yml" || "$base" == "play-${req}.yml" ]]; then
        found="$pb"; break
      fi
    done
    if [[ -z "$found" ]]; then
      hl_abort "optional playbooks" "requested optional playbook '${req}' not found under playbooks/imports/optional/" \
        "use an exact name like play-docker.yml (or docker), or set RUN_BASH_OPTIONAL_PLAYBOOKS=none"
    fi
    _resolved+=("$found")
  done
  # The runner hands Ansible the preflight's 0600 password file, as for the main playbook.
  for found in "${_resolved[@]}"; do
    run_playbook "$found"
  done
}

# ── main() — the entire executable body ──────────────────────────────────────
# B5: wrapping everything in main() (and only calling it on the last line via
# `( main "$@" )`) guarantees the WHOLE file is parsed before any command runs.
# This matters when run.bash is executed as a real file (kickstart / dev): the
# `git pull` steps below can rewrite run.bash on disk, and an un-wrapped script
# is still being streamed byte-by-byte by bash, so a rewrite mid-run corrupts the
# remaining offsets. With main(), bash has already read+parsed the whole file, so
# a pull cannot affect the in-flight run. The call is wrapped in its own subshell
# so set -e / IFS / trap / exit stay contained (H4 sourced-shell safety).
main() {
  set -e
  set -u
  set -o pipefail
  IFS=$'\n\t'
  unset GIT_DIR GIT_WORK_TREE  # git is asked about the directories named here, never the caller's

  # Safety net: always clean up sensitive temp files on exit.
  # HL_SECRET_FILES holds any 0600 secret files a headless run must unlink on ANY
  # exit path (V3.4/V3.11). Initialised empty BEFORE the trap so the trap is
  # set -u-safe even when no headless secret files exist (empty-GitHub path / an
  # early abort before the files are learned) — a "${arr[@]:-}" expansion of an
  # empty array is a harmless no-op for rm -f, never an unbound-variable error.
  HL_SECRET_FILES=()
  HL_SSH_AGENT_PID=""   # set by hl_ssh_agent_start; kept empty so hl_cleanup is set -u-safe
  # Sudo option set for _sudo (Plan 00073 D2). EMPTY = plain `sudo`, which is EVERY
  # pre-existing path; headless_preflight sets (-A) only when a sudo password was
  # supplied. Declared HERE, before any call site, so "${HL_SUDO_OPTS[@]}" is always a
  # SET array under set -u — the reason _sudo can use the plain expansion rather than
  # "${arr[@]:-}", which would pass an empty string as sudo's first argument.
  HL_SUDO_OPTS=()
  HL_SUDO_PW_FILE=""    # set by hl_sudo_askpass_start; also Ansible's --become-password-file
  HL_SUDO_BY_PASSWORD=false  # true when the proven credential is a password, not NOPASSWD
  OPTIONAL_RESULTS=()   # "<exit status> <play>" per optional play run_playbook ran, for optional_summary
  trap hl_cleanup EXIT

# Flags
OPTIONAL_ONLY=false
# --consumer (Plan 00228): the install for someone who does not write code, run by the Go tool.
CONSUMER=false
# Headless / unattended mode (Plan 00063) — provision a Fedora Server or Cloud box
# with no interactive prompts, driven by RUN_BASH_* env vars. Tri-state:
#   HEADLESS=""     -> not yet decided (auto-detect below)
#   HEADLESS=true   -> forced on  (--headless, or RUN_BASH_HEADLESS=1)
#   HEADLESS=false  -> forced off (--interactive)
# See ./run.bash --help-run-headless for the full env contract.
HEADLESS=""
# Single-play mode (Plan 00114): `<playbook>.yml [ansible-playbook args…]` consumes the
# rest of the command line, so parsing is a shift loop rather than a `for` over "$@".
PLAY_PATH=""
PLAY_ARGS=()
# --changed (Plan 00141): run every play whose inputs changed since it last ran here.
CHANGED_PLAYS=false
# --yes: --changed runs its list without asking, for a caller nobody answers (meta-deploy).
ASSUME_YES=false
# --rerun (Plan 00141): list the checkout's plays as judged here and run the ones the operator picks.
RERUN_PLAYS=false
# --force (R78): a play runs from a dirty checkout, or one not level with its upstream.
FORCE_ARGS=()
RUN_ARGV=("$@")  # the words run.bash was run with, which the gate's refusal repeats
while (( $# > 0 )); do
  _arg="$1"
  shift
  case "$_arg" in
    --help|-h)
      cat <<'USAGE'
Usage: ./run.bash [OPTIONS]

Fedora Desktop / Server / Cloud Configuration Installer

Options:
  --optional-only      Skip core setup, jump straight to optional playbook menu
  --consumer           Install for someone who does not write code: no GitHub, no
                       dev tools. Later, plain ./run.bash or --optional-only does too.
  --changed            Run every play that has to run again: its inputs (its own
                       file, or anything it deploys) changed since it ran here, its
                       last run failed or was from a checkout with uncommitted
                       changes, or no run is recorded but files it deploys show one.
                       Asks once, then runs them in playbook-main.yml order, optional
                       plays last, and stops at the first failure. Names any play it
                       cannot judge, any that is gone and any with no record here.
  --yes                With --changed: run the list without asking, and do not
                       offer an issue if a play fails, skip a missing optional
                       secret and fail a required one. For meta-deploy and such.
  --force              Run plays from a checkout that is dirty or, after a fetch, not
                       level with its upstream (else every play run is refused). Put it
                       before a playbook path: words after the path go to Ansible.
  --rerun              List the checkout's plays as a numbered menu, the ones that
                       have to run again marked * (as --changed judges them), and
                       those with no record here unmarked. Pick one or more ("3", "1 4"), "a" for
                       every play marked *, "q" to quit. The pick runs at once, in
                       playbook-main.yml order, and stops at the first failure.
  <playbook>.yml [ansible-playbook args…]
                       Run ONE play from this checkout and exit. Handles sudo for
                       you: NOPASSWD runs bare, password sudo gets Ansible's
                       BECOME prompt. Anything after the path goes to
                       ansible-playbook (e.g. -vvv, --check). With --headless
                       it runs unattended (see --help-run-headless). Every
                       play's shebang calls this, so
                       ./playbooks/imports/play-<name>.yml is the same thing.
                       One play at a time per host: a second run while one is
                       going exits 75 and names the holder.
  --headless           Force unattended mode (no prompts); config from RUN_BASH_* env
  --interactive        Force interactive mode even with no TTY / RUN_BASH_* set
  -h, --help           Show this help message
      --help-run-headless  Deep-dive: unattended/IaC provisioning (server & cloud)

Interactive first run (desktop):
  ./run.bash                Full install (system deps, SSH, GitHub, Ansible,
                            main playbook, then optional playbooks menu)

Subsequent runs:
  ./run.bash --optional-only  Re-run only the optional playbooks menu
                              (useful for adding components after initial setup)
  ./playbooks/imports/play-podman.yml
                              Re-run one play (its shebang routes through this
                              script, which sorts out sudo). Never under sudo:
                              root has no ansible-playbook.

Headless (server / cloud) — provision unattended from RUN_BASH_* env vars:
  RUN_BASH_HEADLESS=1 RUN_BASH_USER_EMAIL=... RUN_BASH_GITHUB_ACCOUNTS=... \
    ./run.bash          # full env contract: ./run.bash --help-run-headless

Desktop vs. server/cloud is auto-detected by the Ansible layer
(systemctl get-default -> graphical.target = desktop, else server); Fedora Cloud
resolves to the server subset (no GNOME). Override with
RUN_BASH_PROVISIONING_PROFILE=desktop|server.

Requirements:
  - Fedora Linux (version must match the branch)
  - Network connectivity (GitHub, DNF repos)
  - Must NOT be run as root (uses sudo internally; headless: run as the non-root
    target user holding EITHER NOPASSWD:ALL sudo OR ordinary password sudo with
    RUN_BASH_SUDO_PASSWORD_FILE — see --help-run-headless)
USAGE
      exit 0
      ;;
    --help-run-headless)
      cat <<'USAGE'
run.bash — HEADLESS / UNATTENDED provisioning (server & cloud, IaC)
===================================================================

Provision a headless Fedora Server or Cloud box end-to-end with ZERO interactive
prompts, driven entirely by RUN_BASH_* environment variables. run.bash runs on the
box it provisions (connection: local) and self-updates the repo, so a headless run
always provisions the branch-latest source. The Ansible layer auto-detects the
server profile and skips all GNOME/desktop plays (Plan 00061); Fedora Cloud is
treated as a server (no new scope needed).

TRIGGER
  Headless is ON when any of:
    * --headless flag, or RUN_BASH_HEADLESS=1
    * stdin is not a TTY AND >=1 RUN_BASH_* config var is set
  Force OFF with --interactive. (Piped-stdin smoke tests: pass --interactive or
  set no RUN_BASH_* to avoid tripping headless.)

PRECONDITIONS (fail fast if unmet — never hangs)
  * ALL-scoped sudo, held EITHER of two ways — exactly one is required:
      - NOPASSWD:ALL (the default cloud user has it), or
      - ordinary password sudo + RUN_BASH_SUDO_PASSWORD_FILE (a 0600 file holding
        this user's password). Proven in preflight, not at the first dnf.
    Both are ALL-scoped. A COMMAND-scoped sudoers rule is NOT supported: it passes
    the `true` probe and then fails on `dnf`, so it would abort mid-provision.
  * Run as the NON-root target user (cloud-init runcmd is root; drop to the user).
  * GitHub: set RUN_BASH_GITHUB_ACCOUNTS to a single account (then also provide
    RUN_BASH_GITHUB_TOKEN_FILE AND RUN_BASH_GITHUB_SSH_PASSPHRASE_FILE — the login
    SSH key stays passphrase-protected) OR to 'none' to provision with no GitHub
    identity at all (HTTPS-only clone, no token/SSH key needed). Unset => fail
    fast. 'none' is incompatible with RUN_BASH_CONFIG_SOURCE (non-'none') and
    RUN_BASH_RESTORE_PROJECTS=1 — both need a GitHub identity.

NON-SECRET CONFIG (plain RUN_BASH_* env)
  RUN_BASH_HEADLESS=1              Force headless.
  RUN_BASH_USER_EMAIL=...          Git email.                     (REQUIRED)
  RUN_BASH_GITHUB_ACCOUNTS=...     Single gh username (v1), or 'none'.  (REQUIRED)
  RUN_BASH_USER_LOGIN=...          System login.        (default: current user)
  RUN_BASH_USER_NAME=...           Full name.                 (default: = login)
  RUN_BASH_HOSTNAME=...            Set hostname when box is still 'fedora'.
  RUN_BASH_CONFIG_SOURCE=...       Config-repo host file to import, or 'none'.
                                   Requires a real RUN_BASH_GITHUB_ACCOUNTS.
  RUN_BASH_PROVISIONING_PROFILE=   Force desktop|server (default: auto-detect).
  RUN_BASH_PS1_COLOUR=...          Prompt colour, e.g. purpleBold (default: lightblueBold).
  RUN_BASH_GITHUB_SSH_443=0|1      1 = declare github_ssh_over_443 in the fresh
                                   localhost.yml (always-on ssh.github.com:443; for a
                                   box whose egress blocks port 22). Requires a real
                                   RUN_BASH_GITHUB_ACCOUNTS. (default: 0)
  RUN_BASH_CCY_RESTORE_SESSIONS,
  RUN_BASH_SHUTDOWN_WITH_UPDATE_SUDOERS=0|1  Each declares its own name, lower-case
                                   without RUN_BASH_, in localhost.yml (1 = true, 0 = false;
                                   default unset: the file is left as it is). 1 restarts
                                   ccy/cc sessions after a reboot; 0 on the sudoers input
                                   drops that permanent NOPASSWD rule.
  RUN_BASH_GIT_REF=...             Branch name (tracks its tip) or 40-hex commit (pinned,
                                   detached) to provision from. (default: default branch)
  RUN_BASH_OPTIONAL_PLAYBOOKS=...  Space/comma list of optional plays, or 'none'.
                                   'server-recommended' expands to a curated, generic
                                   dev/server bundle (see
                                   playbooks/imports/optional/server-recommended.bundle);
                                   combine with explicit plays, e.g.
                                   "server-recommended play-ddev.yml".
  RUN_BASH_RESTORE_PROJECTS=0|1    Restore projects from config manifest.
                                   Requires a real RUN_BASH_GITHUB_ACCOUNTS.
  RUN_BASH_REBOOT=0|1              Reboot at end.

SECRETS — prefer 0600 FILE POINTERS (recommended), literal env supported but risky
  RUN_BASH_VAULT_PASSWORD_FILE=/path         Ansible vault password (file);
                                             REQUIRED regardless of GitHub config —
                                             ansible.cfg needs a readable
                                             vault-pass.secret for ANY run to even
                                             start, whether or not anything ends up
                                             vault-encrypted.
  RUN_BASH_GITHUB_TOKEN_FILE=/path           Scoped GitHub PAT (file); REQUIRED
                                             when accounts != 'none'.
  RUN_BASH_GITHUB_SSH_PASSPHRASE_FILE=/path  SSH key passphrase (file); REQUIRED
                                             when accounts != 'none' (the login
                                             key stays passphrase-protected,
                                             loaded via ssh-agent).
  RUN_BASH_SUDO_PASSWORD_FILE=/path          This user's sudo password (file).
                                             REQUIRED only when the user does NOT
                                             have NOPASSWD:ALL; ignored when it
                                             does. Consumed by sudo via a transient
                                             0700 SUDO_ASKPASS helper and by Ansible
                                             via --become-password-file — never on
                                             argv, never in a child's environment.
                                             Shredded on every exit path.
  Literal equivalents (RUN_BASH_VAULT_PASSWORD, _GITHUB_TOKEN,
  _GITHUB_SSH_PASSPHRASE, _SUDO_PASSWORD) are accepted but:
    * REFUSED on a detected cloud box (cloud-init user-data persists them in the
      metadata service, world-readable indefinitely) -> use the *_FILE form.
    * warned loudly otherwise; setting BOTH a literal and its *_FILE is an error.
  The *_FILE form is best: the secret bytes never enter the environment,
  process listings, or cloud-init user-data.
  GitHub token scope: every scope in vars/github-required-scopes.yml (the one list;
    a run that finds any missing names them all at once).

GITHUB EMPTY vs. CONFIGURED
  RUN_BASH_GITHUB_ACCOUNTS=none  -> clone the PUBLIC repo over HTTPS, skip ALL
     GitHub/SSH-key/config-repo/projects setup; still run full provisioning. No
     token or SSH key needed. Simplest for a bare cloud/server box.
  RUN_BASH_GITHUB_ACCOUNTS=<user> -> full GitHub setup via the scoped token file
     (single account in v1; multiple accounts need one token file per alias).

CANONICAL INVOCATIONS (run as the non-root user)
  A. Minimal, no GitHub identity:
       RUN_BASH_HEADLESS=1 \
       RUN_BASH_USER_EMAIL=name@example.com \
       RUN_BASH_GITHUB_ACCOUNTS=none \
       RUN_BASH_VAULT_PASSWORD_FILE=/run/secrets/vault-pass \
         ./run.bash

  B. Full, with GitHub (single account):
       RUN_BASH_HEADLESS=1 \
       RUN_BASH_USER_EMAIL=name@example.com \
       RUN_BASH_GITHUB_ACCOUNTS=<gh-username> \
       RUN_BASH_GITHUB_TOKEN_FILE=/run/secrets/gh-token \
       RUN_BASH_GITHUB_SSH_PASSPHRASE_FILE=/run/secrets/ssh-pass \
       RUN_BASH_VAULT_PASSWORD_FILE=/run/secrets/vault-pass \
         ./run.bash

  On a box WITHOUT NOPASSWD:ALL, add the sudo password file to either invocation —
  everything else is identical, and the run stays fully unattended:
       RUN_BASH_SUDO_PASSWORD_FILE=/run/secrets/sudo-pass \

CLOUD-INIT (Fedora Cloud) — fetch secrets OUT-OF-BAND, never in write_files
  write_files embeds content INSIDE user-data (served by the metadata service
  forever) — so NEVER put secret bytes there. Fetch them out-of-band inside
  runcmd, e.g.:
     runcmd:
       - [ sh, -c, 'aws secretsmanager get-secret-value --secret-id vault
             --query SecretString --output text > /run/secrets/vault-pass' ]
       - [ sh, -c, 'sudo -u <user> -i env RUN_BASH_HEADLESS=1
             RUN_BASH_USER_EMAIL=name@example.com RUN_BASH_GITHUB_ACCOUNTS=none
             RUN_BASH_VAULT_PASSWORD_FILE=/run/secrets/vault-pass
             /home/<user>/run.bash' ]
  Replace <user> with the box's non-root user (Fedora Cloud's default distro user).
  /run/secrets is tmpfs (RAM-backed, wiped on reboot). Pin the run.bash source to
  a commit SHA (not HEAD) when fetching it, and inspect before running.

ONE PLAY, UNATTENDED (maintenance, e.g. a timer)
       RUN_BASH_HEADLESS=1 ./playbooks/imports/play-<name>.yml [ansible-playbook args…]
       ./run.bash --headless playbooks/imports/play-<name>.yml [ansible-playbook args…]
  Runs that one play from this checkout and exits with its status. None of the
  provisioning contract above applies: no RUN_BASH_* identity, GitHub or vault input,
  no self-update, no dnf, no main playbook. It needs only a sudo credential that works
  without a prompt: NOPASSWD:ALL, or RUN_BASH_SUDO_PASSWORD_FILE. That file may be
  /dev/fd/N, so a root caller can open a root-only password file and hand over the
  descriptor (runuser -u <user> -- env RUN_BASH_SUDO_PASSWORD_FILE=/dev/fd/3 … 3<file).
  PATH gains ~/.local/bin, stdin is closed, and a failure never asks anything.
  RUN_BASH_ANSIBLE_PLAYBOOK=/abs/path pins the ansible-playbook to run instead: PATH is
  then left as given and must resolve to exactly that file, or the run is refused.
  Plays on one host run one at a time: a run while another holds the play lock exits
  75. A caller holding the lock itself passes it down with FEDORA_DESKTOP_PLAY_LOCK_FD
  and the inherited descriptor (helpers/play_lock/lock.py).

CHANGED PLAYS, UNATTENDED (meta-deploy)   ./run.bash --changed --yes
  Every changed play, needing only the sudo credential above (as does --optional-only).
  Headless, --changed needs --yes, as nobody can answer it; --rerun is a menu: refused.

ONE PLAY IN A BATCH
       RUN_BASH_OFFER_ISSUE=0 ./playbooks/imports/play-<name>.yml
  An attended play that fails offers to file a GitHub issue. RUN_BASH_OFFER_ISSUE=0
  leaves the offer out and still exits with the play's status, so a batch (meta-deploy)
  goes on to its next unit instead of waiting at the question.

FAIL-FAST GUARANTEE
  Any missing required value or unmet precondition aborts with a clear message
  naming the exact fix — a headless run never hangs waiting on a prompt, and a
  failed main playbook exits non-zero (never reports success).
USAGE
      exit 0
      ;;
    --headless)
      HEADLESS=true
      ;;
    --interactive)
      HEADLESS=false
      ;;
    --optional-only)
      OPTIONAL_ONLY=true
      ;;
    --consumer)
      CONSUMER=true
      ;;
    --changed)
      CHANGED_PLAYS=true
      ;;
    --rerun)
      RERUN_PLAYS=true
      ;;
    --force) FORCE_ARGS=(--force) ;;
    --yes)
      # Exported: tasks/ask-and-save-secret.yml reads it, as nobody answers a prompt here.
      export ASSUME_YES=true
      ;;
    *.yml)
      # A playbook path is the only positional run.bash takes; everything after it is
      # forwarded to ansible-playbook.
      PLAY_PATH="$_arg"
      PLAY_ARGS=("$@")
      set --
      ;;
    *)
      echo "Unknown option: $_arg" >&2
      echo "Run './run.bash --help' for usage" >&2
      exit 1
      ;;
  esac
done

# Resolve the headless auto-detect when neither --headless nor --interactive forced
# it. RUN_BASH_HEADLESS wins first; otherwise headless requires BOTH no-TTY-on-stdin
# AND at least one RUN_BASH_* config var (so an accidental desktop pipe with no
# RUN_BASH_* never silently goes headless).
if [[ -z "$HEADLESS" ]]; then
  case "${RUN_BASH_HEADLESS:-}" in
    1|true|yes|on)
      HEADLESS=true
      ;;
    0|false|no|off)
      HEADLESS=false
      ;;
    *)
      # Any RUN_BASH_* config var set, excluding the script's own VERSION constant?
      _rb_has_cfg=false
      # "${!RUN_BASH_@}" names every set variable with the prefix: no subprocess to fail (#295).
      for _rb_v in "${!RUN_BASH_@}"; do
        if [[ "$_rb_v" != "RUN_BASH_VERSION" ]]; then
          _rb_has_cfg=true
          break
        fi
      done
      if [[ ! -t 0 && "$_rb_has_cfg" == "true" ]]; then
        HEADLESS=true
      else
        HEADLESS=false
      fi
      unset _rb_has_cfg _rb_v
      ;;
  esac
fi

# The message helpers and the clean-tree check are defined before the consumer hand-off
# below, the first caller of fd_checkout.
info(){
  echo -e "${CYAN}${INFO} $1${NC}"
}

success(){
  echo -e "${GREEN}${CHECK} $1${NC}"
}

warning(){
  echo -e "${YELLOW}${WARN} $1${NC}"
}

error(){
  echo -e "${RED}${CROSS} $1${NC}"
}

# Abort the script if the given repo has uncommitted changes: a pull fails on a dirty tree
# with an unhelpful error, and a pin would carry the changes onto the declared ref.
assert_clean_worktree(){
  local dir="$1" dirty
  dirty="$(git -C "$dir" status --porcelain)"
  if [[ -n "$dirty" ]]; then
    error "Working tree at $dir has uncommitted changes"
    printf '%b\n' "${YELLOW}${ARROW} run.bash needs a clean working tree before pulling updates.${NC}" \
      "${YELLOW}${ARROW} Inspect:${NC}   ${BOLD}git -C $dir status${NC}" \
      "${YELLOW}${ARROW} Resolve by committing:${NC}" "     ${BOLD}git -C $dir add -p && git -C $dir commit${NC}" \
      "${YELLOW}${ARROW} Or by temporarily stashing (remember to restore afterwards):${NC}" "     ${BOLD}git -C $dir stash push -m 'pre-run.bash' && $dir/run.bash && git -C $dir stash pop${NC}"
    exit 1
  fi
}

# The repository is public: every bootstrap that runs before an SSH key is on GitHub
# clones it over this URL.
fedora_desktop_https_url="https://github.com/LongTermSupport/fedora-desktop.git"

# Consumer install (Plan 00228): chosen by --consumer, or by the host_vars a consumer install
# wrote (CONSUMER_BOX, which also keeps a failed play from offering a GitHub issue). A
# developer box asked for --consumer is refused before anything runs. Otherwise git and Go
# (the Go tool's build toolchain) first, then the checkout, then the Go tool
# (scripts/consumer-install.bash) replaces this process. Root falls through to the refusal below.
_rb_host_vars=~/Projects/fedora-desktop/environment/localhost/host_vars/localhost.yml
CONSUMER_BOX=false
if [[ -e "$_rb_host_vars" ]] && grep -qx 'install_audience: consumer' "$_rb_host_vars"; then
  CONSUMER_BOX=true
elif [[ $? -gt 1 ]]; then
  echo -e "${RED}${CROSS} $_rb_host_vars could not be read (grep's words are above), so whether this is a consumer install is not known${NC}" >&2
  exit 1
elif [[ "$CONSUMER" == "true" && -e "$_rb_host_vars" ]]; then
  echo -e "${RED}${CROSS} $_rb_host_vars has no 'install_audience: consumer' line: this is a developer install. Run ./run.bash without --consumer${NC}" >&2
  exit 1
fi
if [[ -z "$PLAY_PATH" && "$CHANGED_PLAYS" != "true" && "$RERUN_PLAYS" != "true" && "$(whoami)" != root ]] &&
  [[ "$CONSUMER" == "true" || "$CONSUMER_BOX" == "true" ]]; then
  if [[ "$HEADLESS" == "true" ]]; then
    headless_fail "a consumer install is attended: it asks for your password and which apps to add" "run ./run.bash --consumer at the desktop, without --headless"
  fi
  echo -e "${CYAN}${INFO} Consumer install: installing git and Go (the installer is built with Go), then fetching fedora-desktop${NC}" >&2
  _sudo dnf -y install git golang
  fd_checkout ~/Projects/fedora-desktop "$fedora_desktop_https_url" pull --ff-only
  exec ~/Projects/fedora-desktop/scripts/consumer-install.bash --optional-only="$OPTIONAL_ONLY"
fi
# Headless: validate + resolve all RUN_BASH_* input up front (fail fast, never hang)
# BEFORE any provisioning action. On success the run then flows through the SAME body
# as the interactive path — every interactive point below has a headless branch that
# uses the resolved HL_*/RUN_BASH_* values, and the shared prompt helpers hard-fail
# LOUD (hl_abort) if a headless run ever reaches an un-neutralised prompt.
# Plays run headless on a provisioned box (one play, --changed --yes, --optional-only) are
# UNATTENDED PLAYS, not a provisioning run: they get the sudo-only preflight and none of
# the provisioning contract. --rerun and an unanswered --changed ask, so they are refused.
# (Other exclusions live at the dispatch blocks below: fatal() is not defined yet here.)
if [[ -n "${RUN_BASH_ANSIBLE_PLAYBOOK:-}" && ! (-n "$PLAY_PATH" && "$HEADLESS" == "true") ]]; then
  echo "RUN_BASH_ANSIBLE_PLAYBOOK applies only to an unattended single play (--headless <play>.yml); unset it." >&2
  exit 1
elif [[ "$HEADLESS" == "true" && ("$RERUN_PLAYS" == "true" || ("$CHANGED_PLAYS" == "true" && "$ASSUME_YES" != "true")) ]]; then
  headless_fail "--rerun and --changed ask which plays to run, and an unattended run cannot answer." "Run ./run.bash --changed --yes: it runs every changed play without asking."
fi
if [[ (-n "$PLAY_PATH" || "$CHANGED_PLAYS" == "true" || "$OPTIONAL_ONLY" == "true") && "$HEADLESS" == "true" ]]; then
  headless_play_preflight
elif [[ "$HEADLESS" == "true" ]]; then
  headless_preflight
  echo -e "\n${YELLOW}${ARROW} run.bash v${RUN_BASH_VERSION}: headless preflight OK — provisioning unattended.${NC}" >&2
fi

## Step counter
# STEP_TOTAL is derived by counting the title() calls in this very script, so it
# can never drift out of sync with the actual number of steps (the old hardcoded
# 13 lagged the real 17 and produced "14/13"). When the script is streamed
# (README install: `source <(curl ...)`), BASH_SOURCE is a consumed pipe that
# cannot be re-read, so we fall back to the known count.
STEP_CURRENT=0
STEP_TOTAL=17  # fallback for the streamed (curl) install path
# grep -c prints a count and exits non-zero on none, so a success here is a count above 0.
if [[ -f "${BASH_SOURCE[0]:-}" && -r "${BASH_SOURCE[0]}" ]] && _run_bash_steps=$(grep -cE '^[[:space:]]*title[[:space:]]+"' "${BASH_SOURCE[0]}"); then
  STEP_TOTAL="$_run_bash_steps"
fi
unset _run_bash_steps

# M4: under --optional-only only ONE title() is reachable ("System Reboot") — the
# whole core-setup block (every other title) is skipped. Show [1/1], not [1/17].
if [[ "${OPTIONAL_ONLY:-}" == "true" ]]; then
  STEP_TOTAL=1
fi

## Assertions
if [[ "$(whoami)" == "root" ]]; then
  printf '%b\n' "\n${RED}${BOLD}${CROSS} ERROR${NC}" "${RED}Please do not run this as root${NC}\n"
  echo -e "Simply run as your normal user\n"
  exit 1
fi

# Header
# Defect 4: `clear` exits 1 ("TERM environment variable not set") in a
# non-interactive context, which aborts the run under set -e. Only clear when
# stdout is a real terminal — the [[ -t 1 ]] guard keeps fail-fast intact while
# skipping the clear when there is no tty.
[[ -t 1 ]] && clear
printf '%b\n' "${BLUE}${BOLD}╔══════════════════════════════════════════════════════════════╗${NC}" \
  "${BLUE}${BOLD}║          FEDORA DESKTOP CONFIGURATION INSTALLER             ║${NC}" \
  "${BLUE}${BOLD}╚══════════════════════════════════════════════════════════════╝${NC}" "  ${CYAN}run.bash v${RUN_BASH_VERSION}${NC}\n"

# Detect actual Fedora version (version check happens after repo clone)
fedora_version=$(grep "^VERSION_ID=" /etc/os-release | cut -d= -f2)
echo -e "${CYAN}${INFO} Running on Fedora ${fedora_version}${NC}"

## Functions

title(){
  STEP_CURRENT=$(( STEP_CURRENT + 1 ))
  echo -e "\n${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo -e "${CYAN}${BOLD}[$STEP_CURRENT/$STEP_TOTAL]${NC} ${BOLD}$1${NC}"
  echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
}

completed(){
  echo -e "${GREEN}${CHECK} Completed successfully${NC}"
}

wait_for_network(){
  info "Checking network connectivity..."
  local attempts=0
  local max_attempts=30
  while ! curl --silent --show-error --max-time 5 --output /dev/null https://github.com; do
    attempts=$((attempts + 1))
    if [[ $attempts -ge $max_attempts ]]; then
      echo -e "${RED}${CROSS} ERROR: No network connectivity after $max_attempts attempts${NC}" >&2
      echo -e "${YELLOW}${INFO} Please check your network connection and re-run this script${NC}" >&2
      exit 1
    fi
    echo -e "${YELLOW}${WARN} Network not ready (attempt $attempts/$max_attempts) — retrying in 2s...${NC}"
    sleep 2
  done
  success "Network connectivity confirmed"
}

# confirm <msg> [default] — y/n confirmation with a visible safe default.
#   default=y → prompt renders (Y/n), Enter accepts (returns 0).
#   default=n → prompt renders (y/N), Enter declines (returns 1).
#   default omitted → no Enter default; Enter re-prompts (back-compat for any
#   caller that wants an explicit keypress).
# Use default=y for benign continues and value confirmations; default=n for
# destructive actions (reboot, posting a PUBLIC issue, running untested code).
# Invalid keys re-prompt with what to press — confirm() never exits the run.
confirm(){
  local msg="$1"
  # Headless backstop (fail LOUD, never hang): a correctly-configured headless run
  # supplies every decision via RUN_BASH_*, so it must NEVER reach an interactive
  # yes/no prompt. If it does, a call site was not neutralised — abort loudly rather
  # than block forever waiting on a TTY that isn't there.
  [[ "${HEADLESS:-}" == "true" ]] && hl_abort "unattended yes/no prompt reached" \
    "headless hit a confirmation prompt: \"${msg}\"" \
    "this decision has no RUN_BASH_* input wired up (a run.bash bug) — report it, or run interactively"
  local default="${2:-}"
  local yn=""
  local hint
  case "$default" in
    y) hint="(Y/n)" ;;
    n) hint="(y/N)" ;;
    *) hint="(y/n)" ;;
  esac
  echo
  echo -e "${YELLOW}${ARROW}${NC} $msg ${BOLD}${hint}${NC}"
  while true; do
    # End of input takes the default, as Enter does; with no default it aborts.
    read -rp "   Your choice: " yn || [[ -n "$default" ]] || { echo -e "   ${RED}${CROSS} No input (stdin closed) — aborting.${NC}" 1>&2; exit 1; }
    # Enter with a configured default takes that default.
    yn="${yn:-$default}"
    case "${yn,,}" in
      y|yes) echo -e "${GREEN}${CHECK} Confirmed${NC}\n"; return 0 ;;
      n|no)  echo -e "${YELLOW}${INFO} Skipped${NC}\n"; return 1 ;;
      *)     echo -e "   ${RED}${CROSS} Invalid input '${yn}'. Enter 'y' for yes or 'n' for no ${BOLD}${hint}${NC}" ;;
    esac
  done
}

# Back up a config file with timestamp. No-op if file doesn't exist.
backup_config(){
  local config_file="$1"
  if [[ ! -f "$config_file" ]]; then
    return 0
  fi
  local backup_file
  backup_file="${config_file}.backup.$(date +%Y%m%d-%H%M%S)"
  cp "$config_file" "$backup_file"
  success "Config backed up to $(basename "$backup_file")"
}

# Selective config import: decode saved config, show top-level YAML keys,
# let user exclude some, write filtered result to output file.
selective_config_import(){
  local raw_b64="$1" output_file="$2" temp_config temp_excluded
  temp_config=$(mktemp)
  temp_excluded=$(mktemp)
  printf '%s' "$raw_b64" | base64 -d > "$temp_config"

  python3 scripts/config_merge.py selective "$temp_config" "$output_file" "$temp_excluded"
  rm -f "$temp_config" "$temp_excluded"
}

# Merge remote config into local config interactively.
# Shows per-key diff: unchanged keys auto-keep, changed keys prompt L/R,
# new remote keys prompt A/S. Local-only keys always kept.
merge_config_import(){
  local raw_b64="$1"
  local local_file="$2"
  local temp_remote
  temp_remote=$(mktemp)
  printf '%s' "$raw_b64" | base64 -d > "$temp_remote"

  python3 scripts/config_merge.py merge "$local_file" "$temp_remote" "$local_file"
  rm -f "$temp_remote"
}

# gh as the primary account, whichever account gh has active. The config repo is private to
# the primary, and the active account is not trusted to still be it: a gh-<alias> wrapper
# switches to its account and then to the SAVED default, not back to what was active.
gh_primary(){
  local token
  if ! token="$(gh auth token --hostname github.com --user "$primary_gh_username" 2>/dev/null)"; then
    echo "could not read ${primary_gh_username}'s gh token (gh auth token --user ${primary_gh_username} failed)" >&2
    return 1
  fi
  GH_TOKEN="$token" gh "$@"
}

# config_repo_read <repo> <path> <jq> — reads repos/<repo>[/contents/<path>] as the primary
# into config_repo_value. Returns 1, quietly, when GitHub answers 404; stops the run on any
# other failure, so an expired token or a network fault never reads as "not there". Called
# in the main shell, never in $( ), so that stop is a stop.
config_repo_read(){
  local repo="$1" path="$2" jq_filter="$3" endpoint shown err_file err
  endpoint="repos/${repo}${path:+/contents/${path}}"
  shown="github.com/${repo}${path:+/${path}}"
  config_repo_value=""
  err_file="$(mktemp)"
  if config_repo_value="$(gh_primary api "$endpoint" --jq "$jq_filter" 2>"$err_file")"; then
    rm -f "$err_file"
    return 0
  fi
  err="$(<"$err_file")"
  rm -f "$err_file"
  config_repo_value=""
  if [[ "$err" == *"HTTP 404"* ]]; then
    return 1
  fi
  fatal "Config repo" "could not read ${shown} as ${primary_gh_username}" "gh said: ${err}"
}

config_repo_exists(){
  config_repo_read "$1" "" '.name'
}

# Push local config to the per-host path in the config repo.
# Uses GitHub Contents API (create or update). The file holds PII and the vault, so it goes
# to gh as a request body file (mktemp, mode 600), never as an argument any user can read.
push_config_to_repo(){
  local config_file="$1" repo="$2" path="$3" host_label="$4"

  # The existing file's sha is needed to update it; a 404 means a first create.
  local existing_sha=""
  if config_repo_read "$repo" "$path" '.sha'; then
    existing_sha="$config_repo_value"
  fi

  local body_file out
  body_file="$(mktemp)"
  if ! out="$(python3 -c '
import base64, json, sys
config_file, message, sha = sys.argv[1:4]
with open(config_file, "rb") as handle:
    body = {"message": message, "content": base64.b64encode(handle.read()).decode("ascii")}
if sha:
    body["sha"] = sha
json.dump(body, sys.stdout)
' "$config_file" "Update config from ${host_label}" "$existing_sha" 2>&1 >"$body_file")"; then
    rm -f "$body_file"
    fatal "Save config" "could not build the upload for ${config_file}" "python said: ${out}"
  fi
  if ! out="$(gh_primary api "repos/${repo}/contents/${path}" --method PUT --input "$body_file" --silent 2>&1)"; then
    rm -f "$body_file"
    fatal "Save config" "could not save ${path} to github.com/${repo} as ${primary_gh_username}" "gh said: ${out}"
  fi
  rm -f "$body_file"
}

# Prompt for GitHub username(s) and write github_accounts YAML block to stdout.
# All user-facing prompts go to stderr so stdout is clean YAML for redirection.
prompt_github_accounts_yaml(){
  # Headless backstop (fail LOUD, never hang) — see confirm(). Headless builds the
  # github_accounts block from RUN_BASH_GITHUB_ACCOUNTS, so it must never prompt here.
  [[ "${HEADLESS:-}" == "true" ]] && hl_abort "unattended GitHub-accounts prompt reached" \
    "headless reached the interactive GitHub username prompt" \
    "the headless path must build github_accounts from RUN_BASH_GITHUB_ACCOUNTS — a missing wiring here is a run.bash bug"
  printf '%b\n' "\n${CYAN}${ARROW}${NC} Enter your GitHub username(s)" "   These are the usernames you log into github.com with." \
    "   For multiple accounts, prefix each with a short alias and colon." "" \
    "   ${BOLD}One account:${NC}      johndoe" \
    "   ${BOLD}Multiple accounts:${NC} personal:johndoe,work:johndoe-corp" 1>&2
  local github_accounts_raw _account_count _has_unaliased _alias _username _valid
  # Re-prompt until the entry validates — a malformed accounts string must NOT
  # kill the run (it used to `exit 1` on a missing alias or a duplicate alias).
  while true; do
    github_accounts_raw="$(promptForValue 'GitHub username(s), comma separated')"

    # M3: grep -c exits 1 (and prints 0) when there are no non-blank lines, e.g.
    # the user typed only commas/spaces. Under set -e + pipefail that non-zero
    # would kill the installer. Capture without aborting so the validation below
    # re-prompts instead.
    if ! _account_count=$(printf '%s' "$github_accounts_raw" | tr ',' '\n' | grep -c '[^[:space:]]'); then
      _account_count=0
    fi
    # Defect 2: comma/space-only input (e.g. ',' or ',,,') yields zero real
    # entries. Without this guard it would pass validation and write a bare
    # `github_accounts:` map with no entries, then gh-account-setup.bash would run
    # against an empty mapping. Re-prompt for at least one real account.
    if (( _account_count < 1 )); then
      error "Enter at least one account as alias:username (or a bare username)" 1>&2
      echo -e "   You entered: ${BOLD}${github_accounts_raw}${NC}" 1>&2
      continue
    fi
    _has_unaliased=false
    while IFS= read -r pair; do
      pair="${pair// /}"
      [[ -z "$pair" ]] && continue
      if [[ "$pair" != *":"* ]]; then
        _has_unaliased=true
      fi
    # One entry per line by expansion, so no process feeds the loop to fail unseen (#295).
    done <<<"${github_accounts_raw//,/$'\n'}"

    if [[ "$_has_unaliased" == "true" ]] && [[ "$_account_count" -gt 1 ]]; then
      error "Multiple accounts require aliases. Use format: alias:username,alias:username" 1>&2
      echo -e "   You entered: ${BOLD}${github_accounts_raw}${NC}" 1>&2
      echo -e "   Example:     ${BOLD}personal:user1,work:user2${NC}" 1>&2
      continue
    fi

    _valid=true
    declare -A _seen_aliases=()
    while IFS= read -r pair; do
      pair="${pair// /}"
      if [[ "$pair" == *":"* ]]; then
        _alias="${pair%%:*}"
        _username="${pair##*:}"
      elif [[ -n "$pair" ]]; then
        _alias="personal"
        _username="$pair"
      else
        continue
      fi
      # Defect 1: an empty alias (e.g. ':johndoe' or 'a,:b') would make
      # ${_seen_aliases[$_alias]:-} a bash 5.2 'bad array subscript' FATAL error
      # that kills the shell even inside this if. Reject and re-prompt instead.
      if [[ -z "$_alias" ]]; then
        error "Empty alias in '${pair}' — use the format alias:username" 1>&2
        _valid=false
        break
      fi
      # Defect 2 (username side): an entry like 'alias:' has no username. Reject.
      if [[ -z "$_username" ]]; then
        error "Empty username in '${pair}' — use the format alias:username" 1>&2
        _valid=false
        break
      fi
      if [[ -n "${_seen_aliases[$_alias]:-}" ]]; then
        error "Duplicate alias '${_alias}' — each account needs a unique alias" 1>&2
        _valid=false
        break
      fi
      _seen_aliases[$_alias]=1
    done <<<"${github_accounts_raw//,/$'\n'}"
    [[ "$_valid" == "true" ]] && break
  done

  # Output clean YAML to stdout
  printf '# GitHub CLI accounts — to add more later: scripts/gh-account-setup.bash --add=alias:username\n'
  printf 'github_accounts:\n'
  while IFS= read -r pair; do
    pair="${pair// /}"
    if [[ "$pair" == *":"* ]]; then
      printf '  %s: "%s"\n' "${pair%%:*}" "${pair##*:}"
    elif [[ -n "$pair" ]]; then
      printf '  personal: "%s"\n' "$pair"
    fi
  done <<<"${github_accounts_raw//,/$'\n'}"
}

# Function to sanitize sensitive data from error logs
sanitize_error_log(){
  local log_content="$1"
  local sanitized="$log_content"
  
  # Remove potential API keys, tokens, and secrets
  sanitized=$(echo "$sanitized" | sed -E 's/(api[_-]?key|token|secret|password|passwd|pwd)[[:space:]]*[:=][[:space:]]*[^[:space:]]+/\1=***REDACTED***/gi')
  
  # Remove email addresses
  sanitized=$(echo "$sanitized" | sed -E 's/[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}/***EMAIL***/g')
  
  # Remove IP addresses
  sanitized=$(echo "$sanitized" | sed -E 's/[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}/***IP***/g')
  
  # Remove SSH key fingerprints
  sanitized=$(echo "$sanitized" | sed -E 's/SHA256:[a-zA-Z0-9+/]+/SHA256:***FINGERPRINT***/g')
  
  # Remove home directory paths with actual username
  local current_user
  current_user="$(whoami)"
  # shellcheck disable=SC2001
  sanitized=$(echo "$sanitized" | sed "s|/home/$current_user|/home/***USER***|g")

  # Remove vault passwords and encrypted content
  # shellcheck disable=SC2016
  sanitized=$(echo "$sanitized" | sed -E 's/\$ANSIBLE_VAULT;[^[:space:]]+/\$ANSIBLE_VAULT;***ENCRYPTED***/g')
  
  echo "$sanitized"
}

# Function to create GitHub issue for failed playbook
create_github_issue(){
  local playbook_name="$1" exit_code="$2" error_log=""
  local fedora_version branch commit kernel sanitized_log prefix
  
  printf '%b\n' "\n${YELLOW}${BOLD}${BUG} Playbook Failure Detected${NC}" "${YELLOW}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  
  # Check if we're in the git repo and have gh CLI
  if ! prefix="$(git -C "$PWD" rev-parse --show-prefix 2>&1)" || [[ -n "$prefix" ]]; then
    error "$PWD is not the top level of a git checkout: ${prefix}. Cannot create issue."
    return 1
  fi
  
  if ! command -v gh &> /dev/null; then
    error "GitHub CLI not found. Cannot create issue."
    return 1
  fi
  
  # Get system information
  # Note: hostname is deliberately NOT collected — it is a "Never Commit" item
  # (CLAUDE/SecurityRules.md) and the issue body is posted to a PUBLIC tracker.
  fedora_version=$(grep "^VERSION_ID=" /etc/os-release | cut -d= -f2)
  branch=$(git -C "$PWD" branch --show-current)
  commit=$(git -C "$PWD" rev-parse --short HEAD)
  kernel=$(uname -r)
  
  # Ask user to paste error output
  printf '%b\n' "\n${CYAN}${ARROW} Please copy and paste the relevant error output from above${NC}" "${YELLOW}${INFO} Paste the error, then press Ctrl+D when done:${NC}\n"
  error_log=$(cat)
  
  # Sanitize the error log
  info "Sanitizing error log for sensitive data..."
  sanitized_log=$(sanitize_error_log "$error_log")
  
  # If Claude Code is available, use it for enhanced sanitization.
  #
  # FAIL CLOSED: the issue body is posted to a PUBLIC tracker. When `claude` is
  # installed it is the strong sanitiser and the regex pass alone is known to miss
  # things (git remote URLs, bare tokens). So if Claude is present but its
  # sanitisation produces no output (empty result or non-zero exit), we ABORT the
  # issue-creation flow rather than silently downgrading to regex-only output.
  # The regex-only path is taken ONLY when `claude` is genuinely not installed,
  # and even then the explicit confirmation below still gates the post. claude
  # runs through cc-claude; a missing cc-claude fails closed.
  if command -v claude >/dev/null; then
    info "Using Claude Code for enhanced sensitive data removal..."
    local temp_file
    temp_file=$(mktemp)
    echo "$sanitized_log" > "$temp_file"

    # Ask Claude to sanitize the log further. Capture exit status explicitly so a
    # failure is surfaced rather than hidden behind a fallback default.
    # M5: under set -e a failing `claude` aborts before `claude_status=$?` can
    # capture it, so the fail-closed check below never runs. Seed 0 and capture
    # the real status with `|| claude_status=$?` so the assignment always runs.
    local claude_sanitized claude_status=0
    claude_sanitized=$(/var/local/claude-code/cc-claude "Please remove any potentially sensitive information from this error log including passwords, API keys, tokens, personal data, private URLs, or system-specific paths that shouldn't be shared publicly. Return ONLY the sanitized version of the log, preserving the error messages and structure but with sensitive data replaced with placeholders like ***REDACTED***:\n\n$(cat "$temp_file")") || claude_status=$?
    rm -f "$temp_file"

    if [[ "$claude_status" -ne 0 || -z "$claude_sanitized" ]]; then
      error "Claude Code sanitization failed (exit $claude_status, empty result)."
      error "Refusing to post to the PUBLIC tracker with regex-only sanitization."
      error "Sanitize the log manually and create the issue yourself, or re-run when Claude is working."
      return 1
    fi

    # Use Claude's sanitized version
    sanitized_log="$claude_sanitized"
    success "Claude Code: Additional sensitive data removed"

    # Optional: Show what Claude changed
    if [[ "${VERBOSE:-}" == "true" ]]; then
      info "Claude Code sanitization applied"
    fi
  fi
  
  # Prepare issue title and body
  local issue_title
  issue_title="[Automated] Playbook failure: $(basename "$playbook_name") on Fedora $fedora_version"
  
  local issue_body
  issue_body="## Playbook Failure Report

### Environment
- **OS**: Fedora $fedora_version
- **Branch**: $branch
- **Commit**: $commit
- **Kernel**: $kernel
- **Date**: $(date -u +"%Y-%m-%d %H:%M:%S UTC")

### Failed Playbook
\`\`\`
$playbook_name
\`\`\`

### Exit Code
$exit_code

### Error Output
<details>
<summary>Click to expand error log</summary>

\`\`\`
$sanitized_log
\`\`\`

</details>

### Steps to Reproduce
1. Fresh Fedora $fedora_version installation
2. Run \`./run.bash\`
3. Playbook fails at: $playbook_name

### Additional Context
_This issue was automatically generated. The error log has been sanitized to remove potentially sensitive information._

---
_Generated by fedora-desktop automated error reporting_"
  
  # Show the FULL preview to user before posting to the PUBLIC tracker.
  # The body is also written to a temp file so the user can review/edit it out of
  # band; nothing is truncated (a truncated preview could hide pasted secrets that
  # would then be posted unseen).
  local preview_file
  preview_file=$(mktemp)
  echo "$issue_body" > "$preview_file"

  echo -e "\n${CYAN}${BOLD}Issue Preview${NC}"
  echo -e "${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
  echo -e "${BOLD}Title:${NC} $issue_title\n"
  echo -e "${BOLD}Body (full — review carefully before confirming):${NC}"
  echo "$issue_body"
  printf '%b\n' "\n${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}" "${INFO} Full body also saved for review at: $preview_file\n"

  # Ask for confirmation
  if confirm "Do you want to create this GitHub issue? (posts to the PUBLIC tracker)" n; then
    info "Creating GitHub issue..."
    
    # Create the issue
    local issue_url
    if issue_url=$(${GH_REPO:-gh} issue create \
      --title "$issue_title" \
      --body "$issue_body" \
      --label "bug" \
      --label "automated" \
      2>&1); then
      success "Issue created successfully!"
      echo -e "${GREEN}${ARROW} View issue: $issue_url${NC}"
      return 0
    else
      error "Failed to create issue: $issue_url"
      return 1
    fi
  else
    info "Issue creation cancelled"
    return 0
  fi
}

# play_lock_take <what> — take the one lock every play run on this host shares
# (helpers/play_lock/lock.py, Plan 00137 T1.4), waiting up to 30 minutes for another run that
# holds it and exiting 75 if it is still held (Plan 00201 Task 2.19). Held on a descriptor this shell keeps open, so it lasts exactly as long as this run.
# A caller that already holds it (the unattended cycle) delegates it through
# FEDORA_DESKTOP_PLAY_LOCK_FD and an inherited descriptor; that claim is PROVEN before it is
# trusted, and a claim that fails is an error rather than a reason to take a second lock.
# Must run from the checkout root: the helper is `python3 -m helpers.play_lock.lock`.
play_lock_take(){
  local _what="$1" _path _self
  _self="$(id -un)"
  if [[ -n "${FEDORA_DESKTOP_PLAY_LOCK_FD:-}" ]]; then
    if python3 -m helpers.play_lock.lock held --user "$_self"; then
      return 0
    fi
    fatal "play lock" "FEDORA_DESKTOP_PLAY_LOCK_FD claims a held play lock and it is not one (see above)" \
      "unset it, or run this from the process that holds the lock"
  fi
  if ! _path="$(python3 -m helpers.play_lock.lock path --user "$_self")"; then
    fatal "play lock" "the shared play lock cannot be used safely (see above)" \
      "it lives in this user's runtime directory (\$XDG_RUNTIME_DIR, else /run/user/\$UID); log in, or enable linger"
  fi
  exec {PLAY_LOCK_FD}<>"$_path"
  python3 -m helpers.play_lock.lock wait --fd "$PLAY_LOCK_FD" --user "$_self" || exit $?
  printf 'pid=%s what=%s since=%s\n' "$BASHPID" "$_what" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$_path"
}

# Function to run playbook with option to create issue on failure
run_playbook_with_issue_option(){
  local playbook="$1"
  local name="$2"
  local -a extra_args=("${@:3}")   # forwarded verbatim to ansible-playbook (single-play mode)
  local exit_code=0
  
  echo -e "\n${CYAN}${ARROW} Running: $name${NC}"
  
  # Run playbook normally with full colors.
  # B2: callers run this under errexit, so a failing "$playbook" would abort the
  # whole installer before exit_code=$? could capture it — bypassing the
  # issue-reporting UX below. Seed 0 and capture with `|| exit_code=$?` so the
  # failure is handled here instead of killing the run.
  # -k ignores any cached sudo timestamp, so this is true ONLY for genuine
  # passwordless (NOPASSWD) sudo. Without -k, an earlier `sudo` in this run
  # leaves a cached ticket that makes this pass, skipping --ask-become-pass —
  # but ansible become runs in its own tty (Fedora tty_tickets) and can't use
  # that cache, so it fails with "premature end of stream waiting for become
  # success". Detecting real NOPASSWD here routes password sudo to --ask-become-pass.
  #
  # Plan 00073 D3 adds the third branch FIRST: a non-empty HL_SUDO_OPTS means a headless
  # run resolved a sudo password in preflight, so hand Ansible the same 0600 file via its
  # native --become-password-file (non-interactive; --ask-become-pass would hang with no
  # TTY). Checked before the probe so `sudo -k` never runs on that path and never discards
  # the timestamp the preflight probe just established.
  local _sudo_probe=""
  # ansible-playbook explicitly, never the play file: its shebang re-enters run.bash.
  if [[ "${#HL_SUDO_OPTS[@]}" -gt 0 ]]; then
    ansible-playbook "$playbook" --become-password-file "$HL_SUDO_PW_FILE" "${extra_args[@]}" || exit_code=$?
  elif _sudo_probe="$(sudo -k -n true 2>&1)"; then
    ansible-playbook "$playbook" "${extra_args[@]}" || exit_code=$?
  else
    info "sudo needs a password — Ansible will prompt for it (sudo: ${_sudo_probe:-a password is required})"
    ansible-playbook "$playbook" --ask-become-pass "${extra_args[@]}" || exit_code=$?
  fi
  
  if [[ $exit_code -eq 0 ]]; then
    success "Completed: $name"
    return 0
  else
    error "Failed: $name (exit code: $exit_code)"
    
    # Offer to create GitHub issue (posts to the PUBLIC tracker — default No). --yes means
    # nobody is there to answer, and RUN_BASH_OFFER_ISSUE=0 means a batch runs this play
    # (CLAUDE/Plan/meta-deploy.bash), where a prompt would hold every later unit; neither
    # is offered. A consumer box has no GitHub account, so it is told where the log is instead.
    if [[ "$CONSUMER_BOX" == "true" ]]; then
      echo -e "${YELLOW}${ARROW} The log of this run is the output above (it is not saved to a file); it names the task that failed. Fix what it says and run this again, or report it at https://github.com/LongTermSupport/fedora-desktop/issues${NC}" >&2
    elif [[ "$HEADLESS" != "true" && "${ASSUME_YES:-}" != "true" && "${RUN_BASH_OFFER_ISSUE:-1}" != "0" ]] \
        && confirm "Would you like to create a GitHub issue for this failure? (posts to the PUBLIC tracker)" n; then
      create_github_issue "$playbook" "$exit_code" || warning "The GitHub issue was not created (status $?)" >&2
    fi

    return $exit_code
  fi
}

# run_playbook <play> — one optional play (the menus, the headless list, --rerun's and
# --changed's optional part). The plays are independent, so a failure (already reported by the
# runner) is recorded for optional_summary and the next one runs. A play ended by a signal, or
# by Ctrl-C (Ansible's exit 99, "User interrupted execution"), stops the run at once.
run_playbook() {
  local _rc=0
  run_playbook_with_issue_option "$1" "$(basename "$1" .yml)" || _rc=$?
  OPTIONAL_RESULTS+=("${_rc} ${1#"$PWD"/}")
  if [[ $_rc -eq 99 || $_rc -gt 128 ]]; then
    optional_summary "$_rc"
  fi
}

# optional_summary [stop-status] — on stderr, what happened to every optional play run_playbook
# ran, and how to retry those that did not install. Exits with the stop status when given, else
# 1 when any failed; returns when every play installed (or none ran).
optional_summary() {
  local _entry _rc _play _failed=0
  [[ ${#OPTIONAL_RESULTS[@]} -gt 0 ]] || return 0
  echo -e "\n${BOLD}Optional plays: what happened${NC}" >&2
  for _entry in "${OPTIONAL_RESULTS[@]}"; do
    _rc="${_entry%% *}" _play="${_entry#* }"
    if [[ "$_rc" -eq 0 ]]; then
      echo -e "  ${GREEN}${CHECK}${NC} ${_play}: installed" >&2
    elif [[ "$_rc" -eq 99 || "$_rc" -gt 128 ]]; then
      echo -e "  ${RED}${CROSS}${NC} ${_play}: stopped part way (exit ${_rc}); nothing after it was run" >&2
    else
      _failed=$((_failed + 1))
      echo -e "  ${RED}${CROSS}${NC} ${_play}: failed (exit ${_rc}); its output is above, and retry it alone from ${PWD}: ./run.bash ${_play}" >&2
    fi
  done
  [[ -z "${1:-}" ]] || exit "$1"
  [[ "$_failed" -eq 0 ]] && return 0
  error "${_failed} of ${#OPTIONAL_RESULTS[@]} optional play(s) failed; or choose them again from the menu: ./run.bash --optional-only" >&2
  exit 1
}

# ── changed plays: every play whose inputs changed since it ran here, then exit ───────
# Plan 00141. helpers/play_ledger/changed_plays.py decides which plays: its marker lines
# are the whole answer, and one it cannot give (exit 2) runs nothing. Each play then runs
# through the same runner as a single play, under one play lock, in the judge's order.
#
# --rerun (Plan 00141) shares the preflight, the judge call, the checkout gate and
# the run loop below; it differs only in who picks the plays (the operator, from a menu).

# play_preflight <flag or playbook path> — the refusals --changed, --rerun and a single play
# share. Each runs from run.bash's own checkout (_play_repo), which a streamed run.bash (the
# README curl install) does not have.
play_preflight(){
  local _flag="$1" _what="${1#--} plays"
  [[ "$_flag" == --* ]] || _what="single play"
  if [[ "$_flag" == --* && (-n "$PLAY_PATH" || "$OPTIONAL_ONLY" == "true") ]]; then
    fatal "$_what" "${_flag} takes no playbook path and no --optional-only" \
      "run ./run.bash ${_flag} on its own"
  fi
  if [[ -z "${BASH_SOURCE[0]:-}" || ! -f "${BASH_SOURCE[0]}" ]]; then
    fatal "$_what" "run.bash is being streamed, not run from a checkout" \
      "cd into the fedora-desktop checkout and run ./run.bash ${_flag}"
  fi
  _play_repo="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
  cd "$_play_repo" || fatal "$_what" "cannot cd into ${_play_repo}" "check the checkout"
  if ! command -v ansible-playbook >/dev/null; then
    fatal "$_what" "ansible-playbook not found on PATH" \
      "run ./run.bash once (it installs ansible via pipx), and do not run it under sudo"
  fi
}

# checkout_gate <checkout> — every path that runs a play calls it first: a play deployed from a
# checkout that is dirty, or not level with its upstream after a fetch, deploys code the remote
# does not hold (R78), so it is refused unless --force. The judgement, and the message naming
# the cause and its fix, is src-go/cmd/checkout-gate; its refusal ends run.bash with its status
# under set -e (go-tool execs it in this subshell).
checkout_gate(){
  (source "$1/scripts/lib/go-tool.bash" && run_go_command checkout-gate "${FORCE_ARGS[@]}" "$1" "${RUN_ARGV[@]}")
}

# play_batch_run <what> <adjective> <play>… — under one play lock, each play through the
# single-play runner in the order given; the first failed main play stops the run and is its
# exit status, while an optional play runs as the menus run one (run_playbook). Always exits.
play_batch_run(){
  local _what="$1" _adjective="$2"
  shift 2
  local -a _plays=("$@")
  local _i _play _rc
  play_lock_take "$_what"
  for _i in "${!_plays[@]}"; do
    _play="${_plays[$_i]}"
    if [[ "$_play" == playbooks/imports/optional/* ]]; then
      run_playbook "$_play"
      continue
    fi
    _rc=0
    run_playbook_with_issue_option "$_play_repo/$_play" "$(basename "$_play" .yml)" || _rc=$?
    if [[ "$_rc" -ne 0 ]]; then
      error "Stopped: ${_play} failed (exit code: ${_rc})"
      if [[ $((_i + 1)) -lt ${#_plays[@]} ]]; then
        printf '     Not run: %s\n' "${_plays[@]:$((_i + 1))}"
      fi
      exit "$_rc"
    fi
  done
  optional_summary
  success "All ${#_plays[@]} ${_adjective} play(s) ran"
  exit 0
}

if [[ "$ASSUME_YES" == "true" && "$CHANGED_PLAYS" != "true" ]]; then
  fatal "--yes" "--yes only answers the question --changed asks" \
    "run ./run.bash --changed --yes; --rerun's pick is its own answer"
fi

if [[ "$CHANGED_PLAYS" == "true" ]]; then
  if [[ "$RERUN_PLAYS" == "true" ]]; then
    fatal "changed plays" "--changed and --rerun are mutually exclusive" \
      "--rerun lists every play and lets you pick; --changed runs the changed ones"
  fi
  play_preflight --changed
  if ! _changed_out="$(python3 -m helpers.play_ledger.changed_plays --repo-root "$_play_repo")"; then
    fatal "changed plays" "could not work out which plays changed, so none is run (see above)" \
      "fix what the message above names, then run ./run.bash --changed again"
  fi
  _changed_run=() _changed_blind=() _changed_gone=() _changed_unseen=() _changed_unjudged=()
  while IFS= read -r _changed_line; do
    [[ -n "$_changed_line" ]] || continue
    case "$_changed_line" in
      "RUN "*) _changed_run+=("${_changed_line#RUN }") ;;
      "UNRESOLVED "*) _changed_blind+=("${_changed_line#UNRESOLVED }") ;;
      "GONE "*) _changed_gone+=("${_changed_line#GONE }") ;;
      "UNSEEN "*) _changed_unseen+=("${_changed_line#UNSEEN }") ;;
      "UNJUDGED "*) _changed_unjudged+=("${_changed_line#UNJUDGED }") ;;
      *)
        fatal "changed plays" "the changed-plays helper printed a line run.bash does not know: ${_changed_line}" \
          "run.bash and helpers/play_ledger/changed_plays.py disagree; update the checkout"
        ;;
    esac
  done <<<"$_changed_out"
  [[ ${#_changed_blind[@]} -eq 0 ]] || printf '%s\n' "${YELLOW@E}${WARN} Cannot tell whether these changed: each holds a reference that cannot be followed.${NC@E}" "${_changed_blind[@]/#/     }" "   Run one by name if you have changed what it references: ./run.bash <playbook>.yml"
  [[ ${#_changed_gone[@]} -eq 0 ]] || printf '%b\n' "${YELLOW}${WARN} These plays ran here and are no longer in the checkout, so they are not run:${NC}" "${_changed_gone[@]/#/     }"
  # Issues #323, #711: plays with no ledger record that nothing here shows ran (no evidence either way); a count, then the names on one line.
  [[ ${#_changed_unseen[@]} -eq 0 ]] || printf '%b\n    %s\n' "${YELLOW}${WARN} ${#_changed_unseen[@]} play(s) have no ledger record here and no file they deploy was found here, which is no evidence either way (packages and services are not looked at); they are not run:${NC}" "$(printf ' %s' "${_changed_unseen[@]##*/}")"
  [[ ${#_changed_unjudged[@]} -eq 0 ]] || printf '%b\n    %s\n' "${YELLOW}${WARN} ${#_changed_unjudged[@]} play(s) have no ledger record here and deploy no file that can be looked for, so whether they ran here cannot be told and they are not run:${NC}" "$(printf ' %s' "${_changed_unjudged[@]##*/}")"
  if [[ ${#_changed_run[@]} -eq 0 ]]; then
    success "No play has changed since it last ran here"
    exit 0
  fi
  printf '%b\n' "\n${CYAN}${ARROW}${NC} ${#_changed_run[@]} play(s) changed since they last ran here:" "${_changed_run[@]/#/     }"
  checkout_gate "$_play_repo"
  if [[ "$ASSUME_YES" != "true" ]] && ! confirm "Run them now, in this order?" n; then
    exit 0
  fi
  play_batch_run "run.bash --changed" changed "${_changed_run[@]}"
fi

# ── rerun: list every play run here, let the operator pick, run the pick, then exit ───
# Plan 00141. The same ledger and judgement as --changed (helpers/play_ledger/changed_plays.py
# --all), shown as a numbered menu with the plays that need to run again marked. The pick
# is the confirmation: nothing runs until the operator names it, and the plays run in menu
# order (playbook-main.yml order, optional plays last), stopping at the first failure.
if [[ "$RERUN_PLAYS" == "true" ]]; then
  play_preflight --rerun
  checkout_gate "$_play_repo"
  if ! _rerun_out="$(python3 -m helpers.play_ledger.changed_plays --repo-root "$_play_repo" --all)"; then
    fatal "rerun plays" "could not read which plays have run here, so none is offered (see above)" \
      "fix what the message above names, then run ./run.bash --rerun again"
  fi
  _rerun_plays=() _rerun_states=() _rerun_gone=()
  while IFS= read -r _rerun_line; do
    [[ -n "$_rerun_line" ]] || continue
    case "$_rerun_line" in
      "PLAY "*)
        _rerun_rest="${_rerun_line#PLAY }"
        _rerun_states+=("${_rerun_rest%% *}")
        _rerun_plays+=("${_rerun_rest#* }")
        ;;
      "GONE "*) _rerun_gone+=("${_rerun_line#GONE }") ;;
      *)
        fatal "rerun plays" "the changed-plays helper printed a line run.bash does not know: ${_rerun_line}" \
          "run.bash and helpers/play_ledger/changed_plays.py disagree; update the checkout"
        ;;
    esac
  done <<<"$_rerun_out"
  if [[ ${#_rerun_gone[@]} -gt 0 ]]; then
    printf '%b\n' "${YELLOW}${WARN} These plays ran here and are no longer in the checkout, so they are not offered:${NC}" "${_rerun_gone[@]/#/     }"
  fi
  if [[ ${#_rerun_plays[@]} -eq 0 ]]; then
    success "No play has run on this machine yet, so there is nothing to re-run"
    exit 0
  fi
  _rerun_stale=()
  echo -e "\n${CYAN}${ARROW}${NC} Plays of this checkout on this machine (${YELLOW}*${NC} = has to run again):"
  for _i in "${!_rerun_plays[@]}"; do
    case "${_rerun_states[$_i]}" in
      stale)      _rerun_mark="*" _rerun_word="changed since it last ran here" ;;
      failed)     _rerun_mark="*" _rerun_word="its last run failed" ;;
      unrecorded) _rerun_mark="*" _rerun_word="no run of it is recorded here; files it deploys show it ran" ;;
      unseen)     _rerun_mark=" " _rerun_word="no record here; no file of it found, no evidence either way" ;;
      unjudged)   _rerun_mark=" " _rerun_word="no record here; whether it ran here cannot be told" ;;
      unresolved) _rerun_mark=" " _rerun_word="cannot tell whether it changed" ;;
      current)    _rerun_mark=" " _rerun_word="unchanged since it last ran here" ;;
      *)
        fatal "rerun plays" "the changed-plays helper printed a state run.bash does not know: ${_rerun_states[$_i]}" \
          "run.bash and helpers/play_ledger/changed_plays.py disagree; update the checkout"
        ;;
    esac
    [[ "$_rerun_mark" == "*" ]] && _rerun_stale+=("$_i")
    printf '  %s %2d) %s — %s\n' "$_rerun_mark" "$((_i + 1))" "${_rerun_plays[$_i]}" "$_rerun_word"
  done
  echo -e "\n   Pick plays by number, e.g. ${BOLD}3${NC} or ${BOLD}1 4${NC}; ${BOLD}a${NC} = every play marked *; ${BOLD}q${NC} = quit."
  _rerun_tries=0 _rerun_max_tries=3
  while true; do
    if ! read -rp "   Your choice: " _rerun_answer; then
      echo >&2
      error "No input — nothing was run."
      exit 1
    fi
    _rerun_picked=()
    _rerun_bad=""
    # IFS is narrowed for the whole script; an answer is split on blanks, whatever it is.
    IFS=$' \t' read -ra _rerun_words <<<"${_rerun_answer//,/ }"
    if [[ ${#_rerun_words[@]} -eq 0 ]]; then
      _rerun_bad="Type a number, several numbers, a or q."
    elif [[ "${_rerun_words[0],,}" == "q" || "${_rerun_words[0],,}" == "quit" ]]; then
      if [[ ${#_rerun_words[@]} -gt 1 ]]; then
        _rerun_bad="q quits on its own; it cannot be combined with a number."
      else
        echo -e "${YELLOW}${INFO} Nothing was run${NC}"
        exit 0
      fi
    elif [[ "${_rerun_words[0],,}" == "a" || "${_rerun_words[0],,}" == "all" ]]; then
      if [[ ${#_rerun_words[@]} -gt 1 ]]; then
        _rerun_bad="a means every play marked *; it cannot be combined with a number."
      elif [[ ${#_rerun_stale[@]} -eq 0 ]]; then
        _rerun_bad="No play is marked *, so a has nothing to pick. Type a number, or q."
      else
        _rerun_picked=("${_rerun_stale[@]}")
      fi
    else
      declare -A _rerun_seen=()
      for _rerun_word in "${_rerun_words[@]}"; do
        # No leading zero, so the number reads as decimal with no 10# (which blinds semgrep, #317).
        if [[ ! "$_rerun_word" =~ ^[1-9][0-9]*$ ]] || (( _rerun_word > ${#_rerun_plays[@]} )); then
          _rerun_bad="'${_rerun_word}' is not a choice: use numbers from 1 to ${#_rerun_plays[@]}, a or q."
          break
        fi
        _rerun_seen[$((_rerun_word - 1))]=1
      done
      if [[ -z "$_rerun_bad" ]]; then
        for _i in "${!_rerun_plays[@]}"; do
          [[ -n "${_rerun_seen[$_i]:-}" ]] && _rerun_picked+=("$_i")
        done
      fi
    fi
    if [[ -z "$_rerun_bad" ]]; then
      break
    fi
    _rerun_tries=$((_rerun_tries + 1))
    echo -e "   ${RED}${CROSS} ${_rerun_bad}${NC}" >&2
    if [[ "$_rerun_tries" -ge "$_rerun_max_tries" ]]; then
      error "Giving up after ${_rerun_max_tries} unusable answers — nothing was run."
      exit 1
    fi
  done
  _rerun_run=()
  for _i in "${_rerun_picked[@]}"; do
    _rerun_run+=("${_rerun_plays[$_i]}")
  done
  echo -e "\n${CYAN}${ARROW}${NC} Running ${#_rerun_run[@]} play(s), in this order:"
  printf '     %s\n' "${_rerun_run[@]}"
  play_batch_run "run.bash --rerun" selected "${_rerun_run[@]}"
fi

# ── single play: run ONE play through the become-aware runner above, then exit ─────
# The runner is the only thing that knows whether this box wants --ask-become-pass,
# nothing, or a headless password file, so a play run outside it dies on password
# sudo with "a password is required". Dispatch happens here, after the runner is
# defined and before any install step, so nothing below (self-update, dnf, git
# pulls, the version check) runs for a single play.
if [[ -n "$PLAY_PATH" ]]; then
  if [[ "$OPTIONAL_ONLY" == "true" ]]; then
    fatal "single play" "a playbook path and --optional-only are mutually exclusive" "pass one or the other"
  fi
  # Unattended, PATH is whatever a timer or a root caller's runuser left, which need not
  # include the pipx shim directory ansible lives in. Put it first rather than hope —
  # unless the caller pinned the ansible it trusts (the self-update cycle pins a root-owned
  # system ansible-core): then PATH is left as given and must resolve to exactly that file.
  if [[ "$HEADLESS" == "true" && -n "${RUN_BASH_ANSIBLE_PLAYBOOK:-}" ]]; then
    if [[ "$RUN_BASH_ANSIBLE_PLAYBOOK" != /* ]]; then
      fatal "single play" "RUN_BASH_ANSIBLE_PLAYBOOK='${RUN_BASH_ANSIBLE_PLAYBOOK}' is not an absolute path" \
        "name the exact ansible-playbook file the play must run, e.g. /usr/bin/ansible-playbook"
    fi
    _play_ansible="$(command -v ansible-playbook)" || _play_ansible="nothing"
    if [[ "$_play_ansible" != "$RUN_BASH_ANSIBLE_PLAYBOOK" ]]; then
      fatal "single play" "ansible-playbook on PATH is ${_play_ansible}, not RUN_BASH_ANSIBLE_PLAYBOOK=${RUN_BASH_ANSIBLE_PLAYBOOK}" \
        "put the pinned file's directory first on PATH, or install the ansible it names"
    fi
  elif [[ "$HEADLESS" == "true" ]]; then
    export PATH="${HOME}/.local/bin:${PATH}"
  fi
  # The play must resolve against THIS checkout's ansible.cfg and inventory: the script's own.
  play_preflight "$PLAY_PATH"
  _play_abs="$(realpath -m -- "$PLAY_PATH")"
  if [[ "$_play_abs" != "$_play_repo/playbooks/"*.yml || ! -f "$_play_abs" ]]; then
    fatal "single play" "'${PLAY_PATH}' is not a playbook under ${_play_repo}/playbooks/" \
      "name one like playbooks/imports/play-podman.yml (see docs/playbooks.md)"
  fi
  # Not for the self-update cycle, the one caller that pins its ansible: its clone is on a signed
  # release, behind the branch tip by design, and helpers/self_update/update.py judged it first.
  [[ -n "${RUN_BASH_ANSIBLE_PLAYBOOK:-}" ]] || checkout_gate "$_play_repo"
  play_lock_take "run.bash ${PLAY_PATH#"${_play_repo}/"}"
  _play_rc=0
  if [[ "$HEADLESS" == "true" ]]; then
    # Unattended: no BECOME prompt (the preflight chose NOPASSWD or a password file), no
    # issue-filing question after a failure, stdin closed so nothing can wait on it. The
    # play's own exit status is this run's.
    echo -e "${CYAN}${ARROW} Running unattended: $(basename "$_play_abs" .yml)${NC}" >&2
    # ansible-playbook explicitly, never the play file: its shebang re-enters run.bash.
    # A password reaches Ansible on stdin from a pipe, never through a file another process
    # running as this user could open. `-` is the one form the CLI does not realpath: a
    # pipe's /dev/fd/N resolves to /proc/<pid>/fd/pipe:[…], which does not exist. Ansible
    # reads stdin to EOF before the first task, so a task sees an exhausted stdin.
    if [[ "$HL_SUDO_BY_PASSWORD" == "true" ]]; then
      ansible-playbook "$_play_abs" --become-password-file - "${PLAY_ARGS[@]}" \
        < <(printf '%s' "$HL_SUDO_PASSWORD") || _play_rc=$?
    else
      ansible-playbook "$_play_abs" "${PLAY_ARGS[@]}" </dev/null || _play_rc=$?
    fi
    if [[ "$_play_rc" -eq 0 ]]; then
      success "Completed: $(basename "$_play_abs" .yml)" >&2
    else
      error "Failed: $(basename "$_play_abs" .yml) (exit code: ${_play_rc})" >&2
    fi
  else
    run_playbook_with_issue_option "$_play_abs" "$(basename "$_play_abs" .yml)" "${PLAY_ARGS[@]}" || _play_rc=$?
  fi
  exit "$_play_rc"
fi

# promptForValue <item> [validate] [default] — validated free text with a
# confirm step. <validate> is one of "", "email", "min3". When <default> is
# given it is shown as [default]; pressing Enter at the entry takes it and
# skips the confirm (no point confirming a value you didn't type).
# At the "Is this correct?" step Enter or y/Y accepts; n/N re-opens the value
# for editing (the previous entry is pre-filled-by-display so the user edits,
# never re-types blind). Prompts go to stderr, the value to stdout via printf.
promptForValue(){
  local item v yn validate default prefill
  item="$1"
  # Headless backstop (fail LOUD, never hang) — see confirm().
  [[ "${HEADLESS:-}" == "true" ]] && hl_abort "unattended value prompt reached" \
    "headless needs a value for '${item}' but reached the interactive entry prompt" \
    "supply it via the matching RUN_BASH_* variable (see --help-run-headless); a missing wiring here is a run.bash bug"
  validate="${2:-}"
  default="${3:-}"
  prefill=""
  while true; do
    if [[ -n "$prefill" ]]; then
      echo -e "\n${CYAN}${ARROW}${NC} Re-enter your ${BOLD}$item${NC} (previous: ${BOLD}${prefill}${NC}):" 1>&2
    elif [[ -n "$default" ]]; then
      echo -e "\n${CYAN}${ARROW}${NC} Please enter your ${BOLD}$item${NC} ${BOLD}[${default}]${NC} (Enter to accept):" 1>&2
    else
      echo -e "\n${CYAN}${ARROW}${NC} Please enter your ${BOLD}$item${NC}:" 1>&2
    fi
    # M1: a failed read (EOF / closed stdin) must abort cleanly, not spin forever
    # on the empty-input branch. Mirror prompt_verified_vault_password.
    if ! read -rp "   " v; then
      echo -e "   ${RED}${CROSS} No input (stdin closed) — aborting.${NC}" 1>&2
      return 1
    fi
    # Enter on a fresh prompt with a default takes the default and is done.
    if [[ -z "$v" ]] && [[ -n "$default" ]] && [[ -z "$prefill" ]]; then
      echo -e "   ${GREEN}${CHECK} Using ${BOLD}${default}${NC}" 1>&2
      printf '%s' "$default"
      return 0
    fi
    # Basic validation: must not be empty
    if [[ -z "${v// /}" ]]; then
      echo -e "   ${RED}${CROSS} Cannot be empty. Type a value, then press Enter${NC}" 1>&2
      continue
    fi
    # Custom validation
    if [[ "$validate" == "email" ]] && [[ "$v" != *@*.* ]]; then
      echo -e "   ${RED}${CROSS} '${v}' is not a valid email. Enter one like name@example.com${NC}" 1>&2
      continue
    fi
    if [[ "$validate" == "min3" ]] && [[ "${#v}" -lt 3 ]]; then
      echo -e "   ${RED}${CROSS} '${v}' is too short. Enter at least 3 characters${NC}" 1>&2
      continue
    fi
    echo -e "\n   You entered: ${BOLD}$v${NC}" 1>&2
    # read -p prints its prompt VERBATIM (no escape interpretation), so render the
    # coloured prompt via echo -en to stderr first, then do a bare read.
    echo -en "   Is this correct? ${BOLD}(Y/n)${NC} (Enter to accept): " 1>&2
    # End of input accepts, as Enter does.
    read -r yn || yn=""
    case "${yn,,}" in
      ""|y|yes)
        echo -e "   ${GREEN}${CHECK} Recorded ${BOLD}${item}${NC}" 1>&2
        break
        ;;
      n|no)
        # Re-open for editing — show the prior entry so the user corrects it.
        prefill="$v"
        echo -e "   ${YELLOW}${INFO} Okay, let's edit it.${NC}" 1>&2
        ;;
      *)
        echo -e "   ${RED}${CROSS} Invalid input '${yn}'. Press Enter or 'y' to accept, 'n' to edit${NC}" 1>&2
        ;;
    esac
  done
  printf '%s' "$v"
}

# --- DRY interactive-input helpers --------------------------------------------
# CONTRACT (shared by confirm, promptForValue, promptChoice, promptSecretConfirmed,
# promptDefault):
#   * Prompts and error text go to STDERR (1>&2). The accepted value goes to
#     STDOUT via printf '%s' (no trailing newline), so callers capture it with
#     v="$(promptX ...)". confirm() is the exception: it returns an exit status,
#     not a value.
#   * Every helper re-prompts forever on invalid input and NEVER exits the run on
#     a user typo — a typo is not an error. (Real errors elsewhere still fail
#     fast.)
#   * Where a default exists it is rendered in the prompt as [default] and a
#     "(Enter to accept)" hint is shown; pressing Enter takes the default.
#   * Confirm polarity is visible in the casing: (Y/n) = Enter accepts (Yes),
#     (y/N) = Enter declines (No). Use (y/N) only for destructive actions.
#   * Re-prompt messages state what was wrong AND what to enter.
#   * Prefer line reads (read -r) over read -n 1 so Enter is distinguishable and
#     piped-stdin smoke tests work.

# promptChoice <prompt> <max> [default] — echo a validated integer in 1..max.
# When <default> (an in-range integer) is given it is shown as [default] and
# Enter takes it.
promptChoice(){
  local prompt="$1" max="$2" default="${3:-}" choice
  # Headless backstop (fail LOUD, never hang) — see confirm().
  [[ "${HEADLESS:-}" == "true" ]] && hl_abort "unattended menu prompt reached" \
    "headless reached an interactive numbered-choice prompt: \"${prompt}\"" \
    "the headless path must pick this non-interactively from RUN_BASH_* — a missing wiring here is a run.bash bug"
  while true; do
    # M1: a failed read (EOF) takes the default if one exists, else aborts rather
    # than looping forever on the invalid-choice branch.
    if ! read -rp "$prompt" choice; then
      if [[ -n "$default" ]]; then
        printf '%s' "$default"
        return 0
      fi
      echo -e "   ${RED}${CROSS}${NC} No input (stdin closed) — aborting." 1>&2
      return 1
    fi
    if [[ -z "$choice" ]] && [[ -n "$default" ]]; then
      printf '%s' "$default"
      return 0
    fi
    if [[ "$choice" =~ ^[0-9]+$ ]] && (( choice >= 1 && choice <= max )); then
      printf '%s' "$choice"
      return 0
    fi
    if [[ -n "$default" ]]; then
      echo -e "   ${RED}${CROSS}${NC} Invalid choice '${choice}'. Enter a number from 1 to ${max}, or press Enter for [${default}]." 1>&2
    else
      echo -e "   ${RED}${CROSS}${NC} Invalid choice '${choice}'. Enter a number from 1 to ${max}." 1>&2
    fi
  done
}

# promptSecretConfirmed <label> — read a hidden secret twice, re-prompting until
# the two entries match; echo the agreed value. Empty is permitted (caller decides).
promptSecretConfirmed(){
  local label="$1" s1 s2
  # Headless backstop (fail LOUD, never hang) — see confirm().
  [[ "${HEADLESS:-}" == "true" ]] && hl_abort "unattended secret prompt reached" \
    "headless needs the secret '${label}' but reached the interactive hidden-entry prompt" \
    "supply it via the matching RUN_BASH_*_FILE pointer (see --help-run-headless); a missing wiring here is a run.bash bug"
  while true; do
    # M1: a failed read (EOF / closed stdin) must abort, not silently return an
    # empty secret as if the user had confirmed a blank value twice.
    if ! read -rsp "   ${label}: " s1; then
      echo 1>&2
      echo -e "   ${RED}${CROSS}${NC} No input (stdin closed) — aborting." 1>&2
      return 1
    fi
    echo 1>&2
    if ! read -rsp "   Confirm ${label}: " s2; then
      echo 1>&2
      echo -e "   ${RED}${CROSS}${NC} No input (stdin closed) — aborting." 1>&2
      return 1
    fi
    echo 1>&2
    if [[ "$s1" == "$s2" ]]; then
      printf '%s' "$s1"
      return 0
    fi
    echo -e "   ${RED}${CROSS}${NC} Do not match — try again." 1>&2
  done
}

# promptDefault <prompt> <default> [minlen] — free text with a default (Enter
# accepts it); re-prompts until the result is at least <minlen> characters.
promptDefault(){
  local prompt="$1" default="$2" minlen="${3:-0}" v
  # Headless backstop (fail LOUD, never hang) — see confirm().
  [[ "${HEADLESS:-}" == "true" ]] && hl_abort "unattended value prompt reached" \
    "headless reached an interactive prompt: \"${prompt}\"" \
    "the headless path must supply this from RUN_BASH_* (see --help-run-headless); a missing wiring here is a run.bash bug"
  while true; do
    # M1: a failed read (EOF) falls back to the default; if that still fails the
    # minlen check, abort rather than loop forever on closed stdin.
    if ! read -rp "$prompt" v; then
      v="$default"
      if (( ${#v} >= minlen )); then
        printf '%s' "$v"
        return 0
      fi
      echo -e "   ${RED}${CROSS}${NC} No input (stdin closed) — aborting." 1>&2
      return 1
    fi
    v="${v:-$default}"
    if (( ${#v} >= minlen )); then
      printf '%s' "$v"
      return 0
    fi
    echo -e "   ${RED}${CROSS}${NC} '${v}' is too short — enter at least ${minlen} character(s)." 1>&2
  done
}

# verify_vault_password <candidate> <localhost_yml> — return 0 if <candidate>
# decrypts the vault-encrypted values in <localhost_yml>. Reuses the same
# `ansible localhost ... --vault-id` probe used for the on-disk password. The
# candidate is fed via process substitution so it NEVER touches disk — a Ctrl+C
# during the (multi-second) probe cannot leave the password in a /tmp file.
verify_vault_password(){
  local candidate="$1" yml="$2"
  if ansible localhost -c local -e "@$yml" -m debug -a "msg=vault_ok" \
     --vault-id "localhost@"<(printf '%s' "$candidate") 2>/dev/null | grep -q "vault_ok"; then
    return 0
  fi
  return 1
}

# prompt_verified_vault_password <localhost_yml> — read a hidden vault password,
# verify it decrypts <localhost_yml>, and re-prompt on failure. The user may type
# 'abort' to give up; in that case the function prints loud remediation guidance
# and returns 1 (the caller then fails fast). On success the verified password is
# emitted to stdout via printf. Prompts/errors go to stderr.
prompt_verified_vault_password(){
  local yml="$1" vp
  # Headless backstop (fail LOUD, never hang) — see confirm(). Headless resolves the
  # vault password from RUN_BASH_VAULT_PASSWORD[_FILE] in preflight and reconciles it
  # non-interactively, so it must never reach this prompt.
  [[ "${HEADLESS:-}" == "true" ]] && hl_abort "unattended vault-password prompt reached" \
    "headless reached the interactive vault-password prompt for ${yml}" \
    "the supplied RUN_BASH_VAULT_PASSWORD[_FILE] did not decrypt localhost.yml — check the password matches the vault; there is no unattended fallback"
  while true; do
    # A failed read (EOF / closed stdin) must abort cleanly, not spin forever on
    # the empty-input branch.
    if ! read -rsp "   Vault password (or type 'abort' to give up): " vp; then
      vp="abort"
    fi
    echo 1>&2
    if [[ "$vp" == "abort" ]]; then
      printf '%b\n' "   ${RED}${CROSS} Aborting at your request.${NC}" \
        "   ${YELLOW}${ARROW}${NC} The vault password is the one you set when this machine (or its" \
        "      config) was first provisioned. Look for it in your password manager." \
        "   ${YELLOW}${ARROW}${NC} If it is truly lost you must reset the vault: re-encrypt the values" \
        "      in localhost.yml with a new password (ansible-vault), then re-run." 1>&2
      return 1
    fi
    if [[ -z "$vp" ]]; then
      echo -e "   ${RED}${CROSS}${NC} Empty — type your vault password, or 'abort' to give up." 1>&2
      continue
    fi
    if verify_vault_password "$vp" "$yml"; then
      echo -e "   ${GREEN}${CHECK} Vault password verified${NC}" 1>&2
      printf '%s' "$vp"
      return 0
    fi
    echo -e "   ${RED}${CROSS}${NC} That password did not decrypt localhost.yml. Check your password" 1>&2
    echo -e "      manager and try again, or type 'abort' to give up." 1>&2
  done
}

## Process

if [[ "$OPTIONAL_ONLY" != "true" ]]; then

echo -e "\n${MAGENTA}${BOLD}Installation Process${NC}"
echo -e "${MAGENTA}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
wait_for_network

echo -e "\n${YELLOW}${INFO} You will be asked for your sudo password${NC}\n"
title "Installing System Dependencies"
# L1: list every package actually installed below (python3-pip was missing).
info "Upgrading every package, then installing: git, python3, python3-pip, python3-libdnf5, grubby, jq, openssl, pipx, golang"
# H3: do NOT swallow dnf output. Under set -e a dnf failure here used to abort the
# run in total silence (output went to /dev/null). Let dnf print so a failure has
# a visible cause; set -e then stops the run with the error on screen.
# The upgrade comes before any Ansible process starts (Plan 00229 Task 2.2): one that
# replaced python3 under a running ansible-playbook broke its later imports of C
# extensions. play-AB-dnf-upgrade.yml still runs in the main playbook, as a no-op.
# golang: scripts/gh-account-setup.bash builds its Go command from this checkout, and the
# GitHub step below runs it before any play has installed Go (play-golang.yml still owns
# the version floor).
_sudo dnf -y upgrade --refresh
_sudo dnf -y install git python3 python3-pip python3-libdnf5 grubby jq openssl pipx golang
completed

title "Checking for Legacy Grub Configurations"
info "Checking for old cgroup settings"
check_legacy_grub_cgroup

title "Setting up Ansible Environment"
# sudo dnf install pipx (above) or the kickstart %post can create ~/.local owned
# by root, which causes pipx to fail with PermissionError on its log directory.
# Fix ownership before running pipx.
if [[ -d ~/.local ]] && [[ "$(stat -c%U ~/.local)" != "$(whoami)" ]]; then
    info "Fixing ~/.local ownership (was created by root)"
    _sudo chown -R "$(id -u):$(id -g)" ~/.local
fi
mkdir -p ~/.local/bin ~/.local/share ~/.local/state
info "Installing Ansible and dependencies via pipx"
# The ansible venv itself, not a name match in `pipx list`: a prior `ansible-lint`
# install must not count as ansible (M6).
if [[ ! -d ~/.local/share/pipx/venvs/ansible ]]; then
  pipx install --include-deps ansible
fi
# Inject only the deps the venv lacks: re-injecting one prints a pipx warning (#54), and a
# missing one is still injected, which repairs a partial prior install. jq fails on output
# it cannot read (no JSON, no ansible venv, nothing at all; -s turns nothing into []), so
# the run stops rather than assume either way.
_pipx_missing="$(pipx list --json | jq -rs '$ARGS.positional - (.[0].venvs.ansible.metadata.injected_packages | keys) | join("\n")' --args jmespath passlib ansible-lint)"
for _pkg in $_pipx_missing; do pipx inject ansible "$_pkg"; done
success "Ansible and its dependencies present (jmespath, passlib, ansible-lint)"
ln -sf ~/.local/share/pipx/venvs/ansible/bin/ansible-lint ~/.local/bin/ansible-lint
# pipx's own app shims (ansible-galaxy, ansible-playbook, ansible, ...) now live in
# ~/.local/bin, but PATH is only refreshed by a login shell's .bash_profile — a
# non-interactive invocation (headless via `sudo -u`, an Ansible `become` task, an
# `ssh host command`) never sources that, so every later bare ansible-galaxy/
# ansible-playbook/ansible call in THIS script would fail "command not found" even
# though the binaries exist. Fix it in this process rather than relying on the caller.
if [[ ":$PATH:" != *":$HOME/.local/bin:"* ]]; then
  export PATH="$HOME/.local/bin:$PATH"
fi
completed

_ssh_key_password=""  # saved here, offered as default for github_ SSH keys later
title "Creating SSH Key Pair\n\nNOTE - you must set a password\n\nSuggest you use your login password"
if [[ "$HEADLESS" == "true" && "$HL_GITHUB_ACCOUNTS" == "none" ]]; then
  # Headless empty-GitHub path (Plan 00082): no GitHub identity means no need for a
  # login SSH key — the self-clone below uses HTTPS, and there is no GitHub SSH
  # key/known-hosts setup to do. Skip keygen and ssh-agent entirely.
  info "Headless: GitHub not configured — skipping SSH key generation"
elif [[ "$HEADLESS" == "true" ]]; then
  # Headless: the passphrase came from RUN_BASH_GITHUB_SSH_PASSPHRASE[_FILE] (required
  # in preflight, non-empty). Generate the key non-interactively, then load it into an
  # ssh-agent so the SSH clone/pull below works without a TTY (D5/V3.12/V3.13). Every
  # step fails LOUD.
  mkdir -p ~/.ssh && chmod 700 ~/.ssh
  # The resolved passphrase is this key's passphrase (offered later for github_ keys).
  _ssh_key_password="$HL_GITHUB_SSH_PASSPHRASE"
  hl_ssh_agent_start   # makes ~/.ssh/id first when there is none
  success "Login SSH key loaded into ssh-agent"
elif [[ ! -f ~/.ssh/id ]]; then
  # B4: on a fresh machine ~/.ssh does not exist yet — ssh-keygen would fail.
  # Create it with the correct 0700 perms before generating the key.
  mkdir -p ~/.ssh && chmod 700 ~/.ssh
  # M2: this key MUST be passphrase-protected (the title says so). Loop until the
  # user provides a non-empty passphrase. (The vault call site allows empty =
  # autogenerate; this one does not.)
  password=""
  while [[ -z "$password" ]]; do
    password=$(promptSecretConfirmed "Password")
    if [[ -z "$password" ]]; then
      error "An empty passphrase is not allowed here — this is a login SSH key."
      echo -e "${YELLOW}${ARROW} Enter a non-empty passphrase (your login password is a convenient choice).${NC}"
    fi
  done
  HL_GITHUB_SSH_PASSPHRASE="$password" hl_ssh_agent_start keygen
  _ssh_key_password="$password"
  # L3: the passphrase now lives in _ssh_key_password (offered later as a default);
  # drop the plaintext copy from this shell as soon as the key is created.
  unset password
else
  echo " - found existing key"
fi
completed

title "Set Custom Hostname"
if [[ "$(hostname)" == "fedora" ]]; then
  if [[ "$HEADLESS" == "true" ]]; then
    # Headless: set from RUN_BASH_HOSTNAME if given; otherwise leave the default
    # (optional — not every server needs a custom hostname). No prompt.
    if [[ -n "${RUN_BASH_HOSTNAME:-}" ]]; then
      if ! _hn_out="$(_sudo hostnamectl set-hostname "$RUN_BASH_HOSTNAME" 2>&1)"; then
        hl_abort "set hostname" "could not set hostname to '${RUN_BASH_HOSTNAME}'" "hostnamectl said: ${_hn_out}"
      fi
      unset _hn_out
      success "Hostname set to ${RUN_BASH_HOSTNAME}"
    else
      info "Headless: RUN_BASH_HOSTNAME not set — leaving default hostname 'fedora'"
    fi
  else
    echo "found default hostname, please choose a new one"
    echo "(your machine hostname, eg my-laptop, my-fedora etc)"
    hostname=$(promptDefault "Hostname: " "" 1)
    _sudo hostnamectl set-hostname "$hostname"
  fi
fi

if [[ "$HEADLESS" == "true" && "$HL_GITHUB_ACCOUNTS" == "none" ]]; then
  # Headless empty-GitHub path (Plan 00082): no GitHub identity is configured, so
  # skip gh install/auth entirely, skip uploading an SSH key (none was generated —
  # see the keygen block above), skip the GitHub known-hosts update, and clone
  # fedora-desktop over HTTPS (public, unauthenticated) instead of git@. Every
  # failure aborts LOUD via hl_abort, matching the rest of the headless execution
  # path. `gh` itself still gets installed later, unconditionally, by the core
  # Ansible play play-git-configure-and-tools.yml — no need to install it here too.
  primary_gh_username=""

  title "Setting up Project Directory and Repository (HTTPS — no GitHub identity)"
  # Over HTTPS, so neither the clone nor the update needs a GitHub identity; an existing SSH
  # origin is moved to HTTPS.
  fd_checkout ~/Projects/fedora-desktop "$fedora_desktop_https_url" pull
  success "Repository ready (HTTPS)"
  cd ~/Projects/fedora-desktop || hl_abort "cd into fedora-desktop" "cannot cd into ~/Projects/fedora-desktop" "check the clone succeeded"

  # Fail fast: verify Fedora version matches this branch (same check as the
  # GitHub-configured path below).
  version_file=~/Projects/fedora-desktop/vars/fedora-version.yml
  if [[ ! -f "$version_file" ]]; then
    hl_abort "verify Fedora version" "cannot find ${version_file} — repository may be corrupt" \
      "the HTTPS clone may have failed partway; re-run"
  fi
  expected_version=$(grep "fedora_version:" "$version_file" | cut -d: -f2 | tr -d ' ')
  if [[ "$fedora_version" != "$expected_version" ]]; then
    hl_abort "verify Fedora version" \
      "Fedora version mismatch — expected ${expected_version} (from branch), running ${fedora_version}" \
      "check out the correct branch for this Fedora version"
  fi
  success "Fedora version verified: $fedora_version matches branch"
  completed
else

title "Installing Github CLI"
_sudo dnf -y install 'dnf-command(config-manager)'
# Always re-fetch: upstream rotates the signing key and edits the gpgkey= line, so a
# repofile written once keeps pointing at the retired key and gh updates then fail
# signature verification.
_sudo dnf config-manager addrepo --overwrite --from-repofile=https://cli.github.com/packages/rpm/gh-cli.repo
_sudo dnf -y install gh
completed

title "GitHub Authentication Setup"
info "You will need to authenticate with your browser"
# Only add GH_HOST if not already present
if ! grep -q 'export GH_HOST="github.com"' ~/.bashrc; then
  echo 'export GH_HOST="github.com"' >> ~/.bashrc
fi

# The GitHub scopes a token needs: vars/github-required-scopes.yml is the one list, and
# helpers/github_scopes the one judge of what a token's scopes satisfy. run.bash,
# scripts/gh-account-setup.bash and play-github-cli-multi.yml all ask that helper, so a
# scope added to the file is asked for everywhere at once, in a single browser flow.
#
# gh_scopes_repo — print a checkout that holds both the list and the helper. Run from a
# checkout, that is this script's own directory, so the list is the one this run.bash
# shipped with. Streamed (the README curl install), it is ~/Projects/fedora-desktop,
# cloned over HTTPS if absent; the repository step below moves its origin to SSH once
# the key is on GitHub. An existing checkout from before the helper existed cannot be
# pulled yet (that also needs the key), so an HTTPS clone in the cache answers
# instead, and the repository step brings the checkout up to date. stdout is the path;
# chatter is stderr.
gh_scopes_repo_complete() {
  [[ -f "$1/vars/github-required-scopes.yml" && -f "$1/helpers/github_scopes/cli.py" ]]
}
gh_scopes_repo() {
  local self="${BASH_SOURCE[0]:-}" dir cache
  if [[ -f "$self" ]]; then
    dir="$(cd "$(dirname "$self")" && pwd -P)"
    if gh_scopes_repo_complete "$dir"; then
      printf '%s\n' "$dir"
      return 0
    fi
  fi
  dir="$HOME/Projects/fedora-desktop"
  # Cloned over HTTPS if absent, and put on RUN_BASH_GIT_REF when one is declared, before
  # its helper runs.
  fd_checkout "$dir" "$fedora_desktop_https_url"
  if gh_scopes_repo_complete "$dir"; then
    printf '%s\n' "$dir"
    return 0
  fi
  cache="${XDG_CACHE_HOME:-$HOME/.cache}/fedora-desktop-scopes"
  info "$dir predates the GitHub scopes helper; reading the scope list from a fresh clone" >&2
  rm -rf "$cache"
  fd_checkout "$cache" "$fedora_desktop_https_url"
  if ! gh_scopes_repo_complete "$cache"; then
    error "$cache has no vars/github-required-scopes.yml and helpers/github_scopes" >&2
    return 1
  fi
  printf '%s\n' "$cache"
}

# gh_request_missing_scopes <repo> <gh command> — make the token that <gh command> uses
# carry every required scope, asking for all that are missing in ONE `auth refresh`, so
# a person authorises in the browser once. Headless cannot open a browser, so it aborts,
# naming every missing scope at once.
gh_request_missing_scopes() {
  local repo="$1" gh_cmd="$2" response missing
  if ! response="$($gh_cmd api -i user 2>&1)"; then
    fatal "GitHub token scopes" "could not read the token's scopes" "gh said: ${response}"
  fi
  if ! missing="$(printf '%s' "$response" | (cd "$repo" && python3 -m helpers.github_scopes.cli missing))"; then
    fatal "GitHub token scopes" "could not judge the token's scopes" "see the helpers.github_scopes error above"
  fi
  if [[ -z "$missing" ]]; then
    success "GitHub token carries every required scope"
    return 0
  fi
  if [[ "${HEADLESS:-}" == "true" ]]; then
    hl_abort "GitHub token scopes" \
      "the GitHub token lacks ${missing}, and gh auth refresh needs a browser a headless run does not have" \
      "provide a PAT carrying every scope in vars/github-required-scopes.yml in RUN_BASH_GITHUB_TOKEN_FILE, or set RUN_BASH_GITHUB_ACCOUNTS=none"
  fi
  warning "The GitHub token lacks ${missing}: asking for all of them in one authorisation"
  $gh_cmd auth refresh -h github.com --scopes "$missing"
  if ! response="$($gh_cmd api -i user 2>&1)"; then
    fatal "GitHub token scopes" "could not read the token's scopes after the refresh" "gh said: ${response}"
  fi
  missing="$(printf '%s' "$response" | (cd "$repo" && python3 -m helpers.github_scopes.cli missing))"
  if [[ -n "$missing" ]]; then
    fatal "GitHub token scopes" "the refresh still left ${missing} missing" \
      "authorise every scope the browser asks for, then re-run"
  fi
  success "GitHub token now carries every required scope"
}

# choose_primary_gh_account — sets primary_gh_username, the account whose
# <login>/fedora-desktop-config holds this machine's saved config, and makes it gh's
# active account. A gh-<alias> wrapper can move gh off it again, so the config-repo calls
# below do not rely on that: they go through gh_primary.
#
# One logged-in account is the primary. With several, the owner picks, as ccy asks for a
# key: each account owning a fedora-desktop-config repo is marked, and Enter takes the one
# such account, else ~/.config/gh/default-account (gh-set-default), else the active one.
# gh's active account alone is not trusted: any tool that switches accounts and does not
# switch back leaves another one active. Headless logs in with one token, so it keeps the
# active account.
choose_primary_gh_account(){
  local status_json accounts
  if ! status_json="$(gh auth status --hostname github.com --json hosts 2>&1)"; then
    fatal "GitHub accounts" "could not list the logged-in GitHub accounts" "gh said: ${status_json}"
  fi
  if ! accounts="$(printf '%s' "$status_json" | python3 -c '
import json, sys
for account in json.load(sys.stdin).get("hosts", {}).get("github.com", []):
    if account.get("state") == "success":
        print(account["login"], "active" if account.get("active") else "-", sep="\t")
' 2>&1)"; then
    fatal "GitHub accounts" "could not read gh auth status" "python said: ${accounts}"
  fi

  local -a logins=()
  local login flag active=""
  # IFS set here: main's IFS ($'\n\t') has no space, and a login cannot hold a tab.
  while IFS=$'\t' read -r login flag; do
    [[ -n "$login" ]] || continue
    logins+=("$login")
    if [[ "$flag" == "active" ]]; then
      active="$login"
    fi
  done <<<"$accounts"
  if [[ ${#logins[@]} -eq 0 ]]; then
    fatal "GitHub accounts" "no GitHub account is logged in" \
      "gh auth status --hostname github.com shows none in a working state; run gh auth login"
  fi

  if [[ ${#logins[@]} -eq 1 || "${HEADLESS:-}" == "true" ]]; then
    primary_gh_username="${active:-${logins[0]}}"
  else
    local -a labels=()
    local i token probe owners=0 owner_index="" saved_default="" saved_index="" active_index=""
    if [[ -f "$HOME/.config/gh/default-account" ]]; then
      saved_default="$(<"$HOME/.config/gh/default-account")"
    fi
    for i in "${!logins[@]}"; do
      login="${logins[$i]}"
      labels+=("$login")
      # Each account is asked with its own token: another account cannot see a private
      # repo. A failed probe only leaves the mark off; the privacy gate below still checks.
      if token="$(gh auth token --hostname github.com --user "$login" 2>&1)" \
          && probe="$(GH_TOKEN="$token" gh api "repos/${login}/fedora-desktop-config" --jq '.name' 2>&1)" \
          && [[ "$probe" == "fedora-desktop-config" ]]; then
        labels[i]="${login}  ✓ owns ${login}/fedora-desktop-config"
        owners=$((owners + 1))
        owner_index=$((i + 1))
      fi
      if [[ "$login" == "$saved_default" ]]; then
        saved_index=$((i + 1))
      fi
      if [[ "$login" == "$active" ]]; then
        active_index=$((i + 1))
      fi
    done
    unset token probe
    local default_index=""
    if [[ "$owners" -eq 1 ]]; then
      default_index="$owner_index"
    elif [[ "$owners" -eq 0 ]]; then
      default_index="${saved_index:-$active_index}"
    fi

    echo -e "\n${CYAN}${ARROW}${NC} Which GitHub account is your primary one?"
    echo -e "   Its <account>/fedora-desktop-config repo holds this machine's saved config."
    for i in "${!labels[@]}"; do
      local suffix=""
      if [[ "$((i + 1))" == "$default_index" ]]; then
        suffix=" ← default"
      fi
      echo -e "   $((i + 1))) ${labels[$i]}${suffix}"
    done
    local choice prompt="   Choice [1-${#logins[@]}]"
    if [[ -n "$default_index" ]]; then
      prompt+=" (Enter for [${default_index}])"
    fi
    if ! choice="$(promptChoice "${prompt}: " "${#logins[@]}" "$default_index")"; then
      fatal "GitHub accounts" "no primary GitHub account was chosen" "re-run and pick one by number"
    fi
    primary_gh_username="${logins[$((choice - 1))]}"
  fi

  if [[ "$primary_gh_username" != "$active" ]]; then
    local switch_out
    if ! switch_out="$(gh auth switch --hostname github.com --user "$primary_gh_username" 2>&1)"; then
      fatal "GitHub accounts" "could not make ${primary_gh_username} gh's active account" "gh said: ${switch_out}"
    fi
    info "gh is now on ${primary_gh_username}"
  fi
}

# gh answers 4 with no login here, and GitHub 401 to a login it refuses; anything else (no network)
# says nothing about the login, so none is asked for on that ground.
_gh_rc=0
_gh_said="$(gh api user --jq .login 2>&1)" || _gh_rc=$?
[[ "$_gh_rc" == [04] || "$_gh_said" == *"(HTTP 401)"* ]] || fatal "GitHub login" "GitHub could not be asked who is logged in here" "check network access to api.github.com, then run ./run.bash again; gh said: ${_gh_said}"

# Headless: authenticate to GitHub non-interactively with the provided token BEFORE the
# interactive block below — which then sees an authenticated gh and no-ops into its
# "Already authenticated" branch. `gh auth login --with-token` reads the PAT from STDIN
# (never argv/env); set git_protocol=ssh so the SSH clone uses the key just loaded. LOUD.
if [[ "$HEADLESS" == "true" ]]; then
  if [[ "$_gh_rc" -eq 0 ]]; then
    info "Headless: already authenticated with GitHub"
  else
    info "Headless: authenticating to GitHub with the provided token"
    if ! _gh_login_out="$(printf '%s' "$HL_GITHUB_TOKEN" | gh auth login --with-token 2>&1)"; then
      hl_abort "GitHub token auth" \
        "gh auth login --with-token was rejected — check the PAT in RUN_BASH_GITHUB_TOKEN_FILE (it needs every scope in vars/github-required-scopes.yml)" \
        "gh said: ${_gh_login_out}"
    fi
    _gh_login_out="" _gh_rc=0
    success "GitHub authentication successful (token)"
  fi
  if ! _gh_proto_out="$(gh config set -h github.com git_protocol ssh 2>&1)"; then
    hl_abort "set gh git protocol" "could not set gh git_protocol=ssh (needed for the SSH clone)" "gh said: ${_gh_proto_out}"
  fi
  unset _gh_proto_out
fi

if ! gh_scopes_dir="$(gh_scopes_repo)"; then
  fatal "GitHub token scopes" "no checkout holds both vars/github-required-scopes.yml and helpers/github_scopes" \
    "run.bash reads the required GitHub scopes from the fedora-desktop repository; see the error above, and check network access to github.com"
fi

if [[ "$_gh_rc" -ne 0 ]]; then
  echo -e "\n${YELLOW}${BOLD}IMPORTANT: choose SSH when gh asks for the preferred protocol for Git operations${NC}"

  # Never kill the run on a fumbled answer — re-ask until SSH is acknowledged.
  # Default Yes: pressing Enter proceeds (SSH is the only supported path here).
  while ! confirm "Confirm you will choose SSH for GitHub authentication when prompted" y; do
    echo -e "${YELLOW}${ARROW} SSH is required for this setup — let's confirm again.${NC}"
  done

  # Every required scope in this first login, so no second browser flow is needed.
  if ! gh_login_scopes="$(cd "$gh_scopes_dir" && python3 -m helpers.github_scopes.cli required)"; then
    fatal "GitHub login" "could not read the required scopes" "see the helpers.github_scopes error above"
  fi
  if ! gh auth login --scopes "$gh_login_scopes"; then
    error "Failed to login to GitHub"
    echo -e "${YELLOW}${ARROW} Please try running 'gh auth login' manually${NC}"
    exit 1
  fi
  success "GitHub authentication successful"
else
  success "Already authenticated with GitHub"
fi
choose_primary_gh_account
success "Primary GitHub account: $primary_gh_username"
completed

# This repo lives in the LongTermSupport org. If a previous install set up
# multi-account wrappers (play-github-cli-multi.yml generates gh-<alias> bash
# functions), prefer gh-lts for operations that act on this repo — so we talk
# to GitHub as the LTS account even when a different account is the active
# default. Falls back to plain gh on fresh installs where the wrappers don't
# yet exist.
GH_REPO="gh"
_gh_aliases_file="$HOME/.bashrc-includes/gh-aliases.inc.bash"
if [[ -f "$_gh_aliases_file" ]]; then
  # shellcheck source=/dev/null
  source "$_gh_aliases_file"
  if declare -F gh-lts >/dev/null; then
    GH_REPO="gh-lts"
    info "Using gh-lts wrapper for LTS-org operations"
  fi
fi
export GH_REPO

title "Configuring GitHub SSH Access"
# Every required scope, all missing ones in one refresh, for the account the key upload
# below uses. The key upload needs one of them, so this comes first.
gh_request_missing_scopes "$gh_scopes_dir" "$GH_REPO"

# H1: idempotency must compare KEY MATERIAL, not a fingerprint. `gh api user/keys`
# returns the raw key blob (the base64 body of the public key), never a SHA256
# fingerprint — so the old fingerprint comparison never matched and a re-run kept
# trying to re-upload the key, hitting a GitHub 422 and aborting. Extract the blob
# (field 2 of the .pub line) and look for it literally in the keys listing.
ssh_key_blob=$(awk 'NF > 1 {print $2; found = 1; exit} END {exit !found}' ~/.ssh/id.pub) || fatal "GitHub SSH access" "$HOME/.ssh/id.pub holds no public key" "check the key pair in ~/.ssh, then run ./run.bash again"
# Use gh api to check for SSH keys without triggering signing key scope warning
_gh_keys="$($GH_REPO api user/keys)" || fatal "GitHub SSH access" "the SSH keys on the GitHub account could not be listed (gh's words are above)" "check network access to api.github.com, then run ./run.bash again"
if [[ "$_gh_keys" != *"$ssh_key_blob"* ]]; then
  # Add SSH key for authentication only (not signing)
  # Titled by hostname so two boxes given hostnames and set up on the same day are
  # distinguishable in /user/keys, which is what makes per-box revocation possible.
  if $GH_REPO ssh-key add ~/.ssh/id.pub --title="fedora-desktop $(hostname -s) $(date +%Y-%m-%d)" --type=authentication 2>&1; then
    success "SSH authentication key added to GitHub"
  else
    fatal "GitHub SSH access" "gh ssh-key add failed to upload ~/.ssh/id.pub" \
      "try manually: cat ~/.ssh/id.pub | ${GH_REPO} ssh-key add --title=\"fedora-desktop \$(hostname -s) \$(date +%Y-%m-%d)\" --type=authentication"
  fi
else
  success "SSH key already configured on GitHub"
fi
completed

title "Updating SSH Known Hosts"
info "Configuring GitHub host keys"
# Remove existing GitHub entries silently (absent on first run is fine)
if ! ssh-keygen -R github.com >/dev/null 2>/dev/null; then
  info "No existing github.com entry in known_hosts to remove"
fi
# Add fresh GitHub host keys
# L2: -f makes curl exit non-zero on an HTTP error (e.g. 5xx) instead of piping an
# error page into jq; under set -e + pipefail a fetch failure then aborts loudly.
curl -fsSL https://api.github.com/meta | jq -r '.ssh_keys | .[]' | sed -e 's/^/github.com /' >> ~/.ssh/known_hosts
success "GitHub host keys updated"
completed

title "Setting up Project Directory and Repository"
mkdir -p ~/Projects
# The checkout's origin is SSH (not HTTPS) so push works without a PAT and the user's
# SSH auth (set up above) is the single auth path. By this point the SSH key is on
# GitHub and github.com's host keys are in ~/.ssh/known_hosts, so `git@github.com:`
# works non-interactively. A checkout may already exist, cloned over HTTPS for the scope
# list or the 443 bootstrap; the pull below moves its origin to SSH.
fedora_desktop_ssh_url="git@github.com:LongTermSupport/fedora-desktop.git"
# Headless with RUN_BASH_GITHUB_SSH_443=1: the box cannot reach github.com:22, and the
# always-on 443 override is normally written by play-github-cli-multi.yml — which runs
# AFTER this clone. So the override is applied here first, from the repository's own
# helpers/github443 module (the same module and the same managed-block markers the play
# reconciles later, so the play finds it in place). On a fresh box that module does not
# exist yet: the repository is public, so it is bootstrapped over HTTPS, then routed.
if [[ "$HEADLESS" == "true" && "$HL_GITHUB_SSH_443" == "1" ]]; then
  info "Headless 443: applying the ssh.github.com:443 override before any SSH use of GitHub"
  # Bootstrapped over HTTPS when absent, and on RUN_BASH_GIT_REF before its helper runs.
  fd_checkout ~/Projects/fedora-desktop "$fedora_desktop_https_url"
  (cd ~/Projects/fedora-desktop && python3 -m helpers.github443.cli on --ssh-dir ~/.ssh --no-teardown)
  success "GitHub SSH routed over 443"
fi
# Cloned over SSH, or an existing checkout moved to the SSH origin and pulled; with
# RUN_BASH_GIT_REF set it is put on that ref instead of pulled. fd_checkout uses
# `command git`, past any git() wrapper gh-aliases.inc.bash defines.
fd_checkout ~/Projects/fedora-desktop "$fedora_desktop_ssh_url" pull
success "Repository ready"
cd ~/Projects/fedora-desktop || { error "Cannot cd into ~/Projects/fedora-desktop"; exit 1; }

# Fail fast: verify Fedora version matches this branch
version_file=~/Projects/fedora-desktop/vars/fedora-version.yml
if [[ ! -f "$version_file" ]]; then
  error "Cannot find $version_file — repository may be corrupt"
  exit 1
fi
expected_version=$(grep "fedora_version:" "$version_file" | cut -d: -f2 | tr -d ' ')
if [[ "$fedora_version" != "$expected_version" ]]; then
  error "Fedora version mismatch"
  echo -e "   Expected: Fedora ${BOLD}$expected_version${NC} (from branch)"
  echo -e "   Actual:   Fedora ${BOLD}$fedora_version${NC}"
  echo -e "\n${YELLOW}${ARROW} Check out the correct branch for your Fedora version${NC}"
  exit 1
fi
success "Fedora version verified: $fedora_version matches branch"
completed

fi  # end: HL_GITHUB_ACCOUNTS=none HTTPS-only clone vs. GitHub-configured SSH clone

# probe_yes (#719): a probe's "no" is its one no-status; any other status stops the run.
# shellcheck source=scripts/lib/probe-status.bash
{ source ~/Projects/fedora-desktop/scripts/lib/probe-status.bash && [[ ${_PROBE_STATUS_LOADED:-} == 1 ]]; } ||
  { echo "scripts/lib/probe-status.bash is missing from this checkout or did not load: a checkout pinned (RUN_BASH_GIT_REF) to a commit from before the lib, or a damaged copy" >&2; exit 1; }

title "Loading Personal Configuration"
localhost_yml=~/Projects/fedora-desktop/environment/localhost/host_vars/localhost.yml
config_repo="${primary_gh_username}/fedora-desktop-config"
config_hostname=$(hostname)
config_host_path="hosts/${config_hostname}.yml"

# Headless: replace the entire interactive config-discovery + selection menu below with
# a deterministic write (fresh from RUN_BASH_* identity + accounts, or a pull of
# RUN_BASH_CONFIG_SOURCE). The interactive block (guarded by `if [[ HEADLESS != true ]]`)
# is intentionally left at its original indentation — it is a large block and
# re-indenting it would bury the real change in whitespace noise.
if [[ "$HEADLESS" == "true" ]]; then
  hl_write_localhost_yml "$localhost_yml"
  hl_reconcile_bools "$localhost_yml"
else

# Discover config repo and find best available config for this host.
# gh api returns non-zero when a resource doesn't exist — that's expected
# for probe-then-act checks, not an error to propagate. Every call here is
# gh_primary: the repo is private to the primary account.
has_config_repo=false has_remote_config=false raw_content="" config_source_label=""
# Whether this machine already has a usable local config. Read once: nothing below writes
# localhost.yml before the last test of this flag.
_has_local_config=false
if [[ -f "$localhost_yml" ]] && probe_yes 1 grep -qE '(!vault|github_accounts)' "$localhost_yml"; then
  _has_local_config=true
fi

if config_repo_exists "$config_repo"; then
  has_config_repo=true

  # PRIVACY GATE (FUP-22): localhost.yml carries PII + the Ansible vault. It must
  # never be read from or written to a PUBLIC repo. Confirm the repo is private
  # before any pull or push touches it. A non-private (or unreadable .private)
  # repo aborts the flow — there is no safe automatic downgrade here.
  # H2: the config repo (${primary_gh_username}/fedora-desktop-config) is owned by
  # the PRIMARY account. Neither $GH_REPO (gh-lts) nor plain gh is guaranteed to be
  # it, and another account cannot see the primary's PRIVATE config repo, yielding a
  # false "NOT private" abort. Use gh_primary.
  config_repo_private=""
  if config_repo_read "$config_repo" "" '.private'; then
    config_repo_private="$config_repo_value"
  fi
  if [[ "$config_repo_private" != "true" ]]; then
    error "Config repo github.com/${config_repo} is NOT private (.private='${config_repo_private:-unknown}')."
    error "localhost.yml contains PII and your Ansible vault and must never be synced to a public repo."
    error "Make the repo private (gh repo edit ${config_repo} --visibility private), then re-run."
    exit 1
  fi

  # Try host-specific config first
  if config_repo_read "$config_repo" "$config_host_path" '.content'; then
    raw_content="$config_repo_value"
    has_remote_config=true
    config_source_label="${config_hostname}"
    info "Config found for this host (${config_hostname})"
  else
    # No config for this host — list available hosts and legacy file
    info "No saved config for ${config_hostname}"
    declare -a _available_sources=()
    declare -a _available_labels=()

    # Collect host-specific configs
    _host_list=""
    if config_repo_read "$config_repo" "hosts" '.[].name'; then
      _host_list="$config_repo_value"
    fi
    if [[ -n "$_host_list" ]]; then
      while IFS= read -r _hfile; do
        _hname="${_hfile%.yml}"
        _available_sources+=("hosts/${_hfile}")
        _available_labels+=("${_hname}")
      done <<< "$_host_list"
    fi

    # Check for legacy localhost.yml
    if config_repo_read "$config_repo" "localhost.yml" '.sha'; then
      _available_sources+=("localhost.yml")
      _available_labels+=("localhost.yml (legacy)")
    fi

    # A machine with a usable local config is most likely new to the repo: offer to add it
    # as its own host first, and make it the default. The others copy ANOTHER machine's
    # settings here, so they say so.
    if [[ ${#_available_sources[@]} -gt 0 || "$_has_local_config" == "true" ]]; then
      _offset=0
      echo -e "\n   This machine (${config_hostname}) has no saved config in the repo yet."
      if [[ "$_has_local_config" == "true" ]]; then
        _offset=1
        echo -e "     1) Add new host '${config_hostname}': save this machine's current local config to the repo, and use it"
      fi
      for _i in "${!_available_labels[@]}"; do
        if [[ "${_available_sources[$_i]}" == "localhost.yml" ]]; then
          echo -e "     $(( _i + 1 + _offset ))) Start from the legacy shared localhost.yml (copies its settings here)"
        else
          echo -e "     $(( _i + 1 + _offset ))) Start from ${_available_labels[$_i]}'s saved config (copies that machine's settings here)"
        fi
      done
      _skip_opt=$(( ${#_available_sources[@]} + 1 + _offset ))
      echo -e "     ${_skip_opt}) Skip: save nothing now, and choose what to do with this machine's config below"
      _src_default="$_skip_opt"
      if [[ "$_has_local_config" == "true" ]]; then
        _src_default=1
      fi
      # promptChoice never exits on a typo.
      _src_choice=$(promptChoice "   Choice [1-${_skip_opt}] (Enter for [${_src_default}]): " "$_skip_opt" "$_src_default")
      if [[ "$_has_local_config" == "true" ]] && (( _src_choice == 1 )); then
        push_config_to_repo "$localhost_yml" "$config_repo" "$config_host_path" "$config_hostname"
        success "Added new host '${config_hostname}': saved to github.com/${config_repo} (${config_host_path}); using this machine's local config"
        _config_settled=true
      elif (( _src_choice > _offset && _src_choice <= ${#_available_sources[@]} + _offset )); then
        _src_idx=$(( _src_choice - 1 - _offset ))
        _chosen_path="${_available_sources[$_src_idx]}"
        if ! config_repo_read "$config_repo" "$_chosen_path" '.content'; then
          fatal "Config repo" "${_chosen_path} was listed in github.com/${config_repo} but GitHub now answers 404" \
            "it was removed while this ran; re-run and choose again"
        fi
        raw_content="$config_repo_value"
        has_remote_config=true
        config_source_label="${_available_labels[$_src_idx]}"
        info "Using config from ${config_source_label}"
      else
        info "Skipping saved config — you can configure manually below"
      fi
    fi
  fi
else
  info "No config repo found at github.com/${config_repo}: GitHub answered 404 to ${primary_gh_username}"
  info "If the repo does exist, ${primary_gh_username}'s gh token cannot see it: check that token carries every scope in vars/github-required-scopes.yml"
fi

# Present configuration source choice, unless this machine was just added as a new host
# above, which has already settled it. The block keeps its indentation so the diff shows
# only the guard.
if [[ "${_config_settled:-false}" != "true" ]]; then
echo -e "\n${CYAN}${ARROW}${NC} How would you like to configure this system?"
_option=1
if [[ "$has_remote_config" == "true" ]]; then
  echo -e "   ${_option}) Pull full saved configuration (${config_source_label})"
  _opt_pull=$_option
  (( _option++ ))
  echo -e "   ${_option}) Selective import (choose what to keep) (${config_source_label})"
  _opt_selective=$_option
  (( _option++ ))
fi
if [[ "$has_remote_config" == "true" && "$_has_local_config" == "true" ]]; then
  echo -e "   ${_option}) Merge remote config into local (diff/merge per key)"
  _opt_merge=$_option
  (( _option++ ))
fi
if [[ "$_has_local_config" == "true" ]]; then
  echo -e "   ${_option}) Keep existing local configuration"
  _opt_keep=$_option
  (( _option++ ))
fi
if [[ "$has_config_repo" == "true" && "$_has_local_config" == "true" ]]; then
  echo -e "   ${_option}) Save local config to repo (as ${config_hostname})"
  _opt_push=$_option
  (( _option++ ))
fi
echo -e "   ${_option}) Configure fresh (enter details manually)"
_opt_fresh=$_option

# Recommended default for Enter: pull the saved config when one exists, else
# keep an existing local config, else configure fresh.
if [[ "$has_remote_config" == "true" ]]; then
  _config_default="${_opt_pull}"
elif [[ -n "${_opt_keep:-}" ]]; then
  _config_default="${_opt_keep}"
else
  _config_default="${_opt_fresh}"
fi

# A typo must NOT kill the run — promptChoice re-prompts until a valid option is
# entered. Every printed option got a sequential number 1.._opt_fresh, so an
# in-range integer always matches exactly one branch below. Enter takes the
# recommended default shown in brackets.
_config_choice=$(promptChoice "   Choice [1-${_opt_fresh}] (Enter for [${_config_default}]): " "$_opt_fresh" "$_config_default")

if [[ "$has_remote_config" == "true" ]] && [[ "${_config_choice}" == "${_opt_pull}" ]]; then
  backup_config "$localhost_yml"
  printf '%s' "$raw_content" | base64 -d > "$localhost_yml"
  success "Configuration pulled (${config_source_label})"

elif [[ "$has_remote_config" == "true" ]] && [[ "${_config_choice}" == "${_opt_selective:-}" ]]; then
  backup_config "$localhost_yml"
  selective_config_import "$raw_content" "$localhost_yml"
  success "Selective import (${config_source_label})"

  # Prompt for essential keys that were excluded
  if ! probe_yes 1 grep -q '^user_login:' "$localhost_yml"; then
    info "user_login was excluded — entering identity details"
    echo ""
    user_login=$(promptDefault "   User login [$(whoami)] (Enter to accept): " "$(whoami)" 3)
    user_name=$(promptDefault "   Full name [${user_login}] (Enter to accept): " "$user_login" 1)
    user_email="$(promptForValue 'email address' email)"
    {
      printf 'user_login: "%s"\n' "$user_login"
      printf 'user_name: "%s"\n' "$user_name"
      printf 'user_email: "%s"\n' "$user_email"
    } >> "$localhost_yml"
    success "Identity added to configuration"
  fi
  if ! probe_yes 1 grep -q '^github_accounts:' "$localhost_yml"; then
    info "github_accounts was excluded — entering GitHub accounts"
    prompt_github_accounts_yaml >> "$localhost_yml"
    success "GitHub accounts added to configuration"
  fi

elif [[ -n "${_opt_merge:-}" ]] && [[ "${_config_choice}" == "${_opt_merge}" ]]; then
  backup_config "$localhost_yml"
  merge_config_import "$raw_content" "$localhost_yml"
  success "Merge complete"

elif [[ -n "${_opt_keep:-}" ]] && [[ "${_config_choice}" == "${_opt_keep}" ]]; then
  success "Keeping existing localhost.yml"

elif [[ -n "${_opt_push:-}" ]] && [[ "${_config_choice}" == "${_opt_push}" ]]; then
  push_config_to_repo "$localhost_yml" "$config_repo" "$config_host_path" "$config_hostname"
  success "Configuration saved to github.com/${config_repo} (hosts/${config_hostname}.yml)"

elif [[ "${_config_choice}" == "${_opt_fresh}" ]]; then
  echo ""
  user_login=$(promptDefault "   User login [$(whoami)] (Enter to accept): " "$(whoami)" 3)
  user_name=$(promptDefault "   Full name [${user_login}] (Enter to accept): " "$user_login" 1)
  user_email="$(promptForValue 'email address' email)"

  {
    printf 'user_login: "%s"\n' "$user_login"
    printf 'user_name: "%s"\n' "$user_name"
    printf 'user_email: "%s"\n' "$user_email"
    prompt_github_accounts_yaml
  } > "$localhost_yml"

  success "Configuration written"
else
  error "Invalid choice: ${_config_choice}"
  exit 1
fi
fi  # end: the configuration menu, skipped for a machine just added as a new host

fi  # end: interactive config import (headless wrote localhost.yml via hl_write_localhost_yml above)
completed

title "Ansible Vault Configuration"
vault_pass_file=~/Projects/fedora-desktop/vault-pass.secret
if [[ "$HEADLESS" == "true" ]]; then
  hl_reconcile_vault "$localhost_yml" "$vault_pass_file"
elif grep -qF '!vault' "$localhost_yml" 2>/dev/null; then
  # localhost.yml has encrypted values — need the matching vault password
  if [[ -f "$vault_pass_file" ]] && [[ -s "$vault_pass_file" ]]; then
    # Test existing vault password against encrypted values
    if ansible localhost -c local -e "@$localhost_yml" -m debug -a "msg=vault_ok" \
       --vault-id "localhost@$vault_pass_file" 2>/dev/null | grep -q "vault_ok"; then
      success "Existing vault password verified"
    else
      error "Existing vault-pass.secret cannot decrypt localhost.yml"
      echo -e "   ${YELLOW}${ARROW}${NC} The file exists but the password is wrong."
      echo -e "   Enter the correct vault password (from your password manager)."
      # Verify-before-write: re-prompt until the entry decrypts, or abort loudly.
      if ! vaultPass=$(prompt_verified_vault_password "$localhost_yml"); then
        error "No usable vault password — cannot continue."
        exit 1
      fi
      # printf avoids the trailing newline echo would add — the vault password must be exact
      printf '%s' "$vaultPass" > "$vault_pass_file"
      chmod 600 "$vault_pass_file"
      success "Vault password updated"
    fi
  else
    echo -e "\n${CYAN}${ARROW}${NC} Your localhost.yml has vault-encrypted values."
    echo -e "   Enter your vault password (from your password manager)."
    # Verify-before-write: re-prompt until the entry decrypts, or abort loudly.
    if ! vaultPass=$(prompt_verified_vault_password "$localhost_yml"); then
      error "No usable vault password — cannot continue."
      exit 1
    fi
    # printf avoids the trailing newline echo would add — the vault password must be exact
    printf '%s' "$vaultPass" > "$vault_pass_file"
    chmod 600 "$vault_pass_file"
    success "Vault password configured"
  fi
elif [[ -f "$vault_pass_file" ]]; then
  success "Existing vault password found"
else
  info "Setting up Ansible vault"
  echo -e "\n${CYAN}${ARROW}${NC} Enter a new vault password (or leave blank to auto-generate a strong one)."
  echo -e "   You will be asked to type it twice to catch typos."
  # Brand-new password: nothing to verify against, so double-enter to catch typos.
  # promptSecretConfirmed re-prompts until both entries match; empty is allowed
  # here and means auto-generate.
  vaultPass=$(promptSecretConfirmed "Vault password (blank = auto-generate)")
  if [[ "" == "$vaultPass" ]]; then
    vaultPass="$(openssl rand -base64 32)"
    success "Generated new vault password"
  else
    success "Vault password configured"
  fi
  # printf avoids the trailing newline echo would add — the vault password must be exact
  printf '%s' "$vaultPass" > "$vault_pass_file"
  chmod 600 "$vault_pass_file"
fi
# Secret no longer needed in memory — the password now lives only in the 0600 file.
unset vaultPass
completed

title "GitHub SSH Key Passphrase"
# GitHub SSH keys (github_*) are full account keys — they must be passphrase-protected.
# The passphrase is stored in the vault so the Ansible playbook can manage keys idempotently.
_github_ssh_passphrase=""

if [[ "$HEADLESS" == "true" && "$HL_GITHUB_ACCOUNTS" == "none" ]]; then
  # Empty-GitHub path (Plan 00082): no GitHub account keys exist, so there is
  # nothing to vault-encrypt a passphrase for.
  info "Headless: GitHub not configured — no github_ssh_passphrase to set up"
elif probe_yes 1 grep -q 'github_ssh_passphrase:' "$localhost_yml"; then
  success "github_ssh_passphrase already configured in localhost.yml"
else
  if [[ "$HEADLESS" == "true" ]]; then
    # Headless: the GitHub account keys reuse the resolved SSH passphrase (D6 keeps
    # them passphrase-protected). Required in preflight, so it is always non-empty.
    _github_ssh_passphrase="$HL_GITHUB_SSH_PASSPHRASE"
    info "Headless: using the provided SSH passphrase for GitHub account keys"
  else
    info "GitHub SSH keys require a passphrase (these are full account keys, not deploy keys)"
    echo
    if [[ -n "$_ssh_key_password" ]]; then
      if confirm "Use the same password as your main SSH key (~/.ssh/id) for all GitHub keys?" y; then
        _github_ssh_passphrase="$_ssh_key_password"
        success "Using same password as ~/.ssh/id"
      fi
    fi

    if [[ -z "$_github_ssh_passphrase" ]]; then
      info "Hint: your login password is a convenient choice"
      _github_ssh_passphrase=$(promptSecretConfirmed "GitHub SSH keys passphrase")
    fi
  fi

  info "Encrypting github_ssh_passphrase and saving to vault..."
  # printf avoids trailing newline that echo adds — passphrase must be exact
  _encrypted=$(printf '%s' "$_github_ssh_passphrase" | ansible-vault encrypt_string \
    --stdin-name 'github_ssh_passphrase')
  printf '\n%s\n' "$_encrypted" >> "$localhost_yml"
  success "github_ssh_passphrase saved to localhost.yml (vault-encrypted)"
fi
# The SSH-key password was only needed as a default offer above — drop it now.
# L3: removed the dead `unset _confirm_passphrase` (that var was never set); the
# plaintext `password` is already unset at its last use in the keygen step.
unset _ssh_key_password _encrypted
completed

title "Setting Up GitHub Multi-Account Access"
if [[ "$HEADLESS" == "true" && "$HL_GITHUB_ACCOUNTS" == "none" ]]; then
  # Empty-GitHub path (Plan 00082): localhost.yml carries an explicit empty
  # `github_accounts: {}` (Task 2.3) — the bare `grep -q 'github_accounts'` below
  # would false-positive on that literal string, so check explicitly instead.
  success "No GitHub identity configured — nothing to authenticate"
elif probe_yes 1 grep -q 'github_accounts' "$localhost_yml"; then
  # gh-account-setup.bash handles: per-account gh auth, OAuth scope audit,
  # SSH key generation, programmatic key upload (gh ssh-key add), and
  # isolated SSH verification. Pass passphrase via env if already in memory
  # (fresh-install path); otherwise the script decrypts from vault itself.
  GITHUB_SSH_PASSPHRASE="${_github_ssh_passphrase:-}" \
  LOCALHOST_YML="$localhost_yml" \
  VAULT_PASS_FILE="$vault_pass_file" \
  RUN_BASH_HEADLESS="$HEADLESS" \
    ./scripts/gh-account-setup.bash --setup-all
else
  success "Single account setup — no additional accounts to authenticate"
fi
# Passphrase has been handed off (env var to the setup script / vault-encrypted in
# localhost.yml) — clear it from this shell before the long playbook run.
unset _github_ssh_passphrase
completed

title "Running Ansible Playbooks"
# Pulled again before the plays, or with RUN_BASH_GIT_REF set put on that ref again (a
# commit stays where it is; a branch moves to its origin tip). The origin is left as the
# repository step set it: HTTPS with no GitHub identity, SSH otherwise.
fd_checkout ~/Projects/fedora-desktop "$(command git -C ~/Projects/fedora-desktop remote get-url origin)" pull
success "Repository ready for the plays"
checkout_gate "$HOME/Projects/fedora-desktop"  # before the agent goes: an SSH fetch may need it

# V3.12: this pull is the LAST git op needing the login SSH key. Kill the ssh-agent
# NOW (not at EXIT) so the unlocked key is not reachable via $SSH_AUTH_SOCK across
# ansible-galaxy, the whole main playbook, optional playbooks, and reboot. hl_cleanup
# is only a backstop. No-op on interactive runs (no agent was started).
if [[ "$HEADLESS" == "true" ]]; then
  hl_ssh_agent_stop
  info "Headless: ssh-agent torn down after the last git operation"
fi

info "Installing Ansible requirements"
# Do NOT suppress output — this is a supply-chain install (pulls roles/collections
# from Galaxy/Git). Tee to a log so the user can see exactly what was fetched, and
# surface the log if the install fails (set -e then aborts the run).
#
# --keep-scm-meta keeps the .git directory of any scm: git role. Without it
# ansible-galaxy exports a bare file tree, so a role vendored under .ansible/
# has no remote and no history — a fix made there cannot be committed, reviewed
# or pushed upstream, and the only way to contribute one back is to clone the
# project separately and reapply the change by hand. Roles land in gitignored
# .ansible/, so the extra metadata never reaches this repository.
_galaxy_log=$(mktemp)
if ! ansible-galaxy install --keep-scm-meta -r requirements.yml 2>&1 | tee "$_galaxy_log"; then
  error "ansible-galaxy install failed — see output above (log: $_galaxy_log)"
  exit 1
fi
rm -f "$_galaxy_log"
success "Requirements installed"

info "Executing main configuration playbook"
echo -e "${YELLOW}${INFO} This may take several minutes...${NC}\n"

# Run main playbook normally with full colors.
# B1: under set -e a failing playbook exits the run BEFORE `main_exit_code=$?` can
# capture it, so the failure-handling UX below (issue report, continue-anyway
# prompt) never runs. Seed 0 and capture with `|| main_exit_code=$?` so the
# failure is handled here instead of silently aborting.
main_exit_code=0

# Headless: forward the provisioning profile to the main playbook when the operator
# pinned it (RUN_BASH_PROVISIONING_PROFILE); otherwise the playbook auto-detects it.
_main_pb_args=()
if [[ "$HEADLESS" == "true" && -n "${RUN_BASH_PROVISIONING_PROFILE:-}" ]]; then
  _main_pb_args+=(-e "provisioning_profile=${RUN_BASH_PROVISIONING_PROFILE}")
fi

# Headless: the prompt colour. Interactive runs ask on first run; a headless run has nobody to
# ask, so the operator names it here and it reaches play-basic-configs.yml as an extra-var, which
# outranks the hostname override, the existing file and the prompt. Validated against the
# colour functions /var/local/colours defines, because a wrong name would be sourced into every
# interactive shell on the box as a command that does not exist.
if [[ "$HEADLESS" == "true" && -n "${RUN_BASH_PS1_COLOUR:-}" ]]; then
  case "$RUN_BASH_PS1_COLOUR" in
    white|whiteBold|red|redBold|green|greenBold|yellow|yellowBold|blue|blueBold|purple|purpleBold|lightblue|lightblueBold)
      _main_pb_args+=(-e "PS1_Colour=${RUN_BASH_PS1_COLOUR}") ;;
    *)
      hl_abort "prompt colour" "RUN_BASH_PS1_COLOUR='${RUN_BASH_PS1_COLOUR}' is not a colour this repo defines" \
        "use one of: white whiteBold red redBold green greenBold yellow yellowBold blue blueBold purple purpleBold lightblue lightblueBold" ;;
  esac
fi

# -k ignores any cached sudo timestamp, so this is true ONLY for genuine
# passwordless (NOPASSWD) sudo. Without -k, an earlier `sudo` in this run
# leaves a cached ticket that makes this pass, skipping --ask-become-pass —
# but ansible become runs in its own tty (Fedora tty_tickets) and can't use
# that cache, so it fails with "premature end of stream waiting for become
# success". Detecting real NOPASSWD here routes password sudo to --ask-become-pass.
#
# Plan 00073 D3 adds the third branch FIRST: a non-empty HL_SUDO_OPTS means a headless run
# resolved a sudo password in preflight, so hand Ansible the same 0600 file via its native
# --become-password-file (non-interactive; --ask-become-pass would hang with no TTY).
# Checked before the probe so `sudo -k` never runs on that path and never discards the
# timestamp the preflight probe just established.
# ansible-playbook explicitly, never the play file: its shebang re-enters run.bash.
_main_sudo_probe=""
if [[ "${#HL_SUDO_OPTS[@]}" -gt 0 ]]; then
  echo -e "${CYAN}${INFO} Headless: Ansible BECOME password supplied via --become-password-file${NC}"
  ansible-playbook playbooks/playbook-main.yml "${_main_pb_args[@]}" --become-password-file "$HL_SUDO_PW_FILE" || main_exit_code=$?
elif _main_sudo_probe="$(sudo -k -n true 2>&1)"; then
  ansible-playbook playbooks/playbook-main.yml "${_main_pb_args[@]}" || main_exit_code=$?
else
  echo -e "${YELLOW}${INFO} sudo needs a password — Ansible will now prompt you for it (BECOME password; sudo: ${_main_sudo_probe:-a password is required})${NC}"
  ansible-playbook playbooks/playbook-main.yml "${_main_pb_args[@]}" --ask-become-pass || main_exit_code=$?
fi

if [[ $main_exit_code -eq 0 ]]; then
  completed
elif [[ "$HEADLESS" == "true" ]]; then
  # D7: a headless main-playbook failure is FATAL — no PUBLIC-tracker issue prompt, no
  # continue-anyway. Abort LOUD with the exact exit code so the failure is unmissable
  # and the run exits non-zero (never limps on into optional playbooks).
  hl_abort "main playbook" "playbook-main.yml FAILED with exit code ${main_exit_code}" \
    "scroll up for the failing Ansible task's output; fix the cause and re-run. Headless never files an issue or continues past a main-playbook failure."
else
  error "Main playbook failed with exit code: $main_exit_code"

  # Offer to create GitHub issue (posts to the PUBLIC tracker — default No)
  if confirm "Would you like to create a GitHub issue for this failure? (posts to the PUBLIC tracker)" n; then
    create_github_issue "./playbooks/playbook-main.yml" "$main_exit_code" || warning "The GitHub issue was not created (status $?)" >&2
  fi

  # Ask if user wants to continue despite failure (benign continue — default Yes)
  if ! confirm "Do you want to continue with optional playbooks despite the main playbook failure?" y; then
    error "Installation aborted due to main playbook failure"
    exit $main_exit_code
  fi
fi

## ── Restore Projects ─────────────────────────────────────────────────────────

title "Restoring Projects"
_pull_projects_script=~/Projects/fedora-desktop/fedora-install/pull-projects.bash
if [[ -f "$_pull_projects_script" ]]; then
  _do_restore=false
  if [[ "$HEADLESS" == "true" ]]; then
    # Headless: opt-in via RUN_BASH_RESTORE_PROJECTS=1 (default off — a fresh server
    # usually has no project manifest yet). No prompt.
    if [[ "${RUN_BASH_RESTORE_PROJECTS:-0}" == "1" ]]; then
      _do_restore=true
    else
      info "Headless: RUN_BASH_RESTORE_PROJECTS not set — skipping project restore"
    fi
  elif confirm "Would you like to restore projects from your config repo manifest?" y; then
    _do_restore=true
  fi
  if [[ "$_do_restore" == "true" ]]; then
    if ! "$_pull_projects_script" --account "$primary_gh_username"; then
      warning "Projects restore failed or no manifest found — continuing"
    fi
  fi
else
  warning "pull-projects.bash not found — skipping project restore"
fi

echo -e "\n${GREEN}${BOLD}╔══════════════════════════════════════════════════════════════╗${NC}"
echo -e "${GREEN}${BOLD}║              MAIN INSTALLATION COMPLETE!                    ║${NC}"
echo -e "${GREEN}${BOLD}╚══════════════════════════════════════════════════════════════╝${NC}\n"

fi # end: OPTIONAL_ONLY skip block

## Optional Playbooks Menu System

# Parse a space/comma-separated list of numbers into the array named by $1: the valid ones,
# in order. Filled in place, not printed, so no process substitution is read unchecked (#295).
_parse_number_list() {
  local -n _numbers="$1"
  local input="$2"
  local max="$3"
  local -a tokens
  _numbers=()
  # Global IFS=$'\n\t' excludes spaces, so use explicit IFS for splitting
  IFS=' ,' read -ra tokens <<< "$input"
  for n in "${tokens[@]}"; do
    [[ -z "$n" ]] && continue
    if [[ "$n" =~ ^[0-9]+$ ]] && [[ "$n" -ge 1 ]] && [[ "$n" -le "$max" ]]; then
      _numbers+=("$n")
    else
      warning "Ignoring invalid number: $n (valid range: 1-$max)" >&2
    fi
  done
}

# Function to display menu
show_menu() {
  local category="$1" skip="Skipping remaining $2 installations"
  shift 2
  local playbooks=("$@")
  local choice _wl_nums=() _bl_nums=()

  while true; do
    printf '%b\n' "\n${CYAN}${BOLD}$category Playbooks${NC}" "${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"

    local i=1
    for pb in "${playbooks[@]}"; do
      local name
      name=$(basename "$pb" .yml | sed 's/^play-//' | tr '-' ' ' | sed 's/\b\(.\)/\u\1/g')
      echo -e "  ${BOLD}$i)${NC} $name"
      ((i++))
    done
    printf '%b\n' "  ${BOLD}A)${NC} Run all" "  ${BOLD}W)${NC} Whitelist — enter numbers to run (e.g. 1 3 5 or 1,3,5)" \
      "  ${BOLD}B)${NC} Blacklist — enter numbers to skip, run all others" "  ${BOLD}S)${NC} Skip to next section" \
      "  ${BOLD}Q)${NC} Quit optional installations"

    echo
    # Defect 3: EOF (closed stdin, e.g. `--optional-only < /dev/null`) must not
    # spin the menu loop forever. A skip (end of input, or Q) returns 0: the call sites
    # are bare statements, so any non-zero is show_menu's own failure and stops the run.
    if ! read -rp "Enter your choice: " choice; then
      info "No input (stdin closed) — skipping menu"
      info "$skip"
      return 0
    fi

    case "$choice" in
      [1-9]|[1-9][0-9])
        if [[ $choice -le ${#playbooks[@]} ]]; then
          run_playbook "${playbooks[$((choice-1))]}"
        else
          error "Invalid selection: $choice (choose 1-${#playbooks[@]})"
          echo -e "${YELLOW}${ARROW} Please try again${NC}\n"
          sleep 1
        fi
        ;;
      [Aa])
        for pb in "${playbooks[@]}"; do
          run_playbook "$pb"
        done
        break
        ;;
      [Ww])
        # Defect 3: EOF on the sub-prompt must not spin — skip the menu cleanly.
        if ! read -rp "Enter numbers to run (space or comma separated): " _wl_input; then
          info "No input (stdin closed) — skipping menu"
          info "$skip"
          return 0
        fi
        _parse_number_list _wl_nums "$_wl_input" "${#playbooks[@]}"
        if [[ ${#_wl_nums[@]} -eq 0 ]]; then
          warning "No valid numbers entered — try again"
        else
          for n in "${_wl_nums[@]}"; do
            run_playbook "${playbooks[$((n-1))]}"
          done
          break
        fi
        ;;
      [Bb])
        # Defect 3: EOF on the sub-prompt must not spin — skip the menu cleanly.
        if ! read -rp "Enter numbers to skip (space or comma separated, Enter to run all): " _bl_input; then
          info "No input (stdin closed) — skipping menu"
          info "$skip"
          return 0
        fi
        _parse_number_list _bl_nums "$_bl_input" "${#playbooks[@]}"
        local _idx=1
        for pb in "${playbooks[@]}"; do
          local _skip=false
          for n in "${_bl_nums[@]}"; do
            if [[ "$_idx" -eq "$n" ]]; then
              _skip=true
              break
            fi
          done
          if [[ "$_skip" == "false" ]]; then
            run_playbook "$pb"
          fi
          ((_idx++))
        done
        break
        ;;
      [Ss])
        break
        ;;
      [Qq])
        info "$skip"
        return 0
        ;;
      *)
        error "Invalid choice: '$choice'"
        echo -e "${YELLOW}${ARROW} Please enter a number, A, W, B, S, or Q${NC}\n"
        sleep 1
        ;;
    esac
  done
}

# Hardware detection function
check_hardware() {
  local playbook="$1" pb_name pci mods usb
  pb_name=$(basename "$playbook")
  
  case "$pb_name" in
    *nvidia*)
      if ! pci=$(lspci 2>&1) || { [[ "${pci,,}" != *nvidia* ]] && ! mods=$(lsmod 2>&1); }; then
        echo "${YELLOW}[COULD NOT LOOK]${NC}"
      elif [[ "${pci,,}" == *nvidia* ]]; then
        echo "${GREEN}[RECOMMENDED]${NC}"
      elif [[ "${mods,,}" == *nouveau* ]]; then
        echo "${YELLOW}[MAYBE]${NC}"
      else
        echo "${RED}[NOT DETECTED]${NC}"
      fi
      ;;
    *displaylink*)
      if ! usb=$(lsusb 2>&1); then
        echo "${YELLOW}[COULD NOT LOOK]${NC}"
      elif [[ "${usb,,}" == *displaylink* ]]; then
        echo "${GREEN}[RECOMMENDED]${NC}"
      else
        echo "${YELLOW}[MANUAL CHECK]${NC}"
      fi
      ;;
    *tlp*|*battery*)
      if [[ -d /sys/class/power_supply/BAT0 ]] || [[ -d /sys/class/power_supply/BAT1 ]]; then
        echo "${GREEN}[RECOMMENDED]${NC}"
      else
        echo "${RED}[DESKTOP]${NC}"
      fi
      ;;
    *)
      echo "${YELLOW}[CHECK MANUALLY]${NC}"
      ;;
  esac
}

# Optional Playbooks Section
echo -e "\n${MAGENTA}${BOLD}Optional Configurations${NC}"
echo -e "${MAGENTA}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"

# --optional-only runs plays with no install before them, so it meets the gate here; a missing
# checkout is left to the "run the full install first" refusals below.
[[ "$OPTIONAL_ONLY" != "true" || ! -d ~/Projects/fedora-desktop ]] || checkout_gate "$HOME/Projects/fedora-desktop"
if [[ "$HEADLESS" == "true" ]]; then
  hl_run_optional_playbooks
elif [[ "$OPTIONAL_ONLY" == "true" ]] || confirm "Would you like to install optional components?" y; then
  # L4: --optional-only with no prior install has no cloned repo. Fail with a
  # clear "run the full install first" message rather than a terse cd error.
  if [[ ! -d ~/Projects/fedora-desktop ]]; then
    error "$HOME/Projects/fedora-desktop not found — the repo has not been cloned yet."
    printf '%b\n' "${YELLOW}${ARROW} Run the full install first (./run.bash, no --optional-only),${NC}" \
      "${YELLOW}${ARROW} which clones the repo and performs core setup.${NC}"
    exit 1
  fi
  cd ~/Projects/fedora-desktop || { error "Cannot cd into ~/Projects/fedora-desktop"; exit 1; }

  # Common optional playbooks
  if [[ -d playbooks/imports/optional/common ]]; then
    # find's status (#295): a failed scan would read as an empty category, offered nothing.
    # Captured first, since a wait "$!" after < <(...) can fail falsely under load (#321).
    playbooks_text=$(find playbooks/imports/optional/common -name "*.yml" -type f | sort)
    ! IFS=$'\n' read -r -d '' -a common_playbooks <<<"$playbooks_text"
    if [[ ${#common_playbooks[@]} -gt 0 ]]; then
      info "Found ${#common_playbooks[@]} common optional playbooks"
      show_menu "Common Optional" optional "${common_playbooks[@]}"
    fi
  fi

  # Hardware-specific playbooks — auto-run detected, skip undetected, prompt for uncertain
  if [[ -d playbooks/imports/optional/hardware-specific ]]; then
    playbooks_text=$(find playbooks/imports/optional/hardware-specific -name "*.yml" -type f | sort)
    ! IFS=$'\n' read -r -d '' -a hw_playbooks <<<"$playbooks_text"
    if [[ ${#hw_playbooks[@]} -gt 0 ]]; then
      printf '%b\n' "\n${CYAN}${BOLD}Hardware-Specific Playbooks${NC}" "${CYAN}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
      info "Analyzing your hardware..."

      hw_auto=()
      hw_prompt=()
      for pb in "${hw_playbooks[@]}"; do
        name=$(basename "$pb" .yml | sed 's/^play-//' | tr '-' ' ' | sed 's/\b\(.\)/\u\1/g')
        hw_status=$(check_hardware "$pb")
        if echo "$hw_status" | grep -q "RECOMMENDED"; then
          hw_auto+=("$pb")
          success "Hardware detected — will auto-run: $name"
        elif echo "$hw_status" | grep -q "NOT DETECTED\|DESKTOP"; then
          info "Hardware not detected — skipping: $name"
        else
          hw_prompt+=("$pb")
          warning "Needs manual check: $name $hw_status"
        fi
      done

      # Auto-run recommended hardware playbooks
      for pb in "${hw_auto[@]}"; do
        run_playbook "$pb"
      done

      # Prompt for uncertain hardware playbooks
      if [[ ${#hw_prompt[@]} -gt 0 ]]; then
        if confirm "Would you like to configure hardware-specific components that need manual checking?" y; then
          # B3: Q returns 0 (it prints the skip line itself), so the bare statement is
          # safe under set -e.
          show_menu "Hardware-Specific" hardware-specific "${hw_prompt[@]}"
        fi
      fi
    fi
  fi
  
  # Untested playbooks warning
  if [[ -d playbooks/imports/optional/untested ]]; then
    playbooks_text=$(find playbooks/imports/optional/untested -name "*.yml" -type f | sort)
    ! IFS=$'\n' read -r -d '' -a untested_playbooks <<<"$playbooks_text"
    if [[ ${#untested_playbooks[@]} -gt 0 ]]; then
      printf '%b\n' "\n${RED}${BOLD}⚠ UNTESTED Playbooks (Fedora $fedora_version)${NC}" "${RED}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
      error "Found ${#untested_playbooks[@]} untested playbooks for Fedora $fedora_version"
      echo -e "${RED}${BOLD}These have NOT been tested on Fedora $fedora_version and may fail:${NC}"
      for pb in "${untested_playbooks[@]}"; do
        name=$(basename "$pb" .yml | sed 's/^play-//' | tr '-' ' ' | sed 's/\b\(.\)/\u\1/g')
        echo -e "  ${RED}⚠${NC} $name"
      done
      echo -e "\n${YELLOW}These require careful manual testing before use.${NC}"
      
      if confirm "Would you like to attempt running untested playbooks? (NOT RECOMMENDED)" n; then
        echo -e "${RED}${BOLD}WARNING: These playbooks may fail or cause issues!${NC}"
        # B3: Q returns 0, so set -e does not abort the installer.
        show_menu "Untested (USE WITH CAUTION)" untested "${untested_playbooks[@]}"
      fi
    fi
  fi
  
  # Experimental playbooks warning
  if [[ -d playbooks/imports/optional/experimental ]]; then
    playbooks_text=$(find playbooks/imports/optional/experimental -name "*.yml" -type f | sort)
    ! IFS=$'\n' read -r -d '' -a exp_playbooks <<<"$playbooks_text"
    if [[ ${#exp_playbooks[@]} -gt 0 ]]; then
      printf '%b\n' "\n${YELLOW}${BOLD}⚠ Experimental Playbooks${NC}" "${YELLOW}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
      warning "Found ${#exp_playbooks[@]} experimental playbooks"
      echo -e "${YELLOW}These are experimental and should only be run if you know what you're doing:${NC}"
      for pb in "${exp_playbooks[@]}"; do
        name=$(basename "$pb" .yml | sed 's/^play-//' | tr '-' ' ' | sed 's/\b\(.\)/\u\1/g')
        echo -e "  ${YELLOW}•${NC} $name"
      done
      echo -e "\n${YELLOW}Run these manually if needed: ${BOLD}./playbooks/imports/optional/experimental/play-*.yml${NC}"
    fi
  fi
fi
# Exits 1, before the setup marker, when any optional play failed.
optional_summary

# Final completion message
echo -e "\n${GREEN}${BOLD}╔══════════════════════════════════════════════════════════════╗${NC}"
echo -e "${GREEN}${BOLD}║                    ALL DONE!                                ║${NC}"
echo -e "${GREEN}${BOLD}╚══════════════════════════════════════════════════════════════╝${NC}\n"

printf '%b\n' "${CYAN}${BOLD}Optional next steps${NC} (run after reboot):" \
  "  ${ARROW} Optional setup scripts (rclone cloud storage, etc.):" \
  "    ${BOLD}cd ~/Projects/fedora-desktop${NC}" "    ${BOLD}./scripts/setup.bash${NC}" ""

# Mark setup complete so the GNOME autostart doesn't re-fire after reboot
mkdir -p ~/.local/state
touch ~/.local/state/fedora-desktop-setup-complete

title "System Reboot"
warning "A reboot is recommended to complete the configuration"
if [[ "$HEADLESS" == "true" ]]; then
  # Headless: reboot only when explicitly asked (RUN_BASH_REBOOT=1). Default: finish
  # cleanly and leave the box up so the operator/orchestrator controls the reboot.
  if [[ "${RUN_BASH_REBOOT:-0}" == "1" ]]; then
    success "Headless provisioning complete — rebooting now (RUN_BASH_REBOOT=1)"
    _sudo reboot now
  else
    success "Headless provisioning complete! Reboot when convenient (set RUN_BASH_REBOOT=1 to auto-reboot)."
    exit 0
  fi
elif confirm "Ready to reboot now?" n; then
  echo -e "${YELLOW}${INFO} Rebooting system...${NC}"
  _sudo reboot now
else
  success "Installation complete!"
  echo -e "${YELLOW}${INFO} Remember to reboot your system when convenient${NC}"
  exit 0
fi
}  # end main()

# Run the whole thing inside an explicit subshell so set -e / IFS / trap / exit
# are contained and never leak into a sourcing shell (H4). By the time main runs,
# bash has already parsed the entire file, so the `git pull` steps inside cannot
# corrupt a still-streaming executed file (B5).
( main "$@" )
