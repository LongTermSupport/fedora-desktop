# Conformance review, round 3: policy-unit-by-side-effect (issue 641)

Reviewer: independent conformance review against SPEC.md 1.1.0, sections 3, 4, 7 and 8.
Work: branch fix-641-firewall, base bce409f93, this round e796c63d2 (red 4), 4cc8d88ec (green 4)
and 867faa085 (the record, the tip). Line numbers are at the tip unless stated otherwise.
Fedora data read for this review: `comps-f44.xml.in` (fedora-comps, main), `90-default.preset`
and `80-workstation.preset` (fedora-release, f44), mdapi f44, and ansible-core's
`lib/ansible/modules/systemd_service.py` (devel).

## Reproduction (section 7)

Each commit was checked out in a detached worktree of the reviewer's own and run through
`./scripts/qa-ansible.bash`; both worktrees were removed afterwards with `git worktree remove`.

| Commit    | Expected                                 | Observed                                                                                                                                                                                                      |
| --------- | ---------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| e796c63d2 | red, 1 finding, play-lxde-install.yml:37 | exit 1, 1 play-ux finding, `policy-unit-by-side-effect`, at **play-lxde-install.yml:34** (the `ansible.builtin.dnf:` key of the `@lxde-desktop` task): "installs firewall-config, which brings ... firewalld" |
| 4cc8d88ec | green                                    | exit 0, "no violation of the 33 checks (... policy-unit-by-side-effect)", so the rule was loaded                                                                                                              |

At the tip, `cd src-go/qa && go test -count=1 ./ansible/` passes. `scripts/test-agent-bus-install.bash`
at the tip: passed 313, failed 0, including "missing packages are installed with dnf" and "but
never firewalld, a host policy".

The originating symptom (a host with no firewall boots into firewalld) needs a provisioned host
and a reboot; it cannot be rerun through the entry point, so the verdict rests on the red and
green runs and static reading.

## Round-2 findings

| #   | Kind   | Resolved?                                                                                                                                                                                                                                                                                                                                                                                                                               |
| --- | ------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | work   | **Partly.** The self-asserted `vars.policy_units` is gone (policyunit.go:21-24, play-docker.yml:11-13) and ownership is one central table, parse-checked against the units (policyunit.go:103-121) and tested to name real files that are clean under it (policyunit_test.go:83). The one row it holds was made by the agent and is active before the owner confirmed it (finding 3).                                                   |
| 2   | work   | **Yes.** audit-rules, plasma-setup and uresourced are rows (policyunits.tsv:15,17,151,183); the other thirteen have sentences (QA.md:3299-3311). A script over every `enable` line of Fedora 44's preset found no unit with neither a row nor a sentence beyond units QA.md covers by group (the libvirt driver sockets, crond, atd, abrt) and units Fedora 44 does not package (xinetd, dmraid, mlocate; search.md:82 records xinetd). |
| 3   | work   | **Mostly.** Groups are resolved and policygroups.tsv matches Fedora 44's comps exactly (below); the command/shell path and outside installers are named as limits (QA.md:3328-3332); agent-bus-install is fixed. The outside-installer judgement is still incomplete (finding 4), and a start path through a unit's dependencies is neither detected nor named (finding 1).                                                             |
| 4   | work   | **Yes.** play-network-tools.yml:159 no longer lists avahi-browse.                                                                                                                                                                                                                                                                                                                                                                       |
| 5   | work   | **Partly.** PLAN.md:391-397 is rewritten, but :398-406 still describes the deleted discovery in the present tense (finding 5).                                                                                                                                                                                                                                                                                                          |
| 6   | report | **Yes.** Report "Decisions referred", last bullet (:277-283), names avahi.                                                                                                                                                                                                                                                                                                                                                              |

## Checks of this round's work

- **The owner's table as a gate.** Sound in shape: one table, the listing of every exception
  (SPEC 3.3 Part B, 8.7), named by the finding's message, by `qa-ansible --help`'s catalogue line
  (catalogue.go:71-72) and by QA.md:3249-3253, which says a row is the owner's decision. A row
  must name a policy unit and a file that exists, and the owning file must set the unit's boot
  state. Nothing mechanical stops an agent adding a row; that is a review matter, and the table
  being one small file makes a new row visible in any diff. Acceptable. The handling of its first
  row is not (finding 3).
- **policygroups.tsv against Fedora 44's comps.** Recomputed from `comps-f44.xml.in`: every group's
  mandatory and default `packagereq` in policyunits.tsv, and every environment's `grouplist` group
  that has rows. Result: 0 rows missing, 0 extra. No conditional member is a policy package; three
  optional ones are, rightly left out. `@lxde-desktop` has one policy member, firewall-config
  (mandatory); `@multimedia` and `@development-tools` have none, as the report says.
