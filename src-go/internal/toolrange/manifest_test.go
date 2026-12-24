package toolrange_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/LongTermSupport/fedora-desktop/src-go/internal/toolrange"
)

const ccyManifest = `{"schema":1,"version":"0.2.0","commit":"c","teamchat":"v0.1.72","container":"2.84.744","go":"1.27.5",
"libs":["files/var/local/claude-yolo/lib/common.bash","files/var/local/claude-yolo/lib/ssh_agent_filter.py"],
"commands":[{"asset":"claude-yolo","name":"claude-yolo","class":"launcher-lib","optional":false},
{"asset":"ccy-ssh-alias","name":"_ccy-ssh-alias","class":"user-bin","optional":false},
{"asset":"ccc","name":"ccc","class":"user-bin","optional":true},
{"asset":"ccy-cache-cap","name":"_ccy-cache-cap","class":"image","optional":false}]}`

func TestAManifestGivesTheFactsThePinHolds(t *testing.T) {
	m, err := toolrange.ReadManifest([]byte(ccyManifest))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"ccy_teamchat_version": "v0.1.72", "ccy_container_version": "2.84.744", "ccy_image_go": "1.27.5",
		"ccy_libs":         []string{"common.bash", "ssh_agent_filter.py"},
		"ccy_lib_commands": map[string]string{"ccy-ssh-alias": "_ccy-ssh-alias"},
	}
	if got := m.Facts(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAManifestThatCannotBeTrustedIsRefused(t *testing.T) {
	for name, change := range map[string][2]string{
		"not JSON":                  {`{"schema"`, `{schema`},
		"another schema":            {`"schema":1`, `"schema":2`},
		"no schema":                 {`"schema":1,`, ``},
		"a teamchat without a v":    {`"v0.1.72"`, `"0.1.72"`},
		"no container":              {`"container":"2.84.744",`, ``},
		"a go that is a flag":       {`"1.27.5"`, `"-x"`},
		"no libs":                   {`["files/var/local/claude-yolo/lib/common.bash","files/var/local/claude-yolo/lib/ssh_agent_filter.py"]`, `[]`},
		"a lib that is a folder":    {`lib/common.bash`, `lib/..`},
		"a lib listed twice":        {`lib/ssh_agent_filter.py`, `lib/common.bash`},
		"a name that leaves":        {`"name":"ccc"`, `"name":"../ccc"`},
		"an asset that is a flag":   {`"asset":"ccc"`, `"asset":"-ccc"`},
		"an asset listed twice":     {`"asset":"ccc"`, `"asset":"claude-yolo"`},
		"two under one name":        {`"name":"ccc"`, `"name":"_ccy-ssh-alias"`},
		"a class nobody installs":   {`"class":"image"`, `"class":"system"`},
		"a class that is not there": {`"class":"image",`, ``},
	} {
		text := strings.Replace(ccyManifest, change[0], change[1], 1)
		if text == ccyManifest {
			t.Fatalf("%s: the fixture has no %s", name, change[0])
		}
		if _, err := toolrange.ReadManifest([]byte(text)); !errors.Is(err, toolrange.ErrIdentity) {
			t.Errorf("%s: got %v, want ErrIdentity", name, err)
		}
	}
}
