package main

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const heartbeatGrace = 35 * time.Second

type deviceSession struct {
	ID, Name                                     string
	Created, LastSeen, LastActivity, HiddenSince time.Time
	Days, Away, Idle                             int
	Locked                                       bool
	Epoch                                        uint64
	PIN                                          []byte
	Failures                                     int
	visible                                      map[string]time.Time
	synced                                       time.Time
}

type sessionDisk struct {
	Account string
	Devices map[string]*deviceSession
}

func sessionKey(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

func (p *provider) accountVersion() string {
	return sessionKey(p.origin + "\x00" + p.kid + "\x00" + p.cfg.Subject + "\x00" + p.cfg.Username + "\x00" + p.cfg.Salt + "\x00" + p.cfg.PasswordHash)
}

func (p *provider) loadSessions() error {
	if _, err := os.Lstat(p.sessionPath); os.IsNotExist(err) {
		return nil
	}
	b, err := readPrivate(p.sessionPath)
	if err != nil {
		return err
	}
	var file sessionDisk
	if json.Unmarshal(b, &file) != nil || file.Devices == nil || len(file.Devices) > 128 {
		return errors.New("会话文件损坏，请移走 sessions.json 后重新登录")
	}
	if file.Account != p.accountVersion() {
		return nil
	}
	now := time.Now()
	for k, s := range file.Devices {
		if s == nil || !s.valid(now) || s.ID == "" || s.Epoch == 0 || s.Failures >= 5 || !validPolicy(s.Days, s.Away, s.Idle) {
			continue
		}
		s.visible = make(map[string]time.Time)
		// After a restart a device with a PIN must re-establish its physical presence.
		if len(s.PIN) > 0 {
			s.lock()
		}
		p.sessions[k] = s
	}
	return nil
}

// Call with p.mu held. Store only session token hashes, never bearer credentials.
func (p *provider) saveSessions() error {
	if p.retired {
		return errors.New("认证已更改")
	}
	if p.sessionPath == "" {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(p.sessionPath), ".sessions-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(sessionDisk{p.accountVersion(), p.sessions})
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), p.sessionPath)
}

func freshDevice(ua string) *deviceSession {
	platform, browser := "未知设备", "浏览器"
	for _, pair := range [][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"}} {
		if strings.Contains(ua, pair[0]) {
			platform = pair[1]
			break
		}
	}
	for _, pair := range [][2]string{{"Edg", "Edge"}, {"Firefox", "Firefox"}, {"FxiOS", "Firefox"}, {"CriOS", "Chrome"}, {"Chrome", "Chrome"}, {"Safari", "Safari"}} {
		if strings.Contains(ua, pair[0]) {
			browser = pair[1]
			break
		}
	}
	now := time.Now()
	return &deviceSession{ID: randomID(), Name: platform + " · " + browser, Created: now, LastActivity: now, LastSeen: now, synced: now, Days: 30, Away: 300, Idle: 1800, Epoch: 1, visible: make(map[string]time.Time)}
}

func (p *provider) newSession(old string) string { return p.issueSession(old, "") }
func (p *provider) issueSession(old, ua string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	for k, s := range p.sessions {
		if !s.valid(now) {
			delete(p.sessions, k)
		}
	}
	prev := p.sessions[sessionKey(old)]
	if len(p.sessions) >= 128 && prev == nil {
		return ""
	}
	id := randomID()
	s := freshDevice(ua)
	if prev != nil {
		s.Days, s.Away, s.Idle = prev.Days, prev.Away, prev.Idle
		s.ID, s.PIN = prev.ID, prev.PIN
		delete(p.sessions, sessionKey(old))
	}
	p.sessions[sessionKey(id)] = s
	if err := p.saveSessions(); err != nil {
		delete(p.sessions, sessionKey(id))
		return ""
	}
	return id
}

func sessionCookie(w http.ResponseWriter, r *http.Request, sid string) {
	http.SetCookie(w, &http.Cookie{Name: sessionName, Value: sid, MaxAge: int(sessionLifetime.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Path: "/", Secure: r.TLS != nil || r.Context().Value(edgeRequest{}) == true})
}

func (s *deviceSession) valid(now time.Time) bool {
	return now.Before(s.Created.Add(sessionLifetime)) && now.Before(s.LastActivity.Add(time.Duration(s.Days)*24*time.Hour))
}

func (s *deviceSession) lock() {
	if !s.Locked {
		s.Epoch++
		s.Locked = true
		clear(s.visible)
	}
}

func (s *deviceSession) checkLock(now time.Time) {
	if s.Locked {
		return
	}
	if len(s.PIN) > 0 && s.Idle > 0 && now.Sub(s.LastActivity) >= time.Duration(s.Idle)*time.Second {
		s.lock()
		return
	}

	for page, t := range s.visible {
		if now.Sub(t) > heartbeatGrace {
			delete(s.visible, page)
		}
	}
	if len(s.visible) > 0 || s.Away < 0 || len(s.PIN) == 0 {
		return
	}
	since := s.HiddenSince
	if since.IsZero() {
		since = s.LastSeen.Add(heartbeatGrace)
	}
	if now.Sub(since) >= time.Duration(max(5, s.Away))*time.Second {
		s.lock()
	}
}

// Caller holds p.mu. Probes and proxy requests never prolong a session.
func (p *provider) lookup(id string) *deviceSession {
	if id == "" || p.retired {
		return nil
	}
	s := p.sessions[sessionKey(id)]
	now := time.Now()
	if s == nil || !s.valid(now) {
		return nil
	}
	s.checkLock(now)
	return s
}
func (p *provider) grantEpoch(id string) uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.lookup(id)
	if s == nil || s.Locked {
		return 0
	}
	return s.Epoch
}
func (p *provider) active(id string) bool { return p.grantEpoch(id) != 0 }

