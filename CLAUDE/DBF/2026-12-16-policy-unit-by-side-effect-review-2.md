# Conformance review, round 2: policy-unit-by-side-effect (issue 641)

Reviewer: independent conformance review against SPEC.md 1.1.0, sections 3, 4, 7 and 8.
Work: branch fix-641-firewall, base bce409f93, through 306d66400 (the record commit, the tip).
Line numbers are at the tip unless stated otherwise. Fedora data was read from Fedora 44's
`90-default.preset` (fedora-release, f44) and mdapi f44.

## Reproduction (section 7)

Each commit was checked out in a detached worktree of the reviewer's own and run through
`./scripts/qa-ansible.bash`. Both worktrees were removed afterwards with `git worktree remove`.

| Commit    | Expected        | Observed                                                                                                                                                                                                    |
| --------- | --------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 163a09708 | red, 9 findings | exit 1, 9 play-ux findings, all `policy-unit-by-side-effect`: play-docker.yml:104,175,182; play-hd-audio.yml:340; play-network-tools.yml:39,55; play-vm-test-lab.yml:97; play-lxc-install-config.yml:50,106 |
| 32ff8bcc3 | green           | exit 0, "no violation of the 33 checks (... policy-unit-by-side-effect)", so the rule was loaded                                                                                                            |

Every finding prints `Why and how to fix: CLAUDE/QA.md#policy-unit-by-side-effect`, and the
anchor resolves (CLAUDE/QA.md:3231). At the tip, `cd src-go/qa && go test -count=1 ./ansible/`
passes. All eleven PolicyUnit tests pass: the fixture pair, the messages, a handler, start
against stop, the table's parse.

The originating symptom (a host with no firewall boots into firewalld) needs a provisioned host
and a reboot, so it cannot be rerun through the entry point. Read statically, no play imported
by `playbook-main.yml` now installs, starts or enables firewalld. play-lxc-install-config.yml
(main :32) and play-vpn.yml (main :46) only probe for it, and play-teamchat.yml refuses a host
without it. So the round-1 main-path symptom is gone in the code.

## Round-1 findings

| #   | Kind   | Resolved?                                                                                                                                                                                                                                                                                                                                                                                                                             |
| --- | ------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1   | work   | **Yes.** play-lxc-install-config.yml no longer installs, enables or starts firewalld (:101-141). Red 3 caught it (:50, :106) and green 3 fixed it.                                                                                                                                                                                                                                                                                    |
| 2   | report | **Yes.** Report "Defect and class" names the second instance, and the rule judges starts and enables.                                                                                                                                                                                                                                                                                                                                 |
| 3   | work   | **Partly.** thermald, intel_lpmd, pmcd, cloud-init, the guest agents, dnssec-triggerd, docker and bluetooth are now in policyunits.tsv. Several preset units are still neither in the table nor excluded with a sentence (finding 2).                                                                                                                                                                                                 |
| 4   | work   | **Yes.** The lab no longer installs libvirt-daemon-config-network and excludes it from the transaction (play-vm-test-lab.yml:96-104). mdapi f44 confirms the package is only a weak dependency here: libguestfs *recommends* it, and libvirt-daemon-kvm requires only libvirt-daemon-driver-network. vmtest uses `qemu:///session` with passt (src-go/internal/vmtest/guest.go:20, build.go:360), so nothing used the system network. |
| 5   | work   | **Yes.** QA.md:3302-3308 now says to branch on a probe with no message, or fail.                                                                                                                                                                                                                                                                                                                                                      |
| 6   | report | **Yes.** search.md:4-8 states the actual order.                                                                                                                                                                                                                                                                                                                                                                                       |
| 7   | report | **Yes.** Report "The original defect" says no Runner check pins the behaviour, why not, and which VM-lab scenario would pin it.                                                                                                                                                                                                                                                                                                       |
| 8   | work   | **Partly.** QA.md:3266-3300 now lists the exclusions and the limits. It is still incomplete (findings 2 and 3).                                                                                                                                                                                                                                                                                                                       |

## Check of the six fixes (Ansible correctness, hazard removed, load-bearing removals)

- **play-vpn.yml** (:32-50): stat probe on `/usr/sbin/firewalld`, then an offline permanent
  rule. firewalld requires python3-firewall, so the module's bindings are present wherever the
  task runs. The fix is correct and removes the hazard.

