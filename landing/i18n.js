// Language detection, persistence, dictionary lookup and static DOM translation.
// UI chrome uses [data-ui] keys; page content uses zh-CN source strings as dictionary keys.
import { SITE } from './site.config.js';

export const LANG_KEY = 'landing-lang';
export const LANG_LABELS = {
  'zh-CN': '中文', en: 'English', ja: '日本語',
  'zh-TW': '繁體中文', ko: '한국어', fr: 'Français', de: 'Deutsch', es: 'Español'
};

const UI = {
  'zh-CN': {
    'search': '检索', 'back-to-top': '回到顶部', 'theme-toggle': '切换明暗主题',
    'lang-toggle': '切换语言', 'menu': '展开导航菜单', 'copy': '复制',
    'copied': '已复制', 'palette-select': '选择', 'palette-run': '执行',
    'palette-close': '关闭', 'palette-placeholder': '跳到章节、切换主题或语言…',
    'palette-empty': '没有匹配项', 'open-palette': '打开命令面板',
    'github': '前往 GitHub 仓库', 'footer-title': '主导航', 'section-rail': '章节快捷导航'
  },
  en: {
    'search': 'Search', 'back-to-top': 'Back to top', 'theme-toggle': 'Toggle light/dark theme',
    'lang-toggle': 'Switch language', 'menu': 'Open navigation menu', 'copy': 'Copy',
    'copied': 'Copied', 'palette-select': 'Select', 'palette-run': 'Run',
    'palette-close': 'Close', 'palette-placeholder': 'Jump to section, switch theme or language…',
    'palette-empty': 'No matches', 'open-palette': 'Open command palette',
    'github': 'Open GitHub repository', 'footer-title': 'Main navigation', 'section-rail': 'Section shortcuts'
  },
  ja: {
    'search': '検索', 'back-to-top': 'トップへ戻る', 'theme-toggle': '明暗テーマを切り替え',
    'lang-toggle': '言語を切り替え', 'menu': 'メニューを開く', 'copy': 'コピー',
    'copied': 'コピー済み', 'palette-select': '選択', 'palette-run': '実行',
    'palette-close': '閉じる', 'palette-placeholder': 'セクションへ移動、テーマや言語を切替…',
    'palette-empty': '一致する項目がありません', 'open-palette': 'コマンドパレットを開く',
    'github': 'GitHub リポジトリを開く', 'footer-title': 'メインナビゲーション', 'section-rail': 'セクション移動'
  }
};
for (const lang of ['zh-TW', 'ko', 'fr', 'de', 'es']) UI[lang] = UI.en;

const LANGS = SITE.languages || ['zh-CN', 'en', 'ja'];
const DEFAULT_LANG = SITE.defaultLanguage || 'zh-CN';
const CONTENT = { 'zh-CN': {} };
for (const lang of LANGS) {
  if (lang !== 'zh-CN') CONTENT[lang] = SITE.i18n?.[lang] || {};
}
const normalizeKey = (s) => String(s).replace(/\s+/g, ' ').trim();
const NORM_CONTENT = {};
for (const [lang, dict] of Object.entries(CONTENT)) {
  const norm = {};
  for (const [k, v] of Object.entries(dict)) norm[normalizeKey(k)] = v;
  NORM_CONTENT[lang] = norm;
}
const listeners = new Set();
let current = detectLang();

export function normalizeLang(raw) {
  if (typeof raw !== 'string') return null;
  const v = raw.trim().toLowerCase();
  if (!v) return null;
  return LANGS.find((l) => l.toLowerCase() === v || l.toLowerCase().startsWith(v + '-'))
    || LANGS.find((l) => v.startsWith(l.toLowerCase().split('-')[0])) || null;
}
function langFromUrl() {
  try {
    const u = new URL(window.location.href);
    return normalizeLang(u.searchParams.get('lang') || u.searchParams.get('hl'));
  } catch { return null; }
}
function langFromStorage() {
  try { return normalizeLang(localStorage.getItem(LANG_KEY)); } catch { return null; }
}
function langFromBrowser() {
  const list = Array.isArray(navigator.languages) && navigator.languages.length ? navigator.languages : [navigator.language];
  for (const c of list) { const hit = normalizeLang(c); if (hit) return hit; }
  return null;
}
export function detectLang() {
  return langFromUrl() || langFromStorage() || langFromBrowser() || (LANGS.includes(DEFAULT_LANG) ? DEFAULT_LANG : LANGS[0]);
}
export function hasExplicitLang() { return Boolean(langFromUrl() || langFromStorage()); }
export function getLang() { return current; }
export function getLangs() { return LANGS; }

export function t(src, vars) {
  if (typeof src !== 'string') return src;
  const key = normalizeKey(src);
  // Reverse lookup: Chinese UI chrome strings (e.g. aria-label="切换语言") map to UI keys.
  const uiKey = Object.keys(UI['zh-CN'] || {}).find((k) => UI['zh-CN'][k] === key);
  const uiHit = UI[current]?.[key] ?? (uiKey ? UI[current]?.[uiKey] : undefined) ?? UI['zh-CN']?.[key];
  const mapped = uiHit ?? CONTENT[current]?.[key] ?? NORM_CONTENT[current]?.[key] ?? src;
  if (!vars) return mapped;
  return mapped.replace(/\{(\w+)\}/g, (m, k) => (Object.prototype.hasOwnProperty.call(vars, k) ? String(vars[k]) : m));
}

