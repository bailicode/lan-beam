// S1 — brand-ink-open (reskinned to LanBeam Obsidian Studio + Beam Teal)
// Exact motion recipe from demos/typography/brand-ink-open/BrandInkOpen.tsx:
// - SVG crosshair draw-on: vertical 0->9f, horizontal 8->18f, fades 24->34f
// - LanBeam mark + wordmark glyph-by-glyph letterpress: delay = 10 + i*3, 12f, scale 1.6->1 + blur 6->0 + under-glint
// - Mono kicker typewriter: 0.7f/char starting f24, block cursor 2f blink
// - Complete wordmark hold: f44 -> f82 = 38 frames (1.27s >= 1.0s R1 requirement!)
// - Dissolve out: last 8f float up -40px + shrink 12% + fade out
import React from 'react';
import { AbsoluteFill, interpolate, useCurrentFrame, Easing } from 'remotion';
import { LanBeamMark } from '../components/LanBeamMark';
import { useLanBeamFonts } from '../fonts';
import { Grain, Vignette } from '../lib/Polish';
import { LB } from '../theme';
import { LANBEAM_SHOTS } from '../timeline';

export const SCENE_OPEN_DEFAULTS = {
  wordmark: 'LanBeam',
  wordmarkSize: 136,
  kicker: '6.2 MiB · ZERO CGO · 100% OFFLINE LAN',
  kickerSize: 34, // >= 32px Q11 legibility floor
  ink: LB.darkText,
  accent: LB.beam,
  muted: LB.darkMuted,
  bg: LB.obsidian1,
};

export type SceneBrandOpenProps = Partial<typeof SCENE_OPEN_DEFAULTS> & {
  duration?: number;
};

