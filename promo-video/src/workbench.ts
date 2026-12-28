// Workbench decomposition manifest (`node workbench/scripts/open.mjs <promo-video>`).
// Single-source timing imported directly from `src/lanbeam/timeline.ts` and `src/lanbeam/sfx.ts`
// so `ProjImported` and `ProjOriginal` render pixel-identically (`npm run parity`).
import { createElement, type FC } from 'react';
import { CAPTION_DEFAULTS, CaptionPill, type CaptionPillProps } from './lanbeam/components/CaptionPill';
import { FlashCut } from './lanbeam/components/FlashCut';
import { SlateTitleCard, TITLE_CARD_DEFAULTS, type SlateTitleCardProps } from './lanbeam/components/SlateTitleCard';
import { LanBeamMain } from './lanbeam/Main';
import { SCENE_OPEN_DEFAULTS, SceneBrandOpen } from './lanbeam/scenes/SceneBrandOpen';
import { SCENE_DEAL_DEFAULTS, SceneDeckDeal } from './lanbeam/scenes/SceneDeckDeal';
import { SCENE_FILTER_DEFAULTS, SceneFilterPreview } from './lanbeam/scenes/SceneFilterPreview';
import { SCENE_OUTRO_DEFAULTS, SceneOutroLaunch } from './lanbeam/scenes/SceneOutroLaunch';
import { SCENE_HERO_DEFAULTS, SceneSpotlightHero } from './lanbeam/scenes/SceneSpotlightHero';
import { SCENE_STREAM_DEFAULTS, SceneStreamEmbed } from './lanbeam/scenes/SceneStreamEmbed';
import { SCENE_CLI_DEFAULTS, SceneTerminal3D } from './lanbeam/scenes/SceneTerminal3D';
import { SCENE_THEME_DEFAULTS, SceneThemeIsolation } from './lanbeam/scenes/SceneThemeIsolation';
import { SFX, sfxDuration } from './lanbeam/sfx';
import { LB } from './lanbeam/theme';
import { CAPTIONS, FLASH_CUTS, FPS, HEIGHT, LANBEAM_SHOTS, LANBEAM_TOTAL, TITLE_CARDS, WIDTH } from './lanbeam/timeline';

type Field = Record<string, unknown> & { type: string; key: string; label: string; default: unknown };
const text = (key: string, label: string, def: string): Field => ({ type: 'text', key, label, default: def });
const textarea = (key: string, label: string, def: string): Field => ({ type: 'textarea', key, label, default: def });
const color = (key: string, label: string, def: string): Field => ({ type: 'color', key, label, default: def });
const bool = (key: string, label: string, def: boolean): Field => ({ type: 'boolean', key, label, default: def });
const size = (key: string, label: string, def: number, min: number, max: number): Field => ({
  type: 'slider',
  key,
  label,
  default: def,
  min,
  max,
  step: 1,
  unit: 'px',
});

export const TitleCardUnit: FC<SlateTitleCardProps> = (props) => createElement(SlateTitleCard, props);
TitleCardUnit.displayName = 'SlateTitleCard';

export const CaptionUnit: FC<CaptionPillProps> = (props) => createElement(CaptionPill, props);
CaptionUnit.displayName = 'CaptionPill';

export const FlashUnit: FC<{ duration?: number }> = ({ duration = 10 }) => createElement(FlashCut, { duration });
FlashUnit.displayName = 'FlashCut';

