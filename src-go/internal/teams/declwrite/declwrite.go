// Package declwrite is the writer of the v2 declarations in the host's host_vars file: the
// top-level teamchat_teams, teamchat_lxc_members and teamchat_element_teams blocks (the last only
// so a team taken down can lose its entry), edited as entries (one added,
// changed or removed) and put back into the file's text (Plan 00282 Task 2.6, DESIGN-v2-C-host.md
// 3.8). It owns no YAML text editor: internal/hostvars gives the block replace, the other keys'
// comparison and the atomic write that keeps the file's mode, the same discipline vault-list and
// setup-rclone use.
//
// An edit commits only when (1) the file as it is already reads as a valid declaration, (2) the
// edited text reads as one through the declaration's own reader (the checks the play's
// `declare check` makes, the machine's-hostname site check included), (3) read back as YAML it
// holds the entries that were meant and every other top-level key as before, and (4) the file is
// byte for byte what the edit started from. That last check is compare-then-rename, not a lock:
// a writer that slips in between the compare and the rename is lost, so the wizards write in a
// hold of the play lock (ops.Locked), the lock the other ccy-teams declaration writers take. It never creates the file, never writes
// teamchat_approve_teams and never changes a coordinator on its own: a coordinator is an entry
// field the caller sets, and the approval is a separate step.
//
// A comment inside a block the edit rewrites may move or go with the entry it sat in; comments
// and every line outside the two blocks stay as written.
package declwrite

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/hostvars"
	teamhv "github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/declare/hostvars"
	"github.com/LongTermSupport/fedora-desktop/src-go/internal/teamchat/paths"
)

const (
	keyTeams = paths.HostVarTeams
	keyLXC   = paths.HostVarLXCMembers
	keyElem  = paths.HostVarElementTeams

	tagStr  = "!!str"
	tagInt  = "!!int"
	tagBool = "!!bool"
	tagMap  = "!!map"
	tagSeq  = "!!seq"

	keyTeam = "team"
)

// Writer edits the host_vars file at Path.
type Writer struct {
	Path string
	// Hostname is the machine's hostname, which a declared site may not spell
	// (declare.MachineHostname in production).
	Hostname func() (string, error)
	// Dropped, when set, is told which comments of the three blocks (a comment on a block's key
	// line, or inside it) the rewrite did not keep, before anything is written.
	Dropped func(comments []string)
}

// Doc is the three blocks as entries, as the edit sees them.
type Doc struct {
	teams, lxc, element []*yaml.Node
}

// Entry is one mapping of a block, edited in place.
type Entry struct{ node *yaml.Node }

// NewEntry is an empty entry, to fill and add.
func NewEntry() Entry { return Entry{node: &yaml.Node{Kind: yaml.MappingNode, Tag: tagMap}} }

// Edit applies edit to the declarations and, when it changed them, writes them back. changed is
// false when the edit left the entries as they were (nothing is written). An error from edit,
// or any refusal in the package doc, writes nothing.
func (w Writer) Edit(edit func(*Doc) error) (bool, error) {
	data, out, changed, err := w.prepare(edit)
	if err != nil || !changed {
		return false, err
	}
	again, err := os.ReadFile(filepath.Clean(w.Path))
	if err != nil {
		return false, fmt.Errorf("read the host_vars again: %w", err)
	}
	if !bytes.Equal(again, data) {
		return false, fmt.Errorf("the host_vars %s changed while it was being edited; nothing was written, so edit again", w.Path)
	}
	if err := hostvars.WriteKeepingMode(w.Path, []byte(out)); err != nil {
		return false, err
	}
	return true, nil
}

// Check is every judgement of Edit with no write: nil when Edit of the same edit would commit
// (or change nothing).
func (w Writer) Check(edit func(*Doc) error) error {
	_, _, _, err := w.prepare(edit)
	return err
}

