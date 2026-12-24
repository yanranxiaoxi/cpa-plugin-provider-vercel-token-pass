package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func vcCatalogMock(t *testing.T, k credential, routes ...api.HTTPResponse) client {
	t.Helper()
	return client{host: func(method string, raw []byte) ([]byte, error) {
		t.Helper()
		var req api.HTTPRequest
		if method != abi.MethodHostHTTPDo || json.Unmarshal(raw, &req) != nil || req.Method != "GET" || req.Headers.Get("Authorization") != "Bearer "+k.Key || len(routes) == 0 {
			t.Fatal("unexpected Vercel request")
		}
		u, err := url.Parse(req.URL)
		if err != nil || u.Scheme != "https" || u.Host != "ai-gateway.vercel.sh" || u.RawQuery != "" || req.Headers.Get("X-Vercel-AI-Gateway-Team") != "" {
			t.Fatal("wrong endpoint or team")
		}
		r := routes[0]
		routes = routes[1:]
		if u.Path != r.Headers.Get("Expected-Path") {
			t.Fatalf("unexpected path %s", u.Path)
		}
		return json.Marshal(object{"ok": true, "result": r})
	}}
}
func vcRoute(path string, status int, body string) api.HTTPResponse {
	return api.HTTPResponse{StatusCode: status, Headers: http.Header{"Expected-Path": {path}}, Body: []byte(body)}
}

func TestVCMarkedCatalog(t *testing.T) {
	k := credential{Type: provider, Key: "fixture"}
	r := vcRoute("/coding-agent/v1/models", 200, `{"data":[
 {"id":"example/future","type":"language","token_pass":true,"name":"Future","owned_by":"example","modalities":{"input":["text","image","pdf"],"output":["text"]},"supported_parameters":["tools","reasoning"],"context_window":200000,"max_tokens":10000,"reasoning_options":[{"type":"toggle"},{"type":"effort","values":["none","low","high","high","max"]}]},
 {"id":"example/future","token_pass":true},
 {"id":"example/future-fast","token_pass":true},
 {"id":"example/boost","fast_variant_of":"example/future","token_pass":true},
 {"id":"example/future-ultrafast","token_pass":true},
 {"id":"example/paid","token_pass":"true"},
 {"id":"example/off","token_pass":false},
 {"id":"example/router","kind":"router","token_pass":true},
 {"id":"example/audio","type":"audio","token_pass":true},
 {"id":"example/media","modalities":{"output":["video"]},"token_pass":true},
 {"id":"example/unknown"},
 {"id":"example/another","token_pass":true,"type":"language","tags":["reasoning"]}]}`)
	out, err := vcCatalogMock(t, k, r).models(k)
	if err != nil || len(out.Models) != 2 || out.Provider != provider {
		t.Fatal(out, err)
	}
	m := out.Models[0]
	if m.ID != "example/future" || m.Type != "vercel" || m.OwnedBy != "example" || m.ContextLength != 200000 || m.MaxCompletionTokens != 10000 || m.Thinking == nil || !m.Thinking.ZeroAllowed || !slices.Equal(m.Thinking.Levels, []string{"low", "high", "max"}) || !slices.Equal(m.SupportedGenerationMethods, []string{"chat", "responses"}) || !slices.Contains(m.SupportedInputModalities, "pdf") || !slices.Contains(m.SupportedParameters, "tools") {
		t.Fatal(m)
	}
	if out.Models[1].Thinking == nil || len(out.Models[1].Thinking.Levels) != 0 {
		t.Fatal("invented or lost reasoning")
	}
}

