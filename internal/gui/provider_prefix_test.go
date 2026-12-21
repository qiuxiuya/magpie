package gui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// Saving a provider's model prefix stores it, and a form that doesn't
// name it keeps it; an empty string clears it.
func TestProviderSavePrefix(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	post := func(body string) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/provider/save", strings.NewReader(body)))
		if w.Code != 200 {
			t.Fatalf("save: %d %s", w.Code, w.Body)
		}
	}
	const form = `"id":"relay","name":"Relay","chat":"http://127.0.0.1:1/v1","models":["m1"]`
	post(`{` + form + `,"key":"k","prefix":"Mine","new":true}`)
	p, err := provider.Find("relay")
	if err != nil || p.Prefix != "mine" {
		t.Fatalf("saved prefix: %+v %v", p, err)
	}
	post(`{` + form + `,"from":"relay"}`)
	p, err = provider.Find("relay")
	if err != nil || p.Prefix != "mine" {
		t.Fatalf("omitted prefix: %+v %v", p, err)
	}
	post(`{` + form + `,"from":"relay","prefix":""}`)
	p, err = provider.Find("relay")
	if err != nil || p.Prefix != "" {
		t.Fatalf("cleared prefix: %+v %v", p, err)
	}
}