// prepare is the file as read, the text the edit makes of it and whether that differs, judged.
func (w Writer) prepare(edit func(*Doc) error) (data []byte, out string, changed bool, err error) {
	if w.Hostname == nil {
		return nil, "", false, errors.New("the declaration writer has no hostname source to check a site against")
	}
	data, err = os.ReadFile(filepath.Clean(w.Path))
	if err != nil {
		return nil, "", false, fmt.Errorf("read the host_vars: %w", err)
	}
	if _, err = teamhv.Read(data); err != nil {
		return nil, "", false, fmt.Errorf("the host_vars %s is not a valid declaration, so it is not edited: %w", w.Path, err)
	}
	top, err := hostvars.TopMapping(data)
	if err != nil {
		return nil, "", false, fmt.Errorf("the host_vars %s: %w", w.Path, err)
	}
	doc := &Doc{teams: copies(entriesOf(top, keyTeams)), lxc: copies(entriesOf(top, keyLXC)), element: copies(entriesOf(top, keyElem))}
	if err = edit(doc); err != nil {
		return nil, "", false, err
	}
	out, changed, err = rewrite(string(data), top, map[string][]*yaml.Node{keyTeams: doc.teams, keyLXC: doc.lxc, keyElem: doc.element})
	if err != nil || !changed {
		return nil, "", false, err
	}
	dropped, err := w.judge(top, out, doc)
	if err != nil {
		return nil, "", false, err
	}
	if len(dropped) > 0 && w.Dropped != nil {
		w.Dropped(dropped)
	}
	return data, out, true, nil
}

// rewrite puts each block whose entries differ from the file's into the text.
func rewrite(text string, top *yaml.Node, blocks map[string][]*yaml.Node) (string, bool, error) {
	lines := hostvars.SplitLines(text)
	changed := false
	for _, key := range []string{keyTeams, keyLXC, keyElem} {
		entries := blocks[key]
		if sameList(entriesOf(top, key), entries) && (hostvars.TopValue(top, key) != nil || len(entries) == 0) {
			continue
		}
		block, err := render(key, entries)
		if err != nil {
			return "", false, err
		}
		lines = hostvars.ReplaceBlock(lines, key, block)
		changed = true
	}
	return strings.Join(lines, ""), changed, nil
}

// judge refuses edited text that is not a valid declaration or does not read back as meant; it
// answers the comments of the blocks that the text no longer holds.
func (w Writer) judge(before *yaml.Node, out string, doc *Doc) ([]string, error) {
	refused := "the edited declaration is refused, so nothing was written: %w"
	d, err := teamhv.Read([]byte(out))
	if err != nil {
		return nil, fmt.Errorf(refused, err)
	}
	if err := d.CheckSites(w.Hostname); err != nil {
		return nil, fmt.Errorf(refused, err)
	}
	after, err := hostvars.TopMapping([]byte(out))
	if err != nil {
		return nil, fmt.Errorf("the edited host_vars does not read back as YAML, so nothing was written: %w", err)
	}
	if err := hostvars.SameOthers(before, after, keyTeams, keyLXC, keyElem); err != nil {
		return nil, fmt.Errorf("the edited host_vars read back differently outside the declarations, so nothing was written: %w", err)
	}
	if !sameList(entriesOf(after, keyTeams), doc.teams) || !sameList(entriesOf(after, keyLXC), doc.lxc) ||
		!sameList(entriesOf(after, keyElem), doc.element) {
		return nil, errors.New("the edited declarations read back differently than meant, so nothing was written")
	}
	return lost(blockComments(before), blockComments(after)), nil
}

// blockComments are the comments on the three blocks' keys and inside them.
func blockComments(top *yaml.Node) []string {
	var out []string
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		for _, c := range []string{n.HeadComment, n.LineComment, n.FootComment} {
			for _, l := range strings.Split(c, "\n") {
				if l = strings.TrimSpace(l); l != "" {
					out = append(out, l)
				}
			}
		}
		for _, k := range n.Content {
			walk(k)
		}
	}
	for i := 0; i+1 < len(top.Content); i += 2 {
		if k := top.Content[i].Value; k == keyTeams || k == keyLXC || k == keyElem {
			walk(top.Content[i])
			walk(top.Content[i+1])
		}
	}
	return out
}

