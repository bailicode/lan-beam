// landing-page-builder — generic interactive runtime driven by site.config.js
import { SITE } from './site.config.js';
import { iconEl, hydrateStaticIcons } from './ui-icons.js';
import {
  LANG_LABELS, applyStaticTranslations, detectLang, getLang, getLangs,
  hasExplicitLang, onLangChange, setLang, syncLangButtons, t
} from './i18n.js';

const F = SITE.features || {};
const reduced = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

function el(tag, attrs = {}, children = []) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v === undefined || v === null || v === false) continue;
    if (k === 'class') node.className = v;
    else if (k === 'text') node.textContent = v;
    else if (k === 'style') node.setAttribute('style', v);
    else if (k.startsWith('on') && typeof v === 'function') node.addEventListener(k.slice(2).toLowerCase(), v);
    else if (v === true) node.setAttribute(k, '');
    else node.setAttribute(k, String(v));
  }
  for (const child of Array.isArray(children) ? children : [children]) {
    if (child === null || child === undefined || child === false) continue;
    node.append(typeof child === 'string' ? document.createTextNode(child) : child);
  }
  return node;
}
function isImeComposing(e) { return Boolean(e && (e.isComposing || e.keyCode === 229)); }
function isPlainEnter(e) {
  return Boolean(e && e.key === 'Enter' && !e.shiftKey && !e.ctrlKey && !e.metaKey && !e.altKey && !isImeComposing(e));
}
async function copyText(text) {
  if (navigator.clipboard?.writeText) { await navigator.clipboard.writeText(text); return; }
  const ta = el('textarea', { style: 'position:fixed;opacity:0' });
  ta.value = text;
  document.body.append(ta);
  ta.select();
  document.execCommand('copy');
  ta.remove();
}
const copyTimers = new WeakMap();
async function triggerCopyButton(btn, text) {
  try { await copyText(text); } catch { return; }
  const prev = copyTimers.get(btn);
  if (prev) clearTimeout(prev);
  const label = btn.dataset.copyLabel || '';
  btn.classList.add('is-copied');
  btn.replaceChildren(iconEl('check'), ...(label ? [t('copied')] : []));
  copyTimers.set(btn, setTimeout(() => {
    btn.classList.remove('is-copied');
    btn.replaceChildren(iconEl('copy'), ...(label ? [t(label)] : []));
    copyTimers.delete(btn);
  }, 1400));
}
function attachSlidingIndicator(container) {
  const indicator = container?.querySelector('.sliding-indicator');
  if (!indicator || !container) return { update() {} };
  const measure = () => {
    const active = container.querySelector('[aria-selected="true"]');
    if (!active) return;
    indicator.style.transform = `translateX(${active.offsetLeft}px)`;
    indicator.style.width = `${active.offsetWidth}px`;
  };
  if (typeof ResizeObserver !== 'undefined') new ResizeObserver(measure).observe(container);
  window.addEventListener('resize', measure, { passive: true });
  requestAnimationFrame(() => { measure(); indicator.classList.add('is-ready'); });
  return { update: measure };
}

