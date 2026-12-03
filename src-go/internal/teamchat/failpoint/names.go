// Package failpoint is the member's named crash points (Plan 00209 SPEC-n3 gap 9, PT1): Hit
// at a point in the keeper or the link, and, in a build with the busfailpoints tag, a point
// named in TEAMCHAT_FAILPOINTS (a comma list) ends its own process with SIGKILL there, as a
// crash would. Without the tag Hit is an empty function the compiler removes, and a gate test
// holds that a release build of teamchat holds no point's name.
//
// Each slice adds the points of the code it builds; this file is the one list.
package failpoint

// Name is a failpoint's name.
type Name string

// n3c's points: PT1's list, and n3c-D2's crash after a judged batch and before its write.
const (
	KeeperLinkWriting           Name = "keeper-link-writing"
	LinkInRemove                Name = "link-in-remove"
	LinkAfterRemoveAnswered     Name = "link-after-remove-answered"
	LinkAfterHandOut            Name = "link-after-hand-out"
	LinkWhileHanded             Name = "link-while-handed"
	KeeperBeforeStoreDelete     Name = "keeper-before-store-delete"
	LinkMidEndSends             Name = "link-mid-end-sends"
	KeeperBeforeEnd             Name = "keeper-before-end"
	LinkAfterJudgeBeforePersist Name = "link-after-judge-before-persist"
)

// n3d's points (n3d-D16): either side of a send's PUT, so the restart re-send is proven on both.
const (
	LinkAfterChargeBeforeSend Name = "link-after-charge-before-send"
	// LinkAfterSendBeforeRecord is PT1's "after a send's PUT before its answer is recorded".
	LinkAfterSendBeforeRecord Name = "link-after-send-before-record"
)

// n3e's points (gap 9, PT1's list): a delivery between the inbox's auth and the awaiting
// entry's write, between that write and the user line, between the user line and `written:
// "yes"`; between two stores' writes of recv's hand-out, Ack or Return (n3e-D8); and the link
// after a `missing` is persisted.
const (
	LinkAfterAuth          Name = "link-after-auth"
	LinkAfterAwaiting      Name = "link-after-awaiting"
	LinkAfterUserLine      Name = "link-after-user-line"
	LinkBetweenStoreWrites Name = "link-between-store-writes"
	LinkAfterMissing       Name = "link-after-missing"
)

// Plan 00267 Task 6.3's points: either side of an owed receipt's post in the reports room, the
// first after its drop-ledger entry and owed receipt are written, so a restart is proven to post
// exactly one receipt on both.
const (
	LinkBeforeOwedPost            Name = "link-before-owed-post"
	LinkAfterOwedPostBeforeRecord Name = "link-after-owed-post-before-record"
)
