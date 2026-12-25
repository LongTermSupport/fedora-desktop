package ftpcamera

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// hotspotInfo is an active NetworkManager shared connection (E45).
type hotspotInfo struct {
	active              bool
	conn, dev, ip, ssid string
}

func (c *cli) nmcli(ctx context.Context, args ...string) (execx.Result, error) {
	return c.env.Runner.Run(ctx, execx.Cmd{Name: nmcliBin, Args: args})
}

// lines is the non-empty lines of a command's stdout.
func lines(out []byte) []string {
	var got []string
	for l := range strings.SplitSeq(string(out), "\n") {
		if l != "" {
			got = append(got, l)
		}
	}
	return got
}

// connections is the NetworkManager profile names, all or only the active ones.
func (c *cli) connections(ctx context.Context, active bool) ([]string, error) {
	args := []string{"-t", "-f", "NAME", nmConn, nmShow}
	if active {
		args = append(args, "--active")
	}
	res, err := c.nmcli(ctx, args...)
	if err != nil {
		return nil, err
	}
	return lines(res.Stdout), nil
}

// detectHotspot finds an active shared connection, if any (E45). Nothing here is an error.
func (c *cli) detectHotspot(ctx context.Context) hotspotInfo {
	found, lookErr := c.onPath(nmcliBin)
	if lookErr != nil {
		c.err.f("WARNING: %v, so no hotspot is used\n", lookErr)
		return hotspotInfo{}
	}
	if !found {
		return hotspotInfo{}
	}
	active, err := c.connections(ctx, true)
	if err != nil {
		c.err.f("WARNING: could not list the active connections, so no hotspot is used: %v\n", err)
		return hotspotInfo{}
	}
	conn := ""
	for _, name := range active {
		method, methodErr := execx.Combined(ctx, c.env.Runner, execx.Cmd{Name: nmcliBin, Args: []string{"-g", "ipv4.method", nmConn, nmShow, name}})
		if methodErr != nil {
			c.err.f("WARNING: could not read ipv4.method for '%s': %v\n", name, methodErr)
			continue
		}
		if strings.TrimSpace(method) == "shared" {
			conn = name
			break
		}
	}
	if conn == "" {
		return hotspotInfo{}
	}
	dev, err := c.nmcli(ctx, "-g", "GENERAL.DEVICES", nmConn, nmShow, conn)
	if err != nil {
		c.err.f("WARNING: could not read the device of '%s', so no hotspot is used: %v\n", conn, err)
		return hotspotInfo{}
	}
	h := hotspotInfo{conn: conn, dev: strings.TrimSpace(string(dev.Stdout))}
	if h.dev == "" {
		return hotspotInfo{}
	}
	if h.ip, err = c.firstIPv4(ctx, h.dev); err != nil {
		c.err.f("WARNING: could not read the address of '%s', so no hotspot is used: %v\n", h.dev, err)
		return hotspotInfo{}
	}
	if h.ip == "" {
		return hotspotInfo{}
	}
	h.ssid = c.nmValue(ctx, "802-11-wireless.ssid", conn)
	h.active = true
	return h
}

// nmValue is one field of a connection, "" when nmcli answers that it has none (a wired shared
// connection has no SSID); an nmcli that could not run is warned with its cause.
func (c *cli) nmValue(ctx context.Context, field, conn string) string {
	res, err := c.nmcli(ctx, "-g", field, nmConn, nmShow, conn)
	if err != nil {
		c.probeFailed(fmt.Sprintf("read %s of '%s'", field, conn), err)
		return ""
	}
	return strings.TrimSpace(string(res.Stdout))
}

// firstIPv4 is a device's first IPv4 address, "" when it has none.
func (c *cli) firstIPv4(ctx context.Context, dev string) (string, error) {
	res, err := c.env.Runner.Run(ctx, execx.Cmd{Name: "ip", Args: []string{"-4", "addr", nmShow, "dev", dev}})
	if err != nil {
		return "", err
	}
	for _, l := range lines(res.Stdout) {
		if !strings.Contains(l, "inet ") {
			continue
		}
		if f := strings.Fields(l); len(f) >= 2 {
			return strings.SplitN(f[1], "/", 2)[0], nil
		}
	}
	return "", nil
}

