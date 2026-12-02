package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/apply"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// maxServeRequest is the largest request member serve reads (SPEC-seat-add S15).
const maxServeRequest = 4096

// The ops of member serve and the keys of its request (SPEC-seat-add S15).
const (
	serveOpAdd, serveOpReissue, serveOpList = "add", "reissue", "list"
	keyServeVersion, keyServeOp             = "v", "op"
	serveCredential                         = "password"
)

// serveKeys are each op's keys beside v, op and team, every one required.
var serveKeys = map[string][]string{
	serveOpAdd:     {keyPrefix, keyAvoid, keyHumanText},
	serveOpReissue: {keyHandle},
	serveOpList:    {keyPrefix},
}

// serveVerbOps are the member verbs serve's add and reissue run.
var serveVerbOps = map[string]string{serveOpAdd: apply.OpMemberAdd, serveOpReissue: apply.OpMemberReissue}

// serveVerbNames are the verb table's names of what each op runs, which the carry gate judges.
var serveVerbNames = map[string]string{serveOpAdd: "member add", serveOpReissue: "member reissue", serveOpList: "member list"}

// serveTypes are the member types member serve reaches: a pool seat's, never an LXC member's.
var serveTypes = []string{"podman", "host"}

var errServeEmpty = errors.New("the request is empty")

// memberServe is `member serve` (Plan 00269 D1): the one command line a serving host's sudoers
// rule allows another machine's owner to run with no password. It takes no argument and one
// strict request on stdin, and runs exactly one of member add (the next seat, a password),
// member reissue (a password) or member list, in process, answering what that verb answers.
// Anything else is refused 64 before any work, so the rule reaches no other verb, kind or
// credential.
func memberServe(ctx context.Context, e Env, args []string) term.ExitCode {
	if len(args) > 0 {
		return fail(e.Stderr, term.ExitUsage, "member serve takes no arguments: its request comes on stdin")
	}
	if _, code := e.system(); code != term.ExitOK {
		return code
	}
	raw, err := e.readStdin("member serve", maxServeRequest)
	if err != nil {
		return fail(e.Stderr, term.ExitUsage, "member serve could not read its request: "+err.Error())
	}
	op, verbArgs, err := serveRequest(raw)
	if err != nil {
		return fail(e.Stderr, term.ExitUsage, "member serve refused its request: "+err.Error())
	}
	// Run judged the carry gate on serve's own arguments, which name no team: the verb it runs
	// is judged here, on its arguments, as Run would judge it typed by name.
	if err := carryGate(e, serveVerbNames[op], verbArgs); err != nil {
		return failWith(e, err)
	}
	inner := e
	inner.Stdin = strings.NewReader("")
	if op == serveOpList {
		return memberList(ctx, inner, verbArgs)
	}
	return memberVerb(serveVerbOps[op])(ctx, inner, verbArgs)
}

// serveRequest is the request's op and the arguments of the member verb it runs.
func serveRequest(raw []byte) (string, []string, error) {
	switch {
	case len(raw) == 0:
		return "", nil, errServeEmpty
	case len(raw) > maxServeRequest:
		return "", nil, fmt.Errorf("the request is over %d bytes", maxServeRequest)
	}
	v, err := proto.Parse(raw)
	if err != nil {
		return "", nil, fmt.Errorf("the request is not one strict JSON object: %w", err)
	}
	if v.Kind() != proto.KindObject {
		return "", nil, errors.New("the request is not a JSON object")
	}
	if n, ok := v.Get(keyServeVersion); !ok || n.Kind() != proto.KindInt || n.Int() != 1 {
		return "", nil, errors.New("the request's v is not 1")
	}
	op, ok := v.Get(keyServeOp)
	if !ok || op.Kind() != proto.KindString || serveKeys[op.Str()] == nil {
		return "", nil, errors.New("the request's op is not add, reissue or list")
	}
	if err := serveKeysExactly(v, op.Str()); err != nil {
		return "", nil, err
	}
	team, err := serveString(v, flagTeam)
	if err != nil {
		return "", nil, err
	}
	if _, err := paths.ParseTeamID(team); err != nil {
		return "", nil, errors.New("the request's team is not a team id")
	}
	args, err := serveArgs(v, op.Str())
	if err != nil {
		return "", nil, err
	}
	return op.Str(), append([]string{"--" + flagTeam, team}, args...), nil
}

