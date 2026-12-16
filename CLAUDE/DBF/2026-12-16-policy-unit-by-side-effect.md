# Defence Before Fix report: a policy unit turned on as a side effect (issue #641)

## Specification followed

Method specification 1.1.0 (`SPEC.md`), the cached copy the defence-before-fix plugin 0.3.0's
refresh script listed, with the project prompt generated from it. Clauses quoted below are from
that copy.

## Toolchain

Language: Ansible YAML. The project's own rule host comes first in the contract's rule-host order:
the static Ansible gate `qa-ansible` (`src-go/qa/ansible`, Go), whose play-UX family judges a
play's tasks and vars. Harness: the package's Go tests (`policyunit_test.go`) with a kept fixture
pair, `tests/fixtures/ansible-policy-unit-by-side-effect/flagged.yml` (lines ending
`# EXPECT-FINDING`) and `clean.yml`. The rule's data, the policy units and their packages, is
`src-go/qa/ansible/policyunits.tsv`, embedded in the gate. Listing: `qa-ansible --help`, built
from the package's one catalogue. Identifier resolution: every finding prints
`Why and how to fix: CLAUDE/QA.md#policy-unit-by-side-effect`. Entry point:
`./scripts/qa-changed.bash` and `qa-all.bash`, which run `scripts/qa-ansible.bash`. No DBF
manifest entry is declared. Calibration assumed, as for the gate's other rules: what git would
publish under `playbooks/` and `tasks/`. The toolchain guides cover no Ansible host, so the
contract was filled from the project's own gate.

## Defect and class

Originating instance: `playbooks/imports/play-vpn.yml` installed `firewalld` and
`python3-firewall` to record one permanent openvpn rule offline. Fedora's preset enables
firewalld at install, so a host that had no firewall booted into firewalld's default zone with
its inbound ports filtered. The issue's comment names a second instance:
`play-lxc-install-config.yml` installed, enabled and started firewalld for one zone bind of
`lxcbr0`.

Class: a policy unit (a unit Fedora's vendor preset enables at install, whose start filters,
opens or exposes the host's network, lets another machine act on the host, or sets a host-wide
access, audit, memory, power or update policy) installed, started or enabled by a play whose
purpose is not that policy.

Hazard: the host's access or security policy changes, now and at every boot, without its owner
having chosen it.

