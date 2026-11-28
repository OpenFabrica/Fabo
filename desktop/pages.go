package main

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// onMain applies a change from a worker. Without a window, as in tests, the
// worker is already on the caller's thread.
func (s *desktop) onMain(fn func()) {
	if s.window == nil {
		fn()
		return
	}
	s.window.Update(fn)
}

// imageOptional are the columns left out beside a detail panel: ID, the
// number of containers and the creation time. A tight table also leaves out
// the security summary, which the panel's Security tab shows.
var (
	imageOptional = []int{1, 4, 5}
	imageTight    = []int{1, 3, 4, 5}
)

// imageColumns are shared by the header and the rows of the images table.
func imageColumns() []column {
	return []column{
		{tr("仓库 : 标签", "Repository : tag"), 0, 1.4, false}, {"ID", 112, 0, false}, {tr("大小", "Size"), 78, 0, true},
		{tr("安全", "Security"), 150, 0, false}, {tr("容器", "Containers"), 70, 0, false}, {tr("创建", "Created"), 78, 0, false},
	}
}

// scanStep is the step a running scan has reached, as the engine streams it.
// Only downloading the scanner has a measurable fraction: updating the
// vulnerability database and scanning the image run Grype without progress,
// so their fraction stays 0 and must not be shown as a percentage.
type scanStep struct {
	phase string
	pct   float64
}

// measured reports whether the step's fraction means anything.
func (st scanStep) measured() bool { return st.phase == "scanner" }

// words names the step, with its percentage when there is one.
func (st scanStep) words() string {
	switch st.phase {
	case "scanner":
		return fmt.Sprintf(tr("下载扫描器 %.0f%%", "Downloading scanner %.0f%%"), st.pct*100)
	case "database":
		return tr("更新漏洞库", "Updating database")
	case "scanning":
		return tr("扫描中", "Scanning")
	}
	return tr("准备扫描", "Preparing")
}

// scanWords summarises what is known about an image's scan for the table.
func (s *desktop) scanWords(p palette, img image) (string, ui.Color) {
	if step, busy := s.scanning[img.ID]; busy {
		return step.words(), p.warn
	}
	result, known := s.scans[img.ID]
	switch {
	case !known:
		return "—", p.muted
	case result == nil:
		return tr("未扫描", "Not scanned"), p.muted
	}
	n := result.counts()
	var parts []string
	names := []string{tr("严重", "crit"), tr("高", "high"), tr("中", "med")}
	for i, name := range names {
		if n[i] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n[i], name))
		}
	}
	switch {
	case len(result.Vulns) == 0:
		return tr("无漏洞", "Clean"), p.ok
	case len(parts) == 0:
		return fmt.Sprintf(tr("%d 低", "%d low"), len(result.Vulns)), p.muted
	case n[0]+n[1] > 0:
		return strings.Join(parts, " · "), p.err
	}
	return strings.Join(parts, " · "), p.warn
}

// scanRank orders images by their findings, the worst last: unknown and
// unscanned first, then clean, then by critical, high, medium and low counts.
func (s *desktop) scanRank(img image) int {
	result, known := s.scans[img.ID]
	if !known {
		return -2
	}
	if result == nil {
		return -1
	}
	n := result.counts()
	return n[0]*1_000_000_000 + n[1]*1_000_000 + n[2]*1_000 + min(len(result.Vulns), 999)
}

// scanShield picks the scan button's icon and tone from the last scan:
// plain before any scan, a green check when clean, and an exclamation mark
// in red for critical or high findings, amber for medium and blue for low.
func (s *desktop) scanShield(p palette, img image) (string, ui.Color) {
	result := s.scans[img.ID]
	if result == nil {
		return "shield", ui.Color{}
	}
	if len(result.Vulns) == 0 {
		return "shield-check", p.ok
	}
	n := result.counts()
	switch {
	case n[0]+n[1] > 0:
		return "shield-alert", p.err
	case n[2] > 0:
		return "shield-alert", p.warn
	}
	return "shield-alert", p.link
}

// autoScan keeps every image's security known: it reads the engine's last
// scan of the next image not yet looked at, and scans it when it never was,
// so that existing images are scanned once and pulled ones as they arrive.
// Images go one at a time; each is tried once per session, so a failing
// scan does not repeat.
func (s *desktop) autoScan() {
	if s.autoScanning || s.engine.http == nil {
		return
	}
	for _, img := range s.images {
		if s.scanChecked[img.ID] {
			continue
		}
		s.scanChecked[img.ID] = true
		if _, busy := s.scanning[img.ID]; busy {
			continue
		}
		if _, known := s.scans[img.ID]; known && s.scans[img.ID] != nil {
			continue
		}
		s.autoScanning = true
		s.run(15*time.Second, func(ctx context.Context) func() {
			result, err := s.engine.lastScan(ctx, img.ref())
			return func() {
				if err == nil && result != nil {
					s.scans[img.ID] = result
				}
				if err != nil || result != nil {
					s.autoScanning = false
					s.autoScan()
					return
				}
				s.scanThen(img, func() {
					s.autoScanning = false
					s.autoScan()
				})
			}
		})
		return
	}
}

// startScan scans an image for known vulnerabilities, showing progress in
// its row until the result arrives.
func (s *desktop) startScan(img image) { s.scanThen(img, nil) }

// scanThen is startScan that calls done, when set, once the scan ends.
func (s *desktop) scanThen(img image, done func()) {
	s.scanning[img.ID] = scanStep{}
	s.run(15*time.Minute, func(ctx context.Context) func() {
		result, err := s.engine.scan(ctx, img.ref(), func(step scanStep) {
			s.onMain(func() { s.scanning[img.ID] = step })
		})
		return func() {
			delete(s.scanning, img.ID)
			if done != nil {
				defer done()
			}
			if err != nil {
				// Automatic scans fail quietly; the row stays unscanned
				// and a manual scan reports the reason.
				if done == nil {
					s.notices = append(s.notices, err.Error())
				}
				return
			}
			s.scans[img.ID] = result
		}
	})
	if s.engine.http == nil {
		delete(s.scanning, img.ID)
	}
}

