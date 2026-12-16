# Defence Before Fix report: a policy unit installed as a side effect (issue #641)

## Specification followed

Method specification 1.1.0 (`SPEC.md`), the cached copy the defence-before-fix plugin 0.3.0's
refresh script listed, with the project prompt generated from it. Clauses quoted below are from
that copy.

## Toolchain

Language: Ansible YAML. The project's own rule host comes first in the contract's rule-host order:
the static Ansible gate `qa-ansible` (`src-go/qa/ansible`, Go), whose play-UX family judges a
task against its file. Harness: the package's Go tests (`policyunit_test.go`) with a kept fixture
pair, `tests/fixtures/ansible-policy-unit-by-side-effect/flagged.yml` (lines ending
`# EXPECT-FINDING`) and `clean.yml`. Listing: `qa-ansible --help`, built from the package's one
catalogue. Identifier resolution: every finding prints
`Why and how to fix: CLAUDE/QA.md#policy-unit-by-side-effect`. Entry point:
`./scripts/qa-changed.bash` and `qa-all.bash`, which run `scripts/qa-ansible.bash`. No DBF
manifest entry is declared. Calibration assumed, as for the gate's other rules: what git would
publish under `playbooks/` and `tasks/`. The toolchain guides cover no Ansible host, so the
contract was filled from the project's own gate.

## Defect and class

Originating instance: `playbooks/imports/play-vpn.yml` installed `firewalld` and
`python3-firewall` to record one permanent openvpn rule offline. Fedora's preset enables
firewalld at install, so a host that had no firewall booted into firewalld's default zone with
its inbound ports filtered.

Class: a package install that brings a unit Fedora's vendor preset enables at boot, a unit that
changes the host's network exposure or imposes a host-wide access, login, audit or power policy,
in a file that never sets that unit's enabled or masked state.

Hazard: the host's access or security policy changes at the next boot without its owner having
chosen it.

The issue words the class more widely ("a security-policy service (firewall, sudo rule, sshd
change, auto-update, power policy) as a side effect of an unrelated feature"). The search's
technique 2 read every task that writes a sudoers, sshd, logind, sysctl or polkit file or enables
a unit: each is a decision written as a task of the play that owns the feature, so none carries
the hazard, which needs nobody to have decided. The side effect that no task states is the
install, and the class is drawn there.

## Rule

`policy-unit-by-side-effect`, in `src-go/qa/ansible/policyunit.go`, wired into the play-UX scan
and the catalogue, and documented in `CLAUDE/QA.md` § policy-unit-by-side-effect and the
`qa-ansible.bash` row of its gate table. Message: `installs <package>, which brings the unit <unit> that Fedora's preset enables at boot, and nothing in this file sets that unit's enabled state, so the host's policy changes at the next boot without anyone deciding it; install it only in the play that owns that policy and sets the unit's enabled state, or act only where it is already installed`.

It reports a `dnf`, `dnf5`, `package` or `yum` task (in any state but `absent`/`removed`) that
names a package of `policyUnitPackages` in a file with no `systemd`, `systemd_service` or
`service` task setting that unit's `enabled` or `masked`. A literal name, a list, a
comma-separated name and the loop item of a literal loop are judged. The packages are each
hazard unit's own package and every Fedora 44 package that requires it: sshd (openssh-server,
cephadm), avahi-daemon (avahi and the eleven packages that require it, nss-mdns among them),
pluto (libreswan), firewalld, sssd, auditd (audit, lynis), power-profiles-daemon, tuned (tuned
and its seventeen dependents) and tuned-ppd.

Next wider rule considered: **any package whose install pulls a hazard unit in, through any
depth of dependency, resolved by the package manager's own solver** (and with it, names held in
variables resolved from the play's vars). Not built: QA runs where no Fedora package solver or
repository metadata is available, and the search found no instance of a deeper pull or a
variable-held name. That is referred to the owner below.

## Proof

- Red 1, `6f427f23b` (rule, tests, fixtures and docs; play-vpn unfixed): `./scripts/qa-ansible.bash`
  exit 1, one finding, `playbooks/imports/play-vpn.yml:17`.