function syncUrl(lang) {
  try {
    const u = new URL(window.location.href);
    u.searchParams.set('lang', lang);
    window.history.replaceState(null, '', u.pathname + u.search + u.hash);
  } catch {}
}
export function setLang(lang, { persist = true, updateUrl = false } = {}) {
  const next = normalizeLang(lang) || LANGS[0];
  const changed = next !== current;
  current = next;
  if (persist) { try { localStorage.setItem(LANG_KEY, next); } catch {} }
  if (updateUrl) syncUrl(next);
  document.documentElement.lang = next;
  if (changed) listeners.forEach((fn) => { try { fn(next); } catch (e) { console.error(e); } });
  return next;
}
export function onLangChange(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

const origText = new Map();
const origAttr = new Map();
const htmlTemplates = new Map();
const ATTRS = ['aria-label', 'title', 'placeholder', 'alt'];

function captureHtmlTemplate(node) {
  const parts = [];
  let template = '';
  for (const child of Array.from(node.childNodes)) {
    const tag = child.nodeType === Node.ELEMENT_NODE ? child.tagName.toUpperCase() : '';
    if (tag === 'BR') template += '<br />';
    else if (['CODE', 'SPAN', 'A', 'STRONG', 'EM'].includes(tag)) { template += `{${parts.length}}`; parts.push(child.cloneNode(true)); }
    else if (child.nodeType === Node.TEXT_NODE) template += child.nodeValue;
    else template += child.outerHTML || '';
  }
  htmlTemplates.set(node, { template: normalizeKey(template), parts });
}
function applyHtmlTemplate(node) {
  const entry = htmlTemplates.get(node);
  if (!entry) return;
  const translated = t(entry.template);
  const frag = document.createDocumentFragment();
  const tokenRe = /\{(\d+)\}|<br\s*\/?>/gi;
  let last = 0, m;
  while ((m = tokenRe.exec(translated)) !== null) {
    if (m.index > last) frag.append(document.createTextNode(translated.slice(last, m.index)));
    if (m[1] !== undefined) { const part = entry.parts[Number(m[1])]; if (part) frag.append(part.cloneNode(true)); }
    else frag.append(document.createElement('br'));
    last = tokenRe.lastIndex;
  }
  if (last < translated.length) frag.append(document.createTextNode(translated.slice(last)));
  node.replaceChildren(frag);
}
function translateTextNode(node) {
  const orig = origText.has(node) ? origText.get(node) : node.nodeValue;
  origText.set(node, orig);
  const trimmed = orig.trim();
  if (!trimmed) return;
  const lead = orig.slice(0, orig.indexOf(trimmed));
  const tail = orig.slice(orig.indexOf(trimmed) + trimmed.length);
  node.nodeValue = lead + t(trimmed) + tail;
}
function translateAttributes(el) {
  let store = origAttr.get(el);
  if (!store) { store = new Map(); origAttr.set(el, store); }
  for (const attr of ATTRS) {
    if (!el.hasAttribute(attr)) continue;
    const orig = store.has(attr) ? store.get(attr) : el.getAttribute(attr);
    store.set(attr, orig);
    const translated = t(orig.trim());
    if (translated !== orig.trim()) el.setAttribute(attr, orig.replace(orig.trim(), translated));
  }
}

export function applyStaticTranslations(root = document.body) {
  if (!htmlTemplates.size) root.querySelectorAll('[data-i18n-html]').forEach(captureHtmlTemplate);
  htmlTemplates.forEach((_, node) => { if (root.contains(node) || root === node) applyHtmlTemplate(node); });
  root.querySelectorAll('[data-ui]').forEach((el) => {
    const key = el.getAttribute('data-ui');
    if (key && !el.closest('[data-i18n-skip]')) el.textContent = t(key);
  });
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
    acceptNode(node) {
      if (!node.nodeValue || !node.nodeValue.trim()) return NodeFilter.FILTER_REJECT;
      const p = node.parentElement;
      if (!p || p.closest('script, style, textarea, svg, [data-i18n-html], [data-ui], [data-i18n-skip]')) return NodeFilter.FILTER_REJECT;
      return NodeFilter.FILTER_ACCEPT;
    }
  });
  const nodes = [];
  while (walker.nextNode()) nodes.push(walker.currentNode);
  nodes.forEach(translateTextNode);
  const all = [root, ...root.querySelectorAll('*')];
  for (const el of all) {
    if (el.closest?.('[data-i18n-skip]')) continue;
    translateAttributes(el);
  }
  if (root === document.body) {
    document.title = t(SITE.tagline || SITE.name || 'Landing');
    const desc = document.querySelector('meta[name="description"]');
    if (desc) {
      const orig = origAttr.has(desc) ? origAttr.get(desc).get('content') : desc.getAttribute('content');
      if (!origAttr.has(desc)) origAttr.set(desc, new Map([['content', orig]]));
      desc.setAttribute('content', t(orig || SITE.description || ''));
    }
  }
}

export function syncLangButtons() {
  const badge = document.getElementById('lang-current');
  if (badge) badge.textContent = current.split('-')[0].toUpperCase();
  const toggle = document.getElementById('lang-toggle');
  if (toggle) {
    const name = { 'zh-CN': '简体中文', en: 'English', ja: '日本語' }[current] || current;
    const label = `${t('lang-toggle')} · ${name}`;
    toggle.setAttribute('aria-label', label);
    toggle.setAttribute('title', label);
  }
  document.querySelectorAll('[data-lang-btn]').forEach((btn) => {
    const active = btn.dataset.langBtn === current;
    btn.classList.toggle('is-active', active);
    btn.setAttribute('aria-pressed', String(active));
    if (btn.getAttribute('role') === 'menuitemradio') btn.setAttribute('aria-checked', String(active));
  });
}
