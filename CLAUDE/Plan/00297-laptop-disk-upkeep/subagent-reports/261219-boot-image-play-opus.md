# L2 boot-image play: subagent report

Branch `fix-l2-boot-image-play`. Three commits on F44's tip:

1. `update-only --newest-kernel`: the newest installed kernel set's version by
   `bootfloor.Newest`, alone on stdout; a /boot with no kernel set, or one that cannot be
   listed, is an error and exit 1.
   Red run: `go test ./internal/sysupdate -run 'NewestKernel|UsageNamesNewest'` failed four
   tests with exit 64 ("takes no arguments but --tidy or --boot-floor").
2. qa-ansible `read-of-skipped-write-in-check-mode` widened to a package install after a task
   that adds a package repository (the #694 class behind play-nvidia's `--check` failure at
   `cuda-toolkit`). Red run: `go test ./ansible -run ReadOfSkippedWrite` in `src-go/qa` got
   `[16 22 38]`, want `[16 22 38 54 60 75 91 104 115 127]`. The sweep found 17 installs in 9
   plays and every one is fixed.
3. `tasks/nvidia-boot-image.yml` and `play-nvidia-boot-image.yml`, play-nvidia's floor probe
   and kernel exclude, the docs, the meta-deploy entry and the plan notes. Red run: all 11 tests
   of `src-go/qa/ansible/nvidiabootimage_test.go` failed before the play code existed.

## Not verified (container, no Ansible run)

- That dracut writes the image to the explicit output path given after `--kver`. The
  documented form is `dracut [options] <image> <kver>`.
- The SELinux label of the copy in `/boot`. Ansible's copy should give it the path's default
  (`boot_t`), and `mv` keeps that label through the rename.
- `ansible-playbook --syntax-check` fails in this worktree, which has no vault password file.
  CI runs that check.
- The full `--check` run of play-nvidia after the guards.
- Behaviour when grubby's default differs from the newest kernel: play-nvidia now stops at the
  include, after its driver install, as the coordinator ruled.

## The akmods fallback's dracut

play-nvidia's "Force akmods rebuild" fallback ran `dracut --force --kver` straight into
`/boot`. That line is removed (akmods --force stays): the boot-image tasks included after it
rebuild the image safely. Defence before fix: the new qa-ansible rule `dracut-into-boot`
reports a dracut run whose output image is missing or under `/boot`; it was red on
play-nvidia.yml:408 before the fix, and `git grep dracut playbooks tasks` finds no other raw
dracut. Proven against `tests/fixtures/ansible-dracut-into-boot/`.
