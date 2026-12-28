// S2 — spotlight-hero-card (178f)
// Exact motion recipe adapted from demos/opening/spotlight-hero-card/SpotlightHeroCard.tsx:
// - Real 2x full-page Host Workbench (`host-light-full.png`) dimmed to ~10% theater darkness
// - Lamp switch-on push (f1->6), spotlight pool roams 3 stops across Stream -> Directory -> locks onto Persistent QR Pairing Dock (`#host-qr-panel`) at f34
// - Oblique 3D push-in (f40->58, zoom 0.84 -> 2.12, rotY -22deg, rotX 5deg) via CSS layout-scale `zoom` + 4x `qr-panel-4x.png` crossfade (Q2 razor-sharp text!)
// - Card rises (f56->66 overshoot) -> hover bob -> 2-lap `#45C4BC` rounded-rect beam scan (lap1 fast/bright 68->82, lap2 slower/subtle 88->108, Q4 single hero!)
// - 3D page-space floating callout on identical NoteCam above darkness layer (`免装客户端 / 同 Wi-Fi 扫码即连`, C3!)
// - Reseats cleanly into exact `layout.qrPanel` slot at f146 (= global f236, b16 active drum drop!) + full 32f (>1.0s) true stillness hold (R1/Q9)!
import React from 'react';
import { AbsoluteFill, Img, interpolate, staticFile, useCurrentFrame, Easing } from 'remotion';
import { PageCam, CamKey2D, camStateAt } from '../lib/PageCam';
import { useLanBeamFonts } from '../fonts';
import { DustField, EASE, Grain, alpha, ramp } from '../lib/Polish';
import layout from '../live-layout.json';
import { LB } from '../theme';
import { LANBEAM_SHOTS } from '../timeline';

export const SCENE_HERO_DEFAULTS = {
  noteLine1: '免装客户端',
  noteLine2: '同 Wi-Fi 扫码即连',
  noteSize: 42, // At zoom 2.12 => ~89px effective height on 1080p!
  accent: LB.beam,
  patchBg: '#eff1f4',
};

export type SceneSpotlightHeroProps = Partial<typeof SCENE_HERO_DEFAULTS> & {
  duration?: number;
};

const PAGE_H = layout.pageH;
// QR Pairing Dock sits at { x: 1636, y: 92, w: 284, h: 988 }; active QR + URL + PIN + HTTPS box spans y 92..620
const CARD = {
  x: layout.qrPanel.x,
  y: layout.qrPanel.y,
  w: layout.qrPanel.w,
  h: layout.qrPanel.h,
};
const ACTIVE_H = 528; // visual QR + URL + PIN + HTTPS active content region for tighter spotlight hole
const RADIUS = 10;

const LOCK = 34;
const PUSH0 = 40;
const PUSH1 = 58;
const RISE0 = 56;
const RISE1 = 66;
const RESEAT0 = 128;
const LAND = 146; // Leaves 146..178 = 32f (>1.0s) true locked stillness hold!

const PUSH_EASE = Easing.bezier(0.35, 0, 0.2, 1);
const POP_EASE = Easing.bezier(0.2, 1.25, 0.3, 1);
const RESEAT_EASE = Easing.bezier(0.4, 0, 0.3, 1.05);
const clampOpt = { extrapolateLeft: 'clamp', extrapolateRight: 'clamp' } as const;

