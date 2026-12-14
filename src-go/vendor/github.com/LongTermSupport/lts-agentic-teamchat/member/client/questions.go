package client

import (
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/stdinread"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/exits"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/records"
	"github.com/LongTermSupport/lts-agentic-teamchat/internal/member/wire"
	"github.com/LongTermSupport/lts-agentic-teamchat/member/cli"
	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

const (
	flagSkeleton = "skeleton"
	// flagAllOpen is status's --all-open (Plan 00267 C5).
	flagAllOpen = "all-open"
	// bumpMinAgeS is bump's --min-age default: a question waiting less than an hour is not bumped,
	// so a Stop handler that bumps cannot spam the owner (DESIGN-questions-v2 2.7).
	bumpMinAgeS = 3600
	// closeNoteWait is how long close waits for its optional note on a stdin that is not a
	// terminal before it closes with none (Plan 00265 R32): under stdinread.NoticeAfter, so a
	// silent stdin gets no waiting notice, only the one line saying no note came.
	closeNoteWait = 900 * time.Millisecond
)

const (
	msgBumpWhich     exits.Template = "bump takes the questions to bump, such as bump Q4 Q5, or --waiting for every waiting one; not both"
	msgSkeletonFlags exits.Template = "ask-human --skeleton prints the form and takes no other flag"
)

// skeletonText is A 10.2's question form, which ask-human --skeleton prints: the headline line,
// then the sections, each placeholder to be replaced. Context's says the room renders markdown
// (Plan 00265 R33), so a question is not sent as one plain wall of text.
const skeletonText = `<headline: the question in one line>
Context: <what the humans need to know to answer; the questions room renders markdown, so use short bullets and **bold**>
Question: <the question itself>
Why a human: <one of decision, physical, credential, preference> <why no agent can settle it>
Options:
1. <the first option>
2. <the second option>
`

// skeleton is ask-human --skeleton: the form on stdout, with no session and nothing sent.
func skeleton(e cli.Env, inv cli.Invocation) term.ExitCode {
	for _, f := range []string{"for", "re", "remind-after", "check", "handoff", "direct", "team"} {
		if inv.Has(f) {
			return exits.Write(e.Stderr, exits.New(exits.CodeUsage, nil, msgSkeletonFlags))
		}
	}
	if _, err := io.WriteString(e.Stdout, skeletonText); err != nil {
		return exits.Write(e.Stderr, exits.New(exits.CodeInternal, nil, msgInternal, exits.Words("write its stdout")))
	}
	return term.ExitOK
}

// questionsArgs are a questions verb's args and its text (DESIGN-questions-v2 2.1-2.7): ask-human
// reads its question with the cap 8000, thread a post and retitle a headline with the cap 4000,
// each by n3f-D1's rule; close reads a note only from a stdin that is not a terminal, and an
// empty one is none; bump reads no stdin.
func questionsArgs(e cli.Env, inv cli.Invocation, op string, clk stdinread.Clock) (any, readStdinText, error) {
	switch op {
	case wire.OpAskHuman:
		text, err := readCapped(e, inv, clk, proto.MaxQuestionBody)
		a := wire.AskArgs{Team: inv.Team, For: listFlag(inv, "for"), Re: listFlag(inv, "re"), Check: inv.Has("check"), Handoff: inv.Has("handoff"), Direct: inv.Has("direct")}
		if s, given := inv.Flag("remind-after"); given {
			n, perr := strconv.ParseInt(s, 10, 64)
			if perr != nil {
				return nil, readStdinText{}, exits.New(exits.CodeUsage, inv.Team, msgRemindAfter)
			}
			a.RemindAfterS = &n
		}
		return a, text, err
	case wire.OpThread:
		text, err := readCapped(e, inv, clk, proto.MaxThreadBody)
		return wire.ThreadArgs{Team: inv.Team, Q: inv.Args[0], Note: inv.Has("note"), Notify: inv.Has("notify"), Quiet: inv.Has(flagQuiet)}, text, err
	case wire.OpRetitle:
		text, err := readCapped(e, inv, clk, proto.MaxThreadBody)
		return wire.RetitleArgs{Team: inv.Team, Q: inv.Args[0]}, text, err
	case wire.OpClose, wire.OpReopen:
		var a any = wire.CloseArgs{Team: inv.Team, Qs: inv.Args}
		if op == wire.OpReopen {
			a = wire.ReopenArgs{Team: inv.Team, Q: inv.Args[0]}
		}
		if term.FileIsTerminal(e.Stdin) {
			return a, readStdinText{}, nil
		}
		text, err := readNote(e, inv, clk)
		if err == nil && text.text != nil && *text.text == "" {
			text = readStdinText{}
		}
		return a, text, err
	}
	return bumpArgs(inv)
}

// readNote is close's optional note: readCapped's text with the thread cap, where a stdin silent
// for closeNoteWait is no note, said in one stderr line (Plan 00265 R32), not a 64.
func readNote(e cli.Env, inv cli.Invocation, clk stdinread.Clock) (readStdinText, error) {
	data, err := readStdinWithin(e, inv, clk, exits.MaxMeasured+1, closeNoteWait)
	if none, ok := errors.AsType[*stdinread.NoInputError](err); ok {
		line := "teamchat close: no note arrived on stdin within " + strconv.FormatFloat(none.After.Seconds(), 'g', -1, 64) + " s, so the question closes with none\n"
		if _, werr := io.WriteString(e.Stderr, line); werr != nil {
			return readStdinText{}, exits.New(exits.CodeInternal, inv.Team, msgInternal, exits.Words("write its stderr"))
		}
		return readStdinText{}, nil
	}
	if err != nil {
		return readStdinText{}, err
	}
	return cappedText(inv, data, proto.MaxThreadBody)
}

const msgRemindAfter exits.Template = "--remind-after takes a whole number of seconds"

// bumpArgs are bump's: the questions named or --waiting, exactly one; --min-age 3600 by default.
func bumpArgs(inv cli.Invocation) (any, readStdinText, error) {
	if (len(inv.Args) > 0) == inv.Has("waiting") {
		return nil, readStdinText{}, exits.New(exits.CodeUsage, inv.Team, msgBumpWhich)
	}
	a := wire.BumpArgs{Team: inv.Team, Qs: append([]string{}, inv.Args...), Waiting: inv.Has("waiting"), Note: optionalFlag(inv, "note"), MinAgeS: bumpMinAgeS}
	if s, given := inv.Flag("min-age"); given {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, readStdinText{}, exits.New(exits.CodeUsage, inv.Team, msgMinAge)
		}
		a.MinAgeS = n
	}
	return a, readStdinText{}, nil
}

