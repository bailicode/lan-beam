// S6 — type-and-filter + flash-cut -> Inline Safe Code Preview & WebRTC DTLS P2P Direct (133f)
// Exact motion recipe from demos/interaction/type-and-filter/TypeAndFilter.tsx:
// - Act A (f0..58): Camera zooms 2.0x to `#file-search` (zero out-of-page margins), types `api-con` at human speed 3f/char (R3!),
//   10f breath pull-back to 1.0x, 9 non-target rows stagger-fade (0.45f), target row `api-contract-v2.md` glides into top slot (Q9)
//   displaying crisp host-only `预览 2` & `下载 1` access pills, cursor arcs & clicks with dual concentric `#0D6268` ripples ->
// - Act B (f58..133, straddled by FLASH_CUT at beatF(43) = global f636 = local f58):
//   Reveals authentic captured `preview-modal-card.png` (512 KB CSP sandbox code preview) & `p2p-modal-card.png` (WebRTC DTLS P2P Direct)
//   with 60f (2.0s) locked stillness hold so viewers read every detail clearly!
import React from 'react';
import { AbsoluteFill, Img, interpolate, staticFile, useCurrentFrame, Easing } from 'remotion';
import { PageCam, CamKey2D } from '../lib/PageCam';
import { useLanBeamFonts } from '../fonts';
import { EASE, Grain, SpeedBlur, ramp, springAt, velocity } from '../lib/Polish';
import layout from '../live-layout.json';
import { LB } from '../theme';
import { LANBEAM_SHOTS } from '../timeline';

export const SCENE_FILTER_DEFAULTS = {
  query: 'api-con',
  accent: LB.teal,
  beam: LB.beam,
};

export type SceneFilterPreviewProps = Partial<typeof SCENE_FILTER_DEFAULTS> & {
  duration?: number;
};

const PAGE_H = layout.pageH;
const rows = layout.fileRows;
const TARGET_IDX = 2; // `file-row-3.png` = `api-contract-v2.md`
const targetRow = rows[TARGET_IDX];
const TOP_SLOT = { x: rows[0].x, y: rows[0].y };
const SEARCH = layout.searchBox; // { x: 760.63, y: 179, w: 779.38, h: 31 }

const TYPE_START = 5;
const FILTER_START = 36;
const CLICK = 50;
const CUT_F = 58; // aligns with beatF(43) FLASH_CUT!

const CLICK_C = { x: TOP_SLOT.x + 420, y: TOP_SLOT.y + 22 };

const leaveRank = new Map<number, number>();
rows.forEach((_, i) => {
  if (i !== TARGET_IDX) leaveRank.set(i, leaveRank.size);
});

const CAM_EASE = Easing.bezier(0.33, 0, 0.15, 1);