// imagesView is the images page.
func (s *desktop) imagesView(c *ui.Context, p palette) {
	query := strings.ToLower(strings.TrimSpace(s.search))
	filter := s.filter[imagesPage]
	var shown, idle []image
	var total int64
	used := 0
	for _, img := range s.images {
		inUse := len(s.imageUsers(img)) > 0
		total += img.Size
		if inUse {
			used++
		} else {
			idle = append(idle, img)
		}
		if (filter == 0 || (filter == 1) == inUse) && strings.Contains(strings.ToLower(strings.Join(img.Tags, " ")+" "+img.ID), query) {
			shown = append(shown, img)
		}
	}
	toolbar(c, func() {
		labels := []string{tr("全部", "All"), tr("使用中", "In use"), tr("未使用", "Unused")}
		at := filter
		if filters(c.Key("filter"), p, tr("按使用情况筛选", "Filter by use"), &at, labels, []int{len(s.images), used, len(idle)}) {
			s.filter[imagesPage] = at
			s.list(imagesPage).ScrollTo(0, ui.Start)
		}
		ui.Box(c).Grow(1)
		// The filters take about 250, Remove unused about 130, Import about
		// 90 and Pull image about 110; a narrower table drops the first
		// button, then keeps only the icons of the others.
		wide := s.listWidth()
		if len(idle) > 0 && wide >= 640 && button(c.Key("prune"), p, fmt.Sprintf(tr("清理未使用 %d", "Remove unused %d"), len(idle)), "", ghostButton, false) {
			s.pending = &confirmation{
				title: fmt.Sprintf(tr("清理 %d 个未使用的镜像？", "Remove %d unused images?"), len(idle)), ok: tr("清理", "Remove"),
				run: func() {
					// dangling=false widens the prune from untagged images to every unused one.
					path := "/images/prune?filters=" + url.QueryEscape(`{"dangling":["false"]}`)
					s.do("prune", engineAction{http.MethodPost, path, nil}, tr("已清理未使用的镜像", "Unused images removed"))
				},
			}
		}
		loading := s.working["load"]
		load := tr("导入", "Import")
		if loading {
			load = tr("导入中…", "Importing…")
		}
		if wide >= 620 {
			if button(c.Key("load"), p, load, "import", plainButton, loading) {
				s.loadImage()
			}
		} else if iconButton(c.Key("load"), p, "import", tr("导入镜像归档", "Import an image archive"), loading).Clicked() {
			s.loadImage()
		}
		pulling := s.working["pull"]
		name := tr("拉取镜像", "Pull image")
		if pulling {
			name = tr("拉取中…", "Pulling…")
		}
		if wide < 460 {
			b := ui.ButtonBase(c.Key("pull")).Label(name).Tooltip(name).Size(32, 32).Shrink(0).Radius(8).Center().
				Cursor(ui.CursorPointer).Background(p.accent).Disabled(pulling)
			if b.Hovered() {
				b.Background(p.accent.Mix(p.text, 0.1))
			}
			b.Children(func() { ui.Icon(c, icons["download"]).Size(16, 16).TextColor(p.onAccent) })
			if b.Clicked() {
				s.form = form{kind: "pull"}
			}
		} else if button(c.Key("pull"), p, name, "download", primaryButton, pulling) {
			s.form = form{kind: "pull"}
		}
	})
	cols := s.layoutColumns(imagesPage, imageColumns())
	sortedBy(s, imagesPage, shown, []func(a, b image) int{
		func(a, b image) int { return compareFold(a.ref(), b.ref()) },
		func(a, b image) int { return cmp.Compare(a.ID, b.ID) },
		func(a, b image) int { return cmp.Compare(a.Size, b.Size) },
		func(a, b image) int { return cmp.Compare(s.scanRank(a), s.scanRank(b)) },
		func(a, b image) int { return cmp.Compare(len(s.imageUsers(a)), len(s.imageUsers(b))) },
		func(a, b image) int { return cmp.Compare(a.Created, b.Created) },
	})
	// Size, Security, three buttons and the padding take about 380; below
	// 520 the name would have less than 140 left.
	narrow, tight := s.narrow(), s.listWidth() < 520
	// Beside a detail panel the row keeps three buttons; Pack moves to the
	// panel's head.
	rowPack := s.selected[imagesPage] == ""
	actionsWidth := float32(92)
	if rowPack {
		actionsWidth = 124
	}
	if !s.dockMax {
		var hidden []int
		switch {
		case tight:
			hidden = imageTight
		case narrow:
			hidden = imageOptional
		}
		s.sortHeader(c, p, imagesPage, cols, hidden, actionsWidth)
		if len(shown) == 0 {
			title := tr("没有匹配的镜像", "No matching images")
			if len(s.images) == 0 {
				title = tr("还没有镜像", "No images yet")
			}
			empty(c, p, "layers", title, "")
		} else {
			ui.List(c.Key("rows"), s.list(imagesPage), len(shown)).FillWidth().Grow(1).MinHeight(0).
				ItemKey(func(i int) any { return shown[i].ID }).
				Rows(func(r ui.ListRow) {
					rc, img := r.Context, shown[r.Index]
					users := len(s.imageUsers(img))
					s.tableRow(rc, p, img.ID, img.ref(), actionsWidth, nil, func() {
						cell(rc, cols[0].width, cols[0].grow).Children(func() { label(rc, img.ref(), p.text).FontWeight(500) })
						if !narrow {
							cell(rc, cols[1].width, 0).Children(func() { label(rc, shortID(img.ID), p.muted) })
						}
						cell(rc, cols[2].width, 0).Children(func() { number(rc, displaySize(img.Size), p.text) })
						if !tight {
							cell(rc, cols[3].width, 0).Children(func() {
								text, ink := s.scanWords(p, img)
								if text == "—" {
									label(rc, text, ink)
									return
								}
								bg := p.soft
								if ink != p.muted {
									bg = ink.Alpha(0.13)
								}
								badgePill(rc, text, ink, bg)
							})
						}
						if narrow {
							return
						}
						cell(rc, cols[4].width, 0).Children(func() {
							if users > 0 {
								label(rc, strconv.Itoa(users), p.text)
							} else {
								label(rc, "—", p.muted)
							}
						})
						cell(rc, cols[5].width, 0).Children(func() { label(rc, since(s.now, img.Created), p.muted) })
					}, func() {
						if iconButton(rc.Key("run"), p, "play", tr("运行 ", "Run ")+img.ref(), len(img.Tags) == 0).Clicked() {
							s.form = form{kind: "run", image: img.ref(), named: true}
						}
						if rowPack && iconButton(rc.Key("save"), p, "archive", tr("打包 ", "Pack ")+img.ref(), s.working["save:"+img.ID]).Clicked() {
							s.saveImage(img)
						}
						_, scanning := s.scanning[img.ID]
						shield, scanTone := s.scanShield(p, img)
						if toneIconButton(rc.Key("scan"), p, shield, tr("扫描 ", "Scan ")+img.ref(), scanning, scanTone).Clicked() {
							s.startScan(img)
						}
						if toneIconButton(rc.Key("delete"), p, "trash", tr("删除 ", "Delete ")+img.ref(), users > 0, p.err).Clicked() {
							s.pending = &confirmation{
								title: tr("删除镜像 ", "Delete image ") + img.ref() + tr("？", "?"), ok: tr("删除", "Delete"),
								run: func() {
									s.do(img.ID, engineAction{http.MethodDelete, "/images/" + url.PathEscape(img.ref()), nil}, tr("已删除 ", "Deleted ")+img.ref())
								},
							}
						}
					})
				})
		}
	}
	if img, ok := s.image(s.selected[imagesPage]); ok {
		s.imageDock(c, p, img)
	}
}

