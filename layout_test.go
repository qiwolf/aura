package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func desktopFixture() Catalog {
	apps := []App{}
	for _, id := range []string{"a", "b", "c"} {
		apps = append(apps, App{ID: id, Name: id, Group: "主机", Favorite: true, LAN: "http://nas.example/"})
	}
	return Catalog{CIDRs: []string{}, Apps: apps, Layouts: map[string]DesktopLayout{"fav": {
		Mode: "free", Cols: 5, Gap: 26, Order: "manual",
		Rows:    []DesktopRow{{Items: []string{"f:123", "b:123"}, Align: "center"}, {Items: []string{"c"}, Align: "flex-end"}},
		Folders: map[string]DesktopFolder{"f:123": {Name: "服务", Items: []string{"b", "a"}, Cover: "a"}},
	}}}
}
func TestLayoutPersistence(t *testing.T) {
	c := desktopFixture()
	legacy := c
	legacy.Layouts = nil
	s := server{dir: t.TempDir(), catalog: legacy}
	payload, err := json.Marshal(View{Catalog: c, Version: legacy.version()})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []int{200, 409} {
		w := httptest.NewRecorder()
		s.catalogAPI(w, httptest.NewRequest("PUT", "/api/catalog", bytes.NewReader(payload)))
		if w.Code != code {
			t.Fatalf("PUT status %d %s", w.Code, w.Body)
		}
	}
	raw, err := os.ReadFile(filepath.Join(s.dir, "catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	var loaded Catalog
	if err = json.Unmarshal(raw, &loaded); err != nil {
		t.Fatal(err)
	}
	if err = validate(loaded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(loaded, c) || loaded.version() == legacy.version() {
		t.Fatal("layout-only update did not persist")
	}
	reopened := server{dir: s.dir, catalog: loaded}
	w := httptest.NewRecorder()
	reopened.catalogAPI(w, httptest.NewRequest("GET", "/api/catalog", nil))
	var view View
	if json.Unmarshal(w.Body.Bytes(), &view) != nil || !reflect.DeepEqual(view.Catalog, c) || view.Version != loaded.version() {
		t.Fatal("reopened layout mismatch")
	}
}

func TestLayoutMembership(t *testing.T) {
	c := desktopFixture()
	c.Layouts["all"] = c.Layouts["fav"]
	c.Layouts["g:主机"] = c.Layouts["fav"]
	c.Layouts["g:旧组"] = c.Layouts["fav"]
	c.Apps[0].Favorite = false
	c.Apps[1].Group = "存储"
	c.Apps = c.Apps[:2]
	if err := validate(c); err != nil {
		t.Fatal(err)
	}
	if _, exists := c.Layouts["g:旧组"]; exists {
		t.Fatal("deleted group retained")
	}
	for view, id := range map[string]string{"fav": "b", "g:主机": "a", "all": "f:123"} {
		d := c.Layouts[view]
		wantFolders := 0
		if view == "all" {
			wantFolders = 1
		}
		if len(d.Rows) != 1 || !slices.Equal(d.Rows[0].Items, []string{id, "b:123"}) || d.Folders == nil || len(d.Folders) != wantFolders {
			t.Fatalf("%s not reconciled: %+v", view, d)
		}
	}
	c.Apps = c.Apps[:1]
	if err := validate(c); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Layouts["fav"].Rows[0].Items, []string{"b:123"}) {
		t.Fatal("blank lost")
	}
}

func TestLayoutCoverAndScope(t *testing.T) {
	c := desktopFixture()
	d := c.Layouts["fav"]
	d.Folders["f:123"] = DesktopFolder{Name: "工作", Items: []string{"a", "c", "b"}, Cover: "c"}
	d.Rows = d.Rows[:1]
	c.Layouts["fav"] = d
	c.Apps = c.Apps[:2]
	if err := validate(c); err != nil {
		t.Fatal(err)
	}
	f := c.Layouts["fav"].Folders["f:123"]
	if f.Cover != "" || !slices.Equal(f.Items, []string{"a", "b"}) {
		t.Fatal("deleted cover retained")
	}
	for _, scope := range []string{"other", "g:常用", "g:全部", "g:"} {
		c.Layouts = map[string]DesktopLayout{scope: d}
		if validate(c) == nil {
			t.Errorf("unexpected scope %q", scope)
		}
	}
}

func TestInvalidLayouts(t *testing.T) {
	for name, mutate := range map[string]func(*DesktopLayout){
		"nested":          func(d *DesktopLayout) { d.Folders["f:123"].Items[0] = "f:123" },
		"repeated":        func(d *DesktopLayout) { d.Rows[1].Items[0] = "b" },
		"unknown-folder":  func(d *DesktopLayout) { d.Rows[0].Items[0] = "f:missing" },
		"malformed-blank": func(d *DesktopLayout) { d.Rows[0].Items[1] = "b:" },
		"align":           func(d *DesktopLayout) { d.Rows[0].Align = "invalid" },
		"mode":            func(d *DesktopLayout) { d.Mode = "invalid" },
		"cols":            func(d *DesktopLayout) { d.Cols = 11 },
		"gap":             func(d *DesktopLayout) { d.Gap = -1 },
		"order":           func(d *DesktopLayout) { d.Order = "other" },
	} {
		t.Run(name, func(t *testing.T) {
			c := desktopFixture()
			d := c.Layouts["fav"]
			mutate(&d)
			c.Layouts["fav"] = d
			if validate(c) == nil {
				t.Fatal("accepted invalid layout")
			}
		})
	}
}
