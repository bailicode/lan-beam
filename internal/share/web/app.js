(() => {
  'use strict';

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

  async function copyText(text) {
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
      toast('已复制到剪贴板', 'success');
    } catch {
      toast('复制失败，请手动选择复制', 'error');
    }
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
    $('app').classList.add('hidden');
    $('auth-screen').classList.remove('hidden');
    if (state.eventSource) {
      state.eventSource.close();
      state.eventSource = null;
    }
    setTimeout(() => $('auth-pin-input').focus(), 20);
  }

  async function bootstrap() {
    try {
      const info = await fetch('/api/info').then((r) => r.json());
      state.info = info;
      document.title = info.title || '百里工具箱-共享';
      $('auth-title').textContent = info.title || '百里工具箱-共享';
      $('app-title').textContent = info.title || '百里工具箱-共享';

      if (info.authRequired && !info.authenticated) {
        showAuthScreen();
        return;
      }

      $('auth-screen').classList.add('hidden');
      $('app').classList.remove('hidden');
      applyModeUI(info);

      await Promise.all([loadMessages(), loadFiles('')]);
      connectSSE();
    } catch (err) {
      toast('连接服务失败: ' + err.message, 'error');
    }
  }

  function applyModeUI(info) {
    const badges = $('mode-badges');
    badges.innerHTML = '';
    if (info.readOnly) badges.appendChild(el('span', { className: 'badge badge-warn', textContent: '只读模式' }));
    if (info.allowDelete && !info.readOnly) badges.appendChild(el('span', { className: 'badge badge-danger', textContent: '允许删除' }));
    if (info.authRequired) badges.appendChild(el('span', { className: 'badge badge-info', textContent: '口令保护' }));

    $('logout-btn').classList.toggle('hidden', !info.authRequired);
    $('inbox-hint').textContent = info.inboxDir ? `附件存入 ${info.inboxDir}/` : '附件存入根目录';

    // Hide write controls in read-only mode
    const ro = !!info.readOnly;
    $('composer').classList.toggle('hidden', ro);
    $('clear-stream-btn').classList.toggle('hidden', ro);
    $('btn-dir-upload-file').classList.toggle('hidden', ro);
    $('btn-dir-upload-folder').classList.toggle('hidden', ro);
    $('btn-dir-mkdir').classList.toggle('hidden', ro);
    $('btn-batch-delete').classList.toggle('hidden', ro || !info.allowDelete);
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
        renderMessages(true);
        if (state.activeTab !== 'stream' && window.innerWidth < 1024) {
          state.unreadStream++;
          updateTabBadges();
        }
      }
    });

    es.addEventListener('message.deleted', (ev) => {
      const { id } = JSON.parse(ev.data);
      state.messages = state.messages.filter((m) => m.id !== id);
      renderMessages(false);
    });

    es.addEventListener('message.cleared', () => {
      state.messages = [];
      renderMessages(false);
    });

    es.addEventListener('fs.changed', () => {
      loadFiles(state.currentPath);
      if (state.activeTab !== 'files' && window.innerWidth < 1024) {
        state.unreadFiles = true;
        updateTabBadges();
      }
    });

    es.onerror = () => {
      dot.className = 'status-dot offline';
    };
  }

  function renderPeers(peers) {
    state.peers = peers || [];
    $('peers-count').textContent = `${state.peers.length} 在线`;
    const list = $('peers-list');
    list.innerHTML = '';
    for (const p of state.peers) {
      const name = p.id === state.clientId ? `${p.name} (本机)` : p.name;
      list.appendChild(el('li', {},
        el('span', { textContent: name }),
        el('span', { className: 'peer-ip', textContent: p.ip || '' }),
      ));
    }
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

  function renderMessages(scrollIfNearBottom) {
    const list = $('messages-list');
    const nearBottom = list.scrollHeight - list.scrollTop - list.clientHeight < 120;
    list.innerHTML = '';

    // Refresh lightbox gallery list
    state.lightboxImages = [];
    for (const msg of state.messages) {
      for (const att of (msg.attachments || [])) {
        if (att.kind === 'image') state.lightboxImages.push(att);
      }
    }

    if (state.messages.length === 0) {
      list.appendChild(el('div', { id: 'stream-empty', className: 'empty-state' },
        el('div', { className: 'empty-icon', textContent: '⚡' }),
        el('p', { className: 'empty-title', textContent: '随时随地互传一切' }),
        el('p', { className: 'empty-desc', textContent: '输入文字/代码，按 Ctrl+V 粘贴截图，或直接拖入任意软件、文件与文件夹' }),
      ));
      return;
    }

    const ro = !!(state.info && state.info.readOnly);
    for (const msg of state.messages) {
      const actions = el('div', { className: 'msg-actions' });
      if (msg.text) {
        actions.appendChild(el('button', {
          className: 'btn btn-xs btn-ghost',
          title: '复制文字',
          textContent: '复制',
          onClick: () => copyText(msg.text),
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

      const card = el('article', { className: 'msg-card' },
        el('div', { className: 'msg-meta' },
          el('div', { className: 'msg-meta-left' },
            el('span', { className: 'msg-sender', textContent: msg.sender || 'Anonymous' }),
            el('span', { className: 'msg-time', textContent: formatTime(msg.createdAt) }),
          ),
          actions,
        ),
      );

      if (msg.text) {
        const p = el('p', { className: 'msg-text' });
        p.appendChild(buildLinkifiedNodes(msg.text));
        card.appendChild(p);
      }

      if (msg.attachments && msg.attachments.length > 0) {
        const attWrap = el('div', { className: 'att-list' });
        for (const att of msg.attachments) {
          attWrap.appendChild(renderAttachment(att));
        }
        card.appendChild(attWrap);
      }

      list.appendChild(card);
    }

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
          el('button', {
            className: 'btn btn-xs btn-secondary',
            textContent: '浏览',
            onClick: () => {
              loadFiles(att.relPath);
              if (window.innerWidth < 1024) switchTab('files');
            },
          }),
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
    if (!text.trim()) return;
    $('btn-send').disabled = true;
    try {
      await apiFetch('/api/messages', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ text, sender: state.deviceName }),
      });
      input.value = '';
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
    const q = $('file-search').value.trim();
    const [sort, order] = ($('file-sort').value || 'name:asc').split(':');
    const url = `/api/files?path=${encodeURIComponent(state.currentPath)}&q=${encodeURIComponent(q)}&sort=${sort}&order=${order}`;
    try {
      const data = await apiFetch(url);
      state.files = data.entries || [];
      renderBreadcrumbs(data.breadcrumbs || []);
      renderFiles(data.totalDirs || 0, data.totalFiles || 0);
    } catch (err) {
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
    $('dir-stats').textContent = `${totalDirs} 文件夹 · ${totalFiles} 文件`;
    const list = $('files-list');
    list.innerHTML = '';
    $('files-empty').classList.toggle('hidden', state.files.length > 0);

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

      list.appendChild(el('div', { className: 'file-row' },
        el('label', { className: 'chk-wrap' }, chk),
        el('div', { className: 'file-name-cell' },
          el('span', { className: 'file-icon', textContent: fileIcon(entry.kind) }),
          nameBtn,
        ),
        el('span', { className: 'col-size hide-xs', textContent: entry.isDir ? '—' : formatBytes(entry.size) }),
        el('span', { className: 'col-time hide-sm', textContent: formatTime(entry.modTime) }),
        actions,
      ));
    }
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

  function renderTransfers() {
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
          let msg = `HTTP ${xhr.status}`;
          try { msg = JSON.parse(xhr.responseText).error || msg; } catch {}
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
    renderTransfers();
  }

  async function uploadSingleFiles(fileList, target) {
    if (state.info && state.info.readOnly) return;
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
    $('btn-send').addEventListener('click', sendTextMessage);
    $('msg-input').addEventListener('input', autoResizeTextarea);
    $('msg-input').addEventListener('keydown', (ev) => {
      if ((ev.ctrlKey || ev.metaKey) && ev.key === 'Enter') {
        ev.preventDefault();
        sendTextMessage();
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
        const target = (window.innerWidth < 1024 && state.activeTab === 'files') ? 'dir' : 'stream';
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
      pane.addEventListener('dragenter', (ev) => {
        if (state.info && state.info.readOnly) return;
        if (!ev.dataTransfer || !Array.from(ev.dataTransfer.types || []).includes('Files')) return;
        ev.preventDefault();
        depth++;
        mask.classList.remove('hidden');
      });
      pane.addEventListener('dragover', (ev) => {
        if (state.info && state.info.readOnly) return;
        ev.preventDefault();
      });
      pane.addEventListener('dragleave', (ev) => {
        if (state.info && state.info.readOnly) return;
        ev.preventDefault();
        depth = Math.max(0, depth - 1);
        if (depth === 0) mask.classList.add('hidden');
      });
      pane.addEventListener('drop', (ev) => {
        if (state.info && state.info.readOnly) return;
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
          if (id === 'preview-modal') $('preview-body').innerHTML = '';
        }
      });
    });

    document.addEventListener('keydown', (ev) => {
      if (ev.key === 'Escape') {
        if (!$('dialog-modal').classList.contains('hidden')) closeDialog(null);
        else if (!$('preview-modal').classList.contains('hidden')) {
          $('preview-modal').classList.add('hidden');
          $('preview-body').innerHTML = '';
        } else if (!$('qr-modal').classList.contains('hidden')) {
          $('qr-modal').classList.add('hidden');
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