// wifiDevice is the first WiFi device NetworkManager knows, "" when there is none.
func (c *cli) wifiDevice(ctx context.Context) (string, error) {
	res, err := c.nmcli(ctx, "-t", "-f", "DEVICE,TYPE", "device")
	if err != nil {
		return "", err
	}
	for _, l := range lines(res.Stdout) {
		if dev, kind, ok := strings.Cut(l, ":"); ok && kind == "wifi" {
			return dev, nil
		}
	}
	return "", nil
}

// probeFailed says why a probe gave no answer, unless the program ran and refused, which is
// the answer "unknown" itself. One that could not start or was killed is a fault to see.
func (c *cli) probeFailed(what string, err error) {
	if !execx.ExitedNonZero(err) {
		c.err.f("WARNING: could not %s: %v\n", what, err)
	}
}

// detectWifi is the laptop's own band and signal (E46): a probe that ran and failed is
// "unknown"; one that could not run is warned with its cause, and is "unknown" too.
func (c *cli) detectWifi(ctx context.Context) wifiInfo {
	found, lookErr := c.onPath("iw")
	if lookErr != nil {
		c.err.f("WARNING: %v, so the WiFi band is unknown\n", lookErr)
		return wifiInfo{}
	}
	if !found {
		return wifiInfo{}
	}
	dev, err := c.wifiDevice(ctx)
	if err != nil {
		c.probeFailed("list the WiFi devices", err)
		return wifiInfo{}
	}
	if dev == "" {
		return wifiInfo{}
	}
	res, err := c.env.Runner.Run(ctx, execx.Cmd{Name: "iw", Args: []string{"dev", dev, "link"}})
	if err != nil {
		c.probeFailed(fmt.Sprintf("read the WiFi link of '%s'", dev), err)
		return wifiInfo{}
	}
	freq, signal := parseLink(res.Stdout)
	w := wifiInfo{signal: signal}
	if freq < 0 {
		return wifiInfo{}
	}
	w.freqMHz = strconv.FormatFloat(freq, 'f', 0, 64)
	switch {
	case freq < 3000:
		w.band = "2.4"
	case freq < 5926:
		w.band = "5"
	default:
		w.band = "6"
	}
	return w
}

// parseLink reads `iw dev <dev> link`: the frequency in whole MHz (-1 when absent) and the
// signal in dBm.
func parseLink(out []byte) (float64, string) {
	freq, signal := -1.0, ""
	for _, l := range lines(out) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		if strings.Contains(l, "freq:") && freq < 0 {
			if v, err := strconv.ParseFloat(f[1], 64); err == nil {
				freq = math.Trunc(v)
			}
		}
		if strings.Contains(l, "signal:") && signal == "" {
			signal = f[1]
		}
	}
	return freq, signal
}

// localIP is the address the camera is told to use (E47).
func (c *cli) localIP(ctx context.Context, h hotspotInfo) (string, error) {
	if h.active {
		return h.ip, nil
	}
	res, err := c.env.Runner.Run(ctx, execx.Cmd{Name: "ip", Args: []string{"-4", "route", nmShow, "default"}})
	if err != nil {
		return "", c.failErr("could not read the default route: %v", err)
	}
	dev := ""
	if first := lines(res.Stdout); len(first) > 0 {
		f := strings.Fields(first[0])
		if i := slices.Index(f, "dev"); i >= 0 && i+1 < len(f) {
			dev = f[i+1]
		}
	}
	if dev == "" {
		e := c.err
		e.f("ERROR: No default network interface found AND no hotspot active.\n")
		e.f("  Either connect to a network OR turn on a hotspot in GNOME quick\n")
		e.f("  settings (or via 'nmcli device wifi hotspot') and try again.\n")
		return "", errFailed
	}
	ip, err := c.firstIPv4(ctx, dev)
	if err != nil {
		return "", c.failErr("could not read the IPv4 address of %s: %v", dev, err)
	}
	if ip == "" {
		return "", c.failErr("%s has no IPv4 address", dev)
	}
	return ip, nil
}

