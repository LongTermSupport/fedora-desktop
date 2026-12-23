## 12:23 · correction · 12:23

Correction of the DBF follow-up entry above: class 2's 54 first-sweep findings were 46 fixed in the
code (four groups, test first), six that were the rule's own gaps (a generic `errors.AsType` call
not seen as examining the error, a multi-line usage text counted as a claim), fixed in the rule with
a fixture each, and two left, the pair in keeper/seats.go (`:234` still flagged, `:254` no longer
flagged because it examines the error to pick the decode refusal while the rest still folds). The
entry said 53 fixed in the code; that was wrong. The commit message of e2b480cb7 repeats the wrong
count ("52", "53 of its 54"): a commit cannot be amended here, so this entry is the record.
