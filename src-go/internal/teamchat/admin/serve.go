package admin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/apply"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/matrix"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// Opener is the child's own reach to one team (CV1, OP1): the admin client over the team's
// admin token on loopback at port, and its files under `ctl/<team>/`. regKey is the
// registration secret `team.apply` carries for bootstrap's first admin (OP3), "" for every
// other op.
type Opener func(ctx context.Context, team paths.TeamID, port int, regKey string) (Opened, error)

// Opened is one team as the child reaches it: apply's dependencies, and a client of the same
// homeserver as a member with its own token (CO2).
type Opened struct {
	apply.Deps

	Member func(token string) (*matrix.Client, error)

	// Restore is the files under `ctl/<team>/` a restore swaps (RC2-RC5).
	Restore RestoreFiles
	// Staged is an admin client of the staging server on 127.0.0.1:port with token, the tar's,
	// given once the server answers versions, waiting up to StagedWait (RC1, RC8).
	Staged func(ctx context.Context, port int, token string) (*matrix.Admin, error)
}

// StagedWait is how long Staged waits for the staging server to answer versions (RC1).
const StagedWait = 60 * time.Second

// RestoreFiles is the child's files a restore swaps under `ctl/<team>/` (RC2-RC5), each op
// through the directory opened again by the child's own trust rule (OP1).
type RestoreFiles interface {
	// Swap links admin.token, rooms.json and roster.json each to its `.previous` when that is
	// absent, then writes the new content over it atomically; a repeat is idempotent (RC2).
	Swap(token, rooms, roster []byte) error
	// Finish removes every `.previous` file, answering the names removed (RC4).
	Finish() ([]string, error)
	// Revert renames every `.previous` file over its name, answering the names put back (RC5).
	Revert() ([]string, error)
	// WriteLost writes `restore-<n>-lost.jsonl` atomically, 0600 (RC3).
	WriteLost(n int64, data []byte) error
}

// argKeys are the exact args of each op the child serves (CV1, n2d-D7).
var argKeys = map[string][]string{
	apply.OpMemberAdd:     {keyTeamFile, keyPrefix, keySeat, keyKind, keyHumanText, keyCredential},
	apply.OpMemberReturn:  {keyTeamFile, keyHandle, keyCredential},
	apply.OpMemberReissue: {keyTeamFile, keyHandle, keyCredential},
	apply.OpMemberPark:    {keyTeamFile, keyHandle},
	apply.OpMemberRetire:  {keyTeamFile, keyHandle},
	apply.OpMemberSet:     {keyTeamFile, keyHandle, keyHumanText},
	apply.OpRoleApply:     {keyTeamFile},
	apply.OpTeamApply:     {"input", "approved", "reg_key"},
	OpTeamView:            {keyTeamFile},
	OpTeamTraffic:         {keyTeamFile, keySinceMS, keyUntilMS},
	OpMemberDisconnected:  {keyTeamFile, keyHandle, keyRun, keySinceMS},
	apply.OpHumanPassword: {keyTeamFile, keyName},
	apply.OpHumanLogout:   {keyTeamFile, keyName},
	apply.OpHumanDevices:  {keyTeamFile, keyName},
}

// optionalArgKeys are the args an op takes beside argKeys' only when given: an add of the next
// seat may name the seat parts it avoids (SPEC-seat-add S20).
var optionalArgKeys = map[string][]string{apply.OpMemberAdd: {keyAvoid}}

// seatNext is the seat of an add whose number the child chooses (SPEC-seat-add S20).
const seatNext = "next"

// The args' keys; each flag of a member verb is the key of the same name (--human-text is
// human_text).
const (
	keyTeamFile   = "team_file"
	keyHandle     = "handle"
	keyPrefix     = "prefix"
	keySeat       = "seat"
	keyAvoid      = "avoid"
	keyKind       = "kind"
	keyHumanText  = "human_text"
	keyCredential = "credential"
	keyRun        = "run"
	keySinceMS    = "since_ms"
)

