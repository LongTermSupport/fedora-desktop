package staterefusal

import (
	"errors"
	"testing"
)

const handle = "proj.3+site.podman"

func TestOfReadsAStateRefusalFromItsErrorObject(t *testing.T) {
	doc := `{"error":{"class":"state","message":"x","handle":"` + handle + `","state":"enrolled"}}` + "\n"
	r := Of([]byte(doc))
	if r == nil || r.Handle != handle || r.State != "enrolled" {
		t.Fatalf("read %+v from %s", r, doc)
	}
}

func TestOfReadsNothingFromAnyOtherDocument(t *testing.T) {
	for name, doc := range map[string]string{
		"another class":     `{"error":{"class":"refused","handle":"` + handle + `","state":"enrolled"}}`,
		"no handle":         `{"error":{"class":"state","state":"enrolled"}}`,
		"no state":          `{"error":{"class":"state","handle":"` + handle + `"}}`,
		"a handle not text": `{"error":{"class":"state","handle":3,"state":"enrolled"}}`,
		"no error object":   `{"ok":true}`,
		"an error string":   `{"error":"state"}`,
		"not JSON":          `refused`,
		"not an object":     `["error"]`,
		"empty":             ``,
		"an issue's bundle": `{"bundle":{},"error":{"class":"state","handle":"` + handle + `","state":"enrolled"}}`,
	} {
		if r := Of([]byte(doc)); r != nil {
			t.Errorf("%s: read %+v", name, r)
		}
	}
}

func TestAWrappedRefusalCarriesTheFailuresMessageAndItsCause(t *testing.T) {
	cause := errors.New("sudo failed")
	r := Of([]byte(`{"error":{"class":"state","handle":"` + handle + `","state":"enrolled"}}`)).Wrap(cause)
	if r.Error() != "sudo failed" || !errors.Is(r, cause) {
		t.Errorf("error %q, cause not wrapped", r.Error())
	}
	got, ok := errors.AsType[*Refused](error(r))
	if !ok || got.State != "enrolled" {
		t.Errorf("not found as a typed Refused: %v", got)
	}
}
