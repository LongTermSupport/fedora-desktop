#!/bin/bash

echo "=== PipeWire Debug Information ==="
echo ""
echo "## System Information"
uname -a
cat /etc/fedora-release
echo ""
echo "## PipeWire Version"
pw-cli --version 2>&1
wireplumber --version 2>&1
echo ""
echo "## PipeWire Status"
systemctl --user status pipewire --no-pager | head -10
echo ""
echo "## Current Configuration"
ls -la ~/.config/pipewire/pipewire.conf.d/
echo ""
echo "## HD Audio Config (99-hd-audio.conf)"
cat ~/.config/pipewire/pipewire.conf.d/99-hd-audio.conf
echo ""
echo "## ALSA Properties Config (99-alsa-properties.conf)"
cat ~/.config/pipewire/pipewire.conf.d/99-alsa-properties.conf
echo ""
echo "## Audio Devices"
pw-cli list-objects | grep -E "node\.name.*alsa" | head -10
echo ""
echo "## Current Sample Rates (pw-top snapshot)"
pw-top -b | head -30
echo ""
echo "## hifi-rs Process Info"
# pgrep: 0 found, 1 none; any other exit is pgrep failing, not an answer.
pgrep_rc=0
hifi_pids=$(pgrep -f hifi-rs) || pgrep_rc=$?
case "$pgrep_rc" in
    0) echo "hifi-rs PID: $hifi_pids" ;;
    1) echo "hifi-rs not running" ;;
    *) echo "could not ask whether hifi-rs runs: pgrep exited $pgrep_rc" >&2 ;;
esac
echo ""
echo "## PipeWire Graph Info for hifi-rs"
# jq's select prints nothing when hifi-rs is absent; a failed pw-dump or jq is said as such.
if hifi_nodes=$(pw-dump | jq '.[] | select(.info.props."application.name" == "PipeWire ALSA [hifi-rs]") | {name: .info.props."application.name", api: .info.props."client.api", node: .info.props."node.name"}'; exit "$((PIPESTATUS[0] | PIPESTATUS[1]))"); then
    echo "${hifi_nodes:-hifi-rs not found in PipeWire graph}"
else
    echo "could not read the PipeWire graph (pw-dump or jq failed)" >&2
fi