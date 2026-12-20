package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"log"

	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const gateCookie = "__Host-aura_gate"
const edgeHeader = "X-Aura-Gateway"

type edgeRequest struct{}
type route struct {
	Host, LAN       string
	CAFile, Adapter string
	proxy           *httputil.ReverseProxy
}
type grant struct {
	epoch   uint64
	resume  string
	target  *route
	id, sid string
	until   time.Time
	ctx     context.Context
	cancel  context.CancelFunc
}
type gateway struct {
	Portal, Secret    string
	Domain, CAFile    string
	AllowedCIDRs      []netip.Prefix
	fixed             map[string]*route
	Routes            map[string]*route
	site              *adminSite
	srv               *server
	mu                sync.Mutex // acquired after catalog lock
	tickets, sessions map[string]*grant
}

func loadGateway(path string, s *server, site *adminSite) (*gateway, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	g := &gateway{site: site, srv: s, tickets: map[string]*grant{}, sessions: map[string]*grant{}}
	bad := errors.New("invalid gateway configuration")
	dns := regexp.MustCompile("^[a-z0-9-]+([.][a-z0-9-]+)+$")
	if json.Unmarshal(raw, g) != nil || !dns.MatchString(g.Portal) || len(g.Secret) < 32 || (len(g.Routes) == 0 && g.Domain == "") {
		return nil, bad
	}
	if g.Domain != "" {
		if !dns.MatchString(g.Domain) || len(g.Domain) > 226 || len(g.AllowedCIDRs) == 0 {
			return nil, bad
		}
		for _, p := range g.AllowedCIDRs {
			if !p.IsValid() || p != p.Masked() || !p.Addr().IsPrivate() {
				return nil, bad
			}
		}
	}
	seen := map[string]bool{g.Portal: true}
	for id, t := range g.Routes {
		if !key.MatchString(id) || t == nil || !dns.MatchString(t.Host) || seen[t.Host] {
			return nil, bad
		}
		seen[t.Host] = true
		u, e := url.Parse(t.LAN)
		if e != nil || !validURL(t.LAN) || u.User != nil || u.Path != "/" || u.RawQuery != "" || u.Fragment != "" {
			return nil, bad
		}
		ip, e := netip.ParseAddr(u.Hostname())
		if e != nil || !ip.IsPrivate() {
			return nil, bad
		}
		if err := t.configure(u); err != nil {
			return nil, err
		}
	}
	g.fixed = g.Routes
	if g.Domain != "" {
		g.Routes, err = g.prepare(s.catalog)
		if err != nil {
			return nil, err
		}
	}
	return g, nil
}

