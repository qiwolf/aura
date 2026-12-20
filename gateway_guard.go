package main

import (
	"bufio"
	"bytes"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Only document navigation may restart the portal flow. API requests, WebSocket
// upgrades and resources must get a plain 401 rather than a login page.
func documentRequest(r *http.Request) bool {
	return r.Method == http.MethodGet && r.Header.Get("Sec-Fetch-Dest") == "document" &&
		r.Header.Get("Upgrade") == "" && r.Header.Get("Service-Worker") == ""
}

// Never round-trip arbitrary URLs, query secrets or a gateway control path.
// The host is selected by the server from the current catalog, not the browser.
func resumePath(path string) string {
	if len(path) > 1024 || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") ||
		strings.ContainsAny(path, "\\?#%") || strings.HasPrefix(path, "/_aura/") ||
		strings.Contains(path+"/", "/../") || strings.Contains(path+"/", "/./") ||
		strings.IndexFunc(path, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
		return "/"
	}
	return (&url.URL{Path: path}).EscapedPath()
}

func (g *gateway) requirePortal(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if documentRequest(r) && (r.Header.Get("Sec-Fetch-Site") == "none" || r.Header.Get("Sec-Fetch-Site") == "same-origin") {
		q := url.Values{"mode": {"wan"}, "resume": {r.URL.Path}}
		if resumePath(r.URL.Path) == "/" {
			q.Del("resume")
		}
		http.Redirect(w, r, "https://"+g.Portal+"/go/"+url.PathEscape(id)+"?"+q.Encode()+"#", http.StatusSeeOther)
		return
	}
	http.Error(w, "请从 Aura 重新打开应用", http.StatusUnauthorized)
}

var gatePageID = regexp.MustCompile("^[0-9a-f-]{36}$")

func (g *gateway) gateControl(w http.ResponseWriter, r *http.Request, x *grant) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.URL.Path == "/_aura/guard.js" {
		if r.Method != http.MethodGet || r.Header.Get("Sec-Fetch-Site") != "same-origin" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		script, err := bundle.ReadFile("web/gateway-guard.js")
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(script)
		return
	}
	// Same-origin POST has already passed the gateway Origin check. No SID,
	// device cookie or credentials are exposed to the app's execution context.
	if r.Method != http.MethodPost || r.Header.Get("X-Aura-Presence") != "1" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256)
	page := r.PostFormValue("page")
	if !gatePageID.MatchString(page) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	p := g.site.current.Load()
	visible := r.PostFormValue("visible") == "1"
	active := visible && r.PostFormValue("activity") == "1"
	if p == nil || p.grantEpoch(x.sid) != x.epoch || !p.pulse(x.sid, "gate:"+page, visible, active) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type guardedBody struct {
	io.Reader
	io.Closer
}

// Only transform regular HTML navigation. Preserve the original CSP, document
// encoding, streaming behavior and upstream body close/cancellation semantics.
var htmlHead = regexp.MustCompile(`(?i)^(?:\x{feff})?\s*(?:<!doctype\s+html[^<>]*>\s*)?(?:<html(?:\s[^<>]*)?>\s*)?<head(?:\s[^<>]*)?>`)
var headBoundary = regexp.MustCompile(`(?i)<(?:script[\s>]|/head\s*>)`)

func injectGateGuard(r *http.Response) {
	h := r.Header
	if r.StatusCode != http.StatusOK || r.Request == nil || !documentRequest(r.Request) ||
		h.Get("Content-Encoding") != "" || h.Get("Content-Disposition") != "" ||
		strings.Contains(strings.ToLower(strings.Join(h.Values("Cache-Control"), ",")), "no-transform") {
		return
	}
	media, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil || media != "text/html" {
		return
	}
	switch strings.ToLower(params["charset"]) {
	case "", "utf-8", "utf8", "us-ascii":
	default:
		return
	}
	body := r.Body
	reader := bufio.NewReaderSize(body, 2048)
	r.Body = guardedBody{reader, body}
	// Peek only the initial read to avoid blocking streaming HTML until EOF.
	if _, err := reader.Peek(1); err != nil {
		return
	}
	prefix, _ := reader.Peek(reader.Buffered())
	at := htmlHead.FindIndex(prefix)
	if at == nil {
		return
	}
	// Insert after early metadata (charset, CSP); do not run before it.
	boundary := headBoundary.FindIndex(prefix[at[1]:])
	if boundary == nil {
		return
	}
	offset := at[1] + boundary[0]
	before := bytes.Clone(prefix[:offset])
	reader.Discard(offset)
	const tag = `<script defer src="/_aura/guard.js"></script>`
	r.Body = guardedBody{io.MultiReader(bytes.NewReader(before), strings.NewReader(tag), reader), body}
	r.ContentLength = -1
	for _, k := range []string{"Content-Length", "ETag", "Last-Modified", "Content-MD5", "Digest", "Content-Digest", "Repr-Digest", "Accept-Ranges"} {
		h.Del(k)
	}
}
