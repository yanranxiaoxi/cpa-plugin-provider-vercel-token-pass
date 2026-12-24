package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

var errNoModels = errors.New("该 Key 的目录未返回可用的 Token Pass 模型，请确认所属团队已订阅。")
var errCreditsDenied = errors.New("Vercel 拒绝此 API Key 读取额度（HTTP 403），余额未知，不代表额度用尽。")
var errNoPass = errors.New("该 Key 所属团队没有活跃的 Token Pass。")

// fx receives team-specific Token Pass annotations from the coding-agent API.
// The public credits endpoint may be available even if the fx route is forbidden.
func (c client) passGET(k credential, path string, out any) error {
	if k.Disabled || strings.TrimSpace(k.Key) == "" {
		return errors.New("Vercel 凭据已禁用或缺失")
	}
	for i, base := range []string{strings.TrimSuffix(gateway, "/v1") + "/coding-agent/v1", gateway} {
		var r api.HTTPResponse
		if err := c.call(abi.MethodHostHTTPDo, c.request(base+path, k.Key, nil), &r); err != nil {
			return err
		}
		if i == 0 && (r.StatusCode == 404 || r.StatusCode == 405 || (path == "/credits" && r.StatusCode == 403)) {
			continue
		}
		if path == "/credits" && r.StatusCode == 403 {
			return errCreditsDenied
		}
		if err := status(r.StatusCode, r.Headers); err != nil {
			return err
		}
		if json.Unmarshal(r.Body, out) != nil {
			return errors.New("Vercel Token Pass 响应格式异常")
		}
		return nil
	}
	return errors.New("Vercel Token Pass 接口不可用")
}

type passModel struct {
	ID, Name, Description, Type, Kind string
	Created                           int64
	OwnedBy                           string          `json:"owned_by"`
	Pass                              json.RawMessage `json:"token_pass"`
	FastVariantOf                     string          `json:"fast_variant_of"`
	Context                           int64           `json:"context_window"`
	Max                               int64           `json:"max_tokens"`
	Modalities                        struct{ Input, Output []string }
	Parameters                        []string `json:"supported_parameters"`
	Tags                              []string
	Reasoning                         []struct {
		Type   string
		Values []string
	} `json:"reasoning_options"`
}

func (m passModel) thinking() *api.ThinkingSupport {
	t := &api.ThinkingSupport{}
	for _, opt := range m.Reasoning {
		switch opt.Type {
		case "toggle":
			t.ZeroAllowed = true
		case "effort":
			for _, v := range opt.Values {
				if v == "none" {
					t.ZeroAllowed = true
				} else if v != "" && !slices.Contains(t.Levels, v) {
					t.Levels = append(t.Levels, v)
				}
			}
		}
	}
	if len(m.Reasoning) == 0 && !slices.Contains(m.Tags, "reasoning") && !slices.Contains(m.Parameters, "reasoning") {
		return nil
	}
	return t
}

func (c client) models(k credential) (api.ModelResponse, error) {
	out := api.ModelResponse{Provider: provider, Models: []api.ModelInfo{}}
	if k.Disabled {
		return out, nil
	}
	var catalog struct{ Data []passModel }
	if err := c.passGET(k, "/models", &catalog); err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for _, m := range catalog.Data {
		id := strings.TrimSpace(m.ID)
		// Require a JSON boolean, not a truthy string or mere membership in the gateway.
		if string(m.Pass) != "true" || id == "" || seen[id] || m.Kind == "router" ||
			(m.Type != "" && m.Type != "language") || m.FastVariantOf != "" ||
			strings.HasSuffix(id, "-fast") || strings.HasSuffix(id, "-ultrafast") ||
			(len(m.Modalities.Output) > 0 && !slices.Contains(m.Modalities.Output, "text")) {
			continue
		}
		seen[id] = true
		out.Models = append(out.Models, api.ModelInfo{
			ID: id, Name: id, DisplayName: cmp.Or(m.Name, id), Description: m.Description,
			Object: "model", Type: "vercel", Created: m.Created, OwnedBy: cmp.Or(m.OwnedBy, "vercel"),
			ContextLength: max(0, m.Context), MaxCompletionTokens: max(0, m.Max), OutputTokenLimit: max(0, m.Max),
			SupportedGenerationMethods: []string{"chat", "responses"},
			SupportedInputModalities:   m.Modalities.Input, SupportedOutputModalities: []string{"text"},
			SupportedParameters: m.Parameters, Thinking: m.thinking(),
		})
	}
	if len(out.Models) == 0 {
		return out, errNoModels
	}
	return out, nil
}

