//go:build gatewayonly

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/gatewaymode"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
)

func TestGatewayOnly(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Run("browser", func(t *testing.T) {
		unexpected := func() bool { t.Fatal("unexpected agent or container detection"); return false }
		if on, _ := gatewaymode.Decide(false, unexpected, unexpected); !on {
			t.Fatal("standalone gateway mode is off")
		}
		gw := gateway.New()
		gw.SetBrowser(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
		for _, path := range []string{"/", "/boot.js", "/app.js", "/api/providers", "/api/usage"} {
			r := httptest.NewRequest("GET", path, nil)
			r.Header.Set("Accept", "text/html")
			w := httptest.NewRecorder()
			gw.Front().ServeHTTP(w, r)
			if w.Code != http.StatusNoContent {
				t.Errorf("browser route %s: got %d", path, w.Code)
			}
		}
	})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected upstream path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"chatcmpl-test","object":"chat.completion","model":"m1","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`))
	}))
	defer up.Close()
	if err := provider.Save(provider.Provider{ID: "fake", Name: "Fake", Key: "k", Models: []string{"m1"}, Chat: up.URL + "/v1"}); err != nil {
		t.Fatal(err)
	}
	h := gateway.New().Handler()
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/v1/models", 200},
		{"GET", gateway.AgentPath + "codex/v1/models", 404},
		{"POST", gateway.AgentConfigPath, 404},
		{"GET", provider.RemoteAgentModelsPath, 404},
		{"GET", "/v1/magpie/usage", 404},
		{"POST", "/v1/magpie/usage/requests", 404},
		{"POST", "/mcp/test", 404},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.RemoteAddr = "127.0.0.1:50000"
		r.Header.Set("User-Agent", "claude-cli/2.0")
		r.Header.Set("Authorization", "Bearer "+gateway.TokenFor("codex"))
		r.Header.Set(gateway.AgentHeader, "claude")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || tc.status == 200 && !strings.Contains(w.Body.String(), "m1") {
			t.Errorf("%s: %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"fake/m1","messages":[{"role":"user","content":"hi"}]}`))
	r.RemoteAddr = "127.0.0.1:50000"
	r.Header.Set("User-Agent", "claude-cli/2.0")
	r.Header.Set("Authorization", "Bearer "+gateway.TokenFor("codex"))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "hello") {
		t.Fatalf("chat: %d %s", w.Code, w.Body.String())
	}
	rows := usage.Load(time.Time{})
	if len(rows) != 1 || rows[0].Agent != "" || rows[0].Subagent != "" || rows[0].ParentAgent != "" {
		t.Fatalf("unexpected usage: %+v", rows)
	}
}
