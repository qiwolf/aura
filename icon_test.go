package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type iconRoundTrip func(*http.Request) (*http.Response, error)

func (f iconRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestIconSafety(t *testing.T) {
	for _, s := range []string{"file:///etc/passwd", "http://localhost/", "http://user:pw@example.com", "http://[::ffff:127.0.0.1]", "http://[::1]", "http://[fd00:ec2::254]", "http://169.254.169.254/", "http://100.100.100.200", "http://[fe80::1]", "http://metadata.google.internal", "http://0.0.0.0"} {
		if u, e := url.Parse(s); e == nil && iconURLAllowed(u) {
			t.Errorf("allowed %s", s)
		}
	}
	u, _ := url.Parse("https://192.168.1.2/admin/")
	if !iconURLAllowed(u) {
		t.Fatal("LAN blocked")
	}
	for _, s := range []string{"http://192.168.1.2/", "https://other.example/", "https://127.0.0.1/"} {
		dest, _ := url.Parse(s)
		if iconRedirect(&http.Request{URL: dest}, []*http.Request{{URL: u}}) == nil {
			t.Errorf("redirect allowed %s", s)
		}
	}
}

func TestIconExtractionOffline(t *testing.T) {
	dir := t.TempDir()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	rt := iconRoundTrip(func(r *http.Request) (*http.Response, error) {
		var body io.Reader
		switch r.URL.String() {
		case "https://site.example/home/":
			body = strings.NewReader(`<link href="https://other.example/icon" rel="icon"><link rel="ICON" href="http://localhost/private"><LINK HREF='logo.png?x=1&amp;y=2' REL="apple-touch-icon">`)
		case "https://other.example/icon":
			return nil, errIconTarget
		case "https://site.example/home/logo.png?x=1&y=2":
			body = bytes.NewReader(b.Bytes())
		case "https://site.example/old", "https://site.example/apple-touch-icon.png":
			body = strings.NewReader("html")
		case "https://site.example/favicon.ico":
			ico := make([]byte, 22)
			ico[2], ico[4], ico[18] = 1, 1, 22
			binary.LittleEndian.PutUint32(ico[14:], uint32(b.Len()))
			body = bytes.NewReader(append(ico, b.Bytes()...))
		default:
			t.Fatalf("unexpected fetch %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(body), Request: r}, nil
	})
	name, err := extractIconWith(context.Background(), "https://site.example/home/#fragment", dir, rt)
	if err != nil {
		t.Fatal(err)
	}
	name2, err := extractIconWith(context.Background(), "https://site.example/old", dir, rt)
	if err != nil || name2 != name || !strings.HasPrefix(name, "site-") {
		t.Fatalf("bad name or ICO fallback %q %q %v", name, name2, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = png.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
}

func TestIconRejectInvalid(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1025, 1))); err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{b.Bytes(), []byte("<svg/>"), {0, 0, 1, 0, 255, 255}} {
		if _, e := iconRaster(data); e == nil {
			t.Error("invalid icon accepted")
		}
	}
}

type unexpectedBody struct{ t *testing.T }

func (r unexpectedBody) Read([]byte) (int, error) {
	r.t.Fatal("download continued past HTML head")
	return 0, io.EOF
}

func TestIconHeadAndResolution(t *testing.T) {
	head := `<head><link rel="icon" sizes="16x16" href="/16.png">
<link rel="icon" href="/a.ico"><link rel="icon" href="/b.ico">
<link rel="icon" href="/c.ico"><link rel="apple-touch-icon" href="/180.png" sizes="180x180">
<link rel="icon" sizes="32x32 512X512" href="/512.png"></HE`
	rt := iconRoundTrip(func(r *http.Request) (*http.Response, error) {
		h := make(http.Header)
		var body io.Reader
		switch r.URL.Path {
		case "/":
			h.Set("Content-Type", "text/html; charset=UTF-8")
			body = io.MultiReader(strings.NewReader(head), strings.NewReader("AD>"), unexpectedBody{t})
		case "/512.png":
			var b bytes.Buffer
			if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 512, 512))); err != nil {
				t.Fatal(err)
			}
			body = &b
		default:
			t.Fatalf("unnecessary request %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(body), Request: r}, nil
	})
	dir := t.TempDir()
	id, err := extractIconWith(context.Background(), "https://site.example/", dir, rt)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, id+".png"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 512 || cfg.Height != 512 {
		t.Fatal("did not preserve largest icon")
	}
}

func TestManifestIconAndCache(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 512, 512))); err != nil {
		t.Fatal(err)
	}
	rt := iconRoundTrip(func(r *http.Request) (*http.Response, error) {
		var body io.Reader
		switch r.URL.String() {
		case "https://sample.example/":
			body = strings.NewReader(`<link rel="icon" sizes="16x16" href="small.png"><link rel="manifest" href="app/site.webmanifest">`)
		case "https://sample.example/app/site.webmanifest":
			body = strings.NewReader(`{"icons":[{"src":"../logo.png","sizes":"512x512"},{"src":"https://10.0.0.1/bad","sizes":"1024x1024"}]}`)
		case "https://sample.example/logo.png":
			body = bytes.NewReader(b.Bytes())
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{Request: r, Body: io.NopCloser(body), StatusCode: 200}, nil
	})
	offline := iconRoundTrip(func(r *http.Request) (*http.Response, error) {
		return nil, context.DeadlineExceeded
	})
	dir := t.TempDir()
	raw := "https://sample.example/"
	for _, other := range []string{raw, "https://subhd.tv/"} {
		if _, err := fetchSiteIcon(context.Background(), other, dir, offline, offline); err == nil {
			t.Fatal("offline site with no prior download claimed success")
		}
	}
	result, err := fetchSiteIcon(context.Background(), raw, dir, rt, offline)
	if err != nil || result.Cached || result.Width != 512 || !strings.HasPrefix(result.Icon, "site-") {
		t.Fatal(result, err)
	}
	cache, err := fetchSiteIcon(context.Background(), raw, dir, offline, offline)
	if err != nil || !cache.Cached || cache.Icon != result.Icon || cache.Height != 512 {
		t.Fatal(cache, err)
	}
	if _, err := fetchSiteIcon(context.Background(), raw+"other", dir, offline, offline); err == nil {
		t.Fatal("cache leaked between pages")
	}
}

func TestPublicIconTargets(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "192.168.1.1", "100.64.1.1", "::ffff:10.0.0.1", "fd00::1", "169.254.169.254"} {
		if publicIconIP(netip.MustParseAddr(addr)) {
			t.Fatal(addr)
		}
	}
	base, _ := url.Parse("https://sample.example/")
	if iconResource(base, base, "https://cdn.example/large.png") == nil {
		t.Fatal("public CDN rejected")
	}
	for _, addr := range []string{"http://cdn.example/a.png", "https://cdn.example:9000/a.png", "https://10.0.0.1/a"} {
		if iconResource(base, base, addr) != nil {
			t.Fatal(addr)
		}
	}
}