// prepare builds a complete immutable snapshot before committing the catalog.
// Existing fixed endpoints retain their original hostname and TLS settings.
func (g *gateway) prepare(c Catalog) (map[string]*route, error) {
	denied := errors.New("代理仅支持允许网段中的私网 IP 根地址，请清空外网地址并检查端口和路径")
	if g == nil || g.Domain == "" {
		for _, a := range c.Apps {
			if a.AllowProxy && !g.eligible(a) {
				return nil, errors.New("此地址未授权代理")
			}
		}
		if g == nil {
			return nil, nil
		}
		return g.Routes, nil
	}
	next := make(map[string]*route)
	seen := map[string]bool{g.Portal: true}
	for id, t := range g.fixed {
		seen[t.Host] = true
		next[id] = t
	}
	for _, a := range c.Apps {
		if !a.AllowProxy {
			continue
		}
		if a.WAN != "" {
			return nil, denied
		}
		if t := g.fixed[a.ID]; t != nil && t.LAN == a.LAN {
			continue
		}
		u, err := url.Parse(a.LAN)
		if err != nil || !validURL(a.LAN) || (u.Path != "" && u.Path != "/") || u.RawPath != "" || strings.ContainsAny(a.LAN, "?#") || strings.HasSuffix(u.Host, ":") {
			return nil, denied
		}
		ip, err := netip.ParseAddr(u.Hostname())
		if err != nil || !ip.IsPrivate() || ip.Zone() != "" || ip.Is4In6() {
			return nil, denied
		}
		if u.Port() != "" {
			port, e := strconv.ParseUint(u.Port(), 10, 16)
			if e != nil || port == 0 {
				return nil, denied
			}
		}
		allowed := false
		for _, p := range g.AllowedCIDRs {
			if p.Contains(ip) {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, denied
		}
		mac := hmac.New(sha256.New, []byte(g.Secret))
		mac.Write([]byte("aura-route-v1\x00" + a.ID + "\x00" + a.LAN))
		host := "a-" + hex.EncodeToString(mac.Sum(nil)[:12]) + "." + g.Domain
		if seen[host] {
			return nil, errors.New("代理域名冲突")
		}
		seen[host] = true
		if old := g.Routes[a.ID]; old != nil && old.Host == host && old.LAN == a.LAN {
			next[a.ID] = old
			continue
		}
		t := &route{Host: host, LAN: a.LAN}
		if u.Scheme == "https" {
			t.CAFile = g.CAFile
		}
		if err := t.configure(u); err != nil {
			return nil, errors.New("代理证书配置无效")
		}
		next[a.ID] = t
	}
	return next, nil
}

// Caller holds the catalog write lock. Never mutate a published map.
func (g *gateway) publish(next map[string]*route) {
	old := g.Routes
	g.Routes = next
	g.prune()
	for id, t := range old {
		if next[id] != t && g.fixed[id] != t {
			t.proxy.Transport.(*http.Transport).CloseIdleConnections()
		}
	}
}

func (t *route) configure(u *url.URL) error {
	t.proxy = gatewayProxy(u)
	tr := t.proxy.Transport.(*http.Transport)
	if t.CAFile != "" {
		pem, err := os.ReadFile(t.CAFile)
		if err != nil {
			return err
		}
		roots := x509.NewCertPool()
		if u.Scheme != "https" || !roots.AppendCertsFromPEM(pem) {
			return errors.New("invalid gateway root CA")
		}
		tr.TLSClientConfig = &tls.Config{RootCAs: roots, ServerName: u.Hostname(), MinVersion: tls.VersionTLS12}
	}
	switch t.Adapter {
	case "":
	case "easytier":
		previous := t.proxy.ModifyResponse
		t.proxy.ModifyResponse = func(r *http.Response) error {
			if err := previous(r); err != nil {
				return err
			}
			if r.Request.URL.Path != "/api_meta.js" || r.StatusCode != 200 {
				return nil
			}
			// This dashboard advertises its LAN URL even behind a trusted proxy.
			const script = `window.apiMeta = {"api_host":window.location.origin+"/"};`
			r.Body.Close()
			r.Body = io.NopCloser(strings.NewReader(script))
			r.ContentLength = int64(len(script))
			r.Header.Set("Content-Type", "application/javascript; charset=utf-8")
			r.Header.Set("Content-Length", strconv.Itoa(len(script)))
			for _, k := range []string{"Content-Encoding", "ETag", "Last-Modified", "Content-Range", "Digest"} {
				r.Header.Del(k)
			}
			return nil
		}
	default:
		return errors.New("unknown gateway adapter")
	}
	return nil
}

func gatewayProxy(target *url.URL) *httputil.ReverseProxy {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.ResponseHeaderTimeout = 15 * time.Second
	return &httputil.ReverseProxy{Transport: tr, ErrorLog: log.New(io.Discard, "", 0),
		Rewrite: func(p *httputil.ProxyRequest) {
			p.SetURL(target)
			p.Out.Host = target.Host
			h := p.Out.Header
			if documentRequest(p.In) {
				h.Set("Accept-Encoding", "identity")
				h.Del("If-None-Match")
				h.Del("If-Modified-Since")
			}
			for _, k := range []string{edgeHeader, "X-Real-IP", "X-Forwarded-User", "X-Remote-User", "Remote-User", "X-Aura", "X-Aura-Signed-In", "Cookie", "Referer"} {
				h.Del(k)
			}
			for _, c := range p.In.Cookies() {
				if !reservedCookie(c.Name) {
					p.Out.AddCookie(c)
				}
			}
			if h.Get("Origin") != "" {
				h.Set("Origin", target.Scheme+"://"+target.Host)
			}
			h.Set("X-Forwarded-Host", p.In.Host)
			h.Set("X-Forwarded-Proto", "https")
		},
		ModifyResponse: func(r *http.Response) error {
			h := r.Header
			injectGateGuard(r)
			for _, k := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Credentials", "Clear-Site-Data", "Alt-Svc", "Service-Worker-Allowed"} {
				h.Del(k)
			}
			h.Set("Cache-Control", "private, no-store")
			h.Set("Referrer-Policy", "same-origin")
			h.Set("X-Frame-Options", "SAMEORIGIN")
			cookies := r.Cookies()
			h.Del("Set-Cookie")
			for _, c := range cookies {
				if !reservedCookie(c.Name) {
					c.Domain = ""
					c.Secure = true
					h.Add("Set-Cookie", c.String())
				}
			}
			if loc := h.Get("Location"); loc != "" {
				u, e := url.Parse(loc)
				if e != nil || u.User != nil || strings.Contains(loc, "\\") || u.Host != "" && u.Host != target.Host && u.Host != r.Request.Header.Get("X-Forwarded-Host") || u.Scheme != "" && u.Host == "" {
					return errors.New("unexpected redirect")
				}
				if u.Host != "" {
					u.Host = r.Request.Header.Get("X-Forwarded-Host")
					u.Scheme = "https"
					h.Set("Location", u.String())
				}
			}
			return nil
		}}
}
func reservedCookie(k string) bool { return k == gateCookie || k == sessionName || k == csrfName }

