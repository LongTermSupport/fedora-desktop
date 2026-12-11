package cli

import "strings"

// statusNotes is help status's definitions (Plan 00265 R71, Plan 00267 C5-C7): each count of the
// team record, then each state of a send's receipt record. A count is since the link started.
func statusNotes() string {
	lines := []string{
		"    the team record's counts, since the link started (each drop's id and reason is in the session's link.log; teamchat dropped lists the drops addressed to this member):",
		"      ignored: events judged and not shown, not for this member (another's message, an own echo, a kind it does not show)",
		"      dropped: events refused by a check (sender, schema, provenance, stale, ...); dropped_by splits them by reason",
		"      dropped_by: the dropped count by reason, an object",
		"      unheard: a human's posts no agent could read (not text, empty, or addressed to no agent)",
		"      gaps: sync answers the homeserver cut short, whose skipped events were read again",
		"      redacted: events withdrawn by their sender after they arrived",
		"      seen_twice: items recv had shown that a missing delivery found again",
		"      unsent: queued sends the current roster refused when they were posted",
		"      human_over_limit: a team human's posts delivered past the per-sender rate (a human is never held back)",
		"      deliveries: deliveries that woke the session, each one model turn; a delivery of facts alone is not counted",
		"      delivered_items: the items those deliveries carried; delivered_items over deliveries is the messages one turn answers",
		"    the team record's trust:",
		"      trusted: main is verified and its roster is held",
		"      untrusted: main was refused: it failed its check",
		"      unverified: main is not checked yet",
		"    each room record's state (check names the failed check, or the errcode of a refused join):",
		"      joined: the room is joined (reports: and verified, or not yet checked)",
		"      absent: the roster names no such room",
		"      not-coordinator: questions, for a member that is not the coordinator, which does not join it",
		"      awaiting-invite: questions, the join was refused 403: not invited yet",
		"      left: questions, this member left or was kicked while the roster still names it",
		"      building: questions, joined and verified, its index not yet read to the head",
		"      ready: questions, joined, verified and its index at the head",
		"      joining: reports or meta, the join is not answered yet",
		"      refused: reports or meta, the join was refused",
		"      untrusted: the room fails its check, or (questions) an invite still absent after 300 s",
		"    each member record's presence, the homeserver's Matrix presence of its account (display, not proof of liveness):",
		"      online: its link's sync is running, whether its session is busy or waiting",
		"      unavailable: its link stopped with no clean end (a crash or a kill, not idle) and has not synced for about two minutes; offline follows a minute later",
		"      offline: its link ended cleanly, or was unavailable for a minute",
		"      unknown: none recorded, or the read failed",
		"      present: true for online alone",
		"    status <event-id> prints a receipt record per addressee of a send of this member's, read from the meta room, which only the team's agents are in (reports holds reports only, for the humans); --all-open every send not yet delivered, bounced or recorded. Its state:",
		"      delivered: the addressee's session read it (proven in its transcript, or by recv)",
		"      held: it waits at the addressee, reason absent, missing, rate, budget, full or a forge check",
		"      bounced: the addressee dropped it, with the reason; its teamchat dropped lists it",
		"      recorded: an answer the addressee recorded and did not show",
		"      none: no receipt yet; kit is the addressee's kit as last seen (null not seen, 0 an older kit), and confirmable false means an older kit that posts no receipt: accepted, cannot confirm",
	}
	return strings.Join(lines, "\n") + "\n"
}

// questionsNotes is help questions' account of --digest (Plan 00271): what it posts, its parts
// and its refusals.
func questionsNotes() string {
	lines := []string{
		"    --digest posts the questions waiting on the humans to the reports room, nothing beyond the headline of each: one line per question with its name, age, the seats it is for, its headline and the link to its thread behind the words \"open thread\", https://matrix.to/#/<questions room id>/<question id>?via=<server>",
		"      one report when it fits, else numbered parts (1/N after the headline), split between lines and never cut; a sent record per part; nothing waiting posts nothing",
		"      every part's limits are checked before the first posts, and a refusal of any part posts nothing:",
		"      10 body: one question's line is longer than a report holds, or the parts are more than the team's reports an hour or its send_burst; 14 report-rate: the hour's reports left cannot take every part; 14 rate: the send rate cannot take every part now; 15 duplicate: a part was posted in the last minute",
		"      a part refused after others were posted ends the verb with its refusal, after the sent records of those posted",
	}
	return strings.Join(lines, "\n") + "\n"
}

// runNotes is help run's account of --resume-recorded (issue 533): resume happens only with it.
func runNotes() string {
	return "    --resume-recorded: resume the conversation the seat recorded last (claude --resume <id>). " +
		"Without it every launch starts a fresh conversation: run never resumes on its own. " +
		"A launcher that should behave as the session unit does (which passes it) must pass it too. " +
		"When no usable record or transcript is found the session still starts, fresh, " +
		"and one line on stderr says so and why (keeper.log has the same reason)\n"
}

// recvNotes is help recv's and help wait's definition of the receipt records they print (Plan
// 00267 Task 7.2).
func recvNotes() string {
	return "    after the items come the receipts of this member's own sends not yet read, one receipt record per addressee " +
		"(the record status <event-id> prints; teamchat help status defines its states); they ride only beside items, " +
		"never on their own, and are marked read once the records arrived\n"
}
