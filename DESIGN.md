---
name: LanBeam
description: "Gate board pass design system for LanBeam's offline LAN transfer workbench."
colors:
  ink-bar: "#0B0D10"
  ink-bar-fg: "#F5F6F8"
  ink-bar-muted: "#B6BEC9"
  host-bar-bg: "#181D24"
  board-head-bg: "#1C2127"
  board-head-fg: "#E6EDF3"
  paper-ground: "#E6E8EB"
  sheet-surface: "#FFFFFF"
  sheet-alt: "#F4F5F7"
  sheet-hover: "#ECEEF2"
  hairline: "#CFD4DC"
  hairline-strong: "#B0B7C3"
  text-ink: "#0B0D10"
  text-muted: "#47515E"
  text-subtle: "#55606E"
  signal-yellow: "#FFD400"
  signal-yellow-hover: "#E6BE00"
  signal-soft: "#FFF7D6"
  signal-border: "#D4AE00"
  signal-ink: "#6D4C00"
  success-live: "#16A34A"
  success-solid: "#146C43"
  success-soft: "#DCFCE7"
  success-ink: "#0E5634"
  danger-solid: "#B91C1C"
  danger-soft: "#FEE2E2"
  danger-ink: "#991B1B"
  info-soft: "#E8EEF7"
  info-ink: "#1E3A5F"
typography:
  title:
    fontFamily: "-apple-system, BlinkMacSystemFont, \"Segoe UI\", \"PingFang SC\", \"Hiragino Sans GB\", \"Microsoft YaHei\", \"Hiragino Kaku Gothic ProN\", \"Yu Gothic UI\", \"Meiryo\", Roboto, sans-serif"
    fontSize: "14.5px"
    fontWeight: 700
    lineHeight: 1.35
    letterSpacing: "-0.01em"
  pane-title:
    fontFamily: "-apple-system, BlinkMacSystemFont, \"Segoe UI\", \"PingFang SC\", \"Hiragino Sans GB\", \"Microsoft YaHei\", \"Hiragino Kaku Gothic ProN\", \"Yu Gothic UI\", \"Meiryo\", Roboto, sans-serif"
    fontSize: "13.5px"
    fontWeight: 700
    lineHeight: 1.35
    letterSpacing: "-0.01em"
  body:
    fontFamily: "-apple-system, BlinkMacSystemFont, \"Segoe UI\", \"PingFang SC\", \"Hiragino Sans GB\", \"Microsoft YaHei\", \"Hiragino Kaku Gothic ProN\", \"Yu Gothic UI\", \"Meiryo\", Roboto, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.5
  mono-data:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, \"Liberation Mono\", monospace"
    fontSize: "12px"
    fontWeight: 600
    lineHeight: 1.35
    fontFeature: "\"tnum\" 1"
rounded:
  none: "0px"
  chip: "3px"
  control: "4px"
  pane: "6px"
  pill: "999px"
spacing:
  xs: "4px"
  sm: "8px"
  gap: "10px"
  md: "14px"
  lg: "16px"
  xl: "24px"
components:
  button-primary:
    backgroundColor: "{colors.ink-bar}"
    textColor: "{colors.sheet-surface}"
    rounded: "{rounded.control}"
    padding: "6px 13px"
  button-secondary:
    backgroundColor: "{colors.sheet-surface}"
    textColor: "{colors.text-ink}"
    rounded: "{rounded.control}"
    padding: "6px 13px"
  button-signal:
    backgroundColor: "{colors.signal-yellow}"
    textColor: "{colors.ink-bar}"
    rounded: "{rounded.control}"
    padding: "4px 8px"
  button-danger:
    backgroundColor: "{colors.danger-solid}"
    textColor: "{colors.sheet-surface}"
    rounded: "{rounded.control}"
    padding: "4px 8px"
  topbar:
    backgroundColor: "{colors.ink-bar}"
    textColor: "{colors.ink-bar-fg}"
    height: "52px"
    padding: "0 16px"
  host-bar:
    backgroundColor: "{colors.host-bar-bg}"
    textColor: "{colors.ink-bar-fg}"
    height: "40px"
    padding: "5px 16px"
  board-header:
    backgroundColor: "{colors.board-head-bg}"
    textColor: "{colors.board-head-fg}"
    height: "32px"
    padding: "0 14px"
  access-pill-download:
    backgroundColor: "{colors.signal-yellow}"
    textColor: "{colors.ink-bar}"
    rounded: "{rounded.chip}"
    padding: "1px 6px"
  pass-panel:
    backgroundColor: "{colors.sheet-surface}"
    textColor: "{colors.text-ink}"
    rounded: "{rounded.pane}"
