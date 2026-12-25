(function (root, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory();
  } else {
    root.LanBeamRTC = factory();
  }
})(typeof globalThis !== 'undefined' ? globalThis : this, function () {
  'use strict';

  var MAGIC = 0x4c424654; // "LBFT"
  var HEADER_BYTES = 16;
  var CHUNK_BYTES = 32 * 1024; // Safe cross-browser SCTP chunk size
  var HIGH_WATER = 1024 * 1024; // 1 MB backpressure high-water mark
  var LOW_WATER = 256 * 1024; // 256 KB low-water mark
  var CONNECT_TIMEOUT_MS = 10000;
  var OPFS_DIR = 'lanbeam-p2p-parts';
  var MEM_WARN_BYTES = 256 * 1024 * 1024;

  function encodeDataFrame(seqId, offset, chunkBytes) {
    var payload = chunkBytes instanceof Uint8Array ? chunkBytes : new Uint8Array(chunkBytes);
    var out = new ArrayBuffer(HEADER_BYTES + payload.byteLength);
    var view = new DataView(out);
    var hi = Math.floor(offset / 0x100000000) >>> 0;
    var lo = offset >>> 0;
    view.setUint32(0, MAGIC, false);
    view.setUint32(4, seqId >>> 0, false);
    view.setUint32(8, hi, false);
    view.setUint32(12, lo, false);
    new Uint8Array(out, HEADER_BYTES).set(payload);
    return out;
  }

  function decodeDataFrame(buf) {
    if (!(buf instanceof ArrayBuffer) || buf.byteLength < HEADER_BYTES) return null;
    var view = new DataView(buf);
    if (view.getUint32(0, false) !== MAGIC) return null;
    var seqId = view.getUint32(4, false);
    var hi = view.getUint32(8, false);
    var lo = view.getUint32(12, false);
    return {
      seqId: seqId,
      offset: hi * 0x100000000 + lo,
      payload: new Uint8Array(buf, HEADER_BYTES),
    };
  }

  function createRTCManager(opts) {
    var options = opts || {};
    var getClientId = options.getClientId || function () { return ''; };
    var getDeviceName = options.getDeviceName || function () { return 'Device'; };
    var sendSignal = options.sendSignal || function () { return Promise.resolve(); };
    var computeFingerprint = options.computeFingerprint || function (file) {
      return Promise.resolve(file.name + '|' + file.size + '|' + (file.lastModified || 0));
    };
    var onStateChange = options.onStateChange || function () {};
    var onInvite = options.onInvite || function () {};
    var onChatMessage = options.onChatMessage || function () {};
    var onFileOffer = options.onFileOffer || function () {};
    var onTransferUpdate = options.onTransferUpdate || function () {};
    var onFailed = options.onFailed || function () {};

    var sessions = new Map();
    var nextSeqId = 1;
    var recvCheckpoints = new Map(); // fingerprint -> { bytes, chunks } (in-session fallback)

    function ensureSession(peerId, peerName, peerIP) {
      var s = sessions.get(peerId);
      if (!s) {
        s = {
          peerId: peerId,
          peerName: peerName || '局域网设备',
          peerIP: peerIP || '',
          role: 'idle', // caller | callee | idle
          status: 'idle', // idle | inviting | connecting | connected | failed | closed
          pc: null,
          ctrl: null,
          data: null,
          pendingCandidates: [],
          connectTimer: null,
          messages: [],
          transfers: new Map(), // transferId -> state
          seqToTransfer: new Map(), // seqId -> transferId
          unread: 0,
          error: '',
        };
        sessions.set(peerId, s);
      } else {
        if (peerName) s.peerName = peerName;
        if (peerIP) s.peerIP = peerIP;
      }
      return s;
    }

    function setStatus(s, status, errMsg) {
      s.status = status;
      s.error = errMsg || '';
      if (status !== 'connecting' && status !== 'inviting' && s.connectTimer) {
        clearTimeout(s.connectTimer);
        s.connectTimer = null;
      }
      onStateChange(s);
    }

    function armConnectTimeout(s) {
      if (s.connectTimer) clearTimeout(s.connectTimer);
      s.connectTimer = setTimeout(function () {
        if (s.status === 'connecting') {
          var msg = '点对点直连超时（可能是 Wi-Fi AP 隔离或 UDP 端口受限），可重试或改用宿主机中转';
          setStatus(s, 'failed', msg);
          onFailed(s, msg);
        }
      }, CONNECT_TIMEOUT_MS);
    }

    function postSignal(s, type, payload) {
      var from = getClientId();
      if (!from || !s.peerId) return Promise.reject(new Error('会话未就绪'));
      return sendSignal({
        from: from,
        to: s.peerId,
        type: type,
        payload: payload || {},
      });
    }

    function teardownPeerConnection(s) {
      if (s.connectTimer) {
        clearTimeout(s.connectTimer);
        s.connectTimer = null;
      }
      if (s.ctrl) {
        try { s.ctrl.close(); } catch (e) {}
        s.ctrl = null;
      }
      if (s.data) {
        try { s.data.close(); } catch (e) {}
        s.data = null;
      }
      if (s.pc) {
        try { s.pc.close(); } catch (e) {}
        s.pc = null;
      }
      s.pendingCandidates = [];
    }

    function isConnected(peerId) {
      var s = sessions.get(peerId);
      return !!(s && s.status === 'connected' && s.ctrl && s.ctrl.readyState === 'open' && s.data && s.data.readyState === 'open');
    }

    function sendCtrl(s, obj) {
      if (!s || !s.ctrl || s.ctrl.readyState !== 'open') return false;
      s.ctrl.send(JSON.stringify(obj));
      return true;
    }

    function checkOpen(s) {
      if (s.ctrl && s.ctrl.readyState === 'open' && s.data && s.data.readyState === 'open') {
        if (s.status !== 'connected') {
          setStatus(s, 'connected', '');
        }
      }
    }

    function bindCtrlChannel(s, ch) {
      s.ctrl = ch;
      ch.onopen = function () { checkOpen(s); };
      ch.onclose = function () {
        if (s.status === 'connected') {
          setStatus(s, 'closed', '点对点连接已断开');
        }
      };
      ch.onmessage = function (ev) {
        var msg;
        try { msg = JSON.parse(ev.data); } catch (e) { return; }
        handleCtrlMessage(s, msg);
      };
    }

    function bindDataChannel(s, ch) {
      s.data = ch;
      ch.binaryType = 'arraybuffer';
      try { ch.bufferedAmountLowThreshold = LOW_WATER; } catch (e) {}
      ch.onopen = function () { checkOpen(s); };
      ch.onclose = function () {
        if (s.status === 'connected') {
          setStatus(s, 'closed', '数据通道已断开');
        }
      };
      ch.onmessage = function (ev) {
        handleDataFrame(s, ev.data);
      };
    }

    function createPeerConnection(s) {
      teardownPeerConnection(s);
      if (typeof RTCPeerConnection !== 'function') {
        var errMsg = '当前浏览器不支持 WebRTC 点对点直连';
        setStatus(s, 'failed', errMsg);
        onFailed(s, errMsg);
        return null;
      }
      // Pure offline LAN direct connection: empty iceServers (zero external STUN/TURN dependency).
      var pc = new RTCPeerConnection({ iceServers: [] });
      s.pc = pc;
      pc.onicecandidate = function (ev) {
        if (ev.candidate) {
          postSignal(s, 'candidate', { candidate: ev.candidate.toJSON ? ev.candidate.toJSON() : ev.candidate }).catch(function () {});
        }
      };
      pc.oniceconnectionstatechange = function () {
        var st = pc.iceConnectionState;
        if (st === 'failed') {
          var msg = 'WebRTC ICE 直连失败（可能是 Wi-Fi AP 隔离），可重试或改用宿主机中转';
          setStatus(s, 'failed', msg);
          onFailed(s, msg);
        } else if (st === 'disconnected' && s.status === 'connected') {
          setStatus(s, 'connecting', '连接波动，正在尝试恢复...');
          armConnectTimeout(s);
        } else if (st === 'connected' || st === 'completed') {
          checkOpen(s);
        }
      };
      pc.ondatachannel = function (ev) {
        if (ev.channel.label === 'lanbeam-ctrl') bindCtrlChannel(s, ev.channel);
        else if (ev.channel.label === 'lanbeam-data') bindDataChannel(s, ev.channel);
      };
      return pc;
    }

    async function flushCandidates(s) {
      if (!s.pc || !s.pc.remoteDescription) return;
      var queued = s.pendingCandidates.slice();
      s.pendingCandidates = [];
      for (var i = 0; i < queued.length; i++) {
        try {
          await s.pc.addIceCandidate(queued[i]);
        } catch (e) {}
      }
    }

    async function connect(peerId, peerName, peerIP) {
      var s = ensureSession(peerId, peerName, peerIP);
      if (isConnected(peerId)) return s;
      s.role = 'caller';
      setStatus(s, 'inviting', '');
      try {
        await postSignal(s, 'invite', { senderName: getDeviceName() });
      } catch (err) {
        setStatus(s, 'failed', err.message || '发送直连邀请失败');
        onFailed(s, s.error);
      }
      return s;
    }

    async function acceptInvite(peerId) {
      var s = sessions.get(peerId);
      if (!s) return null;
      s.role = 'callee';
      setStatus(s, 'connecting', '');
      armConnectTimeout(s);
      try {
        await postSignal(s, 'accept', { senderName: getDeviceName() });
      } catch (err) {
        setStatus(s, 'failed', err.message || '接受邀请失败');
        onFailed(s, s.error);
      }
      return s;
    }

    async function rejectInvite(peerId) {
      var s = sessions.get(peerId);
      if (!s) return;
      try { await postSignal(s, 'reject', {}); } catch (e) {}
      teardownPeerConnection(s);
      setStatus(s, 'closed', '已拒绝直连邀请');
    }

    function disconnect(peerId) {
      var s = sessions.get(peerId);
      if (!s) return;
      if (s.status === 'connected' || s.status === 'connecting' || s.status === 'inviting') {
        postSignal(s, 'bye', {}).catch(function () {});
      }
      teardownPeerConnection(s);
      setStatus(s, 'closed', '已断开点对点直连');
    }

    async function startOffer(s) {
      var pc = createPeerConnection(s);
      if (!pc) return;
      setStatus(s, 'connecting', '');
      armConnectTimeout(s);
      bindCtrlChannel(s, pc.createDataChannel('lanbeam-ctrl', { ordered: true }));
      bindDataChannel(s, pc.createDataChannel('lanbeam-data', { ordered: true }));
      try {
        var offer = await pc.createOffer();
        await pc.setLocalDescription(offer);
        await postSignal(s, 'offer', { sdp: pc.localDescription });
      } catch (err) {
        setStatus(s, 'failed', err.message || '创建 WebRTC Offer 失败');
        onFailed(s, s.error);
      }
    }

    async function handleSignal(env) {
      if (!env || !env.from || env.to !== getClientId()) return;
      var s = ensureSession(env.from, env.fromName, env.fromIP);
      var payload = env.payload || {};

      switch (env.type) {
        case 'invite':
          s.role = 'callee';
          setStatus(s, 'inviting', '');
          onInvite(s);
          break;

        case 'accept':
          if (s.role === 'caller') {
            await startOffer(s);
          }
          break;

        case 'reject':
          teardownPeerConnection(s);
          setStatus(s, 'closed', '对方已拒绝直连邀请');
          break;

        case 'offer': {
          var pc = createPeerConnection(s);
          if (!pc) return;
          setStatus(s, 'connecting', '');
          armConnectTimeout(s);
          try {
            await pc.setRemoteDescription(payload.sdp);
            await flushCandidates(s);
            var answer = await pc.createAnswer();
            await pc.setLocalDescription(answer);
            await postSignal(s, 'answer', { sdp: pc.localDescription });
          } catch (err) {
            setStatus(s, 'failed', err.message || '处理 WebRTC Offer 失败');
            onFailed(s, s.error);
          }
          break;
        }

        case 'answer':
          if (s.pc && payload.sdp) {
            try {
              await s.pc.setRemoteDescription(payload.sdp);
              await flushCandidates(s);
            } catch (err) {
              setStatus(s, 'failed', err.message || '处理 WebRTC Answer 失败');
              onFailed(s, s.error);
            }
          }
          break;

        case 'candidate':
          if (payload.candidate) {
            if (s.pc && s.pc.remoteDescription) {
              try { await s.pc.addIceCandidate(payload.candidate); } catch (e) {}
            } else {
              s.pendingCandidates.push(payload.candidate);
            }
          }
          break;

        case 'bye':
          teardownPeerConnection(s);
          setStatus(s, 'closed', '对方已断开直连');
          break;
      }
    }

    function sendChat(peerId, text, sensitive) {
      var s = sessions.get(peerId);
      if (!s || !isConnected(peerId)) return null;
      var msg = {
        id: 'p2p-' + Date.now() + '-' + Math.random().toString(16).slice(2, 8),
        direction: 'out',
        sender: getDeviceName(),
        text: text,
        sensitive: !!sensitive,
        createdAt: new Date().toISOString(),
      };
      sendCtrl(s, {
        kind: 'chat',
        id: msg.id,
        sender: msg.sender,
        text: msg.text,
        sensitive: msg.sensitive,
        createdAt: msg.createdAt,
      });
      s.messages.push(msg);
      onChatMessage(s, msg);
      return msg;
    }

    // ---- Storage Backends (File System Access -> OPFS -> Memory fallback) ----
    async function getOpfsRoot() {
      if (navigator.storage && typeof navigator.storage.getDirectory === 'function') {
        try {
          var root = await navigator.storage.getDirectory();
          return await root.getDirectoryHandle(OPFS_DIR, { create: true });
        } catch (e) {
          return null;
        }
      }
      return null;
    }

    function safeOpfsName(fp) {
      return 'part-' + String(fp || 'tmp').replace(/[^a-zA-Z0-9_-]/g, '_').slice(0, 64) + '.bin';
    }

    async function probeResumeOffset(fingerprint) {
      if (!fingerprint) return 0;
      var opfs = await getOpfsRoot();
      if (opfs) {
        try {
          var fh = await opfs.getFileHandle(safeOpfsName(fingerprint), { create: false });
          var f = await fh.getFile();
          if (f && f.size > 0) return f.size;
        } catch (e) {}
      }
      var mem = recvCheckpoints.get(fingerprint);
      return mem ? mem.bytes : 0;
    }

    async function openReceiverSink(t) {
      // Tier 1: File System Access API (desktop Chrome/Edge streaming direct to disk)
      if (typeof window.showSaveFilePicker === 'function') {
        try {
          var handle = await window.showSaveFilePicker({ suggestedName: t.name });
          var writable = await handle.createWritable({ keepExistingData: false });
          return {
            mode: 'fsa',
            resumeOffset: 0,
            write: function (offset, u8) {
              return writable.write({ type: 'write', position: offset, data: u8 });
            },
            finish: async function () {
              await writable.close();
            },
            abort: async function () {
              try { await writable.abort(); } catch (e) {}
            },
          };
        } catch (err) {
          if (err && err.name === 'AbortError') throw err;
        }
      }

      // Tier 2: OPFS (safe for large files on mobile & modern desktop browsers, supports true resume)
      var opfs = await getOpfsRoot();
      if (opfs) {
        try {
          var fileName = safeOpfsName(t.fingerprint);
          var fh = await opfs.getFileHandle(fileName, { create: true });
          var existingFile = await fh.getFile();
          var startOffset = (existingFile && existingFile.size <= t.size) ? existingFile.size : 0;
          var ow = await fh.createWritable({ keepExistingData: startOffset > 0 });
          return {
            mode: 'opfs',
            resumeOffset: startOffset,
            write: function (offset, u8) {
              return ow.write({ type: 'write', position: offset, data: u8 });
            },
            finish: async function () {
              await ow.close();
              var doneFile = await fh.getFile();
              triggerDownloadBlob(doneFile, t.name);
              try { await opfs.removeEntry(fileName); } catch (e) {}
            },
            abort: async function () {
              try { await ow.close(); } catch (e) {}
              try { await opfs.removeEntry(fileName); } catch (e) {}
            },
          };
        } catch (e) {}
      }

      // Tier 3: In-memory Blob fallback (with in-session resume checkpoint)
      var cp = recvCheckpoints.get(t.fingerprint);
      var chunks = cp ? cp.chunks : [];
      var curBytes = cp ? cp.bytes : 0;
      if (curBytes > t.size) {
        chunks = [];
        curBytes = 0;
      }
      var warn = t.size > MEM_WARN_BYTES ? '文件超过 256MB 且当前环境不支持流式落盘，建议开启 HTTPS 或走宿主机断点上传' : '';
      return {
        mode: 'memory',
        warning: warn,
        resumeOffset: curBytes,
        write: async function (offset, u8) {
          if (offset === curBytes) {
            var copy = new Uint8Array(u8.byteLength);
            copy.set(u8);
            chunks.push(copy);
            curBytes += copy.byteLength;
            recvCheckpoints.set(t.fingerprint, { bytes: curBytes, chunks: chunks });
          }
        },
        finish: async function () {
          var blob = new Blob(chunks, { type: t.mimeType || 'application/octet-stream' });
          triggerDownloadBlob(blob, t.name);
          recvCheckpoints.delete(t.fingerprint);
          chunks = [];
        },
        abort: async function () {
          recvCheckpoints.delete(t.fingerprint);
          chunks = [];
        },
      };
    }

    function triggerDownloadBlob(blob, filename) {
      var url = URL.createObjectURL(blob);
      var a = document.createElement('a');
      a.href = url;
      a.download = filename || 'download.bin';
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(function () { URL.revokeObjectURL(url); }, 15000);
    }

    async function sendFile(peerId, file) {
      var s = sessions.get(peerId);
      if (!s || !isConnected(peerId)) return null;
      var fp = await computeFingerprint(file);
      var seqId = nextSeqId++;
      var id = 'pf-' + Date.now() + '-' + seqId;
      var t = {
        id: id,
        seqId: seqId,
        direction: 'send',
        name: file.name,
        size: file.size,
        mimeType: file.type || 'application/octet-stream',
        fingerprint: fp,
        file: file,
        loadedBytes: 0,
        status: 'offering', // offering | sending | paused | done | canceled | error
        storageMode: 'p2p',
        speed: 0,
        lastTime: Date.now(),
        lastLoaded: 0,
        error: '',
      };
      s.transfers.set(id, t);
      s.seqToTransfer.set(seqId, id);
      onTransferUpdate(s, t);
      sendCtrl(s, {
        kind: 'file-offer',
        transferId: id,
        seqId: seqId,
        name: t.name,
        size: t.size,
        mimeType: t.mimeType,
        fingerprint: fp,
      });
      return t;
    }

    async function acceptFile(peerId, transferId) {
      var s = sessions.get(peerId);
      if (!s) return;
      var t = s.transfers.get(transferId);
      if (!t || t.direction !== 'recv') return;
      try {
        var sink = await openReceiverSink(t);
        t.sink = sink;
        t.storageMode = sink.mode;
        t.warning = sink.warning || '';
        t.writeChain = Promise.resolve();
        t.loadedBytes = Math.min(t.size, sink.resumeOffset || 0);
        t.status = 'receiving';
        t.lastTime = Date.now();
        t.lastLoaded = t.loadedBytes;
        onTransferUpdate(s, t);
        sendCtrl(s, {
          kind: 'file-accept',
          transferId: t.id,
          resumeOffset: t.loadedBytes,
          storageMode: sink.mode,
        });
      } catch (err) {
        if (err && err.name === 'AbortError') return;
        t.status = 'error';
        t.error = err.message || '打开保存位置失败';
        onTransferUpdate(s, t);
      }
    }

    function pauseTransfer(peerId, transferId) {
      var s = sessions.get(peerId);
      if (!s) return;
      var t = s.transfers.get(transferId);
      if (!t || (t.status !== 'sending' && t.status !== 'receiving')) return;
      t.status = 'paused';
      t.speed = 0;
      onTransferUpdate(s, t);
      sendCtrl(s, { kind: 'file-pause', transferId: t.id });
    }

    function resumeTransfer(peerId, transferId) {
      var s = sessions.get(peerId);
      if (!s) return;
      var t = s.transfers.get(transferId);
      if (!t || t.status !== 'paused') return;
      if (t.direction === 'recv') {
        t.status = 'receiving';
        onTransferUpdate(s, t);
        sendCtrl(s, { kind: 'file-accept', transferId: t.id, resumeOffset: t.loadedBytes });
      } else {
        t.status = 'offering';
        onTransferUpdate(s, t);
        sendCtrl(s, { kind: 'file-resume-req', transferId: t.id });
      }
    }

    function cancelTransfer(peerId, transferId) {
      var s = sessions.get(peerId);
      if (!s) return;
      var t = s.transfers.get(transferId);
      if (!t) return;
      t.status = 'canceled';
      t.speed = 0;
      if (t.sink && typeof t.sink.abort === 'function') {
        t.sink.abort().catch(function () {});
        t.sink = null;
      }
      onTransferUpdate(s, t);
      sendCtrl(s, { kind: 'file-cancel', transferId: t.id });
    }

    function waitForLowWater(ch) {
      return new Promise(function (resolve) {
        if (!ch || ch.readyState !== 'open' || ch.bufferedAmount <= LOW_WATER) {
          resolve();
          return;
        }
        var done = false;
        var finish = function () {
          if (done) return;
          done = true;
          try { ch.removeEventListener('bufferedamountlow', finish); } catch (e) {}
          clearTimeout(timer);
          resolve();
        };
        ch.addEventListener('bufferedamountlow', finish);
        var timer = setTimeout(finish, 80);
      });
    }

    async function pumpFileSend(s, t, startOffset) {
      if (!t.file || !s.data || s.data.readyState !== 'open') return;
      if (t.pumping) return;
      t.pumping = true;
      t.status = 'sending';
      t.loadedBytes = Math.max(0, Math.min(t.size, startOffset || 0));
      t.lastTime = Date.now();
      t.lastLoaded = t.loadedBytes;
      onTransferUpdate(s, t);

      var offset = t.loadedBytes;
      try {
        while (offset < t.size && t.status === 'sending') {
          if (!s.data || s.data.readyState !== 'open') {
            t.status = 'paused';
            onTransferUpdate(s, t);
            return;
          }
          if (s.data.bufferedAmount >= HIGH_WATER) {
            await waitForLowWater(s.data);
            if (t.status !== 'sending') return;
          }
          var end = Math.min(offset + CHUNK_BYTES, t.size);
          var buf = await t.file.slice(offset, end).arrayBuffer();
          if (t.status !== 'sending') return;
          var frame = encodeDataFrame(t.seqId, offset, buf);
          s.data.send(frame);
          offset = end;
          t.loadedBytes = offset;
          var now = Date.now();
          var dt = (now - t.lastTime) / 1000;
          if (dt >= 0.25) {
            t.speed = Math.max(0, (t.loadedBytes - t.lastLoaded) / dt);
            t.lastTime = now;
            t.lastLoaded = t.loadedBytes;
            onTransferUpdate(s, t);
          }
        }
        if (t.status === 'sending' && offset >= t.size) {
          t.status = 'done';
          t.speed = 0;
          onTransferUpdate(s, t);
          sendCtrl(s, { kind: 'file-complete', transferId: t.id });
        }
      } catch (err) {
        if (t.status === 'sending') {
          t.status = 'error';
          t.error = err.message || '直传发送失败';
          onTransferUpdate(s, t);
        }
      } finally {
        t.pumping = false;
      }
    }

    function handleCtrlMessage(s, msg) {
      if (!msg || !msg.kind) return;
      switch (msg.kind) {
        case 'chat': {
          var chat = {
            id: msg.id || ('p2p-' + Date.now()),
            direction: 'in',
            sender: msg.sender || s.peerName,
            text: String(msg.text || ''),
            sensitive: !!msg.sensitive,
            createdAt: msg.createdAt || new Date().toISOString(),
          };
          s.messages.push(chat);
          onChatMessage(s, chat);
          break;
        }
        case 'file-offer': {
          var t = {
            id: msg.transferId,
            seqId: msg.seqId,
            direction: 'recv',
            name: msg.name || 'file.bin',
            size: Number(msg.size) || 0,
            mimeType: msg.mimeType || 'application/octet-stream',
            fingerprint: msg.fingerprint || '',
            loadedBytes: 0,
            status: 'offered',
            storageMode: '',
            speed: 0,
            lastTime: Date.now(),
            lastLoaded: 0,
            error: '',
            resumeHint: 0,
          };
          s.transfers.set(t.id, t);
          s.seqToTransfer.set(t.seqId, t.id);
          probeResumeOffset(t.fingerprint).then(function (off) {
            if (off > 0 && off < t.size) {
              t.resumeHint = off;
              onTransferUpdate(s, t);
            }
          });
          onFileOffer(s, t);
          break;
        }
        case 'file-accept': {
          var sendT = s.transfers.get(msg.transferId);
          if (sendT && sendT.direction === 'send') {
            pumpFileSend(s, sendT, Number(msg.resumeOffset) || 0);
          }
          break;
        }
        case 'file-resume-req': {
          var recvT = s.transfers.get(msg.transferId);
          if (recvT && recvT.direction === 'recv' && recvT.status === 'paused') {
            recvT.status = 'receiving';
            onTransferUpdate(s, recvT);
            sendCtrl(s, { kind: 'file-accept', transferId: recvT.id, resumeOffset: recvT.loadedBytes });
          }
          break;
        }
        case 'file-pause': {
          var pt = s.transfers.get(msg.transferId);
          if (pt && (pt.status === 'sending' || pt.status === 'receiving')) {
            pt.status = 'paused';
            pt.speed = 0;
            onTransferUpdate(s, pt);
          }
          break;
        }
        case 'file-cancel': {
          var ct = s.transfers.get(msg.transferId);
          if (ct) {
            ct.status = 'canceled';
            ct.speed = 0;
            if (ct.sink && typeof ct.sink.abort === 'function') {
              ct.sink.abort().catch(function () {});
              ct.sink = null;
            }
            onTransferUpdate(s, ct);
          }
          break;
        }
        case 'file-complete': {
          var ft = s.transfers.get(msg.transferId);
          if (!ft || ft.direction !== 'recv') return;
          var chain = ft.writeChain || Promise.resolve();
          chain.then(async function () {
            if (ft.status === 'canceled') return;
            if (ft.sink && typeof ft.sink.finish === 'function') {
              await ft.sink.finish();
              ft.sink = null;
            }
            ft.loadedBytes = ft.size;
            ft.status = 'done';
            ft.speed = 0;
            onTransferUpdate(s, ft);
          }).catch(function (err) {
            ft.status = 'error';
            ft.error = (err && err.message) || '保存文件失败';
            onTransferUpdate(s, ft);
          });
          break;
        }
      }
    }

    function handleDataFrame(s, rawBuf) {
      var frame = decodeDataFrame(rawBuf);
      if (!frame) return;
      var tid = s.seqToTransfer.get(frame.seqId);
      if (!tid) return;
      var t = s.transfers.get(tid);
      if (!t || t.direction !== 'recv' || !t.sink || t.status !== 'receiving') return;
      var chunkCopy = new Uint8Array(frame.payload.byteLength);
      chunkCopy.set(frame.payload);
      t.writeChain = (t.writeChain || Promise.resolve()).then(function () {
        if (!t.sink || t.status !== 'receiving') return;
        return t.sink.write(frame.offset, chunkCopy).then(function () {
          var nextEnd = frame.offset + chunkCopy.byteLength;
          if (nextEnd > t.loadedBytes) t.loadedBytes = Math.min(t.size, nextEnd);
          var now = Date.now();
          var dt = (now - t.lastTime) / 1000;
          if (dt >= 0.25) {
            t.speed = Math.max(0, (t.loadedBytes - t.lastLoaded) / dt);
            t.lastTime = now;
            t.lastLoaded = t.loadedBytes;
            onTransferUpdate(s, t);
          }
        });
      }).catch(function (err) {
        t.status = 'error';
        t.error = (err && err.message) || '写入文件失败';
        onTransferUpdate(s, t);
      });
    }

    return {
      encodeDataFrame: encodeDataFrame,
      decodeDataFrame: decodeDataFrame,
      getSession: function (peerId) { return sessions.get(peerId) || null; },
      isConnected: isConnected,
      connect: connect,
      acceptInvite: acceptInvite,
      rejectInvite: rejectInvite,
      disconnect: disconnect,
      handleSignal: handleSignal,
      sendChat: sendChat,
      sendFile: sendFile,
      acceptFile: acceptFile,
      pauseTransfer: pauseTransfer,
      resumeTransfer: resumeTransfer,
      cancelTransfer: cancelTransfer,
    };
  }

  return {
    MAGIC: MAGIC,
    HEADER_BYTES: HEADER_BYTES,
    CHUNK_BYTES: CHUNK_BYTES,
    encodeDataFrame: encodeDataFrame,
    decodeDataFrame: decodeDataFrame,
    createRTCManager: createRTCManager,
  };
});
