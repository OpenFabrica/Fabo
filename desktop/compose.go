package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// composeEditor is the Compose file open in a project's Config tab. key
// ties the text to the project and file it was read from, so a read that
// lands after the selection moved is dropped.
type composeEditor struct {
	key, path    string
	text, saved  string
	loaded, busy bool
	problem      string
	fileAt       int
}

// composeProject gathers what a project's members say about the project.
type composeProject struct {
	name                               string
	members                            []container
	running                            int
	services, networks, volumes, ports []string
	workDir, envFile, version          string
	files                              []string
	created                            int64
}

// readProject collects a project's facts from its members' labels and
// settings, each value once, in the members' order.
func readProject(name string, members []container) composeProject {
	pr := composeProject{name: name, members: members}
	seen := map[string]bool{}
	add := func(list *[]string, kind, v string) {
		if v != "" && !seen[kind+v] {
			seen[kind+v] = true
			*list = append(*list, v)
		}
	}
	configs := ""
	for _, x := range members {
		if x.bucket() == "running" {
			pr.running++
		}
		add(&pr.services, "s", x.Service)
		for _, n := range x.Networks {
			add(&pr.networks, "n", n.Network)
		}
		for _, m := range x.Mounts {
			// An anonymous volume's name is a 64-digit ID; its start is enough.
			name := m.Name
			if len(name) == 64 && strings.Trim(name, "0123456789abcdef") == "" {
				name = name[:12]
			}
			add(&pr.volumes, "v", name)
		}
		for _, pt := range x.Ports {
			add(&pr.ports, "p", fmt.Sprintf("%d→%d", pt.Public, pt.Private))
		}
		if pr.created == 0 || (x.Created > 0 && x.Created < pr.created) {
			pr.created = x.Created
		}
		pr.workDir = cmp.Or(pr.workDir, x.WorkDir)
		pr.envFile = cmp.Or(pr.envFile, x.EnvFile)
		pr.version = cmp.Or(pr.version, x.ComposeVersion)
		configs = cmp.Or(configs, x.ConfigFiles)
	}
	for _, f := range strings.Split(configs, ",") {
		if f = strings.TrimSpace(f); f != "" {
			pr.files = append(pr.files, f)
		}
	}
	return pr
}

// composePathError is why a project's Compose file or folder is not read,
// written or opened. Error translates when it is shown, not when made.
type composePathError struct{}

// Error says the label's path is not a local Compose file or folder.
func (composePathError) Error() string {
	return tr("这个项目的标签指向的不是本机上的 .yaml 或 .yml Compose 文件，Fabo 不会读写它。",
		"This project's labels don't point to a local .yaml or .yml Compose file, so Fabo won't read or write it.")
}

// errComposePath is returned for any label path that fails composeFile or
// projectFolder.
var errComposePath error = composePathError{}

// composeLike reports whether a path names a YAML file by its extension.
func composeLike(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".yaml" || ext == ".yml"
}

