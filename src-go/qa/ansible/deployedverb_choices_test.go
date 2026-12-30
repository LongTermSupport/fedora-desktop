package ansible

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

// picks is a Jinja conditional that can be each of the texts, in order.
func picks(texts ...string) string {
	var b strings.Builder
	for i, text := range texts {
		if i > 0 {
			b.WriteString(" if c" + strconv.Itoa(i) + " else ")
		}
		b.WriteString("'" + text + "'")
	}
	return b.String()
}

// eightThen is a text eight times, then last: nine choices, so two of them make 81 pairs.
func eightThen(text, last string) []string {
	return append(slices.Repeat([]string{text}, 8), last)
}

// checks reads it's --help and asserts each verb is in it, naming the installing play.
func checks(verbs ...string) string {
	task := "- name: Help\n  ansible.builtin.command: /usr/local/bin/it --help\n  register: it_help\n  changed_when: false\n" +
		"- name: Assert the verbs\n  ansible.builtin.assert:\n    that:\n"
	for _, verb := range verbs {
		task += "      - \"'" + verb + "' in it_help.stdout\"\n"
	}
	return task + "    fail_msg: run playbooks/play-b.yml first\n"
}

// argv is a task running a command given as an argv's YAML value.
func argv(value string) string {
	return "- name: Call it\n  ansible.builtin.command:\n    argv: " + value + "\n  changed_when: false\n"
}

// importsInc is a play whose one task imports tasks/inc.yml.
const importsInc = "  tasks:\n    - ansible.builtin.import_tasks: tasks/inc.yml\n"

// Every text of one choice is judged with every text of another, however many each has: here
// the one unchecked call is the last choice of each of two, of nine.
func TestDeployedCommandVerbUncheckedJudgesEveryPairOfChoices(t *testing.T) {
	commands := picks(eightThen("/usr/local/bin/other", "/usr/local/bin/it")...)
	verbs := picks(eightThen("scan", "reap")...)
	// An argv's words are read each text once, so these two are eighteen different texts.
	others, checked := make([]string, 8), make([]string, 8)
	for i := range others {
		others[i], checked[i] = "/usr/local/bin/other"+strconv.Itoa(i), "scan"+strconv.Itoa(i)
	}
	for _, c := range []struct{ name, task string }{
		{"a command and its verb", checks(checked...) + argv(`["{{ `+picks(append(others, "/usr/local/bin/it")...)+
			` }}", "{{ `+picks(append(checked, "reap")...)+` }}"]`)},
		{"an argv template's command and verb", checks("scan") + argv(`"{{ [`+commands+`, `+verbs+`] }}"`)},
		{"an argv template's joined lists", checks("scan") + argv(`"{{ (['/usr/local/bin/other'] if c else `+
			strings.Repeat(`['/usr/local/bin/other'] if c else `, 7)+`['/usr/local/bin/it']) + (`+
			strings.Repeat(`['scan'] if c else `, 8)+`['reap']) }}"`)},
		{"two templates of one word", checks("scan", "re", "scanap") + argv(`[/usr/local/bin/it, "{{ `+
			picks(eightThen("scan", "re")...)+` }}{{ `+picks(eightThen("", "ap")...)+` }}"]`)},
		{"two parts joined with ~", checks("scan", "re", "scanap") + argv(`[/usr/local/bin/it, "{{ (`+
			picks(eightThen("scan", "re")...)+`) ~ (`+picks(eightThen("", "ap")...)+`) }}"]`)},
	} {
		if got := verbsReported(t, importsInc, map[string]string{"tasks/inc.yml": c.task}); !slices.Equal(got, []string{"it reap"}) {
			t.Errorf("%s: reported %q, want the last pair alone", c.name, got)
		}
	}
}

// A call or an install that can be more than maxAlternatives texts is a finding that says so,
// never read in part. An argv's command nothing installs is no finding, however many texts its
// arguments can be; a command line, or a command's own name, past the bound is a finding whatever
// it runs, since the command is then not read.
func TestDeployedCommandVerbUncheckedReportsMoreChoicesThanItReads(t *testing.T) {
	many := strings.Repeat("{{ 'a' if c else 'b' }}", 11)
	flags := strings.Repeat(" + (['--a'] if c else [])", 11)
	for _, c := range []struct {
		name, task string
		want       int
	}{
		{"an argument", argv(`[/usr/local/bin/it, "` + many + `"]`), 1},
		{"a command", argv(`["/usr/local/bin/` + many + `", scan]`), 1},
		{"a command line", "- name: Call it\n  ansible.builtin.command: /usr/local/bin/it " + many + "\n", 1},
		{"an argv template's lists", argv(`"{{ ['/usr/local/bin/it']` + flags + ` }}"`), 1},
		{"a loop's item", argv(`[/usr/local/bin/it, "{{ item }}"]`) + "  loop: [\"" + many + "\"]\n", 1},
		{"an install's dest", "- name: Install\n  ansible.builtin.copy:\n    src: x\n    dest: \"/usr/local/bin/" + many + "\"\n", 1},
		{"a command nothing installs", argv(`[/usr/bin/printf, "` + many + `"]`), 0},
		{"a command nothing installs, by an argv template", argv(`"{{ ['/usr/bin/printf']` + flags + ` }}"`), 0},
		{"a command line of a command nothing installs", "- name: Call it\n  ansible.builtin.command: /usr/bin/printf " + many + "\n", 1},
		{"a command nothing installs, its name with too many choices", argv(`["/usr/bin/` + many + `", scan]`), 1},
	} {
		got := deployedCommandVerbUnchecked(fstest.MapFS{}, []yamlSource{
			{rel: "playbooks/play-b.yml", data: []byte(installsIt)},
			{rel: "playbooks/play-c.yml", data: []byte("- hosts: localhost\n" + importsInc)},
			{rel: "tasks/inc.yml", data: []byte(c.task)},
		})
		if len(got) != c.want || slices.ContainsFunc(got, func(f string) bool { return !strings.Contains(f, "more than "+strconv.Itoa(maxAlternatives)) }) {
			t.Errorf("%s: reported %q, want %d that say there are too many", c.name, got, c.want)
		}
	}
}

// A command word still a template once the run's variables are read is no call of a command under
// another name; one an install writes with the very same template is that install's command.
func TestDeployedCommandVerbUncheckedReadsACommandATemplateNames(t *testing.T) {
	installs := "- hosts: localhost\n  tasks:\n    - ansible.builtin.copy:\n        src: x\n        dest: \"/usr/local/bin/{{ tool_name }}\"\n"
	for _, c := range []struct {
		name, task string
		want       []string
	}{
		{"another variable", argv(`["{{ other_name }}", scan]`), nil},
		{"another variable in an argv template", argv(`"{{ [other_name, 'scan'] }}"`), nil},
		{"another variable in a commands directory", argv(`["/usr/local/bin/{{ other_name }}", scan]`), nil},
		{"the install's variable through a filter", argv(`["/usr/local/bin/{{ tool_name | lower }}", scan]`), nil},
		{"the install's variable", argv(`["/usr/local/bin/{{ tool_name }}", scan]`), []string{"{{tool_name}} scan"}},
	} {
		got := verbsReported(t, importsInc, map[string]string{"tasks/inc.yml": c.task, "playbooks/play-d.yml": installs})
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: reported %q, want %q", c.name, got, c.want)
		}
	}
}
