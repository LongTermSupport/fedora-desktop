# Conformance review: policy-unit-by-side-effect (issue 641)

Round 1, kept as returned. One path to a session's scratch copy of the preset is replaced by
"Fedora 44's `90-default.preset`", the file it names; nothing else is changed.

Reviewer: independent conformance review against SPEC.md 1.1.0, sections 3, 4, 7 and 8.
Work: branch fix-641-firewall, base bce409f93, commits 6f427f23b, eafa87955, 89fe3ba04,
153f6e967, b48afa950. Line numbers are at b48afa950 unless stated otherwise.

## Reproduction (section 7)

Each commit was checked out in a detached read-only worktree and run through the project's
entry point, `./scripts/qa-ansible.bash`. The worktrees were removed afterwards.

| Commit    | Expected | Observed                                                                                                     |
| --------- | -------- | ------------------------------------------------------------------------------------------------------------ |
| 6f427f23b | red      | exit 1, one finding: `playbooks/imports/play-vpn.yml:17: policy-unit-by-side-effect: installs firewalld ...` |
| eafa87955 | green    | exit 0, "no violation of the 33 checks (... policy-unit-by-side-effect)"                                     |
| 89fe3ba04 | red      | exit 1, one finding: `playbooks/imports/optional/common/play-network-tools.yml:39 ... installs avahi-tools`  |
| 153f6e967 | green    | exit 0, rule ID in the pass line                                                                             |
| b48afa950 | green    | exit 0, rule ID in the pass line                                                                             |

`cd src-go/qa && go test -count=1 ./ansible/` passes at 6f427f23b and at b48afa950 (six
PolicyUnit tests at b48afa950). Every finding prints `Why and how to fix: CLAUDE/QA.md#policy-unit-by-side-effect`, and that anchor resolves (CLAUDE/QA.md:3231).

The originating symptom (a host with no firewall booting into firewalld) needs a real host
and a reboot, so it cannot be reproduced through the entry point. Reading the code shows the
symptom still occurs on the main path; see finding 1.

## Check by check

1. **Red proof as its own commit, then green.** This holds. Red 1 (6f427f23b) and red 2
   (89fe3ba04) are each a commit of their own, with the instance still present, and each is
   followed by its fix commit. All four runs reproduce as claimed.

2. **Rule against the search; exclusions.** The rule catches both instances the search found.
   The exclusions are not all sound: see findings 1, 3 and 4.

3. **Class width.** The class is narrower than its own hazard sentence. The search's own hazard
   set is not fully in the rule, and some preset units were excluded with a sentence that is
   wrong: see findings 3 and 4.

4. **Ansible correctness.** The fixes are correct in themselves, but play-vpn's fix has no
   effect on a `playbook-main.yml` run: see finding 1.

   - `stat: path: /usr/sbin/firewalld` resolves on Fedora 44 with the merged sbin. It is the
     same pattern as play-lxc-install-config.yml:166 (`/usr/sbin/sshd`).
   - firewalld requires python3-firewall, so `ansible.posix.firewalld` with `offline: true`
     (play-vpn.yml:46-51, gated `when: vpn_firewalld_binary.stat.exists`) has its bindings
     wherever it runs.
   - play-network-tools.yml:54-58 enables and starts avahi-daemon with `ansible.builtin.systemd`
     under `become: true`. That is correct and idempotent.
   - Observation, not counted as a finding: that play is `scope: general`
     (play-network-tools.yml:13), so a developer-audience server now answers mDNS by explicit
     decision. The owner may want a server guard there.

5. **Permanent and blocking.** This holds. The rule is in the catalogue
   (src-go/qa/ansible/catalogue.go:71) and wired into the play-UX scan (playux.go:884). It is
   documented at CLAUDE/QA.md:3231 and in the gate table row (QA.md:190), and routed at
   scripts/qa-routing.tsv:432. A finding gives exit 1. There is no suppression mechanism in the
   rule.

6. **Report record.** The clause quotes are verbatim against SPEC.md:

   - the 3.1 quote at report:107 matches SPEC 3.1 "If an independent search finds...";
   - the 3.3 Part B quote at report:132 matches the third bullet of Part B;
   - the section 4 referral at report:169 quotes the "Leaving unbuilt the next wider [Rule]"
     bullet verbatim.

   The next wider rule is named (report:59). The scope decision table (report:92-99) is
   complete for the install-shaped parts. Gaps are in findings 2, 6 and 7.

## Findings

