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

// A Lightning team's lightning_tripwire (Plan 00268 Task 1.8, issue 541) is read as v1's: an
// object of exactly trip and max, or false for a team the play's default must leave unarmed.
func TestElementEntryReadsTheTripwire(t *testing.T) {
	d := validDecl()
	elementEntries(
		map[string]any{"team": "alpha", "client": "lightning", "lightning_tripwire": map[string]any{"trip": "2G", "max": "4G"}},
		map[string]any{"team": "beta", "client": "lightning", "lightning_tripwire": false},
	)(d)
	got, err := Decode(encode(t, d))
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	a, b := got.Element[0].LightningTripwire, got.Element[1].LightningTripwire
	if a == nil || a.Off || a.Trip != "2G" || a.Max != "4G" {
		t.Fatalf("alpha %+v", a)
	}
	if b == nil || !b.Off {
		t.Fatalf("beta %+v", b)
	}
	none, err := Decode(encode(t, validDecl()))
	if err != nil || none.Element[0].LightningTripwire != nil {
		t.Fatalf("an entry naming none: %+v, %v", none.Element, err)
	}
}

func TestElementEntryRefusesABadTripwire(t *testing.T) {
	light := func(extra map[string]any) map[string]any {
		e := map[string]any{"team": "alpha", "client": "lightning"}
		for k, v := range extra {
			e[k] = v
		}
		return e
	}
	field := "teamchat_element_teams[0].lightning_tripwire"
	armed := func(trip, maxSize string) map[string]any { return map[string]any{"trip": trip, "max": maxSize} }
	for _, c := range []refusal{
		{"true", field, "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_tripwire": true}))(d)
		}},
		{"false on an Element team", field, "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "lightning_tripwire": false})(d)
		}},
		{"not an object", field, "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_tripwire": "3G"}))(d)
		}},
		{"a key too many", field + ".grace", "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_tripwire": map[string]any{"trip": "3G", "max": "4G", "grace": "1"}}))(d)
		}},
		{"no max", field + ".max", "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_tripwire": map[string]any{"trip": "3G"}}))(d)
		}},
		{"not a size", field, "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_tripwire": armed("3 GB", "4G")}))(d)
		}},
		{"too little margin", field, "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_tripwire": armed("3G", "3500M")}))(d)
		}},
		{"on an Element team", field, "", func(d map[string]any) {
			elementEntries(map[string]any{"team": "alpha", "lightning_tripwire": armed("3G", "4G")})(d)
		}},
		{"with diagnostics off", field, "", func(d map[string]any) {
			elementEntries(light(map[string]any{"lightning_diagnostics": false, "lightning_tripwire": armed("3G", "4G")}))(d)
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
