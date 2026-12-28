// S5 — deck-deal-flyin (147f)
// Exact motion recipe from demos/ui-entrance/deck-deal-flyin/DeckDealFlyin.tsx:
// - Q7 four-piece macro set: side oblique tilt (rotX 46, rotY -28 -> +22) + physical pile height (18 cards * 4px = 72px) + monotone cubic Hermite camera orbit + dark brushed-graphite tabletop
// - Workbench real-time preview guardrail (workbench.md §3.6): splits heavy procedural brushed-metal tile via `getRemotionEnvironment().isRendering`
// - 10f anticipation beat (f24->34): pile presses down 48px + top card pulls back 30px (past human-eye threshold!)
// - Hard-accelerating deal (f34->~74): 18 file/folder cards deal into Shared Directory real grid slots + 4f overshoot settle (y1=1.15 > 1) + 2f press + lagged shadow + flight ghost
// - Runway overview stillness hold (f96->f147 = 51f = 1.70s >= 0.5s R2!) with live item counter
import React from 'react';
import {
  AbsoluteFill,
  Img,
  getRemotionEnvironment,
  interpolate,
  staticFile,
  useCurrentFrame,
  Easing,
} from 'remotion';
import { LanBeamMark } from '../components/LanBeamMark';
import { useLanBeamFonts } from '../fonts';
import { EASE, alpha, ramp } from '../lib/Polish';
import layout from '../live-layout.json';
import { LB } from '../theme';
import { LANBEAM_SHOTS } from '../timeline';

export const SCENE_DEAL_DEFAULTS = {
  headline1: '共享目录',
  headline2: '流式汇聚.',
  statLabel: 'ITEMS · 256 KB STREAM & ZIP',
  accent: LB.beam,
};

export type SceneDeckDealProps = Partial<typeof SCENE_DEAL_DEFAULTS> & {
  duration?: number;
};

const PAGE_H = layout.pageH;
const fileRows = layout.fileRows;
// Shared directory pane board (`#pane-files` sits at x: 743.63, w: 892.38)
const BOARD = { x: 743.63, w: 892.38 };
const ROW_W = 891.38;
const ROW_H = 44;
const N_CARDS = 18;
const BOARD_H = PAGE_H + 380;

const extras = Array.from({ length: N_CARDS - fileRows.length }, (_, i) => ({
  file: fileRows[(i * 3 + 1) % fileRows.length].file,
  x: 744.63,
  y: 257 + (fileRows.length + i) * 44,
  w: ROW_W,
  h: ROW_H,
}));

// Physical pile positioned on the brushed-graphite tabletop to the left of the directory board
const PILE = { x: -210, y: 310 };
const DEAL_START = 34;
const STACK_STEP = 4.2;
const PILE_CX = PILE.x + ROW_W / 2;
const PILE_CY = PILE.y + ROW_H / 2;

const grid = [
  ...fileRows.map((r) => ({ file: r.file, x: r.x, y: r.y, w: r.w, h: r.h })),
  ...extras,
].map((c, k) => ({
  ...c,
  cue: DEAL_START + 4.1 * k - 0.122 * k * (k - 1), // interval 4.1f -> 0.2f hard acceleration
  px: PILE.x + (((k * 7) % 9) - 4) * 2.5,
  py: PILE.y + (((k * 5) % 7) - 3) * 2.5,
  protZ: (((k * 11) % 7) - 3) * 0.9,
  pz: (N_CARDS - k) * STACK_STEP,
}));

const HOVER_H = 38;
const SETTLE_EASE = Easing.bezier(0.3, 0, 0.25, 1.15);
const DIVE_EASE = Easing.bezier(0.3, 0, 0.2, 1);
const ANTICIPATE = { from: 24, to: 34, pileDown: 48, topPull: 30 };

type Cam = {
  cx: number;
  cy: number;
  zoom: number;
  rotX: number;
  rotY: number;
  rotZ: number;
  persp: number;
  sx: number;
};
type Key = Cam & { frame: number };