// imageDock shows the selected image: its layers, its scan and its config.
func (s *desktop) imageDock(c *ui.Context, p palette, img image) {
	key := imagesPage + "/" + img.ID
	if s.detail.key != key {
		s.detail = detail{key: key}
		s.loadDetail(key)
	}
	layersTab := tr("分层", "Layers")
	if n := len(s.detail.layers); n > 0 {
		layersTab += fmt.Sprintf(" %d", n)
	}
	result := s.scans[img.ID]
	_, scanning := s.scanning[img.ID]
	s.dock(c, p, img.ref(), func() { label(c, displaySize(img.Size), p.muted).Shrink(0) },
		[]string{layersTab, tr("安全扫描", "Security"), tr("信息", "Info")},
		func() {
			if iconButton(c.Key("save"), p, "archive", tr("打包 ", "Pack ")+img.ref(), s.working["save:"+img.ID]).Clicked() {
				s.saveImage(img)
			}
			if s.tab[imagesPage] == 1 && result != nil {
				if button(c.Key("rescan"), p, tr("重新扫描", "Rescan"), "", ghostButton, scanning) {
					s.startScan(img)
				}
				s.exportMenu(c, p, img, result)
			}
		},
		func(tab int) {
			switch tab {
			case 0:
				s.layersTab(c, p, img)
			case 1:
				s.scanPane(c, p, img)
			case 2:
				keyValues(c, p, s.detail.fields)
			}
		})
}

// scanPane is an image's Security tab, shared by the Images page and a
// build's panel: the running scan's progress, the offer to scan, or the
// findings of the last scan.
func (s *desktop) scanPane(c *ui.Context, p palette, img image) {
	result := s.scans[img.ID]
	step, scanning := s.scanning[img.ID]
	switch {
	case scanning:
		ui.Column(c).Fill().Grow(1).Center().Gap(12).Children(func() {
			ui.Text(c, step.words()).FontSize(13).TextColor(p.text)
			// Steps without a measurable fraction spin instead of
			// showing a bar stuck at zero.
			if step.measured() {
				ui.Box(c).Width(260).Children(func() { meter(c, p, step.pct, 4, p.accent) })
			} else {
				ui.Spinner(c).Size(14, 14)
			}
		})
	case result == nil:
		if empty(c, p, "shield", tr("尚未扫描", "Not scanned yet"), tr("开始扫描", "Scan now")) {
			s.startScan(img)
		}
	case len(result.Vulns) == 0:
		empty(c, p, "check", tr("未发现已知漏洞", "No known vulnerabilities"), "")
	default:
		s.findingsTab(c, p, img, result)
	}
}

// layersTab lists the image's layers with each one's share of the size.
func (s *desktop) layersTab(c *ui.Context, p palette, img image) {
	layers := s.detail.layers
	if len(layers) == 0 {
		note(c, p, tr("没有分层信息", "No layer information"))
		return
	}
	ui.List(c.Key("layers"), s.list("layers"), len(layers)).FillWidth().Grow(1).MinHeight(0).Rows(func(r ui.ListRow) {
		rc, l := r.Context, layers[r.Index]
		ui.Row(rc).FillWidth().Height(26).PaddingX(14).Gap(10).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
			cell(rc, 24, 0).Children(func() { number(rc, strconv.Itoa(r.Index+1), p.muted) })
			cell(rc, 0, 1).Children(func() { label(rc, strings.Join(strings.Fields(l.By), " "), p.text) })
			ui.Box(rc).Width(120).Shrink(0).Children(func() {
				meter(rc, p, float64(l.Size)/float64(max(1, img.Size)), 4, p.muted)
			})
			cell(rc, 72, 0).Children(func() { number(rc, displaySize(l.Size), p.text) })
		})
	})
}

// findingKey names a finding of an image's scan for the open rows: the
// same CVE may hit several packages, and a new scan starts closed.
func findingKey(imageID string, scanned int64, f finding) string {
	return fmt.Sprintf("%s@%d/%s/%s/%s", imageID, scanned, f.ID, f.Package, f.Version)
}

// findingsTab lists a scan's findings, the worst first; a click opens a
// finding onto its details. A narrow panel keeps the vulnerability, its
// severity and the package; a wide one adds the version and the fix.
func (s *desktop) findingsTab(c *ui.Context, p palette, img image, result *scanResult) {
	found := sortedFindings(result)
	wide := s.dockMax || s.dockWidth() >= 620
	columns := func(c *ui.Context, mark, id, severity, pkg, version, fixed func()) {
		cell(c, 12, 0).Children(mark)
		cell(c, 150, 0).Children(id)
		cell(c, 64, 0).Children(severity)
		cell(c, 0, 1).Children(pkg)
		if wide {
			cell(c, 120, 0).Children(version)
			cell(c, 120, 0).Children(fixed)
		}
	}
	head := func(text string) func() {
		return func() { ui.Text(c, text).FontSize(11.5).FontWeight(500).TextColor(p.muted).SingleLine().MinWidth(0) }
	}
	ui.Row(c.Key("findings-head")).FillWidth().Height(28).PaddingX(14).Gap(8).AlignItems(ui.Center).Shrink(0).
		BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
		columns(c, func() {}, head(tr("漏洞", "Vulnerability")), head(tr("等级", "Severity")), head(tr("软件包", "Package")),
			head(tr("版本", "Version")), head(tr("修复版本", "Fixed in")))
	})
	ui.List(c.Key("findings"), s.list("findings"), len(found)).FillWidth().Grow(1).MinHeight(0).
		ItemKey(func(i int) any { return findingKey(img.ID, result.Scanned, found[i]) }).
		Rows(func(r ui.ListRow) {
			rc, f := r.Context, found[r.Index]
			key := findingKey(img.ID, result.Scanned, f)
			open := s.findingOpen[key]
			ink := p.muted
			switch severityRank(f.Severity) {
			case 0, 1:
				ink = p.err
			case 2:
				ink = p.warn
			}
			ui.Column(rc).FillWidth().BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
				row := clickable(rc.Key("finding")).Label(tr("查看 ", "Details for ") + f.ID).
					FillWidth().Height(28).PaddingX(14).Gap(8).AlignItems(ui.Center).Justify(ui.Start)
				if row.Hovered() || open {
					row.Background(p.hover)
				}
				row.Children(func() {
					columns(rc,
						func() {
							icon := "chevron"
							if open {
								icon = "down"
							}
							ui.Icon(rc, icons[icon]).Size(11, 11).TextColor(p.muted)
						},
						func() { label(rc, f.ID, p.text) },
						func() { label(rc, f.Severity, ink).FontWeight(600) },
						func() { label(rc, f.Package, p.text) },
						func() { label(rc, f.Version, p.muted) },
						func() {
							if len(f.Fixed) > 0 {
								label(rc, f.Fixed[0], p.ok)
							} else {
								label(rc, "—", p.muted)
							}
						})
				})
				if row.Clicked() {
					s.findingOpen[key] = !open
				}
				if open {
					findingDetails(rc, p, f)
				}
			})
		})
}