// Caller holds the catalog lock. A catalog edit cannot repoint an approved host.
func (g *gateway) eligible(a App) bool {
	return g != nil && g.Routes[a.ID] != nil && g.Routes[a.ID].LAN == a.LAN && a.WAN == ""
}
func (g *gateway) active(x *grant) bool {
	if x == nil || (!x.until.IsZero() && time.Now().After(x.until)) {
		return false
	}
	p := g.site.current.Load()
	if p == nil || x.epoch == 0 || p.grantEpoch(x.sid) != x.epoch {
		return false
	}
	for _, a := range g.srv.catalog.Apps {
		if a.ID == x.id {
			return a.AllowProxy && g.eligible(a) && x.target == g.Routes[a.ID]
		}
	}
	return false
}
func (g *gateway) prune() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, m := range []map[string]*grant{g.tickets, g.sessions} {
		for k, x := range m {
			if !g.active(x) {
				x.cancel()
				delete(m, k)
			}
		}
	}
}
func (g *gateway) watch() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for range tick.C {
		g.srv.mu.RLock()
		g.prune()
		g.srv.mu.RUnlock()
	}
}

var postGate = template.Must(template.New("gate").Parse(`<!doctype html><meta charset="utf-8"><title>Aura</title><form method="post" action="https://{{.Host}}/_aura/open"><input name="ticket" value="{{.Ticket}}" type="hidden"><noscript><button>继续访问</button></noscript></form><script nonce="{{.Nonce}}">document.forms[0].submit()</script>`))

func (g *gateway) launch(w http.ResponseWriter, r *http.Request, id string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	x := &grant{target: g.Routes[id], id: id, sid: cookieVal(r, sessionName), until: time.Now().Add(30 * time.Second)}
	if p := g.site.current.Load(); p != nil {
		x.epoch = p.grantEpoch(x.sid)
	}
	x.resume = resumePath(r.URL.Query().Get("resume"))
	if !g.active(x) {
		return false
	}
	if len(g.tickets) >= 256 {
		http.Error(w, "请稍后重试", 429)
		return true
	}
	ticket, nonce, host := randomID(), randomID(), g.Routes[id].Host
	x.ctx, x.cancel = context.WithCancel(context.Background())
	g.tickets[ticket] = x
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; frame-ancestors 'none'; script-src 'nonce-"+nonce+"'; form-action https://"+host)
	_ = postGate.Execute(w, struct{ Host, Ticket, Nonce string }{host, ticket, nonce})
	return true
}

func (g *gateway) exchange(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != "POST" || r.Header.Get("Origin") != "https://"+g.Portal {
		w.WriteHeader(403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	ticket := r.PostFormValue("ticket")
	g.srv.mu.RLock()
	defer g.srv.mu.RUnlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	x := g.tickets[ticket]
	if x == nil || x.id != id || !g.active(x) || x.target.Host != r.Host {
		w.WriteHeader(403)
		return
	}
	delete(g.tickets, ticket)
	for k, y := range g.sessions {
		if y.sid == x.sid && y.id == id {
			y.cancel()
			delete(g.sessions, k)
		}
	}
	// Once exchanged, the parent session governs both idle and absolute expiry.
	x.until = time.Time{}
	token := randomID()
	g.sessions[token] = x
	http.SetCookie(w, &http.Cookie{Name: gateCookie, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	http.Redirect(w, r, x.resume, 303)
}
func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	trusted := subtle.ConstantTimeCompare([]byte(r.Header.Get(edgeHeader)), []byte(g.Secret)) == 1
	r.Header.Del(edgeHeader)
	if r.Host == g.srv.host {
		if trusted {
			r = r.WithContext(context.WithValue(r.Context(), edgeRequest{}, true))
		}
		g.site.ServeHTTP(w, r)
		return
	}
	if trusted {
		g.srv.mu.RLock()
		routes := g.Routes
		g.srv.mu.RUnlock()
		for id, t := range routes {
			if r.Host != t.Host {
				continue
			}
			if r.URL.Path == "/_aura/open" {
				g.exchange(w, r, id)
				return
			}
			g.srv.mu.RLock()
			g.mu.Lock()
			x := g.sessions[cookieVal(r, gateCookie)]
			ok := x != nil && x.id == id && x.target == t && g.active(x)
			g.mu.Unlock()
			g.srv.mu.RUnlock()
			if !ok {
				g.requirePortal(w, r, id)
				return
			}
			origin := r.Header.Get("Origin")
			if (origin != "" || r.Method != "GET" && r.Method != "HEAD" || r.Header.Get("Upgrade") != "") && origin != "https://"+t.Host || r.Header.Get("Service-Worker") != "" || r.Method == "CONNECT" || r.Header.Get("Upgrade") != "" && !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
				w.WriteHeader(403)
				return
			}
			if r.URL.Path == "/_aura/presence" || r.URL.Path == "/_aura/guard.js" {
				g.gateControl(w, r, x)
				return
			}
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			stop := context.AfterFunc(x.ctx, cancel)
			defer stop()
			ctl := http.NewResponseController(w)
			_ = ctl.SetReadDeadline(time.Time{})
			_ = ctl.SetWriteDeadline(time.Time{})
			t.proxy.ServeHTTP(w, r.WithContext(ctx))
			return
		}
	}
	w.WriteHeader(421)
}
