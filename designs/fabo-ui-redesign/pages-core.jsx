const { useState } = React;

/* ==========================================================================
   1. OVERVIEW PAGE (Bento Telemetry + Resource Tiles + Compose Quick Control)
   ========================================================================== */
function OverviewPage({
  containers,
  images,
  volumes,
  networks,
  builds,
  events,
  engineState,
  onNavigate,
  onSelectContainer,
  onStackAction,
  onOpenCleanup,
}) {
  const running = containers.filter((c) => c.state === 'running');
  const failed = containers.filter((c) => c.state === 'failed');
  const totalCpu = running.reduce((s, c) => s + c.cpu, 0).toFixed(1);
  const totalMemGB = (running.reduce((s, c) => s + c.memMB, 0) / 1024 + 1.85).toFixed(1);
  const totalImgGB = (images.reduce((s, i) => s + i.sizeMB, 0) / 1024).toFixed(2);

  const stacks = ['shop-platform', 'observability'].map((name) => {
    const members = containers.filter((c) => c.project === name);
    const up = members.filter((c) => c.state === 'running').length;
    return { name, members, up };
  });

  const diskParts = [
    { label: '镜像', gb: 8.4, color: 'var(--accent)' },
    { label: '卷数据', gb: 6.9, color: 'var(--ok)' },
    { label: '构建缓存', gb: 4.6, color: 'var(--warn)' },
    { label: '容器层', gb: 1.9, color: 'var(--muted)' },
  ];
  const diskTotal = diskParts.reduce((s, p) => s + p.gb, 0);

  return (
    <div className="page-column" data-screen-label="Overview">
      <div className="page-head">
        <div className="page-head-left">
          <h1 className="page-title">概览</h1>
          <span className="page-summary mono">
            {engineState === 'running' ? 'Linux VM 运行中 · Apple Silicon (Rosetta 2)' : 'Linux VM 已停止'}
          </span>
        </div>
        <div className="page-head-actions">
          <button type="button" className="btn btn-plain" onClick={onOpenCleanup}>
            <Icon name="trash" size={14} />
            <span>清理</span>
          </button>
          <button type="button" className="btn btn-primary" onClick={() => onNavigate('containers')}>
            <Icon name="box" size={14} />
            <span>管理容器</span>
          </button>
        </div>
      </div>

      <div className="scroll-body">
        {/* 4 Core Resource Tiles (Preserves Containers / Images / Volumes / Networks links) */}
        <div className="kpi-grid">
          <div className="panel-card" onClick={() => onNavigate('containers')} style={{ cursor: 'pointer' }}>
            <div className="panel-card-head">
              <span className="panel-card-title"><Icon name="box" size={14} />容器</span>
              {failed.length > 0 ? <span className="pill pill-err">{failed.length} 异常</span> : <span className="pill pill-ok">运行中</span>}
            </div>
            <div className="kpi-value mono">{running.length} <span style={{ fontSize: 13, fontWeight: 500, color: 'var(--muted)' }}>/ {containers.length}</span></div>
            <div className="kpi-sub">
              <span>{stacks.length} 个 Compose 项目</span>
              <span style={{ color: 'var(--ok)' }}>本地 HTTPS</span>
            </div>
          </div>

          <div className="panel-card" onClick={() => onNavigate('images')} style={{ cursor: 'pointer' }}>
            <div className="panel-card-head">
              <span className="panel-card-title"><Icon name="layers" size={14} />镜像</span>
              <span className="pill pill-accent mono">{totalImgGB} GB</span>
            </div>
            <div className="kpi-value mono">{images.length}</div>
            <div className="kpi-sub">
              <span>Grype 安全扫描</span>
              <span>{builds.length} 条构建</span>
            </div>
          </div>

          <div className="panel-card" onClick={() => onNavigate('volumes')} style={{ cursor: 'pointer' }}>
            <div className="panel-card-head">
              <span className="panel-card-title"><Icon name="cylinder" size={14} />卷</span>
              <span className="pill pill-muted">local</span>
            </div>
            <div className="kpi-value mono">{volumes.length}</div>
            <div className="kpi-sub">
              <span>{volumes.filter((v) => v.usedBy.length > 0).length} 个使用中</span>
              <span>{volumes.filter((v) => v.usedBy.length === 0).length} 个空闲</span>
            </div>
          </div>

          <div className="panel-card" onClick={() => onNavigate('networks')} style={{ cursor: 'pointer' }}>
            <div className="panel-card-head">
              <span className="panel-card-title"><Icon name="network" size={14} />网络</span>
              <span className="pill pill-muted">bridge</span>
            </div>
            <div className="kpi-value mono">{networks.length}</div>
            <div className="kpi-sub">
              <span>172.18–31 /20 分配</span>
              <span>别名 DNS</span>
            </div>
          </div>
        </div>

        {/* CPU + Dynamic Memory & Sparse Disk Breakdown */}
        <div className="bento-2col">
          <div className="panel-card">
            <div className="panel-card-head">
              <span className="panel-card-title">CPU 与动态气球内存</span>
              <span className="mono" style={{ fontSize: 12, color: 'var(--muted)' }}>
                {engineState === 'running' ? `${totalCpu}% · 6 核` : '已停止'}
              </span>
            </div>
            <AreaChart data={ENGINE_CPU_HISTORY} height={96} />
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6, paddingTop: 6, borderTop: '1px solid var(--line)' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12 }}>
                <span style={{ color: 'var(--sub)' }}>动态内存（PSI 压力正常）</span>
                <span className="mono" style={{ fontWeight: 600 }}>{engineState === 'running' ? `${totalMemGB} / 8.0 GB` : '0 / 8.0 GB'}</span>
              </div>
              <div className="meter" style={{ height: 6 }}>
                <div className="meter-fill" style={{ width: engineState === 'running' ? `${(parseFloat(totalMemGB) / 8) * 100}%` : '0%' }}></div>
              </div>
            </div>
          </div>

          <div className="panel-card">
            <div className="panel-card-head">
              <span className="panel-card-title">磁盘 (data.img 稀疏盘)</span>
              <button type="button" className="btn btn-plain btn-sm" onClick={onOpenCleanup}>清理未使用</button>
            </div>
            <div className="mono" style={{ fontSize: 13, fontWeight: 600 }}>
              {diskTotal.toFixed(1)} GB <span style={{ color: 'var(--muted)', fontWeight: 400 }}>/ 128 GB 上限</span>
            </div>
            <div className="meter" style={{ height: 10, borderRadius: 5 }}>
              {diskParts.map((part) => (
                <div key={part.label} style={{ width: `${(part.gb / diskTotal) * 100}%`, background: part.color, height: '100%' }}></div>
              ))}
            </div>
            <div className="disk-legend">
              {diskParts.map((part) => (
                <div key={part.label} className="disk-legend-item">
                  <span className="disk-swatch" style={{ background: part.color }}></span>
                  <span style={{ flex: 1 }}>{part.label}</span>
                  <span className="mono" style={{ color: 'var(--text)', fontWeight: 500 }}>{part.gb.toFixed(1)} GB</span>
                </div>
              ))}
            </div>
          </div>
        </div>

        {/* Compose Stacks + Busiest & Recent Events */}
        <div className="bento-2col">
          <div className="panel-card">
            <div className="panel-card-head">
              <span className="panel-card-title">Compose 编排与占用最高</span>
              <button type="button" className="btn btn-ghost btn-sm" onClick={() => onNavigate('containers')}>全部容器</button>
            </div>
            <div className="stack-quick-grid">
              {stacks.map((st) => (
                <div key={st.name} className="stack-quick-card" onClick={() => onSelectContainer(`stack:${st.name}`)}>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6 }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 7, fontWeight: 600 }}>
                      <span className={`status-dot ${st.up > 0 ? 'running' : 'stopped'}`}></span>
                      <span>{st.name}</span>
                    </div>
                    <div style={{ display: 'flex', gap: 2 }} onClick={(e) => e.stopPropagation()}>
                      <button type="button" className="icon-btn" title="重启项目" onClick={() => onStackAction(st.name, 'restart')} style={{ width: 24, height: 24 }}>
                        <Icon name="restart" size={13} />
                      </button>
                      <button type="button" className="icon-btn" title={st.up > 0 ? '停止项目' : '启动项目'} onClick={() => onStackAction(st.name, st.up > 0 ? 'stop' : 'start')} style={{ width: 24, height: 24 }}>
                        <Icon name={st.up > 0 ? 'stop' : 'play'} size={13} />
                      </button>
                    </div>
                  </div>
                  <div className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }}>
                    {st.up}/{st.members.length} 运行中 · {st.members.map((m) => m.service).join(' → ')}
                  </div>
                </div>
              ))}
            </div>
            <div style={{ marginTop: 2, display: 'flex', flexDirection: 'column', gap: 2 }}>
              {[...running].sort((a, b) => b.cpu - a.cpu).slice(0, 5).map((c) => (
                <button key={c.id} type="button" className="table-row" style={{ borderBottom: 'none', minHeight: 35, width: '100%' }} onClick={() => onSelectContainer(c.id)}>
                  <span className="status-dot running"></span>
                  <span className="cell-grow cell-name" style={{ textAlign: 'left' }}>{c.name}</span>
                  <Sparkline data={c.cpuHist} width={64} height={16} />
                  <span className="mono" style={{ width: 52, textAlign: 'right', fontSize: 12 }}>{c.cpu.toFixed(1)}%</span>
                  <span className="mono" style={{ width: 62, textAlign: 'right', fontSize: 12, color: 'var(--muted)' }}>{c.memMB} MB</span>
                </button>
              ))}
            </div>
          </div>

          <div className="panel-card">
            <div className="panel-card-head">
              <span className="panel-card-title">最近事件</span>
              <span className="mono" style={{ fontSize: 11, color: 'var(--muted)' }}>最近 1 小时</span>
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 4 }}>
              {events.map((ev) => (
                <div key={ev.id} style={{ display: 'flex', alignItems: 'center', gap: 9, padding: '7px 6px', borderBottom: '1px solid var(--line)' }}>
                  <span className={`status-dot ${ev.kind}`}></span>
                  <span className="cell-grow mono" style={{ fontSize: 12.5, fontWeight: 500 }}>{ev.name}</span>
                  <span className={`pill ${ev.kind === 'running' ? 'pill-ok' : ev.kind === 'failed' ? 'pill-err' : 'pill-muted'}`}>{ev.action}</span>
                  <span style={{ fontSize: 11.5, color: 'var(--muted)', width: 58, textAlign: 'right' }}>{ev.time}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

/* ==========================================================================
   2. CONTAINERS & COMPOSE PAGE (100% Existing Features + Upgraded Dock)
   ========================================================================== */
function ContainerDetailDock({
  selectedId,
  containers,
  shares,
  onClose,
  maximized,
  onToggleMaximize,
  onContainerAction,
  onStackAction,
  onSaveContainerConfig,
  onOpenInDrawer,
  onDebugPort,
  onCreateShare,
  onSelectContainer,
  onNotify,
}) {
  const [tab, setTab] = useState('info');
  const [logFilter, setLogFilter] = useState('');
  const [logLevel, setLogLevel] = useState('ALL');
  const [logFollow, setLogFollow] = useState(true);
  const [clearedLogsFor, setClearedLogsFor] = useState({});
  const [curPath, setCurPath] = useState('');
  const [previewFile, setPreviewFile] = useState(null);
  const [domainDraft, setDomainDraft] = useState('');
  const [envDraft, setEnvDraft] = useState([]);
  const [portDraft, setPortDraft] = useState([]);
  const [draftFor, setDraftFor] = useState('');
  const [composeDrafts, setComposeDrafts] = useState({});

  const isStack = selectedId && selectedId.startsWith('stack:');
  const stackName = isStack ? selectedId.slice(6) : '';
  const container = !isStack ? containers.find((c) => c.id === selectedId) : null;

  if (!isStack && !container) return null;

  if (container && draftFor !== container.id) {
    setDraftFor(container.id);
    setDomainDraft(container.domain || '');
    setEnvDraft(container.env.map((x) => ({ ...x })));
    setPortDraft(container.ports.map((x) => ({ ...x })));
    const roots = Object.keys(container.files || {});
    setCurPath(roots[0] || '');
    setPreviewFile(null);
    if (['topology', 'yaml', 'services'].includes(tab)) setTab('info');
  }

  /* ---- Compose Project Dock (mirrors desktop/compose.go + Topology upgrade) ---- */
  if (isStack) {
    const members = containers.filter((c) => c.project === stackName);
    const up = members.filter((c) => c.state === 'running').length;
    const meta = COMPOSE_META[stackName] || { version: '2.32', workDir: '', file: 'compose.yaml', envFile: '—', networks: [], volumes: [], ports: [], created: '—', topology: [], yaml: '' };
    const stackTab = ['info', 'topology', 'yaml', 'services'].includes(tab) ? tab : 'info';
    const yamlText = composeDrafts[stackName] !== undefined ? composeDrafts[stackName] : meta.yaml;
    const yamlDirty = yamlText !== meta.yaml;

    return (
      <aside className={`detail-dock ${maximized ? 'maximized' : ''}`}>
        <div className="dock-head">
          <div className="dock-title-wrap">
            <div className="dock-title">
              <Icon name="stack" size={15} style={{ color: 'var(--accent)' }} />
              <span>{stackName}</span>
              <span className="pill pill-accent">Compose</span>
            </div>
            <div className="dock-sub mono">{up}/{members.length} 运行中 · {meta.workDir}</div>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 2 }}>
            <button type="button" className="icon-btn" title={maximized ? '还原' : '最大化'} onClick={onToggleMaximize}>
              <Icon name={maximized ? 'collapse' : 'expand'} size={14} />
            </button>
            <button type="button" className="icon-btn" title="关闭" onClick={onClose}>
              <Icon name="x" size={14} />
            </button>
          </div>
        </div>

        <div className="dock-action-bar">
          {up < members.length && (
            <button type="button" className="icon-btn" title="全部启动" onClick={() => onStackAction(stackName, 'start')}>
              <Icon name="play" size={14} />
            </button>
          )}
          {up > 0 && (
            <>
              <button type="button" className="icon-btn" title="全部重启" onClick={() => onStackAction(stackName, 'restart')}>
                <Icon name="restart" size={14} />
              </button>
              <button type="button" className="icon-btn" title="全部停止" onClick={() => onStackAction(stackName, 'stop')}>
                <Icon name="stop" size={14} />
              </button>
            </>
          )}
          <button type="button" className="icon-btn" title="打开项目目录" onClick={() => onNotify(`已在 Finder 打开 ${meta.workDir}`)}>
            <Icon name="folder" size={14} />
          </button>
          <button type="button" className="icon-btn" title="打包项目 (.fabo)" onClick={() => onNotify(`正在打包 Compose 项目 ${stackName}…`)}>
            <Icon name="archive" size={14} />
          </button>
          <div style={{ flex: 1 }}></div>
          <button type="button" className="icon-btn danger" title="删除项目的全部容器" onClick={() => onStackAction(stackName, 'delete')}>
            <Icon name="trash" size={14} />
          </button>
        </div>

        <div className="dock-tabs">
          {[
            ['info', '信息'],
            ['yaml', '配置'],
            ['services', `容器 ${members.length}`],
            ['topology', '拓扑'],
          ].map(([id, label]) => (
            <button key={id} type="button" className={`dock-tab ${stackTab === id ? 'active' : ''}`} onClick={() => setTab(id)}>
              {label}
            </button>
          ))}
        </div>

        <div className="dock-body">
          {stackTab === 'info' && (
            <div className="kv-grid">
              <span className="kv-k">状态</span>
              <span className="kv-v">{up}/{members.length} 运行中</span>
              <span className="kv-k">Compose 服务</span>
              <span className="kv-v mono">{members.map((m) => m.service).join(', ')}</span>
              <span className="kv-k">Compose 版本</span>
              <span className="kv-v mono">{meta.version}</span>
              <span className="kv-k">工作目录</span>
              <span className="kv-v mono">{meta.workDir}</span>
              <span className="kv-k">配置文件</span>
              <span className="kv-v mono">{meta.file}</span>
              <span className="kv-k">环境文件</span>
              <span className="kv-v mono">{meta.envFile}</span>
              <span className="kv-k">网络</span>
              <span className="kv-v mono">{meta.networks.join(', ')}</span>
              <span className="kv-k">卷</span>
              <span className="kv-v mono">{meta.volumes.join(', ')}</span>
              <span className="kv-k">端口</span>
              <span className="kv-v mono">{meta.ports.join(', ')}</span>
              <span className="kv-k">创建</span>
              <span className="kv-v">{meta.created}</span>
            </div>
          )}

          {stackTab === 'yaml' && (
            <>
              <div className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }}>{meta.file}</div>
              <textarea
                className="form-textarea"
                value={yamlText}
                onChange={(e) => setComposeDrafts((prev) => ({ ...prev, [stackName]: e.target.value }))}
                spellCheck={false}
              />
              <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                <button
                  type="button"
                  className="btn btn-ghost btn-sm"
                  disabled={!yamlDirty}
                  onClick={() => setComposeDrafts((prev) => ({ ...prev, [stackName]: meta.yaml }))}
                >
                  还原
                </button>
                <button
                  type="button"
                  className="btn btn-plain btn-sm"
                  disabled={!yamlDirty}
                  onClick={() => {
                    meta.yaml = yamlText;
                    onNotify(`已保存 ${meta.file}`);
                  }}
                >
                  保存
                </button>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  onClick={() => {
                    meta.yaml = yamlText;
                    onNotify(`已保存并执行 docker compose up -d (${stackName})`);
                  }}
                >
                  保存并应用
                </button>
              </div>
            </>
          )}

          {stackTab === 'services' && (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {members.map((m) => (
                <div key={m.id} className="panel-card" style={{ padding: 11, cursor: 'pointer' }} onClick={() => onSelectContainer(m.id)}>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <span className={`status-dot ${m.state}`}></span>
                      <strong>{m.name}</strong>
                      <span className="pill pill-muted mono">{m.service}</span>
                    </div>
                    <span className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }}>{m.cpu.toFixed(1)}% · {m.memMB} MB</span>
                  </div>
                  <div className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }}>{m.image}</div>
                </div>
              ))}
            </div>
          )}

          {stackTab === 'topology' && (
            <div className="topo-canvas">
              <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--sub)' }}>服务依赖与网络流向</div>
              <div className="topo-flow">
                {meta.topology.map((node, i) => {
                  const svc = members.find((m) => m.service === node.service);
                  return (
                    <React.Fragment key={node.service}>
                      <div className="topo-node" onClick={() => svc && onSelectContainer(svc.id)}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                          <span className={`status-dot ${svc ? svc.state : 'stopped'}`}></span>
                          <strong style={{ fontSize: 12.5 }}>{node.service}</strong>
                        </div>
                        <span className="mono" style={{ fontSize: 11, color: 'var(--muted)' }}>{node.role}</span>
                        {svc && <span className="mono" style={{ fontSize: 10.5, color: 'var(--accent)' }}>{svc.ip}</span>}
                      </div>
                      {i < meta.topology.length - 1 && (
                        <span className="topo-arrow"><Icon name="arrowRight" size={14} /></span>
                      )}
                    </React.Fragment>
                  );
                })}
              </div>
            </div>
          )}
        </div>
      </aside>
    );
  }

  /* ---- Single Container Dock (mirrors desktop/containers.go + container_settings.go) ---- */
  const rawLogs = clearedLogsFor[container.id] ? [] : (container.logs || []);
  const filteredLogs = rawLogs.filter((l) => {
    const lvlOk = logLevel === 'ALL' || l.lvl === logLevel;
    const qOk = !logFilter || l.msg.toLowerCase().includes(logFilter.toLowerCase());
    return lvlOk && qOk;
  });
  const dirEntries = (container.files && container.files[curPath]) || [];
  const publicShare = shares.find((s) => s.target.startsWith(container.name));

  return (
    <aside className={`detail-dock ${maximized ? 'maximized' : ''}`}>
      <div className="dock-head">
        <div className="dock-title-wrap">
          <div className="dock-title">
            <span className={`status-dot ${container.state}`}></span>
            <span>{container.name}</span>
          </div>
          <div className="dock-sub">
            <span>{container.statusText}</span>
            {container.domain && container.state === 'running' && (
              <button type="button" className="domain-link" onClick={() => onNotify(`已在浏览器打开 https://${container.domain}`)}>
                <Icon name="link" size={11} />
                <span>{container.domain}</span>
              </button>
            )}
          </div>
        </div>
        <div style={{ display: 'flex', alignItems: 'center', gap: 2 }}>
          <button type="button" className="icon-btn" title={maximized ? '还原' : '最大化'} onClick={onToggleMaximize}>
            <Icon name={maximized ? 'collapse' : 'expand'} size={14} />
          </button>
          <button type="button" className="icon-btn" title="关闭" onClick={onClose}>
            <Icon name="x" size={14} />
          </button>
        </div>
      </div>

      {/* Action bar mirrors containerDock actions (browser, debug port, share, start/stop, restart, bottom drawer, delete) */}
      <div className="dock-action-bar">
        {tab === 'logs' && (
          <>
            <button type="button" className="icon-btn" title="重新连接日志" onClick={() => { setClearedLogsFor((p) => ({ ...p, [container.id]: false })); onNotify('已重新连接容器日志流'); }}>
              <Icon name="refresh" size={14} />
            </button>
            <button type="button" className="icon-btn" title="复制日志" onClick={() => onNotify(`已复制 ${filteredLogs.length} 行日志`)}>
              <Icon name="copy" size={14} />
            </button>
          </>
        )}
        {container.state === 'running' && container.ports.length > 0 && (
          <>
            <button
              type="button"
              className="icon-btn"
              title="在浏览器打开"
              onClick={() => onNotify(`已打开 ${container.domain ? 'https://' + container.domain : 'http://localhost:' + container.ports[0].host}`)}
            >
              <Icon name="out" size={14} />
            </button>
            <DropdownMenu
              triggerIcon="pulse"
              triggerTitle="调试端口"
              items={container.ports.map((pm) => ({
                label: `调试 ${pm.container}/${pm.proto}`,
                icon: 'pulse',
                run: () => onDebugPort(container, pm),
              }))}
            />
          </>
        )}
        <button type="button" className="icon-btn" title="公网共享" disabled={container.state !== 'running'} onClick={() => onCreateShare(container)}>
          <Icon name="globe" size={14} />
        </button>
        <button type="button" className="icon-btn" title="在底部终端面板打开" disabled={container.state !== 'running'} onClick={() => onOpenInDrawer(container)}>
          <Icon name="panelBottom" size={14} />
        </button>
        <button type="button" className="icon-btn" title={container.state === 'running' ? '停止' : '启动'} onClick={() => onContainerAction(container.id, container.state === 'running' ? 'stop' : 'start')}>
          <Icon name={container.state === 'running' ? 'stop' : 'play'} size={14} />
        </button>
        <button type="button" className="icon-btn" title="重启" disabled={container.state !== 'running'} onClick={() => onContainerAction(container.id, 'restart')}>
          <Icon name="restart" size={14} />
        </button>
        <div style={{ flex: 1 }}></div>
        <button type="button" className="icon-btn danger" title="删除容器" onClick={() => onContainerAction(container.id, 'delete')}>
          <Icon name="trash" size={14} />
        </button>
      </div>

      <div className="dock-tabs">
        {[
          ['info', '信息'],
          ['logs', '日志'],
          ['terminal', '终端'],
          ['files', '文件'],
          ['settings', '设置'],
        ].map(([id, label]) => (
          <button key={id} type="button" className={`dock-tab ${tab === id ? 'active' : ''}`} onClick={() => setTab(id)}>
            {label}
          </button>
        ))}
      </div>

      <div className="dock-body">
        {tab === 'info' && (
          <>
            {container.state === 'running' && (
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                <div className="panel-card" style={{ padding: 11, gap: 6 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12 }}>
                    <span style={{ color: 'var(--muted)' }}>CPU</span>
                    <span className="mono" style={{ fontWeight: 600 }}>{container.cpu.toFixed(1)}%</span>
                  </div>
                  <Sparkline data={container.cpuHist} width={160} height={24} />
                </div>
                <div className="panel-card" style={{ padding: 11, gap: 8 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12 }}>
                    <span style={{ color: 'var(--muted)' }}>内存</span>
                    <span className="mono" style={{ fontWeight: 600 }}>{container.memMB} MB</span>
                  </div>
                  <div className="meter" style={{ height: 6 }}>
                    <div className="meter-fill" style={{ width: `${Math.min(100, (container.memMB / 1024) * 100)}%`, background: 'var(--ok)' }}></div>
                  </div>
                </div>
              </div>
            )}

            {container.state === 'failed' && (
              <div className="panel-card" style={{ borderColor: 'var(--err)', background: 'var(--err-soft)', padding: 11 }}>
                <div style={{ fontWeight: 600, color: 'var(--err)', fontSize: 12.5 }}>容器因 OOM (Exit 137) 异常终止</div>
                <div style={{ fontSize: 12 }}>内存使用触及 512 MiB 上限，可调高限额或降低并发后重启。</div>
              </div>
            )}

            <div className="kv-grid">
              <span className="kv-k">ID</span>
              <span className="kv-v mono">{container.id}</span>
              <span className="kv-k">镜像</span>
              <span className="kv-v mono">{container.image}</span>
              {container.domain && (
                <>
                  <span className="kv-k">本地地址</span>
                  <span className="kv-v">
                    <button type="button" className="domain-link" onClick={() => onNotify(`已复制 https://${container.domain}`)}>
                      <Icon name="link" size={11} />
                      <span>https://{container.domain}</span>
                    </button>
                  </span>
                </>
              )}
              {publicShare && (
                <>
                  <span className="kv-k">公开地址</span>
                  <span className="kv-v">
                    <button type="button" className="domain-link" onClick={() => onNotify(`已复制 ${publicShare.url}`)}>
                      <Icon name="globe" size={11} />
                      <span>{publicShare.url}</span>
                    </button>
                  </span>
                </>
              )}
              <span className="kv-k">启动命令</span>
              <span className="kv-v mono">{container.cmd}</span>
              <span className="kv-k">容器 IP</span>
              <span className="kv-v mono">{container.ip} ({container.network})</span>
              <span className="kv-k">端口映射</span>
              <span className="kv-v mono">
                {container.ports.length ? container.ports.map((p) => `${p.host}→${p.container}/${p.proto}`).join(', ') : '—'}
              </span>
              <span className="kv-k">创建</span>
              <span className="kv-v">{container.created}</span>
            </div>

            {container.mounts.length > 0 && (
              <div className="panel-card" style={{ padding: 12 }}>
                <div className="panel-card-title">挂载卷与目录</div>
                {container.mounts.map((m, i) => (
                  <div key={i} className="mono" style={{ fontSize: 11.5, color: 'var(--sub)' }}>{m}</div>
                ))}
              </div>
            )}
          </>
        )}

        {tab === 'logs' && (
          <>
            <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
              <input
                className="form-input"
                style={{ flex: 1, minWidth: 110, height: 28 }}
                placeholder="在日志中查找…"
                value={logFilter}
                onChange={(e) => setLogFilter(e.target.value)}
              />
              <select className="form-input" style={{ height: 28 }} value={logLevel} onChange={(e) => setLogLevel(e.target.value)}>
                <option value="ALL">全部级别</option>
                <option value="ERR">错误</option>
                <option value="WARN">警告</option>
                <option value="INFO">信息</option>
                <option value="DEBUG">调试</option>
              </select>
              <span className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }}>{filteredLogs.length} 行</span>
              <button
                type="button"
                style={{ display: 'inline-flex', alignItems: 'center', gap: 5, fontSize: 12, color: 'var(--sub)' }}
                onClick={() => setLogFollow((f) => !f)}
              >
                <span className={`checkbox ${logFollow ? 'checked' : ''}`}>{logFollow && <Icon name="check" size={10} />}</span>
                <span>跟随</span>
              </button>
              <button
                type="button"
                className="btn btn-plain btn-sm"
                disabled={rawLogs.length === 0}
                onClick={() => setClearedLogsFor((p) => ({ ...p, [container.id]: true }))}
              >
                清除
              </button>
            </div>
            <div className="log-box">
              {filteredLogs.map((l, i) => (
                <div key={i} className="log-line">
                  <span className="log-num">{i + 1}</span>
                  <span className="log-ts">{l.ts}</span>
                  <span className={`log-lvl ${l.lvl}`}>{l.lvl}</span>
                  <span>{l.msg}</span>
                </div>
              ))}
              {filteredLogs.length === 0 && <div style={{ color: '#6b7280', padding: 12 }}>暂无匹配日志</div>}
            </div>
          </>
        )}

        {tab === 'terminal' && (
          <div style={{ flex: 1, minHeight: 320, borderRadius: 'var(--radius-ctrl)', overflow: 'hidden', border: '1px solid var(--line)', display: 'flex' }}>
            {container.state === 'running' ? (
              <InteractiveTerminal
                key={container.id}
                prompt={`root@${container.name}:/#`}
                initialLines={[`Connected to container ${container.name} (${container.ip}) via /bin/sh`]}
              />
            ) : (
              <div className="empty-state">
                <Icon name="terminal" size={24} />
                <div>容器未运行，启动后可打开交互式 TTY</div>
                <button type="button" className="btn btn-primary btn-sm" onClick={() => onContainerAction(container.id, 'start')}>立即启动</button>
              </div>
            )}
          </div>
        )}

        {tab === 'files' && (
          <>
            {!curPath ? (
              <div className="empty-state">
                <Icon name="folder" size={24} />
                <div>该容器暂无可浏览目录</div>
              </div>
            ) : (
              <>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                    {curPath.split('/').length > 2 && (
                      <button type="button" className="icon-btn" onClick={() => { setCurPath(curPath.split('/').slice(0, -1).join('/')); setPreviewFile(null); }}>
                        <Icon name="back" size={14} />
                      </button>
                    )}
                    <span className="mono" style={{ fontSize: 12, fontWeight: 600 }}>{curPath}</span>
                  </div>
                  <button type="button" className="btn btn-plain btn-sm" onClick={() => onNotify(`已在 Finder 中打开 ~/Fabo/containers/${container.name}`)}>
                    <Icon name="out" size={12} />Finder 打开
                  </button>
                </div>

                <div className="panel-card" style={{ padding: 6, gap: 2 }}>
                  {dirEntries.map((item) => (
                    <button
                      key={item.name}
                      type="button"
                      className="table-row"
                      style={{ minHeight: 34, borderBottom: 'none', width: '100%' }}
                      onClick={() => {
                        if (item.type === 'dir') {
                          const next = `${curPath}/${item.name}`;
                          if (container.files[next]) { setCurPath(next); setPreviewFile(null); }
                        } else {
                          setPreviewFile(item);
                        }
                      }}
                    >
                      <Icon name={item.type === 'dir' ? 'folder' : 'file'} size={14} style={{ color: item.type === 'dir' ? 'var(--accent)' : 'var(--muted)' }} />
                      <span className="cell-grow mono" style={{ textAlign: 'left', fontSize: 12.5 }}>{item.name}</span>
                      <span className="mono" style={{ fontSize: 11, color: 'var(--muted)' }}>{item.size}</span>
                    </button>
                  ))}
                </div>

                {previewFile && (
                  <div className="panel-card" style={{ padding: 10 }}>
                    <div className="panel-card-head">
                      <span className="mono" style={{ fontSize: 12, fontWeight: 600 }}>{previewFile.name}</span>
                      <button type="button" className="btn btn-ghost btn-sm" onClick={() => onNotify(`已下载 ${previewFile.name}`)}>
                        <Icon name="download" size={12} />下载
                      </button>
                    </div>
                    <div className="log-box" style={{ minHeight: 110 }}>
                      <pre style={{ margin: 0 }}>{previewFile.content}</pre>
                    </div>
                  </div>
                )}
              </>
            )}
          </>
        )}

        {tab === 'settings' && (
          <>
            {/* Domain setting (mirrors container_settings.go) */}
            <div className="panel-card" style={{ padding: 12 }}>
              <div className="panel-card-head">
                <span className="panel-card-title">本地域名 (dev.fabo.domain)</span>
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={domainDraft === (container.domain || '')}
                  onClick={() => onSaveContainerConfig(container.id, envDraft, portDraft, domainDraft)}
                >
                  保存域名
                </button>
              </div>
              <input
                className="form-input mono"
                value={domainDraft}
                onChange={(e) => setDomainDraft(e.target.value)}
                placeholder="例如：api.shop.fabo.local"
              />
            </div>

            {/* Environment variables */}
            <div className="panel-card" style={{ padding: 12 }}>
              <div className="panel-card-head">
                <span className="panel-card-title">环境变量</span>
                <div style={{ display: 'flex', gap: 6 }}>
                  <button type="button" className="btn btn-plain btn-sm" onClick={() => setEnvDraft((e) => [...e, { k: 'NEW_VAR', v: '' }])}>
                    <Icon name="plus" size={12} />添加变量
                  </button>
                  <button type="button" className="btn btn-primary btn-sm" onClick={() => onSaveContainerConfig(container.id, envDraft, portDraft, domainDraft)}>
                    保存环境变量
                  </button>
                </div>
              </div>
              {envDraft.map((item, i) => (
                <div key={i} style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <input className="form-input mono" style={{ width: 135 }} value={item.k} onChange={(e) => { const n = [...envDraft]; n[i] = { ...item, k: e.target.value }; setEnvDraft(n); }} />
                  <input className="form-input mono" style={{ flex: 1 }} value={item.v} onChange={(e) => { const n = [...envDraft]; n[i] = { ...item, v: e.target.value }; setEnvDraft(n); }} />
                  <button type="button" className="icon-btn danger" onClick={() => setEnvDraft((list) => list.filter((_, j) => j !== i))}>
                    <Icon name="x" size={13} />
                  </button>
                </div>
              ))}
            </div>

            {/* Ports TCP / UDP */}
            <div className="panel-card" style={{ padding: 12 }}>
              <div className="panel-card-head">
                <span className="panel-card-title">端口映射 (TCP / UDP 即时生效)</span>
                <div style={{ display: 'flex', gap: 6 }}>
                  <button type="button" className="btn btn-plain btn-sm" onClick={() => setPortDraft((p) => [...p, { host: '8090', container: '8080', proto: 'tcp' }])}>
                    <Icon name="plus" size={12} />添加端口
                  </button>
                  <button type="button" className="btn btn-primary btn-sm" onClick={() => onSaveContainerConfig(container.id, envDraft, portDraft, domainDraft)}>
                    保存端口
                  </button>
                </div>
              </div>
              {portDraft.map((p, i) => (
                <div key={i} style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <input className="form-input mono" style={{ width: 80 }} value={p.host} onChange={(e) => { const n = [...portDraft]; n[i] = { ...p, host: e.target.value }; setPortDraft(n); }} />
                  <span style={{ color: 'var(--muted)' }}>→</span>
                  <input className="form-input mono" style={{ width: 80 }} value={p.container} onChange={(e) => { const n = [...portDraft]; n[i] = { ...p, container: e.target.value }; setPortDraft(n); }} />
                  <select className="form-input mono" value={p.proto} onChange={(e) => { const n = [...portDraft]; n[i] = { ...p, proto: e.target.value }; setPortDraft(n); }}>
                    <option value="tcp">TCP</option>
                    <option value="udp">UDP</option>
                  </select>
                  <button type="button" className="icon-btn danger" onClick={() => setPortDraft((list) => list.filter((_, j) => j !== i))}>
                    <Icon name="x" size={13} />
                  </button>
                </div>
              ))}
            </div>
          </>
        )}
      </div>
    </aside>
  );
}

