package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestAdminLifecycle(t *testing.T) {
	dir := t.TempDir()
	host := "aura.example:18767"
	origin := "http://" + host
	h, err := withAdmin(http.NotFoundHandler(), dir, "", host, true)
	if err != nil {
		t.Fatal(err)
	}
	a := h.(*adminSite)
	req := func(method, path, body, sid, source string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		r.Header.Set("Origin", source)
		r.Header.Set("X-Aura", "1")
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: csrfName, Value: "nonce"})
		r.AddCookie(&http.Cookie{Name: sessionName, Value: sid})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := req("GET", "/setup", "", "", ""); w.Code != 200 || a.code == "" || strings.Contains(w.Body.String(), a.code) || !strings.Contains(w.Body.String(), `name="code"`) {
		t.Fatal("setup page")
	}
	if req("GET", "/api/catalog", "", "", "").Code != 401 {
		t.Fatal("catalog before setup")
	}
	pw := randomID()
	form := url.Values{"username": {"operator"}, "password": {pw}, "confirm": {pw}, "csrf": {"nonce"}}
	if req("POST", "/setup", form.Encode(), "", origin).Code != 403 {
		t.Fatal("missing code")
	}
	form.Set("code", a.code)
	if req("POST", "/setup", form.Encode(), "", "http://other.example").Code != 403 {
		t.Fatal("setup origin")
	}
	form.Set("confirm", "wrong")
	if req("POST", "/setup", form.Encode(), "", origin).Code != 400 {
		t.Fatal("mismatch")
	}
	form.Set("confirm", pw)
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- req("POST", "/setup", form.Encode(), "", origin).Code }()
	}
	wg.Wait()
	first, second := <-results, <-results
	if (first == 303) == (second == 303) {
		t.Fatal("expected one setup", first, second)
	}
	if req("POST", "/setup", form.Encode(), "", origin).Code != 404 {
		t.Fatal("setup still available")
	}
	p := a.current.Load()
	if !p.passwordOK("operator", pw) {
		t.Fatal("setup credentials")
	}
	sid, other := p.newSession(""), p.newSession("")
	if req("GET", "/api/admin", "", "", "").Code != 401 {
		t.Fatal("missing login")
	}
	if w := req("GET", "/api/admin", "", sid, ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"username":"operator"}` {
		t.Fatal("unexpected profile")
	}
	next := randomID()
	update := func(now, pass, sid, source string) int {
		body, _ := json.Marshal(map[string]string{"username": "newadmin", "currentPassword": now, "newPassword": pass})
		return req("PUT", "/api/admin", string(body), sid, source).Code
	}
	if update("wrong", next, sid, origin) != 403 || update(pw, next, sid, "http://other.example") != 403 || update(pw, "short", sid, origin) != 400 {
		t.Fatal("incorrect update checks")
	}
	if update(pw, next, sid, origin) != 200 {
		t.Fatal("failed update")
	}
	if update(pw, randomID(), other, origin) != 401 || req("GET", "/api/admin", "", sid, "").Code != 401 {
		t.Fatal("old sessions remain")
	}
	raw, err := readPrivate(a.path)
	if err != nil || bytes.Contains(raw, []byte(next)) {
		t.Fatal("bad credential file")
	}
	reloaded, err := withAdmin(http.NotFoundHandler(), dir, a.path, host, true)
	if err != nil {
		t.Fatal(err)
	}
	live := reloaded.(*adminSite).current.Load()
	if live.kid != p.kid || live.cfg.Subject != p.cfg.Subject || !live.passwordOK("newadmin", next) || live.passwordOK("newadmin", pw) {
		t.Fatal("account reload")
	}
}

func TestAdminConfigFailClosed(t *testing.T) {
	dir := t.TempDir()
	if _, err := withAdmin(http.NotFoundHandler(), dir, filepath.Join(dir, "missing.json"), "localhost", false); err == nil {
		t.Fatal("missing explicit auth config")
	}
	if err := os.Mkdir(filepath.Join(dir, "auth"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := withAdmin(http.NotFoundHandler(), dir, "", "localhost", false); err == nil {
		t.Fatal("damaged auth directory reopened setup")
	}
}
