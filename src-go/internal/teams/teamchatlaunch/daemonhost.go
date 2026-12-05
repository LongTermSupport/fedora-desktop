package teamchatlaunch

import (
	"fmt"
	"regexp"
	"strings"
)

// EnvDaemonHostname is the hooks daemon's session hostname: a persistent_crons job's `hosts:`
// is matched against it first, then CCY_HOST_HOSTNAME, then the system hostname.
const EnvDaemonHostname = "HOOKS_DAEMON_HOSTNAME"

// hostSeatSuffix marks the name a host seat's session gives the hooks daemon. A ccy container
// on the same machine reports the machine's short name as its CCY_HOST_HOSTNAME, so without
// a name of its own the host seat would match every cron scoped to that machine's containers.
const hostSeatSuffix = "-host"

// dnsLabel is one RFC 1123 label, the shape the name is checked against before it is used.
var dnsLabel = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?$`)

// hostSession is what a host launch settles before any seat is taken: claude's arguments and
// what to say (hostConversation), and the hooks daemon hostname to add (daemonHostEnv).
func (v *Verbs) hostSession(l ccLaunch) (claude []string, said string, env []string, err error) {
	if claude, said, err = v.hostConversation(l); err != nil {
		return nil, "", nil, err
	}
	if env, err = v.daemonHostEnv(); err != nil {
		return nil, "", nil, err
	}
	return claude, said, env, nil
}

// daemonHostEnv is the host seat's hooks daemon hostname as a KEY=VALUE to add to the session's
// environment: the machine's short name with hostSeatSuffix. None when the person exported one,
// which the session then inherits unchanged.
func (v *Verbs) daemonHostEnv() ([]string, error) {
	if strings.TrimSpace(v.Getenv(EnvDaemonHostname)) != "" {
		return nil, nil
	}
	name, err := v.Hostname()
	if err != nil {
		return nil, fmt.Errorf("the machine's hostname, from which the host seat's %s is made: %w; export %s=<name> to name it yourself", EnvDaemonHostname, err, EnvDaemonHostname)
	}
	short := strings.SplitN(name, ".", 2)[0]
	if !dnsLabel.MatchString(short) {
		return nil, fmt.Errorf("the machine's hostname %q has no DNS label before its first dot, so the host seat's %s cannot be made from it; export %s=<name> to name it yourself", name, EnvDaemonHostname, EnvDaemonHostname)
	}
	return []string{EnvDaemonHostname + "=" + short + hostSeatSuffix}, nil
}
