// Q11-compliant screen-space narrative caption strip (58px >= 56px mobile legibility floor!)
// Zero backdrop-filter (honoring LanBeam's architectural anti-reference & Remotion perf guardrail).
import React from 'react';
import { interpolate, useCurrentFrame } from 'remotion';
import { useLanBeamFonts } from '../fonts';
import { LB } from '../theme';

export const CAPTION_DEFAULTS = {
  fontSize: 58,
  bottom: 48,
  color: '#f5f7fa',
  accent: LB.beam,
  bg: 'rgba(13, 16, 22, 0.90)',
};

export type CaptionPillProps = Partial<typeof CAPTION_DEFAULTS> & {
  text?: string;
  duration?: number;
};

export const CaptionPill: React.FC<CaptionPillProps> = ({
  text = '',
  duration = 90,
  bottom = CAPTION_DEFAULTS.bottom,
  fontSize = CAPTION_DEFAULTS.fontSize,
  color = CAPTION_DEFAULTS.color,
  accent = CAPTION_DEFAULTS.accent,
  bg = CAPTION_DEFAULTS.bg,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();
  const inT = interpolate(frame, [0, 9], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });
  const outT = interpolate(frame, [Math.max(10, duration - 9), Math.max(11, duration)], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });
  const op = inT * outT;
  if (!text || op <= 0.005) return null;

  return (
    <div
      style={{
        position: 'absolute',
        left: 0,
        right: 0,
        bottom,
        display: 'flex',
        justifyContent: 'center',
        pointerEvents: 'none',
        opacity: op,
        transform: `translateY(${((1 - inT) * 12).toFixed(2)}px)`,
      }}
    >
      <div
        style={{
          display: 'inline-flex',
          alignItems: 'center',
          gap: 18,
          padding: '13px 32px',
          borderRadius: 14,
          background: bg,
          border: '1.5px solid rgba(69, 196, 188, 0.34)',
          boxShadow: '0 14px 36px rgba(6, 8, 12, 0.45)',
          maxWidth: 1760,
        }}
      >
        <span
          style={{
            width: 14,
            height: 14,
            borderRadius: 3,
            background: accent,
            flexShrink: 0,
          }}
        />
        <span
          style={{
            fontFamily: LB.sans,
            fontSize,
            fontWeight: 700,
            lineHeight: 1.16,
            letterSpacing: '-0.015em',
            color,
            whiteSpace: 'nowrap',
          }}
        >
          {text}
        </span>
      </div>
    </div>
  );
};