- Green 1, `eafa87955` (play-vpn fixed): exit 0, "no violation of the 33 checks".
- Red 2, `89fe3ba04` (the rule widened after the search, scope decision below): exit 1, one
  finding, `playbooks/imports/optional/common/play-network-tools.yml:39`.
- Green 2, `153f6e967` (play-network-tools fixed): exit 0, "no violation of the 33 checks". The
  rule's ID is in that pass line, so the rule loaded in that run.
- The fixture test holds every `# EXPECT-FINDING` line of `flagged.yml` (seven) reported and
  nothing else, and `clean.yml` silent. Unit tests pin the message, one finding per task, an
  unparsable file skipped, and `enabled`/`masked` as the deciding keys.

## Independent search

`CLAUDE/DBF/2026-12-16-policy-unit-by-side-effect-search.md`, made before the rule existed.
There were three techniques: the policy services by name; every task that changes policy by its
effect; and Fedora 44's preset with the reverse dependencies of each hazard package. Technique 3
found an instance the first two missed (`play-network-tools.yml`, through avahi-tools and
nss-mdns), so a further pass was owed. That pass judged the preset's whole enable list and re-ran
the reverse dependencies for what it added, and found nothing new. What each technique could
check that the others could not is in that file. Instances: 2.

## Scope decision

Class sentence, unchanged: a package install that brings a unit Fedora's vendor preset enables
at boot, a unit that changes the host's network exposure or imposes a host-wide access, login,
audit or power policy, in a file that never sets that unit's enabled or masked state.

| Part                                                       | Detected | How shown                                                                                                                                 |
| ---------------------------------------------------------- | -------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| a package install (dnf, dnf5, package, yum; not a removal) | yes      | fixture: `ansible.builtin.dnf`, `ansible.builtin.package`, short `dnf`; clean: `state: absent`                                            |
| that brings a hazard unit: the unit's own package          | yes      | fixture: firewalld, openssh-server, audit, tuned, tuned-ppd, power-profiles-daemon                                                        |
| the same: a package that requires it                       | yes      | widened in `89fe3ba04`; fixture: avahi-tools and nss-mdns                                                                                 |
| the same: through a deeper chain, or a name in a variable  | no       | in-class miss, below                                                                                                                      |
| a name in a list, a scalar, a loop item                    | yes      | fixture                                                                                                                                   |
| in a file that never sets the unit's enabled or masked     | yes      | fixture: another unit's enabled does not count, `state: started` alone does not; clean: enabled, `.service` suffix, enabled false, masked |

Findings of the search, each marked:

- `play-vpn.yml`, firewalld: **caught by the rule** (red 1).
- `play-network-tools.yml`, avahi-tools and nss-mdns: **inside the class and missed by the first
  rule.** Widened in `89fe3ba04`, red 2. Clause 3.1: "If an independent search finds [Instances]
  the [Rule] missed, the [Class] was drawn too narrowly and the [Rule] MUST be widened until it
  catches them."
- `play-lxc-install-config.yml`, firewalld installed then enabled and started: **outside the
  class.** The sentence: the play sets firewalld's boot state in a task of its own, with an SSH
  lockout guard, so its owner decided the policy and the hazard cannot arise. Confirmed by reading
  its tasks (lines 105-207 at `bce409f`) and by the rule staying silent on it in both green runs.
- `play-claude-yolo.yml`, nftables: **outside the class.** The sentence: the preset does not
  enable nftables.service, so installing the package starts nothing at boot. Confirmed against
  Fedora 44's `90-default.preset`.
- `optional/archived/play-tlp-battery-optimisation.yml`, tlp: **outside the class.** The
  sentence: tlp is not preset-enabled; the play enables tlp and masks power-profiles-daemon in
  tasks of its own, so the power policy is its stated purpose. Confirmed by reading the play.
- `play-basic-configs.yml`, abrt: **outside the class.** The sentence: abrtd keeps crash reports
  on the host and sends nothing unless auto-reporting is turned on, which that play sets in a
  task of its own, so no one's access to the host changes. Confirmed by reading lines 866-952.
