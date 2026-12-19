package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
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
	"sort"
	"strconv"
	"strings"
	"time"
)

var errIcon = errors.New("未找到可用的网站图标")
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
func dialIcon(ctx context.Context, network, addr string, publicOnly bool) (net.Conn, error) {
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
		if !iconIPAllowed(ip) || (publicOnly && !publicIconIP(ip)) {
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

var iconHeadEnd = regexp.MustCompile(`(?i)</head>`)
var iconLinks = regexp.MustCompile("(?is)<link\\b[^>]{1,1000}>")
var iconAttrs = regexp.MustCompile(`(?is)\s+([a-z0-9:_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)

type iconCandidate struct {
	url  *url.URL
	size int
}

func iconSizeHint(sizes string) int {
	size := 0
	for _, dim := range strings.Fields(strings.ToLower(sizes)) {
		w, h, ok := strings.Cut(dim, "x")
		x, ex := strconv.Atoi(w)
		y, ey := strconv.Atoi(h)
		if ok && ex == nil && ey == nil && x <= 1024 && y <= 1024 {
			size = max(size, min(x, y))
		}
	}
	return size
}

func publicIconIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return iconIPAllowed(ip) && !ip.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// Off-origin artwork must use public HTTPS. DNS is checked again at dial time
// by a separate transport which cannot reuse a LAN connection.
func iconResource(origin, base *url.URL, href string) *url.URL {
	if href == "" || len(href) > 4096 {
		return nil
	}
	u, err := base.Parse(href)
	if err != nil || !iconURLAllowed(u) || (origin.Scheme == "https" && u.Scheme != "https") {
		return nil
	}
	if !strings.EqualFold(origin.Host, u.Host) {
		if u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") {
			return nil
		}
		if ip, err := netip.ParseAddr(u.Hostname()); err == nil && !publicIconIP(ip) {
			return nil
		}
	}
	u.Fragment = ""
	return u
}

func iconCandidates(base *url.URL, data []byte, fetchManifest func(*url.URL) ([]byte, *url.URL)) []iconCandidate {
	var out []iconCandidate
	seen := map[string]int{}
	add := func(u *url.URL, size int) {
		if u == nil || strings.HasSuffix(strings.ToLower(u.Path), ".svg") || u.String() == base.String() {
			return
		}
		key := u.String()
		if i, ok := seen[key]; ok {
			out[i].size = max(out[i].size, size)
			return
		}
		seen[key] = len(out)
		out = append(out, iconCandidate{u, size})
	}
	var manifest *url.URL
	for _, tag := range iconLinks.FindAll(data, 128) {
		var rel, href, sizes string
		for _, m := range iconAttrs.FindAllSubmatch(tag, 32) {
			v := string(m[2]) + string(m[3]) + string(m[4])
			switch strings.ToLower(string(m[1])) {
			case "rel":
				rel = strings.ToLower(v)
			case "sizes":
				sizes = v
			case "href":
				href = html.UnescapeString(strings.TrimSpace(v))
			}
		}
		for _, word := range strings.Fields(rel) {
			switch word {
			case "icon", "apple-touch-icon", "apple-touch-icon-precomposed":
				add(iconResource(base, base, href), iconSizeHint(sizes))
			case "manifest":
				if manifest == nil {
					manifest = iconResource(base, base, href)
				}
			}
		}
	}
	if manifest != nil {
		raw, root := fetchManifest(manifest)
		var doc struct {
			Icons []struct{ Src, Sizes string }
		}
		if json.Unmarshal(raw, &doc) == nil {
			for i, item := range doc.Icons {
				if i >= 64 {
					break
				}
				add(iconResource(base, root, item.Src), iconSizeHint(item.Sizes))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].size != out[j].size {
			return out[i].size > out[j].size
		}
		return strings.EqualFold(out[i].url.Host, base.Host) && !strings.EqualFold(out[j].url.Host, base.Host)
	})
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

func iconRaster(data []byte) (image.Image, error) {
	if len(data) >= 6 && bytes.Equal(data[:4], []byte{0, 0, 1, 0}) {
		n := int(binary.LittleEndian.Uint16(data[4:]))
		if n > 64 || len(data) < 6+n*16 {
			return nil, errIcon
		}
		best := 0
		var chosen []byte
		var dib image.Image
		for i := 0; i < n; i++ {
			e := data[6+i*16:]
			size, off := int64(binary.LittleEndian.Uint32(e[8:])), int64(binary.LittleEndian.Uint32(e[12:]))
			if off < int64(6+n*16) || off+size > int64(len(data)) {
				continue
			}
			buf := data[off : off+size]
			if w, h, ok := dibDimensions(buf); ok {
				if w*h > best {
					if im := decodeDIB(buf, w, h); im != nil {
						dib, best = im, w*h
					}
				}
				continue
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(buf))
			if err == nil && cfg.Width <= 1024 && cfg.Height <= 1024 && cfg.Width*cfg.Height > best {
				chosen, dib = buf, nil
				best = cfg.Width * cfg.Height
			}
		}
		if dib != nil {
			return dib, nil
		}
		data = chosen
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 1024 || cfg.Height > 1024 {
		return nil, errIcon
	}
	if format == "webp" && !webpFrameMatches(data, cfg) {
		return nil, errIcon
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || im.Bounds().Size() != image.Pt(cfg.Width, cfg.Height) {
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

// Never wait for a whole HTML application just to read its icon links.
// Preserve complete links received before a stalled connection.
func iconHead(r io.Reader) []byte {
	const limit = 128 << 10
	var data []byte
	var buf [4096]byte
	for len(data) < limit {
		n, err := r.Read(buf[:min(len(buf), limit-len(data))])
		start := max(0, len(data)-6)
		data = append(data, buf[:n]...)
		if loc := iconHeadEnd.FindIndex(data[start:]); loc != nil {
			return data[:start+loc[1]]
		}
		if err != nil || n == 0 {
			break
		}
	}
	return data
}

type iconResult struct {
	Icon   string `json:"icon"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Cached bool   `json:"cached"`
}

func extractIcon(ctx context.Context, rawURL, dir string) (iconResult, error) {
	transport := func(publicOnly bool) *http.Transport {
		return &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialIcon(ctx, network, addr, publicOnly)
			},
			ForceAttemptHTTP2: true, MaxResponseHeaderBytes: 32768, TLSHandshakeTimeout: 9 * time.Second,
		}
	}
	local, public := transport(false), transport(true)
	defer local.CloseIdleConnections()
	defer public.CloseIdleConnections()
	return fetchSiteIcon(ctx, rawURL, dir, local, public)
}

