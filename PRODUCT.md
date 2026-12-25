# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users
- **Primary (Host Operator):** Desktop users and developers on Windows, macOS, or Linux running LanBeam locally (Windows WebView2 `1280×800` desktop app or local browser) to exchange text, code snippets, screenshots, large files, and nested folders with nearby devices on the same Wi-Fi/LAN.
- **Secondary (Remote LAN Client):** Phones, tablets, and other computers on the same local network joining via QR code or LAN URL in a mobile or desktop browser without installing a client app.

## Product Purpose
LanBeam enables instant, offline, zero-cloud bidirectional transfer of messages, screenshots, files, and directories over a local network. Success means a host can start sharing, pair a nearby phone via QR code, send or receive text/files, and monitor or pause access within seconds—with clear hierarchy instead of stacked, competing toolbars.

## Positioning
An ultra-lightweight (~6–7 MiB), zero-CGO, zero-bundler single executable with strict host/remote privilege isolation: host controls (`/api/host/*`, directory switching, pause switches, access activity logs, settings, update checks) are strictly restricted to loopback + random 32-byte `hostToken`, while remote LAN browsers get a clean client workspace with optional PIN protection, LAN HTTPS, and WebRTC DTLS end-to-end encrypted P2P direct transfer.

## Operating Context
- **Environments:** Offline home/office/studio Wi-Fi and wired LANs; daylight and evening/low-light usage requiring full Light and Dark themes.
- **Surfaces (Full Rebuild Scope):**
  1. Desktop Host 3-pane workbench (`pane-stream` live stream, `pane-files` shared directory explorer, persistent `host-qr-panel` QR dock, topbar, and host control bar).
  2. Remote LAN Client 2-pane desktop and 2-tab mobile (`< 900px`) workbench (host controls hidden).
  3. Overlays: PIN authentication screen (`auth-screen`) and host-paused screen (`paused-screen`), plus server-rendered 503 paused HTML page (`internal/share/server.go`).
  4. Modals & popovers: QR & curl modal, file/media/code preview lightbox, generic confirm/prompt dialog, host service settings modal, host file access activity modal, About modal, software update modal, WebRTC P2P direct modal, peers popover, language switcher popover, floating upload transfer queue, and toast notifications.
- **Languages:** Full runtime trilingual support (`zh-CN`, `ja`, `en`) with live switching and CJK/Japanese typography support.

## Capabilities and Constraints
- **Zero frontend build pipeline & 100% offline:** Vanilla HTML, CSS, and ES6 JS in `internal/share/web/` embedded via `//go:embed web/*`. No bundlers, no external CDN fonts/scripts/styles at runtime.
- **Strict Go test & performance guardrails:**
  - `style.css` MUST NOT use `backdrop-filter:` (WebView2 offscreen compositor memory guardrail).
  - `style.css` MUST retain `content-visibility: auto;` on list/message items and preserve required responsive/layout guardrails (`@media (max-width: 1140px)`, `@media (max-width: 899px)`, `@media (max-width: 780px)`, `@media (max-width: 640px)`, `@media (max-width: 360px)`, no `@media (max-width: 1023px)`).
  - Preserve script load order (`i18n.js -> sensitive.js -> webrtc.js -> app.js`), all `data-i18n*` keys across `zh-CN`/`ja`/`en`, all functional DOM IDs, `#hs-pin` masked `type="password"`, Enter-to-send IME safety, and `scripts/check.ps1` (`gofmt`, `go vet`, `node --check`, `go test ./...`).
- **Primary UX problem to solve:** Eliminate the visual noise of stacked horizontal toolbars (topbar + wrapping host control bar + pane header + filter row + directory action toolbar) so primary tasks and live status read effortlessly on both desktop and mobile.

## Brand Commitments
- **Product Name:** LanBeam (`LanBeam · 局域网快传` / `LanBeam · LAN 高速共有` / `LanBeam · LAN Fast Share`).
- **Logo Asset:** Preserve existing `internal/share/web/logo.svg` (and `favicon.ico`) verbatim.
- **Privacy & Honesty:** Zero cloud upload, zero telemetry from LanBeam itself, honest static indicators (no fake live-pulsing dots), and clear host/remote security boundaries.

## Evidence on Hand
- Embedded web UI source: `internal/share/web/index.html`, `style.css`, `app.js`, `i18n.js`, `sensitive.js`, `webrtc.js`, `logo.svg`.
- Server-rendered 503 paused page: `internal/share/server.go`.
- Baseline screenshot: `assets/readme/showcase.png`.
- Existing baseline `impeccable detect` findings (14 warnings: 7 WCAG AA low-contrast, 4 tiny-text <12px, 2 nested-cards, 1 pulsing-dot).

## Product Principles
1. **Task clarity over chrome:** Controls serve immediate transfer and directory management; never stack competing toolbars above content.
2. **Instant pairing and legibility:** LAN status, active shared root, and QR pairing must be immediately clear on launch across `zh-CN`, `ja`, and `en`.
3. **Honest states and strict isolation:** Host-only powers, paused states, sensitive-text masking, and HTTPS/P2P security status must read unambiguously without decorative noise.
4. **Native-lightweight performance:** Fast, crisp rendering inside WebView2 and mobile browsers with zero heavy compositor layers or external network dependencies.

## Accessibility & Inclusion
- Meet WCAG AA contrast (>= 4.5:1 body/controls, >= 3:1 large text) across both Light and Dark themes.
- Readable typography (>= 12px minimum across labels and metadata; clear focus states and full keyboard navigation).
- Full trilingual layout resilience (`zh-CN`, `ja`, `en`) without text clipping or topbar overflow down to 360px mobile width.