const SCHEMAS = {
  open: [
    text('wordmark', '品牌字标', SCENE_OPEN_DEFAULTS.wordmark),
    size('wordmarkSize', '字标字号', SCENE_OPEN_DEFAULTS.wordmarkSize, 72, 200),
    text('kicker', '架构副标', SCENE_OPEN_DEFAULTS.kicker),
    size('kickerSize', '副标字号', SCENE_OPEN_DEFAULTS.kickerSize, 24, 56),
    color('accent', '光束强调色', SCENE_OPEN_DEFAULTS.accent),
    color('ink', '主文字色', SCENE_OPEN_DEFAULTS.ink),
    color('bg', '暗场底色', SCENE_OPEN_DEFAULTS.bg),
  ],
  hero: [
    text('noteLine1', '3D 悬浮注记 · 上行', SCENE_HERO_DEFAULTS.noteLine1),
    text('noteLine2', '3D 悬浮注记 · 下行（高亮）', SCENE_HERO_DEFAULTS.noteLine2),
    size('noteSize', '注记字号', SCENE_HERO_DEFAULTS.noteSize, 28, 64),
    color('accent', '光束强调色', SCENE_HERO_DEFAULTS.accent),
  ],
  stream: [
    color('seamColor', '嵌入接缝主色', SCENE_STREAM_DEFAULTS.seamColor),
    color('seamBright', '嵌入接缝高光', SCENE_STREAM_DEFAULTS.seamBright),
  ],
  deal: [
    text('headline1', '标题第一行', SCENE_DEAL_DEFAULTS.headline1),
    text('headline2', '标题第二行', SCENE_DEAL_DEFAULTS.headline2),
    text('statLabel', '计数器后缀', SCENE_DEAL_DEFAULTS.statLabel),
    color('accent', '强调色', SCENE_DEAL_DEFAULTS.accent),
  ],
  filter: [
    text('query', '搜索框输入词', SCENE_FILTER_DEFAULTS.query),
    color('accent', '聚焦与涟漪色', SCENE_FILTER_DEFAULTS.accent),
    color('beam', '预览角标色', SCENE_FILTER_DEFAULTS.beam),
  ],
  theme: [
    text('hostTag', '宿主机标签文案', SCENE_THEME_DEFAULTS.hostTag),
    text('mobileTag', '手机远端标签文案', SCENE_THEME_DEFAULTS.mobileTag),
    color('accent', '晨昏线与标签色', SCENE_THEME_DEFAULTS.accent),
  ],
  cli: [
    text('cmd1', '站点 01 命令', SCENE_CLI_DEFAULTS.cmd1),
    text('cmd2', '站点 02 命令', SCENE_CLI_DEFAULTS.cmd2),
    text('cmd3', '站点 03 命令', SCENE_CLI_DEFAULTS.cmd3),
    text('readyBadge', '就绪徽章', SCENE_CLI_DEFAULTS.readyBadge),
    text('readyText', '就绪主文案', SCENE_CLI_DEFAULTS.readyText),
    color('accent', '终端主强调色', SCENE_CLI_DEFAULTS.accent),
  ],
  outro: [
    text('wordmark', '品牌字标', SCENE_OUTRO_DEFAULTS.wordmark),
    size('wordmarkSize', '字标字号', SCENE_OUTRO_DEFAULTS.wordmarkSize, 72, 180),
    text('repoUrl', 'GitHub 开源地址', SCENE_OUTRO_DEFAULTS.repoUrl),
    text('tagline', '收尾定版标语', SCENE_OUTRO_DEFAULTS.tagline),
    color('accent', '强调色', SCENE_OUTRO_DEFAULTS.accent),
  ],
  title: [
    text('eyebrow', '顶部胶囊眉题', TITLE_CARD_DEFAULTS.eyebrow),
    textarea('text', '主标题（*词* = 强调色，换行分行）', ''),
    text('subDigits', '滚动数字', ''),
    text('sub', '底部说明副行', ''),
    bool('dark', '深色板面', false),
    size('fontSize', '主标题字号', TITLE_CARD_DEFAULTS.fontSize, 64, 150),
    size('subSize', '副行字号', TITLE_CARD_DEFAULTS.subSize, 32, 56),
  ],
  caption: [
    text('text', '解说字幕文案', ''),
    size('fontSize', '字幕字号', CAPTION_DEFAULTS.fontSize, 48, 76),
    size('bottom', '底部边距', CAPTION_DEFAULTS.bottom, 24, 160),
    color('color', '文字色', CAPTION_DEFAULTS.color),
    color('accent', '方点色', CAPTION_DEFAULTS.accent),
  ],
};

type ShotKey = keyof typeof LANBEAM_SHOTS;
const scene = <T extends Record<string, unknown>>(
  key: ShotKey,
  label: string,
  component: FC<Partial<T> & { duration?: number }>,
  defaults: T,
  schema: Field[],
) => ({
  id: key,
  label,
  from: LANBEAM_SHOTS[key].from,
  duration: LANBEAM_SHOTS[key].duration,
  component: component as FC<Record<string, unknown>>,
  props: { ...defaults },
  schema,
  durationProp: 'duration',
});

