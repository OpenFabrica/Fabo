package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

type paletteEntry struct {
	id, icon, title, sub string
	run                  func()
}

// openPalette opens the global command palette (⌘P) with a fresh query.
func (s *desktop) openPalette() {
	s.paletteOpen = true
	s.paletteQuery = ""
	s.paletteAt = 0
}

// paletteEntries gathers searchable pages, containers, images and quick
// actions matching query.
func (s *desktop) paletteEntries(query string) []paletteEntry {
	q := strings.ToLower(strings.TrimSpace(query))
	var all []paletteEntry
	add := func(e paletteEntry) {
		if q == "" || strings.Contains(strings.ToLower(e.title+" "+e.sub), q) {
			all = append(all, e)
		}
	}

	for _, n := range navItems {
		if s.navSoon(n) {
			continue
		}
		page := n.page
		add(paletteEntry{
			id:    "nav-" + page,
			icon:  n.icon,
			title: tr(n.zh, n.en),
			sub:   tr("页面", "Page"),
			run:   func() { s.navigate(page) },
		})
	}
	for _, x := range s.containers {
		c := x
		add(paletteEntry{
			id:    "c-" + c.ID,
			icon:  "box",
			title: c.Name,
			sub:   c.Image,
			run:   func() { s.open(containersPage, c.ID) },
		})
	}
	for _, img := range s.images {
		im := img
		add(paletteEntry{
			id:    "img-" + im.ID,
			icon:  "layers",
			title: im.ref(),
			sub:   displaySize(im.Size),
			run:   func() { s.open(imagesPage, im.ID) },
		})
	}
	add(paletteEntry{
		id:    "act-run",
		icon:  "plus",
		title: tr("运行容器", "Run container"),
		sub:   tr("操作", "Action"),
		run:   func() { s.form = form{kind: "run"} },
	})
	add(paletteEntry{
		id:    "act-pull",
		icon:  "download",
		title: tr("拉取镜像", "Pull image"),
		sub:   tr("操作", "Action"),
		run:   func() { s.form = form{kind: "pull"} },
	})
	add(paletteEntry{
		id:    "act-drawer",
		icon:  "panel-bottom",
		title: tr("底部终端", "Bottom terminal"),
		sub:   tr("切换面板", "Toggle panel"),
		run:   s.toggleDrawer,
	})
	themeTitle := tr("浅色", "Light")
	if !s.dark {
		themeTitle = tr("深色", "Dark")
	}
	add(paletteEntry{
		id:    "act-theme",
		icon:  "sun",
		title: fmt.Sprintf(tr("切换到%s", "Switch to %s"), themeTitle),
		sub:   tr("主题", "Theme"),
		run:   s.toggleAppearance,
	})
	add(paletteEntry{
		id:    "act-sidebar",
		icon:  "sidebar",
		title: tr("收起侧栏", "Hide sidebar"),
		sub:   "⌘B",
		run:   s.toggleSidebar,
	})
	return all
}

// toggleAppearance switches directly between light and dark themes.
func (s *desktop) toggleAppearance() {
	if s.dark {
		s.setTheme("light")
	} else {
		s.setTheme("dark")
	}
}

// commandPalette renders the global quick-jump and command dialog.
func (s *desktop) commandPalette(c *ui.Context, p palette) {
	open := s.paletteOpen
	ui.DialogBase(c.Key("command-palette"), &open, func(backdrop, dialog ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.48))
		dialog.Width(540).Padding(0).Gap(0).Radius(12).Background(p.card).Border(1, p.lineStrong).
			Shadow(0, 24, 60, -10, ui.RGBA(0, 0, 0, 0.5)).Clip()

		entries := s.paletteEntries(s.paletteQuery)
		if len(entries) > 12 {
			entries = entries[:12]
		}
		if s.paletteAt >= len(entries) {
			s.paletteAt = max(0, len(entries)-1)
		}

		submitted := false
		ui.Row(c.Key("pal-head")).FillWidth().Height(46).Padding(0, 14).Gap(10).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			ui.Icon(c, icons["search"]).Size(15, 15).Shrink(0).TextColor(p.muted)
			in := ui.TextInput(c.Key("pal-query"), &s.paletteQuery).
				Label(tr("命令面板", "Command palette")).
				Placeholder(tr("搜索页面、容器、镜像或命令…", "Search pages, containers, images or commands…")).
				Grow(1).Width(0).MinWidth(0).Height(32).FontSize(13.5).AutoFocus()
			if in.Changed() {
				s.paletteAt = 0
			}
			if in.Submitted() {
				submitted = true
			}
			ui.Box(c).Height(20).PaddingX(6).Radius(4).Background(p.soft).Border(1, p.line).Center().Shrink(0).Children(func() {
				ui.Text(c, "ESC").Font(mono).FontSize(10).TextColor(p.muted)
			})
		})

		if c.Shortcut(0, ui.KeyDown) && len(entries) > 0 {
			s.paletteAt = min(len(entries)-1, s.paletteAt+1)
		}
		if c.Shortcut(0, ui.KeyUp) && len(entries) > 0 {
			s.paletteAt = max(0, s.paletteAt-1)
		}

		ui.Column(c.Key("pal-list")).FillWidth().Padding(6).Gap(2).Children(func() {
			if len(entries) == 0 {
				note(c, p, tr("没有匹配结果", "No matching results"))
				return
			}
			for i, e := range entries {
				row := clickable(c.Key(e.id)).Label(e.title).FillWidth().Height(34).PaddingX(10).Gap(10).
					Radius(7).AlignItems(ui.Center).Justify(ui.Start)
				active := i == s.paletteAt || row.Hovered()
				ink := p.sub
				if active {
					row.Background(p.accent.Alpha(0.14))
					ink = p.text
				}
				row.Children(func() {
					ui.Icon(c, icons[e.icon]).Size(15, 15).Shrink(0).TextColor(p.accent)
					ui.Text(c, e.title).FontSize(13).FontWeight(500).TextColor(ink).SingleLine().Grow(1).MinWidth(0)
					ui.Text(c, e.sub).Font(mono).FontSize(11).TextColor(p.muted).SingleLine().Shrink(0)
				})
				if row.Clicked() {
					open = false
					e.run()
				}
			}
		})

		if submitted && open && len(entries) > 0 {
			open = false
			entries[s.paletteAt].run()
		}
	})
	s.paletteOpen = open
}
