const { useState, useEffect } = React;

function App() {
  // Locked to Direction A (Precision Bench) with full native appearance customization
  const [theme, setTheme] = useState('dark');
  const [accent, setAccent] = useState('blue');
  const [termBg, setTermBg] = useState('black');
  const [density, setDensity] = useState('compact');
  const [sidebarFolded, setSidebarFolded] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);

  // Navigation & selections
  const [page, setPage] = useState('overview');
  const [settingsInitTab, setSettingsInitTab] = useState('appearance');
  const [selectedContainer, setSelectedContainer] = useState('7c21e09b1a04');
  const [selectedImage, setSelectedImage] = useState('sha256:7324c0dd53605d9f23bd3f61a62a494c765b923e07aaf6ed20d753052d41a810');
  const [dockMax, setDockMax] = useState(false);

  // Bottom collapsible terminal drawer
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerSplit, setDrawerSplit] = useState(false);
  const [drawerTabs, setDrawerTabs] = useState([
    {
      id: 't-host',
      title: 'zsh · Host',
      icon: 'terminal',
      prompt: 'mike@fabo ~ %',
      lines: ['Fabo Host Terminal (Ghostty · context=fabo)', '提示：输入 fabo ps / uname -a / fabo share 3000 / help'],
    },
  ]);
  const [activeDrawerTab, setActiveDrawerTab] = useState('t-host');

  // Domain state
  const [engineState, setEngineState] = useState('running');
  const [containers, setContainers] = useState(INITIAL_CONTAINERS);
  const [images, setImages] = useState(INITIAL_IMAGES);
  const [volumes, setVolumes] = useState(INITIAL_VOLUMES);
  const [networks, setNetworks] = useState(INITIAL_NETWORKS);
  const [builds, setBuilds] = useState(INITIAL_BUILDS);
  const [machines, setMachines] = useState(INITIAL_MACHINES);
  const [k8s, setK8s] = useState(INITIAL_K8S);
  const [shares, setShares] = useState(INITIAL_SHARES);
  const [debugSessions, setDebugSessions] = useState(INITIAL_DEBUG_SESSIONS);
  const [usbDevices, setUsbDevices] = useState(INITIAL_USB);
  const [events, setEvents] = useState(INITIAL_EVENTS);
  const [settings, setSettings] = useState(INITIAL_SETTINGS);

  // Modals & Toasts
  const [modal, setModal] = useState(null);
  const [modalInput, setModalInput] = useState('');
  const [modalName, setModalName] = useState('');
  const [modalPort, setModalPort] = useState('');
  const [modalExtra, setModalExtra] = useState('Ubuntu 24.04 LTS');
  const [modalFlag, setModalFlag] = useState(true);
  const [toasts, setToasts] = useState([]);

  useEffect(() => {
    const root = document.documentElement;
    root.setAttribute('data-theme', theme);
    root.setAttribute('data-accent', accent);
    root.setAttribute('data-term-bg', termBg);
    root.setAttribute('data-density', density);
    const logPx = settings.logSize === '大' ? '14px' : settings.logSize === '中' ? '12.5px' : '11.5px';
    root.style.setProperty('--log-font-size', logPx);
  }, [theme, accent, termBg, density, settings.logSize]);

  useEffect(() => {
    const onKey = (e) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setPaletteOpen((v) => !v);
      } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'b') {
        e.preventDefault();
        setSidebarFolded((v) => !v);
      } else if (e.ctrlKey && e.key === '`') {
        e.preventDefault();
        setDrawerOpen((v) => !v);
      } else if (e.key === 'Escape') {
        setPaletteOpen(false);
        setModal(null);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  const notify = (msg) => {
    const id = Date.now() + Math.random();
    setToasts((prev) => [...prev.slice(-2), { id, msg }]);
    setTimeout(() => setToasts((prev) => prev.filter((t) => t.id !== id)), 2800);
  };

  const pushEvent = (name, action, kind = 'running') => {
    setEvents((prev) => [{ id: `ev-${Date.now()}`, name, action, kind, time: '刚刚' }, ...prev.slice(0, 7)]);
  };

  const toggleEngine = () => {
    const next = engineState === 'running' ? 'stopped' : 'running';
    setEngineState('busy');
    setTimeout(() => {
      setEngineState(next);
      notify(next === 'running' ? 'Linux 虚拟机已启动 (1.1s)' : 'Linux 虚拟机已安全停止');
    }, 500);
  };

  const handleContainerAction = (id, action) => {
    const target = containers.find((c) => c.id === id);
    if (!target) return;
    if (action === 'delete') {
      setContainers((prev) => prev.filter((c) => c.id !== id));
      if (selectedContainer === id) setSelectedContainer('');
      pushEvent(target.name, '已删除', 'stopped');
      notify(`已删除容器 ${target.name}`);
      return;
    }
    setContainers((prev) =>
      prev.map((c) => {
        if (c.id !== id) return c;
        if (action === 'stop') return { ...c, state: 'stopped', statusText: '已停止 · 刚刚', cpu: 0, memMB: 0 };
        if (action === 'start') return { ...c, state: 'running', statusText: '运行中 · 刚刚', cpu: 2.1, memMB: 118 };
        if (action === 'restart') return { ...c, state: 'running', statusText: '已重启 · 刚刚', cpu: 3.4, memMB: c.memMB || 124 };
        return c;
      })
    );
    const label = action === 'stop' ? '已停止' : action === 'start' ? '已启动' : '已重启';
    pushEvent(target.name, label, action === 'stop' ? 'stopped' : 'running');
    notify(`${target.name} ${label}`);
  };

  const handleStackAction = (stackName, action) => {
    if (action === 'delete') {
      setContainers((prev) => prev.filter((c) => c.project !== stackName));
      setSelectedContainer('');
      notify(`已删除 Compose 项目 ${stackName} 的全部容器`);
      return;
    }
    setContainers((prev) =>
      prev.map((c) => {
        if (c.project !== stackName) return c;
        if (action === 'stop') return { ...c, state: 'stopped', statusText: '已停止 · 刚刚', cpu: 0, memMB: 0 };
        return { ...c, state: 'running', statusText: '运行中 · 刚刚', cpu: c.cpu || 2.8, memMB: c.memMB || 160 };
      })
    );
    const label = action === 'stop' ? '已全部停止' : action === 'restart' ? '已全部重启' : '已全部启动';
    pushEvent(stackName, `Compose ${label}`, action === 'stop' ? 'stopped' : 'running');
    notify(`Compose 项目 ${stackName} ${label}`);
  };

  const handleSaveContainerConfig = (id, env, ports, domain) => {
    setContainers((prev) => prev.map((c) => (c.id === id ? { ...c, env, ports, domain: domain !== undefined ? domain : c.domain } : c)));
    notify('容器设置已保存（容器 ID 与卷数据已保留）');
  };

  const openContainerInDrawer = (c) => {
    const tabId = `t-${c.id}`;
    setDrawerTabs((prev) => {
      if (prev.some((t) => t.id === tabId)) return prev;
      return [...prev, { id: tabId, title: `exec · ${c.name}`, icon: 'box', prompt: `root@${c.name}:/#`, lines: [`Attached interactive TTY to ${c.name} (${c.ip})`] }];
    });
    setActiveDrawerTab(tabId);
    setDrawerOpen(true);
  };

  const openDebugForPort = (c, pm) => {
    const id = `dbg-${Date.now()}`;
    const newSess = {
      id,
      proto: (pm.proto || 'tcp').toUpperCase(),
      title: `${c.name} · :${pm.container}`,
      target: `${c.ip}:${pm.container}`,
      state: 'active',
      frames: [{ id: `f-${Date.now()}`, dir: 'RX', ts: '刚刚', size: '32 B', summary: `已连接到 ${c.name}:${pm.container}`, body: `Target: ${c.ip}:${pm.container}/${pm.proto}`, hex: '43 4F 4E 4E 45 43 54 45 44' }],
    };
    setDebugSessions((prev) => [newSess, ...prev]);
    setPage('debug');
    notify(`已打开 ${c.name} 端口 ${pm.container}/${pm.proto} 的调试会话`);
  };

  const handleCreateShareFromContainer = (c) => {
    const slug = `${c.name.replace(/[^a-z0-9]/gi, '').slice(0, 10)}-${Math.floor(10 + Math.random() * 89)}`;
    const port = c.ports[0]?.container || '8080';
    const newShare = {
      id: `sh-${Date.now()}`, url: `https://${slug}.fabo.sh`, target: `${c.name} :${port}`,
      kind: '容器直连', state: 'live', requests: 1, traffic: '4 KB', latency: '22ms', since: '刚刚', recentReqs: [],
    };
    setShares((prev) => [newShare, ...prev]);
    notify(`公网共享已上线：${newShare.url}`);
  };

  const openRunModal = (defaultImage = '') => {
    setModal({ kind: 'run' });
    setModalInput(defaultImage || 'nginx:1.27-alpine');
    setModalName(defaultImage ? defaultImage.split('/').pop().split(':')[0] + '-1' : 'web-demo');
    setModalPort('8081:80');
  };

  const handleRunSubmit = () => {
    const img = modalInput.trim() || 'alpine:3.20';
    const name = modalName.trim() || `container-${Math.floor(10 + Math.random() * 89)}`;
    const [hPort, cPort] = (modalPort || '').split(':');
    const newC = {
      id: Math.random().toString(16).slice(2, 14),
      name, project: '', service: '', image: img, cmd: '/bin/sh',
      state: 'running', statusText: '运行中 · 刚刚',
      domain: hPort ? `${name}.fabo.local` : '',
      ports: hPort && cPort ? [{ host: hPort, container: cPort, proto: 'tcp' }] : [],
      cpu: 0.6, cpuHist: [0.4, 0.7, 0.5, 0.8, 0.6], memMB: 28, created: '刚刚',
      ip: `172.17.0.${containers.length + 5}`, network: 'bridge',
      tile: name.slice(0, 2).toUpperCase(), tileColor: '#4f7cff',
      env: [], mounts: [],
      logs: [{ ts: '刚刚', lvl: 'OK', msg: `Container ${name} started from ${img}` }],
      files: {},
    };
    setContainers((prev) => [newC, ...prev]);
    setSelectedContainer(newC.id);
    setPage('containers');
    pushEvent(name, '已启动', 'running');
    notify(`容器 ${name} 已创建并运行`);
    setModal(null);
  };

  const handleRescanImage = (id) => {
    setImages((prev) => prev.map((im) => (im.id === id ? { ...im, scan: { ...im.scan, status: 'scanning' } } : im)));
    notify('已启动 Grype 镜像漏洞扫描…');
    setTimeout(() => {
      setImages((prev) => prev.map((im) => (im.id === id ? { ...im, scan: { ...im.scan, status: 'done', scannedAt: '刚刚' } } : im)));
      notify('镜像安全扫描完成');
    }, 1000);
  };

  const handlePullSubmit = () => {
    const raw = modalInput.trim() || 'alpine:3.21';
    const [repo, tag = 'latest'] = raw.split(':');
    const newImg = {
      id: `sha256:${Math.random().toString(16).slice(2, 14)}77201a94b8c3f1d0e229a8b41c77e904d221`,
      repo, tag, tags: [`${repo}:${tag}`], platform: 'linux/arm64', sizeMB: 24, containers: 0, created: '刚刚',
      entrypoint: '/bin/sh', workdir: '/', env: ['PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin'],
      scan: { status: 'done', crit: 0, high: 0, med: 0, low: 0, scannedAt: '刚刚' },
      layers: [{ cmd: `PULL ${repo}:${tag}`, sizeMB: 24 }], vulns: [],
    };
    setImages((prev) => [newImg, ...prev]);
    setSelectedImage(newImg.id);
    pushEvent(`${repo}:${tag}`, '拉取完成', 'running');
    notify(`镜像 ${repo}:${tag} 拉取成功`);
    setModal(null);
  };

  const jumpContainerByName = (name) => {
    const found = containers.find((c) => c.name === name);
    if (found) { setSelectedContainer(found.id); setPage('containers'); }
  };

  const runningContainers = containers.filter((c) => c.state === 'running').length;
  const counts = {
    containers: `${runningContainers}/${containers.length}`,
    images: images.length,
    builds: builds.length,
    buildRunning: builds.some((b) => b.status === 'running'),
    volumes: volumes.length,
    networks: networks.length,
    machines: machines.filter((m) => m.state === 'running').length,
    share: shares.length,
    debug: debugSessions.filter((s) => s.state === 'active').length,
  };

  const totalCpu = containers.filter((c) => c.state === 'running').reduce((s, c) => s + c.cpu, 0).toFixed(1);
  const totalMemGB = (containers.filter((c) => c.state === 'running').reduce((s, c) => s + c.memMB, 0) / 1024 + 1.85).toFixed(1);

  return (
    <div className="app-shell">
      <TitleStrip
        sidebarFolded={sidebarFolded}
        onToggleSidebar={() => setSidebarFolded((v) => !v)}
        onOpenPalette={() => setPaletteOpen(true)}
        drawerOpen={drawerOpen}
        onToggleDrawer={() => setDrawerOpen((v) => !v)}
        page={page}
        onNavigate={(p) => { setDockMax(false); setPage(p); }}
        theme={theme}
        onToggleTheme={() => setTheme((t) => (t === 'dark' ? 'light' : 'dark'))}
        engineState={engineState}
        engineCpu={totalCpu}
        engineMemUsed={totalMemGB}
        engineMemTotal={settings.memoryGB}
      />

      <div className="workspace-row">
        <GroupedSidebar
          folded={sidebarFolded}
          page={page}
          onNavigate={(p) => { setDockMax(false); setPage(p); }}
          counts={counts}
          k8sRunning={k8s.running}
          engineState={engineState}
          onToggleEngine={toggleEngine}
          engineCpu={totalCpu}
          engineMemUsed={totalMemGB}
          engineMemTotal={settings.memoryGB}
        />

        <main className="stage-wrapper">
          <div className="stage-main-row">
            {page === 'overview' && (
              <OverviewPage
                containers={containers}
                images={images}
                volumes={volumes}
                networks={networks}
                builds={builds}
                events={events}
                engineState={engineState}
                onNavigate={setPage}
                onSelectContainer={(id) => { setSelectedContainer(id); setPage('containers'); }}
                onStackAction={handleStackAction}
                onOpenCleanup={() => setModal({ kind: 'cleanup' })}
              />
            )}

            {page === 'containers' && (
              <ContainersPage
                containers={containers}
                shares={shares}
                selectedId={selectedContainer}
                onSelect={setSelectedContainer}
                dockMax={dockMax}
                onToggleDockMax={() => setDockMax((v) => !v)}
                onContainerAction={handleContainerAction}
                onStackAction={handleStackAction}
                onBulkAction={(ids, act) => ids.forEach((id) => handleContainerAction(id, act))}
                onSaveContainerConfig={handleSaveContainerConfig}
                onOpenInDrawer={openContainerInDrawer}
                onDebugPort={openDebugForPort}
                onCreateShare={handleCreateShareFromContainer}
                onOpenRun={openRunModal}
                onPruneStopped={() => {
                  setContainers((prev) => prev.filter((c) => c.state === 'running'));
                  notify('已清理全部已停止和异常容器');
                }}
                onNotify={notify}
              />
            )}

            {page === 'images' && (
              <ImagesPage
                images={images}
                selectedId={selectedImage}
                onSelect={setSelectedImage}
                dockMax={dockMax}
                onToggleDockMax={() => setDockMax((v) => !v)}
                onOpenPull={() => { setModal({ kind: 'pull' }); setModalInput('alpine:3.21'); }}
                onOpenRun={openRunModal}
                onPruneUnused={() => {
                  setImages((prev) => prev.filter((i) => i.containers > 0));
                  notify('已清理全部未使用的镜像');
                }}
                onRescan={handleRescanImage}
                onDeleteImage={(id) => {
                  setImages((prev) => prev.filter((i) => i.id !== id));
                  if (selectedImage === id) setSelectedImage('');
                  notify('已删除镜像');
                }}
                onNotify={notify}
              />
            )}

            {page === 'builds' && (
              <BuildsPage
                builds={builds}
                images={images}
                onPruneFailed={() => { setBuilds((prev) => prev.filter((b) => b.status !== 'error')); notify('已清理失败的构建'); }}
                onRemoveBuild={(id) => { setBuilds((prev) => prev.filter((b) => b.id !== id)); notify('已从构建历史移除该记录'); }}
                onRescan={handleRescanImage}
                onNotify={notify}
              />
            )}

            {page === 'volumes' && (
              <VolumesPage
                volumes={volumes}
                onCreateVolume={() => {
                  const name = `vol_data_${Math.floor(10 + Math.random() * 89)}`;
                  setVolumes((prev) => [{ name, driver: 'local', sizeMB: 0, usedBy: [], mount: `/var/lib/fabo/volumes/${name}/_data`, created: '刚刚' }, ...prev]);
                  notify(`已创建卷 ${name}`);
                }}
                onPruneUnused={() => { setVolumes((prev) => prev.filter((v) => v.usedBy.length > 0)); notify('已清理未使用的卷'); }}
                onDeleteVolume={(name) => { setVolumes((prev) => prev.filter((v) => v.name !== name)); notify(`已删除卷 ${name}`); }}
                onJumpContainer={jumpContainerByName}
                onNotify={notify}
              />
            )}

            {page === 'networks' && (
              <NetworksPage
                networks={networks}
                onCreateNetwork={() => {
                  const n = networks.length + 18;
                  const name = `app_net_${n}`;
                  setNetworks((prev) => [{ id: `net-${Date.now()}`, name, driver: 'bridge', builtin: false, subnet: `172.${n}.0.0/20`, gateway: `172.${n}.0.1`, ipv6: false, created: '刚刚', containers: [] }, ...prev]);
                  notify(`已创建网络 ${name} (172.${n}.0.0/20)`);
                }}
                onDeleteNetwork={(id) => { setNetworks((prev) => prev.filter((n) => n.id !== id)); notify('已删除网络'); }}
                onJumpContainer={jumpContainerByName}
              />
            )}

            {page === 'machines' && (
              <MachinesPage
                machines={machines}
                onOpenNewMachine={() => { setModal({ kind: 'machine' }); setModalInput('debian-dev'); }}
                onToggleMachine={(id) => {
                  setMachines((prev) => prev.map((m) => (m.id === id ? { ...m, state: m.state === 'running' ? 'stopped' : 'running', ip: m.state === 'running' ? '—' : '172.18.0.29', cpu: m.state === 'running' ? '—' : '0.6%', mem: m.state === 'running' ? '—' : '142 MB' } : m)));
                  notify('Linux 机器状态已更新');
                }}
                onDeleteMachine={(id) => { setMachines((prev) => prev.filter((m) => m.id !== id)); notify('已删除 Linux 机器'); }}
              />
            )}

            {page === 'kubernetes' && (
              <KubernetesPage
                k8s={k8s}
                onToggleCluster={() => { setK8s((prev) => ({ ...prev, running: !prev.running })); notify(k8s.running ? 'k3s 集群已停止' : 'k3s 集群已就绪'); }}
                onToggleForward={(svcName) => {
                  setK8s((prev) => ({ ...prev, services: prev.services.map((s) => (s.name === svcName ? { ...s, forwarded: s.forwarded ? null : 8443 } : s)) }));
                  notify(`已切换 ${svcName} 的本地端口转发`);
                }}
                onDeletePod={(name) => { setK8s((prev) => ({ ...prev, pods: prev.pods.filter((p) => p.name !== name) })); notify(`已删除 Pod ${name}`); }}
                onOpenSettings={() => { setSettingsInitTab('kubernetes'); setPage('settings'); }}
                onNotify={notify}
              />
            )}

            {page === 'share' && (
              <SharePage
                shares={shares}
                account={settings.shareAccount}
                onOpenNewShare={() => { setModal({ kind: 'share' }); setModalInput('127.0.0.1:5173'); }}
                onStopShare={(id) => { setShares((prev) => prev.filter((s) => s.id !== id)); notify('已关闭公网共享隧道'); }}
                onNotify={notify}
              />
            )}

            {page === 'debug' && (
              <DebugPage
                sessions={debugSessions}
                onSendFrame={(sid, text) => {
                  const now = new Date().toTimeString().slice(0, 8) + '.120';
                  const hex = Array.from(text).slice(0, 18).map((c) => c.charCodeAt(0).toString(16).toUpperCase().padStart(2, '0')).join(' ');
                  setDebugSessions((prev) =>
                    prev.map((s) =>
                      s.id === sid
                        ? {
                            ...s,
                            frames: [
                              ...s.frames,
                              { id: `f-${Date.now()}`, dir: 'TX', ts: now, size: `${text.length} B`, summary: text.slice(0, 42), body: text, hex },
                              { id: `f-${Date.now() + 1}`, dir: 'RX', ts: now, size: '48 B', summary: '200 OK · 3.1ms', body: '{"ok":true,"echo":' + JSON.stringify(text) + '}', hex: '7B 22 6F 6B 22 3A 74 72 75 65 7D' },
                            ],
                          }
                        : s
                    )
                  );
                  notify('已发送调试帧并收到响应');
                }}
              />
            )}

            {page === 'usb' && (
              <UsbPage
                usbDevices={usbDevices}
                onToggleUsb={(id) => {
                  setUsbDevices((prev) => prev.map((u) => (u.id === id ? { ...u, attached: !u.attached, node: !u.attached ? '/dev/ttyUSB0' : '—' } : u)));
                  notify('USB 设备直通状态已更新');
                }}
              />
            )}

            {page === 'terminal' && <TerminalPage />}

            {page === 'settings' && (
              <SettingsPage
                key={settingsInitTab}
                initialTab={settingsInitTab}
                settings={settings}
                onUpdateSettings={(patch) => { setSettings((prev) => ({ ...prev, ...patch })); notify('设置已保存'); }}
                theme={theme}
                onChangeTheme={setTheme}
                accent={accent}
                onChangeAccent={setAccent}
                termBg={termBg}
                onChangeTermBg={setTermBg}
                density={density}
                onChangeDensity={setDensity}
                engineState={engineState}
                onToggleEngine={toggleEngine}
                k8s={k8s}
                onUpdateK8s={(patch) => { setK8s((prev) => ({ ...prev, ...patch })); notify('Kubernetes 配置已更新'); }}
                onNotify={notify}
              />
            )}
          </div>

          <BottomTerminalDrawer
            open={drawerOpen}
            onClose={() => setDrawerOpen(false)}
            tabs={drawerTabs}
            activeTabId={activeDrawerTab}
            onSelectTab={setActiveDrawerTab}
            onAddTab={() => {
              const id = `t-${Date.now()}`;
              setDrawerTabs((prev) => [...prev, { id, title: `zsh #${prev.length + 1}`, icon: 'terminal', prompt: 'mike@fabo ~ %', lines: ['New host shell ready.'] }]);
              setActiveDrawerTab(id);
            }}
            onCloseTab={(id) => {
              setDrawerTabs((prev) => {
                const next = prev.filter((t) => t.id !== id);
                if (activeDrawerTab === id && next[0]) setActiveDrawerTab(next[0].id);
                return next;
              });
            }}
            split={drawerSplit}
            onToggleSplit={() => setDrawerSplit((v) => !v)}
          />
        </main>
      </div>

      <StatusBar
        dockerContext={settings.dockerContext}
        onSwitchContext={() => {
          const next = settings.dockerContext === 'fabo' ? 'fabo-dev' : 'fabo';
          setSettings((s) => ({ ...s, dockerContext: next }));
          notify(`已切换 Docker Context → ${next}`);
        }}
        engineState={engineState}
        runningCount={runningContainers}
        shareCount={shares.length}
        drawerOpen={drawerOpen}
        onToggleDrawer={() => setDrawerOpen((v) => !v)}
        onNavigate={setPage}
      />

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        containers={containers}
        images={images}
        onNavigate={(p) => { setDockMax(false); setPage(p); }}
        onSelectContainer={(id) => { setSelectedContainer(id); setPage('containers'); }}
        onSelectImage={(id) => { setSelectedImage(id); setPage('images'); }}
        onAction={(act) => {
          if (act === 'openRun') openRunModal('');
          if (act === 'openPull') { setModal({ kind: 'pull' }); setModalInput('alpine:3.21'); }
          if (act === 'toggleDrawer') setDrawerOpen((v) => !v);
          if (act === 'toggleTheme') setTheme((t) => (t === 'dark' ? 'light' : 'dark'));
          if (act === 'cleanup') setModal({ kind: 'cleanup' });
        }}
      />

      {/* Action Modals */}
      {modal && (
        <div className="backdrop" onClick={() => setModal(null)}>
          <div className="dialog-modal" onClick={(e) => e.stopPropagation()}>
            {modal.kind === 'run' && (
              <>
                <div style={{ fontWeight: 700, fontSize: 15 }}>运行容器</div>
                <label style={{ display: 'flex', flexDirection: 'column', gap: 4, fontSize: 12, color: 'var(--sub)' }}>
                  镜像
                  <input className="form-input mono" value={modalInput} onChange={(e) => setModalInput(e.target.value)} autoFocus />
                </label>
                <label style={{ display: 'flex', flexDirection: 'column', gap: 4, fontSize: 12, color: 'var(--sub)' }}>
                  容器名称（可选）
                  <input className="form-input mono" value={modalName} onChange={(e) => setModalName(e.target.value)} />
                </label>
                <label style={{ display: 'flex', flexDirection: 'column', gap: 4, fontSize: 12, color: 'var(--sub)' }}>
                  端口映射（宿主:容器）
                  <input className="form-input mono" value={modalPort} onChange={(e) => setModalPort(e.target.value)} placeholder="例如 8081:80" />
                </label>
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                  <button type="button" className="btn btn-plain" onClick={() => setModal(null)}>取消</button>
                  <button type="button" className="btn btn-primary" onClick={handleRunSubmit}>运行</button>
                </div>
              </>
            )}

            {modal.kind === 'pull' && (
              <>
                <div style={{ fontWeight: 700, fontSize: 15 }}>拉取镜像</div>
                <input className="form-input mono" value={modalInput} onChange={(e) => setModalInput(e.target.value)} placeholder="postgres:16-alpine" autoFocus />
                <div style={{ fontSize: 12, color: 'var(--muted)' }}>自动使用已登录的仓库凭据与多平台索引合并。</div>
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                  <button type="button" className="btn btn-plain" onClick={() => setModal(null)}>取消</button>
                  <button type="button" className="btn btn-primary" onClick={handlePullSubmit}>拉取</button>
                </div>
              </>
            )}

            {modal.kind === 'machine' && (
              <>
                <div style={{ fontWeight: 700, fontSize: 15 }}>新建 Linux 机器</div>
                <input className="form-input mono" value={modalInput} onChange={(e) => setModalInput(e.target.value)} autoFocus />
                <select className="form-input" value={modalExtra} onChange={(e) => setModalExtra(e.target.value)}>
                  <option value="Ubuntu 24.04 LTS">Ubuntu 24.04 LTS</option>
                  <option value="Debian 12 Bookworm">Debian 12 Bookworm</option>
                  <option value="Alpine Linux 3.20">Alpine Linux 3.20</option>
                  <option value="Fedora 41">Fedora 41</option>
                  <option value="Arch Linux">Arch Linux</option>
                </select>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', fontSize: 12.5 }}>
                  <span>启用 systemd (--systemd)</span>
                  <button type="button" className={`toggle ${modalFlag ? 'on' : ''}`} onClick={() => setModalFlag((v) => !v)}></button>
                </div>
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                  <button type="button" className="btn btn-plain" onClick={() => setModal(null)}>取消</button>
                  <button
                    type="button"
                    className="btn btn-primary"
                    onClick={() => {
                      const name = modalInput.trim() || 'linux-box';
                      setMachines((prev) => [{ id: `m-${Date.now()}`, name, distro: modalExtra, state: 'running', systemd: modalFlag, cpu: '0.4%', mem: '92 MB', ip: '172.18.0.35', user: 'mike', sharedHome: '/Users/mike' }, ...prev]);
                      notify(`Linux 机器 ${name} 已创建并启动`);
                      setModal(null);
                    }}
                  >
                    创建并启动
                  </button>
                </div>
              </>
            )}

            {modal.kind === 'share' && (
              <>
                <div style={{ fontWeight: 700, fontSize: 15 }}>新建公开链接</div>
                <input className="form-input mono" value={modalInput} onChange={(e) => setModalInput(e.target.value)} placeholder="端口、HOST:PORT 或容器名" autoFocus />
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                  <button type="button" className="btn btn-plain" onClick={() => setModal(null)}>取消</button>
                  <button
                    type="button"
                    className="btn btn-primary"
                    onClick={() => {
                      const target = modalInput.trim() || '127.0.0.1:5173';
                      const url = `https://dev-${Math.floor(100 + Math.random() * 899)}.fabo.sh`;
                      setShares((prev) => [{ id: `sh-${Date.now()}`, url, target, kind: '宿主端口', state: 'live', requests: 0, traffic: '0 B', latency: '21ms', since: '刚刚', recentReqs: [] }, ...prev]);
                      notify(`隧道已建立：${url}`);
                      setModal(null);
                    }}
                  >
                    开启共享
                  </button>
                </div>
              </>
            )}

            {modal.kind === 'cleanup' && (
              <>
                <div style={{ fontWeight: 700, fontSize: 15 }}>清理未使用的数据？</div>
                <div style={{ fontSize: 12.5, color: 'var(--sub)' }}>删除已停止的容器、未使用的镜像和构建缓存。</div>
                <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                  <button type="button" className="btn btn-plain" onClick={() => setModal(null)}>取消</button>
                  <button
                    type="button"
                    className="btn btn-primary"
                    onClick={() => {
                      setImages((prev) => prev.filter((i) => i.containers > 0));
                      setContainers((prev) => prev.filter((c) => c.state === 'running'));
                      notify('已清理未使用的数据');
                      setModal(null);
                    }}
                  >
                    清理
                  </button>
                </div>
              </>
            )}
          </div>
        </div>
      )}

      <div className="toast-stack" aria-live="polite">
        {toasts.map((t) => (
          <div key={t.id} className="toast-item">
            <span className="status-dot running" style={{ width: 7, height: 7 }}></span>
            <span>{t.msg}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

ReactDOM.createRoot(document.getElementById('root')).render(<App />);