type passCredits struct {
	Granted   json.Number `json:"granted"`
	Remaining json.Number `json:"remaining"`
	Reset     string      `json:"resets_at"`
	Window    *struct {
		Limit, Used json.Number
		Reset       string `json:"resets_at"`
	}
}

func (c client) credits(k credential) (passCredits, json.Number, error) {
	var data struct {
		Pass    json.RawMessage `json:"token_pass"`
		Balance json.Number
	}
	if err := c.passGET(k, "/credits", &data); err != nil {
		return passCredits{}, "", err
	}
	if string(data.Pass) == "null" {
		return passCredits{}, "", errNoPass
	}
	var pass passCredits
	if json.Unmarshal(data.Pass, &pass) != nil {
		return passCredits{}, "", errors.New("Vercel 未返回有效的套餐额度字段")
	}
	return pass, data.Balance, nil
}

func passReset(s string) string {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC().Format(time.RFC3339)
	}
	return ""
}

func (c client) quota(k credential) (api.QuotaFetchResponse, error) {
	var out api.QuotaFetchResponse
	p, balance, err := c.credits(k)
	if err != nil {
		return out, err
	}
	left, err := p.Remaining.Float64()
	if err != nil || left < 0 {
		return out, errors.New("Vercel Token Pass 暂时无法读取套餐余额")
	}
	out.Subscription = &api.QuotaSubscription{Plan: "Vercel Token Pass", TierName: "Vercel Token Pass", TierID: provider}
	metric := func(key, label string, value float64) {
		out.Summary = append(out.Summary, api.QuotaMetric{Key: key, Label: label, Value: value, Format: "currency", Currency: "USD"})
	}
	label := "套餐剩余"
	if reset := passReset(p.Reset); reset != "" {
		label += " · 重置 " + reset
	}
	metric("remaining", label, left)
	group := api.QuotaGroup{DisplayName: "Token Pass"}
	if w := p.Window; w != nil {
		limit, e1 := w.Limit.Float64()
		used, e2 := w.Used.Float64()
		if e1 == nil && e2 == nil && limit > 0 && used >= 0 {
			avail := max(0, limit-used)
			group.Buckets = append(group.Buckets, api.QuotaBucket{Window: "5h", RemainingFraction: avail / limit, ResetTime: passReset(w.Reset), Description: fmt.Sprintf("5 小时 · 剩余 $%g / $%g", avail, limit)})
		}
	}
	if total, e := p.Granted.Float64(); e == nil && total > 0 && total >= left {
		metric("granted", "账期授予", total)
		group.Buckets = append(group.Buckets, api.QuotaBucket{Window: "monthly", RemainingFraction: left / total, ResetTime: passReset(p.Reset), Description: fmt.Sprintf("账期 · 剩余 $%g / $%g", left, total)})
	}
	if len(group.Buckets) > 0 {
		out.Groups = []api.QuotaGroup{group}
	}
	if v, e := balance.Float64(); e == nil {
		metric("gateway_balance", "普通 Gateway 余额（独立）", v)
	}
	return out, nil
}

func (c client) upstreamError(k credential, code int, h http.Header, body []byte) error {
	if code != 403 && code != 429 {
		return status(code, h)
	}
	var payload struct {
		Error struct{ Type, Message string }
	}
	if json.Unmarshal(body, &payload) != nil {
		return status(code, h)
	}
	e := payload.Error
	monthly := code == 403 && e.Type == "no_providers_available" && strings.HasPrefix(e.Message, "Your Vercel Token Pass credits are used up until your next billing cycle")
	window := code == 429 && e.Type == "rate_limit_exceeded" && strings.HasPrefix(e.Message, "Your Vercel Token Pass 5-hour limit is used up")
	if !monthly && !window {
		return status(code, h)
	}
	msg := "Vercel Token Pass 5 小时额度已用尽"
	if monthly {
		msg = "Vercel Token Pass 本账期额度已用尽"
	}
	err := abi.NewError("credential_quota", msg, 429)
	err.Retryable = true
	if n, e := strconv.Atoi(h.Get("Retry-After")); e == nil && n > 0 {
		err.RetryAfterSeconds = n
		return err
	}
	if p, _, e := c.credits(k); e == nil {
		var reset string
		if monthly {
			reset = p.Reset
		} else if p.Window != nil {
			reset = p.Window.Reset
		}
		if t, e := time.Parse(time.RFC3339, reset); e == nil && t.After(time.Now()) {
			err.RetryAfterSeconds = int(math.Ceil(time.Until(t).Seconds()))
		}
	}
	return err
}
