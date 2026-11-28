package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// palette is the window's color set; one exists per appearance. bg is the
// shell around the pages, panel the stage card a page sits on, card an
// elevated card on the page, subPanel the quiet detail dock surface, soft the
// fill of fields and segmented tracks, sub the text one step quieter than text.
type palette struct {
	bg, panel, card, subPanel, raised, line, lineStrong, hover, soft, text, sub, muted ui.Color
	link, ok, err, warn, accent, onAccent                                              ui.Color
}

// accentChoice is one accent Settings offers, as a tone for the dark
// palette and one for the light. Both carry white text. The first is the
// default, an indigo blue.
type accentChoice struct{ id, zh, en, dark, light string }

var accents = []accentChoice{
	{"blue", "蓝色", "Blue", "#4F7CFF", "#3B5BDB"},
	{"purple", "紫色", "Purple", "#8C6EF5", "#6B4FD8"},
	{"teal", "青色", "Teal", "#14B8A6", "#0B7F74"},
	{"pink", "粉色", "Pink", "#E0457F", "#C71F6C"},
	{"green", "绿色", "Green", "#28A05A", "#1B7F45"},
}

// accentColor is the chosen accent's tone for an appearance; an unknown
// name falls back to the first choice.
func accentColor(id string, dark bool) ui.Color {
	choice := accents[0]
	for _, a := range accents {
		if a.id == id {
			choice = a
		}
	}
	if dark {
		return ui.Hex(choice.dark)
	}
	return ui.Hex(choice.light)
}

// colors returns the dark or light palette with the chosen accent (Direction A:
// Precision Bench). Every text color keeps at least 4.5:1 against both the
// stage card and the shell.
func colors(dark bool, accent string) palette {
	if dark {
		return palette{
			bg: ui.Hex("#0C0E13"), panel: ui.Hex("#13161D"), card: ui.Hex("#171B23"), subPanel: ui.Hex("#12151C"),
			raised: ui.Hex("#202530"), line: ui.Hex("#232834"), lineStrong: ui.Hex("#303747"),
			hover: ui.Hex("#1C212B"), soft: ui.Hex("#1B2029"), text: ui.Hex("#EDF0F5"), sub: ui.Hex("#A9B2C1"), muted: ui.Hex("#7E8797"),
			link: ui.Hex("#648DFF"), ok: ui.Hex("#3DD68C"), err: ui.Hex("#F87171"), warn: ui.Hex("#F0B429"),
			accent: accentColor(accent, true), onAccent: ui.Hex("#FFFFFF"),
		}
	}
	return palette{
		bg: ui.Hex("#EFF1F5"), panel: ui.Hex("#FFFFFF"), card: ui.Hex("#FFFFFF"), subPanel: ui.Hex("#F8F9FB"),
		raised: ui.Hex("#E6E9F0"), line: ui.Hex("#E2E6ED"), lineStrong: ui.Hex("#CFD6E1"),
		hover: ui.Hex("#F5F7FA"), soft: ui.Hex("#F2F4F8"), text: ui.Hex("#11141A"), sub: ui.Hex("#475061"), muted: ui.Hex("#687283"),
		link: ui.Hex("#3B5BDB"), ok: ui.Hex("#15803D"), err: ui.Hex("#C92A2A"), warn: ui.Hex("#B45309"),
		accent: accentColor(accent, false), onAccent: ui.Hex("#FFFFFF"),
	}
}

// prefs are the window's own settings, kept beside the engine's state.
type prefs struct {
	Theme        string  `json:"theme"`   // system, light, dark
	Lang         string  `json:"lang"`    // system or a supported BCP 47 tag; legacy zh is accepted
	Density      string  `json:"density"` // compact, cozy
	Accent       string  `json:"accent"`  // one of accents
	Font         string  `json:"font"`    // interface font family; empty for the system's
	Mono         string  `json:"mono"`    // monospace family; empty for the system's
	Scale        float32 `json:"scale"`   // text size of the whole window, 1 for 100%
	LogSize      float32 `json:"log_size"`
	NavCollapsed bool    `json:"nav_collapsed"`
	DockWidth    float32 `json:"dock_width"`
	// TermBg is the terminals' background, one of termBackgrounds; empty
	// is black.
	TermBg string `json:"term_bg"`
	// ImportSeen is, per source engine, how many importable items the
	// import strip showed when it was closed; it stays closed until the
	// source has more.
	ImportSeen map[string]int `json:"import_seen,omitempty"`
	// CtxSnooze quiets the switch-docker strip until this Unix time;
	// CtxBack is the context Switch back returns to.
	CtxSnooze int64  `json:"ctx_snooze,omitempty"`
	CtxBack   string `json:"ctx_back,omitempty"`
	// Tables keeps, per page, the column widths and sort of its table.
	Tables map[string]tableLayout `json:"tables,omitempty"`
}