1. **About the work.** A known in-class instance is left unfixed and excluded on a disputed
   sentence, and it was not referred to the owner.

   - play-lxc-install-config.yml:59-60 installs firewalld, and :105-109 enables and starts it on
     every profile. The task's own comment says it does so "for the `immediate: true` half of
     the bind below" (:103-104).
   - Issue 641's comment names this as "a second instance of the same class" ("an LXC zone
     binding is turning on a host firewall as a side effect"). It asks that "the detector for
     this class should cover `state: started` on firewalld as well as installing it".
   - The work excludes it as outside the class. The sentence (report:110-113; search.md:28) is
     that a task in the play sets the boot state, "so its owner decided the policy". The
     reporter disputes exactly that, so the sentence cannot be confirmed. Under SPEC 3.3 Part B
     ("Doubt is [Suppression]") and section 4 ("Accepting a known [Instance] as unfixed for any
     reason"), it belongs to the owner. The report does not refer it.
   - **Consequence:** playbook-main.yml imports play-lxc-install-config.yml at :32, before
     play-vpn.yml at :46. On any main run, firewalld is still installed, enabled and started
     before play-vpn runs. So the reported symptom persists on the main path, and eafa87955
     changes the outcome only for a standalone play-vpn run.
   - play-vpn.yml:41-43 now writes the LXC play's ownership of the firewall into a code comment
     ("Starting a firewall is play-lxc-install-config.yml's job").

2. **About the report.** The report never mentions the issue's second instance or its request to
   cover `state: started`/`enabled` on a policy unit outside the play whose purpose that policy
   is. The class is drawn at the install only (report:24-27), and the next wider rule it names
   (report:59) is the dependency-depth one. The wider rule the issue asked for, a policy unit
   started or enabled by a play whose purpose is something else, is neither built nor named
   with a rejection sentence. That is required by SPEC 3.1 lower bound and step 4.

3. **About the work.** In-class units are missing from the rule, and some narrowing sentences
   are wrong.

   - The search lists thermald and intel_lpmd in the hazard set (search.md:59-60). They are
     absent from `policyUnitPackages` (src-go/qa/ansible/policyunit.go:26-68) and from QA.md's
     unit list (QA.md:3237-3239). The only reason given is "no play installs either", which is
     a no-instance reason. Under section 4 that is the owner's decision, and it is recorded
     nowhere.
   - The exclusion sentence for "the preset's other enabled units" (report:127-131; QA.md:3255-3258
     in part) is that "none listens beyond the host or sets a host-wide policy". That is false
     for several units in Fedora 44's `90-default.preset`:
     - `pmcd.service` (:317): PCP's pmcd accepts remote clients on TCP 44321 by default.
     - `cloud-init-*.service` (:458-461), `google-guest-agent.service` (:405) and
       `waagent.service` (:411): these create accounts and install SSH keys, which is host
       access policy.
     - `dnssec-triggerd.service` (:197): host DNS policy.
     - `docker.socket` (:372): a root-equivalent API. It is owned today by
       play-docker.yml:173-176, but it is not in the rule.
     - `bluetooth.*` (:50): radio exposure, with no sentence at all.
   - My grep of playbooks/ and tasks/ found no current install of any of these, so no unfixed
     instance results. But a wrong sentence reverses the narrowing under 3.3 Part B. Either add
     the units and their packages to the map (cheap), or refer the gap to the owner.

4. **About the work.** One exclusion was asserted without searching the code it excludes.

   - "the libvirt sockets (local)" (search.md:62; report:127) was confirmed only by reading the
     preset.
   - playbooks/imports/optional/common/play-vm-test-lab.yml:96-101 installs `libvirt-daemon-kvm`
     and `libvirt-daemon-config-network`. These are system modular daemons: the preset enables
     `virtqemud.service` at boot (:73) and the virtnetworkd sockets (:105-107). They also bring
     the autostarting `default` NAT network, which adds a bridge, dnsmasq and firewall rules
     when virtnetworkd starts.
   - That play's header says "no root daemon" (play-vm-test-lab.yml:10-11), and it sets no
     enabled state for any of these units.
   - This play appears in neither search table. Whether it carries the hazard is uncertain. SPEC
     3.3 Part B requires the excluded code to be searched, and section 4 routes doubt to the
     owner.

5. **About the work.** The remediation docs teach a pattern the project prohibits. QA.md:3267-3268
   says "Act only where it is already installed: probe for it, and skip with a message". The
   project's Fail Fast rule (CLAUDE.md) forbids skip-and-warn. SPEC 3.6 requires the docs to
   give "the project's preferred approach". play-vpn's actual fix is a silent genuine branch,
   not skip-and-warn, so the docs and the fix also disagree. Reword the docs to "branch on a
   probe of the artefact (no message), or fail where the feature cannot work without it".

6. **About the report.** The search's timing claim is not supported by the history.

   - report:80 and search.md:3 say the search was "made before the rule was written or run".
   - The search file is first committed in b48afa950, after both red runs.
   - Red 1's rule (6f427f23b) has no avahi, pluto or sssd entries. search.md:99-100 says the
     saturation pass "added avahi-daemon, pluto and sssd to the hazard set".
   - 89fe3ba04's message says the search "found an instance the first rule missed".
   - So either technique 3 ran after the rule had been run against the codebase (SPEC 3.1 step
     2: "chosen and run **before**"), or the rule was built narrower than a finished search
     showed. The record should state the actual order.

7. **About the report.** The 3.1 behaviour item is missing. The defect was reported as a
   behaviour: a host that had no firewall boots into one. The record does not state whether a
   check a Runner executes pins that behaviour, or why not. SPEC 3.1: "A record missing any of
   the five has not finished this clause." report:200 calls the red run the "reproducing test",
   but that is the detector, not a Runner check.

8. **About the work.** Not every narrowing sentence is recorded with the rule.

   - The report's exclusions are partly absent from the rule's remediation docs (QA.md:3252-3264):
     the libvirt sockets, logging, storage, hardware and cloud agents, and the
     play-lxc-install-config ownership exclusion as an exclusion.
   - SPEC 3.3 Part B: "The sentence is recorded with the [Narrowing] as part of the [Rule]'s
     [Remediation docs]", and every narrowing must be enumerable.

## Summary

| Kind             | Count | Findings      |
| ---------------- | ----- | ------------- |
| About the work   | 5     | 1, 3, 4, 5, 8 |
| About the report | 3     | 2, 6, 7       |

The red and green runs reproduce, and the rule is permanent and blocking with a resolving
identifier. However, one instance the issue names is excluded on a disputed sentence without
an owner decision, and the main-path symptom persists. Some narrowing sentences are wrong or
unconfirmed, and the 3.1 record is incomplete.

Verdict: DOES NOT CONFORM
