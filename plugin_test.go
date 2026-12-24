package main

import (
	"bytes"
	"encoding/json"
	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func fixtureHost(t *testing.T, hits *atomic.Int32) hostFunc {
	return func(method string, b []byte) ([]byte, error) {
		var req api.HTTPRequest
		if method != abi.MethodHostHTTPDo || json.Unmarshal(b, &req) != nil {
			t.Errorf("unexpected RPC: %s", method)
			return nil, nil
		}
		data := ""
		switch {
		case strings.HasSuffix(req.URL, "/models"):
			hits.Add(1)
			data = `{"data":[{"id":"synthetic/chat","type":"language","token_pass":true,"architecture":{"output_modalities":["text"]}}]}`
		case strings.HasSuffix(req.URL, "/credits"):
			data = `{"token_pass":{"remaining":"1"}}`
		case req.URL == gateway+"/chat/completions":
			if req.Headers.Get("Authorization") != "Bearer fixture-test" || !bytes.Contains(req.Body, []byte(`"model":"synthetic/chat"`)) {
				t.Error("missing credential or original ID")
			}
			data = `{"choices":[]}`
		default:
			t.Errorf("unexpected target %s", req.URL)
		}
		return json.Marshal(object{"ok": true, "result": api.HTTPResponse{StatusCode: 200, Headers: http.Header{}, Body: []byte(data)}})
	}
}
func TestManualLoginAndAdmission(t *testing.T) {
	t.Setenv("CPA_ORIGIN", "https://proxy.example/prefix/")
	var hits atomic.Int32
	s := newService(fixtureHost(t, &hits))
	defer s.Close()
	c := client{host: s.host}
	l, err := s.startKey()
	if err != nil || !strings.HasSuffix(l.URL, "/connect#"+l.State) {
		t.Fatal("bad link")
	}
	body, _ := json.Marshal(object{"state": l.State, "key": "fixture-test"})
	r := api.ManagementRequest{Method: "POST", Path: "/" + provider + "/connect", Body: body}
	if res := s.manage(c, r); res.StatusCode != 200 || bytes.Contains(res.Body, []byte("fixture-test")) {
		t.Fatal("login or disclosure", res.StatusCode)
	}
	if s.manage(c, r).StatusCode != 409 {
		t.Fatal("replay")
	}
	p := s.pollKey(l.State)
	if p.Status != api.AuthLoginStatusSuccess || s.pollKey(l.State).Status != api.AuthLoginStatusError {
		t.Fatal("poll")
	}
	req := api.ExecutorRequest{StorageJSON: p.Auth.StorageJSON, Model: "not-in-catalog", Payload: []byte(`{"messages":[]}`)}
	if _, err := s.execute(c, req, "", false); err == nil {
		t.Fatal("unauthorized model")
	}
	req.Model = "synthetic/chat"
	if _, err := s.execute(c, req, "", false); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.catalog(c, credential{Type: provider, Key: "other"}, true); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if hits.Load() != 2 {
		t.Fatal("catalog not isolated/coalesced", hits.Load())
	}
}
func TestStrictRoute(t *testing.T) {
	var doc map[string]json.RawMessage
	_ = json.Unmarshal([]byte(`{"providerOptions":{"gateway":{"only":["other"]}},"provider_options":{},"service_tier":"fast","tools":[{"type":"function"}],"reasoning":{"effort":"high"}}`), &doc)
	if restrictPass(doc) != nil || len(doc) != 3 || string(doc["providerOptions"]) != `{"gateway":{"only":["token-pass"]}}` || doc["reasoning"] == nil {
		t.Fatal(doc)
	}
	doc["tools"] = json.RawMessage(`[{"type":"web_search"}]`)
	if restrictPass(doc) == nil {
		t.Fatal("paid tool accepted")
	}
}