// prefsPath places the file in the installation's state directory, which is
// two levels above the socket the launcher passes, so that each flavor keeps
// its own. Without a socket it falls back to the user's config directory.
func prefsPath() string {
	if socket := os.Getenv("FABO_SOCKET"); socket != "" {
		return filepath.Join(filepath.Dir(filepath.Dir(socket)), "desktop.json")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "fabo", "desktop.json")
}

// defaultPrefs are the settings of a first launch.
func defaultPrefs() prefs {
	return prefs{Theme: "system", Lang: "system", Density: "compact", Accent: "blue", Scale: 1, LogSize: 11, DockWidth: 400}
}

// loadPrefs reads the saved settings, filling anything missing with defaults.
func loadPrefs(path string) prefs {
	p := defaultPrefs()
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	if p.DockWidth < dockMinWidth || p.DockWidth > dockMaxWidth {
		p.DockWidth = 400
	}
	if p.Scale < 0.5 || p.Scale > 2 {
		p.Scale = 1
	}
	if p.LogSize < 9 || p.LogSize > 24 {
		p.LogSize = 11
	}
	return p
}

// save writes the settings; a failure only costs the next launch its memory.
func (p prefs) save(path string) {
	if path == "" {
		return
	}
	if data, err := json.MarshalIndent(p, "", "  "); err == nil {
		_ = os.WriteFile(path, data, 0o600)
	}
}

// lineIcon wraps a path in the stroke settings every icon shares.
func lineIcon(shape string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + shape + `</svg>`))
}

//go:embed fabo-mark.png
var markPNG []byte

var markIcon = func() *ui.Bitmap {
	icon, err := ui.DecodeBitmap(markPNG)
	if err != nil {
		panic(err)
	}
	return icon
}()

