package failover

// Uncovered is whether the team's acting coordinator is absent and the other declared seat cannot
// take over: the primary acting and absent while the standby is ineligible or absent too, or the
// stand-in acting and absent while the primary is absent too. A team with no standby declared, and one
// with a switch recorded and not finished, is not asked: the first has nothing to cover it, and
// the second is being finished. s is the state after the reading (Plan 00002 Task 4.5).
func Uncovered(f Facts, s State) bool {
	if f.Pending != nil || f.Declared.Standby == "" {
		return false
	}
	switch f.Acting {
	case f.Declared.Primary:
		return isAbsent(f.Primary, s.Primary) && (ineligible(f.Standby) || isAbsent(f.Standby, s.Standby))
	case f.Declared.Standby:
		return isAbsent(f.Standby, s.Standby) && isAbsent(f.Primary, s.Primary)
	}
	return false
}