var apWord = regexp.MustCompile(`(^|[^A-Za-z0-9_])AP([^A-Za-z0-9_]|$)`)

// ifaceModesWindow is how many lines after "Supported interface modes" are read for AP: the
// heading and the twelve lines grep -A 12 gave.
const ifaceModesWindow = 13

// The answers of apSupported.
const (
	apYes = "yes"
	apNo  = "no"
)

// apSupported is apYes, apNo or "" (unknown) for dev (E44): nmcli first, then iw, nmcli's failure
// warned when iw is asked instead. When it is unknown, the error is why.
func (c *cli) apSupported(ctx context.Context, dev string) (string, error) {
	probe, nmErr := execx.Combined(ctx, c.env.Runner, execx.Cmd{Name: nmcliBin, Args: []string{"-g", "WIFI-PROPERTIES.AP", "device", nmShow, dev}})
	if nmErr == nil {
		switch lower := strings.ToLower(probe); {
		case strings.Contains(lower, apYes):
			return apYes, nil
		case strings.Contains(lower, apNo):
			return apNo, nil
		}
	}
	found, lookErr := c.onPath("iw")
	if lookErr != nil {
		return "", errors.Join(nmErr, lookErr)
	}
	if !found {
		return "", nmErr
	}
	if nmErr != nil {
		c.err.f("WARNING: nmcli could not say whether '%s' supports AP mode, so iw is asked: %v\n", dev, nmErr)
	}
	probe, err := execx.Combined(ctx, c.env.Runner, execx.Cmd{Name: "iw", Args: []string{"list"}})
	if err != nil {
		return "", err
	}
	all := strings.Split(probe, "\n")
	for i, l := range all {
		if !strings.Contains(l, "Supported interface modes") {
			continue
		}
		if slices.ContainsFunc(all[i:min(i+ifaceModesWindow, len(all))], apWord.MatchString) {
			return apYes, nil
		}
	}
	return apNo, nil
}

// assertHotspotSupported refuses hardware that cannot be an access point (E44).
func (c *cli) assertHotspotSupported(ctx context.Context) error {
	dev, err := c.wifiDevice(ctx)
	if err != nil {
		return c.failErr("could not list the network devices: %v", err)
	}
	e := c.err
	if dev == "" {
		e.f("ERROR: --hotspot needs a WiFi device — NetworkManager reports none.\n")
		e.f("  This machine has no radio that could host an access point.\n")
		return errFailed
	}
	answer, why := c.apSupported(ctx, dev)
	switch answer {
	case apYes:
		e.f("%sHotspot capability: '%s' supports AP mode.%s\n", e.g, dev, e.n)
	case apNo:
		e.f("ERROR: WiFi device '%s' does not support AP mode.\n\n", dev)
		e.f("  This is a hardware/driver limitation, not a configuration\n")
		e.f("  problem — the driver does not advertise AP capability, so\n")
		e.f("  --hotspot cannot work on this machine however it is set up.\n")
		e.f("  Options: use the normal network, or a USB WiFi adapter that\n")
		e.f("  does support AP mode.\n")
		return errFailed
	default:
		e.f("  Note: could not determine whether '%s' supports AP mode\n", dev)
		e.f("  (neither nmcli nor iw gave a usable answer). Continuing —\n")
		e.f("  if the hardware cannot do it, activation below will fail.\n")
		if why != nil {
			for line := range strings.SplitSeq(why.Error(), "\n") {
				e.f("  %s\n", line)
			}
		}
	}
	e.f("%s  Note: a single-radio card cannot be WiFi client and AP at once,%s\n", e.y, e.n)
	e.f("%s  so this laptop will likely drop its own internet while the%s\n", e.y, e.n)
	e.f("%s  hotspot is up. Uploads still cache locally and drain later.%s\n", e.y, e.n)
	return nil
}