// icons are the line icons of the design, on a 24 unit grid.
var icons = map[string]*ui.SVG{
	"minus":    lineIcon(`<path d="M6 12h12"/>`),
	"bolt":     lineIcon(`<path d="M13 3L5 13h6l-1 8 8-10h-6l1-8z"/>`),
	"alert":    lineIcon(`<path d="M12 4l9 16H3L12 4zM12 10v4M12 17h.01"/>`),
	"clock":    lineIcon(`<circle cx="12" cy="12" r="8"/><path d="M12 8v4l3 2"/>`),
	"grid":     lineIcon(`<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>`),
	"box":      lineIcon(`<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3zM4 7.5l8 4.5 8-4.5M12 12v9"/>`),
	"layers":   lineIcon(`<path d="M12 4l9 5-9 5-9-5 9-5zM3 14l9 5 9-5"/>`),
	"cylinder": lineIcon(`<path d="M5 6c0-1.7 3.1-3 7-3s7 1.3 7 3v12c0 1.7-3.1 3-7 3s-7-1.3-7-3V6zM5 6c0 1.7 3.1 3 7 3s7-1.3 7-3M5 12c0 1.7 3.1 3 7 3s7-1.3 7-3"/>`),
	"network":  lineIcon(`<rect x="9" y="3" width="6" height="5" rx="1"/><rect x="3" y="16" width="6" height="5" rx="1"/><rect x="15" y="16" width="6" height="5" rx="1"/><path d="M12 8v4M6 16v-4h12v4"/>`),
	"hammer":   lineIcon(`<path d="M13.5 4.5l6 6-2.5 2.5-6-6zM12.5 9L4 17.5 6.5 20 15 11.5"/>`),
	"sliders":  lineIcon(`<path d="M4 7h9M19 7h1M4 17h1M11 17h9"/><circle cx="16" cy="7" r="2.5"/><circle cx="8" cy="17" r="2.5"/>`),
	"helm":     lineIcon(`<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="2.5"/><path d="M12 4v5.5M12 14.5V20M4 12h5.5M14.5 12H20M6.3 6.3l3.9 3.9M13.8 13.8l3.9 3.9M17.7 6.3l-3.9 3.9M10.2 13.8l-3.9 3.9"/>`),
	"usb":      lineIcon(`<path d="M12 3v14M9 6l3-3 3 3M8 9v3l4 3M16 8v3l-4 3"/><circle cx="12" cy="19" r="2"/>`),
	"play":     lineIcon(`<path d="M8 5.5l10 6.5-10 6.5z"/>`),
	"stop":     lineIcon(`<rect x="7" y="7" width="10" height="10" rx="1.5"/>`),
	"restart":  lineIcon(`<path d="M19 12a7 7 0 11-2.6-5.4M19 4v4.5h-4.5"/>`),
	"refresh":  lineIcon(`<path d="M20 11a8 8 0 00-14.3-4.9L4 8M4 4v4h4M4 13a8 8 0 0014.3 4.9L20 16M20 20v-4h-4"/>`),
	"trash":    lineIcon(`<path d="M5 7h14M9 7V4h6v3M7 7l1 13h8l1-13"/>`),
	"more":     lineIcon(`<path d="M6 12h.01M12 12h.01M18 12h.01" stroke-width="3"/>`),
	"search":   lineIcon(`<circle cx="11" cy="11" r="6"/><path d="M20 20l-4.5-4.5"/>`),
	"terminal": lineIcon(`<rect x="3" y="4.5" width="18" height="15" rx="2.5"/><path d="M7 9.5l3 2.5-3 2.5M12.5 15H17"/>`),
	"back":     lineIcon(`<path d="M15 6l-6 6 6 6"/>`),
	"chevron":  lineIcon(`<path d="M9 6l6 6-6 6"/>`),
	"down":     lineIcon(`<path d="M6 9l6 6 6-6"/>`),
	"plus":     lineIcon(`<path d="M12 5v14M5 12h14"/>`),
	"out":      lineIcon(`<path d="M10 5H5v14h14v-5M14 5h5v5M19 5l-8 8"/>`),
	"x":        lineIcon(`<path d="M6 6l12 12M18 6L6 18"/>`),
	"check":    lineIcon(`<path d="M5 12.5l4.5 4.5L19 7.5"/>`),
	"copy":     lineIcon(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V5a1 1 0 00-1-1H5a1 1 0 00-1 1v10a1 1 0 001 1h3"/>`),
	"folder":   lineIcon(`<path d="M3 7a1 1 0 011-1h5l2 2h8a1 1 0 011 1v9a1 1 0 01-1 1H4a1 1 0 01-1-1V7z"/>`),
	"file":     lineIcon(`<path d="M7 3h7l4 4v14H7zM14 3v4h4"/>`),
	"archive":  lineIcon(`<rect x="3.5" y="4" width="17" height="5" rx="1"/><path d="M5 9v10a1 1 0 001 1h12a1 1 0 001-1V9M10 13h4"/>`),
	"import":   lineIcon(`<path d="M12 3v11M8 10l4 4 4-4M4 14v5a1 1 0 001 1h14a1 1 0 001-1v-5"/>`),
	"download": lineIcon(`<path d="M12 4v11M8 11l4 4 4-4M5 20h14"/>`),
	"shield":   lineIcon(`<path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6l7-3z"/>`),
	// A scanned image's shields: tinted inside, with a check when clean and
	// an exclamation mark when something was found.
	"shield-check": lineIcon(`<path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6l7-3z" fill="currentColor" fill-opacity="0.2"/><path d="M8.8 12.2l2.2 2.2 4.2-4.4"/>`),
	"shield-alert": lineIcon(`<path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6l7-3z" fill="currentColor" fill-opacity="0.2"/><path d="M12 8.2v4.6M12 15.9h.01" stroke-width="2"/>`),
	// The panel's maximize and restore: two corners pointing out, or in.
	"expand":   lineIcon(`<path d="M14 5h5v5M10 19H5v-5"/>`),
	"collapse": lineIcon(`<path d="M15 4v5h5M9 20v-5H4"/>`),
	"stack":    lineIcon(`<path d="M4 7h16M4 12h16M4 17h16"/>`),
	"sidebar":  lineIcon(`<rect x="3.5" y="5" width="17" height="14" rx="2.5"/><path d="M9.5 5v14"/>`),
	"power":    lineIcon(`<path d="M12 3v9M7 6.5a7.5 7.5 0 1010 0"/>`),
	"up":       lineIcon(`<path d="M12 19V5M6 11l6-6 6 6"/>`),
	"palette":  lineIcon(`<path d="M12 3a9 9 0 100 18c1.4 0 2-1 2-2 0-1.6-1-1.8-1-3 0-1 .8-1.8 2-1.8h2.2A3.8 3.8 0 0021 10.4C21 6.3 17 3 12 3z"/><path d="M7.5 12h.01M9.5 8h.01M14 7h.01" stroke-width="2.6"/>`),
	"cpu":      lineIcon(`<rect x="6" y="6" width="12" height="12" rx="2"/><rect x="10" y="10" width="4" height="4" rx="0.5"/><path d="M9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3"/>`),
	"globe":    lineIcon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.6 2.6 3.8 5.6 3.8 9s-1.2 6.4-3.8 9c-2.6-2.6-3.8-5.6-3.8-9S9.4 5.600 12 3z"/>`),
	"link":     lineIcon(`<path d="M10 14a4.5 4.5 0 006.4 0l3-3a4.500 4.500 0 00-6.400-6.400l-1.200 1.200M14 10a4.500 4.500 0 00-6.400 0l-3 3a4.500 4.500 0 006.400 6.400l1.200-1.200"/>`),
	"hexagon":  lineIcon(`<path d="M12 3l7.8 4.5v9L12 21l-7.8-4.5v-9z"/>`),
	"plug":     lineIcon(`<path d="M9 8l-2.5 2.5a3.5 3.5 0 000 5l2 2a3.5 3.5 0 005 0L16 15M8 8l8 8M15 9l2.5-2.5a3.5 3.5 0 000-5M11 5.5L13 3.5M18.5 11l2-2M3 21l3.5-3.5M17.5 17.5L21 21"/>`),
	"wrench":   lineIcon(`<path d="M14.5 6.5a4 4 0 005 5l-8.8 8.8a2 2 0 01-2.8-2.8l8.8-8.8a4 4 0 01-2.2-2.2z"/><path d="M14.5 6.5a4 4 0 015-3l-2.5 2.5.5 2 2 .5 2.5-2.5a4 4 0 01-3 5"/>`),
	"settings": lineIcon(`<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 00.3 1.8l.1.1a2 2 0 11-2.8 2.8l-.1-.1a1.7 1.7 0 00-1.8-.3 1.7 1.7 0 00-1 1.5V21a2 2 0 11-4 0v-.1a1.7 1.7 0 00-1.1-1.5 1.7 1.7 0 00-1.8.3l-.1.1a2 2 0 11-2.8-2.8l.1-.1a1.7 1.7 0 00.3-1.8 1.7 1.7 0 00-1.5-1H3a2 2 0 110-4h.1a1.7 1.7 0 001.5-1.1 1.7 1.7 0 00-.3-1.8l-.1-.1a2 2 0 112.8-2.8l.1.1a1.7 1.7 0 001.8.3H9a1.7 1.7 0 001-1.5V3a2 2 0 114 0v.1a1.7 1.7 0 001 1.5 1.7 1.7 0 001.8-.3l.1-.1a2 2 0 112.8 2.8l-.1.1a1.7 1.7 0 00-.3 1.8V9a1.7 1.7 0 001.5 1H21a2 2 0 110 4h-.1a1.7 1.7 0 00-1.5 1z"/>`),
	"info":         lineIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5h.01"/>`),
	"pulse":        lineIcon(`<path d="M3 12h4l3-7 4 14 3-7h4"/>`),
	"monitor":      lineIcon(`<rect x="3" y="4.5" width="18" height="12" rx="2"/><path d="M8.5 20h7M12 16.5V20"/>`),
	"panel-bottom": lineIcon(`<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M3.5 14h17"/>`),
	"split":        lineIcon(`<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M12 4.5v15"/>`),
	"sun":          lineIcon(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>`),
	"moon":         lineIcon(`<path d="M20 14.5A8.5 8.5 0 119.5 4a6.5 6.5 0 0010.5 10.5z"/>`),
	"command":      lineIcon(`<path d="M18 3a3 3 0 00-3 3v12a3 3 0 003 3 3 3 0 003-3 3 3 0 00-3-3H6a3 3 0 00-3 3 3 3 0 003 3 3 3 0 003-3V6a3 3 0 00-3-3 3 3 0 00-3 3 3 3 0 003 3h12a3 3 0 003-3 3 3 0 00-3-3z"/>`),
	"arrow-right":  lineIcon(`<path d="M5 12h14M13 6l6 6-6 6"/>`),
}

// mono is the monospace family of tables, IDs and logs. The view sets it
// from the preferences before building.
var mono = "monospace"

// clickable is the base of everything the pointer can act on: a button that
// shows the pointing hand over it.
func clickable(c *ui.Context) ui.Element {
	return ui.ButtonBase(c).Cursor(ui.CursorPointer)
}

// pointerFor is the cursor of a button that may be disabled: the hand only
// while a click would do something.
func pointerFor(disabled bool) ui.Cursor {
	if disabled {
		return ui.CursorDefault
	}
	return ui.CursorPointer
}

// iconButton is a small square button showing only an icon. Its label names
// it for assistive technology and for tests.
func iconButton(c *ui.Context, p palette, icon, label string, disabled bool) ui.Element {
	return toneIconButton(c, p, icon, label, disabled, ui.Color{})
}

// toneIconButton is an iconButton drawn in tone, as red for a destructive
// action or green for a done one; a zero tone is the plain muted icon.
func toneIconButton(c *ui.Context, p palette, icon, label string, disabled bool, tone ui.Color) ui.Element {
	b := ui.ButtonBase(c).Label(label).Tooltip(label).Size(28, 28).Shrink(0).Center().Radius(7).Disabled(disabled).Cursor(pointerFor(disabled))
	plain := tone == (ui.Color{})
	ink := p.muted
	if !plain {
		ink = tone
	}
	switch {
	case disabled:
		ink = ink.Alpha(0.35)
	case b.Hovered() && plain:
		b.Background(p.raised)
		ink = p.text
	case b.Hovered():
		b.Background(tone.Alpha(0.12))
	}
	b.Children(func() { ui.Icon(c, icons[icon]).Size(15, 15).TextColor(ink) })
	return b
}

// menuEntry is one row of a moreMenu: a choice, or a separator when label
// is empty.
type menuEntry struct {
	label            string
	disabled, danger bool
	run              func()
}

// moreMenuState is whether a moreMenu shows and where the pointer has been
// since it opened.
type moreMenuState struct {
	open bool
	// armed: the pointer has been on the button or the menu since it opened.
	// A menu the keyboard opened with the pointer elsewhere never closes by
	// itself, as the pointer never left it.
	armed bool
	// leftAt is when the pointer left the button and the menu, zero while on
	// either.
	leftAt time.Time
}

// moreMenuGrace is how long the pointer may be off the button and the menu
// before it closes: long enough to cross the gap between them, or to
// overshoot an edge, without losing the menu.
const moreMenuGrace = 300 * time.Millisecond

// moreMenu is the "more actions" button of a row. label names the button
// and keys its menu's state, so it must be unique among the rows shown.
func (s *desktop) moreMenu(c *ui.Context, p palette, label string, entries []menuEntry) {
	s.menuButton(c, p, label, "more", p.muted, label, entries)
}

// menuButton is an icon button with a menu that also closes once the pointer
// has left both the button and the menu for a moment, besides Escape, Tab
// and a press elsewhere. id keys the menu's state and must be unique among
// the buttons shown; tint is the icon's color at rest, so a button can show
// a state.
func (s *desktop) menuButton(c *ui.Context, p palette, id, icon string, tint ui.Color, label string, entries []menuEntry) {
	st := s.menus[id]
	if st == nil {
		st = &moreMenuState{}
		s.menus[id] = st
	}
	m := ui.MenuBase(c, &st.open)
	b := m.Trigger.Label(label).Tooltip(label).Size(28, 28).Shrink(0).Center().Radius(7).Cursor(ui.CursorPointer)
	ink := tint
	// A tinted button is filled with its color under a white icon, and
	// stays so under the pointer: it goes on saying its state. A plain
	// one darkens.
	switch {
	case tint != p.muted:
		fill := tint
		if b.Hovered() || st.open {
			fill = tint.Mix(p.text, 0.12)
		}
		b.Background(fill)
		ink = p.onAccent
	case b.Hovered() || st.open:
		b.Background(p.raised)
		ink = p.text
	}
	b.Children(func() { ui.Icon(c, icons[icon]).Size(15, 15).TextColor(ink) })

	// Close before building the menu once the pointer has stayed away long
	// enough; whether it is away is known only after the menu is built.
	if !st.open || !st.leftAt.IsZero() && c.Now().Sub(st.leftAt) >= moreMenuGrace {
		*st = moreMenuState{}
	}

	panel := m.Popup(func(panel ui.Element) {
		panel.Padding(5).Radius(10).MinWidth(180).Background(p.panel).Border(1, p.line).Shadow(0, 6, 18, 0, ui.Hex("#000000").Alpha(0.14))
		for i, e := range entries {
			if e.label == "" {
				ui.Box(c.Key(i)).Height(1).FillWidth().Margin(5, 8).Background(p.line)
				continue
			}
			item := m.Item().Padding(6, 10).Radius(6).Disabled(e.disabled).Cursor(pointerFor(e.disabled))
			text := p.text
			switch {
			case e.disabled:
				text = p.muted.Alpha(0.5)
			case item.Highlighted():
				item.Background(p.accent)
				text = p.onAccent
			case e.danger:
				text = p.err
			}
			item.Children(func() { ui.Text(c, e.label).FontSize(13).TextColor(text) })
			if item.Clicked() && e.run != nil {
				e.run()
			}
		}
	})
	switch {
	case !st.open:
	case b.Hovered() || panel.Hovered():
		st.armed, st.leftAt = true, time.Time{}
	case !st.armed:
	case st.leftAt.IsZero():
		st.leftAt = c.Now()
		c.After(moreMenuGrace)
	default:
		// A frame came in between; keep the one that closes the menu due.
		c.After(moreMenuGrace - c.Now().Sub(st.leftAt))
	}
}

const (
	plainButton = iota
	primaryButton
	ghostButton
	dangerButton
	// removeButton is a quiet button whose label and icon are red, for a
	// removal that still asks first.
	removeButton
)

// button is the text button of toolbars and dialogs, in one of four kinds.
// None carries a border: plain buttons sit on a soft fill, ghost buttons
// only fill under the pointer, and the primary one is the accent.
func button(c *ui.Context, p palette, label, icon string, kind int, disabled bool) bool {
	return labeledButton(c, p, label, label, icon, kind, disabled)
}

// labeledButton is button with a name for assistive technology and tests
// that says more than its short text.
func labeledButton(c *ui.Context, p palette, text, label, icon string, kind int, disabled bool) bool {
	return buttonElement(c, p, text, label, icon, kind, disabled).Clicked()
}

// buttonElement draws labeledButton and returns the button itself, for one
// that does more than report a click, as opening a menu.
func buttonElement(c *ui.Context, p palette, text, label, icon string, kind int, disabled bool) ui.Element {
	b := ui.ButtonBase(c).Label(label).Height(30).PaddingX(11).Gap(6).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Radius(7).Disabled(disabled).Cursor(pointerFor(disabled))
	bg, ink := p.card, p.text
	switch kind {
	case plainButton:
		b.Border(1, p.lineStrong)
	case primaryButton:
		bg, ink = p.accent, p.onAccent
		b.Shadow(0, 1, 2, 0, ui.RGBA(16, 24, 40, 0.14))
	case dangerButton:
		bg, ink = p.err, ui.Hex("#FFFFFF")
	case ghostButton:
		bg, ink = ui.Transparent, p.sub
	case removeButton:
		bg, ink = p.err.Alpha(0.11), p.err
	}
	if b.Hovered() && !disabled {
		switch kind {
		case plainButton:
			bg = p.hover
			b.Border(1, p.muted)
		case removeButton:
			bg, ink = p.err, ui.Hex("#FFFFFF")
		case ghostButton:
			bg, ink = p.raised, p.text
		default:
			bg = bg.Mix(p.text, 0.1)
		}
	}
	if disabled {
		// A disabled button keeps its shape but drops its color, so the
		// label stays readable on either appearance.
		bg, ink = p.soft, p.muted.Alpha(0.7)
		if kind == plainButton {
			b.Border(1, p.line)
		}
		if kind == ghostButton {
			bg = ui.Transparent
		}
	}
	b.Background(bg).Children(func() {
		if icon != "" {
			ui.Icon(c, icons[icon]).Size(14, 14).TextColor(ink)
		}
		ui.Text(c, text).FontSize(12.5).FontWeight(500).TextColor(ink)
	})
	return b
}

// filters is the segmented row of list filters: a soft track with a 1px
// hairline border whose chosen segment is a crisp raised chip.
func filters(c *ui.Context, p palette, label string, selected *int, labels []string, counts []int) bool {
	parts := ui.SegmentedBase(c, selected, len(labels))
	track := parts.Track.Label(label).Height(31).Shrink(0).Padding(2).Gap(2).AlignItems(ui.Stretch).
		Radius(8).Background(p.soft).Border(1, p.line)
	track.Children(func() {
		for i, text := range labels {
			seg := parts.Segment(i).PaddingX(10).Gap(5).Radius(6).Center().Cursor(ui.CursorPointer)
			ink := p.sub
			weight := 500
			if i == *selected {
				seg.Background(p.card).Shadow(0, 1, 2, 0, ui.RGBA(16, 24, 40, 0.08))
				ink, weight = p.text, 600
			} else if seg.Hovered() {
				ink = p.text
			}
			seg.Children(func() {
				ui.Text(c, text).FontSize(12).FontWeight(weight).TextColor(ink).SingleLine()
				if i < len(counts) {
					ui.Textf(c, "%d", counts[i]).Font(mono).FontSize(11).FontFeatures("tnum").TextColor(p.muted)
				}
			})
		}
	})
	return track.Changed()
}

// badgePill draws a compact rounded status or count pill that truncates
// cleanly if placed inside a narrow table cell.
func badgePill(c *ui.Context, text string, fg, bg ui.Color) {
	ui.Row(c).Height(20).PaddingX(7).Radius(10).Background(bg).AlignItems(ui.Center).MinWidth(0).Shrink(1).Clip().Children(func() {
		ui.Text(c, text).Font(mono).FontSize(11).FontWeight(600).FontFeatures("tnum").TextColor(fg).SingleLine().MinWidth(0)
	})
}

// openLink is a link that opens url: its text in the link color with an
// optional icon before it, underlined under the pointer. It reports a
// click; the text is shown as given, the label names the url. It hugs its
// text at the start of its place: a button would stretch across a column
// and center what it holds.
func openLink(c *ui.Context, p palette, icon, text, url string) bool {
	b := clickable(c).Label(fmt.Sprintf(tr("打开 %s", "Open %s"), url)).Tooltip(url).Gap(4).AlignItems(ui.Center).
		Justify(ui.Start).AlignSelf(ui.Start).MinWidth(0).Shrink(1)
	hover := b.Hovered()
	b.Children(func() {
		if icon != "" {
			ui.Icon(c, icons[icon]).Size(11, 11).Shrink(0).TextColor(p.link)
		}
		t := label(c, text, p.link)
		if hover {
			t.Underline()
		}
	})
	return b.Clicked()
}

// checkbox is a square box for picking rows: empty (state 0), partly
// filled for a group with some of its rows picked (1), or checked (2).
func checkbox(c *ui.Context, p palette, label string, state int) bool {
	b := clickable(c).Label(label).Size(18, 18).Shrink(0).Radius(5).Center()
	if state == 0 {
		line := p.muted.Alpha(0.5)
		if b.Hovered() {
			line = p.accent
		}
		b.Background(p.panel).Border(1.5, line)
	} else {
		b.Background(p.accent)
	}
	b.Children(func() {
		switch state {
		case 1:
			ui.Box(c).Size(8, 2).Radius(1).Background(p.onAccent)
		case 2:
			ui.Icon(c, icons["check"]).Size(13, 13).TextColor(p.onAccent)
		}
	})
	return b.Clicked()
}

// brandSVGs keeps each brand logo parsed once; only the view reads it.
var brandSVGs = map[string]*ui.SVG{}

// imageBrand finds the brand logo of an image such as bitnami/redis:7, as
// Fabo does: by the whole repository path, then by its last component.
func imageBrand(image string) (ui.Color, *ui.SVG, bool) {
	name, _, _ := strings.Cut(image, "@")
	repo := name
	if i := strings.LastIndex(name, ":"); i >= 0 && !strings.Contains(name[i:], "/") {
		repo = name[:i]
	}
	last := repo[strings.LastIndex(repo, "/")+1:]
	for _, key := range []string{repo, last} {
		slug, ok := imageBrands[key]
		if !ok {
			continue
		}
		logo, ok := brandLogos[slug]
		if !ok {
			return ui.Color{}, nil, false
		}
		svg := brandSVGs[slug]
		if svg == nil {
			svg = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="currentColor"><path d="` + logo[1] + `"/></svg>`))
			brandSVGs[slug] = svg
		}
		return ui.Hex("#" + logo[0]), svg, true
	}
	return ui.Color{}, nil, false
}

