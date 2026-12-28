// shot-transitions Style A: flash-cut reskinned to LanBeam crisp cyan-white bloom (straddles cut +-5f)
import React from 'react';
import { AbsoluteFill, interpolate, useCurrentFrame } from 'remotion';

export const FlashCut: React.FC<{ duration?: number }> = ({ duration = 10 }) => {
  const frame = useCurrentFrame();
  const o = interpolate(frame, [0, duration * 0.4, duration], [0, 0.88, 0], {
    extrapolateLeft: 'clamp',
    extrapolateRight: 'clamp',
  });
  return (
    <AbsoluteFill
      style={{
        pointerEvents: 'none',
        opacity: o,
        background:
          'radial-gradient(ellipse at 50% 45%, rgba(244,252,252,0.98), rgba(208,244,241,0.58) 55%, transparent 82%)',
      }}
    />
  );
};