A play's purpose is not something a detector can read from its tasks: a task that sets the unit's
state is written the same way whether the policy is the play's purpose or a convenience for
something else (the LXC play's own case). Nor can the play say it for itself: a play's own claim
of ownership (round 3's `vars.policy_units`) let any play silence the rule (review round 2,
finding 1). So a file owns a policy unit only where the owner has recorded it in
`src-go/qa/ansible/policyowners.tsv`, one row per file and unit with where the decision is
recorded; the table is the listing of the rule's exceptions, and a file that owns a unit must
decide its boot state.

The issue words the class more widely ("a security-policy service (firewall, sudo rule, sshd
change, auto-update, power policy) as a side effect of an unrelated feature"). The search's
technique 2 read every task that writes a sudoers, sshd, logind, sysctl or polkit file: each
writes its policy as a task of the play whose feature needs it, a configuration the play states,
not a service it turns on, and none was found in a play whose purpose is something else. Those
files are outside this rule; the next wider rule below names them.

## Rule

`policy-unit-by-side-effect`, in `src-go/qa/ansible/policyunit.go` with its tables
`policyunits.tsv` (packages and the policy units they bring), `policygroups.tsv` (Fedora 44's
comps groups and environments whose mandatory or default members include such a package) and
`policyowners.tsv` (the reviewed record of which file owns which unit, each row citing a
recorded owner decision, never agent-written text), wired into the play-UX
scan and the catalogue, and documented in `CLAUDE/QA.md` § policy-unit-by-side-effect and the
`qa-ansible.bash` row of its gate table.

It reports, in a file not recorded as owning the unit:

- a `dnf`, `dnf5`, `package` or `yum` task (in any state but `absent`/`removed`) naming, by
  `name` or `pkg`, a package of the table, or a `@group`/`@^environment` one of whose members
  (less the task's `exclude`) is one: `installs <package>, which brings the policy unit <unit> that Fedora's preset enables, in a file not recorded as owning it; <fix>`, the fix
  (`policyUnitFix`, at `9af6810a3` and after) reading "act only where it is already there
  (branch on a probe of it, or fail where the feature cannot work without it); a play whose
  purpose is the policy is recorded as owning it in src-go/qa/ansible/policyowners.tsv, a row
  citing a recorded owner decision, never an agent's judgement; with no such record, refer it to
  the owner";
- a `systemd`, `systemd_service`, `service` or `sysvinit` task or handler that starts,
  restarts, reloads or enables a policy unit, named by `name`, `unit` or `service`, with or
  without `.service` or `.socket`, a templated `state` or `enabled` counting as starting:
  `starts or enables the policy unit <unit>, in a file ...`;
- a `copy` or `template` task writing a unit of any type, a `.j2` template of one, or a drop-in
  (a `.conf` under a `.d/` directory, cut at its last `.d/`), whose `Wants=`, `Requires=`,
  `BindsTo=`, `Upholds=`, `OnFailure=`, `OnSuccess=`, `Unit=` or `Also=` names a policy unit,
  spaced or not around the `=`, read from its `content` or from the repository file its `src`
  names under `{{ root_dir }}/`: `writes a unit with Wants=sshd.service, which starts or enables the policy unit sshd with that unit, whatever its own boot state, in a file ...`. A unit
  file that cannot be read is reported. `Requisite=` is left out: it never starts the unit it
  names;
- a `file` task with `state: link` whose `dest` is in a `.wants/`, `.requires/` or `.upholds/`
  directory and named for a policy unit, the link `systemctl enable` writes:
  `links <dest>, which enables the policy unit <unit> as systemctl enable would, in a file ...`.

It also reports a file recorded as owning a unit whose `enabled` or `masked` no unit task of it
sets. A name that reads the loop item is judged once per item of a literal loop list, for a
package, a unit task's name, an enable link's `dest` and a unit file's `src` alike (red 8). A
play's `vars.policy_units` counts for nothing (fixture: avahi installed and enabled under
such a claim, both reported).

Next wider rules considered, not built:

1. **Any package whose install pulls a policy unit in through any depth of dependency, weak
   dependencies included, resolved by the package manager's solver, and names held in variables
   resolved from the play's vars.** Not built: QA runs where no Fedora package solver or
   repository metadata is available, and play variables are not evaluated. The hazard can arise
   there (`guestfs-tools` → `libguestfs` → `libvirt-daemon-config-network` is one such chain
   today, fixed in the lab by excluding the package). Referred to the owner below.
2. **A policy unit turned on through a `command:` or `shell:` task (`systemctl enable`, or
   `dnf install` of a policy package), or by an installer outside Ansible (a script under
   `files/`, `run.bash`, a plan script).** Not built: this rule reads module arguments only, and
   the gate reads no scripts. The search's technique 6 found no such task on the host's systemd,
   and the dnf sites of every tracked file were judged by hand in round 3 (Scope decision).
   Referred below.
3. **A policy file (sudoers, sshd_config drop-in, logind, sysctl, polkit) written outside a play
   whose purpose is that policy.** Not built: a policy file has no unit name to key on, and the
   search found every such write in the play whose feature it serves. Referred below.

## Proof

- Red 1, `6f427f23b` (first rule; play-vpn unfixed): `./scripts/qa-ansible.bash` exit 1, one
  finding, `playbooks/imports/play-vpn.yml:17`.
- Green 1, `eafa87955` (play-vpn fixed): exit 0.
- Red 2, `89fe3ba04` (widened by the search's saturation pass): exit 1, one finding,
  `play-network-tools.yml:39`.
- Green 2, `153f6e967`: exit 0.
- Red 3, `163a09708` (the class redrawn after the conformance review: ownership by declaration,
  starts and enables judged, the table widened): exit 1, nine findings in five plays:
  `play-docker.yml:104,175,182`, `play-hd-audio.yml:340`, `play-network-tools.yml:39,55`,
  `play-vm-test-lab.yml:97`, `play-lxc-install-config.yml:50,106`.
- Green 3, `32ff8bcc3` (the five plays fixed): exit 0, "no violation of the 33 checks", the rule's ID in that
  pass line, so the rule loaded in that run.
- Red 4, `e796c63d2` (after review round 2: ownership moved to the owner's table, comps groups
  resolved, audit-rules, plasma-setup and uresourced added): exit 1, one finding,
  `play-lxde-install.yml:34`, the task's `ansible.builtin.dnf:` key (`@lxde-desktop`, whose
  mandatory member firewall-config requires firewalld).
- Green 4, `4cc8d88ec` (play-lxde-install and agent-bus-install fixed): exit 0, the rule's ID
  in the pass line.
- Red 5, `b4e75dc94` (after review round 3: unit dependencies read, `reloaded` and a templated
  `state` count as starts, the name aliases read): exit 1, two findings,
  `play-lxc-install-config.yml:448` (a copied unit with `Requires=docker.service`) and
  `play-prevent-ssh-suspend.yml:32` (a unit written with `Wants=sshd.service`).
- Green 5, `e9d142050` (both units fixed; `Requisite=` left out of the keys): exit 0, the rule's
  ID in the pass line.
- Red 6, `9af6810a3` (after review round 4: `OnFailure=`, `OnSuccess=`, `Unit=`, `Also=`, a
  spaced key, a `.d/*.conf` drop-in and `sysvinit` read; play-docker's row re-cited): no
  instance in the tree, so its red is the unit test, which fails on `e9d142050`'s rule for each
  new spelling and passes at `9af6810a3`; `./scripts/qa-ansible.bash` stays exit 0 with the
  rule's ID in the pass line.
- Red 7, `7ebd0bd1f` (after review round 5: an enable link into a `.wants/`, `.requires/` or
  `.upholds/` directory, `.slice`, `.automount` and `.swap` units, a drop-in cut at its last
  `.d/`): no instance in the tree; its test file run against `9af6810a3`'s rule fails three
  expectations (the `.slice` template, the nested drop-in, the link) and passes at `7ebd0bd1f`;
  `./scripts/qa-ansible.bash` stays exit 0.
- Red 8, `541f710d6` (after review round 6: a literal loop expanded for unit tasks, enable links
  and unit-file `src`): ten systemd tasks and six unit copies in the tree loop this way and none
  names a policy unit, so `./scripts/qa-ansible.bash` stays exit 0; its loop test run against
  `7ebd0bd1f`'s rule fails four expectations (a unit task by item and by item key, a link, a
  unit `src`) and passes at `541f710d6`.
- The fixture test holds every `# EXPECT-FINDING` line of `flagged.yml` (fourteen) reported and
  nothing else, and `clean.yml` silent when the test records it as owning its three units (and
  reported four times when it does not). Unit tests pin each message, one finding per task, a
  handler judged, starts and enables told from stops, masks and `enabled: false`, an owned unit
  nobody decides, a group expanded less its `exclude`, an unparsable file skipped, every row of
  `policyowners.tsv` naming a real file that is clean under it, and the three tables' parse and
  contents. Round 3 added: a unit's dependency read from `content`, from a `src` file and from a
  `.j2` template, `After=` and `PartOf=` silent, an unreadable unit file reported, a directory
  `src` ignored; `reloaded`, a templated `state`, `unit:`, `service:` and `pkg:` each reported, a
  stop by `unit:` silent.

## Independent search

`CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-search.md`. The order is stated there as the
history shows it: techniques 1 and 2 and technique 3's first part ran before the first rule; the
saturation pass ran after red 1 had been run on the tree, and widened it in red 2; the second
round (techniques 4 to 6) followed the conformance review and ran at the base commit
`bce409f93`, before red 3 was run. What each technique could check that the others could not is
in that file. Instances: 2 in the first round, 6 in 5 plays in the second (play-network-tools
twice: its round-one fix turned avahi on by a task, which the redrawn class covers).

## Scope decision

Class sentence, unchanged from above: a policy unit installed, started or enabled by a play whose
purpose is not that policy.

| Part                                                                               | Detected                        | How shown                                                                      |
| ---------------------------------------------------------------------------------- | ------------------------------- | ------------------------------------------------------------------------------ |
| installed: the unit's own package                                                  | yes                             | fixture: firewalld, openssh-server, audit, tuned, tuned-ppd                    |
| installed: a package that requires it                                              | yes                             | fixture: avahi-tools                                                           |
| installed: through a deeper chain, a weak dependency, or a variable                | no                              | in-class miss, wider rule 1, referred                                          |
| started or restarted                                                               | yes                             | fixture: firewalld started, sshd.service restarted; test: a handler            |
| started by `reloaded`, a templated state, or a `unit`/`service` name               | yes                             | fixture: firewalld reloaded by `unit:`; test: each spelling                    |
| started through another unit's `Wants=`/`Requires=`/`BindsTo=`/`Upholds=`          | yes, copy/template only         | fixture: a guard unit wanting sshd; test: content, src, template; red 5        |
| started through `OnFailure=`/`OnSuccess=`/`Unit=`/`Also=`, a spaced key, a drop-in | yes, copy/template only         | test: each spelling, a nested drop-in, a `.slice` template; red 6, red 7       |
| started or enabled by the `sysvinit` module                                        | yes                             | test: sysvinit enabling sshd; red 6                                            |
| enabled by a `file` link into a `.wants/`/`.requires/`/`.upholds/` directory       | yes                             | test: a link reported, a removal and a link to a non-policy unit silent; red 7 |
| started through a unit written another way, or `WantedBy=` a policy target         | no                              | in-class miss, named in QA.md's limits, referred under wider rule 2            |
| enabled                                                                            | yes                             | fixture: docker.socket enabled; test: enabled true, a template                 |
| installed: through a comps group or environment                                    | yes                             | test: @lxde-desktop, an environment, an exclude; red 4                         |
| turned on by a `command:`/`shell:` systemctl or dnf, or a script                   | no                              | in-class miss, wider rule 2, referred; today's sites judged by hand            |
| by a play whose purpose is not that policy                                         | yes, through the owner's record | fixture: unrecorded plays flagged, a play's own claim ignored; test: owned     |
| an owned unit whose boot state the file does not decide                            | yes                             | test: an owned sshd installed and never set                                    |

Findings of the search, each marked:

- `play-vpn.yml`, firewalld installed: **caught** (red 1).
- `play-network-tools.yml`, avahi-tools and nss-mdns: **inside the class, missed by the first
  rule**, widened in red 2; its round-one fix (enabling avahi-daemon) is **caught** by red 3.
  Clause 3.1: "If an independent search finds [Instances] the [Rule] missed, the [Class] was drawn
  too narrowly and the [Rule] MUST be widened until it catches them."
- `play-lxc-install-config.yml`, firewalld installed, enabled and started: **inside the class and
  missed by rules 1 and 2**, which excluded it on the sentence "the play sets firewalld's boot
  state, so its owner decided the policy". The review showed that sentence cannot be confirmed
  (the reporter says the opposite), so the exclusion was a suppression; it is withdrawn, and red 3
  catches the play. Clause 3.3 Part B: "If the excluded code **does not carry the [Hazard]**, the
  exclusion is precision and is required by clause 3.1's upper bound."
- `play-hd-audio.yml`, a handler restarting bluetooth: **inside the class**, caught by red 3.
- `play-vm-test-lab.yml`, libvirt-daemon-config-network: **inside the class**, caught by red 3.
  The first round excluded "the libvirt sockets" from the preset alone without reading the lab.
- `play-docker.yml`, docker-ce installed and docker started and enabled: **outside the class; a
  Narrowing, recorded as the one row of `policyowners.tsv`.** The class is a policy unit turned on
  by a play whose purpose is not that policy, and the hazard is a host policy turned on without
  its owner having chosen it. Sentence: the owner approved rootful Docker installed and enabled
  by this play, with `docker.service` and `docker.socket` both enabled, so the hazard cannot
  arise here. Confirmed by reading `CLAUDE/Plan/Completed/033-ddev-installation/PLAN.md`: "User
  approved Approach C on 2026-04-21" (line 19), Decision 1 (rootful Docker, "user approved") and
  Decision 2 (both units enabled). Clause 3.3 Part B: "If the excluded code **does not carry the
  [Hazard]**, the exclusion is precision and is required by clause 3.1's upper bound." Its proof
  runs both ways as that clause asks: red 3 (`163a09708`) reported play-docker at
  `:104,175,182`; with the row it is silent; and the fixture `clean.yml` is still reported four
  times when no row owns its units. The row cites the owner's decision, not agent-written text:
  section 4, "An [Exception] exists only where a human has discussed it, agreed it and documented
  it for that project."
- `play-prevent-ssh-suspend.yml`, a unit with `Wants=sshd.service`, enabled (review round 3):
  **inside the class, missed by the rule**, which did not read a unit's dependencies; the round-1
  search judged the play "installs nothing" and was not re-judged when red 3 widened the class to
  starts. Widened in red 5. Clause 3.1: "If an independent search finds [Instances] the [Rule]
  missed, the [Class] was drawn too narrowly and the [Rule] MUST be widened until it catches
  them."
- `play-lxc-install-config.yml`'s DOCKER-USER reconcile unit, `Requires=docker.service` and
  `WantedBy=multi-user.target` (review round 3): **inside the class**: it started docker at boot
  even where docker was disabled. Caught by red 5.
- `state: reloaded` (systemd-resolved, NetworkManager) and the name aliases (no use today), review
  round 3: **inside the class, missed by the rule**, with no instance on a policy unit. Widened in
  red 5.
- `fedora-install/ks.cfg`'s `firewall --enabled --service=ssh` (review round 3): **outside the
  class**: the class is a policy turned on by a play whose purpose is something else, and the
  host's installer is where its firewall policy is chosen; the sentence is in QA.md and was
  confirmed by reading the kickstart. The other `systemctl enable`/`start` outside Ansible
  (the VM lab's guests, the inside of `docker-in-lxc`'s container, agent-bus-install's own
  homeserver units) act on no policy unit of the host: confirmed by the reviewer's search and
  by reading each.
- `play-lxde-install.yml`, `@lxde-desktop` (round 3): **inside the class, missed by the rule**,
  which read a group as a package name. Widened in red 4. `@multimedia` (`play-rpm-fusion.yml`)
  and `@development-tools` (`play-virtualbox-windows.yml`) have no member in the tables:
  checked against Fedora 44's comps.
- `files/usr/local/sbin/agent-bus-install` (round 3): **inside the class, outside the rule's
  reach** (a script, wider rule 2): it dnf-installed firewalld. Fixed by hand in green 4.
- The other dnf sites of every tracked file (round 3, `git grep` of `dnf|dnf5|yum install`
  outside `CLAUDE/Plan/Completed/`): the kickstart's `%post`, `run.bash`, the consumer installer,
  `helpers/agent_bus_lxc/members.py`, `play-vscode.yml` and `play-git-configure-and-tools.yml`
  install no package of the tables; the CI image build's `@core` is a throwaway container that
  never boots a host; plan scripts install into lab guests and test containers. **Outside the
  class**, confirmed by reading each package list.
- `play-claude-yolo.yml`, nftables: **outside the class.** nftables.service is not in the preset,
  so installing the package starts nothing. Confirmed against Fedora 44's `90-default.preset`.
- The stops, masks and `enabled: false` of technique 6 (`play-docker.yml:55`,
  `play-tlp-battery-optimisation.yml`, `play-laptop-thermal-diagnostics.yml`,
  `play-mask-intel-lpmd.yml`): **outside the class.** Each keeps a unit off, so no policy is
  turned on. Confirmed by reading each task.
- `play-docker-overlay2-migration.yml`'s `systemctl --user start`: **outside the class.** A
  user-scope rootless daemon listens on the user's own socket and sets no host-wide policy.
  Confirmed by reading the play.
- `files/var/local/docker-in-lxc:488`: **outside the class.** It runs inside an LXC container on
  that container's systemd, not the host's. Confirmed by reading the script.
- The policy-file writes of technique 2: outside this rule's class (they are files, not units);
  wider rule 3, referred.
- The preset's other enabled units: **outside the class**, each group with its sentence in
  `CLAUDE/QA.md` § policy-unit-by-side-effect, "What it leaves out, because the hazard cannot
  arise there", confirmed against the preset and, for units a play names, by technique 6. The
  first round's blanket sentence was wrong for pmcd, cloud-init, the guest agents,
  dnssec-triggerd, docker.socket, bluetooth, thermald and intel_lpmd; they are now in the table
  rather than excluded. Review round 2 named sixteen more with neither a row nor a sentence:
  audit-rules, plasma-setup and uresourced are now rows (red 4); the other thirteen have their
  sentences in QA.md, with the package each comes from checked in Fedora 44's metadata
  (dbxtool and timedatex are not packaged in Fedora 44; kernel-bootcfg-boot-successful and
  nfs-client.target are judged by the unit's purpose alone).

## Sweep and count

`./scripts/qa-ansible.bash` over what git publishes under `playbooks/` and `tasks/` (and the
other trees the gate reads): 1 finding at red 1, 1 at red 2, 9 at red 3 (in 5 plays), 1 at red
4, 2 at red 5. The gate
judges every file of its scope or fails (exit 2): a file it cannot parse is reported, never
skipped silently.

## Fixes

Every instance was examined individually; no pattern fix was applied.

- `play-vpn.yml` (`eafa87955`): no longer installs firewalld or python3-firewall; records the
  openvpn rule offline only where `/usr/sbin/firewalld` exists (a host without it filters
  nothing). A genuine branch on a probe, with no message.

- `play-lxc-install-config.yml` (green 3): no longer installs firewalld or python3-firewall, and
  no longer starts or enables firewalld. It probes `/usr/sbin/firewalld`, and where it exists binds
  `lxcbr0` to the trusted zone permanently (offline), and live too where `systemctl is-active`
  says it runs. The SSH-lockout guards existed only to make the first firewall start safe, so they
  went with it. On a running firewall they would also have opened ssh in the default zone, a
  second policy change. Their helper, `helpers/sshd_ports`, had no other caller and was deleted
  with its tests.

- `play-network-tools.yml` (green 3, replacing `153f6e967`): no longer installs avahi-tools or
  nss-mdns, and no longer enables avahi-daemon. `lan-scan` already used avahi's lookup only where
  it is installed.

- `play-hd-audio.yml` (green 3): the `restart-bt` handler runs `systemctl try-restart bluetooth.service`, which reloads the configuration into a running bluetoothd and leaves a
  stopped one stopped.

- `play-vm-test-lab.yml` (green 3): no longer installs libvirt-daemon-config-network, and
  excludes it from the transaction so libguestfs's weak dependency does not bring it.

- `play-lxde-install.yml` (green 4): the `@lxde-desktop` task excludes firewall-config, the one
  member that brings firewalld. Not run: this container has no dnf. If dnf5 refuses a group
  whose mandatory member is excluded, the task fails loudly on this experimental play rather
  than turning a firewall on.

- `files/usr/local/sbin/agent-bus-install` (green 4): no longer dnf-installs firewalld; `team`
  already refuses a host where firewalld is not running. Its suite asserts the package list and
  that firewalld is never installed (313 passed, 0 failed).

- `play-network-tools.yml`'s closing message no longer lists avahi-browse, and Plan 00135's text
  about the deleted SSH guards is brought up to date (green 4, review round 2 findings 4 and 5).

- `play-prevent-ssh-suspend.yml` (green 5): `ssh-suspend-guard.service` keeps `After=sshd.service`
  for ordering and drops `Wants=`; with sshd off there is no session to guard.

- `play-lxc-install-config.yml`'s reconcile unit (green 5): `Requires=docker.service` dropped and
  `WantedBy=docker.service` in place of `multi-user.target`, so it runs whenever docker starts
  (`PartOf=` reruns it on a docker restart) and never starts docker. The play removes the old
  `multi-user.target.wants` link before enabling, so the new link is made. Not run: no host here.

- Plan 00135's port-22 paragraph is rewritten as history (review round 3 finding 5).

`docs/playbooks.md` and `docs/vm-acceptance-testing.md` are updated with them.

Fixed in code: 9 instances in 9 files (play-vpn, the four plays of green 3, play-lxde-install,
agent-bus-install, and the two units of red 5). Not fixed, because it is outside the class:
play-docker, a Narrowing recorded as its row in `policyowners.tsv` (Scope decision); its play
is unchanged and already sets docker's boot state. Remaining in the code: 0.

## Decisions referred to the owner

- **Wider rule 1 (a deeper or weak dependency, or a name in a variable) is not built.** Section
  4: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the [Practitioner] to name,
  where it was rejected because no [Instance] of it exists today rather than because the [Hazard]
  cannot arise there." The one instance known (the lab's weak dependency) is fixed. What stops
  it: no package solver in the gate. What to try next: a committed table of
  `dnf repoquery --whatrequires --recursive` (with `--recommends`) over the policy packages,
  generated on a Fedora host with each release.
- **Wider rule 2 (a policy unit turned on through `command:`/`shell:` systemctl or dnf, or by an
  installer outside Ansible) is not built.** The same section 4 bullet. Today's instance
  (agent-bus-install) is fixed and every other dnf site was judged by hand. What to try next:
  read `systemctl enable|start|restart` and `dnf install` in command text and in tracked shell
  scripts with the gate's bash parser, as `probe-failure-permits` does for stops.
- **Wider rule 3 (a policy file written outside the play whose purpose is that policy) is not
  built.** The same section 4 bullet. What to try next: owned policy paths in the owner's table,
  as `policyowners.tsv` is for units.
- **Wider rule 2 also covers a unit written other than by `copy`/`template` with a literal
  `content` or a `{{ root_dir }}/` `src` (a `lineinfile` or `ini_file` edit, a drop-in assembled
  from parts, a `src` in a variable or of a whole directory), a unit `WantedBy=` a policy unit's
  target, and socket or D-Bus activation of a policy unit's service.** The same section 4 bullet
  as wider rule 2; no instance today (the review-4 search of every unit-file key on a policy unit
  found none beyond the red-5 sites, both fixed).
- **Three spellings are not read: free-form module arguments, a unit copied from a `src` whose
  name is not unit-shaped, and a templated `state` on an enable link.** The same section 4 bullet
  as wider rule 2: "Leaving unbuilt the next wider [Rule] that clause 3.1 required the
  [Practitioner] to name, where it was rejected because no [Instance] of it exists today rather
  than because the [Hazard] cannot arise there." No use of any in the tree (review 6's search).
  The team coordinator scoped them out of this change; QA.md names them, and issue #672 tracks
  building each.
- **Hosts keep the state the old plays left.** Hosts that ran the old play-vpn or
  play-lxc-install-config keep firewalld enabled and running; hosts that ran the old
  play-network-tools keep avahi installed and avahi-daemon enabled; hosts where the lab ran keep
  libvirt-daemon-config-network and its `default` network. This is host state, not a code
  instance, so it is not a section 4 referral. Taking each off, or keeping it (which would then
  belong in a play the owner records as owning it), is the owner's choice of host policy, and
  this change does neither.

## Permanence

The rule is in the gate's catalogue (listed by `qa-ansible --help`), so `qa-ansible.bash` runs it
in `qa-changed.bash`, `qa-all.bash` and CI's QA job. It blocks: any finding is exit 1. CI was read,
not edited: `.github/workflows/qa.yml` runs `qa-changed.bash` in diff mode, and that runs
`qa-ansible.bash` for a change under `playbooks/`, `tasks/` or `src-go/qa/`.

## Toolchain and detector gaps

The gate has no package solver and no play-variable evaluator (wider rule 1).
`policyunits.tsv` is a snapshot of Fedora 44's preset and reverse dependencies, and needs
refreshing with each Fedora release; its header says so.

Found while wiring the fixtures: thirteen of the `qa-ansible` fixture directories had no routing
row in `scripts/qa-routing.tsv`, this rule's included, so a fixture-only change skips the Go tests
that read it in diff-mode QA. This rule's row is added; the other twelve are issue #670.

## The original defect

Fixed in `eafa87955`; the rule's red run on `6f427f23b` is its reproducing test, kept as the
fixture case "The originating instance, firewalld beside the feature packages". The defect was
reported as a behaviour, a host that had no firewall boots into one. No check a Runner executes
pins that behaviour: it needs a provisioned host and a reboot, which only the VM lab can give, and
the lab has no scenario for this play. The detector's red and green runs, which hold that no play
in the tree installs or starts firewalld without declaring it, stand in for it. A VM-lab scenario
that runs `playbook-main.yml` on a host without firewalld and checks it is still absent after a
reboot is the Runner check that would pin it; it is not built here.

## Conformance review

Round 1, on `b48afa950`: DOES NOT CONFORM (5 findings about the work, 3 about the report),
kept as `CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-review.md`. Resolved:

1. play-lxc-install-config left unfixed and excluded on a disputed sentence: red 3 and green 3.
2. The issue's second instance and its `state: started` request not mentioned: this report
   (Defect and class, Scope decision), and the rule now judges starts and enables.
3. Policy units missing and a wrong narrowing sentence: red 3 (the table) and CLAUDE/QA.md.
4. The libvirt exclusion not searched: technique 6, red 3 and green 3 (the lab).
5. The fix advice recommended skip-and-warn: CLAUDE/QA.md in red 3.
6. The search's timing claim: corrected in the search file and here.
7. The 3.1 behaviour item missing: "The original defect" above.
8. Narrowing sentences not with the rule: CLAUDE/QA.md in red 3 lists every one, and the limits
   apart from them.

Round 2, on `306d66400`: DOES NOT CONFORM (5 findings about the work, 1 about the report),
kept as `CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-review-2.md`. Resolved:

1. Ownership by a play's own declaration: red 4 moves it to the owner's table
   `policyowners.tsv`, which is the listing; the message and QA.md say a row is the owner's
   decision; play-docker's row is referred.
2. Preset units with neither row nor sentence: red 4 (audit-rules, plasma-setup, uresourced) and
   QA.md (the other thirteen).
3. Unnamed install paths: comps groups resolved in red 4, which caught play-lxde-install (fixed
   in green 4); the command/shell dnf path and installers outside Ansible named in QA.md and in
   wider rule 2; agent-bus-install fixed in green 4, and every other dnf site judged.
4. play-network-tools' stale message: green 4.
5. Plan 00135's stale text: green 4.
6. avahi missing from the host-state referral: "Decisions referred" above.

Round 3, on `867faa085`: DOES NOT CONFORM (6 findings about the work, 1 about the report), kept
as `CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-review-3.md`. Resolved:

1. A unit's `Wants=sshd.service` (play-prevent-ssh-suspend) and the docker reconcile unit's
   `Requires=`: red 5 widens the rule to unit dependencies; green 5 fixes both units and names the
   remaining limit in QA.md.
2. `reloaded`, a templated `state` and the name aliases: red 5.
3. play-docker's agent-made row: re-recorded in red 5 by the coordinator's decision under the
   merged design choice, the table's rule restated (Decisions referred above).
4. The kickstart's firewall directive: its sentence in QA.md (green 5) and in the Scope decision.
5. Plan 00135's stale paragraph: green 5.
6. "boot" in the code's class sentence: removed in red 5.
7. Red 4's finding line: corrected to `:34` in Proof.

Round 4, on `61ed2e133`: DOES NOT CONFORM (2 findings about the work, 2 about the report), kept
as `CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-review-4.md`. Resolved:

1. play-docker's row cited agent-written text and the table admitted "a merged design choice":
   red 6 (`9af6810a3`) makes the row cite the owner's approval in Plan 033 (Decisions 1 and 2)
   and removes that route from the table, the fix text and QA.md; the row is recorded as a
   Narrowing with its clause 3.3 Part B sentence in the Scope decision, not as a referral.
2. Other spellings of a start through a unit file: red 6 reads `OnFailure=`, `OnSuccess=`,
   `Unit=`, `Also=`, a key spaced around `=`, a `.d/*.conf` drop-in by `src`, and the `sysvinit`
   module; QA.md names the limits left (wider rule 2).
3. The fix count counted play-docker: Fixes now counts nine in code and play-docker apart.
4. The bracketed gloss in a quotation, and the play-docker decision without its clause: the
   Scope decision item now quotes clause 3.3 Part B and section 4 verbatim.

Round 5, on `6abfbf4e0`: DOES NOT CONFORM (2 findings about the work, 1 about the report), kept
as `CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-review-5.md`. Resolved:

1. An enable by link, unit types the reader did not know, and a drop-in under an earlier `.d/`:
   red 7 (`7ebd0bd1f`) reads all three; QA.md and the Rule section say so.
2. play-docker's row said Decision 2 was marked user approved: red 7 restates it as Plan 033
   records it (Approach C approved on 2026-04-21, line 19; Decision 1 marked user approved;
   Decision 2 part of that approach).
3. The Rule section and the Scope table described the rule before red 6: both now match
   `7ebd0bd1f`, quoting the current `policyUnitFix`, with a table row and its evidence for each
   red-6 and red-7 spelling.

Round 6, on `e56951a5e`: DOES NOT CONFORM (2 findings about the work, 0 about the report), kept
as `CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-review-6.md`. The team coordinator scoped
the rest of this change after it (the harm of issue 641 being fixed and reviewed, the remaining
findings being spellings with no instance):

1. A loop item in a unit task, an enable link or a unit `src` not judged, though QA.md said it
   was: red 8 (`541f710d6`) expands the literal loop for them, as for packages.
2. Free-form arguments, a non-unit-named `src`, a templated link `state`: named in QA.md as known
   unread spellings and referred above; issue #672 tracks building them.

Round 7, scoped by the team coordinator to red 8's diff (the loop expansion and its tests), on
`6be1c66d3`: DOES NOT CONFORM (1 finding about the work, 0 about the report), kept as
`CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-review-7.md`.

1. A loop task stopped judging its items at the first finding, so a later item's `enabled` went
   unrecorded and an owning file was falsely reported as never deciding that unit, depending on
   item order: red 9 judges every item and keeps the first reason, with a test of a finding item
   before an owned item in an owning file (it fails against `541f710d6`'s rule and passes at red
   9). QA.md's loop sentence now also names `{{ item['key'] }}`, a unit file's `content`, and
   every item's decision counting, as the review noted.

Round 8, scoped by the team coordinator to red 9's diff (`62de9d0e4`), on `07214d399`:
CONFORMS (0 findings about the work, 0 about the report), kept as
`CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-review-8.md`. It reproduced red 9's test red at
`541f710d6` and green at the tip. Round 7's out-of-scope loop spellings (nested `with_items`, a
renamed `loop_var`, `with_dict` and `with_together`) go to issue #672 with round 6's three. The
coordinator set this as the last round.