func TestVCCatalogFailsClosed(t *testing.T) {
	k := credential{Type: provider, Key: "fixture"}
	path := "/coding-agent/v1/models"
	for _, routes := range [][]api.HTTPResponse{
		{vcRoute(path, 200, `{"data":[{"id":"public"}]}`)},
		{vcRoute(path, 200, `{"data":[]}`)},
		{vcRoute(path, 200, `invalid`)},
		{vcRoute(path, 403, `{"error":"private"}`)},
		{vcRoute(path, 404, ""), vcRoute("/v1/models", 200, `{"data":[{"id":"public"}]}`)},
	} {
		out, err := vcCatalogMock(t, k, routes...).models(k)
		if err == nil || len(out.Models) != 0 || strings.Contains(err.Error(), "private") {
			t.Fatal("unmarked catalog admitted or raw upstream error leaked")
		}
	}
	k.Disabled = true
	if out, err := vcCatalogMock(t, k).models(k); err != nil || len(out.Models) > 0 {
		t.Fatal("disabled key used")
	}
}

func TestVCCredits(t *testing.T) {
	k := credential{Type: provider, Key: "fixture"}
	path := "/coding-agent/v1/credits"
	r := vcRoute(path, 200, `{"balance":"17.21","token_pass":{"granted":"20","remaining":"15","resets_at":"2030-04-01T08:00:00+08:00","window":{"limit":4,"used":"1.25","resets_at":"2030-03-09T00:00:00Z"}}}`)
	q, err := vcCatalogMock(t, k, r).quota(k)
	if err != nil || len(q.Groups) != 1 || len(q.Groups[0].Buckets) != 2 || len(q.Summary) != 3 || q.Summary[0].Value != 15 || q.Summary[2].Value != 17.21 {
		t.Fatal(q, err)
	}
	w, m := q.Groups[0].Buckets[0], q.Groups[0].Buckets[1]
	if w.Window != "5h" || w.RemainingFraction != 0.6875 || m.Window != "monthly" || m.RemainingFraction != 0.75 || m.ResetTime != "2030-04-01T00:00:00Z" {
		t.Fatal(w, m)
	}
	q, err = vcCatalogMock(t, k, vcRoute(path, 405, ""), vcRoute("/v1/credits", 200, `{"token_pass":{"remaining":"0","window":null}}`)).quota(k)
	if err != nil || len(q.Groups) != 0 || len(q.Summary) != 1 || q.Summary[0].Value != 0 || strings.Contains(q.Subscription.Plan, "Plus") {
		t.Fatal(q, err)
	}
	for _, raw := range []string{`{}`, `{"token_pass":null}`, `{"token_pass":{"remaining":null}}`, `{"token_pass":{"remaining":"NaN"}}`} {
		if _, err = vcCatalogMock(t, k, vcRoute(path, 200, raw)).quota(k); err == nil {
			t.Fatal("unknown credit misreported as available or exhausted")
		}
	}
}

func TestVCCooldownScope(t *testing.T) {
	k := credential{Type: provider, Key: "fixture"}
	window := []byte(`{"error":{"type":"rate_limit_exceeded","message":"Your Vercel Token Pass 5-hour limit is used up. Reset at ..."}}`)
	monthly := []byte(`{"error":{"type":"no_providers_available","message":"Your Vercel Token Pass credits are used up until your next billing cycle."}}`)
	e := vcCatalogMock(t, k).upstreamError(k, 429, http.Header{"Retry-After": {"123"}}, window).(*abi.Error)
	if e.Code != "credential_quota" || e.HTTPStatus != 429 || e.RetryAfterSeconds != 123 {
		t.Fatal(e)
	}
	reset := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	data := fmt.Sprintf(`{"token_pass":{"remaining":"0","resets_at":%q}}`, reset)
	e = vcCatalogMock(t, k, vcRoute("/coding-agent/v1/credits", 200, data)).upstreamError(k, 403, nil, monthly).(*abi.Error)
	if e.Code != "credential_quota" || e.HTTPStatus != 429 || e.RetryAfterSeconds < 3595 || e.RetryAfterSeconds > 3600 {
		t.Fatal(e)
	}
	for _, code := range []int{429, 403} {
		e = vcCatalogMock(t, k).upstreamError(k, code, nil, []byte(`{"error":{"type":"no_providers_available","message":"This API key is scoped to Vercel Token Pass and can only be used with Token Pass models."}}`)).(*abi.Error)
		if e.Code == "credential_quota" || e.HTTPStatus != code {
			t.Fatal(e)
		}
	}
}
