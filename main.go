package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web
var bundle embed.FS

//go:embed extension/manifest.json extension/vault.js extension/account.html extension/account.css extension/account.js extension/worker.js extension/launch.js extension/fill.js extension/profiles.js
var extensionFiles embed.FS

var key = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")

type App struct {
	AllowProxy   bool   `json:"allowProxy,omitempty"`
	ID           string `json:"id"`
	Name         string `json:"name"`
	Group        string `json:"group"`
	LAN          string `json:"lan"`
	WAN          string `json:"wan"`
	Icon         string `json:"icon"`
	Description  string `json:"description"`
	Favorite     bool   `json:"favorite"`
	LoginMode    string `json:"loginMode,omitempty"`
	LoginProfile string `json:"loginProfile,omitempty"`
}
type Catalog struct {
	CIDRs   []string                 `json:"cidrs"`
	Apps    []App                    `json:"apps"`
	Groups  []string                 `json:"groups,omitempty"`
	Layouts map[string]DesktopLayout `json:"layouts,omitempty"`
}
type View struct {
	AutoProxy     bool     `json:"autoProxy,omitempty"`
	ProxyApps     []string `json:"proxyApps,omitempty"`
	PublicGateway bool     `json:"publicGateway,omitempty"`
	Catalog
	Network string   `json:"network"`
	Icons   []string `json:"icons"`
	Version string   `json:"version"`
}
type server struct {
	gateway   *gateway
	mu        sync.RWMutex
	dir, host string
	catalog   Catalog
	fetch     chan struct{}
}

func validURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(raw, "\\\r\n\t") || len(raw) > 4096 {
		return false
	}
	for k := range u.Query() {
		switch strings.ToLower(k) {
		case "token", "access_token", "apikey", "api_key", "password", "secret", "authkey":
			return false
		}
	}
	return true
}
func (a App) validLogin() bool {
	switch a.LoginMode {
	case "", "direct":
		return a.LoginProfile == ""
	case "assist", "auto":
		switch a.LoginProfile {
		case "alist", "easytier", "tokengo", "qbit", "emby", "mtphotos", "fnnas", "musictag", "daoliyu", "smartstrm", "doccheck", "hermes":
			return true
		}
	}
	return false
}

func validate(c Catalog) error {
	if c.Apps == nil || c.CIDRs == nil {
		return errors.New("缺少应用或网段列表")
	}
	for _, s := range c.CIDRs {
		if _, err := netip.ParsePrefix(s); err != nil {
			return errors.New("请填写有效的 CIDR 网段")
		}
	}
	groupNames := make(map[string]bool, len(c.Groups))
	for _, name := range c.Groups {
		if name == "" || name != strings.TrimSpace(name) || name == "常用" || name == "全部" {
			return errors.New("分组名称不能为空、含首尾空格或使用常用、全部")
		}
		folded := strings.ToLower(name)
		if groupNames[folded] {
			return errors.New("分组名称重复")
		}
		groupNames[folded] = true
	}
	seen := map[string]bool{}
	for i, a := range c.Apps {
		if !key.MatchString(a.ID) || seen[a.ID] || strings.TrimSpace(a.Name) == "" || strings.TrimSpace(a.Group) == "" || a.Icon != "" && !key.MatchString(a.Icon) {
			return fmt.Errorf("第 %d 项名称、分组、图标或唯一标识无效", i+1)
		}
		seen[a.ID] = true
		if !a.validLogin() {
			return fmt.Errorf("第 %d 项登录方式或应用类型无效", i+1)
		}
		if a.LAN == "" && a.WAN == "" || a.LAN != "" && !validURL(a.LAN) || a.WAN != "" && !validURL(a.WAN) {
			return fmt.Errorf("第 %d 项需要有效的 HTTP(S) 地址，请移除凭据", i+1)
		}
	}
	return c.reconcileLayouts()
}
func (c Catalog) network(remote string) string {
	h, _, _ := net.SplitHostPort(remote)
	a, err := netip.ParseAddr(h)
	if err == nil {
		a = a.Unmap()
		for _, v := range c.CIDRs {
			if p, e := netip.ParsePrefix(v); e == nil && p.Contains(a) {
				return "内网"
			}
		}
	}
	return "外网"
}
func (c Catalog) target(id, mode, remote string) string {
	for _, a := range c.Apps {
		if a.ID == id {
			switch mode {
			case "lan":
				return a.LAN
			case "wan":
				return a.WAN
			case "auto", "":
				if c.network(remote) == "内网" && a.LAN != "" {
					return a.LAN
				}
				return a.WAN
			}
		}
	}
	return ""
}
func (c Catalog) version() string {
	b, _ := json.Marshal(c)
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func (s *server) icons() []string {
	var list []string
	for _, dir := range []fs.FS{bundle, os.DirFS(s.dir)} {
		path := "icons"
		if dir == bundle {
			path = "web/assets"
		}
		entries, _ := fs.ReadDir(dir, path)
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".png") {
				list = append(list, strings.TrimSuffix(e.Name(), ".png"))
			}
		}
	}
	slices.Sort(list)
	return slices.Compact(list)
}
func save(dir string, c Catalog) error {
	f, e := os.CreateTemp(dir, ".catalog-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	e = enc.Encode(c)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), filepath.Join(dir, "catalog.json"))
}
func (s *server) catalogAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "PUT" {
		var in View
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&in) != nil {
			http.Error(w, "目录格式错误", 400)
			return
		}
		if e := validate(in.Catalog); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if in.Version != s.catalog.version() {
			http.Error(w, "目录已更新，请刷新后重试", 409)
			return
		}
		routes, err := s.gateway.prepare(in.Catalog)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if save(s.dir, in.Catalog) != nil {
			http.Error(w, "保存目录失败", 500)
			return
		}
		s.catalog = in.Catalog
		if s.gateway != nil {
			s.gateway.publish(routes)
		}
	} else {
		s.mu.RLock()
		defer s.mu.RUnlock()
	}
	w.Header().Set("Content-Type", "application/json")
	v := View{AutoProxy: s.gateway != nil && s.gateway.Domain != "", Catalog: s.catalog, Network: s.catalog.network(r.RemoteAddr), Icons: s.icons(), Version: s.catalog.version(), PublicGateway: r.Context().Value(edgeRequest{}) == true}
	if v.PublicGateway {
		v.Network = "外网"
	}
	for _, a := range s.catalog.Apps {
		if s.gateway.eligible(a) {
			v.ProxyApps = append(v.ProxyApps, a.ID)
		}
	}
	json.NewEncoder(w).Encode(v)
}