// findingDetails is an open finding: what the vulnerability is, the
// package it was found in, the versions that fix it, the layer that
// brought the package in, and the advisory to read more.
func findingDetails(c *ui.Context, p palette, f finding) {
	ui.Column(c.Key("finding-details")).FillWidth().Padding(8, 16, 14, 36).Gap(8).Background(p.soft).Children(func() {
		if text := strings.TrimSpace(f.Description); text != "" {
			ui.Text(c, text).FontSize(12).LineHeight(1.5).TextColor(p.text).Selectable().FillWidth()
		}
		item := func(name string, value func()) {
			ui.Row(c.Key(name)).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
				ui.Text(c, name).Width(72).Shrink(0).FontSize(12).TextColor(p.muted)
				ui.Row(c).Width(0).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(value)
			})
		}
		code := func(text string, ink ui.Color) ui.Element {
			return ui.Text(c, text).Font(mono).FontSize(11.5).TextColor(ink).Selectable().MinWidth(0)
		}
		item(tr("已安装", "Installed"), func() {
			code(strings.TrimSpace(f.Package+" "+f.Version), p.text)
			if f.Kind != "" {
				// The type is one short word; the package wraps instead.
				code(f.Kind, p.muted).Shrink(0)
			}
		})
		item(tr("修复版本", "Fixed in"), func() {
			if len(f.Fixed) > 0 {
				code(strings.Join(f.Fixed, ", "), p.ok)
			} else {
				ui.Text(c, tr("暂无修复版本", "No fix yet")).FontSize(12).TextColor(p.muted)
			}
		})
		if f.Layer != nil {
			item(tr("来自分层", "From layer"), func() {
				by := ""
				if f.By != nil {
					by = strings.Join(strings.Fields(*f.By), " ")
				}
				code(strings.TrimSpace(fmt.Sprintf("#%d %s", *f.Layer+1, by)), p.text)
				if f.Base != nil && *f.Base {
					ui.Text(c, tr("基础镜像", "base image")).FontSize(11.5).TextColor(p.muted).Shrink(0)
				}
			})
		}
		if f.URL != "" {
			item(tr("公告", "Advisory"), func() {
				if openLink(c.Key("advisory"), p, "out", f.URL, f.URL) {
					c.OpenURL(f.URL)
				}
			})
		}
	})
}

// volumesView is the volumes page.
func (s *desktop) volumesView(c *ui.Context, p palette) {
	query := strings.ToLower(strings.TrimSpace(s.search))
	var shown []volume
	idle := 0
	for _, v := range s.volumes {
		if len(s.volumeUsers(v.Name)) == 0 {
			idle++
		}
		if strings.Contains(strings.ToLower(v.Name), query) {
			shown = append(shown, v)
		}
	}
	size := func(v volume) string {
		if s.disk == nil {
			return "—"
		}
		return displaySize(s.disk.volumes[v.Name])
	}
	toolbar(c, func() {
		ui.Text(c, fmt.Sprintf(tr("%d 个卷", "%d volumes"), len(s.volumes))).FontSize(12).FontFeatures("tnum").TextColor(p.muted)
		ui.Box(c).Grow(1)
		if idle > 0 && button(c.Key("prune"), p, fmt.Sprintf(tr("清理未使用 %d", "Remove unused %d"), idle), "", ghostButton, false) {
			s.pending = &confirmation{
				title: fmt.Sprintf(tr("清理 %d 个未使用的卷？", "Remove %d unused volumes?"), idle),
				body:  tr("卷里的数据无法恢复。", "Their data cannot be recovered."), ok: tr("清理", "Remove"),
				run: func() {
					// Without all=true only anonymous volumes are pruned.
					path := "/volumes/prune?filters=" + url.QueryEscape(`{"all":["true"]}`)
					s.do("prune", engineAction{http.MethodPost, path, nil}, tr("已清理未使用的卷", "Unused volumes removed"))
				},
			}
		}
		if button(c.Key("create"), p, tr("创建卷", "Create volume"), "plus", primaryButton, false) {
			s.form = form{kind: "volume"}
		}
	})
	cols := s.layoutColumns(volumesPage, []column{{tr("名称", "Name"), 0, 1, false}, {tr("驱动", "Driver"), 80, 0, false}, {tr("大小", "Size"), 86, 0, true},
		{tr("使用者", "Used by"), 0, 1.2, false}, {tr("创建", "Created"), 86, 0, false}})
	// Sizes come from the disk usage, which may not have arrived yet.
	volumeSize := func(v volume) int64 {
		if s.disk == nil {
			return -1
		}
		return s.disk.volumes[v.Name]
	}
	sortedBy(s, volumesPage, shown, []func(a, b volume) int{
		func(a, b volume) int { return compareFold(a.Name, b.Name) },
		func(a, b volume) int { return cmp.Compare(a.Driver, b.Driver) },
		func(a, b volume) int { return cmp.Compare(volumeSize(a), volumeSize(b)) },
		func(a, b volume) int { return cmp.Compare(len(s.volumeUsers(a.Name)), len(s.volumeUsers(b.Name))) },
		func(a, b volume) int { return cmp.Compare(a.Created, b.Created) },
	})
	const actionsWidth = 28
	narrow, tight := s.narrow(), s.listWidth() < 500
	var hidden []int
	switch {
	case tight:
		hidden = []int{1, 3, 4}
	case narrow:
		hidden = []int{1, 4}
	}
	if !s.dockMax {
		s.sortHeader(c, p, volumesPage, cols, hidden, actionsWidth)
		if len(shown) == 0 {
			title := tr("没有匹配的卷", "No matching volumes")
			if len(s.volumes) == 0 {
				title = tr("还没有卷", "No volumes yet")
			}
			empty(c, p, "cylinder", title, "")
		} else {
			ui.List(c.Key("rows"), s.list(volumesPage), len(shown)).FillWidth().Grow(1).MinHeight(0).
				ItemKey(func(i int) any { return shown[i].Name }).
				Rows(func(r ui.ListRow) {
					rc, v := r.Context, shown[r.Index]
					users := s.volumeUsers(v.Name)
					names := make([]string, len(users))
					for i, x := range users {
						names[i] = x.Name
					}
					s.tableRow(rc, p, v.Name, v.Name, actionsWidth, nil, func() {
						cell(rc, cols[0].width, cols[0].grow).Children(func() { label(rc, v.Name, p.text).FontWeight(500) })
						if !narrow {
							cell(rc, cols[1].width, 0).Children(func() { label(rc, v.Driver, p.muted) })
						}
						cell(rc, cols[2].width, 0).Children(func() { number(rc, size(v), p.text) })
						if !tight {
							cell(rc, cols[3].width, cols[3].grow).Children(func() {
								if len(names) > 0 {
									label(rc, strings.Join(names, ", "), p.text)
								} else {
									label(rc, "—", p.muted)
								}
							})
						}
						if !narrow {
							cell(rc, cols[4].width, 0).Children(func() { label(rc, since(s.now, v.Created), p.muted) })
						}
					}, func() {
						if toneIconButton(rc.Key("delete"), p, "trash", tr("删除 ", "Delete ")+v.Name, len(users) > 0, p.err).Clicked() {
							s.pending = &confirmation{
								title: tr("删除卷 ", "Delete volume ") + v.Name + tr("？", "?"),
								body:  tr("卷里的数据无法恢复。", "Its data cannot be recovered."), ok: tr("删除", "Delete"),
								run: func() {
									s.do(v.Name, engineAction{http.MethodDelete, "/volumes/" + url.PathEscape(v.Name), nil}, tr("已删除 ", "Deleted ")+v.Name)
								},
							}
						}
					})
				})
		}
	}
	for _, v := range s.volumes {
		if v.Name != s.selected[volumesPage] {
			continue
		}
		users := s.volumeUsers(v.Name)
		s.dock(c, p, v.Name, nil, []string{tr("信息", "Info"), fmt.Sprintf(tr("使用者 %d", "Used by %d"), len(users))}, nil, func(tab int) {
			if tab == 1 {
				s.users(c, p, users)
				return
			}
			keyValues(c, p, compact([]field{{tr("名称", "Name"), v.Name}, {tr("驱动", "Driver"), v.Driver},
				{tr("挂载点", "Mountpoint"), v.Mountpoint}, {tr("大小", "Size"), strings.TrimPrefix(size(v), "—")}, {tr("创建", "Created"), since(s.now, v.Created)}}))
		})
	}
}

