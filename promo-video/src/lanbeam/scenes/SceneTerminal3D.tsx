// S9 — terminal-3d (206f)
// Exact motion recipe from demos/camera/terminal-3d/Terminal3D.tsx:
// - 3 crisp 1:1 rasterized 1200x620 terminal windows in 3D space (Q2 zero upscale blur; Q11 cmd 48px / out 35px >= 32px!)
// - Inverse-pose camera flight across 2 intervals ([52, 78] and [124, 150]) with `sin(pi * u^0.85) * 1250px` pull-back arc
//   revealing all 3 stations simultaneously + directional `SpeedBlur` strictly during flight
// - Perspective SVG floor grid projected via identical `project(cam, p)` math + backlight & floor pool + 540px step numbers
// - Typing starts strictly AFTER arrival (`TYPE_AT = [6, 80, 152]`), deterministic human jitter, braille spinner -> ✓
// - Single hero glow in the entire shot on Station 03 `● LAN READY  6.2 MiB · ZERO CLOUD` (Q4!), holding f174..206 (>1.0s R1!)
import React from 'react';
import { AbsoluteFill, useCurrentFrame } from 'remotion';
import { DustField, EASE, Grain, SpeedBlur, Vignette, alpha, detHash, mix, ramp } from '../lib/Polish';
import { useLanBeamFonts } from '../fonts';
import { LB } from '../theme';

export const SCENE_CLI_DEFAULTS = {
  cmd1: 'lanbeam --cli ./ReleaseKit -p 7010',
  cmd2: 'curl -T release.zip 192.168.1.18:7010/api/upload/raw',
  cmd3: 'lanbeam --version',
  readyBadge: 'LAN READY',
  readyText: '6.2 MiB · ZERO CLOUD',
  accent: LB.beam,
};

export type SceneTerminal3DProps = Partial<typeof SCENE_CLI_DEFAULTS> & {
  duration?: number;
};

const W = 1280;
const H = 620;
const PERSP = 1800;
const FLOOR_Y = 500;

type Pose = { x: number; y: number; z: number; ry: number };
const POSES: Pose[] = [
  { x: -1500, y: -24, z: -220, ry: 22 },
  { x: 0, y: 24, z: 250, ry: -14 },
  { x: 1520, y: -32, z: -160, ry: 24 },
];
const VIEW = [8, -8, 9];
const TILT = -4;

const FLY = [
  [52, 76],
  [130, 154],
] as const;
const TYPE_AT = [4, 78, 155];
const PULL_PEAK = 1250;

const camAt = (f: number) => {
  let s = 0;
  let pull = 240 * (1 - ramp(f, 0, 20, EASE.out));
  FLY.forEach(([a, b], i) => {
    const u = ramp(f, a, b - a, EASE.swift);
    s += u;
    const raw = Math.min(1, Math.max(0, (f - a) / (b - a)));
    pull += Math.sin(Math.PI * Math.pow(raw, 0.85)) * PULL_PEAK * (i === 0 ? 1 : 1.05);
  });
  pull -= 34 * ramp(f, 176, 30, EASE.smooth);
  const i0 = Math.min(1, Math.floor(s));
  const k = s - i0;
  const a = POSES[i0];
  const b = POSES[i0 + 1];
  const pose: Pose = {
    x: mix(a.x, b.x, k),
    y: mix(a.y, b.y, k),
    z: mix(a.z, b.z, k),
    ry: mix(a.ry, b.ry, k),
  };
  const view = mix(VIEW[i0], VIEW[i0 + 1], k);
  return { s, pull, pose, yaw: view - pose.ry };
};

const project = (cam: ReturnType<typeof camAt>, p: [number, number, number]) => {
  const x0 = p[0] - cam.pose.x;
  const y0 = p[1] - cam.pose.y;
  const z0 = p[2] - cam.pose.z;
  const ty = (cam.yaw * Math.PI) / 180;
  const tx = (TILT * Math.PI) / 180;
  const x1 = x0 * Math.cos(ty) + z0 * Math.sin(ty);
  const z1 = -x0 * Math.sin(ty) + z0 * Math.cos(ty);
  const y2 = y0 * Math.cos(tx) - z1 * Math.sin(tx);
  const z2 = y0 * Math.sin(tx) + z1 * Math.cos(tx) - cam.pull;
  return { x: x1, y: y2, z: z2 };
};

