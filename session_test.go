package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessionPersistenceAndPIN(t *testing.T) {
	dir := t.TempDir()
	host := "desk.example"
	origin := "http://" + host
	load := func() *adminSite {
		h, err := withAdmin(http.NotFoundHandler(), dir, "", host, false)
		if err != nil {
			t.Fatal(err)
		}
		return h.(*adminSite)
	}
	site := load()
	pw := randomID()
	if err := site.create("operator", pw); err != nil {
		t.Fatal(err)
	}
	p := site.current.Load()
	sid, other := p.newSession(""), p.newSession("")
	request := func(token, path, body, from string, status int) *httptest.ResponseRecorder {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		r.Header.Set("X-Aura", "1")
		r.Header.Set("Origin", from)
		r.AddCookie(&http.Cookie{Name: sessionName, Value: token})
		w := httptest.NewRecorder()
		site.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("request %s returned %d, expected %d", path, w.Code, status)
		}
		return w
	}
	sec := func(body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		return request(sid, "/api/security", body, origin, status)
	}
	body, _ := json.Marshal(map[string]any{"action": "settings", "password": pw, "pin": "03267183", "away": 0, "idle": 1800, "days": 7})
	request(sid, "/api/security", string(body), "http://different.example", 403)
	sec(string(body), 200)
	saved, err := readPrivate(filepath.Join(dir, "sessions.json"))
	if err != nil || bytes.Contains(saved, []byte(sid)) || bytes.Contains(saved, []byte(pw)) || bytes.Contains(saved, []byte(`"03267183"`)) {
		t.Fatal("unsafe session file", err)
	}
	site = load()
	p = site.current.Load()
	if p.active(sid) || !p.active(other) {
		t.Fatal("restart state")
	}
	if strings.Contains(sec("", 200).Body.String(), "devices") {
		t.Fatal("locked device list")
	}
	request(sid, "/api/catalog", "", origin, 423)
	request(sid, "/api/admin", "", origin, 423)
	launch := "/go/demo?mode=wan&resume=%2Flibrary"
	if request(sid, launch, "", origin, 303).Header().Get("Location") != "/?resume="+url.QueryEscape(launch) {
		t.Fatal("lost destination")
	}
	if request("", launch, "", origin, 303).Header().Get("Location") != "/login?next="+url.QueryEscape(launch) {
		t.Fatal("missing login")
	}
	sec(`{"action":"unlock","pin":"1234"}`, 403)
	w := sec(`{"action":"unlock","pin":"03267183"}`, 200)
	next := w.Result().Cookies()[0]
	if !next.HttpOnly || next.MaxAge <= 0 || p.active(sid) || !p.active(next.Value) {
		t.Fatal("unlock token rotation")
	}
	sid = next.Value
	sec(`{"action":"lockAll"}`, 200)
	if p.active(other) || p.active(sid) {
		t.Fatal("lock all")
	}
	sec(`{"action":"revokeOthers"}`, 423)
	for range 4 {
		sec(`{"action":"unlock","pin":"8888"}`, 403)
	}
	site = load()
	sec(`{"action":"unlock","pin":"8888"}`, 401)
	site = load()
	sec(`{"action":"unlock","pin":"03267183"}`, 401)
	p = site.current.Load()
	sid = p.newSession("")
	sec(`{"action":"revokeOthers"}`, 200)
	request(other, "/api/security", "", origin, 401)
	request(sid, "/logout", "{}", origin, 204)
	site = load()
	sec("", 401)
}

func TestSessionVisibilityAndExpiry(t *testing.T) {
	p := &provider{sessions: map[string]*deviceSession{}}
	sid := p.newSession("")
	d := p.sessions[sessionKey(sid)]
	now := time.Now()
	d.Created = now.Add(-60 * 24 * time.Hour)
	d.LastActivity = now.Add(-29 * 24 * time.Hour)
	if !p.active(sid) || !p.pulse(sid, "portal", true, true) {
		t.Fatal("sliding renewal")
	}
	d.PIN = []byte("set")
	d.Away = 0
	p.pulse(sid, "proxy", true, false)
	p.pulse(sid, "portal", false, false)
	if !p.active(sid) || !d.HiddenSince.IsZero() {
		t.Fatal("locked visible proxy")
	}
	p.pulse(sid, "proxy", false, false)
	if !p.active(sid) {
		t.Fatal("missing navigation grace period")
	}
	d.HiddenSince = now.Add(-6 * time.Second)
	if p.pulse(sid, "portal", true, true) || p.active(sid) {
		t.Fatal("late heartbeat bypassed lock")
	}
	d.Locked = false
	d.HiddenSince = time.Time{}
	d.LastActivity = now.Add(-31 * time.Minute)
	if p.pulse(sid, "proxy", true, false) || p.active(sid) {
		t.Fatal("passive heartbeat bypassed idle")
	}
	d.Locked = false
	d.LastActivity = now
	d.Created = now.Add(-91 * 24 * time.Hour)
	if p.active(sid) {
		t.Fatal("absolute lifetime")
	}
	d.Created = now.Add(-40 * 24 * time.Hour)
	d.LastActivity = now.Add(-31 * 24 * time.Hour)
	if d.valid(now) {
		t.Fatal("activity expiry")
	}
	for _, path := range []string{"//other.example", "/go/..", "/go/%2Foutside", "https://other.example/go/a", "/go/f/extra"} {
		if validLaunch(path) {
			t.Fatal("unsafe next", path)
		}
	}
}
