package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// Publish an immutable provider per account version. Each version owns its
// sessions and OIDC grants, so even a login racing a reset cannot reissue access.
type adminSite struct {
	next                          http.Handler
	host, path, code, sessionPath string
	writer                        sync.Mutex
	current                       atomic.Pointer[provider]
}

func withAdmin(next http.Handler, dir, path, host string, requireCode bool) (http.Handler, error) {
	a := &adminSite{next: next, host: host, path: path, sessionPath: filepath.Join(dir, "sessions.json")}
	if path == "" {
		base := filepath.Join(dir, "auth")
		a.path = filepath.Join(base, "admin.json")
		// A missing or unreadable file inside an existing auth directory must
		// never reopen initial setup.
		if _, err := os.Lstat(base); os.IsNotExist(err) {
			if requireCode {
				a.code = randomID()[:20]
				log.Printf("Aura setup code: %s", a.code)
			}
			return a, nil
		}
	}
	p, err := newProvider(a.path, host)
	if err != nil {
		return nil, err
	}
	p.sessionPath = a.sessionPath
	if err := p.loadSessions(); err != nil {
		return nil, err
	}
	a.current.Store(p)
	return a, nil
}

func (a *adminSite) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if p := a.current.Load(); p != nil {
		if r.URL.Path == "/setup" {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/api/admin" {
			p.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { a.account(w, r, p) })).ServeHTTP(w, r)
			return
		}
		p.wrap(a.next).ServeHTTP(w, r)
		return
	}
	authHeaders(w)
	if r.Host != a.host {
		http.Error(w, "请求来源无效", 403)
		return
	}
	switch r.URL.Path {
	case "/", "/index.html", "/login":
		http.Redirect(w, r, "/setup", 303)
	case "/veil.webp":
		a.next.ServeHTTP(w, r)
	case "/setup":
		a.setup(w, r)
	default:
		http.Error(w, "请先设置管理员", 401)
	}
}

var setupTemplate = template.Must(template.New("setup").Parse(authPage + `
<form method="post" action="/setup">
<h2 style="font-size:18px;margin:0 0 18px">创建管理员账号</h2>
<input type="hidden" name="csrf" value="{{.CSRF}}">
{{if .NeedCode}}<label>初始化码<input name="code" autocomplete="off" required placeholder="见服务启动日志 Aura setup code"></label>{{end}}
<label>管理员账号<input name="username" autocomplete="username" required maxlength="128" placeholder="字母、数字、下划线或连字符"></label>
<label>密码<input name="password" type="password" autocomplete="new-password" required placeholder="12 至 256 个字符"></label>
<label>确认密码<input name="confirm" type="password" autocomplete="new-password" required></label>
{{if .Error}}<p role="alert">{{.Error}}</p>{{end}}
<button type="submit">创建账号并前往登录</button></form></main></html>`))

func invalidAdmin(name, pw string) string {
	if !key.MatchString(name) {
		return "账号限 1 至 128 位字母、数字、下划线或连字符"
	}
	if n := utf8.RuneCountInString(pw); !utf8.ValidString(pw) || n < 12 || n > 256 || strings.TrimSpace(pw) == "" {
		return "密码须为 12 至 256 个字符，不能全为空格"
	}
	return ""
}

func encodePassword(c *authConfig, password string) error {
	salt := make([]byte, 24)
	rand.Read(salt)
	digest, err := pbkdf2.Key(sha256.New, password, salt, iterations, 32)
	if err == nil {
		c.Salt = hex.EncodeToString(salt)
		c.PasswordHash = hex.EncodeToString(digest)
	}
	return err
}

func (a *adminSite) setup(w http.ResponseWriter, r *http.Request) {
	// Same-origin form POSTs need an Origin header for CSRF validation.
	w.Header().Set("Referrer-Policy", "same-origin")
	render := func(status int, msg string) {
		csrf := randomID()
		setCookie(w, csrfName, csrf, 600)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		setupTemplate.Execute(w, struct {
			Title, CSRF, Error string
			NeedCode           bool
		}{"设置 Aura", csrf, msg, a.code != ""})
	}
	if r.Method == "GET" {
		render(200, "")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+a.host || r.ParseForm() != nil || r.PostFormValue("csrf") == "" || r.PostFormValue("csrf") != cookieVal(r, csrfName) {
		http.Error(w, "请刷新设置页后再试", 403)
		return
	}
	if a.code != "" && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(r.PostFormValue("code"))), []byte(a.code)) != 1 {
		render(403, "初始化码无效，请查看最近的启动日志")
		return
	}
	name, pw := r.PostFormValue("username"), r.PostFormValue("password")
	if msg := invalidAdmin(name, pw); msg != "" {
		render(400, msg)
		return
	}
	if pw != r.PostFormValue("confirm") {
		render(400, "两次密码不一致")
		return
	}
	a.writer.Lock()
	defer a.writer.Unlock()
	if a.current.Load() != nil {
		http.Error(w, "管理员已设置", 409)
		return
	}
	if err := a.create(name, pw); err != nil {
		log.Printf("初始化账号失败：%v", err)
		render(500, "初始化失败，请检查服务日志与数据目录权限")
		return
	}
	setCookie(w, csrfName, "", -1)
	http.Redirect(w, r, "/login", 303)
}

