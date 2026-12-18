package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	oauth "github.com/go-oauth2/oauth2/v4"
	"github.com/go-oauth2/oauth2/v4/manage"
	"github.com/go-oauth2/oauth2/v4/models"
	"github.com/golang-jwt/jwt/v5"
)

const ttl = 5 * time.Minute

var invalid = errors.New("invalid grant")

type clients map[string]clientConfig
type confidential struct{ models.Client }

func (c confidential) VerifyPassword(s string) bool {
	return subtle.ConstantTimeCompare([]byte(s), []byte(c.Secret)) == 1
}
func (c clients) GetByID(_ context.Context, id string) (oauth.ClientInfo, error) {
	v, ok := c[id]
	if !ok {
		return nil, invalid
	}
	return &confidential{models.Client{ID: id, Domain: v.Redirect, Secret: v.Secret}}, nil
}

type codes struct{}
type tokens struct{}

func (codes) Token(context.Context, *oauth.GenerateBasic) (string, error) { return randomID(), nil }
func (tokens) Token(context.Context, *oauth.GenerateBasic, bool) (string, string, error) {
	return randomID(), "", nil
}

type grantStore struct {
	mu            sync.Mutex
	codes, access map[string]oauth.TokenInfo
}

func (s *grantStore) Create(_ context.Context, t oauth.TokenInfo) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.codes {
		if time.Since(v.GetCodeCreateAt()) >= v.GetCodeExpiresIn() {
			delete(s.codes, k)
		}
	}
	for k, v := range s.access {
		if time.Since(v.GetAccessCreateAt()) >= ttl {
			delete(s.access, k)
		}
	}
	if len(s.codes)+len(s.access) >= 4096 {
		return invalid
	}
	if t.GetCode() != "" {
		s.codes[t.GetCode()] = t
	} else {
		s.access[t.GetAccess()] = t
	}
	return nil
}

// Consume on lookup so two exchanges cannot race between lookup and removal.
func (s *grantStore) GetByCode(_ context.Context, k string) (oauth.TokenInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.codes[k]
	delete(s.codes, k)
	return v, nil
}
func (s *grantStore) RemoveByCode(context.Context, string) error { return nil }
func (s *grantStore) GetByAccess(_ context.Context, k string) (oauth.TokenInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.access[k], nil
}
func (s *grantStore) RemoveByAccess(_ context.Context, k string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.access, k)
	return nil
}
func (s *grantStore) GetByRefresh(context.Context, string) (oauth.TokenInfo, error) {
	return nil, invalid
}
func (s *grantStore) RemoveByRefresh(context.Context, string) error { return invalid }
func (p *provider) initManager() {
	m := manage.NewManager()
	m.SetAuthorizeCodeExp(time.Minute)
	m.SetAuthorizeCodeTokenCfg(&manage.Config{AccessTokenExp: ttl})
	m.SetValidateURIHandler(func(a, b string) error {
		if a != b {
			return invalid
		}
		return nil
	})
	m.MapAuthorizeGenerate(codes{})
	m.MapAccessGenerate(tokens{})
	m.MapClientStorage(clients(p.cfg.Clients))
	p.grants = &grantStore{codes: map[string]oauth.TokenInfo{}, access: map[string]oauth.TokenInfo{}}
	m.MapTokenStorage(p.grants)
	m.SetExtractExtensionHandler(func(req *oauth.TokenGenerateRequest, t oauth.ExtendableTokenInfo) {
		if req.Code == "" {
			t.SetExtension(url.Values{"nonce": {req.Request.URL.Query().Get("nonce")}})
		}
	})
	p.manager = m
}

type fields = map[string]any

func respond(w http.ResponseWriter, status int, data fields) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

var scopes = []string{"openid", "profile", "email"}

func (p *provider) discovery(w http.ResponseWriter, _ *http.Request) {
	base := p.origin + protocol
	respond(w, 200, fields{"issuer": p.issuer, "authorization_endpoint": base + "auth", "token_endpoint": base + "token", "userinfo_endpoint": base + "userinfo", "jwks_uri": base + "certs",
		"response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code"}, "scopes_supported": scopes, "subject_types_supported": []string{"public"}, "id_token_signing_alg_values_supported": []string{"RS256"}, "token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"}, "code_challenge_methods_supported": []string{"S256"}})
}

var b64 = base64.RawURLEncoding

