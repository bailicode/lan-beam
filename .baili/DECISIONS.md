# 决策、变更与护栏台账

> 记录“为什么这么选”、中途变更、过夜默认假设，以及修 Bug 沉淀的永久护栏。

## 记录列表

### [2026-12-21] 二开摸底基线（baili-scan）

- **基线提交**：`4ec121c`（分支 `main`，`feat: initial release of LANBeam (zero-dependency LAN share & transfer server)`）
- **基线体检**：
  - 本机工具链：`go1.24.0 windows/amd64`（`go.mod` 声明 `go 1.22`），纯标准库零外部依赖。
  - 验证结果：`go vet ./...` 与 `go test -v ./...` 全部通过（共 22 个顶层测试，耗时约 0.2s）。
  - 构建产物基线：`output/lanbeam.exe` 为 `6,831,616` 字节（约 6.5 MB）。
- **护栏档位建议**：推荐 `strict`（完整护栏版），因项目涉及宿主机文件系统安全边界、Windows UAC 防火墙提权、并发流式传输及后续桌面端原生外壳改造。当前缺少一键 `scripts/check` 门禁与前端基础校验；按 `/baili-scan` 只读建档规则，本次未修改任何现有业务源码或依赖，待 `/baili-add` 阶段决定是否先补齐门禁。
- **已登记的二开诉求**：用户希望将命令行工具改造为尽一切可能最小占用内存与软件大小的桌面端，同时兼容浏览器打开，且桌面端支持收发与扫二维码。等待通过 `/baili-add` 逐题澄清关键技术边界（如原生 WebView2 外壳 vs 系统浏览器 App 模式、目标桌面平台、主动扫码方式、界面内切换目录/端口/口令等）后再拆解 TODO。

### [2026-12-21] 插单变更：T1–T6 极轻桌面端改造（Stage 0 共享契约前置）
- **来源需求**：命令行对普通人太难，改为极低内存、极小体积的桌面端，兼容浏览器打开，桌面端可收发与展示二维码。
- **影响评估**：
  - 在途任务影响：原看板为空，无冲突。
  - 共享契约波及：在 `share.Server` 新增可选本机钩子（`hostChecker` / `pausedFn`），新增 `share.Manager` 与 `/api/host/*` 本机管理接口，原有局域网浏览器与 `curl` API 100% 保持兼容。
- **插单方式**：Stage 0 共享契约前置（先 `T1` 一键门禁 + `T2` 可热重启管理器与本机 API，再依次推进 `T3`–`T6`）。
- **范围/决策调整**：
  - **Q1 外壳拍板**：纯 Go **零 CGO**、不打包浏览器内核，复用系统自带 WebView2（`github.com/wailsapp/go-webview2@v1.0.22`，纯 Go loader 不内嵌 DLL）；关闭主窗口缩回托盘时**销毁 WebView 控制器释放内存**，未装 WebView2 自动降级唤起系统浏览器。
  - **Q2 二维码拍板**：仅作为共享主机常驻展示本机高清二维码供手机扫码，不引入解码库与摄像头依赖。
  - **Q3 平台拍板**：Windows 原生极轻桌面端（`-H=windowsgui` 无黑框 + 托盘）并保留 `--cli` 命令行模式；macOS / Linux 保持 `CGO_ENABLED=0` 交叉编译，无参数启动自动唤起系统浏览器工作台。
  - **护栏档位**：正式确认启用 `strict`（完整护栏版），`T1` 先补齐一键 `scripts/check` 门禁。
  - **安全约束**：`/api/host/*` 严格要求 `RemoteAddr` 为 loopback 且携带随机 `hostToken`（Cookie 或 `X-LanBeam-Host-Token`），非本机访问一律返回 `403`；`GET /api/info` 不向远程泄露 `hostMode` 或宿主机绝对路径。