const ANCHORS: Key[] = [
  { frame: 0, cx: PILE_CX - 30, cy: PILE_CY + 30, zoom: 1.55, rotX: 46, rotY: -28, rotZ: 8, persp: 1150, sx: 0 },
  { frame: 28, cx: PILE_CX + 30, cy: PILE_CY + 20, zoom: 1.48, rotX: 40, rotY: 22, rotZ: -5, persp: 1150, sx: 0 },
  { frame: 56, cx: 1020, cy: 480, zoom: 0.92, rotX: 20, rotY: 0, rotZ: 2, persp: 1750, sx: 0 },
  { frame: 80, cx: 1140, cy: 620, zoom: 0.80, rotX: 34, rotY: -5, rotZ: -9, persp: 2400, sx: 140 },
  { frame: 102, cx: 1180, cy: 690, zoom: 0.76, rotX: 44, rotY: -7, rotZ: -18, persp: 3000, sx: 250 },
  { frame: 147, cx: 1180, cy: 696, zoom: 0.772, rotX: 44, rotY: -7, rotZ: -18, persp: 3000, sx: 250 },
];

const PARAMS: (keyof Cam)[] = ['cx', 'cy', 'zoom', 'rotX', 'rotY', 'rotZ', 'persp', 'sx'];
const hermite = (xs: number[], ys: number[]) => {
  const n = xs.length;
  const d = xs.slice(0, -1).map((x, i) => (ys[i + 1] - ys[i]) / (xs[i + 1] - x));
  const m = xs.map((_, i) =>
    i === 0 ? d[0] : i === n - 1 ? 0 : d[i - 1] * d[i] <= 0 ? 0 : (d[i - 1] + d[i]) / 2,
  );
  for (let i = 0; i < n - 1; i++) {
    if (d[i] === 0) {
      m[i] = 0;
      m[i + 1] = 0;
      continue;
    }
    const a = m[i] / d[i];
    const b = m[i + 1] / d[i];
    const h = a * a + b * b;
    if (h > 9) {
      const k = 3 / Math.sqrt(h);
      m[i] = k * a * d[i];
      m[i + 1] = k * b * d[i];
    }
  }
  return (x: number) => {
    if (x <= xs[0]) return ys[0];
    if (x >= xs[n - 1]) return ys[n - 1];
    let i = 0;
    while (i < n - 2 && x > xs[i + 1]) i++;
    const h = xs[i + 1] - xs[i];
    const t = (x - xs[i]) / h;
    const t2 = t * t;
    const t3 = t2 * t;
    return (
      (2 * t3 - 3 * t2 + 1) * ys[i] +
      (t3 - 2 * t2 + t) * h * m[i] +
      (-2 * t3 + 3 * t2) * ys[i + 1] +
      (t3 - t2) * h * m[i + 1]
    );
  };
};

const CURVES = Object.fromEntries(
  PARAMS.map((p) => [p, hermite(ANCHORS.map((k) => k.frame), ANCHORS.map((k) => k[p]))]),
) as Record<keyof Cam, (x: number) => number>;
const camAt = (f: number): Cam =>
  Object.fromEntries(PARAMS.map((p) => [p, CURVES[p](f)])) as Cam;

const BRUSH_TILE = (() => {
  const svg =
    `<svg xmlns='http://www.w3.org/2000/svg' width='512' height='512'>` +
    `<filter id='b' x='0' y='0' width='100%' height='100%' color-interpolation-filters='sRGB'>` +
    `<feTurbulence type='fractalNoise' baseFrequency='0.002 0.58' numOctaves='2' seed='11' stitchTiles='stitch'/>` +
    `<feColorMatrix type='matrix' values='0 0 0 0 1  0 0 0 0 1  0 0 0 0 1  0.34 0.34 0.34 0 -0.45'/>` +
    `</filter><rect width='100%' height='100%' filter='url(#b)'/></svg>`;
  return `url("data:image/svg+xml;utf8,${encodeURIComponent(svg)}")`;
})();

const T = 3200;