const titleUnit = (key: keyof typeof TITLE_CARDS, label: string) => {
  const c = TITLE_CARDS[key];
  return {
    id: key,
    label,
    from: LANBEAM_SHOTS[key].from,
    duration: LANBEAM_SHOTS[key].duration,
    component: TitleCardUnit as FC<Record<string, unknown>>,
    props: {
      eyebrow: c.eyebrow,
      text: c.text,
      subDigits: c.subDigits,
      sub: c.sub,
      dark: c.dark,
      fontSize: TITLE_CARD_DEFAULTS.fontSize,
      subSize: TITLE_CARD_DEFAULTS.subSize,
    },
    schema: SCHEMAS.title,
    durationProp: 'duration',
    cardId: 'lanbeam-title-card',
    cardName: '字卡 · LanBeam Slate',
    accent: c.dark ? LB.beam : LB.teal,
  };
};

export const WORKBENCH = {
  name: 'LanBeam · 局域网快传宣传片',
  fps: FPS,
  width: WIDTH,
  height: HEIGHT,
  total: LANBEAM_TOTAL,
  background: LB.obsidian2,
  shots: [
    scene('open', 'S1 光束准星与品牌立名', SceneBrandOpen, SCENE_OPEN_DEFAULTS, SCHEMAS.open),
    scene('hero', 'S2 聚光单主角：常驻扫码直连', SceneSpotlightHero, SCENE_HERO_DEFAULTS, SCHEMAS.hero),
    titleUnit('card1', 'S3 字卡① 原速双向直达'),
    scene('stream', 'S4 实时双向收发流与密文嵌入', SceneStreamEmbed, SCENE_STREAM_DEFAULTS, SCHEMAS.stream),
    scene('deal', 'S5 牌堆环绕与共享目录发牌', SceneDeckDeal, SCENE_DEAL_DEFAULTS, SCHEMAS.deal),
    scene('filter', 'S6 即时筛选、代码预览与 P2P 直连', SceneFilterPreview, SCENE_FILTER_DEFAULTS, SCHEMAS.filter),
    titleUnit('card2', 'S7 字卡② 双模权限严格隔离'),
    scene('theme', 'S8 15° 斜扫换肤与手机远端隔离', SceneThemeIsolation, SCENE_THEME_DEFAULTS, SCHEMAS.theme),
    scene('cli', 'S9 3D 终端空间：CLI 与 curl 直传', SceneTerminal3D, SCENE_CLI_DEFAULTS, SCHEMAS.cli),
    scene('outro', 'S10 发布会全家福收场', SceneOutroLaunch, SCENE_OUTRO_DEFAULTS, SCHEMAS.outro),
  ],
  transitions: FLASH_CUTS.map((cut, i) => ({
    id: `flash-${i + 1}`,
    label: `闪切 @${cut}f`,
    from: cut - 5,
    duration: 10,
    component: FlashUnit as FC<Record<string, unknown>>,
    durationProp: 'duration',
    cardId: 'flash-cut',
    cardName: '青白柔闪转场',
  })),
  captions: CAPTIONS.map((c) => ({
    id: c.id,
    label: c.text,
    from: c.from,
    duration: c.duration,
    component: CaptionUnit as FC<Record<string, unknown>>,
    props: { text: c.text, ...CAPTION_DEFAULTS },
    schema: SCHEMAS.caption,
    durationProp: 'duration',
    cardId: 'lanbeam-caption',
    cardName: '高清叙事字幕条',
  })),
  sfx: SFX.map((s) => ({
    from: s.from,
    duration: sfxDuration(s),
    src: `audio/${s.src}`,
    volume: s.volume,
  })),
  bgm: [{ from: 0, duration: LANBEAM_TOTAL, src: 'audio/bgm.mp3', volume: 0.22 }],
  order: ['transitions', 'captions', 'overlays'] as const,
  original: LanBeamMain as FC<Record<string, unknown>>,
};