// networksView is the networks page.
func (s *desktop) networksView(c *ui.Context, p palette) {
	query := strings.ToLower(strings.TrimSpace(s.search))
	var shown []network
	for _, n := range s.networks {
		if strings.Contains(strings.ToLower(n.Name), query) {
			shown = append(shown, n)
		}
	}
	toolbar(c, func() {
		ui.Text(c, fmt.Sprintf(tr("%d 个网络", "%d networks"), len(s.networks))).FontSize(12).FontFeatures("tnum").TextColor(p.muted)
		ui.Box(c).Grow(1)
		if button(c.Key("create"), p, tr("创建网络", "Create network"), "plus", primaryButton, false) {
			s.form = form{kind: "network"}
		}
	})
	cols := s.layoutColumns(networksPage, []column{{tr("名称", "Name"), 0, 1, false}, {tr("驱动", "Driver"), 80, 0, false}, {tr("子网", "Subnet"), 150, 0, false},
		{tr("网关", "Gateway"), 120, 0, false}, {tr("容器", "Containers"), 70, 0, false}, {tr("创建", "Created"), 86, 0, false}})
	sortedBy(s, networksPage, shown, []func(a, b network) int{
		func(a, b network) int { return compareFold(a.Name, b.Name) },
		func(a, b network) int { return cmp.Compare(a.Driver, b.Driver) },
		func(a, b network) int { return cmp.Compare(a.Subnet, b.Subnet) },
		func(a, b network) int { return cmp.Compare(a.Gateway, b.Gateway) },
		func(a, b network) int { return cmp.Compare(len(s.networkUsers(a.Name)), len(s.networkUsers(b.Name))) },
		func(a, b network) int { return cmp.Compare(a.Created, b.Created) },
	})
	const actionsWidth = 28
	narrow, tight := s.narrow(), s.listWidth() < 500
	var hidden []int
	switch {
	case tight:
		hidden = []int{1, 2, 3, 4, 5}
	case narrow:
		hidden = []int{1, 3, 5}
	}
	dash := func(rc *ui.Context, text string, ink ui.Color) {
		if text == "" {
			label(rc, "—", p.muted)
			return
		}
		label(rc, text, ink)
	}
	if !s.dockMax {
		s.sortHeader(c, p, networksPage, cols, hidden, actionsWidth)
		if len(shown) == 0 {
			empty(c, p, "network", tr("没有匹配的网络", "No matching networks"), "")
		} else {
			ui.List(c.Key("rows"), s.list(networksPage), len(shown)).FillWidth().Grow(1).MinHeight(0).
				ItemKey(func(i int) any { return shown[i].ID }).
				Rows(func(r ui.ListRow) {
					rc, n := r.Context, shown[r.Index]
					users := len(s.networkUsers(n.Name))
					s.tableRow(rc, p, n.ID, n.Name, actionsWidth, nil, func() {
						cell(rc, cols[0].width, cols[0].grow).Gap(8).Children(func() {
							label(rc, n.Name, p.text).FontWeight(500)
							if n.builtin() {
								ui.Text(rc, tr("内置", "built-in")).FontSize(11).TextColor(p.sub).Padding(1, 7).Radius(10).Background(p.soft).Shrink(0)
							}
						})
						if !narrow {
							cell(rc, cols[1].width, 0).Children(func() { label(rc, n.Driver, p.muted) })
						}
						if !tight {
							cell(rc, cols[2].width, 0).Children(func() { dash(rc, n.Subnet, p.text) })
						}
						if !narrow {
							cell(rc, cols[3].width, 0).Children(func() { dash(rc, n.Gateway, p.muted) })
						}
						if !tight {
							cell(rc, cols[4].width, 0).Children(func() {
								if users > 0 {
									label(rc, strconv.Itoa(users), p.text)
								} else {
									label(rc, "—", p.muted)
								}
							})
						}
						if !narrow {
							cell(rc, cols[5].width, 0).Children(func() { label(rc, since(s.now, n.Created), p.muted) })
						}
					}, func() {
						if toneIconButton(rc.Key("delete"), p, "trash", tr("删除 ", "Delete ")+n.Name, n.builtin() || users > 0, p.err).Clicked() {
							s.pending = &confirmation{
								title: tr("删除网络 ", "Delete network ") + n.Name + tr("？", "?"), ok: tr("删除", "Delete"),
								run: func() {
									s.do(n.ID, engineAction{http.MethodDelete, "/networks/" + url.PathEscape(n.ID), nil}, tr("已删除 ", "Deleted ")+n.Name)
								},
							}
						}
					})
				})
		}
	}
	for _, n := range s.networks {
		if n.ID != s.selected[networksPage] {
			continue
		}
		users := s.networkUsers(n.Name)
		s.dock(c, p, n.Name, func() { label(c, n.Driver, p.muted).Shrink(0) },
			[]string{tr("信息", "Info"), fmt.Sprintf(tr("容器 %d", "Containers %d"), len(users))}, nil, func(tab int) {
				if tab == 1 {
					s.users(c, p, users)
					return
				}
				keyValues(c, p, compact([]field{{"ID", n.ID}, {tr("驱动", "Driver"), n.Driver}, {tr("子网", "Subnet"), n.Subnet},
					{tr("网关", "Gateway"), n.Gateway}, {tr("创建", "Created"), strings.TrimPrefix(since(s.now, n.Created), "—")}}))
			})
	}
}