- **play-lxc-install-config.yml** (:101-141): the stat probe, then `systemctl is-active` with
  `failed_when: rc not in [0, 3]`. This is the project's probe-then-fail pattern: rc 3 covers
  every not-active state, and any other rc stops the play. Then two binds:

  - the permanent bind, `offline: true`, gated on the binary;
  - the runtime bind, `immediate: true`, gated on rc 0.

  Both are valid `ansible.posix.firewalld` uses. Nothing is started, so the hazard is gone.
  lxcbr0 is NM-unmanaged (:93-99), so the interface bind holds.

  Removing the readiness wait and the two SSH guards is sound: they existed only to make the
  play's own first start of firewalld safe, and that start no longer happens.

  `helpers/sshd_ports` has no remaining caller in code. `git grep sshd_ports` finds only plan
  and research text, and one active plan still describes the deleted guards (finding 5).

- **play-network-tools.yml**: avahi-tools and nss-mdns are dropped. `lan-scan` already guards
  `avahi-resolve-address` with `command -v` (files/home/.local/bin/lan-scan:54). The play's own
  closing message is now stale (finding 4).

  Observation, not counted as a finding: this removes mDNS browsing and `.local` resolution, a
  user-visible capability of a discovery play. It was a fix choice within the practitioner's
  authority. The alternative was to make the play own avahi-daemon by declaration.

- **play-hd-audio.yml** (:338-345): `systemctl try-restart bluetooth.service` leaves a stopped
  unit stopped, with `changed_when: true` in a handler. This is correct.

- **play-vm-test-lab.yml** (:96-121): `ansible.builtin.dnf` `exclude:` is valid (dnf and dnf5
  backends).

  Observation, not counted as a finding: the exclusion applies to this transaction only. Any
  other later transaction that installs libguestfs or something else that recommends the package
  is not covered by it. A host-wide `excludepkgs` would be a host policy, which this play rightly
  does not set.

- **play-docker.yml** (:14-16): it declares `policy_units: [docker]`, and running the rootful
  daemon is its purpose. The sentence holds.

## Findings

1. **About the work.** Ownership by declaration is a self-asserted opt-out with no owner gate,
   so it is a suppression channel.

   - The rule stops reporting a unit in any play whose `vars.policy_units` names it
     (src-go/qa/ansible/policyunit.go:125-134, :170, :183). The only extra condition is that some
     unit task of the play sets `enabled` or `masked` (:151-153).

   - A play whose purpose is *not* the policy can still add that declaration and silence the
     rule. This is the round-1 sentence ("a task of the play sets the boot state, so its owner
     decided"), which round 1 rejected. It is now reachable as a per-play marker.
     play-lxc-install-config.yml as it stood at the base would have passed with one added line.

   - The finding message (policyunit.go:36-38) and the fix docs (QA.md:3305-3307) both direct the
     reader to declare the unit, and nothing says that a new declaration is a decision someone
     other than the agent must make.

   - The declarations are not enumerable alongside the project's recorded decisions (SPEC 3.3
     Part B, 8.7). SPEC section 4: "Nothing an [Agent] concludes on its own creates one
     [an Exception]."

   - The detector is sound as a *proxy* only if the declaration is an owner-recorded decision.
     Two ways to make it one:

     - keep the owning plays in a central, owner-reviewed table that the rule reads, with a
       listing; or
     - state in the rule's docs and message that adding a declaration is the owner's decision,
       and list the declarations.

     The one declaration made here (play-docker) is sound on its own.

