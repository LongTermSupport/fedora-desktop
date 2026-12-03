package conversation

import (
	"errors"
	"fmt"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/registry"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/discover"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teams/membership"
)

// Start is how a recorded session is started: resuming the conversation ID, or Fresh (ID
// empty) with Why saying what was found in place of a conversation; Args is the launcher's.
type Start struct {
	ID    string
	Fresh bool
	Why   string
	Args  []string
}

// ArgsError is StartPlan's error when the start was decided and the arguments to start it with
// could not be worked out (a record's fault, not a missing conversation).
type ArgsError struct{ Err error }

func (e *ArgsError) Error() string { return e.Err.Error() }

func (e *ArgsError) Unwrap() error { return e.Err }

// StartPlan is the one decision how a recorded session is started, which the boot restore, its
// check, declare and a team restart all take (rule project_start_decision). Its own recorded
// conversation is resumed (Plan 00203 C6, Decision 10: by its recorded id, never --continue).
// A record provisioning marked fresh-if-no-conversation is started fresh when there is no
// conversation to resume: the hook recorded none (Plan 00135 Phase 13), or the one it recorded
// has no transcript, as a session that never took a turn has none (fedora-desktop#270). Any
// other failure of the lookup is For's error, whatever the mark.
//
// A seated ccy or host cc record with no conversation of its own (its end removed the record, or it never
// wrote one) is resumed by its seats' record instead (issue 417, register R4: a clean /exit of a
// teamchat session removes its own state), so it is never started fresh while its seats name a
// conversation; when they name none either, the seat lookup's reason joins the session's. Seats
// that ran the other launcher refuse the record, marked or not (CaseOtherLauncher).
//
// Fresh is for a session that has never recorded a conversation, under any name
// (fedora-desktop#431): when nothing answers by the record's own name or seats while its
// checkout records a conversation under another session name no registry record owns (a rename
// leaves it there, as does a move of its teams to teamchat), the record is refused, marked or
// not, naming each such record, how to resume it as this session's and how to start it fresh on
// purpose (recordedElsewhere, elsewhereError).
func StartPlan(rec registry.Record, where Where) (Start, error) {
	id, err := read(rec, where)
	why := ""
	if missing := errors.Is(err, errNotRecorded) || errors.Is(err, errNoTranscript); missing {
		if seated, seatErr := bySeats(rec, where); seatErr == nil {
			id, err, why = seated, nil, "its own record has none; resumed by its seats' record"
		} else if !errors.Is(seatErr, errNotSeated) {
			err = fmt.Errorf("%w; by its seats: %w", err, seatErr)
		}
	}
	if err != nil && (errors.Is(err, errNotRecorded) || errors.Is(err, errNoTranscript)) {
		found, scanErr := recordedElsewhere(rec, where)
		if scanErr != nil {
			return Start{}, byHand(rec, fmt.Errorf("%w; and whether this checkout records it under another session name could not be told: %w", err, scanErr))
		}
		if len(found) > 0 {
			return Start{}, elsewhereError(rec, err, found)
		}
	}
	switch {
	case err == nil:
		args, argsErr := registry.ResumeArgs(rec.Compose, rec.Prefix, rec.Dir, rec.Args, id)
		if argsErr != nil {
			return Start{}, &ArgsError{Err: argsErr}
		}
		return Start{ID: id, Why: why, Args: args}, nil
	case rec.FreshIfNoConversation && !otherLauncher(err) && (errors.Is(err, errNotRecorded) || errors.Is(err, errNoTranscript)):
		args, argsErr := registry.FreshArgs(rec.Compose, rec.Prefix, rec.Dir, rec.Args)
		if argsErr != nil {
			return Start{}, &ArgsError{Err: argsErr}
		}
		return Start{Fresh: true, Why: err.Error(), Args: args}, nil
	}
	return Start{}, byHand(rec, err)
}

// Unresumable is whether StartPlan's error is a refusal that stays until a person acts: no
// conversation recorded or no transcript for it, a record that is not the hook's, arguments that
// cannot be worked out, a conversation recorded under another name, or seats that ran under the
// other launcher. A record that could not be read is not one: the next look may read it. The
// seat sweep frees a seat only on such a refusal (Plan 00266 Task B.4).
func Unresumable(err error) bool {
	var argsErr *ArgsError
	var elsewhere *ElsewhereError
	switch {
	case err == nil:
		return false
	case errors.Is(err, errNotRecorded), errors.Is(err, errNoTranscript), errors.Is(err, errNotARecord), otherLauncher(err):
		return true
	}
	return errors.As(err, &argsErr) || errors.As(err, &elsewhere)
}

// otherLauncher is whether err carries seats whose conversation the other launcher ran: such a
// record is refused, marked fresh-if-no-conversation or not, so its seats' conversation is kept.
func otherLauncher(err error) bool {
	var seatErr *SeatError
	return errors.As(err, &seatErr) && seatErr.Case == CaseOtherLauncher
}

// errNotSeated is bySeats' answer for a record that is not a seated ccy or cc launch: it has no
// seats to ask.
var errNotSeated = errors.New("not a seated launch")

// bySeats is the conversation the seats of a seated ccy or host cc record resume (ForSeatsIn for
// the record's launcher, its checkout and the directory it ran in): a cc record resumes only a cc seat record's
// conversation, a ccy one only a ccy one's (issue #448).
func bySeats(rec registry.Record, where Where) (string, error) {
	list := discover.RecordTeams(rec)
	if (rec.Prefix != membership.KindCcy && rec.Prefix != membership.KindCC) || list == "" || !discover.LaunchedWithBus(rec) {
		return "", errNotSeated
	}
	checkout, err := CheckoutOf(rec)
	if err != nil {
		return "", err
	}
	got, err := ForSeatsIn(rec.Prefix, checkout, rec.Dir, list, where)
	if err != nil {
		return "", err
	}
	return got.ID, nil
}