// ---------- 45° diagonal theme wipe ----------
const THEME_KEY = 'landing-theme';
const WIPE_MS = 620;
const WIPE_VARS = ['--wipe-ms', '--wipe-x', '--wipe-y', '--wipe-ax', '--wipe-ay', '--wipe-bx', '--wipe-by'];
let wipeGen = 0;
function syncThemeIcons() {
  const dark = document.documentElement.classList.contains('dark');
  document.getElementById('theme-icon-moon')?.classList.toggle('is-hidden', dark);
  document.getElementById('theme-icon-sun')?.classList.toggle('is-hidden', !dark);
}
function applyThemeSync(nextDark) {
  const root = document.documentElement;
  root.classList.toggle('dark', nextDark);
  root.style.colorScheme = nextDark ? 'dark' : 'light';
  root.style.backgroundColor = nextDark ? '#0d1114' : '#f7f8f6';
  try { localStorage.setItem(THEME_KEY, nextDark ? 'dark' : 'light'); } catch {}
  syncThemeIcons();
}
function centerOf(node) {
  const r = node.getBoundingClientRect();
  return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
}
function wipeTheme(nextDark, origin, { animate = true } = {}) {
  const root = document.documentElement;
  if (nextDark === root.classList.contains('dark')) return;
  if (!animate || reduced() || typeof document.startViewTransition !== 'function') {
    applyThemeSync(nextDark);
    return;
  }
  let pt = { x: window.innerWidth, y: 0 };
  if (origin instanceof MouseEvent && origin.currentTarget instanceof Element) pt = centerOf(origin.currentTarget);
  else if (origin instanceof Element) pt = centerOf(origin);
  const w = window.innerWidth, h = window.innerHeight;
  const x = pt.x < w / 2 ? 0 : w;
  const y = pt.y < h / 2 ? 0 : h;
  const leg = (w + h) * 1.02;
  root.style.setProperty('--wipe-ms', `${WIPE_MS}ms`);
  root.style.setProperty('--wipe-x', `${x}px`);
  root.style.setProperty('--wipe-y', `${y}px`);
  root.style.setProperty('--wipe-ax', `${x === 0 ? leg : -leg}px`);
  root.style.setProperty('--wipe-ay', '0px');
  root.style.setProperty('--wipe-bx', '0px');
  root.style.setProperty('--wipe-by', `${y === 0 ? leg : -leg}px`);
  const clear = () => WIPE_VARS.forEach((v) => root.style.removeProperty(v));
  const mine = ++wipeGen;
  try {
    const vt = document.startViewTransition(() => applyThemeSync(nextDark));
    vt.finished.catch(() => {}).finally(() => { if (mine === wipeGen) clear(); });
  } catch { clear(); applyThemeSync(nextDark); }
}
function toggleTheme(origin, animate = true) {
  wipeTheme(!document.documentElement.classList.contains('dark'), origin, { animate });
}

// ---------- Brand, navigation, drawer, rail ----------
function brandSvg() {
  const ns = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(ns, 'svg');
  svg.setAttribute('viewBox', '0 0 160 160');
  svg.innerHTML = '<path d="M 30 92 A 4 4 0 0 1 26 88 L 26 60 A 34 34 0 0 1 60 26 L 130 26 A 4 4 0 0 1 134 30 L 134 46 A 4 4 0 0 1 130 50 L 60 50 A 10 10 0 0 0 50 60 L 50 88 A 4 4 0 0 1 46 92 Z" fill="currentColor"/><path d="M 130 68 A 4 4 0 0 1 134 72 L 134 100 A 34 34 0 0 1 100 134 L 30 134 A 4 4 0 0 1 26 130 L 26 114 A 4 4 0 0 1 30 110 L 100 110 A 10 10 0 0 0 110 100 L 110 72 A 4 4 0 0 1 114 68 Z" fill="currentColor"/><circle cx="80" cy="80" r="14" fill="currentColor" fill-opacity=".45"/>';
  return svg;
}
function renderBrand() {
  const mark = document.getElementById('brand-mark');
  if (mark) {
    mark.replaceChildren();
    if (SITE.assets?.logo) mark.append(el('img', { src: SITE.assets.logo, alt: '', width: '28', height: '28' }));
    else mark.append(brandSvg());
  }
  const name = document.getElementById('brand-name');
  if (name) name.textContent = t(SITE.name || 'landing');
  if (SITE.assets?.favicon) {
    const fav = document.getElementById('site-favicon');
    if (fav) fav.setAttribute('href', SITE.assets.favicon);
  }
  const gh = document.getElementById('header-github');
  if (gh) {
    if (SITE.socials?.github) { gh.href = SITE.socials.github; gh.hidden = false; }
    else gh.hidden = true;
  }
  const x = document.getElementById('header-x');
  if (x) {
    if (SITE.socials?.x) { x.href = SITE.socials.x; x.hidden = false; }
    else x.hidden = true;
  }
  const themeBtn = document.getElementById('theme-toggle');
  if (themeBtn) themeBtn.hidden = F.themeToggle === false;
  const langMenu = document.getElementById('lang-menu');
  if (langMenu) langMenu.hidden = F.langSwitch === false;
  const paletteBtn = document.getElementById('open-palette');
  if (paletteBtn) paletteBtn.hidden = F.palette === false;
  const rail = document.getElementById('section-rail');
  if (rail) rail.hidden = F.sectionRail === false;
}
function renderNav() {
  const nav = document.getElementById('site-nav');
  const drawer = document.getElementById('mobile-drawer');
  const rail = document.getElementById('section-rail');
  const sections = SITE.sections || [];

  if (nav) nav.replaceChildren(...sections.map((s) => el('a', { href: `#${s.id}`, text: t(s.navLabel || s.title) })));
  if (rail) rail.replaceChildren(...sections.map((s) => el('a', {
    href: `#${s.id}`, 'data-section': s.id,
    'aria-label': t(s.navLabel || s.title)
  }, [el('span', { class: 'rail-label', text: t(s.navLabel || s.title) }), el('span', { class: 'rail-dot', 'aria-hidden': 'true' })])));

  if (drawer) {
    const links = sections.map((s) => el('a', { href: `#${s.id}`, text: t(s.navLabel || s.title) }));
    if (SITE.socials?.github) links.push(el('a', { href: SITE.socials.github, target: '_blank', rel: 'noreferrer', text: 'GitHub' }));
    if (SITE.socials?.x) links.push(el('a', { href: SITE.socials.x, target: '_blank', rel: 'noreferrer', text: 'X' }));
    const langRow = el('div', { class: 'drawer-lang-row', role: 'group', 'aria-label': t('lang-toggle') }, [
      el('span', { class: 'drawer-lang-icon' }, [iconEl('languages')]),
      ...getLangs().map((lang) => el('button', {
        type: 'button', class: 'lang-btn', 'data-lang-btn': lang, 'data-i18n-skip': '',
        'aria-pressed': String(getLang() === lang), text: LANG_LABELS[lang] || lang
      }))
    ]);
    drawer.replaceChildren(...links, langRow);
  }
}