- **Group expansion less `exclude`** (policyunit.go:293-352): recursive through environments with
  a `seen` guard, `exclude` read as list or comma words and applied at every depth. Correct. The
  test (policyunit_test.go:97) covers a group, an environment and an exclude.
- **The green-4 fixes.** play-lxde-install.yml:37-41 excludes firewall-config; mdapi f44 confirms
  firewall-config Requires firewalld, and the requirers of firewalld in Fedora 44 are
  firewall-applet, firewall-config, manafirewall and plasma-firewall-firewalld, none other in the
  group. Whether dnf5 accepts a group install with a mandatory member excluded is untested (the
  report says so); either way no firewall is turned on, so the hazard is gone.
  agent-bus-install:35-42 drops firewalld, `team` still refuses a host without it (:302), and the
  suite pins both. Correct.
- **The new exclusion sentences** (QA.md:3299-3311): checked against the preset and mdapi f44.
  dbxtool and timedatex are indeed not packaged. Observation: kernel-bootcfg-boot-successful is
  said to be "judged by the unit's purpose alone", but its package, uki-direct, is in Fedora 44
  (mdapi answers for it), so it could have been checked; the sentence itself holds.

## Findings

1. **About the work.** A play starts sshd at every boot through a unit dependency, and the rule
   cannot see it.

   - play-prevent-ssh-suspend.yml:37-50 writes `ssh-suspend-guard.service` with
     `Wants=sshd.service` (:41), then enables and starts it (:53-57). A `Wants=` pulls sshd in
     whenever the guard starts, whatever sshd's own boot state (only a mask stops it). So a host
     whose owner turned sshd off gets it running again at every boot.
   - The play's purpose is keeping a host awake during SSH sessions, not SSH access. It is
     imported by playbook-main.yml:8, so this is on every host.
   - sshd is a policy unit of the table. The play names it only inside a `content:` block, which
     the rule does not read; search.md:36 judged the play "installs nothing" and was not re-judged
     when red 3 widened the class to starts.
   - SPEC 3.1: an independent search found an Instance the Rule missed, so the Rule MUST be widened
     (a unit a file enables or starts that `Wants=`/`Requires=`/`BindsTo=` a policy unit), or
     leaving it narrower goes to the owner (section 4). Either way the instance is fixed: `After=`
     alone gives the ordering the guard needs; with sshd off there is no session to guard.
   - A second site of the same mechanism to judge: files/etc/systemd/system/lxc-docker-user-iptables-reconcile.service:4-6
     (`Requires=` and `PartOf=docker.service`, `WantedBy=multi-user.target`), enabled and started
     by play-lxc-install-config.yml:458-466, a file not recorded as owning docker. Today it is
     gated on the docker binary and play-docker enables docker.service itself
     (play-docker.yml:180-185), so it matches the owner's chosen state, but it starts docker at
     boot even after docker is disabled. It needs a sentence or a row.
   - QA.md "What it cannot see" (:3321-3332) does not name this path.

2. **About the work.** Other spellings of "start" and of the name are silent misses.

   - `state: reloaded` starts a stopped unit: ansible's systemd module maps any state other than
     started or stopped to `start` when the unit is not running (systemd_service.py:563-567).
     `startingStates` holds only started and restarted (policyunit.go:76), and QA.md:3258-3260
     says "starts, restarts or enables". A `reloaded` handler on firewalld would start it
     unreported.
   - The unit is read from `name` only (policyunit.go:270); the systemd module also takes `unit`
     and `service`. The package list is read from `name` only (:296); `dnf` and `yum` also take
     `pkg`.
   - A templated `enabled` counts as enabling, but a templated `state` is not counted as
     starting.
   - None has an instance today (the three `state: reloaded` tasks are on systemd-resolved and
     NetworkManager; no package or unit task uses the aliases). SPEC 3.1 names writing the idiom
     the other ways it is spelt as a search technique. Each is either a widening, or a limit in
     QA.md referred to the owner; as written, each is an undocumented narrowing.

