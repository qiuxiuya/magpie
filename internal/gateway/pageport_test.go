package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A page on the gateway's own port (`magpie web`, the app's Browser access
// there, both defaulting to it) takes the requests the gateway doesn't
// answer, and the gateway keeps its own: its client routes, its own /api,
// and / for a program reading where magpie answers. A browser asking /
// gets the page, so both keep their address.
func TestPageAndGatewayShareOnePort(t *testing.T) {
	s := New()
	s.SetPage(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("X-Page", r.URL.Path)
		rw.WriteHeader(http.StatusNoContent)
	}))
	h := s.pageOrFront()
	do := func(method, path, accept string) (code int, page, body string) {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.RemoteAddr = "127.0.0.1:50001"
		if accept != "" {
			r.Header.Set("Accept", accept)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		b, _ := io.ReadAll(w.Result().Body)
		return w.Code, w.Header().Get("X-Page"), string(b)
	}

	for _, path := range []string{"/api/state", "/assets/app.js", "/boot.js", "/plugin-pages/x/index.html"} {
		if code, page, body := do("GET", path, ""); code != http.StatusNoContent || page != path {
			t.Errorf("%s: %d %q %s", path, code, page, body)
		}
	}
	// a browser's entry is the page; a program's is the gateway's info
	if code, page, _ := do("GET", "/", "text/html,application/xhtml+xml"); code != http.StatusNoContent || page != "/" {
		t.Errorf("a browser on /: %d %q", code, page)
	}
	if code, page, body := do("GET", "/", ""); page != "" || code != http.StatusOK || !strings.Contains(body, `"name":"magpie"`) {
		t.Errorf("a program on /: %d %q %s", code, page, body)
	}
	// the gateway's own routes stay its own
	for _, c := range []struct{ method, path, accept string }{
		{"GET", "/v1/models", ""},
		{"GET", "/v1", ""},
		{"GET", "/api/hello", ""},
		{"GET", "/api/tags", ""},
		{"GET", "/v1/magpie/statusline", ""},
		{"GET", "/agent/claude/v1/models", ""},
	} {
		if code, page, _ := do(c.method, c.path, c.accept); page != "" || code >= 300 {
			t.Errorf("%s %s: %d %q, want the gateway's", c.method, c.path, code, page)
		}
	}
	// and a client route is the gateway's whatever method reaches it: its
	// own 405 rather than the page
	if code, page, _ := do("POST", "/api/hello", ""); page != "" || code != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/hello: %d %q", code, page)
	}
	// taken off, the gateway serves its port alone again
	s.SetPage(nil)
	if code, page, _ := do("GET", "/api/state", ""); page != "" || code != http.StatusNotFound {
		t.Errorf("page off, /api/state: %d %q", code, page)
	}
}