### [2026-12-21] 过夜默认决策（baili-dodo）
- **对应任务**：T1–T6
- **关键假设与自动拍板**：
  - **去掉 `pkg/webview2` 导入**：`go-webview2@v1.0.22` 的 `pkg/webview2` 在 Go 1.24 amd64 上因 `syscall.NewCallback` 参数超限触发 `init()` panic，改为通过 `ICoreWebView2Controller` vtable slot 24 直接调用 `Close()`，同时再省 ~420 KB 体积。
  - **单实例互斥跳过规则**：仅默认桌面模式且未显式指定 `--port` / `--no-single-instance` / `--cli` 时启用互斥锁，便于开发调试与并行自动化测试。
  - **纯 Go 生成 `.ico` 与 `.syso`**：零外部工具依赖生成多尺寸（16/32/48/256px）品牌图标并嵌入 `windows/amd64` 与 `windows/arm64` PE 资源。
  - **本机控制栏 UI**：采用顶部紧凑控制条 `#host-bar` + 右侧可折叠常驻白底二维码 `#host-qr-panel` + `#host-settings-modal` 弹窗；远程局域网浏览器端默认全隐藏，保持清爽。
- **新增永久护栏**：
  - 一键门禁 `scripts/check.ps1` / `scripts/check.sh`（`gofmt` + `go vet` + `node --check` + `ReadTimeout: 0` / `WriteTimeout: 0` 边界检查 + 全量 `go test`）。
  - 集成与单元测试：`internal/share/manager_test.go`、`internal/desktop/prefs_test.go`、`internal/desktop/singleinstance_windows_test.go`、`main_test.go`。

### [2026-12-21] 阶段收尾快照（v1.1 极轻桌面端 · baili-done）
- **TODO 盘点**：`T1`–`T6` 全部完成（已完成 6 · 进行中 0 · 待做 0 · 阻塞 0），无遗留项。
- **终验门禁**：`scripts/check.ps1` 退出码 `0`（0 error / 0 warning）。
- **最终产物**：`build.bat build` 产出 `output/lanbeam.exe`（`7,349,760` 字节，~7.01 MB，含 32×32 多尺寸 PE 图标）；`build.bat all` 6 平台零 CGO 全部通过。
- **实测闭环**：`--tray` 后台约 19 MB（`0` 个 WebView2 进程）；开窗（WebView2 树 109.87 MB）后 `WM_CLOSE` 缩托盘成功销毁全部 WebView2 子进程（`WebView2Procs: 1 -> 0`）；本机控制接口鉴权与远程浏览器隔离断言全部通过。
- **永久护栏清单**：`scripts/check.ps1`、`scripts/check.sh`、`internal/share/manager_test.go`、`internal/desktop/prefs_test.go`、`internal/desktop/singleinstance_windows_test.go`、`main_test.go`、`.github/workflows/ci.yml`。

### [2026-12-22] 永久护栏：独立暂停/恢复共享目录，不影响实时收发流（baili-fix）
- **根因**：`share.Manager` 仅提供全局 `paused` 开关（`SetPaused` / `POST /api/host/pause`），暂停时会调用 `srv.CloseHub()` 并拦截全部非本机请求返回 `503`，导致暂停共享目录时实时收发流（SSE 长连接、在线列表、文字/图片/文件/文件夹互传与流附件下载）一并中断；且流附件与目录浏览器共用 `/api/upload*`、`/api/download`、`/api/preview`、`/api/zip` 端点。
- **修复边界**：
  - 在 `Server` / `MessageStore` 新增独立 `DirPaused` 状态与 `SetDirPausedHook`，并在 `Manager` 提供不关闭 Hub、不重建 Server 的 `SetDirPaused` 与 `POST /api/host/dir-pause`（仅限授权 loopback，广播 `host.status`）。
  - 所有文件接口在磁盘 I/O 前执行 `isDirBlockedForRequest` 校验；流附件通过 `MessageStore.AllowsPath` 放行，流文件夹分步上传通过 `streamFolders` 追踪并在 `store.Add` 后才注销，确保 `InboxDir: "."` 或中途暂停都不会泄露非流文件或打断进行中的流上传。
  - 偏好记忆（`prefs.go`）、`--pause-dir` 参数、Windows 托盘菜单与双端 Web UI（宿主机 `#host-dir-pause-btn` / `#pane-dir-pause-btn` / `#dir-host-paused-banner`，远端 `#files-paused-state`）同步支持独立控制。