// ---------- Main content ----------
function copyButton(text, label = '') {
  return el('button', { type: 'button', class: 'btn-sm', 'data-copy': text, 'data-copy-label': label, 'aria-label': t('copy') },
    [iconEl('copy'), label ? document.createTextNode(t(label)) : null]);
}
function heroAsset() {
  return SITE.assets?.heroByLang?.[getLang()] || SITE.assets?.hero;
}
function heroFigure() {
  const src = heroAsset();
  if (src) return el('figure', { class: 'hero-figure' }, [el('img', { src, alt: t(SITE.name || 'Hero'), width: '1080', height: '768', fetchpriority: 'high' })]);
  const mark = brandSvg();
  mark.setAttribute('class', 'fallback-mark');
  return el('figure', { class: 'hero-figure' }, [el('div', { class: 'hero-visual-fallback', 'aria-hidden': 'true' }, [mark])]);
}
function renderHero() {
  const h = SITE.hero || {};
  const highlights = (h.highlights || []).map((item) => el('li', {}, [
    el('span', { class: 'hero-highlight-key', text: t(item.key) }),
    document.createTextNode(' ' + t(item.label || ''))
  ]));
  const actions = [];
  if (h.primaryHref) actions.push(el('a', { class: 'ts-button', href: h.primaryHref, target: '_blank', rel: 'noreferrer', text: t(h.primaryCta || 'Download') }));
  else if (h.primaryCommand) actions.push(copyButton(h.primaryCommand, h.primaryCta || 'copy'));
  else if (h.primaryCta) actions.push(el('button', { type: 'button', class: 'ts-button', 'data-copy': '', text: t(h.primaryCta) }));
  if (h.secondaryHref) actions.push(el('a', { class: 'btn-ghost', href: h.secondaryHref, text: t(h.secondaryCta || 'Quickstart') }));
  const copy = el('div', { class: 'hero-copy' }, [
    el('h1', { id: 'hero-title', class: 'opening-title', text: t(h.promise || SITE.tagline || SITE.name) }),
    h.subtitle ? el('p', { class: 'hero-subtitle', text: t(h.subtitle) }) : null,
    h.lead ? el('p', { class: 'hero-lead', text: t(h.lead) }) : null,
    highlights.length ? el('ul', { class: 'hero-highlights', 'aria-label': t(SITE.name || 'Highlights') }, highlights) : null,
    el('div', { class: 'opening-actions' }, actions)
  ]);
  const section = el('section', { id: 'opening', class: `opening${heroAsset() ? '' : ' opening--no-figure'}`, 'aria-labelledby': 'hero-title' }, [copy, heroFigure()]);
  return section;
}
function renderQuickstart(sec) {
  const steps = (sec.items || []).map((item) => el('div', { class: 'qs-step' }, [
    el('div', { class: 'qs-step-head' }, [
      el('span', { class: 'qs-step-title', text: t(item.label) }),
      item.note ? el('span', { class: 'qs-step-note', text: t(item.note) }) : null
    ]),
    item.command ? el('div', { class: 'code-block' }, [el('code', { text: t(item.command) }), copyButton(t(item.command))]) : null
  ]));
  steps.forEach((s, i) => { if (i > 0) s.classList.add('qs-step--divided'); });
  return el('div', { class: 'quickstart-card', 'aria-label': t(sec.navLabel || sec.title) }, [
    el('div', { class: 'qs-bar' }, [el('span', { class: 'qs-bar-title', text: t(sec.navLabel || sec.title) }), el('span', { class: 'qs-bar-note', text: t(sec.lead || '') })]),
    el('div', { class: 'qs-body' }, steps)
  ]);
}
function renderCards(sec) {
  const items = sec.items || [];
  const tabs = (sec.tabs?.length ? sec.tabs : ['全部', ...new Set(items.map((i) => i.tab || '默认'))]).map((label, i) => ({
    label, id: i === 0 ? '__all__' : label
  }));
  const tabsEl = el('div', { class: 'sliding-tabs', role: 'tablist', 'aria-label': t(sec.navLabel || sec.title) }, [
    el('span', { class: 'sliding-indicator', 'aria-hidden': 'true' }),
    ...tabs.map((tab, i) => el('button', {
      type: 'button', role: 'tab', class: 'sliding-tab', 'data-tab': tab.id,
      'aria-selected': String(i === 0), text: t(tab.label)
    }))
  ]);
  const grid = el('div', { class: 'cards-grid' });
  let indicator;
  const draw = (active) => {
    const visible = items.filter((it) => active === '__all__' || (it.tab || '默认') === active);
    grid.replaceChildren(...visible.map((it) => el('article', { class: 'feature-card reveal' }, [
      it.badge ? el('span', { class: 'feature-card-badge', text: t(it.badge) }) : null,
      el('h3', { text: t(it.title) }),
      it.summary ? el('p', { text: t(it.summary) }) : null,
      it.detail ? el('div', { class: 'feature-card-detail', text: t(it.detail) }) : null
    ])));
    observeReveals(grid);
  };
  tabsEl.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-tab]');
    if (!btn) return;
    tabsEl.querySelectorAll('[role="tab"]').forEach((b) => b.setAttribute('aria-selected', String(b === btn)));
    indicator?.update();
    draw(btn.dataset.tab);
  });
  indicator = attachSlidingIndicator(tabsEl);
  draw('__all__');
  return el('div', {}, [tabsEl, grid]);
}
function renderSteps(sec) {
  return el('div', { class: 'steps-list' }, (sec.items || []).map((it, i) => el('div', { class: 'step-row reveal' }, [
    el('span', { class: 'step-index', text: String(i + 1).padStart(2, '0') }),
    el('div', { class: 'step-body' }, [el('h3', { text: t(it.title) }), it.summary ? el('p', { text: t(it.summary) }) : null])
  ])));
}
function renderSpecs(sec) {
  const cmds = el('div', { class: 'spec-cmds' }, (sec.items || []).map((it) => el('div', { class: 'spec-cmd-row' }, [
    el('div', { class: 'spec-cmd-info' }, [el('code', { text: t(it.command) }), it.description ? el('span', { text: t(it.description) }) : null]),
    copyButton(t(it.command))
  ])));
  const lines = [];
  if (SITE.description) lines.push(el('p', { text: t(SITE.description) }));
  if (SITE.repoUrl) lines.push(el('p', {}, [el('a', { href: SITE.repoUrl, target: '_blank', rel: 'noreferrer', text: SITE.slug || SITE.repoUrl })]));
  if (SITE.theme?.accent) lines.push(el('p', { text: `accent: ${SITE.theme.accent}` }));
  return el('div', { class: 'specs-grid' }, [cmds, el('aside', { class: 'specs-note' }, lines)]);
}
function renderMain() {
  const main = document.getElementById('main-content');
  if (!main) return;
  const nodes = [renderHero()];
  for (const sec of SITE.sections || []) {
    const head = el('div', { class: 'section-head reveal' }, [
      el('h2', { id: `${sec.id}-title`, class: 'section-title', text: t(sec.title) }),
      sec.lead ? el('p', { class: 'section-lead', text: t(sec.lead) }) : null
    ]);
    let body;
    if (sec.kind === 'quickstart') body = renderQuickstart(sec);
    else if (sec.kind === 'steps') body = renderSteps(sec);
    else if (sec.kind === 'specs') body = renderSpecs(sec);
    else body = renderCards(sec);
    nodes.push(el('section', { id: sec.id, class: `section${nodes.length % 2 ? ' section--alt' : ''}`, 'aria-labelledby': `${sec.id}-title` }, [
      el('div', { class: 'wrap' }, [head, body])
    ]));
  }
  main.replaceChildren(...nodes);
  observeReveals(main);
}
function renderFooter() {
  const note = document.getElementById('footer-note');
  if (note) note.textContent = t(SITE.tagline || SITE.name || '');
  const links = document.getElementById('footer-links');
  if (links) {
    const items = [];
    if (SITE.repoUrl) items.push(el('a', { href: SITE.repoUrl, target: '_blank', rel: 'noreferrer', 'aria-label': 'GitHub', title: 'GitHub' }, [iconEl('social-github', 'ico')]));
    if (SITE.siteUrl) items.push(el('a', { href: SITE.siteUrl, target: '_blank', rel: 'noreferrer', 'aria-label': 'Site', title: 'Site' }, [iconEl('globe', 'ico')]));
    if (SITE.socials?.x) items.push(el('a', { href: SITE.socials.x, target: '_blank', rel: 'noreferrer', 'aria-label': 'X', title: 'X' }, [iconEl('social-x', 'ico')]));
    links.replaceChildren(...items);
  }
  const paletteInput = document.getElementById('palette-input');
  if (paletteInput) paletteInput.placeholder = t('palette-placeholder');
  const btt = document.getElementById('back-to-top');
  if (btt) { btt.setAttribute('aria-label', t('back-to-top')); btt.title = t('back-to-top'); }
  if (btt) btt.hidden = F.backToTop === false;
  const progress = document.getElementById('scroll-progress');
  if (progress) progress.hidden = F.progress === false;
  const palette = document.getElementById('cmd-palette');
  if (palette) palette.hidden = F.palette === false;
  document.title = t(SITE.tagline || SITE.name || 'Landing');
  const desc = document.querySelector('meta[name="description"]');
  if (desc) desc.setAttribute('content', t(SITE.description || ''));
}

