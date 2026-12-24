## 09:40 · decision · — — Task 2.3: how the plays read a lock

Decisions made while building Task 2.3, with the reason for each:

- A play names the tool's pin file in the lookup, not the tool's name. Whatever finds a play's inputs from its text then still sees the pin.
- The first lock entry of a host is made from today's pin only when every installed file is the pinned one. Anything else on the host is unknown, so every verb stops and says to run the play first.
- teamchat's pin names a source tree and no commit. So only an entry made from a pin may lack a commit; one from a release never may.
- A tool of which only some programs are there is an error, not an absent tool.
- A ccy release whose manifest lacks a part is passed over by name, and the newest whole release is taken. Before this, one bad release stopped every update.
- A file that sets no switch counts as off for the update command, which then changes nothing. The plays refuse such a file, because a misspelt switch must not look like a choice.
- The reader names both pins, so a change to teamchat's pin now makes the consumer's play run again too. That is one harmless extra run; an exemption for it was not made.