- **新增永久护栏**：
  - `internal/share/manager_test.go`：`TestManagerIndependentDirPauseKeepsLiveStreamRunning`（真 `httptest` SSE 不断连 + 全矩阵远端目录操作 503 + 流收发/下载/预览/Zip 200 + 宿主机保留预览 + UI 元素断言）
  - `internal/share/manager_test.go`：`TestDirPauseWithInboxAtRootDoesNotLeakSiblingFiles`（`InboxDir: "."` 防泄露同级文件）
  - `internal/share/manager_test.go`：`TestDirPauseMidStreamFolderUpload`（流文件夹上传中途暂停不断传）
  - `internal/desktop/prefs_test.go` & `main_test.go`：`DirPaused` 偏好往返与 `--pause-dir` 合并优先级测试

### [2026-12-22] 永久护栏：Enter 发送、暂停扫码友好页、暂停实时广播与 Hub 永久关闭修复（baili-fix）
- **根因**：
  1. 实时收发流 `#msg-input` 仅监听 `Ctrl/Cmd+Enter`，普通 `Enter` 只能换行且缺少防重入保护。
  2. 宿主机暂停共享时，`Manager.Handler()` 对全部非本机请求（含浏览器扫码 `GET /`）统一返回 503 原始 JSON。
  3. `Manager.SetPaused(true)` 直接调用 `srv.CloseHub()`，既未向已连接客户端广播 `host.status`，又把 `h.closed` 永久置为 `true`，导致「暂停 → 恢复」后所有客户端（含本机与远端）无法再接收 SSE 事件；前端亦忽略 `data.paused === true` 且缺少 `#paused-screen` 提示遮罩与自动重连。
- **修复边界**：
  - `internal/share/hub.go`：在 `Client` 记录 `isLoopback`，新增 `BroadcastAndDisconnectRemote`（保证入队帧后仅关闭并移除非 loopback 客户端，保持 `h.closed == false` 与本机 SSE 长连接不断开，并广播最新 `peers`）。
  - `internal/share/server.go`：新增 `hostPausedMessage`/`hostResumedMessage` 与 `NotifyPausedAndDisconnectRemote`；`/api/info` 基础字段返回 `paused`（不泄露 `hostMode`/`rootDir`）；`handleEvents` 在发出 `connected` 前复查暂停状态关闭竞态窗口。
  - `internal/share/manager.go`：`SetPaused(true)` 改为广播后断连远端；暂停态下远端 `GET /api/info` 返回精简 200 JSON、浏览器 `GET/HEAD` 非 API 页面请求返回自包含 503 友好 HTML 页（内嵌 SVG、转义标题、自动轮询 `/api/info` 恢复刷新）、API 请求返回结构化 503 JSON（`code: "HOST_PAUSED"`, `paused: true`）。
  - `internal/share/web/`：`#msg-input` 改为 `Enter` 发送 / `Shift+Enter` 换行（通过 `shouldSendOnKeydown` 保护输入法组合态 `isComposing`/`keyCode === 229` 及 `btn-send.disabled` 防重入）；新增 `#paused-screen` 遮罩、SSE `host.status` / `es.onerror` 探测 / 503 JSON / 登录 503 统一联动与恢复自动重连。
