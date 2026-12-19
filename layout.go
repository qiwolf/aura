package main

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Layouts reference the catalog's app IDs. Only layout-specific tokens
// have a colon, which the existing app ID grammar excludes.
type DesktopLayout struct {
	Mode    string                   `json:"mode"`
	Cols    int                      `json:"cols"`
	Order   string                   `json:"order"`
	Gap     int                      `json:"gap"`
	Rows    []DesktopRow             `json:"rows"`
	Folders map[string]DesktopFolder `json:"folders"`
}
type DesktopRow struct {
	Items []string `json:"items"`
	Align string   `json:"align"`
}
type DesktopFolder struct {
	Name  string   `json:"name"`
	Items []string `json:"items"`
	Cover string   `json:"cover,omitempty"`
}

// Called on a freshly decoded catalog, before publication. Membership changes
// (delete, unstar, move) must not prevent saving an otherwise valid edit.
// Missing apps are rendered in catalog order by the client.
func (c Catalog) reconcileLayouts() error {
	if len(c.Layouts) == 0 {
		return nil
	}
	apps := make(map[string]*App, len(c.Apps))
	groups := make(map[string]bool, len(c.Groups))
	for _, name := range c.Groups {
		groups[name] = true
	}
	for i := range c.Apps {
		a := &c.Apps[i]
		apps[a.ID] = a
		groups[a.Group] = true
	}
	for view, d := range c.Layouts {
		group, isGroup := strings.CutPrefix(view, "g:")
		if isGroup {
			if strings.TrimSpace(group) == "" || group == "常用" || group == "全部" {
				return errors.New("桌面布局分组无效")
			}
			if !groups[group] {
				delete(c.Layouts, view)
				continue
			}
		} else if view != "fav" && view != "all" {
			return errors.New("桌面布局页面无效")
		}
		belongs := func(id string) bool {
			a := apps[id]
			return a != nil && (view == "all" || view == "fav" && a.Favorite || isGroup && a.Group == group)
		}
		if err := d.reconcile(belongs); err != nil {
			return err
		}
		c.Layouts[view] = d
	}
	return nil
}

func (d *DesktopLayout) reconcile(belongs func(string) bool) error {
	if (d.Mode != "free" && d.Mode != "auto" && d.Mode != "fixed") || d.Cols < 2 || d.Cols > 10 ||
		(d.Order != "manual" && d.Order != "asc" && d.Order != "desc" && d.Order != "new") ||
		(d.Gap != 0 && d.Gap != 16 && d.Gap != 26 && d.Gap != 42) {
		return errors.New("桌面布局模式、列数、排序或间距无效")
	}
	seen := map[string]bool{}
	folders := make(map[string]DesktopFolder, len(d.Folders))
	rows := make([]DesktopRow, 0, len(d.Rows))
	for _, r := range d.Rows {
		if r.Align != "center" && r.Align != "flex-start" && r.Align != "flex-end" {
			return errors.New("桌面行对齐方式无效")
		}
		items := make([]string, 0, len(r.Items))
		for _, id := range r.Items {
			if seen[id] {
				return errors.New("桌面布局中存在重复项目")
			}
			seen[id] = true
			switch {
			case strings.HasPrefix(id, "b:"):
				if !key.MatchString(id[2:]) {
					return errors.New("桌面空位标识无效")
				}
			case strings.HasPrefix(id, "f:"):
				f, ok := d.Folders[id]
				if !ok || !key.MatchString(id[2:]) {
					return errors.New("图标夹标识无效")
				}
				f.Name = strings.TrimSpace(f.Name)
				if f.Name == "" || utf8.RuneCountInString(f.Name) > 64 || strings.IndexFunc(f.Name, unicode.IsControl) >= 0 {
					return errors.New("图标夹名称须为 1 至 64 个可见字符")
				}
				members := make([]string, 0, len(f.Items))
				for _, app := range f.Items {
					if !key.MatchString(app) || seen[app] {
						return errors.New("图标夹内应用标识无效或重复")
					}
					seen[app] = true
					if belongs(app) {
						members = append(members, app)
					}
				}
				if len(members) < 2 {
					items = append(items, members...)
					continue
				}
				f.Items = members
				if !slices.Contains(members, f.Cover) {
					f.Cover = ""
				}
				folders[id] = f
			default:
				if !key.MatchString(id) {
					return errors.New("布局中的应用标识无效")
				}
				if !belongs(id) {
					continue
				}
			}
			items = append(items, id)
		}
		if len(items) > 0 {
			rows = append(rows, DesktopRow{Items: items, Align: r.Align})
		}
	}
	// A folder may disappear after an app move. Drop unreferenced definitions.
	d.Rows = rows
	d.Folders = folders
	return nil
}
