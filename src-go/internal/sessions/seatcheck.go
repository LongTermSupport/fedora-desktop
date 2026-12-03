package sessions

import (
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/seatdecl"
)

// seatsRefusal is why a teamchat record's --teams seats are not ones a restore starts it on (Plan
// 00266 Task B.2), by seatdecl, the judge the seat sweep asks too. What cannot be read is a
// refusal here: a restore starts nothing it has not judged.
func (a *App) seatsRefusal(rec registry.Record, file string) restorePlan {
	why, sentence, err := seatdecl.Check{Getenv: a.Getenv, Status: a.TeamStatus}.Refusal(rec)
	if err != nil {
		return restorePlan{why: seatdecl.WhyNotDeclared, sentence: err.Error() + keptAt(file)}
	}
	if why == "" {
		return restorePlan{}
	}
	return restorePlan{why: why, sentence: sentence + keptAt(file)}
}
