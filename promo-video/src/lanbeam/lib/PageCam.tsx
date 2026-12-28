// Self-contained 2.5D PageCam copied & adapted from video-shotcraft/assets/lib/PageCam.tsx
// Uses CSS layout-scale `zoom` under 3D perspective so hi-res 2x/4x textures stay razor-sharp (Q2).
import React from 'react';
import { AbsoluteFill, Img, interpolate, staticFile, useCurrentFrame, Easing } from 'remotion';

export type CamKey2D = {
  frame: number;
  cx: number;
  cy: number;
  zoom: number;
  rotX?: number;
  rotY?: number;
  rotZ?: number;
  persp?: number;
};

const lerp = (a: number, b: number, t: number) => a + (b - a) * t;

export const camStateAt = (
  frame: number,
  keys: CamKey2D[],
  ease: (t: number) => number = Easing.bezier(0.33, 0, 0.15, 1),
) => {
  let a = keys[0];
  let b = keys[keys.length - 1];
  for (let i = 0; i < keys.length - 1; i++) {
    if (frame >= keys[i].frame && frame <= keys[i + 1].frame) {
      a = keys[i];
      b = keys[i + 1];
      break;
    }
  }
  const t =
    a.frame === b.frame
      ? 1
      : interpolate(frame, [a.frame, b.frame], [0, 1], {
          extrapolateLeft: 'clamp',
          extrapolateRight: 'clamp',
          easing: ease,
        });
  return {
    cx: lerp(a.cx, b.cx, t),
    cy: lerp(a.cy, b.cy, t),
    zoom: lerp(a.zoom, b.zoom, t),
    rotX: lerp(a.rotX ?? 0, b.rotX ?? 0, t),
    rotY: lerp(a.rotY ?? 0, b.rotY ?? 0, t),
    rotZ: lerp(a.rotZ ?? 0, b.rotZ ?? 0, t),
    persp: lerp(a.persp ?? 1400, b.persp ?? 1400, t),
  };
};

export const PageCam: React.FC<{
  src: string;
  pageH?: number;
  keys: CamKey2D[];
  children?: React.ReactNode;
  bg?: string;
  blur?: number;
  ease?: (t: number) => number;
  frame?: number;
}> = ({
  src,
  pageH = 1080,
  keys,
  children,
  bg = '#eff1f4',
  blur = 0,
  ease = Easing.bezier(0.33, 0, 0.15, 1),
  frame: frameProp,
}) => {
  const ownFrame = useCurrentFrame();
  const frame = frameProp ?? ownFrame;
  const c = camStateAt(frame, keys, ease);
  const has3D = keys.some(
    (k) => k.rotX !== undefined || k.rotY !== undefined || k.rotZ !== undefined || k.persp !== undefined,
  );

  if (!has3D) {
    return (
      <AbsoluteFill style={{ overflow: 'hidden', backgroundColor: bg }}>
        <div
          style={{
            position: 'absolute',
            width: 1920,
            height: pageH,
            transform: `translate(${(960 - c.cx * c.zoom).toFixed(2)}px, ${(540 - c.cy * c.zoom).toFixed(2)}px) scale(${c.zoom.toFixed(4)})`,
            transformOrigin: '0 0',
            filter: blur > 0 ? `blur(${blur.toFixed(2)}px)` : undefined,
          }}
        >
          <Img src={staticFile(src)} style={{ position: 'absolute', width: 1920, height: pageH }} />
          {children}
        </div>
      </AbsoluteFill>
    );
  }

  return (
    <AbsoluteFill style={{ overflow: 'hidden', backgroundColor: bg }}>
      <div
        style={{
          position: 'absolute',
          inset: 0,
          perspective: `${(c.persp * c.zoom).toFixed(2)}px`,
          perspectiveOrigin: '960px 540px',
        }}
      >
        <div
          style={{
            position: 'absolute',
            width: 1920,
            height: pageH,
            zoom: c.zoom,
            transform: `translate(${(960 / c.zoom - c.cx).toFixed(3)}px, ${(540 / c.zoom - c.cy).toFixed(3)}px) rotateY(${c.rotY.toFixed(3)}deg) rotateX(${c.rotX.toFixed(3)}deg) rotateZ(${c.rotZ.toFixed(3)}deg)`,
            transformOrigin: `${c.cx.toFixed(2)}px ${c.cy.toFixed(2)}px`,
            transformStyle: 'preserve-3d',
            filter: blur > 0 ? `blur(${blur.toFixed(2)}px)` : undefined,
          }}
        >
          <Img src={staticFile(src)} style={{ position: 'absolute', width: 1920, height: pageH }} />
          {children}
        </div>
      </div>
    </AbsoluteFill>
  );
};