export const SceneSpotlightHero: React.FC<SceneSpotlightHeroProps> = ({
  noteLine1 = SCENE_HERO_DEFAULTS.noteLine1,
  noteLine2 = SCENE_HERO_DEFAULTS.noteLine2,
  noteSize = SCENE_HERO_DEFAULTS.noteSize,
  accent = SCENE_HERO_DEFAULTS.accent,
  patchBg = SCENE_HERO_DEFAULTS.patchBg,
  duration = LANBEAM_SHOTS.hero.duration,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();

  const camKeys: CamKey2D[] = [
    { frame: 0, cx: 960, cy: 540, zoom: 0.86, rotX: 0, rotY: 0, rotZ: 0, persp: 1300 },
    { frame: PUSH0, cx: 960, cy: 540, zoom: 0.86, rotX: 0, rotY: 0, rotZ: 0, persp: 1300 },
    { frame: PUSH1, cx: 1626, cy: 332, zoom: 1.98, rotX: 5, rotY: -22, rotZ: -1.2, persp: 1300 },
    { frame: duration, cx: 1626, cy: 332, zoom: 1.98, rotX: 5, rotY: -22, rotZ: -1.2, persp: 1300 },
  ];

  // Lamp switch-on push
  const lamp = interpolate(frame, [1, 3, 4, 6], [0, 1, 0.62, 1], clampOpt);

  // Spotlight roams 3 stops (Stream -> Directory -> Topbar -> locks onto QR Panel on right)
  const ST = [4, 10, 13, 19, 22, 28, LOCK, PUSH1];
  const spotX = interpolate(frame, ST, [22, 22, 54, 54, 68, 68, 88, 68], {
    ...clampOpt,
    easing: EASE.smooth,
  });
  const spotY = interpolate(frame, ST, [38, 38, 44, 44, 24, 24, 38, 48], {
    ...clampOpt,
    easing: EASE.smooth,
  });
  const poolBase = interpolate(frame, [22, LOCK, PUSH1], [420, 320, 480], {
    ...clampOpt,
    easing: EASE.swift,
  });
  const pulse = interpolate(frame, [LOCK, LOCK + 4, LOCK + 10], [0, 0.06, 0], clampOpt);
  const holdBreath = 1 + 0.012 * Math.sin((frame - LAND) / 14) * ramp(frame, LAND, 20, EASE.out);
  const poolRx = poolBase * (1 + pulse) * holdBreath;
  const poolRy = poolBase * 0.92 * (1 + pulse) * holdBreath;
  const dark = interpolate(frame, [0, LOCK, PUSH1], [0.89, 0.92, 0.94], clampOpt);

  const cardLight = ramp(frame, LOCK + 4, PUSH1 - LOCK - 4, EASE.smooth);

  // Hero QR Dock rise -> hover bob -> reseat
  const rise = interpolate(frame, [RISE0, RISE1], [0, 1], { ...clampOpt, easing: POP_EASE });
  const reseat = interpolate(frame, [RESEAT0, LAND], [0, 1], { ...clampOpt, easing: RESEAT_EASE });
  const lift = rise * (1 - reseat);
  const bob = Math.sin(((frame - RISE1) / 40) * Math.PI * 2) * 4 * lift;
  const z = 96 * lift + bob;
  const landed = frame >= LAND;
  const press = interpolate(frame, [LAND - 4, LAND - 1, LAND], [1, 0.996, 1], clampOpt);
  const shadow = `${(-12 * lift).toFixed(1)}px ${(12 * lift).toFixed(1)}px ${(14 + 14 * lift).toFixed(1)}px rgba(4,8,12,${(0.36 * lift).toFixed(3)}), ${(-34 * lift).toFixed(1)}px ${(44 * lift).toFixed(1)}px ${(84 * lift).toFixed(1)}px rgba(4,8,12,${(0.46 * lift).toFixed(3)})`;

  const slotVis = Math.min(1, rise * 2) * (1 - reseat);
  const landPulse = interpolate(frame, [LAND - 4, LAND, LAND + 14], [0, 1, 0], clampOpt);
  const slotEdge = Math.min(1, 0.45 * (1 - reseat)) + landPulse * 0.5;

  // 2-lap border beam around the active QR card region (clipped cleanly to card shape)
  const beam1Prog = interpolate(frame, [68, 82], [0, 1], { ...clampOpt, easing: EASE.linear });
  const beam1On = frame >= 67 && frame <= 83;
  const beam2Prog = interpolate(frame, [88, 108], [0, 1], { ...clampOpt, easing: EASE.swift });
  const beam2On = frame >= 87 && frame <= 109;
  const beamTrail = interpolate(frame, [108, 122], [0.42, 0], clampOpt);
  const bw = CARD.w + 4;
  const bh = ACTIVE_H + 4;

  const hiresIn = interpolate(frame, [PUSH0, PUSH0 + 6], [0, 1], clampOpt);

  // 3D Page-space floating annotation on left of QR panel (C3)
  const noteIn = ramp(frame, 70, 14, EASE.out);
  const noteSettle = interpolate(frame, [RESEAT0 - 4, LAND], [0, 1], { ...clampOpt, easing: RESEAT_EASE });
  const noteZ = 4 + (82 + Math.sin(((frame - 70) / 44) * Math.PI * 2) * 3) * (1 - noteSettle);
  const hl = ramp(frame, 84, 12, EASE.swift);

  // Volumetric beam cone from upper-left/right lamp source
  const px = (spotX / 100) * 1920;
  const py = (spotY / 100) * 1080;
  const sx = px + 340;
  const sy = -700;
  const coneW = poolRx * 0.58;
  const cone = `${sx - 26}px ${sy}px, ${sx + 26}px ${sy}px, ${px + coneW}px ${py}px, ${px - coneW}px ${py}px`;

  const camNow = camStateAt(frame, camKeys, PUSH_EASE);

  return (
    <AbsoluteFill style={{ isolation: 'isolate', backgroundColor: LB.obsidian2 }}>
      <PageCam src="textures/live/host-light-full.png" pageH={PAGE_H} keys={camKeys} ease={PUSH_EASE} bg={LB.obsidian1}>
        {/* Page-space card-shaped theater mask (keeps QR panel crisp 100% native contrast, dims rest of page) */}
        {cardLight > 0.001 ? (
          <svg
            width={1920}
            height={PAGE_H}
            style={{
              position: 'absolute',
              left: 0,
              top: 0,
              transform: 'translateZ(1px)',
              opacity: cardLight,
              pointerEvents: 'none',
            }}
          >
            <defs>
              <filter id="lb-shc-tight" x="-50%" y="-50%" width="200%" height="200%">
                <feGaussianBlur stdDeviation="20" />
              </filter>
              <filter id="lb-shc-wide" x="-100%" y="-100%" width="300%" height="300%">
                <feGaussianBlur stdDeviation="56" />
              </filter>
              <mask id="lb-shc-hole" maskUnits="userSpaceOnUse" x={0} y={0} width={1920} height={PAGE_H}>
                <rect x={0} y={0} width={1920} height={PAGE_H} fill="white" />
                <rect
                  x={CARD.x - 56}
                  y={CARD.y - 44}
                  width={CARD.w + 112}
                  height={ACTIVE_H + 100}
                  rx={54}
                  fill="#242830"
                  filter="url(#lb-shc-wide)"
                />
                <rect
                  x={CARD.x - 12}
                  y={CARD.y - 12}
                  width={CARD.w + 24}
                  height={ACTIVE_H + 24}
                  rx={RADIUS + 12}
                  fill="black"
                  filter="url(#lb-shc-tight)"
                />
              </mask>
            </defs>
            <rect
              x={0}
              y={0}
              width={1920}
              height={PAGE_H}
              fill="rgb(10,13,18)"
              fillOpacity={Math.min(0.96, 0.92 * holdBreath)}
              mask="url(#lb-shc-hole)"
            />
          </svg>
        ) : null}

        <div style={{ transformStyle: 'preserve-3d' }}>
          {/* Empty slot patch + landing pulse */}
          {slotVis > 0.02 || landPulse > 0.02 ? (
            <div
              style={{
                position: 'absolute',
                left: CARD.x - 1,
                top: CARD.y - 1,
                width: CARD.w + 2,
                height: CARD.h + 2,
                transform: 'translateZ(1.5px)',
                background: slotVis > 0.02 ? patchBg : 'transparent',
                borderRadius: RADIUS,
                opacity: Math.max(slotVis, landPulse),
              }}
            >
              <div
                style={{
                  position: 'absolute',
                  left: 0,
                  top: 0,
                  width: CARD.w + 2,
                  height: ACTIVE_H + 2,
                  borderRadius: RADIUS,
                  border: `1.5px solid ${accent}`,
                  opacity: slotEdge,
                  boxShadow:
                    landPulse > 0.02 ? `0 0 ${(24 * landPulse).toFixed(1)}px ${alpha(accent, 0.85)}` : undefined,
                }}
              />
            </div>
          ) : null}

          {/* Floating Hero QR Pairing Dock (with 4x hires cutout crossfade for razor-sharp QR & text) */}
          <div
            style={{
              position: 'absolute',
              left: CARD.x,
              top: CARD.y,
              width: CARD.w,
              height: CARD.h,
              transform: `translateZ(${(z + 2).toFixed(2)}px) scale(${press.toFixed(4)})`,
              transformOrigin: 'center 260px',
              transformStyle: 'preserve-3d',
            }}
          >
            <div
              style={{
                position: 'absolute',
                inset: 0,
                borderRadius: RADIUS,
                overflow: 'hidden',
                boxShadow: landed ? 'none' : shadow,
              }}
            >
              <Img
                src={staticFile('textures/live/qr-panel.png')}
                style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', display: 'block' }}
              />
              <Img
                src={staticFile('textures/live/qr-panel-4x.png')}
                style={{
                  position: 'absolute',
                  inset: 0,
                  width: '100%',
                  height: '100%',
                  display: 'block',
                  opacity: hiresIn,
                }}
              />
              {/* Subtle directional key-light sheen clipped strictly inside borderRadius (Q4) */}
              <div
                style={{
                  position: 'absolute',
                  inset: 0,
                  background:
                    'linear-gradient(195deg, rgba(220,252,250,0.22) 0%, rgba(220,252,250,0) 42%, rgba(8,12,18,0.06) 100%)',
                  opacity: lift,
                  pointerEvents: 'none',
                }}
              />
            </div>

            <div
              style={{
                position: 'absolute',
                left: 0,
                top: 0,
                width: CARD.w,
                height: ACTIVE_H,
                borderRadius: RADIUS,
                boxShadow: `inset 0 0 0 1px rgba(255,255,255,${(0.75 * lift).toFixed(3)}), 0 0 0 1.5px rgba(98,212,205,${(0.68 * cardLight).toFixed(3)}), 0 0 38px rgba(69,196,188,${(0.20 * cardLight).toFixed(3)})`,
                pointerEvents: 'none',
              }}
            />

            {/* Two-lap contour beam around active QR region */}
            {(beam1On || beam2On) && lift > 0.4 ? (
              <svg
                width={bw}
                height={bh}
                viewBox={`0 0 ${bw} ${bh}`}
                style={{
                  position: 'absolute',
                  left: -2,
                  top: -2,
                  overflow: 'visible',
                  pointerEvents: 'none',
                  opacity: beam1On ? 1 : 0.64,
                  filter: `drop-shadow(0 0 6px ${alpha(accent, 0.9)})`,
                }}
              >
                <rect
                  x={2}
                  y={2}
                  width={bw - 4}
                  height={bh - 4}
                  rx={RADIUS}
                  fill="none"
                  stroke={accent}
                  strokeWidth={beam1On ? 4.5 : 3}
                  strokeLinecap="round"
                  pathLength={1}
                  strokeDasharray="0.18 1"
                  strokeDashoffset={-(beam1On ? beam1Prog : beam2Prog)}
                />
                <rect
                  x={2}
                  y={2}
                  width={bw - 4}
                  height={bh - 4}
                  rx={RADIUS}
                  fill="none"
                  stroke="rgba(242,255,254,0.98)"
                  strokeWidth={beam1On ? 2.2 : 1.5}
                  strokeLinecap="round"
                  pathLength={1}
                  strokeDasharray="0.18 1"
                  strokeDashoffset={-(beam1On ? beam1Prog : beam2Prog)}
                />
              </svg>
            ) : null}
            {beamTrail > 0.01 ? (
              <div
                style={{
                  position: 'absolute',
                  left: -2,
                  top: -2,
                  width: bw,
                  height: bh,
                  borderRadius: RADIUS + 2,
                  border: `1.5px solid ${accent}`,
                  opacity: beamTrail,
                  pointerEvents: 'none',
                }}
              />
            ) : null}
          </div>
        </div>
      </PageCam>

      {/* Screen-space roaming spotlight before cardLight handoff */}
      <AbsoluteFill
        style={{
          background: `radial-gradient(${(poolRx * 1.35).toFixed(1)}px ${(poolRy * 1.35).toFixed(1)}px at ${spotX}% ${spotY}%, rgba(9,12,16,0) 0%, rgba(9,12,16,0) 26%, rgba(9,12,16,${(dark * 0.28).toFixed(3)}) 46%, rgba(9,12,16,${(dark * 0.68).toFixed(3)}) 66%, rgba(9,12,16,${dark.toFixed(3)}) 100%)`,
          mixBlendMode: 'multiply',
          pointerEvents: 'none',
          opacity: lamp * (1 - cardLight),
        }}
      />
      <AbsoluteFill
        style={{
          background: 'rgba(9,12,16,1)',
          mixBlendMode: 'multiply',
          opacity: 0.86 * (1 - lamp),
          pointerEvents: 'none',
        }}
      />

      {/* Volumetric beam cone + deterministic dust */}
      <AbsoluteFill
        style={{
          mixBlendMode: 'screen',
          pointerEvents: 'none',
          opacity: lamp * (1 - 0.45 * ramp(frame, PUSH0, 18, EASE.smooth)),
        }}
      >
        <div
          style={{
            position: 'absolute',
            inset: 0,
            clipPath: `polygon(${cone})`,
            background: 'linear-gradient(195deg, rgba(160,242,236,0.26) 0%, rgba(69,196,188,0.10) 58%, rgba(69,196,188,0.02) 100%)',
          }}
        />
        <div style={{ position: 'absolute', inset: 0, clipPath: `polygon(${cone})` }}>
          <DustField count={28} seed={4} color="#c8fbf7" opacity={0.55} />
        </div>
      </AbsoluteFill>

      {/* Self-luminous 3D Page-Space Callout on identical camera (NoteCam above darkness, right edge < CARD.x = 1636!) */}
      {frame >= 70 ? (
        <AbsoluteFill style={{ overflow: 'hidden', pointerEvents: 'none' }}>
          <div
            style={{
              position: 'absolute',
              inset: 0,
              perspective: `${(camNow.persp * camNow.zoom).toFixed(2)}px`,
              perspectiveOrigin: '960px 540px',
            }}
          >
            <div
              style={{
                position: 'absolute',
                width: 1920,
                height: PAGE_H,
                zoom: camNow.zoom,
                transformOrigin: `${camNow.cx.toFixed(2)}px ${camNow.cy.toFixed(2)}px`,
                transformStyle: 'preserve-3d',
                transform: `translate(${(960 / camNow.zoom - camNow.cx).toFixed(3)}px, ${(540 / camNow.zoom - camNow.cy).toFixed(3)}px) rotateY(${camNow.rotY.toFixed(3)}deg) rotateX(${camNow.rotX.toFixed(3)}deg) rotateZ(${camNow.rotZ.toFixed(3)}deg)`,
              }}
            >
              <div style={{ transformStyle: 'preserve-3d' }}>
                {/* Dark backing scrim stopping at x=1614 (< 1636 QR panel left edge!) so neighboring directory text doesn't clash (Q11) */}
                <div
                  style={{
                    position: 'absolute',
                    left: 1210,
                    top: 225,
                    width: 404,
                    height: 220,
                    transform: `translateZ(${(noteZ - 1).toFixed(2)}px) translateY(${((1 - noteIn) * 24).toFixed(2)}px)`,
                    background:
                      'radial-gradient(ellipse 52% 52% at 54% 50%, rgba(10,13,18,0.96) 0%, rgba(10,13,18,0.88) 62%, rgba(10,13,18,0) 100%)',
                    opacity: noteIn,
                  }}
                />
                <div
                  style={{
                    position: 'absolute',
                    left: 1264,
                    top: 274,
                    width: 'max-content',
                    whiteSpace: 'nowrap',
                    transform: `translateZ(${noteZ.toFixed(2)}px) translateY(${((1 - noteIn) * 24).toFixed(2)}px)`,
                    opacity: noteIn,
                    filter: noteIn < 0.999 ? `blur(${((1 - noteIn) * 4).toFixed(2)}px)` : undefined,
                    fontFamily: LB.sans,
                    letterSpacing: '-0.025em',
                    lineHeight: 1.18,
                  }}
                >
                  <div
                    style={{
                      fontSize: noteSize,
                      fontWeight: 800,
                      color: '#f4f7fa',
                      textShadow: '0 4px 20px rgba(0,0,0,0.65)',
                    }}
                  >
                    {noteLine1}
                  </div>
                  <div style={{ position: 'relative', display: 'inline-block', marginTop: 8 }}>
                    <div
                      style={{
                        position: 'absolute',
                        left: -10,
                        top: '4%',
                        bottom: '2%',
                        width: `calc(${hl.toFixed(4)} * (100% + 20px))`,
                        background: accent,
                        borderRadius: 6,
                      }}
                    />
                    <div
                      style={{
                        position: 'relative',
                        fontSize: noteSize,
                        fontWeight: 800,
                        color: hl > 0.52 ? '#081214' : '#f4f7fa',
                      }}
                    >
                      {noteLine2}
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </AbsoluteFill>
      ) : null}

      <Grain opacity={0.05} blend="soft-light" />
    </AbsoluteFill>
  );
};