// lost are the comments of before that after no longer holds, each counted.
func lost(before, after []string) []string {
	var gone []string
	for _, c := range before {
		if at := slices.Index(after, c); at >= 0 {
			after = slices.Delete(after, at, at+1)
			continue
		}
		gone = append(gone, c)
	}
	return gone
}

// entriesOf is the mappings of a top-level list, nil when the key is absent or not a list.
func entriesOf(top *yaml.Node, key string) []*yaml.Node {
	v := hostvars.TopValue(top, key)
	if v == nil || v.Kind != yaml.SequenceNode {
		return nil
	}
	return slices.Clone(v.Content)
}

// copies are deep copies of nodes, so an edit in place leaves the file's own tree to compare
// against.
func copies(nodes []*yaml.Node) []*yaml.Node {
	out := make([]*yaml.Node, len(nodes))
	for i, n := range nodes {
		c := *n
		c.Content = copies(n.Content)
		out[i] = &c
	}
	return out
}

func sameList(a, b []*yaml.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !hostvars.SameNode(a[i], b[i]) {
			return false
		}
	}
	return true
}

// render is the key's block as lines, its list indented two spaces under it.
func render(key string, entries []*yaml.Node) ([]string, error) {
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: tagSeq, Content: entries}
	if len(entries) == 0 {
		seq.Style = yaml.FlowStyle
	}
	top := &yaml.Node{Kind: yaml.MappingNode, Tag: tagMap, Content: []*yaml.Node{scalar(key, tagStr, 0), seq}}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(top); err != nil {
		return nil, fmt.Errorf("write %s: %w", key, err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("write %s: %w", key, err)
	}
	return hostvars.SplitLines(buf.String()), nil
}

func scalar(value, tag string, style yaml.Style) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value, Style: style}
}

// Teams are the teamchat_teams entries, in file order.
func (d *Doc) Teams() []Entry { return wrap(d.teams) }

// LXC are the teamchat_lxc_members entries, in file order.
func (d *Doc) LXC() []Entry { return wrap(d.lxc) }

func wrap(nodes []*yaml.Node) []Entry {
	out := make([]Entry, len(nodes))
	for i, n := range nodes {
		out[i] = Entry{node: n}
	}
	return out
}

// Team is the entry of team id.
func (d *Doc) Team(id string) (Entry, bool) {
	for _, e := range d.Teams() {
		if e.Text(keyTeam) == id {
			return e, true
		}
	}
	return Entry{}, false
}

// AddTeam appends a team entry; a team already declared is refused.
func (d *Doc) AddTeam(e Entry) error {
	id := e.Text(keyTeam)
	if _, found := d.Team(id); found {
		return fmt.Errorf("team %s is already declared", id)
	}
	d.teams = append(d.teams, e.node)
	return nil
}

// DropTeam removes a team's entry; false when the team has none. A take-down is not this: it
// is the entry's state set to absent.
func (d *Doc) DropTeam(id string) bool {
	e, found := d.Team(id)
	if !found {
		return false
	}
	d.teams = slices.DeleteFunc(d.teams, func(n *yaml.Node) bool { return n == e.node })
	return true
}

// LXCEntry is the member named by its team, container, checkout and seat.
func (d *Doc) LXCEntry(team, container, checkout string, seat int) (Entry, bool) {
	for _, e := range d.LXC() {
		if e.Text(keyTeam) == team && e.Text("container") == container && e.Text("checkout") == checkout && e.Number("seat") == seat {
			return e, true
		}
	}
	return Entry{}, false
}

// Element are the teamchat_element_teams entries: a team that is taken down loses its entry too,
// as the declaration refuses one for a team not declared present.
func (d *Doc) Element() []Entry { return wrap(d.element) }

// DropElement removes an Element entry; false when it is not one of the doc's.
func (d *Doc) DropElement(e Entry) bool {
	n := len(d.element)
	d.element = slices.DeleteFunc(d.element, func(x *yaml.Node) bool { return x == e.node })
	return len(d.element) < n
}

