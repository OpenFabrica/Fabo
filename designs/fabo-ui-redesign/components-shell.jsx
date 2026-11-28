const { useState, useEffect, useRef } = React;

function DropdownMenu({ triggerIcon = 'more', triggerTitle = '更多操作', items = [] }) {
  const [open, setOpen] = useState(false);
  const wrapRef = useRef(null);

  useEffect(() => {
    if (!open) return;
    const onDown = (e) => {
      if (wrapRef.current && !wrapRef.current.contains(e.target)) setOpen(false);
    };
    window.addEventListener('mousedown', onDown);
    return () => window.removeEventListener('mousedown', onDown);
  }, [open]);

  return (
    <div className="menu-wrap" ref={wrapRef} onClick={(e) => e.stopPropagation()}>
      <button
        type="button"
        className={`icon-btn ${open ? 'active' : ''}`}
        title={triggerTitle}
        onClick={() => setOpen((v) => !v)}
      >
        <Icon name={triggerIcon} size={14} />
      </button>
      {open && (
        <div className="menu-popup">
          {items.map((it, idx) =>
            it.sep ? (
              <div key={idx} className="menu-sep"></div>
            ) : (
              <button
                key={idx}
                type="button"
                className={`menu-item ${it.danger ? 'danger' : ''}`}
                disabled={it.disabled}
                onClick={() => {
                  setOpen(false);
                  it.run && it.run();
                }}
              >
                {it.icon && <Icon name={it.icon} size={13} />}
                <span>{it.label}</span>
              </button>
            )
          )}
        </div>
      )}
    </div>
  );
}

function InteractiveTerminal({ prompt = 'mike@fabo ~ %', initialLines = [] }) {
  const [lines, setLines] = useState(
    initialLines.length
      ? initialLines
      : [
          'Fabo Shell (Ghostty Renderer · Go Engine v0.6.0)',
          '输入 help 查看可用演示命令（支持 fabo ps / docker ps / uname -a / ls / clear）',
        ]
  );
  const [cmd, setCmd] = useState('');
  const outRef = useRef(null);

  useEffect(() => {
    if (outRef.current) outRef.current.scrollTop = outRef.current.scrollHeight;
  }, [lines]);

  const handleSubmit = (e) => {
    e.preventDefault();
    const raw = cmd.trim();
    if (!raw) return;
    if (raw === 'clear') {
      setLines([]);
      setCmd('');
      return;
    }
    let reply = '';
    if (raw === 'help') {
      reply = '可用命令: fabo ps | docker ps | uname -a | ls | whoami | uptime | fabo share 3000 | clear';
    } else if (raw === 'fabo ps' || raw === 'docker ps') {
      reply =
        'CONTAINER ID   IMAGE                                COMMAND              STATUS          PORTS\n' +
        'a19f02c48d11   node:22-bookworm                     "pnpm dev"           Up 3 hours      0.0.0.0:3000->3000/tcp\n' +
        '7c21e09b1a04   ghcr.io/openfabrica/shop-api:v2.4    "/usr/local/bin/api" Up 3 hours      0.0.0.0:8080->8080/tcp\n' +
        '9e44b18c0f22   postgres:16-alpine                   "postgres"           Up 3 hours      0.0.0.0:5432->5432/tcp\n' +
        '4b11a8f2c003   redis:7.4-alpine                     "redis-server"       Up 2 days       0.0.0.0:6379->6379/tcp';
    } else if (raw === 'uname -a') {
      reply = 'Linux fabo-vm 6.12.14-fabo #1 SMP PREEMPT aarch64 GNU/Linux (Rosetta 2 amd64 enabled)';
    } else if (raw === 'ls' || raw === 'ls -la') {
      reply = 'drwxr-xr-x  compose.yaml   Dockerfile   go.mod   pkg/   cmd/   migrations/';
    } else if (raw === 'whoami') {
      reply = 'mike (uid=501, gid=20, sudo nopasswd)';
    } else if (raw === 'uptime') {
      reply = '21:38:14 up 1 day, 4:52,  load average: 0.42, 0.38, 0.31';
    } else if (raw.startsWith('fabo share')) {
      reply = 'Tunnel live → https://preview-84a2.fabo.sh  (ALPN fabo-share/1 · 24ms)';
    } else {
      reply = `zsh: executed "${raw}" (exit 0)`;
    }
    setLines((prev) => [...prev, `${prompt} ${raw}`, reply]);
    setCmd('');
  };

  return (
    <div className="term-surface">
      <div className="term-output" ref={outRef}>
        {lines.map((line, i) => (
          <div key={i} style={{ marginBottom: 2 }}>{line}</div>
        ))}
      </div>
      <form className="term-input-row" onSubmit={handleSubmit}>
        <span className="term-prompt">{prompt}</span>
        <input
          className="term-input"
          value={cmd}
          onChange={(e) => setCmd(e.target.value)}
          placeholder="输入命令并回车…"
          spellCheck={false}
        />
      </form>
    </div>
  );
}

