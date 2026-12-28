// Central SFX Registry & Dual-Offset Compensation (`sound-design.md` §4.1–4.6, `aesthetic-rules.md` S1–S5).
// All 11 active SFX are CC0-1.0 Freesound previews stored locally in `public/audio/sfx/` with full
// provenance & SHA-256 hashes in `public/audio/sfx/audio-manifest.json` & `FREESOUND-CREDITS.md`.
//
// Pipeline calibration record (sound-design §4.6 / final-review A9):
// - Pipeline: Remotion 4.0.484 + AAC + 48000 Hz + MP4 container (Windows win64 headless-shell)
// - Method: Normalized cross-correlation of sharp physical probes (`fs-278204.mp3` switch, `fs-270435.mp3` Canon 5D shutter, `fs-882994.mp3` boom)
//   against `out/promo-nobgm.mp4` decoded PCM wav (`2026-12-27`).
// - Formula: `Sequence.from = Math.max(0, Math.round(targetPeakF - SFX_PEAK_LAG_F[src] - OUTPUT_AUDIO_OFFSET_F))`

import { LANBEAM_SHOTS, OUTPUT_AUDIO_OFFSET_F, beatF } from './timeline';

export type SfxCue = {
  id: string;
  targetPeakF: number;
  from: number;
  src: string; // relative to `public/audio/`
  volume: number;
  durationInFrames?: number;
  note: string;
};

// Per-file internal peak lag in frames @ 30fps (measured by `sfx-source.py` 10ms RMS window in `audio-manifest.json`;
// multi-keystroke `fs-447909.mp3` starts active at 0.00s so semantic onset lag = 0f).
export const SFX_PEAK_LAG_F: Record<string, number> = {
  'sfx/fs-878248.mp3': 0.035 * 30, // 1.05f — UI Hover Micro Swish (-5.98 dBFS)
  'sfx/fs-372899.mp3': 0.045 * 30, // 1.35f — Quick Swhooshing Noise Zoom H2 (-1.64 dBFS)
  'sfx/fs-855844.mp3': 0.165 * 30, // 4.95f — Long Bamboo Whoosh DJI Mic 3 (-0.25 dBFS)
  'sfx/fs-179780.mp3': 0.455 * 30, // 13.65f — Long 1.5s Diagonal Wipe Whoosh (-1.02 dBFS)
  'sfx/fs-127197.mp3': 0.115 * 30, // 3.45f — Fast Low Cinema Chop/Hit (-10.29 dBFS)
  'sfx/fs-278204.mp3': 0.035 * 30, // 1.05f — Mechanical Switch Flip #2 ZOOM H4n (-0.95 dBFS)
  'sfx/fs-270435.mp3': 0.085 * 30, // 2.55f — Canon EOS 5D Camera Shutter Click (+0.05 dBFS)
  'sfx/fs-447909.mp3': 0.0,        // 0.00f — Computer Keyboard Typing (trimmed 2.45s-3.75s active burst, normalized -1.2 dBFS)
  'sfx/fs-859482.mp3': 2.285 * 30, // 68.55f — Cinematic Riser #3 subtle crescendo peak (-2.00 dBFS)
  'sfx/fs-882994.mp3': 0.145 * 30, // 4.35f — Deep Boom Hit (-1.18 dBFS)
  'sfx/fs-878247.mp3': 0.005 * 30, // 0.15f — Subtle Glass Shimmer Ping (-8.15 dBFS)
};

export const sfxFrom = (targetPeakF: number, src: string) =>
  Math.max(0, Math.round(targetPeakF - (SFX_PEAK_LAG_F[src] ?? 0) - OUTPUT_AUDIO_OFFSET_F));

const cue = (
  id: string,
  targetPeakF: number,
  src: string,
  volume: number,
  note: string,
  durationInFrames?: number,
): SfxCue => ({
  id,
  targetPeakF,
  from: sfxFrom(targetPeakF, src),
  src,
  volume,
  durationInFrames,
  note,
});

const S = LANBEAM_SHOTS;

