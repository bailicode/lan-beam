---
version: 1
slug: "internal-share-web-index-html"
primary_target: "internal/share/web/index.html"
related_targets: ["internal/share/web/style.css","internal/share/web/app.js","internal/share/web/i18n.js","internal/share/manager.go"]
---

# Surface Brief: LanBeam Workbench & Companion Surfaces

- **Scope:** Full UI rebuild (`internal/share/web/index.html`, `style.css`, `app.js`, `i18n.js`, plus 503 paused HTML in `internal/share/manager.go`)
- **Mode:** operate
- **Audience:** Local desktop host operators (`1280×800` WebView2 / localhost) and remote LAN mobile/desktop browser clients (`360px`–`1440px+`), trilingual (`zh-CN`, `ja`, `en`), Light + Dark themes.
- **Job:** Instant offline LAN exchange of text, code, screenshots, files, and folders with clear host/remote isolation and zero stacked-toolbar clutter.
- **Constraints:** Vanilla HTML/CSS/ES6 JS via `//go:embed`, zero bundler, zero external network fetches, preserve `logo.svg`, zero `backdrop-filter:`, retain `content-visibility: auto;`, pass all `scripts/check.ps1` guardrails and `impeccable detect` cleanly.

## Direction contract

- **THESIS:** LanBeam operates as a precision dispatch gate board paired with a segmented QR pairing pass—collapsing five stacked horizontal toolbars into one unified matte-ink command header and compact operational rail, refusing the generic cool-gray/Tailwind-blue nested-card template.
- **OWN-WORLD:** Matte-ink command chrome (`#0B0D10`) and uncoated paper-white work sheets (`#E6E8EB` ground, `#FFFFFF` panels; dark mode `#0B0D10` ground, `#13171E` panels, `#1A2029` elevated headers) with crisp 1px hairlines, tabular monospace telemetry, unified 1.75px-stroke inline SVG icons, and signal yellow (`#FFD400` paired with `#0B0D10` ink) reserved strictly for live state changes, remote access activity, and pause alerts.
- **STORY:** On launch, the host immediately sees live LAN readiness (status, shared root, peers, QR pass), drops or sends messages/files in the Live Stream, manages files in the priority-column Shared Directory board, and spots remote downloads/previews highlighted in signal yellow; remote phones scan into a clean, focused two-tab workspace.
- **FIRST VIEWPORT:** Desktop host (`1280×800` / `1440×900`) opens with a matte-ink `52px` top command bar seamlessly paired with a sleek single-row `38px` dark host operations strip (zero multi-row wrapping), above a three-pane grid: Live Stream (`1fr`, flat hairline-separated entries, pinned bottom composer), Shared Directory (`1.22fr`, consolidated nav/filter + action bar over a dark-slate tabular gate-board table), and Segmented QR Pairing Pass (`284px`, matte-ink header, framed QR scan block, dashed perforation divider, tabular URL/PIN/HTTPS readout, full-width matte-ink Copy button). Mobile (`< 900px`) presents the matte-ink topbar + two-segment switcher (`实时收发` / `共享目录`) with clean touch ergonomics down to `360px`.
- **FORM:** Winning catalog challenger `vernacular-ephemera-boarding-pass-and-gate-board` (beating grounded Candidate 6 on audience identification and product clarity), `seed:a391e622f3c8f846`.
- **FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
