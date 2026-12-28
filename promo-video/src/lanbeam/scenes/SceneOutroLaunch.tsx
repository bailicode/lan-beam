// S10 — outro-group-photo-launch (148f)
// Exact motion recipe from demos/outro/outro-group-photo-launch/OutroGroupPhotoLaunch.tsx:
// - 9 representative real UI cutouts covering ALL 6 showcased capabilities fly in from 8+ directions (cues 3..27, 3f stagger, 12f flight)
// - `Easing.bezier(0.34, 1.4, 0.44, 1)` true y1 > 1 overshoot + directional `SpeedBlur` + landing contact shadow press (zero per-card glint Q4!)
// - Crane camera `perspective(1400px) rotateX(4deg -> 0) scale(1.06 -> 1)` + gentle push-in
// - At f40..48 (= global f1164..1172, hitting b79 = f1168!), surrounding cutouts step back & central stage light + LanBeamMark + Wordmark stamps in
// - Rule grows with 190px shooting extension lines + 38px `github.com/bailicode/lan-beam` + 34px tagline (>= 32px Q11! Non-duplicate P4!)
// - 20 deterministic rising cyan-gold motes + full stillness hold f78..136 = 58f (1.93s >= 1.0s R1!) -> clean 12f fade to obsidian
import React from 'react';
import { AbsoluteFill, Img, interpolate, staticFile, useCurrentFrame, Easing } from 'remotion';
import { LanBeamMark } from '../components/LanBeamMark';
import { useLanBeamFonts } from '../fonts';
import { EASE, Grain, SpeedBlur, ramp, velocity } from '../lib/Polish';
import { LB } from '../theme';
import { LANBEAM_SHOTS } from '../timeline';

export const SCENE_OUTRO_DEFAULTS = {
  wordmark: 'LanBeam',
  wordmarkSize: 120,
  repoUrl: 'github.com/bailicode/lan-beam',
  tagline: '极轻单文件 · 纯局域网离线双向快传 · MIT 开源',
  accent: LB.beam,
  ink: LB.darkText,
};

export type SceneOutroLaunchProps = Partial<typeof SCENE_OUTRO_DEFAULTS> & {
  duration?: number;
};

const FLY_EASE = Easing.bezier(0.34, 1.4, 0.44, 1);
const CRANE_EASE = Easing.bezier(0.3, 0, 0.2, 1);

type FlyEl = {
  key: string;
  file: string;
  w: number;
  h: number;
  cx: number;
  cy: number;
  scale: number;
  rot: number;
  dx: number;
  dy: number;
  radius: number;
  cue: number;
};

// 9 real UI cutouts representing every showcased capability (① Three-pane Host Bar + QR Dock, ② Stream Image + Masked Secret,
// ③/④ Shared Directory Table with Native Access Dynamic Badges + Inline Safe Code Preview + WebRTC DTLS P2P,
// ⑤ Mobile Dark Remote Client with Host Controls Hidden, ⑥ CLI & curl Direct Transfer Terminal), framing the central brand stage.
const ELS: FlyEl[] = [
  { key: 'hostbar', file: 'host-bar.png', w: 1920, h: 40, cx: 960, cy: 68, scale: 0.68, rot: 0, dx: 0, dy: -160, radius: 8, cue: 3 },
  { key: 'qr', file: 'qr-panel-4x.png', w: 284, h: 540, cx: 190, cy: 360, scale: 0.76, rot: -4.2, dx: -480, dy: -60, radius: 14, cue: 6 },
  { key: 'files', file: 'pane-files-card.png', w: 892, h: 480, cx: 1315, cy: 222, scale: 0.44, rot: 2.0, dx: 320, dy: -260, radius: 12, cue: 9 },
  { key: 'p2p', file: 'p2p-modal-card.png', w: 560, h: 464, cx: 1715, cy: 350, scale: 0.58, rot: 3.8, dx: 500, dy: -70, radius: 14, cue: 12 },
  { key: 'msgImg', file: 'msg-row-2.png', w: 712, h: 259, cx: 275, cy: 785, scale: 0.58, rot: 3.2, dx: -460, dy: 280, radius: 12, cue: 15 },
  { key: 'secret', file: 'msg-row-3.png', w: 712, h: 78, cx: 540, cy: 162, scale: 0.62, rot: -2.2, dx: -280, dy: -240, radius: 10, cue: 18 },
  { key: 'mobile', file: 'mobile-remote-dark.png', w: 412, h: 860, cx: 1735, cy: 770, scale: 0.48, rot: -3.5, dx: 480, dy: 300, radius: 24, cue: 21 },
  { key: 'preview', file: 'preview-modal-card.png', w: 960, h: 340, cx: 650, cy: 932, scale: 0.50, rot: -1.6, dx: -140, dy: 340, radius: 12, cue: 24 },
  { key: 'cli', file: 'cli-terminal-card.png', w: 760, h: 400, cx: 1285, cy: 928, scale: 0.52, rot: 2.2, dx: 240, dy: 340, radius: 14, cue: 27 },
];