// Serve runs one request in the child and answers it (CV1, CV2).
func Serve(ctx context.Context, open Opener, req Request) Answer {
	want, served := servedArgs(req.Op)
	if !served {
		return failure(ClassFailed, "op "+req.Op+" is not served by this build")
	}
	args, err := keys(req.Args, want, optionalArgKeys[req.Op]...)
	if err != nil {
		return failure(ClassFailed, "op "+req.Op+" args: "+err.Error())
	}
	if req.Op == apply.OpTeamApply {
		return serveTeamApply(ctx, open, req.Team, args)
	}
	team, err := teamFile(args[keyTeamFile], req.Team)
	if err != nil {
		return failure(ClassFailed, err.Error())
	}
	switch req.Op {
	case OpTeamView:
		return serveView(ctx, open, team)
	case OpTeamTraffic:
		return serveTraffic(ctx, open, team, args)
	case OpMemberDisconnected:
		return serveDisconnected(ctx, open, team, args)
	case OpRestoreSecure, OpRestoreCheck, OpRestoreSwap, OpRestoreExport, OpRestoreFinish, OpRestoreRevert:
		return serveRestore(ctx, open, req.Op, team, args)
	case OpCarryTail, OpCarryCheck:
		return serveCarry(ctx, open, req.Op, team, args)
	case apply.OpHumanPassword, apply.OpHumanLogout, apply.OpHumanDevices:
		return serveHuman(ctx, open, req.Op, req.Team, team, args)
	}
	var mr apply.MemberRequest
	if req.Op != apply.OpRoleApply {
		if mr, err = memberRequest(req.Op, args); err != nil {
			return failure(ClassFailed, "op "+req.Op+" args: "+err.Error())
		}
	}
	o, err := open(ctx, req.Team, team.Port, "")
	if err != nil {
		return openFailure(err)
	}
	if req.Op == apply.OpRoleApply {
		return answerOf(apply.RoleApply(ctx, o.Deps, team))
	}
	return answerOf(apply.RunMember(ctx, o.Deps, team, mr))
}

// servedArgs are the exact args of an op Serve serves, from the first table that has it.
func servedArgs(op string) ([]string, bool) {
	for _, table := range []map[string][]string{argKeys, restoreArgKeys, carryArgKeys} {
		if want, served := table[op]; served {
			return want, true
		}
	}
	return nil, false
}

// openFailure is the Opener's failure by its class (n2f-C1): its own refusal 70, a homeserver
// that did not answer 69, and the child's files, or anything else, 78.
func openFailure(err error) Answer {
	class := errorClass(err)
	if class == ClassFailed {
		return failure(ClassConfig, "the team's admin files: "+err.Error())
	}
	return failure(class, "the team's admin client: "+err.Error())
}

func failure(class ErrorClass, message string) Answer {
	return Answer{Error: &AnswerError{Class: class, Message: oneLine(message)}}
}

// answerOf is a run's answer: on a failure its lines and class, and never its credential.
func answerOf(res apply.Result, err error) Answer {
	if err != nil {
		a := failure(errorClass(err), err.Error())
		if s, ok := errors.AsType[*apply.StateRefusal](err); ok && a.Error.Class == ClassState {
			a.Error.Handle, a.Error.State = s.Handle, s.State
		}
		a.Changed = res.Changed
		return a
	}
	a := Answer{OK: true, Changed: res.Changed, Handle: res.Handle, Credential: res.Credential, Notes: res.Notes}
	if a.Credential != nil {
		a.MainRoom = res.Rooms.Main
	}
	return a
}

// errorClass is the class whose exit code is C 3.3's for err.
func errorClass(err error) ErrorClass {
	if errors.Is(err, apply.ErrRetired) {
		return ClassRetired
	}
	if s, ok := errors.AsType[*apply.StateRefusal](err); ok && s != nil {
		return ClassState
	}
	code := ExitCodeOf(err)
	if code == ExitRefused {
		return ClassRefused
	}
	if code == ExitUnreachable {
		return ClassUnreachable
	}
	return ClassFailed
}

