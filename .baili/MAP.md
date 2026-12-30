# 项目结构地图

> 本文件由 `/baili-scan` 创建，在 v1.1 极轻桌面端改造（`/baili-dodo`）完成后同步刷新。

## 技术栈

- **后端与单二进制构建**：Go 1.22（`go.mod` 声明，本机实测 `go1.24.0 windows/amd64`），`CGO_ENABLED=0` 零 CGO 静态交叉编译。
- **桌面外壳（仅 Windows）**：复用系统自带 WebView2（`github.com/wailsapp/go-webview2@v1.0.22` 的 `pkg/edge` + `webviewloader`，纯 Go loader 不内嵌 DLL，不依赖 `pkg/webview2`）+ 原生 Win32 系统托盘 + `IFileOpenDialog` 原生选目录。Linux / macOS 保持纯标准库无参数自动唤起系统浏览器。
- **前端工作台**：原生 HTML / CSS / ES6 JavaScript（无框架、无构建打包器），由 `internal/share/assets.go` 通过 `//go:embed web/*` 嵌入二进制离线运行。
- **产物基线（含多尺寸 `.ico` 图标资源）**：Windows amd64 GUI 单文件 `output/LanBeam.exe` 约 **9.57 MB**（10,034,688 B，零 CGO、零新增外部依赖）。

## 目录职责表

| 路径 | 职责（人话） | 关键文件 |
| :--- | :--- | :--- |
| `/`（项目根） | 程序入口（默认桌面模式，支持 `--cli` / `--tray` / `--portable` / `--no-deelevate`）、参数解析与偏好合并、变更与跨平台换行配置 | `main.go`、`main_test.go`、`CHANGELOG.md`、`.gitattributes` |
| `internal/desktop/` | Windows 零 CGO 极轻桌面壳（托盘菜单、按需创建与关窗销毁 WebView2、缺 WebView2 自动降级浏览器、高权限自动经 Explorer 降权重启、原生选目录、父控制台挂载、单实例互斥、优雅自重启与熔断、安全解压与便携版原地更新替换）及跨平台偏好记忆 | `app_windows.go`、`app_other.go`、`elevate_windows.go`、`elevate_other.go`、`elevate_windows_test.go`、`restart.go`、`restart_test.go`、`updater_zip.go`、`updater_windows.go`、`updater_other.go`、`updater_test.go`、`dialog_windows.go`、`console_windows.go`、`singleinstance_windows.go`、`prefs.go`、`icon.go`、`assets/lanbeam.ico` |
| `internal/share/` | 核心 HTTP/HTTPS/SSE 服务端、可热重启 `Manager` 与 `/api/host/*` 本机控制接口、口令鉴权、消息仓库、远端文件访问感知仓库、托盘空闲自动暂停状态机、空闲静默更新检查与下载校验 `updater.go`、分片断点续传 `resumable.go`、收件目录自动清理 `cleanup.go`、可选纯 Go TLS/本地 CA `tls.go`、纯本地只读网络环境识别与指纹记忆 `network.go`、流式上传与 Zip、路径防穿越、网卡筛选、ECC Level H + 中心 L LOGO 的 QR 编码器、Win/Linux 防火墙诊断与放行 | `manager.go`、`manager_test.go`、`host_upload.go`、`host_upload_test.go`、`updater.go`、`updater_test.go`、`resumable.go`、`resumable_test.go`、`cleanup.go`、`cleanup_test.go`、`network.go`、`network_test.go`、`rtc_signal_test.go`、`tls.go`、`tls_test.go`、`trayidle.go`、`trayidle_test.go`、`sensitive_test.go`、`server.go`、`files.go`、`store.go`、`accesslog.go`、`hub.go`、`auth.go`、`config.go`、`pathutil.go`、`netinfo.go`、`qrcode.go`、`firewall*.go`、`assets.go` |
| `internal/share/web/` | 双模式内嵌工作台：远程端仅见双栏收发与设备间 WebRTC 点对点直连弹窗 `#p2p-modal`；本机授权端额外显示宿主机控制条 `#host-bar`、常驻高清二维码侧栏 `#host-qr-panel` 与服务设置弹窗 `#host-settings-modal`（含收件目录自动清理开关/阈值/立即清理、HTTPS 开关与证书下载）、复杂网络防护建议弹窗 `#network-guard-modal`（一键 HTTPS + 随机/手填 6 位 PIN、按网络指纹记忆）；内置零依赖敏感文本脱敏模块 `sensitive.js` 与 WebRTC DTLS 点对点引擎 `webrtc.js` | `index.html`、`app.js`、`sensitive.js`、`webrtc.js`、`style.css`、`tokens.css`、`logo.svg`、`ui-icons.js` |
| `cmd/release-helper/` | 零外部依赖发布助手（`icns` 生成 macOS `.icns`、`portable` 打三端 `Portable` 包、`notes` 生成 Release 下载矩阵表与折叠 SHA-256 表及 `SHA256SUMS.txt`、`winver` 规范 NSIS 版本号） | `main.go`、`main_test.go` |
| `packaging/` | 三端打包模板（Windows NSIS `MultiUser` 安装脚本、macOS `Info.plist.tmpl`、Linux `nfpm.yaml.tmpl` 与 `.desktop`） | `windows/installer.nsi`、`macos/Info.plist.tmpl`、`linux/nfpm.yaml.tmpl`、`linux/lanbeam.desktop` |
| `scripts/` | 一键 `strict` 质量门禁（`gofmt` + `go vet` + JS 语法 + 无超时与纯局域网安全边界检查 + 全量 `go test`）、跨平台构建脚本与三端发布打包脚本 | `check.ps1`、`check.sh`、`build.bat`、`build.sh`、`release/package-windows.ps1`、`release/package-macos.sh`、`release/package-linux.sh` |
| `.github/workflows/` | 三平台门禁 + 6 目标零 CGO 交叉编译 CI，`v*` Tag / 手动触发三端安装与便携包发布 Release 流水线，以及 Landing 官网双平台静态部署（GitHub Pages + Cloudflare Pages） | `ci.yml`、`release.yml`、`pages.yml`、`cloudflare-pages.yml` |
| `output/` / `dist/` | 构建产物目录与发布打包目录（均被 `.gitignore` 忽略） | `LanBeam.exe`、`windows-*`、`linux-*`、`darwin-*`、`LanBeam-<ver>-*` |