// kpiTile is one overview KPI card matching Direction A: icon + label and
// status pill on top, big tabular metric (with optional quiet suffix) in the
// middle, and a two-sided footer metadata row at the bottom.
func (s *desktop) kpiTile(c *ui.Context, p palette, page, title, badge string, badgeFg, badgeBg ui.Color, big, suffix, footLeft, footRight string, footRightInk ui.Color) {
	b := clickable(c.Key("tile-"+page)).Label(title).Grow(1).Width(0).MinWidth(0).Padding(14, 16).
		AlignItems(ui.Stretch).Justify(ui.Start).Radius(10).Background(p.card).Border(1, p.line)
	if b.Hovered() {
		b.Border(1, p.lineStrong).Shadow(0, 2, 6, 0, ui.RGBA(16, 24, 40, 0.06))
	}
	icon := "grid"
	for _, n := range navItems {
		if n.page == page {
			icon = n.icon
		}
	}
	b.Children(func() {
		ui.Column(c).Grow(1).Width(0).MinWidth(0).Gap(10).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons[icon]).Size(14, 14).Shrink(0).TextColor(p.muted)
				ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.sub).SingleLine().Grow(1).MinWidth(0)
				if badge != "" {
					badgePill(c, badge, badgeFg, badgeBg)
				}
			})
			ui.Row(c).FillWidth().Gap(5).AlignItems(ui.End).Children(func() {
				ui.Text(c, big).Font(mono).FontSize(24).FontWeight(700).LetterSpacing(-0.6).FontFeatures("tnum").TextColor(p.text).Shrink(0)
				if suffix != "" {
					ui.Text(c, suffix).Font(mono).FontSize(13).FontWeight(500).FontFeatures("tnum").TextColor(p.muted).SingleLine().Padding(0, 0, 3)
				}
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, footLeft).FontSize(11.5).TextColor(p.muted).SingleLine().Grow(1).MinWidth(0)
				if footRight != "" {
					ui.Text(c, footRight).FontSize(11.5).TextColor(footRightInk).SingleLine().Shrink(0)
				}
			})
		})
	})
	if b.Clicked() {
		s.navigate(page)
	}
}

// panel is one titled card of the overview grid.
func panel(c *ui.Context, p palette, grow float32, head, body func()) {
	ui.Column(c).Grow(grow).Width(0).MinWidth(0).Padding(15, 16, 16).Gap(11).
		Radius(10).Background(p.card).Border(1, p.line).Children(func() {
		ui.Row(c).FillWidth().Height(26).Gap(10).AlignItems(ui.Center).Children(head)
		body()
	})
}

// confirmCleanup asks before removing stopped containers, unused images and
// build cache.
func (s *desktop) confirmCleanup() {
	s.pending = &confirmation{
		title: tr("清理未使用的数据？", "Remove unused data?"),
		body:  tr("删除已停止的容器、未使用的镜像和构建缓存。", "Removes stopped containers, unused images and the build cache."),
		ok:    tr("清理", "Remove"), run: s.cleanup,
	}
}

