package checkoutpin

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The copy V4 hands the engine (Plan 00266 security review 3, item 3; residual (a) of review
// 3): the engine is given no compose file of the checkout by path, since a container session
// could swap one between the check and the engine's own read. It is given a private copy of the
// bytes checked, in a tree V4 writes under its private directory:
//
//   - Each compose file (given by -f, included or extended) is copied at its name in the
//     checkout, rewritten: every path the engine resolves in the checkout and hands on by name
//     (a build context and additional context, a build's ssh key file, a bind's source, a
//     config's and secret's file, a bind volume's device) is made the absolute checkout path it
//     resolved to in the original. Both engines resolve a relative path from the project
//     directory (the first -f file's), and one in an included or extended file from that file's
//     directory, which for a file at the checkout's top is the same thing (podman-compose's
//     normalize_final and its include sub_dir; compose-go's ResolvePaths), so the absolute path
//     is the path the engine would have used.
//   - Each other file a compose file makes the engine read whole (an env_file, a label_file, an
//     include's env_file or its .env, the .env) is copied as checked beside it, so a relative
//     reference to it resolves to the copy. A file the engine binds is not copied: it stays the
//     checkout's, judged link-free (K7).
//   - The tree's own directory is named as the checkout is. Both engines name a project with no
//     -p, COMPOSE_PROJECT_NAME or name: after the first -f file's directory (podman-compose:
//     its real path's base name, lower-cased and stripped to [-_a-z0-9]; compose-go:
//     NormalizeProjectName of the working directory's base name), so each derives the name it
//     always did, by its own rule, and a later `down` from the checkout finds the same project.
//     A name: in the files and COMPOSE_PROJECT_NAME (in the environment or the .env given by
//     --env-file) reach the engine unchanged and still win.
//   - --env-file (V4) stops both engines reading the project directory's .env: podman-compose
//     reads the default .env only when no --env-file is given, compose-go's WithEnvFiles only
//     when none is named.
//
// What the copy cannot carry is refused: an include's project_directory (refused by the walk)
// and a compose file naming COMPOSE_PROJECT_DIR, which podman-compose sets to the copy's
// directory. A build's Dockerfile is still read by the builder from the context, by path: it
// can only change what the build runs inside the build's own container. An anchored scalar used
// both as a path and as another value is rewritten for both.

// copyTreeDir is the directory under V4's private directory the copy is written in.
const copyTreeDir = "tree"

// copyTree is the directory the copy of checkout's compose files is written in, under private.
func copyTree(private, checkout string) string {
	return filepath.Join(private, copyTreeDir, filepath.Base(checkout))
}

// writeComposeCopy writes the copy of what ComposeRead read (read) into a fresh tree under private,
// a directory only this user reaches, and returns the tree.
func writeComposeCopy(checkout, private string, read []PinnedFile) (string, error) {
	if name := filepath.Base(checkout); name == "/" || name == "." {
		return "", fmt.Errorf("%s has no directory name to give the copy of its compose files", checkout)
	}
	base := filepath.Join(private, copyTreeDir)
	if err := os.RemoveAll(base); err != nil {
		return "", err
	}
	tree := copyTree(private, checkout)
	for _, dir := range []string{base, tree} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			return "", err
		}
	}
	copies := map[string][]byte{}
	wanted := map[string]bool{composeEnv: true}
	for _, f := range read {
		if !f.Compose {
			continue
		}
		rw := rewriter{checkout: checkout, tree: tree, name: f.Name, wanted: wanted}
		text, err := rw.rewrite(f.Content)
		if err != nil {
			return "", fmt.Errorf("%s/%s: %w", checkout, f.Name, err)
		}
		copies[f.Name] = text
	}
	for _, f := range read {
		if !f.Compose && wanted[f.Name] {
			copies[f.Name] = f.Content
		}
	}
	for name, text := range copies {
		if err := writeInTree(tree, name, text); err != nil {
			return "", err
		}
	}
	return tree, nil
}