// ---------- Progressive reveal ----------
let revealObserver = null;
function observeReveals(root) {
  if (reduced() || typeof IntersectionObserver === 'undefined') {
    root.querySelectorAll('.reveal').forEach((n) => n.classList.add('is-in'));
    return;
  }
  if (!revealObserver) {
    revealObserver = new IntersectionObserver((entries) => {
      for (const e of entries) if (e.isIntersecting) { e.target.classList.add('is-in'); revealObserver.unobserve(e.target); }
    }, { rootMargin: '0px 0px -32px 0px', threshold: 0.06 });
  }
  root.querySelectorAll('.reveal:not(.is-in)').forEach((n) => revealObserver.observe(n));
}

// ---------- Mobile menu ----------
function initMobileMenu() {
  const btn = document.getElementById('menu-toggle');
  const drawer = document.getElementById('mobile-drawer');
  if (!btn || !drawer) return;
  const setOpen = (open) => { btn.setAttribute('aria-expanded', String(open)); drawer.hidden = !open; };
  btn.addEventListener('click', () => setOpen(btn.getAttribute('aria-expanded') !== 'true'));
  drawer.addEventListener('click', (e) => { if (e.target.closest('a')) setOpen(false); });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && !drawer.hidden) { setOpen(false); btn.focus(); } });
}

// ---------- Navigation UX: progress bar, scrollspy, back-to-top ring ----------
function initNavigationUX() {
  const header = document.querySelector('.site-header');
  const progressBar = document.getElementById('scroll-progress');
  const backBtn = document.getElementById('back-to-top');
  const ringProgress = document.getElementById('back-to-top-progress');
  const navLinks = () => Array.from(document.querySelectorAll('.site-nav a[href^="#"]'));
  const railLinks = () => Array.from(document.querySelectorAll('#section-rail a[data-section]'));
  const sections = () => railLinks().map((a) => document.getElementById(a.dataset.section)).filter(Boolean);
  const RING_CIRC = 2 * Math.PI * 20;
  if (ringProgress) {
    ringProgress.style.strokeDasharray = String(RING_CIRC);
    ringProgress.style.strokeDashoffset = String(RING_CIRC);
  }
  let currentSectionId = '';
  let sectionTops = [], docHeight = 0, ticking = false;
  const measureLayout = () => {
    docHeight = document.documentElement.scrollHeight;
    sectionTops = sections().map((s) => s.offsetTop);
  };
  const syncScrollUI = () => {
    ticking = false;
    const y = window.scrollY || document.documentElement.scrollTop || 0;
    const maxScroll = Math.max(1, docHeight - window.innerHeight);
    const ratio = Math.min(1, Math.max(0, y / maxScroll));
    const visible = y > 360;
    const secs = sections();
    let activeId = secs[0]?.id || '';
    if (y + window.innerHeight >= docHeight - 40) activeId = secs[secs.length - 1]?.id || activeId;
    else if (y >= 160) {
      const probe = y + Math.min(220, window.innerHeight * 0.3);
      for (let i = 0; i < secs.length; i++) if (sectionTops[i] <= probe) activeId = secs[i].id;
    }
    if (activeId !== currentSectionId) {
      currentSectionId = activeId;
      navLinks().forEach((a) => {
        if (a.getAttribute('href') === `#${activeId}`) a.setAttribute('aria-current', 'true');
        else a.removeAttribute('aria-current');
      });
      railLinks().forEach((a) => {
        if (a.dataset.section === activeId) a.setAttribute('aria-current', 'true');
        else a.removeAttribute('aria-current');
      });
    }
    header?.classList.toggle('is-scrolled', y > 14);
    if (progressBar) progressBar.style.transform = `scaleX(${ratio.toFixed(4)})`;
    if (backBtn) {
      backBtn.classList.toggle('is-visible', visible);
      backBtn.setAttribute('aria-hidden', String(!visible));
      backBtn.tabIndex = visible ? 0 : -1;
    }
    if (ringProgress) ringProgress.style.strokeDashoffset = String((RING_CIRC * (1 - ratio)).toFixed(2));
  };
  window.addEventListener('scroll', () => { if (!ticking) { ticking = true; requestAnimationFrame(syncScrollUI); } }, { passive: true });
  const onResize = () => { measureLayout(); syncScrollUI(); };
  window.addEventListener('resize', onResize, { passive: true });
  if (typeof ResizeObserver !== 'undefined') new ResizeObserver(measureLayout).observe(document.body);
  backBtn?.addEventListener('click', () => window.scrollTo({ top: 0, behavior: reduced() ? 'auto' : 'smooth' }));
  return { refresh: onResize, sync: syncScrollUI };
}

