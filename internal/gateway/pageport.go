package gateway

import (
	"net/http"
	"strings"
	"sync/atomic"
)

// A page on the gateway's own port.
//
// `magpie web`, `magpie serve --web` and the app's Browser access serve the
// app's page; beside the gateway they listen on a port of their own, and
// the page's port hands the gateway's client routes to it (onePort). When
// the page's address is the gateway's (the default now), there is one
// listener to share: the gateway serves both, its own routes through
// Front and everything else through the page. The page keeps its own key,
// allow list and certificate guards; the gateway keeps its own.

// PageOnNetwork has the gateway listen on every interface though Settings
// doesn't share it: `magpie web --lan`, or Browser access on the network,
// whose page is on the gateway's port. The page is reached there with its
// own key; the gateway's client routes still answer other machines only
// as Settings says (remoteKeyed, which reads the gateway's address, not
// where this listener is). Set before the gateway listens; clearing it
// moves it back with Relisten.
var PageOnNetwork atomic.Bool

// pageHandler holds the page served on the gateway's port.
type pageHandler struct{ h http.Handler }

// SetPage serves h, the page, on the gateway's own port for the requests
// the gateway doesn't answer: the UI, its assets and its /api. nil takes
// the page off, and the gateway alone serves the port again. It may be
// called while the gateway serves (the app turning Browser access on or
// off, a new key).
func (s *Server) SetPage(h http.Handler) {
	if h == nil {
		s.page.Store(nil)
		return
	}
	s.page.Store(&pageHandler{h: h})
}

// HasPage reports whether a page is served on the gateway's port.
func (s *Server) HasPage() bool { return s.page.Load() != nil }

// pageOrFront is what the gateway's listener serves with a page on its
// port: the page for the requests the gateway doesn't answer, Front for
// its own and its clients', judged exactly as on the gateway's port alone.
func (s *Server) pageOrFront() http.Handler {
	front := s.Front() // builds the routes ownRequest reads
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if p := s.page.Load(); p != nil && !s.ownsRequest(r) {
			p.h.ServeHTTP(rw, r)
			return
		}
		front.ServeHTTP(rw, r)
	})
}

// ownsRequest: the gateway answers r itself, not the page on its port.
func (s *Server) ownsRequest(r *http.Request) bool {
	// / is both the gateway's info line (a version, a pid: what Running,
	// ServedBy and the CLI read) and the page's entry: a browser gets the
	// page, everything else the info, so neither loses its address
	if r.URL.Path == "/" {
		return !wantsPage(r)
	}
	// the client routes are the gateway's whatever method reaches them,
	// as ClientPath has them, so a wrong method is its 405, not the page's
	if ClientPath(r.URL.Path) || strings.HasPrefix(r.URL.Path, AgentPath) {
		return true
	}
	if s.matchedPattern(r) != "" {
		return true
	}
	// a known route reached with another method is a 405 of the gateway's
	for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodDelete, http.MethodPut, http.MethodPatch, http.MethodHead, http.MethodOptions} {
		if m == r.Method {
			continue
		}
		rr := r.Clone(r.Context())
		rr.Method = m
		if s.matchedPattern(rr) != "" {
			return true
		}
	}
	return false
}

// matchedPattern is the gateway pattern r is routed to, "" for none: "/"
// is the gateway's own not-found fallback, which the page answers too.
func (s *Server) matchedPattern(r *http.Request) string {
	m := s.own.Load()
	if m == nil {
		return ""
	}
	_, pattern := m.Handler(r)
	if pattern == "" || pattern == "/" {
		return ""
	}
	return pattern
}

// wantsPage: a browser asking for the page itself, rather than a program
// reading where magpie answers (ServedBy's plain GET of /).
func wantsPage(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html")
}
