package ansible

import (
	"regexp"
	"strconv"
	"strings"
)

// The ccy-tree-from-checkout rule (CLAUDE/QA.md, "ccy-tree-from-checkout"). ccy is installed from
// the pinned lts-agentic-ccy release (files/usr/local/share/ccy/ccy-release.pin, Plan 00270 Task
// 4.3), unpacked on the host as {{ ccy_release_tree }}; the checkout's own copy of ccy's trees
// (files/var/local/claude-yolo, files/var/local/claude-code, files/opt/claude-yolo) is no longer
// deployed, nor is helpers/ssh_agent_filter, which the release ships in its lib/. A play that
// still reads one of them mixes the two: play-claude-code-consumer.yml read
// REQUIRED_CONTAINER_VERSION from the checkout's launcher while the image was built from the
// release's Dockerfile, so ccc refused the image the same run built.
//
// The rule reports each line, other than a comment line, that names one of those trees as a path
// from the repository root and does not name {{ ccy_release_tree }}.

// ruleCCYTree is the rule ID, printed with every finding and the anchor of its section.
const ruleCCYTree = "ccy-tree-from-checkout"

// ccyCheckoutTree is one of the checkout's ccy trees, as a path from the repository root.
var ccyCheckoutTree = regexp.MustCompile(
	`(?:^|[^\w.-])(?:files/(?:var/local/claude-(?:yolo|code)|opt/claude-yolo)|helpers/ssh_agent_filter)(?:$|[/"'\s])`)

// ccyTreeFromCheckout returns the rule's findings of one YAML file, "<rel>:<line>: <rule>: <why>",
// in line order.
func ccyTreeFromCheckout(rel string, data []byte) []string {
	var findings []string
	for i, text := range splitLines(data) {
		if commentOnly(text) || !ccyCheckoutTree.MatchString(text) || strings.Contains(text, "ccy_release_tree") {
			continue
		}
		findings = append(findings, rel+":"+strconv.Itoa(i+1)+": "+ruleCCYTree+": reads the checkout's ccy tree, "+
			"which no host runs: ccy is the pinned lts-agentic-ccy release (files/usr/local/share/ccy/ccy-release.pin), "+
			"so read it from \"{{ ccy_release_tree }}\"; a change to ccy goes to lts-agentic-ccy")
	}
	return findings
}
