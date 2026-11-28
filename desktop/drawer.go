package main

import (
	"slices"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

const (
	drawerMinHeight = 140
	drawerMaxHeight = 420
)

// toggleDrawer opens or hides the global bottom terminal drawer. Opening it
// with no active session ensures a host shell is ready.
func (s *desktop) toggleDrawer() {
	s.drawerOpen = !s.drawerOpen
	if s.drawerOpen {
		s.ensureDrawerTab()
	}
}

// ensureDrawerTab makes sure the bottom drawer has at least one live tab.
func (s *desktop) ensureDrawerTab() {
	s.pruneDrawerTabs()
	if len(s.drawerTabs) == 0 {
		if len(s.hostSessions) > 0 {
			s.drawerTabs = append(s.drawerTabs, s.hostSessions[0])
		} else {
			s.openHostTerminal()
			if s.hostActive != "" {
				s.drawerTabs = append(s.drawerTabs, s.hostActive)
			}
		}
	}
	if s.drawerActive == "" || !slices.Contains(s.drawerTabs, s.drawerActive) {
		if len(s.drawerTabs) > 0 {
			s.drawerActive = s.drawerTabs[0]
		}
	}
}

// pruneDrawerTabs drops tabs whose terminal session has been retired.
func (s *desktop) pruneDrawerTabs() {
	kept := s.drawerTabs[:0]
	for _, key := range s.drawerTabs {
		if s.terminals[key] != nil {
			kept = append(kept, key)
		}
	}
	s.drawerTabs = kept
	if !slices.Contains(s.drawerTabs, s.drawerActive) {
		s.drawerActive = ""
		if len(s.drawerTabs) > 0 {
			s.drawerActive = s.drawerTabs[len(s.drawerTabs)-1]
		}
	}
}

// openContainerInDrawer attaches a running container's interactive TTY into
// the bottom terminal drawer and reveals it.
func (s *desktop) openContainerInDrawer(x container) {
	if x.State != "running" {
		return
	}
	key := "container/" + x.ID
	if s.terminals[key] == nil {
		s.openContainerTerminal(x)
	}
	if !slices.Contains(s.drawerTabs, key) {
		s.drawerTabs = append(s.drawerTabs, key)
	}
	s.drawerActive = key
	s.drawerOpen = true
}

// openNewDrawerShell starts a new host shell tab inside the bottom drawer.
func (s *desktop) openNewDrawerShell() {
	s.openHostTerminal()
	if s.hostActive != "" {
		if !slices.Contains(s.drawerTabs, s.hostActive) {
			s.drawerTabs = append(s.drawerTabs, s.hostActive)
		}
		s.drawerActive = s.hostActive
	}
}

// closeDrawerTab closes one tab in the bottom drawer and retires its terminal
// session.
func (s *desktop) closeDrawerTab(key string) {
	s.retireTerminal(key)
	for i, k := range s.hostSessions {
		if k == key {
			s.hostSessions = append(s.hostSessions[:i], s.hostSessions[i+1:]...)
			if s.hostActive == key {
				s.hostActive = ""
				if len(s.hostSessions) > 0 {
					s.hostActive = s.hostSessions[len(s.hostSessions)-1]
				}
			}
			break
		}
	}
	s.pruneDrawerTabs()
	if len(s.drawerTabs) == 0 {
		s.drawerOpen = false
	}
}

// bottomDrawer draws the collapsible multi-tab terminal panel at the foot of
// the stage card.
func (s *desktop) bottomDrawer(c *ui.Context, p palette) {
	if !s.drawerOpen {
		return
	}
	s.pruneDrawerTabs()
	h := s.drawerHeight
	if h < drawerMinHeight || h > drawerMaxHeight {
		h = 220
	}
	ui.Column(c.Key("bottom-drawer")).FillWidth().Height(h).Shrink(0).Background(s.termBackground()).Children(func() {
		// Top resize grip.
		grip := ui.Box(c.Key("drawer-grip")).FillWidth().Height(4).Shrink(0).Cursor(ui.CursorResizeNS).
			BorderWidth(1, 0, 0, 0).BorderColor(p.lineStrong)
		if grip.Hovered() || grip.Pressed() {
			grip.BorderColor(p.accent)
		}
		if _, dy, held := grip.Dragged(); held && dy != 0 {
			s.drawerHeight = min(drawerMaxHeight, max(drawerMinHeight, h-dy))
		}

		// Tab bar.
		ui.Row(c.Key("drawer-bar")).FillWidth().Height(32).Shrink(0).Padding(0, 10).Gap(4).
			AlignItems(ui.Center).Background(p.subPanel).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			for _, key := range s.drawerTabs {
				t := s.terminals[key]
				if t == nil {
					continue
				}
				on := key == s.drawerActive
				tab := ui.Row(c.Key("dtab-"+key)).Height(24).Padding(0, 4, 0, 8).Gap(6).Radius(6).
					AlignItems(ui.Center).Shrink(0)
				if on {
					tab.Background(p.card).Border(1, p.line)
				}
				tab.Children(func() {
					pick := clickable(c.Key("pick")).Label(t.label).Gap(5).AlignItems(ui.Center)
					iconName := "terminal"
					if t.container != "" {
						iconName = "box"
					}
					ink := p.muted
					if on || pick.Hovered() {
						ink = p.text
					}
					pick.Children(func() {
						ui.Icon(c, icons[iconName]).Size(12, 12).TextColor(ink)
						ui.Text(c, t.label).Font(mono).FontSize(11.5).FontWeight(500).TextColor(ink).SingleLine()
					})
					if pick.Clicked() {
						s.drawerActive = key
					}
					xBtn := clickable(c.Key("close")).Label(tr("关闭会话", "Close session")).Size(18, 18).Radius(4).Center()
					if xBtn.Hovered() {
						xBtn.Background(p.raised)
					}
					xBtn.Children(func() { ui.Icon(c, icons["x"]).Size(11, 11).TextColor(p.muted) })
					if xBtn.Clicked() {
						s.closeDrawerTab(key)
					}
				})
			}
			if iconButton(c.Key("drawer-new"), p, "plus", tr("新建终端", "New terminal"), false).Clicked() {
				s.openNewDrawerShell()
			}
			ui.Box(c).Grow(1)
			splitBtn := iconButton(c.Key("drawer-split"), p, "split", tr("分屏", "Split pane"), false)
			if s.drawerSplit {
				splitBtn.Background(p.accent.Alpha(0.14))
			}
			if splitBtn.Clicked() {
				s.drawerSplit = !s.drawerSplit
				if s.drawerSplit && len(s.drawerTabs) < 2 {
					s.openNewDrawerShell()
				}
			}
			if iconButton(c.Key("drawer-close"), p, "x", tr("关闭", "Close"), false).Clicked() {
				s.drawerOpen = false
			}
		})

		// Active terminal pane (and optional split pane).
		renderPane := func(id, key string) {
			ui.Column(c.Key(id)).Grow(1).Width(0).MinWidth(0).FillHeight().Children(func() {
				sess := s.terminals[key]
				if sess == nil {
					note(c, p, tr("正在启动 shell…", "Starting shell…"))
					return
				}
				term, _, problem, _ := sess.snapshot()
				if problem != "" {
					remark(c, p, problem)
					return
				}
				if term == nil {
					note(c, p, tr("正在启动 shell…", "Starting shell…"))
					return
				}
				terminal.View(c.Key("term-"+key), term).Fill().Label(tr("终端", "Terminal") + " " + sess.label)
			})
		}

		ui.Row(c.Key("drawer-body")).FillWidth().Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			if s.drawerActive != "" {
				renderPane("primary", s.drawerActive)
			}
			if s.drawerSplit && len(s.drawerTabs) >= 2 {
				second := ""
				for _, k := range s.drawerTabs {
					if k != s.drawerActive {
						second = k
						break
					}
				}
				if second != "" {
					ui.Box(c).Width(1).FillHeight().Shrink(0).Background(p.lineStrong)
					renderPane("secondary", second)
				}
			}
		})
	})
}
