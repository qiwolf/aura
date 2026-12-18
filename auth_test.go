package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"github.com/golang-jwt/jwt/v5"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestOperatorFlow(t *testing.T) {
	signing, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	origin := "http://127.0.0.1:18990"
	callback := "https://client.invalid/callback"
	secret := randomID()
	p := &provider{cfg: authConfig{Subject: "unique", Username: "tester", Clients: map[string]clientConfig{"client": {Redirect: callback, Secret: secret}}}, origin: origin, issuer: origin + realm, signing: signing, sessions: map[string]time.Time{}}
	p.initManager()
	h := p.wrap(http.NotFoundHandler())
	sid := p.newSession("")
	request := func(method, path string, form url.Values, access string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Aura", "1")
		if access != "" {
			r.Header.Set("Authorization", "Bearer "+access)
		} else {
			r.AddCookie(&http.Cookie{Name: sessionName, Value: sid})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if request("POST", "/login", nil, "").Code != 403 {
		t.Fatal("accepted missing csrf")
	}
	verifier := randomID()
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{"client_id": {"client"}, "redirect_uri": {callback}, "state": {"state"}, "nonce": {"nonce"}, "response_type": {"code"}, "scope": {"openid profile"}}
	auth := func() *httptest.ResponseRecorder { return request("GET", protocol+"auth?"+q.Encode(), nil, "") }
	if auth().Code != 400 {
		t.Fatal("missing pkce")
	}
	q.Set("code_challenge_method", "S256")
	q.Set("code_challenge", b64.EncodeToString(sum[:]))
	q.Set("redirect_uri", callback+"/extra")
	if auth().Code != 400 {
		t.Fatal("wrong redirect")
	}
	q.Set("redirect_uri", callback)
	issue := func() string {
		w := auth()
		loc, e := url.Parse(w.Header().Get("Location"))
		if e != nil || w.Code != 302 || loc.Query().Get("state") != "state" || loc.Query().Get("code") == "" {
			t.Fatal("authorization failed")
		}
		return loc.Query().Get("code")
	}
	f := url.Values{"client_id": {"client"}, "client_secret": {"bad"}, "grant_type": {"authorization_code"}, "redirect_uri": {callback}, "code": {issue()}, "code_verifier": {verifier}}
	exchange := func() *httptest.ResponseRecorder { return request("POST", protocol+"token", f, "") }
	if exchange().Code != 401 {
		t.Fatal("wrong secret")
	}
	f.Set("client_secret", secret)
	f.Set("code_verifier", randomID())
	if exchange().Code != 400 {
		t.Fatal("wrong verifier")
	}
	f.Set("code", issue())
	f.Set("code_verifier", verifier)
	r := exchange()
	var data fields
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &data) != nil || exchange().Code != 400 {
		t.Fatal("redemption or replay")
	}
	tok, e := jwt.Parse(data["id_token"].(string), func(*jwt.Token) (any, error) { return &signing.PublicKey, nil }, jwt.WithAudience("client"), jwt.WithIssuer(p.issuer), jwt.WithValidMethods([]string{"RS256"}), jwt.WithExpirationRequired())
	if e != nil || !tok.Valid {
		t.Fatal("bad signature or claims")
	}
	m := tok.Claims.(jwt.MapClaims)
	if m["nonce"] != "nonce" || m["sub"] != "unique" || m["email"] != nil {
		t.Fatal("claim binding")
	}
	info := func() int { return request("GET", protocol+"userinfo", nil, data["access_token"].(string)).Code }
	f.Set("code", issue())
	if info() != 200 || request("POST", "/logout", nil, "").Code != 204 || info() != 401 || exchange().Code != 400 || auth().Code != 303 {
		t.Fatal("logout failed")
	}
}
