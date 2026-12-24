package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	abi "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	api "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func (s *service) execute(c client, r api.ExecutorRequest, streamID string, stream bool) (any, error) {
	k, err := parse(r.StorageJSON)
	if err != nil {
		return nil, err
	}
	if k.Disabled {
		return nil, errors.New("Vercel Token Pass 凭据已禁用")
	}
	var body map[string]json.RawMessage
	if json.Unmarshal(r.Payload, &body) != nil || body == nil || r.Model == "" {
		return nil, abi.NewError("invalid_request", "invalid chat request", 400)
	}
	catalog, err := s.catalog(c, k, false)
	if err != nil {
		return nil, err
	}
	allowed := false
	for _, m := range catalog.Models {
		if m.ID == r.Model {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, abi.NewError("request_scoped", "模型不在当前套餐目录内", 400)
	}
	endpoint := gateway + "/chat/completions"
	responses := r.Format == "openai-response" || r.Format == "responses"
	if responses {
		endpoint = gateway + "/responses"
	}
	if err := restrictPass(body); err != nil {
		return nil, err
	}
	body["model"], _ = json.Marshal(r.Model)
	body["stream"], _ = json.Marshal(stream)
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req := c.request(endpoint, k.Key, payload)
	if !stream {
		var res api.HTTPResponse
		if err = c.call(abi.MethodHostHTTPDo, req, &res); err != nil {
			return nil, err
		}
		if err = c.upstreamError(k, res.StatusCode, res.Headers, res.Body); err != nil {
			return nil, err
		}
		if !json.Valid(res.Body) {
			return nil, abi.NewError("invalid_output", "invalid Vercel Token Pass JSON", 502)
		}
		return api.ExecutorResponse{Payload: res.Body, Headers: http.Header{"Content-Type": {"application/json"}}}, nil
	}
	if streamID == "" {
		return nil, errors.New("missing CPA stream ID")
	}
	req["headers"].(http.Header).Set("Accept", "text/event-stream")
	var res struct {
		Status  int    `json:"status_code"`
		Stream  string `json:"stream_id"`
		Headers http.Header
	}
	if err = c.call(abi.MethodHostHTTPDoStream, req, &res); err != nil {
		return nil, err
	}
	if res.Status < 200 || res.Status >= 300 {
		var data []byte
		if res.Stream != "" {
			read := object{"stream_id": res.Stream}
			for range 8 {
				var chunk struct {
					Payload []byte
					Done    bool
					Error   string
				}
				if c.call(abi.MethodHostHTTPStreamRead, read, &chunk) != nil || chunk.Error != "" || len(data)+len(chunk.Payload) > 65536 {
					break
				}
				data = append(data, chunk.Payload...)
				if chunk.Done {
					break
				}
			}
			_ = c.call(abi.MethodHostHTTPStreamClose, read, nil)
		}
		return nil, c.upstreamError(k, res.Status, res.Headers, data)
	}
	if res.Stream == "" {
		return nil, errors.New("missing HTTP stream ID")
	}
	go c.pipe(res.Stream, streamID, responses)
	return object{"headers": http.Header{"Content-Type": {"text/event-stream"}, "Cache-Control": {"no-cache"}}}, nil
}

// CPA delivers arbitrary HTTP chunks, but the chat translator consumes SSE lines.
func (c client) pipe(src, dst string, responses bool) {
	read := object{"stream_id": src}
	closeMsg := object{"stream_id": dst, "error": "Vercel Token Pass stream interrupted"}
	defer c.call(abi.MethodHostStreamClose, closeMsg, nil)
	defer c.call(abi.MethodHostHTTPStreamClose, read, nil)
	var buf []byte
	for {
		var chunk struct {
			Payload []byte
			Done    bool
			Error   string
		}
		if c.call(abi.MethodHostHTTPStreamRead, read, &chunk) != nil || chunk.Error != "" {
			return
		}
		buf = append(buf, chunk.Payload...)
		for len(buf) > 0 {
			i := bytes.IndexByte(buf, '\n') + 1
			if i == 0 {
				if !chunk.Done {
					break
				}
				i = len(buf)
			}
			line := bytes.TrimSpace(buf[:i])
			buf = buf[i:]
			if !bytes.HasPrefix(line, []byte("data:")) {
				continue
			}
			if c.call(abi.MethodHostStreamEmit, object{"stream_id": dst, "payload": append(bytes.Clone(line), '\n', '\n')}, nil) != nil {
				return
			}
			data := bytes.TrimSpace(line[5:])
			done := bytes.Equal(data, []byte("[DONE]"))
			if responses {
				var event struct{ Type string }
				if json.Unmarshal(data, &event) == nil {
					done = done || event.Type == "response.completed" || event.Type == "response.incomplete" || event.Type == "response.failed"
				}
			}
			if done {
				delete(closeMsg, "error")
				return
			}
		}
		if len(buf) > 16<<20 || chunk.Done {
			return
		}
	}
}

// Do not forward caller-controlled provider selection, BYOK, or fallback routes.
func restrictPass(body map[string]json.RawMessage) error {
	for key := range body {
		switch strings.ToLower(strings.ReplaceAll(key, "_", "")) {
		case "provideroptions", "provider", "models", "fallbacks", "gateway", "routing", "servicetier", "byok", "plugins", "speed", "fast", "fastmode", "websearchoptions":
			delete(body, key)
		}
	}
	var tools []struct{ Type string }
	if raw, ok := body["tools"]; ok {
		if json.Unmarshal(raw, &tools) != nil {
			return abi.NewError("request_scoped", "无效的工具定义", 400)
		}
		for _, tool := range tools {
			if tool.Type != "function" {
				return abi.NewError("request_scoped", "Token Pass 仅允许本地函数工具", 400)
			}
		}
	}
	body["providerOptions"] = json.RawMessage(`{"gateway":{"only":["token-pass"]}}`)
	return nil
}