function TitleStrip({
  sidebarFolded,
  onToggleSidebar,
  onOpenPalette,
  drawerOpen,
  onToggleDrawer,
  page,
  onNavigate,
  theme,
  onToggleTheme,
  engineState,
  engineCpu,
  engineMemUsed,
  engineMemTotal,
}) {
  return (
    <header className="title-strip">
      <div className="traffic-lights" aria-hidden="true">
        <span className="tl-dot tl-red"></span>
        <span className="tl-dot tl-yellow"></span>
        <span className="tl-dot tl-green"></span>
      </div>

      <button
        type="button"
        className="icon-btn"
        title={sidebarFolded ? '展开侧栏 (⌘B)' : '收起侧栏 (⌘B)'}
        onClick={onToggleSidebar}
      >
        <Icon name="sidebar" size={15} />
      </button>

      <div className="strip-brand">
        <img src="assets/fabo-mark.png" alt="Fabo" />
        <span className="strip-brand-name">Fabo</span>
        <span className="strip-brand-badge">v0.6</span>
      </div>

      {sidebarFolded && (
        <div style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12, color: 'var(--muted)' }} className="mono">
          <span className={`status-dot ${engineState === 'running' ? 'running' : 'stopped'}`} style={{ width: 7, height: 7 }}></span>
          <span>Linux VM · {engineState === 'running' ? `${engineCpu}% · ${engineMemUsed}/${engineMemTotal} GB` : '已停止'}</span>
        </div>
      )}

      <div className="strip-spacer"></div>

      <button type="button" className="cmd-trigger" onClick={onOpenPalette}>
        <Icon name="search" size={14} />
        <span className="cmd-trigger-text">搜索容器、镜像、构建或执行命令…</span>
        <span className="kbd">⌘K</span>
      </button>

      <div className="strip-spacer"></div>

      <div className="strip-actions">
        <button
          type="button"
          className={`icon-btn ${drawerOpen ? 'active' : ''}`}
          title="切换底部终端面板 (⌃`)"
          onClick={onToggleDrawer}
        >
          <Icon name="panelBottom" size={15} />
        </button>
        <button
          type="button"
          className="icon-btn"
          title={theme === 'dark' ? '切换浅色主题' : '切换深色主题'}
          onClick={onToggleTheme}
        >
          <Icon name={theme === 'dark' ? 'sun' : 'moon'} size={15} />
        </button>
        <button
          type="button"
          className={`icon-btn ${page === 'terminal' ? 'active' : ''}`}
          title="独立终端工作区"
          onClick={() => onNavigate('terminal')}
        >
          <Icon name="terminal" size={15} />
        </button>
        <button
          type="button"
          className={`icon-btn ${page === 'settings' ? 'active' : ''}`}
          title="设置"
          onClick={() => onNavigate('settings')}
        >
          <Icon name="settings" size={15} />
        </button>
      </div>
    </header>
  );
}

