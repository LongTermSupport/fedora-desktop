# shellcheck shell=bash
# Sourced by the suites and the gate (qa-lxc-attach-streams.bash) that run a command of the pinned ccy release
# (files/usr/local/share/ccy/ccy-release.pin, Plan 00270 Task 4.3), so each fetches it the way the
# play installs it: the asset of the pinned tag, refused unless its sha256 is the pinned one.
#
# The caller sets RELEASE_PIN to the pin's path before calling ccy_release_init.
#
# ccy_release_init — sets RELEASE_TAG (vX.Y.Z), RELEASE_VERSION (X.Y.Z), RELEASE_GOARCH and
# RELEASE_URL from the pin and this machine; returns 1, saying why, when it cannot.
# pin_value <key> — a `key: value` line of the pin, at any indent.
# fetch_pinned <asset> <dest> — the release asset, refused unless its sha256 is the pinned one.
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
