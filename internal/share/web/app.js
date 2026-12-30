(() => {
  'use strict';

  const I18n = window.LanBeamI18n || {
    STORAGE_KEY: 'lanbeam_lang',
    SUPPORTED: ['zh-CN', 'ja', 'en'],
    normalizeLang: () => 'zh-CN',
    detectBrowserLang: () => 'zh-CN',
    isDefaultTitle: () => true,
    resolveInitialLang: () => 'zh-CN',
    getLang: () => 'zh-CN',
    setLang: () => 'zh-CN',
    getMeta: () => ({ code: 'zh-CN', short: '中', label: '简体中文' }),
    t: (k) => k,
    applyDOM: () => {},
  };
  const t = (key, params) => I18n.t(key, params);

  const MOBILE_BREAKPOINT = 900;
  const TRANSFER_PANEL_AUTO_HIDE_MS = 1000;
  const HOST_PIN_REVEAL_MS = 10000;
  const HOST_PIN_COPIED_FEEDBACK_MS = 1400;
  function isMobileViewport() {
    return window.innerWidth < MOBILE_BREAKPOINT;
  }

  const DEFAULT_HOST_PAUSED_MESSAGES = new Set([
    // zh-CN
    '宿主机当前已暂停局域网共享，请稍后再试或联系对方恢复共享。',
    '宿主机已暂停局域网共享',
    '宿主机已恢复局域网共享',
    // ja
    'ホスト側で LAN 共有が一時停止されています。しばらくしてから再試行するか、ホストに再開を依頼してください。',
    'ホストが現在LAN共有を一時停止しています。しばらく待ってから再試行するか、ホストに再開を依頼してください。',
    'ホストが LAN 共有を一時停止しました',
    'ホストが LAN 共有を再開しました',
    'ホストがLAN共有を一時停止しています',
    // en
    'The host has paused LAN sharing. Please try again later or ask the host to resume sharing.',
    'The host has paused LAN sharing. Please try again later or ask the host to resume.',
    'LAN sharing has been paused by the host',
    'LAN sharing has been resumed by the host',
    'Host has paused LAN sharing',
  ]);

  // ---- State ----
  const state = {
    info: null,
    clientId: '',
    selfIP: '',
    showSenderIP: false,
    deviceName: '',
    messages: [],
    peers: [],
    currentPath: '',
    files: [],
    lastBreadcrumbs: [],
    browseRoot: '',
    browsePath: '',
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
    previewState: null,
    dragDepth: 0,
    hostStatus: null,
    hostQrCollapsed: localStorage.getItem('lanbeam_host_qr_collapsed') === '1',
    hostPinVisible: false,
    hostPinHideTimer: null,
    hostPinValue: '',
    hostPinCopied: false,
    hostPinCopiedTimer: null,
    networkAssessment: null,
    networkPromptChecked: false,
    pausedPollTimer: null,
    isPausedOverlay: false,
    pausedCustomMessage: '',
    pausedLastCheckState: null,
    pausedProbeInFlight: false,
    lastPausedProbeAt: 0,
    accessLogs: [],
    accessStats: {},
    unreadAccessCount: 0,
    accessFilter: 'all',
    lastDirTotals: { dirs: 0, files: 0 },
    lastTransferRenderAt: 0,
    transferRenderTimer: null,
    transferHideTimer: null,
    streamStickBottom: true,
    lastHostQRUrl: '',
    composerSensitive: false,
    revealedSensitiveIds: new Set(),
    activeLangTrigger: null,
    activeP2PPeerId: '',
    activeP2PPeerName: '',
    p2pSensitive: false,
    p2pRevealedIds: new Set(),
    p2pUnreadByPeer: {},
    updateState: null,
    autoInstallAfterDownload: false,
    checkingUpdate: false,
    lastFocusedBeforeModal: null,
    countdownPhase: 'idle',
    countdownRaf: 0,
    countdownAction: null,
    countdownTriggerBtn: null,
  };

  // ---- UI icons from @thesvg/ui (https://thesvg.org/ui), loaded via ui-icons.js ----
  const THESVG_ICON_MAP = {
    folder: 'folder',
    image: 'image',
    video: 'video',
    audio: 'audio-lines',
    pdf: 'pdf-file',
    archive: 'file-archive',
    text: 'file-text',
    file: 'file',
    eye: 'eye',
    eyeOff: 'eye-off',
    copy: 'copy',
    check: 'check',
    download: 'download',
    zip: 'archive-zip',
    close: 'x',
    bolt: 'zap',
    harddrive: 'server',
    activity: 'activity',
    alert: 'triangle-alert',
    plus: 'plus',
    minus: 'minus',
    arrowUp: 'arrow-up',
    arrowDown: 'arrow-down',
  };

  function createIcon(name, size = 15, extraClass = '') {
    const slug = THESVG_ICON_MAP[name] || 'file';
    return window.LanBeamIcons.iconEl(slug, extraClass ? `ui-icon ${extraClass}` : 'ui-icon', size);
  }

  function rememberModalFocus() {
    const active = document.activeElement;
    if (active && active !== document.body && !active.closest('.modal')) {
      state.lastFocusedBeforeModal = active;
    }
  }

  function restoreModalFocus() {
    const target = state.lastFocusedBeforeModal;
    state.lastFocusedBeforeModal = null;
    if (!target || !target.isConnected || typeof target.focus !== 'function') return;
    if (target.closest('.hidden')) return;
    try {
      target.focus({ preventScroll: true });
    } catch {}
  }

  function anyModalOpen() {
    return Array.from(document.querySelectorAll('.modal')).some((m) => !m.classList.contains('hidden'));
  }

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
    let os = t('device.defaultOs');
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

  async function copyText(text, successMsg) {
    const okMsg = successMsg || t('toast.copied');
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
      toast(okMsg, 'success');
      return true;
    } catch {
      toast(t('toast.copyFailed'), 'error');
      return false;
    }
  }

  async function copyImage(att) {
    const url = downloadURL(att.relPath, true);
    const absoluteURL = new URL(url, window.location.href).href;
    const canCopyImage = window.isSecureContext && typeof ClipboardItem !== 'undefined'
      && navigator.clipboard && typeof navigator.clipboard.write === 'function';
    if (!canCopyImage) {
      await copyText(absoluteURL, t('toast.copiedImageLink'));
      return;
    }
    try {
      const res = await fetch(url);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      let blob = await res.blob();
      if (blob.type !== 'image/png') {
        const objectURL = URL.createObjectURL(blob);
        try {
          const img = await new Promise((resolve, reject) => {
            const image = new Image();
            image.onload = () => resolve(image);
            image.onerror = () => reject(new Error('image decode failed'));
            image.src = objectURL;
          });
          const canvas = document.createElement('canvas');
          canvas.width = img.naturalWidth;
          canvas.height = img.naturalHeight;
          canvas.getContext('2d').drawImage(img, 0, 0);
          blob = await new Promise((resolve, reject) => {
            canvas.toBlob((png) => png ? resolve(png) : reject(new Error('png encode failed')), 'image/png');
          });
        } finally {
          URL.revokeObjectURL(objectURL);
        }
      }
      await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]);
      toast(t('toast.copiedImage'), 'success');
    } catch {
      await copyText(absoluteURL, t('toast.copiedImageLink'));
    }
  }

  function isHostPausedError(status, data) {
    return status === 503 && !!(data && (data.code === 'HOST_PAUSED' || data.paused === true));
  }

  function localizeServerError(code, fallbackMsg, status) {
    switch (code) {
      case 'HOST_PAUSED':
        return t('error.hostPaused');
      case 'DIR_PAUSED':
        return t('error.dirPaused');
      case 'INVALID_PIN':
        return t('error.invalidPin');
      case 'READ_ONLY':
        return t('error.readOnly');
      case 'DELETE_DISABLED':
        return t('error.deleteDisabled');
      default:
        if (fallbackMsg) return fallbackMsg;
        if (status) return t('error.requestFailed', { status });
        return t('transfer.failed');
    }
  }

  function localizeFirewallProfile(profile) {
    switch (profile) {
      case 'Public': return t('fw.profile.public');
      case 'Private': return t('fw.profile.private');
      case 'Domain': return t('fw.profile.domain');
      case 'ufw': return 'ufw';
      case 'firewalld': return 'firewalld';
      default: return profile || t('fw.profile.unknown');
    }
  }

  function formatFirewallReason(fw) {
    if (!fw || !fw.blocked) return '';
    const port = (state.hostStatus && state.hostStatus.port) || window.location.port || '';
    const profile = localizeFirewallProfile(fw.profile);
    if (fw.explicitBlock) {
      return t('fw.reason.explicitBlock', { rule: fw.blockRuleName || 'lanbeam', profile });
    }
    if (fw.profile === 'ufw') {
      return port ? t('fw.reason.ufwPort', { port }) : t('fw.reason.ufw');
    }
    if (fw.profile === 'firewalld') {
      return port ? t('fw.reason.firewalldPort', { port }) : t('fw.reason.firewalld');
    }
    if (fw.profile === 'Public' || fw.profile === 'Private' || fw.profile === 'Domain' || fw.silentDrop) {
      if (fw.silentDrop) {
        return port ? t('fw.reason.winSilentDropPort', { profile, port }) : t('fw.reason.winSilentDrop', { profile });
      }
      return port ? t('fw.reason.winBlockInboundPort', { profile, port }) : t('fw.reason.winBlockInbound', { profile });
    }
    if (fw.reason && (I18n.getLang() === 'zh-CN' || !/[\u4e00-\u9fa5]/.test(fw.reason))) {
      return fw.reason;
    }
    return t('fw.reason.generic');
  }

  function getDisplayTitle(info = state.info) {
    if (info && info.title) {
      if (info.customTitle === true) return info.title;
      if (info.customTitle === false || I18n.isDefaultTitle(info.title)) {
        return t('app.title');
      }
      return info.title;
    }
    return t('app.title');
  }

  function applyDisplayTitle() {
    const title = getDisplayTitle();
    document.title = title;
    const ids = ['auth-title', 'app-title', 'paused-title', 'about-app-name'];
    for (const id of ids) {
      const node = $(id);
      if (node) node.textContent = title;
    }
    document.querySelectorAll('.auth-logo, .brand-logo').forEach((img) => {
      img.setAttribute('alt', title);
    });
    document.querySelectorAll('svg.brand-logo title, svg.auth-logo title, svg.about-logo title').forEach((svgTitle) => {
      svgTitle.textContent = title;
    });
  }

  function getHostSettingsLanguage() {
    const checked = document.querySelector('#cfg-language input[name="cfg-language"]:checked');
    return I18n.normalizeLang(checked ? checked.value : '') || I18n.getLang();
  }

  function setHostSettingsLanguage(lang) {
    const norm = I18n.normalizeLang(lang) || I18n.getLang();
    document.querySelectorAll('#cfg-language input[name="cfg-language"]').forEach((input) => {
      input.checked = input.value === norm;
    });
  }

  function updateLangControls() {
    const lang = I18n.getLang();
    const meta = I18n.getMeta(lang);
    document.querySelectorAll('.lang-btn-code').forEach((node) => {
      node.textContent = meta.short;
    });
    document.querySelectorAll('.lang-option[data-lang-choice]').forEach((btn) => {
      const active = btn.getAttribute('data-lang-choice') === lang;
      btn.classList.toggle('active', active);
      btn.setAttribute('aria-checked', active ? 'true' : 'false');
    });
    if ($('host-settings-modal').classList.contains('hidden')) {
      setHostSettingsLanguage(lang);
    }
  }

  function closePeersPopover() {
    const pop = $('peers-popover');
    if (pop) pop.classList.add('hidden');
    const btn = $('peers-btn');
    if (btn) btn.setAttribute('aria-expanded', 'false');
  }

  function closeLangPopover() {
    const pop = $('lang-popover');
    if (pop) pop.classList.add('hidden');
    document.querySelectorAll('[data-lang-trigger="1"]').forEach((btn) => {
      btn.setAttribute('aria-expanded', 'false');
    });
    state.activeLangTrigger = null;
  }

  function toggleLangPopover(triggerBtn) {
    const pop = $('lang-popover');
    if (!pop || !triggerBtn) return;
    if (!pop.classList.contains('hidden') && state.activeLangTrigger === triggerBtn) {
      closeLangPopover();
      return;
    }
    closePeersPopover();

    closeLangPopover();
    state.activeLangTrigger = triggerBtn;
    triggerBtn.setAttribute('aria-expanded', 'true');
    const rect = triggerBtn.getBoundingClientRect();
    const rightOffset = Math.max(8, Math.round(window.innerWidth - rect.right));
    const topOffset = Math.max(8, Math.round(rect.bottom + 6));
    pop.style.top = `${topOffset}px`;
    pop.style.right = `${rightOffset}px`;
    pop.classList.remove('hidden');
  }

  function renderAccessLogs() {
    renderHostAccessModal();
  }

  function refreshOpenModalsOnLanguageChange() {
    if (!$('qr-modal').classList.contains('hidden')) {
      openQRModal(true);
    }
    if (!$('host-access-modal').classList.contains('hidden')) {
      renderAccessLogs();
    }
    if (!$('paused-screen').classList.contains('hidden')) {
      renderPausedScreenText();
    }
    if (!$('host-settings-modal').classList.contains('hidden')) {
      setHostSettingsPinVisible($('hs-pin').type === 'text');
      setHostSettingsLanguage(I18n.getLang());
    }
    if (!$('p2p-modal').classList.contains('hidden')) {
      renderP2PModal();
    }
    if (!$('about-modal').classList.contains('hidden')) {
      const checkBtn = $('about-check-update-btn');
      if (checkBtn) {
        checkBtn.textContent = state.checkingUpdate ? t('update.checking') : t('about.checkUpdates');
      }
    }
    if (!$('preview-modal').classList.contains('hidden') && state.previewState) {
      const ps = state.previewState;
      $('preview-title').textContent = ps.att.name;
      if (ps.binary) {
        const body = $('preview-body');
        body.innerHTML = '';
        body.appendChild(el('div', { className: 'empty-state' },
          el('div', { className: 'empty-icon' }, createIcon('harddrive', 26)),
          el('p', { className: 'empty-title', textContent: t('preview.binaryTitle') }),
          el('p', { className: 'empty-desc', textContent: t('preview.binaryDesc') }),
        ));
      } else if (ps.truncated) {
        const note = $('preview-body').querySelector('.preview-note');
        if (note) note.textContent = t('preview.truncated');
      }
    }
  }

  function applyLanguageToUI() {
    I18n.applyDOM();
    applyDisplayTitle();
    updateLangControls();
    $('device-name-label').textContent = state.deviceName || t('topbar.myDevice');
    if (state.info) {
      applyModeUI(state.info);
    }
    if (state.hostStatus) {
      renderHostStatus(state.hostStatus);
    }
    renderPeers(state.peers);
    renderMessages(false);
    if (state.lastBreadcrumbs && state.lastBreadcrumbs.length > 0) {
      renderBreadcrumbs(state.lastBreadcrumbs);
    }
    if (state.info && !isDirInteractionBlocked()) {
      renderFiles(state.lastDirTotals.dirs, state.lastDirTotals.files);
    } else {
      updateBatchBar();
    }
    renderTransfers();
    renderAccessLogs();
    renderUpdateUI();
    refreshOpenModalsOnLanguageChange();
  }

  async function setLanguage(lang, { syncHost = true } = {}) {
    const norm = I18n.normalizeLang(lang);
    if (!norm) return;
    const isHost = !!(state.info && state.info.hostMode);
    I18n.setLang(norm, { persist: !isHost });
    if (isHost) {
      if (state.info) state.info.language = norm;
      if (state.hostStatus) state.hostStatus.language = norm;
    }
    applyLanguageToUI();

    if (isHost && syncHost) {
      try {
        const res = await apiFetch('/api/host/language', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ language: norm }),
        });
        if (res && res.status) {
          if (state.info) {
            state.info.language = res.status.language;
            state.info.title = res.status.title;
            state.info.customTitle = !I18n.isDefaultTitle(res.status.title);
          }
          renderHostStatus(res.status);
          applyDisplayTitle();
        }
      } catch (err) {
        toast(t('toast.langSwitchFailed', { error: err.message }), 'error');
      }
    }
  }

  function shouldSendOnKeydown(ev, composing) {
    if (!ev || ev.isComposing || composing || ev.keyCode === 229) return false;
    return ev.key === 'Enter' && !ev.shiftKey && !ev.altKey;
  }

  async function apiFetch(url, opts = {}) {
    const headers = new Headers(opts.headers || {});
    if (state.clientId) headers.set('X-LanBeam-Client-Id', state.clientId);
    const res = await fetch(url, { ...opts, headers });
    if (res.status === 401) {
      showAuthScreen();
      const err = new Error(t('error.authRequired'));
      err.code = 'AUTH_REQUIRED';
      throw err;
    }
    const ct = res.headers.get('Content-Type') || '';
    const data = ct.includes('application/json') ? await res.json() : await res.text();
    if (!res.ok) {
      const code = (data && typeof data === 'object' && data.code) ? data.code : '';
      if (isHostPausedError(res.status, data)) {
        if (!(state.info && state.info.hostMode)) {
          showPausedScreen(data && data.error);
        }
        const err = new Error(localizeServerError('HOST_PAUSED', data && data.error, res.status));
        err.code = 'HOST_PAUSED';
        throw err;
      }
      const rawMsg = (data && typeof data === 'object' && data.error) ? data.error : '';
      const msg = localizeServerError(code, rawMsg, res.status);
      const err = new Error(msg);
      if (code) err.code = code;
      throw err;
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
    if (idx <= 0 || idx === name.length - 1) return t('files.badgeFallback');
    return name.slice(idx + 1).toUpperCase().slice(0, 5);
  }

  function fileIcon(kind) {
    const iconName = ['folder', 'image', 'video', 'audio', 'pdf', 'archive', 'text'].includes(kind) ? kind : 'file';
    return createIcon(iconName, 16);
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

  // ---- Theme (45° Diagonal Wipe via View Transitions API) ----
  let themeWipeGen = 0;
  const THEME_WIPE_MS = 560;
  const THEME_WIPE_VARS = ['--wipe-ms', '--wipe-x', '--wipe-y', '--wipe-ax', '--wipe-ay', '--wipe-bx', '--wipe-by'];

  function wipeTheme(applySync, originEl) {
    const reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (reduced || typeof document.startViewTransition !== 'function') {
      applySync();
      return;
    }
    const w = window.innerWidth;
    const h = window.innerHeight;
    let pt = { x: w, y: 0 };
    if (originEl && typeof originEl.getBoundingClientRect === 'function') {
      const r = originEl.getBoundingClientRect();
      pt = { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    }
    const x = pt.x < w / 2 ? 0 : w;
    const y = pt.y < h / 2 ? 0 : h;
    const leg = (w + h) * 1.02;
    const root = document.documentElement;
    root.style.setProperty('--wipe-ms', `${THEME_WIPE_MS}ms`);
    root.style.setProperty('--wipe-x', `${x}px`);
    root.style.setProperty('--wipe-y', `${y}px`);
    root.style.setProperty('--wipe-ax', `${x === 0 ? leg : -leg}px`);
    root.style.setProperty('--wipe-ay', '0px');
    root.style.setProperty('--wipe-bx', '0px');
    root.style.setProperty('--wipe-by', `${y === 0 ? leg : -leg}px`);
    const clear = () => THEME_WIPE_VARS.forEach((v) => root.style.removeProperty(v));
    const mine = ++themeWipeGen;
    try {
      const vt = document.startViewTransition(applySync);
      vt.finished.catch(() => {}).finally(() => {
        if (mine === themeWipeGen) clear();
      });
    } catch {
      clear();
      applySync();
    }
  }

  function initTheme() {
    const saved = localStorage.getItem('lanbeam_theme');
    if (saved === 'light' || saved === 'dark') {
      document.documentElement.setAttribute('data-theme', saved);
    }
    const themeBtn = $('theme-btn');
    themeBtn.addEventListener('click', () => {
      const current = document.documentElement.getAttribute('data-theme');
      const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
      const isDark = current === 'dark' || (!current && prefersDark);
      const next = isDark ? 'light' : 'dark';
      wipeTheme(() => {
        document.documentElement.setAttribute('data-theme', next);
        localStorage.setItem('lanbeam_theme', next);
      }, themeBtn);
    });
  }

  // ---- Dialog Helper ----
  let dialogResolve = null;
  function openDialog({ title, message = '', inputDefault = null, placeholder = '', confirmText, danger = false }) {
    const okLabel = confirmText || t('common.ok');
    rememberModalFocus();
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
      btn.textContent = okLabel;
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
    if (!anyModalOpen()) restoreModalFocus();
  }

  // ---- Countdown Toast (floating; shared by clear-records and host folder upload) ----
  const COUNTDOWN_TOAST_MS = 2000;

  function stopCountdownToast() {
    if (state.countdownRaf) {
      cancelAnimationFrame(state.countdownRaf);
      state.countdownRaf = 0;
    }
    state.countdownPhase = 'idle';
    state.countdownAction = null;
    if (state.countdownTriggerBtn) {
      state.countdownTriggerBtn.disabled = false;
      state.countdownTriggerBtn = null;
    }
    $('countdown-toast').classList.add('hidden');
    $('countdown-cancel-btn').disabled = false;
    $('countdown-fill').style.width = '0%';
    $('countdown-track').setAttribute('aria-valuenow', '0');
  }

  function cancelCountdownToast() {
    if (state.countdownPhase !== 'countdown') return;
    stopCountdownToast();
  }

  function startCountdownToast({ label, busyLabel, action, triggerBtn = null }) {
    if (state.countdownPhase !== 'idle') return;
    state.countdownPhase = 'countdown';
    state.countdownAction = action;
    state.countdownTriggerBtn = triggerBtn;
    if (triggerBtn) triggerBtn.disabled = true;
    $('countdown-cancel-btn').disabled = false;
    $('countdown-toast').classList.remove('hidden');
    let elapsed = 0;
    let last = performance.now();
    let lastShownSec = -1;
    const update = (now) => {
      if (state.countdownPhase !== 'countdown') return;
      // Cap frame delta so background tabs pause instead of acting unseen.
      elapsed += Math.min(Math.max(now - last, 0), 100);
      last = now;
      const ratio = Math.min(elapsed / COUNTDOWN_TOAST_MS, 1);
      if (ratio >= 1) {
        state.countdownRaf = 0;
        state.countdownPhase = 'running';
        $('countdown-cancel-btn').disabled = true;
        if (busyLabel) $('countdown-toast-text').textContent = busyLabel;
        Promise.resolve()
          .then(state.countdownAction)
          .catch((err) => toast(err && err.message ? err.message : String(err), 'error'))
          .finally(stopCountdownToast);
        return;
      }
      const sec = Math.max(1, Math.ceil((COUNTDOWN_TOAST_MS - elapsed) / 1000));
      if (sec !== lastShownSec) {
        lastShownSec = sec;
        $('countdown-toast-text').textContent = label(sec);
      }
      const pct = Math.round(ratio * 100);
      $('countdown-fill').style.width = `${pct}%`;
      $('countdown-track').setAttribute('aria-valuenow', String(pct));
      state.countdownRaf = requestAnimationFrame(update);
    };
    update(last);
  }

  // ---- Auth & Bootstrap ----
  function showAuthScreen() {
    hidePausedScreen();
    closeLangPopover();
    $('app').classList.add('hidden');
    $('auth-screen').classList.remove('hidden');
    if (state.eventSource) {
      state.eventSource.close();
      state.eventSource = null;
    }
    setTimeout(() => $('auth-pin-input').focus(), 20);
  }

  function renderPausedScreenText() {
    $('paused-title').textContent = getDisplayTitle();
    $('paused-message').textContent = state.pausedCustomMessage || t('paused.defaultMessage');
    if (state.pausedLastCheckState) {
      const key = state.pausedLastCheckState.kind === 'unreachable'
        ? 'paused.unreachableStatus'
        : 'paused.stillPausedStatus';
      $('paused-status-text').textContent = t(key, { time: state.pausedLastCheckState.time });
    } else {
      $('paused-status-text').textContent = t('paused.waiting');
    }
  }

  function showPausedScreen(message) {
    if (state.eventSource) {
      state.eventSource.close();
      state.eventSource = null;
    }
    closeLangPopover();
    state.isPausedOverlay = true;
    state.pausedLastCheckState = null;
    const trimmed = typeof message === 'string' ? message.trim() : '';
    state.pausedCustomMessage = (trimmed && !DEFAULT_HOST_PAUSED_MESSAGES.has(trimmed)) ? trimmed : '';
    $('app').classList.add('hidden');
    $('auth-screen').classList.add('hidden');
    $('qr-modal').classList.add('hidden');
    releasePreviewMedia();
    $('preview-modal').classList.add('hidden');
    $('dialog-modal').classList.add('hidden');
    closePeersPopover();
    renderPausedScreenText();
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
    state.pausedCustomMessage = '';
    state.pausedLastCheckState = null;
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
        toast(t('toast.hostResumed'), 'success');
        await bootstrap();
        return;
      }
      if (manual) {
        const now = new Date();
        const pad = (n) => String(n).padStart(2, '0');
        const timeStr = `${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`;
        state.pausedLastCheckState = { kind: 'stillPaused', time: timeStr };
        renderPausedScreenText();
        toast(t('toast.hostStillPaused'), 'warning');
      }
    } catch {
      if (manual) {
        const now = new Date();
        const pad = (n) => String(n).padStart(2, '0');
        const timeStr = `${pad(now.getHours())}:${pad(now.getMinutes())}:${pad(now.getSeconds())}`;
        state.pausedLastCheckState = { kind: 'unreachable', time: timeStr };
        renderPausedScreenText();
        toast(t('toast.hostUnreachable'), 'warning');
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
        toast(t('error.hostPaused'), 'warning');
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
      const initialLang = I18n.resolveInitialLang({
        hostMode: !!info.hostMode,
        serverLang: info.language || '',
      });
      I18n.setLang(initialLang, { persist: false });
      I18n.applyDOM();
      applyDisplayTitle();
      updateLangControls();
      renderPeers(state.peers);
      updateBatchBar();
      renderAccessLogs();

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
        (isDirInteractionBlocked() || info.noDirShare) ? Promise.resolve() : loadFiles(''),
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
      toast(t('toast.connectFailed', { error: err.message }), 'error');
    }
  }

  function isDirInteractionBlocked() {
    return !!(state.info && state.info.dirPaused && !state.info.hostMode);
  }

  function applyDirPausedUI() {
    const info = state.info || {};
    const dirPaused = !!info.dirPaused;
    const noDirShare = !!info.noDirShare;
    const isHost = !!info.hostMode;
    const remoteBlocked = dirPaused && !isHost;

    $('dir-paused-tag').classList.toggle('hidden', !dirPaused || noDirShare);

    // With no directory shared, the UI only shows the live stream and (host-only) QR dock.
    const shareVisible = !dirPaused;
    $('pane-files').classList.toggle('hidden', !shareVisible);
    $('tab-files').classList.toggle('hidden', !shareVisible);
    const ws = $('workspace');
    if (ws) ws.classList.toggle('dir-share-off', !shareVisible);
    if (!shareVisible && state.activeTab === 'files') switchTab('stream');

    const paneBtn = $('pane-dir-pause-btn');
    if (isHost) {
      paneBtn.classList.remove('hidden');
      paneBtn.textContent = dirPaused ? t('files.resumeShare') : t('files.pauseShare');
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
      $('dir-stats').textContent = t('files.pausedTag');
    }
  }

  function applyModeUI(info) {
    const nextShowIP = !!info.showSenderIP;
    if (state.messages.length && nextShowIP !== state.showSenderIP) {
      state.showSenderIP = nextShowIP;
      renderMessages(false);
    } else {
      state.showSenderIP = nextShowIP;
    }
    const badges = $('mode-badges');
    badges.innerHTML = '';
    if (info.readOnly) badges.appendChild(el('span', { className: 'badge badge-warn', textContent: t('badge.readOnly') }));
    if (info.dirPaused && !info.noDirShare) badges.appendChild(el('span', { className: 'badge badge-warn', textContent: t('badge.dirPaused') }));
    if (info.allowDelete && !info.readOnly) badges.appendChild(el('span', { className: 'badge badge-danger', textContent: t('badge.allowDelete') }));
    if (info.authRequired) badges.appendChild(el('span', { className: 'badge badge-info', textContent: t('badge.pinProtected') }));
    if (info.https) badges.appendChild(el('span', { className: 'badge badge-info', textContent: '🔒 HTTPS' }));

    $('logout-btn').classList.toggle('hidden', !info.authRequired || !!info.hostMode);
    $('inbox-hint').textContent = info.inboxDir
      ? t('stream.inboxDir', { dir: info.inboxDir })
      : t('stream.inboxRoot');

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
      const prevClientId = state.clientId;
      const prevSelfIP = state.selfIP;
      state.clientId = data.clientId || '';
      state.selfIP = data.ip || '';
      if (state.messages.length && (prevClientId !== state.clientId || prevSelfIP !== state.selfIP)) renderMessages(false);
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
        toast(t('error.hostPaused'), 'warning');
        showPausedScreen(data.message);
        return;
      }
      if (state.info) {
        if (typeof data.paused === 'boolean') state.info.paused = data.paused;
        if (typeof data.dirPaused === 'boolean') state.info.dirPaused = data.dirPaused;
        if (typeof data.noDirShare === 'boolean') state.info.noDirShare = data.noDirShare;
        if (typeof data.showSenderIP === 'boolean') state.info.showSenderIP = data.showSenderIP;
        if (typeof data.title === 'string') state.info.title = data.title;
        if (typeof data.customTitle === 'boolean') state.info.customTitle = data.customTitle;
        if (isHost && typeof data.language === 'string' && data.language) {
          state.info.language = data.language;
        }
      }
      if (isHost && state.hostStatus) {
        if (typeof data.paused === 'boolean') state.hostStatus.paused = data.paused;
        if (typeof data.dirPaused === 'boolean') state.hostStatus.dirPaused = data.dirPaused;
        if (typeof data.noDirShare === 'boolean') state.hostStatus.noDirShare = data.noDirShare;
        if (typeof data.trayIdleAutoPause === 'boolean') state.hostStatus.trayIdleAutoPause = data.trayIdleAutoPause;
        if (typeof data.trayIdleMinutes === 'number' && data.trayIdleMinutes > 0) state.hostStatus.trayIdleMinutes = data.trayIdleMinutes;
        if (typeof data.language === 'string' && data.language) state.hostStatus.language = data.language;
        if (typeof data.title === 'string' && data.title) state.hostStatus.title = data.title;
      }

      const incomingHostLang = isHost && typeof data.language === 'string' ? I18n.normalizeLang(data.language) : '';
      if (incomingHostLang && incomingHostLang !== I18n.getLang()) {
        setLanguage(incomingHostLang, { syncHost: false });
      } else {
        if (isHost && state.hostStatus) {
          renderHostStatus(state.hostStatus);
        } else if (state.info) {
          applyModeUI(state.info);
        }
        applyDisplayTitle();
      }

      if (typeof data.dirPaused === 'boolean' && data.dirPaused !== prevDirPaused) {
        renderMessages(false);
        if (!isHost) {
          toast(
            data.dirPaused ? t('toast.remoteDirPaused') : t('toast.remoteDirResumed'),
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
        renderAccessLogs();
      }
      const meta = accessActionMeta(entry.action);
      const peerLabel = entry.peerName || entry.peerIP || t('device.lanPeer');
      const targetLabel = entry.name || entry.path || t('access.sharedRoot');
      toast(t(meta.toastKey, { peer: peerLabel, target: targetLabel }), '');
    });

    es.addEventListener('host.access.cleared', () => {
      if (!(state.info && state.info.hostMode)) return;
      state.accessLogs = [];
      state.accessStats = {};
      state.unreadAccessCount = 0;
      updateAccessBadge();
      renderAccessLogs();
      renderFiles(state.lastDirTotals.dirs, state.lastDirTotals.files);
    });

    es.addEventListener('host.ui', (ev) => {
      if (!(state.info && state.info.hostMode)) return;
      let data = {};
      try { data = JSON.parse(ev.data || '{}'); } catch { return; }
      if (data.action === 'about') openAboutModal();
    });

    es.addEventListener('host.update', (ev) => {
      if (!(state.info && state.info.hostMode)) return;
      let next = null;
      try { next = JSON.parse(ev.data || 'null'); } catch { return; }
      if (!next) return;
      state.updateState = next;
      renderUpdateUI();
      if (state.autoInstallAfterDownload && next.status === 'ready') {
        state.autoInstallAfterDownload = false;
        triggerInstallUpdate();
      } else if (next.status === 'error') {
        state.autoInstallAfterDownload = false;
      }
    });

    es.addEventListener('rtc.signal', (ev) => {
      let env = null;
      try { env = JSON.parse(ev.data || 'null'); } catch { return; }
      if (env && rtcManager) {
        rtcManager.handleSignal(env);
      }
    });

    es.onerror = () => {
      dot.className = 'status-dot offline';
      probePausedOnError();
    };
  }

  function renderPeers(peers) {
    state.peers = peers || [];
    $('peers-count').textContent = t('topbar.peersCount', { count: state.peers.length });
    const list = $('peers-list');
    const frag = document.createDocumentFragment();
    for (const p of state.peers) {
      const isSelf = p.id === state.clientId;
      const name = isSelf ? t('peers.selfSuffix', { name: p.name }) : p.name;
      const row = el('li', { className: 'peer-row' },
        el('div', { className: 'peer-meta' },
          el('span', { className: 'peer-name-text', textContent: name }),
          el('span', { className: 'peer-ip', textContent: p.ip || '' }),
        ),
      );
      if (!isSelf && window.LanBeamRTC) {
        const unread = state.p2pUnreadByPeer[p.id] || 0;
        const connected = rtcManager && rtcManager.isConnected(p.id);
        row.appendChild(el('button', {
          type: 'button',
          className: `btn btn-xs ${connected ? 'btn-primary' : 'btn-secondary'}`,
          textContent: unread > 0 ? t('p2p.peerBtnUnread', { count: unread }) : (connected ? t('p2p.peerBtnConnected') : t('p2p.peerBtn')),
          title: t('p2p.peerBtnTitle'),
          onClick: (ev) => {
            ev.stopPropagation();
            closePeersPopover();
            openP2PModal(p.id, p.name, p.ip, !connected && (!rtcManager.getSession(p.id) || rtcManager.getSession(p.id).status === 'idle' || rtcManager.getSession(p.id).status === 'closed'));
          },
        }));
      }
      frag.appendChild(row);
    }
    list.innerHTML = '';
    list.appendChild(frag);
  }

  // ---- WebRTC P2P Direct Manager ----
  const rtcManager = (window.LanBeamRTC && typeof window.LanBeamRTC.createRTCManager === 'function')
    ? window.LanBeamRTC.createRTCManager({
      getClientId: () => state.clientId,
      getDeviceName: () => state.deviceName,
      computeFingerprint: (file) => computeFileFingerprint(file),
      sendSignal: (body) => apiFetch('/api/rtc/signal', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      }),
      onStateChange: (s) => {
        if (state.activeP2PPeerId === s.peerId) renderP2PModal();
        renderPeers(state.peers);
      },
      onInvite: (s) => {
        state.p2pUnreadByPeer[s.peerId] = (state.p2pUnreadByPeer[s.peerId] || 0) + 1;
        renderPeers(state.peers);
        const peerLabel = (s && s.peerNameExplicit) ? s.peerName : ((s && s.peerName) || t('device.lanPeer'));
        if (state.activeP2PPeerId !== s.peerId || $('p2p-modal').classList.contains('hidden')) {
          toast(t('p2p.toastInvite', { peer: peerLabel }), 'success');
          openP2PModal(s.peerId, s.peerNameExplicit ? s.peerName : '', s.peerIP, false);
        } else {
          renderP2PModal();
        }
      },
      onChatMessage: (s, msg) => {
        const peerLabel = (s && s.peerNameExplicit) ? s.peerName : ((s && s.peerName) || t('device.lanPeer'));
        if (msg.direction === 'in' && (state.activeP2PPeerId !== s.peerId || $('p2p-modal').classList.contains('hidden'))) {
          state.p2pUnreadByPeer[s.peerId] = (state.p2pUnreadByPeer[s.peerId] || 0) + 1;
          renderPeers(state.peers);
          toast(t('p2p.toastChat', { peer: peerLabel }), 'success');
        }
        if (state.activeP2PPeerId === s.peerId) renderP2PModal();
      },
      onFileOffer: (s, tr) => {
        const peerLabel = (s && s.peerNameExplicit) ? s.peerName : ((s && s.peerName) || t('device.lanPeer'));
        if (state.activeP2PPeerId !== s.peerId || $('p2p-modal').classList.contains('hidden')) {
          state.p2pUnreadByPeer[s.peerId] = (state.p2pUnreadByPeer[s.peerId] || 0) + 1;
          renderPeers(state.peers);
          toast(t('p2p.toastFileOffer', { peer: peerLabel, name: tr.name }), 'success');
          openP2PModal(s.peerId, s.peerNameExplicit ? s.peerName : '', s.peerIP, false);
        } else {
          renderP2PModal();
        }
      },
      onTransferUpdate: (s) => {
        if (state.activeP2PPeerId === s.peerId) renderP2PModal();
      },
      onFailed: (s, msg) => {
        toast((s && s.errorKey) ? t(s.errorKey) : msg, 'warning');
        if (state.activeP2PPeerId === s.peerId) renderP2PModal();
      },
    })
    : null;

  function setP2PSensitive(active) {
    state.p2pSensitive = !!active;
    const btn = $('p2p-toggle-sensitive');
    if (!btn) return;
    btn.classList.toggle('active', state.p2pSensitive);
    btn.setAttribute('aria-pressed', state.p2pSensitive ? 'true' : 'false');
  }

  function openP2PModal(peerId, peerName, peerIP, autoConnect = false) {
    if (!rtcManager) {
      toast(t('p2p.unsupported'), 'error');
      return;
    }
    rememberModalFocus();
    state.activeP2PPeerId = peerId;
    state.activeP2PPeerName = peerName || '';
    state.p2pUnreadByPeer[peerId] = 0;
    renderPeers(state.peers);
    $('p2p-modal-title').textContent = t('p2p.modalTitlePeer', { peer: peerName || t('p2p.defaultPeer') });
    $('p2p-modal').classList.remove('hidden');
    if (autoConnect) {
      rtcManager.connect(peerId, peerName, peerIP);
    }
    renderP2PModal();
  }

  function renderP2PModal() {
    if (!rtcManager || !state.activeP2PPeerId) return;
    const peerId = state.activeP2PPeerId;
    const s = rtcManager.getSession(peerId);
    const peerLabel = state.activeP2PPeerName || ((s && s.peerNameExplicit) ? s.peerName : '') || t('p2p.defaultPeer');
    $('p2p-modal-title').textContent = t('p2p.modalTitlePeer', { peer: peerLabel });
    const status = s ? s.status : 'idle';
    const badge = $('p2p-status-badge');
    const labels = {
      idle: [t('p2p.status.idle'), 'badge-info'],
      inviting: [s && s.role === 'callee' ? t('p2p.status.invitingCallee') : t('p2p.status.invitingCaller'), 'badge-warn'],
      connecting: [t('p2p.status.connecting'), 'badge-warn'],
      connected: [t('p2p.status.connected'), 'badge-info'],
      failed: [t('p2p.status.failed'), 'badge-danger'],
      closed: [t('p2p.status.closed'), 'badge-warn'],
    };
    const [txt, cls] = labels[status] || labels.idle;
    badge.textContent = txt;
    badge.className = `badge ${cls}`;

    $('p2p-connect-btn').classList.toggle('hidden', status === 'connected' || status === 'connecting' || status === 'inviting');
    $('p2p-disconnect-btn').classList.toggle('hidden', !(status === 'connected' || status === 'connecting' || status === 'inviting'));
    $('p2p-fail-banner').classList.toggle('hidden', status !== 'failed');
    if (status === 'failed') {
      $('p2p-fail-text').textContent = (s && s.errorKey) ? t(s.errorKey) : ((s && s.error) ? s.error : t('p2p.failDefault'));
    }
    $('p2p-invite-banner').classList.toggle('hidden', !(status === 'inviting' && s && s.role === 'callee'));
    if (s && s.role === 'callee' && status === 'inviting') {
      $('p2p-invite-text').textContent = t('p2p.inviteFromPeer', { peer: peerLabel });
    }

    const canSend = status === 'connected';
    $('p2p-send-btn').disabled = !canSend;
    $('p2p-pick-file-btn').disabled = !canSend;

    const messages = s ? s.messages : [];
    const transfers = s ? Array.from(s.transfers.values()).reverse() : [];
    $('p2p-empty').classList.toggle('hidden', messages.length > 0 || transfers.length > 0);

    const msgList = $('p2p-messages-list');
    msgList.innerHTML = '';
    for (const msg of messages) {
      const sec = analyzeMessageText(msg);
      const isSens = !!sec.sensitive;
      const revealed = isSens && state.p2pRevealedIds.has(msg.id);
      const pNode = el('p', { className: `p2p-msg-text ${isSens && !revealed ? 'msg-text-masked' : ''}` });
      if (isSens && !revealed) pNode.textContent = sec.maskedText;
      else pNode.appendChild(buildLinkifiedNodes(msg.text));

      const actWrap = el('span', { className: 'msg-actions' });
      if (isSens) {
        actWrap.appendChild(el('button', {
          type: 'button',
          className: 'btn btn-xs btn-ghost',
          textContent: revealed ? t('common.hide') : t('common.show'),
          onClick: () => {
            if (state.p2pRevealedIds.has(msg.id)) state.p2pRevealedIds.delete(msg.id);
            else state.p2pRevealedIds.add(msg.id);
            renderP2PModal();
          },
        }));
      }
      actWrap.appendChild(el('button', {
        type: 'button',
        className: 'btn btn-xs btn-ghost',
        textContent: t('common.copy'),
        onClick: () => copyText(msg.text, isSens ? t('toast.copiedOriginal') : t('toast.copied')),
      }));

      msgList.appendChild(el('div', { className: `p2p-msg ${msg.direction === 'out' ? 'out' : 'in'}` },
        el('div', { className: 'p2p-msg-meta' },
          el('span', { textContent: `${msg.direction === 'out' ? t('p2p.senderMe') : msg.sender} · ${formatTime(msg.createdAt)}` }),
          actWrap,
        ),
        pNode,
      ));
    }

    const trList = $('p2p-transfers-list');
    trList.innerHTML = '';
    for (const tr of transfers) {
      const pct = tr.size > 0 ? Math.min(100, Math.round((tr.loadedBytes / tr.size) * 100)) : (tr.status === 'done' ? 100 : 0);
      const modeTag = tr.storageMode === 'fsa'
        ? t('p2p.mode.fsa')
        : (tr.storageMode === 'opfs' ? t('p2p.mode.opfs') : (tr.storageMode === 'memory' ? t('p2p.mode.memory') : 'P2P'));
      let statText = '';
      if (tr.status === 'offered') statText = tr.resumeHint > 0 ? t('p2p.transfer.canResume', { size: formatBytes(tr.resumeHint) }) : t('p2p.transfer.waitAccept');
      else if (tr.status === 'offering') statText = t('p2p.transfer.waitPeerAccept');
      else if (tr.status === 'sending' || tr.status === 'receiving') statText = `${modeTag} · ${pct}%${tr.speed > 0 ? ' · ' + formatBytes(tr.speed) + '/s' : ''}`;
      else if (tr.status === 'paused') statText = t('transfer.pausedPct', { pct });
      else if (tr.status === 'done') statText = t('p2p.transfer.doneMode', { mode: modeTag });
      else if (tr.status === 'canceled') statText = t('transfer.canceled');
      else statText = (tr.errorKey ? t(tr.errorKey) : tr.error) || t('p2p.transfer.failed');

      const ctrls = el('div', { className: 'transfer-ctrl-group' });
      if (tr.status === 'offered' && tr.direction === 'recv') {
        ctrls.appendChild(el('button', {
          type: 'button',
          className: 'btn btn-xs btn-primary',
          textContent: tr.resumeHint > 0 ? t('p2p.transfer.resumeRecv') : t('p2p.transfer.acceptSave'),
          onClick: () => rtcManager.acceptFile(peerId, tr.id),
        }));
      }
      if (tr.status === 'sending' || tr.status === 'receiving') {
        ctrls.appendChild(el('button', {
          type: 'button',
          className: 'btn btn-xs btn-ghost',
          textContent: t('common.pause'),
          onClick: () => rtcManager.pauseTransfer(peerId, tr.id),
        }));
      }
      if (tr.status === 'paused') {
        ctrls.appendChild(el('button', {
          type: 'button',
          className: 'btn btn-xs btn-primary',
          textContent: t('common.resume'),
          onClick: () => rtcManager.resumeTransfer(peerId, tr.id),
        }));
      }
      if (tr.status !== 'done' && tr.status !== 'canceled' && tr.status !== 'error') {
        ctrls.appendChild(el('button', {
          type: 'button',
          className: 'btn btn-xs btn-ghost',
          textContent: t('common.cancel'),
          onClick: () => rtcManager.cancelTransfer(peerId, tr.id),
        }));
      }

      const warnText = tr.warningKey ? t(tr.warningKey) : tr.warning;
      trList.appendChild(el('div', { className: 'p2p-transfer-card' },
        el('div', { className: 'transfer-row' },
          el('span', { className: 'transfer-name' },
            createIcon(tr.direction === 'send' ? 'arrowUp' : 'arrowDown', 12),
            el('span', { className: 'truncate', textContent: `${tr.name} (${formatBytes(tr.size)})` }),
          ),
          ctrls,
        ),
        el('div', { className: 'progress-track' },
          el('div', {
            className: `progress-fill ${tr.status === 'done' ? 'done' : ''} ${tr.status === 'paused' ? 'paused' : ''} ${tr.status === 'error' || tr.status === 'canceled' ? 'error' : ''}`,
            style: `width:${pct}%`,
          }),
        ),
        el('div', { className: 'transfer-stats' }, statText, warnText ? [createIcon('alert', 12), ` · ${warnText}`] : null),
      ));
    }
    const body = $('p2p-body');
    body.scrollTop = body.scrollHeight;
  }

  function updateTabBadges() {
    const sb = $('stream-badge');
    sb.textContent = String(state.unreadStream);
    sb.classList.toggle('hidden', state.unreadStream <= 0);
    $('files-badge').classList.toggle('hidden', !state.unreadFiles);
  }

  function switchTab(tab) {
    if (tab === 'files' && state.info && (state.info.noDirShare || state.info.dirPaused)) return;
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
      el('div', { className: 'empty-icon' }, createIcon('bolt', 26)),
      el('p', { className: 'empty-title', textContent: t('stream.emptyTitle') }),
      el('p', { className: 'empty-desc', textContent: t('stream.emptyDesc') }),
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

  function showCopyFeedback(btn) {
    if (btn._copyFeedbackTimer) clearTimeout(btn._copyFeedbackTimer);
    btn.classList.add('is-copied');
    btn.replaceChildren(createIcon('check', 14));
    btn._copyFeedbackTimer = setTimeout(() => {
      btn.classList.remove('is-copied');
      btn.replaceChildren(createIcon('copy', 14));
      btn._copyFeedbackTimer = null;
    }, 1400);
  }

  function isOwnMessage(msg) {
    if (!msg) return false;
    // clientId is per-connection and changes after reload; a mismatch must fall through
    // to the stable device identity (IP, then device name) so own history stays on the right.
    if (msg.clientId && state.clientId && msg.clientId === state.clientId) return true;
    if (msg.senderIP && state.selfIP && msg.senderIP === state.selfIP) return true;
    return !!(msg.sender && state.deviceName && msg.sender === state.deviceName);
  }

  function createAvatarNode(msg, own) {
    const name = (msg.sender || '').trim();
    const initial = name ? Array.from(name)[0].toLocaleUpperCase() : '?';
    return el('div', {
      className: `msg-avatar ${own ? 'own' : 'other'}`,
      'aria-hidden': 'true',
      textContent: initial,
    });
  }

  function createMessageCard(msg, ro) {
    const own = isOwnMessage(msg);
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
          type: 'button',
          className: `icon-btn msg-action-btn${revealed ? ' is-active' : ''}`,
          title: revealed ? t('stream.hideTitle') : t('stream.revealTitle'),
          'aria-label': revealed ? t('stream.hideTitle') : t('stream.revealTitle'),
          'aria-pressed': revealed ? 'true' : 'false',
        }, createIcon(revealed ? 'eyeOff' : 'eye', 14));
        revealBtn.addEventListener('click', () => {
          revealed = !revealed;
          if (revealed) state.revealedSensitiveIds.add(msg.id);
          else state.revealedSensitiveIds.delete(msg.id);
          renderMessageTextNode(textNode, msg, sec, revealed);
          revealBtn.replaceChildren(createIcon(revealed ? 'eyeOff' : 'eye', 14));
          revealBtn.title = revealed ? t('stream.hideTitle') : t('stream.revealTitle');
          revealBtn.setAttribute('aria-label', revealBtn.title);
          revealBtn.setAttribute('aria-pressed', revealed ? 'true' : 'false');
          revealBtn.classList.toggle('is-active', revealed);
        });
        actions.appendChild(revealBtn);
      }

      const copyBtn = el('button', {
        type: 'button',
        className: 'icon-btn msg-action-btn',
        title: isSensitive ? t('stream.copySecretTitle') : t('stream.copyTextTitle'),
        'aria-label': isSensitive ? t('stream.copySecretTitle') : t('stream.copyTextTitle'),
      }, createIcon('copy', 14));
      copyBtn.addEventListener('click', () => {
        copyText(msg.text, isSensitive ? t('toast.copiedOriginal') : t('toast.copied'));
        showCopyFeedback(copyBtn);
      });
      actions.appendChild(copyBtn);
    }
    if (!ro && own) {
      actions.appendChild(el('button', {
        type: 'button',
        className: 'icon-btn msg-action-btn msg-action-danger',
        title: t('stream.deleteCardTitle'),
        'aria-label': t('stream.deleteCardTitle'),
        onClick: () => deleteMessage(msg.id),
      }, createIcon('close', 14)));
    }

    const meta = el('div', { className: 'msg-bubble-head' },
      el('span', { className: 'msg-sender', textContent: msg.sender || t('device.anonymous') }),
    );
    if (state.showSenderIP && msg.senderIP) {
      meta.appendChild(el('span', {
        className: 'msg-ip',
        title: msg.senderIP,
        textContent: msg.senderIP,
      }));
    }
    meta.appendChild(el('span', { className: 'msg-time', textContent: formatTime(msg.createdAt) }));
    if (isSensitive) {
      meta.appendChild(el('span', {
        className: 'badge badge-secret',
        textContent: msg.sensitive ? t('stream.badgeManualSecret') : t('stream.badgeAutoSecret'),
      }));
    }
    if (actions.childNodes.length) meta.appendChild(actions);

    const bubbleContent = el('div', { className: 'msg-bubble-content' });
    if (textNode) {
      bubbleContent.appendChild(textNode);
    }
    if (msg.attachments && msg.attachments.length > 0) {
      const attWrap = el('div', { className: 'att-list' });
      for (const att of msg.attachments) {
        attWrap.appendChild(renderAttachment(att));
      }
      bubbleContent.appendChild(attWrap);
    }
    const bubbleMain = el('div', { className: 'msg-bubble-main' }, bubbleContent);
    const bubble = el('div', { className: 'msg-bubble' }, bubbleMain);

    const content = el('div', { className: 'msg-content' }, meta, bubble);

    return el('article', { className: `msg-card ${own ? 'own' : 'other'}`, 'data-msg-id': msg.id || '', tabindex: '0' },
      createAvatarNode(msg, own),
      content,
    );
  }

  function scrollMessagesToBottom() {
    state.streamStickBottom = true;
    const list = $('messages-list');
    list.scrollTop = list.scrollHeight;
    requestAnimationFrame(() => {
      if (list.scrollHeight - list.scrollTop - list.clientHeight < 120) {
        list.scrollTop = list.scrollHeight;
      }
    });
  }

  function stickMessagesToBottom() {
    state.streamStickBottom = true;
    scrollMessagesToBottom();
  }

  function watchCardMediaLayout(card) {
    for (const media of card.querySelectorAll('img, video')) {
      const onLayoutChange = () => {
        if (state.streamStickBottom) scrollMessagesToBottom();
      };
      media.addEventListener('load', onLayoutChange, { once: true });
      media.addEventListener('error', onLayoutChange, { once: true });
    }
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
    const card = createMessageCard(msg, ro);
    list.appendChild(card);
    watchCardMediaLayout(card);
    if (scrollIfNearBottom && (nearBottom || state.messages.length <= 1 || state.streamStickBottom)) {
      scrollMessagesToBottom();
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
      const card = createMessageCard(msg, ro);
      watchCardMediaLayout(card);
      frag.appendChild(card);
    }
    list.innerHTML = '';
    list.appendChild(frag);

    if (scrollIfNearBottom && (nearBottom || state.messages.length <= 1 || state.streamStickBottom)) {
      scrollMessagesToBottom();
    }
  }

  function renderAttachment(att) {
    if (att.isDir) {
      return el('div', { className: 'att-card' },
        el('div', { className: 'att-card-left' },
          el('div', { className: 'att-badge folder' }, createIcon('folder', 18)),
          el('div', { className: 'att-info' },
            el('div', { className: 'att-name', textContent: att.name, title: att.name }),
            el('div', { className: 'att-sub', textContent: t('stream.folderMeta', { count: att.fileCount || 0, size: formatBytes(att.size) }) }),
          ),
        ),
        el('div', { className: 'att-btns' },
          el('button', {
            className: 'btn btn-xs btn-secondary',
            textContent: t('stream.browse'),
            onClick: () => openFolderBrowser(att.relPath, att.name),
          }),
          el('a', {
            className: 'btn btn-xs btn-primary',
            href: zipURL(att.relPath),
            download: `${att.name}.zip`,
            textContent: t('stream.downloadZip'),
          }),
        ),
      );
    }

    if (att.kind === 'image') {
      const wrap = el('div', {
        className: 'att-image-wrap',
        title: t('stream.imageZoomTitle', { name: att.name, size: formatBytes(att.size) }),
        onClick: () => openImageLightbox(att),
      }, el('img', {
        src: downloadURL(att.relPath, true),
        alt: att.name,
        loading: 'lazy',
        decoding: 'async',
      }));
      return el('div', {}, wrap,
        el('div', { className: 'att-sub att-image-actions' },
          el('span', { className: 'att-image-meta', textContent: `${att.name} · ${formatBytes(att.size)}` }),
          el('div', { className: 'att-icon-actions' },
            el('button', {
              type: 'button',
              className: 'icon-btn att-icon-btn',
              title: t('common.copyImage'),
              'aria-label': t('common.copyImage'),
              onClick: () => copyImage(att),
            }, createIcon('copy', 15)),
            el('a', {
              className: 'icon-btn att-icon-btn',
              href: downloadURL(att.relPath),
              download: att.name,
              title: t('common.downloadTitle'),
              'aria-label': t('common.downloadTitle'),
            }, createIcon('download', 15)),
          ),
        ),
      );
    }

    if (att.kind === 'video') {
      return el('div', { className: 'att-media' },
        el('video', { src: downloadURL(att.relPath, true), controls: true, preload: 'metadata' }),
        el('div', { className: 'att-sub', style: 'margin-top:4px;display:flex;gap:8px;align-items:center;' },
          el('span', { textContent: `${att.name} · ${formatBytes(att.size)}` }),
          el('a', { href: downloadURL(att.relPath), download: att.name, textContent: t('common.download'), style: 'color:var(--primary)' }),
        ),
      );
    }

    if (att.kind === 'audio') {
      return el('div', { className: 'att-media' },
        el('audio', { src: downloadURL(att.relPath, true), controls: true, preload: 'metadata' }),
        el('div', { className: 'att-sub', style: 'margin-top:4px;display:flex;gap:8px;align-items:center;' },
          el('span', { textContent: `${att.name} · ${formatBytes(att.size)}` }),
          el('a', { href: downloadURL(att.relPath), download: att.name, textContent: t('common.download'), style: 'color:var(--primary)' }),
        ),
      );
    }

    const canPreview = att.kind === 'text' || att.kind === 'pdf';
    const btns = el('div', { className: 'att-btns' });
    if (canPreview) {
      btns.appendChild(el('button', {
        className: 'btn btn-xs btn-secondary',
        textContent: t('common.preview'),
        onClick: () => openFilePreview(att),
      }));
    }
    btns.appendChild(el('a', {
      className: 'btn btn-xs btn-primary',
      href: downloadURL(att.relPath),
      download: att.name,
      textContent: t('common.download'),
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
      setTimeout(() => stickMessagesToBottom(), 30);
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
    if (isDirInteractionBlocked() || (state.info && state.info.noDirShare)) {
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
      if (err && (err.code === 'DIR_PAUSED' || (typeof err.message === 'string' && err.message.includes('paused')))) {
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
    state.lastBreadcrumbs = crumbs || [];
    const nav = $('breadcrumbs');
    nav.innerHTML = '';
    state.lastBreadcrumbs.forEach((c, idx) => {
      if (idx > 0) nav.appendChild(el('span', { className: 'crumb-sep', textContent: '/' }));
      const isLast = idx === state.lastBreadcrumbs.length - 1;
      const label = c.path === '' ? t('files.root') : c.name;
      nav.appendChild(el('button', {
        className: `crumb ${isLast ? 'current' : ''}`,
        textContent: label,
        onClick: isLast ? null : () => loadFiles(c.path),
      }));
    });
  }

  // ---- Stream Folder Browser (chat folder attachments) ----
  async function openFolderBrowser(rootRel, rootName) {
    if (!rootRel) return;
    rememberModalFocus();
    state.browseRoot = rootRel;
    state.browsePath = rootRel;
    const name = rootName || rootRel.split('/').pop();
    $('folder-browser-zip-btn').href = zipURL(rootRel);
    $('folder-browser-zip-btn').setAttribute('download', `${name}.zip`);
    $('folder-browser-open-btn').classList.toggle('hidden', !(state.info && state.info.hostMode));
    $('folder-browser-list').innerHTML = '';
    $('folder-browser-crumbs').innerHTML = '';
    $('folder-browser-stats').textContent = '';
    $('folder-browser-modal').classList.remove('hidden');
    await loadFolderBrowser(rootRel);
  }

  async function loadFolderBrowser(relPath) {
    state.browsePath = relPath;
    $('folder-browser-list').innerHTML = '';
    try {
      const url = `/api/stream/files?path=${encodeURIComponent(relPath)}&root=${encodeURIComponent(state.browseRoot)}`;
      const data = await apiFetch(url);
      renderFolderBrowser(data);
    } catch (err) {
      toast(err.message, 'error');
      if (err && err.code === 'STREAM_PATH_FORBIDDEN') {
        $('folder-browser-modal').classList.add('hidden');
        if (!anyModalOpen()) restoreModalFocus();
      }
    }
  }

  function renderFolderBrowser(data) {
    const crumbs = $('folder-browser-crumbs');
    crumbs.innerHTML = '';
    const items = data.breadcrumbs || [];
    items.forEach((c, idx) => {
      if (idx > 0) crumbs.appendChild(el('span', { className: 'crumb-sep', textContent: '/' }));
      const isLast = idx === items.length - 1;
      crumbs.appendChild(el('button', {
        className: `crumb ${isLast ? 'current' : ''}`,
        textContent: c.name,
        onClick: isLast ? null : () => loadFolderBrowser(c.path),
      }));
    });
    $('folder-browser-stats').textContent = formatDirStats(data.totalDirs || 0, data.totalFiles || 0);
    const list = $('folder-browser-list');
    list.innerHTML = '';
    const entries = data.entries || [];
    if (entries.length === 0) {
      list.appendChild(el('div', { className: 'empty-state' },
        el('p', { className: 'empty-title', textContent: t('folderBrowser.empty') })));
      return;
    }
    const previewable = ['image', 'video', 'audio', 'pdf', 'text'];
    for (const entry of entries) {
      list.appendChild(el('div', { className: 'folder-browser-row' },
        el('span', { className: `file-icon${entry.isDir ? ' is-folder' : ''}` }, fileIcon(entry.kind)),
        el('span', { className: 'folder-browser-name truncate', textContent: entry.name, title: entry.name }),
        el('span', { className: 'att-sub hide-xs', textContent: entry.isDir ? '—' : formatBytes(entry.size) }),
        el('div', { className: 'att-btns' },
          entry.isDir
            ? el('button', { className: 'btn btn-xs btn-secondary', textContent: t('stream.browse'), onClick: () => loadFolderBrowser(entry.relPath) })
            : (previewable.includes(entry.kind) ? el('button', { className: 'btn btn-xs btn-secondary', textContent: t('common.preview'), onClick: () => openFilePreview(entry) }) : null),
          entry.isDir
            ? el('a', { className: 'btn btn-xs btn-primary', href: zipURL(entry.relPath), download: `${entry.name}.zip`, textContent: t('stream.downloadZip') })
            : el('a', { className: 'btn btn-xs btn-primary', href: downloadURL(entry.relPath), download: entry.name, textContent: t('common.download') }),
        ),
      ));
    }
  }

  function updateBatchBar() {
    const count = state.selectedPaths.size;
    $('batch-bar').classList.toggle('hidden', count === 0);
    $('batch-count').textContent = t('files.batchCount', { count });
    const allChk = $('chk-select-all');
    allChk.checked = state.files.length > 0 && count === state.files.length;
    allChk.indeterminate = count > 0 && count < state.files.length;
  }

  function formatDirStats(totalDirs, totalFiles) {
    const params = { dirs: totalDirs, files: totalFiles };
    if (totalDirs === 1 && totalFiles === 1) return t('files.statsOneDirOneFile', params);
    if (totalDirs === 1) return t('files.statsOneDir', params);
    if (totalFiles === 1) return t('files.statsOneFile', params);
    return t('files.stats', params);
  }

  function renderFiles(totalDirs, totalFiles) {
    state.lastDirTotals = { dirs: totalDirs, files: totalFiles };
    $('dir-stats').textContent = formatDirStats(totalDirs, totalFiles);
    const list = $('files-list');
    $('files-empty').classList.toggle('hidden', state.files.length > 0);
    const frag = document.createDocumentFragment();

    const isHost = !!(state.info && state.info.hostMode);
    const canDelete = state.info && !state.info.readOnly && state.info.allowDelete;
    for (const entry of state.files) {
      let rowNode = null;
      const isSelected = state.selectedPaths.has(entry.relPath);
      const chk = el('input', {
        type: 'checkbox',
        checked: isSelected,
        onChange: (ev) => {
          if (ev.target.checked) state.selectedPaths.add(entry.relPath);
          else state.selectedPaths.delete(entry.relPath);
          if (rowNode) rowNode.classList.toggle('is-selected', ev.target.checked);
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
          textContent: t('files.actionZip'),
          title: t('files.actionZipTitle'),
        }));
      } else {
        if (['image', 'video', 'audio', 'pdf', 'text'].includes(entry.kind)) {
          actions.appendChild(el('button', {
            className: 'btn btn-xs btn-ghost',
            textContent: t('files.actionPreview'),
            title: t('files.actionPreviewTitle'),
            onClick: () => openFilePreview(entry),
          }));
        }
        actions.appendChild(el('a', {
          className: 'btn btn-xs btn-secondary',
          href: downloadURL(entry.relPath),
          download: entry.name,
          textContent: t('files.actionDownload'),
          title: t('files.actionDownloadTitle'),
        }));
      }
      if (canDelete) {
        actions.appendChild(el('button', {
          className: 'btn btn-xs btn-ghost',
          title: t('files.actionDeleteTitle'),
          style: 'color:var(--danger)',
          textContent: t('files.actionDelete'),
          onClick: () => confirmDeleteFiles([entry.relPath]),
        }));
      }

      const nameCell = el('div', { className: 'file-name-cell' },
        el('span', { className: `file-icon${entry.isDir ? ' is-folder' : ''}` }, fileIcon(entry.kind)),
        nameBtn,
      );
      if (isHost) {
        const st = state.accessStats && state.accessStats[entry.relPath];
        if (st && (st.previewCount > 0 || st.downloadCount > 0)) {
          const tipParts = [];
          if (st.previewCount > 0) tipParts.push(t('files.accessTipPreview', { count: st.previewCount }));
          if (st.downloadCount > 0) tipParts.push(t('files.accessTipDownload', { count: st.downloadCount }));
          if (st.lastPeer) tipParts.push(t('files.accessTipLastPeer', { peer: st.lastPeer }));
          if (st.lastAt) tipParts.push(formatTime(st.lastAt));
          const pills = el('span', { className: 'file-access-pills', title: tipParts.join(' · ') });
          if (st.previewCount > 0) {
            pills.appendChild(el('span', { className: 'access-pill access-pill-preview' }, createIcon('eye', 11), ` ${st.previewCount}`));
          }
          if (st.downloadCount > 0) {
            pills.appendChild(el('span', { className: 'access-pill access-pill-download' }, createIcon('download', 11), ` ${st.downloadCount}`));
          }
          nameCell.appendChild(pills);
        }
      }

      rowNode = el('div', { className: `file-row${isSelected ? ' is-selected' : ''}` },
        el('label', { className: 'chk-wrap' }, chk),
        nameCell,
        el('span', { className: 'col-size hide-xs', textContent: entry.isDir ? '—' : formatBytes(entry.size) }),
        el('span', { className: 'col-time hide-sm', textContent: formatTime(entry.modTime) }),
        actions,
      );
      frag.appendChild(rowNode);
    }
    list.innerHTML = '';
    list.appendChild(frag);
    updateBatchBar();
  }

  async function confirmDeleteFiles(paths) {
    if (!paths.length) return;
    const label = paths.length === 1
      ? t('files.deleteSingleLabel', { path: paths[0] })
      : t('files.deleteMultiLabel', { count: paths.length });
    const ok = await openDialog({
      title: t('files.deleteDialogTitle'),
      message: t('files.deleteDialogMessage', { label }),
      confirmText: t('files.deleteDialogConfirm'),
      danger: true,
    });
    if (!ok) return;
    for (const p of paths) {
      try {
        await apiFetch(`/api/files?path=${encodeURIComponent(p)}`, { method: 'DELETE' });
      } catch (err) {
        toast(t('toast.deleteFailed', { path: p, error: err.message }), 'error');
      }
    }
    toast(t('toast.deleteDone'), 'success');
    loadFiles(state.currentPath);
  }

  async function downloadBatchZip() {
    const paths = Array.from(state.selectedPaths);
    if (!paths.length) return;
    toast(t('toast.zipStarting'), 'success');
    try {
      const res = await fetch('/api/zip', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ paths }),
      });
      if (!res.ok) {
        let parsed = null;
        try { parsed = await res.json(); } catch {}
        const code = (parsed && parsed.code) || '';
        const msg = code ? localizeServerError(code, parsed && parsed.error, res.status) : t('error.zipFailed', { status: res.status });
        throw new Error(msg);
      }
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
    rememberModalFocus();
    const modal = $('preview-modal');
    const body = $('preview-body');
    body.innerHTML = '';
    $('preview-title').textContent = att.name;
    $('preview-meta').textContent = att.size ? formatBytes(att.size) : '';
    $('preview-download-btn').href = downloadURL(att.relPath);
    $('preview-download-btn').setAttribute('download', att.name);
    $('preview-copy-image-btn').classList.toggle('hidden', att.kind !== 'image');
    $('preview-prev-btn').classList.toggle('hidden', !showGalleryNav);
    $('preview-next-btn').classList.toggle('hidden', !showGalleryNav);
    $('preview-copy-btn').classList.add('hidden');
    state.previewCopyText = '';
    state.previewState = { att, showGalleryNav, binary: false, truncated: false };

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
      body.appendChild(el('div', { textContent: t('preview.loading') }));
      try {
        const data = await apiFetch(`/api/preview?path=${encodeURIComponent(att.relPath)}`);
        body.innerHTML = '';
        if (data.binary) {
          if (state.previewState) state.previewState.binary = true;
          body.appendChild(el('div', { className: 'empty-state' },
            el('div', { className: 'empty-icon' }, createIcon('harddrive', 26)),
            el('p', { className: 'empty-title', textContent: t('preview.binaryTitle') }),
            el('p', { className: 'empty-desc', textContent: t('preview.binaryDesc') }),
          ));
          return;
        }
        if (data.truncated) {
          if (state.previewState) state.previewState.truncated = true;
          body.appendChild(el('div', { className: 'preview-note', textContent: t('preview.truncated') }));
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
  const DEFAULT_RESUMABLE_THRESHOLD = 8 * 1024 * 1024;
  function getResumableThreshold() {
    const custom = window.__LANBEAM_RESUMABLE_THRESHOLD__;
    return (Number.isFinite(custom) && custom >= 0) ? custom : DEFAULT_RESUMABLE_THRESHOLD;
  }

  function pickResumableChunkSize(size) {
    const custom = window.__LANBEAM_RESUMABLE_CHUNK_SIZE__;
    if (Number.isFinite(custom) && custom >= 256 * 1024) return Math.min(32 * 1024 * 1024, Math.floor(custom));
    if (size < 64 * 1024 * 1024) return 4 * 1024 * 1024;
    if (size <= 512 * 1024 * 1024) return 8 * 1024 * 1024;
    return 16 * 1024 * 1024;
  }

  function fnv1aHex32(bytes, seed) {
    let h = seed >>> 0;
    for (let i = 0; i < bytes.length; i++) {
      h ^= bytes[i];
      h = Math.imul(h, 0x01000193) >>> 0;
    }
    return h.toString(16).padStart(8, '0');
  }

  async function computeFileFingerprint(file) {
    const sampleSize = 64 * 1024;
    const chunks = [];
    const encoder = new TextEncoder();
    chunks.push(encoder.encode(`${file.name}|${file.size}|${file.lastModified || 0}|`));

    if (file.size <= sampleSize * 3) {
      chunks.push(new Uint8Array(await file.arrayBuffer()));
    } else {
      const mid = Math.floor(file.size / 2) - Math.floor(sampleSize / 2);
      const parts = await Promise.all([
        file.slice(0, sampleSize).arrayBuffer(),
        file.slice(mid, mid + sampleSize).arrayBuffer(),
        file.slice(file.size - sampleSize, file.size).arrayBuffer(),
      ]);
      parts.forEach((p) => chunks.push(new Uint8Array(p)));
    }

    let totalLen = 0;
    for (const c of chunks) totalLen += c.length;
    const merged = new Uint8Array(totalLen);
    let pos = 0;
    for (const c of chunks) {
      merged.set(c, pos);
      pos += c.length;
    }

    if (window.crypto && window.crypto.subtle && window.isSecureContext) {
      try {
        const digest = await window.crypto.subtle.digest('SHA-256', merged);
        return Array.from(new Uint8Array(digest)).map((b) => b.toString(16).padStart(2, '0')).join('');
      } catch {}
    }
    // Deterministic 128-bit fallback for HTTP LAN contexts without SubtleCrypto.
    const h1 = fnv1aHex32(merged, 0x811c9dc5);
    const h2 = fnv1aHex32(merged, 0x01000193);
    const h3 = fnv1aHex32(merged.subarray().reverse(), 0x9e3779b9);
    const h4 = fnv1aHex32(merged, (file.size ^ 0x85ebca6b) >>> 0);
    return `fnv-${h1}${h2}${h3}${h4}`;
  }

  function mergeRangesJS(ranges) {
    if (!Array.isArray(ranges) || ranges.length === 0) return [];
    const sorted = ranges
      .filter((r) => r && Number.isFinite(r.start) && Number.isFinite(r.end) && r.end > r.start)
      .sort((a, b) => (a.start !== b.start ? a.start - b.start : a.end - b.end));
    if (!sorted.length) return [];
    const out = [{ start: sorted[0].start, end: sorted[0].end }];
    for (let i = 1; i < sorted.length; i++) {
      const cur = sorted[i];
      const last = out[out.length - 1];
      if (cur.start <= last.end) {
        if (cur.end > last.end) last.end = cur.end;
      } else {
        out.push({ start: cur.start, end: cur.end });
      }
    }
    return out;
  }

  function missingChunks(totalSize, chunkSize, ranges) {
    const merged = mergeRangesJS(ranges);
    const gaps = [];
    let cursor = 0;
    for (const r of merged) {
      if (r.start > cursor) gaps.push({ start: cursor, end: r.start });
      if (r.end > cursor) cursor = r.end;
    }
    if (cursor < totalSize) gaps.push({ start: cursor, end: totalSize });

    const chunks = [];
    for (const g of gaps) {
      for (let off = g.start; off < g.end; off += chunkSize) {
        chunks.push({ start: off, end: Math.min(off + chunkSize, g.end) });
      }
    }
    return chunks;
  }

  function addTransfer(name, totalBytes, totalFiles = 1) {
    const task = {
      id: `${Date.now()}-${Math.random().toString(16).slice(2, 8)}`,
      name,
      totalBytes,
      loadedBytes: 0,
      totalFiles,
      doneFiles: 0,
      speed: 0,
      status: 'uploading', // uploading | paused | done | error | canceled
      error: '',
      errorKey: '',
      errorCode: '',
      resumable: false,
      uploadId: '',
      fileRef: null,
      target: '',
      dir: '',
      fingerprint: '',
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
    state.previewState = null;
  }

  function renderTransfers() {
    if (state.transferRenderTimer) {
      clearTimeout(state.transferRenderTimer);
      state.transferRenderTimer = null;
    }
    if (state.transferHideTimer) {
      clearTimeout(state.transferHideTimer);
      state.transferHideTimer = null;
    }
    state.lastTransferRenderAt = Date.now();
    const panel = $('transfer-panel');
    if (state.transfers.length === 0) {
      panel.classList.add('hidden');
      return;
    }
    panel.classList.remove('hidden');
    const activeCount = state.transfers.filter((item) => item.status === 'uploading').length;
    const hasOngoing = state.transfers.some((item) => item.status === 'uploading' || item.status === 'paused');
    if (!hasOngoing) {
      state.transferHideTimer = setTimeout(() => {
        state.transferHideTimer = null;
        for (const item of state.transfers) {
          item.fileRef = null;
          if (item.xhrs) item.xhrs.clear();
        }
        state.transfers = [];
        renderTransfers();
      }, TRANSFER_PANEL_AUTO_HIDE_MS);
    }
    $('transfer-summary').textContent = activeCount > 0
      ? t('transfer.active', { count: activeCount })
      : t('transfer.completed', { count: state.transfers.length });
    const list = $('transfer-list');
    list.classList.toggle('hidden', state.transferCollapsed);
    $('transfer-toggle').replaceChildren(createIcon(state.transferCollapsed ? 'plus' : 'minus', 14));
    list.innerHTML = '';

    for (const itemTask of state.transfers) {
      const pct = itemTask.totalBytes > 0 ? Math.min(100, Math.round((itemTask.loadedBytes / itemTask.totalBytes) * 100)) : (itemTask.status === 'done' ? 100 : 0);
      let statText = '';
      if (itemTask.status === 'uploading') {
        const prefix = itemTask.totalFiles > 1 ? `${itemTask.doneFiles}/${itemTask.totalFiles} · ` : '';
        const spd = itemTask.speed > 0 ? ` · ${formatBytes(itemTask.speed)}/s` : '';
        const resTag = itemTask.resumable ? t('transfer.resumablePrefix') : '';
        statText = `${resTag}${prefix}${pct}%${spd}`;
      } else if (itemTask.status === 'paused') {
        statText = t('transfer.pausedPct', { pct });
      } else if (itemTask.status === 'done') {
        statText = t('transfer.done');
      } else if (itemTask.status === 'canceled') {
        statText = t('transfer.canceled');
      } else {
        statText = itemTask.errorKey
          ? t(itemTask.errorKey)
          : (itemTask.errorCode ? localizeServerError(itemTask.errorCode, itemTask.error, 0) : (itemTask.error || t('transfer.failed')));
      }

      let rightCtrl;
      if (itemTask.status === 'uploading') {
        rightCtrl = el('div', { className: 'transfer-ctrl-group' },
          itemTask.resumable ? el('button', {
            className: 'btn btn-xs btn-ghost',
            textContent: t('common.pause'),
            onClick: () => pauseTransfer(itemTask),
          }) : null,
          el('button', {
            className: 'btn btn-xs btn-ghost',
            textContent: t('common.cancel'),
            onClick: () => cancelTransfer(itemTask),
          }),
        );
      } else if (itemTask.status === 'paused' && itemTask.resumable && itemTask.fileRef) {
        rightCtrl = el('div', { className: 'transfer-ctrl-group' },
          el('button', {
            className: 'btn btn-xs btn-primary',
            textContent: t('common.resume'),
            onClick: () => resumeTransfer(itemTask),
          }),
          el('button', {
            className: 'btn btn-xs btn-ghost',
            textContent: t('common.cancel'),
            onClick: () => cancelTransfer(itemTask),
          }),
        );
      } else {
        rightCtrl = el('span', { className: 'transfer-stats', textContent: statText });
      }

      const item = el('div', { className: 'transfer-item', 'data-task-id': itemTask.id },
        el('div', { className: 'transfer-row' },
          el('span', { className: 'transfer-name', textContent: itemTask.name, title: itemTask.name }),
          rightCtrl,
        ),
        el('div', { className: 'progress-track' },
          el('div', {
            className: `progress-fill ${itemTask.status === 'done' ? 'done' : ''} ${itemTask.status === 'paused' ? 'paused' : ''} ${itemTask.status === 'error' || itemTask.status === 'canceled' ? 'error' : ''}`,
            style: `width:${pct}%`,
          }),
        ),
        (itemTask.status === 'uploading' || itemTask.status === 'paused') ? el('div', { className: 'transfer-stats', textContent: statText }) : null,
      );
      list.appendChild(item);
    }
  }

  function pauseTransfer(task) {
    if (!task.resumable || task.status !== 'uploading') return;
    task.status = 'paused';
    task.speed = 0;
    for (const xhr of task.xhrs) {
      try { xhr.abort(); } catch {}
    }
    task.xhrs.clear();
    renderTransfers();
  }

  function resumeTransfer(task) {
    if (!task.resumable || !task.fileRef || task.status === 'uploading') return;
    uploadResumableFile(task.fileRef, task.target, task.dir, task);
  }

  function cancelTransfer(task) {
    task.status = 'canceled';
    task.speed = 0;
    for (const xhr of task.xhrs) {
      try { xhr.abort(); } catch {}
    }
    task.xhrs.clear();
    if (task.resumable && task.uploadId) {
      fetch(`/api/upload/resumable/${encodeURIComponent(task.uploadId)}`, { method: 'DELETE' }).catch(() => {});
      task.uploadId = '';
    }
    renderTransfers();
  }

  function putRawFile(url, body, task, onProgress, contentType) {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      task.xhrs.add(xhr);
      xhr.open('PUT', url, true);
      xhr.setRequestHeader('Content-Type', contentType || (body && body.type) || 'application/octet-stream');

      xhr.upload.onprogress = (ev) => {
        if (ev.lengthComputable) onProgress(ev.loaded);
      };
      xhr.onload = () => {
        task.xhrs.delete(xhr);
        if (xhr.status >= 200 && xhr.status < 300) {
          resolve(JSON.parse(xhr.responseText || '{}'));
        } else if (xhr.status === 401) {
          showAuthScreen();
          reject(new Error(t('error.authRequired')));
        } else {
          let parsed = null;
          try { parsed = JSON.parse(xhr.responseText); } catch {}
          if (isHostPausedError(xhr.status, parsed) && !(state.info && state.info.hostMode)) {
            showPausedScreen(parsed && parsed.error);
          }
          const code = (parsed && parsed.code) || '';
          const fallback = (parsed && parsed.error) ? parsed.error : t('error.httpStatus', { status: xhr.status });
          const err = new Error(localizeServerError(code, fallback, xhr.status));
          if (code) err.code = code;
          err.status = xhr.status;
          reject(err);
        }
      };
      xhr.onerror = () => {
        task.xhrs.delete(xhr);
        const err = new Error(t('error.networkInterrupted'));
        err.transient = true;
        err.i18nKey = 'error.networkInterrupted';
        reject(err);
      };
      xhr.onabort = () => {
        task.xhrs.delete(xhr);
        const err = new Error(t('transfer.canceled'));
        err.aborted = true;
        err.i18nKey = 'transfer.canceled';
        reject(err);
      };
      xhr.send(body);
    });
  }

  async function uploadResumableFile(file, target, dir, existingTask = null) {
    const task = existingTask || addTransfer(file.name, file.size, 1);
    task.resumable = true;
    task.fileRef = file;
    task.target = target;
    task.dir = dir || '';
    task.status = 'uploading';
    task.error = '';
    task.errorKey = '';
    task.errorCode = '';
    task.lastTime = Date.now();
    task.lastLoaded = task.loadedBytes || 0;
    renderTransfers();
    if (target === 'stream') stickMessagesToBottom();

    try {
      const fingerprint = task.fingerprint || await computeFileFingerprint(file);
      task.fingerprint = fingerprint;
      const chunkSize = pickResumableChunkSize(file.size);

      const initRes = await apiFetch('/api/upload/resumable/init', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          fileName: file.name,
          size: file.size,
          chunkSize,
          fingerprint,
          target,
          dir: dir || '',
          sender: state.deviceName,
          announce: target === 'stream',
        }),
      });
      if (task.status !== 'uploading') return;

      task.uploadId = initRes.uploadId;
      let serverRanges = initRes.ranges || [];
      let baseUploaded = initRes.uploadedBytes || 0;
      const effectiveChunkSize = initRes.chunkSize || chunkSize;

      if (initRes.resumed && baseUploaded > 0 && file.size > 0) {
        const pct = Math.min(99, Math.round((baseUploaded / file.size) * 100));
        toast(t('toast.resumableResumed', { pct, name: file.name }), 'success');
      }
      task.loadedBytes = baseUploaded;
      task.lastLoaded = baseUploaded;
      renderTransfers();

      const maxRetries = 3;
      for (let attempt = 0; attempt <= maxRetries; attempt++) {
        if (task.status !== 'uploading') return;
        const queue = missingChunks(file.size, effectiveChunkSize, serverRanges);
        if (queue.length === 0) break;

        const inflightLoaded = new Map();
        const updateAggregate = () => {
          let extra = 0;
          for (const v of inflightLoaded.values()) extra += v;
          updateTaskSpeed(task, Math.min(file.size, baseUploaded + extra));
        };

        let nextIdx = 0;
        let roundErr = null;
        const concurrency = Math.min(2, queue.length);

        const worker = async () => {
          while (task.status === 'uploading' && !roundErr) {
            const idx = nextIdx++;
            if (idx >= queue.length) return;
            const ch = queue[idx];
            const blob = file.slice(ch.start, ch.end);
            const url = `/api/upload/resumable/${encodeURIComponent(task.uploadId)}?offset=${ch.start}`;
            try {
              const res = await putRawFile(url, blob, task, (loaded) => {
                inflightLoaded.set(ch.start, loaded);
                updateAggregate();
              }, 'application/octet-stream');
              inflightLoaded.delete(ch.start);
              if (res && Array.isArray(res.ranges)) {
                serverRanges = res.ranges;
                baseUploaded = res.uploadedBytes || baseUploaded;
              } else {
                baseUploaded += (ch.end - ch.start);
              }
              updateAggregate();
            } catch (err) {
              inflightLoaded.delete(ch.start);
              if (err && err.aborted) return;
              roundErr = err;
              return;
            }
          }
        };

        await Promise.all(Array.from({ length: concurrency }, () => worker()));
        if (task.status !== 'uploading') return;
        if (!roundErr) break;

        if (attempt >= maxRetries || (roundErr.status && roundErr.status >= 400 && roundErr.status < 500 && roundErr.status !== 408 && roundErr.status !== 429)) {
          throw roundErr;
        }
        await new Promise((r) => setTimeout(r, 400 * Math.pow(2, attempt)));
        if (task.status !== 'uploading') return;
        try {
          const st = await apiFetch(`/api/upload/resumable/${encodeURIComponent(task.uploadId)}`);
          serverRanges = st.ranges || serverRanges;
          baseUploaded = st.uploadedBytes || baseUploaded;
        } catch {}
      }

      if (task.status !== 'uploading') return;

      await apiFetch(`/api/upload/resumable/${encodeURIComponent(task.uploadId)}/complete`, {
        method: 'POST',
      });
      task.loadedBytes = task.totalBytes;
      task.doneFiles = 1;
      task.status = 'done';
      task.speed = 0;
      task.uploadId = '';
      task.fileRef = null;
      renderTransfers();
    } catch (err) {
      if (task.status === 'canceled' || task.status === 'paused') return;
      if (task.uploadId) {
        task.status = 'paused';
        task.speed = 0;
        task.error = err.message;
        task.errorKey = err.i18nKey || '';
        task.errorCode = err.code || '';
        renderTransfers();
        toast(t('toast.resumablePaused', { name: file.name, error: err.message }), 'warning');
      } else {
        task.status = 'error';
        task.speed = 0;
        task.error = err.message;
        task.errorKey = err.i18nKey || '';
        task.errorCode = err.code || '';
        renderTransfers();
        toast(t('toast.fileUploadFailed', { name: file.name, error: err.message }), 'error');
      }
    }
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
      toast(t('error.dirPaused'), 'error');
      return;
    }
    const files = Array.from(fileList || []);
    if (!files.length) return;
    if (target === 'stream') stickMessagesToBottom();
    const dir = target === 'dir' ? state.currentPath : '';

    const threshold = getResumableThreshold();
    for (const file of files) {
      if (file.size >= threshold) {
        await uploadResumableFile(file, target, dir);
        continue;
      }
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
          task.errorKey = err.i18nKey || '';
          task.errorCode = err.code || '';
          renderTransfers();
          toast(t('toast.fileUploadFailed', { name: file.name, error: err.message }), 'error');
        }
      }
    }
  }

  async function uploadFolderTree(folderName, items, target) {
    // items: Array<{ relPath: string, file: File }> (relPath relative to folderName root)
    if (state.info && state.info.readOnly) return;
    if (target === 'dir' && isDirInteractionBlocked()) {
      toast(t('error.dirPaused'), 'error');
      return;
    }
    if (!items.length) {
      toast(t('toast.folderEmpty'), 'error');
      return;
    }
    if (target === 'stream') stickMessagesToBottom();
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
      toast(t('toast.folderUploadDone', { name: initRes.folderName }), 'success');
    } catch (err) {
      if (task.status !== 'canceled') {
        task.status = 'error';
        task.error = err.message;
        task.errorKey = err.i18nKey || '';
        task.errorCode = err.code || '';
        renderTransfers();
        toast(t('toast.folderUploadFailed', { error: err.message }), 'error');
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
      const rootName = slashIdx > 0 ? rp.slice(0, slashIdx) : t('files.defaultFolderName');
      const innerPath = slashIdx > 0 ? rp.slice(slashIdx + 1) : file.name;
      if (!groups.has(rootName)) groups.set(rootName, []);
      groups.get(rootName).push({ relPath: innerPath, file });
    }
    for (const [rootName, items] of groups.entries()) {
      uploadFolderTree(rootName, items, target);
    }
  }

  async function pickFolderForUpload(target, triggerBtn) {
    if (state.countdownPhase !== 'idle') return;
    if (state.info && state.info.readOnly) return;
    if (target === 'dir' && isDirInteractionBlocked()) {
      toast(t('error.dirPaused'), 'error');
      return;
    }
    if (state.hostStatus && state.hostStatus.canPickFolder) {
      try {
        const picked = await apiFetch('/api/host/pick-folder', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ apply: false }),
        });
        if (picked.canceled || !picked.path) return;
        const folderPath = picked.path;
        startCountdownToast({
          triggerBtn,
          label: (sec) => t('toast.folderUploadCountdown', { seconds: sec }),
          busyLabel: t('toast.folderUploadStarting'),
          action: async () => {
            const res = await apiFetch('/api/host/upload-folder', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({
                path: folderPath,
                target,
                dir: target === 'dir' ? state.currentPath : '',
                sender: state.deviceName,
              }),
            });
            toast(t('toast.folderUploadDone', { name: res.attachment.name }), 'success');
          },
        });
      } catch (err) {
        toast(err.message, 'error');
      }
      return;
    }
    // Remote browser / non-desktop fallback keeps the standard directory input.
    $(target === 'dir' ? 'input-dir-folder' : 'input-stream-folder').click();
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
  function openQRModal(preserveSelection = false) {
    if (!preserveSelection) rememberModalFocus();
    const urls = (state.info && state.info.urls) ? state.info.urls : [{ url: window.location.origin, interface: t('qr.ifaceCurrent'), virtual: false, primary: true }];
    const sel = $('qr-url-select');
    const prevVal = preserveSelection ? sel.value : '';
    sel.innerHTML = '';
    for (const u of urls) {
      const iface = u.interface === 'current' ? t('qr.ifaceCurrent') : (u.interface === 'local' ? t('qr.ifaceLocal') : u.interface);
      const label = `${u.url} (${iface}${u.virtual ? ` · ${t('qr.tagVirtual')}` : ''}${u.primary ? ` · ${t('qr.tagPrimary')}` : ''})`;
      sel.appendChild(el('option', { value: u.url, textContent: label }));
    }
    if (prevVal && urls.some((u) => u.url === prevVal)) {
      sel.value = prevVal;
    }
    const updateQR = () => {
      const url = sel.value || window.location.origin;
      $('qr-url-input').value = url;
      const pinFlag = (state.info && state.info.authRequired) ? ' -H "X-LanBeam-Pin: <PIN>"' : '';
      const tlsFlag = (state.info && state.info.https) ? ' -k' : '';
      $('curl-upload-cmd').textContent = `curl${tlsFlag}${pinFlag} -F "file=@app.exe" ${url}/api/upload`;
      $('curl-msg-cmd').textContent = `curl${tlsFlag}${pinFlag} -d "${t('qr.curlHello')}" ${url}/api/messages`;
      fetch(`/api/qr?url=${encodeURIComponent(url)}`)
        .then((r) => r.text())
        .then((svg) => { $('qr-svg-wrap').innerHTML = svg; })
        .catch(() => { $('qr-svg-wrap').textContent = t('qr.loadFailed'); });
    };
    sel.onchange = updateQR;
    updateQR();

    const qrTlsRow = $('qr-tls-row');
    if (qrTlsRow) {
      const showTls = !!(state.info && state.info.https);
      qrTlsRow.classList.toggle('hidden', !showTls);
      const caLink = $('qr-ca-download-link');
      if (caLink) caLink.classList.toggle('hidden', !(state.info && state.info.tlsCaAvailable));
    }

    const fwAlert = $('qr-fw-alert');
    fwAlert.innerHTML = '';
    const fw = state.info && state.info.firewall;
    if (fw && fw.blocked) {
      fwAlert.classList.remove('hidden');
      fwAlert.appendChild(el('div', { className: 'fw-alert-title', textContent: t('qr.fwAlertTitle') }));
      const reasonText = formatFirewallReason(fw);
      if (reasonText) fwAlert.appendChild(el('div', { textContent: reasonText }));
      const fixCmd = (fw.fixCommands && fw.fixCommands[0]) ? fw.fixCommands[0] : 'lanbeam --allow-firewall';
      fwAlert.appendChild(el('div', { className: 'curl-cmd-row' },
        el('code', { textContent: fixCmd }),
        el('button', {
          className: 'btn btn-xs btn-secondary',
          textContent: t('common.copy'),
          onClick: () => copyText(fixCmd),
        }),
      ));
    } else {
      fwAlert.classList.add('hidden');
    }

    $('qr-modal').classList.remove('hidden');
  }

  // ---- Local Host Control Bar & Persistent QR Panel ----
  function clearHostPinTimer() {
    if (state.hostPinHideTimer !== null) {
      clearTimeout(state.hostPinHideTimer);
      state.hostPinHideTimer = null;
    }
  }

  function hideHostPin() {
    clearHostPinTimer();
    if (!state.hostPinVisible) return;
    state.hostPinVisible = false;
    if (state.hostStatus) renderHostStatus(state.hostStatus);
  }

  function revealHostPinTemporarily() {
    clearHostPinTimer();
    state.hostPinVisible = true;
    if (state.hostStatus) renderHostStatus(state.hostStatus);
    state.hostPinHideTimer = setTimeout(() => {
      state.hostPinHideTimer = null;
      hideHostPin();
    }, HOST_PIN_REVEAL_MS);
  }

  function syncHostQrLayout() {
    const ws = $('workspace');
    const isHost = !!(state.info && state.info.hostMode);
    if (isHost && state.hostQrCollapsed) hideHostPin();
    ws.classList.toggle('host-mode', isHost);
    ws.classList.toggle('qr-collapsed', isHost && state.hostQrCollapsed);
    $('host-bar').classList.toggle('hidden', !isHost);
    $('host-qr-panel').classList.toggle('hidden', !isHost || state.hostQrCollapsed);
    const qrToggleBtn = $('host-qr-toggle-btn');
    qrToggleBtn.textContent = state.hostQrCollapsed ? t('host.showQR') : t('host.hideQR');
    qrToggleBtn.classList.toggle('is-active', isHost && !state.hostQrCollapsed);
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
      state.info.noDirShare = !!st.noDirShare;
      if (st.language) state.info.language = st.language;
      if (st.title) {
        state.info.title = st.title;
        state.info.customTitle = !I18n.isDefaultTitle(st.title);
      }
      state.info.https = !!st.https;
      state.info.tlsCaAvailable = !!st.tlsCaAvailable;
      state.info.tlsFingerprint = st.tlsFingerprint || '';
      applyModeUI(state.info);
    }

    syncHostQrLayout();
    const noDirShare = !!st.noDirShare;
    const pill = $('host-state-pill');
    pill.classList.toggle('paused', !!st.paused);
    pill.classList.toggle('dir-paused', !st.paused && !!st.dirPaused);
    $('host-state-text').textContent = st.paused
      ? t('host.state.paused')
      : (st.dirPaused ? t('host.state.streamOnly') : t('host.state.sharing'));
    const pickDirBtn = $('host-pick-dir-btn');
    if (pickDirBtn) pickDirBtn.textContent = noDirShare ? t('host.pickDirFirst') : t('host.pickDir');
    const dirPauseBtn = $('host-dir-pause-btn');
    dirPauseBtn.textContent = st.dirPaused ? t('host.dirResume') : t('host.dirStop');
    dirPauseBtn.className = `btn btn-xs ${st.dirPaused ? 'btn-primary' : 'btn-secondary'}${noDirShare ? ' hidden' : ''}`;
    const pauseBtn = $('host-pause-btn');
    pauseBtn.textContent = st.paused ? t('host.resumeAll') : t('host.pauseAll');
    pauseBtn.className = `btn btn-xs ${st.paused ? 'btn-primary' : 'btn-secondary'}`;

    const dirNode = $('host-root-dir');
    dirNode.textContent = noDirShare || !st.rootDir ? t('host.noDirShared') : st.rootDir;
    dirNode.title = noDirShare ? '' : (st.rootDir || '');

    $('host-open-dir-btn').classList.toggle('hidden', noDirShare || !st.canOpenFolder);
    const fwBlocked = !!(st.firewall && st.firewall.blocked);
    $('host-fw-btn').classList.toggle('hidden', !fwBlocked || !st.canAllowFirewall);

    const fwNote = $('host-qr-fw-note');
    if (fwBlocked) {
      fwNote.classList.remove('hidden');
      fwNote.textContent = formatFirewallReason(st.firewall) || t('fw.reason.generic');
    } else {
      fwNote.classList.add('hidden');
      fwNote.textContent = '';
    }

    const pinBox = $('host-pin-box');
    if (st.pin !== state.hostPinValue) {
      clearHostPinTimer();
      state.hostPinVisible = false;
      state.hostPinValue = st.pin || '';
    }
    if (st.pin) {
      pinBox.classList.remove('hidden');
      $('host-pin-value').textContent = state.hostPinVisible ? st.pin : '••••';
      $('host-pin-toggle-btn').textContent = state.hostPinVisible ? t('common.hide') : t('common.show');
      $('host-pin-copy-btn').textContent = state.hostPinCopied ? t('common.copied') : t('common.copy');
    } else {
      pinBox.classList.add('hidden');
    }

    const hostTlsBox = $('host-qr-tls-box');
    if (hostTlsBox) {
      hostTlsBox.classList.toggle('hidden', !st.https);
      const caLink = $('host-qr-ca-link');
      if (caLink) caLink.classList.toggle('hidden', !st.tlsCaAvailable);
    }

    const urls = (st.urls && st.urls.length > 0) ? st.urls : [{ url: st.primaryUrl || window.location.origin, interface: 'local', virtual: false, primary: true }];
    const sel = $('host-qr-url-select');
    const prevVal = sel.value;
    sel.innerHTML = '';
    for (const u of urls) {
      const iface = u.interface === 'local' ? t('qr.ifaceLocal') : (u.interface === 'current' ? t('qr.ifaceCurrent') : u.interface);
      const label = `${u.url} (${iface}${u.virtual ? ` · ${t('qr.tagVirtualShort')}` : ''}${u.primary ? ` · ${t('qr.tagPrimary')}` : ''})`;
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
        wrap.textContent = t('qr.loadFailed');
      });
  }

  async function loadHostStatus() {
    try {
      const st = await apiFetch('/api/host/status');
      renderHostStatus(st);
      loadHostUpdateStatus();
      maybePromptNetworkGuard();
    } catch (err) {
      toast(t('toast.hostStatusFailed', { error: err.message }), 'error');
    }
  }

  function randomSixDigitPIN() {
    let out = '';
    const buf = new Uint32Array(1);
    const cryptoObj = window.crypto || window.msCrypto;
    for (let i = 0; i < 6; i++) {
      if (cryptoObj && cryptoObj.getRandomValues) {
        let v = 0;
        do {
          cryptoObj.getRandomValues(buf);
          v = buf[0];
        } while (v >= 4294967290);
        out += String(v % 10);
      } else {
        out += String(Math.floor(Math.random() * 10));
      }
    }
    return out;
  }

  function setNetworkGuardPinVisible(visible) {
    const input = $('ng-pin');
    const btn = $('ng-pin-toggle-btn');
    if (input) input.type = visible ? 'text' : 'password';
    if (btn) {
      btn.textContent = visible ? t('common.hide') : t('common.show');
      btn.setAttribute('aria-pressed', visible ? 'true' : 'false');
    }
  }

  const NET_GUARD_PROFILE_KEYS = {
    home: 'netGuard.profile.home',
    work: 'netGuard.profile.work',
    public: 'netGuard.profile.public',
    unknown: 'netGuard.profile.unknown',
  };
  const NET_GUARD_RISK_KEYS = {
    low: 'netGuard.risk.low',
    medium: 'netGuard.risk.medium',
    high: 'netGuard.risk.high',
  };
  const NET_GUARD_REASON_KEYS = {
    virtual_adapter: 'netGuard.reason.virtual_adapter',
    open_wifi: 'netGuard.reason.open_wifi',
    public_ssid: 'netGuard.reason.public_ssid',
    public_profile: 'netGuard.reason.public_profile',
    work_indicator: 'netGuard.reason.work_indicator',
    unknown_environment: 'netGuard.reason.unknown_environment',
  };

  function openNetworkGuardModal(assessment) {
    state.networkAssessment = assessment;
    rememberModalFocus();
    const profile = assessment.profile || 'unknown';
    const badge = $('ng-profile');
    const profileKey = NET_GUARD_PROFILE_KEYS[profile] || 'netGuard.profile.unknown';
    const riskKey = NET_GUARD_RISK_KEYS[assessment.riskLevel] || 'netGuard.risk.high';
    badge.textContent = `${t(profileKey)} · ${t(riskKey)}`;
    badge.className = `net-guard-badge profile-${profile}`;
    const sig = assessment.signals || {};
    const parts = [];
    if (sig.ssid) parts.push(`SSID: ${sig.ssid}`);
    if (sig.networkCategory) parts.push(sig.networkCategory);
    if (sig.dnsSuffix) parts.push(sig.dnsSuffix);
    $('ng-signals').textContent = parts.join(' · ');
    const reasons = $('ng-reasons');
    reasons.innerHTML = '';
    (sig.reasons || []).forEach((code) => {
      const reasonKey = NET_GUARD_REASON_KEYS[code];
      if (!reasonKey) return;
      const li = document.createElement('li');
      li.textContent = t(reasonKey);
      reasons.appendChild(li);
    });
    $('ng-pin').value = randomSixDigitPIN();
    setNetworkGuardPinVisible(false);
    $('ng-https').checked = true;
    $('network-guard-modal').classList.remove('hidden');
  }

  async function maybePromptNetworkGuard() {
    if (!(state.info && state.info.hostMode) || state.networkPromptChecked) return;
    state.networkPromptChecked = true;
    try {
      const assessment = await apiFetch('/api/host/network');
      state.networkAssessment = assessment;
      if (assessment && assessment.shouldPrompt) openNetworkGuardModal(assessment);
    } catch (_) {
      // Detection must never block the host workspace.
    }
  }

  async function applyNetworkGuard(mode) {
    const assess = state.networkAssessment;
    if (!assess || !assess.fingerprint) return;
    const modal = $('network-guard-modal');
    const rememberDecision = async (decision) => apiFetch('/api/host/network/decision', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ fingerprint: assess.fingerprint, decision }),
    });
    const closeModal = () => {
      modal.classList.add('hidden');
      if (!anyModalOpen()) restoreModalFocus();
    };
    if (mode === 'dismiss') {
      try {
        await rememberDecision('dismissed');
        closeModal();
        toast(t('netGuard.toastDismissed'), 'success');
      } catch (err) {
        toast(t('netGuard.toastError', { error: err.message }), 'error');
      }
      return;
    }
    const useHTTPS = mode === 'pin' ? false : ($('ng-https').checked || mode === 'hardened');
    const usePIN = mode !== 'https';
    let pin = usePIN ? $('ng-pin').value.trim() : '';
    if (usePIN && !pin) pin = randomSixDigitPIN();
    const patch = { https: useHTTPS };
    if (usePIN) patch.pin = pin;
    try {
      // Remember before switching scheme: a protocol switch closes the old HTTP connection.
      await rememberDecision('hardened');
      const res = await apiFetch('/api/host/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(patch),
      });
      closeModal();
      toast(t('netGuard.toastHardened'), 'success');
      if ((res.portChanged || res.schemeChanged) && res.bootstrapUrl) {
        const isDesktopWebView = !!(window.chrome && window.chrome.webview);
        if (res.schemeChanged && isDesktopWebView) {
          setTimeout(() => { window.location.href = res.bootstrapUrl; }, 5000);
          return;
        }
        setTimeout(() => { window.location.href = res.bootstrapUrl; }, 250);
        return;
      }
      if (res.status) renderHostStatus(res.status);
    } catch (err) {
      await rememberDecision('').catch(() => {});
      toast(t('netGuard.toastError', { error: err.message }), 'error');
    }
  }

  async function loadHostUpdateStatus() {
    if (!(state.info && state.info.hostMode)) return;
    try {
      const u = await apiFetch('/api/host/update/status');
      state.updateState = u;
      renderUpdateUI();
    } catch {
      // Quietly ignore if update status is temporarily unavailable
    }
  }

  function renderUpdateUI() {
    const btn = $('host-update-btn');
    const txt = $('host-update-btn-text');
    if (!btn || !txt) return;
    const isHost = !!(state.info && state.info.hostMode);
    const u = state.updateState;
    const activeTransfer = u && (u.status === 'downloading' || u.status === 'verifying' || u.status === 'ready' || u.status === 'installing');
    const shouldShow = isHost && u && ((u.available && !u.skipped) || activeTransfer);
    btn.classList.toggle('hidden', !shouldShow);
    if (shouldShow) {
      const ver = u.latestVersion ? `v${u.latestVersion}` : '';
      if (u.status === 'downloading') {
        const pct = u.totalBytes > 0 ? Math.min(100, Math.round((u.downloadedBytes / u.totalBytes) * 100)) : 0;
        txt.textContent = t('update.btnDownloading', { pct });
      } else if (u.status === 'verifying') {
        txt.textContent = t('update.btnVerifying');
      } else if (u.status === 'ready') {
        txt.textContent = ver ? t('update.btnReadyVer', { version: ver }) : t('update.btnReady');
      } else if (u.status === 'installing') {
        txt.textContent = t('update.btnInstalling');
      } else {
        txt.textContent = ver ? t('update.btnAvailableVer', { version: ver }) : t('update.btnDefault');
      }
    }

    const modal = $('host-update-modal');
    if (!modal || modal.classList.contains('hidden') || !u) return;
    $('host-update-title').textContent = u.latestVersion
      ? t('update.titleVersion', { version: `v${u.latestVersion}` })
      : t('update.titleGeneric');
    $('update-mode-pill').textContent = u.portable ? t('update.modePortable') : t('update.modeInstaller');
    $('update-version-compare').textContent = `v${u.currentVersion || '-'} → v${u.latestVersion || '-'}${u.prerelease ? t('update.prereleaseTag') : ''}`;
    const relLink = $('update-release-link');
    if (u.releaseUrl) {
      relLink.href = u.releaseUrl;
      relLink.classList.remove('hidden');
    } else {
      relLink.classList.add('hidden');
    }
    $('update-notes').textContent = u.releaseNotes || t('update.noNotes');

    const progBox = $('update-progress-box');
    const progFill = $('update-progress-fill');
    const progText = $('update-progress-text');
    const showProg = u.status === 'downloading' || u.status === 'verifying' || u.status === 'ready' || u.status === 'installing';
    progBox.classList.toggle('hidden', !showProg);
    if (showProg) {
      const pct = u.totalBytes > 0 ? Math.min(100, Math.round((u.downloadedBytes / u.totalBytes) * 100)) : (u.status === 'ready' || u.status === 'installing' ? 100 : 0);
      progFill.style.width = `${pct}%`;
      if (u.status === 'downloading') {
        progText.textContent = t('update.progressDownloading', {
          asset: u.assetName || 'LanBeam',
          loaded: formatBytes(u.downloadedBytes || 0),
          total: formatBytes(u.totalBytes || 0),
          pct,
        });
      } else if (u.status === 'verifying') {
        progText.textContent = t('update.progressVerifying');
      } else if (u.status === 'ready') {
        progText.textContent = u.portable ? t('update.progressReadyPortable') : t('update.progressReadyInstaller');
      } else if (u.status === 'installing') {
        progText.textContent = u.portable ? t('update.progressInstallingPortable') : t('update.progressInstallingInstaller');
      }
    }

    const errEl = $('update-error');
    if (u.status === 'error' && u.error) {
      errEl.textContent = u.error;
      errEl.classList.remove('hidden');
    } else {
      errEl.textContent = '';
      errEl.classList.add('hidden');
    }

    const actionBtn = $('update-action-btn');
    const skipBtn = $('update-skip-btn');
    skipBtn.classList.toggle('hidden', u.status === 'downloading' || u.status === 'verifying' || u.status === 'installing');
    if (u.status === 'downloading' || u.status === 'verifying' || u.status === 'installing') {
      actionBtn.disabled = true;
      actionBtn.textContent = u.status === 'verifying'
        ? t('update.actionVerifying')
        : (u.status === 'installing' ? t('update.actionInstalling') : t('update.actionDownloading'));
    } else if (u.status === 'ready') {
      actionBtn.disabled = false;
      actionBtn.textContent = u.portable ? t('update.actionReplaceRestart') : t('update.actionInstallNow');
    } else if (!u.canInstall) {
      actionBtn.disabled = true;
      actionBtn.textContent = t('update.actionMissingChecksum');
    } else {
      actionBtn.disabled = false;
      actionBtn.textContent = u.assetSize > 0
        ? t('update.downloadAndInstallSize', { size: formatBytes(u.assetSize) })
        : t('update.downloadAndInstall');
    }
  }

  function openHostUpdateModal() {
    rememberModalFocus();
    $('host-update-modal').classList.remove('hidden');
    renderUpdateUI();
  }

  async function triggerInstallUpdate() {
    try {
      const st = await apiFetch('/api/host/update/install', { method: 'POST' });
      state.updateState = st;
      renderUpdateUI();
      toast(t('update.toastInstalling'), 'success');
    } catch (err) {
      toast(err.message, 'error');
      await loadHostUpdateStatus();
    }
  }

  function setHostSettingsPinVisible(visible) {
    const input = $('hs-pin');
    const btn = $('hs-pin-toggle-btn');
    if (input) input.type = visible ? 'text' : 'password';
    if (btn) {
      btn.textContent = visible ? t('common.hide') : t('common.show');
      btn.setAttribute('aria-pressed', visible ? 'true' : 'false');
    }
  }

  function renderHostSettingsPin() {
    const pin = $('hs-pin').value;
    const enabled = !!pin;
    const manual = !$('hs-pin-manual-box').classList.contains('hidden');
    const enableBtn = $('hs-pin-enable-btn');
    const preview = $('hs-pin-preview');
    const hint = $('hs-pin-hint');
    const hintKey = !enabled ? 'settings.pinHintOff' : manual ? 'settings.pinHintManual' : 'settings.pinHintRandom';
    enableBtn.textContent = t(enabled ? 'settings.pinEnabled' : 'settings.pinDisabled');
    enableBtn.setAttribute('data-i18n', enabled ? 'settings.pinEnabled' : 'settings.pinDisabled');
    enableBtn.setAttribute('aria-pressed', enabled ? 'true' : 'false');
    enableBtn.classList.toggle('active', enabled);
    preview.textContent = enabled
      ? (/^\d{6}$/.test(pin) ? pin.slice(0, 3) + ' ' + pin.slice(3) : pin)
      : t('settings.pinDisabled');
    preview.classList.toggle('off', !enabled);
    $('hs-pin-random-btn').disabled = !enabled;
    $('hs-pin-manual-btn').disabled = !enabled;
    hint.textContent = t(hintKey);
    hint.setAttribute('data-i18n', hintKey);
  }

  function setHostSettingsPinMode(manual) {
    const pinInput = $('hs-pin');
    if (manual && !pinInput.value) {
      pinInput.value = randomSixDigitPIN();
    }
    if (!manual && !/^\d{6}$/.test(pinInput.value)) {
      pinInput.value = randomSixDigitPIN();
    }
    setHostSettingsPinVisible(false);
    $('hs-pin-manual-box').classList.toggle('hidden', !manual);
    $('hs-pin-preview-box').classList.toggle('hidden', manual);
    renderHostSettingsPin();
  }

  function randomizeHostSettingsPin() {
    $('hs-pin').value = randomSixDigitPIN();
    setHostSettingsPinVisible(false);
    renderHostSettingsPin();
  }

  function setInboxCleanupInputsEnabled(enabled) {
    ['hs-inbox-max-mb', 'hs-inbox-retain-days'].forEach((id) => {
      const el = $(id);
      if (el) el.disabled = !enabled;
    });
    $('hs-cleanup-extra').classList.toggle('hidden', !enabled);
  }

  function renderInboxCleanupInfo(snap) {
    const el = $('hs-inbox-cleanup-info');
    if (!el) return;
    if (!snap || (snap.enabled === false && !(snap.deletedCount > 0))) {
      el.textContent = t('settings.inboxCleanupDisabled');
      return;
    }
    el.textContent = t('settings.inboxCleanupUsage', {
      count: String(snap.fileCount || 0),
      size: formatBytes(snap.usageBytes || 0),
      deleted: String(snap.deletedCount || 0),
    });
  }

  async function loadInboxCleanupInfo() {
    try {
      renderInboxCleanupInfo(await apiFetch('/api/host/inbox-cleanup'));
    } catch (_) {
      /* Keep the previous usage text when a transient status fetch fails. */
    }
  }

  function openHostSettingsModal() {
    const st = state.hostStatus;
    if (!st) return;
    rememberModalFocus();
    setHostSettingsLanguage(I18n.normalizeLang(st.language) || I18n.getLang());
    $('hs-port').value = String(st.port || 7010);
    $('hs-inbox').value = st.inboxDir || '';
    const inboxCleanupEnabled = st.inboxCleanupEnabled !== false;
    $('hs-inbox-cleanup').checked = inboxCleanupEnabled;
    $('hs-inbox-max-mb').value = String(st.inboxMaxMB || 1024);
    $('hs-inbox-retain-days').value = String(st.inboxRetainDays || 7);
    setInboxCleanupInputsEnabled(inboxCleanupEnabled);
    loadInboxCleanupInfo();
    $('hs-pin').value = st.pin || '';
    setHostSettingsPinVisible(false);
    const pinManual = !!st.pin && !/^\d{6}$/.test(st.pin);
    $('hs-pin-manual-box').classList.toggle('hidden', !pinManual);
    $('hs-pin-preview-box').classList.toggle('hidden', pinManual);
    renderHostSettingsPin();
    $('hs-readonly').checked = !!st.readOnly;
    $('hs-allow-delete').checked = !!st.allowDelete;
    $('hs-persist').checked = !!st.persist;
    $('hs-show-ip').checked = !!st.showSenderIP;
    const idleEnabled = st.trayIdleAutoPause !== false;
    $('hs-tray-idle-auto-pause').checked = idleEnabled;
    $('hs-tray-idle-minutes').value = String(st.trayIdleMinutes || 10);
    $('hs-tray-idle-minutes').disabled = !idleEnabled;
    $('hs-idle-extra').classList.toggle('hidden', !idleEnabled);
    $('hs-https').checked = !!st.https;
    $('hs-https-extra').classList.toggle('hidden', !st.https);
    $('hs-tls-cert').value = st.tlsCertFile || '';
    $('hs-tls-key').value = st.tlsKeyFile || '';
    const tlsInfoBox = $('hs-tls-info-box');
    tlsInfoBox.classList.toggle('hidden', !st.https);
    $('hs-tls-fingerprint').textContent = st.tlsFingerprint || '-';
    $('hs-tls-ca-download').classList.toggle('hidden', !st.tlsCaAvailable);
    const autoUpdEl = $('hs-auto-update');
    if (autoUpdEl) autoUpdEl.checked = st.autoUpdate !== false;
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
      case 'download': return { label: t('access.actionDownload'), toastKey: 'access.toastDownload', cls: 'download', iconName: 'download' };
      case 'zip': return { label: t('access.actionZip'), toastKey: 'access.toastZip', cls: 'zip', iconName: 'zip' };
      default: return { label: t('access.actionPreview'), toastKey: 'access.toastPreview', cls: 'preview', iconName: 'eye' };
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
      ? t('access.summaryAll', { total: state.accessLogs.length })
      : t('access.summaryFiltered', { shown: filtered.length, total: state.accessLogs.length });

    list.innerHTML = '';
    if (filtered.length === 0) {
      list.appendChild(el('div', { className: 'empty-state' },
        el('div', { className: 'empty-icon' }, createIcon('activity', 26)),
        el('p', { className: 'empty-title', textContent: state.accessLogs.length === 0 ? t('access.emptyTitle') : t('access.emptyFilteredTitle') }),
        el('p', { className: 'empty-desc', textContent: t('access.emptyDesc') }),
      ));
      return;
    }

    const frag = document.createDocumentFragment();
    for (const item of filtered) {
      const meta = accessActionMeta(item.action);
      const peerText = item.peerName
        ? (item.peerIP ? `${item.peerName} (${item.peerIP})` : item.peerName)
        : (item.peerIP || t('device.unknown'));
      const pathText = item.paths && item.paths.length > 1
        ? t('access.includesPaths', { paths: item.paths.join(t('access.pathSeparator')) })
        : (item.path || '');
      const main = el('div', { className: 'access-main' },
        el('div', { className: 'access-name', textContent: item.name || item.path || t('access.sharedRoot'), title: item.name || item.path || '' }),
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
        el('span', { className: `access-action-tag ${meta.cls}` }, createIcon(meta.iconName, 12), meta.label),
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
        renderAccessLogs();
      }
    } catch {
      // Non-fatal: keep UI responsive if host endpoint is temporarily unavailable
    }
  }

  function openAboutModal() {
    rememberModalFocus();
    applyDisplayTitle();
    const verEl = $('about-version');
    if (verEl) {
      const ver = (state.info && state.info.version) ? `v${state.info.version}` : 'v1.1.0';
      verEl.textContent = ver;
    }
    $('about-modal').classList.remove('hidden');
  }

  async function openHostAccessModal() {
    rememberModalFocus();
    state.unreadAccessCount = 0;
    updateAccessBadge();
    $('host-access-modal').classList.remove('hidden');
    renderAccessLogs();
    await loadHostAccessLogs();
  }

  async function reloadAfterHostConfig(prevRootDir) {
    if (state.hostStatus && state.hostStatus.rootDir !== prevRootDir) {
      state.currentPath = '';
      state.selectedPaths.clear();
      state.unreadAccessCount = 0;
      updateAccessBadge();
    }
    const skipFiles = !!(state.info && state.info.noDirShare);
    const tasks = [loadMessages(), skipFiles ? Promise.resolve() : loadFiles(state.currentPath)];
    if (state.info && state.info.hostMode) {
      tasks.push(loadHostAccessLogs());
    }
    await Promise.all(tasks);
    connectSSE();
  }

  // ---- Event Wiring ----
  function bindEvents() {
    const messagesList = $('messages-list');
    messagesList.addEventListener('scroll', () => {
      state.streamStickBottom = messagesList.scrollHeight - messagesList.scrollTop - messagesList.clientHeight < 120;
    }, { passive: true });

    // Language switcher triggers & options (Topbar + Auth + Paused)
    document.querySelectorAll('[data-lang-trigger="1"]').forEach((btn) => {
      btn.addEventListener('click', (ev) => {
        ev.stopPropagation();
        toggleLangPopover(btn);
      });
    });
    document.querySelectorAll('.lang-option[data-lang-choice]').forEach((btn) => {
      btn.addEventListener('click', () => {
        const chosen = btn.getAttribute('data-lang-choice');
        closeLangPopover();
        if (chosen) setLanguage(chosen, { syncHost: true });
      });
    });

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
          let data = null;
          try { data = await res.json(); } catch {}
          const code = (data && data.code) || 'INVALID_PIN';
          errNode.textContent = localizeServerError(code, data && data.error, res.status);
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

    // Peers popover & global outside click dismissal
    $('peers-btn').addEventListener('click', (ev) => {
      ev.stopPropagation();
      closeLangPopover();
      const pop = $('peers-popover');
      const willOpen = pop.classList.contains('hidden');
      pop.classList.toggle('hidden', !willOpen);
      $('peers-btn').setAttribute('aria-expanded', willOpen ? 'true' : 'false');
    });
    document.addEventListener('click', (ev) => {
      if (!$('peers-popover').contains(ev.target)) {
        closePeersPopover();
      }
      const langPop = $('lang-popover');
      if (langPop && !langPop.contains(ev.target)) {
        closeLangPopover();
      }
    });
    window.addEventListener('resize', closeLangPopover);

    // Device rename
    $('device-btn').addEventListener('click', async () => {
      const next = await openDialog({
        title: t('device.renameTitle'),
        message: t('device.renameMessage'),
        inputDefault: state.deviceName,
        placeholder: t('device.renamePlaceholder'),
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
    $('qr-btn').addEventListener('click', () => openQRModal(false));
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
      if (state.hostPinVisible) hideHostPin();
      else revealHostPinTemporarily();
    });
    $('host-pin-copy-btn').addEventListener('click', async () => {
      const pin = state.hostStatus && state.hostStatus.pin;
      if (!pin) return;
      if (!await copyText(pin)) return;
      clearTimeout(state.hostPinCopiedTimer);
      state.hostPinCopied = true;
      if (state.hostStatus) renderHostStatus(state.hostStatus);
      state.hostPinCopiedTimer = setTimeout(() => {
        state.hostPinCopiedTimer = null;
        state.hostPinCopied = false;
        if (state.hostStatus) renderHostStatus(state.hostStatus);
      }, HOST_PIN_COPIED_FEEDBACK_MS);
    });
    $('host-qr-refresh-btn').addEventListener('click', async () => {
      try {
        const res = await apiFetch('/api/host/refresh-network', { method: 'POST' });
        renderHostStatus(res.status);
        toast(t('toast.networkRefreshed'), 'success');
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
          toast(t('toast.dirSwitched'), 'success');
        } catch (err) {
          toast(err.message, 'error');
        }
        return;
      }
      const nextDir = await openDialog({
        title: t('host.pickDirDialogTitle'),
        message: t('host.pickDirDialogMessage'),
        inputDefault: prevRoot,
        placeholder: t('host.pickDirDialogPlaceholder'),
        confirmText: t('host.pickDirDialogConfirm'),
      });
      if (!nextDir || !nextDir.trim()) return;
      try {
        const res = await apiFetch('/api/host/config', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ rootDir: nextDir.trim(), noDirShare: false, dirPaused: false }),
        });
        renderHostStatus(res.status);
        await reloadAfterHostConfig(prevRoot);
        toast(t('toast.dirSwitched'), 'success');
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
    $('folder-browser-open-btn').addEventListener('click', async () => {
      try {
        await apiFetch('/api/host/open-folder', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ path: state.browsePath || state.browseRoot }),
        });
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    $('host-browser-btn').addEventListener('click', async () => {
      try {
        await apiFetch('/api/host/open-browser', { method: 'POST' });
        toast(t('toast.openedInBrowser'), 'success');
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    async function toggleDirPause() {
      const hs = state.hostStatus || {};
      if (hs.noDirShare) return;
      const resuming = !!hs.dirPaused;
      try {
        const res = resuming
          ? await apiFetch('/api/host/dir-pause', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ paused: false }),
            })
          : await apiFetch('/api/host/config', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ noDirShare: true }),
            });
        renderHostStatus(res.status);
        renderMessages(false);
        toast(resuming ? t('toast.hostDirResumed') : t('toast.hostDirPaused'), 'success');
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
        toast(nextPaused ? t('toast.hostAllPaused') : t('toast.hostAllResumed'), 'success');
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
          toast(t('toast.fwAllowed'), 'success');
        } else {
          toast(t('toast.fwStillBlocked'), 'error');
        }
      } catch (err) {
        toast(err.message, 'error');
      } finally {
        btn.disabled = false;
      }
    });
    $('host-access-btn').addEventListener('click', openHostAccessModal);
    $('host-update-btn').addEventListener('click', openHostUpdateModal);
    $('update-action-btn').addEventListener('click', async () => {
      const u = state.updateState;
      if (!u) return;
      if (u.status === 'ready') {
        await triggerInstallUpdate();
        return;
      }
      state.autoInstallAfterDownload = true;
      try {
        const st = await apiFetch('/api/host/update/download', { method: 'POST' });
        state.updateState = st;
        renderUpdateUI();
      } catch (err) {
        state.autoInstallAfterDownload = false;
        toast(err.message, 'error');
      }
    });
    $('update-skip-btn').addEventListener('click', async () => {
      const u = state.updateState;
      try {
        const st = await apiFetch('/api/host/update/skip', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ version: (u && u.latestVersion) || '' }),
        });
        state.updateState = st;
        $('host-update-modal').classList.add('hidden');
        renderUpdateUI();
        toast(t('update.toastSkipped'), '');
      } catch (err) {
        toast(err.message, 'error');
      }
    });
    $('about-check-update-btn').addEventListener('click', async () => {
      if (!(state.info && state.info.hostMode)) {
        window.open('https://github.com/bailicode/lan-beam/releases', '_blank', 'noopener,noreferrer');
        return;
      }
      const btn = $('about-check-update-btn');
      state.checkingUpdate = true;
      btn.disabled = true;
      btn.textContent = t('update.checking');
      try {
        const st = await apiFetch('/api/host/update/check', { method: 'POST' });
        state.updateState = st;
        renderUpdateUI();
        if (st.available) {
          $('about-modal').classList.add('hidden');
          openHostUpdateModal();
        } else if (st.status === 'error') {
          toast(st.error || t('update.toastCheckFailed'), 'error');
        } else {
          toast(t('update.toastUpToDate', { version: st.currentVersion || '' }), 'success');
        }
      } catch (err) {
        toast(err.message, 'error');
      } finally {
        state.checkingUpdate = false;
        btn.disabled = false;
        btn.textContent = t('about.checkUpdates');
      }
    });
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
        renderAccessLogs();
        renderFiles(state.lastDirTotals.dirs, state.lastDirTotals.files);
        toast(t('toast.accessCleared'), 'success');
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
        renderAccessLogs();
      });
    });
    $('host-settings-btn').addEventListener('click', openHostSettingsModal);
    $('hs-pin-toggle-btn').addEventListener('click', () => {
      setHostSettingsPinVisible($('hs-pin').type === 'password');
    });
    $('hs-pin-enable-btn').addEventListener('click', () => {
      if ($('hs-pin').value) $('hs-pin').value = '';
      else randomizeHostSettingsPin();
      setHostSettingsPinVisible(false);
      $('hs-pin-manual-box').classList.add('hidden');
      $('hs-pin-preview-box').classList.remove('hidden');
      renderHostSettingsPin();
    });
    $('hs-pin-random-btn').addEventListener('click', randomizeHostSettingsPin);
    $('hs-pin-manual-btn').addEventListener('click', () => setHostSettingsPinMode(true));
    $('hs-pin-random-back-btn').addEventListener('click', () => setHostSettingsPinMode(false));
    $('hs-pin').addEventListener('input', renderHostSettingsPin);
    $('hs-port-default').addEventListener('click', () => { $('hs-port').value = '7010'; });
    $('hs-https').addEventListener('change', (ev) => {
      $('hs-https-extra').classList.toggle('hidden', !ev.target.checked);
    });
    $('ng-random-btn').addEventListener('click', () => {
      $('ng-pin').value = randomSixDigitPIN();
      setNetworkGuardPinVisible(true);
    });
    $('ng-pin-toggle-btn').addEventListener('click', () => {
      setNetworkGuardPinVisible($('ng-pin').type === 'password');
    });
    $('ng-harden-btn').addEventListener('click', () => applyNetworkGuard('hardened'));
    $('ng-pin-only-btn').addEventListener('click', () => applyNetworkGuard('pin'));
    $('ng-https-only-btn').addEventListener('click', () => applyNetworkGuard('https'));
    $('ng-dismiss-btn').addEventListener('click', () => applyNetworkGuard('dismiss'));
    $('btn-toggle-sensitive').addEventListener('click', () => {
      setComposerSensitive(!state.composerSensitive);
    });
    $('hs-tray-idle-auto-pause').addEventListener('change', (ev) => {
      $('hs-tray-idle-minutes').disabled = !ev.target.checked;
      $('hs-idle-extra').classList.toggle('hidden', !ev.target.checked);
    });
    $('hs-inbox-cleanup').addEventListener('change', (ev) => {
      setInboxCleanupInputsEnabled(ev.target.checked);
    });
    $('hs-inbox-cleanup-open').addEventListener('click', async () => {
      try {
        await apiFetch('/api/host/open-inbox', { method: 'POST' });
      } catch (err) {
        toast(err && err.message ? err.message : t('toast.openFolderFailed'), 'error');
      }
    });
    $('hs-inbox-cleanup-run').addEventListener('click', () => {
      startCountdownToast({
        triggerBtn: $('hs-inbox-cleanup-run'),
        label: (sec) => t('settings.inboxCleanupClearCountdown', { seconds: sec }),
        busyLabel: t('settings.inboxCleanupClearing'),
        action: async () => {
          const snap = await apiFetch('/api/host/inbox-cleanup/run', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ force: true }),
          });
          renderInboxCleanupInfo(snap);
          toast(snap.deferred
            ? t('toast.inboxCleanupDeferred')
            : snap.deletedCount > 0
              ? t('toast.inboxCleanupClearDone', { count: String(snap.deletedCount), size: formatBytes(snap.deletedBytes || 0) })
              : t('toast.inboxCleanupNothing'),
          snap.deferred ? 'error' : 'success');
        },
      });
    });
    $('host-settings-form').addEventListener('submit', async (ev) => {
      ev.preventDefault();
      const st = state.hostStatus;
      const prevRoot = st ? st.rootDir : '';
      const portNum = parseInt($('hs-port').value, 10);
      if (Number.isNaN(portNum) || portNum < 0 || portNum > 65535) {
        $('hs-more-details').open = true;
        toast(t('toast.invalidPort'), 'error');
        return;
      }
      const trayIdleAutoPause = $('hs-tray-idle-auto-pause').checked;
      const trayIdleMinutes = parseInt($('hs-tray-idle-minutes').value, 10);
      if (Number.isNaN(trayIdleMinutes) || trayIdleMinutes < 1 || trayIdleMinutes > 1440) {
        $('hs-more-details').open = true;
        toast(t('toast.invalidIdleMinutes'), 'error');
        return;
      }
      const inboxDir = $('hs-inbox').value.trim();
      const inboxCleanupEnabled = $('hs-inbox-cleanup').checked;
      const inboxMaxMB = parseInt($('hs-inbox-max-mb').value, 10);
      const inboxRetainDays = parseInt($('hs-inbox-retain-days').value, 10);
      if (inboxCleanupEnabled && (
        Number.isNaN(inboxMaxMB) || inboxMaxMB < 100 || inboxMaxMB > 51200 ||
        Number.isNaN(inboxRetainDays) || inboxRetainDays < 1 || inboxRetainDays > 365
      )) {
        $('hs-more-details').open = true;
        toast(t('toast.invalidInboxCleanup'), 'error');
        return;
      }
      const pin = $('hs-pin').value;
      const readOnly = $('hs-readonly').checked;
      const allowDelete = $('hs-allow-delete').checked;
      const persist = $('hs-persist').checked;
      const showSenderIP = $('hs-show-ip').checked;
      const nextLang = getHostSettingsLanguage();
      const https = $('hs-https').checked;
      const tlsCertFile = $('hs-tls-cert').value.trim();
      const tlsKeyFile = $('hs-tls-key').value.trim();
      const autoUpdate = $('hs-auto-update').checked;

      const onlyLanguageChanged = !!st &&
        portNum === (st.port || 7010) &&
        inboxDir === (st.inboxDir || '') &&
        inboxCleanupEnabled === (st.inboxCleanupEnabled !== false) &&
        inboxMaxMB === (st.inboxMaxMB || 1024) &&
        inboxRetainDays === (st.inboxRetainDays || 7) &&
        pin === (st.pin || '') &&
        readOnly === !!st.readOnly &&
        allowDelete === !!st.allowDelete &&
        persist === !!st.persist &&
        showSenderIP === !!st.showSenderIP &&
        trayIdleAutoPause === (st.trayIdleAutoPause !== false) &&
        trayIdleMinutes === (st.trayIdleMinutes || 10) &&
        https === !!st.https &&
        tlsCertFile === (st.tlsCertFile || '') &&
        tlsKeyFile === (st.tlsKeyFile || '') &&
        autoUpdate === (st.autoUpdate !== false);

      if (onlyLanguageChanged) {
        setHostSettingsPinVisible(false);
        $('host-settings-modal').classList.add('hidden');
        if (!anyModalOpen()) restoreModalFocus();
        await setLanguage(nextLang, { syncHost: true });
        toast(t('toast.settingsSaved'), 'success');
        return;
      }

      const patch = {
        port: portNum,
        inboxDir,
        inboxCleanupEnabled,
        inboxMaxMB: Number.isNaN(inboxMaxMB) ? (st ? st.inboxMaxMB || 1024 : 1024) : inboxMaxMB,
        inboxRetainDays: Number.isNaN(inboxRetainDays) ? (st ? st.inboxRetainDays || 7 : 7) : inboxRetainDays,
        pin,
        readOnly,
        allowDelete,
        persist,
        showSenderIP,
        trayIdleAutoPause,
        trayIdleMinutes,
        language: nextLang,
        https,
        tlsCertFile,
        tlsKeyFile,
        autoUpdate,
      };
      try {
        const res = await apiFetch('/api/host/config', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(patch),
        });
        setHostSettingsPinVisible(false);
        $('host-settings-modal').classList.add('hidden');
        if (!anyModalOpen()) restoreModalFocus();
        if ((res.portChanged || res.schemeChanged) && res.bootstrapUrl) {
          const isDesktopWebView = !!(window.chrome && window.chrome.webview);
          if (res.schemeChanged && isDesktopWebView) {
            toast(res.status.https ? t('toast.schemeSwitchedDesktopHttps') : t('toast.schemeSwitchedDesktopHttp'), 'success');
            // Let the native WebView2 shell wait for teardown and recreate with updated SPKI pins
            // instead of race-redirecting at 250ms; keep a long fallback redirect just in case.
            setTimeout(() => { window.location.href = res.bootstrapUrl; }, 5000);
            return;
          }
          toast(res.schemeChanged ? t('toast.schemeSwitched', { scheme: res.status.https ? 'HTTPS' : 'HTTP' }) : t('toast.portSwitched', { port: res.status.port }), 'success');
          setTimeout(() => { window.location.href = res.bootstrapUrl; }, 250);
          return;
        }
        if (res.status && res.status.language) {
          await setLanguage(res.status.language, { syncHost: false });
        }
        renderHostStatus(res.status);
        await reloadAfterHostConfig(prevRoot);
        toast(t('toast.settingsSaved'), 'success');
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

    $('clear-stream-btn').addEventListener('click', () => {
      startCountdownToast({
        triggerBtn: $('clear-stream-btn'),
        label: (sec) => t('stream.clearCountdown', { seconds: sec }),
        busyLabel: t('stream.clearClearing'),
        action: () => apiFetch('/api/messages', { method: 'DELETE' }),
      });
    });
    $('countdown-cancel-btn').addEventListener('click', cancelCountdownToast);

    // Hidden file pickers
    $('btn-pick-files').addEventListener('click', () => $('input-stream-files').click());
    $('btn-pick-images').addEventListener('click', () => $('input-stream-images').click());
    $('btn-pick-folder').addEventListener('click', () => pickFolderForUpload('stream', $('btn-pick-folder')));
    $('btn-dir-upload-file').addEventListener('click', () => $('input-dir-files').click());
    $('btn-dir-upload-folder').addEventListener('click', () => pickFolderForUpload('dir', $('btn-dir-upload-folder')));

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
      $('files-list').querySelectorAll('.file-row').forEach((row) => { row.classList.toggle('is-selected', ev.target.checked); });
      updateBatchBar();
    });

    $('btn-batch-clear').addEventListener('click', () => {
      state.selectedPaths.clear();
      $('files-list').querySelectorAll('input[type="checkbox"]').forEach((c) => { c.checked = false; });
      $('files-list').querySelectorAll('.file-row').forEach((row) => { row.classList.remove('is-selected'); });
      updateBatchBar();
    });
    $('btn-batch-zip').addEventListener('click', downloadBatchZip);
    $('btn-batch-delete').addEventListener('click', () => confirmDeleteFiles(Array.from(state.selectedPaths)));

    $('btn-dir-zip').addEventListener('click', () => {
      window.location.href = zipURL(state.currentPath);
    });

    $('btn-dir-mkdir').addEventListener('click', async () => {
      const name = await openDialog({
        title: t('files.mkdirDialogTitle'),
        message: state.currentPath ? t('files.mkdirInPath', { path: state.currentPath }) : t('files.mkdirInRoot'),
        inputDefault: '',
        placeholder: t('files.mkdirPlaceholder'),
        confirmText: t('files.mkdirConfirm'),
      });
      if (!name || !name.trim()) return;
      try {
        await apiFetch('/api/mkdir', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ path: state.currentPath, name: name.trim() }),
        });
        toast(t('toast.mkdirDone'), 'success');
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
      state.transfers = state.transfers.filter((item) => item.status === 'uploading' || item.status === 'paused');
      renderTransfers();
    });

    // P2P WebRTC Direct controls
    $('p2p-connect-btn').addEventListener('click', () => {
      if (!rtcManager || !state.activeP2PPeerId) return;
      const p = state.peers.find((item) => item.id === state.activeP2PPeerId) || {};
      rtcManager.connect(state.activeP2PPeerId, p.name, p.ip);
    });
    $('p2p-retry-btn').addEventListener('click', () => {
      if (!rtcManager || !state.activeP2PPeerId) return;
      const p = state.peers.find((item) => item.id === state.activeP2PPeerId) || {};
      rtcManager.connect(state.activeP2PPeerId, p.name, p.ip);
    });
    $('p2p-fallback-btn').addEventListener('click', () => {
      $('p2p-modal').classList.add('hidden');
      if (isMobileViewport()) switchTab('stream');
      toast(t('p2p.toastFallback'), '');
    });
    $('p2p-disconnect-btn').addEventListener('click', () => {
      if (rtcManager && state.activeP2PPeerId) rtcManager.disconnect(state.activeP2PPeerId);
    });
    $('p2p-accept-btn').addEventListener('click', () => {
      if (rtcManager && state.activeP2PPeerId) rtcManager.acceptInvite(state.activeP2PPeerId);
    });
    $('p2p-reject-btn').addEventListener('click', () => {
      if (rtcManager && state.activeP2PPeerId) rtcManager.rejectInvite(state.activeP2PPeerId);
    });
    $('p2p-toggle-sensitive').addEventListener('click', () => setP2PSensitive(!state.p2pSensitive));
    const sendP2PChat = () => {
      if (!rtcManager || !state.activeP2PPeerId) return;
      const input = $('p2p-msg-input');
      const text = input.value;
      if (!text.trim()) return;
      if (!rtcManager.sendChat(state.activeP2PPeerId, text, state.p2pSensitive)) {
        toast(t('p2p.toastNotReady'), 'warning');
        return;
      }
      input.value = '';
      setP2PSensitive(false);
    };
    $('p2p-send-btn').addEventListener('click', sendP2PChat);
    let isP2PComposing = false;
    $('p2p-msg-input').addEventListener('compositionstart', () => { isP2PComposing = true; });
    $('p2p-msg-input').addEventListener('compositionend', () => { isP2PComposing = false; });
    $('p2p-msg-input').addEventListener('keydown', (ev) => {
      if (shouldSendOnKeydown(ev, isP2PComposing)) {
        ev.preventDefault();
        sendP2PChat();
      }
    });
    $('p2p-pick-file-btn').addEventListener('click', () => $('input-p2p-file').click());
    $('input-p2p-file').addEventListener('change', (ev) => {
      const files = Array.from(ev.target.files || []);
      ev.target.value = '';
      if (!rtcManager || !state.activeP2PPeerId || !files.length) return;
      files.forEach((f) => rtcManager.sendFile(state.activeP2PPeerId, f));
    });

    // Preview Modal controls
    $('preview-copy-btn').addEventListener('click', () => copyText(state.previewCopyText));
    $('preview-copy-image-btn').addEventListener('click', () => {
      if (state.previewState) copyImage(state.previewState.att);
    });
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
          if (!anyModalOpen()) restoreModalFocus();
        }
      });
    });

    document.addEventListener('keydown', (ev) => {
      if (ev.key === 'Escape') {
        if (state.countdownPhase === 'countdown') {
          cancelCountdownToast();
          return;
        }
        const langPop = $('lang-popover');
        if (langPop && !langPop.classList.contains('hidden')) {
          closeLangPopover();
          return;
        }
        const peersPop = $('peers-popover');
        if (peersPop && !peersPop.classList.contains('hidden')) {
          closePeersPopover();
          return;
        }
        if (!$('dialog-modal').classList.contains('hidden')) closeDialog(null);
        else if (!$('preview-modal').classList.contains('hidden')) {
          $('preview-modal').classList.add('hidden');
          releasePreviewMedia();
          if (!anyModalOpen()) restoreModalFocus();
        } else if (!$('qr-modal').classList.contains('hidden')) {
          $('qr-modal').classList.add('hidden');
          if (!anyModalOpen()) restoreModalFocus();
        } else if (!$('about-modal').classList.contains('hidden')) {
          $('about-modal').classList.add('hidden');
          if (!anyModalOpen()) restoreModalFocus();
        } else if (!$('host-access-modal').classList.contains('hidden')) {
          $('host-access-modal').classList.add('hidden');
          if (!anyModalOpen()) restoreModalFocus();
        } else if (!$('host-settings-modal').classList.contains('hidden')) {
          setHostSettingsPinVisible(false);
          $('host-settings-modal').classList.add('hidden');
          if (!anyModalOpen()) restoreModalFocus();
        } else if (!$('host-update-modal').classList.contains('hidden')) {
          $('host-update-modal').classList.add('hidden');
          if (!anyModalOpen()) restoreModalFocus();
        } else if (!$('p2p-modal').classList.contains('hidden')) {
          $('p2p-modal').classList.add('hidden');
          if (!anyModalOpen()) restoreModalFocus();
        } else if (!$('folder-browser-modal').classList.contains('hidden')) {
          $('folder-browser-modal').classList.add('hidden');
          if (!anyModalOpen()) restoreModalFocus();
        }
      }
    });
  }

  // ---- Init ----
  initTheme();
  I18n.setLang(I18n.resolveInitialLang({ hostMode: false }), { persist: false });
  I18n.applyDOM();
  applyDisplayTitle();
  updateLangControls();
  renderPeers(state.peers);
  updateBatchBar();
  renderAccessLogs();
  state.deviceName = detectDeviceName();
  $('device-name-label').textContent = state.deviceName;
  bindEvents();
  bootstrap();
})();
