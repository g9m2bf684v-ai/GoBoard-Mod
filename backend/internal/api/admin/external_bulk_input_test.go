package admin

import (
	"encoding/json"
	"testing"
)

func TestExternalBatchBoolAcceptsBothPayloadForms(t *testing.T) {
	cases := map[string]bool{
		"true": true, "false": false, "1": true, "0": false,
	}
	for raw, want := range cases {
		var value externalBatchBool
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatalf("json.Unmarshal(%s): %v", raw, err)
		}
		if bool(value) != want {
			t.Fatalf("json.Unmarshal(%s) = %v, want %v", raw, value, want)
		}
	}
	for _, raw := range []string{"2", `"yes"`} {
		var value externalBatchBool
		if err := json.Unmarshal([]byte(raw), &value); err == nil {
			t.Fatalf("invalid ddns_enabled %s was accepted", raw)
		}
	}
}
