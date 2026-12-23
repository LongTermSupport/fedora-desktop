## 06:55 · action · —

The correctness review of 781325d5f..bc60ad1b0 acted on (ccy 3.124.496, container 2.84.493).

Finding 1 (bug): `seatdecl.Renamed` took any two records of one launcher and checkout naming one
seat for a rename. Red: with the new check disabled, `TestTwoSessionsOfOneSeatAreNoRename`,
`TestRegistrySessionsSucceedsByTheRecords` (two copies `ccy-alpha-proj-1` and `-1-2`) and
`TestATakeReleasesOnlyAHoldUnderAnEarlierName` (a real seat store through the real registry: the
take released the restorable holder's seat and went on to quarantine) failed. Green: a rename now
needs the earlier name to predate the seat naming of 3.124.55 (`sessionname.Predates`, N8), so a
restorable, starting or second copy is held (ErrHeld). Class "a rename judged by matching records
alone": no detector can express it (it is a rule of what proves a rename, not a code shape);
fixed conventionally. A team named alone keeps the project name now as before, so it is never
taken for an earlier name.

Findings 2 and 3 (risks): seatchoice S11. `Starting` needs the hold in this boot and not after
now; a held seat neither running nor starting reads "Not running, held by session X: restore it"
and its way on is the restore alone. The boot time is read by `boottime.ReadMS` in the chooser
and the launch refusals; a boot time that cannot be read fails the chooser and is said in place
of the ways on. Red: the new S11 cases failed against the old Starting (compile-time signature
change first, then the behaviour).

Finding 5: verbs_test now also covers a hold from before this boot end to end.

CI on 4673b4f17 failed in the project rules on seatchoice (B.6/B.7 code):
project_seat_number_text ("it took the seat <when>" in a row builder) and project_homeabbrev
(cdWord building "~/" by hand). Fixed: the row says "taken <when>"; the shell word of a home path
is `term.HomeWord`, the home abbreviation's own package. Both rules already existed and caught
it; the miss was running only golangci-lint and go test locally, not the project analyzers.

Finding 4 (an unresolvable checkout reads as a raw error, not ErrHeld) and finding 6 (the
unregistered stat-error rule's doc) are left: 4 fails closed, 6 goes to the stat-error sweep
(coordinator's decision b).
