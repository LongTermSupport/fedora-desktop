package proto

import "time"

// KeyKitAnnounce is `teamchat.kit_announce` (Plan 00002 Task 1.6a): a link's one quiet note, posted
// to the meta room when it starts, that names the kit level it runs. The object carries nothing but
// the `kit` every typed object carries, so there is no second field to read. The announce itself is
// the signal: a kit that predates it never posts one, so the host reads no announce from a seat's
// current run as a kit that cannot stand in.
const KeyKitAnnounce = "teamchat.kit_announce"

// The announce's period and freshness. A link posts it at start and again each KitAnnouncePeriod; the
// host reads one as a sign of the seat's current run only while it is no older than KitAnnounceFresh,
// three periods, by the homeserver's own timestamp. A seat restarted onto an older kit posts none, so
// its level is unknown within that bound and unknown is a refusal: the window in which a stale
// announce is believed is KitAnnounceFresh, and then it fails closed.
const (
	KitAnnouncePeriod = 10 * time.Minute
	KitAnnounceFresh  = 3 * KitAnnouncePeriod
)

// KitAnnounceContent is the announce's event content, quiet like a receipt's. It is refused `schema`
// when a receiver would not decode it.
func KitAnnounceContent() (Value, error) {
	content := Obj(M("msgtype", Str(MsgNotice)), M("body", Str("kit announce")), M(keyMentions, Obj()), M(KeyKitAnnounce, kitted([]Member{M("v", Int(WireMajor))})))
	if _, err := decodeSent(content, MetaKeys); err != nil {
		return Value{}, err
	}
	return content, nil
}

func decodeKitAnnounceObject(c *Content, obj Value) string {
	f := readFields(obj, ReasonSchema)
	if f.rule != "" || !onlyKeys(obj, "v", "kit") || !f.has("kit") || c.Kit < 1 {
		return ReasonSchema
	}
	return ""
}
