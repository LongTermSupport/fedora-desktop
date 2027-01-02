package state

import (
	"errors"
	"slices"
)

// MaxVerdict bounds verdict.json.
const MaxVerdict = 1 << 10

// ErrNoVerdict is that the keeper has written no verdict yet: a seat with no reading, which is not a
// verdict that could not be read.
var ErrNoVerdict = errors.New("state: the keeper has written no verdict yet")

const verdictFile = "verdict.json"

// The states of a verdict: the words modelladder.Verdict writes.
const (
	VerdictUnverified = "unverified"
	VerdictOK         = "ok"
	VerdictBelow      = "below"
)

var verdictStates = []string{VerdictUnverified, VerdictOK, VerdictBelow}

// Verdict is verdict.json (Plan 00003 Task 3.2): the keeper's judgement of the session against
// the floor of its launch, and the model and effort it was made on. A verdict is unverified
// exactly when no model has been reported.
type Verdict struct {
	V      int     `json:"v"`
	State  string  `json:"state"`
	Model  *string `json:"model"`
	Effort *string `json:"effort"`
	AtMS   int64   `json:"at_ms"`
}

// Encode is the file's bytes.
func (v Verdict) Encode() ([]byte, error) {
	v.V = Version
	return encode(verdictFile, v, DecodeVerdict)
}

// DecodeVerdict reads verdict.json strictly.
func DecodeVerdict(data []byte) (Verdict, error) {
	var v Verdict
	if err := decodeStrict(verdictFile, data, MaxVerdict, &v, func(c *rules) { v.check(c) }); err != nil {
		return Verdict{}, err
	}
	return v, nil
}

func (v Verdict) check(c *rules) {
	c.need(slices.Contains(verdictStates, v.State), "state is not unverified, ok or below")
	c.need((v.State == VerdictUnverified) == (v.Model == nil), "model is set for an unverified verdict, or missing for one that is not")
	c.need(v.Model == nil || len(*v.Model) <= maxObservedModel && observedModel.MatchString(*v.Model), "model is not a model id")
	c.need(optionalOf(v.Effort, observedEfforts), "effort is not low, medium, high, xhigh, max or null")
	c.need(v.AtMS >= 0, "at_ms is negative")
}
