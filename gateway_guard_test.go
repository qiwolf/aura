package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGateNavigationAndDocuments(t *testing.T) {
	g := &gateway{Portal: "portal.example.test"}
	req := httptest.NewRequest("GET", "https://app.example.test/view/a%20b?secret=no", nil)
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Site", "none")
	w := httptest.NewRecorder()
	g.requirePortal(w, req, "demo")
	dest, err := w.Result().Location()
	if err != nil || w.Code != 303 || dest.Host != g.Portal || dest.Path != "/go/demo" || dest.Query().Get("resume") != "/view/a b" || strings.Contains(dest.String(), "secret") {
		t.Fatal(dest, err)
	}
	if resumePath(dest.Query().Get("resume")) != "/view/a%20b" {
		t.Fatal("lost path")
	}
	for _, path := range []string{"//other", "/\\other", "/../unsafe", "/a/..", "/a?secret", "/x#fragment", "/%2fother", "/_aura/open", "https://other/", "/a\nb"} {
		if resumePath(path) != "/" {
			t.Errorf("accepted %q", path)
		}
	}
	const page = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>test</title></head><body>demo</body></html>`
	for _, v := range []string{"document", "iframe", "compressed", "no-transform", "json"} {
		req.Header.Set("Sec-Fetch-Dest", "document")
		h := http.Header{}
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'")
		switch v {
		case "compressed":
			h.Set("Content-Encoding", "gzip")
		case "iframe":
			req.Header.Set("Sec-Fetch-Dest", "iframe")
		case "no-transform":
			h.Set("Cache-Control", "no-transform")
		case "json":
			h.Set("Content-Type", "application/json")
		}
		r := &http.Response{Request: req, Header: h, StatusCode: 200, Body: io.NopCloser(strings.NewReader(page))}
		injectGateGuard(r)
		b, err := io.ReadAll(r.Body)
		r.Body.Close()
		want := page
		if v == "document" {
			want = strings.Replace(page, "</head>", `<script defer src="/_aura/guard.js"></script></head>`, 1)
		}
		if err != nil || string(b) != want || h.Get("Content-Security-Policy") != "default-src 'none'" {
			t.Fatalf("transformation %s: %s %v", v, b, err)
		}
	}
}

func TestGateLockRevokesUpgradedConnectionAndTicket(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws" {
			t.Error("unexpected upstream request")
			w.WriteHeader(404)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		fmt.Fprint(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		io.Copy(io.Discard, conn)
	}))
	defer backend.Close()
	up, _ := url.Parse(backend.URL)
	const host = "app.example.test"
	const sid = "device"
	device := freshDevice("")
	p := &provider{sessions: map[string]*deviceSession{sessionKey(sid): device}}
	site := &adminSite{}
	site.current.Store(p)
	s := &server{host: "portal", catalog: Catalog{Apps: []App{{ID: "demo", LAN: backend.URL, AllowProxy: true}}}}
	rt := &route{Host: host, LAN: backend.URL, proxy: gatewayProxy(up)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	x := &grant{id: "demo", sid: sid, epoch: p.grantEpoch(sid), ctx: ctx, cancel: cancel, target: rt}
	g := &gateway{srv: s, site: site, Portal: "portal.example.test", Secret: randomID(), Routes: map[string]*route{"demo": rt}, sessions: map[string]*grant{"cookie": x}, tickets: map[string]*grant{}}
	launch := httptest.NewRequest("GET", "http://portal/go/demo", nil)
	launch.AddCookie(&http.Cookie{Name: sessionName, Value: sid})
	if !g.launch(httptest.NewRecorder(), launch, "demo") {
		t.Fatal("launch")
	}
	var ticket string
	for k := range g.tickets {
		ticket = k
	}
	call := func(path, body, origin string) int {
		r := httptest.NewRequest("POST", "https://"+host+path, strings.NewReader(body))
		r.Header.Set(edgeHeader, g.Secret)
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("X-Aura-Presence", "1")
		r.AddCookie(&http.Cookie{Name: gateCookie, Value: "cookie"})
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w.Code
	}
	const pulse = "/_aura/presence"
	const data = "page=01234567-89ab-cdef-0000-0123456789ab&visible=1&activity=0"
	before := device.LastActivity
	if call(pulse, data, "https://"+host) != 204 || !before.Equal(device.LastActivity) || len(device.visible) != 1 {
		t.Fatal("passive presence")
	}
	if call(pulse, data, "https://untrusted.example") != 403 {
		t.Fatal("origin")
	}
	server := httptest.NewServer(g)
	defer server.Close()
	conn, err := net.DialTimeout("tcp", server.Listener.Addr().String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(conn, "GET /ws HTTP/1.1\r\nHost: %s\r\nOrigin: https://%s\r\n%s: %s\r\nCookie: %s=cookie\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n\r\n", host, host, edgeHeader, g.Secret, gateCookie)
	reader := bufio.NewReader(conn)
	response, err := http.ReadResponse(reader, nil)
	if err != nil || response.StatusCode != 101 {
		t.Fatal("upgrade", err, response)
	}
	p.mu.Lock()
	device.lock()
	p.mu.Unlock()
	if call(pulse, data, "https://"+host) != 401 {
		t.Fatal("locked pulse")
	}
	p.mu.Lock()
	device.Locked = false // unlock before the gateway's next sweep
	p.mu.Unlock()
	if call("/_aura/open", "ticket="+ticket, "https://"+g.Portal) != 403 || call(pulse, data, "https://"+host) != 401 {
		t.Fatal("stale grant revived")
	}
	g.prune()
	if _, err = reader.ReadByte(); err != io.EOF {
		t.Fatalf("WebSocket still open: %v", err)
	}
}
