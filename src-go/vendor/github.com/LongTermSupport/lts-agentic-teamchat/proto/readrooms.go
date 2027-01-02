package proto

// KindOf is the comms kind of the account user in a team that declares the channel: the reader is
// mail-in, the sender mail-out, the room seat the room seat, anyone else, and every user of a team
// that declares nothing, an ordinary seat ("").
func (c Comms) KindOf(user string) string {
	switch user {
	case "":
		return ""
	case c.Reader:
		return PurposeMailIn
	case c.Sender:
		return PurposeMailOut
	case c.RoomSeat:
		return KindRoomSeat
	}
	return ""
}

// ReadPurposes is the rooms whose events a seat of this comms kind is delivered, in the order the
// purposes are named elsewhere (Plan 00024 Task 1.6). An ordinary seat, whose bundle names no
// kind, reads the team's rooms; a mail account reads its one room; the room seat reads mail-in and
// meta alone, never main, so the team's traffic does not reach a model that also reads text an
// outsider steers. A kind nobody defined reads nothing: a seat the code does not know is not one
// to deliver to.
func ReadPurposes(kind string) []string {
	switch kind {
	case "":
		return Purposes()
	case PurposeMailIn, PurposeMailOut:
		return []string{kind}
	case KindRoomSeat:
		return []string{PurposeMailIn, PurposeMeta}
	}
	return nil
}
