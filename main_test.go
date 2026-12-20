package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDirectory(t *testing.T) {
	s := server{dir: t.TempDir(), host: "local", catalog: Catalog{CIDRs: []string{"10.2.0.0/16", "fd00::/8"}, Apps: []App{{ID: "p1", Name: "PVE01", Group: "主机", LAN: "https://inside.example:8006/app/#desk", WAN: "https://outside.example/"}, {ID: "p2", Name: "NAS", Group: "存储", LAN: "http://nas.example/"}, {ID: "p3", Name: "Web", Group: "应用", WAN: "https://web.example/"}}}}
	h := s.handler()
	do := func(method, path, remote string, body []byte, code int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, "http://local"+path, bytes.NewReader(body))
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", "10.2.0.1")
		if body != nil {
			req.Header.Set("X-Aura", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%s %d %s", path, w.Code, w.Body)
		}
		if code == 302 {
			return []byte(w.Header().Get("Location"))
		}
		return w.Body.Bytes()
	}
	for _, tc := range []struct{ path, remote, want string }{
		{"p1?mode=auto", "[fd00::1]:23", s.catalog.Apps[0].LAN}, {"p1", "10.2.3.4:22", s.catalog.Apps[0].LAN}, {"p1", "[::ffff:10.2.0.2]:12", s.catalog.Apps[0].LAN}, {"p1", "192.0.2.1:22", s.catalog.Apps[0].WAN}, {"p1?mode=wan", "10.2.2.3:4", s.catalog.Apps[0].WAN}, {"p1?mode=lan", "192.0.2.1:22", s.catalog.Apps[0].LAN}, {"p3", "10.2.0.5:20", s.catalog.Apps[2].WAN}} {
		if string(do("GET", "/go/"+tc.path, tc.remote, nil, 302)) != tc.want {
			t.Fatal(tc)
		}
	}
	do("GET", "/go/p2", "192.0.2.1:22", nil, 404)
	do("GET", "/go/p2?mode=wan", "10.2.0.5:22", nil, 404)
	do("GET", "/private/catalog.json", "", nil, 404)
	do("GET", "/api/android-releases", "", nil, 404)
	do("PUT", "/api/catalog", "", nil, 403)
	var view View
	if err := json.Unmarshal(do("GET", "/api/catalog", "", nil, 200), &view); err != nil {
		t.Fatal(err)
	}
	view.Apps[0].Name = "new"
	view.Apps[0].LoginMode = "auto"
	view.Apps[0].LoginProfile = "alist"
	b, _ := json.Marshal(view)
	do("PUT", "/api/catalog", "", bytes.Replace(b, []byte(`"alist"`), []byte(`"custom"`), 1), 400)
	do("PUT", "/api/catalog", "", bytes.Replace(b, []byte(`"alist"`), []byte(`"alist","password":"fixture"`), 1), 400)
	do("PUT", "/api/catalog", "", b, 200)
	do("PUT", "/api/catalog", "", b, 409)
	raw, e := os.ReadFile(filepath.Join(s.dir, "catalog.json"))
	if e != nil || !bytes.Contains(raw, []byte("new")) {
		t.Fatal("missing persisted update")
	}
	var saved Catalog
	if err := json.Unmarshal(raw, &saved); err != nil || len(saved.Apps) == 0 || saved.Apps[0] != view.Apps[0] {
		t.Fatal("login preferences were not persisted")
	}
	// A legacy catalog has no group list. Adding an empty group must change
	// the version even when every application is unchanged.
	view.Version = saved.version()
	view.Groups = []string{"主机", "存储", "应用", "预留"}
	b, _ = json.Marshal(view)
	var updated View
	if err := json.Unmarshal(do("PUT", "/api/catalog", "", b, 200), &updated); err != nil {
		t.Fatal(err)
	}
	if updated.Version == view.Version || !slices.Equal(updated.Groups, view.Groups) {
		t.Fatal("group-only update did not change the catalog version or preserve group order")
	}
	do("PUT", "/api/catalog", "", b, 409)
	raw, e = os.ReadFile(filepath.Join(s.dir, "catalog.json"))
	if e != nil {
		t.Fatal(e)
	}
	var reopened Catalog
	if err := json.Unmarshal(raw, &reopened); err != nil || validate(reopened) != nil ||
		!slices.Equal(reopened.Groups, view.Groups) || !slices.Equal(reopened.Apps, view.Apps) ||
		reopened.version() != updated.Version {
		t.Fatal("catalog did not preserve empty groups and existing applications")
	}
	for _, bad := range []string{"javascript:alert(1)", "https://user:pass@localhost/", "https://example.org/?token=test", "//example.org", "http://bad\\url/"} {
		if validURL(bad) {
			t.Fatal(bad)
		}
	}
}