// AddLXC appends an LXC member entry.
func (d *Doc) AddLXC(e Entry) { d.lxc = append(d.lxc, e.node) }

// DropLXC removes an LXC member's entry; false when it is not one of the doc's.
func (d *Doc) DropLXC(e Entry) bool {
	n := len(d.lxc)
	d.lxc = slices.DeleteFunc(d.lxc, func(x *yaml.Node) bool { return x == e.node })
	return len(d.lxc) < n
}

func (e Entry) value(key string) *yaml.Node { return hostvars.TopValue(e.node, key) }

// Has is whether the entry sets key.
func (e Entry) Has(key string) bool { return e.value(key) != nil }

// Text is a scalar key's text, empty when the key is not set.
func (e Entry) Text(key string) string {
	if v := e.value(key); v != nil && v.Kind == yaml.ScalarNode {
		return v.Value
	}
	return ""
}

// Number is an integer key's value, 0 when the key is not set to one.
func (e Entry) Number(key string) int {
	n, err := strconv.Atoi(e.Text(key))
	if err != nil {
		return 0
	}
	return n
}

// Flag is a boolean key's value; set is false when the key is not true or false.
func (e Entry) Flag(key string) (value, set bool) {
	s := e.Text(key)
	return s == "true", s == "true" || s == "false"
}

// Strings is a list key's items.
func (e Entry) Strings(key string) []string {
	v := e.value(key)
	if v == nil || v.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]string, 0, len(v.Content))
	for _, n := range v.Content {
		out = append(out, n.Value)
	}
	return out
}

func (e Entry) set(key string, v *yaml.Node) {
	for i := 0; i+1 < len(e.node.Content); i += 2 {
		if e.node.Content[i].Value == key {
			e.node.Content[i+1] = v
			return
		}
	}
	e.node.Content = append(e.node.Content, scalar(key, tagStr, 0), v)
}

// SetString sets key to a string, always in double quotes so no plain scalar can be read as
// another type.
func (e Entry) SetString(key, v string) { e.set(key, scalar(v, tagStr, yaml.DoubleQuotedStyle)) }

// SetInt sets key to an integer.
func (e Entry) SetInt(key string, v int) { e.set(key, scalar(strconv.Itoa(v), tagInt, 0)) }

// SetBool sets key to true or false.
func (e Entry) SetBool(key string, v bool) { e.set(key, scalar(strconv.FormatBool(v), tagBool, 0)) }

// SetStrings sets key to a list of strings, in flow style.
func (e Entry) SetStrings(key string, v []string) {
	items := make([]*yaml.Node, len(v))
	for i, s := range v {
		items[i] = scalar(s, tagStr, yaml.DoubleQuotedStyle)
	}
	e.set(key, &yaml.Node{Kind: yaml.SequenceNode, Tag: tagSeq, Style: yaml.FlowStyle, Content: items})
}

// Items is a list-of-mappings key's entries, each edited in place; SetItems puts a list back.
func (e Entry) Items(key string) []Entry {
	v := e.value(key)
	if v == nil || v.Kind != yaml.SequenceNode {
		return nil
	}
	return wrap(v.Content)
}

// SetItems sets key to a list of mappings.
func (e Entry) SetItems(key string, items []Entry) {
	nodes := make([]*yaml.Node, len(items))
	for i, it := range items {
		nodes[i] = it.node
	}
	e.set(key, &yaml.Node{Kind: yaml.SequenceNode, Tag: tagSeq, Content: nodes})
}

// Unset removes key.
func (e Entry) Unset(key string) {
	for i := 0; i+1 < len(e.node.Content); i += 2 {
		if e.node.Content[i].Value == key {
			e.node.Content = slices.Delete(e.node.Content, i, i+2)
			return
		}
	}
}

// Sub is the mapping under key, made when the entry has none.
func (e Entry) Sub(key string) Entry {
	if v := e.value(key); v != nil && v.Kind == yaml.MappingNode {
		return Entry{node: v}
	}
	sub := NewEntry()
	e.set(key, sub.node)
	return sub
}