export const SceneDeckDeal: React.FC<SceneDeckDealProps> = ({
  headline1 = SCENE_DEAL_DEFAULTS.headline1,
  headline2 = SCENE_DEAL_DEFAULTS.headline2,
  statLabel = SCENE_DEAL_DEFAULTS.statLabel,
  accent = SCENE_DEAL_DEFAULTS.accent,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();
  const isRendering = getRemotionEnvironment().isRendering;
  const cam = camAt(frame);

  const lightUp = interpolate(frame, [32, 62], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.5, 0, 0.6, 1),
  });
  const holeR = 3800 * lightUp;
  const feather = 560 + 900 * lightUp;
  const fog = ramp(frame, 76, 30, EASE.smooth);

  const antT = interpolate(frame, [ANTICIPATE.from, ANTICIPATE.to], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.out(Easing.quad),
  });

  const landedCount = grid.filter((c) => frame >= c.cue + 8).length;
  const statIn = ramp(frame, 82, 14, EASE.out);
  const title1In = ramp(frame, 88, 16, EASE.snappy);
  const title2In = ramp(frame, 94, 16, EASE.snappy);

  const tableBg = isRendering
    ? [
        `radial-gradient(${1000 + 1300 * lightUp}px ${760 + 1400 * lightUp}px at ${T + PILE_CX + 500 * lightUp}px ${T + PILE_CY + 300 * lightUp}px, rgba(69,196,188,${(0.18 - 0.06 * lightUp).toFixed(3)}), rgba(13,98,104,0.05) 46%, transparent 72%)`,
        `linear-gradient(106deg, transparent ${T + PILE_CX - 1400}px, rgba(210,230,236,0.06) ${T + PILE_CX - 400}px, rgba(235,248,252,0.10) ${T + PILE_CX}px, transparent ${T + PILE_CX + 1600}px)`,
        `${BRUSH_TILE} 0 0 / 512px 512px repeat`,
        'linear-gradient(115deg, #161920 0%, #1f242e 32%, #13161c 58%, #1a1f27 82%, #0e1116 100%)',
      ].join(', ')
    : 'linear-gradient(115deg, #161920 0%, #1e232c 45%, #101319 100%)';

  const persp = cam.persp * cam.zoom;

  return (
    <AbsoluteFill style={{ isolation: 'isolate', backgroundColor: LB.obsidian2, fontFamily: LB.sans, overflow: 'hidden' }}>
      <AbsoluteFill style={{ transform: `translateX(${cam.sx.toFixed(2)}px)` }}>
        <div
          style={{
            position: 'absolute',
            inset: 0,
            perspective: `${persp.toFixed(2)}px`,
            perspectiveOrigin: '960px 540px',
          }}
        >
          <div
            style={{
              position: 'absolute',
              width: 1920,
              height: BOARD_H,
              zoom: cam.zoom,
              transform: `translate(${(960 / cam.zoom - cam.cx).toFixed(3)}px, ${(540 / cam.zoom - cam.cy).toFixed(3)}px) rotateY(${cam.rotY.toFixed(3)}deg) rotateX(${cam.rotX.toFixed(3)}deg) rotateZ(${cam.rotZ.toFixed(3)}deg)`,
              transformOrigin: `${cam.cx.toFixed(2)}px ${cam.cy.toFixed(2)}px`,
              transformStyle: 'preserve-3d',
            }}
          >
            {/* Dark Brushed-Graphite Studio Tabletop */}
            <div
              style={{
                position: 'absolute',
                left: -T,
                top: -T,
                width: 1920 + 2 * T,
                height: BOARD_H + 2 * T,
                background: tableBg,
              }}
            />

            {/* Shared Directory Board (real 2x `host-light-files-empty.png` + seamless sheet extension) */}
            <div
              style={{
                position: 'absolute',
                left: BOARD.x,
                top: 92,
                width: BOARD.w,
                height: BOARD_H - 92,
                overflow: 'hidden',
                borderRadius: 14,
                background: LB.lightSurface,
                boxShadow:
                  '0 0 0 1.5px rgba(69,196,188,0.22), 0 56px 150px rgba(0,0,0,0.72), 0 12px 38px rgba(0,0,0,0.52)',
              }}
            >
              <Img
                src={staticFile('textures/live/host-light-files-empty.png')}
                style={{
                  position: 'absolute',
                  left: -BOARD.x,
                  top: -92,
                  width: 1920,
                  height: PAGE_H,
                }}
              />
              {lightUp < 1 ? (
                <div
                  style={{
                    position: 'absolute',
                    inset: 0,
                    background: 'rgba(10,13,18,0.88)',
                    WebkitMaskImage:
                      lightUp > 0
                        ? `radial-gradient(circle at ${PILE_CX - BOARD.x}px ${PILE_CY - 92}px, transparent ${holeR.toFixed(0)}px, #000 ${(holeR + feather).toFixed(0)}px)`
                        : undefined,
                    maskImage:
                      lightUp > 0
                        ? `radial-gradient(circle at ${PILE_CX - BOARD.x}px ${PILE_CY - 92}px, transparent ${holeR.toFixed(0)}px, #000 ${(holeR + feather).toFixed(0)}px)`
                        : undefined,
                  }}
                />
              ) : null}
            </div>

            {/* 18 File & Folder Row Cards dealing from 3D pile into directory grid */}
            {grid.map((c, i) => {
              const { cue } = c;
              const diveT = interpolate(frame, [cue, cue + 8], [0, 1], {
                extrapolateLeft: 'clamp',
                extrapolateRight: 'clamp',
                easing: DIVE_EASE,
              });
              const settleT = interpolate(frame, [cue + 8, cue + 12], [0, 1], {
                extrapolateLeft: 'clamp',
                extrapolateRight: 'clamp',
                easing: SETTLE_EASE,
              });
              const dx = (c.px - c.x) * (1 - diveT);
              const dy = (c.py - c.y) * (1 - diveT);
              const rotFlight = c.protZ * (1 - diveT);
              const arc = Math.sin(diveT * Math.PI) * 108;
              const zDive = interpolate(diveT, [0, 1], [c.pz, HOVER_H]) + arc;
              const z = frame < cue ? c.pz : zDive * (1 - settleT);
              const dealScale = 1 + Math.sin(diveT * Math.PI) * 0.055;
              const press = interpolate(frame, [cue + 10, cue + 11, cue + 12], [1, 0.996, 1], {
                extrapolateLeft: 'clamp',
                extrapolateRight: 'clamp',
              });
              const scale = dealScale * press;
              const isLanded = frame >= cue + 12;
              const inPile = frame < cue;
              const antDy = inPile ? ANTICIPATE.pileDown * antT * (frame < ANTICIPATE.to + 2 ? 1 : 0) : 0;
              const antPull = i === 0 && inPile ? ANTICIPATE.topPull * antT : 0;

              const transform = isLanded
                ? 'translate3d(0px, 0px, 0px)'
                : inPile
                  ? `translate3d(${(c.px - c.x - antPull).toFixed(2)}px, ${(c.py - c.y + antDy).toFixed(2)}px, ${c.pz.toFixed(2)}px) rotateZ(${c.protZ.toFixed(2)}deg)`
                  : `translate3d(${dx.toFixed(2)}px, ${dy.toFixed(2)}px, ${z.toFixed(2)}px) rotateZ(${rotFlight.toFixed(2)}deg) scale(${scale.toFixed(4)})`;

              const shadowLag = interpolate(frame, [cue + 8, cue + 15], [0, 1], {
                extrapolateLeft: 'clamp',
                extrapolateRight: 'clamp',
                easing: EASE.out,
              });
              const shadow = isLanded
                ? `0 ${(1 + 10 * (1 - shadowLag)).toFixed(1)}px ${(3 + 22 * (1 - shadowLag)).toFixed(1)}px rgba(12,18,26,${(0.06 + 0.12 * (1 - shadowLag)).toFixed(3)})`
                : inPile
                  ? i === N_CARDS - 1
                    ? '0 2px 4px rgba(0,0,0,0.45), 0 28px 64px rgba(0,0,0,0.78)'
                    : '0 1.5px 3px rgba(0,0,0,0.38)'
                  : `0 ${(34 - 22 * settleT).toFixed(1)}px ${(68 - 48 * settleT).toFixed(1)}px rgba(0,0,0,${(0.46 - 0.28 * settleT).toFixed(3)})`;

              const showGhost = diveT > 0.03 && diveT < 0.97;
              const gx = (c.px - c.x) * 0.055;
              const gy = (c.py - c.y) * 0.055;

              return (
                <div key={`${c.file}-${i}`} style={{ transformStyle: 'preserve-3d' }}>
                  {showGhost ? (
                    <div
                      style={{
                        position: 'absolute',
                        left: c.x,
                        top: c.y,
                        width: c.w,
                        height: c.h,
                        transform: `translate3d(${(dx + gx).toFixed(2)}px, ${(dy + gy).toFixed(2)}px, ${z.toFixed(2)}px) rotateZ(${rotFlight.toFixed(2)}deg) scale(${scale.toFixed(4)})`,
                        opacity: 0.26 * (1 - diveT),
                        filter: 'blur(5px)',
                        borderRadius: 6,
                        overflow: 'hidden',
                      }}
                    >
                      <Img
                        src={staticFile(`textures/live/${c.file}`)}
                        style={{ position: 'absolute', inset: 0, width: '100%', height: '100%' }}
                      />
                    </div>
                  ) : null}
                  <div
                    style={{
                      position: 'absolute',
                      left: c.x,
                      top: c.y,
                      width: c.w,
                      height: c.h,
                      transform,
                      boxShadow: shadow,
                      borderRadius: isLanded ? 0 : 6,
                      borderBottom: '1px solid #e4e8ee',
                      overflow: 'hidden',
                      background: LB.lightSurface,
                    }}
                  >
                    <Img
                      src={staticFile(`textures/live/${c.file}`)}
                      style={{ position: 'absolute', inset: 0, width: '100%', height: '100%' }}
                    />
                  </div>
                </div>
              );
            })}

            {fog > 0 ? (
              <div
                style={{
                  position: 'absolute',
                  left: BOARD.x - 2,
                  top: 90,
                  width: BOARD.w + 4,
                  height: 340,
                  pointerEvents: 'none',
                  borderRadius: 14,
                  transform: 'translateZ(1px)',
                  background: `linear-gradient(180deg, rgba(10,13,18,${(0.46 * fog).toFixed(3)}) 0%, rgba(10,13,18,0) 100%)`,
                }}
              />
            ) : null}
          </div>
        </div>
      </AbsoluteFill>

      {/* Screen-space vignette */}
      <AbsoluteFill
        style={{
          pointerEvents: 'none',
          background: `radial-gradient(ellipse 76% 76% at 60% 46%, transparent 46%, ${alpha('#040609', 0.58)} 100%)`,
        }}
      />

      {/* Left HUD telemetry & headline (positioned cleanly above bottom caption pill!) */}
      <div
        style={{
          position: 'absolute',
          left: 108,
          top: 520,
          display: 'flex',
          alignItems: 'center',
          gap: 16,
          opacity: statIn,
          fontFamily: LB.mono,
          fontSize: 34, // >= 32px Q11 floor
          fontWeight: 700,
          letterSpacing: '0.08em',
          color: LB.darkMuted,
        }}
      >
        <LanBeamMark size={44} ringColor="rgba(69,196,188,0.45)" />
        <span style={{ color: accent, fontVariantNumeric: 'tabular-nums', minWidth: '2.2ch' }}>
          {String(landedCount).padStart(2, '0')}
        </span>
        <span>{statLabel}</span>
      </div>

      <div style={{ position: 'absolute', left: 108, top: 584 }}>
        <div
          style={{
            fontSize: 92,
            fontWeight: 800,
            lineHeight: 1.08,
            letterSpacing: '-0.03em',
            color: LB.darkText,
            opacity: title1In,
            transform: `translateY(${((1 - title1In) * 26).toFixed(2)}px)`,
          }}
        >
          {headline1}
        </div>
        <div
          style={{
            fontSize: 92,
            fontWeight: 700,
            lineHeight: 1.08,
            letterSpacing: '-0.03em',
            color: accent,
            marginTop: 6,
            opacity: title2In,
            transform: `translateY(${((1 - title2In) * 26).toFixed(2)}px)`,
          }}
        >
          {headline2}
        </div>
      </div>
    </AbsoluteFill>
  );
};