func TestCatalogGroupNames(t *testing.T) {
	c := Catalog{CIDRs: []string{}, Apps: []App{}}
	for _, groups := range [][]string{nil, {}, {"家庭", "Media"}} {
		c.Groups = groups
		if err := validate(c); err != nil {
			t.Errorf("rejected groups %q: %v", groups, err)
		}
	}
	for _, groups := range [][]string{{""}, {"  "}, {" 研发"}, {"研发　"}, {"常用"}, {"全部"}, {"影音", "影音"}, {"NAS", "nas"}} {
		c.Groups = groups
		if err := validate(c); err == nil {
			t.Errorf("accepted invalid groups %q", groups)
		}
	}
}

func TestLoginSettings(t *testing.T) {
	for _, mode := range []string{"assist", "auto"} {
		for _, profile := range []string{"alist", "easytier", "tokengo", "qbit", "emby", "mtphotos", "fnnas", "musictag", "daoliyu", "smartstrm", "doccheck", "hermes"} {
			if !(App{LoginMode: mode, LoginProfile: profile}).validLogin() {
				t.Errorf("unexpected rejection of %s/%s", mode, profile)
			}
		}
	}
	if !(App{}).validLogin() || !(App{LoginMode: "direct"}).validLogin() {
		t.Error("direct and legacy entries must work")
	}
	for _, a := range []App{{LoginMode: "direct", LoginProfile: "qbit"}, {LoginProfile: "alist"}, {LoginMode: "auto"}, {LoginMode: "assist", LoginProfile: "generic"}, {LoginMode: "other", LoginProfile: "emby"}} {
		if a.validLogin() {
			t.Errorf("accepted invalid settings %+v", a)
		}
	}
}

func TestExtensionDownload(t *testing.T) {
	s := server{host: "127.0.0.1:18767"}
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:18767/aura-extension.zip", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/zip" || w.Header().Get("Content-Disposition") != `attachment; filename="aura-extension.zip"` {
		t.Fatalf("unexpected download response %d %v", w.Code, w.Header())
	}
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"manifest.json", "vault.js", "account.html", "account.css", "account.js", "worker.js", "launch.js", "fill.js", "profiles.js"}
	if len(z.File) != len(want) {
		t.Fatalf("unexpected zip contents: %d entries", len(z.File))
	}
	for _, name := range want {
		actual, err := fs.ReadFile(z, name)
		source, readErr := os.ReadFile("extension/" + name)
		if err != nil || readErr != nil || len(actual) == 0 || !bytes.Equal(actual, source) {
			t.Errorf("missing or incorrect extension file %q", name)
		}
	}
}

func TestDeployment(t *testing.T) {
	for _, host := range []string{"", "0.0.0.0:18767", "*:*", "bad'host:80", "bad/path:99", "bad:65536"} {
		if _, _, e := endpoints("0.0.0.0", host, 18767); e == nil {
			t.Fatal(host)
		}
	}
	listen, host, e := endpoints("0.0.0.0", "aura.example:18888", 18767)
	if e != nil || listen != "0.0.0.0:18767" || host != "aura.example:18888" {
		t.Fatal(listen, host, e)
	}
	s := server{host: host}
	b, e := s.extensionZip()
	if e != nil {
		t.Fatal(e)
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"worker.js", "launch.js", "manifest.json"} {
		want := "http://aura.example:18888"
		if name == "manifest.json" {
			want = "http://aura.example/*"
		}
		data, e := fs.ReadFile(z, name)
		if e != nil || !bytes.Contains(data, []byte(want)) || bytes.Contains(data, []byte("127.0.0.1")) {
			t.Fatal(name, e)
		}
	}
}

func TestIconLibrary(t *testing.T) {
	raw, err := bundle.ReadFile("web/brands.js")
	if err != nil {
		t.Fatal(err)
	}
	_, index, ok := bytes.Cut(raw, []byte("const brandIcons="))
	var icons []struct{ ID, Name, File string }
	if !ok || json.Unmarshal(index, &icons) != nil || len(icons) != 1710 {
		t.Fatal("expected 1710 software icons")
	}
	ids := map[string]bool{}
	names := map[string]bool{}
	files := map[string]bool{}
	h := (&server{host: "local"}).handler()
	for _, i := range icons {
		if !key.MatchString(i.ID) || ids[i.ID] || names[i.Name] || files[i.File] || len(i.Name) == 0 {
			t.Fatal(i)
		}
		ids[i.ID], names[i.Name], files[i.File] = true, true, true
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://local/marks/"+i.File, nil))
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Fatal(i)
		}
	}
	for _, name := range []string{"WeChat", "QQ", "企业微信", "飞书", "支付宝", "钉钉", "百度网盘", "阿里云盘", "腾讯会议", "WPS", "飞牛NAS", "宝塔面板", "DeepSeek", "豆包", "微信读书", "哔哩哔哩漫画", "小红书", "高德地图", "小米", "1Panel", "Hermes Agent", "盘搜 PanSou", "SmartSTRM", "飞牛影视", "Codex"} {
		if !names[name] {
			t.Error("missing", name)
		}
	}
}
