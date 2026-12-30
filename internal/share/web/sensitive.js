(function (root, factory) {
  const api = factory();
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
  }
  if (root) {
    root.LanBeamSensitive = api;
  }
})(typeof globalThis !== 'undefined' ? globalThis : (typeof window !== 'undefined' ? window : this), () => {
  'use strict';

  const MASK_TOKEN = '********';

  const CN_SENSITIVE_SUFFIXES = [
    '访问令牌', '通行码', '安全码', '授权码', '鉴权码',
    '密码', '口令', '密钥', '秘钥', '私钥', '令牌', 'pin码',
  ];
  const JA_SENSITIVE_SUFFIXES = [
    'アクセストークン', 'リフレッシュトークン', 'シークレットキー',
    'パスワード', 'パスコード', 'パスフレーズ', 'シークレット',
    'トークン', 'アクセスキー', 'apiキー', 'pinコード', 'pin番号',
    '暗証番号', '認証コード', '秘密鍵', '暗号鍵', '合言葉',
  ];
  const CN_META_SUFFIX_RE = /(?:长度|规则|提示|错误|框|策略|强度|开关)$/;
  const CN_META_PREFIX_RE = /^(?:修改|忘记|设置|重置|输入|确认)/;
  const JA_META_SUFFIX_RE = /(?:の長さ|ルール|ポリシー|強度|変更|忘れ|設定|リセット|入力|確認|画面|欄)$/;
  const JA_META_PREFIX_RE = /^(?:変更|設定|入力|確認)/;

  const EN_SINGLE_KEYS = new Set([
    'password', 'passwd', 'pwd', 'passcode', 'passphrase',
    'secret', 'token', 'apikey', 'secretkey', 'accesskey',
    'privatekey', 'accesstoken', 'refreshtoken', 'authtoken',
    'clientsecret', 'appsecret', 'pin',
  ]);
  const EN_STANDALONE_KEYS = new Set(['ak', 'sk', 'pass']);
  const EN_PAIR_KEYS = new Set([
    'api_key', 'access_key', 'secret_key', 'private_key', 'signing_key',
    'master_key', 'encryption_key', 'auth_key', 'app_key', 'client_key',
    'license_key', 'api_token', 'access_token', 'refresh_token', 'auth_token',
    'bearer_token', 'session_token', 'id_token', 'client_secret', 'app_secret',
    'webhook_secret', 'db_pass', 'ssh_pass', 'wifi_pass', 'root_pass',
    'admin_pass', 'user_pass', 'login_pass',
  ]);

  const PLACEHOLDER_WORDS = new Set([
    '', 'null', 'undefined', 'true', 'false', '无', '空', '未设置', 'なし', '未設定', 'none', 'nil',
  ]);

  const SECRET_PREFIX_SOURCES = [
    'sk-(?:proj-|ant-|live-|test-)?[A-Za-z0-9_-]{16,}',
    '(?:pk|rk)_(?:live|test)_[A-Za-z0-9]{16,}',
    'gh[pousr]_[A-Za-z0-9]{20,}',
    'github_pat_[A-Za-z0-9_]{20,}',
    'glpat-[A-Za-z0-9_-]{16,}',
    'A(?:K|S)IA[0-9A-Z]{16}',
    'AIza[0-9A-Za-z_-]{30,}',
    'xox[baprs]-[0-9A-Za-z-]{10,}',
    'hf_[A-Za-z0-9]{20,}',
    'LTAI[A-Za-z0-9]{12,}',
    'AKID[A-Za-z0-9]{20,}',
    'npm_[A-Za-z0-9]{20,}',
    'pypi-[A-Za-z0-9_-]{20,}',
    'SG\\.[A-Za-z0-9_-]{16,}\\.[A-Za-z0-9_-]{16,}',
  ];

  function isPlaceholderValue(val) {
    if (typeof val !== 'string') return true;
    const trimmed = val.trim();
    if (!trimmed) return true;
    if (PLACEHOLDER_WORDS.has(trimmed.toLowerCase())) return true;
    if (/^<[^<>\r\n]+>$/.test(trimmed)) return true;
    if (/^[*•]+$/.test(trimmed)) return true;
    return false;
  }

  function splitKeySegments(str) {
    return str
      .replace(/([a-z0-9])([A-Z])/g, '$1_$2')
      .replace(/([A-Z]+)([A-Z][a-z])/g, '$1_$2')
      .toLowerCase()
      .split(/[^a-z0-9]+/)
      .filter(Boolean);
  }

  function isSensitiveKeyName(rawKey) {
    if (typeof rawKey !== 'string') return false;
    let key = rawKey.trim()
      .replace(/^export\s+/i, '')
      .replace(/^["'`]+|["'`]+$/g, '')
      .trim();
    if (!key) return false;

    const spaceCount = (key.match(/ /g) || []).length;
    if (spaceCount > 4) return false;

    // Chinese / Japanese key check
    if (/[\u3040-\u30ff\u4e00-\u9fff]/.test(key)) {
      const lower = key.toLowerCase().replace(/[\s\u3000]+/g, '');
      if (
        CN_META_SUFFIX_RE.test(lower) ||
        CN_META_PREFIX_RE.test(lower) ||
        JA_META_SUFFIX_RE.test(lower) ||
        JA_META_PREFIX_RE.test(lower)
      ) {
        return false;
      }
      for (const suffix of CN_SENSITIVE_SUFFIXES) {
        if (lower.endsWith(suffix)) {
          return true;
        }
      }
      for (const suffix of JA_SENSITIVE_SUFFIXES) {
        if (lower.endsWith(suffix)) {
          return true;
        }
      }
      return false;
    }

    const segs = splitKeySegments(key);
    if (segs.length === 0) return false;
    if (segs.length === 1 && EN_STANDALONE_KEYS.has(segs[0])) {
      return true;
    }
    const last = segs[segs.length - 1];
    if (EN_SINGLE_KEYS.has(last)) {
      return true;
    }
    if (segs.length >= 2) {
      const pair = segs[segs.length - 2] + '_' + last;
      if (EN_PAIR_KEYS.has(pair)) {
        return true;
      }
    }
    return false;
  }

  function isRangeCovered(spans, start, end) {
    for (let i = 0; i < spans.length; i++) {
      const s = spans[i];
      if (start >= s.start && end <= s.end) return true;
      if (start < s.end && end > s.start) return true;
    }
    return false;
  }

  function collectPEMSpans(text, spans) {
    const fullRe = /-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z0-9 ]*PRIVATE KEY-----/g;
    let m;
    while ((m = fullRe.exec(text)) !== null) {
      spans.push({ start: m.index, end: m.index + m[0].length, reason: 'private-key' });
    }
    const openRe = /-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----[\s\S]*/g;
    while ((m = openRe.exec(text)) !== null) {
      const start = m.index;
      const end = m.index + m[0].length;
      if (!isRangeCovered(spans, start, Math.min(end, start + 32))) {
        spans.push({ start, end, reason: 'private-key' });
      }
    }
  }

  function collectCredentialURLSpans(text, spans) {
    const urlCredRe = /([a-zA-Z][a-zA-Z0-9+.-]{1,20}:\/\/)([^\s/@:?#]+):([^\s/@]+)@/g;
    let m;
    while ((m = urlCredRe.exec(text)) !== null) {
      const passStart = m.index + m[1].length + m[2].length + 1;
      const passEnd = passStart + m[3].length;
      if (!isPlaceholderValue(m[3])) {
        spans.push({ start: passStart, end: passEnd, reason: 'credential-url' });
      }
    }
  }

  function collectBearerSpans(text, spans) {
    const authRe = /\b(Bearer|Basic)([ \t]+)([A-Za-z0-9._~+/=-]{8,})/gi;
    let m;
    while ((m = authRe.exec(text)) !== null) {
      const tokStart = m.index + m[1].length + m[2].length;
      const tokEnd = tokStart + m[3].length;
      if (!isPlaceholderValue(m[3])) {
        spans.push({ start: tokStart, end: tokEnd, reason: 'bearer' });
      }
    }
  }

  function collectJWTSpans(text, spans) {
    const jwtRe = /(^|[^A-Za-z0-9_-])(eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,})(?![A-Za-z0-9_-])/g;
    let m;
    while ((m = jwtRe.exec(text)) !== null) {
      const start = m.index + m[1].length;
      const end = start + m[2].length;
      spans.push({ start, end, reason: 'jwt' });
    }
  }

  function collectAPIKeySpans(text, spans) {
    const re = new RegExp('(^|[^A-Za-z0-9_-])(' + SECRET_PREFIX_SOURCES.join('|') + ')(?![A-Za-z0-9_-])', 'g');
    let m;
    while ((m = re.exec(text)) !== null) {
      const start = m.index + m[1].length;
      const end = start + m[2].length;
      spans.push({ start, end, reason: 'api-key' });
    }
  }

  // Standalone high-entropy mixed alphanumeric strings (e.g. eypf5gzzFynqq3kL)
  // are treated as raw tokens/access codes without a recognizable vendor prefix.
  const RANDOM_TOKEN_RE = /(^|[^A-Za-z0-9_-])([A-Za-z0-9]{12,32})(?![A-Za-z0-9_-])/g;

  function shannonEntropy(str) {
    const counts = Object.create(null);
    for (let i = 0; i < str.length; i++) {
      const ch = str[i];
      counts[ch] = (counts[ch] || 0) + 1;
    }
    let entropy = 0;
    for (const ch in counts) {
      const p = counts[ch] / str.length;
      entropy -= p * Math.log2(p);
    }
    return entropy;
  }

  function looksLikeRandomSecret(token, prefix) {
    // Long digit-only runs (access codes, card numbers) are sensitive;
    // epoch millisecond timestamps are not.
    if (/^[0-9]+$/.test(token)) {
      return token.length >= 12 &&
        !/^1[5-9][0-9]{11}$/.test(token) &&
        shannonEntropy(token) >= 3.0;
    }
    if (/^[0-9a-fA-F]+$/.test(token)) return false;
    if (!/[a-z]/.test(token) || !/[A-Z]/.test(token) || !/[0-9]/.test(token)) return false;
    if (/^AAAA/.test(token)) return false;
    if (/(?:ssh-(?:rsa|ed25519|dss|ecdsa)|PUBLIC KEY)[^\s]*\s*$/.test(prefix)) return false;
    if (/(.{2,6})\1/.test(token)) return false;
    return shannonEntropy(token) >= 3.5;
  }

  function collectRandomTokenSpans(text, spans) {
    RANDOM_TOKEN_RE.lastIndex = 0;
    let m;
    while ((m = RANDOM_TOKEN_RE.exec(text)) !== null) {
      const start = m.index + m[1].length;
      const token = m[2];
      if (!looksLikeRandomSecret(token, text.slice(0, start))) continue;
      const end = start + token.length;
      if (!isRangeCovered(spans, start, end)) {
        spans.push({ start, end, reason: 'random-secret' });
      }
    }
  }

  function collectLineKVSpans(line, offset, spans) {
    const lineSpans = [];

    // 6a: JSON quoted "key": "value"
    const jsonRe = /(["'])([^"'\r\n]{1,64})\1\s*:\s*(["'])([^"'\r\n]+)\3/g;
    let m;
    while ((m = jsonRe.exec(line)) !== null) {
      const key = m[2];
      const val = m[4];
      if (!isSensitiveKeyName(key) || isPlaceholderValue(val)) continue;
      const valOffsetInMatch = m[0].lastIndexOf(m[3] + val + m[3]) + 1;
      const start = offset + m.index + valOffsetInMatch;
      const end = start + val.length;
      lineSpans.push({ start, end, reason: 'kv-secret' });
      spans.push({ start, end, reason: 'kv-secret' });
    }

    // 6b: General key[:：=]value
    const kvRe = /(^|[\s\u3000,，、;；({\[「『])((?:export[ \t]+)?(?:[\u3040-\u30ff\u4e00-\u9fffA-Za-z0-9_.-]{1,40}))([ \t]*[:：=][ \t]*)/g;
    while ((m = kvRe.exec(line)) !== null) {
      const lead = m[1];
      const rawKey = m[2];
      const sep = m[3];
      const keyStart = offset + m.index + lead.length;
      const valStartInLine = m.index + m[0].length;
      const absValStart = offset + valStartInLine;

      // Skip URL schemes like http:// or postgres://
      if (line.slice(valStartInLine, valStartInLine + 2) === '//') continue;
      // Skip if this key/value position is already covered by 6a or an earlier span
      if (isRangeCovered(spans, keyStart, keyStart + rawKey.length)) continue;
      if (!isSensitiveKeyName(rawKey)) continue;

      const rest = line.slice(valStartInLine);
      if (!rest) continue;

      let valLen = 0;
      let valText = '';
      if (rest[0] === '"' || rest[0] === "'") {
        const quote = rest[0];
        let idx = 1;
        while (idx < rest.length) {
          if (rest[idx] === '\\' && idx + 1 < rest.length) {
            idx += 2;
            continue;
          }
          if (rest[idx] === quote) break;
          idx++;
        }
        if (idx > 1 && idx < rest.length && rest[idx] === quote) {
          valText = rest.slice(1, idx);
          if (!isPlaceholderValue(valText)) {
            const start = absValStart + 1;
            const end = start + valText.length;
            if (!isRangeCovered(spans, start, end)) {
              spans.push({ start, end, reason: 'kv-secret' });
              lineSpans.push({ start, end, reason: 'kv-secret' });
            }
          }
        }
        continue;
      }

      // Unquoted value: stop at delimiter, inline comment, or next `key[:：=]` pair.
      let stop = rest.length;
      const delimRe = /[,，、;；。)}\]」』]|[ \t]+#|[ \t]+[^\s:：=]+[:：=]/;
      const dm = delimRe.exec(rest);
      if (dm) {
        stop = dm.index;
      }
      const rawVal = rest.slice(0, stop);
      valText = rawVal.replace(/[ \t]+$/, '');
      valLen = valText.length;
      if (valLen === 0 || valText.startsWith('//') || isPlaceholderValue(valText)) continue;

      const start = absValStart;
      const end = absValStart + valLen;
      // Avoid duplicate match overlapping an existing span (e.g., credential URL password or 6a)
      if (!isRangeCovered(spans, start, end)) {
        spans.push({ start, end, reason: 'kv-secret' });
        lineSpans.push({ start, end, reason: 'kv-secret' });
      }
    }

    // 6c: Chinese without colon, e.g. `WiFi密码是 MyWifi8888`, `口令为 8899`, `密码 123456`
    const cnNoColonRe = /(^|[\s,，;；])((?:[\u4e00-\u9fa5A-Za-z0-9_-]{0,16})(?:密码|口令|密钥|秘钥|私钥))(?:[ \t]*(?:是|为)[ \t]*|[ \t]+)([^\s,，;；。！？"'`()（）]{3,})/g;
    while ((m = cnNoColonRe.exec(line)) !== null) {
      const val = m[3];
      if (!/[A-Za-z0-9!@#$%^&*_+=~.?/-]/.test(val)) continue;
      if (isPlaceholderValue(val)) continue;
      if (/^[:：=]/.test(val)) continue;
      if (!isSensitiveKeyName(m[2])) continue;
      const valStartInMatch = m[0].length - val.length;
      const start = offset + m.index + valStartInMatch;
      const end = start + val.length;
      if (!isRangeCovered(spans, start, end)) {
        spans.push({ start, end, reason: 'kv-secret' });
        lineSpans.push({ start, end, reason: 'kv-secret' });
      }
    }

    // 6d: Japanese without colon, e.g. `WiFiパスワードは MyWifi8888`, `暗証番号は 8899`, `パスワード 123456`
    const jaNoColonRe = /(^|[\s\u3000,，、;；])((?:[\u3040-\u30ff\u4e00-\u9fffA-Za-z0-9_-]{0,16})(?:アクセストークン|リフレッシュトークン|シークレットキー|パスワード|パスコード|パスフレーズ|暗証番号|シークレット|トークン|アクセスキー|認証コード|秘密鍵|暗号鍵|合言葉|APIキー|apiキー|PINコード|pinコード|PIN番号|pin番号))(?:[ \t]*は[ \t]*|[ \t]+)([^\s\u3000,，、;；。！？"'`()（）「」]{3,})/g;
    while ((m = jaNoColonRe.exec(line)) !== null) {
      const val = m[3];
      if (!/[A-Za-z0-9!@#$%^&*_+=~.?/-]/.test(val)) continue;
      if (isPlaceholderValue(val)) continue;
      if (/^[:：=]/.test(val)) continue;
      if (!isSensitiveKeyName(m[2])) continue;
      const valStartInMatch = m[0].length - val.length;
      const start = offset + m.index + valStartInMatch;
      const end = start + val.length;
      if (!isRangeCovered(spans, start, end)) {
        spans.push({ start, end, reason: 'kv-secret' });
        lineSpans.push({ start, end, reason: 'kv-secret' });
      }
    }
    return lineSpans;
  }

  function mergeSpans(spans) {
    if (spans.length <= 1) return spans.slice();
    const sorted = spans.slice().sort((a, b) => (a.start - b.start) || (a.end - b.end));
    const merged = [{ start: sorted[0].start, end: sorted[0].end, reason: sorted[0].reason }];
    for (let i = 1; i < sorted.length; i++) {
      const cur = merged[merged.length - 1];
      const next = sorted[i];
      if (next.start <= cur.end) {
        if (next.end > cur.end) cur.end = next.end;
      } else {
        merged.push({ start: next.start, end: next.end, reason: next.reason });
      }
    }
    return merged;
  }

  function maskSensitiveText(text, forceSensitive) {
    if (typeof text !== 'string' || text.length === 0) {
      return { sensitive: false, fullMask: false, maskedText: '', reasons: [] };
    }
    if (forceSensitive === true) {
      return { sensitive: true, fullMask: true, maskedText: MASK_TOKEN, reasons: ['manual'] };
    }

    const spans = [];
    collectPEMSpans(text, spans);
    collectCredentialURLSpans(text, spans);
    collectBearerSpans(text, spans);
    collectJWTSpans(text, spans);
    collectAPIKeySpans(text, spans);
    collectRandomTokenSpans(text, spans);

    // Line-by-line scan preserving exact offsets (handles \r\n and \n).
    let pos = 0;
    while (pos < text.length) {
      const nl = text.indexOf('\n', pos);
      const lineEnd = nl === -1 ? text.length : nl;
      const contentEnd = (lineEnd > pos && text[lineEnd - 1] === '\r') ? lineEnd - 1 : lineEnd;
      const line = text.slice(pos, contentEnd);
      if (line.length > 0) {
        collectLineKVSpans(line, pos, spans);
      }
      pos = nl === -1 ? text.length : nl + 1;
    }

    if (spans.length === 0) {
      return { sensitive: false, fullMask: false, maskedText: text, reasons: [] };
    }

    const reasonSet = new Set();
    for (let i = 0; i < spans.length; i++) {
      reasonSet.add(spans[i].reason);
    }
    const merged = mergeSpans(spans);

    let out = '';
    let cursor = 0;
    for (let i = 0; i < merged.length; i++) {
      const s = merged[i];
      if (s.start > cursor) {
        out += text.slice(cursor, s.start);
      }
      out += MASK_TOKEN;
      cursor = s.end;
    }
    if (cursor < text.length) {
      out += text.slice(cursor);
    }

    return {
      sensitive: true,
      fullMask: out.trim() === MASK_TOKEN,
      maskedText: out,
      reasons: Array.from(reasonSet),
    };
  }

  return {
    MASK_TOKEN,
    isSensitiveKeyName,
    maskSensitiveText,
  };
});