function GroupedSidebar({
  folded,
  page,
  onNavigate,
  counts,
  k8sRunning,
  engineState,
  onToggleEngine,
  engineCpu,
  engineMemUsed,
  engineMemTotal,
}) {
  const [vmExpanded, setVmExpanded] = useState(true);
  const dotClass = engineState === 'running' ? 'running' : engineState === 'busy' ? 'busy' : 'stopped';
  const stateLabel = engineState === 'running' ? '运行中' : engineState === 'busy' ? '切换中…' : '已停止';

  return (
    <aside className={`sidebar ${folded ? 'folded' : ''}`}>
      <div className="sidebar-scroll">
        {NAV_GROUPS.map((group, idx) => (
          <div key={group.id} className="nav-group">
            {!folded ? (
              <div className="nav-group-label">
                <span>{group.label}</span>
              </div>
            ) : (
              idx > 0 && <div className="nav-divider"></div>
            )}

            {group.items.map((item) => {
              const isActive = page === item.id;
              const badge = counts[item.id];
              return (
                <button
                  key={item.id}
                  type="button"
                  className={`nav-item ${isActive ? 'active' : ''}`}
                  title={folded ? item.label : undefined}
                  onClick={() => onNavigate(item.id)}
                >
                  <span className="nav-icon">
                    <Icon name={item.icon} size={16} />
                  </span>
                  {!folded && (
                    <>
                      <span className="nav-label">{item.label}</span>
                      {item.id === 'kubernetes' ? (
                        <span className={`status-dot ${k8sRunning ? 'running' : 'stopped'}`}></span>
                      ) : badge !== undefined && badge !== '' ? (
                        <span
                          className={`nav-badge ${
                            item.id === 'containers' || item.id === 'share'
                              ? 'live'
                              : item.id === 'builds' && counts.buildRunning
                              ? 'warn'
                              : ''
                          }`}
                        >
                          {badge}
                        </span>
                      ) : null}
                    </>
                  )}
                </button>
              );
            })}
          </div>
        ))}
      </div>

      {!folded ? (
        <div className="engine-card">
          <button type="button" className="engine-card-head" onClick={() => setVmExpanded((v) => !v)}>
            <span className={`status-dot ${dotClass}`}></span>
            <span className="engine-card-title">Linux 虚拟机</span>
            <span className="engine-card-state">{stateLabel}</span>
            <Icon name={vmExpanded ? 'down' : 'chevron'} size={12} style={{ color: 'var(--muted)' }} />
          </button>

          {vmExpanded && (
            <div className="engine-metrics">
              <div className="engine-metric-row">
                <span>版本</span>
                <strong>v0.6.0</strong>
              </div>
              <div className="engine-metric-row">
                <span>CPU</span>
                <strong>{engineState === 'running' ? `${engineCpu}% · 6 核` : '—'}</strong>
              </div>
              <div className="engine-metric-row">
                <span>动态内存</span>
                <strong>{engineState === 'running' ? `${engineMemUsed} / ${engineMemTotal} GB` : '0 GB'}</strong>
              </div>
              <div className="meter">
                <div
                  className="meter-fill"
                  style={{ width: engineState === 'running' ? `${(engineMemUsed / engineMemTotal) * 100}%` : '0%' }}
                ></div>
              </div>
              <button
                type="button"
                className={`btn btn-sm ${engineState === 'running' ? 'btn-plain' : 'btn-primary'}`}
                style={{ width: '100%', marginTop: 2 }}
                onClick={onToggleEngine}
                disabled={engineState === 'busy'}
              >
                <Icon name={engineState === 'running' ? 'power' : 'play'} size={12} />
                <span>{engineState === 'running' ? '停止虚拟机' : '启动虚拟机'}</span>
              </button>
            </div>
          )}
        </div>
      ) : (
        <button
          type="button"
          className="icon-btn"
          title={`Linux 虚拟机 · ${stateLabel}`}
          onClick={onToggleEngine}
          style={{ marginTop: 8 }}
        >
          <span className={`status-dot ${dotClass}`}></span>
        </button>
      )}
    </aside>
  );
}