const msgMinAge exits.Template = "--min-age takes a whole number of seconds"

// listFlag is a comma-separated flag's items, an empty list (not null) when it is not given.
func listFlag(inv cli.Invocation, name string) []string {
	v, given := inv.Flag(name)
	if !given {
		return []string{}
	}
	return strings.Split(v, ",")
}

// notRetitledWhy ends close's stderr line for a question it did not retitle.
const notRetitledWhy = " was not retitled: only the seat that asked it can edit its title, once its post is seen\n"

// notRetitled writes close's one stderr line for a question record the link says was not
// retitled (DESIGN-questions-v2 2.4); any other line writes nothing.
func notRetitled(stderr io.Writer, line []byte) error {
	n, ok := unretitled(line)
	if !ok {
		return nil
	}
	_, err := io.WriteString(stderr, "teamchat close: "+proto.QuestionName(int(n))+notRetitledWhy)
	return err
}

// unretitled is the number of a question record whose retitled is false; false for any other
// line, a line that is not a record included (it is copied as it came).
func unretitled(line []byte) (int64, bool) {
	var q struct {
		Kind     string `json:"kind"`
		N        *int64 `json:"n"`
		Retitled *bool  `json:"retitled"`
	}
	if json.Unmarshal(line, &q) != nil || q.Kind != records.KindQuestion || q.N == nil || q.Retitled == nil || *q.Retitled {
		return 0, false
	}
	return *q.N, true
}

// msgDroppedBoth refuses dropped's two forms together.
const msgDroppedBoth exits.Template = "dropped takes --since or --redeliver, not both; teamchat help dropped shows its forms"

// droppedArgs are dropped's: --since, a whole number of seconds of 1 or more, or --redeliver.
func droppedArgs(inv cli.Invocation) (wire.DroppedArgs, error) {
	a := wire.DroppedArgs{Team: inv.Team, Redeliver: optionalFlag(inv, "redeliver")}
	if inv.Has("since") {
		if a.Redeliver != nil {
			return wire.DroppedArgs{}, exits.New(exits.CodeUsage, inv.Team, msgDroppedBoth)
		}
		s, ok := count(inv, "since", 0)
		if !ok {
			return wire.DroppedArgs{}, exits.New(exits.CodeUsage, inv.Team, msgDroppedSince)
		}
		a.SinceS = &s
	}
	return a, nil
}

const msgDroppedSince exits.Template = "dropped --since takes a whole number of seconds, 1 or more"
