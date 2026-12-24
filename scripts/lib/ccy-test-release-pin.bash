# shellcheck shell=bash
# Sourced by the suites and the gates (qa-lxc-attach-streams.bash, qa-nokill-containerwatch.bash)
# that run a command of the pinned ccy release (files/usr/local/share/ccy/ccy-release.pin, Plan
# 00270 Task 4.3), so each fetches it the way the play installs it: the asset of the pinned tag,
# refused unless its sha256 is the pinned one.
#
# The caller sets RELEASE_PIN to the pin's path before calling ccy_release_init or
# exec_release_gate.
#
# ccy_release_init — sets RELEASE_TAG (vX.Y.Z), RELEASE_VERSION (X.Y.Z), RELEASE_GOARCH and
# RELEASE_URL from the pin and this machine; returns 1, saying why, when it cannot.
# pin_value <key> — a `key: value` line of the pin, at any indent.
# fetch_pinned <asset> <dest> — the release asset, refused unless its sha256 is the pinned one.
# exec_release_gate <command> [args...] — runs a QA command of the release in the caller's place,
# from a cache in the user's home whose copy is checked on every run and fetched again when its
# sha256 is not the pinned one; exits 2, saying why, when there is no such copy to run.
pin_value() { awk -v k="$1:" '$1 == k { print $2 }' "$RELEASE_PIN"; }

ccy_release_init() {
    RELEASE_TAG="$(pin_value ccy_version)"
    if [[ ! "$RELEASE_TAG" =~ ^v[0-9]+[.][0-9]+[.][0-9]+$ ]]; then
        echo "FAIL: $RELEASE_PIN gives no ccy_version vX.Y.Z (got '$RELEASE_TAG')" >&2
        return 1
    fi
    RELEASE_VERSION="${RELEASE_TAG#v}"
    case "$(uname -m)" in
    x86_64) RELEASE_GOARCH=amd64 ;;
    aarch64) RELEASE_GOARCH=arm64 ;;
    *)
        echo "FAIL: no ccy release architecture for $(uname -m) (vars/ccy-arch.yml)" >&2
        return 1
        ;;
    esac
    RELEASE_URL="https://github.com/LongTermSupport/lts-agentic-ccy/releases/download/$RELEASE_TAG"
    # Exported because only the sourcing suite reads them.
    export RELEASE_VERSION RELEASE_GOARCH
}

fetch_pinned() {
    local sha
    sha="$(pin_value "$1")"
    if [[ ! "$sha" =~ ^[0-9a-f]{64}$ ]]; then
        echo "FAIL: $RELEASE_PIN pins no sha256 for $1" >&2
        return 1
    fi
    if ! curl -fsSL --retry 3 -o "$2" "$RELEASE_URL/$1"; then
        echo "FAIL: could not download $RELEASE_URL/$1" >&2
        return 1
    fi
    if ! sha256sum --check --quiet <<<"$sha  $2"; then
        echo "FAIL: $1's sha256 is not the pinned $sha" >&2
        return 1
    fi
}

exec_release_gate() {
    local asset cache part
    ccy_release_init || exit 2
    asset="$1-linux-$RELEASE_GOARCH"
    shift
    cache="${XDG_CACHE_HOME:-${HOME:?HOME is not set}/.cache}/fedora-desktop-qa/ccy-release-$RELEASE_VERSION"
    mkdir -p "$cache" || exit 2
    if [[ ! -f "$cache/$asset" ]] || ! sha256sum --check --quiet <<<"$(pin_value "$asset")  $cache/$asset"; then
        part="$(mktemp -p "$cache" ".$asset.XXXXXX")" || exit 2
        if ! fetch_pinned "$asset" "$part"; then
            rm -f "$part"
            exit 2
        fi
        chmod 0755 "$part" && mv -f "$part" "$cache/$asset" || exit 2
    fi
    exec "$cache/$asset" "$@"
}
