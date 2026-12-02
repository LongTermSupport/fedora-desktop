package checkoutpin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/term"
)

// copyRun approves r.dir's compose files, runs V4 for engine and reads back the copy of name
// from the tree the engine is handed, as YAML.
func copyRun(t *testing.T, r *rig, engine, name string) (composeFilesResult, map[string]any) {
	t.Helper()
	approveCompose(t, r)
	res := composeFilesRun(t, r, engine)
	if res.code != term.ExitOK {
		t.Fatalf("V4: %v %s", res.code, r.err.String())
	}
	raw, err := os.ReadFile(filepath.Join(copyTree(res.private, r.dir), name))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("the copy of %s: %v\n%s", name, err, raw)
	}
	return res, doc
}

// at is the value at a path of keys and list indexes in a decoded compose file.
func at(t *testing.T, doc any, keys ...any) any {
	t.Helper()
	v := doc
	for _, k := range keys {
		switch key := k.(type) {
		case string:
			m, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("%v: no map at %q", keys, key)
			}
			v = m[key]
		case int:
			l, ok := v.([]any)
			if !ok || key >= len(l) {
				t.Fatalf("%v: no list item %d", keys, key)
			}
			v = l[key]
		}
	}
	return v
}

// Review 3, item 3: the engine is handed a private copy of each compose file, never the
// checkout's, and every path in it the engine resolves in the checkout (a build context, an
// additional context, a build's ssh key, a bind's source, a config's or secret's file, a bind
// volume's device) is the absolute checkout path, as the engine would have resolved it from the
// original; the files it reads whole (an env_file, a label_file, an included or extended compose
// file, an include's .env) are copies beside it, so a relative path to one stays as written.
func TestComposeCopyRewritesEveryCheckoutPath(t *testing.T) {
	r := newRig(t)
	write(t, r.dir, "compose.yml", `x-base: &base
  build:
    context: ./app
    dockerfile: Dockerfile.dev
    additional_contexts:
      lib: ./lib
    ssh: ["default", "key=./keys/id"]
services:
  merged:
    <<: *base
    image: m
  short:
    build: ./svc
    env_file: [envs/a.env, {path: envs/b.env, required: false}]
    label_file: labels
    volumes:
      - ./data:/data:rw
      - /srv/abs:/abs
      - named:/named
      - ~/home:/home
      - ${PWD}/pwd:/pwd
      - type: bind
        source: ./long
        target: /long
      - type: volume
        source: vol
        target: /vol
  ext:
    extends: {file: more/base.yml, service: b}
configs:
  conf: {file: ./conf/app.conf}
secrets:
  sec: {file: sec.txt}
volumes:
  named: {}
  dev:
    driver_opts: {type: none, o: bind, device: ./dev}
include:
  - sub/inc.yml
`)
	write(t, r.dir, "app/Dockerfile.dev", "FROM x\n")
	write(t, r.dir, "svc/Dockerfile", "FROM x\n")
	write(t, r.dir, "envs/a.env", "A=1\n")
	write(t, r.dir, "labels", "l=1\n")
	write(t, r.dir, "conf/app.conf", "c\n")
	write(t, r.dir, "sec.txt", "s\n")
	write(t, r.dir, "more/base.yml", "services:\n  b:\n    image: b\n    volumes: [./bdata:/b]\n")
	write(t, r.dir, "sub/inc.yml", "services:\n  inc:\n    image: i\n    volumes: [./idata:/i]\n")
	write(t, r.dir, "sub/.env", "I=1\n")
	write(t, r.dir, ".env", "A=1\n")
	res, doc := copyRun(t, r, "podman-compose", "compose.yml")
	in := func(rel string) string { return filepath.Join(r.dir, rel) }
	for _, c := range []struct {
		keys []any
		want any
	}{
		{[]any{"x-base", "build", "context"}, in("app")},
		{[]any{"x-base", "build", "dockerfile"}, "Dockerfile.dev"},
		{[]any{"x-base", "build", "additional_contexts", "lib"}, in("lib")},
		{[]any{"x-base", "build", "ssh", 0}, "default"},
		{[]any{"x-base", "build", "ssh", 1}, "key=" + in("keys/id")},
		{[]any{"services", "merged", "build", "context"}, in("app")},
		{[]any{"services", "short", "build"}, in("svc")},
		{[]any{"services", "short", "env_file", 0}, "envs/a.env"},
		{[]any{"services", "short", "env_file", 1, "path"}, "envs/b.env"},
		{[]any{"services", "short", "label_file"}, "labels"},
		{[]any{"services", "short", "volumes", 0}, in("data") + ":/data:rw"},
		{[]any{"services", "short", "volumes", 1}, "/srv/abs:/abs"},
		{[]any{"services", "short", "volumes", 2}, "named:/named"},
		{[]any{"services", "short", "volumes", 3}, "~/home:/home"},
		{[]any{"services", "short", "volumes", 4}, in("pwd") + ":/pwd"},
		{[]any{"services", "short", "volumes", 5, "source"}, in("long")},
		{[]any{"services", "short", "volumes", 6, "source"}, "vol"},
		{[]any{"services", "ext", "extends", "file"}, "more/base.yml"},
		{[]any{"configs", "conf", "file"}, in("conf/app.conf")},
		{[]any{"secrets", "sec", "file"}, in("sec.txt")},
		{[]any{"volumes", "dev", "driver_opts", "device"}, in("dev")},
		{[]any{"include", 0}, "sub/inc.yml"},
	} {
		if got := at(t, doc, c.keys...); got != c.want {
			t.Errorf("%v: %v, want %v", c.keys, got, c.want)
		}
	}
	tree := copyTree(res.private, r.dir)
	for name, want := range map[string]string{"envs/a.env": "A=1\n", "labels": "l=1\n", "sub/.env": "I=1\n", ".env": "A=1\n"} {
		if got, err := os.ReadFile(filepath.Join(tree, name)); err != nil || string(got) != want {
			t.Errorf("the copy of %s: %q %v", name, got, err)
		}
	}
	// A path in an extended or included file resolves from that file's directory, in both
	// engines (compose-go's loadExtendsBase and includer; podman-compose's resolve_extends and
	// include sub_dir).
	for name, want := range map[string]string{"more/base.yml": in("more/bdata") + ":/b", "sub/inc.yml": in("sub/idata") + ":/i"} {
		raw, err := os.ReadFile(filepath.Join(tree, name))
		if err != nil || !strings.Contains(string(raw), want) {
			t.Errorf("the copy of %s does not bind %s: %s %v", name, want, raw, err)
		}
	}
	if _, err := os.Stat(filepath.Join(tree, "sec.txt")); err == nil {
		t.Error("a bound file was copied: the engine binds it, so it must stay the checkout's")
	}
}

