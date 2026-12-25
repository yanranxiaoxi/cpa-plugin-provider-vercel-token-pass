package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

type credential struct {
	Note          string `json:"note,omitempty"`
	Type          string `json:"type"`
	OAuthProvider string `json:"oauth_provider,omitempty"`
	Key           string `json:"api_key,omitempty"`
	Disabled      bool   `json:"disabled,omitempty"`
	Prefix        string `json:"prefix,omitempty"`
	Proxy         string `json:"proxy_url,omitempty"`
}

func parse(raw []byte) (credential, error) {
	var k credential
	if json.Unmarshal(raw, &k) != nil || k.Type != provider || (k.OAuthProvider != "" && k.OAuthProvider != provider) || k.Key == "" || len(k.Key) > 4096 || strings.IndexFunc(k.Key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return credential{}, errors.New("请使用 Vercel AI Gateway API Key 重新接入")
	}
	return k, nil
}

func (k credential) auth(raw []byte, name string) api.AuthData {
	// Preserve the identity of API keys already connected through CPAMC.
	sum := sha256.Sum256([]byte("key:" + k.Key + "\x00"))
	next := time.Now().Add(24 * time.Hour)
	meta := object{"note": k.Note, "auth_kind": "oauth", "oauth_provider": provider}
	id := fmt.Sprintf("%s-%x", provider, sum[:10])
	if name == "" {
		name = id + ".json"
	}
	return api.AuthData{ID: id, Provider: provider, FileName: name, Label: "Vercel Token Pass · " + id[len(id)-6:], Disabled: k.Disabled, Prefix: k.Prefix, ProxyURL: k.Proxy, StorageJSON: raw, Metadata: meta, Attributes: map[string]string{"auth_provider": provider}, NextRefreshAfter: next}
}