- **新增永久护栏**：
  - `internal/share/manager_test.go`：`TestManagerPausedFriendlyHTMLAndAPISemantics`（暂停扫码友好 HTML + XSS 转义 + HEAD + 精简 `/api/info` 防泄露 + API `HOST_PAUSED` 503 + 宿主机 200 + 恢复后 200）
  - `internal/share/manager_test.go`：`TestManagerPauseBroadcastsToAllClientsAndAllowsResumeReconnect`（3 端并发 SSE 实时收到暂停通知 + 远端断连/本机不断连 + 恢复后远端重连并收到广播 + 二次暂停周期）
  - `internal/share/manager_test.go`：`TestEmbeddedWebUIPauseAndEnterToSendGuardrails`（内嵌 `index.html`/`app.js` 关键契约与输入法防误发断言）

### [2026-12-22] 永久护栏：桌面默认三栏布局（DPI 适配）与窗口大小持久化记忆（baili-fix）
- **根因**：
  1. `internal/desktop/app_windows.go` 启用了 `PER_MONITOR_AWARE_V2` DPI 感知，却硬编码未缩放的物理像素窗口尺寸 `1220×780`（最小 `780×540`）；在 125%–200% 缩放屏下，WebView2 CSS 视口宽跌破 `style.css` 的 `@media (max-width: 1023px)` 断点，导致「共享目录」与「手机扫码」被折叠进单栏移动 Tab。
  2. `desktop.Preferences` 缺少窗口尺寸/最大化字段，`main.go` 的 `OnConfigChanged` 每次保存都会整表覆盖 `config.json`，`app_windows.go` 也未采集和恢复窗口尺寸。
- **修复边界**：
  - `internal/desktop/prefs.go` & `desktop.go`：新增 DIP（96 DPI）窗口状态 `WindowState`、默认 `1280×800` / 最小 `720×520`、缩放与裁剪函数（`ScaleDIP`/`PixelsToDIP`/`NormalizeWindowState`/`ResolveWindowRect`）、`Preferences` 窗口字段及互斥锁安全合并更新 `UpdatePreferences` / `ApplyOptions` / `ApplyWindowState`。
  - `main.go`：`OnConfigChanged` 与 `OnWindowStateChanged` 统一通过 `UpdatePreferences` 合并写入，互不覆盖。
  - `internal/desktop/app_windows.go`：启动与重建窗口按系统 DPI 与工作区（`SPI_GETWORKAREA`）计算物理尺寸并支持最大化恢复；`wmGetMinMax` 按窗口 DPI 缩放最小尺寸；在 `wmExitSizeMove`、最大化/还原 `wmSize`、`wmClose` 与 `quit` 采集 DIP 尺寸与最大化态，最小化态仅回填 `rcNormalPosition` 防止误写 `-32000`。
  - `internal/share/web/style.css` & `app.js`：补充 `1320px`/`1140px` 紧凑三栏断点，将移动端单栏折叠断点从 `1023px` 降至 `899px`（`app.js` 收口为 `MOBILE_BREAKPOINT = 900` 与 `isMobileViewport()`），保证 1080p@200%（960 CSS px）等桌面窗口仍完整显示三栏。
- **新增永久护栏**：
  - `internal/desktop/prefs_test.go`：`TestPreferencesWindowStatePersistenceAndSafeMerge`（窗口几何往返 + 选项与窗口状态互不覆盖）
  - `internal/desktop/prefs_test.go`：`TestResolveWindowRectDPIAndThreePaneDefault`（覆盖 `1366×728@100%` 至 `3840×2064@200%` 全矩阵工作区不越界且 CSS 宽 ≥ `900px`、跨 DPI 往返幂等、最大化保留常规尺寸与异常极值裁剪）
  - `internal/share/manager_test.go`：`TestEmbeddedWebUIThreePaneLayoutGuardrails`（内嵌 `style.css`/`app.js` 三栏断点与 `MOBILE_BREAKPOINT = 900` 守卫，禁回退 `1023px`/`1024`）