export const SFX: SfxCue[] = [
  // S1 Brand Open: crosshair draw & wordmark letterpress settle + handoff whoosh into S2
  cue('s1-wordmark-settle', S.open.from + 19, 'sfx/fs-127197.mp3', 0.65, 'S1 LanBeam 图标与字标压印落定'),
  cue('s1-kicker-type', S.open.from + 22, 'sfx/fs-447909.mp3', 0.54, 'S1 等宽副标短打字', 23),
  cue('s1-handoff-whoosh', S.open.from + 84, 'sfx/fs-855844.mp3', 0.36, 'S1->S2 品牌上浮交棒工作台'),

  // S2 Spotlight Hero QR Card: theater lamp switch clunk -> push-in & card rise -> contour beam shimmer -> b16 reseat
  cue('s2-lamp-switch', S.hero.from + 3, 'sfx/fs-278204.mp3', 0.42, 'S2 剧场聚光灯推闸开灯'),
  cue('s2-card-rise', S.hero.from + 56, 'sfx/fs-855844.mp3', 0.44, 'S2 斜侧推近与二维码面板弹起悬浮'),
  cue('s2-beam-lap1', S.hero.from + 70, 'sfx/fs-878247.mp3', 0.52, 'S2 青色轮廓光束首圈扫描'),
  cue('s2-card-reseat', S.hero.from + 146, 'sfx/fs-127197.mp3', 0.58, 'S2 二维码面板触地归位（对齐 b16 主鼓点）'),

  // S3 Title Card #1: clean airy swoosh
  cue('s3-title-in', S.card1.from + 6, 'sfx/fs-372899.mp3', 0.32, 'S3 呼吸字卡① 逐词压印出场'),

  // S4 Live Stream Row Embed: entry whoosh + subtle mechanical lock click on row 3 `••••` secret embed (no machine-gun per-row pops!)
  cue('s4-enter', S.stream.from + 12, 'sfx/fs-878248.mp3', 0.52, 'S4 实时收发流首条跨端消息降落'),
  cue('s4-secret-lock', S.stream.from + 46, 'sfx/fs-278204.mp3', 0.38, 'S4 第三条密文防窥消息嵌入锁扣'),

  // S5 Shared Directory Deck Deal: anticipation release -> dual-sample alternating & decaying deal -> closing swoosh (S2 anti-machine-gun!)
  cue('s5-orbit-in', S.deal.from + 4, 'sfx/fs-127197.mp3', 0.58, 'S5 石墨桌面实体牌堆环绕切入'),
  cue('s5-deal-1', S.deal.from + 36, 'sfx/fs-878248.mp3', 0.48, 'S5 首发牌出堆（样本 A）'),
  cue('s5-deal-2', S.deal.from + 44, 'sfx/fs-372899.mp3', 0.34, 'S5 加速发牌（样本 B 交替，音量递减）'),
  cue('s5-deal-3', S.deal.from + 51, 'sfx/fs-878248.mp3', 0.36, 'S5 加速发牌（样本 A 交替，间隔收缩）'),
  cue('s5-deal-flurry', S.deal.from + 62, 'sfx/fs-855844.mp3', 0.40, 'S5 密集发牌收束为单条气流 whoosh'),

  // S6 Search Type & Filter -> Shutter Click -> Flash Cut into Code Preview & WebRTC DTLS P2P
  cue('s6-search-typing', S.filter.from + 5, 'sfx/fs-447909.mp3', 0.64, 'S6 搜索框 3f/字符键入 api-con（严格裁 21f）', 21),
  cue('s6-filter-converge', S.filter.from + 38, 'sfx/fs-878248.mp3', 0.46, 'S6 非匹配项错峰收敛退场'),
  cue('s6-result-click', S.filter.from + 50, 'sfx/fs-270435.mp3', 0.44, 'S6 点击目标文件真实单反快门音'),
  cue('s6-flash-cut', beatF(43), 'sfx/fs-855844.mp3', 0.44, 'S6 闪切揭开内联代码预览与 WebRTC DTLS 直连'),

  // S7 Title Card #2: clean airy swoosh (same family discipline as S3!)
  cue('s7-title-in', S.card2.from + 6, 'sfx/fs-372899.mp3', 0.32, 'S7 呼吸字卡② 双模隔离出场'),

  // S8 15-deg Theme Sweep Toggle + Mobile Remote Pop-in
  cue('s8-theme-click', S.theme.from + 8, 'sfx/fs-278204.mp3', 0.44, 'S8 顶栏主题按钮机械按下'),
  cue('s8-twilight-sweep', S.theme.from + 36, 'sfx/fs-179780.mp3', 0.42, 'S8 15° 青白晨昏线横扫换肤', 58),
  cue('s8-mobile-dock', S.theme.from + 76, 'sfx/fs-878248.mp3', 0.50, 'S8 右侧手机深色远端视图弹簧浮入'),

  // S9 3D Terminal Spatial Tour: 3 trimmed typing bursts + 2 spatial camera flights + READY glass shimmer
  cue('s9-type-1', S.cli.from + 4, 'sfx/fs-447909.mp3', 0.60, 'S9 终端站点 01 键入 --cli 命令', 16),
  cue('s9-fly-12', S.cli.from + 64, 'sfx/fs-855844.mp3', 0.42, 'S9 逆相机空间飞行 01 -> 02'),
  cue('s9-type-2', S.cli.from + 78, 'sfx/fs-447909.mp3', 0.60, 'S9 终端站点 02 键入 curl 直传命令', 17),
  cue('s9-fly-23', S.cli.from + 142, 'sfx/fs-855844.mp3', 0.42, 'S9 逆相机空间飞行 02 -> 03'),
  cue('s9-type-3', S.cli.from + 155, 'sfx/fs-447909.mp3', 0.60, 'S9 终端站点 03 键入 --version 命令', 10),
  cue('s9-lan-ready', S.cli.from + 175, 'sfx/fs-878247.mp3', 0.58, 'S9 ● LAN READY 6.2 MiB 单点微光亮起'),

  // S10 Launch Group-Photo Finale: classic 3-beat `riser -> impact -> sparkle` phrase (`sound-design.md` §4.3)
  cue('s10-riser', beatF(79), 'sfx/fs-859482.mp3', 0.35, 'S10 八方飞入合影渐强铺垫抵达字标压印', 76),
  cue('s10-wordmark-impact', beatF(79), 'sfx/fs-882994.mp3', 0.44, 'S10 LanBeam 标志与字标重音落定（b79 全片峰值）', 52),
  cue('s10-rule-sparkle', S.outro.from + 62, 'sfx/fs-878247.mp3', 0.54, 'S10 青色标尺延长线与开源地址亮起余韵'),
];

export const sfxDuration = (s: SfxCue) => s.durationInFrames ?? 48;
