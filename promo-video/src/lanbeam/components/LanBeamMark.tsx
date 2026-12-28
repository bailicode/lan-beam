// Exact verbatim SVG geometry from internal/share/web/logo.svg
import React from 'react';

export const LanBeamMark: React.FC<{
  size?: number;
  ringColor?: string;
  style?: React.CSSProperties;
}> = ({ size = 96, ringColor = 'rgba(255,255,255,0.14)', style }) => {
  const uid = React.useId().replace(/[^a-zA-Z0-9]/g, '');
  return (
    <svg
      xmlns="http://www.w3.org/2000/svg"
      viewBox="0 0 160 160"
      width={size}
      height={size}
      role="img"
      aria-label="LanBeam"
      style={{ display: 'block', flexShrink: 0, ...style }}
    >
      <defs>
        <linearGradient id={`lb-bg-${uid}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="#1E222B" />
          <stop offset="100%" stopColor="#0C0E13" />
        </linearGradient>
      </defs>
      <rect x="0" y="0" width="160" height="160" rx="36" fill={`url(#lb-bg-${uid})`} />
      <rect x="1" y="1" width="158" height="158" rx="35" fill="none" stroke={ringColor} strokeWidth="2" />
      <g transform="translate(80 80) scale(0.78) translate(-80 -80)">
        <path
          fill="#F5F6F8"
          d="M 138.70 100 A 62 62 0 1 0 127.37 120 L 46 120 L 46 44 L 66 44 L 66 100 Z"
        />
      </g>
    </svg>
  );
};
