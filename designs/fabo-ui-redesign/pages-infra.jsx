const { useState } = React;

/* ==========================================================================
   4. BUILDS PAGE (Complete 4 Dock Tabs: 步骤 / 分层 / 安全扫描 / 信息)
   ========================================================================== */
function BuildsPage({ builds, images, onPruneFailed, onRemoveBuild, onRescan, onNotify }) {
  const [filter, setFilter] = useState('all');
  const [stepFilter, setStepFilter] = useState('all');
  const [openStepLog, setOpenStepLog] = useState({});
  const [selectedId, setSelectedId] = useState(builds[0]?.id || '');
  const [dockTab, setDockTab] = useState('steps');

  const failedCount = builds.filter((b) => b.status === 'error').length;
  const visible = builds.filter((b) => filter === 'all' || b.status === filter);
  const selected = builds.find((b) => b.id === selectedId) || visible[0];
  const outputImage = selected && images.find((i) => i.id === selected.imageId);

  const filteredSteps = (selected?.steps || []).filter((st) => {
    if (stepFilter === 'ran') return !st.cached;
    if (stepFilter === 'cached') return st.cached;
    if (stepFilter === 'error') return st.ok === false;
    return true;
  });

  const badgeFor = (st) => {
    if (st === 'success') return <span className="pill pill-ok">成功</span>;
    if (st === 'error') return <span className="pill pill-err">错误</span>;
    return <span className="pill pill-warn">构建中…</span>;
  };

  return (
    <div className="stage-main-row" data-screen-label="Builds">
      <div className="page-column">
        <div className="page-head">
          <div className="page-head-left">
            <h1 className="page-title">构建</h1>
            <span className="page-summary mono">Buildx · fabo-build (Rosetta amd64)</span>
          </div>
          {failedCount > 0 && (
            <button type="button" className="btn btn-plain" onClick={onPruneFailed}>
              <Icon name="trash" size={13} />清理 {failedCount} 个失败的构建
            </button>
          )}
        </div>

        <div className="toolbar">
          <div className="seg-control">
            {[
              ['all', '全部', builds.length],
              ['running', '进行中', builds.filter((b) => b.status === 'running').length],
              ['success', '成功', builds.filter((b) => b.status === 'success').length],
              ['error', '错误', failedCount],
            ].map(([id, label, num]) => (
              <button key={id} type="button" className={`seg-btn ${filter === id ? 'active' : ''}`} onClick={() => setFilter(id)}>
                <span>{label}</span>
                <span className="seg-count">{num}</span>
              </button>
            ))}
          </div>
        </div>

        <div className="table-scroll">
          <div className="table-head">
            <span className="cell-grow">名称</span>
            <span style={{ width: 112 }}>步骤</span>
            <span style={{ width: 68, textAlign: 'right' }}>耗时</span>
            <span style={{ width: 72, textAlign: 'right' }}>开始</span>
            <span style={{ width: 34 }}></span>
          </div>
          {visible.map((b) => (
            <div key={b.id} className={`table-row ${selected?.id === b.id ? 'selected' : ''}`} onClick={() => setSelectedId(b.id)}>
              <div className="cell-grow">
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  <span className={`status-dot ${b.status === 'success' ? 'running' : b.status === 'error' ? 'failed' : 'busy'}`}></span>
                  <span className="cell-name mono">{b.name}</span>
                  {b.lints.length > 0 && <span className="pill pill-warn">{b.lints.length} 警告</span>}
                </div>
                <div className="cell-sub mono">{b.context} · {b.platform}</div>
              </div>
              <span className="mono" style={{ width: 112, fontSize: 11.5, color: 'var(--muted)' }}>
                {b.done}/{b.total} · {b.cached} 缓存
              </span>
              <span className="mono" style={{ width: 68, textAlign: 'right', fontSize: 12 }}>{b.duration}</span>
              <span style={{ width: 72, textAlign: 'right', fontSize: 12, color: 'var(--muted)' }}>{b.when}</span>
              <div className="row-actions" style={{ width: 34 }} onClick={(e) => e.stopPropagation()}>
                <button type="button" className="icon-btn danger" disabled={b.status === 'running'} title="删除构建记录" onClick={() => onRemoveBuild(b.id)}>
                  <Icon name="trash" size={14} />
                </button>
              </div>
            </div>
          ))}
        </div>
      </div>

      {selected && (
        <aside className="detail-dock">
          <div className="dock-head">
            <div className="dock-title-wrap">
              <div className="dock-title mono">
                <span>{selected.name}</span>
                {badgeFor(selected.status)}
              </div>
              <div className="dock-sub mono">
                <span><Icon name="clock" size={11} style={{ display: 'inline', verticalAlign: '-1px', marginRight: 3 }} />{selected.duration}</span>
                <span>{selected.done}/{selected.total}（{selected.cached} 缓存）</span>
                {selected.lints.length > 0 && <span style={{ color: 'var(--warn)' }}>{selected.lints.length} 警告</span>}
              </div>
            </div>
            <div style={{ display: 'flex', gap: 2 }}>
              <button type="button" className="icon-btn" title="复制构建 ID" onClick={() => onNotify(`已复制构建 ID ${selected.id}`)}>
                <Icon name="copy" size={14} />
              </button>
              <button type="button" className="icon-btn danger" disabled={selected.status === 'running'} title="删除构建记录" onClick={() => onRemoveBuild(selected.id)}>
                <Icon name="trash" size={14} />
              </button>
            </div>
          </div>

          {/* Exact 4 Tabs matching desktop/builds_view.go: 步骤 | 分层 | 安全扫描 | 信息 */}
          <div className="dock-tabs">
            <button type="button" className={`dock-tab ${dockTab === 'steps' ? 'active' : ''}`} onClick={() => setDockTab('steps')}>
              步骤 {selected.steps.length}
            </button>
            <button type="button" className={`dock-tab ${dockTab === 'layers' ? 'active' : ''}`} onClick={() => setDockTab('layers')}>
              分层
            </button>
            <button type="button" className={`dock-tab ${dockTab === 'security' ? 'active' : ''}`} onClick={() => setDockTab('security')}>
              安全扫描
            </button>
            <button type="button" className={`dock-tab ${dockTab === 'info' ? 'active' : ''}`} onClick={() => setDockTab('info')}>
              信息
            </button>
          </div>

          <div className="dock-body">
            {dockTab === 'steps' && (
              <>
                <div className="seg-control" style={{ alignSelf: 'flex-start' }}>
                  {[['all', '全部'], ['ran', '已执行'], ['cached', '缓存'], ['error', '失败']].map(([id, label]) => (
                    <button key={id} type="button" className={`seg-btn ${stepFilter === id ? 'active' : ''}`} onClick={() => setStepFilter(id)}>
                      {label}
                    </button>
                  ))}
                </div>

                {selected.lints.length > 0 && (
                  <div className="panel-card" style={{ padding: 10, borderColor: 'var(--warn)', background: 'var(--warn-soft)' }}>
                    <div style={{ fontWeight: 600, fontSize: 12, color: 'var(--warn)' }}>Dockerfile Lint 警告 ({selected.lints.length})</div>
                    {selected.lints.map((l, i) => (
                      <div key={i} className="mono" style={{ fontSize: 11.5 }}>
                        Line {l.line} · <strong>{l.rule}</strong>: {l.msg}
                      </div>
                    ))}
                  </div>
                )}

                {filteredSteps.map((st) => {
                  const isOpen = !!openStepLog[`${selected.id}-${st.id}`];
                  return (
                    <div
                      key={st.id}
                      className="layer-row"
                      style={{ borderColor: st.ok === false ? 'var(--err)' : undefined, cursor: 'pointer' }}
                      onClick={() => setOpenStepLog((p) => ({ ...p, [`${selected.id}-${st.id}`]: !isOpen }))}
                    >
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <Icon name={isOpen ? 'down' : 'chevron'} size={11} style={{ color: 'var(--muted)' }} />
                        <span className={`status-dot ${st.ok === true ? 'running' : st.ok === false ? 'failed' : 'busy'}`}></span>
                        <span className="mono cell-grow" style={{ fontSize: 11.5 }}>{st.name}</span>
                        {st.cached && <span className="pill pill-info">缓存</span>}
                        <span className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }}>{st.dur}</span>
                      </div>
                      {st.err && (
                        <div className="mono" style={{ fontSize: 11.5, color: 'var(--err)', background: 'var(--err-soft)', padding: '5px 8px', borderRadius: 5 }}>
                          {st.err}
                        </div>
                      )}
                      {isOpen && st.log && (
                        <div className="log-box" style={{ minHeight: 42, padding: '6px 9px' }}>{st.log}</div>
                      )}
                    </div>
                  );
                })}
              </>
            )}

            {dockTab === 'layers' && (
              outputImage ? (
                outputImage.layers.map((l, idx) => (
                  <div key={idx} className="layer-row">
                    <div style={{ display: 'flex', justifyContent: 'space-between', gap: 10 }}>
                      <span className="mono" style={{ fontSize: 11.5 }}>{idx + 1}. {l.cmd}</span>
                      <span className="mono" style={{ fontSize: 11.5, fontWeight: 600 }}>{l.sizeMB} MB</span>
                    </div>
                    <div className="meter" style={{ height: 4 }}>
                      <div className="meter-fill" style={{ width: `${Math.max(4, (l.sizeMB / outputImage.sizeMB) * 100)}%` }}></div>
                    </div>
                  </div>
                ))
              ) : (
                <div className="empty-state">本次构建未产出本地镜像分层</div>
              )
            )}

            {dockTab === 'security' && (
              outputImage ? (
                <>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <span style={{ fontSize: 12, color: 'var(--sub)' }}>产出镜像：{outputImage.repo}:{outputImage.tag}</span>
                    <button type="button" className="btn btn-plain btn-sm" onClick={() => onRescan(outputImage.id)}>重新扫描</button>
                  </div>
                  {outputImage.vulns.length === 0 ? (
                    <div className="empty-state">
                      <Icon name="shieldCheck" size={26} style={{ color: 'var(--ok)' }} />
                      <div>未发现已知漏洞</div>
                    </div>
                  ) : (
                    outputImage.vulns.map((v) => (
                      <div key={v.id} className="panel-card" style={{ padding: 11 }}>
                        <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                          <span className="pill pill-warn">{v.sev}</span>
                          <strong className="mono" style={{ fontSize: 12 }}>{v.id}</strong>
                          <span className="mono" style={{ fontSize: 11.5, color: 'var(--muted)' }}>{v.pkg} → {v.fixed}</span>
                        </div>
                        <div style={{ fontSize: 12, color: 'var(--sub)' }}>{v.desc}</div>
                      </div>
                    ))
                  )}
                </>
              ) : (
                <div className="empty-state">构建完成并产出镜像后可进行安全扫描</div>
              )
            )}

            {dockTab === 'info' && (
              <div className="kv-grid">
                <span className="kv-k">构建 ID</span>
                <span className="kv-v mono">{selected.id}</span>
                <span className="kv-k">镜像名</span>
                <span className="kv-v mono">{selected.name}</span>
                <span className="kv-k">构建器</span>
                <span className="kv-v mono">{selected.builder}</span>
                <span className="kv-k">上下文路径</span>
                <span className="kv-v mono">{selected.context}</span>
                <span className="kv-k">Dockerfile</span>
                <span className="kv-v mono">{selected.dockerfile}</span>
                <span className="kv-k">目标平台</span>
                <span className="kv-v mono">{selected.platform}</span>
                <span className="kv-k">开始时间</span>
                <span className="kv-v">{selected.when}</span>
                <span className="kv-k">总耗时</span>
                <span className="kv-v mono">{selected.duration}</span>
              </div>
            )}
          </div>
        </aside>
      )}
    </div>
  );
}

