package client

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
)

// msgBatchAction is the whole batch's refusal for an action whose own arguments or text the verb
// refuses before any request: nothing was sent.
const msgBatchAction = "teamchat batch refuses the whole batch, nothing was sent: line %d: %s"

// batchArgs are batch's: every action of stdin, parsed (cli.PlanBatch), each as its verb's own
// args and text, so the link checks them all with the verbs' composers before it sends the first.
func batchArgs(e cli.Env, inv cli.Invocation, clk stdinread.Clock) (wire.BatchArgs, error) {
	plan, err := cli.PlanBatch(e, inv)
	if err != nil {
		return wire.BatchArgs{}, err
	}
	acts := make([]wire.BatchAction, 0, len(plan))
	for _, p := range plan {
		act, err := batchAction(e, p, clk)
		if err != nil {
			return wire.BatchArgs{}, named(err, p.Line)
		}
		acts = append(acts, act)
	}
	return wire.BatchArgs{Actions: acts}, nil
}

// batchAction is one planned action as the request the verb alone would make: its op, args and
// the text it reads, taken from the line's body.
func batchAction(e cli.Env, p cli.Planned, clk stdinread.Clock) (wire.BatchAction, error) {
	sub := e
	sub.Stdin = strings.NewReader(p.Body)
	op := p.Inv.Verb.Name
	args, text, err := sendArgs(sub, p.Inv, op, clk)
	if err != nil {
		return wire.BatchAction{}, err
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return wire.BatchAction{}, exits.New(exits.CodeInternal, p.Inv.Team, msgInternal, exits.Words("frame its request"))
	}
	return wire.BatchAction{Line: p.Line, Op: op, Args: raw, Stdin: text.text, StdinBytes: text.whole}, nil
}

// named is err with the whole-batch refusal's words and line n before its message.
func named(err error, n int) error {
	xe, ok := errors.AsType[*exits.Error](err)
	if !ok {
		return err
	}
	out := *xe
	out.Message = fmt.Sprintf(msgBatchAction, n, xe.Message)
	return &out
}