func (p *provider) jwks(w http.ResponseWriter) {
	respond(w, 200, fields{"keys": []fields{{"kid": p.kid, "kty": "RSA", "alg": "RS256", "use": "sig", "n": b64.EncodeToString(p.signing.N.Bytes()), "e": b64.EncodeToString(big.NewInt(int64(p.signing.E)).Bytes())}}})
}
func unique(v url.Values) bool {
	for _, a := range v {
		if len(a) != 1 {
			return false
		}
	}
	return true
}
func (p *provider) authorize(w http.ResponseWriter, r *http.Request) {
	q, e := url.ParseQuery(r.URL.RawQuery)
	id := q.Get("client_id")
	c, ok := p.cfg.Clients[id]
	scope := strings.Fields(q.Get("scope"))
	valid := slices.Contains(scope, "openid")
	for _, v := range scope {
		valid = valid && slices.Contains(scopes, v)
	}
	challenge := q.Get("code_challenge")
	decoded, err := b64.DecodeString(challenge)
	pkce := q.Get("code_challenge_method") == "S256" && err == nil && len(decoded) == 32
	if r.Method != "GET" || len(r.URL.RawQuery) > 8192 || e != nil || !unique(q) || !ok || q.Get("redirect_uri") != c.Redirect || q.Get("response_type") != "code" || q.Get("state") == "" || !valid || (!pkce && !(c.AllowNoPKCE && !q.Has("code_challenge") && !q.Has("code_challenge_method"))) {
		http.Error(w, "invalid authorization request", 400)
		return
	}
	sid := cookieVal(r, sessionName)
	result := url.Values{"state": {q.Get("state")}}
	if !p.active(sid) {
		if q.Get("prompt") != "none" {
			http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), 303)
			return
		}
		result.Set("error", "login_required")
	} else {
		t, e := p.manager.GenerateAuthToken(r.Context(), oauth.Code, &oauth.TokenGenerateRequest{ClientID: id, UserID: sid, RedirectURI: c.Redirect, Scope: q.Get("scope"), CodeChallenge: challenge, CodeChallengeMethod: oauth.CodeChallengeS256, Request: r})
		if e != nil {
			http.Error(w, "authorization failed", 503)
			return
		}
		result.Set("code", t.GetCode())
	}
	http.Redirect(w, r, c.Redirect+"?"+result.Encode(), 302)
}
func (p *provider) claims(t oauth.TokenInfo) fields {
	m := fields{"sub": p.cfg.Subject}
	s := strings.Fields(t.GetScope())
	if slices.Contains(s, "profile") {
		m["preferred_username"] = p.cfg.Username
		m["name"] = p.cfg.Username
	}
	if slices.Contains(s, "email") {
		m["email"] = p.cfg.Email
		m["email_verified"] = p.cfg.EmailVerified
	}
	return m
}
func (p *provider) exchange(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.ParseForm() != nil || !unique(r.PostForm) {
		respond(w, 400, fields{"error": "invalid_request"})
		return
	}
	f := r.PostForm
	id, secret, basic := r.BasicAuth()
	if !basic {
		id = f.Get("client_id")
		secret = f.Get("client_secret")
	}
	c, ok := p.cfg.Clients[id]
	if !ok || subtle.ConstantTimeCompare([]byte(secret), []byte(c.Secret)) != 1 || basic && (f.Has("client_secret") || f.Has("client_id") && f.Get("client_id") != id) {
		respond(w, 401, fields{"error": "invalid_client"})
		return
	}
	if f.Get("grant_type") != "authorization_code" || f.Get("redirect_uri") != c.Redirect || f.Get("code") == "" {
		respond(w, 400, fields{"error": "invalid_request"})
		return
	}
	t, e := p.manager.GenerateAccessToken(r.Context(), oauth.AuthorizationCode, &oauth.TokenGenerateRequest{ClientID: id, ClientSecret: secret, Code: f.Get("code"), RedirectURI: c.Redirect, CodeVerifier: f.Get("code_verifier"), Request: r})
	if e != nil || !p.active(t.GetUserID()) {
		respond(w, 400, fields{"error": "invalid_grant"})
		return
	}
	m := p.claims(t)
	now := time.Now()
	m["iss"] = p.issuer
	m["aud"] = id
	m["azp"] = id
	m["iat"] = now.Unix()
	m["exp"] = now.Add(ttl).Unix()
	if n := t.(oauth.ExtendableTokenInfo).GetExtension().Get("nonce"); n != "" {
		m["nonce"] = n
	}
	hash := sha256.Sum256([]byte(t.GetAccess()))
	m["at_hash"] = b64.EncodeToString(hash[:16])
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims(m))
	token.Header["kid"] = p.kid
	signed, e := token.SignedString(p.signing)
	if e != nil {
		respond(w, 500, fields{"error": "server_error"})
		return
	}
	respond(w, 200, fields{"access_token": t.GetAccess(), "expires_in": int(ttl.Seconds()), "id_token": signed, "token_type": "Bearer", "scope": t.GetScope()})
}
func (p *provider) userInfo(w http.ResponseWriter, r *http.Request) {
	scheme, v, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	t, e := p.manager.LoadAccessToken(r.Context(), v)
	if !strings.EqualFold(scheme, "Bearer") || e != nil || !p.active(t.GetUserID()) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		respond(w, 401, fields{"error": "invalid_token"})
		return
	}
	respond(w, 200, p.claims(t))
}
