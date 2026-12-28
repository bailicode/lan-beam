// capture-lanbeam.mjs — Stage 4 real product capture pipeline for LanBeam promo
// Starts an isolated local `go run . --cli` server against a 100% synthetic demo sandbox,
// seeds realistic messages (including image attachment + masked secret) & multi-type files,
// sanitizes host paths / LAN URLs via request interception (zero personal data leakage),
// and outputs 2x full-page plates, 4x hero cutouts, modal cutouts, mobile remote plates, and live-layout.json.

import puppeteer from 'puppeteer-core';
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const promoRoot = path.resolve(here, '..');
const repoRoot = path.resolve(promoRoot, '..');
const sandboxDir = path.resolve(promoRoot, '.demo-sandbox', 'ReleaseKit');
const outDir = path.resolve(promoRoot, 'public', 'textures', 'live');
const layoutPath = path.resolve(promoRoot, 'src', 'lanbeam', 'live-layout.json');

const PORT = 17088;
const BASE = `http://127.0.0.1:${PORT}`;
const DEMO_LAN_URL = 'http://192.168.1.18:7010';
const DEMO_ROOT_LABEL = 'D:\\StudioShare\\ReleaseKit';

fs.rmSync(path.resolve(promoRoot, '.demo-sandbox'), { recursive: true, force: true });
fs.mkdirSync(path.join(sandboxDir, 'received'), { recursive: true });
fs.mkdirSync(path.join(sandboxDir, 'release-packages'), { recursive: true });
fs.mkdirSync(outDir, { recursive: true });
fs.mkdirSync(path.dirname(layoutPath), { recursive: true });

// 1. Create crisp synthetic demo files inside the sandbox (zero real user data)
const writeSized = (rel, content, padBytes = 0) => {
  const full = path.join(sandboxDir, rel);
  fs.mkdirSync(path.dirname(full), { recursive: true });
  const buf = Buffer.from(content, 'utf8');
  if (padBytes > buf.length) {
    const pad = Buffer.alloc(padBytes - buf.length, 0x20);
    fs.writeFileSync(full, Buffer.concat([buf, pad]));
  } else {
    fs.writeFileSync(full, buf);
  }
};

writeSized(
  'api-contract-v2.md',
  [
    '# LanBeam Local Transfer Protocol · v2.0',
    '',
    '- Transport: Pure LAN HTTP / TLS 1.3 + WebRTC DTLS P2P Direct',
    '- Host Isolation: `/api/host/*` bound strictly to `127.0.0.1` + 32-byte `hostToken`',
    '- Streaming Buffer: `256 KB` zero-timeout chunked pipe + HTTP `Range` resume',
    '- Active Content Guard: `.html` / `.svg` / `.js` downgraded to `text/plain` + `CSP: sandbox`',
    '',
    '```bash',
    'lanbeam --cli ./ReleaseKit -p 7010',
    'curl -T LanBeam-Portable.zip "http://192.168.1.18:7010/api/upload/raw?name=LanBeam-Portable.zip"',
    '```',
  ].join('\n'),
  18432,
);

