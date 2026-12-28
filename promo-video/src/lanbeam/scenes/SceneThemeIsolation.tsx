// S8 — theme-switch-moves · theme-sweep-toggle + Mobile Remote Privilege Isolation (148f)
// Exact motion recipe from demos/interaction/theme-switch-moves/ThemeSweepToggle.tsx:
// - Close-up zoom 1.9x on top-right `#theme-btn` & `#host-bar` pause controls (zero out-of-page margins!)
// - Cursor presses `#theme-btn` at f8 -> 15-deg cyan-white twilight horizon sweeps right-to-left (f14->74, bezier(0.3,0,0.35,1))
//   across pixel-identical real 2x `host-light-full.png` -> `host-dark-full.png` while camera pulls back to full frame by f42
//   (producing the iconic half-day / half-night poster frame around f44!)
// - Settle aftermath (f68->92): Dark Host Workbench gently frames left as authentic `mobile-remote-dark.png` (hostMode=false!)
//   springs in on the right with `远端自动隐藏控制栏 · 403 严格隔离` pill, holding f94->148 (54f = 1.80s stillness hold!)
import React from 'react';
import { AbsoluteFill, Img, staticFile, useCurrentFrame } from 'remotion';
import { EASE, Grain, bezier, mix, ramp, springAt, velocity } from '../lib/Polish';
import { useLanBeamFonts } from '../fonts';
import layout from '../live-layout.json';
import { LB } from '../theme';
import { LANBEAM_SHOTS } from '../timeline';

export const SCENE_THEME_DEFAULTS = {
  hostTag: '宿主机三栏工作台 · 127.0.0.1 + 32B HostToken',
  mobileTag: '手机远端 · 自动隐藏控制区',
  accent: LB.beam,
};

export type SceneThemeIsolationProps = Partial<typeof SCENE_THEME_DEFAULTS> & {
  duration?: number;
};

const CLICK = 8;
const SWEEP0 = 13;
const SWEEP1 = 75;
const CAM0 = 10;
const CAM1 = 42;
const SPLIT0 = 68;
const T15 = Math.tan((15 * Math.PI) / 180);
const SWEEP_EASE = bezier(0.3, 0, 0.35, 1);

const TOG_C = {
  x: layout.themeBtn.x + layout.themeBtn.w / 2,
  y: layout.themeBtn.y + layout.themeBtn.h / 2,
};