---

# Design System: LanBeam

## Overview

**Creative North Star: "The Gate Board Pass"**

LanBeam is an offline, zero-cloud local-network transfer workbench styled after a precision departure gate board paired with a segmented boarding/pairing pass. Instead of stacking neutral-gray toolbars and nested rounded cards, it concentrates operational chrome into a single matte-ink command header (`#0B0D10`) and an attached single-row dark host rail (`#181D24`), opening cleanly onto flat paper-white work sheets separated by crisp `1px` hairlines.

Confirmed anti-references: generic cool-gray/Tailwind-blue card dashboards, nested bordered cards inside cards, emoji or Unicode glyph stand-ins for icons, decorative pulsing status dots, `backdrop-filter` blur layers (prohibited for WebView2 memory overhead), and external CDN webfonts or assets.

**Key Characteristics:**
- **Matte-ink command shell:** Unified `#0B0D10` header seamlessly coupled to the `#181D24` host operations rail, matching the monochrome `logo.svg`.
- **Gate-board directory clarity:** High-contrast dark-slate tabular column header (`#1C2127` light / `#1F2631` dark) with right-aligned tabular sizes and signal-yellow live access pills.
- **Segmented QR pairing pass:** Right-hand pairing dock framed in `#0B0D10` with a `:port` signal badge, semicircular perforation notches, full-width Copy CTA, and a 2×2 hairline metadata grid (`ADAPTER`, `MODE`, `PROTO`, `PEERS`).
- **Offline trilingual precision:** Zero network dependencies, native system CJK/Latin stacks with dedicated `:lang(ja)` overrides, and a strict `12px` minimum font-size floor across `zh-CN`, `ja`, and `en`.

## Colors

A Restrained light/dark neutral system anchored in matte ink and uncoated paper, reserving signal yellow strictly for live state changes, remote access activity, and pause alerts. Both Light (`color-scheme: light`) and Dark (`color-scheme: dark`) palettes meet WCAG AA contrast across every body, metadata, badge, and control pairing.

### Primary / Command Chrome
- **Matte Ink (`ink-bar`)** (`#0B0D10` light / `#07090C` dark): Unified topbar, modal headers, pairing-pass header, and high-contrast borders.
- **Host Rail Slate (`host-bar-bg`)** (`#181D24` light / `#10141B` dark): Attached desktop host control strip directly beneath the topbar and mobile segmented switcher rail.
- **Board Header Slate (`board-head-bg`)** (`#1C2127` light / `#1F2631` dark): Gate-board directory column header band.

### Signal & Semantic States
- **Signal Yellow (`signal-yellow`)** (`#FFD400`, always paired with `#0B0D10` foreground — 13.9:1 contrast): Remote download pill, firewall/pause alerts, active mobile tab, active sensitive toggle, and pass `:port` badge.
- **Signal Soft (`signal-soft`)** (`#FFF7D6` / `#6D4C00` text light; `#242010` / `#FFE047` text dark): Paused host banner, batch selection bar, and secret/warning badges.
- **Success Live (`success-live` / `success-ink`)** (`#16A34A` dot; `#DCFCE7` / `#0E5634` light; `#0F291E` / `#6EE7A0` dark): Connected SSE dot, sharing pill, HTTPS status box, and P2P DTLS security strip.
- **Danger (`danger-solid` / `danger-ink`)** (`#B91C1C` / `#FFFFFF` fill; `#FEE2E2` / `#991B1B` light; `#311518` / `#FCA5A5` dark): Delete confirmation, allow-delete mode badge, and error notices.
- **Info (`info-soft` / `info-ink`)** (`#E8EEF7` / `#1E3A5F` light; `#172334` / `#93C5FD` dark): PIN protection badge, HTTPS badge, and outbound P2P messages.

### Neutrals
- **Paper Ground (`paper-ground`)** (`#E6E8EB` light / `#0B0D10` dark): Workspace canvas framing flat panes.
- **Sheet Surface (`sheet-surface`)** (`#FFFFFF` light / `#13171E` dark): Primary pane, modal, and pass card surfaces.
- **Sheet Alt (`sheet-alt`)** (`#F4F5F7` light / `#1A2029` dark): Secondary header bars, composer tray, and pass route section.
- **Hairline (`hairline` / `hairline-strong`)** (`#CFD4DC` / `#B0B7C3` light; `#2B3442` / `#3D495C` dark): Single-pixel dividers replacing nested borders.
- **Text Ink / Muted / Subtle** (`#0B0D10` / `#47515E` / `#55606E` light; `#F2F4F7` / `#B0B9C6` / `#8F9AA9` dark): Three-step legibility hierarchy (>= 5.7:1 everywhere).

