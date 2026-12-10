package scim

import (
	"encoding/json"
	"testing"
)

// Microsoft Entra ID sends booleans as the strings "True" and "False" in
// PATCH operations; reading them as anything else would leave a departed
// employee active.
func TestActiveAcceptsEntraStrings(t *testing.T) {
	cases := map[string]bool{`true`: true, `false`: false, `"True"`: true, `"False"`: false, `"true"`: true}
	for raw, want := range cases {
		var b flexBool
		if err := json.Unmarshal([]byte(raw), &b); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		if bool(b) != want {
			t.Errorf("%s: got %v, want %v", raw, b, want)
		}
	}
	var b flexBool
	if err := json.Unmarshal([]byte(`"maybe"`), &b); err == nil {
		t.Error(`"maybe" was accepted as a boolean`)
	}
}