func (p *provider) pulse(id, page string, visible, activity bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.lookup(id)
	if s == nil || s.Locked || page == "" || len(page) > 128 {
		return false
	}
	now := time.Now()
	if visible {
		if _, ok := s.visible[page]; !ok && len(s.visible) >= 128 {
			return false
		}
		s.visible[page] = now
		s.HiddenSince = time.Time{}
		if activity {
			s.LastActivity = now
		}
	} else {
		delete(s.visible, page)
		if len(s.visible) == 0 && s.HiddenSince.IsZero() {
			s.HiddenSince = now
		}
	}
	s.LastSeen = now
	if now.Sub(s.synced) >= 5*time.Minute {
		if p.saveSessions() != nil {
			return false
		}
		s.synced = now
	}
	return true
}

func validLaunch(path string) bool {
	u, err := url.ParseRequestURI(path)
	return err == nil && len(path) <= 8192 && strings.HasPrefix(path, "/go/") && key.MatchString(strings.TrimPrefix(u.Path, "/go/")) && !strings.ContainsAny(path, "\r\n#\\")
}

func (p *provider) authorized(w http.ResponseWriter, r *http.Request, next http.Handler) bool {
	p.mu.Lock()
	s := p.lookup(cookieVal(r, sessionName))
	locked := s != nil && s.Locked
	p.mu.Unlock()
	if s != nil && !locked {
		return true
	}
	path := r.URL.Path
	if r.Method == "GET" {
		home := path == "/" || path == "/index.html"
		if locked && (home || slices.Contains([]string{"/desktop.js", "/app.js", "/security.js", "/security.css", "/finish.css", "/desktop.css", "/brands.js"}, path)) {
			w.Header().Set("X-Aura-Locked", "1")
			next.ServeHTTP(w, r)
			return false
		}
		if !locked && home {
			http.Redirect(w, r, "/login", 303)
			return false
		}
		if src := r.URL.RequestURI(); validLaunch(src) {
			dest := "/login?next="
			if locked {
				dest = "/?resume="
			}
			http.Redirect(w, r, dest+url.QueryEscape(src), 303)
			return false
		}
	}
	if locked {
		http.Error(w, "请先解锁 Aura", 423)
	} else {
		http.Error(w, "请先登录 Aura", 401)
	}
	return false
}

type securityInput struct {
	Action, Password, ID, Page string
	PIN                        *string
	Days, Away, Idle           *int
	Visible, Activity          bool
}

func validPolicy(days, away, idle int) bool {
	return (days == 7 || days == 30 || days == 90) && away >= -1 && away <= 86400 && (idle == -1 || idle > 0 && idle <= 86400)
}

func validPIN(pin string) bool {
	return len(pin) >= 4 && len(pin) <= 8 && strings.Trim(pin, "0123456789") == ""
}

// The device id is unique per sign-in. A separate account secret prevents
// offline PIN checking from a copy of the session database alone.
func (p *provider) pinHash(id, pin string) []byte {
	mac := hmac.New(sha256.New, p.digest)
	mac.Write([]byte("Aura PIN\x00" + id))
	b, err := pbkdf2.Key(sha256.New, pin, mac.Sum(nil), iterations, 32)
	if err != nil {
		return nil
	}
	return b
}