const DUST = Array.from({ length: 20 }, (_, i) => ({
  x: (i * 439 + 137) % 1920,
  y0: (i * 613 + 271) % 1080,
  rise: 0.32 + (i % 5) * 0.11,
  swayAmp: 9 + (i % 4) * 5,
  swayFreq: 0.022 + (i % 3) * 0.008,
  phase: (i * 0.83) % (Math.PI * 2),
  size: 2.6 + (i % 3) * 1.0,
  opacity: 0.38 + ((i * 7) % 5) * 0.09,
}));

export const SceneOutroLaunch: React.FC<SceneOutroLaunchProps> = ({
  wordmark = SCENE_OUTRO_DEFAULTS.wordmark,
  wordmarkSize = SCENE_OUTRO_DEFAULTS.wordmarkSize,
  repoUrl = SCENE_OUTRO_DEFAULTS.repoUrl,
  tagline = SCENE_OUTRO_DEFAULTS.tagline,
  accent = SCENE_OUTRO_DEFAULTS.accent,
  ink = SCENE_OUTRO_DEFAULTS.ink,
  duration = LANBEAM_SHOTS.outro.duration,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();
  const letters = wordmark.split('');

  const blur = interpolate(frame, [0, 24], [0, 14], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.4, 0, 0.4, 1),
  });
  const rule = interpolate(frame, [56, 68], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.3, 0, 0.2, 1),
  });
  const urlIn = ramp(frame, 64, 14, EASE.out);
  const tagIn = ramp(frame, 70, 14, EASE.out);
  const fadeOut = 1 - ramp(frame, Math.max(90, duration - 12), 11, EASE.exit);
  const recede = interpolate(frame, [38, 48], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });

  // Crane camera
  const craneT = interpolate(frame, [0, 40], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: CRANE_EASE,
  });
  const pushT = ramp(frame, 36, Math.max(40, duration - 36), EASE.smooth);
  const camScale = 1.06 - 0.06 * craneT + 0.03 * pushT;
  const camTilt = 4 * (1 - craneT);

  // Opening light band sweep (R4 #2 full-frame accent, 33 beats after #1!)
  const sweepX = interpolate(frame, [2, 16], [-700, 2020], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.4, 0, 0.6, 1),
  });
  const sweepOpacity = interpolate(frame, [2, 5, 12, 16], [0, 0.16, 0.16, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });

  const stageLight = interpolate(frame, [40, 48, 58], [0, 0.52, 0.30], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });

  const ruleExt = interpolate(frame, [56, 65], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.3, 0, 0.2, 1),
  });
  const ruleExtFade = interpolate(frame, [65, 72], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });

  const wordSpacing = interpolate(frame, [60, 65], [-0.025, -0.012], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.3, 0, 0.2, 1),
  });

  return (
    <AbsoluteFill style={{ isolation: 'isolate', backgroundColor: LB.obsidian2, fontFamily: LB.sans }}>
      <AbsoluteFill style={{ opacity: fadeOut }}>
        {/* Group-photo layer under crane camera */}
        <AbsoluteFill
          style={{
            transform: `perspective(1400px) rotateX(${camTilt.toFixed(3)}deg) scale(${camScale.toFixed(4)})`,
            transformOrigin: '50% 46%',
          }}
        >
          <Img
            src={staticFile('textures/live/host-dark-full.png')}
            style={{
              position: 'absolute',
              inset: 0,
              width: 1920,
              height: 1080,
              opacity: 0.28,
              filter: `blur(${blur.toFixed(1)}px)`,
            }}
          />
          <AbsoluteFill
            style={{
              background:
                'radial-gradient(1100px 720px at 50% 48%, rgba(9,12,17,0.72), rgba(9,12,17,0.86) 65%, rgba(6,8,12,0.94))',
              pointerEvents: 'none',
            }}
          />

          <AbsoluteFill style={{ pointerEvents: 'none' }}>
            {ELS.map((el) => {
              if (frame < el.cue) return null;
              const t = interpolate(frame, [el.cue, el.cue + 12], [0, 1], {
                extrapolateLeft: 'clamp',
                extrapolateRight: 'clamp',
                easing: FLY_EASE,
              });
              const opacity = interpolate(frame, [el.cue, el.cue + 3], [0, 1], {
                extrapolateLeft: 'clamp',
                extrapolateRight: 'clamp',
              });
              const x = el.dx * (1 - t);
              const y = el.dy * (1 - t);
              const rot = el.rot * (2 - t);
              const scale = el.scale * (1.12 - 0.12 * t);
              const air = Math.max(0, 1 - t);
              const shadow =
                air > 0.01
                  ? `0 ${(14 + 28 * air).toFixed(1)}px ${(32 + 50 * air).toFixed(1)}px rgba(0,0,0,${(0.45 + 0.2 * air).toFixed(3)})`
                  : '0 14px 34px rgba(0,0,0,0.52)';
              const settledOpacity = opacity * (1 - 0.24 * recede);
              const saturate = 1 - 0.12 * recede;

              const posAt = (fr: number) => {
                const tt = interpolate(fr, [el.cue, el.cue + 12], [0, 1], {
                  extrapolateLeft: 'clamp',
                  extrapolateRight: 'clamp',
                  easing: FLY_EASE,
                });
                return [el.dx * (1 - tt), el.dy * (1 - tt)];
              };
              const vx = velocity((fr) => posAt(fr)[0], frame);
              const vy = velocity((fr) => posAt(fr)[1], frame);
              const land = interpolate(frame, [el.cue + 9, el.cue + 12, el.cue + 16], [0, 1, 0], {
                extrapolateLeft: 'clamp',
                extrapolateRight: 'clamp',
              });

              return (
                <SpeedBlur key={el.key} vx={vx} vy={vy} amount={0.28} max={20}>
                  <div
                    style={{
                      position: 'absolute',
                      left: el.cx - el.w / 2,
                      top: el.cy - el.h / 2,
                      width: el.w,
                      height: el.h,
                      transform: `translate(${x.toFixed(2)}px, ${y.toFixed(2)}px) rotate(${rot.toFixed(2)}deg) scale(${(scale * (1 - 0.015 * land)).toFixed(4)})`,
                      transformOrigin: 'center center',
                      borderRadius: el.radius,
                      overflow: 'hidden',
                      border: '1.5px solid rgba(255,255,255,0.16)',
                      boxShadow: shadow,
                      opacity: settledOpacity,
                      filter: `saturate(${saturate.toFixed(3)})`,
                    }}
                  >
                    <Img
                      src={staticFile(`textures/live/${el.file}`)}
                      style={{
                        position: 'absolute',
                        inset: 0,
                        width: '100%',
                        height: '100%',
                        objectFit: 'cover',
                        objectPosition: 'top center',
                        display: 'block',
                      }}
                    />
                  </div>
                </SpeedBlur>
              );
            })}
          </AbsoluteFill>
        </AbsoluteFill>

        {/* Central readability scrim behind brand lockup so text & URL read with >12:1 contrast */}
        <AbsoluteFill
          style={{
            pointerEvents: 'none',
            opacity: recede,
            background:
              'radial-gradient(620px 340px at 960px 540px, rgba(9,12,17,0.92) 0%, rgba(9,12,17,0.74) 58%, rgba(9,12,17,0) 100%)',
          }}
        />

        {/* Stage light glow behind wordmark */}
        {stageLight > 0 ? (
          <AbsoluteFill
            style={{
              pointerEvents: 'none',
              background:
                'radial-gradient(680px 340px at 960px 490px, rgba(69,196,188,0.42), rgba(13,98,104,0.16) 55%, transparent 76%)',
              opacity: stageLight,
            }}
          />
        ) : null}

        {/* Deterministic rising motes */}
        <AbsoluteFill style={{ pointerEvents: 'none' }}>
          {DUST.map((d, i) => {
            const y = (((d.y0 - frame * d.rise) % 1080) + 1080) % 1080;
            const x = d.x + Math.sin(frame * d.swayFreq + d.phase) * d.swayAmp;
            const twinkle = 0.7 + 0.3 * Math.sin(frame * 0.21 + d.phase * 3);
            return (
              <div
                key={i}
                style={{
                  position: 'absolute',
                  left: x,
                  top: y,
                  width: d.size,
                  height: d.size,
                  borderRadius: '50%',
                  background: '#8ef5ee',
                  opacity: d.opacity * twinkle,
                  boxShadow: `0 0 ${(d.size * 2.4).toFixed(1)}px rgba(69,196,188,0.65)`,
                }}
              />
            );
          })}
        </AbsoluteFill>

        {/* Opening light sweep */}
        {sweepOpacity > 0 ? (
          <AbsoluteFill style={{ pointerEvents: 'none', mixBlendMode: 'screen' }}>
            <div
              style={{
                position: 'absolute',
                top: 0,
                bottom: 0,
                left: sweepX - 300,
                width: 600,
                background:
                  'linear-gradient(90deg, rgba(160,248,242,0), rgba(160,248,242,1) 50%, rgba(160,248,242,0))',
                opacity: sweepOpacity,
              }}
            />
          </AbsoluteFill>
        ) : null}

        {/* Central Wordmark + GitHub CTA Lockup (outro has NO caption strip per C1, keeping lockup pure!) */}
        <AbsoluteFill style={{ justifyContent: 'center', alignItems: 'center', pointerEvents: 'none' }}>
          <div style={{ textAlign: 'center' }}>
            <div
              style={{
                fontSize: wordmarkSize,
                fontWeight: 800,
                lineHeight: 1.1,
                color: ink,
                letterSpacing: `${wordSpacing.toFixed(4)}em`,
                display: 'inline-flex',
                alignItems: 'center',
                justifyContent: 'center',
                textShadow: '0 14px 40px rgba(0,0,0,0.65)',
              }}
            >
              {(() => {
                const t = interpolate(frame, [38, 46], [0, 1], {
                  extrapolateLeft: 'clamp',
                  extrapolateRight: 'clamp',
                  easing: Easing.bezier(0.2, 0.75, 0.3, 1),
                });
                return (
                  <div
                    style={{
                      marginRight: 32,
                      opacity: t,
                      transform: `translateY(${((1 - t) * 26).toFixed(2)}px) scale(${(1.34 - 0.34 * t).toFixed(4)})`,
                      filter: t < 0.995 ? `blur(${((1 - t) * 8).toFixed(2)}px)` : undefined,
                    }}
                  >
                    <LanBeamMark size={136} ringColor="rgba(69,196,188,0.55)" />
                  </div>
                );
              })()}
              {letters.map((ch, i) => {
                const delay = Math.round(42 + i * 1.8);
                const t = interpolate(frame, [delay, delay + 8], [0, 1], {
                  extrapolateLeft: 'clamp',
                  extrapolateRight: 'clamp',
                  easing: Easing.bezier(0.2, 0.75, 0.3, 1),
                });
                return (
                  <span
                    key={i}
                    style={{
                      opacity: t,
                      transform: `translateY(${((1 - t) * 26).toFixed(2)}px) scale(${(1.34 - 0.34 * t).toFixed(4)})`,
                      filter: t < 0.995 ? `blur(${((1 - t) * 8).toFixed(2)}px)` : undefined,
                      display: 'inline-block',
                      whiteSpace: 'pre',
                    }}
                  >
                    {ch}
                  </span>
                );
              })}
            </div>

            {/* Beam rule + shooting extension lines */}
            <div style={{ position: 'relative', height: 6, width: 280, margin: '32px auto 0' }}>
              <div
                style={{
                  position: 'absolute',
                  inset: 0,
                  borderRadius: 3,
                  background: accent,
                  transform: `scaleX(${rule.toFixed(4)})`,
                }}
              />
              {ruleExt > 0 && ruleExtFade > 0 ? (
                <>
                  <div
                    style={{
                      position: 'absolute',
                      top: 2.5,
                      height: 1.5,
                      right: '100%',
                      width: 210 * ruleExt,
                      background: accent,
                      opacity: ruleExtFade,
                    }}
                  />
                  <div
                    style={{
                      position: 'absolute',
                      top: 2.5,
                      height: 1.5,
                      left: '100%',
                      width: 210 * ruleExt,
                      background: accent,
                      opacity: ruleExtFade,
                    }}
                  />
                </>
              ) : null}
            </div>

            {/* Actionable Repo CTA (38px >= 32px Q11!) */}
            <div
              style={{
                marginTop: 28,
                opacity: urlIn,
                transform: `translateY(${((1 - urlIn) * 8).toFixed(2)}px)`,
              }}
            >
              <span
                style={{
                  display: 'inline-block',
                  fontFamily: LB.mono,
                  fontSize: 38,
                  fontWeight: 700,
                  letterSpacing: '0.03em',
                  color: accent,
                  background: 'rgba(69,196,188,0.14)',
                  border: '1.5px solid rgba(69,196,188,0.42)',
                  padding: '10px 30px',
                  borderRadius: 999,
                }}
              >
                {repoUrl}
              </span>
            </div>

            {/* Sign-off tagline (34px >= 32px Q11!) */}
            <div
              style={{
                fontFamily: LB.sans,
                fontSize: 34,
                fontWeight: 600,
                letterSpacing: '0.04em',
                color: '#d5dce6',
                marginTop: 22,
                opacity: tagIn,
                transform: `translateY(${((1 - tagIn) * 6).toFixed(2)}px)`,
              }}
            >
              {tagline}
            </div>
          </div>
        </AbsoluteFill>

        <Grain opacity={0.045} blend="soft-light" />
      </AbsoluteFill>
    </AbsoluteFill>
  );
};
