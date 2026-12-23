package state

import "regexp"

// MaxObserved bounds observed.json.
const MaxObserved = 1 << 10

const observedFile = "observed.json"

// maxObservedModel bounds the model id a status line input reports.
const maxObservedModel = 128

// observedModel is a model id as Claude Code reports it: claude-opus-5-5, or one with a
// context-size suffix such as claude-opus-5-5[1m].
var observedModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\[\]-]*$`)

// observedEfforts are the efforts a status line input reports.
var observedEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// Observed is observed.json (Plan 00003 Task 3.1): the model and the effort the session's status
// line input reported last, and when. Effort is null when the input carried none, which a floor
// reads as failing it (D17).
type Observed struct {
	V      int     `json:"v"`
	Model  string  `json:"model"`
	Effort *string `json:"effort"`
	AtMS   int64   `json:"at_ms"`
}

// Encode is the file's bytes.
func (o Observed) Encode() ([]byte, error) {
	o.V = Version
	return encode(observedFile, o, DecodeObserved)
}

// DecodeObserved reads observed.json strictly.
func DecodeObserved(data []byte) (Observed, error) {
	var o Observed
	if err := decodeStrict(observedFile, data, MaxObserved, &o, func(c *rules) { o.check(c) }); err != nil {
		return Observed{}, err
	}
	return o, nil
}

func (o Observed) check(c *rules) {
	c.need(len(o.Model) <= maxObservedModel && observedModel.MatchString(o.Model), "model is not a model id")
	c.need(optionalOf(o.Effort, observedEfforts), "effort is not low, medium, high, xhigh, max or null")
	c.need(o.AtMS >= 0, "at_ms is negative")
}
