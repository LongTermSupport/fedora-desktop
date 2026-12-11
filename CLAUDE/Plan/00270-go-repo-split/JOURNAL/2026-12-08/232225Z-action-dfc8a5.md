## 23:22 · action · — — Task 4.3: review fixes, no degrade

Task 4.3, review fixes on ci/p270-t43-ccy-pin (no degrade from the checkout build).

- ccc refused the release-built image: play-claude-code-consumer.yml read REQUIRED_CONTAINER_VERSION
  from the checkout's launcher (2.84.709) while the image came from the release's Dockerfile
  (2.84.708). Defence Before Fix: class "a play reads the checkout's ccy tree, which no host
  runs", rule `ccy-tree-from-checkout` in qa-ansible (src-go/qa/ansible/ccytree.go, fixtures
  tests/fixtures/ansible-ccy-tree-from-checkout/). Red on the repository: qa-ansible reported
  play-claude-code-consumer.yml:56 and :66, the only instances. The play now slurps the release
  tree's launcher; the gate is green.
- teamchat kit parity: the release image got only the teamchat v0.1.7 binary. The play now
  stages v0.1.7's plugin/ (plugin/teamchat and settings.json) into the context's
  optional/teamchat/, from the tag fetched by git and refused unless its tree is the pinned
  d228a419a4300be410f742072ac40e5d19a54100; the pin's ccy_teamchat_version is asserted equal to
  the release Dockerfile's ARG TEAMCHAT_VERSION. No ccy change needed.
- stale images: CCY_VERSION restarts at 0.1.1, so a 3.x label read as newer. container-images
  stale now counts a 3.x ccy-version as older than any installed version below 3
  (builtBefore). Red: TestAnImageTheCheckoutsCcyBuiltIsOlderThanAnyRelease and TestBuiltBefore
  failed against the numeric rule (3.124.712 kept); green after. No detector can express "a
  version scheme restarted", so this class is fixed conventionally.
- Docs: src-go/CLAUDE.md and docs/playbooks.md describe the release install; ContainerRules.md
  and the ccy-version-bump rule say the checkout's ccy tree is not deployed. meta-deploy.list's
  changed-plays entry says what the host run now does.
