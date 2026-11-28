package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCommandPaletteNavigatesAndRunsActions(t *testing.T) {
	_, s := newFakeEngine(t)
	tt := ui.NewTester(s.view, 1180, 760)
	tt.Key(ui.Cmd, ui.KeyP)
	if !s.paletteOpen {
		t.Fatal("Cmd+P did not open command palette")
	}
	tt.Type("shop-api")
	if !tt.HasText("shop-api-1") {
		t.Fatalf("palette did not match container: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if s.paletteOpen {
		t.Fatal("Enter did not close command palette")
	}
	if s.page != containersPage || s.selected[containersPage] != "c-api" {
		t.Fatalf("palette selection got page=%q selected=%q", s.page, s.selected[containersPage])
	}
	// Clicking the title strip theme button switches light/dark.
	wasDark := s.dark
	target := "Light"
	if !wasDark {
		target = "Dark"
	}
	click(t, tt, target)
	if s.dark == wasDark {
		t.Fatalf("quick theme toggle did not switch appearance (dark=%v)", s.dark)
	}
}

func TestBottomDrawerTogglesAndSplits(t *testing.T) {
	_, s := newFakeEngine(t)
	tt := ui.NewTester(s.view, 1180, 760)
	if s.drawerOpen {
		t.Fatal("bottom drawer should start closed")
	}
	tt.Key(ui.Ctrl, ui.KeyBackquote)
	if !s.drawerOpen {
		t.Fatal("Ctrl+` did not open bottom terminal drawer")
	}
	if len(s.drawerTabs) == 0 {
		t.Fatal("opening drawer did not create a host session tab")
	}
	click(t, tt, "Split pane")
	if !s.drawerSplit || len(s.drawerTabs) < 2 {
		t.Fatalf("split pane failed: split=%v tabs=%d", s.drawerSplit, len(s.drawerTabs))
	}
	tt.Key(ui.Ctrl, ui.KeyBackquote)
	if s.drawerOpen {
		t.Fatal("Ctrl+` did not close bottom terminal drawer")
	}
	s.closeInteractive()
}

func TestComposeTopologyTabJumpsToService(t *testing.T) {
	_, s := newFakeEngine(t)
	tt := ui.NewTester(s.view, 1180, 760)
	s.selectRow(projectKey("shop"))
	tt.Frame()
	click(t, tt, "Topology")
	if !tt.HasText("shop/api:dev") {
		t.Fatalf("topology tab missing service image: %q", tt.Texts())
	}
	click(t, tt, "Open shop-api-1")
	if s.selected[containersPage] != "c-api" {
		t.Fatalf("clicking topology node selected %q, want c-api", s.selected[containersPage])
	}
}

func TestContainersGroupingToggleAndSettingsCards(t *testing.T) {
	_, s := newFakeEngine(t)
	s.prefs.Theme = "light"
	s.prefs.Lang = "zh-Hans"
	tt := ui.NewTester(s.view, 1280, 780)
	tt.Frame()
	if s.containersFlat {
		t.Fatal("containers should default to Compose grouped mode")
	}
	if !tt.HasText("按 Compose 分组") || !tt.HasText("平铺") {
		t.Fatalf("grouping toggle missing: %q", tt.Texts())
	}
	click(t, tt, "平铺")
	if !s.containersFlat {
		t.Fatal("clicking Flat did not switch to flat container list")
	}
	click(t, tt, "按 Compose 分组")
	if s.containersFlat {
		t.Fatal("clicking Group by Compose did not restore grouped list")
	}
	s.selectRow("c-api")
	s.tab[containersPage] = 4
	tt.Frame()
	if !tt.HasText("本地域名 (dev.fabo.domain)") || !tt.HasText("环境变量") || !tt.HasText("端口映射") {
		t.Fatalf("container settings cards missing: %q", tt.Texts())
	}
	if dir := os.Getenv("FABO_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "containers-settings-light.png"))
		if err != nil {
			t.Fatalf("create screenshot: %v", err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatalf("encode screenshot: %v", err)
		}
	}
}

func TestOverviewDiskStaleWhileRevalidate(t *testing.T) {
	_, s := newFakeEngine(t)
	s.navigate(overviewPage)
	tt := ui.NewTester(s.view, 1180, 760)
	tt.Frame()
	if s.disk == nil {
		t.Fatal("overview did not populate disk usage")
	}
	// Switching away and back must keep the previous disk reading visible
	// while a background refresh runs.
	s.navigate(containersPage)
	s.diskLoading = true
	s.navigate(overviewPage)
	tt.Frame()
	if s.disk == nil {
		t.Fatal("navigating back to overview cleared cached disk usage")
	}
	if !tt.HasText("Updating…") {
		t.Fatalf("missing background updating indicator while diskLoading=true: %q", tt.Texts())
	}
}

func TestImagesTableNeverOverlapsActionsWhenNarrowWithSavedWidths(t *testing.T) {
	_, s := newFakeEngine(t)
	s.prefs.Theme = "light"
	s.prefs.Lang = "zh-Hans"
	// Simulate wide-window dragged column widths saved in desktop.json.
	s.prefs.Tables = map[string]tableLayout{
		imagesPage: {Widths: map[int]float32{0: 460, 2: 140, 3: 200}, Sort: 3},
	}
	s.navigate(imagesPage)
	s.selectRow("img-api")
	for _, w := range []int{820, 920, 1020, 1120} {
		s.lists = map[string]*ui.ListState{}
		tt := ui.NewTester(s.view, w, 720)
		tt.Frame()
		runBtn, ok := tt.Find("运行 shop/api:dev")
		if !ok {
			t.Fatalf("width %v: missing Run action button", w)
		}
		if size, found := tt.Find("412 MB"); found && size.X+size.W > runBtn.X {
			t.Fatalf("width %v: size cell %v overlaps Run button %v", w, size, runBtn)
		}
		if scan, found := tt.Find("1 高 · 1 中"); found && scan.X+scan.W > runBtn.X {
			t.Fatalf("width %v: security pill %v overlaps Run button %v", w, scan, runBtn)
		}
		if w == 920 {
			if dir := os.Getenv("FABO_SHOTS"); dir != "" {
				f, err := os.Create(filepath.Join(dir, "images-narrow-light.png"))
				if err != nil {
					t.Fatalf("create screenshot: %v", err)
				}
				_ = png.Encode(f, tt.Image())
				_ = f.Close()
			}
		}
	}
}