function BottomTerminalDrawer({ open, onClose, tabs, activeTabId, onSelectTab, onAddTab, onCloseTab, split, onToggleSplit }) {
  if (!open) return null;
  const activeTab = tabs.find((t) => t.id === activeTabId) || tabs[0];
  const secondaryTab = tabs.find((t) => t.id !== activeTab.id) || tabs[0];

  return (
    <section className="bottom-drawer" aria-label="底部终端面板">
      <div className="drawer-header">
        <div className="drawer-tabs">
          {tabs.map((tab) => (
            <button
              key={tab.id}
              type="button"
              className={`drawer-tab ${tab.id === activeTab.id ? 'active' : ''}`}
              onClick={() => onSelectTab(tab.id)}
            >
              <Icon name={tab.icon || 'terminal'} size={12} />
              <span>{tab.title}</span>
              {tabs.length > 1 && (
                <span
                  onClick={(e) => {
                    e.stopPropagation();
                    onCloseTab(tab.id);
                  }}
                  style={{ display: 'inline-flex', opacity: 0.7 }}
                >
                  <Icon name="x" size={11} />
                </span>
              )}
            </button>
          ))}
          <button type="button" className="icon-btn" title="新建宿主终端标签" onClick={onAddTab} style={{ width: 24, height: 24, color: '#94a3b8' }}>
            <Icon name="plus" size={13} />
          </button>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
          <button
            type="button"
            className={`icon-btn ${split ? 'active' : ''}`}
            title="横向分屏"
            onClick={onToggleSplit}
            style={{ width: 24, height: 24, color: split ? 'var(--accent)' : '#94a3b8' }}
          >
            <Icon name="split" size={13} />
          </button>
          <button type="button" className="icon-btn" title="收起面板 (⌃`)" onClick={onClose} style={{ width: 24, height: 24, color: '#94a3b8' }}>
            <Icon name="x" size={13} />
          </button>
        </div>
      </div>

      <div className={`drawer-split ${split ? 'split-2' : ''}`}>
        <InteractiveTerminal key={activeTab.id} prompt={activeTab.prompt} initialLines={activeTab.lines} />
        {split && (
          <InteractiveTerminal
            key={`split-${secondaryTab.id}`}
            prompt="fabo-events ~ %"
            initialLines={[
              '[21:04:19] container start  shop-api (172.18.0.12)',
              '[21:05:02] buildx history   shop-api:v2.4 completed in 14.2s',
              '[21:05:18] share tunnel     https://shop-demo.fabo.sh 200 OK (18ms)',
              '[21:06:01] vm balloon       target 3.6 GiB (PSI 0.0%)',
            ]}
          />
        )}
      </div>
    </section>
  );
}