// The engine is handed the copy: each -f names it in a tree named as the checkout is (so both
// engines take the project name they would have taken, from the same directory name, a name:
// or COMPOSE_PROJECT_NAME), private to this user, and a second try writes a fresh tree.
func TestComposeFilesHandsTheEngineTheCopy(t *testing.T) {
	r := newRig(t)
	write(t, r.dir, "compose.yml", "services:\n  a:\n    image: x\n    volumes: [./d:/d]\n")
	write(t, r.dir, "compose.override.yml", "services: {}\n")
	approveCompose(t, r)
	res := composeFilesRun(t, r, "docker")
	tree := copyTree(res.private, r.dir)
	want := []string{"-f", filepath.Join(tree, "compose.yml"), "-f", filepath.Join(tree, "compose.override.yml"), "--env-file", filepath.Join(res.private, composeEnv)}
	if res.code != term.ExitOK || strings.Join(res.args, " ") != strings.Join(want, " ") {
		t.Fatalf("%v %q, want %q (%s)", res.code, res.args, want, r.err.String())
	}
	if filepath.Base(tree) != filepath.Base(r.dir) {
		t.Errorf("the tree is %s, not named as the checkout %s", tree, r.dir)
	}
	for _, dir := range []string{filepath.Dir(tree), tree} {
		if info, err := os.Lstat(dir); err != nil || info.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v %v", dir, info, err)
		}
	}
	write(t, tree, "stale.yml", "x")
	if code := r.cmd().ComposeFiles([]string{"docker", res.private}); code != term.ExitOK {
		t.Fatalf("second try: %v %s", code, r.err.String())
	}
	if _, err := os.Stat(filepath.Join(tree, "stale.yml")); err == nil {
		t.Error("a second try kept the first try's tree")
	}
}

// What the copy cannot carry over faithfully is refused: an include's project_directory (the
// engines read it differently, and compose-go reads its .env), and a compose file naming
// COMPOSE_PROJECT_DIR (podman-compose sets it to the copy's directory).
func TestComposeCopyRefusesWhatItCannotCarry(t *testing.T) {
	for name, text := range map[string]string{
		"project_directory":   "include:\n  - path: sub/inc.yml\n    project_directory: sub\n",
		"COMPOSE_PROJECT_DIR": "services:\n  a:\n    image: x\n    environment: [D=${COMPOSE_PROJECT_DIR}]\n",
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			write(t, r.dir, "compose.yml", text)
			write(t, r.dir, "sub/inc.yml", "services: {}\n")
			_, _, _, err := ComposeDigest(r.dir)
			if err == nil {
				approveCompose(t, r)
				if res := composeFilesRun(t, r, "docker"); res.code == term.ExitOK {
					t.Fatalf("accepted: %q", res.args)
				}
				err = errorText(r.err.String())
			}
			if !strings.Contains(err.Error(), name) {
				t.Fatalf("refused without naming %s: %v", name, err)
			}
		})
	}
}

// An include's .env, which docker compose reads from the included file's directory when the
// include names no env_file, is in the digest: a change to it is a change approved or refused.
func TestComposeDigestCoversAnIncludesEnv(t *testing.T) {
	dir := checkout(t)
	write(t, dir, "compose.yml", "include: [sub/inc.yml]\n")
	write(t, dir, "sub/inc.yml", "services: {}\n")
	_, before, _, err := ComposeDigest(dir)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "sub/.env", "I=1\n")
	if _, after, _, err := ComposeDigest(dir); err != nil || after == before {
		t.Fatalf("an include's .env is not in the digest: %v", err)
	}
}

type errorText string

func (e errorText) Error() string { return string(e) }