func extractIconWith(ctx context.Context, rawURL, dir string, rt http.RoundTripper) (string, error) {
	result, err := fetchSiteIcon(ctx, rawURL, dir, rt, rt)
	return result.Icon, err
}

// Only reuse a locally decoded icon from a successful fetch of this exact URL.
// Do not store query strings, internal hostnames or paths in the index.
func cachedIcon(dir, index string) iconResult {
	id, err := os.ReadFile(index)
	if err != nil || len(id) != 69 || !key.Match(id) || !bytes.HasPrefix(id, []byte("site-")) {
		return iconResult{}
	}
	f, err := os.Open(filepath.Join(dir, string(id)+".png"))
	if err != nil {
		return iconResult{}
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		return iconResult{}
	}
	return iconResult{string(id), cfg.Width, cfg.Height, true}
}

func fetchSiteIcon(ctx context.Context, rawURL, dir string, local, public http.RoundTripper) (iconResult, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !iconURLAllowed(u) {
		return iconResult{}, errIconTarget
	}
	u.Fragment = ""
	index := filepath.Join(dir, fmt.Sprintf(".source-%x", sha256.Sum256([]byte(u.String()))))
	previous := cachedIcon(dir, index)
	ctx, cancel := context.WithTimeout(ctx, 17*time.Second)
	defer cancel()
	var networkErr error
	fetch := func(target *url.URL, kind string) ([]byte, *url.URL) {
		rt := local
		if !strings.EqualFold(target.Host, u.Host) {
			rt = public
		}
		timeout := 10 * time.Second
		if kind == "manifest" {
			timeout = 3 * time.Second
		}
		client := http.Client{Transport: rt, CheckRedirect: iconRedirect, Timeout: timeout}
		req, err := http.NewRequestWithContext(ctx, "GET", target.String(), nil)
		if err != nil {
			return nil, target
		}
		resp, err := client.Do(req)
		if err != nil {
			networkErr = err
			return nil, target
		}
		defer resp.Body.Close()
		base := resp.Request.URL
		if resp.StatusCode != http.StatusOK {
			return nil, base
		}
		if kind == "page" && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
			return iconHead(resp.Body), base
		}
		limit := int64(2 << 20)
		if kind == "manifest" {
			limit = 128 << 10
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		if err != nil || int64(len(b)) > limit {
			if err != nil {
				networkErr = err
			}
			return nil, base
		}
		return b, base
	}
	b, base := fetch(u, "page")
	best, _ := iconRaster(b)
	if best == nil {
		candidates := iconCandidates(base, b, func(m *url.URL) ([]byte, *url.URL) {
			return fetch(m, "manifest")
		})
		size := 0
		tried := map[string]bool{base.String(): true}
		try := func(target *url.URL) {
			if target == nil || tried[target.String()] || ctx.Err() != nil {
				return
			}
			tried[target.String()] = true
			raw, _ := fetch(target, "image")
			if im, e := iconRaster(raw); e == nil {
				dim := min(im.Bounds().Dx(), im.Bounds().Dy())
				if dim > size {
					best, size = im, dim
				}
			}
		}
		for _, target := range candidates {
			if size >= 512 || (target.size > 0 && target.size <= size) {
				continue
			}
			if target.size == 0 && size >= 180 && strings.HasSuffix(strings.ToLower(target.url.Path), ".ico") {
				continue
			}
			try(target.url)
		}
		if best == nil && networkErr == nil {
			try(iconResource(base, base, "/apple-touch-icon.png"))
		}
		if best == nil {
			try(iconResource(base, base, "/favicon.ico"))
		}
	}
	if ctx.Err() == context.Canceled {
		return iconResult{}, ctx.Err()
	}
	if previous.Icon != "" && (best == nil || (networkErr != nil && min(previous.Width, previous.Height) > min(best.Bounds().Dx(), best.Bounds().Dy()))) {
		return previous, nil
	}
	if best == nil {
		if networkErr != nil {
			return iconResult{}, errors.New("服务器未能连接网站或下载图标，请稍后重试")
		}
		return iconResult{}, errIcon
	}
	name, err := saveIcon(best, dir)
	if err != nil {
		return iconResult{}, errors.New("无法保存图标，请检查数据目录")
	}
	if tmp, e := os.CreateTemp(dir, ".source-tmp-"); e == nil {
		defer os.Remove(tmp.Name())
		_, e = tmp.WriteString(name)
		if tmp.Close() == nil && e == nil {
			_ = os.Rename(tmp.Name(), index)
		}
	}
	return iconResult{name, best.Bounds().Dx(), best.Bounds().Dy(), false}, nil
}