### [2026-12-22] 插单变更：T7 客户端文件查看/下载感知闭环
- **来源需求**：新增客户端下载/查看共享目录文件时，服务端（宿主机）能实时感知哪些文件被查看/下载。
- **影响评估**：`T1`–`T6` 已全部 `[x]` 完成，无在途 `[~]` 冲突；需在 `internal/share/files.go` 的预览/下载/打包入口埋点，扩展 `Hub` 支持 `BroadcastHostOnly` 与 `PeerNameByIP`，新增仅本机鉴权的 `GET/DELETE /api/host/access-logs` 接口。
- **插单方式**：顺延追加（保留 `T1`–`T6` 编号不变，新增 `T7`）。
- **范围/决策调整**：
  - **Q1 展示形态**：宿主机顶部控制栏「访问动态」按钮（带未读角标 + 明细弹窗 + 一键清空）+ 实时 Toast 提醒 + 文件列表行 `👁 / ⬇` 累计次数角标；远端彻底隐藏隔离。
  - **Q2 记录与留存**：仅记录远端设备的预览/下载/打包下载（排除宿主机本机自查、30s 滑动窗口合并 `Range` 分片、关联在线设备昵称与 IP），仅存内存（最近 200 条 + 单文件累计次数）。

### [2026-12-22] 永久护栏：T7 客户端文件查看/下载感知与本机隔离（baili-do）
- **实现摘要**：
  - 新增 `internal/share/accesslog.go`（`AccessLogStore`）：内存保留最近 200 条（新到旧）+ 单文件累计预览/下载次数；`Range` 续传/分片按 `30s` 滑动窗口合并去重；支持一键清空。
  - `internal/share/hub.go` & `server.go` & `files.go` & `manager.go`：`Client` 记录 `isHost`，新增 `RegisterWithRole`、`BroadcastHostOnly` 与 `PeerNameByIP`；在下载（含 `inline=1` 预览）、文本预览、流式 Zip（单目录/多选）埋点，自动排除宿主机/loopback 自查与 `HEAD` 请求；新增仅本机鉴权的 `GET/DELETE /api/host/access-logs` 与仅推本机的 `host.access` / `host.access.cleared` SSE 事件。
  - `internal/share/web/`：宿主机 `#host-bar` 新增「访问动态」按钮与未读角标 `#host-access-badge`、筛选/清空明细弹窗 `#host-access-modal`、实时 Toast 提醒，以及共享目录文件行内 `👁 / ⬇` 累计次数角标；远端彻底隐藏隔离。
- **新增永久护栏**：
  - `internal/share/manager_test.go`：`TestAccessLogStoreCapAndDedupWindow`（30s `Range` 滑动去重、非 `Range` 实时计次、200 条上限保留最新且累计次数准确）
  - `internal/share/manager_test.go`：`TestHostFileAccessTrackingIsolationAndRangeDedup`（真 `httptest` 验证预览/内联预览/下载/单目录与多选 Zip 实时推送 `host.access`、本机自查与 `HEAD` 不记录、`Range` 分片去重、远端 SSE 零泄露、远程/无 Token 访问 `403`、清空联动 `host.access.cleared`）
  - `internal/share/manager_test.go`：`TestEmbeddedWebUIAccessLogGuardrails`（内嵌 `index.html`/`style.css`/`app.js` 关键控件与事件钩子断言）

### [2026-12-22] 永久护栏：性能与内存极致优化（同比 LANDrop 72.8 MB）
- **根因**：
  1. WebView2 默认开启完整 GPU 合成器与 4 光栅线程（仅 GPU 单进程提交内存高达 `169.6 MB`，整树 `108.6 MB` PrivWS / `268.2 MB` Commit）。
  2. 失焦/最小化时未调用 `ICoreWebView2_19::PutMemoryUsageTargetLevel(LOW)` 与进程树工作集裁剪。
  3. Go 后端默认 `GOGC=100`、启动防火墙检测一次性读取全部 `netsh` 输出到内存、文件流与 Zip 每次分配 256 KB 缓冲、预览小文件固定分配 512 KB；前端含 `backdrop-filter: blur(2px)`、`drop-shadow`、全量重绘消息列表、无节流进度刷新与未释放媒体 `src`。
