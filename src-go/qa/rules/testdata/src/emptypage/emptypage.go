// Package emptypage stands for the readers of a room's /messages pages.
package emptypage

import "encoding/json"

// Page stands for matrix.MessagesPage: End is empty when the server sent none.
type Page struct {
	Chunk []json.RawMessage
	Start string
	End   string
}

// RawPage is a page as the v1 migration decodes it, with pointer fields.
type RawPage struct {
	Chunk *[]json.RawMessage
	End   *string
}

// Batch has a Chunk and an End but is no page: it is not judged.
type Batch struct {
	Chunk []byte
	Count int
}

func next(string) Page { return Page{} }

func nextRaw(string) RawPage { return RawPage{} }

// Heard is the originating shape: the read ends on an empty page as on a missing end.
func Heard() {
	from := ""
	for range 10 {
		page := next(from)
		if page.End == "" || len(page.Chunk) == 0 { // want `an empty page decides where a /messages read ends \(project_empty_page_end\)`
			break
		}
		from = page.End
	}
}

// Fill assigns the decision.
func Fill() bool {
	from, done := "", false
	for range 10 {
		page := next(from)
		if done = page.End == "" || len(page.Chunk) == 0; done { // want `an empty page decides where a /messages read ends \(project_empty_page_end\)`
			break
		}
		from = page.End
	}
	return done
}

// Builder reads on only from a page that held events.
func Builder() string {
	page := next("")
	if page.End != "" && len(page.Chunk) > 0 { // want `an empty page decides where a /messages read ends \(project_empty_page_end\)`
		return page.End
	}
	return ""
}

// Migration is the pointer form, with the chunk tested first.
func Migration() {
	from := ""
	for {
		page := nextRaw(from)
		if len(*page.Chunk) == 0 || page.End == nil || *page.End == from { // want `an empty page decides where a /messages read ends \(project_empty_page_end\)`
			break
		}
		from = *page.End
	}
}

// Split tests the empty chunk on its own, and breaks.
func Split() {
	from := ""
	for range 10 {
		page := next(from)
		if len(page.Chunk) == 0 { // want `an empty page decides where a /messages read ends \(project_empty_page_end\)`
			break
		}
		if page.End == "" {
			break
		}
		from = page.End
	}
}

// ByEnd is the fix: only a missing end token ends the read.
func ByEnd() {
	from := ""
	for range 10 {
		page := next(from)
		if page.End == "" {
			break
		}
		from = page.End
	}
}

// Keep keeps a page that held events; that decides nothing about the read's end.
func Keep() []json.RawMessage {
	page := next("")
	var kept []json.RawMessage
	if len(page.Chunk) > 0 {
		kept = page.Chunk
	}
	return kept
}

// Forward stands for matrix.Forward: a function that names it reads forwards.
const Forward = "f"

func nextDir(string, string) Page { return Page{} }

// Head handles an empty forward page as the head: a forward read's head is its empty page.
func Head() string {
	page := nextDir("", Forward)
	if len(page.Chunk) == 0 {
		return page.Start
	}
	return page.End
}

// Older stops on an older event or an empty page, the end token tested elsewhere.
func Older(older bool) {
	from := ""
	for range 10 {
		page := next(from)
		if older || len(page.Chunk) == 0 { // want `an empty page decides where a /messages read ends \(project_empty_page_end\)`
			break
		}
		from = page.End
	}
}

// Newest returns on an empty page: the room is said to have no event.
func Newest() (json.RawMessage, bool) {
	page := next("")
	if len(page.Chunk) < 1 { // want `an empty page decides where a /messages read ends \(project_empty_page_end\)`
		return nil, false
	}
	return page.Chunk[0], true
}

// NotAPage tests a struct that is no page.
func NotAPage(b Batch) bool {
	return b.Count == 0 || len(b.Chunk) == 0
}
