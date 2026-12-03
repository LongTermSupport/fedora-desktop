## 21:32 · action · — — R32: close takes a silent stdin as no note

R32 fixed. Decided: close's note is optional, so on a stdin that is not a terminal close waits
0.9 s (under the one-second notice) and then closes with no note, saying so in one stderr line.
Red first: `TestACloseOnASilentStdinClosesWithNoNote` hung, since no 0.9 s wait was armed. Green
after `readNote` read through `readStdinWithin` with that bound and took the silence as no note.
Defence Before Fix: whether an input is optional is a fact about the verb; no detector can say
it. The only other optional note (bump's) is a flag. ccy 3.124.155, container 2.84.131.