### Named Rules
**The Signal Yellow Restraint Rule.** `#FFD400` carries operational meaning only—never use it for decorative framing or passive navigation. On dark surfaces, keep `.file-row.has-access` neutral elevated slate (`#1C2430`) so the `#FFD400` download pill stands out cleanly without muddy brown washes.

**The Single-White-Anchor Rule (Dark Mode).** In dark theme, tone down secondary/utility buttons to matte slate (`#2B3647`) so only the primary send/copy CTAs (`#E8ECF2`) and the QR quiet zone remain bright white.

## Typography

**System Sans Stack:** `-apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Hiragino Kaku Gothic ProN", "Yu Gothic UI", "Meiryo", Roboto, sans-serif` (with dedicated `:lang(ja)` priority for `Hiragino Kaku Gothic ProN`, `Yu Gothic UI`, and `Meiryo`).

**Monospace Telemetry Stack:** `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", monospace` with `font-variant-numeric: tabular-nums`. Used strictly for paths, IPs, ports, file sizes, timestamps, PINs, `curl` snippets, and gate-board column headers/metadata cells.

### Hierarchy
- **Command Title** (`700`, `14.5px`, `1.35`, `-0.01em`): Topbar brand and modal headings.
- **Pane Title** (`700`, `13.5px`, `1.35`, `-0.01em`): Live Stream, Shared Directory, and Pairing Pass headers.
- **Body / Stream Entry** (`400`, `13.5px`–`14px`, `1.5`–`1.55`, `max-width: 72ch`): Message text, form copy, and dialog descriptions.
- **File Entry / Action Label** (`600`, `12.5px`–`13px`, `1.2`–`1.4`): Directory links, buttons, and controls.
- **Metadata / Mono Telemetry** (`500`–`700`, `12px`, `1.35`, `tabular-nums`): Strict `12px` floor across badges, timestamps, sizes, hints, and pass cells.

## Layout

- **App shell:** `100dvh` flex column (`overflow: hidden`) locking chrome at the top and letting `#messages-list` and `#files-list` scroll independently.
- **Desktop Host (3-pane, `>= 900px`):** `grid-template-columns: minmax(300px, 1.06fr) minmax(350px, 1.18fr) 280px` with `10px` gap and padding. Collapses QR dock via `.qr-collapsed` or expands single pane via `.expand-stream` / `.expand-files`.
- **Desktop Remote (2-pane, `>= 900px`):** `grid-template-columns: minmax(320px, 1fr) minmax(380px, 1.25fr)` with `#host-bar` and `#host-qr-panel` hidden.
- **Compact breakpoints:**
  - `<= 1360px`: hides inline `.composer-hint` inside 3-pane host mode (full shortcut hint remains on `#msg-input` `title`).
  - `<= 1320px`: hides `.hide-sm` (`col-time`) inside `#pane-files` when 3-pane host mode is active.
  - `<= 1140px`: tightens 3-pane host columns (`minmax(250px, 1fr) minmax(290px, 1.15fr) 244px`) and QR size (`172px`).
  - `<= 899px`: collapses to single active pane with matte-ink two-segment switcher (`实时收发` / `共享目录`); hides `#host-qr-panel` and `#host-qr-toggle-btn`.
  - `<= 780px` / `<= 640px` / `<= 360px`: progressively compacts topbar controls, hides `.brand-title` below `640px`, switches `.files-toolbar` to a balanced `2×2` grid on mobile, and preserves ellipsis on `#device-name-label` with zero overflow down to `360px`.
- **Performance:** `content-visibility: auto;` on `.msg-card`, `.file-row`, and `.access-item`.

## Elevation & Depth

Hierarchy relies on tonal contrast, matte-ink headers, and crisp `1px` hairlines—never nested cards or blur layers (`backdrop-filter:` is strictly banned).

### Shadow Vocabulary
- **`--shadow-sm`** (`0 1px 2px rgba(11, 13, 16, 0.06)` light / `0 1px 2px rgba(0, 0, 0, 0.45)` dark): Subtle lift for top-level panes and floating overlay language toggle.
- **`--shadow-md`** (`0 10px 28px rgba(11, 13, 16, 0.16)` light / `0 14px 36px rgba(0, 0, 0, 0.65)` dark): Modals, popovers, transfer queue, pass overlays, and toasts.

