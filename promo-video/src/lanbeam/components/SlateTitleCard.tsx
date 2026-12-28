// paper-title-card reskinned to LanBeam Precision Slate (supports light #eff1f4 & dark #111317 tones)
// Preserves exact tuned motion parameters from demos/typography/paper-title-card/PaperTitleCard.tsx:
// - Word delay = 4 + i*4, 9f bezier(0.2, 0.75, 0.3, 1), scale 1.28->1 + blur 7->0 + opacity
// - Exactly ONE accent word per card (C2)
// - Underline 16->34f scaleX 0->1 (220x6px)
// - Odometer DigitRoll finishes rolling well before fadeOut (duration - 8 -> duration)
// - Subline fontSize = 36px (>= 32px Q11 floor!)
import React from 'react';
import { AbsoluteFill, interpolate, useCurrentFrame, Easing } from 'remotion';
import { useLanBeamFonts } from '../fonts';
import { LB } from '../theme';

export type TitleWord = { text: string; accent?: boolean; br?: boolean };

export const parseTitleWords = (dsl: string): TitleWord[] => {
  const lines = dsl.split('\n');
  const out: TitleWord[] = [];
  lines.forEach((line, li) => {
    const tokens = line.trim().split(/\s+/).filter(Boolean);
    tokens.forEach((tok, ti) => {
      const isAccent = tok.startsWith('*') && tok.endsWith('*') && tok.length > 2;
      const clean = isAccent ? tok.slice(1, -1) : tok;
      out.push({
        text: clean,
        accent: isAccent,
        br: li < lines.length - 1 && ti === tokens.length - 1,
      });
    });
  });
  return out;
};

const DIGITS = '0123456789';

const DigitColumn: React.FC<{ ch: string; delay: number; lineH: number; color: string; fontSize: number }> = ({
  ch,
  delay,
  lineH,
  color,
  fontSize,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();
  if (ch < '0' || ch > '9') {
    return <span style={{ fontSize, lineHeight: `${lineH}px`, color, fontWeight: 800 }}>{ch}</span>;
  }
  const target = DIGITS.indexOf(ch);
  const t = interpolate(frame, [delay, delay + 20], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.25, 0.8, 0.25, 1),
  });
  const offset = (10 + target) * t * lineH;
  return (
    <span style={{ display: 'inline-block', height: lineH, overflow: 'hidden' }}>
      <span style={{ display: 'block', transform: `translateY(${(-offset).toFixed(2)}px)` }}>
        {(DIGITS + DIGITS).split('').map((d, j) => (
          <span
            key={j}
            style={{
              display: 'block',
              fontSize,
              fontWeight: 800,
              lineHeight: `${lineH}px`,
              color,
              fontVariantNumeric: 'tabular-nums',
            }}
          >
            {d}
          </span>
        ))}
      </span>
    </span>
  );
};

export const DigitRoll: React.FC<{ value: string; delay: number; color: string; fontSize?: number }> = ({
  value,
  delay,
  color,
  fontSize = 38,
}) => {
  const lineH = Math.round(fontSize * 1.16);
  return (
    <span style={{ display: 'inline-flex', overflow: 'hidden', height: lineH, verticalAlign: 'bottom' }}>
      {value.split('').map((c, i) => (
        <DigitColumn key={i} ch={c} delay={delay + i * 3} lineH={lineH} color={color} fontSize={fontSize} />
      ))}
    </span>
  );
};

export const TITLE_CARD_DEFAULTS = {
  fontSize: 108,
  subSize: 36,
  eyebrow: 'LANBEAM · OFFLINE LAN WORKBENCH',
  ink: LB.lightText,
  accent: LB.teal,
  muted: LB.lightMuted,
  bg: LB.lightBg,
};

export type SlateTitleCardProps = Partial<typeof TITLE_CARD_DEFAULTS> & {
  text?: string;
  words?: TitleWord[];
  sub?: string;
  subDigits?: string;
  dark?: boolean;
  duration?: number;
};

