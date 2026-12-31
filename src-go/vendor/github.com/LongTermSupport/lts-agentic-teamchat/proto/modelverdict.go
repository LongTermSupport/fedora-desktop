package proto

import (
	"fmt"
	"regexp"
	"slices"
	"time"
)

// KeyModelVerdict is `teamchat.model_verdict` (Plan 00003 Task 3.3): a seat's link posts the model
// verdict its keeper judged to the meta room, so the host's tick can read it. It is an event of its
// own and not a key of the kit announce: the announce carries the standby facts and its decoder is
// strict, so a receiver that predates this kind drops this event alone and the announce is as it was.
const KeyModelVerdict = "teamchat.model_verdict"

// MaxModelVerdictWord bounds a verdict's word.
const MaxModelVerdictWord = 20

// ModelVerdictFresh is how long a verdict event is believed, by the homeserver's own timestamp on the
// event: three announce periods. An older one decides nothing.
const ModelVerdictFresh = 3 * KitAnnouncePeriod

// ModelVerdictPoll is how often a seat's keeper judges the model. The link believes a verdict stamped
// ahead of its own clock by no more than this, the one poll between the keeper's stamp and the
// link's reading of it.
const ModelVerdictPoll = 5 * time.Second

// The words a model verdict event carries (Plan 00003 Task 3.3 unit 3b): the first three are the
// keeper's own judgement, the last two the link's word of its own sight of the keeper's file. They are
// the one closed set: the link, the poster and the host take every word from here.
const (
	ModelVerdictOK         = "ok"
	ModelVerdictUnverified = "unverified"
	ModelVerdictBelow      = "below"
	// ModelVerdictUnreadable is a verdict file that is there and cannot be read.
	ModelVerdictUnreadable = "unreadable"
	// ModelVerdictStale is a verdict file older than ModelVerdictFresh, or further ahead than the
	// slack allows: a keeper that stopped refreshing it.
	ModelVerdictStale = "stale"
)

// ModelVerdictWords is the closed set of words, in a stable order.
func ModelVerdictWords() []string {
	return []string{ModelVerdictOK, ModelVerdictUnverified, ModelVerdictBelow, ModelVerdictUnreadable, ModelVerdictStale}
}

// ModelVerdictKnown is whether word is one of the closed set. A word outside it is a valid event that
// decides nothing.
func ModelVerdictKnown(word string) bool {
	return slices.Contains(ModelVerdictWords(), word)
}

// ModelVerdictIsProblem is whether word is one the host says a problem for: a verdict it cannot rely
// on, said by the link of its own sight.
func ModelVerdictIsProblem(word string) bool {
	return word == ModelVerdictUnreadable || word == ModelVerdictStale
}

// modelVerdictWordRe is a verdict's word: lower-case words joined by hyphens, never prose. A word the
// reader does not know is still a valid event; the decision that reads it treats it as no verdict.
var modelVerdictWordRe = regexp.MustCompile(`^[a-z][a-z-]*$`)

// ModelVerdict is `teamchat.model_verdict`'s object: the one word of the keeper's verdict.
type ModelVerdict struct {
	State string
}

// ModelVerdictWordForm is whether word is a verdict's word as the event may carry it.
func ModelVerdictWordForm(word string) bool {
	return len(word) <= MaxModelVerdictWord && modelVerdictWordRe.MatchString(word)
}

// ModelVerdictContent is the verdict event's content for one word, quiet like an announce's. A word
// that is not a bounded lower-case word is refused here, so a link never posts what a receiver
// would refuse.
func ModelVerdictContent(state string) (Value, error) {
	if !ModelVerdictWordForm(state) {
		return Value{}, fmt.Errorf("proto: %q is not a model verdict's word: lower-case words joined by hyphens, at most %d bytes", state, MaxModelVerdictWord)
	}
	content := Obj(M("msgtype", Str(MsgNotice)), M("body", Str("model verdict")), M(keyMentions, Obj()), M(KeyModelVerdict, kitted([]Member{M("v", Int(WireMajor)), M("state", Str(state))})))
	if _, err := decodeSent(content, MetaKeys); err != nil {
		return Value{}, err
	}
	return content, nil
}

func decodeModelVerdictObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	state := f.str("state", true, ReasonSchema)
	if f.rule != "" || !onlyKeys(obj, "v", "state", "kit") || !f.has("kit") || c.Kit < 1 || !ModelVerdictWordForm(state) {
		return ReasonSchema
	}
	c.ModelVerdict = ModelVerdict{State: state}
	return ""
}