export const SceneFilterPreview: React.FC<SceneFilterPreviewProps> = ({
  query = SCENE_FILTER_DEFAULTS.query,
  accent = SCENE_FILTER_DEFAULTS.accent,
  beam = SCENE_FILTER_DEFAULTS.beam,
}) => {
  useLanBeamFonts();
  const frame = useCurrentFrame();

  // Strictly inside page bounds: z=2.0 => cx in [480, 1440], cy in [270, 810]
  const camKeys: CamKey2D[] = [
    { frame: 0, cx: 1120, cy: 274, zoom: 2.0 },
    { frame: 28, cx: 1120, cy: 274, zoom: 2.0 },
    { frame: 38, cx: 960, cy: 540, zoom: 1.0 },
    { frame: 49, cx: 960, cy: 540, zoom: 1.0 },
    { frame: CUT_F, cx: CLICK_C.x, cy: CLICK_C.y + 40, zoom: 1.85 },
  ];

  const camZoom = (f: number) => {
    for (let i = 0; i < camKeys.length - 1; i++) {
      const a = camKeys[i];
      const b = camKeys[i + 1];
      if (f >= a.frame && f <= b.frame) {
        const t = interpolate(f, [a.frame, b.frame], [0, 1], {
          extrapolateLeft: 'clamp',
          extrapolateRight: 'clamp',
          easing: CAM_EASE,
        });
        return a.zoom + (b.zoom - a.zoom) * t;
      }
    }
    return camKeys[camKeys.length - 1].zoom;
  };

  if (frame < CUT_F) {
    // 3f/char unhurried human typing (R3)
    const typedCount =
      frame < TYPE_START ? 0 : Math.min(query.length, Math.floor((frame - TYPE_START) / 3) + 1);
    const typeEnd = TYPE_START + query.length * 3;
    const caretOn =
      frame >= TYPE_START - 2 &&
      frame <= CLICK + 4 &&
      (frame <= typeEnd || Math.floor((frame - typeEnd) / 6) % 2 === 0);

    const focus = interpolate(frame, [TYPE_START - 4, TYPE_START, CLICK, CLICK + 5], [0, 1, 1, 0], {
      extrapolateLeft: 'clamp',
      extrapolateRight: 'clamp',
    });

    const ptrT = interpolate(frame, [38, CLICK - 1], [0, 1], {
      extrapolateLeft: 'clamp',
      extrapolateRight: 'clamp',
      easing: Easing.bezier(0.45, 0, 0.2, 1),
    });
    const ptrArc = Math.sin(ptrT * Math.PI) * 44;
    const ptrX = 1360 + (CLICK_C.x - 1360) * ptrT;
    const ptrY = 204 + (CLICK_C.y - 204) * ptrT + ptrArc;
    const ptrO = interpolate(frame, [35, 40, CLICK + 3, CUT_F - 1], [0, 1, 1, 0], {
      extrapolateLeft: 'clamp',
      extrapolateRight: 'clamp',
    });
    const ptrPress = interpolate(frame, [CLICK - 1, CLICK + 1, CLICK + 4], [1, 0.85, 1], {
      extrapolateLeft: 'clamp',
      extrapolateRight: 'clamp',
    });
    const ptrScale = (1 / camZoom(frame)) * ptrPress;

    const slideAt = (f: number) =>
      interpolate(f, [FILTER_START, FILTER_START + 10], [0, 1], {
        extrapolateLeft: 'clamp',
        extrapolateRight: 'clamp',
        easing: Easing.bezier(0.35, 0, 0.2, 1),
      });
    const slideT = slideAt(frame);
    const slideVy = velocity((f) => (TOP_SLOT.y - targetRow.y) * slideAt(f), frame);

    return (
      <AbsoluteFill style={{ isolation: 'isolate', backgroundColor: LB.lightBg }}>
        <PageCam src="textures/live/host-light-files-empty.png" pageH={PAGE_H} keys={camKeys} bg={LB.lightBg}>
          {/* 9 non-target rows stagger-fade & sink */}
          {rows.map((r, i) => {
            if (i === TARGET_IDX) return null;
            const outCue = FILTER_START + (leaveRank.get(i) ?? 0) * 0.45;
            if (frame >= outCue + 5) return null;
            const outT = interpolate(frame, [outCue, outCue + 5], [0, 1], {
              extrapolateLeft: 'clamp',
              extrapolateRight: 'clamp',
              easing: Easing.inOut(Easing.quad),
            });
            return (
              <div
                key={`${r.file}-${i}`}
                style={{
                  position: 'absolute',
                  left: r.x,
                  top: r.y,
                  width: r.w,
                  height: r.h,
                  transform: `translate3d(0px, ${(8 * outT).toFixed(2)}px, 0px) scale(${(1 - 0.015 * outT).toFixed(4)})`,
                  opacity: 1 - outT,
                  filter: outT > 0.02 ? `blur(${(1.4 * outT).toFixed(2)}px)` : undefined,
                }}
              >
                <Img
                  src={staticFile(`textures/live/${r.file}`)}
                  style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', display: 'block' }}
                />
              </div>
            );
          })}

          {/* Target row `api-contract-v2.md` glides into Row 1 real layout slot + host-only access pills */}
          {(() => {
            const slideDy = (TOP_SLOT.y - targetRow.y) * slideT;
            const float = Math.sin(slideT * Math.PI);
            const slideScale = 1 + 0.018 * float;
            return (
              <SpeedBlur vx={0} vy={slideVy} amount={0.05} max={7} style={{ zIndex: 3 }}>
                <div
                  style={{
                    position: 'absolute',
                    left: targetRow.x,
                    top: targetRow.y,
                    width: targetRow.w,
                    height: targetRow.h,
                    transform: `translate3d(0px, ${slideDy.toFixed(2)}px, 0px) scale(${slideScale.toFixed(4)})`,
                    transformOrigin: 'center center',
                    borderRadius: 6,
                    overflow: 'hidden',
                    background: LB.lightSurface,
                    boxShadow: `0 ${(2 + 12 * float).toFixed(1)}px ${(8 + 26 * float).toFixed(1)}px rgba(13,22,32,${(0.08 + 0.14 * float).toFixed(3)})`,
                  }}
                >
                  <Img
                    src={staticFile(`textures/live/${targetRow.file}`)}
                    style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', display: 'block' }}
                  />
                </div>
              </SpeedBlur>
            );
          })()}

          {/* Search input patch covering baked placeholder cleanly + focus ring + typed text */}
          <div
            style={{
              position: 'absolute',
              left: SEARCH.x + 6,
              top: SEARCH.y + 3,
              width: SEARCH.w - 14,
              height: SEARCH.h - 6,
              background: '#fbfcfd',
              pointerEvents: 'none',
            }}
          />
          <div
            style={{
              position: 'absolute',
              left: SEARCH.x - 1,
              top: SEARCH.y - 1,
              width: SEARCH.w + 2,
              height: SEARCH.h + 2,
              borderRadius: 8,
              boxSizing: 'border-box',
              pointerEvents: 'none',
              opacity: focus,
              border: `1.5px solid ${accent}`,
              boxShadow: '0 0 0 3px rgba(13,98,104,0.16)',
            }}
          />
          <div
            style={{
              position: 'absolute',
              left: SEARCH.x + 14,
              top: SEARCH.y,
              height: SEARCH.h,
              display: 'flex',
              alignItems: 'center',
              fontFamily: LB.mono,
              fontSize: 14.5,
              fontWeight: 600,
              color: LB.lightText,
              pointerEvents: 'none',
            }}
          >
            <span>{query.slice(0, typedCount)}</span>
            {caretOn ? (
              <span
                style={{
                  display: 'inline-block',
                  width: 2,
                  height: 17,
                  marginLeft: 2,
                  borderRadius: 1,
                  background: accent,
                }}
              />
            ) : null}
          </div>

          {/* Dual concentric teal click ripples */}
          {[0, 1].map((r) => {
            const start = CLICK + r * 3;
            if (frame < start || frame > start + 10) return null;
            const t = interpolate(frame, [start, start + 10], [0, 1], {
              extrapolateLeft: 'clamp',
              extrapolateRight: 'clamp',
              easing: Easing.out(Easing.cubic),
            });
            const rad = interpolate(t, [0, 1], [12, r === 0 ? 52 : 76]);
            return (
              <div
                key={`rip-${r}`}
                style={{
                  position: 'absolute',
                  left: CLICK_C.x - rad,
                  top: CLICK_C.y - rad,
                  width: rad * 2,
                  height: rad * 2,
                  borderRadius: '50%',
                  border: `${r === 0 ? 2.2 : 1.6}px solid ${accent}`,
                  opacity: 1 - t,
                  pointerEvents: 'none',
                  zIndex: 6,
                }}
              />
            );
          })}

          {frame >= CLICK + 1 ? (
            <div
              style={{
                position: 'absolute',
                left: TOP_SLOT.x - 3,
                top: TOP_SLOT.y - 3,
                width: targetRow.w + 6,
                height: targetRow.h + 6,
                borderRadius: 8,
                border: `2.5px solid ${accent}`,
                boxShadow: '0 6px 24px rgba(13,98,104,0.28)',
                pointerEvents: 'none',
                zIndex: 5,
              }}
            />
          ) : null}

          {/* Screen-constant crisp pointer */}
          {ptrO > 0.01 ? (
            <svg
              width={28}
              height={28}
              viewBox="0 0 28 28"
              style={{
                position: 'absolute',
                left: ptrX - 2,
                top: ptrY - 1,
                zIndex: 7,
                opacity: ptrO,
                overflow: 'visible',
                transformOrigin: '2px 1px',
                transform: `scale(${(ptrScale * 1.55).toFixed(4)})`,
                filter: 'drop-shadow(0 2px 5px rgba(10,16,24,0.32))',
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
        </PageCam>
      </AbsoluteFill>
    );
  }

  // =========================================================================
  // Act B (f58..133): Post-click reveal of Inline Safe Code Preview + WebRTC DTLS P2P Direct
  // =========================================================================
  const localB = frame - CUT_F;
  const previewSpring = springAt(localB, 0, { damping: 17, stiffness: 190 });
  const p2pSpring = springAt(localB, 6, { damping: 16, stiffness: 185 });
  const tagIn = ramp(localB, 10, 14, EASE.out);

  return (
    <AbsoluteFill style={{ isolation: 'isolate', backgroundColor: LB.obsidian1, fontFamily: LB.sans }}>
      {/* Softly dimmed Host Workbench background for spatial continuity */}
      <Img
        src={staticFile('textures/live/host-dark-full.png')}
        style={{
          position: 'absolute',
          inset: 0,
          width: 1920,
          height: 1080,
          opacity: 0.22,
          filter: 'blur(8px)',
        }}
      />
      <AbsoluteFill
        style={{
          background:
            'radial-gradient(1200px 720px at 50% 46%, rgba(69,196,188,0.12), rgba(9,11,15,0.86) 76%)',
        }}
      />

      {/* Left card: Real Inline Safe Code Preview (`preview-modal-card.png`, 960x340 native aspect) */}
      <div
        style={{
          position: 'absolute',
          left: 72,
          top: 158,
          width: 1050,
          transform: `translateY(${((1 - previewSpring) * 44).toFixed(2)}px) scale(${(0.92 + 0.08 * previewSpring).toFixed(4)})`,
          opacity: Math.min(1, localB / 5),
        }}
      >
        <div
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 12,
            padding: '8px 20px',
            borderRadius: 999,
            background: 'rgba(69,196,188,0.14)',
            border: '1.5px solid rgba(69,196,188,0.40)',
            color: beam,
            fontFamily: LB.mono,
            fontSize: 32, // >= 32px Q11 floor!
            fontWeight: 700,
            marginBottom: 18,
            opacity: tagIn,
          }}
        >
          <span>512 KB 内联代码预览 · CSP Sandbox 防 XSS</span>
        </div>
        <div
          style={{
            borderRadius: 16,
            overflow: 'hidden',
            border: '2px solid rgba(255,255,255,0.18)',
            boxShadow: '0 34px 90px rgba(0,0,0,0.68)',
            background: LB.lightSurface,
          }}
        >
          <Img
            src={staticFile('textures/live/preview-modal-card.png')}
            style={{ width: '100%', height: 'auto', display: 'block' }}
          />
        </div>
      </div>

      {/* Right card: Real WebRTC DTLS End-to-End Encrypted P2P Direct (`p2p-modal-card.png`) */}
      <div
        style={{
          position: 'absolute',
          right: 72,
          top: 132,
          width: 680,
          transform: `translateY(${((1 - p2pSpring) * 52).toFixed(2)}px) scale(${(0.92 + 0.08 * p2pSpring).toFixed(4)})`,
          opacity: Math.min(1, Math.max(0, (localB - 4) / 6)),
        }}
      >
        <div
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 12,
            padding: '8px 20px',
            borderRadius: 999,
            background: 'rgba(61,214,140,0.14)',
            border: '1.5px solid rgba(61,214,140,0.42)',
            color: LB.successDark,
            fontFamily: LB.mono,
            fontSize: 32, // >= 32px Q11 floor!
            fontWeight: 700,
            marginBottom: 18,
            opacity: tagIn,
          }}
        >
          <span>WebRTC DTLS 端到端加密 · 零服务端中转</span>
        </div>
        <div
          style={{
            borderRadius: 16,
            overflow: 'hidden',
            border: `2px solid rgba(69,196,188,0.42)`,
            boxShadow: '0 38px 100px rgba(0,0,0,0.75), 0 0 44px rgba(69,196,188,0.16)',
            background: LB.darkSurface,
          }}
        >
          <Img
            src={staticFile('textures/live/p2p-modal-card.png')}
            style={{ width: '100%', height: 'auto', display: 'block' }}
          />
        </div>
      </div>

      <Grain opacity={0.04} blend="soft-light" />
    </AbsoluteFill>
  );
};
