## 07:26 · action · —

R87's first limit fixed, and issue 444's open half built (ccy 3.124.515, container 2.84.515).

R87 lossless: the keeper held a signal as told once it handed it to the link, so a link restart
before the session took it lost it. Now the link sends a new control message, taken, once it is
done with a signal (delivered at the socket, rendered into a prompt, or never tellable), and the
keeper holds the signal and tells each link that becomes ready until then. Red first:
TestOperatorSignalIsHeldUntilTaken (the restarted link was never told; testconn timed out
waiting for the signal). The link's taken messages are pinned in the two link signal tests
(written beside the link change, not before it). Defect class: an acknowledgement taken at hand
off, not at delivery; no detector can tell a hand-off from a delivery, so none is written.

Issue 444's open half: conversation.ForHostSeats (the seats' own records, host kind, same
directory, transcript in the host's Claude home) and cc-run's hostConversation: a plain launch
adds --resume <id> and says so; --fresh is taken out; a person's own selector is left alone;
no record starts a new one; any other refusal is exit 64 before the take. Red first:
TestCCRunOnTeamchatResumesTheHostSeatsConversation (plain launch claude args lacked --resume).
Owner question recorded in REGISTER #444: should a never-used host seat refuse as ccy does?