// imageTile is the square at the head of a row: the image's brand logo on
// a faint wash of its color, or the line icon given as fallback. A dark
// brand color is lifted toward the text so it stays visible in dark mode.
func imageTile(c *ui.Context, p palette, image, fallback string) {
	tile := ui.Box(c).Size(32, 32).Shrink(0).Radius(9).Center()
	brand, logo, ok := imageBrand(image)
	if !ok {
		tile.Background(p.panel).Border(1, p.line).Children(func() {
			ui.Icon(c, icons[fallback]).Size(17, 17).TextColor(p.muted)
		})
		return
	}
	ink := brand
	if lum := (0.2126*float32(brand.R) + 0.7152*float32(brand.G) + 0.0722*float32(brand.B)) / 255; lum < 0.22 {
		ink = brand.Mix(p.text, 0.55)
	}
	tile.Background(p.soft.Mix(brand, 0.14)).Children(func() {
		ui.Icon(c, logo).Size(17, 17).TextColor(ink)
	})
}

// dot is the status bullet: a solid circle with a soft halo while something
// runs or failed, a plain grey one when it is stopped.
func dot(c *ui.Context, p palette, kind string) {
	d := ui.Box(c).Size(8, 8).Shrink(0).Radius(4)
	switch kind {
	case "running":
		d.Background(p.ok).Shadow(0, 0, 0, 3, p.ok.Alpha(0.16))
	case "failed":
		d.Background(p.err).Shadow(0, 0, 0, 3, p.err.Alpha(0.16))
	case "busy":
		d.Background(p.warn).Shadow(0, 0, 0, 3, p.warn.Alpha(0.16))
	default:
		d.Background(p.muted.Alpha(0.55))
	}
}

