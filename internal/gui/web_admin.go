package gui

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/yetone/magpie/internal/settings"
	"golang.org/x/crypto/bcrypt"
)

// webAdmin is shared by the browser page and its management routes, never
// by the native window or the gateway. A new listener starts with no sessions.
type webAdmin struct {
	revision [32]byte
	http.Handler
	file     string
	cookie   string
	mu       sync.Mutex
	sessions map[string]time.Time
	retry    time.Time
}

func adminPage(port string, page http.Handler) *webAdmin {
	return &webAdmin{Handler: page, file: filepath.Join(settings.Dir(), "web-admin.bcrypt"), cookie: "magpie_admin_" + port, sessions: make(map[string]time.Time)}
}

const adminPath = "/_magpie/admin"

func (a *webAdmin) allow(w http.ResponseWriter, r *http.Request) bool {
	submit := r.URL.Path == adminPath && r.Method == http.MethodPost
	if submit {
		if ownPageCheck()(r) != nil {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return false
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil {
			http.Error(w, "Invalid form", http.StatusBadRequest)
			return false
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	// The desktop browser listener and magpie web may share one password file.
	hash, err := os.ReadFile(a.file)
	setup := errors.Is(err, os.ErrNotExist)
	if !setup && err != nil {
		http.Error(w, "Cannot read administrator credentials", 500)
		return false
	}
	revision := sha256.Sum256(hash)
	if a.revision != revision {
		clear(a.sessions)
		a.revision = revision
	}
	var session string
	for _, c := range r.CookiesNamed(a.cookie) {
		if now.Before(a.sessions[c.Value]) {
			session = c.Value
			break
		}
	}
	if session != "" && r.URL.Path != adminPath {
		return true
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !submit && (r.Method != "GET" || strings.HasPrefix(r.URL.Path, "/api/") || !strings.Contains(r.Header.Get("Accept"), "text/html")) {
		http.Error(w, "Administrator login required", http.StatusUnauthorized)
		return false
	}
	mode := r.PostForm.Get("mode")
	change := session != "" && (mode == "change" || (!submit && r.URL.Query().Get("mode") == "change"))
	signOut := func() bool {
		delete(a.sessions, session)
		http.SetCookie(w, &http.Cookie{Name: a.cookie, Path: webMountPath() + "/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, webMountPath()+"/", http.StatusSeeOther)
		return false
	}
	if submit && mode == "logout" {
		return signOut()
	}
	form := func(code int, msg string) bool {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(code)
		_ = adminForm.Execute(w, map[string]any{"Setup": setup, "Change": change, "Home": webMountPath() + "/", "Action": webMountPath() + adminPath, "Error": msg})
		return false
	}
	if !submit || (mode == "change" && !change) {
		if change {
			return form(200, "")
		}
		return form(401, "")
	}
	password := r.PostForm.Get("password")
	if setup != (mode == "setup") {
		return form(409, "管理员状态已变更，请重新提交。")
	}
	if !setup {
		current := password
		if change {
			current = r.PostForm.Get("current")
		}
		if now.Before(a.retry) {
			return form(429, "请稍后再试。")
		}
		if len(current) > 72 || bcrypt.CompareHashAndPassword(hash, []byte(current)) != nil {
			a.retry = time.Now().Add(time.Second)
			return form(401, "管理员密码错误。")
		}
		if change && current == password {
			return form(400, "新密码不能与当前密码相同。")
		}
	}
	if setup || change {
		if utf8.RuneCountInString(strings.TrimSpace(password)) < 10 || len(password) > 72 || password != r.PostForm.Get("confirm") {
			return form(400, "密码至少 10 个字符、最多 72 字节，且两次输入须一致。")
		}
		hash, err = bcrypt.GenerateFromPassword([]byte(password), 12)
		if err != nil || saveAdminHash(a.file, hash, change) != nil {
			return form(500, "无法保存管理员密码，请刷新页面后重试。")
		}
		a.revision = sha256.Sum256(hash)
		clear(a.sessions)
		if change {
			return signOut()
		}
	}
	for id, until := range a.sessions {
		if !now.Before(until) {
			delete(a.sessions, id)
		}
	}
	id := rand.Text()
	a.sessions[id] = now.Add(12 * time.Hour)
	http.SetCookie(w, &http.Cookie{Name: a.cookie, Value: id, Path: webMountPath() + "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: 43200})
	http.Redirect(w, r, webMountPath()+"/", http.StatusSeeOther)
	return false
}

// Publish a complete hash. Initial setup never replaces another process’s password.
func saveAdminHash(path string, hash []byte, replace bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".admin-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(hash)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if replace {
		return os.Rename(f.Name(), path)
	}
	return os.Link(f.Name(), path)
}

var adminForm = template.Must(template.New("admin").Parse(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>magpie · 管理员</title>
<style>body{color-scheme:light dark;background:Canvas;color:CanvasText;font:16px system-ui;margin:0;display:grid;place-items:center;min-height:100vh}form{width:min(86vw,360px);display:grid;gap:16px}input,button{font:inherit;padding:12px;border:1px solid #8888;border-radius:9px}h1,p{margin:0}small{opacity:.8}button{cursor:pointer;background:#265bc8;color:white}</style>
<form method="post" action="{{.Action}}"><strong>magpie</strong><h1>{{if .Change}}修改管理员密码{{else if .Setup}}设置管理员密码{{else}}管理员登录{{end}}</h1>
{{if .Change}}<small>修改成功后，所有浏览器需重新登录。</small><input type="hidden" name="mode" value="change"><input type="password" name="current" required placeholder="当前密码" autocomplete="current-password">{{else if .Setup}}<input type="hidden" name="mode" value="setup">{{end}}
{{if or .Setup .Change}}<small>至少 10 个字符，最多 72 字节。</small><input type="password" name="password" placeholder="新密码" required autocomplete="new-password"><input type="password" name="confirm" required placeholder="确认新密码" autocomplete="new-password">{{else}}<input type="password" name="password" placeholder="管理员密码" required autofocus autocomplete="current-password">{{end}}
{{if .Error}}<p role="alert">{{.Error}}</p>{{end}}<button>{{if .Change}}保存并重新登录{{else if .Setup}}保存并登录{{else}}登录{{end}}</button>{{if .Change}}<a href="{{.Home}}">取消</a>{{end}}</form></html>`))
