package main

import (
	"encoding/json"
	"testing"
)

func TestCredentialNote(t *testing.T) {
	var id string
	for _, note := range []string{"主账号", "备用账号", ""} {
		raw, err := json.Marshal(map[string]string{"type": provider, "uid": "fixture", "runtime_key": "fixture", "control_key": "fixture", "api_key": "fixture", "note": note})
		if err != nil {
			t.Fatal(err)
		}
		k, err := parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		auth := k.auth(raw, "sample.json")
		if auth.Metadata["note"] != note || auth.FileName != "sample.json" || auth.ID == "" || (id != "" && id != auth.ID) {
			t.Fatal("note missing or credential identity changed")
		}
		id = auth.ID
	}
}