- The unit-ordering, rule-removal, refusal and probe hits of technique 1, and every task of
  technique 2: **outside the class.** The sentence: each installs nothing, or writes its policy
  as a task of the play that owns the feature, so a decision exists and the hazard cannot arise.
  Confirmed by reading each in its play (the search file's tables).
- The preset's other enabled units (chronyd, loopback `cups.socket`, the libvirt sockets,
  `dnf-makecache.timer`, logging, storage, hardware and cloud agents): **outside the class.** The
  sentence: none listens beyond the host or sets a host-wide policy, so its start changes no
  one's access to the host. Confirmed by reading the whole enable list.

Clause 3.3 Part B: "If the excluded code **does not carry the [Hazard]**, the exclusion is
precision and is required by clause 3.1's upper bound."

In-class part the rule does not check: **a hazard unit pulled in through a chain of more than
one dependency, or named through a variable.** The search found no instance of either
(technique 3's reverse dependencies, checked against every package name the plays give; no
package variable or `command:` dnf call names a hazard package). Resolving either needs a
package solver or a play-variable evaluator in the gate. The wider rule is named under Rule and
referred below. No instance is left unfixed by it.

## Sweep and count

`./scripts/qa-ansible.bash` over what git publishes under `playbooks/` and `tasks/` (and the
other trees the gate reads): 1 finding at red 1, 1 at red 2 (the widened rule over the tree with
play-vpn fixed), 2 in all. The gate judges every file of its scope or fails (exit 2): a file it
cannot parse is reported, never skipped silently.

## Fixes

Both instances were examined individually; no pattern fix was applied.

- `play-vpn.yml` (`eafa87955`): the play no longer installs firewalld or python3-firewall. It
  stats `/usr/sbin/firewalld` and records the openvpn rule only where firewalld is installed: a
  host without it filters nothing, so it needs no rule. This is a genuine branch, like the sshd
  stat of `play-lxc-install-config.yml`, not a skip-and-warn. firewalld requires
  python3-firewall, so the module's bindings are present wherever the rule is written.
  `docs/playbooks.md` updated.
- `play-network-tools.yml` (`153f6e967`): here the daemon is the feature, since `avahi-browse`
  and `.local` resolution work only through avahi-daemon. So the play now enables and starts it
  in a task of its own, with the reason beside it, and `docs/playbooks.md` says the host answers
  mDNS once this optional play has run.

Fixed: 2. Remaining: 0.

## Decisions referred to the owner

- **The next wider rule, a hazard unit pulled in through any depth of dependency or named through
  a variable, is not built.** Section 4: "Leaving unbuilt the next wider [Rule] that clause 3.1
  required the [Practitioner] to name, where it was rejected because no [Instance] of it exists
  today rather than because the [Hazard] cannot arise there." Fixed: 2 of 2 known instances;
  remaining: 0. What stops it: the gate runs where no Fedora package solver or repository metadata
  is available, and play variables are not evaluated. What to try next: a periodic job on a Fedora
  host that resolves every play's package set with `dnf repoquery --requires --resolve --recursive`
  and checks the result against the hazard units, or a generated, committed table of that
  resolution, refreshed with each Fedora release.
- **Hosts that already ran the old play-vpn keep firewalld.** This is not a code instance, so it
  is not a section 4 referral. Taking firewalld off such hosts, or keeping it, is the owner's
  choice of host policy, and this change does neither.

## Permanence

The rule is in the gate's catalogue (listed by `qa-ansible --help`), so `qa-ansible.bash` runs it
in `qa-changed.bash`, `qa-all.bash` and CI's QA job. It blocks: any finding is exit 1. CI was read,
not edited: `.github/workflows/qa.yml` runs `qa-changed.bash` in diff mode, and that runs
`qa-ansible.bash` for a change under `playbooks/`, `tasks/` or `src-go/qa/`.

## Toolchain and detector gaps

The gate has no package solver: a pull deeper than one dependency is not resolved (referred
above). `policyUnitPackages` is a snapshot of Fedora 44's preset and reverse dependencies, and
needs refreshing with each Fedora release.

Found while wiring the fixtures: thirteen of the `qa-ansible` fixture directories had no routing
row in `scripts/qa-routing.tsv`, this rule's included, so a fixture-only change skips the Go tests
that read it in diff-mode QA. This rule's row is added; the other twelve are issue #670.

## The original defect

Fixed in `eafa87955`; the rule's red run on `6f427f23b` is its reproducing test, kept as the
fixture case "The originating instance, firewalld beside the feature packages".

## Conformance review

Pending.
