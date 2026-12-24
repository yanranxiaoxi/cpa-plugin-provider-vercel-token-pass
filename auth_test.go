package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func TestKeyOnly(t *testing.T) {
	s := newService(nil)
	defer s.Close()
	start, err := s.dispatch(abi.MethodAuthLoginStart, []byte(`{"Provider":"vercel-token-pass"}`))
	if err != nil || !strings.Contains(start.(api.AuthLoginStartResponse).URL, "/connect#key-") {
		t.Fatal("expected local key page")
	}
	if _, err := parse([]byte(`{"type":"vercel-token-pass","access_token":"legacy"}`)); err == nil {
		t.Fatal("accepted non-key credential")
	}
	raw := []byte(`{"type":"vercel-token-pass","api_key":"fixture","priority":17,"excluded_models":["example"]}`)
	k, e := parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	s.host = vcCatalogMock(t, k, vcRoute("/coding-agent/v1/models", 200, `{"data":[{"id":"example","token_pass":true}]}`)).host
	req, _ := json.Marshal(api.AuthRefreshRequest{AuthID: "existing", StorageJSON: raw})
	out, e := s.dispatch(abi.MethodAuthRefresh, req)
	if e != nil {
		t.Fatal(e)
	}
	a := out.(api.AuthRefreshResponse).Auth
	if a.ID != "existing" || !bytes.Equal(a.StorageJSON, raw) {
		t.Fatal("lost rules or identity")
	}
}
func TestCreditsFallbackAndDenied(t *testing.T) {
	k := credential{Type: provider, Key: "fixture"}
	denied := vcRoute("/coding-agent/v1/credits", 403, `{"error":"private"}`)
	q, err := vcCatalogMock(t, k, denied, vcRoute("/v1/credits", 200, `{"token_pass":{"remaining":"12.5"}}`)).quota(k)
	if err != nil || len(q.Summary) != 1 || q.Summary[0].Value != 12.5 {
		t.Fatal("failed credits fallback", err)
	}
	for _, marked := range []bool{true, false} {
		body, _ := json.Marshal(object{"data": []object{{"id": "test", "token_pass": marked}}})
		c := vcCatalogMock(t, k, vcRoute("/coding-agent/v1/models", 200, string(body)), denied, vcRoute("/v1/credits", 403, `{"error":"private"}`))
		s := newService(c.host)
		l, _ := s.startKey()
		b, _ := json.Marshal(object{"state": l.State, "key": k.Key})
		r := s.manage(c, api.ManagementRequest{Method: "POST", Path: "/" + provider + "/connect", Body: b})
		if (r.StatusCode == 200) != marked || !bytes.Contains(r.Body, []byte("403")) || bytes.Contains(r.Body, []byte("private")) || bytes.Contains(r.Body, []byte(k.Key)) {
			t.Fatalf("unexpected result: %d %s", r.StatusCode, r.Body)
		}
		if (s.pollKey(l.State).Status == api.AuthLoginStatusSuccess) != marked {
			t.Fatal("wrong save decision")
		}
		s.Close()
	}
}