2. **About the work.** Preset units are still neither in the table nor excluded with a sentence.

   - search.md:121-122 says every `enable` line of `90-default.preset` was judged again. QA.md
     says "the base system's own" and lists named groups (:3271-3290).
   - These enabled units are absent from both policyunits.tsv and QA.md § policy-unit-by-side-effect.
     Preset line numbers:
     - `audit-rules.service` (:44)
     - `drbdlinksclean.service` (:304)
     - `x2gocleansessions.service` (:210)
     - `dbxtool.service` (:219)
     - `plasma-setup.service` (:259)
     - `timedatex.service` (:262)
     - `selinux-autorelabel-mark.service` (:354)
     - `cpi.service` and `device_cio_free.service` (:357, :360)
     - `flatpak-add-fedora-repos.service` (:376)
     - `kata-osbuilder-generate.service` (:383)
     - `uresourced.service` (:423)
     - `clevis-luks-askpass.path` (:436)
     - `nfs-client.target` (:454)
     - `kernel-bootcfg-boot-successful.service` (:465)
     - `gpio-manager.service` (:478)
   - At least three plausibly carry the hazard as the class defines it:
     - audit-rules loads the audit policy. Its package `audit` is in the table, but a systemd task
       enabling `audit-rules` is not judged.
     - dbxtool writes the UEFI revocation list, a host-wide boot-security policy.
     - plasma-setup creates an account at first boot, which is host access policy.
   - My grep of playbooks/ and tasks/ for their packages found no install today, so no unfixed
     instance results. But each omission is a narrowing with no sentence. Under SPEC 3.3 Part B
     each needs a sentence confirmed by search, or the unit goes into the table. Doubt goes to
     the owner.

3. **About the work.** Some install paths the rule cannot read are neither detected nor named in
   "What it cannot see" (QA.md:3293-3300), and the search did not cover them.

   - **A package installed through `command:`/`shell:` dnf.** QA.md names only `systemctl`
     through `command:`/`shell:`. `packageModules` (playux.go:752) reads module arguments only.
     The search says no such install exists (search.md:106-107), but the limit is not recorded
     with the rule.
   - **A comps group installed by `@name`.** The rule reads the group name as a package and
     never resolves it. Three such installs exist, and their contents were not checked against
     the table:
     - play-lxde-install.yml:35 (`@lxde-desktop`);
     - play-rpm-fusion.yml:42 (`@multimedia`), in the main playbook;
     - play-virtualbox-windows.yml:32 (`@development-tools`).
   - **Installers the repository ships outside Ansible.** files/usr/local/sbin/agent-bus-install:35-36
     dnf-installs `firewalld`, then requires it running (:768). No play deploys it any longer
     (`git grep` finds only play-agent-bus-v1-removal.yml), but it is tracked and exercised by
     scripts/test-agent-bus-install.bash:461. Techniques 1 and 5 were scoped to playbooks/ and
     tasks/ (search.md:18, :133), so this instance was never judged.
   - Each of these is either a limit to name in QA.md and refer to the owner, or an instance to
     judge. As written they are silent narrowings.

4. **About the work.** play-network-tools.yml:158-159 still tells the user "Other tools
   installed: nmap, arp-scan, avahi-browse, dig, nslookup". avahi-browse is no longer installed
   (green 3 removed avahi-tools at :39-49), so the play's own output is now wrong.

5. **About the work.** Plan 00135, which is In Progress
   (CLAUDE/Plan/00135-ccy-sessions-survive-a-reboot/PLAN.md:388-412), still describes the stock
   `ssh` enable and the `helpers/sshd_ports` port discovery in play-lxc-install-config.yml as
   present and deliberate. Green 3 deleted both. The work changed code an active plan relies on
   and left the plan's text unchanged (Plan Commit Rule).

6. **About the report.** Report "Decisions referred", last bullet, says hosts keep state left by
   the old plays. It names firewalld (play-vpn, play-lxc-install-config) and
   libvirt-daemon-config-network (the lab). It omits avahi: every host that ran
   play-network-tools before this work has avahi installed and avahi-daemon enabled by the
   preset. That host state is the same kind of owner choice and should be named with the others.

## Summary

| Kind             | Count | Findings      |
| ---------------- | ----- | ------------- |
| About the work   | 5     | 1, 2, 3, 4, 5 |
| About the report | 1     | 6             |

The red 3 and green 3 runs reproduce exactly as claimed, the Go tests pass, and the six fixes
are correct Ansible that remove the hazard. The main-path symptom is gone. Round-1 findings 1,
2, 4, 5, 6 and 7 are resolved; 3 and 8 are only partly resolved.

The conformance does not yet hold, because of three gaps:

- The ownership declaration lets any play silence the rule with no owner gate or listing
  (finding 1).
- Several preset units still have neither a table row nor an exclusion sentence (finding 2).
- Three install paths are silent narrowings, with one tracked installer of firewalld never
  judged (finding 3).

Verdict: DOES NOT CONFORM