// writeInTree writes text at name in tree, creating it and its directories, private.
func writeInTree(tree, name string, text []byte) error {
	file := filepath.Join(tree, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(text)
	return errors.Join(err, f.Close())
}

// rewriter rewrites one compose file, name in checkout, for the copy in tree; wanted collects
// the files the copy reads whole beside it, by their names in the checkout.
type rewriter struct {
	checkout, tree, name string
	wanted               map[string]bool
	seen                 map[*yaml.Node]bool
}

// rewrite is the copy's text of a compose file (anchors, merge keys and tags kept), checked: no
// path it hands the engine by name is left relative, and no file it reads whole is left in the
// checkout.
func (rw *rewriter) rewrite(content []byte) ([]byte, error) {
	if bytes.Contains(content, []byte("COMPOSE_PROJECT_DIR")) {
		return nil, errors.New("names COMPOSE_PROJECT_DIR, which podman-compose would set to the directory of the copy ccy hands it, not the checkout")
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("not readable as compose YAML: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return content, nil
	}
	rw.seen = map[*yaml.Node]bool{}
	if err := rw.top(doc.Content[0]); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), rw.check(out.Bytes())
}

// check refuses a copy that would still have the engine resolve a path in the checkout from the
// copy's directory, or read a compose file from the checkout.
func (rw *rewriter) check(text []byte) error {
	use, err := composeUses(text)
	if err != nil {
		return err
	}
	for _, ref := range use.linkFree {
		if !path.IsAbs(ref) && !startsAtHome(ref) {
			return fmt.Errorf("the copy still hands the engine %s, relative to the copy's directory", ref)
		}
	}
	for _, ref := range use.follow {
		if path.IsAbs(ref) && !strings.HasPrefix(ref, rw.tree+"/") {
			return fmt.Errorf("the copy still has the engine read %s from the checkout", ref)
		}
	}
	return nil
}

// top rewrites the compose file's top-level keys.
func (rw *rewriter) top(root *yaml.Node) error {
	return rw.each(root, func(key string, slot **yaml.Node) error {
		switch key {
		case "services":
			return rw.each(*slot, func(_ string, svc **yaml.Node) error { return rw.service(*svc) })
		case "configs", "secrets":
			return rw.each(*slot, func(_ string, entry **yaml.Node) error {
				return rw.each(*entry, rw.only("file", rw.toCheckout))
			})
		case "volumes":
			return rw.each(*slot, func(_ string, vol **yaml.Node) error { return rw.each(*vol, rw.only("driver_opts", rw.device)) })
		case "include":
			return rw.list(*slot, rw.include)
		}
		return nil
	})
}

// service rewrites one service.
func (rw *rewriter) service(svc *yaml.Node) error {
	return rw.each(svc, func(key string, slot **yaml.Node) error {
		switch key {
		case "build":
			return rw.build(slot)
		case "volumes":
			return rw.list(*slot, rw.volume)
		case "env_file", "label_file":
			return rw.envFiles(slot)
		case "extends":
			return rw.each(*slot, rw.only("file", rw.toTree))
		}
		return nil
	})
}

// build rewrites a build: a context path, or a map of context, additional_contexts and ssh.
func (rw *rewriter) build(slot **yaml.Node) error {
	if scalar(*slot) {
		return rw.context(slot)
	}
	return rw.each(*slot, func(key string, v **yaml.Node) error {
		switch key {
		case "context":
			return rw.context(v)
		case "additional_contexts":
			if deref(*v) != nil && deref(*v).Kind == yaml.MappingNode {
				return rw.each(*v, func(_ string, c **yaml.Node) error { return rw.context(c) })
			}
			return rw.list(*v, func(item **yaml.Node) error { return rw.afterEquals(item, rw.context) })
		case "ssh":
			if deref(*v) != nil && deref(*v).Kind == yaml.MappingNode {
				return rw.each(*v, func(_ string, k **yaml.Node) error { return rw.toCheckout(k) })
			}
			return rw.list(*v, func(item **yaml.Node) error { return rw.afterEquals(item, rw.toCheckout) })
		}
		return nil
	})
}

// context rewrites a build context unless the engine fetches it (remote).
func (rw *rewriter) context(slot **yaml.Node) error {
	if scalar(*slot) && remote(deref(*slot).Value) {
		return nil
	}
	return rw.toCheckout(slot)
}

// afterEquals rewrites the part after the first = of a name=path item, by apply; an item with
// no = (ssh's default) is left.
func (rw *rewriter) afterEquals(slot **yaml.Node, apply func(**yaml.Node) error) error {
	if !scalar(*slot) {
		return nil
	}
	name, value, found := strings.Cut(deref(*slot).Value, "=")
	if !found {
		return nil
	}
	part := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	if err := apply(&part); err != nil {
		return err
	}
	return set(slot, name+"="+part.Value)
}

// volume rewrites one entry of a service's volumes: a bind's source, short or long syntax.
func (rw *rewriter) volume(slot **yaml.Node) error {
	if scalar(*slot) {
		src, rest, hasRest := strings.Cut(deref(*slot).Value, ":")
		if !strings.HasPrefix(src, ".") && !strings.HasPrefix(src, "$") {
			return nil
		}
		abs, err := rw.absolute(src)
		if err != nil {
			return err
		}
		if hasRest {
			abs += ":" + rest
		}
		return set(slot, abs)
	}
	bind := false
	if err := rw.each(*slot, func(key string, v **yaml.Node) error {
		bind = bind || key == "type" && deref(*v).Value == "bind"
		return nil
	}); err != nil || !bind {
		return err
	}
	return rw.each(*slot, rw.only("source", rw.toCheckout))
}

// device rewrites a top-level volume's driver_opts device when its o binds.
func (rw *rewriter) device(opts **yaml.Node) error {
	bind := false
	if err := rw.each(*opts, func(key string, v **yaml.Node) error {
		bind = bind || key == "o" && strings.Contains(deref(*v).Value, "bind")
		return nil
	}); err != nil || !bind {
		return err
	}
	return rw.each(*opts, rw.only("device", rw.toCheckout))
}

// envFiles rewrites an env_file or label_file: a path, or a list of paths or maps with a path.
func (rw *rewriter) envFiles(slot **yaml.Node) error {
	if scalar(*slot) {
		return rw.toTree(slot)
	}
	return rw.list(*slot, func(item **yaml.Node) error {
		if scalar(*item) {
			return rw.toTree(item)
		}
		return rw.each(*item, rw.only("path", rw.toTree))
	})
}

// include rewrites one include entry: its paths and env_file point into the copy, and with no
// env_file the .env docker compose reads beside its first path is copied too (it is in the
// digest: composeUse.include).
func (rw *rewriter) include(item **yaml.Node) error {
	if scalar(*item) {
		rw.want(includeEnv(deref(*item).Value))
		return rw.toTree(item)
	}
	return rw.each(*item, func(key string, v **yaml.Node) error {
		switch key {
		case "path":
			if scalar(*v) {
				rw.want(includeEnv(deref(*v).Value))
				return rw.toTree(v)
			}
			return rw.list(*v, func(p **yaml.Node) error {
				rw.want(includeEnv(deref(*p).Value))
				return rw.toTree(p)
			})
		case "env_file":
			if scalar(*v) {
				return rw.toTree(v)
			}
			return rw.list(*v, rw.toTree)
		}
		return nil
	})
}

// want records a file the copy reads whole, as name writes it, by its name in the checkout; one
// the walk did not read (not there) is simply not copied.
func (rw *rewriter) want(ref string) {
	if rel, ok := rw.inCheckout(ref); ok {
		rw.wanted[rel] = true
	}
}

// toCheckout makes a path the engine hands on by name the absolute path it resolves to.
func (rw *rewriter) toCheckout(slot **yaml.Node) error {
	if !scalar(*slot) {
		return nil
	}
	abs, err := rw.absolute(deref(*slot).Value)
	if err != nil {
		return err
	}
	return set(slot, abs)
}

// toTree makes a file the engine reads whole the copy's: a relative path stays as written (the
// copy is beside it), one written through ${PWD} or as an absolute checkout path is pointed at
// the copy.
func (rw *rewriter) toTree(slot **yaml.Node) error {
	if !scalar(*slot) {
		return nil
	}
	ref := deref(*slot).Value
	rel, ok := rw.inCheckout(ref)
	if !ok {
		return fmt.Errorf("names %s, which is not a file of the checkout ccy copied", ref)
	}
	rw.wanted[rel] = true
	if !path.IsAbs(ref) && !strings.Contains(ref, "$") {
		return nil
	}
	return set(slot, path.Join(rw.tree, rel))
}

// inCheckout is ref's name in the checkout, as the walk resolves it (composeWalk.resolve), and
// whether it is in the checkout at all.
func (rw *rewriter) inCheckout(ref string) (string, bool) {
	abs, err := rw.absolute(ref)
	if err != nil || (abs != rw.checkout && !strings.HasPrefix(abs, rw.checkout+"/")) {
		return "", false
	}
	return strings.TrimPrefix(strings.TrimPrefix(abs, rw.checkout), "/"), true
}

// absolute is the path ref resolves to from this compose file: ${PWD} is the checkout, a ~
// path is left for the engine to expand as it always did, an absolute path is kept, and a
// relative one is the checkout path from the file's directory.
func (rw *rewriter) absolute(ref string) (string, error) {
	p := strings.NewReplacer("${PWD}", rw.checkout, "$PWD", rw.checkout).Replace(ref)
	switch {
	case strings.Contains(p, "$"):
		return "", fmt.Errorf("names %s, interpolated from a variable", ref)
	case startsAtHome(p):
		return p, nil
	case path.IsAbs(p):
		return path.Clean(p), nil
	}
	return path.Join(rw.checkout, path.Dir(rw.name), p), nil
}

// each calls fn with each key of a mapping and the slot its value is in, a merged mapping's
// (<<) keys too; a mapping is not walked again inside itself through an alias.
func (rw *rewriter) each(n *yaml.Node, fn func(string, **yaml.Node) error) error {
	m := deref(n)
	if m == nil || m.Kind != yaml.MappingNode || rw.seen[m] {
		return nil
	}
	rw.seen[m] = true
	defer delete(rw.seen, m)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value != "<<" {
			if err := fn(m.Content[i].Value, &m.Content[i+1]); err != nil {
				return err
			}
			continue
		}
		if err := rw.merged(m.Content[i+1], fn); err != nil {
			return err
		}
	}
	return nil
}

