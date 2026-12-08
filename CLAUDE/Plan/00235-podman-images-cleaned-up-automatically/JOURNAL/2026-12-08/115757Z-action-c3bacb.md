## 11:57 · action · — — Task 4.7 on the laptop: old-range triage, then changed-plays passes

Task 4.7 on the laptop host: a full meta-deploy stopped in changed-plays at play-podman, "Fail While the Store Holds Files Owned Outside the subuid Range". The gid side of the scan (issue #563) found what the uid-only scan had missed: the old-range owners were gids in the old subgid range (offsets 7 to 49), and there were no uids.

Triage (old-range.bash) found 4 items:

- A project's dev image and its 2 parents, used by a stopped container: RE-OWN, as the rule proposes.
- A recorded layer that no image and no container uses: ASK, with only reown or leave offered. A recorded layer nobody uses is never offered remove, so junk of that shape is re-owned and left to the daily prune. Leave would keep the store held off. The host agent decided REOWN.

Decisions: reown 4, remove 0, leave 0, held 0. The dry run re-owned 14 paths in 3 overlay directories and removed nothing. old-range-apply.bash passed: play-podman failed=0, and exactly the 14 paths were re-owned. No image build was running at the scan or at the apply.

Then meta-deploy ran with only the changed-plays entry; the other entries stayed queued while Lightning was mid-incident. Result: PASS run.bash --changed --yes, exit 0. 18 plays ran, failed=0 in every recap. In play-podman, "Fail While the Store Holds Files Owned Outside the subuid Range" was skipped (the store is clean), and the container-images prune service and timer are in place.
