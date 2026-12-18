package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/png"
	"io"
	"net/http"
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
		case "https://site.example/home/logo.png?x=1&y=2":
			body = bytes.NewReader(b.Bytes())
		case "https://site.example/old":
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
