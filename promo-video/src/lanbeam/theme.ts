// Authentic design tokens extracted directly from LanBeam's internal/share/web/style.css + logo.svg
export const LB = {
  // Light Workbench tokens
  lightBg: '#eff1f4',
  lightSurface: '#fbfcfd',
  lightAlt: '#f3f5f8',
  lightBorder: '#dce1e7',
  lightBorderStrong: '#c4cbd5',
  lightText: '#15181f',
  lightMuted: '#4f5562',
  lightSubtle: '#606775',
  teal: '#0d6268',
  tealHover: '#094e53',
  tealRgb: '13,98,104',

  // Dark Remote & Obsidian Studio tokens
  obsidian0: '#171b23',
  obsidian1: '#0f1218',
  obsidian2: '#090b0f',
  darkBg: '#111317',
  darkSurface: '#181b21',
  darkAlt: '#14171c',
  darkBorder: '#282c36',
  darkBorderStrong: '#383e4b',
  darkText: '#f1efea',
  darkMuted: '#9fa4af',
  darkSubtle: '#7d8390',
  beam: '#45c4bc',
  beamBright: '#62d4cd',
  beamRgb: '69,196,188',

  // Semantic indicators
  successLight: '#146642',
  successDark: '#3dd68c',
  warnLight: '#92400e',
  warnDark: '#f2b441',
  danger: '#b91c1c',

  // Typography stacks
  sans: '"Public Sans", -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif',
  mono: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace',
} as const;

export const rgba = (rgbTriplet: string, a: number) => `rgba(${rgbTriplet},${a.toFixed(3)})`;
