## 05:45 · action · —

R94, the empty-page stop, by Defence Before Fix.

- Class: a Matrix /messages read ended on a page with no events. Hazard: a page with no events
  and an end token has more beyond it, so the read stops short and says nothing.
- Detector: project_empty_page_end (go/analysis). It expresses the shape the instances share,
  an empty-chunk test in one condition with the page's end token, plus an empty chunk alone
  breaking a loop. Red on its fixture (5 findings) and on the tree through the driver over
  ./internal/... with heard.go as it was through -overlay (8 findings: heard, fill, buildBack,
  newerThan, LatestOwn, traffic readRoom, restore roomEvents, v1 history). Registered in All(),
  so the Go gate's analyzers stage blocks it.
- Each reader red first with an empty page with an end token answered first (fakehs Fault for
  teamsync; canned fakes elsewhere), then green with the end token alone deciding. The questions
  build's red was a build that never ended (backing off on "holds no event"). The restore read,
  unbounded, also refuses a page whose end is its from; v1 already ended there, and its paging
  test now counts one more page for an empty room.
- Not checked: whether Tuwunel sends such a page; fakehs omits end on an empty page.
- Side fault fixed: the rules package's isZero panicked on a non-integer constant
  (constant.Int64Val on ""), found when the new rule asked it about page.End == "".
