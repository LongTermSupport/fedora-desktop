#!/usr/bin/env bash
# Fixture for the rule download-without-fail (CLAUDE/QA.md): shapes it must pass. No line here may
# be reported. Not a script anyone runs.
set -euo pipefail

url=https://example.test/x tmp=/tmp/x sum=abc

# Told to fail, in each spelling.
curl -fsSL "$url" | bash
curl --fail -L "$url" | tar xz
once=-fsSL
curl "$once" "$url" | bash
options=(-sSL --fail)
curl "${options[@]}" "$url" | bash
curl -sfo "$tmp" "$url"
bash "$tmp"

# Kept from running when the download fails, or when its sum is another.
curl -sS --fail-with-body -o stopped.sh "$url"
bash stopped.sh
curl -sSL -o summed.sh "$url"
echo "$sum  summed.sh" | sha256sum -c -
bash summed.sh

# An answer that is read, not run.
curl -s "$url" | jq -r .tag_name
curl -s "$url" | python3 -c 'import json, sys; print(json.load(sys.stdin))'
curl -s -o /dev/null -w '%{http_code}' "$url"
curl -s -o answer.json "$url"
jq . answer.json

# Another file is run.
bash other.sh

# Text that names the command.
echo "curl -sSL https://example.test/x | bash"