## Shapes

- **Panes, modals, pass cards, popovers:** `6px` radius with `1px` solid border (`--pass-border` `#0B0D10` on modals, popovers, transfer panel, auth/paused pass cards, and pairing pass).
- **Buttons, inputs, selects, tool chips, badges:** `4px` radius.
- **Access pills and monospace tags:** `3px` radius.
- **QR scan frame (`.host-qr-svg-wrap`, `.qr-svg-wrap`):** `0px` sharp square on pure `#FFFFFF` quiet zone with `1px solid var(--pass-border)`.
- **Pairing pass seam:** `1px dashed var(--border-strong)` horizontal divider flanked by `11px` semicircular cutouts (`::before` / `::after`) matching `var(--bg)`.

## Components

- **Unified Topbar & Host Operations Rail:** `52px` matte-ink topbar housing `logo.svg`, mode badges, peers status, device name, QR button, trilingual switcher, theme toggle, About, and logout. Attached `40px` `#181D24` host rail houses single-source-of-truth status pill (`min-width: 78px`), shared root path, directory pick/open, firewall/update/access badges, independent `暂停目录` & `暂停全部`, settings, open-in-browser, and QR dock toggle.
- **Live Stream Rows:** Flat hairline-separated rows (`.msg-card`, zero nested border box) with sender, mono timestamp, secret badge/reveal toggle, copy/delete actions, linkified `72ch` prose, and attachment strips. Pinned bottom composer keeps a strict single-row toolbar on `1280×800` host 3-pane mode.
- **Gate Board Directory Table:** Consolidated `.files-nav-row` (breadcrumbs + filter/sort) and compact `.files-toolbar` (`2×2` grid on mobile) above a dark-slate tabular header (`26px minmax(0, 1fr) 76px 92px auto`, right-aligned `大小` and `操作`). Accessed rows show `has-access` tint + crisp SVG preview/download pills.
- **Segmented QR Pairing Pass:** Matte-ink header with `:port` signal yellow badge, framed QR scan block, dashed perforation seam with ticket notches, adapter select + centered mono URL + full-width Copy CTA, `2×2` hairline metadata grid (`ADAPTER`, `MODE`, `PROTO`, `PEERS`), and clearance section (PIN, HTTPS CA link, firewall notice).
- **Modals & Overlays:** All modals (`qr-modal`, `preview-modal`, `dialog-modal`, `host-settings-modal`, `host-access-modal`, `about-modal`, `host-update-modal`, `p2p-modal`) and overlays (`auth-screen`, `paused-screen`, server-rendered `503` paused HTML) share the matte-ink header bar, `1px solid var(--pass-border)` frame, and balanced body copy (`text-wrap: balance`).
- **theSVG UI Icons:** All interface icons come from [`@thesvg/ui` (outline look, v5.1.0)](https://thesvg.org/ui?v=outline) by thesvg (CC BY 4.0), vendored offline in `internal/share/web/ui-icons.js` with `data-thesvg-icon` placeholders hydrated by `LanBeamIcons.hydrateStaticIcons()` and dynamic icons via `LanBeamIcons.iconEl()`. Never load icons from a CDN; keep `data-i18n*` attributes on text-only `<span>` siblings so runtime language switching never overwrites icons.

## Do's and Don'ts

### Do
- Keep `color-scheme: light` on `:root` and `color-scheme: dark` on both dark-mode selectors so native checkboxes and selects match the theme.
- Place every `data-i18n*` attribute on a text-only `<span>` sibling, never on a button wrapping an `<svg>`.
- Maintain the `12px` minimum font-size floor and `>= 4.5:1` WCAG AA contrast in both Light and Dark modes.
- Keep `#host-bar` as the single source of truth for directory pause on desktop (`#pane-dir-pause-btn` stays hidden inside `.workspace.host-mode`).
- Preserve `content-visibility: auto;`, all responsive breakpoints (`1320px`, `1140px`, `899px`, `780px`, `640px`, `360px`), and `scripts/check.ps1` guardrails.

### Don't
- Never introduce `backdrop-filter:`, external CDN URLs, frontend build tools, or `@media (max-width: 1023px)`.
- Never reintroduce emoji/Unicode glyphs as UI icons or infinite pulsing animations on status dots.
- Never nest bordered rounded cards inside bordered panes or modal cards; use hairlines, whitespace, or tonal surface shifts instead.
- Never apply `#FFD400` signal yellow as a passive background or pair it with white text (always pair with `#0B0D10`).
- Never leave `#hs-pin` as `type="text"` by default.