function ContainersPage({
  containers,
  shares,
  selectedId,
  onSelect,
  dockMax,
  onToggleDockMax,
  onContainerAction,
  onStackAction,
  onBulkAction,
  onSaveContainerConfig,
  onOpenInDrawer,
  onDebugPort,
  onCreateShare,
  onOpenRun,
  onPruneStopped,
  onNotify,
}) {
  const [filter, setFilter] = useState('all');
  const [grouped, setGrouped] = useState(true);
  const [search, setSearch] = useState('');
  const [collapsedStacks, setCollapsedStacks] = useState({});
  const [picked, setPicked] = useState({});

  const counts = {
    all: containers.length,
    running: containers.filter((c) => c.state === 'running').length,
    stopped: containers.filter((c) => c.state === 'stopped').length,
    failed: containers.filter((c) => c.state === 'failed').length,
  };
  const deadCount = counts.stopped + counts.failed;

  const visible = containers.filter((c) => {
    const fOk = filter === 'all' || c.state === filter;
    const q = search.trim().toLowerCase();
    const qOk = !q || `${c.name} ${c.image} ${c.project} ${c.domain}`.toLowerCase().includes(q);
    return fOk && qOk;
  });

  const pickedIds = Object.keys(picked).filter((k) => picked[k]);
  const togglePick = (id, e) => {
    e.stopPropagation();
    setPicked((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const stackNames = Array.from(new Set(visible.filter((c) => c.project).map((c) => c.project)));
  const standalones = visible.filter((c) => !c.project);

  const renderContainerRow = (c, isChild = false) => {
    const isSel = selectedId === c.id;
    return (
      <div
        key={c.id}
        className={`table-row container-row ${isChild ? 'child-row' : ''} ${isSel ? 'selected' : ''}`}
        onClick={() => onSelect(c.id)}
      >
        <button
          type="button"
          className={`checkbox ${picked[c.id] ? 'checked' : ''}`}
          onClick={(e) => togglePick(c.id, e)}
          aria-label={`选择 ${c.name}`}
        >
          {picked[c.id] && <Icon name="check" size={11} />}
        </button>

        <div className="service-tile" style={{ background: `${c.tileColor}18`, color: c.tileColor, borderColor: `${c.tileColor}33` }}>
          {c.tile}
        </div>

        <div className="cell-grow">
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <span className="cell-name">{c.name}</span>
            {c.domain && c.state === 'running' && (
              <button type="button" className="domain-link" onClick={(e) => { e.stopPropagation(); onNotify(`已在浏览器打开 https://${c.domain}`); }}>
                <span>{c.domain}</span>
              </button>
            )}
          </div>
          <div className="cell-sub mono">{c.image}</div>
        </div>

        <div style={{ width: 146, display: 'flex', alignItems: 'center', gap: 7, fontSize: 12, whiteSpace: 'nowrap' }}>
          <span className={`status-dot ${c.state}`}></span>
          <span style={{ color: c.state === 'failed' ? 'var(--err)' : 'var(--sub)' }}>{c.statusText}</span>
        </div>

        {!selectedId && (
          <>
            <div className="mono" style={{ width: 92, fontSize: 12 }}>
              {c.ports[0] ? (
                <button
                  type="button"
                  style={{ color: 'var(--accent)', fontFamily: 'var(--font-mono)', fontSize: 12 }}
                  onClick={(e) => { e.stopPropagation(); onNotify(`已打开 http://localhost:${c.ports[0].host}`); }}
                >
                  {c.ports[0].host}→{c.ports[0].container}{c.ports.length > 1 ? ` +${c.ports.length - 1}` : ''}
                </button>
              ) : (
                <span style={{ color: 'var(--muted)' }}>—</span>
              )}
            </div>
            <div style={{ width: 112, display: 'flex', alignItems: 'center', gap: 8 }}>
              <Sparkline data={c.cpuHist} width={48} height={16} color={c.state === 'failed' ? 'var(--err)' : 'var(--accent)'} />
              <span className="mono" style={{ fontSize: 12, width: 42, textAlign: 'right' }}>
                {c.state === 'running' ? `${c.cpu.toFixed(1)}%` : '—'}
              </span>
            </div>
            <div className="mono" style={{ width: 64, textAlign: 'right', fontSize: 12, color: 'var(--muted)' }}>
              {c.state === 'running' ? `${c.memMB} MB` : '—'}
            </div>
          </>
        )}

        <div className="row-actions" style={{ width: 120 }} onClick={(e) => e.stopPropagation()}>
          <button type="button" className="icon-btn" title="公网共享" disabled={c.state !== 'running'} onClick={() => onCreateShare(c)}>
            <Icon name="globe" size={14} />
          </button>
          <button type="button" className="icon-btn" title="重启" disabled={c.state !== 'running'} onClick={() => onContainerAction(c.id, 'restart')}>
            <Icon name="restart" size={14} />
          </button>
          <button type="button" className="icon-btn" title={c.state === 'running' ? '停止' : '启动'} onClick={() => onContainerAction(c.id, c.state === 'running' ? 'stop' : 'start')}>
            <Icon name={c.state === 'running' ? 'stop' : 'play'} size={14} />
          </button>
          <DropdownMenu
            triggerTitle={`更多操作 ${c.name}`}
            items={[
              ...(c.domain && c.state === 'running' ? [{ label: `打开 https://${c.domain}`, icon: 'out', run: () => onNotify(`已打开 https://${c.domain}`) }] : []),
              { label: '日志', icon: 'file', run: () => onSelect(c.id) },
              { label: '底部终端打开', icon: 'terminal', disabled: c.state !== 'running', run: () => onOpenInDrawer(c) },
              { label: '调试终端 (Debug Shell)', icon: 'pulse', disabled: c.state !== 'running', run: () => onNotify(`正在为 ${c.name} 启动隔离调试终端 (fabo debug)…`) },
              { label: '打包容器 (.fabo)…', icon: 'archive', run: () => onNotify(`已开始打包容器 ${c.name}…`) },
              { label: '复制容器 ID', icon: 'copy', run: () => onNotify(`已复制容器 ID ${c.id}`) },
              { sep: true },
              { label: '删除…', icon: 'trash', danger: true, run: () => onContainerAction(c.id, 'delete') },
            ]}
          />
        </div>
      </div>
    );
  };

  return (
    <div className="stage-main-row" data-screen-label="Containers">
      <div className={`page-column ${selectedId && dockMax ? 'hidden' : ''}`}>
        <div className="page-head">
          <div className="page-head-left">
            <h1 className="page-title">容器</h1>
            <span className="page-summary mono">{counts.running} 个运行中</span>
          </div>
          <div className="page-head-actions">
            {deadCount > 0 && (
              <button type="button" className="btn btn-ghost" onClick={onPruneStopped}>
                清理已停止 {deadCount}
              </button>
            )}
            <button type="button" className="btn btn-plain" onClick={() => onNotify('选择 .fabo 容器归档包进行导入（unpack）')}>
              <Icon name="import" size={14} />导入
            </button>
            <button type="button" className="btn btn-primary" onClick={() => onOpenRun('')}>
              <Icon name="plus" size={14} />运行容器
            </button>
          </div>
        </div>

        <div className="toolbar">
          <div className="toolbar-group">
            <div className="seg-control">
              {[
                ['all', '全部', counts.all],
                ['running', '运行中', counts.running],
                ['stopped', '已停止', counts.stopped],
                ['failed', '异常', counts.failed],
              ].map(([id, label, num]) => (
                <button key={id} type="button" className={`seg-btn ${filter === id ? 'active' : ''}`} onClick={() => setFilter(id)}>
                  <span>{label}</span>
                  <span className="seg-count">{num}</span>
                </button>
              ))}
            </div>
            <div className="seg-control">
              <button type="button" className={`seg-btn ${grouped ? 'active' : ''}`} onClick={() => setGrouped(true)}>按 Compose 分组</button>
              <button type="button" className={`seg-btn ${!grouped ? 'active' : ''}`} onClick={() => setGrouped(false)}>平铺</button>
            </div>
          </div>

          <div className="inline-search">
            <span className="inline-search-icon"><Icon name="search" size={13} /></span>
            <input placeholder="筛选容器、镜像、域名…" value={search} onChange={(e) => setSearch(e.target.value)} />
            {search && (
              <button type="button" className="inline-search-clear" onClick={() => setSearch('')}>
                <Icon name="x" size={12} />
              </button>
            )}
          </div>
        </div>

        {pickedIds.length > 0 && (
          <div className="bulk-bar">
            <strong>已选 {pickedIds.length} 项</strong>
            {pickedIds.length < visible.length && (
              <button
                type="button"
                className="btn btn-ghost btn-sm"
                style={{ color: 'var(--accent)' }}
                onClick={() => {
                  const next = {};
                  visible.forEach((c) => { next[c.id] = true; });
                  setPicked(next);
                }}
              >
                全选 {visible.length} 项
              </button>
            )}
            <div style={{ flex: 1 }}></div>
            <button type="button" className="btn btn-plain btn-sm" onClick={() => { onBulkAction(pickedIds, 'start'); setPicked({}); }}>启动</button>
            <button type="button" className="btn btn-plain btn-sm" onClick={() => { onBulkAction(pickedIds, 'stop'); setPicked({}); }}>停止</button>
            <button type="button" className="btn btn-plain btn-sm" onClick={() => { onNotify(`正在打包选中的 ${pickedIds.length} 个容器…`); setPicked({}); }}>
              <Icon name="archive" size={12} />打包
            </button>
            <button type="button" className="btn btn-danger btn-sm" onClick={() => { onBulkAction(pickedIds, 'delete'); setPicked({}); }}>删除</button>
            <button type="button" className="icon-btn" onClick={() => setPicked({})}><Icon name="x" size={13} /></button>
          </div>
        )}

        <div className="table-scroll">
          <div className="table-head">
            <span style={{ width: 15 }}></span>
            <span style={{ width: 30 }}></span>
            <span className="cell-grow">名称 / 镜像</span>
            <span style={{ width: 146 }}>状态</span>
            {!selectedId && (
              <>
                <span style={{ width: 92 }}>端口</span>
                <span style={{ width: 112 }}>CPU</span>
                <span style={{ width: 64, textAlign: 'right' }}>内存</span>
              </>
            )}
            <span style={{ width: 120, textAlign: 'right' }}>操作</span>
          </div>

          {grouped ? (
            <>
              {stackNames.map((stName) => {
                const members = visible.filter((c) => c.project === stName);
                const up = members.filter((c) => c.state === 'running').length;
                const isFolded = !!collapsedStacks[stName];
                const isSel = selectedId === `stack:${stName}`;
                return (
                  <React.Fragment key={stName}>
                    <div className={`table-row stack-row ${isSel ? 'selected' : ''}`} onClick={() => onSelect(`stack:${stName}`)}>
                      <button
                        type="button"
                        className="icon-btn"
                        style={{ width: 22, height: 22 }}
                        onClick={(e) => { e.stopPropagation(); setCollapsedStacks((prev) => ({ ...prev, [stName]: !prev[stName] })); }}
                      >
                        <Icon name={isFolded ? 'chevron' : 'down'} size={13} />
                      </button>
                      <Icon name="stack" size={15} style={{ color: 'var(--accent)' }} />
                      <div className="cell-grow" style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <span className="cell-name">{stName}</span>
                        <span className="pill pill-muted mono">Compose · {up}/{members.length} 运行中</span>
                      </div>
                      <div className="row-actions" onClick={(e) => e.stopPropagation()}>
                        {up < members.length && (
                          <button type="button" className="icon-btn" title="全部启动" onClick={() => onStackAction(stName, 'start')}>
                            <Icon name="play" size={14} />
                          </button>
                        )}
                        {up > 0 && (
                          <>
                            <button type="button" className="icon-btn" title="全部重启" onClick={() => onStackAction(stName, 'restart')}>
                              <Icon name="restart" size={14} />
                            </button>
                            <button type="button" className="icon-btn" title="全部停止" onClick={() => onStackAction(stName, 'stop')}>
                              <Icon name="stop" size={14} />
                            </button>
                          </>
                        )}
                      </div>
                    </div>
                    {!isFolded && members.map((m) => renderContainerRow(m, true))}
                  </React.Fragment>
                );
              })}

              {standalones.length > 0 && (
                <>
                  <div style={{ padding: '12px 10px 4px', fontSize: 11, fontWeight: 600, color: 'var(--muted)' }}>独立容器</div>
                  {standalones.map((c) => renderContainerRow(c, false))}
                </>
              )}
            </>
          ) : (
            visible.map((c) => renderContainerRow(c, false))
          )}
        </div>
      </div>

      {selectedId && (
        <ContainerDetailDock
          selectedId={selectedId}
          containers={containers}
          shares={shares}
          onClose={() => onSelect('')}
          maximized={dockMax}
          onToggleMaximize={onToggleDockMax}
          onContainerAction={onContainerAction}
          onStackAction={onStackAction}
          onSaveContainerConfig={onSaveContainerConfig}
          onOpenInDrawer={onOpenInDrawer}
          onDebugPort={onDebugPort}
          onCreateShare={onCreateShare}
          onSelectContainer={onSelect}
          onNotify={onNotify}
        />
      )}
    </div>
  );
}

/* ==========================================================================
   3. IMAGES PAGE (Restores Info Tab, Pack, Import, Run, Export Menu)
   ========================================================================== */
function ImagesPage({
  images,
  selectedId,
  onSelect,
  dockMax,
  onToggleDockMax,
  onOpenPull,
  onOpenRun,
  onPruneUnused,
  onRescan,
  onDeleteImage,
  onNotify,
}) {
  const [filter, setFilter] = useState('all');
  const [search, setSearch] = useState('');
  const [dockTab, setDockTab] = useState('info');
  const [openCve, setOpenCve] = useState({});

  const used = images.filter((i) => i.containers > 0);
  const unused = images.filter((i) => i.containers === 0);
  const totalMB = images.reduce((s, i) => s + i.sizeMB, 0);

  const visible = images.filter((im) => {
    const fOk = filter === 'all' || (filter === 'used' ? im.containers > 0 : im.containers === 0);
    const q = search.trim().toLowerCase();
    const qOk = !q || `${im.repo}:${im.tag} ${im.id}`.toLowerCase().includes(q);
    return fOk && qOk;
  });

  const selected = images.find((i) => i.id === selectedId);

  const renderScanPill = (im) => {
    if (im.scan.status === 'scanning') return <span className="pill pill-warn">扫描中…</span>;
    if (im.scan.status === 'unscanned') return <span className="pill pill-muted">未扫描</span>;
    if (im.scan.crit + im.scan.high > 0) {
      return <span className="pill pill-err">{im.scan.crit > 0 ? `${im.scan.crit} 严重 · ` : ''}{im.scan.high} 高</span>;
    }
    if (im.scan.med > 0) return <span className="pill pill-warn">{im.scan.med} 中</span>;
    return <span className="pill pill-ok">无漏洞</span>;
  };

  return (
    <div className="stage-main-row" data-screen-label="Images">
      <div className={`page-column ${selected && dockMax ? 'hidden' : ''}`}>
        <div className="page-head">
          <div className="page-head-left">
            <h1 className="page-title">镜像</h1>
            <span className="page-summary mono">{(totalMB / 1024).toFixed(2)} GB · {images.length} 个镜像</span>
          </div>
          <div className="page-head-actions">
            {unused.length > 0 && (
              <button type="button" className="btn btn-ghost" onClick={onPruneUnused}>
                清理未使用 {unused.length}
              </button>
            )}
            <button type="button" className="btn btn-plain" onClick={() => onNotify('选择镜像归档 (.tar / .tar.gz) 导入')}>
              <Icon name="import" size={14} />导入
            </button>
            <button type="button" className="btn btn-primary" onClick={onOpenPull}>
              <Icon name="download" size={14} />拉取镜像
            </button>
          </div>
        </div>

        <div className="toolbar">
          <div className="seg-control">
            {[
              ['all', '全部', images.length],
              ['used', '使用中', used.length],
              ['unused', '未使用', unused.length],
            ].map(([id, label, num]) => (
              <button key={id} type="button" className={`seg-btn ${filter === id ? 'active' : ''}`} onClick={() => setFilter(id)}>
                <span>{label}</span>
                <span className="seg-count">{num}</span>
              </button>
            ))}
          </div>
          <div className="inline-search">
            <span className="inline-search-icon"><Icon name="search" size={13} /></span>
            <input placeholder="搜索仓库、标签或 ID…" value={search} onChange={(e) => setSearch(e.target.value)} />
          </div>
        </div>

        <div className="table-scroll">
          <div className="table-head">
            <span className="cell-grow">仓库 : 标签</span>
            {!selected && <span style={{ width: 98 }}>ID</span>}
            <span style={{ width: 72, textAlign: 'right' }}>大小</span>
            <span style={{ width: 118 }}>安全</span>
            {!selected && <span style={{ width: 52, textAlign: 'center' }}>容器</span>}
            {!selected && <span style={{ width: 68, textAlign: 'right' }}>创建</span>}
            <span style={{ width: selected ? 92 : 118, textAlign: 'right' }}>操作</span>
          </div>
          {visible.map((im) => (
            <div key={im.id} className={`table-row ${selectedId === im.id ? 'selected' : ''}`} onClick={() => onSelect(im.id)}>
              <div className="cell-grow">
                <div className="cell-name mono">
                  {im.repo}<span style={{ color: 'var(--accent)' }}>:{im.tag}</span>
                </div>
                <div className="cell-sub mono">{im.platform}</div>
              </div>
              {!selected && <span className="mono" style={{ width: 98, fontSize: 11.5, color: 'var(--muted)' }}>{im.id.slice(7, 19)}</span>}
              <span className="mono" style={{ width: 72, textAlign: 'right', fontSize: 12 }}>{im.sizeMB} MB</span>
              <div style={{ width: 118 }}>{renderScanPill(im)}</div>
              {!selected && <span className="mono" style={{ width: 52, textAlign: 'center', fontSize: 12, color: im.containers ? 'var(--text)' : 'var(--muted)' }}>{im.containers || '—'}</span>}
              {!selected && <span style={{ width: 68, textAlign: 'right', fontSize: 12, color: 'var(--muted)' }}>{im.created}</span>}
              <div className="row-actions" style={{ width: selected ? 92 : 118 }} onClick={(e) => e.stopPropagation()}>
                <button type="button" className="icon-btn" title={`运行 ${im.repo}:${im.tag}`} onClick={() => onOpenRun(`${im.repo}:${im.tag}`)}>
                  <Icon name="play" size={14} />
                </button>
                {!selected && (
                  <button type="button" className="icon-btn" title={`打包 ${im.repo}:${im.tag}`} onClick={() => onNotify(`正在导出镜像归档 ${im.repo}:${im.tag}.tar…`)}>
                    <Icon name="archive" size={14} />
                  </button>
                )}
                <button type="button" className="icon-btn" title="扫描漏洞" onClick={() => onRescan(im.id)}>
                  <Icon name={im.scan.crit + im.scan.high > 0 ? 'shieldAlert' : 'shieldCheck'} size={14} />
                </button>
                <button type="button" className="icon-btn danger" disabled={im.containers > 0} title="删除镜像" onClick={() => onDeleteImage(im.id)}>
                  <Icon name="trash" size={14} />
                </button>
              </div>
            </div>
          ))}
        </div>
      </div>

      {selected && (
        <aside className={`detail-dock ${dockMax ? 'maximized' : ''}`}>
          <div className="dock-head">
            <div className="dock-title-wrap">
              <div className="dock-title mono">{selected.repo}:{selected.tag}</div>
              <div className="dock-sub mono">{selected.sizeMB} MB · {selected.platform}</div>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 2 }}>
              <button type="button" className="icon-btn" title={dockMax ? '还原' : '最大化'} onClick={onToggleDockMax}>
                <Icon name={dockMax ? 'collapse' : 'expand'} size={14} />
              </button>
              <button type="button" className="icon-btn" title="关闭" onClick={() => onSelect('')}>
                <Icon name="x" size={14} />
              </button>
            </div>
          </div>

          {/* Action bar: Pack + Run + Rescan / Export (CSV, JSON, CycloneDX SBOM) */}
          <div className="dock-action-bar">
            <button type="button" className="icon-btn" title={`打包 ${selected.repo}:${selected.tag}`} onClick={() => onNotify(`正在打包镜像归档 ${selected.repo}:${selected.tag}.tar…`)}>
              <Icon name="archive" size={14} />
            </button>
            <button type="button" className="icon-btn" title={`运行 ${selected.repo}:${selected.tag}`} onClick={() => onOpenRun(`${selected.repo}:${selected.tag}`)}>
              <Icon name="play" size={14} />
            </button>
            {dockTab === 'security' && (
              <>
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => onRescan(selected.id)}>
                  重新扫描
                </button>
                <DropdownMenu
                  triggerIcon="download"
                  triggerTitle="导出扫描报告"
                  items={[
                    { label: '导出 CycloneDX SBOM (.json)', icon: 'download', run: () => onNotify('已导出 CycloneDX SBOM 报告') },
                    { label: '导出 JSON 漏洞报告', icon: 'file', run: () => onNotify('已导出 JSON 扫描报告') },
                    { label: '导出 CSV 表格', icon: 'file', run: () => onNotify('已导出 CSV 扫描报告') },
                  ]}
                />
              </>
            )}
          </div>

          {/* Exact 3 Tabs matching desktop/pages.go: 分层 N | 安全扫描 | 信息 */}
          <div className="dock-tabs">
            <button type="button" className={`dock-tab ${dockTab === 'layers' ? 'active' : ''}`} onClick={() => setDockTab('layers')}>
              分层 {selected.layers.length}
            </button>
            <button type="button" className={`dock-tab ${dockTab === 'security' ? 'active' : ''}`} onClick={() => setDockTab('security')}>
              安全扫描
            </button>
            <button type="button" className={`dock-tab ${dockTab === 'info' ? 'active' : ''}`} onClick={() => setDockTab('info')}>
              信息
            </button>
          </div>

          <div className="dock-body">
            {dockTab === 'layers' && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {selected.layers.map((layer, idx) => {
                  const pct = Math.max(4, Math.min(100, (layer.sizeMB / Math.max(0.1, selected.sizeMB)) * 100));
                  return (
                    <div key={idx} className="layer-row">
                      <div style={{ display: 'flex', justifyContent: 'space-between', gap: 10 }}>
                        <span className="mono" style={{ fontSize: 11.5, wordBreak: 'break-all' }}>
                          <span style={{ color: 'var(--muted)', marginRight: 6 }}>{idx + 1}</span>
                          {layer.cmd}
                        </span>
                        <span className="mono" style={{ fontSize: 11.5, fontWeight: 600, flexShrink: 0 }}>{layer.sizeMB} MB</span>
                      </div>
                      <div className="meter" style={{ height: 4 }}>
                        <div className="meter-fill" style={{ width: `${pct}%` }}></div>
                      </div>
                    </div>
                  );
                })}
              </div>
            )}

            {dockTab === 'security' && (
              selected.scan.status === 'unscanned' ? (
                <div className="empty-state">
                  <Icon name="shield" size={28} />
                  <div style={{ color: 'var(--text)', fontWeight: 600 }}>尚未扫描</div>
                  <button type="button" className="btn btn-primary btn-sm" onClick={() => onRescan(selected.id)}>开始扫描</button>
                </div>
              ) : selected.vulns.length === 0 ? (
                <div className="empty-state">
                  <Icon name="shieldCheck" size={28} style={{ color: 'var(--ok)' }} />
                  <div style={{ color: 'var(--text)', fontWeight: 600 }}>未发现已知漏洞</div>
                  <div style={{ fontSize: 12 }}>扫描于 {selected.scan.scannedAt || '刚刚'}</div>
                </div>
              ) : (
                <>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontSize: 11.5, color: 'var(--muted)' }}>
                    <span>共 {selected.vulns.length} 条高优先发现 · 点击展开详情</span>
                    <span>扫描于 {selected.scan.scannedAt}</span>
                  </div>
                  {selected.vulns.map((v) => {
                    const isOpen = !!openCve[v.id];
                    return (
                      <div key={v.id} className="cve-card">
                        <button type="button" className="cve-head" onClick={() => setOpenCve((p) => ({ ...p, [v.id]: !p[v.id] }))}>
                          <Icon name={isOpen ? 'down' : 'chevron'} size={12} style={{ color: 'var(--muted)' }} />
                          <span className="mono" style={{ fontWeight: 600, fontSize: 12 }}>{v.id}</span>
                          <span className={`pill ${v.sev === 'Critical' || v.sev === 'High' ? 'pill-err' : 'pill-warn'}`}>{v.sev}</span>
                          <span className="mono" style={{ fontSize: 11.5, color: 'var(--muted)', flex: 1 }}>{v.pkg}</span>
                        </button>
                        {isOpen && (
                          <div className="cve-detail">
                            <div>{v.desc}</div>
                            <div className="kv-grid" style={{ padding: 9 }}>
                              <span className="kv-k">已安装</span>
                              <span className="kv-v mono">{v.pkg} {v.installed} ({v.kind})</span>
                              <span className="kv-k">修复版本</span>
                              <span className="kv-v mono" style={{ color: 'var(--ok)' }}>{v.fixed || '暂无修复版本'}</span>
                              <span className="kv-k">来自分层</span>
                              <span className="kv-v mono">{v.layer} {v.base ? '· 基础镜像' : ''}</span>
                              <span className="kv-k">公告</span>
                              <span className="kv-v">
                                <button type="button" className="domain-link" onClick={() => onNotify(`已打开安全公告 ${v.url}`)}>
                                  <Icon name="out" size={11} /><span>{v.url}</span>
                                </button>
                              </span>
                            </div>
                          </div>
                        )}
                      </div>
                    );
                  })}
                </>
              )
            )}

            {/* RESTORED: Complete Image Info tab matching user screenshot */}
            {dockTab === 'info' && (
              <div className="kv-grid">
                <span className="kv-k">ID</span>
                <span className="kv-v mono">{selected.id}</span>
                <span className="kv-k">标签</span>
                <span className="kv-v mono">{(selected.tags || [`${selected.repo}:${selected.tag}`]).join('\n')}</span>
                <span className="kv-k">平台</span>
                <span className="kv-v mono">{selected.platform}</span>
                <span className="kv-k">大小</span>
                <span className="kv-v mono">{selected.sizeMB} MB</span>
                <span className="kv-k">创建</span>
                <span className="kv-v">{selected.created}</span>
                <span className="kv-k">Entrypoint</span>
                <span className="kv-v mono">{selected.entrypoint || '—'}</span>
                <span className="kv-k">工作目录</span>
                <span className="kv-v mono">{selected.workdir || '/'}</span>
                <span className="kv-k">环境变量</span>
                <span className="kv-v mono" style={{ whiteSpace: 'pre-wrap' }}>
                  {(selected.env || []).length ? selected.env.join('\n') : '—'}
                </span>
              </div>
            )}
          </div>
        </aside>
      )}
    </div>
  );
}

Object.assign(window, { OverviewPage, ContainersPage, ImagesPage });