## 核心链路

### 1. 桌面模式启动与按需 WebView2 生命周期

1. `main.go` 解析参数（无 `--cli` 则进入 `runDesktop`）→ 启用 Windows 单实例互斥锁（再次双击唤起已有窗；`--cli` / `--no-single-instance` / 显式 `--port` 可跳过）。
2. 加载用户配置 `LANBeam/config.json` 与 CLI 显式覆盖项 → `share.NewManager` 启动 HTTP 服务并生成 32 字节随机 `hostToken`。
3. `desktop.Run` 创建隐藏托盘窗口并挂载图标；非 `--tray` 时先检测系统 WebView2：已安装则按需创建窗口加载 `http://127.0.0.1:<port>/?host_token=<token>`（写 HttpOnly Cookie 后 302 去参数），未安装则自动降级唤起系统浏览器。
4. 关闭主窗口（`WM_CLOSE`）时不退出进程：调用 `ICoreWebView2Controller::Close`（vtable slot 24）+ `Release` + 销毁窗体 + `GC/FreeOSMemory`，彻底释放 `msedgewebview2.exe` 内存，后台仅留纯 Go 托盘服务。

### 2. 双模式收发与本机安全隔离

1. 远端局域网浏览器 / 手机扫码访问 `GET /`：不显示宿主机控制栏与常驻二维码侧栏；`GET /api/info` 不返回 `hostMode`/`rootDir`；调用 `/api/host/*` 一律返回 `403`。
2. 本机宿主机管理接口 `/api/host/*` 严格要求 `RemoteAddr` 为 loopback 且携带 `hostToken`（Cookie 或 `X-LanBeam-Host-Token`），支持运行期热切目录/口令/权限、改端口自动跳转、暂停/恢复（拦截远端 503）、刷新网卡、一键 UAC 放行防火墙、收件目录清理（`GET /api/host/inbox-cleanup`、`POST /api/host/inbox-cleanup/run`）与原生选目录上传（`POST /api/host/pick-folder` `apply:false` + `POST /api/host/upload-folder`）、本地只读网络环境评估与指纹记忆（`GET /api/host/network`、`POST /api/host/network/decision`）。桌面端点击「文件夹」先弹 Win32 原生选目录，再经共享 2 秒顶部悬浮 Toast 读条（可取消）后由宿主机复制目录，规避 Chromium `webkitdirectory` 原生上传确认弹窗。