const toScreen = (q: { x: number; y: number; z: number }) => {
  const k = PERSP / (PERSP - q.z);
  return { x: 960 + q.x * k, y: 540 + q.y * k, k };
};

const FloorGrid: React.FC<{ cam: ReturnType<typeof camAt>; accent: string }> = ({ cam, accent }) => {
  const segs: React.ReactNode[] = [];
  const CELL = 240;
  const near = PERSP - 120;
  const line = (a: [number, number, number], b: [number, number, number], key: string) => {
    const N = 8;
    for (let j = 0; j < N; j++) {
      const pa = project(cam, [mix(a[0], b[0], j / N), a[1], mix(a[2], b[2], j / N)]);
      const pb = project(cam, [mix(a[0], b[0], (j + 1) / N), a[1], mix(a[2], b[2], (j + 1) / N)]);
      if (pa.z > near || pb.z > near) continue;
      const depth = PERSP - (pa.z + pb.z) / 2;
      const op = Math.max(0, Math.min(1, 1.25 - depth / 4200));
      if (op < 0.02) continue;
      const sa = toScreen(pa);
      const sb = toScreen(pb);
      segs.push(<line key={`${key}${j}`} x1={sa.x} y1={sa.y} x2={sb.x} y2={sb.y} strokeOpacity={op * op} />);
    }
  };
  for (let i = -14; i <= 14; i++) line([i * CELL, FLOOR_Y, -3600], [i * CELL, FLOOR_Y, 2400], `c${i}`);
  for (let j = -15; j <= 10; j++) line([-3400, FLOOR_Y, j * CELL], [3400, FLOOR_Y, j * CELL], `r${j}`);
  return (
    <svg width={1920} height={1080} style={{ position: 'absolute', inset: 0, pointerEvents: 'none' }}>
      <g stroke={alpha(accent, 0.30)} strokeWidth={1.4}>
        {segs}
      </g>
    </svg>
  );
};

const charTimes = (cmd: string, seed: number, maxDur = 16) => {
  const raw: number[] = [];
  let t = 0;
  for (let k = 0; k < cmd.length; k++) {
    raw.push(t);
    const c = cmd[k];
    t += 0.36 + detHash(seed * 31 + k) * 0.34 + (c === ' ' ? 0.25 : 0);
  }
  const scale = t > maxDur ? maxDur / t : 1;
  return { out: raw.map((v) => v * scale), end: t * scale };
};

const SPIN = ['⠋', '⠙', '⠹', '⠸', '⠼', '⠴', '⠦', '⠧', '⠇', '⠏'];