// overview is the engine at a glance: KPI bento strip, CPU + memory trend,
// sparse disk breakdown, Compose stacks + busiest containers and recent events.
func (s *desktop) overview(c *ui.Context, p palette) {
	running, failed := 0, 0
	projects := map[string]bool{}
	for _, x := range s.containers {
		if x.Project != "" {
			projects[x.Project] = true
		}
		switch x.bucket() {
		case "running":
			running++
		case "failed":
			failed++
		}
	}
	var imageSize int64
	imagesInUse := 0
	for _, img := range s.images {
		imageSize += img.Size
		if len(s.imageUsers(img)) > 0 {
			imagesInUse++
		}
	}
	volsInUse := 0
	for _, v := range s.volumes {
		if len(s.volumeUsers(v.Name)) > 0 {
			volsInUse++
		}
	}
	head := func(title string) { ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(p.sub) }
	figure := func(text string) { ui.Text(c, text).Font(mono).FontSize(12).FontFeatures("tnum").TextColor(p.muted) }
	ui.Scroll(c.Key("overview")).Fill().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c.Key("cards")).FillWidth().Padding(0, pageInset, pageInset).Gap(12).Children(func() {
			ui.Row(c.Key("tiles")).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
				cBadge, cFg, cBg := tr("运行中", "running"), p.ok, p.ok.Alpha(0.13)
				if failed > 0 {
					cBadge, cFg, cBg = fmt.Sprintf(tr("%d 个异常", "%d failed"), failed), p.err, p.err.Alpha(0.13)
				}
				cFootLeft := fmt.Sprintf(tr("%d 个 Compose", "%d Compose"), len(projects))
				cFootRight, cFootInk := s.domainSuffix(), p.muted
				if s.namesOK && s.names.HTTPS {
					cFootRight, cFootInk = "HTTPS", p.ok
				}
				s.kpiTile(c, p, containersPage, tr("容器", "Containers"), cBadge, cFg, cBg,
					strconv.Itoa(running), fmt.Sprintf("/ %d", len(s.containers)), cFootLeft, cFootRight, cFootInk)

				s.kpiTile(c, p, imagesPage, tr("镜像", "Images"), displaySize(imageSize), p.accent, p.accent.Alpha(0.13),
					strconv.Itoa(len(s.images)), "", tr("安全扫描", "Security"),
					fmt.Sprintf(tr("%d 使用中", "%d in use"), imagesInUse), p.muted)

				s.kpiTile(c, p, volumesPage, tr("卷", "Volumes"), tr("本地", "local"), p.muted, p.soft,
					strconv.Itoa(len(s.volumes)), "", fmt.Sprintf(tr("%d 使用中", "%d in use"), volsInUse),
					fmt.Sprintf(tr("%d 未使用", "%d unused"), len(s.volumes)-volsInUse), p.muted)

				s.kpiTile(c, p, networksPage, tr("网络", "Networks"), "bridge", p.muted, p.soft,
					strconv.Itoa(len(s.networks)), "", "172.18–31 /20", "DNS", p.muted)
			})
			ui.Row(c.Key("load")).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
				panel(c, p, 1.45, func() {
					head(tr("CPU 与内存", "CPU & Memory"))
					ui.Box(c).Grow(1)
					figure(fmt.Sprintf("%.0f%% · %s", s.cpuNow(), fmt.Sprintf(tr("%d 核", "%d cores"), s.cores())))
				}, func() {
					s.cpuChart(c, p)
					used, total := s.memoryUse()
					ui.Box(c).FillWidth().Height(1).Background(p.line)
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						ui.Text(c, tr("内存", "Memory")).FontSize(12).TextColor(p.sub).Grow(1)
						text := displaySize(used)
						if total > 0 {
							text += " / " + displaySize(total)
						}
						ui.Text(c, text).Font(mono).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(p.text)
					})
					meter(c, p, float64(used)/float64(max(1, total)), 6, p.accent)
				})
				panel(c, p, 1, func() {
					head(tr("磁盘", "Disk"))
					ui.Box(c).Grow(1)
					if button(c.Key("cleanup"), p, tr("清理", "Clean up"), "", plainButton, false) {
						s.confirmCleanup()
					}
				}, func() { s.diskBody(c, p) })
			})
			ui.Row(c.Key("lists")).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
				panel(c, p, 1.45, func() {
					head(tr("占用最高", "Busiest"))
					ui.Box(c).Grow(1)
					if button(c.Key("overview-all-containers"), p, tr("全部", "All"), "", ghostButton, false) {
						s.navigate(containersPage)
					}
				}, func() { s.busiest(c, p) })
				panel(c, p, 1, func() {
					head(tr("最近事件", "Recent events"))
					ui.Box(c).Grow(1)
					ui.Text(c, tr("最近 1 小时", "Last hour")).Font(mono).FontSize(11).TextColor(p.muted)
				}, func() { s.recent(c, p) })
			})
		})
	})
}

// cleanup removes stopped containers, then unused images, then the build cache.
func (s *desktop) cleanup() {
	s.run(5*time.Minute, func(ctx context.Context) func() {
		var err error
		for _, path := range []string{"/containers/prune", "/images/prune?filters=" + url.QueryEscape(`{"dangling":["false"]}`), "/build/prune?all=1"} {
			if e := s.engine.request(ctx, http.MethodPost, path, nil, nil); e != nil && err == nil {
				err = e
			}
		}
		return func() {
			s.diskAt = time.Time{}
			s.settle(err, tr("已清理未使用的数据", "Unused data removed"))
			s.refreshDisk(true)
		}
	})
}

// cpuChart plots the engine's CPU load over the last minutes with a soft
// area fill under the curve.
func (s *desktop) cpuChart(c *ui.Context, p palette) {
	values := s.cpuHist
	ui.Box(c.Key("cpu-chart")).FillWidth().Height(96).Draw(func(pt *ui.Painter, r ui.Rect) {
		for i := 1; i < 4; i++ {
			y := r.Y + r.H*float32(i)/4
			pt.Line(r.X, y, r.X+r.W, y, 1, p.line)
		}
		if len(values) < 2 {
			return
		}
		peak := float32(25)
		for _, v := range values {
			peak = max(peak, v*1.15)
		}
		const span = 90
		points := make([][2]float32, len(values))
		for i, v := range values {
			x := r.X + r.W*float32(span-len(values)+i)/float32(span-1)
			y := r.Y + r.H*(1-v/peak)
			points[i] = [2]float32{x, y}
		}
		stepW := max(2, r.W/float32(span-1)+0.6)
		fill := p.accent.Alpha(0.14)
		for _, pt2 := range points {
			h := r.Y + r.H - pt2[1]
			if h > 0 {
				pt.Fill(ui.Rect{X: pt2[0] - stepW/2, Y: pt2[1], W: stepW, H: h}, fill, 0)
			}
		}
		pt.StrokePolyline(points, 1.8, p.accent)
	})
}

// diskBody shows what the engine's disk holds: total readout, segmented bar,
// and a clean 2x2 legend grid.
func (s *desktop) diskBody(c *ui.Context, p palette) {
	d := s.disk
	if d == nil {
		text := tr("正在统计…", "Measuring…")
		if !s.info.awake() {
			text = tr("引擎休眠中，未统计", "Not measured while the engine sleeps")
		}
		ui.Text(c, text).FontSize(12).TextColor(p.muted)
		return
	}
	if d.low() {
		ui.Text(c, fmt.Sprintf(tr("引擎磁盘只剩 %s。清理不用的数据，或在设置 → 资源里调大磁盘。", "%s left on the engine's disk. Clear unused data or enlarge the disk in Settings → Resources."), displaySize(d.diskFree))).
			FontSize(12).LineHeight(1.45).TextColor(p.warn)
	}
	parts := []struct {
		name string
		size int64
		ink  ui.Color
	}{
		{tr("镜像", "Images"), d.images, p.accent}, {tr("卷", "Volumes"), d.volumeTotal, p.ok},
		{tr("构建缓存", "Build cache"), d.buildCache, p.warn}, {tr("容器", "Containers"), d.containers, p.muted},
	}
	var total int64
	for _, part := range parts {
		total += part.size
	}
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.End).Children(func() {
		ui.Text(c, displaySize(total)).Font(mono).FontSize(14).FontWeight(700).FontFeatures("tnum").TextColor(p.text)
		if d.diskTotal > 0 {
			ui.Text(c, "/ "+displaySize(d.diskTotal)).Font(mono).FontSize(12).FontFeatures("tnum").TextColor(p.muted)
		}
		if s.diskLoading {
			ui.Box(c).Grow(1)
			ui.Text(c, tr("更新中…", "Updating…")).FontSize(11).TextColor(p.muted)
		}
	})
	ui.Row(c).FillWidth().Height(10).Gap(2).Children(func() {
		for _, part := range parts {
			if part.size > 0 {
				ui.Box(c).Width(0).Grow(float32(part.size) / float32(max(1, total))).FillHeight().Radius(3).Background(part.ink)
			}
		}
	})
	legendItem := func(idx int) {
		part := parts[idx]
		ui.Row(c.Key(idx)).Grow(1).Width(0).MinWidth(0).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(9, 9).Radius(2.5).Shrink(0).Background(part.ink)
			ui.Text(c, part.name).FontSize(12).TextColor(p.sub).SingleLine().Grow(1).MinWidth(0)
			ui.Text(c, displaySize(part.size)).Font(mono).FontSize(11.5).FontWeight(500).FontFeatures("tnum").TextColor(p.text).Shrink(0)
		})
	}
	ui.Column(c).FillWidth().Gap(8).Padding(4, 0, 0).Children(func() {
		ui.Row(c).FillWidth().Gap(16).Children(func() { legendItem(0); legendItem(1) })
		ui.Row(c).FillWidth().Gap(16).Children(func() { legendItem(2); legendItem(3) })
	})
}