/* ==========================================================================
   5. VOLUMES & NETWORKS (Restores Info + UsedBy/Containers 2 Tabs & Prune)
   ========================================================================== */
function VolumesPage({ volumes, onDeleteVolume, onPruneUnused, onCreateVolume, onJumpContainer, onNotify }) {
  const [selected, setSelected] = useState(volumes[0]?.name || '');
  const [dockTab, setDockTab] = useState('info');
  const selObj = volumes.find((v) => v.name === selected);
  const unusedCount = volumes.filter((v) => v.usedBy.length === 0).length;

  return (
    <div className="stage-main-row" data-screen-label="Volumes">
      <div className="page-column">
        <div className="page-head">
          <div className="page-head-left">
            <h1 className="page-title">卷</h1>
            <span className="page-summary mono">{volumes.length} 个卷</span>
          </div>
          <div className="page-head-actions">
            {unusedCount > 0 && (
              <button type="button" className="btn btn-ghost" onClick={onPruneUnused}>
                清理未使用 {unusedCount}
              </button>
            )}
            <button type="button" className="btn btn-primary" onClick={onCreateVolume}>
              <Icon name="plus" size={14} />创建卷
            </button>
          </div>
        </div>

        <div className="table-scroll">
          <div className="table-head">
            <span className="cell-grow">名称</span>
            <span style={{ width: 72 }}>驱动</span>
            <span style={{ width: 82, textAlign: 'right' }}>大小</span>
            <span style={{ width: 132 }}>使用者</span>
            <span style={{ width: 72, textAlign: 'right' }}>创建</span>
            <span style={{ width: 36 }}></span>
          </div>
          {volumes.map((v) => (
            <div key={v.name} className={`table-row ${selected === v.name ? 'selected' : ''}`} onClick={() => setSelected(v.name)}>
              <div className="cell-grow">
                <div className="cell-name mono">{v.name}</div>
                <div className="cell-sub mono">{v.mount}</div>
              </div>
              <span className="mono" style={{ width: 72, fontSize: 12, color: 'var(--muted)' }}>{v.driver}</span>
              <span className="mono" style={{ width: 82, textAlign: 'right', fontSize: 12 }}>
                {v.sizeMB >= 1024 ? `${(v.sizeMB / 1024).toFixed(2)} GB` : `${v.sizeMB} MB`}
              </span>
              <span className="mono" style={{ width: 132, fontSize: 12, color: v.usedBy.length ? 'var(--text)' : 'var(--muted)' }}>
                {v.usedBy.length ? v.usedBy.join(', ') : '—'}
              </span>
              <span style={{ width: 72, textAlign: 'right', fontSize: 12, color: 'var(--muted)' }}>{v.created}</span>
              <div className="row-actions" style={{ width: 36 }} onClick={(e) => e.stopPropagation()}>
                <button type="button" className="icon-btn danger" disabled={v.usedBy.length > 0} title="删除卷" onClick={() => onDeleteVolume(v.name)}>
                  <Icon name="trash" size={14} />
                </button>
              </div>
            </div>
          ))}
        </div>
      </div>

      {selObj && (
        <aside className="detail-dock">
          <div className="dock-head">
            <div className="dock-title-wrap">
              <div className="dock-title mono">{selObj.name}</div>
              <div className="dock-sub">驱动：{selObj.driver} · {selObj.created}</div>
            </div>
            <button type="button" className="btn btn-plain btn-sm" onClick={() => onNotify(`已在 Finder 打开卷 ${selObj.name}`)}>
              <Icon name="out" size={12} />Finder
            </button>
          </div>
          <div className="dock-tabs">
            <button type="button" className={`dock-tab ${dockTab === 'info' ? 'active' : ''}`} onClick={() => setDockTab('info')}>信息</button>
            <button type="button" className={`dock-tab ${dockTab === 'users' ? 'active' : ''}`} onClick={() => setDockTab('users')}>使用者 {selObj.usedBy.length}</button>
          </div>
          <div className="dock-body">
            {dockTab === 'info' ? (
              <div className="kv-grid">
                <span className="kv-k">名称</span>
                <span className="kv-v mono">{selObj.name}</span>
                <span className="kv-k">驱动</span>
                <span className="kv-v mono">{selObj.driver}</span>
                <span className="kv-k">挂载点</span>
                <span className="kv-v mono">{selObj.mount}</span>
                <span className="kv-k">大小</span>
                <span className="kv-v mono">{selObj.sizeMB} MB</span>
                <span className="kv-k">创建</span>
                <span className="kv-v">{selObj.created}</span>
              </div>
            ) : selObj.usedBy.length ? (
              selObj.usedBy.map((name) => (
                <button key={name} type="button" className="table-row" style={{ width: '100%' }} onClick={() => onJumpContainer(name)}>
                  <Icon name="box" size={14} style={{ color: 'var(--accent)' }} />
                  <span className="mono cell-grow" style={{ textAlign: 'left' }}>{name}</span>
                  <Icon name="chevron" size={13} style={{ color: 'var(--muted)' }} />
                </button>
              ))
            ) : (
              <div className="empty-state">暂无容器挂载此卷</div>
            )}
          </div>
        </aside>
      )}
    </div>
  );
}

