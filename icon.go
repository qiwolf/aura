package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var errIcon = errors.New("未找到可用的 PNG、JPEG、GIF 或内嵌 PNG 的 ICO 图标")
var errIconTarget = errors.New("图标地址或重定向不受支持")

// Private LAN targets are intentional. Also block common cloud service
// addresses that are not link-local, transition networks, and local interfaces.
var iconExcluded = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.100.100.200/32"),
	netip.MustParsePrefix("168.63.129.16/32"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("fd00:ec2::254/128"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("::/96"),
}

func iconIPAllowed(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.Zone() != "" {
		return false
	}
	for _, p := range iconExcluded {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

func iconURLAllowed(u *url.URL) bool {
	if u == nil || u.User != nil || u.Opaque != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	h := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if h == "" || h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "metadata" || strings.HasPrefix(h, "metadata.") || strings.Contains(h, "%") {
		return false
	}
	if ip, err := netip.ParseAddr(h); err == nil {
		return iconIPAllowed(ip)
	}
	return true
}

// Resolve every new connection and dial only the exact IP checked here.
func dialIcon(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, errIconTarget
	}
	local, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if !iconIPAllowed(ip) {
			return nil, errIconTarget
		}
		for _, a := range local {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Unmap() == ip.Unmap() {
				return nil, errIconTarget
			}
		}
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	for _, ip := range ips {
		conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errIconTarget
}

func iconRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 || len(via) > 3 || !iconURLAllowed(req.URL) || !strings.EqualFold(req.URL.Hostname(), via[0].URL.Hostname()) || (via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https") {
		return errIconTarget
	}
	req.Header.Del("Referer")
	return nil
}

var iconLinks = regexp.MustCompile("(?is)<link\\b[^>]{1,1000}>")
var iconAttrs = regexp.MustCompile(`(?is)\s+([a-z0-9:_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)

func iconCandidates(base *url.URL, data []byte) []*url.URL {
	var out []*url.URL
	seen := map[string]bool{}
	add := func(u *url.URL) {
		if !iconURLAllowed(u) || !strings.EqualFold(base.Host, u.Host) || (base.Scheme == "https" && u.Scheme != "https") {
			return
		}
		u.Fragment = ""
		if !seen[u.String()] {
			seen[u.String()] = true
			out = append(out, u)
		}
	}
	for _, tag := range iconLinks.FindAll(data, 64) {
		var rel, href string
		for _, m := range iconAttrs.FindAllSubmatch(tag, 32) {
			v := string(m[2]) + string(m[3]) + string(m[4])
			switch strings.ToLower(string(m[1])) {
			case "rel":
				rel = strings.ToLower(v)
			case "href":
				href = html.UnescapeString(strings.TrimSpace(v))
			}
		}
		if href == "" {
			continue
		}
		for _, word := range strings.Fields(rel) {
			if word == "icon" || word == "apple-touch-icon" || word == "apple-touch-icon-precomposed" {
				if u, e := base.Parse(href); e == nil && !strings.HasSuffix(strings.ToLower(u.Path), ".svg") {
					add(u)
				}
				break
			}
		}
		if len(out) >= 4 {
			break
		}
	}
	fallback, _ := base.Parse("/favicon.ico")
	add(fallback)
	return out
}

// Ignore embedded DIBs and use the largest valid PNG in the ICO table.
func iconRaster(data []byte) (image.Image, error) {
	if len(data) >= 6 && bytes.Equal(data[:4], []byte{0, 0, 1, 0}) {
		n := int(binary.LittleEndian.Uint16(data[4:]))
		if n > 64 || len(data) < 6+n*16 {
			return nil, errIcon
		}
		best := 0
		var chosen []byte
		for i := 0; i < n; i++ {
			e := data[6+i*16:]
			size, off := int64(binary.LittleEndian.Uint32(e[8:])), int64(binary.LittleEndian.Uint32(e[12:]))
			if off < int64(6+n*16) || off+size > int64(len(data)) {
				continue
			}
			buf := data[off : off+size]
			cfg, err := png.DecodeConfig(bytes.NewReader(buf))
			if err == nil && cfg.Width <= 1024 && cfg.Height <= 1024 && cfg.Width*cfg.Height > best {
				chosen = buf
				best = cfg.Width * cfg.Height
			}
		}
		data = chosen
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1024 || cfg.Height > 1024 {
		return nil, errIcon
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errIcon
	}
	return im, nil
}

func saveIcon(im image.Image, dir string) (string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		return "", err
	}
	name := fmt.Sprintf("site-%x", sha256.Sum256(buf.Bytes()))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, ".icon-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(buf.Bytes())
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err = os.Rename(f.Name(), filepath.Join(dir, name+".png")); err != nil {
		return "", err
	}
	return name, nil
}

func extractIcon(ctx context.Context, rawURL, dir string) (string, error) {
	t := &http.Transport{DialContext: dialIcon, MaxResponseHeaderBytes: 32768, TLSHandshakeTimeout: 3 * time.Second}
	defer t.CloseIdleConnections()
	return extractIconWith(ctx, rawURL, dir, t)
}

func extractIconWith(ctx context.Context, rawURL, dir string, rt http.RoundTripper) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	client := http.Client{Transport: rt, CheckRedirect: iconRedirect, Timeout: 4 * time.Second}
	fetch := func(u *url.URL) ([]byte, *url.URL) {
		req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
		if err != nil {
			return nil, u
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, u
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, resp.Request.URL
		}
		const limit = 2 << 20
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || len(b) > limit {
			return nil, resp.Request.URL
		}
		return b, resp.Request.URL
	}
	u, err := url.Parse(rawURL)
	if err != nil || !iconURLAllowed(u) {
		return "", errIconTarget
	}
	u.Fragment = ""
	b, base := fetch(u)
	if im, e := iconRaster(b); e == nil {
		return saveIcon(im, dir)
	}
	for _, target := range iconCandidates(base, b) {
		if ctx.Err() != nil {
			break
		}
		b, _ = fetch(target)
		if im, e := iconRaster(b); e == nil {
			return saveIcon(im, dir)
		}
	}
	return "", errIcon
}
