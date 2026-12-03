package declare

import "testing"

func elementEntries(entries ...map[string]any) func(d map[string]any) {
	return func(d map[string]any) {
		list := make([]any, 0, len(entries))
		for _, e := range entries {
			list = append(list, e)
		}
		d["teamchat_element_teams"] = list
	}
}

// An Element entry without the client keys is today's: an Element team, no diagnostics, no look source.
func TestElementEntryDefaults(t *testing.T) {
	d, err := Decode(encode(t, validDecl()))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if e := d.Element[0]; e.Client != ClientElement || e.LightningDiagnostics || e.LightningLookFrom != "" {
		t.Fatalf("defaults %+v", e)
	}
}

// A team's client and Lightning settings keep the names the v1 list gave them.
func TestElementEntryReadsClientKeys(t *testing.T) {
	d := validDecl()
	elementEntries(
		map[string]any{"team": "alpha", "client": "lightning", "lightning_diagnostics": true, "lightning_look_from": "beta"},
		map[string]any{"team": "beta", "client": "lightning"},
	)(d)
	got, err := Decode(encode(t, d))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	a, b := got.Element[0], got.Element[1]
	if a.Client != ClientLightning || !a.LightningDiagnostics || a.LightningLookFrom != "beta" || b.Client != ClientLightning {
		t.Fatalf("read %+v %+v", a, b)
	}
}

func TestElementEntryRefusesBadClientKeys(t *testing.T) {
	light := func(extra map[string]any) map[string]any {
		e := map[string]any{"team": "alpha", "client": "lightning"}
		for k, v := range extra {
			e[k] = v
		}
		return e
	}
	beta := map[string]any{"team": "beta", "client": "lightning"}
	for _, c := range []refusal{
		{"unknown client", "teamchat_element_teams[0].client", "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "client": "firefox"})(d)
		}},
		{"client not text", "teamchat_element_teams[0].client", "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "client": 3})(d)
		}},
		{"diagnostics not boolean", "teamchat_element_teams[0].lightning_diagnostics", "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_diagnostics": "yes"}))(d)
		}},
		{"diagnostics on an Element team", "teamchat_element_teams[0].lightning_diagnostics", "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "lightning_diagnostics": true})(d)
		}},
		{"look source on an Element team", "teamchat_element_teams[0].lightning_look_from", "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "lightning_look_from": "beta"}, beta)(d)
		}},
		{"look source not a team", "teamchat_element_teams[0].lightning_look_from", "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_look_from": "Not A Team"}))(d)
		}},
		{"look source is itself", "teamchat_element_teams[0].lightning_look_from", "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_look_from": "alpha"}))(d)
		}},
		{"look source not listed", "teamchat_element_teams[0].lightning_look_from", "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_look_from": "beta"}))(d)
		}},
		{"look source listed for Element", "teamchat_element_teams[0].lightning_look_from", "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_look_from": "beta"}), map[string]any{"team": "beta"})(d)
		}},
		{"url is never declared", "teamchat_element_teams[0].url", "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "url": "https://192.0.2.1"})(d)
		}},
		{"server name is never declared", "teamchat_element_teams[0].server_name", "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "server_name": "a.internal"})(d)
		}},
		{"ca file is never declared", "teamchat_element_teams[0].ca_file", "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "ca_file": "/x.pem"})(d)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := validDecl()
			c.edit(d)
			_, err := Decode(encode(t, d))
			wantField(t, err, c.field, c.value)
		})
	}
}