function NetworksPage({ networks, onCreateNetwork, onDeleteNetwork, onJumpContainer }) {
  const [selected, setSelected] = useState(networks[0]?.id || '');
  const [dockTab, setDockTab] = useState('info');
  const selObj = networks.find((n) => n.id === selected);

  return (
    <div className="stage-main-row" data-screen-label="Networks">
      <div className="page-column">
        <div className="page-head">
          <div className="page-head-left">
            <h1 className="page-title">网络</h1>
            <span className="page-summary mono">{networks.length} 个网络 · 自动分配 /20 网段</span>
          </div>
          <button type="button" className="btn btn-primary" onClick={onCreateNetwork}>
            <Icon name="plus" size={14} />创建网络
          </button>
        </div>
        <div className="table-scroll">
          <div className="table-head">
            <span className="cell-grow">名称</span>
            <span style={{ width: 74 }}>驱动</span>
            <span style={{ width: 126 }}>子网</span>
            <span style={{ width: 96 }}>网关</span>
            <span style={{ width: 52, textAlign: 'center' }}>容器</span>
            <span style={{ width: 64, textAlign: 'right' }}>创建</span>
            <span style={{ width: 34 }}></span>
          </div>
          {networks.map((n) => (
            <div key={n.id} className={`table-row ${selected === n.id ? 'selected' : ''}`} onClick={() => setSelected(n.id)}>
              <div className="cell-grow" style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <span className="cell-name mono">{n.name}</span>
                {n.builtin && <span className="pill pill-muted">内置</span>}
              </div>
              <span className="mono" style={{ width: 74, fontSize: 12, color: 'var(--muted)' }}>{n.driver}</span>
              <span className="mono" style={{ width: 126, fontSize: 12 }}>{n.subnet}</span>
              <span className="mono" style={{ width: 96, fontSize: 12, color: 'var(--muted)' }}>{n.gateway}</span>
              <span className="mono" style={{ width: 52, textAlign: 'center', fontSize: 12 }}>{n.containers.length || '—'}</span>
              <span style={{ width: 64, textAlign: 'right', fontSize: 12, color: 'var(--muted)' }}>{n.created}</span>
              <div className="row-actions" style={{ width: 34 }} onClick={(e) => e.stopPropagation()}>
                <button type="button" className="icon-btn danger" disabled={n.builtin || n.containers.length > 0} onClick={() => onDeleteNetwork(n.id)}>
                  <Icon name="trash" size={14} />
                </button>
              </div>
            </div>
          ))}
        </div>
      </div>

      {selObj && (
        <aside className="detail-dock">
          <div className="dock-head">
            <div className="dock-title-wrap">
              <div className="dock-title mono">{selObj.name}</div>
              <div className="dock-sub">{selObj.driver} · 网关 {selObj.gateway}</div>
            </div>
          </div>
          <div className="dock-tabs">
            <button type="button" className={`dock-tab ${dockTab === 'info' ? 'active' : ''}`} onClick={() => setDockTab('info')}>信息</button>
            <button type="button" className={`dock-tab ${dockTab === 'containers' ? 'active' : ''}`} onClick={() => setDockTab('containers')}>容器 {selObj.containers.length}</button>
          </div>
          <div className="dock-body">
            {dockTab === 'info' ? (
              <div className="kv-grid">
                <span className="kv-k">ID</span>
                <span className="kv-v mono">{selObj.id}</span>
                <span className="kv-k">驱动</span>
                <span className="kv-v mono">{selObj.driver}</span>
                <span className="kv-k">子网</span>
                <span className="kv-v mono">{selObj.subnet}</span>
                <span className="kv-k">网关</span>
                <span className="kv-v mono">{selObj.gateway}</span>
                <span className="kv-k">创建</span>
                <span className="kv-v">{selObj.created}</span>
                <span className="kv-k">代理绕过</span>
                <span className="kv-v">同网段成员名与别名自动注入 NO_PROXY</span>
              </div>
            ) : selObj.containers.length ? (
              selObj.containers.map((name) => (
                <button key={name} type="button" className="table-row" style={{ width: '100%' }} onClick={() => onJumpContainer(name)}>
                  <Icon name="box" size={14} style={{ color: 'var(--accent)' }} />
                  <span className="mono cell-grow" style={{ textAlign: 'left' }}>{name}</span>
                  <Icon name="chevron" size={13} style={{ color: 'var(--muted)' }} />
                </button>
              ))
            ) : (
              <div className="empty-state">暂无已连接容器</div>
            )}
          </div>
        </aside>
      )}
    </div>
  );
}

/* ==========================================================================
   6. LINUX MACHINES & 7. KUBERNETES (With Pod Info/Logs + Previous + Refresh)
   ========================================================================== */