// Pin generated extensions to the configured endpoint. Never use forwarded headers.
func (s *server) extensionZip() ([]byte, error) {
	files, err := fs.Sub(extensionFiles, "extension")
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	name := (&url.URL{Host: s.host}).Hostname()
	for _, entry := range entries {
		data, err := fs.ReadFile(files, entry.Name())
		if err != nil {
			return nil, err
		}
		if name != "" {
			switch entry.Name() {
			case "launch.js", "worker.js":
				data = bytes.ReplaceAll(data, []byte("http://127.0.0.1:18767"), []byte("http://"+s.host))
			case "manifest.json":
				data = bytes.ReplaceAll(data, []byte("http://127.0.0.1/*"), []byte("http://"+name+"/*"))
			}
		}
		dst, err := z.Create(entry.Name())
		if err != nil {
			return nil, err
		}
		if _, err = dst.Write(data); err != nil {
			return nil, err
		}
	}
	if err = z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *server) downloadExtension(w http.ResponseWriter, r *http.Request) {
	data, err := s.extensionZip()
	if err != nil {
		http.Error(w, "扩展打包失败", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="aura-extension.zip"`)
	http.ServeContent(w, r, "aura-extension.zip", time.Time{}, bytes.NewReader(data))
}

// Fetch the public manifest on demand so private portals need no cross-origin
// access. Never forward portal headers, cookies, or user-supplied destinations.
func androidReleases(w http.ResponseWriter, r *http.Request) {
	if w.Header().Get("X-Aura-Signed-In") != "1" {
		http.NotFound(w, r)
		return
	}
	const feed = "https://aura.qlf.net.cn/android/releases.json"
	client := http.Client{
		Timeout:       4 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, feed, nil)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	res, err := client.Do(req)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	const limit = 1 << 20
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(data) > limit || !json.Valid(data) {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(data)
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	// The authentication wrapper intercepts this path unless -no-auth was explicit.
	mux.HandleFunc("GET /api/security", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/android-releases", androidReleases)
	mux.HandleFunc("GET /api/catalog", s.catalogAPI)
	mux.HandleFunc("PUT /api/catalog", s.catalogAPI)
	mux.HandleFunc("GET /aura-extension.zip", s.downloadExtension)
	mux.HandleFunc("GET /go/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		mode, id := r.URL.Query().Get("mode"), r.PathValue("id")
		public := r.Context().Value(edgeRequest{}) == true
		if public && (mode == "auto" || mode == "") {
			mode = "wan"
		}
		dest := s.catalog.target(id, mode, r.RemoteAddr)
		if public && mode == "wan" && dest == "" && s.gateway.launch(w, r, id) {
			s.mu.RUnlock()
			return
		}
		s.mu.RUnlock()
		if dest == "" {
			http.Error(w, "当前网络没有可用入口，请返回导航页切换网络。", 404)
			return
		}
		http.Redirect(w, r, dest, 302)
	})
	mux.HandleFunc("POST /api/icon", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			URL string `json:"url"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil || !validURL(req.URL) {
			http.Error(w, "请填写有效网址", 400)
			return
		}
		select {
		case s.fetch <- struct{}{}:
			defer func() { <-s.fetch }()
		default:
			http.Error(w, "正在提取图标，请稍后重试", 429)
			return
		}
		result, e := extractIcon(r.Context(), req.URL, filepath.Join(s.dir, "icons"))
		if e != nil {
			http.Error(w, e.Error(), 422)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc("GET /marks/{file}", func(w http.ResponseWriter, r *http.Request) {
		file := r.PathValue("file")
		ext := filepath.Ext(file)
		if (ext != ".svg" && ext != ".webp") || !key.MatchString(strings.TrimSuffix(file, ext)) {
			http.NotFound(w, r)
			return
		}
		data, err := bundle.ReadFile("web/marks/" + file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if ext == ".svg" {
			w.Header().Set("Content-Type", "image/svg+xml")
		} else {
			w.Header().Set("Content-Type", "image/webp")
		}
		w.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeContent(w, r, file, time.Time{}, bytes.NewReader(data))
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" {
			path = "/index.html"
		}
		switch path {
		case "/index.html", "/veil.webp", "/app.js", "/brands.js", "/finish.css", "/desktop.js", "/desktop.css", "/security.js", "/security.css":
		default:
			if !strings.HasPrefix(path, "/assets/") {
				http.NotFound(w, r)
				return
			}
		}
		data, e := bundle.ReadFile("web" + path)
		if strings.HasPrefix(path, "/assets/") {
			name := strings.TrimPrefix(path, "/assets/")
			if !strings.HasSuffix(name, ".png") || !key.MatchString(strings.TrimSuffix(name, ".png")) {
				http.NotFound(w, r)
				return
			}
			if e != nil {
				data, e = os.ReadFile(filepath.Join(s.dir, "icons", name))
			}
		}
		if e != nil {
			http.NotFound(w, r)
			return
		}
		if path == "/veil.webp" || strings.HasPrefix(path, "/assets/") {
			w.Header().Set("Cache-Control", "private, max-age=86400")
		}
		http.ServeContent(w, r, path, time.Time{}, bytes.NewReader(data))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self' https://api.github.com/repos/qiwolf/aura/releases; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		if r.Host != s.host || r.Method != "GET" && r.Method != "HEAD" && (r.Header.Get("X-Aura") != "1" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+s.host) {
			http.Error(w, "请求来源无效", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
func endpoints(ip, host string, port int) (string, string, error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil || !addr.Is4() || port < 1 || port > 65535 {
		return "", "", errors.New("请指定 IPv4 监听地址和有效端口")
	}
	listen := net.JoinHostPort(ip, strconv.Itoa(port))
	if host == "" && !addr.IsUnspecified() {
		host = listen
	}
	name, p, err := net.SplitHostPort(host)
	n, parseErr := strconv.Atoi(p)
	if err != nil || parseErr != nil || n < 1 || n > 65535 || strconv.Itoa(n) != p || !regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9.-]*$").MatchString(name) || name == "0.0.0.0" {
		return "", "", errors.New("请使用 -host 指定浏览器访问的主机名或 IPv4 地址及端口")
	}
	if n == 80 {
		host = name
	}
	return listen, host, nil
}
func main() {
	dir := flag.String("data", "private", "目录与图标存储位置")
	ip := flag.String("listen", "127.0.0.1", "监听 IPv4 地址")
	host := flag.String("host", "", "浏览器访问地址，主机名:端口")
	port := flag.Int("port", 18767, "本机端口")
	authPath := flag.String("auth", "", "内置认证配置文件")
	noAuth := flag.Bool("no-auth", false, "关闭管理员认证，仅用于隔离测试")
	flag.Parse()
	listen, endpoint, e := endpoints(*ip, *host, *port)
	if e != nil {
		log.Fatal(e)
	}
	s := &server{dir: *dir, host: endpoint, fetch: make(chan struct{}, 2)}
	if err := os.MkdirAll(filepath.Join(*dir, "icons"), 0700); err != nil {
		log.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(*dir, "catalog.json"))
	if os.IsNotExist(err) {
		s.catalog = Catalog{CIDRs: []string{"127.0.0.1/32"}, Apps: []App{}}
	} else if err != nil || json.Unmarshal(raw, &s.catalog) != nil {
		log.Fatal("读取目录失败")
	}
	if err := validate(s.catalog); err != nil {
		log.Fatal(err)
	}
	h := s.handler()
	if *noAuth && *authPath != "" {
		log.Fatal("-no-auth 与 -auth 不能同时使用")
	}
	if !*noAuth {
		h, e = withAdmin(h, *dir, *authPath, s.host, !isLoopback(*ip))
		if e != nil {
			log.Fatal(e)
		}
	} else {
		log.Print("警告：管理员认证已关闭")
	}
	if path := os.Getenv("AURA_GATEWAY_FILE"); path != "" {
		site, ok := h.(*adminSite)
		if !ok {
			log.Fatal("gateway requires authentication")
		}
		s.gateway, e = loadGateway(path, s, site)
		if e != nil {
			log.Fatal(e)
		}
		h = s.gateway
		go s.gateway.watch()
	}
	log.Printf("http://%s · %d 个入口", s.host, len(s.catalog.Apps))
	log.Fatal((&http.Server{Addr: listen, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 45 * time.Second}).ListenAndServe())
}
