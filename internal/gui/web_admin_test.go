package gui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestWebAdminSetupAndLogin(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	page := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	start := func() http.Handler { return webHandler("3430", "link-key", "", nil, adminPage("3430", page)) }
	h := start()
	request := func(path string, form url.Values, cookie *http.Cookie, want int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if form != nil {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Accept", "text/html")
		r.AddCookie(&http.Cookie{Name: "magpie_web_3430", Value: "link-key"})
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: %d want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w
	}
	if !strings.Contains(request("/", nil, nil, 401).Body.String(), "name=\"confirm\"") {
		t.Fatal("no setup form")
	}
	request("/api/caller-keys", nil, nil, 401)
	request("/api/passkeys", nil, nil, 401)
	setup := url.Values{"mode": {"setup"}, "password": {"test-admin-password"}, "confirm": {"different"}}
	request(adminPath, setup, nil, 400)
	setup.Set("confirm", setup.Get("password"))
	login := request(adminPath, setup, nil, 303)
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly {
		t.Fatal("missing private session")
	}
	request("/api/caller-keys", nil, cookies[0], 204)
	h = start()
	request("/api/caller-keys", nil, cookies[0], 401)
	request(adminPath, setup, nil, 409)
	request(adminPath, url.Values{"password": {"incorrect"}}, nil, 401)
	h = start()
	loginForm := url.Values{"password": {setup.Get("password")}}
	first := request(adminPath, loginForm, nil, 303).Result().Cookies()[0]
	second := request(adminPath, loginForm, nil, 303).Result().Cookies()[0]
	out := request(adminPath, url.Values{"mode": {"logout"}}, first, 303)
	if deleted := out.Result().Cookies(); len(deleted) != 1 || deleted[0].MaxAge >= 0 {
		t.Fatal("logout did not expire the session cookie")
	}
	request("/api/caller-keys", nil, first, 401)
	request("/api/caller-keys", nil, second, 204)
	other := h
	h = start()
	third := request(adminPath, loginForm, nil, 303).Result().Cookies()[0]
	request(adminPath+"?mode=change", nil, third, 200)
	change := url.Values{"mode": {"change"}, "current": {setup.Get("password")}, "password": {"new-admin-password"}, "confirm": {"new-admin-password"}}
	request(adminPath, change, nil, 401)
	request(adminPath, change, third, 303)
	request("/api/caller-keys", nil, third, 401)
	h = other
	request("/api/caller-keys", nil, second, 401)
	request(adminPath, loginForm, nil, 401)
	h = start()
	request(adminPath, url.Values{"password": {change.Get("password")}}, nil, 303)
}