func (a *adminSite) create(name, pw string) error {
	base := filepath.Dir(a.path)
	tmp, err := os.MkdirTemp(filepath.Dir(base), ".setup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cfg := authConfig{Username: name, Subject: randomID(), Email: name + "@example.invalid", SigningKey: "key.pem"}
	if err = encodePassword(&cfg, pw); err != nil {
		return err
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(tmp, cfg.SigningKey), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0600); err != nil {
		return err
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	path := filepath.Join(tmp, "admin.json")
	if err = os.WriteFile(path, data, 0600); err != nil {
		return err
	}
	p, err := newProvider(path, a.host)
	if err != nil {
		return err
	}
	if err = os.Rename(tmp, base); err != nil {
		return err
	}
	p.sessionPath = a.sessionPath
	a.current.Store(p)
	return nil
}

func (a *adminSite) account(w http.ResponseWriter, r *http.Request, p *provider) {
	respond := func(name string) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"username": name})
	}
	if r.Method == "GET" {
		respond(p.cfg.Username)
		return
	}
	if r.Method != "PUT" {
		http.Error(w, "不支持该操作", 405)
		return
	}
	if r.Header.Get("Origin") != p.origin || r.Header.Get("X-Aura") != "1" {
		http.Error(w, "请求来源无效", 403)
		return
	}
	var input struct{ Username, CurrentPassword, NewPassword string }
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	dec.DisallowUnknownFields()
	if dec.Decode(&input) != nil || dec.Decode(new(any)) != io.EOF || input.CurrentPassword == "" {
		http.Error(w, "请填写当前密码并检查账号格式", 400)
		return
	}
	if input.NewPassword == "" && input.Username == p.cfg.Username {
		http.Error(w, "请修改账号或设置新密码", 400)
		return
	}
	if !key.MatchString(input.Username) {
		http.Error(w, "账号格式无效", 400)
		return
	}
	if input.NewPassword != "" {
		if msg := invalidAdmin(input.Username, input.NewPassword); msg != "" {
			http.Error(w, msg, 400)
			return
		}
	}
	a.writer.Lock()
	defer a.writer.Unlock()
	if a.current.Load() != p || !p.active(cookieVal(r, sessionName)) {
		http.Error(w, "请重新登录", 401)
		return
	}
	if !p.checkLimit() {
		http.Error(w, "尝试次数过多，请稍后重试", 429)
		return
	}
	if !p.passwordOK(p.cfg.Username, input.CurrentPassword) {
		p.mu.Lock()
		p.failed = append(p.failed, time.Now())
		p.mu.Unlock()
		http.Error(w, "当前密码不正确", 403)
		return
	}
	cfg := p.cfg
	cfg.Username = input.Username
	// A fresh salt invalidates even an older saved session file after a rename back.
	if input.NewPassword == "" {
		input.NewPassword = input.CurrentPassword
	}
	if err := encodePassword(&cfg, input.NewPassword); err != nil {
		http.Error(w, "密码更新失败", 500)
		return
	}
	if err := a.replace(cfg); err != nil {
		log.Printf("更新管理员失败：%v", err)
		http.Error(w, "保存失败，请检查认证目录权限", 500)
		return
	}
	setCookie(w, sessionName, "", -1)
	respond(cfg.Username)
}

// Validate and load the candidate before replacing the live file.
func (a *adminSite) replace(cfg authConfig) error {
	f, err := os.CreateTemp(filepath.Dir(a.path), ".admin-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(cfg)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	p, err := newProvider(f.Name(), a.host)
	if err != nil {
		return err
	}
	old := a.current.Load()
	old.mu.Lock()
	defer old.mu.Unlock()
	if err = os.Rename(f.Name(), a.path); err != nil {
		return err
	}
	old.retired = true
	p.sessionPath = a.sessionPath
	a.current.Store(p)
	return nil
}
