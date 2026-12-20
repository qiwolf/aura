package main

import (
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestGatewayLifecycle(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(edgeHeader) != "" || r.Header.Get("Cookie") != "app=ok" {
			t.Error("credential isolation failed")
		}
		w.Header().Add("Set-Cookie", "app=yes; Domain=example.test; Path=/")
		w.Header().Add("Set-Cookie", gateCookie+"=bad")
		http.Redirect(w, r, "http://"+r.Host+"/next", 302)
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	s := &server{host: "portal", catalog: Catalog{Apps: []App{{ID: "demo", LAN: u.String(), AllowProxy: true}}}}
	site := &adminSite{}
	p := &provider{sessions: map[string]*deviceSession{sessionKey("sid"): freshDevice("")}}
	site.current.Store(p)
	host := "demo.example.test"
	g := &gateway{site: site, srv: s, Portal: "portal.example.test", Secret: randomID(), Routes: map[string]*route{"demo": {Host: host, LAN: u.String(), proxy: gatewayProxy(u)}}, tickets: map[string]*grant{}, sessions: map[string]*grant{}}
	r := httptest.NewRequest("GET", "http://portal/go/demo", nil)
	r.AddCookie(&http.Cookie{Name: sessionName, Value: "sid"})
	w := httptest.NewRecorder()
	if !g.launch(w, r, "demo") {
		t.Fatal("launch")
	}
	ticket := regexp.MustCompile(`name="ticket" value="([^"]+)"`).FindStringSubmatch(w.Body.String())[1]
	call := func(path, origin, token string, code int) *http.Response {
		method := "GET"
		if path != "/" {
			method = "POST"
		}
		req := httptest.NewRequest(method, "https://"+host+path, strings.NewReader("ticket="+ticket))
		req.Header.Set(edgeHeader, g.Secret)
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", gateCookie+"="+token+"; app=ok; aura_session=sid")
		rec := httptest.NewRecorder()
		g.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("%s got %d want %d", path, rec.Code, code)
		}
		return rec.Result()
	}
	call("/", "", "", 401)
	call("/_aura/open", "https://other.example.test", "", 403)
	c := call("/_aura/open", "https://"+g.Portal, "", 303).Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.Domain != "" {
		t.Fatal("scope")
	}
	call("/_aura/open", "https://"+g.Portal, "", 403)
	call("/", "https://other.example.test", c.Value, 403)
	res := call("/", "", c.Value, 302)
	if res.Header.Get("Location") != "https://"+host+"/next" || len(res.Cookies()) != 1 || res.Cookies()[0].Domain != "" {
		t.Fatal("rewrite")
	}
	x := g.sessions[c.Value]
	s.catalog.Apps[0].AllowProxy = false
	g.prune()
	if x.ctx.Err() == nil {
		t.Fatal("active stream not canceled")
	}
	s.catalog.Apps[0].AllowProxy = true
	call("/", "", c.Value, 401)
}

func TestGatewayPrivateTLS(t *testing.T) {
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	file := t.TempDir() + "/ca.pem"
	if err := os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ts.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	rt := route{CAFile: file}
	if err := rt.configure(u); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	rt.proxy.ServeHTTP(rec, httptest.NewRequest("GET", "https://app.example/", nil))
	if rec.Code != 204 {
		t.Fatal(rec.Code)
	}
	cfg := rt.proxy.Transport.(*http.Transport).TLSClientConfig
	if cfg.InsecureSkipVerify || cfg.ServerName != u.Hostname() {
		t.Fatal("lost upstream identity")
	}
}

func TestEasyTierScope(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", "old")
		w.Write([]byte("original"))
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	rt := route{Adapter: "easytier"}
	if err := rt.configure(u); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api_meta.js", "/other.js"} {
		rec := httptest.NewRecorder()
		rt.proxy.ServeHTTP(rec, httptest.NewRequest("GET", "https://app.example"+path, nil))
		if path == "/api_meta.js" {
			if !strings.Contains(rec.Body.String(), "window.location.origin") || rec.Header().Get("ETag") != "" {
				t.Fatal("metadata not rewritten")
			}
		} else if rec.Body.String() != "original" {
			t.Fatal("unexpected rewrite")
		}
	}
}

func TestAutomaticGatewayCatalog(t *testing.T) {
	s := &server{dir: t.TempDir(), catalog: Catalog{CIDRs: []string{}, Apps: []App{}}}
	site := &adminSite{}
	site.current.Store(&provider{sessions: map[string]*deviceSession{sessionKey("sid"): freshDevice("")}})
	path := s.dir + "/gateway.json"
	if err := os.WriteFile(path, []byte(`{"Portal":"portal.example.test","Secret":"`+randomID()+`","Domain":"apps.example.test","AllowedCIDRs":["10.20.30.0/24"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	g, err := loadGateway(path, s, site)
	if err != nil {
		t.Fatal(err)
	}
	s.gateway = g
	put := func(apps []App, status int) {
		t.Helper()
		data, err := json.Marshal(View{Catalog: Catalog{CIDRs: []string{}, Apps: apps}, Version: s.catalog.version()})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		s.catalogAPI(w, httptest.NewRequest("PUT", "/api/catalog", strings.NewReader(string(data))))
		if w.Code != status {
			t.Fatalf("status %d: %s", w.Code, w.Body.String())
		}
		if status == 200 {
			var v View
			if json.Unmarshal(w.Body.Bytes(), &v) != nil || !v.AutoProxy || len(apps) > 0 && apps[0].AllowProxy && (len(v.ProxyApps) != 1 || v.ProxyApps[0] != "demo") {
				t.Fatal("bad gateway view")
			}
		}
	}
	a := App{ID: "demo", Name: "Demo", Group: "Lab", LAN: "http://10.20.30.41:8080", AllowProxy: true}
	put([]App{a}, 200)
	original := g.Routes[a.ID]
	if !regexp.MustCompile(`^a-[a-f0-9]{24}\.apps\.example\.test$`).MatchString(original.Host) {
		t.Fatal("host")
	}
	fresh, err := loadGateway(path, s, site)
	if err != nil || fresh.Routes[a.ID].Host != original.Host {
		t.Fatal("unstable host")
	}
	r := httptest.NewRequest("GET", "/go/demo", nil)
	r.AddCookie(&http.Cookie{Name: sessionName, Value: "sid"})
	if !g.launch(httptest.NewRecorder(), r, a.ID) {
		t.Fatal("launch")
	}
	for _, lan := range []string{"http://127.0.0.1/", "http://10.20.31.2/", "http://example.test/", "http://10.20.30.1/a", "http://10.20.30.1:65536/", "http://user@10.20.30.1/", "http://169.254.169.254/"} {
		b := a
		b.LAN = lan
		put([]App{b}, 400)
	}
	b := a
	b.WAN = "https://public.example.test/"
	put([]App{b}, 400)
	if len(g.tickets) != 1 || g.Routes[a.ID] != original || s.catalog.Apps[0] != a {
		t.Fatal("rejected edit mutated state")
	}
	a.LAN = "http://10.20.30.42/"
	put([]App{a}, 200)
	if g.Routes[a.ID].Host == original.Host || len(g.tickets) != 0 {
		t.Fatal("stale authorization")
	}
	a.AllowProxy = false
	put([]App{a}, 200)
	if len(g.Routes) != 0 {
		t.Fatal("disabled route")
	}
	a.AllowProxy = true
	put([]App{a}, 200)
	put([]App{}, 200)
	if len(g.Routes) != 0 {
		t.Fatal("deleted route")
	}
}
