package plancoherence

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// planRoot holds the plan folders.
const planRoot = "CLAUDE/Plan"

// planFile is the one file name judged.
const planFile = "PLAN.md"

// cancelledDir holds abandoned plans: their open boxes are work that was never going to be done.
// Skipping them is what the rule means (an open box in a cancelled plan agrees with the plan's
// status), not a way to hide a red result.
const cancelledDir = "Cancelled"

// deferredWord is the word that says a task is parked, not waiting to be done.
const deferredWord = "DEFERRED"

// boxLine matches a markdown checkbox line: indent, box, then the body.
var boxLine = regexp.MustCompile(`^( *)- \[([ xX])\] (.*)$`)

// taskID matches the bold label that numbers a task: **Task 3.1** or **Task 10.4.2**.
var taskID = regexp.MustCompile(`^\S*\s*\*\*Task ([0-9]+(?:\.[0-9]+)*)\*\*`)

// stateIcons mark a box that is deliberately neither done nor plain open: in progress, blocked on
// a person or the host, parked. A done parent over one of these is a stated state, not a tick error.
var stateIcons = []string{"🔄", "🚫", "⏸"}

// fence opens or closes a fenced code block.
var fence = regexp.MustCompile("^ *(```|~~~)")

// result is what a scan found: the plans examined, each finding as the text that is printed for
// it, and the reasons the run could not complete.
type result struct {
	examined int
	findings []string
	problems []string
}

// item is one checkbox of a plan.
type item struct {
	line   int
	indent int
	id     string
	done   bool
	open   bool
	body   []string
	text   string
}

// scan judges every PLAN.md under the plan root, active and Completed alike; Cancelled plans are skipped.
func scan(fsys fs.FS) result {
	var r result
	err := fs.WalkDir(fsys, planRoot, func(p string, d fs.DirEntry, walkErr error) error {
		switch {
		case walkErr != nil:
			r.problems = append(r.problems, fmt.Sprintf("cannot read %s: %v", p, walkErr))
			return fs.SkipDir
		case d.IsDir() && d.Name() == cancelledDir:
			return fs.SkipDir
		case d.Type().IsRegular() && path.Base(p) == planFile:
			src, err := fs.ReadFile(fsys, p)
			if err != nil {
				r.problems = append(r.problems, fmt.Sprintf("cannot read %s: %v", p, err))
				return nil
			}
			r.examined++
			r.findings = append(r.findings, judgePlan(p, string(src))...)
		}
		return nil
	})
	if err != nil {
		r.problems = append(r.problems, fmt.Sprintf("cannot read %s: %v", planRoot, err))
	}
	return r
}

// judgePlan returns the findings of one PLAN.md, in line order.
func judgePlan(file, src string) []string {
	items := parseItems(src)
	var out []string
	for i, it := range items {
		if it.done {
			if kids := openChildren(items, i); len(kids) > 0 {
				out = append(out, fmt.Sprintf("%s:%d: %s is ticked but %s still open. Fix: tick the child if it is delivered, "+
					"re-open the parent if it is not, or delete a stale child (edit PLAN.md in place)",
					file, it.line, it.label(), describeLines(kids)))
			}
		}
		if it.open && slices.ContainsFunc(it.body, func(l string) bool { return strings.Contains(strings.ToUpper(l), deferredWord) }) {
			out = append(out, fmt.Sprintf("%s:%d: %s is an open box whose body says %s. Fix: a parked task is not outstanding work; "+
				"move it out of the task list (to Non-Goals or a follow-up plan) or drop the word if it is live",
				file, it.line, it.label(), deferredWord))
		}
	}
	return out
}

// label names an item for a message.
func (it item) label() string {
	if it.id != "" {
		return "Task " + it.id
	}
	return fmt.Sprintf("%q", truncate(it.text))
}

// truncate shortens a task text for a message.
func truncate(s string) string {
	const limit = 60
	r := []rune(s)
	if len(r) > limit {
		return string(r[:limit]) + "..."
	}
	return s
}

// describeLines says which child lines are open.
func describeLines(kids []int) string {
	nums := make([]string, len(kids))
	for i, k := range kids {
		nums[i] = fmt.Sprint(k)
	}
	if len(kids) == 1 {
		return "its child at line " + nums[0] + " is"
	}
	return "its children at lines " + strings.Join(nums, ", ") + " are"
}

// openChildren returns the lines of the open children of items[i]: the checkboxes indented under
// it, and every task whose number extends its number (Task 3.1.1 under Task 3.1).
func openChildren(items []item, i int) []int {
	parent := items[i]
	var kids []int
	for j := i + 1; j < len(items) && items[j].indent > parent.indent; j++ {
		if items[j].open {
			kids = append(kids, items[j].line)
		}
	}
	if parent.id != "" {
		for j, it := range items {
			if j != i && it.open && strings.HasPrefix(it.id, parent.id+".") {
				kids = append(kids, it.line)
			}
		}
	}
	slices.Sort(kids)
	return slices.Compact(kids)
}

// parseItems reads the checkboxes outside fenced code. A box is done when ticked and not marked
// with the open icon, or marked with the done icon and not ticked-against; a box at odds with its
// icon is neither done nor open. An item's body is its own line and the lines indented under it
// up to the next checkbox or unindented line.
func parseItems(src string) []item {
	var items []item
	inFence := false
	for n, line := range strings.Split(src, "\n") {
		if fence.MatchString(line) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if m := boxLine.FindStringSubmatch(line); m != nil {
			items = append(items, newItem(n+1, m))
			continue
		}
		if len(items) == 0 {
			continue
		}
		last := &items[len(items)-1]
		if indentOf(line) > last.indent && strings.TrimSpace(line) != "" {
			last.body = append(last.body, line)
		}
	}
	return items
}

// newItem builds an item from a checkbox match.
func newItem(line int, m []string) item {
	it := item{line: line, indent: len(m[1]), text: m[3], body: []string{m[3]}}
	if id := taskID.FindStringSubmatch(m[3]); id != nil {
		it.id = id[1]
	}
	ticked := m[2] != " "
	doneIcon, openIcon := strings.HasPrefix(m[3], "✅"), strings.HasPrefix(m[3], "⬜")
	switch {
	case ticked && openIcon, !ticked && doneIcon:
	default:
		it.done = ticked
		it.open = !ticked && !slices.ContainsFunc(stateIcons, func(i string) bool { return strings.HasPrefix(m[3], i) })
	}
	return it
}

// indentOf counts leading spaces; a line that is not indented ends a checkbox's body.
func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }
