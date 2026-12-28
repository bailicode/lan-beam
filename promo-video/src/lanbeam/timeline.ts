// Single source of truth for the LanBeam promotional film timeline.
// Anchored strictly to the verified 1x beat grid of `house-vibez.mp3` (analysis/beat_data.json & grid_drift.json):
//   BPM = 121.988, SOURCE_BEAT0 = 0.06304s, BEAT_INT = 0.491852s.
// `Main.tsx` and `workbench.ts` both import from this module so timing can never drift.

export const FPS = 30;
export const WIDTH = 1920;
export const HEIGHT = 1080;

// Audit-true music analysis constants (never mutate SOURCE_BEAT0 with encoder offset; see music-beat-sync §4/§5b)
export const SOURCE_BEAT0 = 0.06304;
export const BEAT_INT = 0.491852;

// Render pipeline audio offset (Remotion 4.0.484 + AAC 48kHz MP4; measured via cross-correlation in Stage 6)
// Standard 48kHz AAC priming = 2048 samples = 0.04267s (~1.28f @ 30fps); verified & refined post-render.
export const OUTPUT_AUDIO_OFFSET_SEC = 0.04267;
export const OUTPUT_AUDIO_OFFSET_F = OUTPUT_AUDIO_OFFSET_SEC * FPS;

export const beatT = (n: number) => SOURCE_BEAT0 + OUTPUT_AUDIO_OFFSET_SEC + n * BEAT_INT;
export const beatF = (n: number) => Math.round(beatT(n) * FPS);

const span = (bFrom: number, bTo: number) => {
  const from = bFrom === 0 ? 0 : beatF(bFrom);
  const to = beatF(bTo);
  return { beatFrom: bFrom, beatTo: bTo, from, to, duration: to - from };
};

export const LANBEAM_SHOTS = {
  open: span(0, 6),     // f0..90    (90f  = 3.00s) S1 brand-ink-open
  hero: span(6, 18),    // f90..268  (178f = 5.93s) S2 spotlight-hero-card
  card1: span(18, 22),  // f268..327 (59f  = 1.97s) S3 paper-title-card #1
  stream: span(22, 29), // f327..431 (104f = 3.47s) S4 row-embed (live stream + masked secret)
  deal: span(29, 39),   // f431..578 (147f = 4.90s) S5 deck-deal-flyin (shared directory pile -> grid)
  filter: span(39, 48), // f578..711 (133f = 4.43s) S6 type-and-filter + inline preview + WebRTC DTLS P2P
  card2: span(48, 52),  // f711..770 (59f  = 1.97s) S7 paper-title-card #2
  theme: span(52, 62),  // f770..918 (148f = 4.93s) S8 theme-sweep-toggle + mobile remote isolation
  cli: span(62, 76),    // f918..1124(206f = 6.87s) S9 terminal-3d (--cli / curl / 6.2 MiB single binary)
  outro: span(76, 86),  // f1124..1272(148f= 4.93s) S10 outro-group-photo-launch
} as const;

export const LANBEAM_TOTAL = LANBEAM_SHOTS.outro.to;

export const TITLE_CARDS = {
  card1: {
    eyebrow: 'LANBEAM · BIDIRECTIONAL STREAM & DIRECTORY',
    text: '文字、截图、密文与整目录\n局域网 *原速* 双向直达',
    subDigits: '0',
    sub: '字节上云 · 256 KB 流式缓冲 · 支持断点续传与打包 ZIP',
    dark: false,
  },
  card2: {
    eyebrow: 'HOST LOOPBACK ISOLATION · ZERO PRIVILEGE LEAK',
    text: '宿主机独享 *控制权*\n远端浏览器零越权',
    subDigits: '32',
    sub: '字节随机令牌 · PIN 口令 · TLS 1.3 · 独立暂停目录',
    dark: true,
  },
} as const;

// Screen-space narrative captions (Q11: 58px >= 56px floor; C1: every non-title/non-outro animation shot has crisp narration)
export const CAPTIONS = [
  {
    id: 'cap-hero',
    from: LANBEAM_SHOTS.hero.from + 14,
    duration: LANBEAM_SHOTS.hero.duration - 24,
    text: '双击即起高清二维码 · 手机浏览器免装秒连',
  },
  {
    id: 'cap-stream',
    from: LANBEAM_SHOTS.stream.from + 8,
    duration: LANBEAM_SHOTS.stream.duration - 16,
    text: '文字代码与 Ctrl+V 截图秒发 · 支持一键密文防窥',
  },
  {
    id: 'cap-deal',
    from: LANBEAM_SHOTS.deal.from + 10,
    duration: LANBEAM_SHOTS.deal.duration - 18,
    text: '大文件与多层目录流式收发 · 支持断点续传与打包 ZIP',
  },
  {
    id: 'cap-filter',
    from: LANBEAM_SHOTS.filter.from + 8,
    duration: LANBEAM_SHOTS.filter.duration - 16,
    text: '即时筛选与访问动态感知 · 内置安全预览与 WebRTC 直连',
  },
  {
    id: 'cap-theme',
    from: LANBEAM_SHOTS.theme.from + 10,
    duration: LANBEAM_SHOTS.theme.duration - 18,
    text: '浅色深色一键切换 · 手机远端自动隐藏本机控制区',
  },
  {
    id: 'cap-cli',
    from: LANBEAM_SHOTS.cli.from + 10,
    duration: LANBEAM_SHOTS.cli.duration - 18,
    text: '支持 CLI 与 curl 快捷直传 · 6.2 MiB 零依赖跨三端',
  },
] as const;

// Full-frame impact budget (R4 <= 3 total, >= 16 beats apart):
// Flash cut #1 inside S6 at b43 (click punch into inline preview & P2P direct)
export const FLASH_CUTS = [
  beatF(43),
] as const;