// stateColor is the text color matching a dot.
func stateColor(p palette, kind string) ui.Color {
	switch kind {
	case "running":
		return p.ok
	case "failed":
		return p.err
	case "busy":
		return p.warn
	}
	return p.muted
}

// spark draws a short CPU history as bars scaled to their own peak, with a
// floor so that an idle container stays flat rather than looking busy.
func spark(c *ui.Context, p palette, values []float32, width float32) {
	box := ui.Box(c).Size(width, 14).Shrink(0)
	if len(values) == 0 {
		return
	}
	box.Draw(func(pt *ui.Painter, r ui.Rect) {
		peak := float32(4)
		for _, v := range values {
			peak = max(peak, v)
		}
		n := int(r.W / 4.5)
		shown := values[max(0, len(values)-n):]
		for i, v := range shown {
			h := max(2, v/peak*r.H)
			pt.Fill(ui.Rect{X: r.X + float32(i)*4.5, Y: r.Y + r.H - h, W: 3, H: h}, p.accent, 1)
		}
	})
}

// meter is a thin horizontal bar filled to a fraction between 0 and 1.
func meter(c *ui.Context, p palette, fraction float64, height float32, ink ui.Color) {
	fraction = min(1, max(0, fraction))
	ui.Box(c).FillWidth().Height(height).Shrink(0).Radius(height / 2).Background(p.raised).Clip().Children(func() {
		ui.Box(c).WidthPercent(float32(fraction * 100)).FillHeight().Radius(height / 2).Background(ink)
	})
}

