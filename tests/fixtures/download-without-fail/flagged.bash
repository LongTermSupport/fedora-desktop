#!/usr/bin/env bash
# Fixture for the rule download-without-fail (CLAUDE/QA.md). Every line marked "# finding" must be
# reported, and no other line. clean.bash holds the shapes it must pass. Not a script anyone runs.
set -euo pipefail

url=https://example.test/x tmp=/tmp/x

# Down a pipe to what runs or unpacks it.
curl -sSL "$url" | bash # finding
curl -L "$url" | sudo tar xz -C /opt # finding
curl -L "$url" | gunzip | tar x # finding

# As the text or the file of a shell.
bash <(curl -s "$url") # finding
sh -c "$(curl -sS "$url")" # finding
text=$(curl -sS "$url") # finding
bash -c "$text"

# Into a file that is then run, sourced, unpacked or installed.
curl -sSLo "$tmp" "$url" # finding
bash "$tmp"
curl -s "$url" >setup.sh # finding
source setup.sh
curl -LO https://example.test/a/x.tar.gz # finding
tar -xf x.tar.gz
curl -L -o ./tool "$url" # finding
chmod +x ./tool
sudo curl -L -o /usr/local/bin/tool "$url" # finding

# This option writes the error page all the same.
curl -sS --fail-with-body "$url" | sh # finding
bash <(curl -sS --fail-with-body "$url") # finding
curl -sS --fail-with-body -o "$tmp" "$url" || echo "not downloaded" >&2 # finding
cat "$tmp" | bash

# Through a filter of lines, and as another user.
curl -sS "$url" | grep -v '^#' | bash # finding
curl -sS "$url" | su - user -c bash # finding

# Read as a shell's input, inside a group, and put in place by a program that writes a file.
bash < <(curl -sS "$url") # finding
bash <<<"$(curl -sS "$url")" # finding
curl -L "$url" | (cd /opt && tar xz) # finding
curl -sS "$url" | sudo gpg --dearmor -o /usr/share/keyrings/tool.gpg # finding

# An option that only looks like the one.
curl -sS --fail-early "$url" | bash # finding
options=(-sS -L)
curl "${options[@]}" "$url" | bash # finding