3. **About the work.** play-docker's row in policyowners.tsv is an agent-made Exception, and it
   is active before the owner confirmed it.

   - policyowners.tsv:6-7 says "Adding a row is the owner's decision, never an agent's". Its one
     row (:8) was added by the agent in red 4. It cites CLAUDE/ContainerEngines.md:14,62 ("Docker
     is installed as rootful ... a deliberate choice", naming the play). That record is real and
     is evidence the owner chose rootful Docker.
   - The report refers the row to the owner for confirmation (:272-276). That is doubt, and SPEC
     3.3 Part B and section 4 send doubt to the owner: "Nothing an [Agent] concludes on its own
     creates one [an Exception]."
   - Section 4, "What to do whilst waiting", allows the Rule to merge at full width with the case
     recorded as a known Instance awaiting the Owner. A row that silences play-docker's three
     findings is not full width.
   - Correct handling, either: the owner confirms, and the row records that confirmation (not
     only the agent's reading of ContainerEngines.md) before the rule merges; or the row is
     withheld and play-docker's three findings stand as known instances awaiting the owner, with
     the rule unmerged or not yet blocking. Under the first, nothing in the code changes.

4. **About the work.** The judgement of installers outside Ansible covered package installs
   only.

   - QA.md:3317 says the kickstart "install[s] no package of the tables". But
     fedora-install/ks.cfg:448 is `firewall --enabled --service=ssh`, which enables firewalld and
     opens ssh in its default zone on every host this installer makes. The report (:179-184)
     judges only the kickstart's `%post` dnf.
   - That is most likely outside the class, because the installer of the host is where its
     firewall policy belongs. But it is a policy unit enabled by a file outside Ansible, and it
     needs its sentence, confirmed against the file, beside the others. It also bears on the
     issue: hosts made by this kickstart have firewalld by the owner's installer, not by any
     play.
   - The same sweep of `systemctl enable|start` outside Ansible found only lab or container
     sites: fedora-install/ks-vm-desktop.cfg:93 (VM lab only), CLAUDE/Plan/00246-.../x30-guest.bash:93-95
     (a lab guest), files/var/local/docker-in-lxc:488 (inside the container), and
     agent-bus-install's own homeserver units. These are consistent with QA.md and the report.

5. **About the work.** Plan 00135 is still partly stale.

   - CLAUDE/Plan/00135-ccy-sessions-survive-a-reboot/PLAN.md:398 still opens "A second site
     strengthens the case for that issue", where "that issue" no longer exists after the rewrite.
   - :401-405 says `play-lxc-install-config.yml` *discovers* the ports through
     `helpers/sshd_ports/cli.py`, in the present tense, and both were deleted in green 3.
   - :398 names `files/usr/local/bin/ssh-suspend-guard:36`, which is now `_fd-ssh-suspend-guard`
     (play-prevent-ssh-suspend.yml:17).
   - Round-2 finding 5 is only half done (Plan Commit Rule).

6. **About the work.** The class sentence differs between the rule and its docs.

   - policyunit.go:15 says "access, audit, boot, memory, power or update policy".
   - QA.md:3235-3236, policyunits.tsv:5-6 and the report's class (:33-36) leave out "boot".
   - One of them is wrong. The remediation docs are what an agent reads (SPEC 3.6, 8.4).

7. **About the report.** Report "Proof" (:112-115) gives red 4's finding as
   `play-lxde-install.yml:37`. The reproduction at e796c63d2 reports :34, the task's
   `ansible.builtin.dnf:` key. Line 37 is the next task (Install Dunst).

## Independent search (item 4)

Techniques used, none invoking the rule:

- every policy package and unit name of policyunits.tsv searched as a word through the tracked
  YAML under playbooks/, tasks/ and vars/ (92 hits, each read);
- every unit-file dependency (`Wants=`, `Requires=`, `BindsTo=`, `Requisite=`, `Upholds=`) on a
  policy unit in tracked files;
- every `dnf|yum install` and `systemctl enable|start|restart` in tracked non-doc files outside
  Ansible;
- every `state: reloaded` task, and the module aliases;
- comps and preset recomputed from Fedora's sources.

New: finding 1 (play-prevent-ssh-suspend, an instance; the docker reconcile unit, to judge) and
finding 4 (ks.cfg's firewall directive, to judge). Nothing else: the remaining hits are probes,
stops, masks, removals, names in messages, or sites already judged in the record.

## Summary

| Kind             | Count | Findings         |
| ---------------- | ----- | ---------------- |
| About the work   | 6     | 1, 2, 3, 4, 5, 6 |
| About the report | 1     | 7                |

Red 4 and green 4 reproduce, apart from the finding's line number. The Go tests and the
agent-bus-install suite pass. The comps table is exact for Fedora 44, the group expansion is
correct, and the green-4 fixes remove their hazard. Round-2 findings 2, 4 and 6 are resolved;
1, 3 and 5 only partly.

The conformance does not yet hold, because of three gaps:

- An in-class instance in the main playbook is missed by the rule and was not fixed: a unit that
  `Wants=sshd.service` is enabled by play-prevent-ssh-suspend (finding 1).
- Several common spellings of a start are undocumented narrowings (finding 2).
- The one exception row was made by the agent and is active before the owner decided it
  (finding 3).

Verdict: DOES NOT CONFORM
