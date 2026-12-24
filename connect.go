package main

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

//go:embed connect.html
var connectPage []byte

type keyLogin struct {
	until time.Time
	busy  bool
	auth  *api.AuthData
}

func (s *service) startKey() (api.AuthLoginStartResponse, error) {
	origin := strings.TrimRight(strings.TrimSpace(os.Getenv("CPA_ORIGIN")), "/")
	if origin != "" {
		u, e := url.Parse(origin)
		if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return api.AuthLoginStartResponse{}, errors.New("invalid CPA_ORIGIN")
		}
		origin += "/"
	}
	state := "key-" + rand.Text()
	d := &keyLogin{until: time.Now().Add(5 * time.Minute)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.manual) >= 32 {
		return api.AuthLoginStartResponse{}, errors.New("请稍后再发起登录")
	}
	s.manual[state] = d
	time.AfterFunc(time.Until(d.until), func() { s.mu.Lock(); defer s.mu.Unlock(); delete(s.manual, state) })
	return api.AuthLoginStartResponse{Provider: provider, State: state, URL: origin + "v0/resource/plugins/" + pluginID + "/connect#" + state, ExpiresAt: d.until}, nil
}
func (s *service) pollKey(state string) api.AuthLoginPollResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.manual[state]
	if d == nil || !time.Now().Before(d.until) {
		return api.AuthLoginPollResponse{Status: api.AuthLoginStatusError, Message: "请重新发起接入"}
	}
	if d.auth == nil {
		return api.AuthLoginPollResponse{Status: api.AuthLoginStatusPending}
	}
	delete(s.manual, state)
	return api.AuthLoginPollResponse{Status: api.AuthLoginStatusSuccess, Auth: *d.auth}
}
func keyReply(code int, message string) api.ManagementResponse {
	b, _ := json.Marshal(object{"message": message})
	return api.ManagementResponse{StatusCode: code, Headers: http.Header{"Content-Type": {"application/json"}, "Cache-Control": {"no-store"}}, Body: b}
}
func (s *service) manage(c client, r api.ManagementRequest) api.ManagementResponse {
	if r.Method == "GET" && strings.HasSuffix(r.Path, "/connect") {
		return api.ManagementResponse{StatusCode: 200, Headers: http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-store"}, "Referrer-Policy": {"no-referrer"}, "Content-Security-Policy": {"default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"}}, Body: connectPage}
	}
	var in struct{ State, Key string }
	if r.Method != "POST" || !strings.HasSuffix(r.Path, "/"+provider+"/connect") || len(r.Body) > 8192 || json.Unmarshal(r.Body, &in) != nil || in.Key == "" || len(in.Key) > 4096 || strings.ContainsAny(in.Key, " \t\r\n") {
		return keyReply(400, "请检查 API Key")
	}
	s.mu.Lock()
	d := s.manual[in.State]
	if d == nil || d.busy || d.auth != nil || !time.Now().Before(d.until) {
		s.mu.Unlock()
		return keyReply(409, "登录已处理或失效")
	}
	d.busy = true
	s.mu.Unlock()
	defer func() { s.mu.Lock(); d.busy = false; s.mu.Unlock() }()
	raw, _ := json.Marshal(object{"type": provider, "auth_kind": "oauth", "oauth_provider": provider, "api_key": in.Key})
	k, err := parse(raw)
	if err != nil {
		return keyReply(400, "无效的 API Key")
	}
	out, err := s.catalog(c, k, true)
	if err != nil && !errors.Is(err, errNoModels) {
		return keyReply(422, "模型目录查询失败："+err.Error()+"。未保存密钥。")
	}
	_, quotaErr := c.quota(k)
	if errors.Is(quotaErr, errNoPass) {
		return keyReply(422, errNoPass.Error()+" 未保存密钥。")
	}
	if len(out.Models) == 0 {
		msg := errNoModels.Error()
		if quotaErr != nil {
			msg += " " + quotaErr.Error()
		}
		return keyReply(422, msg+" 未保存密钥。")
	}
	msg := "验证成功，请返回 CPAMC 等待保存认证文件。"
	if quotaErr != nil {
		msg += " 额度查询失败：" + quotaErr.Error()
	}
	auth := k.auth(raw, "")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.manual[in.State] != d || !time.Now().Before(d.until) {
		return keyReply(409, "登录已失效")
	}
	d.auth = &auth
	return keyReply(200, msg)
}

// Authorization snapshots are short-lived, per API key. Only the
// upstream catalog can populate them, never the caller's requested model ID.
type snapshot struct {
	done  chan struct{}
	until time.Time
	out   api.ModelResponse
	err   error
}

func (s *service) catalog(c client, k credential, force bool) (api.ModelResponse, error) {
	if k.Disabled {
		return api.ModelResponse{Provider: provider, Models: []api.ModelInfo{}}, nil
	}
	id := sha256.Sum256([]byte(k.Key))
	now := time.Now()
	s.catalogMu.Lock()
	if old := s.catalogs[id]; old != nil && (old.until.IsZero() || now.Before(old.until.Add(-refreshAhead(force)))) {
		s.catalogMu.Unlock()
		<-old.done
		return old.out, old.err
	}
	for key, v := range s.catalogs {
		if !v.until.IsZero() && !now.Before(v.until) {
			delete(s.catalogs, key)
		}
	}
	entry := &snapshot{done: make(chan struct{})}
	s.catalogs[id] = entry
	s.catalogMu.Unlock()
	defer func() {
		s.catalogMu.Lock()
		defer s.catalogMu.Unlock()
		entry.until = time.Now().Add(5 * time.Minute)
		if entry.err != nil || len(entry.out.Models) == 0 {
			delete(s.catalogs, id)
		}
		close(entry.done)
	}()
	entry.out, entry.err = c.models(k)
	return entry.out, entry.err
}

// CPA may request the same catalog several times during a single reload.
func refreshAhead(force bool) time.Duration {
	if force {
		return 5*time.Minute - 30*time.Second
	}
	return 0
}
