## 05:36 · finding · — — One wrong clause in the reasons for removing fix/ccc-release

The branch `fix/ccc-release` was removed on 2026-12-24 by the branch vote. One clause of the
reasons given for it was wrong: it said the pin on F44 lists the four commands that branch added.
The pin lists only `ccc`. `container-images`, `agent-bus-lightning` and `teamchat-lightning` are
released by ccy but are not in the pin, and the plays still build all three from this checkout.

Unit D, which deletes the ccy trees, waits by name on `acceptance-43.bash` passing on one x86_64
and one aarch64 host and on a restore across a reboot. No PASS is recorded yet.

The decision did not rest on that clause. The branch's own work, `ccc` from the release, is on F44
through issue #736. Its tip was 3fa1fb014affd9d45074763a75573288f11f09dc.

`p270-qa-retire` stays: the vote found its work unfinished, not worthless. Issue #780 holds the
diff, and the branch goes when Unit D lands.
