// S4 — row-embed (104f)
// Exact motion recipe from demos/ui-entrance/row-embed/RowEmbed.tsx:
// - Real Host Workbench (`host-light-full.png`) framed cleanly on left `实时收发流` (`#pane-stream`) with zero out-of-page margins
// - 4 authentic cross-device message rows (Windows Host, iPhone Safari Ctrl+V screenshot, MacBook Pro `••••` masked secret, Linux Build Node)
// - Accelerating cues [10, 22, 33, 43] (intervals 12 -> 11 -> 10), flight 13f with `rotateX(16deg -> 0)` + `bezier(0.5, 0, 0.8, 0.75)` + press bounce
// - True surface patch (`#fbfcfd`) + dashed slot hint vanishes on touchdown
// - 2px `#0D6268` / `#45C4BC` seam expands along bottom edge clipped within row width (Q4/Q9)
// - Last row lands at f56, seam finishes f64 -> leaves 40f (1.33s >= 0.5s!) crisp stillness hold to read all 4 messages & secret badge!
import React from 'react';
import { AbsoluteFill, Img, interpolate, staticFile, useCurrentFrame, Easing } from 'remotion';
import { PageCam, CamKey2D } from '../lib/PageCam';
import { useLanBeamFonts } from '../fonts';
import { Grain, Vignette } from '../lib/Polish';
import layout from '../live-layout.json';
import { LB } from '../theme';
import { LANBEAM_SHOTS } from '../timeline';

export const SCENE_STREAM_DEFAULTS = {
  seamColor: LB.teal,
  seamBright: LB.beam,
  patchBg: '#fbfcfd',
};

export type SceneStreamEmbedProps = Partial<typeof SCENE_STREAM_DEFAULTS> & {
  duration?: number;
};

const PAGE_H = layout.pageH;
const rows = layout.msgRows;
const CUES = [10, 22, 33, 43];
const FLY = 13;
const FLY_EASE = Easing.bezier(0.5, 0, 0.8, 0.75);
const fullSrc = staticFile('textures/live/host-light-full.png');
const clamp = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const;

const airOf = (frame: number, cue: number) =>
  1 - interpolate(frame, [cue, cue + FLY], [0, 1], { ...clamp, easing: FLY_EASE });