// teamFile is the args' `team.json`, which must be the request's team.
func teamFile(v proto.Value, id paths.TeamID) (declare.Team, error) {
	team, err := declare.DecodeTeamFile(v.Compact())
	if err != nil {
		return declare.Team{}, err
	}
	if team.ID != id {
		return declare.Team{}, fmt.Errorf("the team file is team %s, not %s", team.ID, id)
	}
	return team, nil
}

func memberRequest(op string, args map[string]proto.Value) (apply.MemberRequest, error) {
	mr := apply.MemberRequest{Op: op}
	var errs []error
	str := func(key string, into *string) {
		if v, given := args[key]; given {
			if v.Kind() != proto.KindString {
				errs = append(errs, fmt.Errorf("%s is not a string", key))
			}
			*into = v.Str()
		}
	}
	str(keyHandle, &mr.Handle)
	str(keyPrefix, &mr.Prefix)
	str(keyKind, &mr.Kind)
	str(keyCredential, &mr.Credential)
	if v, given := args[keyHumanText]; given {
		if v.Kind() != proto.KindBool {
			errs = append(errs, errors.New("human_text is not a boolean"))
		}
		mr.HumanText = v.Kind() == proto.KindBool && v.Bool()
	}
	if v, given := args[keySeat]; given {
		switch {
		case v.Kind() == proto.KindString && v.Str() == seatNext:
			mr.Next = true
		case v.Kind() != proto.KindInt || !paths.ValidLXCSeat(int(v.Int())):
			errs = append(errs, fmt.Errorf("seat is not a number from 1 to %d or %s", paths.MaxLXCSeat, seatNext))
		default:
			mr.Seat = int(v.Int())
		}
	}
	if v, given := args[keyAvoid]; given {
		avoid, err := avoidList(v)
		errs = append(errs, err)
		mr.Avoid = avoid
	}
	return mr, errors.Join(errs...)
}

// avoidList is an add's avoid: an array of at most apply.MaxAvoid distinct seat parts
// (SPEC-seat-add S15).
func avoidList(v proto.Value) ([]string, error) {
	if v.Kind() != proto.KindArray || len(v.Items()) > apply.MaxAvoid {
		return nil, fmt.Errorf("avoid is not an array of at most %d seat parts", apply.MaxAvoid)
	}
	var out []string
	for _, item := range v.Items() {
		if item.Kind() != proto.KindString || !proto.ValidSeat(item.Str()) || slices.Contains(out, item.Str()) {
			return nil, errors.New("avoid holds a value that is no seat part, or one twice")
		}
		out = append(out, item.Str())
	}
	return out, nil
}

func serveTeamApply(ctx context.Context, open Opener, id paths.TeamID, args map[string]proto.Value) Answer {
	in, err := declare.DecodeInput(args["input"].Compact())
	if err != nil {
		return failure(ClassFailed, "op team.apply input: "+err.Error())
	}
	if in.ID() != id {
		return failure(ClassFailed, fmt.Sprintf("op team.apply input is team %s, not %s", in.ID(), id))
	}
	g, err := declare.DecodeApproved(args["approved"].Compact(), id)
	if err != nil {
		return failure(ClassFailed, "op team.apply approved: "+err.Error())
	}
	key := args["reg_key"]
	if key.Kind() != proto.KindString {
		return failure(ClassFailed, "op team.apply reg_key is not a string")
	}
	o, err := open(ctx, id, in.Team.Port, key.Str())
	if err != nil {
		return openFailure(err)
	}
	d := o.Deps
	d.Approvals = carried{g}
	return answerOf(apply.Run(ctx, d, in))
}

// carried is the approval root read and carried in the request (n2d-D7).
type carried struct{ g declare.Gated }

func (c carried) Load(paths.TeamID) (*declare.Gated, error) { return &c.g, nil }
