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

  function t(k, p) {
    var i18n = (typeof window !== 'undefined' && window.LanBeamI18n)
      || (typeof globalThis !== 'undefined' && globalThis.LanBeamI18n);
    return (i18n && typeof i18n.t === 'function') ? i18n.t(k, p) : k;
  }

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
    var getDeviceName = options.getDeviceName || function () { return t('device.defaultOs'); };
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
          peerName: peerName || t('device.lanPeer'),
          peerNameExplicit: !!peerName,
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
          errorKey: '',
        };
        sessions.set(peerId, s);
      } else {
        if (peerName) {
          s.peerName = peerName;
          s.peerNameExplicit = true;
        }
        if (peerIP) s.peerIP = peerIP;
      }
      return s;
    }

    function setStatus(s, status, errMsg, errKey) {
      s.status = status;
      s.errorKey = errKey || '';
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
          var msg = t('p2p.err.timeout');
          setStatus(s, 'failed', msg, 'p2p.err.timeout');
          onFailed(s, msg);
        }
      }, CONNECT_TIMEOUT_MS);
    }

    function postSignal(s, type, payload) {
      var from = getClientId();
      if (!from || !s.peerId) return Promise.reject(new Error(t('p2p.err.sessionNotReady')));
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
          setStatus(s, 'closed', t('p2p.err.connClosed'), 'p2p.err.connClosed');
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
          setStatus(s, 'closed', t('p2p.err.dataChannelClosed'), 'p2p.err.dataChannelClosed');
        }
      };
      ch.onmessage = function (ev) {
        handleDataFrame(s, ev.data);
      };
    }

    function createPeerConnection(s) {
      teardownPeerConnection(s);
      if (typeof RTCPeerConnection !== 'function') {
        var errMsg = t('p2p.err.webrtcUnsupported');
        setStatus(s, 'failed', errMsg, 'p2p.err.webrtcUnsupported');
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
          var msg = t('p2p.err.iceFailed');
          setStatus(s, 'failed', msg, 'p2p.err.iceFailed');
          onFailed(s, msg);
        } else if (st === 'disconnected' && s.status === 'connected') {
          setStatus(s, 'connecting', t('p2p.err.reconnecting'), 'p2p.err.reconnecting');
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
        setStatus(s, 'failed', (err && err.message) || t('p2p.err.inviteFailed'), (err && err.message) ? '' : 'p2p.err.inviteFailed');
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
        setStatus(s, 'failed', (err && err.message) || t('p2p.err.acceptFailed'), (err && err.message) ? '' : 'p2p.err.acceptFailed');
        onFailed(s, s.error);
      }
      return s;
    }

    async function rejectInvite(peerId) {
      var s = sessions.get(peerId);
      if (!s) return;
      try { await postSignal(s, 'reject', {}); } catch (e) {}
      teardownPeerConnection(s);
      setStatus(s, 'closed', t('p2p.err.inviteRejected'), 'p2p.err.inviteRejected');
    }

    function disconnect(peerId) {
      var s = sessions.get(peerId);
      if (!s) return;
      if (s.status === 'connected' || s.status === 'connecting' || s.status === 'inviting') {
        postSignal(s, 'bye', {}).catch(function () {});
      }
      teardownPeerConnection(s);
      setStatus(s, 'closed', t('p2p.err.disconnected'), 'p2p.err.disconnected');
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
        setStatus(s, 'failed', (err && err.message) || t('p2p.err.offerCreateFailed'), (err && err.message) ? '' : 'p2p.err.offerCreateFailed');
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
          setStatus(s, 'closed', t('p2p.err.peerRejected'), 'p2p.err.peerRejected');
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
            setStatus(s, 'failed', (err && err.message) || t('p2p.err.offerHandleFailed'), (err && err.message) ? '' : 'p2p.err.offerHandleFailed');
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
              setStatus(s, 'failed', (err && err.message) || t('p2p.err.answerHandleFailed'), (err && err.message) ? '' : 'p2p.err.answerHandleFailed');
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
          setStatus(s, 'closed', t('p2p.err.peerDisconnected'), 'p2p.err.peerDisconnected');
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

    async function openReceiverSink(tr) {
      // Tier 1: File System Access API (desktop Chrome/Edge streaming direct to disk)
      if (typeof window.showSaveFilePicker === 'function') {
        try {
          var handle = await window.showSaveFilePicker({ suggestedName: tr.name });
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
          var fileName = safeOpfsName(tr.fingerprint);
          var fh = await opfs.getFileHandle(fileName, { create: true });
          var existingFile = await fh.getFile();
          var startOffset = (existingFile && existingFile.size <= tr.size) ? existingFile.size : 0;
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
              triggerDownloadBlob(doneFile, tr.name);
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
      var cp = recvCheckpoints.get(tr.fingerprint);
      var chunks = cp ? cp.chunks : [];
      var curBytes = cp ? cp.bytes : 0;
      if (curBytes > tr.size) {
        chunks = [];
        curBytes = 0;
      }
      var warnKey = tr.size > MEM_WARN_BYTES ? 'p2p.warn.memLimit' : '';
      var warn = warnKey ? t('p2p.warn.memLimit') : '';
      return {
        mode: 'memory',
        warning: warn,
        warningKey: warnKey,
        resumeOffset: curBytes,
        write: async function (offset, u8) {
          if (offset === curBytes) {
            var copy = new Uint8Array(u8.byteLength);
            copy.set(u8);
            chunks.push(copy);
            curBytes += copy.byteLength;
            recvCheckpoints.set(tr.fingerprint, { bytes: curBytes, chunks: chunks });
          }
        },
        finish: async function () {
          var blob = new Blob(chunks, { type: tr.mimeType || 'application/octet-stream' });
          triggerDownloadBlob(blob, tr.name);
          recvCheckpoints.delete(tr.fingerprint);
          chunks = [];
        },
        abort: async function () {
          recvCheckpoints.delete(tr.fingerprint);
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
      var tr = {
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
        errorKey: '',
        warning: '',
        warningKey: '',
      };
      s.transfers.set(id, tr);
      s.seqToTransfer.set(seqId, id);
      onTransferUpdate(s, tr);
      sendCtrl(s, {
        kind: 'file-offer',
        transferId: id,
        seqId: seqId,
        name: tr.name,
        size: tr.size,
        mimeType: tr.mimeType,
        fingerprint: fp,
      });
      return tr;
    }

    async function acceptFile(peerId, transferId) {
      var s = sessions.get(peerId);
      if (!s) return;
      var tr = s.transfers.get(transferId);
      if (!tr || tr.direction !== 'recv') return;
      try {
        var sink = await openReceiverSink(tr);
        tr.sink = sink;
        tr.storageMode = sink.mode;
        tr.warning = sink.warning || '';
        tr.warningKey = sink.warningKey || '';
        tr.writeChain = Promise.resolve();
        tr.loadedBytes = Math.min(tr.size, sink.resumeOffset || 0);
        tr.status = 'receiving';
        tr.lastTime = Date.now();
        tr.lastLoaded = tr.loadedBytes;
        onTransferUpdate(s, tr);
        sendCtrl(s, {
          kind: 'file-accept',
          transferId: tr.id,
          resumeOffset: tr.loadedBytes,
          storageMode: sink.mode,
        });
      } catch (err) {
        if (err && err.name === 'AbortError') return;
        tr.status = 'error';
        tr.errorKey = (err && err.message) ? '' : 'p2p.err.openSaveFailed';
        tr.error = (err && err.message) || t('p2p.err.openSaveFailed');
        onTransferUpdate(s, tr);
      }
    }

    function pauseTransfer(peerId, transferId) {
      var s = sessions.get(peerId);
      if (!s) return;
      var tr = s.transfers.get(transferId);
      if (!tr || (tr.status !== 'sending' && tr.status !== 'receiving')) return;
      tr.status = 'paused';
      tr.speed = 0;
      onTransferUpdate(s, tr);
      sendCtrl(s, { kind: 'file-pause', transferId: tr.id });
    }

    function resumeTransfer(peerId, transferId) {
      var s = sessions.get(peerId);
      if (!s) return;
      var tr = s.transfers.get(transferId);
      if (!tr || tr.status !== 'paused') return;
      if (tr.direction === 'recv') {
        tr.status = 'receiving';
        onTransferUpdate(s, tr);
        sendCtrl(s, { kind: 'file-accept', transferId: tr.id, resumeOffset: tr.loadedBytes });
      } else {
        tr.status = 'offering';
        onTransferUpdate(s, tr);
        sendCtrl(s, { kind: 'file-resume-req', transferId: tr.id });
      }
    }

    function cancelTransfer(peerId, transferId) {
      var s = sessions.get(peerId);
      if (!s) return;
      var tr = s.transfers.get(transferId);
      if (!tr) return;
      tr.status = 'canceled';
      tr.speed = 0;
      if (tr.sink && typeof tr.sink.abort === 'function') {
        tr.sink.abort().catch(function () {});
        tr.sink = null;
      }
      onTransferUpdate(s, tr);
      sendCtrl(s, { kind: 'file-cancel', transferId: tr.id });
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

    async function pumpFileSend(s, tr, startOffset) {
      if (!tr.file || !s.data || s.data.readyState !== 'open') return;
      if (tr.pumping) return;
      tr.pumping = true;
      tr.status = 'sending';
      tr.loadedBytes = Math.max(0, Math.min(tr.size, startOffset || 0));
      tr.lastTime = Date.now();
      tr.lastLoaded = tr.loadedBytes;
      onTransferUpdate(s, tr);

      var offset = tr.loadedBytes;
      try {
        while (offset < tr.size && tr.status === 'sending') {
          if (!s.data || s.data.readyState !== 'open') {
            tr.status = 'paused';
            onTransferUpdate(s, tr);
            return;
          }
          if (s.data.bufferedAmount >= HIGH_WATER) {
            await waitForLowWater(s.data);
            if (tr.status !== 'sending') return;
          }
          var end = Math.min(offset + CHUNK_BYTES, tr.size);
          var buf = await tr.file.slice(offset, end).arrayBuffer();
          if (tr.status !== 'sending') return;
          var frame = encodeDataFrame(tr.seqId, offset, buf);
          s.data.send(frame);
          offset = end;
          tr.loadedBytes = offset;
          var now = Date.now();
          var dt = (now - tr.lastTime) / 1000;
          if (dt >= 0.25) {
            tr.speed = Math.max(0, (tr.loadedBytes - tr.lastLoaded) / dt);
            tr.lastTime = now;
            tr.lastLoaded = tr.loadedBytes;
            onTransferUpdate(s, tr);
          }
        }
        if (tr.status === 'sending' && offset >= tr.size) {
          tr.status = 'done';
          tr.speed = 0;
          onTransferUpdate(s, tr);
          sendCtrl(s, { kind: 'file-complete', transferId: tr.id });
        }
      } catch (err) {
        if (tr.status === 'sending') {
          tr.status = 'error';
          tr.errorKey = (err && err.message) ? '' : 'p2p.err.sendFailed';
          tr.error = (err && err.message) || t('p2p.err.sendFailed');
          onTransferUpdate(s, tr);
        }
      } finally {
        tr.pumping = false;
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
          var tr = {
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
            errorKey: '',
            warning: '',
            warningKey: '',
            resumeHint: 0,
          };
          s.transfers.set(tr.id, tr);
          s.seqToTransfer.set(tr.seqId, tr.id);
          probeResumeOffset(tr.fingerprint).then(function (off) {
            if (off > 0 && off < tr.size) {
              tr.resumeHint = off;
              onTransferUpdate(s, tr);
            }
          });
          onFileOffer(s, tr);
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
            ft.errorKey = (err && err.message) ? '' : 'p2p.err.saveFailed';
            ft.error = (err && err.message) || t('p2p.err.saveFailed');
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
      var tr = s.transfers.get(tid);
      if (!tr || tr.direction !== 'recv' || !tr.sink || tr.status !== 'receiving') return;
      var chunkCopy = new Uint8Array(frame.payload.byteLength);
      chunkCopy.set(frame.payload);
      tr.writeChain = (tr.writeChain || Promise.resolve()).then(function () {
        if (!tr.sink || tr.status !== 'receiving') return;
        return tr.sink.write(frame.offset, chunkCopy).then(function () {
          var nextEnd = frame.offset + chunkCopy.byteLength;
          if (nextEnd > tr.loadedBytes) tr.loadedBytes = Math.min(tr.size, nextEnd);
          var now = Date.now();
          var dt = (now - tr.lastTime) / 1000;
          if (dt >= 0.25) {
            tr.speed = Math.max(0, (tr.loadedBytes - tr.lastLoaded) / dt);
            tr.lastTime = now;
            tr.lastLoaded = tr.loadedBytes;
            onTransferUpdate(s, tr);
          }
        });
      }).catch(function (err) {
        tr.status = 'error';
        tr.errorKey = (err && err.message) ? '' : 'p2p.err.writeFailed';
        tr.error = (err && err.message) || t('p2p.err.writeFailed');
        onTransferUpdate(s, tr);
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
