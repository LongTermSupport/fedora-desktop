# Independent search: a policy unit installed as a side effect (issue #641)

The search the rule `policy-unit-by-side-effect` was checked against, made before the rule was
written or run. Every technique here reads the tree or Fedora's package metadata; none runs the
rule.

## Class and hazard searched for

Class, as the issue states it: a play that installs a security-policy service (firewall, sudo
rule, sshd change, auto-update, power policy) as a side effect of an unrelated feature.

Hazard: the host's access or security policy changes at the next boot without its owner
having chosen it.

Scope: every YAML file git publishes under `playbooks/` and `tasks/` (no `roles/` tree exists),
comment lines dropped.

## Technique 1: the policy services by name

A word search for the package and unit names of policy services: firewalld, iptables-services,
nftables, ufw, fail2ban, dnf-automatic, dnf5-plugin-automatic, tuned, power-profiles-daemon,
tlp, auditd, openssh-server, sshd, usbguard, crowdsec, denyhosts, sshguard, python3-firewall.
42 hits in 9 files:

| File                                                  | Hit                                                                       | Judgement                                                                    |
| ----------------------------------------------------- | ------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| `play-vpn.yml`                                        | installs firewalld and python3-firewall for one offline openvpn rule      | **the originating instance**                                                 |
| `play-lxc-install-config.yml`                         | installs firewalld, then enables and starts it, with an SSH lockout guard | the play decides firewalld's boot state in a task of its own: no side effect |
| `play-claude-yolo.yml`                                | installs nftables (the `nft` tool)                                        | nftables.service is not preset-enabled (technique 3): nothing starts at boot |
| `optional/archived/play-tlp-battery-optimisation.yml` | installs tlp, masks power-profiles-daemon                                 | power policy is the play's purpose, decided in its own tasks; archived       |
| `play-agent-bus-v1-removal.yml`                       | removes firewalld rules                                                   | installs nothing                                                             |
| `play-teamchat.yml`                                   | refuses to run when firewalld is not running                              | installs nothing                                                             |
| `play-prevent-ssh-suspend.yml`                        | a unit ordered after sshd                                                 | installs nothing                                                             |
| `optional/common/play-nordvpn-openvpn.yml`            | probes whether firewalld is active                                        | installs nothing                                                             |
| `optional/common/play-cli-tools.yml`                  | "tuned" in a task name                                                    | not a package                                                                |

## Technique 2: the tasks that change policy by their effect

A read of every task that enables or starts a unit (`enabled: true`, `state: started`,
`systemctl enable`) or writes a policy file (`/etc/sudoers`, `sshd_config`, logind, dnf-automatic,
sysctl, polkit, `/etc/security/`): 72 hits in 25 files, each read in its play.

Every unit enabled is the play's own feature (a browser helper, the podman socket, docker, the
media and sync services, the watchdog timers). Every sudoers, sysctl, polkit and logind file is
the narrow mechanism of the play's own feature (shutdown-with-update, self-update, ptrace, the
dock recovery, the lid policy, passwordless sudo, whose purpose that is). Each is a decision
written as a task, which the hazard needs absent. Technique 2 found no install side effect that
technique 1 missed. It did show that the issue's wording ("sudo rule, sshd change") would sweep
in deliberate, feature-owned policy files that carry no hazard, which is why the class was drawn
at the install side effect.

## Technique 3: Fedora's preset and the packages that pull a policy unit in

Fedora 44's `90-default.preset` (fedora-release, `f44` branch on src.fedoraproject.org) lists
what an install enables. Every `enable` line was read and judged:

- **The hazard (exposure or policy):** sshd.service, avahi-daemon.\*, pluto.socket,
  firewalld.service, sssd.service, auditd.service, audit-rules.service,
  power-profiles-daemon.service, tuned.service, tuned-ppd.service. Also thermald and
  intel_lpmd; no play installs either (two plays only mask them).
- **Outside the hazard:** chronyd, `cups.socket`/`cups.path` (loopback only by default), abrtd
  (reports stay on the host unless reporting is turned on), the libvirt sockets (local),
  `dnf-makecache.timer`, logging, storage and hardware helpers, and the cloud and VM agents. None
  listens beyond the host or sets a host-wide policy. nftables.service is not in the preset.

Fedora's metadata service (mdapi, f44) was then asked, for each hazard package, which packages
require it. The answers, checked against every package name the plays give:

| Package               | Required by (Fedora 44)                                                                                                                                                                                                                                     | Named by a play                                                        |
| --------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------- |
| firewalld             | firewall-applet, firewall-config, manafirewall, plasma-firewall-firewalld                                                                                                                                                                                   | none                                                                   |
| openssh-server        | cephadm                                                                                                                                                                                                                                                     | none                                                                   |
| audit                 | lynis                                                                                                                                                                                                                                                       | none                                                                   |
| tuned                 | tuned-gtk, tuned-ppd, tuned-switcher, tuned-utils, tuned-utils-systemtap, the tuned-profiles-\* packages                                                                                                                                                    | none                                                                   |
| power-profiles-daemon | none                                                                                                                                                                                                                                                        | none                                                                   |
| avahi                 | avahi-dnsconfd, avahi-tools, avahi-ui-tools, cups-filters-driverless, cups-ipptool, cups-printerapp, lprint, nvme-stas, shairport-sync, spice-webdavd, systemtap-testsuite; and nss-mdns, by a rich dependency (`avahi if systemd`) the query does not list | **`optional/common/play-network-tools.yml`: avahi-tools and nss-mdns** |
| libreswan, sssd       | none                                                                                                                                                                                                                                                        | none                                                                   |

xinetd is not in Fedora 44.

**Technique 3 found an instance techniques 1 and 2 missed:** `play-network-tools.yml` installs
avahi-tools and nss-mdns, which pull in avahi, and the preset enables avahi-daemon. That play's
scope is `general`, so servers run it too.

## What each technique could check that the others could not

- Technique 1 finds a policy package named outright, but cannot know which units an install
  enables, or what a package pulls in.
- Technique 2 finds a policy change a task makes on purpose, but an install side effect has no
  task, so it cannot see one.
- Technique 3 knows what the preset enables and which packages pull a policy unit in. It
  excluded nftables, and found the avahi instance through avahi-tools, a name technique 1 had
  no reason to search for.

## Saturation

Technique 3 found something new, so a further pass was owed. It was taken in two parts:

- **The preset's whole enable list was judged unit by unit,** not only the units named in
  advance. That added avahi-daemon, pluto and sssd to the hazard set.
- **The reverse dependencies were re-run for those additions** and checked against the plays.

No instance beyond the two above was found, and no play installs a package through a
`command:`/`shell:` dnf call or a variable that names any of these packages.

Instances: 2, `play-vpn.yml` (the originating instance) and `play-network-tools.yml`.