// serveKeysExactly refuses a key the op does not take and a missing one.
func serveKeysExactly(v proto.Value, op string) error {
	allowed := append([]string{keyServeVersion, keyServeOp, flagTeam}, serveKeys[op]...)
	for _, m := range v.Members() {
		if !slices.Contains(allowed, m.Key) {
			return fmt.Errorf("the request's key %q is not one op %s takes (%s)", m.Key, op, strings.Join(allowed, ", "))
		}
	}
	for _, k := range allowed {
		if _, ok := v.Get(k); !ok {
			return fmt.Errorf("the request has no %s, which op %s needs", k, op)
		}
	}
	return nil
}

// serveArgs are the member verb's flags after --team for the op.
func serveArgs(v proto.Value, op string) ([]string, error) {
	if op == serveOpReissue {
		return serveReissueArgs(v)
	}
	s, err := serveString(v, keyPrefix)
	if err != nil {
		return nil, err
	}
	p, ok := proto.ParsePrefix(s)
	if !ok {
		return nil, errors.New("the request's prefix is not <repo>+<site>.<type>")
	}
	if !slices.Contains(serveTypes, p.Type) {
		return nil, fmt.Errorf("the request's prefix is of type %s, and member serve reaches podman or host seats only", p.Type)
	}
	if op == serveOpList {
		return []string{"--" + keyPrefix, p.String()}, nil
	}
	humanText, ok := v.Get(keyHumanText)
	if !ok || humanText.Kind() != proto.KindBool {
		return nil, errors.New("the request's human_text is not true or false")
	}
	args := []string{
		"--" + keyPrefix, p.String(), "--" + keySeat, seatNext, "--" + keyKind, p.Type,
		"--" + flagHumanText, strconv.FormatBool(humanText.Bool()), "--" + keyCredential, serveCredential,
	}
	avoid, err := serveAvoid(v)
	if err != nil {
		return nil, err
	}
	if avoid != "" {
		args = append(args, "--"+keyAvoid, avoid)
	}
	return args, nil
}

// serveReissueArgs are member reissue's flags for the request's handle.
func serveReissueArgs(v proto.Value) ([]string, error) {
	s, err := serveString(v, keyHandle)
	if err != nil {
		return nil, err
	}
	h, ok := proto.ParseHandle(s)
	if !ok || h.IsProbe() {
		return nil, errors.New("the request's handle is not a member handle (the probe is never one)")
	}
	if !slices.Contains(serveTypes, h.Type) {
		return nil, fmt.Errorf("the request's handle is of type %s, and member serve reaches podman or host seats only", h.Type)
	}
	return []string{"--" + keyHandle, h.String(), "--" + keyCredential, serveCredential}, nil
}

// serveAvoid is the request's avoid as --avoid's value, "" for an empty list; avoidFlag holds it
// to the rule --avoid itself keeps.
func serveAvoid(v proto.Value) (string, error) {
	list, ok := v.Get(keyAvoid)
	if !ok || list.Kind() != proto.KindArray {
		return "", errors.New("the request's avoid is not a list of seat parts")
	}
	parts := make([]string, 0, len(list.Items()))
	for _, item := range list.Items() {
		if item.Kind() != proto.KindString || strings.Contains(item.Str(), ",") {
			return "", errors.New("the request's avoid is not a list of seat parts")
		}
		parts = append(parts, item.Str())
	}
	if len(parts) == 0 {
		return "", nil
	}
	joined := strings.Join(parts, ",")
	if _, err := avoidFlag(joined); err != nil {
		return "", fmt.Errorf("the request's avoid is not distinct seat parts, at most %d", apply.MaxAvoid)
	}
	return joined, nil
}

// serveString is the request's string at key.
func serveString(v proto.Value, key string) (string, error) {
	s, ok := v.Get(key)
	if !ok || s.Kind() != proto.KindString {
		return "", fmt.Errorf("the request's %s is not a string", key)
	}
	return s.Str(), nil
}