// cell is one table cell: fixed in width, or sharing the row's spare room
// when width is 0. Text in it stays on one line.
func cell(c *ui.Context, width float32, grow float32) ui.Element {
	e := ui.Row(c).AlignItems(ui.Center).MinWidth(0).Clip()
	if width > 0 {
		return e.Width(width).Shrink(0)
	}
	return e.Width(0).Grow(grow)
}

// label writes table text in the monospace face at the table's size.
func label(c *ui.Context, text string, ink ui.Color) ui.Element {
	return ui.Text(c, text).Font(mono).FontSize(11.5).TextColor(ink).SingleLine().MinWidth(0)
}

// number writes a right-aligned figure filling its cell.
func number(c *ui.Context, text string, ink ui.Color) {
	ui.Text(c, text).Font(mono).FontSize(11.5).FontFeatures("tnum").TextColor(ink).SingleLine().FillWidth().TextAlign(ui.End)
}

// empty is the centered state of a list with nothing to show.
func empty(c *ui.Context, p palette, icon, title, action string) bool {
	clicked := false
	ui.Column(c).Fill().Grow(1).MinHeight(120).Center().Gap(12).Children(func() {
		ui.Box(c).Size(52, 52).Radius(14).Background(p.soft).Center().Children(func() {
			ui.Icon(c, icons[icon]).Size(24, 24).TextColor(p.muted)
		})
		ui.Text(c, title).FontSize(13.5).FontWeight(500).TextColor(p.text)
		if action != "" {
			clicked = button(c.Key("empty-action"), p, action, "", plainButton, false)
		}
	})
	return clicked
}

// displaySize formats a byte count with binary units, as docker does.
func displaySize(size int64) string {
	if size < 0 {
		return "—"
	}
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	for _, unit := range []string{"KB", "MB", "GB", "TB"} {
		value /= 1024
		if value < 1024 {
			if value >= 100 || unit == "KB" {
				return fmt.Sprintf("%.0f %s", value, unit)
			}
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%.0f PB", value/1024)
}

// ago words a span of seconds as its largest unit.
func ago(seconds int64) string {
	switch {
	case seconds < 60:
		return tr("不到 1 分钟", "under a minute")
	case seconds < 3600:
		return fmt.Sprintf(tr("%d 分钟", "%d min"), seconds/60)
	case seconds < 86400:
		return fmt.Sprintf(tr("%d 小时", "%d h"), seconds/3600)
	}
	return fmt.Sprintf(tr("%d 天", "%d d"), seconds/86400)
}

// since words how long ago a moment was, for created and finished columns.
func since(now, at int64) string {
	if at <= 0 {
		return "—"
	}
	if now-at < 60 {
		return tr("刚刚", "just now")
	}
	return ago(now-at) + tr("前", " ago")
}