function StatusBar({
  dockerContext,
  onSwitchContext,
  engineState,
  runningCount,
  shareCount,
  drawerOpen,
  onToggleDrawer,
  onNavigate,
}) {
  return (
    <footer className="status-bar">
      <div className="status-group">
        <button type="button" className="status-item clickable mono" onClick={onSwitchContext} title="点击切换 Docker Context">
          <span className={`status-dot ${engineState === 'running' ? 'running' : 'stopped'}`} style={{ width: 6, height: 6 }}></span>
          <span>docker → {dockerContext}</span>
        </button>
        <span className="status-item mono">Rosetta amd64</span>
        <button type="button" className="status-item clickable" onClick={() => onNavigate('containers')}>
          <span>{runningCount} 个容器运行中</span>
        </button>
      </div>

      <div className="status-group">
        {shareCount > 0 && (
          <button type="button" className="status-item clickable" onClick={() => onNavigate('share')}>
            <Icon name="globe" size={12} style={{ color: 'var(--ok)' }} />
            <span>{shareCount} 个公网共享在线</span>
          </button>
        )}
        <button
          type="button"
          className="status-item clickable"
          onClick={onToggleDrawer}
          style={{ color: drawerOpen ? 'var(--accent)' : undefined }}
        >
          <Icon name="terminal" size={12} />
          <span>终端面板</span>
          <span className="kbd" style={{ height: 16, fontSize: 10 }}>⌃`</span>
        </button>
      </div>
    </footer>
  );
}

function CommandPalette({ open, onClose, containers, images, onNavigate, onSelectContainer, onSelectImage, onAction }) {
  const [query, setQuery] = useState('');
  const [idx, setIdx] = useState(0);
  const inputRef = useRef(null);

  useEffect(() => {
    if (open) {
      setQuery('');
      setIdx(0);
      setTimeout(() => inputRef.current && inputRef.current.focus(), 20);
    }
  }, [open]);

  if (!open) return null;

  const q = query.trim().toLowerCase();
  const entries = [
    ...NAV_GROUPS.flatMap((g) =>
      g.items.map((it) => ({
        id: `nav-${it.id}`, icon: it.icon, label: `前往 · ${it.label}`, sub: g.label, run: () => onNavigate(it.id),
      }))
    ),
    { id: 'nav-settings', icon: 'settings', label: '前往 · 设置', sub: '外观与引擎', run: () => onNavigate('settings') },
    ...containers.map((c) => ({
      id: `c-${c.id}`, icon: 'box', label: `容器 · ${c.name}`, sub: `${c.state === 'running' ? '运行中' : c.state} · ${c.image}`, run: () => onSelectContainer(c.id),
    })),
    ...images.map((im) => ({
      id: `img-${im.id}`, icon: 'layers', label: `镜像 · ${im.repo}:${im.tag}`, sub: `${im.sizeMB} MB`, run: () => onSelectImage(im.id),
    })),
    { id: 'act-run', icon: 'plus', label: '运行新容器…', sub: '操作', run: () => onAction('openRun') },
    { id: 'act-pull', icon: 'download', label: '拉取新镜像…', sub: '操作', run: () => onAction('openPull') },
    { id: 'act-term', icon: 'panelBottom', label: '切换底部终端面板', sub: '⌃`', run: () => onAction('toggleDrawer') },
    { id: 'act-theme', icon: 'sun', label: '切换深色 / 浅色外观', sub: '外观', run: () => onAction('toggleTheme') },
    { id: 'act-cleanup', icon: 'trash', label: '清理未使用的数据（容器、镜像、缓存）', sub: '磁盘', run: () => onAction('cleanup') },
  ].filter((e) => !q || `${e.label} ${e.sub}`.toLowerCase().includes(q));

  const safeIdx = Math.min(idx, Math.max(0, entries.length - 1));

  const onKeyDown = (e) => {
    if (e.key === 'Escape') onClose();
    if (e.key === 'ArrowDown') { e.preventDefault(); setIdx((i) => Math.min(entries.length - 1, i + 1)); }
    if (e.key === 'ArrowUp') { e.preventDefault(); setIdx((i) => Math.max(0, i - 1)); }
    if (e.key === 'Enter' && entries[safeIdx]) { entries[safeIdx].run(); onClose(); }
  };

  return (
    <div className="backdrop" onClick={onClose}>
      <div className="cmd-modal" onClick={(e) => e.stopPropagation()} onKeyDown={onKeyDown}>
        <div className="cmd-input-wrap">
          <Icon name="search" size={16} style={{ color: 'var(--muted)' }} />
          <input
            ref={inputRef}
            className="cmd-input"
            value={query}
            onChange={(e) => { setQuery(e.target.value); setIdx(0); }}
            placeholder="输入页面名、容器名、镜像或快捷命令…"
          />
          <span className="kbd">ESC</span>
        </div>
        <div className="cmd-list">
          {entries.length === 0 ? (
            <div style={{ padding: '24px 12px', textAlign: 'center', color: 'var(--muted)', fontSize: 12.5 }}>
              没有匹配的页面或命令
            </div>
          ) : (
            entries.slice(0, 12).map((item, i) => (
              <button
                key={item.id}
                type="button"
                className={`cmd-item ${i === safeIdx ? 'highlighted' : ''}`}
                onMouseEnter={() => setIdx(i)}
                onClick={() => { item.run(); onClose(); }}
              >
                <Icon name={item.icon} size={15} />
                <span>{item.label}</span>
                <span className="cmd-item-sub">{item.sub}</span>
              </button>
            ))
          )}
        </div>
      </div>
    </div>
  );
}

Object.assign(window, {
  DropdownMenu,
  InteractiveTerminal,
  TitleStrip,
  GroupedSidebar,
  BottomTerminalDrawer,
  StatusBar,
  CommandPalette,
});
