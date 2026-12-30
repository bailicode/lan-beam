// Generated from landing/landing.config.json — edit config and re-run init-landing.mjs.
export const SITE = {
  "name": "LanBeam",
  "slug": "bailicode/lan-beam",
  "tagline": "LanBeam · 局域网离线快传：扫码双向收发，不经过公网云端",
  "description": "MIT License © 2026 BailiCode · 纯 Go 标准库与原生 HTML / CSS / ES6，CGO_ENABLED=0 静态构建，前端通过 go:embed 内嵌；CI 与 Release 使用 Go 1.24。",
  "repoUrl": "https://github.com/bailicode/lan-beam",
  "siteUrl": "https://lanbeam.bailicode.com/",
  "socials": {
    "github": "https://github.com/bailicode/lan-beam",
    "x": "https://x.com/bailicode"
  },
  "branch": "main",
  "outDir": "landing",
  "languages": [
    "zh-CN",
    "en",
    "ja"
  ],
  "defaultLanguage": "zh-CN",
  "theme": {
    "default": "light",
    "accent": ""
  },
  "features": {
    "nav": true,
    "progress": true,
    "backToTop": true,
    "themeToggle": true,
    "palette": true,
    "sectionRail": true,
    "langSwitch": true
  },
  "assets": {
    "logo": "./assets/logo-logo.svg",
    "hero": "./assets/hero-showcase.png",
    "heroByLang": {
      "zh-CN": "./assets/hero-showcase.png",
      "en": "./assets/hero-showcase-en.png",
      "ja": "./assets/hero-showcase-ja.png"
    },
    "favicon": "./assets/favicon-logo.svg"
  },
  "hero": {
    "promise": "像聊天一样传输，一切只在本地。",
    "subtitle": "扫码即传，局域网离线双向收发",
    "highlights": [
      {
        "key": "14 个",
        "label": "三端 x64 / ARM64 预编译包"
      },
      {
        "key": "2.1–3.5 MiB",
        "label": "安装包压缩体积"
      },
      {
        "key": "零 CGO",
        "label": "纯 Go 静态单二进制"
      }
    ],
    "primaryCta": "立即下载安装包",
    "primaryHref": "https://github.com/bailicode/lan-beam/releases",
    "secondaryCta": "三步上手 ↓",
    "secondaryHref": "#quickstart",
    "downloadNote": "v0.1.0-pre.2 预发布 · 14 个预编译包 · 附 SHA256SUMS.txt",
    "downloads": [
      {
        "label": "Windows",
        "note": "Setup / Portable",
        "href": "https://github.com/bailicode/lan-beam/releases"
      },
      {
        "label": "macOS",
        "note": ".dmg / Portable",
        "href": "https://github.com/bailicode/lan-beam/releases"
      },
      {
        "label": "Linux",
        "note": "DEB / RPM / Tar.gz",
        "href": "https://github.com/bailicode/lan-beam/releases"
      },
      {
        "label": "校验文件",
        "note": "SHA256SUMS.txt",
        "href": "https://github.com/bailicode/lan-beam/releases"
      }
    ]
  },
  "sections": [
    {
      "id": "quickstart",
      "navLabel": "三步上手",
      "kind": "quickstart",
      "title": "下载、扫码、互传，三步开始",
      "lead": "桌面端双击即可打开工作台（默认不共享个人目录，需显式选择）；命令行模式默认共享当前目录，监听 7010 端口并在终端打印二维码。",
      "items": [
        {
          "label": "1. 下载并启动",
          "note": "桌面端双击 LanBeam.exe；macOS / Linux 直接运行 LanBeam",
          "command": "LanBeam --cli   # 纯命令行模式，默认共享当前目录"
        },
        {
          "label": "2. 同网扫码接入",
          "note": "手机与电脑连同一 Wi-Fi，扫主窗口二维码打开远端浏览器",
          "command": "http://<局域网 IP>:7010"
        },
        {
          "label": "3. 双向收发",
          "note": "左侧实时流互传文字/截图/文件，右侧目录浏览与流式 .zip 打包下载",
          "command": "curl -d \"hello from curl\" http://127.0.0.1:7010/api/messages"
        }
      ]
    },
    {
      "id": "features",
      "navLabel": "核心能力",
      "kind": "cards",
      "title": "只做一个工具，把局域网互传做完整",
      "lead": "所有能力来自仓库 README 与 CHANGELOG，无公网云端依赖。",
      "tabs": [
        "全部",
        "收发",
        "预览",
        "控制",
        "体积"
      ],
      "items": [
        {
          "id": "transfer",
          "tab": "收发",
          "title": "不限形态双向收发",
          "summary": "文字与代码实时同步、Ctrl+V 贴截图秒发、大文件流式落盘与多层目录递归上传。",
          "badge": "STREAM",
          "detail": "256 KB 缓冲复用、无读写超时断开；下载支持 HTTP Range 断点续传，同名自动防覆盖重命名，传输中断自动清理半成品。"
        },
        {
          "id": "resume",
          "tab": "收发",
          "title": "大文件分片断点续传",
          "summary": "上传 ≥8 MB 文件时自动启用 4–16 MB 动态分片并发写入单一 .lanbeam.part 文件。",
          "badge": "8 MB+",
          "detail": "头/中/尾采样指纹校验，传输面板支持暂停 / 继续 / 取消，重启后仍可续传，24h 自动清理过期碎片；原 PUT /api/upload/raw 与 curl 上传保持兼容。"
        },
        {
          "id": "p2p",
          "tab": "收发",
          "title": "设备间 WebRTC 点对点直传",
          "summary": "在线设备列表点击任意设备即可发起 DTLS 加密私聊与大文件断点直传，不经宿主机。",
          "badge": "P2P",
          "detail": "宿主机仅通过 SSE 转发轻量信令，零新增 Go 依赖、无外网 STUN/TURN；直连失败时提示并支持一键回退公屏。"
        },
        {
          "id": "preview",
          "tab": "预览",
          "title": "内置多类型在线预览",
          "summary": "图片灯箱（上下张切换）、音视频流式播放、PDF 内嵌与 512 KB 内文本/代码预览。",
          "badge": "PREVIEW",
          "detail": "自动识别二进制文件；.html / .svg / .xml / .js 等活跃类型内联预览降级为 text/plain; charset=utf-8，并附加 CSP: sandbox 与 nosniff 防同源 XSS。"
        },
        {
          "id": "control",
          "tab": "控制",
          "title": "宿主机精细控制与状态感知",
          "summary": "运行期热切共享目录、端口、访问口令 PIN、只读模式、删除权限与消息历史持久化。",
          "badge": "HOST",
          "detail": "支持独立暂停共享目录与全局暂停共享；仅本机可见文件访问动态，内存保留最近 200 条，HTTP Range 分片 30 秒滑动窗口去重。"
        },
        {
          "id": "inbox-cleanup",
          "tab": "控制",
          "title": "收件目录自动清理",
          "summary": "仅对应用私有收件目录生效，默认 1 GB 容量上限 + 7 天保留期，任一超限即按最旧文件优先清理。",
          "badge": "1 GB / 7天",
          "detail": "后台每 10 分钟巡检并在收件完成后即时检查；严格跳过进行中上传、.lanbeam.part 分片与聊天历史，只删磁盘文件、保留聊天文字与卡片，绝不触碰用户显式共享的目录。"
        },
        {
          "id": "sensitive-mask",
          "tab": "控制",
          "title": "敏感文本自动脱敏与密文开关",
          "summary": "实时收发流自动识别 API Key / Token / JWT / 私钥 / 密码键值并打码，另提供单次「密文」发送开关。",
          "badge": "MASKED",
          "detail": "掩码态不渲染带密链接 href；卡片支持临时显示/隐藏，点击「复制」始终复制完整原文，零外部依赖。"
        },
        {
          "id": "auto-update",
          "tab": "控制",
          "title": "空闲静默更新与 SHA-256 校验",
          "summary": "仅在空闲时向 GitHub Releases 只读查询新版本，强制 SHA-256 校验后一键下载安装，可随时关闭。",
          "badge": "SHA-256",
          "detail": "避开传输与活跃期，按天限频不打扰；白名单域名与 SHA256SUMS.txt 强校验，安装版走向导、便携版原地替换并保留 data/，绝不上传本机数据。"
        },
        {
          "id": "tray-idle",
          "tab": "控制",
          "title": "托盘低内存待机与空闲自动暂停",
          "summary": "关窗缩回托盘时销毁 WebView2 子进程树，空闲 10 分钟自动暂停全部共享（可自定义或关闭）。",
          "badge": "10 MIN",
          "detail": "托盘后台仅保留纯 Go 服务，真实业务活动重置计时、进行中传输不中断；自动暂停后弹气泡提醒并可一键恢复。"
        },
        {
          "id": "https",
          "tab": "控制",
          "title": "可选局域网 HTTPS 加密模式",
          "summary": "--https 一键开启，纯 Go 标准库生成持久化本地 ECDSA 根 CA 与覆盖全部私网 IP 的 TLS 1.3 证书。",
          "badge": "TLS 1.3",
          "detail": "支持同端口 HTTP↔HTTPS 热切换与 /api/tls/ca.crt 根证书下载；默认关闭以保持 HTTP 扫码零警告。"
        },
        {
          "id": "portable",
          "tab": "体积",
          "title": "真·便携绿色模式",
          "summary": "程序同级存在 LanBeam.portable 标记或传入 --portable 时，配置与缓存统一存放在程序同级 data/ 目录。",
          "badge": "PORTABLE",
          "detail": "不在系统目录留痕，便携包已内置标记文件，适合 U 盘携带与临时设备。"
        },
        {
          "id": "lightweight",
          "tab": "体积",
          "title": "极轻体积与零 CGO",
          "summary": "全平台 CGO_ENABLED=0 静态构建，前端原生 HTML / CSS / ES6 通过 go:embed 内嵌，无 Electron 与打包链。",
          "badge": "ZERO-CGO",
          "detail": "默认 GOGC=25 / GOMEMLIMIT=32MiB（尊重外部覆盖）并配合工作集裁剪；实测 6 平台单二进制约 6.2–7.2 MiB，支持单实例防多开。"
        },
        {
          "id": "packages",
          "tab": "体积",
          "title": "三端双架构安装包",
          "summary": "Windows（Setup.exe / Portable.zip）、macOS（.dmg / Portable.zip）、Linux（.deb / .rpm / Portable.tar.gz）。",
          "badge": "14 PACKAGES",
          "detail": "x64 与 ARM64 共 14 个预编译包，压缩包约 2.1–3.5 MiB，附 SHA256SUMS.txt 校验文件。"
        }
      ]
    },
    {
      "id": "security",
      "navLabel": "安全边界",
      "kind": "cards",
      "title": "双模式隔离与四层纯局域网护栏",
      "lead": "本机控制权与局域网文件访问严格分开，默认端口固定 7010、默认仅绑定私网地址。",
      "tabs": [
        "全部",
        "隔离",
        "网络"
      ],
      "items": [
        {
          "id": "host-isolation",
          "tab": "隔离",
          "title": "本机控制权限严格隔离",
          "summary": "宿主机管理接口 /api/host/* 与访问动态仅允许 127.0.0.1 并校验启动期生成的 32 字节随机 hostToken。",
          "badge": "403",
          "detail": "远端设备调用一律返回 403；/api/info 也不向远端泄露 hostMode 与宿主机绝对路径。"
        },
        {
          "id": "privacy-default",
          "tab": "隔离",
          "title": "默认不共享个人目录",
          "summary": "桌面端启动只呈现实时收发流与扫码区，聊天收件与历史落在应用私有 data/ 目录。",
          "badge": "OPT-IN",
          "detail": "必须通过 Win32 原生选目录框显式开启目录共享；远端目录浏览/上传/下载默认 503，旧配置里保存的个人目录也不会再自动对外共享。"
        },
        {
          "id": "fs-boundary",
          "tab": "隔离",
          "title": "文件系统与删除边界",
          "summary": "所有文件操作经 SafeResolve 路径校验，严格限定在宿主机选定的共享根目录内。",
          "badge": "SafeResolve",
          "detail": "默认禁止 Web 端物理删除磁盘文件，须显式开启 --allow-delete；不信任网络建议叠加 --pin、--readonly 或 --pause-dir。"
        },
        {
          "id": "lan-guard",
          "tab": "网络",
          "title": "四层防外网护栏",
          "summary": "默认端口 7010、默认监听 lan（仅绑定 RFC1918 私网 IP 与 127.0.0.1），严禁 0.0.0.0 / :: / 公网 IP。",
          "badge": "7010 / lan",
          "detail": "配置校验、Socket 绑定、HTTP 来源拦截与防火墙放行规则（Windows remoteip 私网段、Linux ufw）层层限制，并纳入 scripts/check 门禁守护。"
        },
        {
          "id": "network-aware",
          "tab": "网络",
          "title": "网络环境自动识别与一键加固",
          "summary": "纯本地只读识别家庭 / 公司 / 酒店或公共 / 未知复杂网络，复杂网络下仅向宿主机弹出防护建议。",
          "badge": "PIN + TLS",
          "detail": "读取 WLAN SSID/加密方式、系统公用/专用/域类别、DNS 后缀与虚拟/VPN 网卡（零外网请求、零新依赖）；一键开启 HTTPS + 随机 6 位 PIN，支持手填/重新随机，按网络指纹记忆选择，换网再提示。"
        },
        {
          "id": "nic-priority",
          "tab": "网络",
          "title": "虚拟网卡自动降权",
          "summary": "自动降权 WSL、Docker、VMware、Clash/Mihomo、Tailscale 等虚拟与代理网卡，排除 198.18.0.0/15 与 100.64.0.0/10。",
          "badge": "LAN-ONLY",
          "detail": "Windows 支持防火墙拦截检测与 UAC 一键放行；Linux 支持 ufw / firewalld 状态诊断并给出放行命令。"
        }
      ]
    },
    {
      "id": "cli",
      "navLabel": "命令行与 curl",
      "kind": "quickstart",
      "title": "也能只用命令行与 curl",
      "lead": "共 18 项启动参数；启用 PIN 时在 curl 命令中附加 -H \"X-LanBeam-Pin: <PIN>\"。",
      "items": [
        {
          "label": "CLI 共享当前目录",
          "note": "默认监听 7010，终端打印二维码",
          "command": "LanBeam --cli"
        },
        {
          "label": "指定目录、口令与权限",
          "note": "支持 --pin / --readonly / --pause-dir / --allow-delete / --persist / --https 等",
          "command": "LanBeam --cli ./files -p 7010 --pin 1234 --allow-delete --persist"
        },
        {
          "label": "curl 快捷直传",
          "note": "消息、 multipart 文件与原始流上传",
          "command": "curl -F \"file=@app.exe\" http://127.0.0.1:7010/api/upload"
        }
      ]
    },
    {
      "id": "specs",
      "navLabel": "规格与源码",
      "kind": "specs",
      "title": "从源码运行，一条命令做全量自检",
      "lead": "需要 Go 1.22+（CI 与 Release 流水线使用 Go 1.24）。",
      "items": [
        {
          "command": "go run .",
          "description": "桌面模式运行"
        },
        {
          "command": "go run . --cli",
          "description": "命令行模式运行"
        },
        {
          "command": "scripts/check.ps1",
          "description": "Windows 门禁：gofmt / vet / node --check / 全量测试"
        }
      ]
    }
  ],
  "i18n": {
    "en": {
      "LanBeam · 局域网离线快传：扫码双向收发，不经过公网云端": "LanBeam · Offline LAN transfer: scan a QR code to exchange files, zero cloud relay",
      "MIT License © 2026 BailiCode · 纯 Go 标准库与原生 HTML / CSS / ES6，CGO_ENABLED=0 静态构建，前端通过 go:embed 内嵌；CI 与 Release 使用 Go 1.24。": "MIT License © 2026 BailiCode · Pure Go standard library with native HTML / CSS / ES6, static CGO_ENABLED=0 builds, embedded via go:embed; CI and Release use Go 1.24.",
      "像聊天一样传输，一切只在本地。": "Share like chatting. Keep everything local.",
      "扫码即传，局域网离线双向收发": "Scan to transfer. Offline two-way LAN sharing.",
      "14 个": "14 builds",
      "三端 x64 / ARM64 预编译包": "prebuilt packages for x64 / ARM64",
      "安装包压缩体积": "compressed package size",
      "零 CGO": "Zero CGO",
      "纯 Go 静态单二进制": "static single Go binary",
      "立即下载安装包": "Download installer",
      "下载": "Download",
      "三步上手 ↓": "Get started ↓",
      "v0.1.0-pre.2 预发布 · 14 个预编译包 · 附 SHA256SUMS.txt": "Pre-release v0.1.0-pre.2 · 14 prebuilt packages · SHA256SUMS.txt included",
      "Windows": "Windows",
      "macOS": "macOS",
      "Linux": "Linux",
      "校验文件": "Checksums",
      "三步上手": "Quickstart",
      "下载、扫码、互传，三步开始": "Download, scan, transfer — three steps",
      "1. 下载并启动": "1. Download & launch",
      "桌面端双击 LanBeam.exe；macOS / Linux 直接运行 LanBeam": "Double-click LanBeam.exe on Windows; run LanBeam directly on macOS / Linux",
      "2. 同网扫码接入": "2. Scan from another device",
      "手机与电脑连同一 Wi-Fi，扫主窗口二维码打开远端浏览器": "Join the same Wi-Fi and scan the QR code in the main window",
      "3. 双向收发": "3. Exchange both ways",
      "左侧实时流互传文字/截图/文件，右侧目录浏览与流式 .zip 打包下载": "Use the live stream for text / screenshots / files, and browse or stream-zip folders on the right",
      "核心能力": "Features",
      "只做一个工具，把局域网互传做完整": "One small tool, complete LAN transfer",
      "所有能力来自仓库 README 与 CHANGELOG，无公网云端依赖。": "Every capability is documented in README and CHANGELOG — no public cloud dependency.",
      "全部": "All",
      "收发": "Transfer",
      "预览": "Preview",
      "控制": "Control",
      "体积": "Footprint",
      "不限形态双向收发": "Two-way transfer of any shape",
      "文字与代码实时同步、Ctrl+V 贴截图秒发、大文件流式落盘与多层目录递归上传。": "Live text & code sync, Ctrl+V screenshot paste, streamed large files and recursive folder upload.",
      "256 KB 缓冲复用、无读写超时断开；下载支持 HTTP Range 断点续传，同名自动防覆盖重命名，传输中断自动清理半成品。": "256 KB pooled buffers with no read/write timeout; HTTP Range resume, auto-rename to avoid overwrites, and cleanup of partial files.",
      "大文件分片断点续传": "Chunked resumable uploads",
      "上传 ≥8 MB 文件时自动启用 4–16 MB 动态分片并发写入单一 .lanbeam.part 文件。": "Uploads ≥8 MB automatically use dynamic 4–16 MB chunks written concurrently to one .lanbeam.part file.",
      "头/中/尾采样指纹校验，传输面板支持暂停 / 继续 / 取消，重启后仍可续传，24h 自动清理过期碎片；原 PUT /api/upload/raw 与 curl 上传保持兼容。": "Head/middle/tail fingerprint checks, pause/resume/cancel controls, resume after restart, 24h stale-chunk cleanup; PUT /api/upload/raw and curl stay compatible.",
      "设备间 WebRTC 点对点直传": "Device-to-device WebRTC P2P",
      "在线设备列表点击任意设备即可发起 DTLS 加密私聊与大文件断点直传，不经宿主机。": "Click any online device to start a DTLS-encrypted private chat and resumable large-file transfer bypassing the host.",
      "宿主机仅通过 SSE 转发轻量信令，零新增 Go 依赖、无外网 STUN/TURN；直连失败时提示并支持一键回退公屏。": "The host only relays lightweight SSE signaling; no new Go dependencies, no external STUN/TURN; falls back to the public stream on failure.",
      "内置多类型在线预览": "Built-in inline previews",
      "图片灯箱（上下张切换）、音视频流式播放、PDF 内嵌与 512 KB 内文本/代码预览。": "Image lightbox with prev/next, streaming audio/video, embedded PDF and inline text/code preview up to 512 KB.",
      "自动识别二进制文件；.html / .svg / .xml / .js 等活跃类型内联预览降级为 text/plain; charset=utf-8，并附加 CSP: sandbox 与 nosniff 防同源 XSS。": "Auto-detects binaries; active types like .html / .svg / .xml / .js are served as text/plain; charset=utf-8 with CSP: sandbox and nosniff to block same-origin XSS.",
      "宿主机精细控制与状态感知": "Host controls & activity awareness",
      "运行期热切共享目录、端口、访问口令 PIN、只读模式、删除权限与消息历史持久化。": "Hot-swap shared folder, port, PIN, read-only mode, delete permission and message history at runtime.",
      "支持独立暂停共享目录与全局暂停共享；仅本机可见文件访问动态，内存保留最近 200 条，HTTP Range 分片 30 秒滑动窗口去重。": "Pause the shared folder or all sharing independently; host-only access feed keeps the latest 200 events with 30s Range dedupe.",
      "可选局域网 HTTPS 加密模式": "Optional LAN HTTPS mode",
      "--https 一键开启，纯 Go 标准库生成持久化本地 ECDSA 根 CA 与覆盖全部私网 IP 的 TLS 1.3 证书。": "Enable with --https: pure Go generates a persistent local ECDSA root CA and a TLS 1.3 certificate covering all private IPs.",
      "支持同端口 HTTP↔HTTPS 热切换与 /api/tls/ca.crt 根证书下载；默认关闭以保持 HTTP 扫码零警告。": "Hot switch HTTP↔HTTPS on the same port and download /api/tls/ca.crt; off by default for zero-warning HTTP QR access.",
      "真·便携绿色模式": "True portable mode",
      "程序同级存在 LanBeam.portable 标记或传入 --portable 时，配置与缓存统一存放在程序同级 data/ 目录。": "With a sibling LanBeam.portable marker or --portable, config and caches stay in a sibling data/ folder.",
      "不在系统目录留痕，便携包已内置标记文件，适合 U 盘携带与临时设备。": "No traces in system directories; portable archives include the marker file.",
      "极轻体积与零 CGO": "Tiny footprint, zero CGO",
      "全平台 CGO_ENABLED=0 静态构建，前端原生 HTML / CSS / ES6 通过 go:embed 内嵌，无 Electron 与打包链。": "Static CGO_ENABLED=0 builds on every platform; native HTML / CSS / ES6 embedded via go:embed — no Electron, no bundler.",
      "默认 GOGC=25 / GOMEMLIMIT=32MiB（尊重外部覆盖）并配合工作集裁剪；实测 6 平台单二进制约 6.2–7.2 MiB，支持单实例防多开。": "Defaults to GOGC=25 / GOMEMLIMIT=32MiB (overrideable) with working-set trimming; measured single binaries are 6.2–7.2 MiB across 6 platforms, with single-instance guard.",
      "三端双架构安装包": "Installers for three OSes, two architectures",
      "Windows（Setup.exe / Portable.zip）、macOS（.dmg / Portable.zip）、Linux（.deb / .rpm / Portable.tar.gz）。": "Windows (Setup.exe / Portable.zip), macOS (.dmg / Portable.zip), Linux (.deb / .rpm / Portable.tar.gz).",
      "x64 与 ARM64 共 14 个预编译包，压缩包约 2.1–3.5 MiB，附 SHA256SUMS.txt 校验文件。": "14 prebuilt x64 / ARM64 packages, 2.1–3.5 MiB compressed, with SHA256SUMS.txt.",
      "安全边界": "Security",
      "双模式隔离与四层纯局域网护栏": "Dual-mode isolation & four-layer LAN-only guardrails",
      "本机控制权与局域网文件访问严格分开，默认端口固定 7010、默认仅绑定私网地址。": "Host control and LAN file access are strictly separated; port 7010 by default and private IPs only.",
      "隔离": "Isolation",
      "网络": "Network",
      "本机控制权限严格隔离": "Strict host-control isolation",
      "宿主机管理接口 /api/host/* 与访问动态仅允许 127.0.0.1 并校验启动期生成的 32 字节随机 hostToken。": "Host endpoints /api/host/* and the access feed accept only 127.0.0.1 and require a startup-generated 32-byte random hostToken.",
      "远端设备调用一律返回 403；/api/info 也不向远端泄露 hostMode 与宿主机绝对路径。": "Remote calls always get 403; /api/info never leaks hostMode or host absolute paths.",
      "文件系统与删除边界": "Filesystem & delete boundary",
      "所有文件操作经 SafeResolve 路径校验，严格限定在宿主机选定的共享根目录内。": "All file operations pass SafeResolve checks and stay inside the chosen shared root.",
      "默认禁止 Web 端物理删除磁盘文件，须显式开启 --allow-delete；不信任网络建议叠加 --pin、--readonly 或 --pause-dir。": "Web deletion is disabled unless --allow-delete is set; on untrusted networks add --pin, --readonly or --pause-dir.",
      "四层防外网护栏": "Four-layer LAN-only guardrails",
      "默认端口 7010、默认监听 lan（仅绑定 RFC1918 私网 IP 与 127.0.0.1），严禁 0.0.0.0 / :: / 公网 IP。": "Default port 7010, default host lan (RFC1918 private IPs and 127.0.0.1 only); 0.0.0.0 / :: / public IPs are forbidden.",
      "配置校验、Socket 绑定、HTTP 来源拦截与防火墙放行规则（Windows remoteip 私网段、Linux ufw）层层限制，并纳入 scripts/check 门禁守护。": "Config validation, socket binding, HTTP origin checks and private-range firewall rules (Windows remoteip, Linux ufw), guarded by scripts/check.",
      "虚拟网卡自动降权": "Automatic virtual-NIC deprioritization",
      "自动降权 WSL、Docker、VMware、Clash/Mihomo、Tailscale 等虚拟与代理网卡，排除 198.18.0.0/15 与 100.64.0.0/10。": "Deprioritizes WSL, Docker, VMware, Clash/Mihomo and Tailscale adapters, excluding 198.18.0.0/15 and 100.64.0.0/10.",
      "Windows 支持防火墙拦截检测与 UAC 一键放行；Linux 支持 ufw / firewalld 状态诊断并给出放行命令。": "Windows detects firewall blocks with one-click UAC allow; Linux diagnoses ufw / firewalld and prints allow commands.",
      "命令行与 curl": "CLI & curl",
      "也能只用命令行与 curl": "Also works with CLI and curl",
      "共 18 项启动参数；启用 PIN 时在 curl 命令中附加 -H \"X-LanBeam-Pin: <PIN>\"。": "18 startup flags; when PIN is enabled, add -H \"X-LanBeam-Pin: <PIN>\" to curl commands.",
      "CLI 共享当前目录": "Share current directory via CLI",
      "默认监听 7010，终端打印二维码": "Listens on 7010 and prints a QR code in the terminal",
      "指定目录、口令与权限": "Choose folder, PIN and permissions",
      "支持 --pin / --readonly / --pause-dir / --allow-delete / --persist / --https 等": "Supports --pin / --readonly / --pause-dir / --allow-delete / --persist / --https and more",
      "curl 快捷直传": "Quick upload with curl",
      "消息、 multipart 文件与原始流上传": "Messages, multipart files and raw stream uploads",
      "规格与源码": "Specs & source",
      "从源码运行，一条命令做全量自检": "Run from source, check everything with one command",
      "需要 Go 1.22+（CI 与 Release 流水线使用 Go 1.24）。": "Requires Go 1.22+ (CI and Release pipelines use Go 1.24).",
      "桌面模式运行": "Run in desktop mode",
      "命令行模式运行": "Run in CLI mode",
      "Windows 门禁：gofmt / vet / node --check / 全量测试": "Windows gate: gofmt / vet / node --check / full test suite",
      "桌面端双击即可打开工作台（默认不共享个人目录，需显式选择）；命令行模式默认共享当前目录，监听 7010 端口并在终端打印二维码。": "Double-click the desktop app to open the workbench (no personal folder is shared until you explicitly pick one); CLI mode shares the current directory on port 7010 and prints a QR code in the terminal.",
      "收件目录自动清理": "Automatic inbox cleanup",
      "仅对应用私有收件目录生效，默认 1 GB 容量上限 + 7 天保留期，任一超限即按最旧文件优先清理。": "Applies only to the app-private received folder: 1 GB cap + 7-day retention by default, oldest files first.",
      "后台每 10 分钟巡检并在收件完成后即时检查；严格跳过进行中上传、.lanbeam.part 分片与聊天历史，只删磁盘文件、保留聊天文字与卡片，绝不触碰用户显式共享的目录。": "Scans every 10 minutes plus right after each upload; skips active transfers, .lanbeam.part chunks and chat history, deleting disk files only while keeping messages and cards — never touching your explicitly shared folder.",
      "敏感文本自动脱敏与密文开关": "Automatic secret masking & private mode",
      "实时收发流自动识别 API Key / Token / JWT / 私钥 / 密码键值并打码，另提供单次「密文」发送开关。": "Live stream auto-masks API keys, tokens, JWTs, private keys and password values; a one-shot private toggle masks the whole message.",
      "掩码态不渲染带密链接 href；卡片支持临时显示/隐藏，点击「复制」始终复制完整原文，零外部依赖。": "Masked links never render href; cards support temporary reveal/hide while Copy always returns the full original text — zero external dependencies.",
      "空闲静默更新与 SHA-256 校验": "Idle update checks with SHA-256 verification",
      "仅在空闲时向 GitHub Releases 只读查询新版本，强制 SHA-256 校验后一键下载安装，可随时关闭。": "Read-only GitHub Releases checks while idle, verified against SHA256SUMS.txt before one-click install; can be disabled anytime.",
      "避开传输与活跃期，按天限频不打扰；白名单域名与 SHA256SUMS.txt 强校验，安装版走向导、便携版原地替换并保留 data/，绝不上传本机数据。": "Avoids active transfers, rate-limited per day, domain allowlist and mandatory SHA-256 check; installers launch the setup wizard, portable builds replace in place while preserving data/ — no local data is ever uploaded.",
      "托盘低内存待机与空闲自动暂停": "Low-memory tray standby & auto-pause",
      "关窗缩回托盘时销毁 WebView2 子进程树，空闲 10 分钟自动暂停全部共享（可自定义或关闭）。": "Closing the window destroys the WebView2 process tree; sharing auto-pauses after 10 idle minutes (configurable or off).",
      "托盘后台仅保留纯 Go 服务，真实业务活动重置计时、进行中传输不中断；自动暂停后弹气泡提醒并可一键恢复。": "Only the pure Go service stays in the tray; real activity resets the timer, active transfers are protected, and auto-pause shows a balloon notification with one-click resume.",
      "默认不共享个人目录": "No personal folder shared by default",
      "桌面端启动只呈现实时收发流与扫码区，聊天收件与历史落在应用私有 data/ 目录。": "Desktop startup shows only the live stream and QR panel; received files and history live in an app-private data/ folder.",
      "必须通过 Win32 原生选目录框显式开启目录共享；远端目录浏览/上传/下载默认 503，旧配置里保存的个人目录也不会再自动对外共享。": "Directory sharing requires an explicit pick via the native Win32 folder dialog; remote browse/upload/download return 503 by default, and previously saved personal folders are never auto-shared again.",
      "网络环境自动识别与一键加固": "Automatic network profiling & one-click hardening",
      "纯本地只读识别家庭 / 公司 / 酒店或公共 / 未知复杂网络，复杂网络下仅向宿主机弹出防护建议。": "Local-only detection classifies home, office, hotel/public and unknown complex networks; risky networks show a host-only hardening prompt.",
      "读取 WLAN SSID/加密方式、系统公用/专用/域类别、DNS 后缀与虚拟/VPN 网卡（零外网请求、零新依赖）；一键开启 HTTPS + 随机 6 位 PIN，支持手填/重新随机，按网络指纹记忆选择，换网再提示。": "Reads WLAN SSID/encryption, OS Public/Private/Domain profile, DNS suffix and virtual/VPN adapters (zero outbound requests, zero new dependencies). One click enables HTTPS plus a random 6-digit PIN (or type your own), with fingerprint-based decision memory.",
      "1 GB / 7天": "1 GB / 7 days"
    },
    "ja": {
      "LanBeam · 局域网离线快传：扫码双向收发，不经过公网云端": "LanBeam · オフライン LAN 転送：QR コードで双方向送受信、クラウド経由なし",
      "MIT License © 2026 BailiCode · 纯 Go 标准库与原生 HTML / CSS / ES6，CGO_ENABLED=0 静态构建，前端通过 go:embed 内嵌；CI 与 Release 使用 Go 1.24。": "MIT License © 2026 BailiCode · Go 標準ライブラリとネイティブ HTML / CSS / ES6、CGO_ENABLED=0 静的ビルド、go:embed で内蔵。CI / Release は Go 1.24 を使用。",
      "像聊天一样传输，一切只在本地。": "チャットのように送受信、すべてローカル内で。",
      "扫码即传，局域网离线双向收发": "スキャンして送る。オフライン LAN 双方向転送。",
      "14 个": "14 種",
      "三端 x64 / ARM64 预编译包": "3 OS × x64 / ARM64 ビルド済みパッケージ",
      "安装包压缩体积": "パッケージ圧縮サイズ",
      "零 CGO": "CGO ゼロ",
      "纯 Go 静态单二进制": "Go 静的単一バイナリ",
      "立即下载安装包": "インストーラーをダウンロード",
      "下载": "ダウンロード",
      "三步上手 ↓": "3 ステップで始める ↓",
      "v0.1.0-pre.2 预发布 · 14 个预编译包 · 附 SHA256SUMS.txt": "プレリリース v0.1.0-pre.2 · 14 種のビルド済みパッケージ · SHA256SUMS.txt 付き",
      "Windows": "Windows",
      "macOS": "macOS",
      "Linux": "Linux",
      "校验文件": "チェックサム",
      "三步上手": "クイックスタート",
      "下载、扫码、互传，三步开始": "ダウンロード・読み取り・転送の 3 ステップ",
      "1. 下载并启动": "1. ダウンロードして起動",
      "桌面端双击 LanBeam.exe；macOS / Linux 直接运行 LanBeam": "Windows は LanBeam.exe をダブルクリック、macOS / Linux は LanBeam を直接実行",
      "2. 同网扫码接入": "2. 同一ネットワークで読み取り",
      "手机与电脑连同一 Wi-Fi，扫主窗口二维码打开远端浏览器": "スマホと PC を同じ Wi-Fi に接続し、メイン画面の QR コードを読み取る",
      "3. 双向收发": "3. 双方向で送受信",
      "左侧实时流互传文字/截图/文件，右侧目录浏览与流式 .zip 打包下载": "左のライブストリームでテキスト・画像・ファイルを送受信、右でフォルダー閲覧と .zip ストリームダウンロード",
      "核心能力": "主な機能",
      "只做一个工具，把局域网互传做完整": "小さなツールで LAN 内ファイル共有を完結",
      "所有能力来自仓库 README 与 CHANGELOG，无公网云端依赖。": "すべての機能は README と CHANGELOG に基づき、公网クラウドに依存しません。",
      "全部": "すべて",
      "收发": "転送",
      "预览": "プレビュー",
      "控制": "制御",
      "体积": "軽量性",
      "不限形态双向收发": "あらゆる形式の双方向転送",
      "文字与代码实时同步、Ctrl+V 贴截图秒发、大文件流式落盘与多层目录递归上传。": "テキスト / コードのリアルタイム同期、Ctrl+V でスクリーンショット即送信、大容量ファイルのストリーム保存、階層フォルダーの再帰アップロード。",
      "256 KB 缓冲复用、无读写超时断开；下载支持 HTTP Range 断点续传，同名自动防覆盖重命名，传输中断自动清理半成品。": "256 KB バッファ再利用、読み書きタイムアウトなし。HTTP Range によるレジューム、同名時の自動リネーム、中断時の中途半端なファイル自動削除。",
      "大文件分片断点续传": "大容量ファイルの分割レジューム",
      "上传 ≥8 MB 文件时自动启用 4–16 MB 动态分片并发写入单一 .lanbeam.part 文件。": "8 MB 以上のアップロードは 4–16 MB の可変チャンクに分割し、単一の .lanbeam.part へ並列書き込みします。",
      "头/中/尾采样指纹校验，传输面板支持暂停 / 继续 / 取消，重启后仍可续传，24h 自动清理过期碎片；原 PUT /api/upload/raw 与 curl 上传保持兼容。": "先頭 / 中央 / 末尾のサンプリング finger print 検証、一時停止 / 再開 / キャンセル、再起動後もレジューム可能、24 時間で古い断片を自動削除。PUT /api/upload/raw と curl はそのまま互換。",
      "设备间 WebRTC 点对点直传": "端末間 WebRTC P2E 直接転送",
      "在线设备列表点击任意设备即可发起 DTLS 加密私聊与大文件断点直传，不经宿主机。": "オンライン端末一覧から DTLS 暗号化チャットと大容量ファイルの直接転送を開始でき、ホストを経由しません。",
      "宿主机仅通过 SSE 转发轻量信令，零新增 Go 依赖、无外网 STUN/TURN；直连失败时提示并支持一键回退公屏。": "ホストは軽量な SSE シグナリングのみ転送。Go 依存追加なし、外部 STUN/TURN なし。直結失敗時は共通ストリームへワンクリックでフォールバック。",
      "内置多类型在线预览": "多种類の内蔵プレビュー",
      "图片灯箱（上下张切换）、音视频流式播放、PDF 内嵌与 512 KB 内文本/代码预览。": "画像ライトボックス（前後切替）、音声 / 動画ストリーム再生、PDF 埋め込み、512 KB 以内のテキスト / コードプレビュー。",
      "自动识别二进制文件；.html / .svg / .xml / .js 等活跃类型内联预览降级为 text/plain; charset=utf-8，并附加 CSP: sandbox 与 nosniff 防同源 XSS。": "バイナリを自動判別。.html / .svg / .xml / .js などは text/plain; charset=utf-8 に格下げし、CSP: sandbox と nosniff で同一オリジン XSS を防止。",
      "宿主机精细控制与状态感知": "ホスト側の詳細制御と状態把握",
      "运行期热切共享目录、端口、访问口令 PIN、只读模式、删除权限与消息历史持久化。": "実行中に共有フォルダー、ポート、PIN、読み取り専用、削除権限、メッセージ履歴の永続化を切り替え可能。",
      "支持独立暂停共享目录与全局暂停共享；仅本机可见文件访问动态，内存保留最近 200 条，HTTP Range 分片 30 秒滑动窗口去重。": "フォルダー共有のみ / 全体の一時停止に対応。アクセス履歴はホストのみ表示し、直近 200 件をメモリ保持、Range 分割は 30 秒ウィンドウで重複排除。",
      "可选局域网 HTTPS 加密模式": "任意選択の LAN HTTPS 暗号化",
      "--https 一键开启，纯 Go 标准库生成持久化本地 ECDSA 根 CA 与覆盖全部私网 IP 的 TLS 1.3 证书。": "--https で有効化。Go 標準ライブラリのみで永続的なローカル ECDSA ルート CA と全私網 IP 対応の TLS 1.3 証明書を生成。",
      "支持同端口 HTTP↔HTTPS 热切换与 /api/tls/ca.crt 根证书下载；默认关闭以保持 HTTP 扫码零警告。": "同一ポートで HTTP↔HTTPS をホット切替、/api/tls/ca.crt からルート証明書を取得可能。既定はオフで HTTP QR の警告を回避。",
      "真·便携绿色模式": "真のポータブルモード",
      "程序同级存在 LanBeam.portable 标记或传入 --portable 时，配置与缓存统一存放在程序同级 data/ 目录。": "実行ファイルと同じ場所に LanBeam.portable があるか --portable を指定すると、設定とキャッシュは同階層の data/ に保存されます。",
      "不在系统目录留痕，便携包已内置标记文件，适合 U 盘携带与临时设备。": "システムディレクトリに痕跡を残さず、ポータブル版にはマーカーファイルが同梱されています。",
      "极轻体积与零 CGO": "極小サイズと CGO ゼロ",
      "全平台 CGO_ENABLED=0 静态构建，前端原生 HTML / CSS / ES6 通过 go:embed 内嵌，无 Electron 与打包链。": "全プラットフォーム CGO_ENABLED=0 静的ビルド。ネイティブ HTML / CSS / ES6 を go:embed で内蔵し、Electron もバンドラーも不要。",
      "默认 GOGC=25 / GOMEMLIMIT=32MiB（尊重外部覆盖）并配合工作集裁剪；实测 6 平台单二进制约 6.2–7.2 MiB，支持单实例防多开。": "既定は GOGC=25 / GOMEMLIMIT=32MiB（外部環境変数で上書き可）とワーキングセット削減。6 プラットフォームの単一バイナリは実測 6.2–7.2 MiB、単一インスタンス制御付き。",
      "三端双架构安装包": "3 OS × 2 アーキテクチャのインストーラー",
      "Windows（Setup.exe / Portable.zip）、macOS（.dmg / Portable.zip）、Linux（.deb / .rpm / Portable.tar.gz）。": "Windows（Setup.exe / Portable.zip）、macOS（.dmg / Portable.zip）、Linux（.deb / .rpm / Portable.tar.gz）。",
      "x64 与 ARM64 共 14 个预编译包，压缩包约 2.1–3.5 MiB，附 SHA256SUMS.txt 校验文件。": "x64 / ARM64 計 14 種、圧縮後約 2.1–3.5 MiB、SHA256SUMS.txt 付き。",
      "安全边界": "セキュリティ境界",
      "双模式隔离与四层纯局域网护栏": "2 モード分離と 4 層の LAN 専用ガードレール",
      "本机控制权与局域网文件访问严格分开，默认端口固定 7010、默认仅绑定私网地址。": "ホスト制御権と LAN ファイルアクセスを厳格に分離。既定ポートは 7010、既定バインドは私網アドレスのみ。",
      "隔离": "分離",
      "网络": "ネットワーク",
      "本机控制权限严格隔离": "ホスト制御権の厳格な分離",
      "宿主机管理接口 /api/host/* 与访问动态仅允许 127.0.0.1 并校验启动期生成的 32 字节随机 hostToken。": "ホスト管理 API /api/host/* とアクセス履歴は 127.0.0.1 のみ許可し、起動時に生成した 32 バイト乱数 hostToken を検証。",
      "远端设备调用一律返回 403；/api/info 也不向远端泄露 hostMode 与宿主机绝对路径。": "リモートからの呼び出しは常に 403。/api/info も hostMode とホストの絶対パスを漏洩しません。",
      "文件系统与删除边界": "ファイルシステムと削除の境界",
      "所有文件操作经 SafeResolve 路径校验，严格限定在宿主机选定的共享根目录内。": "すべてのファイル操作は SafeResolve で検証され、指定した共有ルート内に厳格に制限されます。",
      "默认禁止 Web 端物理删除磁盘文件，须显式开启 --allow-delete；不信任网络建议叠加 --pin、--readonly 或 --pause-dir。": "Web からの物理削除は既定で禁止。--allow-delete の明示指定が必要です。信頼できないネットワークでは --pin / --readonly / --pause-dir の併用を推奨。",
      "四层防外网护栏": "4 層の外部ネットワーク遮断",
      "默认端口 7010、默认监听 lan（仅绑定 RFC1918 私网 IP 与 127.0.0.1），严禁 0.0.0.0 / :: / 公网 IP。": "既定ポート 7010、既定リッスンは lan（RFC1918 私網 IP と 127.0.0.1 のみ）。0.0.0.0 / :: / 公網 IP は禁止。",
      "配置校验、Socket 绑定、HTTP 来源拦截与防火墙放行规则（Windows remoteip 私网段、Linux ufw）层层限制，并纳入 scripts/check 门禁守护。": "設定検証、ソケットバインド、HTTP オリジン遮断、ファイアウォール許可規則（Windows remoteip 私網、Linux ufw）の 4 層で制限し、scripts/check で担保。",
      "虚拟网卡自动降权": "仮想 NIC の自動優先度低下",
      "自动降权 WSL、Docker、VMware、Clash/Mihomo、Tailscale 等虚拟与代理网卡，排除 198.18.0.0/15 与 100.64.0.0/10。": "WSL、Docker、VMware、Clash/Mihomo、Tailscale などの仮想 / プロキシ NIC の優先度を下げ、198.18.0.0/15 と 100.64.0.0/10 を除外。",
      "Windows 支持防火墙拦截检测与 UAC 一键放行；Linux 支持 ufw / firewalld 状态诊断并给出放行命令。": "Windows はファイアウォール遮断検出と UAC ワンクリック許可に対応。Linux は ufw / firewalld 診断と許可コマンドを表示。",
      "命令行与 curl": "CLI と curl",
      "也能只用命令行与 curl": "CLI と curl だけでも使えます",
      "共 18 项启动参数；启用 PIN 时在 curl 命令中附加 -H \"X-LanBeam-Pin: <PIN>\"。": "起動オプションは 18 種。PIN 有効時は curl に -H \"X-LanBeam-Pin: <PIN>\" を追加します。",
      "CLI 共享当前目录": "CLI でカレントディレクトリを共有",
      "默认监听 7010，终端打印二维码": "既定で 7010 をリッスンし、端末に QR コードを表示",
      "指定目录、口令与权限": "フォルダー・PIN・権限を指定",
      "支持 --pin / --readonly / --pause-dir / --allow-delete / --persist / --https 等": "--pin / --readonly / --pause-dir / --allow-delete / --persist / --https などに対応",
      "curl 快捷直传": "curl で簡単アップロード",
      "消息、 multipart 文件与原始流上传": "メッセージ、multipart ファイル、生ストリームアップロード",
      "规格与源码": "仕様とソース",
      "从源码运行，一条命令做全量自检": "ソースから実行、1 コマンドで全検証",
      "需要 Go 1.22+（CI 与 Release 流水线使用 Go 1.24）。": "Go 1.22+ が必要（CI / Release は Go 1.24 を使用）。",
      "桌面模式运行": "デスクトップモードで実行",
      "命令行模式运行": "CLI モードで実行",
      "Windows 门禁：gofmt / vet / node --check / 全量测试": "Windows ゲート：gofmt / vet / node --check / 全テスト",
      "桌面端双击即可打开工作台（默认不共享个人目录，需显式选择）；命令行模式默认共享当前目录，监听 7010 端口并在终端打印二维码。": "デスクトップ版はダブルクリックでワークベンチを起動（個人フォルダーは明示的に選択するまで非共有）。CLI モードはカレントディレクトリを 7010 番ポートで共有し、端末に QR コードを表示します。",
      "收件目录自动清理": "受信フォルダーの自動クリーンアップ",
      "仅对应用私有收件目录生效，默认 1 GB 容量上限 + 7 天保留期，任一超限即按最旧文件优先清理。": "アプリ専用の受信フォルダーのみ対象。既定は 1 GB 上限 + 7 日保持で、古いファイルから順に削除。",
      "后台每 10 分钟巡检并在收件完成后即时检查；严格跳过进行中上传、.lanbeam.part 分片与聊天历史，只删磁盘文件、保留聊天文字与卡片，绝不触碰用户显式共享的目录。": "10 分ごとおよび受信完了直後に検査。進行中の転送、.lanbeam.part 断片、チャット履歴はスキップし、ディスクファイルのみ削除してメッセージとカードは保持。明示的に共有したフォルダーには触れません。",
      "敏感文本自动脱敏与密文开关": "機密テキストの自動マスキングと密文モード",
      "实时收发流自动识别 API Key / Token / JWT / 私钥 / 密码键值并打码，另提供单次「密文」发送开关。": "API キー / トークン / JWT / 秘密鍵 / パスワードを自動で伏せ字にし、1 回限りの「密文」送信も可能。",
      "掩码态不渲染带密链接 href；卡片支持临时显示/隐藏，点击「复制」始终复制完整原文，零外部依赖。": "マスク中はリンクの href を出力せず、カードで一時表示 / 非表示を切替可能。「コピー」は常に元の全文をコピーします。外部依存なし。",
      "空闲静默更新与 SHA-256 校验": "アイドル時更新チェックと SHA-256 検証",
      "仅在空闲时向 GitHub Releases 只读查询新版本，强制 SHA-256 校验后一键下载安装，可随时关闭。": "アイドル時に GitHub Releases へ読み取り専用で照会し、SHA256SUMS.txt で検証してからワンクリックでインストール。いつでも無効化可能。",
      "避开传输与活跃期，按天限频不打扰；白名单域名与 SHA256SUMS.txt 强校验，安装版走向导、便携版原地替换并保留 data/，绝不上传本机数据。": "転送中は避け、1 日あたりの回数を制限。ドメイン許可リストと SHA-256 必須検証、インストーラーはウィザード起動、ポータブル版は data/ を保持して上書き更新。ローカルデータのアップロードはありません。",
      "托盘低内存待机与空闲自动暂停": "低メモリ トレイ待機とアイドル自動一時停止",
      "关窗缩回托盘时销毁 WebView2 子进程树，空闲 10 分钟自动暂停全部共享（可自定义或关闭）。": "ウィンドウを閉じると WebView2 子プロセスツリーを破棄。アイドル 10 分で共有を自動一時停止（変更 / 無効化可）。",
      "托盘后台仅保留纯 Go 服务，真实业务活动重置计时、进行中传输不中断；自动暂停后弹气泡提醒并可一键恢复。": "トレイには Go サービスのみ残り、実際の転送アクティビティでタイマーをリセット。進行中の転送は保護され、自動停止時はバルーン通知とワンクリック再開に対応。",
      "默认不共享个人目录": "個人フォルダーは既定で非共有",
      "桌面端启动只呈现实时收发流与扫码区，聊天收件与历史落在应用私有 data/ 目录。": "起動時はライブストリームと QR のみ表示。受信ファイルと履歴はアプリ専用 data/ に保存されます。",
      "必须通过 Win32 原生选目录框显式开启目录共享；远端目录浏览/上传/下载默认 503，旧配置里保存的个人目录也不会再自动对外共享。": "共有フォルダーは Win32 ネイティブ選択ダイアログで明示的に指定する必要があります。リモートの閲覧 / アップロード / ダウンロードは既定で 503、以前保存された個人フォルダーも自動共有されません。",
      "网络环境自动识别与一键加固": "ネットワーク自動判別とワンクリック保護",
      "纯本地只读识别家庭 / 公司 / 酒店或公共 / 未知复杂网络，复杂网络下仅向宿主机弹出防护建议。": "自宅 / 会社 / ホテル・公共 / 不明な複雑ネットワークをローカルだけで判別し、危険な場合はホスト側に保護設定を提案。",
      "读取 WLAN SSID/加密方式、系统公用/专用/域类别、DNS 后缀与虚拟/VPN 网卡（零外网请求、零新依赖）；一键开启 HTTPS + 随机 6 位 PIN，支持手填/重新随机，按网络指纹记忆选择，换网再提示。": "WLAN SSID / 暗号化、OS のパブリック / プライベート / ドメイン区分、DNS サフィックス、仮想・VPN NIC を読み取るだけ（外部通信ゼロ、新規依存ゼロ）。HTTPS と 6 桁ランダム PIN をワンクリックで設定でき、手入力やネットワーク指纹による記憶にも対応。",
      "1 GB / 7天": "1 GB / 7 日"
    }
  },
  "deploy": {
    "enablePages": true,
    "enablement": true,
    "enableCloudflarePages": true,
    "customDomain": "lanbeam.bailicode.com",
    "workflowName": "pages.yml",
    "cloudflareWorkflowName": "cloudflare-pages.yml",
    "cloudflareProjectName": "lanbeam",
    "buildCommand": ""
  }
};