## 常用命令

- **一键门禁（strict）**：`powershell -ExecutionPolicy Bypass -File scripts/check.ps1` 或 `bash scripts/check.sh`
- **构建 Windows 桌面单文件**：`scripts\build.bat build`（零 CGO + `-H=windowsgui`，按需生成并清理 `.syso`）
- **构建 Windows 控制台版**：`scripts\build.bat cli`
- **全平台 6 目标交叉编译**：`scripts\build.bat all` 或 `./scripts/build.sh all`
- **开发运行**：`go run .`（桌面）或 `go run . --cli`（命令行）
- **用户偏好与缓存路径**：标准模式配置 `<UserConfigDir>/LanBeam/config.json`（兼容旧 Unix `LANBeam/config.json`）、WebView2 缓存 `<UserCacheDir>/LanBeam/WebView2`；便携模式（存在 `LanBeam.portable` 或传 `--portable`）统一存 `<程序目录>/data/config.json` 与 `<程序目录>/data/WebView2`（macOS 为 `LanBeam.app` 同级 `data/`）；可选消息持久化 `<RootDir>/.lanbeam/history.json`。
- **本地 Windows 发布打包**：`powershell -ExecutionPolicy Bypass -File scripts/release/package-windows.ps1 -Version 1.1.0 -Arch all -OutDir dist`

## 已知约束与雷区

1. **`go-webview2/pkg/webview2` 在 Go 1.24 amd64 上 `init()` 会 panic**：`internal/desktop/app_windows.go` 已刻意仅导入 `pkg/edge` + `webviewloader`，并通过 vtable slot 24 调用 `ICoreWebView2Controller::Close`，切勿重新导入 `pkg/webview2`。
2. **`ReadTimeout` 与 `WriteTimeout` 必须保持 `0`**：`server.go` 与 `manager.go` 均受 `scripts/check` 边界检查守护，防大文件与 SSE 长连接断连。
3. **Windows 文件锁与安全红线**：`files.go` 必须先 `Close` 再 `Remove`；所有文件接口必须经过 `pathutil.go` 的 `SafeResolve` / `ValidateRelPath`。
4. **Win32 `go vet` 检查**：在 `wndProc` / 剪贴板写入中禁止把 `uintptr` 直接转为 `unsafe.Pointer`，统一使用 `RtlMoveMemory`。
5. **纯局域网安全红线**：默认端口固定 `share.DefaultPort = 7010`、监听模式固定 `share.DefaultHost = "lan"`，严禁在 `config.go` / `main.go` 出现 `"0.0.0.0"`（由 `scripts/check` 强校验）。
6. **大文件集中度**：`app.js`、`style.css`、`files.go` 体量较大，修改前须先划定局部范围。
7. **Chromium 目录上传原生弹窗不可由页面 JS 关闭**：`<input webkitdirectory>` 选完目录后浏览器内核强制弹出「是否将 N 个文件上传到此站点？」；桌面端必须走 `desktop.PickFolderWithTitle` + `/api/host/upload-folder`，远端浏览器仅能回退 `webkitdirectory` 或拖拽目录（`scanDirEntry`）。
