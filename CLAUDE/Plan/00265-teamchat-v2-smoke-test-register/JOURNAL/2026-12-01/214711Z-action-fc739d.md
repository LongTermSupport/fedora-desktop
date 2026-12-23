## 21:47 · action · R24 — R24: a forge refusal names a push not yet shown

R24 fixed. The forge answers provenance both for a commit it knows but does not show reached
from a proving branch and for a branch it does not find; straight after a push either can be
the forge's lag, which the check cannot tell from a real failure. Decided: no retry in the send
(it runs inside the op's deadline, and a wait would delay every real refusal); both forge
refusals now say what the forge did not show and that a push seconds old may not show yet.
Red first: `TestAForgeRefusalNamesAPushNotYetShown`. Defence Before Fix: which causes a check
confuses is meaning, so no rule; the other forge outcomes have one cause each. ccy 3.124.159,
container 2.84.135.