function MachinesPage({ machines, onToggleMachine, onOpenNewMachine, onDeleteMachine }) {
  const [activeTerm, setActiveTerm] = useState(null);

  if (activeTerm) {
    const m = machines.find((x) => x.id === activeTerm);
    return (
      <div className="page-column" data-screen-label="Machine Terminal">
        <div className="page-head">
          <div className="page-head-left">
            <button type="button" className="icon-btn" onClick={() => setActiveTerm(null)}>
              <Icon name="back" size={16} />
            </button>
            <h1 className="page-title mono">{m?.name}</h1>
            <span className="page-summary">{m?.distro} · {m?.systemd ? 'PID 1 systemd' : '轻量模式'} · 共享 {m?.sharedHome}</span>
          </div>
        </div>
        <div style={{ flex: 1, minHeight: 0, padding: '0 var(--page-pad-x) 18px', display: 'flex' }}>
          <div style={{ flex: 1, borderRadius: 'var(--radius-card)', overflow: 'hidden', border: '1px solid var(--line)', display: 'flex' }}>
            <InteractiveTerminal
              prompt={`${m?.user}@${m?.name}:~$`}
              initialLines={[`Welcome to ${m?.distro} (Fabo Linux Machine · UID/GID mapped · sudo nopasswd)`, `Shared Mac home mounted at ${m?.sharedHome}`]}
            />
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="page-column" data-screen-label="Machines">
      <div className="page-head">
        <div className="page-head-left">
          <h1 className="page-title">Linux 机器</h1>
          <span className="page-summary">宿主用户映射 · 共享主目录 · 免密 sudo</span>
        </div>
        <button type="button" className="btn btn-primary" onClick={onOpenNewMachine}>
          <Icon name="plus" size={14} />新建 Linux 机器
        </button>
      </div>
      <div className="scroll-body">
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(300px, 1fr))', gap: 12 }}>
          {machines.map((m) => (
            <div key={m.id} className="panel-card">
              <div className="panel-card-head">
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  <span className={`status-dot ${m.state}`}></span>
                  <strong className="mono" style={{ fontSize: 14 }}>{m.name}</strong>
                </div>
                {m.systemd && <span className="pill pill-accent mono">systemd</span>}
              </div>
              <div style={{ fontSize: 12.5, color: 'var(--sub)' }}>{m.distro}</div>
              <div className="kv-grid" style={{ padding: 9 }}>
                <span className="kv-k">IP 地址</span>
                <span className="kv-v mono">{m.ip}</span>
                <span className="kv-k">CPU / 内存</span>
                <span className="kv-v mono">{m.cpu} · {m.mem}</span>
                <span className="kv-k">共享目录</span>
                <span className="kv-v mono">{m.sharedHome}</span>
              </div>
              <div style={{ display: 'flex', gap: 8 }}>
                <button type="button" className="btn btn-primary btn-sm" style={{ flex: 1 }} disabled={m.state !== 'running'} onClick={() => setActiveTerm(m.id)}>
                  <Icon name="terminal" size={13} />打开 Shell
                </button>
                <button type="button" className="btn btn-plain btn-sm" onClick={() => onToggleMachine(m.id)}>
                  <Icon name={m.state === 'running' ? 'stop' : 'play'} size={13} />{m.state === 'running' ? '停止' : '启动'}
                </button>
                <button type="button" className="icon-btn danger" onClick={() => onDeleteMachine(m.id)}>
                  <Icon name="trash" size={14} />
                </button>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function KubernetesPage({ k8s, onToggleCluster, onToggleForward, onDeletePod, onOpenSettings, onNotify }) {
  const [tab, setTab] = useState('pods');
  const [selectedPod, setSelectedPod] = useState(k8s.pods[0]?.name || '');
  const [podTab, setPodTab] = useState('logs');
  const [previousLogs, setPreviousLogs] = useState(false);
  const podObj = k8s.pods.find((p) => p.name === selectedPod);

  return (
    <div className="stage-main-row" data-screen-label="Kubernetes">
      <div className="page-column">
        <div className="page-head">
          <div className="page-head-left">
            <h1 className="page-title">Kubernetes</h1>
            <span className="page-summary mono">{k8s.running ? `${k8s.version} · Context: ${k8s.context}` : '集群已关闭'}</span>
          </div>
          <div className="page-head-actions">
            <button type="button" className="btn btn-plain" onClick={() => onNotify('已刷新 Pods 与 Services 状态')}>
              <Icon name="refresh" size={13} />刷新
            </button>
            <button type="button" className="btn btn-plain" onClick={onOpenSettings}>
              <Icon name="settings" size={13} />集群设置
            </button>
            <button type="button" className={`btn ${k8s.running ? 'btn-plain' : 'btn-primary'}`} onClick={onToggleCluster}>
              <Icon name={k8s.running ? 'stop' : 'play'} size={13} />{k8s.running ? '停止集群' : '启动 k3s'}
            </button>
          </div>
        </div>

        <div className="toolbar">
          <div className="seg-control">
            <button type="button" className={`seg-btn ${tab === 'pods' ? 'active' : ''}`} onClick={() => setTab('pods')}>
              Pods <span className="seg-count">{k8s.pods.length}</span>
            </button>
            <button type="button" className={`seg-btn ${tab === 'services' ? 'active' : ''}`} onClick={() => setTab('services')}>
              Services & 转发 <span className="seg-count">{k8s.services.length}</span>
            </button>
          </div>
          <button type="button" className="btn btn-ghost btn-sm" onClick={() => onNotify('已复制 kubeconfig 路径 (~/.kube/config)')}>
            <Icon name="copy" size={12} />复制 kubeconfig
          </button>
        </div>

        {!k8s.running ? (
          <div className="empty-state">
            <Icon name="helm" size={32} />
            <div style={{ color: 'var(--text)', fontWeight: 600 }}>本地 k3s 集群未运行</div>
            <button type="button" className="btn btn-primary" onClick={onToggleCluster}>启动单节点 k3s 集群</button>
          </div>
        ) : (
          <div className="table-scroll">
            {tab === 'pods' ? (
              <>
                <div className="table-head">
                  <span className="cell-grow">Pod 名称</span>
                  <span style={{ width: 100 }}>Namespace</span>
                  <span style={{ width: 88 }}>状态</span>
                  <span style={{ width: 64 }}>就绪</span>
                  <span style={{ width: 38 }}></span>
                </div>
                {k8s.pods.map((p) => (
                  <div key={p.name} className={`table-row ${selectedPod === p.name ? 'selected' : ''}`} onClick={() => setSelectedPod(p.name)}>
                    <div className="cell-grow">
                      <div className="cell-name mono">{p.name}</div>
                      <div className="cell-sub mono">IP {p.ip} · 重启 {p.restarts} 次 · {p.age}</div>
                    </div>
                    <span className="pill pill-muted mono" style={{ width: 92, justifyContent: 'center' }}>{p.ns}</span>
                    <span className="pill pill-ok" style={{ width: 80, justifyContent: 'center' }}>{p.status}</span>
                    <span className="mono" style={{ width: 64, fontSize: 12 }}>{p.ready}</span>
                    <div className="row-actions" style={{ width: 38 }} onClick={(e) => e.stopPropagation()}>
                      <button type="button" className="icon-btn danger" onClick={() => onDeletePod(p.name)}>
                        <Icon name="trash" size={14} />
                      </button>
                    </div>
                  </div>
                ))}
              </>
            ) : (
              <>
                <div className="table-head">
                  <span className="cell-grow">Service</span>
                  <span style={{ width: 100 }}>类型</span>
                  <span style={{ width: 112 }}>ClusterIP</span>
                  <span style={{ width: 164, textAlign: 'right' }}>本地端口转发</span>
                </div>
                {k8s.services.map((s) => (
                  <div key={s.name} className="table-row">
                    <div className="cell-grow">
                      <div className="cell-name mono">{s.name}</div>
                      <div className="cell-sub mono">{s.ns} · {s.ports}</div>
                    </div>
                    <span className="pill pill-muted mono" style={{ width: 92, justifyContent: 'center' }}>{s.type}</span>
                    <span className="mono" style={{ width: 112, fontSize: 12 }}>{s.clusterIP}</span>
                    <div style={{ width: 164, display: 'flex', justifyContent: 'flex-end' }}>
                      <button type="button" className={`btn btn-sm ${s.forwarded ? 'btn-primary' : 'btn-plain'}`} onClick={() => onToggleForward(s.name)}>
                        <Icon name="link" size={12} />{s.forwarded ? `localhost:${s.forwarded}` : '转发到本地'}
                      </button>
                    </div>
                  </div>
                ))}
              </>
            )}
          </div>
        )}
      </div>

      {k8s.running && tab === 'pods' && podObj && (
        <aside className="detail-dock">
          <div className="dock-head">
            <div className="dock-title-wrap">
              <div className="dock-title mono">{podObj.name}</div>
              <div className="dock-sub mono">{podObj.ns} · {podObj.ip}</div>
            </div>
          </div>
          <div className="dock-tabs">
            <button type="button" className={`dock-tab ${podTab === 'info' ? 'active' : ''}`} onClick={() => setPodTab('info')}>信息</button>
            <button type="button" className={`dock-tab ${podTab === 'logs' ? 'active' : ''}`} onClick={() => setPodTab('logs')}>日志</button>
          </div>
          <div className="dock-body">
            {podTab === 'info' ? (
              <div className="kv-grid">
                <span className="kv-k">Namespace</span>
                <span className="kv-v mono">{podObj.ns}</span>
                <span className="kv-k">节点</span>
                <span className="kv-v mono">{podObj.node}</span>
                <span className="kv-k">Pod IP</span>
                <span className="kv-v mono">{podObj.ip}</span>
                <span className="kv-k">状态 / 就绪</span>
                <span className="kv-v mono">{podObj.status} ({podObj.ready})</span>
                <span className="kv-k">重启次数</span>
                <span className="kv-v mono">{podObj.restarts}</span>
                <span className="kv-k">容器</span>
                <span className="kv-v mono">{podObj.containers.join('\n')}</span>
              </div>
            ) : (
              <>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                  <span style={{ fontSize: 12, color: 'var(--sub)' }}>持续 Pod 日志（保留 2,000 行）</span>
                  <button
                    type="button"
                    style={{ display: 'inline-flex', alignItems: 'center', gap: 5, fontSize: 12, color: 'var(--sub)' }}
                    onClick={() => setPreviousLogs((v) => !v)}
                  >
                    <span className={`checkbox ${previousLogs ? 'checked' : ''}`}>{previousLogs && <Icon name="check" size={10} />}</span>
                    <span>上次退出日志</span>
                  </button>
                </div>
                <div className="log-box" style={{ minHeight: 260 }}>
                  {(previousLogs ? podObj.prevLogs : podObj.logs).length ? (
                    (previousLogs ? podObj.prevLogs : podObj.logs).map((line, i) => <div key={i}>{line}</div>)
                  ) : (
                    <div style={{ color: '#6b7280' }}>暂无{previousLogs ? '上次退出' : ''}日志</div>
                  )}
                </div>
              </>
            )}
          </div>
        </aside>
      )}
    </div>
  );
}

/* ==========================================================================
   8. SHARE (With Account, Relay, Traffic Table + Request Log Dock), DEBUG, USB, TERMINAL
   ========================================================================== */
function SharePage({ shares, account, onStopShare, onOpenNewShare, onNotify }) {
  const [selectedId, setSelectedId] = useState(shares[0]?.id || '');
  const selected = shares.find((s) => s.id === selectedId);

  return (
    <div className="stage-main-row" data-screen-label="Share">
      <div className="page-column">
        <div className="page-head">
          <div className="page-head-left">
            <h1 className="page-title">共享</h1>
            <span className="page-summary mono">{shares.length} 个在线 · {account.server}</span>
          </div>
          <div className="page-head-actions">
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 12, color: 'var(--sub)' }}>
              <span className="status-dot running" style={{ width: 7, height: 7 }}></span>
              <strong className="mono">{account.login}</strong>
              <span className="pill pill-accent">{account.plan}</span>
            </span>
            <button type="button" className="btn btn-primary" onClick={onOpenNewShare}>
              <Icon name="plus" size={14} />新建链接
            </button>
            <DropdownMenu
              triggerTitle="共享账号"
              items={[
                { label: '更换中继…', icon: 'globe', run: () => onNotify(`当前中继：${account.server} (ALPN fabo-share/1)`) },
                { label: '套餐与账单…', icon: 'file', run: () => onNotify('已打开套餐与账单页面') },
                { sep: true },
                { label: '退出登录', danger: true, run: () => onNotify('演示环境保持已登录状态') },
              ]}
            />
          </div>
        </div>

        <div className="table-scroll">
          <div className="table-head">
            <span style={{ width: 150 }}>目标</span>
            <span className="cell-grow">公开地址</span>
            <span style={{ width: 76 }}>状态</span>
            {!selected && <span style={{ width: 64, textAlign: 'right' }}>请求</span>}
            {!selected && <span style={{ width: 76, textAlign: 'right' }}>流量</span>}
            <span style={{ width: 68, textAlign: 'right' }}>操作</span>
          </div>
          {shares.map((sh) => (
            <div key={sh.id} className={`table-row ${selectedId === sh.id ? 'selected' : ''}`} onClick={() => setSelectedId(sh.id)}>
              <div style={{ width: 150 }}>
                <div className="cell-name mono">{sh.target}</div>
                <div className="cell-sub">{sh.kind}</div>
              </div>
              <div className="cell-grow">
                <button type="button" className="domain-link" onClick={(e) => { e.stopPropagation(); onNotify(`已打开 ${sh.url}`); }}>
                  <span>{sh.url.replace('https://', '')}</span>
                </button>
              </div>
              <div style={{ width: 76, display: 'flex', alignItems: 'center', gap: 6, fontSize: 12 }}>
                <span className="status-dot running"></span>在线
              </div>
              {!selected && <span className="mono" style={{ width: 64, textAlign: 'right', fontSize: 12 }}>{sh.requests}</span>}
              {!selected && <span className="mono" style={{ width: 76, textAlign: 'right', fontSize: 12 }}>{sh.traffic}</span>}
              <div className="row-actions" style={{ width: 68 }} onClick={(e) => e.stopPropagation()}>
                <button type="button" className="icon-btn" title="复制链接" onClick={() => onNotify(`已复制 ${sh.url}`)}>
                  <Icon name="copy" size={14} />
                </button>
                <button type="button" className="icon-btn danger" title="停止共享" onClick={() => onStopShare(sh.id)}>
                  <Icon name="stop" size={14} />
                </button>
              </div>
            </div>
          ))}
        </div>
      </div>

      {selected && (
        <aside className="detail-dock">
          <div className="dock-head">
            <div className="dock-title-wrap">
              <div className="dock-title mono">{selected.url.replace('https://', '')}</div>
              <div className="dock-sub mono">{selected.target} · {selected.traffic} · {selected.latency}</div>
            </div>
            <button type="button" className="icon-btn" onClick={() => setSelectedId('')}><Icon name="x" size={14} /></button>
          </div>
          <div className="dock-body">
            <div className="kv-grid">
              <span className="kv-k">公开地址</span>
              <span className="kv-v mono">{selected.url}</span>
              <span className="kv-k">转发目标</span>
              <span className="kv-v mono">{selected.target} ({selected.kind})</span>
              <span className="kv-k">请求 / 流量</span>
              <span className="kv-v mono">{selected.requests} req · {selected.traffic}</span>
              <span className="kv-k">开启于</span>
              <span className="kv-v">{selected.since}</span>
            </div>
            <div className="panel-card" style={{ padding: 12 }}>
              <div className="panel-card-title">最近入站请求</div>
              {(selected.recentReqs || []).map((r, i) => (
                <div key={i} className="mono" style={{ display: 'flex', gap: 8, fontSize: 11.5, padding: '4px 0', borderBottom: '1px solid var(--line)' }}>
                  <span style={{ color: 'var(--muted)' }}>{r.ts}</span>
                  <span style={{ color: 'var(--accent)', fontWeight: 600 }}>{r.method}</span>
                  <span className="cell-grow">{r.path}</span>
                  <span style={{ color: 'var(--ok)' }}>{r.status}</span>
                  <span style={{ color: 'var(--muted)' }}>{r.dur}</span>
                </div>
              ))}
            </div>
          </div>
        </aside>
      )}
    </div>
  );
}

function DebugPage({ sessions, onSendFrame }) {
  const [activeId, setActiveId] = useState(sessions[0]?.id || '');
  const [viewMode, setViewMode] = useState('utf8');
  const [payload, setPayload] = useState('{"ping": true}');
  const session = sessions.find((s) => s.id === activeId) || sessions[0];
  const [frameId, setFrameId] = useState(session?.frames[0]?.id || '');
  const frame = session?.frames.find((f) => f.id === frameId) || session?.frames[session.frames.length - 1];

  return (
    <div className="debug-layout" data-screen-label="Debug">
      <aside className="debug-sessions">
        <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', padding: '2px 2px 6px' }}>
          <strong style={{ fontSize: 13.5 }}>Socket 调试会话</strong>
          <span className="pill pill-accent mono">{sessions.length}</span>
        </div>
        {sessions.map((s) => (
          <button
            key={s.id}
            type="button"
            className={`debug-session-card ${s.id === session.id ? 'active' : ''}`}
            onClick={() => { setActiveId(s.id); setFrameId(s.frames[0]?.id || ''); }}
          >
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <span className="pill pill-info mono">{s.proto}</span>
              <span className={`status-dot ${s.state === 'active' ? 'running' : 'stopped'}`}></span>
            </div>
            <div style={{ fontWeight: 600, fontSize: 12.5 }}>{s.title}</div>
            <div className="mono" style={{ fontSize: 11, color: 'var(--muted)' }}>{s.target}</div>
          </button>
        ))}
      </aside>

      <div className="debug-main">
        <div className="page-head" style={{ paddingBottom: 10, borderBottom: '1px solid var(--line)' }}>
          <div className="page-head-left">
            <h1 className="page-title">{session.title}</h1>
            <span className="page-summary mono">{session.target}</span>
          </div>
          <div className="seg-control">
            <button type="button" className={`seg-btn ${viewMode === 'utf8' ? 'active' : ''}`} onClick={() => setViewMode('utf8')}>UTF-8</button>
            <button type="button" className={`seg-btn ${viewMode === 'hex' ? 'active' : ''}`} onClick={() => setViewMode('hex')}>HEX</button>
          </div>
        </div>

        <div style={{ flex: 1, minHeight: 0, display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 1fr)', overflow: 'hidden' }}>
          <div style={{ borderRight: '1px solid var(--line)', overflowY: 'auto', padding: 12, display: 'flex', flexDirection: 'column', gap: 6 }}>
            <div style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--muted)' }}>报文记录 ({session.frames.length})</div>
            {session.frames.map((f) => (
              <button key={f.id} type="button" className={`table-row ${frame?.id === f.id ? 'selected' : ''}`} style={{ minHeight: 40, width: '100%', textAlign: 'left' }} onClick={() => setFrameId(f.id)}>
                <span className={`pill mono ${f.dir === 'TX' ? 'pill-accent' : 'pill-ok'}`}>{f.dir}</span>
                <div className="cell-grow">
                  <div className="mono" style={{ fontSize: 12 }}>{f.summary}</div>
                  <div className="mono" style={{ fontSize: 10.5, color: 'var(--muted)' }}>{f.ts} · {f.size}</div>
                </div>
              </button>
            ))}
          </div>

          <div style={{ padding: 14, display: 'flex', flexDirection: 'column', gap: 10, overflowY: 'auto' }}>
            <div style={{ fontSize: 11.5, fontWeight: 600, color: 'var(--muted)' }}>帧负载检查器 ({viewMode.toUpperCase()})</div>
            <div className="log-box" style={{ minHeight: 200 }}>
              <pre style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{frame ? (viewMode === 'utf8' ? frame.body : frame.hex) : '选择一条报文查看内容'}</pre>
            </div>
          </div>
        </div>

        <form
          style={{ padding: 10, borderTop: '1px solid var(--line)', display: 'flex', gap: 8, background: 'var(--card-sub-bg)' }}
          onSubmit={(e) => { e.preventDefault(); if (!payload.trim()) return; onSendFrame(session.id, payload.trim()); setPayload(''); }}
        >
          <input className="form-input mono" style={{ flex: 1 }} value={payload} onChange={(e) => setPayload(e.target.value)} placeholder={`向 ${session.target} 发送 ${session.proto} 载荷…`} />
          <button type="submit" className="btn btn-primary"><Icon name="send" size={13} />发送</button>
        </form>
      </div>
    </div>
  );
}

function UsbPage({ usbDevices, onToggleUsb }) {
  return (
    <div className="page-column" data-screen-label="USB">
      <div className="page-head">
        <div className="page-head-left">
          <h1 className="page-title">USB 设备</h1>
          <span className="page-summary">通过 USB/IP 直通挂载至 Linux VM 与容器</span>
        </div>
      </div>
      <div className="table-scroll">
        <div className="table-head">
          <span className="cell-grow">设备名称 / 厂商</span>
          <span style={{ width: 90 }}>Bus ID</span>
          <span style={{ width: 120 }}>VM 节点</span>
          <span style={{ width: 130, textAlign: 'right' }}>挂载控制</span>
        </div>
        {usbDevices.map((u) => (
          <div key={u.id} className="table-row">
            <div className="cell-grow">
              <div className="cell-name">{u.name}</div>
              <div className="cell-sub">{u.vendor}</div>
            </div>
            <span className="mono" style={{ width: 90, fontSize: 12, color: 'var(--muted)' }}>{u.busId}</span>
            <span className="mono" style={{ width: 120, fontSize: 12, color: u.attached ? 'var(--ok)' : 'var(--muted)' }}>{u.node}</span>
            <div style={{ width: 130, display: 'flex', justifyContent: 'flex-end' }}>
              <button type="button" className={`btn btn-sm ${u.attached ? 'btn-plain' : 'btn-primary'}`} onClick={() => onToggleUsb(u.id)}>
                {u.attached ? '从 Fabo 卸载' : '挂载到 Fabo'}
              </button>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

function TerminalPage() {
  const [split, setSplit] = useState(true);
  return (
    <div className="page-column" data-screen-label="Terminal">
      <div className="page-head">
        <div className="page-head-left">
          <h1 className="page-title">终端</h1>
          <span className="page-summary mono">Ghostty 原生多会话 PTY · 支持左右分屏</span>
        </div>
        <button type="button" className={`btn ${split ? 'btn-primary' : 'btn-plain'}`} onClick={() => setSplit((s) => !s)}>
          <Icon name="split" size={14} />{split ? '取消分屏' : '左右分屏'}
        </button>
      </div>
      <div style={{ flex: 1, minHeight: 0, padding: '0 var(--page-pad-x) 18px', display: 'flex' }}>
        <div className={`drawer-split ${split ? 'split-2' : ''}`} style={{ flex: 1, borderRadius: 'var(--radius-card)', overflow: 'hidden', border: '1px solid var(--line)' }}>
          <InteractiveTerminal prompt="mike@macbook ~/Fabo %" initialLines={['Fabo Host PTY #1 (zsh · DOCKER_HOST=unix://~/.fabo/run/docker.sock)', '输入 fabo ps / uname -a / help 试试']} />
          {split && <InteractiveTerminal prompt="root@shop-api:/workspace #" initialLines={['Attached to container shop-api (172.18.0.12)', 'go version go1.24.0 linux/arm64']} />}
        </div>
      </div>
    </div>
  );
}

/* ==========================================================================
   9. SETTINGS PAGE (Complete 10 Sections matching desktop/settings.go)
   ========================================================================== */
function SettingsPage({
  initialTab = 'appearance',
  settings,
  onUpdateSettings,
  theme,
  onChangeTheme,
  accent,
  onChangeAccent,
  termBg,
  onChangeTermBg,
  density,
  onChangeDensity,
  engineState,
  onToggleEngine,
  k8s,
  onUpdateK8s,
  onNotify,
}) {
  const [tab, setTab] = useState(initialTab);
  const [regHost, setRegHost] = useState('');
  const [regUser, setRegUser] = useState('');
  const [regPass, setRegPass] = useState('');

  const tabs = [
    ['appearance', 'palette', '外观'],
    ['resources', 'cpu', '资源'],
    ['network', 'globe', '网络'],
    ['builds', 'hammer', '构建'],
    ['domains', 'link', '域名'],
    ['registries', 'layers', '镜像仓库'],
    ['kubernetes', 'helm', 'Kubernetes'],
    ['import', 'import', '导入'],
    ['diagnostics', 'file', '诊断'],
    ['about', 'info', '关于'],
  ];

  return (
    <div className="page-column" data-screen-label="Settings">
      <div className="page-head">
        <div className="page-head-left">
          <h1 className="page-title">设置</h1>
          <span className="page-summary">完整覆盖现有 10 项引擎与外观配置</span>
        </div>
      </div>
      <div className="settings-layout">
        <nav className="settings-nav">
          {tabs.map(([id, icon, label]) => (
            <button key={id} type="button" className={`nav-item ${tab === id ? 'active' : ''}`} onClick={() => setTab(id)}>
              <span className="nav-icon"><Icon name={icon} size={15} /></span>
              <span className="nav-label">{label}</span>
            </button>
          ))}
        </nav>

        <div className="settings-content">
          {tab === 'appearance' && (
            <>
              <div className="setting-group">
                <div className="setting-row">
                  <div>
                    <div className="setting-label">语言</div>
                    <div className="setting-desc">支持 15 种语言与跟随 macOS 系统语言</div>
                  </div>
                  <select className="form-input" value={settings.lang} onChange={(e) => onUpdateSettings({ lang: e.target.value })}>
                    {LANGUAGES_LIST.map((l) => <option key={l} value={l}>{l}</option>)}
                  </select>
                </div>

                <div className="setting-row" style={{ flexDirection: 'column', alignItems: 'stretch', gap: 12 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <div>
                      <div className="setting-label">主题</div>
                      <div className="setting-desc">跟随系统，或始终使用深色 / 浅色外观</div>
                    </div>
                    <div className="seg-control">
                      <button type="button" className={`seg-btn ${theme === 'dark' ? 'active' : ''}`} onClick={() => onChangeTheme('dark')}>深色</button>
                      <button type="button" className={`seg-btn ${theme === 'light' ? 'active' : ''}`} onClick={() => onChangeTheme('light')}>浅色</button>
                    </div>
                  </div>
                  <div style={{ display: 'flex', gap: 12 }}>
                    {[['dark', '深色', '#0c0e13', '#171b23'], ['light', '浅色', '#eff1f5', '#ffffff']].map(([id, label, bg, card]) => (
                      <button key={id} type="button" className={`theme-preview-card ${theme === id ? 'active' : ''}`} onClick={() => onChangeTheme(id)}>
                        <div style={{ height: 58, borderRadius: 5, background: bg, padding: 6, display: 'flex', gap: 6, border: '1px solid var(--line)' }}>
                          <div style={{ width: 32, background: card, borderRadius: 3 }}></div>
                          <div style={{ flex: 1, background: card, borderRadius: 3, padding: 6, display: 'flex', flexDirection: 'column', gap: 5 }}>
                            <div style={{ width: 42, height: 5, borderRadius: 2, background: 'var(--accent)' }}></div>
                            <div style={{ width: '80%', height: 4, borderRadius: 2, background: 'var(--muted)', opacity: 0.4 }}></div>
                          </div>
                        </div>
                        <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 12 }}>
                          <strong>{label}</strong>
                          {theme === id && <span style={{ color: 'var(--accent)', fontSize: 11 }}>使用中</span>}
                        </div>
                      </button>
                    ))}
                  </div>
                </div>

                <div className="setting-row">
                  <div>
                    <div className="setting-label">强调色</div>
                    <div className="setting-desc">选中项、焦点环和主要按钮（5 种预设实时生效）</div>
                  </div>
                  <div style={{ display: 'flex', gap: 6 }}>
                    {FABO_ACCENTS.map((a) => (
                      <button key={a.id} type="button" title={a.label} className={`swatch-btn ${accent === a.id ? 'active' : ''}`} onClick={() => onChangeAccent(a.id)}>
                        <span className="swatch-inner" style={{ background: theme === 'dark' ? a.dark : a.light }}></span>
                      </button>
                    ))}
                  </div>
                </div>

                <div className="setting-row">
                  <div>
                    <div className="setting-label">终端背景</div>
                    <div className="setting-desc">容器、Linux 机器与宿主的终端背景色</div>
                  </div>
                  <div style={{ display: 'flex', gap: 6 }}>
                    {TERM_BACKGROUNDS.map((b) => (
                      <button key={b.id} type="button" title={b.label} className={`swatch-btn ${termBg === b.id ? 'active' : ''}`} onClick={() => onChangeTermBg(b.id)}>
                        <span className="swatch-inner" style={{ background: b.color === 'split' ? 'linear-gradient(90deg,#ffffff 50%,#090b0f 50%)' : b.color }}></span>
                      </button>
                    ))}
                  </div>
                </div>

                <div className="setting-row">
                  <div>
                    <div className="setting-label">文字大小与日志字号</div>
                    <div className="setting-desc">调整全局缩放比例与容器日志/终端字号</div>
                  </div>
                  <div style={{ display: 'flex', gap: 8 }}>
                    <div className="seg-control">
                      {['90%', '100%', '110%', '125%'].map((sc) => (
                        <button key={sc} type="button" className={`seg-btn ${settings.textScale === sc ? 'active' : ''}`} onClick={() => onUpdateSettings({ textScale: sc })}>{sc}</button>
                      ))}
                    </div>
                    <div className="seg-control">
                      {['小', '中', '大'].map((sz) => (
                        <button key={sz} type="button" className={`seg-btn ${settings.logSize === sz ? 'active' : ''}`} onClick={() => onUpdateSettings({ logSize: sz })}>{sz}</button>
                      ))}
                    </div>
                  </div>
                </div>

                <div className="setting-row">
                  <div>
                    <div className="setting-label">列表密度</div>
                    <div className="setting-desc">表格每一行的高度</div>
                  </div>
                  <div className="seg-control">
                    <button type="button" className={`seg-btn ${density === 'compact' ? 'active' : ''}`} onClick={() => onChangeDensity('compact')}>紧凑</button>
                    <button type="button" className={`seg-btn ${density === 'cozy' ? 'active' : ''}`} onClick={() => onChangeDensity('cozy')}>舒适</button>
                  </div>
                </div>
              </div>

              {/* Live Preview Card matching desktop/settings.go */}
              <div className="panel-card" style={{ padding: 13 }}>
                <div style={{ fontSize: 11, fontWeight: 600, color: 'var(--muted)' }}>预览</div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                  <span className="status-dot running"></span>
                  <strong>shop-api-1</strong>
                  <span className="mono" style={{ color: 'var(--muted)', fontSize: 12 }}>shop/api:dev</span>
                  <button type="button" className="btn btn-primary btn-sm">主要按钮</button>
                </div>
                <div className="mono" style={{ fontSize: 'var(--log-font-size)' }}>GET /api/products 200 12ms</div>
              </div>
            </>
          )}

          {tab === 'resources' && (
            <div className="setting-group">
              <div className="setting-row">
                <div>
                  <div className="setting-label">Linux 虚拟机状态 · {engineState === 'running' ? '运行中' : '已关闭'}</div>
                  <div className="setting-desc">无任务时自动空闲休眠，用到时按需唤醒</div>
                </div>
                <button type="button" className={`btn ${engineState === 'running' ? 'btn-plain' : 'btn-primary'}`} onClick={onToggleEngine}>
                  <Icon name={engineState === 'running' ? 'power' : 'play'} size={13} />
                  {engineState === 'running' ? '关闭引擎' : '启动引擎'}
                </button>
              </div>
              <div className="setting-row">
                <div style={{ flex: 1 }}>
                  <div className="setting-label">CPU 核心数 · <span className="mono">{settings.cpus} 核</span></div>
                  <div className="setting-desc">分配给 Linux 虚拟机的最大逻辑核心</div>
                </div>
                <input type="range" min="2" max={settings.maxCpus} value={settings.cpus} onChange={(e) => onUpdateSettings({ cpus: Number(e.target.value) })} />
              </div>
              <div className="setting-row">
                <div style={{ flex: 1 }}>
                  <div className="setting-label">内存上限 · <span className="mono">{settings.memoryGB} GB</span></div>
                  <div className="setting-desc">启用动态气球内存（PSI 压力触发按需扩展）</div>
                </div>
                <input type="range" min="2" max={settings.maxMemoryGB} value={settings.memoryGB} onChange={(e) => onUpdateSettings({ memoryGB: Number(e.target.value) })} />
              </div>
              <div className="setting-row">
                <div style={{ flex: 1 }}>
                  <div className="setting-label">磁盘上限 (data.img) · <span className="mono">{settings.diskGB} GB</span></div>
                  <div className="setting-desc">稀疏盘仅按写入占用空间；仅支持调大，下次启动在线扩 ext4</div>
                </div>
                <input type="range" min={settings.minDiskGB} max="512" step="32" value={settings.diskGB} onChange={(e) => onUpdateSettings({ diskGB: Number(e.target.value) })} />
              </div>
              <div className="setting-row" style={{ justifyContent: 'flex-end', gap: 8 }}>
                <button type="button" className="btn btn-plain" onClick={() => onNotify('正在重启虚拟机以应用新资源限制…')}>重启虚拟机以生效</button>
                <button type="button" className="btn btn-primary" onClick={() => onNotify('已保存虚拟机资源配置')}>保存</button>
              </div>
            </div>
          )}

          {tab === 'network' && (
            <div className="setting-group">
              <div className="setting-row">
                <div>
                  <div className="setting-label">传给容器（每次启动动态注入）</div>
                  <div className="setting-desc">不写入容器配置，NO_PROXY 自动追加私有网段、.local 及同网成员名</div>
                </div>
                <button type="button" className={`toggle ${settings.proxyInject ? 'on' : ''}`} onClick={() => onUpdateSettings({ proxyInject: !settings.proxyInject })}></button>
              </div>
              <div className="setting-row">
                <div>
                  <div className="setting-label">HTTP / HTTPS 代理地址</div>
                  <div className="setting-desc">托管 BuildKit 构建器将始终跟随该代理</div>
                </div>
                <input className="form-input mono" style={{ width: 220 }} value={settings.proxyURL} onChange={(e) => onUpdateSettings({ proxyURL: e.target.value })} />
              </div>
              <div className="setting-row">
                <div>
                  <div className="setting-label">虚拟机网络模式</div>
                  <div className="setting-desc">切换网络模式需重启虚拟机生效</div>
                </div>
                <select className="form-input" value={settings.vmNetMode} onChange={(e) => onUpdateSettings({ vmNetMode: e.target.value })}>
                  <option value="NAT (共享网络)">NAT (共享网络)</option>
                  <option value="Host-Only">Host-Only</option>
                </select>
              </div>
            </div>
          )}

          {tab === 'builds' && (
            <div className="setting-group">
              <div className="setting-row">
                <div>
                  <div className="setting-label">Rosetta 2 加速 linux/amd64 构建</div>
                  <div className="setting-desc">替代 BuildKit 内置 QEMU，并合并多平台本地基础镜像索引</div>
                </div>
                <button type="button" className={`toggle ${settings.rosettaBuild ? 'on' : ''}`} onClick={() => onUpdateSettings({ rosettaBuild: !settings.rosettaBuild })}></button>
              </div>
              <div className="setting-row">
                <div>
                  <div className="setting-label">缓存上限与保留天数</div>
                  <div className="setting-desc">GC 保底保留数据盘至少 10% 可用空间</div>
                </div>
                <div style={{ display: 'flex', gap: 8 }}>
                  <input className="form-input mono" style={{ width: 76 }} value={`${settings.buildCacheGB} GB`} readOnly />
                  <input className="form-input mono" style={{ width: 76 }} value={`${settings.buildKeepDays} 天`} readOnly />
                  <button type="button" className="btn btn-plain" onClick={() => onNotify('已清理 BuildKit 构建缓存 (释放 4.6 GB)')}>清理构建缓存</button>
                </div>
              </div>
            </div>
          )}

          {tab === 'domains' && (
            <div className="setting-group">
              <div className="setting-row">
                <div>
                  <div className="setting-label">启用 *.{settings.domainSuffix} 本地路由</div>
                  <div className="setting-desc">容器发布端口后自动分配零配置本地域名</div>
                </div>
                <button type="button" className={`toggle ${settings.domainsEnabled ? 'on' : ''}`} onClick={() => onUpdateSettings({ domainsEnabled: !settings.domainsEnabled })}></button>
              </div>
              <div className="setting-row">
                <div>
                  <div className="setting-label">HTTPS 根证书信任</div>
                  <div className="setting-desc">已写入 macOS 钥匙串，支持 https://*.fabo.local</div>
                </div>
                <span className="pill pill-ok">已信任</span>
              </div>
              <div className="setting-row">
                <div>
                  <div className="setting-label">HTTP / HTTPS 路由监听端口</div>
                  <div className="setting-desc">若与本机其他服务冲突可修改监听端口</div>
                </div>
                <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
                  <input className="form-input mono" style={{ width: 64 }} value={settings.httpPort} onChange={(e) => onUpdateSettings({ httpPort: e.target.value })} />
                  <input className="form-input mono" style={{ width: 64 }} value={settings.httpsPort} onChange={(e) => onUpdateSettings({ httpsPort: e.target.value })} />
                  <button type="button" className="btn btn-primary btn-sm" onClick={() => onNotify(`路由端口已更新为 HTTP:${settings.httpPort} / HTTPS:${settings.httpsPort}`)}>更改端口</button>
                </div>
              </div>
            </div>
          )}

          {tab === 'registries' && (
            <>
              <div className="setting-group">
                {settings.registries.map((r) => (
                  <div key={r.host} className="setting-row">
                    <div>
                      <div className="setting-label mono">{r.host}</div>
                      <div className="setting-desc">用户：{r.user}</div>
                    </div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <span className="pill pill-ok">{r.status}</span>
                      <button
                        type="button"
                        className="btn btn-plain btn-sm"
                        onClick={() => onUpdateSettings({ registries: settings.registries.filter((x) => x.host !== r.host) })}
                      >
                        退出登录
                      </button>
                    </div>
                  </div>
                ))}
              </div>
              <div className="panel-card">
                <div className="panel-card-head">
                  <span className="panel-card-title">登录新镜像仓库</span>
                  <button type="button" className="btn btn-ghost btn-sm" onClick={() => onNotify('已刷新本地钥匙串凭据')}>刷新登录信息</button>
                </div>
                <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr 1fr auto', gap: 8 }}>
                  <input className="form-input mono" placeholder="仓库地址 (如 ghcr.io)" value={regHost} onChange={(e) => setRegHost(e.target.value)} />
                  <input className="form-input" placeholder="用户名" value={regUser} onChange={(e) => setRegUser(e.target.value)} />
                  <input className="form-input" type="password" placeholder="密码 / Token" value={regPass} onChange={(e) => setRegPass(e.target.value)} />
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={!regHost.trim() || !regUser.trim()}
                    onClick={() => {
                      onUpdateSettings({ registries: [...settings.registries, { host: regHost.trim(), user: regUser.trim(), status: '已登录' }] });
                      setRegHost(''); setRegUser(''); setRegPass('');
                      onNotify('镜像仓库登录成功并已存入钥匙串');
                    }}
                  >
                    登录
                  </button>
                </div>
              </div>
            </>
          )}

          {tab === 'kubernetes' && (
            <div className="setting-group">
              <div className="setting-row">
                <div>
                  <div className="setting-label">单节点 k3s 集群</div>
                  <div className="setting-desc">{k8s.version} · 自动同步 ~/.kube/config</div>
                </div>
                <button type="button" className={`toggle ${k8s.running ? 'on' : ''}`} onClick={() => onUpdateK8s({ running: !k8s.running })}></button>
              </div>
              <div className="setting-row">
                <div>
                  <div className="setting-label">允许局域网访问 (LAN)</div>
                  <div className="setting-desc">开启后 API Server 将绑定 0.0.0.0 并签发局域网 SAN 证书</div>
                </div>
                <button type="button" className={`toggle ${k8s.lan ? 'on' : ''}`} onClick={() => onUpdateK8s({ lan: !k8s.lan })}></button>
              </div>
              <div className="setting-row">
                <div>
                  <div className="setting-label">API 端口与 TLS SAN</div>
                  <div className="setting-desc">修改网络配置重建集群时保留现有 ConfigMap 与持久化卷</div>
                </div>
                <div style={{ display: 'flex', gap: 8 }}>
                  <input className="form-input mono" style={{ width: 72 }} value={k8s.apiPort} onChange={(e) => onUpdateK8s({ apiPort: e.target.value })} />
                  <input className="form-input mono" style={{ width: 170 }} value={k8s.sans} onChange={(e) => onUpdateK8s({ sans: e.target.value })} />
                </div>
              </div>
            </div>
          )}

          {tab === 'import' && (
            <div className="setting-group">
              {settings.importSources.map((src) => (
                <div key={src.id} className="setting-row">
                  <div>
                    <div className="setting-label">从 {src.name} 导入</div>
                    <div className="setting-desc">检测到 {src.images} 个镜像、{src.volumes} 个卷、{src.containers} 个已停止容器（保留源数据）</div>
                  </div>
                  <button type="button" className="btn btn-primary btn-sm" onClick={() => onNotify(`已开始从 ${src.name} 导入镜像、卷与容器…`)}>
                    查看并导入
                  </button>
                </div>
              ))}
            </div>
          )}

          {tab === 'diagnostics' && (
            <div className="setting-group">
              <div className="setting-row">
                <div>
                  <div className="setting-label">引擎与桌面日志</div>
                  <div className="setting-desc">打开本机 ~/.fabo/logs 日志目录排查问题</div>
                </div>
                <button type="button" className="btn btn-plain" onClick={() => onNotify('已在 Finder 打开 ~/.fabo/logs')}>
                  <Icon name="folder" size={13} />打开日志文件夹
                </button>
              </div>
              <div className="setting-row">
                <div>
                  <div className="setting-label">生成脱敏诊断报告</div>
                  <div className="setting-desc">自动移除密码、Token 与敏感环境变量，便于提交 Issue</div>
                </div>
                <button type="button" className="btn btn-primary" onClick={() => onNotify('已生成脱敏诊断报告 fabo-diag-20261128.zip')}>
                  <Icon name="file" size={13} />生成报告
                </button>
              </div>
            </div>
          )}

          {tab === 'about' && (
            <div className="panel-card" style={{ alignItems: 'center', textAlign: 'center', padding: 28 }}>
              <img src="assets/fabo-mark.png" alt="Fabo" style={{ width: 64, height: 64, objectFit: 'contain' }} />
              <h2 style={{ margin: '6px 0 2px', fontSize: 18 }}>Fabo Desktop</h2>
              <div className="mono" style={{ fontSize: 12, color: 'var(--muted)' }}>
                Version 0.6.0 · Pure Go Engine & Guest Agent · MyGo Native UI
              </div>
              <div style={{ fontSize: 12.5, color: 'var(--sub)', maxWidth: 440 }}>
                极速、轻量的本地容器、Compose、Linux 机器与 Kubernetes 桌面工作台。
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

Object.assign(window, {
  BuildsPage,
  VolumesPage,
  NetworksPage,
  MachinesPage,
  KubernetesPage,
  SharePage,
  DebugPage,
  UsbPage,
  TerminalPage,
  SettingsPage,
});
