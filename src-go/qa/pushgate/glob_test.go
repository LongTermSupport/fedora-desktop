package pushgate

import "testing"

// globCase is one path and whether the pattern matches it.
type globCase struct {
	pattern string
	path    string
	want    bool
}

// GitHub's "Filter pattern cheat sheet" for paths, each example as given there, and the paths
// each pattern must not match.
func TestTheGlobMatchesGitHubsCheatSheet(t *testing.T) {
	for _, tc := range []globCase{
		{"*", "README.md", true},
		{"*", "server.rb", true},
		{"*", "docs/README.md", false},
		{"*.jsx?", "page.js", true},
		{"*.jsx?", "page.jsx", true},
		{"*.jsx?", "page.jsxx", false},
		{"**", "all/the/files.md", true},
		{"*.js", "app.js", true},
		{"*.js", "index.js", true},
		{"*.js", "js/index.js", false},
		{"**.js", "index.js", true},
		{"**.js", "js/index.js", true},
		{"**.js", "src/js/app.js", true},
		{"docs/*", "docs/README.md", true},
		{"docs/*", "docs/file.txt", true},
		{"docs/*", "docs/mona/octocat.txt", false},
		{"docs/**", "docs/README.md", true},
		{"docs/**", "docs/mona/octocat.txt", true},
		{"docs/**", "mydocs/x.md", false},
		{"docs/**/*.md", "docs/README.md", true},
		{"docs/**/*.md", "docs/mona/hello-world.md", true},
		{"docs/**/*.md", "docs/a/markdown/file.md", true},
		{"docs/**/*.md", "docs/a/file.txt", false},
		{"**/docs/**", "docs/hello.md", true},
		{"**/docs/**", "dir/docs/my-file.txt", true},
		{"**/docs/**", "space/docs/plan/space.doc", true},
		{"**/docs/**", "mydocs/x.txt", false},
		{"**/README.md", "README.md", true},
		{"**/README.md", "js/README.md", true},
		{"**/README.md", "js/NOTREADME.md", false},
		{"**/*src/**", "a/src/app.js", true},
		{"**/*src/**", "my-src/code/js/app.js", true},
		{"**/*-post.md", "my-post.md", true},
		{"**/*-post.md", "path/their-post.md", true},
		{"**/migrate-*.sql", "migrate-10909.sql", true},
		{"**/migrate-*.sql", "db/migrate-v1.0.sql", true},
		{"**/migrate-*.sql", "db/sept/migrate-v1.sql", true},
		{"a+b.txt", "ab.txt", true},
		{"a+b.txt", "aaab.txt", true},
		{"a+b.txt", "b.txt", false},
		{"file[0-9].txt", "file7.txt", true},
		{"file[0-9].txt", "filex.txt", false},
		{"file[abc].txt", "fileb.txt", true},
		{`a\*b`, "a*b", true},
		{`a\*b`, "axb", false},
		{"a.b", "axb", false},
	} {
		re, err := CompileGlob(tc.pattern)
		if err != nil {
			t.Errorf("%q: %v", tc.pattern, err)
			continue
		}
		if got := re.MatchString(tc.path); got != tc.want {
			t.Errorf("%q matching %q = %t, want %t", tc.pattern, tc.path, got, tc.want)
		}
	}
}

// A pattern the matcher cannot read the way GitHub does is refused, never guessed.
func TestAGlobOutsideTheSupportedSyntaxIsRefused(t *testing.T) {
	for _, p := range []string{"", "/docs/**", "./docs/**", "***", "?a", "+a", "*?", "a??", "file[].txt", "file[a-.].txt", "file[z-a].txt", "file[a-Z].txt", "file[0-9", "a]b", `a\`, "a!b", "[!a]"} {
		if _, err := CompileGlob(p); err == nil {
			t.Errorf("%q compiled; want it refused", p)
		}
	}
}