// busiest lists active Compose stacks with quick actions and the running
// containers using the most CPU.
func (s *desktop) busiest(c *ui.Context, p palette) {
	type stackInfo struct {
		name    string
		members []container
		running int
	}
	var stacks []stackInfo
	byName := map[string]int{}
	for _, x := range s.containers {
		if x.Project == "" {
			continue
		}
		idx, ok := byName[x.Project]
		if !ok {
			idx = len(stacks)
			byName[x.Project] = idx
			stacks = append(stacks, stackInfo{name: x.Project})
		}
		stacks[idx].members = append(stacks[idx].members, x)
		if x.State == "running" {
			stacks[idx].running++
		}
	}
	if len(stacks) > 0 {
		ui.Row(c.Key("overview-stacks")).FillWidth().Gap(10).Children(func() {
			for _, st := range stacks[:min(2, len(stacks))] {
				st := st
				ui.Column(c.Key("st-"+st.name)).Grow(1).Width(0).MinWidth(0).Padding(10, 12).Gap(6).
					Radius(8).Background(p.subPanel).Border(1, p.line).Children(func() {
					ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
						open := clickable(c.Key("open")).Label(st.name).Grow(1).Width(0).MinWidth(0).Gap(7).AlignItems(ui.Center).Justify(ui.Start)
						open.Children(func() {
							kind := "stopped"
							if st.running > 0 {
								kind = "running"
							}
							dot(c, p, kind)
							ui.Text(c, st.name).FontSize(12.5).FontWeight(600).TextColor(p.text).SingleLine().Grow(1).MinWidth(0)
						})
						if open.Clicked() {
							s.open(containersPage, projectKey(st.name))
						}
						if st.running > 0 {
							if iconButton(c.Key("restart"), p, "restart", tr("全部重启 ", "Restart all in ")+st.name, false).Clicked() {
								s.changeContainers(st.members, "restart")
							}
							if iconButton(c.Key("stop"), p, "stop", tr("全部停止 ", "Stop all in ")+st.name, false).Clicked() {
								s.changeContainers(st.members, "stop")
							}
						} else if iconButton(c.Key("start"), p, "play", tr("全部启动 ", "Start all in ")+st.name, false).Clicked() {
							s.changeContainers(st.members, "start")
						}
					})
					ui.Text(c, fmt.Sprintf(tr("%d/%d 运行中", "%d/%d running"), st.running, len(st.members))).
						Font(mono).FontSize(11).FontFeatures("tnum").TextColor(p.muted).SingleLine()
				})
			}
		})
	}
	var live []container
	for _, x := range s.containers {
		if x.State == "running" && s.usage[x.ID] != nil {
			live = append(live, x)
		}
	}
	sort.SliceStable(live, func(i, j int) bool { return s.usage[live[i].ID].cpu > s.usage[live[j].ID].cpu })
	if len(live) == 0 {
		ui.Text(c, tr("没有运行中的容器", "Nothing is running")).FontSize(12).TextColor(p.muted)
		return
	}
	ui.Column(c).FillWidth().Children(func() {
		for _, x := range live[:min(5, len(live))] {
			u := s.usage[x.ID]
			b := clickable(c.Key(x.ID)).Label(tr("打开 ", "Open ") + x.Name).FillWidth().Height(36).PaddingX(6).Gap(10).Radius(7).
				AlignItems(ui.Center).Justify(ui.Start)
			if b.Hovered() {
				b.Background(p.hover)
			}
			b.Children(func() {
				dot(c, p, "running")
				cell(c, 0, 1).Children(func() { label(c, x.Name, p.text) })
				spark(c, p, u.hist, 84)
				cell(c, 54, 0).Children(func() { number(c, fmt.Sprintf("%.1f%%", u.cpu), p.text) })
				cell(c, 64, 0).Children(func() { number(c, displaySize(int64(u.memory)), p.muted) })
			})
			if b.Clicked() {
				s.open(containersPage, x.ID)
			}
		}
	})
}

// recent lists the latest container and image events of the last hour with
// rounded semantic status pills.
func (s *desktop) recent(c *ui.Context, p palette) {
	if len(s.events) == 0 {
		ui.Text(c, tr("最近一小时没有事件", "Nothing in the last hour")).FontSize(12).TextColor(p.muted)
		return
	}
	words := map[string]string{"start": tr("启动", "started"), "stop": tr("停止", "stopped"), "die": tr("退出", "exited"),
		"restart": tr("重启", "restarted"), "destroy": tr("删除", "removed"), "pull": tr("拉取", "pulled"), "delete": tr("删除", "deleted"),
		"pause": tr("暂停", "paused"), "unpause": tr("恢复", "resumed"), "oom": tr("内存不足", "out of memory"), "tag": tr("打标签", "tagged")}
	ui.Column(c).FillWidth().Children(func() {
		for i, ev := range s.events[:min(6, len(s.events))] {
			kind := "running"
			switch ev.Action {
			case "die", "oom":
				kind = "failed"
			case "stop", "destroy", "delete":
				kind = "stopped"
			}
			action := words[ev.Action]
			if action == "" {
				action = ev.Action
			}
			ink := stateColor(p, kind)
			bg := p.soft
			if kind != "stopped" {
				bg = ink.Alpha(0.13)
			}
			ui.Row(c.Key(i)).FillWidth().Height(36).PaddingX(6).Gap(10).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(p.line).Children(func() {
				dot(c, p, kind)
				cell(c, 0, 1).Children(func() { label(c, ev.Name, p.text) })
				badgePill(c, action, ink, bg)
				cell(c, 68, 0).Children(func() { number(c, since(s.now, ev.Time), p.muted) })
			})
		}
	})
}