export const SceneStreamEmbed: React.FC<SceneStreamEmbedProps> = ({
  seamColor = SCENE_STREAM_DEFAULTS.seamColor,
  seamBright = SCENE_STREAM_DEFAULTS.seamBright,
  patchBg = SCENE_STREAM_DEFAULTS.patchBg,
  duration = LANBEAM_SHOTS.stream.duration,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();

  // Strictly within viewport bounds at all times:
  // z=1.36 => cx >= 705.9, cy >= 397.1; z=1.44 => cx >= 666.7, cy >= 375.0
  const camKeys: CamKey2D[] = [
    { frame: 0, cx: 708, cy: 400, zoom: 1.36 },
    { frame: 70, cx: 672, cy: 446, zoom: 1.44 },
    { frame: duration, cx: 672, cy: 446, zoom: 1.44 },
  ];

  return (
    <AbsoluteFill style={{ isolation: 'isolate', transform: 'translate(0px, 0px) scale(1)' }}>
      <PageCam src="textures/live/host-light-full.png" pageH={PAGE_H} keys={camKeys} bg={LB.lightBg}>
        {rows.map((r, i) => {
          const cue = CUES[i] ?? 10 + i * 10;
          const land = cue + FLY;

          const patchOpacity = interpolate(frame, [land, land + 2], [1, 0], clamp);
          const slotHint = interpolate(frame, [cue - 6, cue + 4], [0.55, 1], clamp);

          let flyer: React.ReactNode = null;
          let contact: React.ReactNode = null;
          if (frame >= cue && frame < land + 4) {
            const air = airOf(frame, cue);
            const p = 1 - air;
            const appear = interpolate(frame, [cue, cue + 3], [0, 1], clamp);
            const scale =
              frame < land
                ? 1.06 - 0.065 * p
                : interpolate(frame, [land, land + 4], [0.995, 1], {
                    ...clamp,
                    easing: Easing.out(Easing.quad),
                  });
            const vy = 120 * (airOf(frame - 0.5, cue) - airOf(frame + 0.5, cue));
            const mb = frame < land ? Math.min(3.2, Math.max(0, vy) * 0.22) : 0;
            flyer = (
              <div
                key={`row-${i}`}
                style={{
                  position: 'absolute',
                  left: r.x,
                  top: r.y,
                  width: r.w,
                  height: r.h,
                  opacity: appear,
                  zIndex: 3,
                  pointerEvents: 'none',
                  transform: `perspective(900px) translateY(${(-118 * air).toFixed(2)}px) rotateX(${(16 * air).toFixed(3)}deg) scale(${scale.toFixed(4)})`,
                  filter: mb > 0.25 ? `url(#lb-row-mb-${i})` : undefined,
                }}
              >
                {mb > 0.25 ? (
                  <svg width={0} height={0} style={{ position: 'absolute' }} aria-hidden>
                    <filter id={`lb-row-mb-${i}`} x="-5%" y="-30%" width="110%" height="160%">
                      <feGaussianBlur stdDeviation={`0 ${mb.toFixed(2)}`} />
                    </filter>
                  </svg>
                ) : null}
                <div
                  style={{
                    position: 'absolute',
                    inset: 0,
                    borderRadius: 10,
                    overflow: 'hidden',
                    backgroundColor: patchBg,
                    boxShadow:
                      `inset 0 1px 0 rgba(255,255,255,${(0.9 * air).toFixed(3)}), ` +
                      `0 0 0 1px rgba(13,98,104,${(0.14 * air).toFixed(3)}), ` +
                      `0 ${(32 * air).toFixed(1)}px ${(60 * air).toFixed(1)}px -${(10 * air).toFixed(1)}px rgba(15,22,32,${(0.22 * air).toFixed(3)}), ` +
                      `0 ${(6 * air).toFixed(1)}px ${(14 * air).toFixed(1)}px rgba(15,22,32,${(0.10 * air).toFixed(3)})`,
                  }}
                >
                  <Img
                    src={fullSrc}
                    style={{
                      position: 'absolute',
                      left: -r.x,
                      top: -r.y,
                      width: 1920,
                      height: PAGE_H,
                      display: 'block',
                    }}
                  />
                </div>
              </div>
            );
            const near = interpolate(air, [0, 0.5], [1, 0], clamp);
            const contactOp =
              frame < land ? near * 0.5 : interpolate(frame, [land, land + 3], [0.5, 0], clamp);
            contact = (
              <div
                key={`contact-${i}`}
                style={{
                  position: 'absolute',
                  left: r.x + 10,
                  top: r.y + 6,
                  width: r.w - 20,
                  height: r.h - 6,
                  borderRadius: 10,
                  boxShadow: `0 ${(2 + 6 * air).toFixed(1)}px ${(6 + 18 * air).toFixed(1)}px rgba(15,22,32,${(0.22 * contactOp).toFixed(3)})`,
                  zIndex: 2,
                  pointerEvents: 'none',
                }}
              />
            );
          }

          let seam: React.ReactNode = null;
          if (frame >= land && frame < land + 9) {
            const spread = interpolate(frame, [land, land + 5], [0, 1], {
              ...clamp,
              easing: Easing.out(Easing.cubic),
            });
            const seamOpacity = interpolate(frame, [land, land + 2, land + 9], [1, 1, 0], clamp);
            const seamW = (r.w - 16) * spread;
            seam = (
              <div
                key={`seam-${i}`}
                style={{
                  position: 'absolute',
                  left: r.x + (r.w - seamW) / 2,
                  top: r.y + r.h - 2,
                  width: seamW,
                  height: 2.5,
                  borderRadius: 2,
                  background: `linear-gradient(90deg, rgba(13,98,104,0) 0%, ${seamColor} 18%, ${seamBright} 50%, ${seamColor} 82%, rgba(13,98,104,0) 100%)`,
                  boxShadow: '0 0 8px rgba(69,196,188,0.45)',
                  opacity: seamOpacity,
                  zIndex: 4,
                  pointerEvents: 'none',
                }}
              />
            );
          }

          return (
            <React.Fragment key={i}>
              {patchOpacity > 0 ? (
                <div
                  style={{
                    position: 'absolute',
                    left: r.x - 2,
                    top: r.y - 2,
                    width: r.w + 4,
                    height: r.h + 4,
                    background: patchBg,
                    opacity: patchOpacity,
                    zIndex: 1,
                    pointerEvents: 'none',
                  }}
                >
                  <div
                    style={{
                      position: 'absolute',
                      inset: 2,
                      borderRadius: 10,
                      border: '1px dashed rgba(13,98,104,0.26)',
                      boxSizing: 'border-box',
                      opacity: slotHint,
                      background: 'rgba(13,98,104,0.025)',
                    }}
                  />
                </div>
              ) : null}
              {contact}
              {flyer}
              {seam}
            </React.Fragment>
          );
        })}
      </PageCam>
      <Vignette strength={0.11} color="#121822" inner={0.58} />
      <Grain opacity={0.03} />
    </AbsoluteFill>
  );
};