writeSized('LanBeam-v0.1.0-windows-amd64-Portable.zip', 'PK\x03\x04LANBEAM_DEMO_ARCHIVE', 3284992);
writeSized('LanBeam-v0.1.0-darwin-arm64.dmg', 'DMG_LANBEAM_DEMO', 2948120);
writeSized('LanBeam-v0.1.0-linux-amd64.tar.gz', 'GZ_LANBEAM_DEMO', 2412544);
writeSized('SHA256SUMS.txt', 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  LanBeam-v0.1.0-windows-amd64-Portable.zip\n', 1420);
writeSized('deploy-verify.sh', '#!/usr/bin/env bash\nset -euo pipefail\nsha256sum -c SHA256SUMS.txt\n', 2680);
writeSized('release-notes-v0.1.0.pdf', '%PDF-1.7 LANBEAM DEMO RELEASE NOTES', 428900);

// Generate a crisp PNG diagram for both directory listing and stream image attachment
const browserForDiagram = await puppeteer.launch({
  executablePath: 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
  headless: true,
  args: ['--no-sandbox', '--disable-setuid-sandbox'],
});
let diagramPngBuffer;
{
  const p = await browserForDiagram.newPage();
  await p.setViewport({ width: 720, height: 320, deviceScaleFactor: 2 });
  await p.setContent(`
    <!DOCTYPE html><html><body style="margin:0;background:#11141a;font-family:'Segoe UI',system-ui,sans-serif;display:flex;align-items:center;justify-content:space-around;height:320px;padding:0 36px;color:#f1efea;box-sizing:border-box;">
      <div style="width:210px;padding:20px;border-radius:14px;background:#181d25;border:1.5px solid #384152;">
        <div style="font-size:13px;color:#45c4bc;font-weight:700;letter-spacing:0.08em;">HOST · 127.0.0.1</div>
        <div style="font-size:20px;font-weight:700;margin-top:6px;">桌面宿主机</div>
        <div style="margin-top:12px;height:8px;width:78%;border-radius:4px;background:#45c4bc;"></div>
        <div style="margin-top:8px;height:8px;width:54%;border-radius:4px;background:#3dd68c;"></div>
      </div>
      <div style="display:flex;flex-direction:column;align-items:center;gap:8px;">
        <div style="font-family:monospace;font-size:13px;color:#62d4cd;background:rgba(69,196,188,0.14);padding:5px 12px;border-radius:999px;border:1px solid rgba(69,196,188,0.4);">Wi-Fi 6 · ZERO CLOUD</div>
        <div style="width:150px;border-top:2.5px dashed #45c4bc;"></div>
        <div style="font-family:monospace;font-size:12px;color:#9fa4af;">256KB Stream / DTLS P2P</div>
      </div>
      <div style="width:190px;padding:20px;border-radius:14px;background:#181d25;border:1.5px solid #45c4bc;">
        <div style="font-size:13px;color:#3dd68c;font-weight:700;letter-spacing:0.08em;">REMOTE · QR</div>
        <div style="font-size:20px;font-weight:700;margin-top:6px;">手机免装直连</div>
        <div style="margin-top:12px;height:8px;width:82%;border-radius:4px;background:#45c4bc;"></div>
        <div style="margin-top:8px;height:8px;width:62%;border-radius:4px;background:#606775;"></div>
      </div>
    </body></html>
  `);
  diagramPngBuffer = await p.screenshot({ type: 'png' });
  fs.writeFileSync(path.join(sandboxDir, 'lan-architecture.png'), diagramPngBuffer);
  await p.close();
}

// 2. Start the real untouched Go LanBeam CLI server
console.log('Starting local LanBeam server on', BASE);
const goProc = spawn(
  'go',
  ['run', '.', '--cli', sandboxDir, '-p', String(PORT), '--host', '127.0.0.1', '--no-qr'],
  { cwd: repoRoot, stdio: ['ignore', 'pipe', 'pipe'] },
);

const waitForServer = async () => {
  for (let i = 0; i < 60; i++) {
    try {
      const r = await fetch(`${BASE}/api/info`);
      if (r.ok) return;
    } catch {}
    await new Promise((r) => setTimeout(r, 250));
  }
  throw new Error('Timed out waiting for LanBeam server');
};

try {
  await waitForServer();
  console.log('LanBeam server ready!');

  // 3. Seed 4 realistic bidirectional messages via real HTTP endpoints
  const postText = async (sender, text, sensitive = false) => {
    const res = await fetch(`${BASE}/api/messages`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sender, text, sensitive }),
    });
    if (!res.ok) throw new Error(`POST /api/messages failed: ${res.status}`);
  };

  await postText('Windows 工作站', 'v0.1.0 三端预编译包与接口契约已放入右侧共享目录，支持断点续传与流式 ZIP 打包。');

  // Upload screenshot attachment into the live stream
  {
    const fd = new FormData();
    fd.append('target', 'stream');
    fd.append('sender', 'iPhone 16 · Safari');
    fd.append('text', '实测局域网离线直连拓扑截图（Ctrl+V 秒贴）');
    fd.append('file', new Blob([diagramPngBuffer], { type: 'image/png' }), 'lan-topology.png');
    const up = await fetch(`${BASE}/api/upload`, { method: 'POST', body: fd });
    if (!up.ok) throw new Error(`POST /api/upload failed: ${up.status}`);
  }

  // Sensitive masked message (••••防窥)
  await postText('MacBook Pro · Chrome', 'LAN-VERIFY-TOKEN-9F4A-7010-OFFLINE', true);

  // Fourth message confirming verification
  await postText('Linux 构建节点', '已核对 SHA256SUMS.txt 校验通过，压测日志已回传至 received/ 目录。');

  // Helper to configure host-mode or remote-mode sanitized interception on a Puppeteer page
  const attachSanitizedRoutes = async (page, { hostMode = true, dirPaused = false } = {}) => {
    await page.setRequestInterception(true);
    page.on('request', async (req) => {
      const u = new URL(req.url());
      if (u.origin !== BASE) {
        return req.continue();
      }
      if (u.pathname === '/api/info') {
        const real = await (await fetch(`${BASE}/api/info`)).json();
        const patched = {
          ...real,
          title: 'LanBeam · 局域网快传',
          hostMode,
          paused: false,
          dirPaused,
          https: true,
          tlsCaAvailable: true,
          authRequired: false,
          urls: [
            { url: DEMO_LAN_URL, interface: 'WLAN · Wi-Fi 6', virtual: false, primary: true },
          ],
          firewall: { blocked: false },
        };
        return req.respond({
          status: 200,
          contentType: 'application/json; charset=utf-8',
          body: JSON.stringify(patched),
        });
      }
      if (hostMode && u.pathname === '/api/host/status') {
        return req.respond({
          status: 200,
          contentType: 'application/json; charset=utf-8',
          body: JSON.stringify({
            rootDir: DEMO_ROOT_LABEL,
            host: 'lan',
            port: 7010,
            inboxDir: 'received',
            pin: '7010',
            readOnly: false,
            allowDelete: false,
            persist: true,
            trayIdleAutoPause: true,
            trayIdleMinutes: 10,
            title: 'LanBeam · 局域网快传',
            language: 'zh-CN',
            version: '0.1.0',
            https: true,
            tlsMode: 'auto-ca',
            tlsFingerprint: 'A4:7F:9C:12:8E:3B:50:D1:66:0E:4A:91:C2:77:19:F8',
            tlsCaAvailable: true,
            paused: false,
            dirPaused,
            primaryUrl: DEMO_LAN_URL,
            urls: [
              { url: DEMO_LAN_URL, interface: 'WLAN · Wi-Fi 6', virtual: false, primary: true },
            ],
            firewall: { blocked: false },
            canPickFolder: true,
            canOpenFolder: true,
            canAllowFirewall: false,
            autoUpdate: true,
          }),
        });
      }
      if (hostMode && u.pathname === '/api/host/access-logs') {
        return req.respond({
          status: 200,
          contentType: 'application/json; charset=utf-8',
          body: JSON.stringify({
            logs: [
              { id: 'a1', action: 'preview', name: 'api-contract-v2.md', path: 'api-contract-v2.md', peerName: 'iPhone 16 · Safari', peerIP: '192.168.1.26', size: 18432, createdAt: '2026-12-27T09:41:12Z' },
              { id: 'a2', action: 'download', name: 'LanBeam-v0.1.0-windows-amd64-Portable.zip', path: 'LanBeam-v0.1.0-windows-amd64-Portable.zip', peerName: 'MacBook Pro · Chrome', peerIP: '192.168.1.32', size: 3284992, createdAt: '2026-12-27T09:41:48Z' },
              { id: 'a3', action: 'preview', name: 'lan-architecture.png', path: 'lan-architecture.png', peerName: 'iPhone 16 · Safari', peerIP: '192.168.1.26', size: 42180, createdAt: '2026-12-27T09:42:05Z' },
            ],
            stats: {
              'api-contract-v2.md': { previewCount: 2, downloadCount: 1, lastPeer: 'iPhone 16 · Safari', lastAt: '2026-12-27T09:41:12Z' },
              'LanBeam-v0.1.0-windows-amd64-Portable.zip': { previewCount: 0, downloadCount: 3, lastPeer: 'MacBook Pro · Chrome', lastAt: '2026-12-27T09:41:48Z' },
              'lan-architecture.png': { previewCount: 4, downloadCount: 0, lastPeer: 'iPhone 16 · Safari', lastAt: '2026-12-27T09:42:05Z' },
              'release-notes-v0.1.0.pdf': { previewCount: 1, downloadCount: 0, lastPeer: 'iPhone 16 · Safari', lastAt: '2026-12-27T09:40:30Z' },
            },
          }),
        });
      }
      if (hostMode && u.pathname === '/api/host/update/status') {
        return req.respond({
          status: 200,
          contentType: 'application/json; charset=utf-8',
          body: JSON.stringify({ available: false, status: 'idle', currentVersion: '0.1.0' }),
        });
      }
      return req.continue();
    });
  };

  const pageBox = (el) =>
    el.evaluate((e) => {
      const r = e.getBoundingClientRect();
      return {
        x: Math.round((r.x + window.scrollX) * 100) / 100,
        y: Math.round((r.y + window.scrollY) * 100) / 100,
        w: Math.round(r.width * 100) / 100,
        h: Math.round(r.height * 100) / 100,
      };
    });

  const settleHostUI = async (page, theme = 'light') => {
    await page.evaluate((th) => {
      document.documentElement.setAttribute('data-theme', th);
      localStorage.setItem('lanbeam_theme', th);
      localStorage.setItem('lanbeam_device_name', 'Windows 工作站');
      const devLabel = document.getElementById('device-name-label');
      if (devLabel) devLabel.textContent = 'Windows 工作站';
      const peersCount = document.getElementById('peers-count');
      if (peersCount) peersCount.textContent = '3 在线';
      const dot = document.getElementById('sse-dot');
      if (dot) {
        dot.classList.remove('connecting', 'disconnected');
        dot.classList.add('connected');
      }
      const badge = document.getElementById('host-access-badge');
      if (badge) {
        badge.textContent = '3';
        badge.classList.remove('hidden');
      }
      // Normalize timestamps to deterministic clean demo times so Light & Dark plates match pixel-for-pixel
      const times = ['09:40:12', '09:41:05', '09:41:38', '09:42:10'];
      document.querySelectorAll('.msg-card .msg-time').forEach((n, idx) => {
        n.textContent = times[idx % times.length];
      });
      document.querySelectorAll('.file-row .col-time').forEach((n, idx) => {
        n.textContent = `2026-12-27 09:${String(32 + idx).padStart(2, '0')}`;
      });
    }, theme);
    await page.evaluate(() => document.fonts.ready);
    await new Promise((r) => setTimeout(r, 850));
  };

  const layout = { pageW: 1920, pageH: 1080 };

  // =========================================================================
  // A. Desktop 3-Pane Host Workbench (Light 2x + Dark 2x + Empty Backplates + Cutouts)
  // =========================================================================
  {
    const page = await browserForDiagram.newPage();
    await page.setViewport({ width: 1920, height: 1080, deviceScaleFactor: 2 });
    await attachSanitizedRoutes(page, { hostMode: true, dirPaused: false });
    await page.goto(BASE, { waitUntil: 'networkidle2' });
    await settleHostUI(page, 'light');

    // 1. Full 2x Light plate
    await page.screenshot({ path: path.join(outDir, 'host-light-full.png') });
    console.log('Captured host-light-full.png');

    // Record exact bounding boxes & capture element cutouts
    const qrEl = await page.$('#host-qr-panel');
    layout.qrPanel = await pageBox(qrEl);
    await qrEl.screenshot({ path: path.join(outDir, 'qr-panel.png') });

    const topbarEl = await page.$('header.topbar');
    layout.topbar = await pageBox(topbarEl);
    await topbarEl.screenshot({ path: path.join(outDir, 'topbar.png') });

    const hostBarEl = await page.$('#host-bar');
    layout.hostBar = await pageBox(hostBarEl);
    await hostBarEl.screenshot({ path: path.join(outDir, 'host-bar.png') });

    const themeBtnEl = await page.$('#theme-btn');
    layout.themeBtn = await pageBox(themeBtnEl);

    const searchWrapEl = await page.$('.search-input-wrap');
    layout.searchBox = await pageBox(searchWrapEl);
    const searchInputEl = await page.$('#file-search');
    layout.searchInput = await pageBox(searchInputEl);

    const paneStreamEl = await page.$('#pane-stream');
    layout.paneStream = await pageBox(paneStreamEl);

    const paneFilesEl = await page.$('#pane-files');
    layout.paneFiles = await pageBox(paneFilesEl);
    await page.screenshot({
      path: path.join(outDir, 'pane-files-card.png'),
      clip: {
        x: layout.paneFiles.x,
        y: layout.paneFiles.y,
        width: layout.paneFiles.w,
        height: Math.min(520, layout.paneFiles.h),
      },
    });
    const nativePillCount = await page.evaluate(() => document.querySelectorAll('#files-list .file-access-pills .access-pill').length);
    console.log('Captured pane-files-card.png (native access pills rendered:', nativePillCount, ')');

    // Message cards in Live Stream
    const msgEls = await page.$$('#messages-list .msg-card');
    layout.msgRows = [];
    for (let i = 0; i < msgEls.length; i++) {
      const bb = await pageBox(msgEls[i]);
      const file = `msg-row-${i + 1}.png`;
      await msgEls[i].screenshot({ path: path.join(outDir, file) });
      layout.msgRows.push({ file, ...bb });
    }
    console.log('Captured msgRows:', layout.msgRows.length);

    // File rows in Shared Directory
    const fileEls = await page.$$('#files-list .file-row');
    layout.fileRows = [];
    for (let i = 0; i < fileEls.length; i++) {
      const bb = await pageBox(fileEls[i]);
      const nameText = await fileEls[i].evaluate((e) => {
        const n = e.querySelector('.file-name-text, .col-name');
        return n ? n.textContent.trim() : '';
      });
      const file = `file-row-${i + 1}.png`;
      await fileEls[i].screenshot({ path: path.join(outDir, file) });
      layout.fileRows.push({ file, title: nameText, ...bb });
    }
    console.log('Captured fileRows:', layout.fileRows.length);

    // Empty backplate 1: Stream empty (hide .msg-card) for S4 row-embed
    await page.evaluate(() => {
      document.querySelectorAll('#messages-list .msg-card').forEach((el) => {
        el.style.visibility = 'hidden';
      });
    });
    await page.screenshot({ path: path.join(outDir, 'host-light-stream-empty.png') });
    await page.evaluate(() => {
      document.querySelectorAll('#messages-list .msg-card').forEach((el) => {
        el.style.visibility = '';
      });
    });
    console.log('Captured host-light-stream-empty.png');

    // Empty backplate 2: Files empty (hide .file-row) for S5 deck-deal & S6 type-and-filter
    await page.evaluate(() => {
      document.querySelectorAll('#files-list .file-row').forEach((el) => {
        el.style.visibility = 'hidden';
      });
    });
    await page.screenshot({ path: path.join(outDir, 'host-light-files-empty.png') });
    await page.evaluate(() => {
      document.querySelectorAll('#files-list .file-row').forEach((el) => {
        el.style.visibility = '';
      });
    });
    console.log('Captured host-light-files-empty.png');

    // 2. Pixel-identical Full 2x Dark plate (same DOM, switched to dark theme)
    await settleHostUI(page, 'dark');
    await page.screenshot({ path: path.join(outDir, 'host-dark-full.png') });
    console.log('Captured host-dark-full.png');

    // Switch back to Light to capture Inline Code Preview Modal & Settings Modal & P2P Modal
    await settleHostUI(page, 'light');

    // 3. Open real Inline Code Preview on api-contract-v2.md
    await page.evaluate(() => {
      const rows = Array.from(document.querySelectorAll('#files-list .file-row'));
      const target = rows.find((r) => r.textContent.includes('api-contract-v2.md'));
      if (target) {
        const previewBtn = Array.from(target.querySelectorAll('button')).find((b) => b.textContent.includes('预览'));
        if (previewBtn) previewBtn.click();
      }
    });
    await new Promise((r) => setTimeout(r, 700));
    await page.screenshot({ path: path.join(outDir, 'preview-code-full.png') });
    const previewCard = await page.$('#preview-modal .modal-card');
    if (previewCard) {
      layout.previewModal = await pageBox(previewCard);
      await previewCard.screenshot({ path: path.join(outDir, 'preview-modal-card.png') });
      console.log('Captured preview-modal-card.png');
    }
    await page.evaluate(() => document.getElementById('preview-modal')?.classList.add('hidden'));

    // 4. Open Host Service Settings Modal (HTTPS + masked PIN + tray auto-pause)
    await page.click('#host-settings-btn');
    await new Promise((r) => setTimeout(r, 400));
    const settingsCard = await page.$('#host-settings-modal .modal-card');
    if (settingsCard) {
      layout.settingsModal = await pageBox(settingsCard);
      await settingsCard.screenshot({ path: path.join(outDir, 'settings-modal-card.png') });
      console.log('Captured settings-modal-card.png');
    }
    await page.evaluate(() => document.getElementById('host-settings-modal')?.classList.add('hidden'));

    // 5. Render realistic WebRTC DTLS P2P Direct Modal (Dark theme for contrast & security strip)
    await settleHostUI(page, 'dark');
    await page.evaluate(() => {
      const modal = document.getElementById('p2p-modal');
      modal.classList.remove('hidden');
      document.getElementById('p2p-modal-title').textContent = '点对点加密直连 · iPhone 16 · Safari';
      const badge = document.getElementById('p2p-status-badge');
      badge.textContent = 'DTLS 已直连';
      badge.className = 'badge badge-info';
      document.getElementById('p2p-connect-btn').classList.add('hidden');
      document.getElementById('p2p-disconnect-btn').classList.remove('hidden');
      document.getElementById('p2p-empty').classList.add('hidden');
      document.getElementById('p2p-messages-list').innerHTML = `
        <div class="p2p-msg in">
          <div class="p2p-msg-meta"><span>iPhone 16 · Safari · 09:42:18</span></div>
          <p class="p2p-msg-text">已建立 WebRTC DTLS 直连通道，正在直接推送离线包分片（不经宿主机服务端落盘）。</p>
        </div>
        <div class="p2p-msg out">
          <div class="p2p-msg-meta"><span>我 · 09:42:24</span></div>
          <p class="p2p-msg-text">收到，直连速率稳定在局域网满速，支持断点续传。</p>
        </div>
      `;
      document.getElementById('p2p-transfers-list').innerHTML = `
        <div class="p2p-transfer-card">
          <div class="transfer-row">
            <span class="transfer-name">↓ studio-assets-bundle.tar.zst (1.4 GB)</span>
          </div>
          <div class="progress-track"><div class="progress-fill" style="width:84%"></div></div>
          <div class="transfer-stats">OPFS 分片直写 · 84% · 86.4 MB/s · 端到端加密</div>
        </div>
      `;
    });
    await new Promise((r) => setTimeout(r, 350));
    await page.screenshot({ path: path.join(outDir, 'p2p-dark-full.png') });
    const p2pCard = await page.$('#p2p-modal .modal-card');
    if (p2pCard) {
      layout.p2pModal = await pageBox(p2pCard);
      await p2pCard.screenshot({ path: path.join(outDir, 'p2p-modal-card.png') });
      console.log('Captured p2p-modal-card.png');
    }

    await page.close();
  }

  // =========================================================================
  // B. 4x Ultra-HiRes Hero Cutout of #host-qr-panel (Q2: crisp at zoom 2.6 + 3D tilt!)
  // =========================================================================
  {
    const page4x = await browserForDiagram.newPage();
    await page4x.setViewport({ width: 1920, height: 1080, deviceScaleFactor: 4 });
    await attachSanitizedRoutes(page4x, { hostMode: true, dirPaused: false });
    await page4x.goto(BASE, { waitUntil: 'networkidle2' });
    await settleHostUI(page4x, 'light');
    const qr4x = await page4x.$('#host-qr-panel');
    await qr4x.screenshot({ path: path.join(outDir, 'qr-panel-4x.png') });
    console.log('Captured qr-panel-4x.png (4x deviceScaleFactor)');
    await page4x.close();
  }

  // =========================================================================
  // C. Authentic Mobile Remote Client (Dark 2-Tab View, hostMode=false -> Host controls hidden!)
  // =========================================================================
  {
    const mob = await browserForDiagram.newPage();
    await mob.setViewport({ width: 412, height: 860, deviceScaleFactor: 3, isMobile: true });
    await attachSanitizedRoutes(mob, { hostMode: false, dirPaused: false });
    await mob.goto(BASE, { waitUntil: 'networkidle2' });
    await mob.evaluate(() => {
      document.documentElement.setAttribute('data-theme', 'dark');
      localStorage.setItem('lanbeam_theme', 'dark');
      const devLabel = document.getElementById('device-name-label');
      if (devLabel) devLabel.textContent = 'iPhone 16';
      const peersCount = document.getElementById('peers-count');
      if (peersCount) peersCount.textContent = '3 在线';
      const dot = document.getElementById('sse-dot');
      if (dot) {
        dot.classList.remove('connecting', 'disconnected');
        dot.classList.add('connected');
      }
      const times = ['09:40:12', '09:41:05', '09:41:38', '09:42:10'];
      document.querySelectorAll('.msg-card .msg-time').forEach((n, idx) => {
        n.textContent = times[idx % times.length];
      });
    });
    await mob.evaluate(() => document.fonts.ready);
    await new Promise((r) => setTimeout(r, 700));
    await mob.screenshot({ path: path.join(outDir, 'mobile-remote-dark.png') });
    console.log('Captured mobile-remote-dark.png');
    await mob.close();
  }

  // =========================================================================
  // D. Clean CLI Terminal Card Cutout for S10 Launch Group Photo (Feature 6 representation)
  // =========================================================================
  {
    const cliPage = await browserForDiagram.newPage();
    await cliPage.setViewport({ width: 760, height: 400, deviceScaleFactor: 2 });
    await cliPage.setContent(`
      <!DOCTYPE html><html><body style="margin:0;width:760px;height:400px;background:linear-gradient(180deg,#191f28 0%,#12161d 38%,#0c0f15 100%);font-family:ui-monospace,'SFMono-Regular',Consolas,monospace;color:#f1efea;box-sizing:border-box;overflow:hidden;">
        <div style="height:48px;display:flex;align-items:center;padding:0 22px;gap:10px;border-bottom:1.5px solid rgba(69,196,188,0.18);background:rgba(255,255,255,0.03);">
          <span style="width:11px;height:11px;border-radius:6px;background:rgba(241,239,234,0.22);"></span>
          <span style="width:11px;height:11px;border-radius:6px;background:rgba(241,239,234,0.22);"></span>
          <span style="width:11px;height:11px;border-radius:6px;background:rgba(241,239,234,0.22);"></span>
          <span style="margin-left:10px;font-size:16px;font-weight:800;color:#45c4bc;">CLI · CURL</span>
          <span style="margin-left:auto;font-size:14px;color:#7c8494;">~/ReleaseKit — pwsh</span>
        </div>
        <div style="padding:22px 26px;font-size:19px;line-height:1.68;font-weight:600;">
          <div><span style="color:#45c4bc;font-weight:800;">❯</span> lanbeam --cli ./ReleaseKit -p 7010</div>
          <div style="color:#9fa4af;font-size:17px;"><span style="color:#3dd68c;">✓</span> listen &nbsp; http://192.168.1.18:7010 (LAN only)</div>
          <div style="margin-top:12px;"><span style="color:#45c4bc;font-weight:800;">❯</span> curl -T release.zip 192.168.1.18:7010/api/upload/raw</div>
          <div style="color:#9fa4af;font-size:17px;"><span style="color:#3dd68c;">✓</span> saved &nbsp;&nbsp; received/release.zip · 256 KB stream</div>
          <div style="margin-top:20px;display:flex;align-items:center;gap:14px;">
            <span style="display:inline-flex;align-items:center;gap:8px;padding:6px 14px;border-radius:8px;background:#45c4bc;color:#071113;font-size:17px;font-weight:800;letter-spacing:0.05em;">● LAN READY</span>
            <span style="color:#45c4bc;font-size:21px;font-weight:800;">6.2 MiB · ZERO CLOUD</span>
          </div>
        </div>
      </body></html>
    `);
    await cliPage.screenshot({ path: path.join(outDir, 'cli-terminal-card.png') });
    console.log('Captured cli-terminal-card.png');
    await cliPage.close();
  }

  fs.writeFileSync(layoutPath, JSON.stringify(layout, null, 2));
  console.log('Wrote live-layout.json ->', layoutPath);
} finally {
  if (process.platform === 'win32' && goProc.pid) {
    spawn('taskkill', ['/PID', String(goProc.pid), '/T', '/F'], { stdio: 'ignore' });
  } else {
    goProc.kill('SIGKILL');
  }
  await browserForDiagram.close();
  process.exit(0);
}