// ---------- Language switcher ----------
function applyLanguage(lang, manual = true) {
  setLang(lang, { persist: manual, updateUrl: manual });
  syncLangButtons();
}
function initLanguageSwitcher() {
  const toggle = document.getElementById('lang-toggle');
  toggle?.addEventListener('click', () => {
    const langs = getLangs();
    const idx = langs.indexOf(getLang());
    applyLanguage(langs[(idx + 1) % langs.length], true);
  });
  document.addEventListener('click', (e) => {
    const btn = e.target.closest('[data-lang-btn]');
    if (btn) applyLanguage(btn.dataset.langBtn, true);
  });
  window.addEventListener('popstate', () => { const l = new URL(window.location.href).searchParams.get('lang'); if (l) applyLanguage(l, false); });
  window.addEventListener('languagechange', () => { if (!hasExplicitLang()) setLang(detectLang(), { persist: false, updateUrl: false }); });
  onLangChange(renderAll);
}

// ---------- Command palette (Ctrl/Cmd+K, IME-safe) ----------
function initCommandPalette() {
  const dialog = document.getElementById('cmd-palette');
  const input = document.getElementById('palette-input');
  const listEl = document.getElementById('palette-list');
  if (!dialog || !input || !listEl) return;
  const buildActions = () => [
    ...(SITE.sections || []).map((s) => ({ title: `#${s.id}`, sub: t(s.navLabel || s.title), run: () => document.getElementById(s.id)?.scrollIntoView({ behavior: 'instant' }) })),
    { title: 'theme', sub: t('theme-toggle'), run: () => toggleTheme(document.getElementById('theme-toggle'), true) },
    ...getLangs().map((l) => ({ title: `lang:${l}`, sub: LANG_LABELS[l] || l, run: () => applyLanguage(l, true) })),
    ...(SITE.repoUrl ? [{ title: 'github', sub: SITE.slug || SITE.repoUrl, run: () => window.open(SITE.repoUrl, '_blank', 'noopener,noreferrer') }] : [])
  ];
  let actions = buildActions(), filtered = [...actions], idx = 0, lastTrigger = null;
  const runAction = (action) => {
    if (!action || !dialog.open) return;
    dialog.close();
    action.run();
  };
  const syncSelection = () => {
    const nodes = listEl.querySelectorAll('.palette-item');
    nodes.forEach((node, i) => {
      const selected = i === idx;
      node.classList.toggle('is-selected', selected);
      node.setAttribute('aria-selected', String(selected));
    });
    nodes[idx]?.scrollIntoView({ block: 'nearest' });
  };
  const render = () => {
    const q = input.value.trim().toLowerCase();
    filtered = actions.filter((a) => !q || `${a.title} ${a.sub}`.toLowerCase().includes(q));
    if (idx >= filtered.length) idx = 0;
    if (!filtered.length) { listEl.replaceChildren(el('div', { class: 'empty-state', text: t('palette-empty') })); return; }
    listEl.replaceChildren(...filtered.map((a, i) => el('button', {
      type: 'button', role: 'option', class: `palette-item${i === idx ? ' is-selected' : ''}`, 'aria-selected': String(i === idx),
      onmouseenter: () => { if (idx === i) return; idx = i; syncSelection(); },
      onclick: () => runAction(a)
    }, [el('strong', { text: a.title }), el('span', { text: a.sub })])));
    syncSelection();
  };
  const open = (trigger) => {
    lastTrigger = trigger || document.activeElement;
    input.value = ''; idx = 0; actions = buildActions(); render();
    if (!dialog.open) dialog.showModal();
    input.focus();
  };
  document.addEventListener('keydown', (e) => {
    if (isImeComposing(e)) return;
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); open(document.activeElement); return; }
    if (!dialog.open) return;
    if (e.key === 'ArrowDown' && filtered.length) { e.preventDefault(); idx = (idx + 1) % filtered.length; syncSelection(); }
    else if (e.key === 'ArrowUp' && filtered.length) { e.preventDefault(); idx = (idx - 1 + filtered.length) % filtered.length; syncSelection(); }
    else if (isPlainEnter(e) && filtered.length) { e.preventDefault(); runAction(filtered[idx]); }
    else if (e.key === 'Escape') { e.preventDefault(); dialog.close(); lastTrigger?.focus?.(); }
  });
  input.addEventListener('input', () => { idx = 0; render(); });
  dialog.addEventListener('click', (e) => { if (e.target === dialog) dialog.close(); });
}

// ---------- Boot ----------
function renderAll() {
  renderBrand();
  renderNav();
  renderMain();
  renderFooter();
  applyStaticTranslations(document.body);
  hydrateStaticIcons();
  syncLangButtons();
  syncThemeIcons();
  navUX?.refresh();
}
let navUX = null;
document.addEventListener('click', (e) => {
  const btn = e.target.closest('[data-copy]');
  if (btn) triggerCopyButton(btn, btn.dataset.copy);
});
syncThemeIcons();
document.getElementById('theme-toggle')?.addEventListener('click', (e) => toggleTheme(e, true));
initMobileMenu();
navUX = initNavigationUX();
initCommandPalette();
initLanguageSwitcher();
renderAll();
