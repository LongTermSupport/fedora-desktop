# Independent search: a policy unit installed as a side effect (issue #641)

The search the rule `policy-unit-by-side-effect` was checked against. Every technique here reads
the tree or Fedora's package metadata; none runs the rule. The order, as the history shows it:
techniques 1 and 2 and technique 3's first part were run before the first rule; the saturation
pass below ran after red 1 (`6f427f23b`) had been run on the tree, and widened the rule in red 2
(`89fe3ba04`); this file was committed after both. The second round, at the end, followed the
conformance review and was run at the base commit `bce409f93`, which carries every instance.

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

## Second round, after the conformance review

The review found the first round's judgement of `play-lxc-install-config.yml` wrong: issue 641's
own comment names it "a second instance of the same class" and asks that starting firewalld be
covered as well as installing it. A task that sets a unit's state does not show that the play's
purpose is the policy. The first round's sentence that the preset's other units "none listens
beyond the host or sets a host-wide policy" was also wrong for several of them. So the class was
redrawn (a policy unit installed, started or enabled outside a play whose purpose is that
policy), and the search was run again at `bce409f93` with three techniques.

**Technique 4: Fedora 44's preset, unit by unit, against the redrawn hazard.** Every `enable`
line of `90-default.preset` was judged again, with doubt counted in: thermald, intel_lpmd,
bluetooth, pmcd, docker.socket, dnssec-triggerd, the virtnetworkd sockets (the `default` NAT
network), waydroid-container, ksm and ksmtuned, snapd, the Xen host daemons, cloud-init's four
units, and the guest agents (qemu-guest-agent, vmtoolsd, vgauthd, vboxservice, waagent,
google-guest-agent and its script runners) were added. Each unit's packages are its own and
mdapi's reverse requires for Fedora 44, with libguestfs added by hand (it recommends
libvirt-daemon-config-network, a weak dependency the query does not list). The result is the
table `src-go/qa/ansible/policyunits.tsv`. The units left out, with why each cannot carry the
hazard, are listed in CLAUDE/QA.md § policy-unit-by-side-effect.

**Technique 5: the packages by exact name.** Every package of that table, matched as a whole
YAML list item or `name:` value in `playbooks/` and `tasks/`:

| File                          | Hit                                    | Judgement                                                                                       |
| ----------------------------- | -------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `play-docker.yml`             | installs docker-ce                     | in the class; Docker is the play's purpose, so the fix is its declaration                       |
| `play-vm-test-lab.yml`        | installs libvirt-daemon-config-network | **an instance**: the rootless lab never uses the system network that package defines            |
| `play-network-tools.yml`      | avahi-tools, nss-mdns                  | **an instance** (round one's fix enabled the daemon in a play whose purpose is discovery tools) |
| `play-lxc-install-config.yml` | installs firewalld                     | **an instance** (the issue's second)                                                            |

**Technique 6: the unit-state side, by unit name and by `systemctl`.** Every `name:` line naming
a policy unit (with or without its suffix), and every `systemctl start`, `enable` or `restart` of
one in `playbooks/`, `tasks/` and `files/`:

| File                                     | Hit                                                     | Judgement                                                                                      |
| ---------------------------------------- | ------------------------------------------------------- | ---------------------------------------------------------------------------------------------- |
| `play-lxc-install-config.yml:107`        | firewalld started and enabled                           | **an instance** (the issue's second)                                                           |
| `play-hd-audio.yml:341`                  | a handler restarts bluetooth                            | **an instance**: `restarted` starts a stopped bluetoothd, in a play that only configures audio |
| `play-docker.yml:176,183`                | docker.socket and docker started and enabled            | in the class; the play's purpose, so its declaration                                           |
| `play-docker.yml:55`                     | the legacy rootless docker unit stopped and disabled    | keeps a unit off: no hazard                                                                    |
| `play-tlp-battery-optimisation.yml:26`   | power-profiles-daemon masked                            | keeps a unit off: no hazard                                                                    |
| `play-laptop-thermal-diagnostics.yml:56` | thermald masked, disabled and stopped                   | keeps a unit off: no hazard                                                                    |
| `play-mask-intel-lpmd.yml:57`            | intel_lpmd masked                                       | keeps a unit off: no hazard                                                                    |
| `play-docker-overlay2-migration.yml`     | `systemctl --user start docker.socket`/`docker.service` | a user's rootless daemon on the user's own socket: no host-wide policy                         |
| `files/var/local/docker-in-lxc:488`      | `systemctl enable --now docker`                         | runs inside an LXC container the user made, on that container's systemd, not the host's        |
| `play-claude-yolo.yml:238`               | a message telling the user how to start Docker          | runs nothing                                                                                   |

What each technique could check that the others could not: technique 4 decides which units are
in the class at all, which no search of the tree can; technique 5 finds an install whatever the
task looks like, but cannot see a start; technique 6 finds a start, including one through a
`command:` task that the rule does not read, but cannot see an install.

Instances found by the second round: 6 in 5 plays (`play-lxc-install-config.yml`,
`play-hd-audio.yml`, `play-vm-test-lab.yml`, `play-network-tools.yml` again, and
`play-docker.yml`, whose fix is a declaration). The redrawn rule reports all of them (red 3,
`163a09708`, nine findings) and nothing this search judged outside the class.
