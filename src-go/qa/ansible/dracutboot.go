package ansible

import (
	"path"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The dracut-into-boot rule (CLAUDE/QA.md, "dracut-into-boot"). dracut run with no output image
// writes /boot/initramfs-<kver>.img in place (--regenerate-all every one): nothing checks that
// /boot holds the new image beside the old one, and a write that fails part way leaves the
// next boot's image damaged. tasks/nvidia-boot-image.yml builds into a temporary file outside
// /boot, checks the room by its size, and renames it into place within /boot.
//
// The rule reports a command, shell or raw task that runs dracut (the first word of a command,
// after sudo, exec, env or VAR=value) whose first positional argument, the output image, is
// missing or under /boot. Options that take a value are skipped with it; one the rule does not
// know is read as a flag, so its value may be taken for the image: a lower bound.

// ruleDracutIntoBoot is the rule ID, printed with every finding and the anchor of its section.
const ruleDracutIntoBoot = "dracut-into-boot"

// dracutValueOptions are dracut's options that take the next word as their value.
var dracutValueOptions = map[string]int{
	"--kver": 1, "--kmoddir": 1, "-k": 1, "--conf": 1, "-c": 1, "--confdir": 1, "--tmpdir": 1,
	"-a": 1, "--add": 1, "--force-add": 1, "-o": 1, "--omit": 1, "--add-drivers": 1,
	"--force-drivers": 1, "--omit-drivers": 1, "-d": 1, "--drivers": 1, "--filesystems": 1,
	"-I": 1, "--install": 1, "--fwdir": 1, "--libdirs": 1, "--compress": 1, "--sysroot": 1,
	"-m": 1, "--modules": 1, "--include": 2, "--kernel-cmdline": 1, "--uefi-stub": 1,
	"--kernel-image": 1, "--add-fstab": 1, "--mount": 1, "--add-device": 1, "--device": 1,
}

// commandSeparators split a shell line into its commands.
var commandSeparators = regexp.MustCompile(`&&|\|\||[;|&()]`)

// dracutIntoBoot returns the rule's findings of one YAML file, "<rel>:<line>: <rule>: <why>",
// in document order. A file the YAML library cannot parse is a finding.
func dracutIntoBoot(rel string, data []byte) []string {
	return eachTaskList(rel, data, func(rel string, tasks []uxTask) []string {
		var findings []string
		for _, t := range tasks {
			if writesBootImage(t) {
				findings = append(findings, rel+":"+t.line()+": "+ruleDracutIntoBoot+": this task runs dracut "+
					"with no output image outside /boot, so it rewrites the image in /boot in place: nothing "+
					"checks /boot has room for the new image beside the old one, and a failed write leaves "+
					"the next boot's image damaged; build into a temporary file outside /boot, check the "+
					"room by its size and rename it into place within /boot, as tasks/nvidia-boot-image.yml does")
			}
		}
		return findings
	})
}

// writesBootImage is whether a command task runs dracut into /boot.
func writesBootImage(t uxTask) bool {
	if t.module != modCommand && t.module != modShell && t.module != modRaw {
		return false
	}
	v := t.moduleValue()
	if v != nil && v.Kind == yaml.MappingNode {
		if argv := mappingValue(v, "argv"); argv != nil {
			return dracutIntoBootArgs(strings.Split(nodeText(argv), "\n"))
		}
		v = mappingValue(v, "cmd")
	}
	for _, line := range strings.Split(nodeText(v), "\n") {
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		for _, command := range commandSeparators.Split(line, -1) {
			// A template is one word, whatever its spacing.
			command = templateBraces.ReplaceAllString(command, "{{template}}")
			if dracutIntoBootArgs(strings.Fields(strings.NewReplacer(`"`, "", "'", "").Replace(command))) {
				return true
			}
		}
	}
	return false
}

// dracutIntoBootArgs is whether one command's words run dracut with no output image, or one
// under /boot.
func dracutIntoBootArgs(words []string) bool {
	for len(words) > 0 && (words[0] == "sudo" || words[0] == "exec" || words[0] == "env" ||
		strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-")) {
		words = words[1:]
	}
	if len(words) == 0 || path.Base(words[0]) != "dracut" {
		return false
	}
	for i := 1; i < len(words); i++ {
		word := words[i]
		if strings.HasPrefix(word, "-") {
			if !strings.Contains(word, "=") {
				i += dracutValueOptions[word]
			}
			continue
		}
		return strings.HasPrefix(word, "/boot")
	}
	return true
}
