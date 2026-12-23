## 10:21 · decision · —

Coordinator decisions, 7 Dec. The owner noticed that the extraction had not moved since 5 Dec. The open items blocking it are settled here.

1. Q8 and Q9 take their recommended answers under the owner's standing rule ("answer threads with recommended unless controversial"):

   - teamchat lives apart from ccy (the owner already created the repositories apart);
   - ccy is extracted first with no behaviour change, and contained mode comes after.

2. `internal/helpcheck`, left for the coordinator by the 4 Dec decision entry:

   - Each repository keeps its own help table and checks it in its own CI: fedora-desktop's commands here, teamchat's in lts-agentic-teamchat (its Task 3.3, the help-detector stage), and ccy's in lts-agentic-ccy.
   - The checker itself is generic. It moves to the kit with the kit's extraction, and each repository calls it with its own table.
   - Until the kit's v0.1.0, nothing is cut: helpcheck's imports of `teamchat/admin` and `teamchat/loadgen` stay ratchet rows (`taskHelpTables`). They go when teamchat's commands leave this repository.
   - The owner-approved `notOurs` list of Plan 00269 moves with the table it belongs to (teamchat's).
   - This blocks nothing in the extraction's first step (kit).