export const SceneTerminal3D: React.FC<SceneTerminal3DProps> = ({
  cmd1 = SCENE_CLI_DEFAULTS.cmd1,
  cmd2 = SCENE_CLI_DEFAULTS.cmd2,
  cmd3 = SCENE_CLI_DEFAULTS.cmd3,
  readyBadge = SCENE_CLI_DEFAULTS.readyBadge,
  readyText = SCENE_CLI_DEFAULTS.readyText,
  accent = SCENE_CLI_DEFAULTS.accent,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();
  const cam = camAt(frame);
  const v = cam.pose;

  const a = camAt(frame - 0.5);
  const b = camAt(frame + 0.5);
  const kS = PERSP / (PERSP + cam.pull);
  const vx = -(b.pose.x - a.pose.x) * kS;
  const vy = -(b.pose.y - a.pose.y) * kS;

  type TermLine = {
    at: number;
    key: string;
    val: string;
    ok?: boolean;
    progress?: boolean;
    big?: boolean;
  };
  const wins: { step: string; name: string; path: string; cmd: string; maxTypeDur: number; lines: TermLine[] }[] = [
    {
      step: '01',
      name: 'cli-share',
      path: '~/ReleaseKit — pwsh',
      cmd: cmd1,
      maxTypeDur: 15,
      lines: [
        { at: 0, key: 'listen   ', val: 'http://192.168.1.18:7010 (LAN private only)' },
        { at: 3, key: 'isolate  ', val: 'host loopback + 32-byte random token' },
        { at: 6, key: 'guard    ', val: 'SafeResolve root + CSP preview sandbox' },
        { at: 9, key: 'ready    ', val: 'terminal QR & SSE hub active', ok: true },
      ],
    },
    {
      step: '02',
      name: 'curl-stream',
      path: '~/ci-runner — bash',
      cmd: cmd2,
      maxTypeDur: 16,
      lines: [
        { at: 0, progress: true, key: '', val: '' },
        { at: 4, key: 'stream   ', val: 'PUT /api/upload/raw · 256 KB buffer' },
        { at: 7, key: 'safety   ', val: 'zero timeout + atomic temp cleanup' },
        { at: 10, key: 'saved    ', val: 'received/release.zip · auto-rename ready', ok: true },
      ],
    },
    {
      step: '03',
      name: 'zero-cgo',
      path: '~/lan-beam — go',
      cmd: cmd3,
      maxTypeDur: 8.5,
      lines: [
        { at: 0, key: 'targets  ', val: 'Windows · macOS · Linux (x64 / arm64)' },
        { at: 2.5, key: 'locales  ', val: '简体中文 · 日本語 · English' },
        { at: 5, key: 'memory   ', val: 'CGO_ENABLED=0 · GOMEMLIMIT=32MiB' },
        { at: 8, big: true, key: '', val: '' },
      ],
    },
  ];

  const typing = wins.map((w, i) => charTimes(w.cmd, i + 3, w.maxTypeDur));

  const world = `translateZ(${(-cam.pull).toFixed(2)}px) rotateX(${TILT}deg) rotateY(${cam.yaw.toFixed(3)}deg) translate3d(${(-v.x).toFixed(2)}px,${(-v.y).toFixed(2)}px,${(-v.z).toFixed(2)}px)`;

  return (
    <AbsoluteFill
      style={{
        isolation: 'isolate',
        transform: 'translate(0px, 0px) scale(1)',
        backgroundColor: LB.obsidian2,
        backgroundImage: `radial-gradient(960px 580px at 42% 18%, rgba(69,196,188,0.14), transparent 72%), linear-gradient(180deg, ${LB.obsidian0} 0%, ${LB.obsidian1} 54%, ${LB.obsidian2} 100%)`,
      }}
    >
      <FloorGrid cam={cam} accent={accent} />

      {/* Backlights & floor reflection pools under active station */}
      {[0, 1, 2].map((i) => {
        const on = Math.max(0, 1 - Math.abs(cam.s - i));
        if (on < 0.02) return null;
        const p = POSES[i];
        const qFloor = project(cam, [p.x, FLOOR_Y, p.z]);
        const qBack = project(cam, [p.x, p.y - 50, p.z - 280]);
        const sf = qFloor.z <= PERSP - 200 ? toScreen(qFloor) : null;
        const sb = qBack.z <= PERSP - 200 ? toScreen(qBack) : null;
        return (
          <React.Fragment key={i}>
            {sb ? (
              <div
                style={{
                  position: 'absolute',
                  left: sb.x - 1150 * sb.k,
                  top: sb.y - 580 * sb.k,
                  width: 2300 * sb.k,
                  height: 1160 * sb.k,
                  borderRadius: '50%',
                  background: `radial-gradient(ellipse 50% 50% at 50% 50%, ${alpha(accent, 0.20 * on)} 0%, transparent 72%)`,
                  pointerEvents: 'none',
                }}
              />
            ) : null}
            {sf ? (
              <div
                style={{
                  position: 'absolute',
                  left: sf.x - 720 * sf.k,
                  top: sf.y - 120 * sf.k,
                  width: 1440 * sf.k,
                  height: 240 * sf.k,
                  borderRadius: '50%',
                  background: `radial-gradient(ellipse 50% 50% at 50% 50%, ${alpha(accent, 0.24 * on)} 0%, transparent 72%)`,
                  pointerEvents: 'none',
                }}
              />
            ) : null}
          </React.Fragment>
        );
      })}

      <DustField count={26} seed={5} color={accent} opacity={0.4} />

      <SpeedBlur vx={vx} vy={vy} amount={0.13} max={10}>
        <div style={{ position: 'absolute', inset: 0, perspective: PERSP, overflow: 'hidden' }}>
          <div
            style={{
              position: 'absolute',
              left: 960,
              top: 506,
              width: 0,
              height: 0,
              transformStyle: 'preserve-3d',
              transform: world,
            }}
          >
            {POSES.map((p, i) => {
              const wide = Math.min(1, Math.max(0, cam.pull / PULL_PEAK));
              const focus = Math.min(1, Math.max(0, 1 - Math.abs(cam.s - i) * 1.25) + wide * 0.45);
              const blur = (1 - focus) * 2.8;
              const w = wins[i];
              const t0 = TYPE_AT[i];
              const tf = frame - t0;
              const nChars = typing[i].out.filter((x) => x <= tf).length;
              const isTyping = tf >= 0 && nChars < w.cmd.length;
              const enterAt = t0 + typing[i].end + 2;
              const caretOn =
                isTyping || Math.floor((frame - (tf < 0 ? 0 : t0 + typing[i].end)) / 8) % 2 === 0;
              const out0 = enterAt + 2;

              return (
                <React.Fragment key={i}>
                  {/* Giant 520px outlined parallax step number behind terminal */}
                  <div
                    style={{
                      position: 'absolute',
                      left: -W / 2 - 110,
                      top: -H / 2 - 245,
                      whiteSpace: 'nowrap',
                      transform: `translate3d(${p.x}px,${p.y}px,${p.z - 360}px) rotateY(${p.ry}deg)`,
                      fontFamily: LB.sans,
                      fontSize: 520,
                      fontWeight: 800,
                      lineHeight: 1,
                      letterSpacing: '-0.05em',
                      color: 'transparent',
                      WebkitTextStroke: `2px ${alpha(accent, 0.08 + 0.28 * focus)}`,
                    }}
                  >
                    {w.step}
                  </div>

                  {/* 1:1 Hi-Res Terminal Window */}
                  <div
                    style={{
                      position: 'absolute',
                      left: -W / 2,
                      top: -H / 2,
                      width: W,
                      height: H,
                      transform: `translate3d(${p.x}px,${p.y}px,${p.z}px) rotateY(${p.ry}deg)`,
                      borderRadius: 22,
                      boxShadow: `0 50px 120px rgba(0,0,0,0.75), 0 0 0 1.5px ${alpha(accent, 0.18 + 0.18 * focus)}`,
                      filter:
                        blur > 0.3
                          ? `blur(${blur.toFixed(2)}px) brightness(${(0.64 + 0.36 * focus).toFixed(3)})`
                          : undefined,
                      opacity: 0.74 + 0.26 * focus,
                      background: 'linear-gradient(180deg, #191f28 0%, #12161d 36%, #0c0f15 100%)',
                      fontFamily: LB.mono,
                      overflow: 'hidden',
                    }}
                  >
                    {/* Title bar */}
                    <div
                      style={{
                        height: 70,
                        display: 'flex',
                        alignItems: 'center',
                        padding: '0 30px',
                        gap: 14,
                        borderBottom: '1.5px solid rgba(69,196,188,0.14)',
                        background: 'rgba(255,255,255,0.03)',
                      }}
                    >
                      {[0, 1, 2].map((k) => (
                        <div
                          key={k}
                          style={{
                            width: 15,
                            height: 15,
                            borderRadius: 8,
                            background: 'rgba(241,239,234,0.18)',
                          }}
                        />
                      ))}
                      <div style={{ marginLeft: 18, fontSize: 26, fontWeight: 800, color: accent }}>
                        {w.step}
                      </div>
                      <div style={{ fontSize: 26, fontWeight: 600, color: LB.darkMuted }}>
                        {w.name}
                      </div>
                      <div style={{ marginLeft: 'auto', fontSize: 24, color: LB.darkSubtle }}>
                        {w.path}
                      </div>
                    </div>

                    {/* Command prompt line (tightly attached block cursor; >= 35px Q11!) */}
                    <div
                      style={{
                        position: 'absolute',
                        left: 44,
                        top: 112,
                        fontSize: w.cmd.length > 42 ? 35 : 42,
                        fontWeight: 700,
                        color: LB.darkText,
                        whiteSpace: 'pre',
                        lineHeight: 1,
                      }}
                    >
                      <span style={{ color: accent }}>❯ </span>
                      {w.cmd.slice(0, Math.max(0, nChars))}
                      {frame < enterAt + 1 ? (
                        <span
                          style={{
                            display: 'inline-block',
                            width: '0.56em',
                            height: '1.06em',
                            marginLeft: 4,
                            verticalAlign: '-0.15em',
                            borderRadius: 3,
                            background: accent,
                            opacity: caretOn ? 0.95 : 0,
                          }}
                        />
                      ) : null}
                    </div>

                    {/* Fast terminal output lines (>= 34px Q11!) */}
                    <div style={{ position: 'absolute', left: 48, right: 48, top: 204 }}>
                      {w.lines.map((ln, k) => {
                        const pLine = ramp(frame, out0 + ln.at, 6, EASE.snappy);
                        if (pLine <= 0) return null;
                        const lt = frame - (out0 + ln.at);
                        const rowStyle: React.CSSProperties = {
                          position: 'absolute',
                          left: 0,
                          top: k * 72,
                          fontSize: 34,
                          fontWeight: 600,
                          whiteSpace: 'pre',
                          lineHeight: 1,
                          opacity: Math.min(1, pLine * 1.8),
                          transform: `translateX(${((1 - pLine) * -10).toFixed(2)}px)`,
                        };

                        if (ln.progress) {
                          const c = ramp(frame, out0, 13, EASE.out);
                          const N = 22;
                          return (
                            <div
                              key={k}
                              style={{ ...rowStyle, display: 'flex', alignItems: 'center', gap: 20 }}
                            >
                              <div style={{ display: 'flex', gap: 5 }}>
                                {Array.from({ length: N }, (_, j) => (
                                  <div
                                    key={j}
                                    style={{
                                      width: 18,
                                      height: 32,
                                      borderRadius: 3,
                                      background:
                                        j < Math.round(c * N) ? accent : 'rgba(241,239,234,0.12)',
                                    }}
                                  />
                                ))}
                              </div>
                              <span style={{ color: accent, fontVariantNumeric: 'tabular-nums' }}>
                                {`${String(Math.round(c * 100)).padStart(3, ' ')}%`}
                              </span>
                              <span style={{ color: LB.darkMuted }}>86.4 MB/s</span>
                            </div>
                          );
                        }

                        if (ln.big) {
                          const pop = ramp(frame, out0 + ln.at, 14, EASE.overshoot);
                          const g = ramp(frame, out0 + ln.at, 22, EASE.out);
                          return (
                            <div
                              key={k}
                              style={{
                                ...rowStyle,
                                top: k * 72 + 12,
                                display: 'flex',
                                alignItems: 'center',
                                gap: 24,
                                transform: `translateX(${((1 - pLine) * -10).toFixed(2)}px) scale(${mix(0.94, 1, pop).toFixed(4)})`,
                                transformOrigin: 'left center',
                              }}
                            >
                              <div
                                style={{
                                  display: 'flex',
                                  alignItems: 'center',
                                  gap: 12,
                                  height: 56,
                                  padding: '0 22px',
                                  borderRadius: 12,
                                  background: accent,
                                  color: '#071113',
                                  fontSize: 32,
                                  fontWeight: 800,
                                  letterSpacing: '0.06em',
                                  boxShadow: `0 0 ${(36 * g).toFixed(1)}px ${alpha(accent, 0.45 * g)}`,
                                }}
                              >
                                <div
                                  style={{
                                    width: 13,
                                    height: 13,
                                    borderRadius: 7,
                                    background: '#071113',
                                  }}
                                />
                                {readyBadge}
                              </div>
                              <span
                                style={{
                                  fontSize: 44,
                                  fontWeight: 800,
                                  color: accent,
                                  letterSpacing: '-0.01em',
                                  textShadow: `0 0 ${(22 * g).toFixed(1)}px ${alpha(accent, 0.45 * g)}`,
                                }}
                              >
                                {readyText}
                              </span>
                            </div>
                          );
                        }

                        const done = ln.ok || lt > 5;
                        return (
                          <div key={k} style={rowStyle}>
                            <span
                              style={{
                                display: 'inline-block',
                                width: '1.6em',
                                color: done ? LB.successDark : LB.darkMuted,
                              }}
                            >
                              {done ? '✓' : SPIN[Math.floor(Math.max(0, lt) * 1.5) % SPIN.length]}
                            </span>
                            <span style={{ color: LB.darkSubtle }}>{ln.key}</span>
                            <span style={{ color: ln.ok ? accent : LB.darkText }}>{ln.val}</span>
                          </div>
                        );
                      })}
                    </div>
                  </div>
                </React.Fragment>
              );
            })}
          </div>
        </div>
      </SpeedBlur>

      <Vignette strength={0.45} color="#040608" />
      <Grain opacity={0.05} blend="soft-light" />
    </AbsoluteFill>
  );
};