export const SceneThemeIsolation: React.FC<SceneThemeIsolationProps> = ({
  hostTag = SCENE_THEME_DEFAULTS.hostTag,
  mobileTag = SCENE_THEME_DEFAULTS.mobileTag,
  accent = SCENE_THEME_DEFAULTS.accent,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();

  // Camera: close-up on top-right theme toggle & host pause bar (strictly bounded: z=1.9 => cx<=1414, cy>=285) -> full frame -> split comparison framing
  const camT = ramp(frame, CAM0, CAM1 - CAM0, EASE.smooth);
  const splitT = ramp(frame, SPLIT0, 22, EASE.swift);

  const baseZoom = mix(1.9, 1.0, camT);
  const baseCx = mix(1414, 960, camT);
  const baseCy = mix(285, 540, camT);

  // During split comparison (f68..90), scale the desktop host frame cleanly to 0.70 on the left so mobile remote sits beside it on the obsidian stage
  const stageScale = mix(1.0, 0.70, splitT);
  const stageX = mix(0, 64, splitT);
  const stageY = mix(0, 148, splitT);

  // Pointer presses `#theme-btn`
  const ptrT = ramp(frame, 0, CLICK, EASE.out);
  const away = ramp(frame, CLICK + 5, 16, EASE.swift);
  const ptrX = mix(TOG_C.x - 110, TOG_C.x + 4, ptrT) + 48 * away;
  const ptrY = mix(TOG_C.y + 88, TOG_C.y + 6, ptrT) + 56 * away;
  const press = frame < CLICK - 1 ? 1 : mix(0.84, 1, ramp(frame, CLICK + 1, 6, EASE.out));
  const ptrO = 1 - ramp(frame, 20, 10, EASE.exit);
  const clickRing = ramp(frame, CLICK, 12, EASE.out);

  // 15-degree diagonal twilight sweep right -> left
  const pAt = (f: number) => mix(1980, -480, ramp(f, SWEEP0, SWEEP1 - SWEEP0, SWEEP_EASE));
  const p = pAt(frame);
  const v = Math.abs(velocity(pAt, frame));
  const streak = Math.min(1, v / 105);
  const sweeping = frame >= SWEEP0 && frame < SWEEP1;
  const night = frame >= SWEEP0;
  const dayGone = frame >= SWEEP1;
  const nightClip = dayGone
    ? undefined
    : `polygon(${(p - 400 * T15).toFixed(1)}px -400px, 2400px -400px, 2400px 1500px, ${(p + 1500 * T15).toFixed(1)}px 1500px)`;
  const edgeO =
    ramp(frame, SWEEP0, 3, EASE.linear) * (1 - ramp(frame, SWEEP1 - 8, 8, EASE.linear));

  const xc = p + 540 * T15;
  const duskW = 68 + 160 * streak;
  const coolW = 60 + 140 * streak;

  // Mobile Remote Dark Client pop-in on right
  const mobSpring = springAt(frame, SPLIT0 + 4, { damping: 16, stiffness: 185 });
  const mobOp = ramp(frame, SPLIT0 + 4, 10, EASE.out);
  const labelsOp = ramp(frame, SPLIT0 + 10, 14, EASE.out);

  return (
    <AbsoluteFill
      style={{
        isolation: 'isolate',
        backgroundColor: LB.obsidian2,
        backgroundImage: `radial-gradient(1100px 680px at 74% 44%, rgba(69,196,188,0.13), transparent 70%), linear-gradient(180deg, ${LB.obsidian0} 0%, ${LB.obsidian1} 58%, ${LB.obsidian2} 100%)`,
        fontFamily: LB.sans,
        overflow: 'hidden',
      }}
    >
      {/* Host Desktop Frame (1920x1080 real 2x Light -> Dark sweep, smoothly docking left at f68..90) */}
      <div
        style={{
          position: 'absolute',
          left: stageX,
          top: stageY,
          width: 1920,
          height: 1080,
          transformOrigin: '0 0',
          transform: `scale(${stageScale.toFixed(4)})`,
          borderRadius: splitT > 0.02 ? `${(20 * splitT).toFixed(1)}px` : undefined,
          overflow: 'hidden',
          boxShadow:
            splitT > 0.02
              ? `0 0 0 2px rgba(69,196,188,${(0.32 * splitT).toFixed(3)}), 0 40px 100px rgba(0,0,0,${(0.72 * splitT).toFixed(3)})`
              : undefined,
        }}
      >
        <div
          style={{
            position: 'absolute',
            left: 0,
            top: 0,
            width: 1920,
            height: 1080,
            transformOrigin: '0 0',
            transform: `translate(${(960 - baseCx * baseZoom).toFixed(2)}px, ${(540 - baseCy * baseZoom).toFixed(2)}px) scale(${baseZoom.toFixed(4)})`,
          }}
        >
          {!dayGone ? (
            <Img
              src={staticFile('textures/live/host-light-full.png')}
              style={{ position: 'absolute', left: 0, top: 0, width: 1920, height: 1080 }}
            />
          ) : null}

          {night ? (
            <div
              style={{
                position: 'absolute',
                left: 0,
                top: 0,
                width: 1920,
                height: 1080,
                clipPath: nightClip,
              }}
            >
              <Img
                src={staticFile('textures/live/host-dark-full.png')}
                style={{ position: 'absolute', left: 0, top: 0, width: 1920, height: 1080 }}
              />
            </div>
          ) : null}

          {/* Theme toggle button click pulse */}
          {frame >= CLICK && frame <= CLICK + 14 ? (
            <div
              style={{
                position: 'absolute',
                left: TOG_C.x - 24 * (0.5 + clickRing),
                top: TOG_C.y - 24 * (0.5 + clickRing),
                width: 48 * (0.5 + clickRing),
                height: 48 * (0.5 + clickRing),
                borderRadius: '50%',
                border: `2px solid ${accent}`,
                opacity: 1 - clickRing,
                pointerEvents: 'none',
              }}
            />
          ) : null}

          {/* 15-degree cyan-white twilight horizon line */}
          {sweeping ? (
            <div
              style={{
                position: 'absolute',
                left: 0,
                top: 0,
                width: 1920,
                height: 1080,
                pointerEvents: 'none',
                opacity: edgeO,
              }}
            >
              <div
                style={{
                  position: 'absolute',
                  left: xc - duskW,
                  top: 540 - 1100,
                  width: duskW,
                  height: 2200,
                  transformOrigin: '100% 50%',
                  transform: 'rotate(-15deg)',
                  background: `linear-gradient(90deg, rgba(13,98,104,0) 0%, rgba(13,98,104,${(0.18 + 0.12 * streak).toFixed(3)}) 88%, rgba(8,20,26,0.28) 100%)`,
                }}
              />
              <div
                style={{
                  position: 'absolute',
                  left: xc,
                  top: 540 - 1100,
                  width: coolW,
                  height: 2200,
                  transformOrigin: '0% 50%',
                  transform: 'rotate(-15deg)',
                  background: `linear-gradient(90deg, rgba(98,212,205,${(0.32 + 0.12 * streak).toFixed(3)}) 0%, rgba(69,196,188,0.10) 34%, rgba(69,196,188,0) 100%)`,
                }}
              />
              <div
                style={{
                  position: 'absolute',
                  left: xc - 1.5,
                  top: 540 - 1100,
                  width: 3.5,
                  height: 2200,
                  transformOrigin: '50% 50%',
                  transform: 'rotate(-15deg)',
                  background: '#ebfffe',
                  boxShadow:
                    '0 0 10px 2px rgba(180,255,250,0.95), 0 0 28px 6px rgba(69,196,188,0.65)',
                }}
              />
            </div>
          ) : null}

          {/* Pointer */}
          {ptrO > 0.01 ? (
            <svg
              width={28}
              height={28}
              viewBox="0 0 28 28"
              style={{
                position: 'absolute',
                left: ptrX - 2,
                top: ptrY - 1,
                opacity: ptrO,
                overflow: 'visible',
                transformOrigin: '2px 1px',
                transform: `scale(${(0.95 * press).toFixed(3)})`,
                filter: 'drop-shadow(0 2px 5px rgba(0,0,0,0.35))',
              }}
            >
              <path
                d="M2 1 L2 23 L8 17.5 L11.5 25 L15.5 23.2 L12 15.8 L20 15 Z"
                fill="#15181f"
                stroke="#ffffff"
                strokeWidth={1.6}
                strokeLinejoin="round"
              />
            </svg>
          ) : null}
        </div>
      </div>

      {/* Host Role Pill above docked desktop workbench (32px >= Q11 floor!) */}
      {labelsOp > 0.01 ? (
        <div
          style={{
            position: 'absolute',
            left: 64,
            top: 76,
            display: 'inline-flex',
            alignItems: 'center',
            gap: 12,
            padding: '9px 22px',
            borderRadius: 999,
            background: 'rgba(69,196,188,0.14)',
            border: '1.5px solid rgba(69,196,188,0.38)',
            color: accent,
            fontFamily: LB.mono,
            fontSize: 32,
            fontWeight: 700,
            opacity: labelsOp,
            transform: `translateY(${((1 - labelsOp) * 12).toFixed(2)}px)`,
          }}
        >
          <span>{hostTag}</span>
        </div>
      ) : null}

      {/* Right Dock: Authentic Mobile Remote Dark Client (`mobile-remote-dark.png`, hostMode=false) */}
      {mobOp > 0.01 ? (
        <div
          style={{
            position: 'absolute',
            right: 68,
            top: 76,
            display: 'flex',
            flexDirection: 'column',
            alignItems: 'flex-end',
            opacity: mobOp,
            transform: `translateY(${((1 - mobSpring) * 56).toFixed(2)}px) scale(${(0.9 + 0.1 * mobSpring).toFixed(4)})`,
          }}
        >
          <div
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              padding: '9px 20px',
              borderRadius: 999,
              background: 'rgba(61,214,140,0.14)',
              border: '1.5px solid rgba(61,214,140,0.40)',
              color: LB.successDark,
              fontFamily: LB.mono,
              fontSize: 32,
              fontWeight: 700,
              marginBottom: 16,
              whiteSpace: 'nowrap',
            }}
          >
            <span>{mobileTag}</span>
          </div>

          <div
            style={{
              width: 372,
              height: 776,
              borderRadius: 42,
              padding: 10,
              background: 'linear-gradient(160deg, #323946 0%, #161a22 100%)',
              boxShadow:
                '0 38px 96px rgba(0,0,0,0.78), 0 0 0 1.5px rgba(255,255,255,0.14), 0 0 42px rgba(69,196,188,0.16)',
            }}
          >
            <div
              style={{
                width: '100%',
                height: '100%',
                borderRadius: 33,
                overflow: 'hidden',
                background: LB.darkBg,
              }}
            >
              <Img
                src={staticFile('textures/live/mobile-remote-dark.png')}
                style={{ width: '100%', height: '100%', objectFit: 'cover', objectPosition: 'top center' }}
              />
            </div>
          </div>
        </div>
      ) : null}

      <Grain opacity={0.045} blend="soft-light" />
    </AbsoluteFill>
  );
};
