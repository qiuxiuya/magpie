//go:build gatewayonly

package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

func TestGatewayOnlySurface(t *testing.T) {
	t.Setenv("MAGPIE_NO_ACCOUNTS", "0")
	if !settings.AccountDiscoveryOff() || len(provider.Accounts()) != 0 {
		t.Fatal("gateway-only build permits subscription discovery")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	handler := gateway.New().Handler()
	for _, tc := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/v1/models", true},
		{"POST", "/v1/chat/completions", true},
		{"POST", "/v1/responses", true},
		{"POST", "/v1/messages", true},
		{"GET", "/v1beta/models", true},
		{"POST", gateway.AgentConfigPath, false},
		{"GET", provider.RemoteAgentModelsPath, false},
		{"GET", gateway.ClaudeRunsPath, false},
		{"POST", "/mcp/run/example", false},
		{"POST", gateway.MemoryMCPPath, false},
		{"GET", gateway.ArtifactPagePath + "example", false},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}"))
		req.RemoteAddr = "127.0.0.1:12345"
		handler.ServeHTTP(w, req)
		if (w.Code != 404) != tc.want || (tc.want && tc.method == "GET" && w.Code != 200) {
			t.Errorf("%s %s returned %d, want registered=%t", tc.method, tc.path, w.Code, tc.want)
		}
	}
}