- **三层优化边界**：
  - **Go 运行时与后端**：`main.go` 调优 `GOGC=25` / `GOMEMLIMIT=32MiB`（尊重环境变量覆盖）；`firewall.go` 新增流式 `AnalyzeWindowsFirewallReader` 且防火墙关闭时短路不启第二个 `netsh`；`files.go` 复用 `sync.Pool` 256 KB 缓冲并按文件大小收紧预览缓冲；`store.go` 删除置零、清空释放底层数组；`qrcode.go` 零 `fmt.Fprintf` 构建 SVG + `server.go` 有界 QR 缓存（16 项）。
  - **WebView2 低内存外壳（`internal/desktop/webview2_mem_windows.go`）**：零 CGO / 禁导 `pkg/webview2`，实测锁定最优参数组合（`--disable-gpu` + `--disable-gpu-compositing` + `--disable-software-rasterizer` + `--renderer-process-limit=1` + `--num-raster-threads=1` + `--enable-low-end-device-mode` + `--js-flags=--optimize-for-size` + 精简 `--disable-features`）；通过直连 COM vtable（`ICoreWebView2::GetBrowserProcessId` slot 37、`ICoreWebView2_19::PutMemoryUsageTargetLevel` slot 120）在失焦/最小化时切换 LOW 模式并仅裁剪本进程 `msedgewebview2.exe` 子树工作集（`SetProcessWorkingSetSizeEx`），关窗与启动后同步裁剪自身。
  - **前端渲染与 DOM**：移除 `backdrop-filter` 与 logo `drop-shadow`；列表项启用 `content-visibility: auto`；消息增量增删（`appendMessageCard` / `removeMessageCard`）与 `DocumentFragment` 批量插入；图片 `decoding: 'async'`；传输队列 120ms 节流；关闭预览显式 `releasePreviewMedia()`；`host.status` / `host.access` 按需局部刷新；宿主机 QR 按 URL 缓存避免重复拉取。
- **实机对比（WebView2 159.0.4402.72，隔离 UserDataDir）**：
  - 基线旧版 `output/lanbeam.exe`（7 进程）：PrivWS **108.6 MB**（任务管理器 106.8 MB），Commit **268.2 MB**（GPU 单进程 169.6 MB）。
  - LANDrop（用户截图，5 进程）：PrivWS **72.8 MB**。
  - Candidate 1（`--in-process-gpu`，6 进程）：PrivWS `8.4 → 13.4 MB`，Commit `247.3 MB`。
  - Candidate 3（`--disable-gpu` + `--lite-mode` + `NetworkServiceInProcess`，7 进程）：PrivWS `83.8 → 46.2 → 53.6 MB`，Commit `131.7 → 148.8 MB`。
  - **最终方案 Candidate 2（`--disable-gpu` + `--disable-gpu-compositing` + `--disable-software-rasterizer` + `--js-flags=--optimize-for-size`，7 进程）**：PrivWS **`82.5 MB`（2s trim 前）→ `7.1 MB`（6s trim 后）→ `12.6 MB`（10s 稳态）**，Commit **`132.9 → 136.6 MB`**（砍半，实省 ~132 MB）。
  - 后台托盘模式（`--tray`，1 进程）：PrivWS **`1.6 MB`**。
- **新增永久护栏**：
  - `internal/desktop/webview2_mem_windows_test.go`：`TestWebView2LowMemoryArgsAndGUID`
  - `internal/share/firewall_test.go`：`TestAnalyzeWindowsFirewallReaderParity`
  - `internal/share/server_test.go`：`TestQRCacheAndStoreMemoryHygieneAndSmallPreview`
  - `internal/share/manager_test.go`：`TestEmbeddedWebUIPerformanceGuardrails`

