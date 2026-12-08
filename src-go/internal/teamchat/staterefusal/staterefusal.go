// Package staterefusal reads teamchat-admin's refusal of `member add` by the roster state of the
// handle it was asked for (SPEC-seat-add S24): the error object of its failed document, of class
// state, read for its handle and state and never for its words. ccy's seat add (`internal/teams/
// seatadd`) reads a refusal through it, and teamchat-admin's own contract test pins that what the
// verb prints is what this package reads, so the reader lives with the document's producer.
//
// This package is teamchat's published API (Plan 00270 Task 1.3): another repository's code
// imports it, so a change to its exported names is a change to teamchat's API, made with its
// callers.
package staterefusal

import (
	"bytes"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/proto"
)

// class is teamchat-admin's error class of a refusal by the handle's state (admin.ClassState).
const class = "state"

// Refused is member add's refusal by the roster state of the handle it was asked for; State is ""
// for a handle that is no member. Its message is that of the failure it is wrapped around.
type Refused struct {
	Handle, State string
	err           error
}

func (r *Refused) Error() string { return r.err.Error() }
func (r *Refused) Unwrap() error { return r.err }

// Wrap is r carrying err as its message and cause, for a failure whose document it was read from.
func (r *Refused) Wrap(err error) *Refused {
	r.err = err
	return r
}

// Of is the state refusal teamchat-admin's failed document names, nil for any other document or
// none. The document holds no credential on a failure; it is read only for its error object.
func Of(stdout []byte) *Refused {
	e, found := errorObject(stdout)
	if !found {
		return nil
	}
	c, okClass := e.Get("class")
	handle, okHandle := e.Get("handle")
	state, okState := e.Get("state")
	if !okClass || !okHandle || !okState || c.Kind() != proto.KindString || c.Str() != class ||
		handle.Kind() != proto.KindString || state.Kind() != proto.KindString {
		return nil
	}
	return &Refused{Handle: handle.Str(), State: state.Str()}
}

// errorObject is the error object of a document on stdout; false when stdout is no JSON object or
// the object has none (a document that does not parse is no refusal, so the failure is reported
// as it is). A document holding a bundle (an issue whose status refresh failed after it) is never
// parsed, so its credential is copied into no string that clear cannot reach.
func errorObject(stdout []byte) (proto.Value, bool) {
	if bytes.Contains(stdout, []byte(`"bundle"`)) {
		return proto.Value{}, false
	}
	doc, err := proto.Parse(bytes.TrimRight(stdout, "\n"))
	if err != nil || doc.Kind() != proto.KindObject {
		return proto.Value{}, false
	}
	e, found := doc.Get("error")
	return e, found && e.Kind() == proto.KindObject
}