export const SlateTitleCard: React.FC<SlateTitleCardProps> = ({
  text,
  words: wordsProp,
  sub = '',
  subDigits = '',
  eyebrow = TITLE_CARD_DEFAULTS.eyebrow,
  dark = false,
  duration = 60,
  fontSize = TITLE_CARD_DEFAULTS.fontSize,
  subSize = TITLE_CARD_DEFAULTS.subSize,
  ink: inkProp,
  accent: accentProp,
  muted: mutedProp,
  bg: bgProp,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();
  const ink = inkProp ?? (dark ? LB.darkText : LB.lightText);
  const accent = accentProp ?? (dark ? LB.beam : LB.teal);
  const muted = mutedProp ?? (dark ? LB.darkMuted : LB.lightMuted);
  const bg = bgProp ?? (dark ? LB.darkBg : LB.lightBg);
  const words = wordsProp ?? parseTitleWords(text ?? '');

  const fadeOut = interpolate(frame, [Math.max(12, duration - 8), duration], [1, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });
  const underline = interpolate(frame, [16, 34], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
    easing: Easing.bezier(0.3, 0, 0.2, 1),
  });
  const subT = interpolate(frame, [10, 22], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });
  const eyeT = interpolate(frame, [0, 12], [0, 1], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });

  return (
    <AbsoluteFill
      style={{
        isolation: 'isolate',
        backgroundColor: bg,
        justifyContent: 'center',
        alignItems: 'center',
        opacity: fadeOut,
        backgroundImage: dark
          ? 'radial-gradient(1150px 720px at 50% 42%, rgba(69,196,188,0.11), transparent 68%)'
          : 'radial-gradient(1150px 760px at 50% 42%, rgba(255,255,255,0.94), transparent 68%)',
      }}
    >
      <div style={{ textAlign: 'center', maxWidth: 1640, padding: '0 60px' }}>
        {eyebrow ? (
          <div
            style={{
              display: 'inline-block',
              fontFamily: LB.mono,
              fontSize: 32,
              fontWeight: 700,
              letterSpacing: '0.12em',
              color: accent,
              background: dark ? 'rgba(69,196,188,0.12)' : 'rgba(13,98,104,0.10)',
              border: `1.5px solid ${dark ? 'rgba(69,196,188,0.30)' : 'rgba(13,98,104,0.24)'}`,
              padding: '8px 26px',
              borderRadius: 999,
              marginBottom: 38,
              opacity: eyeT,
              transform: `translateY(${((1 - eyeT) * 10).toFixed(2)}px)`,
            }}
          >
            {eyebrow}
          </div>
        ) : null}

        <div
          style={{
            fontFamily: LB.sans,
            fontSize,
            fontWeight: 800,
            lineHeight: 1.16,
            color: ink,
            letterSpacing: '-0.028em',
            display: 'flex',
            flexWrap: 'wrap',
            justifyContent: 'center',
            columnGap: '0.26em',
            rowGap: '0.08em',
          }}
        >
          {words.map((w, i) => {
            const delay = 4 + i * 4;
            const t = interpolate(frame, [delay, delay + 9], [0, 1], {
              extrapolateLeft: 'clamp',
              extrapolateRight: 'clamp',
              easing: Easing.bezier(0.2, 0.75, 0.3, 1),
            });
            return (
              <React.Fragment key={i}>
                <span
                  style={{
                    opacity: t,
                    transform: `scale(${(1.28 - 0.28 * t).toFixed(4)})`,
                    filter: t < 0.999 ? `blur(${((1 - t) * 7).toFixed(2)}px)` : undefined,
                    display: 'inline-block',
                    color: w.accent ? accent : undefined,
                  }}
                >
                  {w.text}
                </span>
                {w.br ? <span style={{ flexBasis: '100%', height: 0 }} /> : null}
              </React.Fragment>
            );
          })}
        </div>

        <div
          style={{
            height: 6,
            width: 228,
            margin: '40px auto 0',
            borderRadius: 3,
            background: accent,
            transform: `scaleX(${underline.toFixed(4)})`,
          }}
        />

        {(sub || subDigits) ? (
          <div
            style={{
              fontFamily: LB.mono,
              fontSize: subSize,
              fontWeight: 600,
              letterSpacing: '0.05em',
              color: muted,
              marginTop: 34,
              opacity: subT,
              display: 'flex',
              justifyContent: 'center',
              alignItems: 'baseline',
              gap: '0.45em',
            }}
          >
            {subDigits ? <DigitRoll value={subDigits} delay={10} color={accent} fontSize={subSize + 4} /> : null}
            <span>{sub}</span>
          </div>
        ) : null}
      </div>
    </AbsoluteFill>
  );
};