func (p *provider) security(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(status int, message string) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"error": message})
	}
	sid := cookieVal(r, sessionName)
	var in securityInput
	if r.Method != "GET" {
		if r.Method != "POST" || r.Header.Get("Origin") != p.origin || r.Header.Get("X-Aura") != "1" {
			fail(403, "请求来源无效")
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.Action == "" {
			fail(400, "无效请求")
			return
		}
	}
	if in.Action == "pulse" {
		if in.Page == "" || len(in.Page) > 120 {
			fail(400, "无效页面")
			return
		}
		if p.pulse(sid, "portal:"+in.Page, in.Visible, in.Activity) {
			w.WriteHeader(204)
			return
		}
	}
	// Serialize expensive attempts, including retries from multiple tabs, without
	// holding the lock used on the proxy's request path.
	if in.Action == "settings" || in.Action == "unlock" {
		if !p.verify.TryLock() {
			fail(429, "请稍后重试")
			return
		}
		defer p.verify.Unlock()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.lookup(sid)
	if s == nil {
		fail(401, "请重新登录")
		return
	}
	if s.Locked && in.Action != "" && in.Action != "unlock" {
		fail(423, "请先解锁 Aura")
		return
	}
	save := func() bool {
		if p.saveSessions() != nil {
			fail(503, "会话存储不可用，请检查数据目录")
			return false
		}
		return true
	}
	switch in.Action {
	case "":
	case "pulse":
		fail(503, "活动状态未更新")
		return
	case "settings":
		if in.Days == nil || in.Away == nil || in.Idle == nil || !validPolicy(*in.Days, *in.Away, *in.Idle) {
			fail(400, "请检查登录时长和自动锁定时间")
			return
		}
		if in.PIN != nil && *in.PIN != "" && !validPIN(*in.PIN) {
			fail(400, "PIN 须为 4 至 8 位数字")
			return
		}
		id, epoch := s.ID, s.Epoch
		p.mu.Unlock()
		allowed := p.checkLimit()
		valid := allowed && p.passwordOK(p.cfg.Username, in.Password)
		var digest []byte
		if valid && in.PIN != nil && *in.PIN != "" {
			digest = p.pinHash(id, *in.PIN)
		}
		p.mu.Lock()
		if !allowed {
			fail(429, "尝试次数过多，请稍后重试")
			return
		}
		if !valid {
			p.failed = append(p.failed, time.Now())
			fail(403, "当前密码不正确")
			return
		}
		if p.lookup(sid) != s || s.Locked || s.Epoch != epoch {
			fail(401, "会话已变化，请刷新")
			return
		}
		prior := *s
		s.Days, s.Away, s.Idle = *in.Days, *in.Away, *in.Idle
		if in.PIN != nil {
			s.PIN = digest
			s.Failures = 0
		}
		s.LastActivity = time.Now()
		s.LastSeen = s.LastActivity
		s.HiddenSince = time.Time{}
		if !save() {
			*s = prior
			return
		}
	case "unlock":
		if !s.Locked {
			fail(409, "设备已解锁")
			return
		}
		if len(s.PIN) == 0 {
			fail(401, "请使用账号密码登录")
			return
		}
		if in.PIN == nil || !validPIN(*in.PIN) {
			fail(400, "PIN 须为 4 至 8 位数字")
			return
		}
		id, epoch := s.ID, s.Epoch
		p.mu.Unlock()
		digest := p.pinHash(id, *in.PIN)
		p.mu.Lock()
		if p.lookup(sid) != s || !s.Locked || s.Epoch != epoch {
			fail(401, "会话已变化，请刷新")
			return
		}
		if subtle.ConstantTimeCompare(digest, s.PIN) != 1 {
			s.Failures++
			if s.Failures >= 5 {
				delete(p.sessions, sessionKey(sid))
				if !save() {
					return
				}
				setCookie(w, sessionName, "", -1)
				fail(401, "PIN 已连续输错 5 次，请使用账号密码重新登录")
				return
			}
			if save() {
				fail(403, "PIN 不正确")
			}
			return
		}
		replacement := randomID()
		delete(p.sessions, sessionKey(sid))
		s.Failures = 0
		s.Locked = false
		s.LastActivity = time.Now()
		s.LastSeen = s.LastActivity
		s.HiddenSince = time.Time{}
		p.sessions[sessionKey(replacement)] = s
		if !save() {
			delete(p.sessions, sessionKey(replacement))
			return
		}
		sessionCookie(w, r, replacement)
	case "lock", "lockAll", "revoke", "revokeOthers":
		if in.Action == "lock" && in.ID == "" {
			in.ID = s.ID
		}
		found := in.Action == "revokeOthers"
		for k, d := range p.sessions {
			switch in.Action {
			case "lockAll":
				d.lock()
			case "lock":
				if in.ID != d.ID {
					continue
				}
				d.lock()
			case "revoke":
				if in.ID != d.ID {
					continue
				}
				delete(p.sessions, k)
			case "revokeOthers":
				if d != s {
					delete(p.sessions, k)
				}
			}
			found = true
		}
		if !found {
			fail(404, "该设备已注销")
			return
		}
		if !save() {
			return
		}
		if in.Action == "revoke" && in.ID == s.ID {
			setCookie(w, sessionName, "", -1)
			w.WriteHeader(204)
			return
		}
	default:
		fail(400, "未知操作")
		return
	}
	out := map[string]any{"locked": s.Locked, "pinSet": len(s.PIN) > 0}
	if !s.Locked {
		now := time.Now()
		devices := make([]map[string]any, 0, len(p.sessions))
		for _, d := range p.sessions {
			if !d.valid(now) {
				continue
			}
			d.checkLock(now)
			devices = append(devices, map[string]any{"id": d.ID, "name": d.Name, "current": d == s, "locked": d.Locked, "lastSeen": d.LastSeen.Unix()})
		}
		out["devices"], out["days"], out["away"], out["idle"] = devices, s.Days, s.Away, s.Idle
	}
	json.NewEncoder(w).Encode(out)
}
