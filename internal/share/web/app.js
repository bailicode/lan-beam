(() => {
  'use strict';

  const MOBILE_BREAKPOINT = 900;
  function isMobileViewport() {
    return window.innerWidth < MOBILE_BREAKPOINT;
  }

  // ---- State ----
  const state = {
    info: null,
    clientId: '',
    deviceName: '',
    messages: [],
    peers: [],
    currentPath: '',
    files: [],
    selectedPaths: new Set(),
    activeTab: 'stream',
    unreadStream: 0,
    unreadFiles: false,
    transfers: [],
    transferCollapsed: false,
    eventSource: null,
    expandedPane: '',
    lightboxImages: [],
    lightboxIndex: -1,
    previewCopyText: '',
    dragDepth: 0,
    hostStatus: null,
    hostQrCollapsed: localStorage.getItem('lanbeam_host_qr_collapsed') === '1',
    hostPinVisible: false,
    pausedPollTimer: null,
    isPausedOverlay: false,
    pausedProbeInFlight: false,
    lastPausedProbeAt: 0,
    accessLogs: [],
    accessStats: {},
    unreadAccessCount: 0,
    accessFilter: 'all',
    lastDirTotals: { dirs: 0, files: 0 },
    lastTransferRenderAt: 0,
    transferRenderTimer: null,
    lastHostQRUrl: '',
    composerSensitive: false,
    revealedSensitiveIds: new Set(),
  };

  // ---- Helpers ----
  const $ = (id) => document.getElementById(id);

  function el(tag, attrs = {}, ...children) {
    const node = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      if (v === null || v === undefined || v === false) continue;
      if (k === 'className') node.className = v;
      else if (k === 'textContent') node.textContent = v;
      else if (k.startsWith('on') && typeof v === 'function') {
        node.addEventListener(k.slice(2).toLowerCase(), v);
      } else {
        node.setAttribute(k, v === true ? '' : String(v));
      }
    }
    for (const child of children.flat()) {
      if (child === null || child === undefined || child === false) continue;
      node.appendChild(typeof child === 'string' ? document.createTextNode(child) : child);
    }
    return node;
  }

  function formatBytes(bytes) {
    if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    const i = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
    const val = bytes / Math.pow(1024, i);
    return (i === 0 ? val.toFixed(0) : val.toFixed(val >= 100 ? 0 : 1)) + ' ' + units[i];
  }

  function formatTime(iso) {
    if (!iso) return '';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    const pad = (n) => String(n).padStart(2, '0');
    const now = new Date();
    const sameDay = d.toDateString() === now.toDateString();
    if (sameDay) return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
    return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  function detectDeviceName() {
    const saved = localStorage.getItem('lanbeam_device_name');
    if (saved && saved.trim()) return saved.trim();
    const ua = navigator.userAgent || '';
    let os = '设备';
    if (/iPhone/i.test(ua)) os = 'iPhone';
    else if (/iPad/i.test(ua)) os = 'iPad';
    else if (/Android/i.test(ua)) os = 'Android';
    else if (/Windows/i.test(ua)) os = 'Windows';
    else if (/Mac OS X|Macintosh/i.test(ua)) os = 'macOS';
    else if (/Linux/i.test(ua)) os = 'Linux';

    let browser = '';
    if (/Edg\//i.test(ua)) browser = 'Edge';
    else if (/Chrome\//i.test(ua) && !/Edg\//i.test(ua)) browser = 'Chrome';
    else if (/Safari\//i.test(ua) && !/Chrome\//i.test(ua)) browser = 'Safari';
    else if (/Firefox\//i.test(ua)) browser = 'Firefox';

    const name = browser ? `${os} · ${browser}` : os;
    localStorage.setItem('lanbeam_device_name', name);
    return name;
  }

  function toast(text, type = '') {
    const node = el('div', { className: `toast ${type}`, textContent: text });
    $('toast-container').appendChild(node);
    setTimeout(() => node.remove(), 2600);
  }

  async function copyText(text, successMsg = '已复制到剪贴板') {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        const ta = el('textarea', { value: text });
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.value = text;
        ta.select();
        document.execCommand('copy');
        ta.remove();
      }
      toast(successMsg, 'success');
    } catch {
      toast('复制失败，请手动选择复制', 'error');
    }
  }

  function isHostPausedError(status, data) {
    return status === 503 && !!(data && (data.code === 'HOST_PAUSED' || data.paused === true));
  }

  function shouldSendOnKeydown(ev, composing) {
    if (!ev || ev.isComposing || composing || ev.keyCode === 229) return false;
    return ev.key === 'Enter' && !ev.shiftKey && !ev.altKey;
  }

  async function apiFetch(url, opts = {}) {
    const res = await fetch(url, opts);
    if (res.status === 401) {
      showAuthScreen();
      throw new Error('需要口令认证');
    }
    const ct = res.headers.get('Content-Type') || '';
    const data = ct.includes('application/json') ? await res.json() : await res.text();
    if (!res.ok) {
      if (isHostPausedError(res.status, data)) {
        if (!(state.info && state.info.hostMode)) {
          showPausedScreen(data.error);
        }
        const err = new Error(data.error || '宿主机已暂停局域网共享');
        err.code = 'HOST_PAUSED';
        throw err;
      }
      const msg = (data && data.error) ? data.error : `请求失败 (${res.status})`;
      throw new Error(msg);
    }
    return data;
  }

  function downloadURL(relPath, inline = false) {
    return `/api/download?path=${encodeURIComponent(relPath)}${inline ? '&inline=1' : ''}`;
  }

  function zipURL(relPath) {
    return `/api/zip?path=${encodeURIComponent(relPath)}`;
  }

  function fileBadgeText(name) {
    const idx = name.lastIndexOf('.');
    if (idx <= 0 || idx === name.length - 1) return 'FILE';
    return name.slice(idx + 1).toUpperCase().slice(0, 5);
  }

  function fileIcon(kind) {
    switch (kind) {
      case 'folder': return '📁';
      case 'image': return '🖼';
      case 'video': return '🎬';
      case 'audio': return '🎵';
      case 'pdf': return '📕';
      case 'archive': return '📦';
      case 'text': return '📄';
      default: return '💾';
    }
  }

  function buildLinkifiedNodes(text) {
    const frag = document.createDocumentFragment();
    const urlRegex = /(https?:\/\/[^\s<]+)/g;
    let last = 0;
    let match;
    while ((match = urlRegex.exec(text)) !== null) {
      if (match.index > last) {
        frag.appendChild(document.createTextNode(text.slice(last, match.index)));
      }
      const href = match[0];
      frag.appendChild(el('a', {
        href,
        target: '_blank',
        rel: 'noopener noreferrer',
        textContent: href,
      }));
      last = match.index + href.length;
    }
    if (last < text.length) {
      frag.appendChild(document.createTextNode(text.slice(last)));
    }
    return frag;
  }

  // ---- Theme ----
  function initTheme() {
    const saved = localStorage.getItem('lanbeam_theme');
    if (saved === 'light' || saved === 'dark') {
      document.documentElement.setAttribute('data-theme', saved);
    }
    $('theme-btn').addEventListener('click', () => {
      const current = document.documentElement.getAttribute('data-theme');
      const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
      const isDark = current === 'dark' || (!current && prefersDark);
      const next = isDark ? 'light' : 'dark';
      document.documentElement.setAttribute('data-theme', next);
      localStorage.setItem('lanbeam_theme', next);
    });
  }

  // ---- Dialog Helper ----
  let dialogResolve = null;
  function openDialog({ title, message = '', inputDefault = null, placeholder = '', confirmText = '确定', danger = false }) {
    return new Promise((resolve) => {
      dialogResolve = resolve;
      $('dialog-title').textContent = title;
      $('dialog-message').textContent = message;
      $('dialog-message').classList.toggle('hidden', !message);
      const input = $('dialog-input');
      if (inputDefault !== null) {
        input.classList.remove('hidden');
        input.value = inputDefault;
        input.placeholder = placeholder;
      } else {
        input.classList.add('hidden');
        input.value = '';
      }
      const btn = $('dialog-confirm-btn');
      btn.textContent = confirmText;
      btn.className = `btn btn-sm ${danger ? 'btn-danger' : 'btn-primary'}`;
      $('dialog-modal').classList.remove('hidden');
      setTimeout(() => {
        if (inputDefault !== null) {
          input.focus();
          input.select();
        } else {
          btn.focus();
        }
      }, 20);
    });
  }

  function closeDialog(result = null) {
    $('dialog-modal').classList.add('hidden');
    if (dialogResolve) {
      const fn = dialogResolve;
      dialogResolve = null;
      fn(result);
    }
  }

  // ---- Auth & Bootstrap ----
  function showAuthScreen() {
    hidePausedScreen();
    $('app').classList.add('hidden');
    $('auth-screen').classList.remove('hidden');
    if (state.eventSource) {
      state.eventSource.close();
      state.eventSource = null;
    }
    setTimeout(() => $('auth-pin-input').focus(), 20);
  }

  function showPausedScreen(message) {
    if (state.eventSource) {
      state.eventSource.close();
      state.eventSource = null;
    }
    state.isPausedOverlay = true;
    $('app').classList.add('hidden');
    $('auth-screen').classList.add('hidden');
    $('qr-modal').classList.add('hidden');
    releasePreviewMedia();
    $('preview-modal').classList.add('hidden');
    $('dialog-modal').classList.add('hidden');
    $('peers-popover').classList.add('hidden');
    $('paused-title').textContent = (state.info && state.info.title) || 'LanBeam · 局域网快传';
    $('paused-message').textContent = message || '宿主机当前已暂停局域网共享，请稍后再试或联系对方恢复共享。';
    $('paused-status-text').textContent = '等待宿主机恢复共享，恢复后将自动重新连接…';
    $('paused-screen').classList.remove('hidden');
    if (state.pausedPollTimer) clearInterval(state.pausedPollTimer);
    state.pausedPollTimer = setInterval(() => checkHostResumed(false), 3000);
  }

  function hidePausedScreen() {
    if (state.pausedPollTimer) {
      clearInterval(state.pausedPollTimer);
      state.pausedPollTimer = null;
    }
    state.isPausedOverlay = false;
    $('paused-screen').classList.add('hidden');
  }

  async function checkHostResumed(manual) {
    const btn = $('paused-retry-btn');
    if (manual) btn.disabled = true;
    try {
      const res = await fetch('/api/info', { cache: 'no-store' });
      const data = res.ok ? await res.json() : null;
      if (data && data.paused === false) {
        hidePausedScreen();
        toast('宿主机已恢复局域网共享，已自动重连', 'success');
        await bootstrap();
        return;
      }
      if (manual) {
        const now = new Date();
        const pad = (n) => String(n).padStart(2, '0');
        $('paused-status-text').textContent = `宿主机仍处于暂停状态（${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())} 检查），请稍后再试`;
        toast('宿主机仍处于暂停状态，请稍后再试', 'warning');
      }
    } catch {
      if (manual) {
        const now = new Date();
        const pad = (n) => String(n).padStart(2, '0');
        $('paused-status-text').textContent = `暂无法连接宿主机（${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())} 检查），正在继续等待…`;
        toast('暂无法连接宿主机，正在继续等待', 'warning');
      }
    } finally {
      if (manual) btn.disabled = false;
    }
  }

  async function probePausedOnError() {
    if (state.info && state.info.hostMode) return;
    if (state.isPausedOverlay || state.pausedProbeInFlight) return;
    const now = Date.now();
    if (now - state.lastPausedProbeAt < 2000) return;
    state.lastPausedProbeAt = now;
    state.pausedProbeInFlight = true;
    try {
      const res = await fetch('/api/info', { cache: 'no-store' });
      if (!res.ok) return;
      const info = await res.json();
      if (info && info.paused) {
        toast(info.message || '宿主机已暂停局域网共享', 'warning');
        showPausedScreen(info.message);
      }
    } catch {
      // Ignore transient network errors during SSE reconnect
    } finally {
      state.pausedProbeInFlight = false;
    }
  }

  async function bootstrap() {
    try {
      const info = await fetch('/api/info', { cache: 'no-store' }).then((r) => r.json());
      state.info = info;
      const title = info.title || 'LanBeam · 局域网快传';
      document.title = title;
      $('auth-title').textContent = title;
      $('app-title').textContent = title;
      $('paused-title').textContent = title;
      const verEl = $('about-version');
      if (verEl && info.version) verEl.textContent = `v${info.version}`;

      if (info.paused && !info.hostMode) {
        showPausedScreen(info.message);
        return;
      }
      hidePausedScreen();

      if (info.authRequired && !info.authenticated) {
        showAuthScreen();
        return;
      }

      $('auth-screen').classList.add('hidden');
      $('app').classList.remove('hidden');
      applyModeUI(info);

      await Promise.all([
        loadMessages(),
        isDirInteractionBlocked() ? Promise.resolve() : loadFiles(''),
      ]);
      if (info.hostMode) {
        await Promise.all([loadHostStatus(), loadHostAccessLogs()]);
      }
      connectSSE();
      if (window.location.hash === '#about') {
        openAboutModal();
        try {
          history.replaceState(null, '', window.location.pathname);
        } catch {}
      }
    } catch (err) {
      toast('连接服务失败: ' + err.message, 'error');
    }
  }

  function isDirInteractionBlocked() {
    return !!(state.info && state.info.dirPaused && !state.info.hostMode);
  }

  function applyDirPausedUI() {
    const info = state.info || {};
    const dirPaused = !!info.dirPaused;
    const isHost = !!info.hostMode;
    const remoteBlocked = dirPaused && !isHost;

    $('dir-paused-tag').classList.toggle('hidden', !dirPaused);

    const paneBtn = $('pane-dir-pause-btn');
    if (isHost) {
      paneBtn.classList.remove('hidden');
      paneBtn.textContent = dirPaused ? '恢复目录共享' : '暂停目录共享';
      paneBtn.className = `btn btn-xs ${dirPaused ? 'btn-primary' : 'btn-secondary'}`;
      $('dir-host-paused-banner').classList.toggle('hidden', !dirPaused);
    } else {
      paneBtn.classList.add('hidden');
      $('dir-host-paused-banner').classList.add('hidden');
    }

    $('files-controls').classList.toggle('hidden', remoteBlocked);
    $('files-table-wrap').classList.toggle('hidden', remoteBlocked);
    $('btn-refresh-files').classList.toggle('hidden', remoteBlocked);
    $('files-paused-state').classList.toggle('hidden', !remoteBlocked);
    if (remoteBlocked) {
      $('dir-stats').textContent = '已暂停';
    }
  }

  function applyModeUI(info) {
    const badges = $('mode-badges');
    badges.innerHTML = '';
    if (info.readOnly) badges.appendChild(el('span', { className: 'badge badge-warn', textContent: '只读模式' }));
    if (info.dirPaused) badges.appendChild(el('span', { className: 'badge badge-warn', textContent: '目录已暂停' }));
    if (info.allowDelete && !info.readOnly) badges.appendChild(el('span', { className: 'badge badge-danger', textContent: '允许删除' }));
    if (info.authRequired) badges.appendChild(el('span', { className: 'badge badge-info', textContent: '口令保护' }));

    $('logout-btn').classList.toggle('hidden', !info.authRequired || !!info.hostMode);
    $('inbox-hint').textContent = info.inboxDir ? `附件存入 ${info.inboxDir}/` : '附件存入根目录';

    // Hide write controls in read-only mode
    const ro = !!info.readOnly;
    $('composer').classList.toggle('hidden', ro);
    $('clear-stream-btn').classList.toggle('hidden', ro);
    $('btn-dir-upload-file').classList.toggle('hidden', ro);
    $('btn-dir-upload-folder').classList.toggle('hidden', ro);
    $('btn-dir-mkdir').classList.toggle('hidden', ro);
    $('btn-batch-delete').classList.toggle('hidden', ro || !info.allowDelete);
    applyDirPausedUI();
  }

  // ---- SSE Real-Time Sync ----
  function connectSSE() {
    if (state.eventSource) state.eventSource.close();
    const dot = $('sse-dot');
    dot.className = 'status-dot connecting';

    const es = new EventSource(`/api/events?name=${encodeURIComponent(state.deviceName)}`);
    state.eventSource = es;

    es.onopen = () => {
      dot.className = 'status-dot';
    };

    es.addEventListener('connected', (ev) => {
      const data = JSON.parse(ev.data);
      state.clientId = data.clientId || '';
      renderPeers(data.peers || []);
      dot.className = 'status-dot';
    });

    es.addEventListener('peers', (ev) => {
      renderPeers(JSON.parse(ev.data));
    });

    es.addEventListener('message.created', (ev) => {
      const msg = JSON.parse(ev.data);
      if (!state.messages.some((m) => m.id === msg.id)) {
        state.messages.push(msg);
        appendMessageCard(msg, true);
        if (state.activeTab !== 'stream' && isMobileViewport()) {
          state.unreadStream++;
          updateTabBadges();
        }
      }
    });

    es.addEventListener('message.deleted', (ev) => {
      const { id } = JSON.parse(ev.data);
      state.messages = state.messages.filter((m) => m.id !== id);
      removeMessageCard(id);
    });

    es.addEventListener('message.cleared', () => {
      state.messages = [];
      state.revealedSensitiveIds.clear();
      renderMessages(false);
    });

    es.addEventListener('fs.changed', () => {
      if (isDirInteractionBlocked()) return;
      loadFiles(state.currentPath);
      if (state.activeTab !== 'files' && isMobileViewport()) {
        state.unreadFiles = true;
        updateTabBadges();
      }
    });

    es.addEventListener('host.status', (ev) => {
      let data = {};
      try { data = JSON.parse(ev.data || '{}'); } catch { return; }
      const isHost = !!(state.info && state.info.hostMode);
      const prevDirPaused = !!(state.info && state.info.dirPaused);
      if (data.paused === true && !isHost) {
        toast(data.message || '宿主机已暂停局域网共享', 'warning');
        showPausedScreen(data.message);
        return;
      }
      if (state.info) {
        if (typeof data.paused === 'boolean') state.info.paused = data.paused;
        if (typeof data.dirPaused === 'boolean') state.info.dirPaused = data.dirPaused;
      }
      if (isHost && state.hostStatus) {
        if (typeof data.paused === 'boolean') state.hostStatus.paused = data.paused;
        if (typeof data.dirPaused === 'boolean') state.hostStatus.dirPaused = data.dirPaused;
        if (typeof data.trayIdleAutoPause === 'boolean') state.hostStatus.trayIdleAutoPause = data.trayIdleAutoPause;
        if (typeof data.trayIdleMinutes === 'number' && data.trayIdleMinutes > 0) state.hostStatus.trayIdleMinutes = data.trayIdleMinutes;
        renderHostStatus(state.hostStatus);
      } else if (state.info) {
        applyModeUI(state.info);
      }
      if (typeof data.dirPaused === 'boolean' && data.dirPaused !== prevDirPaused) {
        renderMessages(false);
        if (!isHost) {
          toast(
            data.dirPaused ? '宿主机已暂停共享目录（实时收发流仍可正常使用）' : '宿主机已恢复共享目录',
            data.dirPaused ? 'warning' : 'success',
          );
        }
        if (isDirInteractionBlocked()) {
          state.files = [];
          state.selectedPaths.clear();
          applyDirPausedUI();
        } else if (!data.dirPaused) {
          loadFiles(state.currentPath);
        }
      }
    });

    es.addEventListener('host.access', (ev) => {
      if (!(state.info && state.info.hostMode)) return;
      let payload = {};
      try { payload = JSON.parse(ev.data || '{}'); } catch { return; }
      const entry = payload.entry;
      if (!entry || !entry.id) return;
      if (!state.accessLogs.some((item) => item.id === entry.id)) {
        state.accessLogs.unshift(entry);
        if (state.accessLogs.length > 200) {
          state.accessLogs = state.accessLogs.slice(0, 200);
        }
      }
      if (payload.affectedStats && typeof payload.affectedStats === 'object') {
        Object.assign(state.accessStats, payload.affectedStats);
        const curDir = state.currentPath || '';
        const touchesCurrentDir = Object.keys(payload.affectedStats).some((p) => {
          const slash = p.lastIndexOf('/');
          const parent = slash >= 0 ? p.slice(0, slash) : '';
          return parent === curDir;
        });
        if (touchesCurrentDir) {
          renderFiles(state.lastDirTotals.dirs, state.lastDirTotals.files);
        }
      }
      const modal = $('host-access-modal');
      if (modal.classList.contains('hidden')) {
        state.unreadAccessCount++;
        updateAccessBadge();
      } else {
        renderHostAccessModal();
      }
      const meta = accessActionMeta(entry.action);
      const peerLabel = entry.peerName || entry.peerIP || '局域网设备';
      toast(`${peerLabel} ${meta.verb} ${entry.name || entry.path || '共享目录'}`, '');
    });

    es.addEventListener('host.access.cleared', () => {
      if (!(state.info && state.info.hostMode)) return;
      state.accessLogs = [];
      state.accessStats = {};
      state.unreadAccessCount = 0;
      updateAccessBadge();
      renderHostAccessModal();
      renderFiles(state.lastDirTotals.dirs, state.lastDirTotals.files);
    });

    es.addEventListener('host.ui', (ev) => {
      if (!(state.info && state.info.hostMode)) return;
      let data = {};
      try { data = JSON.parse(ev.data || '{}'); } catch { return; }
      if (data.action === 'about') openAboutModal();
    });

    es.onerror = () => {
      dot.className = 'status-dot offline';
      probePausedOnError();
    };
  }

  function renderPeers(peers) {
    state.peers = peers || [];
    $('peers-count').textContent = `${state.peers.length} 在线`;
    const list = $('peers-list');
    const frag = document.createDocumentFragment();
    for (const p of state.peers) {
      const name = p.id === state.clientId ? `${p.name} (本机)` : p.name;
      frag.appendChild(el('li', {},
        el('span', { textContent: name }),
        el('span', { className: 'peer-ip', textContent: p.ip || '' }),
      ));
    }
    list.innerHTML = '';
    list.appendChild(frag);
  }

  function updateTabBadges() {
    const sb = $('stream-badge');
    sb.textContent = String(state.unreadStream);
    sb.classList.toggle('hidden', state.unreadStream <= 0);
    $('files-badge').classList.toggle('hidden', !state.unreadFiles);
  }

  function switchTab(tab) {
    state.activeTab = tab;
    $('tab-stream').classList.toggle('active', tab === 'stream');
    $('tab-files').classList.toggle('active', tab === 'files');
    $('pane-stream').classList.toggle('active', tab === 'stream');
    $('pane-files').classList.toggle('active', tab === 'files');
    if (tab === 'stream') state.unreadStream = 0;
    if (tab === 'files') state.unreadFiles = false;
    updateTabBadges();
  }

  // ---- Messages ----
  async function loadMessages() {
    const data = await apiFetch('/api/messages');
    state.messages = data.messages || [];
    renderMessages(true);
  }

  function createEmptyStreamNode() {
    return el('div', { id: 'stream-empty', className: 'empty-state' },
      el('div', { className: 'empty-icon', textContent: '⚡' }),
      el('p', { className: 'empty-title', textContent: '随时随地互传一切' }),
      el('p', { className: 'empty-desc', textContent: '输入文字/代码，按 Ctrl+V 粘贴截图，或直接拖入任意软件、文件与文件夹' }),
    );
  }

  function analyzeMessageText(msg) {
    if (!msg || !msg.text) {
      return { sensitive: false, fullMask: false, maskedText: '', reasons: [] };
    }
    const helper = window.LanBeamSensitive;
    if (helper && typeof helper.maskSensitiveText === 'function') {
      return helper.maskSensitiveText(msg.text, !!msg.sensitive);
    }
    if (msg.sensitive) {
      return { sensitive: true, fullMask: true, maskedText: '********', reasons: ['manual'] };
    }
    return { sensitive: false, fullMask: false, maskedText: msg.text, reasons: [] };
  }

  function renderMessageTextNode(pNode, msg, sec, revealed) {
    pNode.innerHTML = '';
    if (sec && sec.sensitive && !revealed) {
      pNode.classList.add('msg-text-masked');
      pNode.textContent = sec.maskedText;
      return;
    }
    pNode.classList.remove('msg-text-masked');
    pNode.appendChild(buildLinkifiedNodes(msg.text));
  }

  function setComposerSensitive(active) {
    state.composerSensitive = !!active;
    const btn = $('btn-toggle-sensitive');
    if (!btn) return;
    btn.classList.toggle('active', state.composerSensitive);
    btn.setAttribute('aria-pressed', state.composerSensitive ? 'true' : 'false');
  }

  function createMessageCard(msg, ro) {
    const sec = msg.text ? analyzeMessageText(msg) : { sensitive: false, fullMask: false, maskedText: '', reasons: [] };
    const isSensitive = !!sec.sensitive;
    let revealed = isSensitive && state.revealedSensitiveIds.has(msg.id);

    const actions = el('div', { className: 'msg-actions' });
    let textNode = null;
    if (msg.text) {
      textNode = el('p', { className: 'msg-text' });
      renderMessageTextNode(textNode, msg, sec, revealed);

      if (isSensitive) {
        const revealBtn = el('button', {
          className: 'btn btn-xs btn-ghost',
          title: revealed ? '重新隐藏敏感内容' : '临时显示原文',
          textContent: revealed ? '隐藏' : '显示',
          'aria-pressed': revealed ? 'true' : 'false',
          onClick: () => {
            revealed = !revealed;
            if (revealed) state.revealedSensitiveIds.add(msg.id);
            else state.revealedSensitiveIds.delete(msg.id);
            renderMessageTextNode(textNode, msg, sec, revealed);
            revealBtn.textContent = revealed ? '隐藏' : '显示';
            revealBtn.title = revealed ? '重新隐藏敏感内容' : '临时显示原文';
            revealBtn.setAttribute('aria-pressed', revealed ? 'true' : 'false');
          },
        });
        actions.appendChild(revealBtn);
      }

      actions.appendChild(el('button', {
        className: 'btn btn-xs btn-ghost',
        title: isSensitive ? '复制完整原文' : '复制文字',
        textContent: '复制',
        onClick: () => copyText(msg.text, isSensitive ? '已复制完整原文到剪贴板' : '已复制到剪贴板'),
      }));
    }
    if (!ro) {
      actions.appendChild(el('button', {
        className: 'btn btn-xs btn-ghost',
        title: '仅删除此消息卡片（不删磁盘文件）',
        textContent: '✕',
        onClick: () => deleteMessage(msg.id),
      }));
    }

    const metaLeft = el('div', { className: 'msg-meta-left' },
      el('span', { className: 'msg-sender', textContent: msg.sender || 'Anonymous' }),
      el('span', { className: 'msg-time', textContent: formatTime(msg.createdAt) }),
    );
    if (isSensitive) {
      metaLeft.appendChild(el('span', {
        className: 'badge badge-secret',
        textContent: msg.sensitive ? '🔒 密文' : '🔒 敏感信息',
      }));
    }

    const card = el('article', { className: 'msg-card', 'data-msg-id': msg.id || '' },
      el('div', { className: 'msg-meta' },
        metaLeft,
        actions,
      ),
    );

    if (textNode) {
      card.appendChild(textNode);
    }

    if (msg.attachments && msg.attachments.length > 0) {
      const attWrap = el('div', { className: 'att-list' });
      for (const att of msg.attachments) {
        attWrap.appendChild(renderAttachment(att));
      }
      card.appendChild(attWrap);
    }

    return card;
  }

  function appendMessageCard(msg, scrollIfNearBottom) {
    const list = $('messages-list');
    const nearBottom = list.scrollHeight - list.scrollTop - list.clientHeight < 120;
    const empty = $('stream-empty');
    if (empty) empty.remove();
    for (const att of (msg.attachments || [])) {
      if (att.kind === 'image') state.lightboxImages.push(att);
    }
    const ro = !!(state.info && state.info.readOnly);
    list.appendChild(createMessageCard(msg, ro));
    if (scrollIfNearBottom && (nearBottom || state.messages.length <= 1)) {
      list.scrollTop = list.scrollHeight;
    }
  }

  function removeMessageCard(id) {
    state.revealedSensitiveIds.delete(id);
    const list = $('messages-list');
    const card = list.querySelector(`article[data-msg-id="${CSS.escape ? CSS.escape(id) : id.replace(/"/g, '\\"')}"]`);
    if (card) card.remove();
    state.lightboxImages = [];
    for (const msg of state.messages) {
      for (const att of (msg.attachments || [])) {
        if (att.kind === 'image') state.lightboxImages.push(att);
      }
    }
    if (state.messages.length === 0 && !$('stream-empty')) {
      list.appendChild(createEmptyStreamNode());
    }
  }

  function renderMessages(scrollIfNearBottom) {
    const list = $('messages-list');
    const nearBottom = list.scrollHeight - list.scrollTop - list.clientHeight < 120;

    // Refresh lightbox gallery list
    state.lightboxImages = [];
    for (const msg of state.messages) {
      for (const att of (msg.attachments || [])) {
        if (att.kind === 'image') state.lightboxImages.push(att);
      }
    }

    if (state.messages.length === 0) {
      list.innerHTML = '';
      list.appendChild(createEmptyStreamNode());
      return;
    }

    const ro = !!(state.info && state.info.readOnly);
    const frag = document.createDocumentFragment();
    for (const msg of state.messages) {
      frag.appendChild(createMessageCard(msg, ro));
    }
    list.innerHTML = '';
    list.appendChild(frag);

    if (scrollIfNearBottom && nearBottom) {
      list.scrollTop = list.scrollHeight;
    } else if (scrollIfNearBottom && state.messages.length <= 1) {
      list.scrollTop = list.scrollHeight;
    }
  }

  function renderAttachment(att) {
    if (att.isDir) {
      return el('div', { className: 'att-card' },
        el('div', { className: 'att-card-left' },
          el('div', { className: 'att-badge folder', textContent: '📁' }),
          el('div', { className: 'att-info' },
            el('div', { className: 'att-name', textContent: att.name, title: att.name }),
            el('div', { className: 'att-sub', textContent: `${att.fileCount || 0} 个文件 · ${formatBytes(att.size)}` }),
          ),
        ),
        el('div', { className: 'att-btns' },
          !isDirInteractionBlocked() ? el('button', {
            className: 'btn btn-xs btn-secondary',
            textContent: '浏览',
            onClick: () => {
              loadFiles(att.relPath);
              if (isMobileViewport()) switchTab('files');
            },
          }) : null,
          el('a', {
            className: 'btn btn-xs btn-primary',
            href: zipURL(att.relPath),
            download: `${att.name}.zip`,
            textContent: '打包下载',
          }),
        ),
      );
    }

    if (att.kind === 'image') {
      const wrap = el('div', {
        className: 'att-image-wrap',
        title: `${att.name} (${formatBytes(att.size)}) — 点击查看大图`,
        onClick: () => openImageLightbox(att),
      }, el('img', {
        src: downloadURL(att.relPath, true),
        alt: att.name,
        loading: 'lazy',
        decoding: 'async',
      }));
      return el('div', {}, wrap,
        el('div', { className: 'att-sub', style: 'margin-top:4px;display:flex;gap:8px;align-items:center;' },
          el('span', { textContent: `${att.name} · ${formatBytes(att.size)}` }),
          el('a', { href: downloadURL(att.relPath), download: att.name, textContent: '下载', style: 'color:var(--primary)' }),
        ),
      );
    }

    if (att.kind === 'video') {
      return el('div', { className: 'att-media' },
        el('video', { src: downloadURL(att.relPath, true), controls: true, preload: 'metadata' }),
        el('div', { className: 'att-sub', style: 'margin-top:4px;display:flex;gap:8px;align-items:center;' },
          el('span', { textContent: `${att.name} · ${formatBytes(att.size)}` }),
          el('a', { href: downloadURL(att.relPath), download: att.name, textContent: '下载', style: 'color:var(--primary)' }),
        ),
      );
    }

    if (att.kind === 'audio') {
      return el('div', { className: 'att-media' },
        el('audio', { src: downloadURL(att.relPath, true), controls: true, preload: 'metadata' }),
        el('div', { className: 'att-sub', style: 'margin-top:4px;display:flex;gap:8px;align-items:center;' },
          el('span', { textContent: `${att.name} · ${formatBytes(att.size)}` }),
          el('a', { href: downloadURL(att.relPath), download: att.name, textContent: '下载', style: 'color:var(--primary)' }),
        ),
      );
    }

    const canPreview = att.kind === 'text' || att.kind === 'pdf';
    const btns = el('div', { className: 'att-btns' });
    if (canPreview) {
      btns.appendChild(el('button', {
        className: 'btn btn-xs btn-secondary',
        textContent: '预览',
        onClick: () => openFilePreview(att),
      }));
    }
    btns.appendChild(el('a', {
      className: 'btn btn-xs btn-primary',
      href: downloadURL(att.relPath),
      download: att.name,
      textContent: '下载',
    }));

    return el('div', { className: 'att-card' },
      el('div', { className: 'att-card-left' },
        el('div', { className: 'att-badge', textContent: fileBadgeText(att.name) }),
        el('div', { className: 'att-info' },
          el('div', { className: 'att-name', textContent: att.name, title: att.name }),
          el('div', { className: 'att-sub', textContent: formatBytes(att.size) }),
        ),
      ),
      btns,
    );
  }

  async function sendTextMessage() {
    const input = $('msg-input');
    const text = input.value;
    if (!text.trim() || $('btn-send').disabled) return;
    $('btn-send').disabled = true;
    try {
      await apiFetch('/api/messages', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ text, sender: state.deviceName, sensitive: state.composerSensitive }),
      });
      input.value = '';
      setComposerSensitive(false);
      autoResizeTextarea();
      // Scroll to bottom on own message
      setTimeout(() => {
        const list = $('messages-list');
        list.scrollTop = list.scrollHeight;
      }, 30);
    } catch (err) {
      toast(err.message, 'error');
    } finally {
      $('btn-send').disabled = false;
      input.focus();
    }
  }

  async function deleteMessage(id) {
    try {
      await apiFetch(`/api/messages/${encodeURIComponent(id)}`, { method: 'DELETE' });
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  function autoResizeTextarea() {
    const ta = $('msg-input');
    ta.style.height = 'auto';
    ta.style.height = Math.min(ta.scrollHeight, 150) + 'px';
  }

  // ---- File Explorer ----
  async function loadFiles(relPath) {
    state.currentPath = relPath || '';
    state.selectedPaths.clear();
    if (isDirInteractionBlocked()) {
      state.files = [];
      applyDirPausedUI();
      return;
    }
    const q = $('file-search').value.trim();
    const [sort, order] = ($('file-sort').value || 'name:asc').split(':');
    const url = `/api/files?path=${encodeURIComponent(state.currentPath)}&q=${encodeURIComponent(q)}&sort=${sort}&order=${order}`;
    try {
      const data = await apiFetch(url);
      state.files = data.entries || [];
      renderBreadcrumbs(data.breadcrumbs || []);
      renderFiles(data.totalDirs || 0, data.totalFiles || 0);
    } catch (err) {
      if (err && err.code === 'HOST_PAUSED') return;
      if (err && typeof err.message === 'string' && err.message.includes('paused')) {
        if (state.info) {
          state.info.dirPaused = true;
          applyModeUI(state.info);
        }
        return;
      }
      toast(err.message, 'error');
    }
  }

  function renderBreadcrumbs(crumbs) {
    const nav = $('breadcrumbs');
    nav.innerHTML = '';
    crumbs.forEach((c, idx) => {
      if (idx > 0) nav.appendChild(el('span', { className: 'crumb-sep', textContent: '/' }));
      const isLast = idx === crumbs.length - 1;
      nav.appendChild(el('button', {
        className: `crumb ${isLast ? 'current' : ''}`,
        textContent: c.name,
        onClick: isLast ? null : () => loadFiles(c.path),
      }));
    });
  }

  function updateBatchBar() {
    const count = state.selectedPaths.size;
    $('batch-bar').classList.toggle('hidden', count === 0);
    $('batch-count').textContent = `已选 ${count} 项`;
    const allChk = $('chk-select-all');
    allChk.checked = state.files.length > 0 && count === state.files.length;
    allChk.indeterminate = count > 0 && count < state.files.length;
  }

  function renderFiles(totalDirs, totalFiles) {
    state.lastDirTotals = { dirs: totalDirs, files: totalFiles };
    $('dir-stats').textContent = `${totalDirs} 文件夹 · ${totalFiles} 文件`;
    const list = $('files-list');
    $('files-empty').classList.toggle('hidden', state.files.length > 0);
    const frag = document.createDocumentFragment();

    const isHost = !!(state.info && state.info.hostMode);
    const canDelete = state.info && !state.info.readOnly && state.info.allowDelete;
    for (const entry of state.files) {
      const chk = el('input', {
        type: 'checkbox',
        checked: state.selectedPaths.has(entry.relPath),
        onChange: (ev) => {
          if (ev.target.checked) state.selectedPaths.add(entry.relPath);
          else state.selectedPaths.delete(entry.relPath);
          updateBatchBar();
        },
      });

      const nameBtn = el('button', {
        className: 'file-link',
        textContent: entry.name,
        title: entry.name,
        onClick: () => {
          if (entry.isDir) loadFiles(entry.relPath);
          else if (['image', 'video', 'audio', 'pdf', 'text'].includes(entry.kind)) openFilePreview(entry);
          else window.location.href = downloadURL(entry.relPath);
        },
      });

      const actions = el('div', { className: 'col-actions' });
      if (entry.isDir) {
        actions.appendChild(el('a', {
          className: 'btn btn-xs btn-secondary',
          href: zipURL(entry.relPath),
          download: `${entry.name}.zip`,
          textContent: '打包',
          title: '流式打包为 .zip 下载',
        }));
      } else {
        if (['image', 'video', 'audio', 'pdf', 'text'].includes(entry.kind)) {
          actions.appendChild(el('button', {
            className: 'btn btn-xs btn-ghost',
            textContent: '预览',
            onClick: () => openFilePreview(entry),
          }));
        }
        actions.appendChild(el('a', {
          className: 'btn btn-xs btn-secondary',
          href: downloadURL(entry.relPath),
          download: entry.name,
          textContent: '下载',
        }));
      }
      if (canDelete) {
        actions.appendChild(el('button', {
          className: 'btn btn-xs btn-ghost',
          title: '物理删除宿主机文件',
          style: 'color:var(--danger)',
          textContent: '删除',
          onClick: () => confirmDeleteFiles([entry.relPath]),
        }));
      }

      const nameCell = el('div', { className: 'file-name-cell' },
        el('span', { className: 'file-icon', textContent: fileIcon(entry.kind) }),
        nameBtn,
      );
      if (isHost) {
        const st = state.accessStats && state.accessStats[entry.relPath];
        if (st && (st.previewCount > 0 || st.downloadCount > 0)) {
          const tipParts = [];
          if (st.previewCount > 0) tipParts.push(`预览 ${st.previewCount} 次`);
          if (st.downloadCount > 0) tipParts.push(`下载/打包 ${st.downloadCount} 次`);
          if (st.lastPeer) tipParts.push(`最近：${st.lastPeer}`);
          if (st.lastAt) tipParts.push(formatTime(st.lastAt));
          const pills = el('span', { className: 'file-access-pills', title: tipParts.join(' · ') });
          if (st.previewCount > 0) {
            pills.appendChild(el('span', { className: 'access-pill access-pill-preview', textContent: `👁 ${st.previewCount}` }));
          }
          if (st.downloadCount > 0) {
            pills.appendChild(el('span', { className: 'access-pill access-pill-download', textContent: `⬇ ${st.downloadCount}` }));
          }
          nameCell.appendChild(pills);
        }
      }

      frag.appendChild(el('div', { className: 'file-row' },
        el('label', { className: 'chk-wrap' }, chk),
        nameCell,
        el('span', { className: 'col-size hide-xs', textContent: entry.isDir ? '—' : formatBytes(entry.size) }),
        el('span', { className: 'col-time hide-sm', textContent: formatTime(entry.modTime) }),
        actions,
      ));
    }
    list.innerHTML = '';
    list.appendChild(frag);
    updateBatchBar();
  }

  async function confirmDeleteFiles(paths) {
    if (!paths.length) return;
    const label = paths.length === 1 ? `「${paths[0]}」` : `${paths.length} 个所选项目`;
    const ok = await openDialog({
      title: '确认删除宿主机文件',
      message: `即将从磁盘永久删除 ${label}，此操作无法撤销，是否继续？`,
      confirmText: '确认删除',
      danger: true,
    });
    if (!ok) return;
    for (const p of paths) {
      try {
        await apiFetch(`/api/files?path=${encodeURIComponent(p)}`, { method: 'DELETE' });
      } catch (err) {
        toast(`删除失败 (${p}): ${err.message}`, 'error');
      }
    }
    toast('删除完成', 'success');
    loadFiles(state.currentPath);
  }

  async function downloadBatchZip() {
    const paths = Array.from(state.selectedPaths);
    if (!paths.length) return;
    toast('正在流式打包下载...', 'success');
    try {
      const res = await fetch('/api/zip', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ paths }),
      });
      if (!res.ok) throw new Error(`打包失败 (${res.status})`);
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = el('a', { href: url, download: paths.length === 1 ? `${paths[0].split('/').pop()}.zip` : 'lanbeam-files.zip' });
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  // ---- Preview / Lightbox ----
  function openImageLightbox(att) {
    const idx = state.lightboxImages.findIndex((i) => i.relPath === att.relPath);
    state.lightboxIndex = idx;
    renderPreviewModal(att, idx >= 0 && state.lightboxImages.length > 1);
  }

  async function openFilePreview(att) {
    renderPreviewModal(att, false);
  }

  async function renderPreviewModal(att, showGalleryNav) {
    const modal = $('preview-modal');
    const body = $('preview-body');
    body.innerHTML = '';
    $('preview-title').textContent = att.name;
    $('preview-meta').textContent = att.size ? formatBytes(att.size) : '';
    $('preview-download-btn').href = downloadURL(att.relPath);
    $('preview-download-btn').setAttribute('download', att.name);
    $('preview-prev-btn').classList.toggle('hidden', !showGalleryNav);
    $('preview-next-btn').classList.toggle('hidden', !showGalleryNav);
    $('preview-copy-btn').classList.add('hidden');
    state.previewCopyText = '';

    modal.classList.remove('hidden');

    if (att.kind === 'image') {
      body.appendChild(el('img', { src: downloadURL(att.relPath, true), alt: att.name }));
    } else if (att.kind === 'video') {
      body.appendChild(el('video', { src: downloadURL(att.relPath, true), controls: true, autoplay: true }));
    } else if (att.kind === 'audio') {
      body.appendChild(el('audio', { src: downloadURL(att.relPath, true), controls: true, autoplay: true, style: 'width:100%' }));
    } else if (att.kind === 'pdf') {
      body.appendChild(el('iframe', { src: downloadURL(att.relPath, true), title: att.name }));
    } else {
      body.appendChild(el('div', { textContent: '加载预览中...' }));
      try {
        const data = await apiFetch(`/api/preview?path=${encodeURIComponent(att.relPath)}`);
        body.innerHTML = '';
        if (data.binary) {
          body.appendChild(el('div', { className: 'empty-state' },
            el('div', { className: 'empty-icon', textContent: '💾' }),
            el('p', { className: 'empty-title', textContent: '二进制文件不支持文本预览' }),
            el('p', { className: 'empty-desc', textContent: '请点击右上角「下载」保存到本地使用' }),
          ));
          return;
        }
        if (data.truncated) {
          body.appendChild(el('div', { className: 'preview-note', textContent: '文件较大，仅展示前 512 KB 内容；完整内容请点击下载' }));
        }
        state.previewCopyText = data.content || '';
        $('preview-copy-btn').classList.remove('hidden');
        body.appendChild(el('pre', { className: 'preview-code', textContent: data.content || '' }));
      } catch (err) {
        body.innerHTML = '';
        body.appendChild(el('div', { className: 'empty-state', textContent: err.message }));
      }
    }
  }

  // ---- Transfer Queue & Streaming Uploads ----
  function addTransfer(name, totalBytes, totalFiles = 1) {
    const task = {
      id: `${Date.now()}-${Math.random().toString(16).slice(2, 8)}`,
      name,
      totalBytes,
      loadedBytes: 0,
      totalFiles,
      doneFiles: 0,
      speed: 0,
      status: 'uploading', // uploading | done | error | canceled
      error: '',
      xhrs: new Set(),
      startTime: Date.now(),
      lastTime: Date.now(),
      lastLoaded: 0,
    };
    state.transfers.unshift(task);
    renderTransfers();
    return task;
  }

  function releasePreviewMedia() {
    const body = $('preview-body');
    if (body) {
      body.querySelectorAll('video, audio').forEach((media) => {
        try {
          media.pause();
          media.removeAttribute('src');
          media.load();
        } catch {}
      });
      body.querySelectorAll('iframe').forEach((frame) => {
        try { frame.src = 'about:blank'; } catch {}
      });
      body.innerHTML = '';
    }
    state.previewCopyText = '';
  }

  function renderTransfers() {
    if (state.transferRenderTimer) {
      clearTimeout(state.transferRenderTimer);
      state.transferRenderTimer = null;
    }
    state.lastTransferRenderAt = Date.now();
    const panel = $('transfer-panel');
    if (state.transfers.length === 0) {
      panel.classList.add('hidden');
      return;
    }
    panel.classList.remove('hidden');
    const activeCount = state.transfers.filter((t) => t.status === 'uploading').length;
    $('transfer-summary').textContent = activeCount > 0 ? `正在传输 (${activeCount})` : `传输完成 (${state.transfers.length})`;
    const list = $('transfer-list');
    list.classList.toggle('hidden', state.transferCollapsed);
    $('transfer-toggle').textContent = state.transferCollapsed ? '+' : '−';
    list.innerHTML = '';

    for (const t of state.transfers) {
      const pct = t.totalBytes > 0 ? Math.min(100, Math.round((t.loadedBytes / t.totalBytes) * 100)) : (t.status === 'done' ? 100 : 0);
      let statText = '';
      if (t.status === 'uploading') {
        const prefix = t.totalFiles > 1 ? `${t.doneFiles}/${t.totalFiles} · ` : '';
        const spd = t.speed > 0 ? ` · ${formatBytes(t.speed)}/s` : '';
        statText = `${prefix}${pct}%${spd}`;
      } else if (t.status === 'done') {
        statText = '已完成';
      } else if (t.status === 'canceled') {
        statText = '已取消';
      } else {
        statText = t.error || '失败';
      }

      const rightCtrl = t.status === 'uploading'
        ? el('button', {
            className: 'btn btn-xs btn-ghost',
            textContent: '取消',
            onClick: () => cancelTransfer(t),
          })
        : el('span', { className: 'transfer-stats', textContent: statText });

      const item = el('div', { className: 'transfer-item' },
        el('div', { className: 'transfer-row' },
          el('span', { className: 'transfer-name', textContent: t.name, title: t.name }),
          rightCtrl,
        ),
        el('div', { className: 'progress-track' },
          el('div', {
            className: `progress-fill ${t.status === 'done' ? 'done' : ''} ${t.status === 'error' || t.status === 'canceled' ? 'error' : ''}`,
            style: `width:${pct}%`,
          }),
        ),
        t.status === 'uploading' ? el('div', { className: 'transfer-stats', textContent: statText }) : null,
      );
      list.appendChild(item);
    }
  }

  function cancelTransfer(task) {
    task.status = 'canceled';
    for (const xhr of task.xhrs) {
      try { xhr.abort(); } catch {}
    }
    task.xhrs.clear();
    renderTransfers();
  }

  function putRawFile(url, file, task, onProgress) {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      task.xhrs.add(xhr);
      xhr.open('PUT', url, true);
      xhr.setRequestHeader('Content-Type', file.type || 'application/octet-stream');

      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable) onProgress(ev.loaded);
      };
      xhr.onload = () => {
        task.xhrs.delete(xhr);
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(JSON.parse(xhr.responseText || '{}'));
        } else if (xhr.status === 401) {
          showAuthScreen();
          reject(new Error('需要口令认证'));
        } else {
          let parsed = null;
          try { parsed = JSON.parse(xhr.responseText); } catch {}
          if (isHostPausedError(xhr.status, parsed) && !(state.info && state.info.hostMode)) {
            showPausedScreen(parsed.error);
          }
          const msg = (parsed && parsed.error) ? parsed.error : `HTTP ${xhr.status}`;
          reject(new Error(msg));
        }
      };
      xhr.onerror = () => {
        task.xhrs.delete(xhr);
        reject(new Error('网络中断'));
      };
      xhr.onabort = () => {
        task.xhrs.delete(xhr);
        reject(new Error('已取消'));
      };
      xhr.send(file);
    });
  }

  function updateTaskSpeed(task, totalLoaded) {
    const now = Date.now();
    task.loadedBytes = totalLoaded;
    const dt = (now - task.lastTime) / 1000;
    if (dt >= 0.3) {
      task.speed = Math.max(0, (totalLoaded - task.lastLoaded) / dt);
      task.lastTime = now;
      task.lastLoaded = totalLoaded;
    }
    const elapsed = now - state.lastTransferRenderAt;
    if (elapsed >= 120) {
      renderTransfers();
    } else if (!state.transferRenderTimer) {
      state.transferRenderTimer = setTimeout(() => {
        state.transferRenderTimer = null;
        renderTransfers();
      }, 120 - elapsed);
    }
  }

  async function uploadSingleFiles(fileList, target) {
    if (state.info && state.info.readOnly) return;
    if (target === 'dir' && isDirInteractionBlocked()) {
      toast('宿主机已暂停共享目录', 'error');
      return;
    }
    const files = Array.from(fileList || []);
    if (!files.length) return;
    const dir = target === 'dir' ? state.currentPath : '';

    for (const file of files) {
      const task = addTransfer(file.name, file.size, 1);
      const q = new URLSearchParams({
        target,
        dir,
        name: file.name,
        sender: state.deviceName,
        announce: target === 'stream' ? '1' : '0',
      });
      try {
        await putRawFile(`/api/upload/raw?${q.toString()}`, file, task, (loaded) => {
          updateTaskSpeed(task, loaded);
        });
        task.loadedBytes = task.totalBytes;
        task.doneFiles = 1;
        task.status = 'done';
        renderTransfers();
      } catch (err) {
        if (task.status !== 'canceled') {
          task.status = 'error';
          task.error = err.message;
          renderTransfers();
          toast(`${file.name} 上传失败: ${err.message}`, 'error');
        }
      }
    }
  }

  async function uploadFolderTree(folderName, items, target) {
    // items: Array<{ relPath: string, file: File }> (relPath relative to folderName root)
    if (state.info && state.info.readOnly) return;
    if (target === 'dir' && isDirInteractionBlocked()) {
      toast('宿主机已暂停共享目录', 'error');
      return;
    }
    if (!items.length) {
      toast('文件夹为空', 'error');
      return;
    }
    const totalBytes = items.reduce((sum, it) => sum + (it.file.size || 0), 0);
    const task = addTransfer(`📁 ${folderName}`, totalBytes, items.length);
    const dir = target === 'dir' ? state.currentPath : '';

    try {
      const initRes = await apiFetch('/api/upload/folder/init', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ folderName, target, dir }),
      });
      const rootRelPath = initRes.rootRelPath;

      // Track per-file loaded bytes for accurate aggregate progress
      const loadedMap = new Array(items.length).fill(0);
      const concurrency = 3;
      let nextIdx = 0;

      const worker = async () => {
        while (true) {
          if (task.status === 'canceled') return;
          const idx = nextIdx++;
          if (idx >= items.length) return;
          const it = items[idx];
          const uploadPath = `${rootRelPath}/${it.relPath}`;
          const q = new URLSearchParams({
            exact: '1',
            announce: '0',
            path: uploadPath,
            sender: state.deviceName,
          });
          await putRawFile(`/api/upload/raw?${q.toString()}`, it.file, task, (loaded) => {
            loadedMap[idx] = loaded;
            const sum = loadedMap.reduce((a, b) => a + b, 0);
            updateTaskSpeed(task, sum);
          });
          loadedMap[idx] = it.file.size;
          task.doneFiles++;
          updateTaskSpeed(task, loadedMap.reduce((a, b) => a + b, 0));
        }
      };

      await Promise.all(Array.from({ length: Math.min(concurrency, items.length) }, () => worker()));
      if (task.status === 'canceled') return;

      await apiFetch('/api/upload/folder/complete', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ rootRelPath, sender: state.deviceName, target }),
      });
      task.loadedBytes = task.totalBytes;
      task.status = 'done';
      renderTransfers();
      toast(`文件夹「${initRes.folderName}」上传完成`, 'success');
    } catch (err) {
      if (task.status !== 'canceled') {
        task.status = 'error';
        task.error = err.message;
        renderTransfers();
        toast(`文件夹上传失败: ${err.message}`, 'error');
      }
    }
  }

  function handleWebkitDirectoryInput(fileList, target) {
    const files = Array.from(fileList || []);
    if (!files.length) return;
    const groups = new Map();
    for (const file of files) {
      const rp = (file.webkitRelativePath || file.name).replace(/\\/g, '/');
      const slashIdx = rp.indexOf('/');
      const rootName = slashIdx > 0 ? rp.slice(0, slashIdx) : 'folder';
      const innerPath = slashIdx > 0 ? rp.slice(slashIdx + 1) : file.name;
      if (!groups.has(rootName)) groups.set(rootName, []);
      groups.get(rootName).push({ relPath: innerPath, file });
    }
    for (const [rootName, items] of groups.entries()) {
      uploadFolderTree(rootName, items, target);
    }
  }

  // Recursive drag-and-drop scanner (loops readEntries until empty to avoid 100-item Chromium cap)
  function readAllEntries(dirReader) {
    return new Promise((resolve, reject) => {
      const all = [];
      const readBatch = () => {
        dirReader.readEntries((entries) => {
          if (!entries || entries.length === 0) {
            resolve(all);
          } else {
            all.push(...entries);
            readBatch();
          }
        }, reject);
      };
      readBatch();
    });
  }

  function entryToFile(fileEntry) {
    return new Promise((resolve, reject) => fileEntry.file(resolve, reject));
  }

  async function scanDirEntry(dirEntry, prefix = '') {
    const reader = dirEntry.createReader();
    const entries = await readAllEntries(reader);
    const out = [];
    for (const entry of entries) {
      const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
      if (entry.isFile) {
        const file = await entryToFile(entry);
        out.push({ relPath: rel, file });
      } else if (entry.isDirectory) {
        const nested = await scanDirEntry(entry, rel);
        out.push(...nested);
      }
    }
    return out;
  }

  async function handleDropDataTransfer(dt, target) {
    if (state.info && state.info.readOnly) return;
    const dtItems = dt.items;
    if (dtItems && dtItems.length > 0 && typeof dtItems[0].webkitGetAsEntry === 'function') {
      const entries = [];
      for (let i = 0; i < dtItems.length; i++) {
        const e = dtItems[i].webkitGetAsEntry();
        if (e) entries.push(e);
      }
      const looseFiles = [];
      for (const entry of entries) {
        if (entry.isFile) {
          looseFiles.push(await entryToFile(entry));
        } else if (entry.isDirectory) {
          const items = await scanDirEntry(entry);
          uploadFolderTree(entry.name, items, target);
        }
      }
      if (looseFiles.length > 0) uploadSingleFiles(looseFiles, target);
    } else if (dt.files && dt.files.length > 0) {
      uploadSingleFiles(dt.files, target);
    }
  }

  // ---- QR Modal ----
  function openQRModal() {
    const urls = (state.info && state.info.urls) ? state.info.urls : [{ url: window.location.origin, interface: 'current', virtual: false, primary: true }];
    const sel = $('qr-url-select');
    sel.innerHTML = '';
    for (const u of urls) {
      const label = `${u.url} (${u.interface}${u.virtual ? ' · 虚拟网卡' : ''}${u.primary ? ' · 推荐' : ''})`;
      sel.appendChild(el('option', { value: u.url, textContent: label }));
    }
    const updateQR = () => {
      const url = sel.value || window.location.origin;
      $('qr-url-input').value = url;
      const pinFlag = (state.info && state.info.authRequired) ? ' -H "X-LanBeam-Pin: <PIN>"' : '';
      $('curl-upload-cmd').textContent = `curl${pinFlag} -F "file=@app.exe" ${url}/api/upload`;
      $('curl-msg-cmd').textContent = `curl${pinFlag} -d "你好" ${url}/api/messages`;
      fetch(`/api/qr?url=${encodeURIComponent(url)}`)
        .then((r) => r.text())
        .then((svg) => { $('qr-svg-wrap').innerHTML = svg; })
        .catch(() => { $('qr-svg-wrap').textContent = '二维码加载失败'; });
    };
    sel.onchange = updateQR;
    updateQR();

    const fwAlert = $('qr-fw-alert');
    fwAlert.innerHTML = '';
    const fw = state.info && state.info.firewall;
    if (fw && fw.blocked) {
      fwAlert.classList.remove('hidden');
      fwAlert.appendChild(el('div', { className: 'fw-alert-title', textContent: '⚠ 检测到本机防火墙可能拦截局域网访问' }));
      if (fw.reason) fwAlert.appendChild(el('div', { textContent: fw.reason }));
      const fixCmd = (fw.fixCommands && fw.fixCommands[0]) ? fw.fixCommands[0] : 'lanbeam --allow-firewall';
      fwAlert.appendChild(el('div', { className: 'curl-cmd-row' },
        el('code', { textContent: fixCmd }),
        el('button', {
          className: 'btn btn-xs btn-secondary',
          textContent: '复制',
          onClick: () => copyText(fixCmd),
        }),
      ));
    } else {
      fwAlert.classList.add('hidden');
    }

    $('qr-modal').classList.remove('hidden');
  }

  // ---- Local Host Control Bar & Persistent QR Panel ----
  function syncHostQrLayout() {
    const ws = $('workspace');
    const isHost = !!(state.info && state.info.hostMode);
    ws.classList.toggle('host-mode', isHost);
    ws.classList.toggle('qr-collapsed', isHost && state.hostQrCollapsed);
    $('host-bar').classList.toggle('hidden', !isHost);
    $('host-qr-panel').classList.toggle('hidden', !isHost || state.hostQrCollapsed);
    $('host-qr-toggle-btn').textContent = state.hostQrCollapsed ? '显示二维码' : '收起二维码';
  }

  function renderHostStatus(st) {
    if (!st) return;
    state.hostStatus = st;
    if (state.info) {
      state.info.readOnly = st.readOnly;
      state.info.allowDelete = st.allowDelete;
      state.info.persist = st.persist;
      state.info.inboxDir = st.inboxDir;
      state.info.authRequired = !!st.pin;
      state.info.urls = st.urls || [];
      state.info.firewall = st.firewall || {};
      state.info.paused = !!st.paused;
      state.info.dirPaused = !!st.dirPaused;
      applyModeUI(state.info);
    }

    syncHostQrLayout();
    const pill = $('host-state-pill');
    pill.classList.toggle('paused', !!st.paused);
    pill.classList.toggle('dir-paused', !st.paused && !!st.dirPaused);
    $('host-state-text').textContent = st.paused ? '服务已暂停' : (st.dirPaused ? '仅实时收发' : '共享中');
    const dirPauseBtn = $('host-dir-pause-btn');
    dirPauseBtn.textContent = st.dirPaused ? '恢复目录' : '暂停目录';
    dirPauseBtn.className = `btn btn-xs ${st.dirPaused ? 'btn-primary' : 'btn-secondary'}`;
    const pauseBtn = $('host-pause-btn');
    pauseBtn.textContent = st.paused ? '恢复全部' : '暂停全部';
    pauseBtn.className = `btn btn-xs ${st.paused ? 'btn-primary' : 'btn-secondary'}`;

    const dirNode = $('host-root-dir');
    dirNode.textContent = st.rootDir || '-';
    dirNode.title = st.rootDir || '';

    $('host-open-dir-btn').classList.toggle('hidden', !st.canOpenFolder);
    const fwBlocked = !!(st.firewall && st.firewall.blocked);
    $('host-fw-btn').classList.toggle('hidden', !fwBlocked || !st.canAllowFirewall);

    const fwNote = $('host-qr-fw-note');
    if (fwBlocked) {
      fwNote.classList.remove('hidden');
      fwNote.textContent = st.firewall.reason || '检测到防火墙可能拦截局域网访问，请点击上方「一键放行」。';
    } else {
      fwNote.classList.add('hidden');
      fwNote.textContent = '';
    }

    const pinBox = $('host-pin-box');
    if (st.pin) {
      pinBox.classList.remove('hidden');
      $('host-pin-value').textContent = state.hostPinVisible ? st.pin : '••••';
      $('host-pin-toggle-btn').textContent = state.hostPinVisible ? '隐藏' : '显示';
    } else {
      pinBox.classList.add('hidden');
    }

    const urls = (st.urls && st.urls.length > 0) ? st.urls : [{ url: st.primaryUrl || window.location.origin, interface: 'local', virtual: false, primary: true }];
    const sel = $('host-qr-url-select');
    const prevVal = sel.value;
    sel.innerHTML = '';
    for (const u of urls) {
      const label = `${u.url} (${u.interface}${u.virtual ? ' · 虚拟' : ''}${u.primary ? ' · 推荐' : ''})`;
      sel.appendChild(el('option', { value: u.url, textContent: label }));
    }
    if (prevVal && urls.some((u) => u.url === prevVal)) {
      sel.value = prevVal;
    }
    updateHostQRImage();
  }

  function updateHostQRImage() {
    const sel = $('host-qr-url-select');
    const url = sel.value || (state.hostStatus && state.hostStatus.primaryUrl) || window.location.origin;
    $('host-qr-url-input').value = url;
    const wrap = $('host-qr-svg-wrap');
    if (state.lastHostQRUrl === url && wrap.childElementCount > 0) {
      return;
    }
    fetch(`/api/qr?url=${encodeURIComponent(url)}`)
      .then((r) => (r.ok ? r.text() : Promise.reject(new Error('QR load failed'))))
      .then((svg) => {
        wrap.innerHTML = svg;
        state.lastHostQRUrl = url;
      })
      .catch(() => {
        state.lastHostQRUrl = '';
        wrap.textContent = '二维码加载失败';
      });
  }

  async function loadHostStatus() {
    try {
      const st = await apiFetch('/api/host/status');
      renderHostStatus(st);
    } catch (err) {
      toast('读取宿主机状态失败: ' + err.message, 'error');
    }
  }

  function setHostSettingsPinVisible(visible) {
    const input = $('hs-pin');
    const btn = $('hs-pin-toggle-btn');
    if (input) input.type = visible ? 'text' : 'password';
    if (btn) {
      btn.textContent = visible ? '隐藏' : '显示';
      btn.setAttribute('aria-pressed', visible ? 'true' : 'false');
    }
  }

  function openHostSettingsModal() {
    const st = state.hostStatus;
    if (!st) return;
    $('hs-port').value = String(st.port || 7010);
    $('hs-inbox').value = st.inboxDir || '';
    $('hs-pin').value = st.pin || '';
    setHostSettingsPinVisible(false);
    $('hs-readonly').checked = !!st.readOnly;
    $('hs-allow-delete').checked = !!st.allowDelete;
    $('hs-persist').checked = !!st.persist;
    const idleEnabled = st.trayIdleAutoPause !== false;
    $('hs-tray-idle-auto-pause').checked = idleEnabled;
    $('hs-tray-idle-minutes').value = String(st.trayIdleMinutes || 10);
    $('hs-tray-idle-minutes').disabled = !idleEnabled;
    $('host-settings-modal').classList.remove('hidden');
  }

  function updateAccessBadge() {
    const badge = $('host-access-badge');
    if (!badge) return;
    const count = state.unreadAccessCount;
    badge.textContent = count > 99 ? '99+' : String(count);
    badge.classList.toggle('hidden', count <= 0);
  }

  function accessActionMeta(action) {
    switch (action) {
      case 'download': return { label: '下载', verb: '下载了', cls: 'download', icon: '⬇' };
      case 'zip': return { label: '打包', verb: '打包下载了', cls: 'zip', icon: '📦' };
      default: return { label: '预览', verb: '预览了', cls: 'preview', icon: '👁' };
    }
  }

  function renderHostAccessModal() {
    const list = $('host-access-list');
    const summary = $('host-access-summary');
    if (!list || !summary) return;

    const filter = state.accessFilter || 'all';
    const filtered = state.accessLogs.filter((item) => {
      if (filter === 'download') return item.action === 'download' || item.action === 'zip';
      if (filter === 'preview') return item.action === 'preview';
      return true;
    });
    summary.textContent = filter === 'all'
      ? `共 ${state.accessLogs.length} 条记录`
      : `当前筛选 ${filtered.length} / ${state.accessLogs.length} 条`;

    list.innerHTML = '';
    if (filtered.length === 0) {
      list.appendChild(el('div', { className: 'empty-state' },
        el('div', { className: 'empty-icon', textContent: '👀' }),
        el('p', { className: 'empty-title', textContent: state.accessLogs.length === 0 ? '暂无远端访问记录' : '当前筛选下无记录' }),
        el('p', { className: 'empty-desc', textContent: '远端设备预览、下载或打包下载共享目录文件时，这里会实时记录' }),
      ));
      return;
    }

    const frag = document.createDocumentFragment();
    for (const item of filtered) {
      const meta = accessActionMeta(item.action);
      const peerText = item.peerName
        ? (item.peerIP ? `${item.peerName} (${item.peerIP})` : item.peerName)
        : (item.peerIP || '未知设备');
      const pathText = item.paths && item.paths.length > 1
        ? `包含：${item.paths.join('、')}`
        : (item.path || '');
      const main = el('div', { className: 'access-main' },
        el('div', { className: 'access-name', textContent: item.name || item.path || '共享根目录', title: item.name || item.path || '' }),
      );
      if (pathText && pathText !== item.name) {
        main.appendChild(el('div', { className: 'access-path', textContent: pathText, title: pathText }));
      }
      const metaRow = el('div', { className: 'access-meta' },
        el('span', { textContent: peerText }),
      );
      if (item.size > 0) metaRow.appendChild(el('span', { textContent: formatBytes(item.size) }));
      if (item.createdAt) metaRow.appendChild(el('span', { textContent: formatTime(item.createdAt) }));
      main.appendChild(metaRow);

      frag.appendChild(el('div', { className: 'access-item' },
        el('span', { className: `access-action-tag ${meta.cls}`, textContent: `${meta.icon} ${meta.label}` }),
        main,
      ));
    }
    list.appendChild(frag);
  }

  async function loadHostAccessLogs() {
    if (!(state.info && state.info.hostMode)) return;
    try {
      const data = await apiFetch('/api/host/access-logs');
      state.accessLogs = (data && data.logs) ? data.logs : [];
      state.accessStats = (data && data.stats) ? data.stats : {};
      renderFiles(state.lastDirTotals.dirs, state.lastDirTotals.files);
      if (!$('host-access-modal').classList.contains('hidden')) {
        renderHostAccessModal();
      }
    } catch {
      // Non-fatal: keep UI responsive if host endpoint is temporarily unavailable
    }
  }

  function openAboutModal() {
    const verEl = $('about-version');
    if (verEl) {
      const ver = (state.info && state.info.version) ? `v${state.info.version}` : 'v1.1.0';
      verEl.textContent = ver;
    }
    $('about-modal').classList.remove('hidden');
  }

  async function openHostAccessModal() {
    state.unreadAccessCount = 0;
    updateAccessBadge();
    $('host-access-modal').classList.remove('hidden');
    renderHostAccessModal();
    await loadHostAccessLogs();
  }

  async function reloadAfterHostConfig(prevRootDir) {
    if (state.hostStatus && state.hostStatus.rootDir !== prevRootDir) {
      state.currentPath = '';
      state.selectedPaths.clear();
      state.unreadAccessCount = 0;
      updateAccessBadge();
    }
    const tasks = [loadMessages(), loadFiles(state.currentPath)];
    if (state.info && state.info.hostMode) {
      tasks.push(loadHostAccessLogs());
    }
    await Promise.all(tasks);
    connectSSE();
  }

  // ---- Event Wiring ----
  function bindEvents() {
    // Auth
    $('auth-form').addEventListener('submit', async (ev) => {
      ev.preventDefault();
      const pin = $('auth-pin-input').value;
      const errNode = $('auth-error');
      errNode.classList.add('hidden');
      try {
        const res = await fetch('/api/auth', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ pin }),
        });
        if (res.status === 503) {
          let data = null;
          try { data = await res.json(); } catch {}
          if (isHostPausedError(503, data)) {
            showPausedScreen(data && data.error);
            return;
          }
        }
        if (!res.ok) {
          errNode.textContent = '口令错误，请重试';
          errNode.classList.remove('hidden');
          return;
        }
        $('auth-pin-input').value = '';
        await bootstrap();
      } catch (err) {
        errNode.textContent = err.message;
        errNode.classList.remove('hidden');
      }
    });

    $('logout-btn').addEventListener('click', async () => {
      await fetch('/api/logout', { method: 'POST' });
      showAuthScreen();
    });

    // Peers popover
    $('peers-btn').addEventListener('click', (ev) => {
      ev.stopPropagation();
      $('peers-popover').classList.toggle('hidden');
    });
    document.addEventListener('click', (ev) => {
      if (!$('peers-popover').contains(ev.target)) {
        $('peers-popover').classList.add('hidden');
      }
    });

    // Device rename
    $('device-btn').addEventListener('click', async () => {
      const next = await openDialog({
        title: '设置设备昵称',
        message: '该昵称将同步展示给局域网内的其他终端',
        inputDefault: state.deviceName,
        placeholder: '例如：张三的电脑',
      });
      if (!next || !next.trim()) return;
      state.deviceName = next.trim().slice(0, 64);
      localStorage.setItem('lanbeam_device_name', state.deviceName);
      $('device-name-label').textContent = state.deviceName;
      if (state.clientId) {
        apiFetch('/api/peer', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ clientId: state.clientId, name: state.deviceName }),
        }).catch(() => {});
      }
    });

    // QR Modal
    $('qr-btn').addEventListener('click', openQRModal);
    $('btn-copy-url').addEventListener('click', () => copyText($('qr-url-input').value));
    $('btn-copy-curl-upload').addEventListener('click', () => copyText($('curl-upload-cmd').textContent));
    $('btn-copy-curl-msg').addEventListener('click', () => copyText($('curl-msg-cmd').textContent));

    // Local host controls
    $('host-qr-url-select').addEventListener('change', updateHostQRImage);
    $('host-btn-copy-url').addEventListener('click', () => copyText($('host-qr-url-input').value));
    $('host-qr-toggle-btn').addEventListener('click', () => {
      state.hostQrCollapsed = !state.hostQrCollapsed;
      localStorage.setItem('lanbeam_host_qr_collapsed', state.hostQrCollapsed ? '1' : '0');
      syncHostQrLayout();
    });
    $('host-pin-toggle-btn').addEventListener('click', () => {
      state.hostPinVisible = !state.hostPinVisible;
      if (state.hostStatus) renderHostStatus(state.hostStatus);
    });
    $('host-qr-refresh-btn').addEventListener('click', async () => {
      try {
        const res = await apiFetch('/api/host/refresh-network', { method: 'POST' });
        renderHostStatus(res.status);
        toast('已刷新局域网地址与防火墙状态', 'success');
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    $('host-pick-dir-btn').addEventListener('click', async () => {
      const prevRoot = state.hostStatus ? state.hostStatus.rootDir : '';
      if (state.hostStatus && state.hostStatus.canPickFolder) {
        try {
          const res = await apiFetch('/api/host/pick-folder', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ apply: true }),
          });
          if (res.canceled || !res.status) return;
          renderHostStatus(res.status);
          await reloadAfterHostConfig(prevRoot);
          toast('已切换共享目录', 'success');
        } catch (err) {
          toast(err.message, 'error');
        }
        return;
      }
      const nextDir = await openDialog({
        title: '更换共享目录',
        message: '请输入宿主机上的本地文件夹绝对路径：',
        inputDefault: prevRoot,
        placeholder: '例如：D:\\Share',
        confirmText: '切换',
      });
      if (!nextDir || !nextDir.trim()) return;
      try {
        const res = await apiFetch('/api/host/config', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ rootDir: nextDir.trim() }),
        });
        renderHostStatus(res.status);
        await reloadAfterHostConfig(prevRoot);
        toast('已切换共享目录', 'success');
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    $('host-open-dir-btn').addEventListener('click', async () => {
      try {
        await apiFetch('/api/host/open-folder', { method: 'POST' });
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    $('host-browser-btn').addEventListener('click', async () => {
      try {
        await apiFetch('/api/host/open-browser', { method: 'POST' });
        toast('已在默认浏览器中打开', 'success');
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    async function toggleDirPause() {
      const nextPaused = !(state.hostStatus && state.hostStatus.dirPaused);
      try {
        const res = await apiFetch('/api/host/dir-pause', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ paused: nextPaused }),
        });
        renderHostStatus(res.status);
        renderMessages(false);
        toast(nextPaused ? '已暂停共享目录（实时收发流不受影响）' : '已恢复共享目录', 'success');
      } catch (err) {
        toast(err.message, 'error');
      }
    }
    $('host-dir-pause-btn').addEventListener('click', toggleDirPause);
    $('pane-dir-pause-btn').addEventListener('click', toggleDirPause);
    $('btn-resume-dir-inline').addEventListener('click', toggleDirPause);
    $('host-pause-btn').addEventListener('click', async () => {
      const nextPaused = !(state.hostStatus && state.hostStatus.paused);
      try {
        const res = await apiFetch('/api/host/pause', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ paused: nextPaused }),
        });
        renderHostStatus(res.status);
        toast(nextPaused ? '已暂停全部局域网访问' : '已恢复局域网共享', 'success');
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    $('host-fw-btn').addEventListener('click', async () => {
      const btn = $('host-fw-btn');
      btn.disabled = true;
      try {
        const res = await apiFetch('/api/host/firewall/allow', { method: 'POST' });
        renderHostStatus(res.status);
        if (res.status && res.status.firewall && !res.status.firewall.blocked) {
          toast('防火墙放行成功，手机现在可直接访问', 'success');
        } else {
          toast('规则已更新，若仍拦截请检查安全软件', 'error');
        }
      } catch (err) {
        toast(err.message, 'error');
      } finally {
        btn.disabled = false;
      }
    });
    $('host-access-btn').addEventListener('click', openHostAccessModal);
    $('about-btn').addEventListener('click', openAboutModal);
    $('about-copy-info-btn').addEventListener('click', () => {
      const ver = (state.info && state.info.version) ? `v${state.info.version}` : 'v1.1.0';
      copyText(`LanBeam ${ver} · Developed by BailiCode · https://github.com/bailicode/lan-beam`);
    });
    document.addEventListener('click', (ev) => {
      const link = ev.target && ev.target.closest ? ev.target.closest('[data-external-link="1"]') : null;
      if (!link || !(state.info && state.info.hostMode)) return;
      ev.preventDefault();
      const targetURL = link.getAttribute('href') || link.href;
      apiFetch('/api/host/open-external', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: targetURL }),
      }).catch(() => {
        window.open(targetURL, '_blank', 'noopener,noreferrer');
      });
    });
    $('host-access-clear-btn').addEventListener('click', async () => {
      try {
        await apiFetch('/api/host/access-logs', { method: 'DELETE' });
        state.accessLogs = [];
        state.accessStats = {};
        state.unreadAccessCount = 0;
        updateAccessBadge();
        renderHostAccessModal();
        renderFiles(state.lastDirTotals.dirs, state.lastDirTotals.files);
        toast('已清空文件访问记录', 'success');
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    document.querySelectorAll('.access-filter-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        state.accessFilter = btn.dataset.accessFilter || 'all';
        document.querySelectorAll('.access-filter-btn').forEach((other) => {
          const active = other === btn;
          other.classList.toggle('active', active);
          other.classList.toggle('btn-primary', active);
          other.classList.toggle('btn-ghost', !active);
        });
        renderHostAccessModal();
      });
    });
    $('host-settings-btn').addEventListener('click', openHostSettingsModal);
    $('hs-pin-toggle-btn').addEventListener('click', () => {
      setHostSettingsPinVisible($('hs-pin').type === 'password');
    });
    $('btn-toggle-sensitive').addEventListener('click', () => {
      setComposerSensitive(!state.composerSensitive);
    });
    $('hs-tray-idle-auto-pause').addEventListener('change', (ev) => {
      $('hs-tray-idle-minutes').disabled = !ev.target.checked;
    });
    $('host-settings-form').addEventListener('submit', async (ev) => {
      ev.preventDefault();
      const prevRoot = state.hostStatus ? state.hostStatus.rootDir : '';
      const portNum = parseInt($('hs-port').value, 10);
      if (Number.isNaN(portNum) || portNum < 0 || portNum > 65535) {
        toast('端口范围须为 0~65535', 'error');
        return;
      }
      const trayIdleAutoPause = $('hs-tray-idle-auto-pause').checked;
      const trayIdleMinutes = parseInt($('hs-tray-idle-minutes').value, 10);
      if (Number.isNaN(trayIdleMinutes) || trayIdleMinutes < 1 || trayIdleMinutes > 1440) {
        toast('空闲暂停时长须为 1~1440 分钟', 'error');
        return;
      }
      const patch = {
        port: portNum,
        inboxDir: $('hs-inbox').value.trim(),
        pin: $('hs-pin').value,
        readOnly: $('hs-readonly').checked,
        allowDelete: $('hs-allow-delete').checked,
        persist: $('hs-persist').checked,
        trayIdleAutoPause,
        trayIdleMinutes,
      };
      try {
        const res = await apiFetch('/api/host/config', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(patch),
        });
        setHostSettingsPinVisible(false);
        $('host-settings-modal').classList.add('hidden');
        if (res.portChanged && res.bootstrapUrl) {
          toast(`已切换至新端口 ${res.status.port}，正在跳转...`, 'success');
          setTimeout(() => { window.location.href = res.bootstrapUrl; }, 200);
          return;
        }
        renderHostStatus(res.status);
        await reloadAfterHostConfig(prevRoot);
        toast('设置已保存并立即生效', 'success');
      } catch (err) {
        toast(err.message, 'error');
      }
    });

    // Mobile tabs
    $('tab-stream').addEventListener('click', () => switchTab('stream'));
    $('tab-files').addEventListener('click', () => switchTab('files'));

    // Desktop expand/restore panes
    document.querySelectorAll('.expand-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        const target = btn.dataset.expand;
        const ws = $('workspace');
        if (state.expandedPane === target) {
          state.expandedPane = '';
          ws.classList.remove('expand-stream', 'expand-files');
        } else {
          state.expandedPane = target;
          ws.classList.remove('expand-stream', 'expand-files');
          ws.classList.add(target === 'stream' ? 'expand-stream' : 'expand-files');
        }
      });
    });

    // Stream composer
    let isMsgComposing = false;
    $('btn-send').addEventListener('click', sendTextMessage);
    $('msg-input').addEventListener('input', autoResizeTextarea);
    $('msg-input').addEventListener('compositionstart', () => { isMsgComposing = true; });
    $('msg-input').addEventListener('compositionend', () => { isMsgComposing = false; });
    $('msg-input').addEventListener('keydown', (ev) => {
      if (shouldSendOnKeydown(ev, isMsgComposing)) {
        ev.preventDefault();
        sendTextMessage();
      }
    });

    // Host paused overlay retry & visibility resume check
    $('paused-retry-btn').addEventListener('click', () => checkHostResumed(true));
    document.addEventListener('visibilitychange', () => {
      if (document.visibilityState === 'visible' && state.isPausedOverlay) {
        checkHostResumed(false);
      }
    });

    $('clear-stream-btn').addEventListener('click', async () => {
      const ok = await openDialog({
        title: '清空消息流记录',
        message: '仅清空实时流中的消息卡片，已落盘到磁盘的文件不会被删除。是否继续？',
        confirmText: '清空记录',
        danger: true,
      });
      if (!ok) return;
      try {
        await apiFetch('/api/messages', { method: 'DELETE' });
      } catch (err) {
        toast(err.message, 'error');
      }
    });

    // Hidden file pickers
    $('btn-pick-files').addEventListener('click', () => $('input-stream-files').click());
    $('btn-pick-images').addEventListener('click', () => $('input-stream-images').click());
    $('btn-pick-folder').addEventListener('click', () => $('input-stream-folder').click());
    $('btn-dir-upload-file').addEventListener('click', () => $('input-dir-files').click());
    $('btn-dir-upload-folder').addEventListener('click', () => $('input-dir-folder').click());

    $('input-stream-files').addEventListener('change', (ev) => {
      uploadSingleFiles(ev.target.files, 'stream');
      ev.target.value = '';
    });
    $('input-stream-images').addEventListener('change', (ev) => {
      uploadSingleFiles(ev.target.files, 'stream');
      ev.target.value = '';
    });
    $('input-stream-folder').addEventListener('change', (ev) => {
      handleWebkitDirectoryInput(ev.target.files, 'stream');
      ev.target.value = '';
    });
    $('input-dir-files').addEventListener('change', (ev) => {
      uploadSingleFiles(ev.target.files, 'dir');
      ev.target.value = '';
    });
    $('input-dir-folder').addEventListener('change', (ev) => {
      handleWebkitDirectoryInput(ev.target.files, 'dir');
      ev.target.value = '';
    });

    // Global clipboard screenshot paste (Ctrl+V / Cmd+V)
    document.addEventListener('paste', (ev) => {
      if (state.info && state.info.readOnly) return;
      if (!$('auth-screen').classList.contains('hidden')) return;
      const items = ev.clipboardData && ev.clipboardData.items;
      if (!items) return;
      const files = [];
      for (let i = 0; i < items.length; i++) {
        if (items[i].kind === 'file') {
          const f = items[i].getAsFile();
          if (f) {
            // Give pasted screenshots a friendly timestamped name
            let named = f;
            if (!f.name || f.name === 'image.png') {
              const ext = (f.type.split('/')[1] || 'png').replace('jpeg', 'jpg');
              const d = new Date();
              const stamp = `${d.getFullYear()}${String(d.getMonth() + 1).padStart(2, '0')}${String(d.getDate()).padStart(2, '0')}_${String(d.getHours()).padStart(2, '0')}${String(d.getMinutes()).padStart(2, '0')}${String(d.getSeconds()).padStart(2, '0')}`;
              named = new File([f], `screenshot_${stamp}.${ext}`, { type: f.type });
            }
            files.push(named);
          }
        }
      }
      if (files.length > 0) {
        ev.preventDefault();
        const target = (isMobileViewport() && state.activeTab === 'files' && !isDirInteractionBlocked()) ? 'dir' : 'stream';
        uploadSingleFiles(files, target);
      }
    });

    // Drag & Drop per pane
    [
      { paneId: 'pane-stream', maskId: 'stream-drop-mask', target: 'stream' },
      { paneId: 'pane-files', maskId: 'files-drop-mask', target: 'dir' },
    ].forEach(({ paneId, maskId, target }) => {
      const pane = $(paneId);
      const mask = $(maskId);
      let depth = 0;
      const canAcceptDrop = () => !(state.info && state.info.readOnly) && !(target === 'dir' && isDirInteractionBlocked());
      pane.addEventListener('dragenter', (ev) => {
        if (!canAcceptDrop()) return;
        if (!ev.dataTransfer || !Array.from(ev.dataTransfer.types || []).includes('Files')) return;
        ev.preventDefault();
        depth++;
        mask.classList.remove('hidden');
      });
      pane.addEventListener('dragover', (ev) => {
        if (!canAcceptDrop()) return;
        ev.preventDefault();
      });
      pane.addEventListener('dragleave', (ev) => {
        if (!canAcceptDrop()) return;
        ev.preventDefault();
        depth = Math.max(0, depth - 1);
        if (depth === 0) mask.classList.add('hidden');
      });
      pane.addEventListener('drop', (ev) => {
        if (!canAcceptDrop()) return;
        ev.preventDefault();
        depth = 0;
        mask.classList.add('hidden');
        if (ev.dataTransfer) handleDropDataTransfer(ev.dataTransfer, target);
      });
    });

    // File Explorer Controls
    let searchTimer = null;
    $('file-search').addEventListener('input', () => {
      clearTimeout(searchTimer);
      searchTimer = setTimeout(() => loadFiles(state.currentPath), 180);
    });
    $('file-sort').addEventListener('change', () => loadFiles(state.currentPath));
    $('btn-refresh-files').addEventListener('click', () => loadFiles(state.currentPath));

    $('chk-select-all').addEventListener('change', (ev) => {
      if (ev.target.checked) state.files.forEach((f) => state.selectedPaths.add(f.relPath));
      else state.selectedPaths.clear();
      $('files-list').querySelectorAll('input[type="checkbox"]').forEach((c) => { c.checked = ev.target.checked; });
      updateBatchBar();
    });

    $('btn-batch-clear').addEventListener('click', () => {
      state.selectedPaths.clear();
      $('files-list').querySelectorAll('input[type="checkbox"]').forEach((c) => { c.checked = false; });
      updateBatchBar();
    });
    $('btn-batch-zip').addEventListener('click', downloadBatchZip);
    $('btn-batch-delete').addEventListener('click', () => confirmDeleteFiles(Array.from(state.selectedPaths)));

    $('btn-dir-zip').addEventListener('click', () => {
      window.location.href = zipURL(state.currentPath);
    });

    $('btn-dir-mkdir').addEventListener('click', async () => {
      const name = await openDialog({
        title: '新建文件夹',
        message: state.currentPath ? `创建于：${state.currentPath}/` : '创建于共享根目录',
        inputDefault: '',
        placeholder: '输入文件夹名称',
        confirmText: '创建',
      });
      if (!name || !name.trim()) return;
      try {
        await apiFetch('/api/mkdir', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ path: state.currentPath, name: name.trim() }),
        });
        toast('文件夹已创建', 'success');
        loadFiles(state.currentPath);
      } catch (err) {
        toast(err.message, 'error');
      }
    });

    // Transfer panel controls
    $('transfer-toggle').addEventListener('click', () => {
      state.transferCollapsed = !state.transferCollapsed;
      renderTransfers();
    });
    $('transfer-clear-done').addEventListener('click', () => {
      state.transfers = state.transfers.filter((t) => t.status === 'uploading');
      renderTransfers();
    });

    // Preview Modal controls
    $('preview-copy-btn').addEventListener('click', () => copyText(state.previewCopyText));
    $('preview-prev-btn').addEventListener('click', () => {
      if (state.lightboxImages.length < 2) return;
      state.lightboxIndex = (state.lightboxIndex - 1 + state.lightboxImages.length) % state.lightboxImages.length;
      renderPreviewModal(state.lightboxImages[state.lightboxIndex], true);
    });
    $('preview-next-btn').addEventListener('click', () => {
      if (state.lightboxImages.length < 2) return;
      state.lightboxIndex = (state.lightboxIndex + 1) % state.lightboxImages.length;
      renderPreviewModal(state.lightboxImages[state.lightboxIndex], true);
    });

    // Dialog form submit
    $('dialog-form').addEventListener('submit', (ev) => {
      ev.preventDefault();
      const input = $('dialog-input');
      const result = input.classList.contains('hidden') ? true : input.value;
      closeDialog(result);
    });

    // Close modals
    document.querySelectorAll('[data-close-modal]').forEach((node) => {
      node.addEventListener('click', () => {
        const id = node.getAttribute('data-close-modal');
        if (id === 'dialog-modal') closeDialog(null);
        else {
          $(id).classList.add('hidden');
          if (id === 'preview-modal') releasePreviewMedia();
          if (id === 'host-settings-modal') setHostSettingsPinVisible(false);
        }
      });
    });

    document.addEventListener('keydown', (ev) => {
      if (ev.key === 'Escape') {
        if (!$('dialog-modal').classList.contains('hidden')) closeDialog(null);
        else if (!$('preview-modal').classList.contains('hidden')) {
          $('preview-modal').classList.add('hidden');
          releasePreviewMedia();
        } else if (!$('qr-modal').classList.contains('hidden')) {
          $('qr-modal').classList.add('hidden');
        } else if (!$('about-modal').classList.contains('hidden')) {
          $('about-modal').classList.add('hidden');
        } else if (!$('host-access-modal').classList.contains('hidden')) {
          $('host-access-modal').classList.add('hidden');
        } else if (!$('host-settings-modal').classList.contains('hidden')) {
          setHostSettingsPinVisible(false);
          $('host-settings-modal').classList.add('hidden');
        }
      }
    });
  }

  // ---- Init ----
  initTheme();
  state.deviceName = detectDeviceName();
  $('device-name-label').textContent = state.deviceName;
  bindEvents();
  bootstrap();
})();
