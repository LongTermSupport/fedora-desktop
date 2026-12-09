# ============================================================================
# Build stage: compile PHPantom LSP from source with musl for a static binary
# ============================================================================
# The pre-built PHPantom binary requires GLIBC 2.39 (built on Ubuntu 24.04),
# but our runtime base image is Debian 12 bookworm (GLIBC 2.36).
# Building with musl produces a fully static binary that works on any Linux.
FROM rust:slim AS phpantom-builder
RUN apt-get update && apt-get install -y --no-install-recommends \
    musl-tools \
    git \
    && rm -rf /var/lib/apt/lists/*
# The musl target is the build's own architecture (x86_64 or aarch64; rust:slim and musl-tools
# are published for both), and the binary is copied to a fixed path so the runtime stage's COPY
# names no architecture.
RUN rustup target add "$(uname -m)-unknown-linux-musl"
# Pin to a specific release tag for reproducible builds
RUN git clone --depth 1 --branch 0.7.0 https://github.com/AJenbo/phpantom_lsp.git /build
WORKDIR /build
RUN target="$(uname -m)-unknown-linux-musl" \
    && cargo build --release --target "${target}" \
    && cp "target/${target}/release/phpantom_lsp" /build/phpantom_lsp
# The static binary will be copied into the runtime image below

# ============================================================================
# Build stage: the files of this image built from fedora-desktop's own source
# ============================================================================
# ccy-start-claude (Go, src-go/cmd/) is built here, from the public repository
# cloned at the commit CCY_SOURCE_COMMIT names, so the build context stays the repository's own files and a pipeline
# that stages them, pinned by checksum, can build this image (issue 235). Only the paths
# image-source-paths lists are taken from that commit, so a build that reads any other path
# fails rather than building from a source the key below does not cover. The list is git
# pathspecs, generated from this stage's own go build lines by
# scripts/git-hooks/lib/ccy-image-source-paths.bash (CLAUDE/QA.md#ccy-image-sources): the
# packages the command builds from and the module files, so `set -f`
# keeps the shell from globbing them. The play passes the last commit that changed one of those
# paths (git log -1 HEAD -- <paths>), not its checkout's HEAD, and writes it to source-commit for
# the launcher's rebuilds; a files-only pipeline passes the commit it pins. The commit must be on
# GitHub (pushed) for the fetch to find it. The ARG changes only when the image's own source
# does, so a commit that touches nothing the image is built from (another Go command's code
# included, issue 285) leaves this stage, and the image's id, as they were (issue 277); the
# pre-commit hook asks for a container version bump on exactly the changes these paths match.
#
# The image's tag is the Go toolchain src-go/go.mod pins on its toolchain line; the build fails
# when they differ (GOTOOLCHAIN=local never downloads another). Go builds for the build's own
# architecture (x86_64 or aarch64; golang images are published for both), static
# (CGO_ENABLED=0), because the runtime image is Debian and must link no host glibc, and offline
# from the committed src-go/vendor (-mod=vendor).
#
# teamchat's member kit (bin/teamchat, its plugin and settings.json) is not built here: it is the
# pinned lts-agentic-teamchat release (Plan 00270 Task 3.1), the one play-teamchat.yml installs
# on the host. teamchat-release.pin (tasks/claude-yolo-image.yml copies it into this context)
# names the release, the tree of its tagged commit and each binary's sha256. The member binary
# for this build's architecture is refused unless its sha256 is the pinned one; the plugin and
# settings (the release repository's plugin/ tree, which that repository's tests hold equal to
# what its kit assembles for /opt/claude-yolo/optional/teamchat) are taken from the tagged commit, refused
# unless that commit's tree is the pinned digest; and the binary must print the pinned version
# and digest. This step comes before the source commit's ARG, so a new source commit reuses it.
FROM golang:1.26.11 AS ccy-builder
RUN apt-get update && apt-get install -y --no-install-recommends git ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*
COPY teamchat-release.pin /teamchat-release.pin
RUN set -eu; \
    pin() { awk -v k="$1:" '$1 == k { print $2 }' /teamchat-release.pin; }; \
    arch="$(dpkg --print-architecture)"; \
    version="$(pin teamchat_version)"; \
    digest="$(pin teamchat_source_digest)"; \
    sha="$(pin "teamchat-linux-${arch}")"; \
    if [ -z "${version}" ] || [ -z "${digest}" ] || [ -z "${sha}" ]; then \
        echo "teamchat-release.pin gives no version, digest or teamchat-linux-${arch} sha256" >&2; exit 1; \
    fi; \
    repo=https://github.com/LongTermSupport/lts-agentic-teamchat; \
    curl -fsSL --retry 5 -o /tmp/teamchat "${repo}/releases/download/${version}/teamchat-linux-${arch}"; \
    echo "${sha}  /tmp/teamchat" | sha256sum -c -; \
    git init -q /teamchat; \
    git -C /teamchat fetch -q --depth 1 "${repo}.git" "refs/tags/${version}"; \
    tree="$(git -C /teamchat rev-parse 'FETCH_HEAD^{tree}')"; \
    if [ "${tree}" != "${digest}" ]; then \
        echo "lts-agentic-teamchat ${version}'s tree is ${tree}, not the pinned ${digest}" >&2; exit 1; \
    fi; \
    git -C /teamchat archive -o /tmp/kit.tar FETCH_HEAD plugin; \
    mkdir -p /out/optional/teamchat/bin; \
    tar -xf /tmp/kit.tar -C /out/optional/teamchat --strip-components=1; \
    chmod -R u=rwX,go=rX /out/optional/teamchat; \
    install -m 0755 /tmp/teamchat /out/optional/teamchat/bin/teamchat; \
    got="$(/out/optional/teamchat/bin/teamchat --version)"; \
    if [ "${got}" != "${version} ${digest}" ]; then \
        echo "the teamchat release binary prints '${got}', not the pinned '${version} ${digest}'" >&2; exit 1; \
    fi; \
    rm -rf /teamchat /tmp/teamchat /tmp/kit.tar /teamchat-release.pin
COPY image-source-paths /image-source-paths
ARG CCY_SOURCE_COMMIT=""
RUN set -eu; \
    if [ -z "${CCY_SOURCE_COMMIT}" ]; then \
        echo "CCY_SOURCE_COMMIT is not set: pass --build-arg CCY_SOURCE_COMMIT=<the full 40-hex fedora-desktop commit to build from>" >&2; exit 1; \
    fi; \
    if ! printf '%s\n' "${CCY_SOURCE_COMMIT}" | grep -Eqx '[0-9a-f]{40}'; then \
        echo "CCY_SOURCE_COMMIT='${CCY_SOURCE_COMMIT}' is not a full 40-hex commit id" >&2; exit 1; \
    fi; \
    git init -q /repo; \
    if ! git -C /repo fetch -q --depth 1 https://github.com/LongTermSupport/fedora-desktop.git "${CCY_SOURCE_COMMIT}"; then \
        echo "cannot fetch commit ${CCY_SOURCE_COMMIT} from GitHub: is it pushed?" >&2; exit 1; \
    fi; \
    test "$(git -C /repo rev-parse FETCH_HEAD)" = "${CCY_SOURCE_COMMIT}"; \
    paths="$(cat /image-source-paths)"; \
    if [ -z "${paths}" ]; then echo "image-source-paths lists no path" >&2; exit 1; fi; \
    set -f; \
    git -C /repo archive -o /tmp/source.tar FETCH_HEAD -- ${paths}; \
    set +f; \
    mkdir /src; \
    tar -xf /tmp/source.tar -C /src; \
    rm /tmp/source.tar
WORKDIR /src/src-go
ENV GOTOOLCHAIN=local GOFLAGS=-mod=vendor CGO_ENABLED=0
RUN set -eu; \
    pinned="$(awk '$1 == "toolchain" { print $2 }' go.mod)"; \
    have="$(go env GOVERSION)"; \
    if [ "${pinned}" != "${have}" ]; then \
        echo "src-go/go.mod pins toolchain '${pinned}', this stage has ${have}: move FROM golang: to it" >&2; exit 1; \
    fi; \
    go build -trimpath -buildvcs=false -o /out/ccy-start-claude ./cmd/ccy-start-claude

# Track the latest Node LTS rather than pinning a major. Claude Code raises its
# minimum Node engine over time (e.g. 2.1.x requires >=22); a floating LTS tag
# auto-satisfies that at build time so we don't chase it by hand. node:lts-slim
# is Debian-based, matching the apt layers below; the PHPantom LSP is built
# static with musl (above) so it stays portable even if the base Debian moves.
FROM node:lts-slim AS base

# Accept build arg for Dockerfile hash (calculated by wrapper at build time)
ARG DOCKERFILE_HASH="unknown"

# Metadata
# IMPORTANT: When modifying this Dockerfile, ALWAYS increment claude-yolo-version!
# The hash validates Dockerfile integrity - if hash changes but version doesn't,
# users will get a warning that version wasn't properly updated.
# ⚠️  THIS VALUE MUST MATCH REQUIRED_CONTAINER_VERSION in claude-yolo script!
#     If they don't match, users get infinite rebuild loops.
#     Update BOTH files together: this label AND the script variable.
LABEL claude-yolo-version="2.84.714"
LABEL description="Claude Code YOLO Mode - Isolated container for dangerously-skip-permissions"
# NOTE: the claude-yolo-dockerfile-hash LABEL is set at the END of the final `full` stage
# (PERF-02) so a Dockerfile edit — which changes DOCKERFILE_HASH — only invalidates that
# last label layer instead of cascading a full rebuild of every apt/npm layer below.

# Disable apt's _apt sandbox download user. In rootless podman the chown of
# cache dirs to _apt fails with EPERM, and the downloaded .deb files are then
# unreadable to _apt, breaking apt-get install. Running apt downloads as root
# inside the build container is safe and is the standard workaround for
# rootless OCI builds on Debian-based base images.
RUN echo 'APT::Sandbox::User "root";' > /etc/apt/apt.conf.d/no-sandbox

# Install system dependencies.
#
# THIS IS THE BASE IMAGE EVERY PROJECT INHERITS. A package only one project needs
# does NOT go here: adding it forces a rebuild on every ccy user for a tool they
# never run. It goes in that project's own .claude/ccy/Dockerfile, which FROMs
# this image (fedora-desktop's is at /workspace/.claude/ccy/Dockerfile when you
# are inside its container). Only tooling that is useful in EVERY project
# belongs in this list.
#
# tzdata is named although the base image has it today: the launcher passes the
# host's zone as TZ (e.g. Europe/London), and without /usr/share/zoneinfo glibc
# reads an unknown zone as UTC, silently. Debian 13 dropped tzdata from its
# required set, and node:lts-slim floats onto newer Debian releases.
RUN apt-get update && apt-get install -y --no-install-recommends \
    tzdata \
    curl \
    wget \
    jq \
    ripgrep \
    vim \
    nano \
    less \
    bash-completion \
    htop \
    procps \
    unzip \
    ca-certificates \
    git \
    openssh-client \
    python3 \
    python3-pip \
    python3-venv \
    python3-yaml \
    pipx \
    tini \
    tree \
    shellcheck \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

# fzf from its upstream release, not the Debian package (many releases behind, and without
# options the pickers and the Ctrl+R search use). The sha256 is the one the project publishes in
# fzf_<version>_checksums.txt for this exact asset, so a substituted tarball fails the build.
# The version and sums are read from vars/fzf-pin.yml, the one pin the host plays install
# from too (tasks/claude-yolo-image.yml copies it into this build context).
COPY fzf-pin.yml /tmp/fzf-pin.yml
RUN pin() { awk -F'"' -v k="$1:" 'index($1, k) == 1 { print $2 }' /tmp/fzf-pin.yml; } \
    && arch="$(dpkg --print-architecture)" \
    && version="$(pin fzf_version)" \
    && sha="$(pin "fzf_sha256_${arch}")" \
    && test -n "${version}" && test -n "${sha}" \
    && curl -fsSL --retry 5 -o /tmp/fzf.tar.gz \
        "https://github.com/junegunn/fzf/releases/download/v${version}/fzf-${version}-linux_${arch}.tar.gz" \
    && echo "${sha}  /tmp/fzf.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/fzf.tar.gz -C /usr/local/bin fzf \
    && rm -f /tmp/fzf.tar.gz /tmp/fzf-pin.yml \
    && test "$(fzf --version | cut -d' ' -f1)" = "${version}"

# Install image/PDF processing and web development utilities
# poppler-utils: pdftotext, pdfinfo, pdftoppm, pdfimages (PDF text/image extraction)
# imagemagick:   convert, identify, mogrify (image conversion, resize, inspection)
# ghostscript:   gs (PDF/PS rendering; required by imagemagick for PDF operations)
# sqlite3:       sqlite3 CLI (inspect SQLite databases common in web apps)
# dnsutils:      dig, nslookup, host (DNS debugging)
# netcat-openbsd: nc (port checking, raw HTTP testing)
# moreutils:     sponge, ts, vidir, ifne, parallel (extra Unix utilities)
# pv:            pipe viewer (monitor progress of large data pipelines)
# libimage-exiftool-perl: exiftool (read/write metadata from images, PDFs, video)
RUN apt-get update && apt-get install -y --no-install-recommends \
    poppler-utils \
    imagemagick \
    ghostscript \
    sqlite3 \
    dnsutils \
    netcat-openbsd \
    moreutils \
    pv \
    libimage-exiftool-perl \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

# wl-clipboard: Claude Code's Ctrl+V image paste runs `wl-paste`, and the launcher already
# mounts the host Wayland socket, so this pastes a screenshot from the host clipboard into a
# session. GNOME offers no data-control protocol, so wl-paste must win focus with a 1x1
# window, and Claude calls it with no timeout: if the compositor withholds focus the paste
# would hang. The wrapper in /usr/local/bin (ahead of /usr/bin on PATH) caps each call and
# fails with exit 124 and a message instead. With no Wayland session it fails at once.
RUN apt-get update && apt-get install -y --no-install-recommends wl-clipboard \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/* \
    && printf '%s\n' \
        '#!/bin/bash' \
        'timeout 5 /usr/bin/wl-paste "$@"' \
        'rc=$?' \
        'if [[ $rc -eq 124 ]]; then echo "wl-paste: no answer from the compositor in 5s (GNOME withheld focus?)" >&2; fi' \
        'exit $rc' \
        > /usr/local/bin/wl-paste \
    && chmod 755 /usr/local/bin/wl-paste \
    && test -x /usr/bin/wl-copy

# Install GitHub CLI
RUN curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg | dd of=/usr/share/keyrings/githubcli-archive-keyring.gpg \
    && chmod go+r /usr/share/keyrings/githubcli-archive-keyring.gpg \
    && echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" | tee /etc/apt/sources.list.d/github-cli.list > /dev/null \
    && apt-get update \
    && apt-get install -y gh \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

# Install yq (YAML processor). The asset is chosen by the image's architecture (yq names its
# builds as dpkg does: amd64, arm64) and checked against the sha256 GitHub publishes for it, one
# pin per architecture; an architecture with no pin fails the build. The version and both
# checksums are the ones .claude/ccy/Dockerfile and play-basic-configs.yml pin: bump all three.
ARG YQ_VERSION="4.54.3"
ARG YQ_SHA256_AMD64="129534601871538efe0ba4c5e62a34fb1d5f469bcb975c4fddeb467d82974973"
ARG YQ_SHA256_ARM64="89f69310b61b68d1245065a1241d1fc843f7a36cd6103ffd77ad987613bd1b67"
RUN arch="$(dpkg --print-architecture)" \
    && case "${arch}" in \
        amd64) yq_sha="${YQ_SHA256_AMD64}" ;; \
        arm64) yq_sha="${YQ_SHA256_ARM64}" ;; \
        *) echo "yq: no build pinned for ${arch}" >&2; exit 1 ;; \
    esac \
    && curl -fsSL --retry 5 -o /tmp/yq "https://github.com/mikefarah/yq/releases/download/v${YQ_VERSION}/yq_linux_${arch}" \
    && echo "${yq_sha}  /tmp/yq" | sha256sum -c - \
    && install -m 0755 /tmp/yq /usr/bin/yq \
    && rm -f /tmp/yq \
    && yq --version

# Go, from the upstream release (Debian's golang is far behind). It is in the base image because
# every repository the team runs ccy in is a Go module: fedora-desktop's src-go and the repositories
# Plan 00270 split out of it. It may run ahead of src-go/go.mod's toolchain line, which the
# ccy-builder stage above and CI's setup-go use for fedora-desktop's own build, never behind it:
# a newer local Go builds a module whose go directive it meets. GOTOOLCHAIN=local:
# a go.mod's toolchain line must never make go download an unverified toolchain, so this Go must
# be at least the newest go directive of those repositories, ccy_image_go_floor in
# vars/golang.yml (rule ccy-image-go-behind, CLAUDE/QA.md, issue #579). The asset is chosen by the
# image's architecture (Go names its builds as dpkg does) and checked against the sha256 go.dev
# publishes for it; an architecture with no pin fails the build.
ARG GO_VERSION="1.27.4"
ARG GO_SHA256_AMD64="7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840"
ARG GO_SHA256_ARM64="3392582988a273a87ab5043ee1b2c9c17a2c3c00580bf9326c47a2e0aaaeac92"
RUN arch="$(dpkg --print-architecture)" \
    && case "${arch}" in \
        amd64) go_sha="${GO_SHA256_AMD64}" ;; \
        arm64) go_sha="${GO_SHA256_ARM64}" ;; \
        *) echo "go: no build pinned for ${arch}" >&2; exit 1 ;; \
    esac \
    && curl -fsSL --retry 5 -o /tmp/go.tgz "https://go.dev/dl/go${GO_VERSION}.linux-${arch}.tar.gz" \
    && echo "${go_sha}  /tmp/go.tgz" | sha256sum -c - \
    && tar -C /usr/local -xzf /tmp/go.tgz \
    && rm -f /tmp/go.tgz \
    && ln -s /usr/local/go/bin/go /usr/local/bin/go \
    && ln -s /usr/local/go/bin/gofmt /usr/local/bin/gofmt \
    && test "$(go env GOVERSION)" = "go${GO_VERSION}"
ENV GOTOOLCHAIN=local

# pipx (installed via apt above, python3-venv is its venv backend) is the sanctioned
# route for a project to add Python CLI tools in its own .claude/ccy/Dockerfile.
# Ansible and semgrep used to be installed here and were removed in image 2.33: they
# are one project's tooling, and every client project was getting them.
# Dockerfile.example-ansible is the template for re-adding them.
ENV PATH="/root/.local/bin:${PATH}"

# Install uv (fast Python package manager, required by hooks-daemon upgrade)
RUN curl -fsSL https://astral.sh/uv/install.sh -o /tmp/uv-install.sh \
    && sh /tmp/uv-install.sh \
    && rm /tmp/uv-install.sh

# Install Claude Code via npm
# installMethod in .claude.json is set to "native" by entrypoint to suppress migration warnings
RUN npm install -g @anthropic-ai/claude-code

# Install system dependencies for Chromium (required by agent-browser)
RUN apt-get update && apt-get install -y --no-install-recommends \
    libnss3 \
    libnspr4 \
    libatk1.0-0 \
    libatk-bridge2.0-0 \
    libcups2 \
    libdrm2 \
    libxkbcommon0 \
    libxcomposite1 \
    libxdamage1 \
    libxfixes3 \
    libxrandr2 \
    libgbm1 \
    libasound2 \
    libpango-1.0-0 \
    libcairo2 \
    libatspi2.0-0 \
    libgtk-3-0 \
    && apt-get clean \
    && rm -rf /var/lib/apt/lists/*

# Install agent-browser - token-efficient browser automation CLI for AI agents.
# Chrome is fetched by curl first, into the folder `agent-browser install` looks in, so
# the install finds it and only confirms it. agent-browser's own download gives each
# attempt 120 seconds in total, so on a link slower than about 1.6 MB/s the 190 MB zip
# never finishes. Each curl pass resumes the partial file; ten passes, then the build fails.
#
# On arm64 there is no Chrome for Testing: it publishes no linux-arm64 build, and
# `agent-browser install` refuses linux aarch64, naming the system Chromium as the route. So arm64
# installs Debian's chromium package (/usr/bin/chromium) and the config written below names it as
# agent-browser's executablePath. Any other architecture fails the build here.
RUN npm install -g agent-browser \
    && arch="$(dpkg --print-architecture)" \
    && case "${arch}" in \
        amd64) cft_platform=linux64 ;; \
        arm64) cft_platform="" ;; \
        *) echo "agent-browser: no Chromium for ${arch} (Chrome for Testing: amd64; Debian chromium: arm64)" >&2; exit 1 ;; \
    esac \
    && if [ -z "${cft_platform}" ]; then \
        apt-get update && apt-get install -y --no-install-recommends chromium \
        && apt-get clean && rm -rf /var/lib/apt/lists/* \
        && /usr/bin/chromium --version; \
    else \
        curl -fsSL --retry 5 -o /tmp/chrome-for-testing.json \
            https://googlechromelabs.github.io/chrome-for-testing/last-known-good-versions-with-downloads.json \
        && chrome_version="$(jq -er '.channels.Stable.version' /tmp/chrome-for-testing.json)" \
        && chrome_url="$(jq -er --arg platform "${cft_platform}" '.channels.Stable.downloads.chrome[] | select(.platform == $platform) | .url' /tmp/chrome-for-testing.json)" \
        && chrome_pass=0 \
        && until curl -fL --continue-at - --speed-limit 1024 --speed-time 60 -o /tmp/chrome.zip "${chrome_url}"; do \
            chrome_pass=$((chrome_pass + 1)); \
            if [ "${chrome_pass}" -ge 10 ]; then echo "Chrome download failed 10 times: ${chrome_url}" >&2; exit 1; fi; \
            sleep 5; \
        done \
        && mkdir -p "/root/.agent-browser/browsers/chrome-${chrome_version}" \
        && unzip -q /tmp/chrome.zip -d "/root/.agent-browser/browsers/chrome-${chrome_version}" \
        && rm /tmp/chrome.zip /tmp/chrome-for-testing.json \
        && install_out="$(agent-browser install)" \
        && printf '%s\n' "${install_out}" \
        && case "${install_out}" in \
            *"is already installed"*) ;; \
            *) echo "agent-browser install did not find the Chrome curl unpacked" >&2; exit 1 ;; \
        esac; \
    fi

# Configure agent-browser with Wayland/Docker display args. Deliberately NO "headed" key:
# headed vs headless is chosen per command by the agent-browser-headed and
# agent-browser-headless wrappers below, never by an image-wide default. On arm64 it also names
# Debian's Chromium, installed above in place of Chrome for Testing.
RUN mkdir -p /root/.agent-browser \
    && args="--enable-features=UseOzonePlatform,--ozone-platform=wayland,--no-sandbox,--disable-gpu,--disable-software-rasterizer,--disable-dev-shm-usage" \
    && arch="$(dpkg --print-architecture)" \
    && case "${arch}" in \
        amd64) jq -n --arg args "${args}" '{args: $args}' ;; \
        arm64) jq -n --arg args "${args}" '{args: $args, executablePath: "/usr/bin/chromium"}' ;; \
        *) echo "agent-browser config: no Chromium for ${arch}" >&2; exit 1 ;; \
    esac > /root/.agent-browser/config.json \
    && jq -e .args /root/.agent-browser/config.json >/dev/null

# Reap abandoned browsers. agent-browser's daemon shuts itself down after this much
# inactivity, and upstream's default is ONE HOUR (3600000) — so a window an agent opened
# and forgot sat on the user's desktop for an hour. Five minutes is long enough for an
# agent to think between commands and short enough that a forgotten window is gone before
# anyone has to notice it. Measured in-container: with a 4s value the daemon was gone
# within 7s of its last command.
#
# This is the safety net, not the cleanup: the browsing skill requires the agent to close
# what it opened in the same command chain. The timer is per session, so it cannot bound
# an agent that keeps starting new ones; agent-browser-session-guard (below) does that.
# A project that genuinely needs a longer window — say the user is watching a headed
# session — overrides this in its ccy.env, which is sourced after image ENV and wins.
# Applies to all three browser commands; each daemon reads it.
ENV AGENT_BROWSER_IDLE_TIMEOUT_MS=300000

# Install Lightpanda — a SECOND browser engine, driven by the agent-browser we already
# have. agent-browser ships a native `--engine lightpanda` flag; all that is missing from
# the image is the binary, so this is a download rather than a parallel browser stack.
#
# Why it earns its place (measured in a CCY container, not vendor claims — see
# CLAUDE/Plan/00097-lightweight-agent-browser-engine/logs/browser-engine-triage.log):
# on the same page via the same CLI, Lightpanda 0.3.6 returned identical text in
# 379 ms / 1 process / ~25 MB peak RSS where Chromium 150 took 1177 ms / 15 processes /
# ~1345 MB, and it matched Chromium on all 8 JS-capability fixtures — fetch(), ES
# modules, custom elements + shadow DOM, and a React 18 client render included.
#
# What it CANNOT do: there is no CSS layout or paint pipeline. `screenshot` exits 0 and
# writes a placeholder PNG; `get box` exits 0 and returns fabricated geometry. Both fail
# SILENTLY, which is why this engine is reached only through the explicitly named
# agent-browser-lite-headless. See the browsing skill for the rule the agent follows.
#
# The asset is chosen by the image's architecture, and its checksum is the sha256 GitHub
# publishes for that exact release asset, one per architecture, so a re-tagged or substituted
# artifact fails the build rather than shipping quietly. Bump the version and both together.
ARG LIGHTPANDA_VERSION="0.3.6"
ARG LIGHTPANDA_SHA256_AMD64="e438c0ad44e0f6916c14cf13beb003512c60438d8fd200738d2e596e73f652d6"
ARG LIGHTPANDA_SHA256_ARM64="29c059cd0755a195350cc79dbcf7ee9580fd575ec3eaa31db755dbada417e616"
RUN arch="$(dpkg --print-architecture)" \
    && case "${arch}" in \
        amd64) lp_asset=lightpanda-x86_64-linux; lp_sha="${LIGHTPANDA_SHA256_AMD64}" ;; \
        arm64) lp_asset=lightpanda-aarch64-linux; lp_sha="${LIGHTPANDA_SHA256_ARM64}" ;; \
        *) echo "Lightpanda: no build pinned for ${arch}" >&2; exit 1 ;; \
    esac \
    && curl -fsSL -o /tmp/lightpanda \
    "https://github.com/lightpanda-io/browser/releases/download/${LIGHTPANDA_VERSION}/${lp_asset}" \
    && echo "${lp_sha}  /tmp/lightpanda" | sha256sum -c - \
    && install -m 0755 /tmp/lightpanda /usr/local/bin/lightpanda \
    && rm -f /tmp/lightpanda \
    && lightpanda version

# Lightpanda needs its OWN agent-browser config. The Chromium config written above sets
# Chromium-specific "args", and the Lightpanda code path rejects those outright ("Custom
# Chrome arguments are not supported with Lightpanda"), as it rejects headed mode — so
# without this file the engine is unreachable even once the binary exists. Env vars do
# NOT rescue it: AGENT_BROWSER_HEADED=false was measured failing to override a config
# file value, despite the documented precedence, so a separate --config is the only
# mechanism that works.
RUN printf '%s\n' \
    '{' \
    '  "engine": "lightpanda",' \
    '  "executablePath": "/usr/local/bin/lightpanda",' \
    '  "headed": false' \
    '}' > /root/.agent-browser/lightpanda.json

# The browser mode is an EXPLICIT CHOICE, never a default. Three wrappers are the only
# way to drive a browser in CCY; the bare `agent-browser` name (and the old
# `agent-browser-lite`, and the impossible `agent-browser-lite-headed`) resolve to a stub
# that prints the decision matrix and exits non-zero. The point: a headed Chromium window
# lands on the user's desktop, which is exactly right for watching an acceptance test and
# exactly wrong for background research — and an image-wide default picks the same answer
# for both. Naming the mode in the command makes the agent decide every time.
#
#   agent-browser-headed          Chromium, window on the host desktop (Wayland)
#   agent-browser-headless        Chromium, no window: pixels/geometry, unattended
#   agent-browser-lite-headless   Lightpanda: DOM/text only, no renderer, ~50x cheaper
#
# Each wrapper is a passthrough: every agent-browser subcommand, flag and exit code
# behaves identically, and stdout stays the wrapped command's alone. The exceptions live in
# agent-browser-session-guard, which every wrapper goes through (Plan 00140):
#   - it refuses a command that would START a session while CCY_BROWSER_MAX_SESSIONS
#     (default 1) of that mode are already open, because every session name is a
#     separate browser;
#   - it refuses a caller's own copy of a flag the wrapper sets. The CLI is LAST-wins for
#     a repeated flag (measured for --session, --namespace and --headed), so
#     `agent-browser-headless --headed true` would otherwise open a desktop window.
# The wrappers exec the platform binary by its resolved path, so removing the
# `agent-browser` symlink from PATH does not affect them; the daemon does not re-invoke
# itself by PATH name either (verified: headless open/get/screenshot/close and lite
# open/get/close both succeeded with the bare name stubbed out).
#
# The stub and the guard are tracked files (files/var/local/claude-yolo/), staged into the
# build context by play-claude-yolo.yml like entrypoint.sh, so qa-all.bash shellchecks
# them and scripts/test-agent-browser-session-guard.bash tests the guard. Only the three
# exec wrappers are generated here, because they need the build-time $REAL.
#
# --namespace is NOT cosmetic, it is what lets the modes coexist. agent-browser keeps a
# per-namespace daemon, and a daemon is bound to the engine AND headed state it was
# started with. Sharing a namespace means the FIRST mode used wins until its daemon is
# fully down (reproduced 3/3 in acceptance for the Chromium/Lightpanda case, and
# `close --all` does not fix it because the close returns before the daemon has gone).
# A dedicated namespace per wrapper gives each its own daemon socket, so the three
# interleave in any order with no closes at all.
COPY agent-browser-mode-required /opt/claude-yolo/agent-browser-mode-required
COPY agent-browser-session-guard /opt/claude-yolo/agent-browser-session-guard
RUN set -eu \
    && REAL="$(readlink -f "$(command -v agent-browser)")" \
    && test -x "$REAL" \
    && case "$REAL" in */node_modules/agent-browser/bin/*) ;; \
         *) echo "agent-browser on PATH is not the npm binary: $REAL" >&2; exit 1 ;; esac \
    && printf '%s\n' \
    '#!/bin/sh' \
    '# Chromium with a REAL WINDOW on the host desktop (Wayland forwarding).' \
    '# Use only when a human wants to watch. Close what you open, in the same' \
    '# command chain:  agent-browser-headed --session <name> close' \
    "exec /opt/claude-yolo/agent-browser-session-guard agent-browser-headed $REAL --namespace headed --headed true -- \"\$@\"" \
    > /usr/local/bin/agent-browser-headed \
    && printf '%s\n' \
    '#!/bin/sh' \
    '# Chromium with NO window: screenshots, PDFs, element geometry, visual checks' \
    '# that nobody is watching. Close what you open:  agent-browser-headless --session <name> close' \
    "exec /opt/claude-yolo/agent-browser-session-guard agent-browser-headless $REAL --namespace headless --headed false -- \"\$@\"" \
    > /usr/local/bin/agent-browser-headless \
    && printf '%s\n' \
    '#!/bin/sh' \
    '# Lightpanda instead of Chromium: reading pages, extracting text/markdown,' \
    '# scraping, JS-rendered SPAs. NEVER for screenshots, PDFs or geometry —' \
    '# Lightpanda has no layout/paint pipeline and fails SILENTLY (exit 0 plus a' \
    '# placeholder image or fabricated coordinates). Use agent-browser-headless there.' \
    '# Close what you open:  agent-browser-lite-headless --session <name> close' \
    "exec /opt/claude-yolo/agent-browser-session-guard agent-browser-lite-headless $REAL --namespace lightpanda --config /root/.agent-browser/lightpanda.json -- \"\$@\"" \
    > /usr/local/bin/agent-browser-lite-headless \
    && chmod 755 /usr/local/bin/agent-browser-headed /usr/local/bin/agent-browser-headless \
       /usr/local/bin/agent-browser-lite-headless /opt/claude-yolo/agent-browser-mode-required \
       /opt/claude-yolo/agent-browser-session-guard \
    && bash -n /opt/claude-yolo/agent-browser-session-guard \
    && command -v jq >/dev/null \
    && sh -n /usr/local/bin/agent-browser-headed \
    && sh -n /usr/local/bin/agent-browser-headless \
    && sh -n /usr/local/bin/agent-browser-lite-headless \
    && sh -n /opt/claude-yolo/agent-browser-mode-required \
    && rm -f /usr/local/bin/agent-browser \
    && for name in agent-browser agent-browser-lite agent-browser-lite-headed agentbrowser; do \
         ln -sf /opt/claude-yolo/agent-browser-mode-required "/usr/local/bin/$name"; \
       done \
    && agent-browser-headed --version >/dev/null \
    && agent-browser-headless --version >/dev/null \
    && agent-browser-lite-headless --version >/dev/null \
    && if agent-browser --version >/dev/null 2>&1; then echo "bare agent-browser must be blocked" >&2; exit 1; fi

# opencode, the open-source terminal coding agent (anomalyco/opencode), which `ccy --opencode`
# runs instead of Claude Code (Plan 00215). The release publishes no checksum file; the sha256 is
# the release API's `digest` for this asset (an immutable release whose attestation lists it), so a
# substituted tarball fails the build. The asset and its sha256 are chosen by the image's
# architecture; bump the version and both checksums together (the update-versions skill). The
# tarball holds the one self-contained binary.
#
# /etc/opencode/ is opencode's managed config, which no user or project config overrides: sessions
# are never shared to upstream's share service, and the updater is off (the env var is what 1.19.x
# reads; the image's pin is the version). tui.json, named by OPENCODE_TUI_CONFIG, unbinds ctrl+z:
# opencode suspends itself on it, and a suspended process in a container cannot be resumed. The
# PTY supervisor that guards Claude Code's ctrl+z is Claude Code's, so an opencode session has none.
ARG OPENCODE_VERSION="1.19.3"
ARG OPENCODE_SHA256_AMD64="13a8fb2978302071b86f9d7e00da9c8895f9cd846978379c3bdc6a5333536c9b"
ARG OPENCODE_SHA256_ARM64="7900818a6a98881edbbadab4b7525940eff3b9750040c200481f9f56cacee405"
ENV OPENCODE_DISABLE_AUTOUPDATE=1 OPENCODE_TUI_CONFIG=/etc/opencode/tui.json
RUN arch="$(dpkg --print-architecture)" \
    && case "${arch}" in \
        amd64) oc_asset=opencode-linux-x64.tar.gz; oc_sha="${OPENCODE_SHA256_AMD64}" ;; \
        arm64) oc_asset=opencode-linux-arm64.tar.gz; oc_sha="${OPENCODE_SHA256_ARM64}" ;; \
        *) echo "opencode: no build pinned for ${arch}" >&2; exit 1 ;; \
    esac \
    && curl -fsSL --retry 5 -o /tmp/opencode.tar.gz \
    "https://github.com/anomalyco/opencode/releases/download/v${OPENCODE_VERSION}/${oc_asset}" \
    && echo "${oc_sha}  /tmp/opencode.tar.gz" | sha256sum -c - \
    && tar -xzf /tmp/opencode.tar.gz -C /tmp opencode \
    && install -m 0755 /tmp/opencode /usr/local/bin/opencode \
    && rm -f /tmp/opencode.tar.gz /tmp/opencode \
    && test "$(opencode --version)" = "${OPENCODE_VERSION}" \
    && mkdir -p /etc/opencode \
    && printf '%s\n' '{' '  "$schema": "https://opencode.ai/config.json",' '  "share": "disabled",' '  "autoupdate": false' '}' \
        > /etc/opencode/opencode.json \
    && printf '%s\n' '{' '  "$schema": "https://opencode.ai/tui.json",' '  "keybinds": { "terminal_suspend": "none" }' '}' \
        > /etc/opencode/tui.json \
    && jq -e . /etc/opencode/opencode.json /etc/opencode/tui.json >/dev/null

# ctrl+z / SIGSTOP suppression is NOT done here any more. The image used to
# byte-patch Ink's hardcoded suspend handler out of Claude Code; that job now
# belongs to the hooks-daemon PTY supervisor's Ctrl+Z guard (hooks-daemon Plan
# 00173, .claude/ccy/claude-supervise.py: strip_suspend() + the SIGTSTP/SIGQUIT
# input-signal guards). See CLAUDE/ContainerRules.md.

# Copy and set up entrypoint script
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
RUN chmod +x /usr/local/bin/entrypoint.sh
# The end of the start (src-go/cmd/ccy-start-claude, built static by the ccy-builder stage):
# entrypoint.sh execs it, and it builds and execs the session's command. Only entrypoint.sh
# runs it, so it lands as _ccy-start-claude (Plan 00286, src-go/command-classes.tsv).
COPY --from=ccy-builder /out/ccy-start-claude /usr/local/bin/_ccy-start-claude
RUN chmod 755 /usr/local/bin/_ccy-start-claude

# Copy startup info and documentation
COPY ccy-startup-info.txt /opt/claude-yolo/ccy-startup-info.txt
RUN chmod 444 /opt/claude-yolo/ccy-startup-info.txt

RUN mkdir -p /opt/claude-yolo/docs
COPY docs/CUSTOM-DOCKERFILES.txt /opt/claude-yolo/docs/CUSTOM-DOCKERFILES.txt
COPY docs/CCY-GUIDE.txt /opt/claude-yolo/docs/CCY-GUIDE.txt
RUN chmod 444 /opt/claude-yolo/docs/CUSTOM-DOCKERFILES.txt \
              /opt/claude-yolo/docs/CCY-GUIDE.txt

# Claude Code skills for browser automation.
#
# STAGED under /opt/claude-yolo/, NOT written straight to /root/.claude/skills/.
# entrypoint.sh replaces /root/.claude with a symlink to /workspace/.claude/ccy so
# sessions persist in the project — and it `rm -rf`s the real directory first. Anything
# baked into /root/.claude at build time is therefore DELETED on every container start,
# which is exactly what happened to this skill: it shipped in the image and no agent
# could ever load it. The entrypoint installs it after the symlink exists, the same way
# the PHPantom plugin is handled.
COPY skills/browsing/ /opt/claude-yolo/skills/browsing/

# OPT-IN tooling, staged outside skills/ on purpose (Plan 00092).
#
# entrypoint.sh copies everything under /opt/claude-yolo/skills/ into every session
# unconditionally, so a skill that must ship only when a project asks for it cannot
# live there. This tree is installed by the entrypoint only when the project sets
# CCY_CHILD_CLAUDE=1 in its ccy.env, and actively REMOVED when it does not — the
# session skills directory is host-persisted, so without the removal the mode could
# be switched on but never off.
#
# The image carries no agent team bus v1 kit (Plan 00282 Task 1.4): the build fails if the
# context's optional/ still holds one, and ccy-start-claude refuses a launch on a v1 team.
#
# optional/teamchat/ is the agent team bus v2 member kit (Plan 00209 Task 4.1): bin/teamchat
# (static, built by the ccy-builder stage), its plugin and settings.json. It is not
# linked onto PATH here: the launcher links /usr/local/bin/teamchat for a session that is a v2
# member. The build fails unless the kit's binary runs and prints its source digest.
# The context's optional/ holds the repository's files; the builder's are copied in beside them.
# teamchat refuses a group- or other-writable settings.json at seat start (exit 78), and `git
# archive` leaves its entries 0664/0775, so the builder sets the kit's modes and this RUN fails
# the build on any group- or other-writable file in a tree a check reads by mode.
COPY optional/ /opt/claude-yolo/optional/
COPY --from=ccy-builder /out/optional/ /opt/claude-yolo/optional/
RUN chmod 755 /opt/claude-yolo/optional/child-claude/bin/ccy-claude \
    && if [ -e /opt/claude-yolo/optional/agent-bus ]; then echo "the build context's optional/ holds the removed v1 kit (agent-bus/): run play-claude-yolo.yml, which removes it" >&2; exit 1; fi \
    && chmod 755 /opt/claude-yolo/optional/teamchat/bin/teamchat \
    && writable="$(find /opt/claude-yolo/optional -perm /022)" \
    && if [ -n "${writable}" ]; then printf 'group- or other-writable in the image, which teamchat refuses:\n%s\n' "${writable}" >&2; exit 1; fi \
    && /opt/claude-yolo/optional/teamchat/bin/teamchat version >/dev/null

# Supervisor plugins (hooks-daemon plugin API). Staged here, outside the project bind mount, as
# root-owned files: the supervisor refuses a plugin file that is group- or world-writable or
# owned by anyone but its own uid or root. entrypoint.sh names ccy_lifecycle.py on the
# supervisor's command line only when --max-age/--run-for/--until are in use.
COPY supervisor-plugins/ /opt/claude-yolo/supervisor-plugins/
RUN chown -R root:root /opt/claude-yolo/supervisor-plugins \
    && chmod 755 /opt/claude-yolo/supervisor-plugins \
    && chmod 644 /opt/claude-yolo/supervisor-plugins/ccy_lifecycle.py \
    && writable="$(find /opt/claude-yolo/supervisor-plugins -perm /022)" \
    && if [ -n "${writable}" ]; then printf 'group- or other-writable in the image, which the supervisor refuses:\n%s\n' "${writable}" >&2; exit 1; fi \
    && python3 -c 'import ast,sys; ast.parse(open(sys.argv[1]).read(), sys.argv[1])' \
        /opt/claude-yolo/supervisor-plugins/ccy_lifecycle.py

# Set workspace directory
WORKDIR /workspace

# Help tools detect container environment
ENV DEVCONTAINER=true

# Suppress "switched from npm to native installer" warning banner
# This env var gates the jfq() warning hook in Claude Code's cli.js
ENV DISABLE_INSTALLATION_CHECKS=1

# Claude Code's agent view (/background, --bg, `claude agents`, its daemon) off (Plan 00203
# Decision 11). A /background record from another PID namespace counts as live for ever, and
# every ccy container is a new namespace, so one stale record makes --continue refuse that
# conversation for good. Here, not in the project's settings.json, which the entrypoint merges
# and a project may own. Background sub-agents and shell tasks are a separate switch, left on.
ENV CLAUDE_CODE_DISABLE_AGENT_VIEW=1

# Note: no USER directive, so the container runs as uid 0 INSIDE the container.
#
# That is safe only because ccy requires a ROOTLESS engine, where the user
# namespace maps container uid 0 to the unprivileged host user who launched it.
# The launcher asserts this against the engine's own report before starting
# anything (engine_assert_rootless, lib/common.bash) and refuses otherwise.
#
# This comment previously read "we use --user flag at runtime". No --user flag is
# passed: DOCKER_FLAGS is only ever -i/-it (claude-yolo:2696/:2698) and the run
# invocation has none. The userns mapping — not a --user flag — is what provides
# the host-side identity.

# Use tini as PID 1 to properly handle signals and reap zombie processes
ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/entrypoint.sh"]

# Default command (will be overridden by wrapper)
CMD ["claude", "--help"]

# ============================================================================
# Full image: base + pre-bundled LSP language servers
# ============================================================================
# Projects that need a leaner image with specific LSPs can use:
#   FROM claude-yolo:base
# and install only the servers they need (see CUSTOM-DOCKERFILES.txt).
#
# Pre-bundled servers: TypeScript/JS, Python (pyright), Bash,
#   PHP: PHPantom (default, Rust-based) + Intelephense (fallback, Node-based)
#   Switch PHP LSP via enabledPlugins in .claude/settings.json
# The entrypoint auto-enables ENABLE_LSP_TOOL in Claude Code settings.json.
FROM base AS full
RUN npm install -g \
    typescript-language-server \
    typescript \
    pyright \
    bash-language-server \
    intelephense
# PHPantom LSP: static musl binary from build stage (no GLIBC dependency)
COPY --from=phpantom-builder /build/phpantom_lsp /usr/local/bin/phpantom_lsp
RUN chmod 755 /usr/local/bin/phpantom_lsp
# PHPantom Claude Code plugin (registers phpantom_lsp as an LSP server for .php files)
COPY plugins/phpantom-lsp/ /opt/claude-yolo/plugins/phpantom-lsp/

# PERF-02: image-hash metadata as the very last layer. DOCKERFILE_HASH changes on every
# Dockerfile edit; keeping its only consumer here means a one-line edit no longer busts the
# apt/npm/Chromium layers above it. Re-declared because ARGs do not cross stage boundaries.
ARG DOCKERFILE_HASH="unknown"
LABEL claude-yolo-dockerfile-hash="${DOCKERFILE_HASH}"
# The image-source commit: the commit the ccy-builder stage built this image's own commands from
# (issue 235), the last one that changed a path image-source-paths lists, NOT the checkout's HEAD
# the image was built in. Readable with `podman image inspect`. It changes only when that source
# does (issue 277), so an image built today names an older commit when nothing it is built from
# changed since (Plan 00265 R57). No label carries the checkout's HEAD: it would change the image
# on every commit (the build-arg-volatile rule).
ARG CCY_SOURCE_COMMIT=""
LABEL ccy-image-source-commit="${CCY_SOURCE_COMMIT}"
