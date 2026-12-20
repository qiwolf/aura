package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"html/template"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/go-oauth2/oauth2/v4/manage"
)

// Single-operator, trusted network deployment. No password, private signing material
// or registered client secret is part of the editable Aura catalog.
type authConfig struct {
	Username, Subject, Email string
	EmailVerified            bool
	Salt, PasswordHash       string
	SigningKey               string
	Clients                  map[string]clientConfig
}
type clientConfig struct {
	Redirect, Secret string
	AllowNoPKCE      bool
}
type provider struct {
	cfg                 authConfig
	origin, issuer, kid string
	signing             *rsa.PrivateKey
	salt, digest        []byte
	slots               chan struct{}
	mu                  sync.Mutex
	sessions            map[string]*deviceSession
	sessionPath         string
	retired             bool
	verify              sync.Mutex
	failed              []time.Time
	manager             *manage.Manager
	grants              *grantStore
}

const realm = "/realms/aura"
const protocol = realm + "/protocol/openid-connect/"
const sessionLifetime = 90 * 24 * time.Hour
const sessionName = "aura_session"
const csrfName = "aura_form"
const iterations = 600000

func randomID() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
func readPrivate(name string) ([]byte, error) {
	st, e := os.Stat(name)
	// Windows exposes DOS read-only attributes via Mode; access is controlled by directory ACLs.
	if e != nil || !st.Mode().IsRegular() || (runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0) {
		return nil, errors.New("认证文件不存在或权限过宽，请设置为 0600")
	}
	return os.ReadFile(name)
}
func newProvider(path, host string) (*provider, error) {
	raw, e := readPrivate(path)
	if e != nil {
		return nil, e
	}
	var cfg authConfig
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || !key.MatchString(cfg.Username) || !key.MatchString(cfg.Subject) || cfg.Email == "" || cfg.SigningKey == "" {
		return nil, errors.New("认证配置缺失或无效")
	}
	salt, e := hex.DecodeString(cfg.Salt)
	if e != nil || len(salt) < 16 {
		return nil, errors.New("密码盐无效")
	}
	digest, e := hex.DecodeString(cfg.PasswordHash)
	if e != nil || len(digest) != 32 {
		return nil, errors.New("密码摘要无效")
	}
	for id, c := range cfg.Clients {
		u, e := url.Parse(c.Redirect)
		if !key.MatchString(id) || len(c.Secret) < 32 || e != nil || !validURL(c.Redirect) || u.Fragment != "" || strings.ContainsAny(c.Redirect, "*?#") || u.Scheme == "http" && !isLoopback(u.Hostname()) {
			return nil, errors.New("客户端注册无效")
		}
	}
	raw, e = readPrivate(filepath.Join(filepath.Dir(path), cfg.SigningKey))
	if e != nil {
		return nil, e
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("需要 PKCS8 签名密钥")
	}
	parsed, e := x509.ParsePKCS8PrivateKey(block.Bytes)
	rsaKey, ok := parsed.(*rsa.PrivateKey)
	if e != nil || !ok || rsaKey.N.BitLen() < 2048 || rsaKey.Validate() != nil {
		return nil, errors.New("RSA 签名密钥无效")
	}
	sum := sha256.Sum256(x509.MarshalPKCS1PublicKey(&rsaKey.PublicKey))
	p := &provider{cfg: cfg, origin: "http://" + host, issuer: "http://" + host + realm, kid: hex.EncodeToString(sum[:12]), signing: rsaKey, salt: salt, digest: digest, slots: make(chan struct{}, 2), sessions: map[string]*deviceSession{}}
	p.initManager()
	return p, nil
}
func cookieVal(r *http.Request, k string) string {
	if c, e := r.Cookie(k); e == nil {
		return c.Value
	}
	return ""
}
func setCookie(w http.ResponseWriter, k, v string, age int) {
	http.SetCookie(w, &http.Cookie{Name: k, Value: v, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func (p *provider) passwordOK(name, password string) bool {
	digest, e := pbkdf2.Key(sha256.New, password, p.salt, iterations, 32)
	return e == nil && subtle.ConstantTimeCompare(digest, p.digest) == 1 && name == p.cfg.Username
}
func (p *provider) checkLimit() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for len(p.failed) > 0 && time.Since(p.failed[0]) > time.Minute {
		p.failed = p.failed[1:]
	}
	return len(p.failed) < 8
}

const authPage = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}}</title><style>
*{box-sizing:border-box}body{margin:0;min-height:100svh;display:grid;place-items:center;color:white;background:#0a0920 url(/veil.webp) center/cover;font:15px -apple-system,BlinkMacSystemFont,Arial,sans-serif}main{width:min(380px,90vw);padding:32px;background:linear-gradient(145deg,#ffffff1c,#12102cab);border:1px solid #ffffff38;box-shadow:0 24px 80px #07061666;border-radius:30px;backdrop-filter:blur(25px)}h1{font:italic 70px Georgia,serif;letter-spacing:-4px;text-align:center;margin:0 0 28px}sup{font:24px serif;vertical-align:top}label{display:block;color:#eceafa}input,button{font:inherit;width:100%;border-radius:15px;border:1px solid #ffffff40;padding:14px 16px;margin:9px 0 20px;color:white;background:#0a09233d}button{color:#19162c;background:#f5f2ff;cursor:pointer;margin:5px 0 0}p{color:#ffd6db}input:focus-visible,button:focus-visible{outline:2px solid #c3c0ff;outline-offset:2px}</style>
<main><h1>Aura<sup>✦</sup></h1>`

var loginTemplate = template.Must(template.New("login").Parse(authPage + `<form method="post" action="/login"><input type="hidden" name="csrf" value="{{.CSRF}}"><input type="hidden" name="next" value="{{.Next}}"><label>账号<input name="username" autocomplete="username" required autofocus></label><label>密码<input name="password" type="password" autocomplete="current-password" required></label>{{if .Error}}<p role="alert">{{.Error}}</p>{{end}}<button type="submit">登录</button></form></main></html>`))

func (p *provider) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "same-origin")
	next := "/"
	if s := r.FormValue("next"); validLaunch(s) || strings.HasPrefix(s, protocol+"auth?") && !strings.ContainsAny(s, "\r\n#") {
		next = s
	}
	render := func(code int, msg string) {
		csrf := randomID()
		setCookie(w, csrfName, csrf, 600)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(code)
		loginTemplate.Execute(w, struct{ Title, CSRF, Next, Error string }{"登录 Aura", csrf, next, msg})
	}
	if r.Method == "GET" {
		render(200, "")
		return
	}
	if r.Method != "POST" || r.Header.Get("Origin") != p.origin {
		http.Error(w, "请求来源无效", 403)
		return
	}
	if r.PostFormValue("csrf") == "" || r.PostFormValue("csrf") != cookieVal(r, csrfName) {
		render(403, "登录页面已过期，请重新输入账号和密码。")
		return
	}
	if !p.checkLimit() {
		render(429, "尝试次数过多，请稍后重试")
		return
	}
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	default:
		render(429, "请稍后重试")
		return
	}
	if !p.passwordOK(r.PostFormValue("username"), r.PostFormValue("password")) {
		p.mu.Lock()
		p.failed = append(p.failed, time.Now())
		p.mu.Unlock()
		render(401, "账号或密码不正确")
		return
	}
	sid := p.issueSession(cookieVal(r, sessionName), r.UserAgent())
	if sid == "" {
		render(503, "登录会话已满或存储不可用")
		return
	}
	setCookie(w, csrfName, "", -1)
	sessionCookie(w, r, sid)
	http.Redirect(w, r, next, http.StatusSeeOther)
}
func (p *provider) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeaders(w)
		if "http://"+r.Host != p.origin {
			http.Error(w, "请求来源无效", 403)
			return
		}
		if strings.HasPrefix(r.URL.Path, realm+"/") || r.URL.Path == "/login" {
			r.Body = http.MaxBytesReader(w, r.Body, 16384)
		}
		switch r.URL.Path {
		case "/api/security":
			p.security(w, r)
			return
		case "/login":
			p.login(w, r)
			return
		case "/veil.webp":
			next.ServeHTTP(w, r)
			return
		case realm + "/.well-known/openid-configuration":
			p.discovery(w, r)
			return
		case protocol + "certs":
			p.jwks(w)
			return
		case protocol + "token":
			p.exchange(w, r)
			return
		case protocol + "userinfo":
			p.userInfo(w, r)
			return
		case protocol + "auth":
			p.authorize(w, r)
			return
		case "/logout":
			if r.Method != "POST" || r.Header.Get("Origin") != p.origin || r.Header.Get("X-Aura") != "1" {
				http.Error(w, "无效请求", 403)
				return
			}
			p.mu.Lock()
			delete(p.sessions, sessionKey(cookieVal(r, sessionName)))
			err := p.saveSessions()
			p.mu.Unlock()
			if err != nil {
				http.Error(w, "无法保存退出状态", 503)
				return
			}
			setCookie(w, sessionName, "", -1)
			w.WriteHeader(204)
			return
		}
		if !p.authorized(w, r, next) {
			return
		}
		w.Header().Set("X-Aura-Signed-In", "1")
		next.ServeHTTP(w, r)
	})
}
func isLoopback(s string) bool { a, e := netip.ParseAddr(s); return e == nil && a.IsLoopback() }

func authHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
}