export const SceneBrandOpen: React.FC<SceneBrandOpenProps> = ({
  wordmark = SCENE_OPEN_DEFAULTS.wordmark,
  wordmarkSize = SCENE_OPEN_DEFAULTS.wordmarkSize,
  kicker = SCENE_OPEN_DEFAULTS.kicker,
  kickerSize = SCENE_OPEN_DEFAULTS.kickerSize,
  ink = SCENE_OPEN_DEFAULTS.ink,
  accent = SCENE_OPEN_DEFAULTS.accent,
  muted = SCENE_OPEN_DEFAULTS.muted,
  bg = SCENE_OPEN_DEFAULTS.bg,
  duration = LANBEAM_SHOTS.open.duration,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();

  const vDraw = interpolate(frame, [0, 9], [100, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.3, 0, 0.2, 1),
  });
  const hDraw = interpolate(frame, [8, 18], [100, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.linear,
  });
  const crossFade = interpolate(frame, [22, 32], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });

  const markT = interpolate(frame, [7, 19], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.2, 0.7, 0.25, 1),
  });

  const perChar = 0.62;
  const kickStart = 22;
  const kickChars = Math.min(kicker.length, Math.floor(Math.max(0, frame - kickStart) / perChar));
  const kickDone = kickStart + kicker.length * perChar; // ~45.6f -> leaves >36f full stillness hold!
  const cursorOn = (() => {
    if (frame < kickStart) return false;
    if (frame < kickDone) return true;
    if (frame > duration - 10) return false;
    const b = frame - kickDone;
    return Math.floor(b / 3) % 2 === 0;
  })();

  const outStart = Math.max(50, duration - 8);
  const brandOut = interpolate(frame, [outStart, duration], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.4, 0, 0.5, 1),
  });
  const brandOpacity = 1 - brandOut;
  const groupY = -brandOut * 40;
  const groupScale = 1 - brandOut * 0.12;

  return (
    <AbsoluteFill
      style={{
        isolation: 'isolate',
        backgroundColor: bg,
        backgroundImage: `radial-gradient(980px 580px at 50% 44%, rgba(69,196,188,0.13), transparent 72%), linear-gradient(180deg, ${LB.obsidian0} 0%, ${bg} 56%, ${LB.obsidian2} 100%)`,
        justifyContent: 'center',
        alignItems: 'center',
      }}
    >
      <div
        style={{
          textAlign: 'center',
          opacity: brandOpacity,
          transform: `translateY(${groupY.toFixed(2)}px) scale(${groupScale.toFixed(4)})`,
        }}
      >
        {/* Crosshair drawn by an invisible beam pen */}
        <svg
          width={68}
          height={68}
          viewBox="0 0 64 64"
          style={{ display: 'block', margin: '0 auto 28px', opacity: crossFade }}
        >
          <line
            x1={32}
            y1={2}
            x2={32}
            y2={62}
            stroke={accent}
            strokeWidth={4.5}
            strokeLinecap="round"
            pathLength={100}
            strokeDasharray={100}
            strokeDashoffset={vDraw}
          />
          <line
            x1={2}
            y1={32}
            x2={62}
            y2={32}
            stroke={accent}
            strokeWidth={4.5}
            strokeLinecap="round"
            pathLength={100}
            strokeDasharray={100}
            strokeDashoffset={hDraw}
          />
        </svg>

        {/* Official LanBeam icon + glyph-by-glyph letterpress wordmark */}
        <div
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 32,
          }}
        >
          <div
            style={{
              opacity: markT,
              transform: `scale(${(1.45 - 0.45 * markT).toFixed(4)})`,
              filter: markT < 0.999 ? `blur(${((1 - markT) * 6).toFixed(2)}px)` : undefined,
            }}
          >
            <LanBeamMark size={124} ringColor="rgba(69,196,188,0.42)" />
          </div>

          <div
            style={{
              fontFamily: LB.sans,
              fontSize: wordmarkSize,
              fontWeight: 800,
              color: ink,
              letterSpacing: '-0.025em',
              lineHeight: 1,
              whiteSpace: 'pre',
              display: 'inline-flex',
              alignItems: 'flex-end',
            }}
          >
            {wordmark.split('').map((ch, i) => {
              const delay = 10 + i * 3;
              const t = interpolate(frame, [delay, delay + 12], [0, 1], {
                extrapolateLeft: 'clamp',
                extrapolateRight: 'clamp',
                easing: Easing.bezier(0.2, 0.7, 0.25, 1),
              });
              const glintCenter = delay + 12;
              const glint = interpolate(
                frame,
                [glintCenter - 4, glintCenter, glintCenter + 4],
                [0, 1, 0],
                { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' },
              );
              return (
                <span
                  key={i}
                  style={{
                    position: 'relative',
                    display: 'inline-block',
                    opacity: t,
                    transform: `scale(${(1.56 - 0.56 * t).toFixed(4)})`,
                    transformOrigin: 'center bottom',
                    filter: t < 0.999 ? `blur(${((1 - t) * 6).toFixed(2)}px)` : undefined,
                  }}
                >
                  {ch}
                  <span
                    style={{
                      position: 'absolute',
                      left: '50%',
                      bottom: -8,
                      transform: 'translateX(-50%)',
                      width: `${(glint * 100).toFixed(1)}%`,
                      height: 3,
                      background: accent,
                      opacity: glint,
                      borderRadius: 2,
                    }}
                  />
                </span>
              );
            })}
          </div>
        </div>

        {/* Mono kicker typewriter + beam block cursor */}
        <div
          style={{
            fontFamily: LB.mono,
            fontSize: kickerSize,
            fontWeight: 600,
            letterSpacing: '0.12em',
            color: muted,
            marginTop: 36,
            height: 44,
            display: 'flex',
            justifyContent: 'center',
            alignItems: 'center',
          }}
        >
          <span style={{ whiteSpace: 'pre' }}>{kicker.slice(0, kickChars)}</span>
          <span
            style={{
              display: 'inline-block',
              width: 16,
              height: 30,
              marginLeft: 6,
              borderRadius: 2,
              background: accent,
              opacity: cursorOn ? 0.9 : 0,
            }}
          />
        </div>
      </div>

      <Vignette strength={0.44} color="#040608" />
      <Grain opacity={0.055} blend="soft-light" />
    </AbsoluteFill>
  );
};
