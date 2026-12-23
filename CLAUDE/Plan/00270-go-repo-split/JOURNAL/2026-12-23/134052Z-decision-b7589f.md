## 13:40 · decision · — — Extraction wrap-up: owners and next steps

The extraction wrap-up is [WRAPUP-extraction.md](../../WRAPUP-extraction.md): every one of the 38 tree rows still on F44 (a15e82858) and every leftover has a finisher, a seat role and a blocker.

- The one ruling that frees most is the owner's Q142 (section 1). The container-image commit gate counts src-go/go.mod, go.sum and vendor/modules.txt and the files/opt/claude-yolo copies as image inputs, while ccy-release-drift holds the label to the pin, so no bump can pass. It holds #736 (the ccc .git security fix), the kit v0.6.2 bump, Task 4.6 and Unit O. Recommended: option (a), narrow the gate to the files the image still reads (today vars/fzf-pin.yml).
- Three rows carry an owner choice: the gate (Q142), the private-repository route (#599/#681), and a pinned version against a range (issue 666). The rest are Proposals a coordinator can make.
- Rows that wait on a go-kit release: the seven QA plumbing trees (Unit Q).
