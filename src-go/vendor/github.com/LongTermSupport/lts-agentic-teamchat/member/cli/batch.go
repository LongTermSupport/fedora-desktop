package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Plan 00008 D4: `batch` sends several actions in one command, one turn. Its stdin is JSON Lines,
// one action a line: {"args":["reply","$id"],"body":"text"}, the arguments the single verb takes
// after `teamchat`, and the text it reads on stdin. Every line is parsed before anything is sent
// (PlanBatch); a line that does not parse refuses the whole batch. The client then asks the link,
// in one op, to check every action with its composer and send them in order (member/client), so
// a refusal of any action's composer refuses the batch whole too; a send that then fails stops the
// batch, leaving the earlier actions sent, and the failure names its line. Each action answers its
// own records.

const (
	verbBatch = "batch"
	// maxBatchBytes and maxBatchActions bound one batch, so a stuck or runaway writer cannot make
	// the verb hold unbounded text.
	maxBatchBytes   = 32 << 10
	maxBatchActions = 64
)

const (
	msgBatchLine  exits.Template = "teamchat batch refuses the whole batch, nothing was sent: line {}: {}"
	msgBatchRead  exits.Template = "teamchat batch could not read its standard input: {}"
	msgBatchEmpty exits.Template = "teamchat batch got no action on its standard input; it takes JSON Lines, one action a line"
	msgBatchBig   exits.Template = "teamchat batch takes at most {} bytes and {} actions"
)

// batchVerbs are the speaking verbs a batch may carry.
var batchVerbs = []string{"reply", "say", "ping", "thread", "close", verbReport}

// batchAction is one line of a batch.
type batchAction struct {
	Args []string `json:"args"`
	Body string   `json:"body"`
}

// Planned is one parsed action: the line it came from, the verb's invocation (the batch's team
// where the action names none) and the text the verb reads on stdin.
type Planned struct {
	Line int
	Inv  Invocation
	Body string
}

// PlanBatch reads stdin and parses every action, or says which line fails and why. An action
// that names no --team takes inv's.
func PlanBatch(e Env, inv Invocation) ([]Planned, error) {
	if e.Stdin == nil {
		return nil, usage(msgBatchEmpty)
	}
	data, err := io.ReadAll(io.LimitReader(e.Stdin, maxBatchBytes+1))
	if err != nil {
		return nil, exits.New(exits.CodeRuntime, nil, msgBatchRead, exits.Words(err.Error()))
	}
	big := exits.New(exits.CodeUsage, nil, msgBatchBig, exits.Words(strconv.Itoa(maxBatchBytes)), exits.Words(strconv.Itoa(maxBatchActions)))
	if len(data) > maxBatchBytes {
		return nil, big
	}
	var plan []Planned
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, maxBatchBytes)
	for n := 1; sc.Scan(); n++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" {
			continue
		}
		p, err := planAction(n, text, inv.Team)
		if err != nil {
			return nil, err
		}
		if plan = append(plan, p); len(plan) > maxBatchActions {
			return nil, big
		}
	}
	if err := sc.Err(); err != nil {
		return nil, exits.New(exits.CodeRuntime, nil, msgBatchRead, exits.Words(err.Error()))
	}
	if len(plan) == 0 {
		return nil, usage(msgBatchEmpty)
	}
	return plan, nil
}

// planAction is line n's action: its JSON, its verb among batchVerbs, and its arguments as that
// verb's own grammar takes them.
func planAction(n int, text string, team *paths.TeamID) (Planned, error) {
	refuse := func(why string) error {
		return usage(msgBatchLine, exits.Words(strconv.Itoa(n)), exits.Words(why))
	}
	var a batchAction
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return Planned{}, refuse("it is not one action as JSON with args and body: " + err.Error())
	}
	if dec.More() {
		return Planned{}, refuse("it holds more than one JSON value")
	}
	if len(a.Args) == 0 || !slices.Contains(batchVerbs, a.Args[0]) {
		return Planned{}, refuse("its args do not begin with one of " + strings.Join(batchVerbs, ", "))
	}
	args := a.Args
	if team != nil && !slices.Contains(args, "--team") {
		args = append(slices.Clone(args), "--team", team.String())
	}
	sub, err := Parse(args)
	if err != nil {
		if ce, ok := errors.AsType[*exits.Error](err); ok {
			return Planned{}, refuse(ce.Message)
		}
		return Planned{}, refuse(err.Error())
	}
	return Planned{Line: n, Inv: sub, Body: a.Body}, nil
}