// remotePath reports whether reading a path makes the system contact
// another host: `\\host\share\x`, `//host/share/x`, `\\?\UNC\…`, a `\\.\`
// device, or the Mac's /net/<host>/… automounts.
func remotePath(f string) bool {
	// macOS mounts another host's exports under /net/<host>/ on first look:
	// checked on the path with `.` and `..` resolved as written (never by
	// looking, which would mount it), in any case (the disk ignores it).
	n := f
	if strings.HasPrefix(f, "/") && !strings.HasPrefix(f, "//") {
		n = path.Clean(f)
	}
	if n = strings.ToLower(n); n == "/net" || strings.HasPrefix(n, "/net/") {
		return true
	}
	w := strings.ReplaceAll(f, "/", `\`)
	if rest, ok := strings.CutPrefix(w, `\\?\`); ok {
		// `\\?\C:\x` is a local drive; any other `\\?\` form is not.
		drive := len(rest) >= 2 && rest[1] == ':' && ('a' <= rest[0]|0x20 && rest[0]|0x20 <= 'z')
		return !drive
	}
	return strings.HasPrefix(w, `\\`)
}

// composeFile is a Compose file Fabo may read into the window and write on
// Save, as it really is: the label names an absolute, local path to a .yaml
// or .yml file that is a regular file once links are followed. The labels
// it comes from are any container's to set, so nothing else is touched.
func composeFile(f string) (string, bool) {
	// The words alone first: a network path is never looked at.
	if !filepath.IsAbs(f) || !composeLike(f) || remotePath(f) {
		return "", false
	}
	real, err := filepath.EvalSymlinks(f)
	if err != nil || remotePath(real) || !composeLike(real) {
		return "", false
	}
	if info, err := os.Stat(real); err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return real, true
}

// composeDir is a project folder from its label: absolute, and a local
// folder once links are followed.
func composeDir(d string) (string, bool) {
	if !filepath.IsAbs(d) || remotePath(d) {
		return "", false
	}
	real, err := filepath.EvalSymlinks(d)
	if err != nil || remotePath(real) {
		return "", false
	}
	if info, err := os.Stat(real); err != nil || !info.IsDir() {
		return "", false
	}
	return real, true
}

// projectFolder is the folder Compose runs in and the folder button opens:
// the working_dir label when it is a local folder (composeDir), else the
// first Compose file's own, as `docker compose -f` alone would take.
func projectFolder(pr composeProject) (string, bool) {
	if dir, ok := composeDir(pr.workDir); ok {
		return dir, true
	}
	if len(pr.files) > 0 {
		if file, ok := composeFile(pr.files[0]); ok {
			return filepath.Dir(file), true
		}
	}
	return "", false
}

// projectDock shows a Compose project: where and how it was brought up,
// what its members share, its Compose file to edit, and the members
// themselves. Its buttons act on all of them.
func (s *desktop) projectDock(c *ui.Context, p palette, name string, members []container) {
	pr := readProject(name, members)
	join := func(list []string) string { return strings.Join(list, ", ") }
	tabs := []string{tr("信息", "Info"), tr("配置", "Config"), fmt.Sprintf(tr("容器 %d", "Containers %d"), len(members)), tr("拓扑", "Topology")}
	s.dockLead = func() { ui.Icon(c, icons["layers"]).Size(15, 15).Shrink(0).TextColor(p.accent) }
	s.dock(c, p, name, func() {
		badgePill(c, "Compose", p.accent, p.accent.Alpha(0.14))
		ui.Text(c, fmt.Sprintf(tr("%d/%d 运行中", "%d/%d running"), pr.running, len(members))).
			Font(mono).FontSize(11.5).FontFeatures("tnum").TextColor(p.muted).SingleLine()
	}, tabs, func() {
		each := func(running bool, act func(container)) {
			for _, x := range members {
				if (x.bucket() == "running") == running {
					act(x)
				}
			}
		}
		if pr.running < len(members) && iconButton(c.Key("start-all"), p, "play", tr("全部启动 ", "Start all in ")+name, false).Clicked() {
			each(false, s.startContainer)
		}
		if pr.running > 0 && iconButton(c.Key("restart-all"), p, "restart", tr("全部重启 ", "Restart all in ")+name, false).Clicked() {
			each(true, s.restartContainer)
		}
		if pr.running > 0 && iconButton(c.Key("stop-all"), p, "stop", tr("全部停止 ", "Stop all in ")+name, false).Clicked() {
			each(true, s.stopContainer)
		}
		if pr.workDir != "" && iconButton(c.Key("open-dir"), p, "folder", tr("打开项目目录", "Open the project folder"), false).Clicked() {
			// The folder comes from a label any container can set: only a
			// local folder is opened, never a network path, nor an app
			// bundle (a folder too, but opening one launches it).
			if dir, ok := projectFolder(pr); ok && !strings.EqualFold(filepath.Ext(dir), ".app") {
				c.OpenURL((&url.URL{Scheme: "file", Path: dir}).String())
			} else {
				s.notices = append(s.notices, errComposePath.Error())
			}
		}
		if s.canPack() && iconButton(c.Key("pack-project"), p, "archive", tr("打包项目", "Pack the project"), s.working["pack"]).Clicked() {
			s.pack(nil, name, name)
		}
		ui.Box(c).Grow(1)
		if iconButton(c.Key("delete-all"), p, "trash", tr("删除项目的全部容器", "Delete the project's containers"), false).Clicked() {
			s.removeContainers(members, fmt.Sprintf(tr("删除 %s 的 %d 个容器？", "Delete the %[2]d containers of %[1]s?"), name, len(members)))
		}
	}, func(tab int) {
		switch tab {
		case 1:
			s.composeConfigTab(c, p, pr)
		case 2:
			s.users(c, p, members)
		case 3:
			s.composeTopologyTab(c, p, pr)
		default:
			keyValues(c, p, compact([]field{
				{tr("状态", "State"), fmt.Sprintf(tr("%d/%d 运行中", "%d/%d running"), pr.running, len(members))},
				{tr("服务", "Compose services"), join(pr.services)},
				{tr("Compose 版本", "Compose version"), pr.version},
				{tr("工作目录", "Directory"), pr.workDir},
				{tr("配置文件", "Config files"), strings.Join(pr.files, "\n")},
				{tr("环境文件", "Environment file"), pr.envFile},
				{tr("网络", "Networks"), join(pr.networks)},
				{tr("卷", "Volumes"), join(pr.volumes)},
				{tr("端口", "Ports"), join(pr.ports)},
				{tr("创建", "Created"), strings.TrimPrefix(since(s.now, pr.created), "—")},
			}))
		}
	})
}

// composeTopologyTab visualizes the Compose project's services, their live
// states, IPs and published ports as clickable cards connected in order.
func (s *desktop) composeTopologyTab(c *ui.Context, p palette, pr composeProject) {
	ui.Scroll(c.Key("compose-topo")).Fill().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Padding(14, 16).Gap(10).Children(func() {
			ui.Column(c.Key("topo-card")).FillWidth().Padding(14).Gap(10).Radius(10).Background(p.card).Border(1, p.line).Children(func() {
				ui.Text(c, tr("拓扑", "Topology")).FontSize(12).FontWeight(600).TextColor(p.sub)
				for i, m := range pr.members {
					x := m
					node := clickable(c.Key("topo-"+x.ID)).Label(tr("打开 ", "Open ")+x.Name).FillWidth().
						Padding(10, 12).Gap(10).Radius(8).Background(p.subPanel).Border(1, p.line).AlignItems(ui.Center).Justify(ui.Start)
					if node.Hovered() {
						node.Border(1, p.accent)
					}
					node.Children(func() {
						dot(c, p, x.bucket())
						ui.Column(c).Grow(1).Width(0).MinWidth(0).Gap(2).Children(func() {
							title := x.Service
							if title == "" {
								title = x.Name
							}
							ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.text).SingleLine()
							ui.Text(c, x.Image).Font(mono).FontSize(11).TextColor(p.muted).SingleLine()
						})
						if len(x.Ports) > 0 {
							badgePill(c, fmt.Sprintf(":%d", x.Ports[0].Public), p.accent, p.accent.Alpha(0.14))
						}
						if len(x.Networks) > 0 && x.Networks[0].IP != "" {
							ui.Text(c, x.Networks[0].IP).Font(mono).FontSize(11).TextColor(p.muted).Shrink(0)
						}
					})
					if node.Clicked() {
						s.selectRow(x.ID)
					}
					if i < len(pr.members)-1 {
						ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
							ui.Icon(c, icons["down"]).Size(13, 13).TextColor(p.muted)
						})
					}
				}
			})
		})
	})
}

// composeConfigTab edits the project's Compose file where it lives. Save
// writes it; Save and apply also runs docker compose up -d, so the
// containers follow what the file now says.
func (s *desktop) composeConfigTab(c *ui.Context, p palette, pr composeProject) {
	if len(pr.files) == 0 {
		note(c, p, tr("这个项目没有记录 Compose 文件。", "This project has no recorded Compose file."))
		return
	}
	at := min(max(s.compose.fileAt, 0), len(pr.files)-1)
	if key := pr.name + "\x00" + pr.files[at]; s.compose.key != key {
		s.loadCompose(key, pr.files[at], at)
	}
	e := &s.compose
	ui.Row(c.Key("compose-file")).FillWidth().Shrink(0).Padding(12, 16, 8).Gap(8).AlignItems(ui.Center).Children(func() {
		if len(pr.files) > 1 {
			names := make([]string, len(pr.files))
			for i, f := range pr.files {
				names[i] = filepath.Base(f)
			}
			if chosen, ok := pick(c.Key("compose-pick"), tr("Compose 文件", "Compose file"), names[at], names); ok {
				for i, n := range names {
					if n == chosen {
						s.compose.fileAt = i
					}
				}
			}
		}
		label(c, e.path, p.muted).Grow(1)
	})
	if e.problem != "" {
		ui.Text(c, e.problem).FontSize(12).LineHeight(1.45).TextColor(p.err).Padding(0, 16, 8)
	}
	if !e.loaded {
		if e.problem == "" {
			note(c, p, tr("正在读取 Compose 文件…", "Reading the Compose file…"))
		}
		return
	}
	ui.TextArea(c.Key("compose-text"), &e.text).Label(tr("Compose 文件", "Compose file")).Font(mono).FontSize(12).
		Grow(1).MinHeight(120).Margin(0, 16).Radius(10)
	changed := e.text != e.saved
	ui.Row(c.Key("compose-actions")).FillWidth().Shrink(0).Padding(10, 16, 16).Gap(8).AlignItems(ui.Center).Children(func() {
		if e.busy {
			label(c, tr("正在应用…", "Applying…"), p.muted)
		}
		ui.Box(c).Grow(1)
		if button(c.Key("compose-revert"), p, tr("还原", "Revert"), "", ghostButton, !changed || e.busy) {
			e.text = e.saved
		}
		if button(c.Key("compose-save"), p, tr("保存", "Save"), "", plainButton, !changed || e.busy) {
			s.saveCompose(pr, false)
		}
		if button(c.Key("compose-apply"), p, tr("保存并应用", "Save and apply"), "", primaryButton, e.busy) {
			s.saveCompose(pr, true)
		}
	})
}

// loadCompose reads one of a project's Compose files off the main thread,
// only when the label names a local Compose file (composeFile).
func (s *desktop) loadCompose(key, path string, at int) {
	s.compose = composeEditor{key: key, path: path, fileAt: at}
	s.run(5*time.Second, func(context.Context) func() {
		var data []byte
		err := errComposePath
		if real, ok := composeFile(path); ok {
			data, err = os.ReadFile(real)
		}
		return func() {
			if s.compose.key != key {
				return
			}
			if errors.Is(err, errComposePath) {
				s.compose.problem = err.Error()
				return
			}
			if err != nil {
				// The path is on screen already; say only what failed.
				var pathErr *fs.PathError
				if errors.As(err, &pathErr) {
					err = pathErr.Err
				}
				s.compose.problem = fmt.Sprintf(tr("读不到 %s：%v", "Could not read %s: %v"), filepath.Base(path), err)
				return
			}
			s.compose.text, s.compose.saved, s.compose.loaded = string(data), string(data), true
		}
	})
}

// saveCompose writes the edited file, keeping its permissions, and with
// apply brings the project up again from all of its files. The path is
// checked again as it is written: it may have changed since it was read.
func (s *desktop) saveCompose(pr composeProject, apply bool) {
	e := &s.compose
	key, path, text := e.key, e.path, e.text
	e.busy, e.problem = true, ""
	s.run(10*time.Minute, func(ctx context.Context) func() {
		err := errComposePath
		if real, ok := composeFile(path); ok {
			mode := os.FileMode(0o644)
			if info, statErr := os.Stat(real); statErr == nil {
				mode = info.Mode().Perm()
			}
			err = os.WriteFile(real, []byte(text), mode)
		}
		if err == nil && apply {
			err = composeUp(ctx, pr)
		}
		return func() {
			if s.compose.key == key {
				s.compose.busy = false
				if err == nil {
					s.compose.saved = text
				} else {
					s.compose.problem = err.Error()
				}
			}
			done := tr("已保存 ", "Saved ") + filepath.Base(path)
			if apply {
				done = tr("已应用 ", "Applied ") + pr.name
			}
			s.settle(err, done)
		}
	})
}

// composeUp runs Compose's up -d for a project from its directory against
// the window's own engine, named by DOCKER_HOST so that no docker context
// or plugin setting of the user's is needed. Every file and the folder come
// from labels, so each must be a local one first.
func composeUp(ctx context.Context, pr composeProject) error {
	args := []string{"-p", pr.name}
	if len(pr.files) == 0 {
		return errComposePath
	}
	for _, f := range pr.files {
		if _, ok := composeFile(f); !ok {
			return errComposePath
		}
		args = append(args, "-f", f)
	}
	dir, ok := projectFolder(pr)
	if !ok {
		return errComposePath
	}
	args = append(args, "up", "-d")
	tool, err := composeCLI()
	if err != nil {
		return err
	}
	if filepath.Base(tool) == "docker" || filepath.Base(tool) == "docker.exe" {
		args = append([]string{"compose"}, args...)
	}
	cmd := exec.CommandContext(ctx, tool, args...)
	hideConsole(cmd)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "DOCKER_HOST="+engineHost())
	out, err := cmd.CombinedOutput()
	if err != nil {
		// The last lines of Compose's output say what went wrong.
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		reason := strings.Join(lines[max(0, len(lines)-3):], "\n")
		return fmt.Errorf("docker compose up: %s", cmp.Or(reason, err.Error()))
	}
	return nil
}

// composeCLI finds a program that runs Compose: the Compose plugin itself,
// which also runs on its own, from this installation, the user's docker
// configuration or the usual plugin places; else docker, for its compose
// command. An app started from the Finder has a short PATH, so the usual
// install places are tried after it.
func composeCLI() (string, error) {
	home, _ := os.UserHomeDir()
	exe, _ := os.Executable()
	config := os.Getenv("DOCKER_CONFIG")
	if config == "" {
		config = filepath.Join(home, ".docker")
	}
	dirs := []string{filepath.Join(filepath.Dir(exe), "../Resources/bin/cli-plugins"), filepath.Join(config, "cli-plugins")}
	if data, err := os.ReadFile(filepath.Join(config, "config.json")); err == nil {
		var settings struct{ CliPluginsExtraDirs []string }
		if json.Unmarshal(data, &settings) == nil {
			dirs = append(dirs, settings.CliPluginsExtraDirs...)
		}
	}
	dirs = append(dirs, "/usr/local/lib/docker/cli-plugins", "/opt/homebrew/lib/docker/cli-plugins", "/usr/libexec/docker/cli-plugins",
		"/usr/lib/docker/cli-plugins", "/Applications/Docker.app/Contents/Resources/cli-plugins")
	for _, dir := range dirs {
		if path, err := exec.LookPath(filepath.Join(dir, "docker-compose")); err == nil {
			return path, nil
		}
	}
	if path, err := exec.LookPath("docker-compose"); err == nil {
		return path, nil
	}
	for _, dir := range []string{"", "/usr/local/bin", "/opt/homebrew/bin", filepath.Join(home, ".fabo/bin"), filepath.Join(home, ".docker/bin"),
		filepath.Join(filepath.Dir(exe), "../Resources/bin"), "/Applications/Docker.app/Contents/Resources/bin"} {
		if path, err := exec.LookPath(filepath.Join(dir, "docker")); err == nil {
			return path, nil
		}
	}
	return "", errors.New(tr("找不到 docker 命令，无法应用 Compose 文件", "The docker command was not found, so the Compose file cannot be applied"))
}