### [2026-12-22] 插单变更：T8–T9 便携模式、三端安装/绿色包构建与 GitHub Release Action
- **来源需求**：创建 GitHub Action 构建发布应用，支持三端、支持安装版与绿色版（带 `Portable` 字样），产物统一首字母大写 `LanBeam`，Release 页面参考下载矩阵表与折叠 SHA-256 校验表。
- **影响评估**：`T1`–`T7` 已全部 `[x]` 完成，无在途 `[~]` 冲突；需将 `main.go` 中 `appVersion` 由 `const` 改为可注入的 `var`、`appName` 统一为 `LanBeam`，扩展 `internal/desktop/prefs.go` 与 `app_windows.go` 支持真便携 `data/` 目录，不改动局域网 HTTP/SSE 接口与 `CGO_ENABLED=0` 基线。
- **插单方式**：顺延追加（保留 `T1`–`T7` 编号不变，新增 `T8`、`T9`）。
- **范围/决策调整**：
  - **Q1 三端打包矩阵**：主流实用组合——Windows（x64 / arm64）`Setup.exe` + `Portable.zip`；macOS（Intel x64 / Apple Silicon arm64）`.dmg` + `Portable.zip`；Linux（x64 / arm64）`.deb` + `.rpm` + `Portable.tar.gz`。Windows 安装器采用本机与 GitHub `windows-latest` 均预装的 NSIS 3（`MUI2` + `MultiUser`，单用户默认 / 全用户可选），支持本地直接编译实测。
  - **Q2 真便携绿色模式**：绿色包内置 `LanBeam.portable` 标记文件（同时支持 `--portable` 启动参数）；检测到即把 `config.json` 与 Windows WebView2 缓存全部落盘至程序同级（macOS 为 `.app` 同级）`data/` 目录，安装版继续使用系统标准用户目录。
  - **Q3 触发与发布策略**：推送 `v*` Tag 自动过门禁并三端并行构建发布 Release（含 `-beta`/`-rc` 自动标为 Pre-release，附截图同款 Download 矩阵表与折叠 SHA-256 表及 `SHA256SUMS.txt`）；同时支持 Actions 页面 `workflow_dispatch` 手动触发与 Draft 草稿试跑。

### [2026-12-22] 永久护栏：T8–T9 便携模式、三端发布打包与 Action 校验（baili-dodo）
- **关键实现决定**：
  - `main.go` 将 `appName` 统一为 `"LanBeam"`、`appVersion` 改为 `var` 支持 `-ldflags "-X main.appVersion=..."` 注入，并在 `boolFlagNames` 注册 `"portable": true` 防吞位置参数；`internal/desktop/prefs.go` 提供跨平台 `ResolveStoragePathsForExecutable`，兼容 macOS `.app/Contents/MacOS` 同级 `data/` 与 Unix 旧 `LANBeam/config.json` 升级读取。
  - `scripts/release/package-windows.ps1` 显式传入 `/INPUTCHARSET UTF8` 给 `makensis`（修复本地实测 NSIS 3 按 ANSI 解析中文 `LangString` 报错的隐患），并保持 PowerShell 5.1 与 7 双兼容。
  - `cmd/release-helper` 保持零外部依赖（不改 `go.mod`），纯标准库生成 macOS `AppIcon.icns`（16/32/128/256/512px PNG chunk）、三端 `Portable` 压缩包、`SHA256SUMS.txt`、Download 矩阵表 + 折叠 SHA-256 校验表及 NSIS 4 段 `VIProductVersion`。
- **新增永久护栏**：
  - `internal/desktop/prefs_test.go`：`TestResolveStoragePathsPortableAndStandard`
  - `main_test.go`：`TestParseCLIArgsPortableAndVersion`
  - `cmd/release-helper/main_test.go`：`TestNormalizeWinVersion`、`TestBuildICNSFromProjectIcon`、`TestBuildPortableArchives`、`TestGenerateReleaseNotesAndChecksums`、`TestReleaseWorkflowAndTemplatesGuardrails`
  - `.github/workflows/ci.yml`：新增 6 目标 `LanBeam` / `LanBeam.exe` 产物存在性断言
