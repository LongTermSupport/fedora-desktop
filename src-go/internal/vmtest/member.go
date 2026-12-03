package vmtest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/execx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/fsx"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// A member is booted from a server base on an overlay under members/<name>/, on the same passt
// networking as a run, and left running when member-up exits; member-ssh drives it with the lab
// key and member-down removes it. The caller owns its lifetime, so a member is never swept.

const (
	memberSSHDefault = 1800 * time.Second
	memberPortFile   = "ssh-port"
	// settingMaxSeconds is the longest a seconds setting takes, a day: a guest command or boot
	// that runs longer is hung, and a number past a time.Duration would wrap the bound negative.
	settingMaxSeconds = 86400
	// consoleTailLines is how much of a failed member's console log is shown with its error.
	consoleTailLines = 10
)

// secondsSetting is the environment variable name as whole seconds, 1 to a day, or def unset.
func (c *cli) secondsSetting(name string, def time.Duration) (time.Duration, error) {
	raw := c.env.Getenv(name)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 || n > settingMaxSeconds || strconv.Itoa(n) != raw {
		return 0, failf("%s must be a positive number of seconds up to %d, got '%s'", name, settingMaxSeconds, raw)
	}
	return time.Duration(n) * time.Second, nil
}

// consoleControl is a terminal escape sequence or a control byte other than a tab: what a serial
// console writes that is not text.
var consoleControl = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|[\x00-\x08\x0a-\x1f\x7f]`)

// showConsoleTail prints the last lines of a member's console log as progress, so a failure
// says what the guest was doing.
func (c *cli) showConsoleTail(dir string) {
	path := filepath.Join(dir, "console.log")
	body, err := os.ReadFile(path)
	if err != nil {
		c.logf("no console output to show: %v", err)
		return
	}
	lines := strings.Split(string(body), "\n")
	for i, l := range lines {
		lines[i] = consoleControl.ReplaceAllString(l, "")
	}
	tail := lastLines([]byte(strings.Join(lines, "\n")), consoleTailLines)
	if tail == "" {
		c.logf("%s holds no console output", path)
		return
	}
	c.logf("the last %d lines of %s:", consoleTailLines, path)
	c.p.Print(c.env.Stderr, "    "+strings.ReplaceAll(tail, "\n", "\n    ")+"\n")
}

var memberNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// memberName checks a name before it reaches a path or a domain name (E55).
func memberName(name string) error {
	if !memberNameRE.MatchString(name) {
		return failf("a member name is 1 to 40 of a-z, 0-9 and '-', not starting with '-'; got '%s'", name)
	}
	return nil
}

func memberDomain(name string) string { return "vmtest-member-" + name }

// buildDomain is the libvirt domain a base's build runs in; while libvirt lists it, the build's
// directory is in use.
func buildDomain(base string) string { return "vmtest-build-" + base }

// domainListed is libvirt's own answer; an unreachable daemon is a failure, never "absent".
func (c *cli) domainListed(ctx context.Context, domain string) (bool, error) {
	domains, err := c.listDomains(ctx)
	return domains[domain], err
}

// listDomains is every domain libvirt lists, running or not.
func (c *cli) listDomains(ctx context.Context) (map[string]bool, error) {
	res, err := c.env.Runner.Run(ctx, execx.Cmd{Name: virshBin, Args: []string{"-c", libvirtURI, "list", "--all", flagName}})
	if err != nil {
		return nil, ctxErr(ctx, failf("virsh -c %s list failed: %v", libvirtURI, err))
	}
	out := map[string]bool{}
	for line := range strings.SplitSeq(string(res.Stdout), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			out[name] = true
		}
	}
	return out, nil
}

// removeListedDomain destroys a listed domain unless it is shut off, then undefines it;
// a domain libvirt does not list is no error (E59).
func (c *cli) removeListedDomain(ctx context.Context, domain string) error {
	listed, err := c.domainListed(ctx, domain)
	if err != nil || !listed {
		return err
	}
	state, err := c.domstate(ctx, domain)
	if err != nil {
		return failf("cannot read the state of %s: %v", domain, err)
	}
	if state != stateShutOff {
		if err := c.virshShow(ctx, "destroy", domain); err != nil {
			return failf("could not destroy %s: %v", domain, err)
		}
	}
	if err := c.virshShow(ctx, "undefine", "--nvram", domain); err != nil {
		return failf("could not undefine %s: %v", domain, err)
	}
	c.logf("removed guest %s", domain)
	return nil
}

// virshShow runs a virsh verb for its effect, its output on stderr.
func (c *cli) virshShow(ctx context.Context, args ...string) error {
	_, err := c.env.Runner.Run(ctx, execx.Cmd{
		Name: virshBin, Args: append([]string{"-c", libvirtURI}, args...),
		Stdout: c.env.Stderr, Stderr: c.env.Stderr,
	})
	return ctxErr(ctx, err)
}

// overlay creates a copy-on-write overlay of base at path.
func (c *cli) overlay(ctx context.Context, base, path string) error {
	_, err := c.env.Runner.Run(ctx, execx.Cmd{
		Name: qemuImgBin, Args: []string{"create", "-q", "-f", formatQcow2, "-F", formatQcow2, "-b", base, path},
		Stdout: c.env.Stderr, Stderr: c.env.Stderr,
	})
	if err != nil {
		return ctxErr(ctx, failf("could not create the overlay %s: %v", path, err))
	}
	return nil
}

func passtNetwork(port int) string {
	return "type=user,backend.type=passt,portForward0.proto=tcp,portForward0.range0.start=" + strconv.Itoa(port) + ",portForward0.range0.to=22"
}

// bootOverlay boots a guest from an overlay (E34): display and serial are the profile's.
func (c *cli) bootOverlay(ctx context.Context, g *guest, b baseFacts, disk string, display []string, serial string) error {
	tail := append(append([]string{}, display...), "--serial", serial)
	return c.virtInstall(ctx, g, b, "path="+disk+",format=qcow2,bus=virtio,discard=unmap,cache=unsafe", tail...)
}

// virtInstall boots a guest in the shape every lab guest shares (E18, E34); the caller gives
// the disk and what follows it (display, serial port, cloud-init).
func (c *cli) virtInstall(ctx context.Context, g *guest, b baseFacts, disk string, tail ...string) error {
	args := []string{
		flagConnect, libvirtURI, flagName, g.domain, "--memory", strconv.Itoa(b.RAMMiB), "--vcpus", strconv.Itoa(b.VCPUs),
		flagCPU, "host-passthrough", flagImport, flagDisk, disk,
		"--osinfo", "fedora-unknown", "--boot", "uefi", "--memballoon", virtioModel, "--network", passtNetwork(g.port),
	}
	for _, n := range g.nets {
		args = append(args, "--network", n)
	}
	args = append(append(args, tail...), "--noautoconsole")
	if _, err := c.env.Runner.Run(ctx, execx.Cmd{Name: virtInstallBin, Args: args, Stdout: c.env.Stderr, Stderr: c.env.Stderr}); err != nil {
		return ctxErr(ctx, failf("virt-install could not boot %s: %v", g.domain, err))
	}
	return nil
}

// memberUpUsage is the command line member-up takes.
const memberUpUsage = "usage: vmtest member-up <name> <base-key> [--ram-mib N] [--link <link>:<a|b>]..."

// minMemberRAMMiB is the least memory a member may be given with --ram-mib (E69): a starting
// value, unverified on a real guest.
const minMemberRAMMiB = 768

// memberUpArgs is what member-up was asked: a member, its base, the link ends it joins and, when
// not zero, the memory it is given instead of the base's.
type memberUpArgs struct {
	name, key string
	refs      []linkRef
	ramMiB    int
}

// set takes one option and its value (E68, E69); an option repeated that may not be, or a value
// it cannot take, is a usage error.
func (m *memberUpArgs) set(option, value string) error {
	if option == "--ram-mib" {
		if m.ramMiB != 0 {
			return usagef("--ram-mib is given twice")
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < minMemberRAMMiB || strconv.Itoa(n) != value {
			return usagef("--ram-mib wants a whole number of MiB, %d or more; got '%s'", minMemberRAMMiB, value)
		}
		m.ramMiB = n
		return nil
	}
	ref, err := parseLinkOption(value)
	if err != nil {
		return err
	}
	if slices.Contains(m.refs, ref) {
		return usagef("the link end %s:%s is given twice", ref.link, ref.end)
	}
	m.refs = append(m.refs, ref)
	return nil
}

// parseMemberUp splits member-up's arguments; what cannot be run is a usage error (E68).
func parseMemberUp(args []string) (memberUpArgs, error) {
	var got memberUpArgs
	var positional []string
	for i := 0; i < len(args); i++ {
		option := args[i]
		if option != "--link" && option != "--ram-mib" {
			if strings.HasPrefix(option, "-") {
				return memberUpArgs{}, usagef("unknown option %s", option)
			}
			positional = append(positional, option)
			continue
		}
		value := ""
		if i+1 < len(args) {
			i++
			value = args[i]
		}
		if err := got.set(option, value); err != nil {
			return memberUpArgs{}, err
		}
	}
	if len(positional) != 2 {
		return memberUpArgs{}, usagef("%s", memberUpUsage)
	}
	if len(got.refs) > maxMemberLinks {
		return memberUpArgs{}, usagef("at most %d --link options; got %d", maxMemberLinks, len(got.refs))
	}
	got.name, got.key = positional[0], positional[1]
	return got, nil
}

func (c *cli) cmdMemberUp(ctx context.Context, args []string) error {
	got, err := parseMemberUp(args)
	if err != nil {
		return err
	}
	if err = memberName(got.name); err != nil {
		return err
	}
	nics, err := c.linkNICs(got.refs)
	if err != nil {
		return err
	}
	l, err := c.loadLab()
	if err != nil {
		return err
	}
	if err := c.diskGuard(ctx, l, memberNeed); err != nil {
		return err
	}
	return c.memberUp(ctx, l, got, nics)
}

// checkMemberFree refuses a member that exists already (E56) and NICs that cannot be given (E68).
func (c *cli) checkMemberFree(ctx context.Context, name, dir string, nics []memberNIC) error {
	domain := memberDomain(name)
	listed, err := c.domainListed(ctx, domain)
	if err != nil {
		return err
	}
	onDisk, err := present(dir)
	if err != nil {
		return failf("%v", err)
	}
	if onDisk || listed {
		return failf("member %s already exists (%s or guest %s); remove it with: vmtest member-down %s", name, dir, domain, name)
	}
	return c.planNICs(name, nics)
}

// memberUp boots a member and leaves it running (E56); one that does not finish is torn
// down (E57). nics are the links it joins (E68).
func (c *cli) memberUp(ctx context.Context, l *lab, got memberUpArgs, nics []memberNIC) error {
	name, key := got.name, got.key
	b, err := c.baseFacts(ctx, l, key)
	if err != nil {
		return err
	}
	if b.Profile != profileServer {
		return failf("a member boots a server base; %s is %s", b.Name, b.Profile)
	}
	if got.ramMiB > b.RAMMiB {
		return usagef("--ram-mib %d is more than the %d MiB base %s has", got.ramMiB, b.RAMMiB, b.Name)
	}
	if got.ramMiB != 0 {
		b.RAMMiB = got.ramMiB
	}
	baseDir, dir, domain := l.at(basesDir, b.Name), l.at(membersDir, name), memberDomain(name)
	built, err := haveFiles(filepath.Join(baseDir, "base.qcow2"), filepath.Join(baseDir, "base.json"))
	if err != nil {
		return failf("%v", err)
	}
	if !built {
		return failf("base %s is absent; build it with: vmtest ensure-base %s", b.Name, key)
	}
	if err = c.checkMemberFree(ctx, name, dir, nics); err != nil {
		return err
	}
	v, err := c.verdictOnce(ctx, l, baseDir)
	if err != nil {
		return err
	}
	if v.refused {
		c.p.Print(c.env.Stderr, v.line+"\n")
		return failf("base %s may not be used (freshness: %s); refresh it with: vmtest ensure-base %s", b.Name, v.decision, key)
	}
	if err = os.MkdirAll(l.at(membersDir), 0o755); err != nil {
		return failf("cannot create %s: %v", l.at(membersDir), err)
	}
	if err = c.ramBudget(ctx, b.RAMMiB); err != nil {
		return failf("the host cannot carry a member on %s: %v", b.Name, err)
	}
	if err = os.MkdirAll(dir, 0o755); err != nil {
		return failf("cannot create %s: %v", dir, err)
	}
	if err = c.startMember(ctx, l, b, name, dir, nics); err != nil {
		c.memberTeardown(context.WithoutCancel(ctx), name, dir, domain)
		return err
	}
	c.sayf("VMTEST-MEMBER-UP %s domain=%s", name, domain)
	for _, n := range nics {
		c.sayNIC(name, n.link, n.end, n.mac)
	}
	return nil
}

// startMember records the member's link ends, boots the member's overlay of its base with a NIC
// for each and waits for its SSH.
func (c *cli) startMember(ctx context.Context, l *lab, b baseFacts, name, dir string, nics []memberNIC) error {
	port, err := c.env.FreePort()
	if err != nil {
		return failf("%v", err)
	}
	if err = c.recordNICs(dir, nics); err != nil {
		return err
	}
	g := &guest{c: c, key: l.at(sshKeyFile), domain: memberDomain(name), port: port, dir: dir, nets: networksOfNICs(nics)}
	overlay := filepath.Join(dir, "overlay.qcow2")
	if err = c.overlay(ctx, l.at(basesDir, b.Name, "base.qcow2"), overlay); err != nil {
		return err
	}
	c.logf("member %s: booting %s on %s (SSH forwarded to 127.0.0.1:%d)", name, g.domain, b.Name, port)
	if err = c.bootOverlay(ctx, g, b, overlay, []string{flagGraphics, displayNone}, "file,path="+filepath.Join(dir, "console.log")); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, memberPortFile), []byte(strconv.Itoa(port)+"\n"), 0o644); err != nil {
		return failf("cannot record the member's port: %v", err)
	}
	return g.waitSSH(ctx)
}

// memberTeardown removes what a member-up that did not finish left: the guest, the overlay and
// the port (which another process may since have taken). The directory and its console log
// stay for diagnosis until member-down (E57). Failures here are reported, not fatal.
func (c *cli) memberTeardown(ctx context.Context, name, dir, domain string) {
	if err := c.removeListedDomain(ctx, domain); err != nil {
		c.logf("could not remove guest %s: %v", domain, err)
	}
	for _, f := range []string{"overlay.qcow2", memberPortFile, memberLinksFile} {
		if err := os.Remove(filepath.Join(dir, f)); err != nil && !errors.Is(err, os.ErrNotExist) {
			c.logf("could not remove %s: %v", filepath.Join(dir, f), err)
		}
	}
	c.showConsoleTail(dir)
	c.logf("member not started; its console log is kept in %s until: vmtest member-down %s", dir, name)
}

// sshUserRE is a login name, what --as takes (E73). It cannot start with '-', so an option
// cannot ride in as a user.
var sshUserRE = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)

const memberSSHUsage = "usage: vmtest member-ssh [--as <user>] <name> <command>"

// memberEndpoint is where a member's SSH is reached: the loopback port it is forwarded to and the
// lab key; a member that is not up, or a lab with no key, is a failure (E58, E72).
type memberEndpoint struct {
	port int
	key  string
}

func (c *cli) endpointOf(name string) (memberEndpoint, error) {
	portFile := c.paths.at(membersDir, name, memberPortFile)
	body, err := os.ReadFile(portFile)
	if fsx.Absent(err) {
		return memberEndpoint{}, failf("no member %s is up (no %s); start one with: vmtest member-up %s <base-key>", name, portFile, name)
	}
	if err != nil {
		return memberEndpoint{}, failf("cannot read %s: %v", portFile, err)
	}
	port, err := strconv.Atoi(strings.TrimSpace(string(body)))
	if err != nil || port <= 0 {
		return memberEndpoint{}, failf("%s does not hold a port", portFile)
	}
	key := c.paths.at(sshKeyFile)
	if err := requireFile(key, "no lab SSH key at "+key+"; deploy the lab first"); err != nil {
		return memberEndpoint{}, err
	}
	return memberEndpoint{port: port, key: key}, nil
}

// cmdMemberAddress prints how to reach a member without reading the lab's layout (E72).
func (c *cli) cmdMemberAddress(_ context.Context, args []string) error {
	if len(args) != 1 {
		return usagef("usage: vmtest member-address <name>")
	}
	name := args[0]
	if err := memberName(name); err != nil {
		return err
	}
	ep, err := c.endpointOf(name)
	if err != nil {
		return err
	}
	nics, err := c.memberRecord(name)
	if err != nil {
		return err
	}
	c.sayf("VMTEST-MEMBER-ADDRESS %s host=%s port=%d user=%s key=%s", name, guestAddress, ep.port, cloudUser, ep.key)
	for _, n := range nics {
		c.sayNIC(name, n.link, n.end, n.mac)
	}
	return nil
}

// sayNIC is the marker line for one NIC of a member (E68, E72).
func (c *cli) sayNIC(member, link, end, mac string) {
	c.sayf("VMTEST-MEMBER-NIC %s link=%s end=%s mac=%s", member, link, end, mac)
}

// cmdMemberSSH runs a command in a member, bounded, and exits with its status (E58); --as before
// the name connects as another user (E73).
func (c *cli) cmdMemberSSH(ctx context.Context, args []string) error {
	user := ""
	if len(args) > 0 && args[0] == "--as" {
		if len(args) < 2 {
			return usagef("%s", memberSSHUsage)
		}
		user, args = args[1], args[2:]
		if !sshUserRE.MatchString(user) {
			return usagef("--as wants a login name of 1 to 32 of a-z, 0-9, '_' and '-', not starting with a digit or '-'; got '%s'", user)
		}
	}
	if len(args) < 2 {
		return usagef("%s", memberSSHUsage)
	}
	name := args[0]
	if err := memberName(name); err != nil {
		return err
	}
	ep, err := c.endpointOf(name)
	if err != nil {
		return err
	}
	limit, err := c.secondsSetting("VMTEST_MEMBER_SSH_TIMEOUT", memberSSHDefault)
	if err != nil {
		return err
	}
	g := &guest{c: c, key: ep.key, port: ep.port, user: user}
	// Bounded twice: keepalives end a session whose guest stopped answering, and the bound
	// ends one whose command never finishes.
	sshArgs := g.sshArgs([]string{"-o", "ConnectTimeout=5", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=4"}, args[1])
	sshArgs = append(sshArgs, args[2:]...)
	bounded, cancel := c.bound(ctx, limit)
	defer cancel()
	_, runErr := c.env.Runner.Run(bounded, execx.Cmd{Name: sshBin, Args: sshArgs, Stdin: c.env.Stdin, Stdout: c.env.Stdout, Stderr: c.env.Stderr})
	code, err := statusOf(ctx, bounded, runErr)
	if err != nil {
		return err
	}
	if code == timedOut {
		c.errorLine("member-ssh " + name + ": the command did not finish within " + strconv.Itoa(int(limit.Seconds())) + "s (VMTEST_MEMBER_SSH_TIMEOUT)")
	}
	if code != 0 {
		return &exitStatusError{code: term.PassThrough(code)}
	}
	return nil
}

// cmdMemberDown removes a member's guest and directory; nothing there is no error (E59).
func (c *cli) cmdMemberDown(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return usagef("usage: vmtest member-down <name>")
	}
	name := args[0]
	if err := memberName(name); err != nil {
		return err
	}
	if err := c.removeListedDomain(ctx, memberDomain(name)); err != nil {
		return err
	}
	dir := c.paths.at(membersDir, name)
	exists, err := present(dir)
	if err != nil {
		return failf("%v", err)
	}
	if exists {
		if err := os.RemoveAll(dir); err != nil {
			return failf("cannot remove %s: %v", dir, err)
		}
		c.logf("removed %s", dir)
	}
	c.sayf("VMTEST-MEMBER-DOWN %s", name)
	return nil
}