// merged walks a merge key's value: one mapping, or a list of them.
func (rw *rewriter) merged(n *yaml.Node, fn func(string, **yaml.Node) error) error {
	v := deref(n)
	if v == nil || v.Kind != yaml.SequenceNode {
		return rw.each(v, fn)
	}
	for _, s := range v.Content {
		if err := rw.each(s, fn); err != nil {
			return err
		}
	}
	return nil
}

// only is an each callback that applies fn to one key's slot.
func (rw *rewriter) only(key string, fn func(**yaml.Node) error) func(string, **yaml.Node) error {
	return func(k string, slot **yaml.Node) error {
		if k != key {
			return nil
		}
		return fn(slot)
	}
}

// list calls fn with the slot of each item of a sequence.
func (rw *rewriter) list(n *yaml.Node, fn func(**yaml.Node) error) error {
	s := deref(n)
	if s == nil || s.Kind != yaml.SequenceNode {
		return nil
	}
	for i := range s.Content {
		if err := fn(&s.Content[i]); err != nil {
			return err
		}
	}
	return nil
}

// maxAliasDepth bounds how many aliases deref follows.
const maxAliasDepth = 64

// deref is the node an alias stands for.
func deref(n *yaml.Node) *yaml.Node {
	for range maxAliasDepth {
		if n == nil || n.Kind != yaml.AliasNode {
			return n
		}
		n = n.Alias
	}
	return nil
}

// scalar is whether a node, through any alias, is a scalar.
func scalar(n *yaml.Node) bool {
	d := deref(n)
	return d != nil && d.Kind == yaml.ScalarNode
}

// set gives the scalar in slot a new string value. An alias is replaced at its use; an anchored
// scalar is changed in place, since its aliases name it.
func set(slot **yaml.Node, value string) error {
	n := *slot
	if n.Kind == yaml.AliasNode {
		*slot = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
		return nil
	}
	if n.Kind != yaml.ScalarNode {
		return errors.New("a path is not a string")
	}
	n.Value, n.Tag, n.Style = value, "!!str", 0
	return nil
}
