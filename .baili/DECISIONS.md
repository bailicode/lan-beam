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

### [2026-12-24] 插单变更：T10 托盘空闲自动暂停全部共享（默认开启、10 分钟可自定义）
- **来源需求**：应用进入托盘后，10 分钟服务端或客户端没有使用则关闭所有共享；默认开启，用户可以主动关闭，且支持自定义空闲时长。
- **影响评估**：`T1`–`T9` 已全部 `[x]` 完成，无在途 `[~]` 冲突；需扩展 `share.Options`、`HostStatus`/`HostConfigPatch`、`Manager`（新增 `POST /api/host/tray-idle`）、`desktop.Preferences`、Windows 托盘壳 `app_windows.go` 与 Web「服务设置」弹窗，不影响局域网远端 API 与 `--cli` 模式。
- **插单方式**：顺延追加（保留 `T1`–`T9` 编号不变，新增 `T10`）。
- **范围/决策调整**：
  - 超时动作复用现有 `SetPaused(true)`（断开远端 SSE、远端显示友好暂停页、程序仍留在托盘低内存待机并弹托盘气泡）；重新打开主窗口不会意外自动恢复，需手动点「恢复全部」。
  - 仅统计真实业务活动（收发/删清消息、上传、下载/预览/打包、浏览/新建/删除目录、宿主机控制等），排除 SSE 心跳、`/api/info` 轮询、`/api/host/status` 与静态资源；进行中的上传/下载/打包任务受保护不会被中途打断。
  - 默认开启且默认 `10` 分钟（旧版 `config.json` 缺字段自动默认开启并取 `10` 分钟）；支持在 Web「服务设置」弹窗自定义 `1~1440` 分钟及开关，并在 Windows 托盘右键菜单提供一键开关；`--cli` 模式不启用。

### [2026-12-24] 永久护栏：T10 托盘空闲自动暂停共享（baili-do）
- **实现摘要**：
  - `internal/share/config.go`：新增 `DefaultTrayIdlePauseMinutes=10`、`MinTrayIdlePauseMinutes=1`、`MaxTrayIdlePauseMinutes=1440` 及 `TrayIdleAutoPauseDisabled`、`TrayIdleMinutes`（`0` 归一化为 `10`，越界返回校验错误）。
  - `internal/share/trayidle.go` & `manager.go`：新增真实业务活动判定 `isTrackableActivityRequest`（排除 SSE `/api/events`、`/api/info`、`/api/host/status` 与静态资源）、进行中请求计数保护（`beginActivity`）、可注入时钟/单位的空闲定时器（`SetInTray` / `SetAutoPausedHook` / `SetTrayIdleAutoPause` / `onTrayIdleTimerFired`），扩展 `HostStatus` / `HostConfigPatch` 与仅本机鉴权的 `POST /api/host/tray-idle`；超时原子置 `paused=true` 后复用 `NotifyPausedAndDisconnectRemote` 并触发回调。
  - `internal/desktop/prefs.go`、`main.go`、`internal/desktop/app_windows.go`：偏好持久化与旧配置默认开启兼容（非法分钟数启动回落默认 `10`）；Windows 托盘壳在 `StartInTray`/关窗入托盘/降级浏览器时开启计时，开窗时取消计时（自动暂停后开窗不误恢复），右键菜单新增「托盘空闲 N 分钟自动暂停」勾选开关，自动暂停弹出系统气泡通知并更新托盘提示。
  - `internal/share/web/`：「服务设置」弹窗新增 `#hs-tray-idle-auto-pause` 开关与 `#hs-tray-idle-minutes` 自定义分钟数输入（`1~1440`，关闭开关时禁用输入框）并与 SSE `host.status` 实时同步。
- **新增永久护栏**：
  - `internal/share/trayidle_test.go`：`TestManagerTrayIdleDefaultsValidationAndAuth`、`TestManagerTrayIdleAutoPauseBehaviorAndProtections`（7 个端到端场景：空闲自动暂停+SSE/轮询不误保活、开窗不误恢复、手动恢复重新计时、真实活动重置、进行中慢上传不断传、开窗取消计时、开关关闭/重新开启）、`TestEmbeddedWebUITrayIdleGuardrails`
  - `internal/desktop/prefs_test.go`：`TestPreferencesTrayIdleDefaultsLegacyAndRoundTrip`
  - `main_test.go`：`TestMergeDesktopPrefsTrayIdleSettings`

### [2026-12-24] 插单变更：T11 服务设置口令密码框与实时收发流敏感文本脱敏
- **来源需求**：1. 设置里的口令采用密码形式，不明文显示；2. 实时收发流如果发送密钥、密码等敏感信息文本则使用 `****` 号代替显示，复制是完整的文本信息。
- **影响评估**：`T1`–`T10` 已全部 `[x]` 完成，无在途 `[~]` 冲突；`#hs-pin` 密码框改造为纯前端交互；实时收发流仅在 `share.Message` 新增向后兼容可选字段 `Sensitive bool`（`json:"sensitive,omitempty"`），不影响旧版 `POST /api/messages`、持久化历史或 `curl` 调用；与既有架构及 `strict` 护栏无冲突。
- **插单方式**：顺延追加（保留 `T1`–`T10` 编号不变，新增 `T11`）。
- **范围/决策调整**：
  - **Q1 识别与打码方式**：采用 **自动识别 + 手动单次「🔒 密文」发送开关**。自动识别常见 API Key / Token / JWT / PEM 私钥 / Bearer/Basic 鉴权 / 带密链接 / 中英文密码·密钥键值并局部打码（纯密钥或手动密文整条 `********`；掩码态不渲染链接 `href`）；卡片附「显示 / 隐藏」临时查看按钮，点击「复制」始终复制完整原文；手动「🔒 密文」开关发完自动复位防误遮普通消息。

### [2026-12-24] 永久护栏：T11 服务设置口令密码框与实时收发流敏感文本脱敏（baili-do）
- **实现摘要**：
  - `internal/share/store.go` & `server.go`：`Message` 新增向后兼容字段 `Sensitive bool`（`json:"sensitive,omitempty"`）；`POST /api/messages` 支持 JSON `sensitive` 字段与纯文本 `?sensitive=1` 参数，经 SSE 与历史持久化透传。
  - `internal/share/web/sensitive.js`：零依赖 UMD 脱敏模块（禁正则后行断言，兼容旧版移动端 Safari），自动识别 PEM 私钥、带密 URL（仅掩码密码段）、`Bearer`/`Basic` 鉴权、JWT、主流 API Key/Token 前缀（`sk-`/`ghp_`/`github_pat_`/`AKIA`/`AIza` 等）、JSON 与多行 `.env`/中文键值及自然语言口令表达（`WiFi密码是 ...`），排除普通 URL、`MAX_TOKENS`/`TOKEN_COUNT`、`ssh-ed25519` 公钥及普通问句。
  - `internal/share/web/index.html`、`style.css`、`app.js`：`#hs-pin` 改为 `type="password"`（`autocomplete="new-password"`）并附行内「显示/隐藏」切换，打开/关闭/Esc/保存均强制复位隐藏；发送区新增单次生效「🔒 密文」开关（发完自动复位）；敏感消息卡片掩码态仅以 `textContent` 渲染（零 `href` 泄露），附 `🔒 敏感信息`/`🔒 密文` 徽标与「显示/隐藏」按钮，点击「复制」始终复制完整 `msg.text`。
  - `scripts/check.ps1` & `scripts/check.sh`：新增 `node --check internal/share/web/sensitive.js` 门禁。
- **新增永久护栏**：
  - `internal/share/sensitive_test.go`：`TestSensitiveMessageAPIAndPersistence`、`TestEmbeddedWebUISettingsPinAndSensitiveMaskGuardrails`、`TestSensitiveJSDetectionAndMaskingMatrix`（21 组正/负样本回归断言）

### [2026-12-24] 永久护栏：问题修复自动沉淀 CHANGELOG 并在 Release 列表展示
- **需求**：每次修复的问题都记录下来，发布 Release 时以列表形式贴上。
- **实现摘要**：
  - `CHANGELOG.md`：`## [Unreleased]` 下预设 `### 问题修复` 占位槽（HTML 注释提示），并补齐 `v0.1.0-pre.1` 之后尚未发版的新功能（托盘空闲自动暂停、服务设置口令密码框与敏感文本脱敏）与安全加固（`7010` 端口统一与四层防外网护栏）。
  - `AGENTS.md`：固化长期规范——每次修复问题/完成用户可见改动须同步追加到 `CHANGELOG.md` 的 `## [Unreleased]` 对应列表，发版归档到对应版本标题。
  - `cmd/release-helper/main.go`：`notes` 新增 `--changelog` 参数，优先抽取匹配版本段落，未归档时回退 `[Unreleased]`，自动去除 HTML 注释并裁剪空的 `### 问题修复` 标题，将非空内容以 `## 本次更新` 嵌入 Release 正文（位于简介与 `## Download` 之间）。
  - `.github/workflows/release.yml`：`notes` 生成步骤接入 `--changelog CHANGELOG.md`。
- **新增永久护栏**：
  - `cmd/release-helper/main_test.go`：`TestExtractChangelogSectionAndReleaseNotes` 及 `TestReleaseWorkflowAndTemplatesGuardrails`（校验 `--changelog CHANGELOG.md`、`CHANGELOG.md` 与 `AGENTS.md` 契约）

### [2026-12-24] 永久护栏：修复管理员提权启动导致 WebView2 文件/图片/文件夹按钮无响应（baili-fix）
- **根因**：`packaging/windows/installer.nsi` 配置了 `MULTIUSER_EXECUTIONLEVEL Highest`，且完成页直接 `!define MUI_FINISHPAGE_RUN "$INSTDIR\${APP_NAME}.exe"`，导致 `LanBeam.exe` 以管理员高权限（High Integrity）运行；Edge WebView2 检测到宿主提权后会经 `explorer.exe` 降权拉起 `msedgewebview2.exe`，受 Windows UIPI 与 WebView2 已知问题（`WebView2Feedback #802`）影响，点击任何 `<input type="file">` 按钮（文件/图片/文件夹）均静默无响应。
- **双层修复**：
  - `packaging/windows/installer.nsi`：完成页改为 `!define MUI_FINISHPAGE_RUN_FUNCTION "LaunchAppAsStandardUser"`，通过 `Exec '"$WINDIR\explorer.exe" "$INSTDIR\${APP_NAME}.exe"'` 以标准用户权限启动。
  - `internal/desktop/elevate_windows.go`（及 `elevate_other.go` 跨平台空实现）与 `main.go`：桌面模式启动早期（`AcquireSingleInstance` 之前，不影响 `--cli`）检测自身为 `TokenElevationTypeFull` 且 Explorer 为非高权限时，经 Explorer COM `IShellDispatch2::ShellExecute` 带 `--no-deelevate` 降权重启自身并退出父进程。
- **新增永久护栏**：
  - `cmd/release-helper/main_test.go`：`TestReleaseWorkflowAndTemplatesGuardrails` 强制要求 `installer.nsi` 使用 `MUI_FINISHPAGE_RUN_FUNCTION "LaunchAppAsStandardUser"` + `$WINDIR\explorer.exe`，禁止回退到 `!define MUI_FINISHPAGE_RUN "$INSTDIR`。
  - `internal/desktop/elevate_windows_test.go`：`TestShouldDeElevateDecisionMatrix`、`TestBuildDeElevateArgs`、`TestCOMVariantAndDispParamsLayout`、`TestQuerySelfAndShellElevationLive`。
  - `main_test.go`：`TestParseCLIArgsNoDeelevateFlag`（防 `--no-deelevate` 吞位置参数）。

### [2026-12-24] 阶段收尾快照（T7–T11 + 安全加固、提权修复与发布联动 · baili-done）
- **TODO 盘点**：`T1`–`T11` 全部 `[x]` 完成（已完成 11 · 进行中 0 · 待做 0 · 阻塞 0），无遗留项。
- **收尾体检修复**：在 `cmd/release-helper/main_test.go` 中将 gitignored 的 `AGENTS.md` 断言改为仅在本地存在时执行（防 GitHub Actions CI 因无 `AGENTS.md` 误红），并将真实 `CHANGELOG.md` 回归断言改为发版归档后仍稳健通过。
- **终验结果**：`scripts/check.ps1` 退出码 `0`（0 error / 0 warning），6 目标零 CGO 交叉编译与 `output/LanBeam.exe` 全部通过；两张定稿运行态截图（T11 实时收发流脱敏与桌面端原生文件选择框）已留证于产物/scratch 目录。
- **核心永久护栏清单**：`scripts/check.ps1` / `scripts/check.sh`、`internal/share/sensitive_test.go`、`internal/share/trayidle_test.go`、`internal/share/manager_test.go`、`internal/desktop/elevate_windows_test.go`、`internal/desktop/prefs_test.go`、`cmd/release-helper/main_test.go`、`main_test.go`。

### [2026-12-24] 永久护栏：端口统一 7010 + 严禁绑定 0.0.0.0 / 公网 IP（安全红线）
- **根因**：此前 `Options.Host` 与 `--host` 默认值为 `0.0.0.0`（暴露全网卡含公网接口），防火墙放行规则未限定私网段，HTTP 入口也未拦截公网来源 IP，且旧版配置可能残留 `7000` 端口。
- **四层防线修复边界**：
  1. **配置与校验层（`internal/share/config.go`、`internal/share/netinfo.go`）**：默认监听改为 `DefaultHost = "lan"`、默认端口保持 `DefaultPort = 7010`；新增 `ValidateAndNormalizeBindHost` 严禁 `0.0.0.0` / `::` / `*` / 公网 IP / CGNAT / Fake-IP；`DiscoverLANAddresses` 仅枚举 RFC1918 私网 IPv4。
  2. **Socket 绑定层（`internal/share/netinfo.go`、`internal/share/manager.go`、`main.go`）**：新增 `ListenLANWithFallback` / `listenSingleIP`（绑前再次校验仅允许 loopback 或私网 IP），默认 `"lan"` 模式仅显式绑定物理私网 IP（无物理则虚拟 RFC1918）与 `127.0.0.1`，离线仅绑 `127.0.0.1` 绝不回落通配地址；`Manager` 管理多 listener 并在 `RefreshNetwork()` 时动态增减私网监听。
  3. **HTTP 入口拦截层（`internal/share/server.go`、`internal/share/manager.go`）**：新增 `withLANOnlyGuard` 并在 `Manager.Handler()` 最顶层强制调用 `IsAllowedLANClientRequest`，公网/CGNAT/Fake-IP 来源一律返回 `403`。
  4. **防火墙放行层（`internal/share/firewall.go`）**：Windows `netsh` 规则与修复脚本统一附加 `remoteip=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`；Linux `ufw` 放行建议收紧为三条私网段命令。
  5. **旧端口迁移（`internal/desktop/prefs.go`、`main.go`）**：新增 `CurrentConfigVersion = 2` 与 `LegacyDefaultPort = 7000`，旧配置遗留 `7000` 启动时自动迁移并写回 `7010`（不覆盖用户显式指定的自定义端口或 v2 后主动选的 `7000`）。
- **新增永久护栏**：
  - `AGENTS.md` 新增「安全红线（不可违背）」章节
  - `scripts/check.ps1` / `scripts/check.sh` 强制校验 `DefaultPort = 7010`、`DefaultHost = "lan"` 且禁现 `"0.0.0.0"`
  - `internal/share/netinfo_test.go`：`TestValidateAndNormalizeBindHostRedLine`、`TestIsAllowedLANClientIP`、`TestBindTargetsForHostSelection`、`TestListenLANWithFallbackRefusesWildcardAndPublicAndBindsOnlyPrivate`
  - `internal/share/manager_test.go`：`TestManagerDefaultBindRedLineAndPublicIPGuard`
  - `internal/share/server_test.go`：`TestServerRejectsNonLANClientIPs`
  - `main_test.go`：`TestMergeDesktopPrefsMigratesLegacyPort7000`

### [2026-12-24] 插单变更：T12–T14 大文件分片断点续传、设备间 WebRTC 点对点加密直传与可选局域网 HTTPS
- **来源需求**：1. 支持 HTTPS 点对点加密传输与实时 WebRTC 聊天；2. 大文件的断点传输；3. 支持任意设备之间的独立传输、不经过服务端（先完成性能评估后按推荐混合双通道立项）。
- **影响评估**：`T1`–`T11` 已全部 `[x]` 完成，无在途 `[~]` 冲突；`T12` 新增 `/api/upload/resumable/*` 并保持原有 `PUT /api/upload/raw` 与 `curl` API 100% 兼容；`T13` 仅在 `Hub` 扩展按设备 ID 定向转发信令（零新 Go 依赖，严禁引入 `pion/webrtc`），数据面走浏览器 WebRTC DTLS DataChannel；`T14` 扩展 `Options`/`Manager`/桌面外壳支持可选 TLS 1.3，默认仍为 HTTP。
- **插单方式**：顺延追加（保留 `T1`–`T11` 编号不变，新增 `T12`–`T14`，用户选择 `/baili-dodo` 连续推进）。
- **范围/决策调整**：
  - **Q1 架构拍板**：采用混合双通道——公屏继续保留现有 SSE + HTTP 广播流（保历史、保多端同步、保托盘 1.6 MB 低内存），在线设备列表点击任意设备开启「点对点加密直连」面板（WebRTC DTLS 私聊 + 独立大文件断点直传，不经过服务端）。
  - **Q2 HTTPS 拍板**：默认仍走 HTTP（手机扫码零警告直连），在设置弹窗与 `--https` 提供一键开启可选 HTTPS，使用纯 Go 标准库生成持久化本地根 CA 与覆盖全部私网 IP 的 TLS 1.3 证书（有效期 ≤397 天），支持下载根证书与导入自定义证书，Windows WebView2 通过精确 SPKI 固定豁免本机自签证书。
  - **性能与安全底线**：全程零 CGO、零新增 `go.mod` 依赖，严守 `DefaultPort = 7010`、`DefaultHost = "lan"`、禁 `"0.0.0.0"`、`ReadTimeout: 0` / `WriteTimeout: 0` 与 `GOGC=25` / `GOMEMLIMIT=32MiB`。

### [2026-12-24] 永久护栏：T12 大文件上传分片断点续传（baili-dodo）
- **实现摘要**：
  - 新增 `internal/share/resumable.go`：提供 `POST /api/upload/resumable/init`、`GET /api/upload/resumable/{id}`、`PUT /api/upload/resumable/{id}?offset=...`、`POST /api/upload/resumable/{id}/complete`、`DELETE /api/upload/resumable/{id}`；采用单 `.lanbeam.part` 原位 `WriteAt` 流式写盘（复用 `streamBufPool` 256 KB，零写放大）与 `.lanbeam.meta.json` 持久化元数据（重启可续、24h 自动清理过期碎片），完成前先 `Close()` 再原子 `os.Rename` 防重名。
  - `internal/share/files.go`：目录列表、流式 Zip、下载、预览、删除全面隔离 `.lanbeam.part` 与 `.lanbeam.meta.json` 临时文件。
  - `internal/share/web/app.js` & `style.css`：新增毫秒级采样指纹 `computeFileFingerprint`（HTTP 局域网无 `SubtleCrypto` 时自动回退确定性 128-bit 哈希）、≥8 MB 自动启用 4–16 MB 动态分片上传（2 路并发 + 自动重连退避）、传输面板支持暂停/继续/取消。
- **过夜默认决策**：非安全上下文（HTTP）指纹使用 4 路 FNV-1a 确定性回退，保证局域网明文 HTTP 也能正常秒续；原 `PUT /api/upload/raw` 与 `curl` 上传保持 100% 兼容。
- **新增永久护栏**：`internal/share/resumable_test.go`（5 组测试覆盖乱序/重叠/幂等、同指纹秒续、缺片 409、重启恢复、过期清理、权限/越界/临时文件隔离及 `trayidle` 活动保护）。

### [2026-12-24] 永久护栏：T13 任意设备间 WebRTC 点对点加密直传（baili-dodo）
- **实现摘要**：
  - `internal/share/hub.go` & `server.go`：保持**零新 Go 依赖**，新增 `Hub.PeerByID`、`Hub.SendToPeer` 与 `POST /api/rtc/signal`（白名单信令类型、发送方 IP 校验防冒充、单条 ≤64 KB 限流、离线 404、暂停态 503），仅转发轻量信令，绝不接触或存储私聊与文件数据。
  - `internal/share/web/webrtc.js`、`index.html`、`style.css`、`app.js`：纯离线 `iceServers: []`、双有序 DataChannel（`lanbeam-ctrl` / `lanbeam-data` 32 KB 分片 + `bufferedAmountLowThreshold` 背压控窗 + >4GB 安全偏移帧头）、敏感文本脱敏、三级防 OOM 落盘（`showSaveFilePicker` → OPFS → 内存兜底）及 AP 隔离失败回退提示。
- **新增永久护栏**：`internal/share/rtc_signal_test.go`、`scripts/check.ps1` 与 `scripts/check.sh` 纳入 `node --check internal/share/web/webrtc.js`。

### [2026-12-24] 永久护栏：T14 可选局域网 HTTPS 加密模式（baili-dodo）
- **实现摘要**：
  - 新增 `internal/share/tls.go`（纯 Go 标准库，零外部依赖）：自动生成持久化 ECDSA P-256 本地根 CA 与覆盖 `127.0.0.1` / `::1` / `localhost` / 全部私网 IP 的 TLS 1.3 叶证书（有效期 397 天兼容 iOS/macOS Safari，网卡刷新自动重签 SAN）；`dynamicTLSListener` 支持同端口 HTTP↔HTTPS 热切换（`*tls.Conn` 直返，明文 HTTP 307 重定向至 `https://`）。
  - `internal/share/config.go`、`auth.go`、`server.go`、`manager.go`、`netinfo.go`：新增 `HTTPS` / `TLSCertFile` / `TLSKeyFile` / `TLSDir`、`GET /api/tls/ca.crt`（严禁泄露私钥）、Cookie 自动 `Secure` 与 `ApplyURLScheme`。
  - `internal/desktop/prefs.go`、`webview2_mem_windows.go`、`app_windows.go`、`main.go`：新增 `TLSDir` 便携/标准目录隔离、`--https`/`--tls-cert`/`--tls-key` 参数、WebView2 `--ignore-certificate-errors-spki-list` 精确公钥固定信任（严禁全局禁用校验）与协议切换原窗重建 WebView。
- **新增永久护栏**：`internal/share/tls_test.go`、`internal/desktop/webview2_mem_windows_test.go`、`internal/desktop/prefs_test.go`、`main_test.go`。

### [2026-12-24] 阶段收尾快照（T12–T14 断点续传、WebRTC 点对点直传与可选局域网 HTTPS · baili-done）
- **TODO 盘点**：`T1`–`T14` 全部 `[x]` 完成（已完成 14 · 进行中 0 · 待做 0 · 阻塞 0），无遗留项。
- **终验门禁**：`scripts/check.ps1` 退出码 `0`（0 error / 0 warning）；`go test -count=3 ./...` 全绿；`CGO_ENABLED=0` 三端编译（`windows/amd64`、`linux/amd64`、`darwin/arm64`）全绿。
- **最终产物**：`scripts\build.bat build` 产出 `output/LanBeam.exe`（`9,339,904` 字节，~8.91 MB），`go.mod` 零新增外部依赖。
- **实测截图留证**：`proof-t12-resumable.png`（分片上传完成 + 断点暂停/继续UI）、`proof-t13-webrtc.png`（双端 Edge DTLS 加密直连、私聊 API Key 自动脱敏、文件邀约且服务端消息/文件均为 0）、`proof-t14-https.png`（`TLSv1.3` + SPKI pin 载入、`https://` 安全上下文、HTTPS 徽章、`curl -k` 与根证书公钥下载）。
- **新增永久护栏清单**：`internal/share/resumable_test.go`、`internal/share/rtc_signal_test.go`、`internal/share/tls_test.go`、`internal/desktop/webview2_mem_windows_test.go`、`internal/desktop/prefs_test.go`、`main_test.go`，以及 `scripts/check.ps1` / `scripts/check.sh` 纳入 `node --check internal/share/web/webrtc.js`。

### [2026-12-24] 永久护栏：修复 Windows 桌面端切换 HTTPS 退出并增加优雅自动重启兜底（baili-fix）
- **根因**：
  1. `app_windows.go` 的 `recreateWebViewInPlace()` 调用 `destroyChromiumOnly(oldCr)` 后未等待旧 `msedgewebview2.exe` 进程完全退出（实测约 224ms），就立即在同一 `WebView2` `DataPath` 上以更新后的 `--ignore-certificate-errors-spki-list` 参数创建新环境，触发 WebView2 `ERROR_INVALID_STATE (0x8007139F)`。
  2. 上游 `go-webview2` 的 `pkg/edge/chromium.go` 在控制器创建失败时直接调用 `errorCallback` → `os.Exit(1)`，且 `-H=windowsgui` 无控制台，导致进程静默退出。
  3. 前端 `app.js` 在 `250ms` 时抢先 `window.location.href = res.bootstrapUrl`，早于桌面端 `300ms` 重建窗口触发，产生竞态。
- **修复边界（用户拍板方案 1）**：
  - `internal/desktop/webview2_mem_windows.go`：新增 `isProcessAlive` 与 `waitProcessExit`。
  - `internal/desktop/app_windows.go`：将同步重建改为异步两阶段 `beginRecreateWebViewInPlace` / `finishRecreateWebViewInPlace`（后台等待旧 `browserPID` 退出后再原地重建，亦覆盖关窗秒开窗场景），使用 `tlsStateMu` 保护协议与 SPKI 状态比对，缩短通知延迟至 `120ms`，并在超时未退出或遭遇致命 WebView2 回调时触发优雅自重启兜底。
  - `internal/desktop/desktop.go`、`internal/desktop/restart.go`、`main.go`：新增 `ErrRestartRequested`、`BuildRestartArgs`（重启时自动剥离 `--https`/`-https` 遵循持久化 `config.json`，开窗模式同时剥离 `--tray`/`-tray`）、`EvaluateRestartBudget`（60 秒最多 3 次熔断防循环）与 `RelaunchSelf`，确保先释放 `7010` 端口与单实例互斥锁再拉起新进程。
  - `internal/share/web/app.js`：桌面 WebView2（`window.chrome && window.chrome.webview`）切换协议时不抢先在 `250ms` 跳转（保留 `5000ms` 兜底跳转）；外部浏览器维持 `250ms` 跳转。
- **新增永久护栏**：
  - `internal/desktop/restart_test.go`：`TestBuildRestartArgs`、`TestEvaluateRestartBudgetCircuitBreaker`、`TestBuildEnvWithRestartHistory`
  - `internal/desktop/webview2_recreate_windows_test.go`：`TestWaitProcessExit`、`TestWebView2RecreateHTTPToHTTPSCycleWithoutExit`（真 WebView2 运行时 `HTTP → HTTPS(SPKI) → HTTP` 同目录循环重建回归测试，防 `0x8007139F` 复发）
  - `internal/share/tls_test.go`：`TestEmbeddedWebUIHTTPSGuardrails` 新增 `window.chrome && window.chrome.webview` 与 `res.bootstrapUrl` 竞态防回退断言

### [2026-12-24] 插单变更：T15 空闲静默更新检查与一键下载安装闭环
- **来源需求**：新增软件更新提醒（可开关、默认开启、启动后不立即检查、空闲一天一次/极空闲可多次且不打扰用户），发现新版本后温和弹出更新按钮，直接下载安装并放在方便点击的位置。
- **影响评估**：`T1`–`T14` 已全部 `[x]` 完成，无在途 `[~]` 冲突；仅扩展 `Options` / `HostStatus` / `desktop.Preferences`（零值默认开启，兼容旧 `config.json`）及新增本机鉴权的 `/api/host/update/*` 接口与仅推本机 `host.update` SSE，远端彻底隔离。
- **插单方式**：顺延追加（保留 `T1`–`T14` 编号不变，新增 `T15`，用户确认后立即开工 `/baili-do T15`）。
- **范围/决策调整**：
  - **Q1 通道拍板**：智能跟随当前通道——正式版只提醒更新的正式版；预发布版同时接收更新的正式版与预发布版（正式版优先于同号预发布版）。
  - **Q2 安装拍板**：智能区分安装版与便携版一键安装（强制校验 GitHub 官方 `SHA256SUMS.txt`）——Windows 安装版释放 `7010` 端口与单实例锁后拉起 `Setup.exe` 向导并退出；Windows 便携版防 Zip-Slip 解压并释放端口/锁退出后，由隐藏 UTF-8-BOM PowerShell 脚本原地替换 `LanBeam.exe`（失败回滚）并自动重启保留 `data/`；macOS / Linux 校验后打开安装包/目录引导安装。
  - **不打扰空闲节奏与隐私底线**：仅向 GitHub Releases 发起只读 HTTPS 查询（零上传本机数据、离线/限流完全静默、不重置 `trayidle` 计时）；启动后前 5 分钟不查，常规空闲（≥3 分钟）24 小时最多 1 次，极空闲（≥30 分钟或暂停/托盘待机）≥4 小时复查且全天硬上限 3 次；`--cli` 默认关闭后台检查。

### [2026-12-24] 永久护栏：T15 空闲静默更新检查与一键下载安装（baili-do）
- **实现摘要**：
  - 新增 `internal/share/updater.go`：纯 Go 标准库实现 SemVer 2.0.0 智能通道筛选、`ShouldRunIdleUpdateCheck` 静默空闲调度（启动 5m 宽限、常规空闲 24h 1 次、极空闲/暂停态 4h 复查且日上限 3 次、ETag 支持、离线/限流零打扰）、GitHub 官方域名白名单（含重定向每跳校验）与 `SHA256SUMS.txt` 强制哈希校验（失败自动删除临时 `.part`）。
  - `internal/share/trayidle.go`、`config.go`、`manager.go`、`server.go`、`desktop/prefs.go`、`main.go`：`/api/host/update/status` 排除出 `isTrackableActivityRequest` 防重置托盘空闲暂停计时；新增仅本机鉴权的 `/api/host/update/{status,check,download,install,skip}` 与仅推本机 `host.update` SSE。
  - 新增 `internal/desktop/updater_zip.go`、`updater_windows.go`、`updater_other.go`：防 Zip-Slip 与 150 MiB 体积上限解压；Windows 安装版拉起 `Setup.exe` 向导并退出，便携版经 UTF-8-BOM 隐藏 PowerShell 脚本原地替换（失败自动回滚）并重启保留 `data/`；macOS/Linux 打开安装包/目录引导安装。
  - `internal/share/web/`：宿主机 `#host-bar` 右侧温和浮现 `⬆ 新版本 vX.Y.Z` 胶囊按钮、更新弹窗 `#host-update-modal`（版本对比、日志、进度条、下载并安装、忽略此版本）、设置弹窗 `#hs-auto-update` 开关（默认开启）与关于弹窗即时检测入口。
- **新增永久护栏**：
  - `internal/share/updater_test.go`：`TestSemVerAndSmartChannelMatching`、`TestUpdateIdleSchedulerPolicy`、`TestUpdateStatusPollingDoesNotResetTrayIdleTimer`、`TestUpdateDownloadSHA256AndSecurityGuards`、`TestManagerUpdateEndpointsIsolationSSEAndFlow`、`TestEmbeddedWebUIUpdateGuardrails`
  - `internal/desktop/updater_test.go`：`TestExtractPortableBinaryFromZipAndZipSlipGuard`、`TestBuildPortableReplacePowerShellScript`
  - `internal/desktop/prefs_test.go`：`TestPreferencesAutoUpdateDefaultsAndRoundTrip`
  - `main_test.go`：`TestMergeDesktopPrefsAutoUpdateSettings`

### [2026-12-25] 阶段收尾快照（T12–T15 + HTTPS 切换修复与自动重启 · baili-done）
- **TODO 盘点**：`T1`–`T15` 全部 `[x]` 完成（已完成 15 · 进行中 0 · 待做 0 · 阻塞 0），无遗留项。
- **终验门禁**：`scripts/check.ps1` 退出码 `0`（0 error / 0 warning），`go.mod` 零新增外部依赖。
- **最终产物**：`scripts\build.bat build` 产出 `output/LanBeam.exe`（`10,034,688` 字节，~9.57 MB，含多尺寸 PE 图标、零 CGO）。
- **实测截图留证**（均位于 scratch 目录，未污染 Git）：`proof-t12-resumable.png`、`proof-t13-webrtc.png`、`proof-t14-https.png`、`proof-fix-https-desktop.png`、`proof-t15-update-host.png`。
- **新增永久护栏清单**：`internal/share/resumable_test.go`、`internal/share/rtc_signal_test.go`、`internal/share/tls_test.go`、`internal/share/updater_test.go`、`internal/desktop/restart_test.go`、`internal/desktop/webview2_recreate_windows_test.go`、`internal/desktop/updater_test.go`、`internal/desktop/webview2_mem_windows_test.go`、`internal/desktop/prefs_test.go`、`main_test.go`。

### [2026-12-30] 插单变更：软件界面图标统一采用 theSVG 图标库（https://thesvg.org/）
- **来源需求**：软件界面上使用的图标采用 `https://thesvg.org/` 的 icon 库。
- **影响评估**：`landing/` 已采用同库 `@thesvg/ui` v5.1.0 `glass` look（69 个 slug，离线内嵌 `landing/ui-icons.js`）；本次面向软件工作台 `internal/share/web/` 统一替换全部 43 处手写内联 SVG 与动态 `ICON_DEFS`，不改任何 Go 后端、HTTP/SSE 契约或安全护栏。
- **决策与边界**：
  - **图标库与风格**：选用 `@thesvg/ui@5.1.0` 的 `outline` look（24×24、`currentColor`、1.75px 单色线性），与 `DESIGN.md` 既定的单色线性图标体系和 Celadon Mineral 主题一致，且比 `glass` look 更轻、在 13–15px 密集工具栏中更清晰；Landing 页继续使用同库 `glass` look，不改其视觉。
  - **离线优先**：从 npm 包 `dist/looks/outline.json` 精确复制所需 41 个 SVG 原文至 `internal/share/web/ui-icons.js`（保留 `// Icons by GLINR Studios / thesvg (https://thesvg.org), CC BY 4.0` 署名），由 `//go:embed web/*` 自动内嵌；绝不引用 `https://thesvg.org` 或 jsDelivr CDN，守住纯局域网离线可用底线。
  - **接入方式**：沿用 Landing 页 `data-thesvg-icon` 占位符 + `hydrateStaticIcons()` 模式，动态图标经 `window.LanBeamIcons.iconEl()` 生成，并对 `<defs>/<mask>` 的 `id` 与 `url(#...)` 做唯一命名空间改写防止同页多实例冲突；`data-i18n*` 仍只挂在纯文本 `<span>` 上。
  - **顺带清理**：移除 `app.js` 中 `↑ / ↓ / ⚠ / + / −` 与 `index.html`/`i18n.js` 中 `← / → / ↗` 等 Unicode 符号图标，改为同库真实 SVG；「关于」弹窗补充 CC BY 4.0 署名。
- **新增永久护栏**：`scripts/check.ps1` / `scripts/check.sh` 纳入 `node --check internal/share/web/ui-icons.js`；`internal/share/manager_test.go` 新增 `TestEmbeddedWebUITheSVGIconsGuardrails`（禁止手写 `<svg>` 与 `ICON_DEFS`，校验脚本加载顺序、署名与所有 slug 有效性）；`DESIGN.md` 图标章节同步更新。

### [2026-12-30] 永久护栏：默认不共享目录、界面仅显示聊天框与扫码区（/baili-fix）
- **根因**：`main.go` 默认 `RootDir = "."` 且 `desktop.ResolveFallbackRootDir` 回退到 Downloads/主目录、`config.go` 空值补 `"."`；旧配置保存的个人目录（如 `D:/我的文档`）在启动即被完整共享。`index.html` 始终渲染 `#pane-files` / `#tab-files`，`DirPaused` 仅拦截远端而不隐藏宿主端目录栏。
- **方案（用户选 1）**：新增 `share.Options.NoDirShare` 与 `StorageRoot` 分离「共享根目录」与「私有存储根目录」；桌面启动默认 `NoDirShare=true` 且 `StorageRoot=<AppConfig>/LanBeam/data`（便携版 `<dir>/data`），`desktop.Preferences.DirShared` 仅在用户显式选目录后置真（旧配置无此字段默认不共享）；`HostStatus` / `/api/info` 在关闭时不返回 `rootDir`；前端默认隐藏共享目录栏与移动 Tab，点「选择共享目录」开启、「停止目录共享」关闭。
- **新增永久护栏**：
  - `internal/share/no_dir_share_test.go`：`TestNoDirShareBlocksDirectoryButKeepsStreamInPrivateStorage`、`TestManagerDirShareOptInLifecycle`、`TestEmbeddedUIDefaultNoDirShareGuardrails`（后端隔离 + 选目录开启/关闭生命周期 + 内嵌 UI 默认隐藏断言）
  - `main_test.go`：`TestDesktopDefaultNoDirShare`（旧配置升级默认不共享、显式开启与位置参数兼容、偏好往返）
  - `scripts/check.ps1` / `scripts/check.sh`：静态断言 `main.go` 必须保留 `opts.NoDirShare = true`
- **Proof**：`scripts/check.ps1` 全绿；Edge CDP 真实截图 `output/proof-no-dir-share.png` 验证仅显示聊天框与扫码区，且选目录→显示目录栏→停止共享→隐藏的完整交互链路通过。

### [2026-12-30] 永久护栏：消息列表滚动到底部失准与传输完成面板常驻（/baili-fix）
- **根因**：
  1. `.msg-card` 启用 `content-visibility: auto` + `contain-intrinsic-size: auto 76px`，出现滚动条后离屏卡片按 76px 估算高度，`scrollTop = scrollHeight` 定位不准且 `nearBottom` 判定失效，发送/收到新消息均无法滚到最新一条。
  2. `#transfer-panel` 仅在 `state.transfers` 为空时隐藏，任务进入 `done`/`error`/`canceled` 后永不清理，右下角「传输完成」窗口一直常驻并占用 DOM/文件引用。
- **修复边界（用户拍板两项均选 1）**：
  - `style.css`：仅 `.msg-card` 改为真实高度渲染并补 `flex-shrink: 0`，其余列表保留 `content-visibility: auto` 低内存优化。
  - `app.js`：统一 `scrollMessagesToBottom()`（含下一帧纠偏，仅在仍贴底时纠偏，不抢占用户上滚）；`appendMessageCard` / `renderMessages` 在插入前判定 `nearBottom`，`sendTextMessage` 发送后强制展示最新消息；新增 `TRANSFER_PANEL_AUTO_HIDE_MS = 1000` 与 `state.transferHideTimer`，所有任务终止（无 `uploading`/`paused`）后 1 秒清空任务并释放 `fileRef`/`xhrs`、隐藏右下角面板，新任务开始重新弹出。
- **新增永久护栏**：
  - `internal/share/manager_test.go`：`TestEmbeddedWebUIMessageScrollAndTransferAutoHideGuardrails`（断言 `.msg-card` 禁 `content-visibility`/`contain-intrinsic-size` 且保留其他列表懒渲染、`renderTransfers` 1 秒自动隐藏与资源释放、`scrollMessagesToBottom` 收口与三处调用、插入前 `nearBottom` 判定）。
- **Proof**：`scripts/check.ps1` 退出码 `0`（0 error / 0 warning）；Edge CDP 真浏览器原复现路径 8 条发送/接收消息 + 文件上传全程 `distanceFromBottom = 0`、`lastVisible = true`，面板 0.3s 可见/1.2s 自动隐藏，截图 `C:\Users\htop\AppData\Local\Temp\lanbeam-fix-repro\proof-after.png`。

### [2026-12-30] T16 永久护栏：发送图片/文件/文件夹显示最新消息
- **根因**：
  1. 附件消息中的图片 `loading="lazy"` 且无固定高度，SSE 插入卡片时先按 0 高度滚到底，图片加载/失败后才撑出 21~260px，导致最新卡片底部被裁切。
  2. 自己发送附件时前端依赖 SSE `appendMessageCard` 的 `nearBottom` 判定；用户上滚阅读历史时该判定为 false，新附件不会滚入视野（而发送文字有强制滚动）。
- **修复**：`state.streamStickBottom` 由 `#messages-list` 的 `scroll` 事件维护（距底 <120px 为贴底）；`stickMessagesToBottom()` 供文字发送与三个 `stream` 上传入口调用，强制贴底并滚动；`watchCardMediaLayout()` 监听卡片内 `img, video` 的 `load`/`error`，布局变化后仅在仍贴底时纠偏。`appendMessageCard` / `renderMessages` 在插入前判定并纳入 `state.streamStickBottom`。
- **新增永久护栏**：`internal/share/manager_test.go` `TestEmbeddedWebUIOwnAttachmentScrollGuardrails`（断言贴底状态、滚动监听、`stickMessagesToBottom`、`watchCardMediaLayout` 的 `load`/`error` 兜底、两类渲染函数与三个上传入口调用）。
- **Proof**：`scripts/check.ps1` 全绿；Edge CDP 真浏览器 PNG 图片/文件/文件夹/自己文字全部 `distance=0`、`lastVisible=true`，阅读历史时远端新消息 `distance=894` 不抢占；截图 `C:\Users\htop\AppData\Local\Temp\lanbeam-fix-repro\proof-t16-attach.png`。

### [2026-12-30] 永久护栏：禁止用户右击显示菜单（/baili-fix）
- **根因**：右键菜单来自两个独立来源——`internal/desktop/webview2_mem_windows.go` 的 `configureWebViewLowMemSettings` 显式调用 `settings.PutAreDefaultContextMenusEnabled(true)` 开启 WebView2 原生默认菜单；内嵌工作台 `index.html` 与宿主机暂停友好页 `manager.go` 均未拦截浏览器 `contextmenu` 事件，局域网浏览器与桌面 WebView2 右击均弹出系统/浏览器菜单。
- **修复边界**：
  - `internal/desktop/webview2_mem_windows.go`：`PutAreDefaultContextMenusEnabled(false)` 关闭 WebView2 原生右键菜单（覆盖所有窗口重建与协议热切换路径，因为均复用 `configureWebViewLowMemSettings`）。
  - `internal/share/web/index.html`：`<head>` 内联脚本在 `document` 上监听 `contextmenu` 并 `preventDefault()`，同时 `<body oncontextmenu="return false">` 兜底，覆盖加载早期、登录遮罩、暂停遮罩与全部弹窗。
  - `internal/share/manager.go`：暂停友好 HTML `<body oncontextmenu="return false">`，避免暂停态远端右击仍弹菜单。
  - 键盘快捷键（Ctrl+C/V/X 等）保留，仅禁用右键菜单本身。
- **新增永久护栏**：
  - `internal/desktop/webview2_mem_windows_test.go`：`TestWebView2ContextMenuDisabledGuardrail`（强制 `PutAreDefaultContextMenusEnabled(false)` 且禁止 `true` 回退）
  - `internal/share/manager_test.go`：`TestEmbeddedWebUIContextMenuGuardrails` + `TestManagerPausedFriendlyHTMLAndAPISemantics` 增补暂停页 `oncontextmenu="return false"` 断言
  - `scripts/check.ps1` / `scripts/check.sh`：静态断言 WebView2 默认右键菜单保持关闭

### [2026-12-30] 永久护栏：开启共享目录及任意配置热更新不清空聊天记录（/baili-fix）
- **根因**：`Manager.UpdateConfig` 每次变更（含 `/api/host/pick-folder?apply=true` 开启目录共享、`/api/host/config` 改目录/口令/标题等）都通过 `newConfiguredServer` → `NewServer` → `NewMessageStore(opts.StorageRoot, opts.Persist)` 重建整个 `Server`；桌面端默认 `Persist=false`，内存消息仓库被全新空仓库替换，前端 `reloadAfterHostConfig` 的 `loadMessages()` 随即把左侧聊天列表刷成空。旧回归测试 `TestManagerDirShareOptInLifecycle` 设了 `Persist=true`，因此掩盖了该缺陷。
- **修复边界**：
  - `internal/share/store.go`：新增 `MessageStore.SetPersistence(storageRoot, persist)`，在复用仓库时同步历史文件路径与持久化开关（变更时补写一次历史），保证改动 `Persist` 或私有存储根目录仍生效。
  - `internal/share/server.go`：新增 `NewServerWithStore(opts, store)`，`NewServer` 委托实现；传入已有仓库时复用而非重建，无仓库时维持原有 `NewMessageStore` 行为。
  - `internal/share/manager.go`：`newConfiguredServer` 接收旧 `Server` 并透传 `store`；`UpdateConfig` 的「不重绑」与「重绑监听」两条热更新分支均传入当前 `m.server`，彻底覆盖所有配置变更路径。仅用户主动 `DELETE /api/messages` 才清空。
- **新增永久护栏**：
  - `internal/share/no_dir_share_test.go`：`TestEnablingDirSharePreservesChatHistory`（`Persist=false` 默认桌面态下，未开共享先发文字/附件消息 → 原生选目录开启共享 → 关共享 → 改标题，断言消息 ID/文本/附件与附件下载全部保留，且用户主动清空仍生效）
- **Proof**：`scripts/check.ps1` 全绿；Edge CDP 真实浏览器复现路径截图 `output/proof-chat-preserved-on-dir-share.png` 验证左侧聊天消息在点击「更换目录 / 选择共享目录」后完整保留、共享目录栏正常出现。

### [2026-12-30] 永久护栏：「清空记录」倒计时改为悬浮 Toast，不占用工作区布局（/baili-fix）
- **根因**：把 `#clear-stream-bar` 作为 `#pane-stream` 的普通 flex 子元素插入文档流，读条出现时会把 `#messages-list` 整体下推约 46px，破坏三栏对齐与界面美观；用户要求改为「弹出消息一样」的浮层，并缩短读秒至合理区间。
- **方案（用户选 1 + 2 秒）**：将倒计时卡片移入固定定位的 `#toast-container`（`position: fixed; top: 62px; left: 50%`）内，作为 `.toast.clear-stream-toast` 弹出消息展示；`pointer-events: auto` 保证取消按钮可点击；倒计时由 3000ms 调整为 2000ms（合理区间 1.5–2.5s），读条结束自动 `DELETE /api/messages`，点击「取消」或 `Esc` 即时 `cancelAnimationFrame` 中止，后台标签页暂停计时。中/英/日三语文案精简为 Toast 体量。
- **新增永久护栏**：
  - `internal/share/web_i18n_test.go` 新增 `TestClearStreamCountdownToastFloatingGuardrails`：静态断言 `#clear-stream-toast` 必须位于 `#toast-container` 内且不得进入 `#pane-stream` 文档流、`.toast-container` 保持 `position: fixed`、`.clear-stream-toast` 具备 `pointer-events: auto` 且不使用 `flex-shrink`、`CLEAR_STREAM_COUNTDOWN_MS` 必须落在 1500–2500ms 区间、取消/中止事件绑定齐全。
  - `CHANGELOG.md` `[Unreleased] → 界面优化` 同步用户可见变更。

### [2026-12-30] 插单变更：T17 收件目录自动清理策略（容量 + 保留天数）
- **来源需求**：用户原话「设置一个清理软件接受到的目录策略，不然目录数据会越来越大：策略：大小，保留天数，实现自动清理。默认一个合理区间。」
- **影响评估**：在途 `T16` 仅改消息滚动与传输面板（`app.js`/`style.css` 局部），本单改宿主机设置弹窗、i18n、`share.Options`/`HostStatus`/`HostConfigPatch`/`desktop.Preferences` 与 `/api/host/config`，文件有交集但代码区域不冲突；旧配置零值自动套用默认策略，不触碰 `7010` / `lan` / 四层防外网护栏。
- **澄清结论**：Q1=1（仅清理私有存储收件目录 `StorageRoot/received`，绝不碰用户选的共享目录）；Q2 按推荐默认（1 GB + 7 天，任一触发即按 mtime 最旧优先清理，10 分钟巡检 + 收件后即时检查，跳过进行中上传与分片，只删磁盘文件保留聊天文字与卡片，开关与阈值可在设置弹窗自定义）。
- **插单方式**：顺延追加（新 ID `T17` 排于 `T16` 之后，原编号不变）。
- **范围/决策调整**：维持 `PROJECT.md`「默认禁止 Web 端物理删除宿主机共享目录内文件」决策不变；自动清理仅作用于应用私有收件目录，不覆盖该决策。
- **新核心概念**：术语词典补充「收件目录清理（Inbox Cleanup）」。

### [2026-12-30] T17 实现收口：收件目录自动清理策略
- **关键实现假设**：清理器挂在长生命周期 `Manager`（而非每次热更新都会重建的 `Server`），按 10 分钟定时 + 上传完成 300ms 防抖触发；使用 `m.inFlightActivity` 与 2 分钟 mtime 宽限期保护进行中上传，跳过 `.lanbeam-part`/`.lanbeam.meta.json` 与 `.lanbeam-up-*` 内部临时文件及符号链接；每日保留期与容量上限任一触发即按 mtime 最旧优先逐个删除并回收空目录。
- **新增永久护栏**：`internal/share/cleanup_test.go`（范围隔离、双触发、最旧优先、跳过活动/分片/符号链接、非法阈值、远端 403、上传完成自动清理）、`internal/share/web_i18n_test.go` `TestEmbeddedWebUIInboxCleanupGuardrails`、`internal/desktop/prefs_test.go` `TestPreferencesInboxCleanupRoundTrip`、`main_test.go` `TestMergeDesktopPrefsInboxCleanupSettings`。
- **Proof**：`gofmt`/`go vet`/JS 语法与边界检查全绿；T17 专项测试全绿；实机 7027 端口 HTTP + Edge 宿主机设置弹窗实测默认 1 GB + 7 天、启动即清过期文件、阈值热更新、立即清理与共享根目录文件保留。
- **并行任务说明**：同日另一并行任务也在 `.baili/TODO.md` 插入了编号 `T17`（桌面端上传目录 Toast 读条），本单保留已确认的 `T17`（收件目录清理）编号与 `[x]` 状态，未擅自重排对方编号，需后续人工决定是否将对方条目顺延为 `T18`。全量 `scripts/check.ps1` 当前被并行任务未完成的 `TestClearStreamCountdownToastFloatingGuardrails` 阻断，与本切片无关。

### [2026-12-30] T17 桌面端原生选目录上传 + 2 秒共享悬浮 Toast 读条（/baili-do）
- **根因**：`<input type="file" webkitdirectory>` 选完目录后，Chromium/WebView2 内核强制弹出「是否将 N 个文件上传到此站点？」安全确认（`change` 事件之前触发），页面 JS/CSS/`preventDefault` 无法关闭；File System Access API 仍需原生权限弹窗且要求 HTTPS/localhost 安全上下文，不满足默认局域网 HTTP。
- **方案（用户选 1）**：桌面端 `canPickFolder=true` 时点「文件夹」走 `POST /api/host/pick-folder`（`apply:false`）复用 Win32 `IFileOpenDialog`；选定后展示与「清空记录」共享的顶部居中 2 秒悬浮 Toast 读条 +「取消」（`startCountdownToast` 泛化，倒计时 `COUNTDOWN_TOAST_MS=2000`），读完调用仅本机 `POST /api/host/upload-folder` 由宿主机复制目录（保留相对结构、跳过符号链接、拒绝自身存储根目录、失败回滚），并广播 `message.created` / `fs.changed`；远端浏览器回退原 `webkitdirectory`。
- **新增永久护栏**：
  - `internal/share/host_upload_test.go`：`TestHostUploadFolderStreamPreservesStructureAndHostIsolation`、`TestHostUploadFolderGuardsAndDirTarget` 覆盖仅本机鉴权隔离、目录结构/文件计数、目录目标与只读模式、相对路径/越界/自身根目录拦截。
  - `internal/share/web_i18n_test.go`：`TestCountdownToastFloatingGuardrails` 断言共享读条浮层不进入 `#pane-stream` 文档流、`.toast-container` 固定定位、`.countdown-toast` 可点击、倒计时 1500–2500ms、桌面端选目录必须走 `/api/host/pick-folder` + `/api/host/upload-folder` 而非 `webkitdirectory`。
  - `.baili/MAP.md` 补充宿主接口与 Chromium 原生弹窗雷区；`CHANGELOG.md` 同步用户可见变更。

### [2026-12-30] 插单变更：T18 网络环境自动识别与一键安全加固提示闭环
- **来源需求**：用户原话「实现一个自动识别当前网域环境、家庭或公司或酒店或其它外面复杂网络环境。判断当前网络环境若是复杂的、不安全的则弹出窗口提示用户、或建议用户开始加密https传输和pin口令。这个弹出窗口、用户可以快速点击设定，pin随机6位数字，用户也可以自己填写与随机。」
- **影响评估**：无在途 `[~]` 切片；本单新增本地只读网络指纹模块，并扩展 `share.Options`/`HostStatus`/`/api/host/*`、`desktop.Preferences`、宿主机弹窗 UI 与 i18n，与工作区 12/30 未提交改动在 `config.go`/`manager.go`/`index.html`/`app.js` 等文件有交集，须增量合并不回退；不触碰 `7010` / `lan` / 四层防外网护栏，不新增外部依赖与外网请求。
- **澄清结论**：Q1=1（本地只读系统信号 + 用户确认指纹记忆，零外网请求、零新 Go 依赖）；Q2=1（仅宿主机本机视图提示 + 一键加固，可忽略、不阻断远端）；Q3=1（复用现有服务 PIN 与 `#hs-pin` 密码框，支持随机 6 位 / 手填 / 重新随机 / 明文切换，不新增第二套密码）。
- **插单方式**：顺延追加（延续现有最大编号 + 1 定为 `T18`，原编号全部不变；同日已有两条并行 `T17`，避免第三个撞号）。
- **范围/决策调整**：无；维持 `PROJECT.md`「明确不做」与四层防外网护栏不变，网络识别仅作本地只读启发式判定，不做主动外联探测。
- **新核心概念**：术语词典补充「网络环境识别（Network Profile）」与「网络指纹记忆（Network Fingerprint Memory）」。

### [2026-12-30] `/baili-ux` 收件清理设置布局规整与打开收件目录
- **来源诉求**：用户截图指出容量/保留天数两列标签换行导致布局不规则，并希望在「立即清理」旁加打开目录入口。
- **调整**：两列标签精简为单行等宽网格并加 `white-space: nowrap` 防换行；占用摘要与操作按钮同行右侧并列（窄屏自动换行）；新增 `#hs-inbox-cleanup-open` 按钮与仅本机 Token 鉴权的 `POST /api/host/open-inbox`（解析 `StorageRoot/InboxDir` 并按需创建目录后调用 `OpenFolder`），中/英/日三语文案同步。
- **新增护栏**：`TestEmbeddedWebUIInboxCleanupLayoutGuardrails`、`TestHostAPIOpenInbox`，并扩展 `TestEmbeddedWebUIInboxCleanupGuardrails`。
- **Proof**：专项测试全绿；7027 实机 438 文件占用摘要与「打开收件目录 / 立即清理」同行对齐截图验证，点击按钮实际传递 `...\received` 路径。

### [2026-12-30] 修复聊天文件夹「浏览」无反应（/baili-fix）
- **根因**：`renderAttachment` 的文件夹「浏览」按钮复用共享目录栏的 `loadFiles(att.relPath)`；默认桌面模式 `noDirShare=true` 时该函数直接 return 且 `#pane-files` 隐藏，同时 `att.relPath` 相对私有 `StorageRoot`（`received/...`）而 `/api/files` 解析 `RootDir`，两条路径空间不一致。
- **方案（用户选 1）**：新增 `GET /api/stream/files?path=&root=`，以 `StorageRoot` 为根、经 `MessageStore.AllowsPath` / 活跃流式上传目录授权并限定在附件子树内，不受 `NoDirShare` / `DirPaused` 影响；前端新增 `#folder-browser-modal` 弹窗展示目录项（面包屑、子目录进入、文件预览/下载、打包下载），宿主机额外显示「在文件夹中打开」并扩展 `/api/host/open-folder` 支持授权的相对路径，不暴露私有收件目录给局域网目录浏览。
- **新增永久护栏**：`internal/share/stream_browse_test.go` 的 `TestStreamFolderBrowseWithNoDirShareAndPathGuards`（远程无目录共享下浏览根/子目录、越权/路径穿越 403、宿主打开授权路径与越权 403）与 `TestEmbeddedWebUIStreamFolderBrowseGuardrails`（禁止回退 `loadFiles(att.relPath)`、锁定弹窗/接口/三语 i18n 键）。
- **Proof**：`scripts/check.ps1` 全绿；默认桌面模式 7027 真实 Edge 复现路径点击「浏览」前后对比及宿主机/远端双视图截图确认弹窗、子目录进入、文件列表与宿主专属按钮均正常。

### [2026-12-30] T18 实现收口：网络环境识别与一键加固
- **关键实现假设**：
  - 本地只读信号采集 `internal/share/network.go` 在 Windows 上通过 `netsh wlan show interfaces` 与固定只读 PowerShell 脚本采集 SSID/认证/加密、网络类别（兼容枚举数字 0/1/2 与字符串）、DNS 后缀、网卡与虚拟/VPN 痕迹；强制 `[Console]::OutputEncoding = UTF8` 避免中文 Windows 上 GBK 输出导致 JSON 解析失败。非 Windows 仅读 `/etc/resolv.conf` 与 `net.Interfaces()`；全程零外网请求、零新增 Go 依赖，由 `network_test.go` 与 `scripts/check` 双向护栏锁定。
  - 分级顺序：虚拟/VPN 网卡 → 未知复杂；开放 Wi-Fi / 公用网络类别 / 酒店公共 SSID → 酒店或公共；域网络 / 企业 DNS 后缀 / 办公 SSID → 公司；`Private` → 家庭；其余 → 未知复杂。所有未信任结果均给出稳定英文原因码，前端映射中/英/日三语文案。
  - 指纹记忆按 `Options.NetworkDecisions` → `desktop.Preferences.NetworkDecisions` → `config.json` 持久化，值仅允许 `dismissed`/`hardened` 且限制 32 条；已同时设置 PIN 与 HTTPS 时 `shouldPrompt=false`，避免重复打扰。
  - 一键加固复用 `/api/host/config` 与既有 PIN/HTTPS 热切换；因开启 HTTPS 会触发 `Connection: close` 与协议切换，前端先写指纹决策再改配置，失败时回滚，保证记忆与加固状态一致。
- **新增永久护栏**：`internal/share/network_test.go`（分级矩阵、指纹稳定性、6 位随机 PIN、决策记忆/清除、仅本机鉴权、无外网调用静态检查、Windows 枚举与 UTF-8 解析）、`internal/share/web_i18n_test.go` `TestEmbeddedWebUINetworkGuardModalGuardrails`、`internal/desktop/prefs_test.go` `TestPreferencesNetworkDecisionsRoundTrip`、`main_test.go` `TestMergeDesktopPrefsNetworkDecisions`、`scripts/check.ps1` 与 `scripts/check.sh` 无外联/弹窗接线检查。
- **Proof**：`scripts/check.ps1` 全绿，Win/Linux/macOS 零 CGO `go build ./...` 通过；Edge CDP 真浏览器实测本机 `Public` + Mihomo/虚拟网卡触发「未知复杂网络 · 高风险」弹窗、随机 6 位 PIN 掩码、重新随机、手填 `246810` 一键加固，随后 `https:true` + `pin:246810` + `decision:hardened` + 弹窗关闭，截图 `output/proof-t18-network-guard.png`；`CHANGELOG.md` `[Unreleased]` 同步用户可见变更。

### [2026-12-30] 永久护栏：扫码侧栏访问口令 10 秒自动隐藏与独立复制（/baili-fix /baili-ux）
- **根因**：`internal/share/web/app.js` 的 `#host-pin-toggle-btn` 仅做 `state.hostPinVisible = !state.hostPinVisible` 永久切换，一旦点击「显示」口令便长期明文停留在右侧扫码栏，且无复制入口；`renderHostStatus` 每次 `host.status` 刷新都按 `hostPinVisible` 渲染，口令热更新时也不会复位显示态。
- **修复边界**：
  - `index.html` / `style.css`：`#host-pin-box` 内新增 `#host-pin-copy-btn` 与 `.host-pin-actions` 按钮簇，改 `flex-wrap: nowrap` + `code { flex: 1; text-align: center }` 保持单行等宽对齐。
  - `app.js`：新增 `HOST_PIN_REVEAL_MS = 10000` / `HOST_PIN_COPIED_FEEDBACK_MS = 1400` 与 `clearHostPinTimer` / `hideHostPin` / `revealHostPinTemporarily` 状态机；点击「显示」启动 10 秒定时器自动恢复 `••••`（按用户要求由初版 3 秒调整为 10 秒），点击「隐藏」、口令变更（`st.pin !== state.hostPinValue`）或收起扫码栏（`syncHostQrLayout`）立即清理定时器并收起；复制按钮复用 `copyText(pin)`（HTTP 环境走 `execCommand` 回退，成功返回布尔）随时复制真实口令，成功后按钮就地显示 `common.copied` 1.4 秒并保留全局 Toast。
  - `i18n.js`：中/英/日三语补齐 `common.copied`。
- **新增永久护栏**：`internal/share/web_i18n_test.go` 新增 `TestEmbeddedWebUIHostPinAutoHideAndCopyGuardrails`（锁定 10 秒常量、定时器收口函数、口令变更/折叠复位、复制按钮与 `copyText(pin)` 接线、单行布局与三语文案，禁止回退无定时器的直接取反切换）。
- **Proof**：`scripts/check.ps1` 退出码 `0`（0 error / 0 warning）；Edge CDP 真浏览器宿主机模式（`127.0.0.1:7027`、PIN `691317`）实测：初始 `••••` + 显示/复制 → 点显示立即变 `691317` + 隐藏 → 5.2s 仍显示 `691317` → 10.4s 后自动恢复 `••••` + 显示；提前点隐藏立即收起；隐藏态与显示态点复制均读到剪贴板 `691317`、按钮就地变「已复制」1.4s 后复原且仍按 10 秒自动隐藏；口令栏单行 `255×40px` 无换行。截图 `C:\Users\htop\AppData\Local\Temp\lanbeam-fix-repro\proof-pin-revealed.png`、`proof-pin-hidden.png`、`proof-pin-copied.png`。

### [2026-12-30] `/baili-ux` 立即清理改为限时撤销 / 延迟提交并忽略当前策略
- **来源诉求**：用户原话「立即清理：忽略当前设置、直接清楚操作，需要一个：限时撤销 / 延迟提交模式，复用清理聊天的逻辑」。
- **决策**：
  - 后端在 `POST /api/host/inbox-cleanup/run` 增加仅本机 Token 鉴权的可选 `{"force":true}` 请求体，调用新增 `Manager.ClearInboxNow()`；`force` 绕过 `InboxCleanupDisabled`、`InboxMaxMB`、`InboxRetainDays` 与 2 分钟 mtime 宽限，`runInboxCleanup` 在 `retainDays <= 0` 时按 clear-all 删除全部可清理文件；仍保留进行中上传（resumable 会话与 `inFlightActivity` 暂缓）、内部临时分片、`.lanbeam` 内部文件与符号链接保护，绝不触碰用户显式共享目录。
  - 前端 `#hs-inbox-cleanup-run` 复用 `startCountdownToast` / `cancelCountdownToast` 的 2 秒悬浮读条与取消机制，倒计时文案明示「忽略策略，可取消」，结束后提交 `force:true` 并按结果给出「已清空 N 个文件」/「无需清理」/「有上传正在进行暂缓清空」反馈。
  - 修复 `setInboxCleanupInputsEnabled` 原先连带禁用 `#hs-inbox-cleanup-run` 的冲突（自动清理关闭时按钮仍须可用）；`renderInboxCleanupInfo` 在强制清空后即使策略仍关闭也展示已清数量摘要。
- **新增永久护栏**：`internal/share/cleanup_test.go` 的 `TestHostAPIForceClearInboxIgnoresPolicy`（远端 403、坏 JSON 400、关闭策略下普通 run 不删、force 删尽新/旧文件且保留共享目录/分片/符号链接目标）；`internal/share/web_i18n_test.go` 扩展 `TestEmbeddedWebUIInboxCleanupGuardrails` 锁定 force 请求体、倒计时复用与按钮在关闭策略时仍可用。
- **Proof**：`scripts/check.ps1` 全绿；隔离端口 7029 Edge 真浏览器实测「自动清理已关闭」状态下 2 秒倒计时文案单行显示、点取消后 2 个收件文件完好、再次点击读条结束后收件目录清空且共享目录 `keep.txt` 保留；截图 `output/proof-clear/countdown.png` 与 `output/proof-clear/after-clear.png`。

### [2026-12-30] 插单变更：T19 Landing 官网 CI 部署 Cloudflare Pages 并统一 HTTPS 域名
- **来源需求**：用户原话「landing CI时部署到 CF上，域名使用 lanbeam.bailicode.com」，确认 Q1=1 / Q2=1 / Q3=1 后追加「github pages也留着」。
- **影响评估**：无在途 `[~]` 切片；保留 `.github/workflows/pages.yml` 不动，新增独立 Cloudflare Pages 部署流水线，只改 CI 配置、`landing/` 配置、官网 URL 字面量与宿主机外链白名单；不触碰 `7010` / `lan` / 四层防外网护栏与 Go 服务端业务逻辑。
- **澄清结论**：Q1=1→按用户追加要求改为 **GitHub Pages 与 Cloudflare Pages 双平台并存**（不替换 `pages.yml`）；Q2=1（官方 `cloudflare/wrangler-action@v3` + `CLOUDFLARE_API_TOKEN` / `CLOUDFLARE_ACCOUNT_ID` 两项 Secrets，`lanbeam.bailicode.com` 由用户在 CF 控制台手动绑定，CI 不改 DNS）；Q3=1（全仓库 `http://lanbeam.bailicode.com/` 升级为 `https://lanbeam.bailicode.com/`，含三份 README、`manager.go` 外链白名单及测试、内嵌 `web/index.html`、`landing/` 配置）。
- **插单方式**：顺延追加（延续现有最大编号 + 1 定为 `T19`，保留全部原编号不变）。
- **范围/决策调整**：无；`PROJECT.md`「明确不做公网云端中转与账号体系」保持有效（官网静态页托管与软件局域网传输无关）。
- **关键实现假设与永久护栏**：
  - Cloudflare Pages 项目名定为 `lanbeam`，部署目录 `./landing`（零构建），由 `.github/workflows/cloudflare-pages.yml` 在 `push main`（仅 `landing/**` 与本工作流变更）及 `workflow_dispatch` 时经 `cloudflare/wrangler-action@v3` 执行 `pages deploy`；`pages.yml` 完整保留，双平台并存。
  - 顺手修复既有 `pages.yml` `name: Setup GitHub Pages (enablement: true)` 中未转义冒号导致 YAML 解析失败的问题（改为加引号），保障原 GitHub Pages 流水线有效。
  - 新增永久护栏：`main_test.go` `TestLandingCloudflarePagesDeploymentGuardrails` 锁定双平台工作流关键字段、Landing 双平台配置与全站 HTTPS；`scripts/check.ps1` / `check.sh` 增加双流水线断言、官网 HTTPS 白名单断言与（PyYAML 可用时的）YAML 语法校验。

### [2026-12-30] 永久护栏：实时收发流与预览弹窗图片复制及下载图标化（/baili-fix）
- **根因与诉求**：`internal/share/web/app.js` 的 `renderAttachment` 图片分支与 `internal/share/web/index.html` 的 `#preview-modal` 原先只有纯文字「下载」链接（`t('common.download')`），既无复制图片入口，也与工作台其余 thesvg 图标按钮风格不一致；用户明确选择「复制图片本身（非安全上下文回退复制链接）」且仅改造这两处，保持其他附件卡片文字下载不变。
- **修复边界**：
  - `app.js`：新增 `copyImage(att)`——安全上下文且存在 `ClipboardItem` 时拉取图片并归一化为 PNG（JPEG/WebP/GIF 经 canvas 转 PNG）写入系统剪贴板，其余环境或写入异常自动回退 `copyText(absoluteURL, t('toast.copiedImageLink'))`；`renderAttachment` 图片行改为 `.att-image-actions` 内「复制 + 下载」两个 `.icon-btn.att-icon-btn`（复用 `THESVG_ICON_MAP` 的 `copy` / `download`），`renderPreviewModal` 按 `att.kind === 'image'` 显隐 `#preview-copy-image-btn` 并绑定点击。
  - `index.html` / `style.css`：预览弹窗头部 `#preview-copy-image-btn`（`hidden`、`data-thesvg-icon="copy"`）与 `#preview-download-btn`（`data-thesvg-icon="download"`）均为图标按钮，配 `.preview-icon-btn` / `a.icon-btn` 样式与 `title` / `aria-label`。
  - `i18n.js`：中 / 英 / 日三语补齐 `common.copyImage`、`common.downloadTitle`、`toast.copiedImage`、`toast.copiedImageLink`。
- **新增永久护栏**：`internal/share/web_i18n_test.go` 新增 `TestEmbeddedWebImageCopyAndIconDownloadGuardrails`——静态锁定预览弹窗图标占位符、禁止 `#preview-download-btn` 退化为文字按钮、锁定 `copyImage` / PNG `ClipboardItem` / 按图片类型显隐 / 复制按钮事件与样式 / 三语文案；并用 Node 沙箱抽离真实 `copyImage` 函数执行四条行为断言（PNG 直写、JPEG 归一化、非安全上下文回退链接、剪贴板拒绝回退链接），纳入 `scripts/check.ps1` 全量门禁。
- **Proof**：`scripts/check.ps1` 全绿（0 error / 0 warning，新增护栏测试通过）；隔离端口 `7011` 启动最新内嵌资源并通过 `PUT /api/upload/raw?target=stream&name=sample.png&announce=1` 注入 160×90 PNG，真实 Chrome CDP（隔离用户目录 + 9223）分别点击实时流图片行与预览弹窗的复制图标，两次均弹出绿色 Toast「已复制图片到剪贴板」，图标布局见 `C:\Users\htop\AppData\Local\Temp\lanbeam-proof-preview-copy.png` 与 `lanbeam-proof-stream-copy.png`；`CHANGELOG.md` `[Unreleased]` 已同步记录。

### [2026-12-30] 永久护栏：手机端发送按钮可见性、聊天气泡 compat 与刷新后自己消息归属（/baili-fix /baili-ux）
- **根因**：
  1. `tokens.css` / `style.css` 的派生颜色令牌与多处内联样式大量依赖 `color-mix()`（Chrome 111+ 才支持），UC 浏览器等旧版移动内核与黑白模式会把自定义属性判为无效，导致 `.msg-bubble` 的背景与边框全部失效（只留下内边距空白，看起来像消息有留白）、`.composer-box` 边框消失。
  2. `.composer-footer` 使用 `flex-wrap: wrap`，320px 窄屏或手机输入法弹出时 4 个工具按钮把「发送」挤到第二行并被输入法/视口裁掉；黑白模式/强制颜色下按钮前景与背景也可能同色。
  3. `isOwnMessage()` 在 `msg.clientId && state.clientId` 且两者不等时直接 `return false`；刷新后 `state.clientId` 重新生成，历史消息的旧 `clientId` 不匹配导致即使 `senderIP` / `sender` 都是本机，也被判为他人消息显示在左侧。
- **修复边界**：
  - `tokens.css`：明暗三套令牌全部改为字面 hex/rgba 值（含 `--chat-me`、`--chat-me-line`、`--line`、`--line-strong`、`--surface-alt`、`--accent-hover` 与 toast / 宿主面板所需派生色），`style.css` 移除 `:root` 的 `color-mix` 重定义并将 17 处内联 `color-mix` 改为主题令牌，全站零 `color-mix()`。
  - `style.css`：`.composer-footer` 改 `flex-wrap: nowrap`、`.composer-toolbar` 横向滚动且发送按钮 `flex: 0 0 auto; min-width: 56px`，新增 `#btn-send.btn-primary` / `#p2p-send-btn.btn-primary` 显式前景背景对比与 `@media (forced-colors: active)` 高对比度兜底，禁用态透明度提升至 `0.72`。
  - `app.js`：`isOwnMessage()` 命中相同 `clientId` 时立即返回 `true`，否则继续按 `senderIP === state.selfIP` 与 `sender === state.deviceName` 判定；SSE `connected` 在 `selfIP` 变化时也重渲染消息列表。
- **新增永久护栏**：`internal/share/manager_test.go` 新增 `TestEmbeddedUIMobileSendButtonAndOwnHistoryGuardrails`（静态断言 tokens.css / style.css 零 `color-mix`、明暗三套字面令牌、footer 不换行与强制颜色规则，并用 Node 执行 `isOwnMessage` 真实函数断言「旧 clientId + 本机 IP/名称 → 自己」「他人 → 他人」）。
- **Proof**：`scripts/check.ps1` 退出码 `0`（0 error / 0 warning）；Edge CDP 390×844 明暗双主题 + 320×300 窄屏输入法 + 发送后刷新全链路断言通过：`own=4/4`、气泡背景/1px 边框可见、发送按钮始终单行可见且对比度正常；截图 `C:/Users/htop/AppData/Local/Temp/lanbeam-uc-fix/proof-{light,dark,ime,reload-own}.png`。

### [2026-12-30] 永久护栏：消息卡片删除权限归属校验（/baili-fix）
- **根因**：`createMessageCard()` 仅按服务端 `readOnly` 显示删除按钮，任何设备都能删除他人消息卡片；后端 `DELETE /api/messages/{id}` 也无归属校验，绕过界面直调接口即可删除别人的消息。
- **修复边界**：
  - `web/app.js`：`createMessageCard()` 删除按钮改为 `if (!ro && own)`，复制按钮保持对所有消息可用。
  - `store.go`：新增原子方法 `DeleteOwned(id, canDelete) (deleted, exists bool)`，原 `Delete(id)` 委托并传入恒真谓词保持内部无条件删除语义。
  - `server.go`：`handleDeleteMessage` 使用 `DeleteOwned` + `canDeleteMessage`（校验已验证的 SSE `clientId` 匹配或 `senderIP == clientIP(r)`），不存在返回 404、无权返回 403 `FORBIDDEN`，成功仍广播 `message.deleted` 同步其它端。
- **新增永久护栏**：`internal/share/manager_test.go` 新增 `TestMessageDeleteOwnershipAndEmbeddedUIGuardrails`，Go 层用 `X-Test-Remote-IP` 模拟两台设备与宿主机，断言非本人 403 / 本人 200 / SSE `message.deleted` 广播 / 404，并静态锁定内嵌 `createMessageCard` 以 `own` 门控删除且复制在门控之外。
- **Proof**：`scripts/check.ps1` 退出码 `0`；双 Edge CDP 页面（模拟手机 Android · Chrome / 电脑 Windows · Edge）实测自己消息显示「复制 + 删除」、他人消息仅「复制」、自己删除后两端同步消失；截图 `C:/Users/htop/AppData/Local/Temp/lanbeam-uc-fix/proof-delete-{phone,desktop,after-sync}.png`。

### [2026-12-30] `/baili-clean` 文档与规则减噪清理（发布前收口）
- **唯一主规则入口**：`AGENTS.md`（无 `CLAUDE.md` / `GEMINI.md` / `.cursorrules` 等冲突副本，B 组为空，不合并任何规则）。
- **受保护真相源**：`README*.md`、`CHANGELOG.md`、`AGENTS.md`、`.baili/`、`.github/workflows/*`、`packaging/release-intro.md`、`landing/`、`DESIGN.md`、`PRODUCT.md` 及全部业务源码/资源；`.gitignore` 已主动取消忽略 `.baili/` 与 `AGENTS.md`，保持有效。
- **归档位置**：`_archive/docs-20261230/`（含 `ARCHIVE_MANIFEST.md`），镜像归档 `.impeccable/design.json`、`.impeccable/surfaces/internal-share-web-index-html.md`、`promo-video/DESIGN_SPEC.md`；已追加到 `.gitignore` 做 AI 隔离。
- **索引与本地清理**：`git rm --cached -r promo-video` 从 Git 索引移出 83 个宣传视频工程文件（约 9.25 MB，工作区文件保留，`.gitignore` 中 `promo-video/` 规则自此生效）；本地清理 `output/`（77 MB 构建产物与 proof 截图）、`.impeccable/hook.cache.json`、`promo-video/out/`。
- **代码零触碰核验**：`git status --short` 仅体现归档移动、`.gitignore` 与本台账变更，0 个业务代码/运行配置被本次清理改动或删除。

### [2026-12-30] 永久护栏：无前缀高熵随机访问码自动脱敏（/baili-fix）
- **根因**：`internal/share/web/sensitive.js` 仅识别已知厂商密钥前缀（`sk-` / `ghp_` / `AKIA` 等）、JWT、PEM、Bearer、带密 URL 与显式 `key: value` 键值对；无前缀的随机字母数字访问码（如 `********`）直接以明文出现在实时收发流中，用户明确要求按敏感信息以 `*` 号代替。
- **修复边界**：
  - `sensitive.js` 新增 `collectRandomTokenSpans` / `looksLikeRandomSecret` / `shannonEntropy`：对独立出现的 12–32 位 `[A-Za-z0-9]` 串，要求大小写字母 + 数字混合且香农熵 ≥3.5（无厂商前缀随机令牌特征）；12 位以上长数字串（访问码/卡号）一并掩码，排除 13 位毫秒时间戳；排除十六进制摘要、`AAAA` 开头与 `ssh-*/PUBLIC KEY` 上下文的公钥、重复片段模式与短码，避免误伤哈希、公钥、会议号等正常内容。
  - 复用 `isRangeCovered` + `mergeSpans` 与既有 `MASK_TOKEN = '********'`，整条命中执行全掩码、嵌在句子中执行局部掩码，保留卡片「显示 / 隐藏」临时查看和「复制」完整原文，掩码态不渲染链接 `href`。
  - 仍严守禁正则后行断言（兼容旧版移动端 Safari）。
- **新增永久护栏**：`internal/share/sensitive_test.go` 的 `TestSensitiveJSDetectionAndMaskingMatrix` 扩充至 29 组正/负样本（新增裸随机串整条/内嵌/带标点、长数字码 4 组阳性，以及短码、SHA-256 十六进制、毫秒时间戳、重复片段 4 组防误判），纳入 `scripts/check` 全量门禁；`CHANGELOG.md` `[Unreleased] → 问题修复` 同步记录。

### [2026-12-30] 插单变更：T20 二维码中心叠加 LanBeam L LOGO
- **来源需求**：用户附图要求在二维码中放入当前项目使用的 L logo 图标（`internal/share/web/logo.svg`）。
- **影响评估**：当前无 `[~]` 在途切片，无冲突；核心改动在 `internal/share/qrcode.go`（ECC Level L → Level H 并预留中心静区）与 `/api/qr` 的 SVG 输出结构，`qrcode_test.go` 版本/容量断言需同步更新，不触及 `7010`/`lan`/四层防外网护栏，零新增依赖；与 `PROJECT.md`「明确不做」无冲突。
- **插单方式**：顺延追加，编号 `T20`，保留全部原编号不变。
- **范围/决策调整**：无；LOGO 仅叠加在 SVG 二维码（宿主机扫码栏与二维码弹窗共用 `/api/qr`），`--cli` 终端二维码保持纯码可扫。

### [2026-12-30] 永久护栏：服务设置简洁重排与随机口令（/baili-ux /baili-fix）
- **根因**：服务设置弹窗所有字段通栏堆叠、复选框长句难扫视、口令必须手动输入，且「取消 / 保存并生效」随内容滚动消失；用户要求「信息功能虽多但要简洁明了、能不输入则不输入（口令随机化且支持手动输入）」，先出 Demo 确认后落地。
- **修复边界**：
  - `internal/share/web/index.html` / `style.css` 改为两级结构：首屏语言平铺卡片 + 随机口令卡 + 4 个常用开关行 + 「更多设置」折叠；端口/容量/天数/超时改为 78px 短输入与单位后缀、收件目录 148px，隐藏数字微调箭头；HTTPS、自动清理、托盘空闲子参数随开关显隐，底部按钮固定常驻；保留全部既有 ID 与 `#hs-pin type="password"` / `#hs-pin-toggle-btn` 脱敏护栏。
  - `app.js` 新增 `renderHostSettingsPin` / `setHostSettingsPinMode` / `randomizeHostSettingsPin`，复用 `randomSixDigitPIN()`（`crypto.getRandomValues` 拒绝采样）生成随机 6 位口令，保持「未设口令=免密直连」安全默认；开启时自动随机、一键换一个、可切手动输入或免密；校验失败自动展开「更多设置」。
  - `i18n.js` 中/英/日三语同步精简标签并补齐口令与开关说明键。
- **新增永久护栏**：`internal/share/web_i18n_test.go` 新增 `TestEmbeddedWebUISettingsRelayoutGuardrails`，静态断言设置弹窗无下拉、随机口令控件与 `crypto.getRandomValues` 接线、78px 短输入、两级折叠与固定页脚一并纳入 `scripts/check` 全量门禁；真浏览器 1280×840 / 390×844 明暗态截图与口令保存往返实测通过。

### [2026-12-30] T20 实现决策与永久护栏：ECC Level H + 内嵌 L LOGO
- **关键实现假设**：纯 Go 无新增依赖；`EncodeQR` 从 ECC Level L 升为 Level H（30% 容错，Versions 1–10 最大字节容量 119），格式信息由 `0b01` 改为 `0b10`；`RenderSVG()` 在模块网格对齐的中心白底静区上以嵌套 `<svg>` 内嵌 `web/logo.svg` 的真实内容（梯度 id 重命名为 `lb-qr-logo-bg`，静区宽约 20% 且面积 ≤10%，远低于 H 容错预算）；`RenderTerminal()` 保持纯码不叠加图形。
- **永久护栏**：`qrcode_test.go` 新增 `TestEncodeQRVersionsAndInvariants`（Level H 版本/容量/格式信息双拷贝与 ECC 位断言）与 `TestRenderSVGCenterLogoGuardrails`（L 字形路径、白底静区、LOGO 面积 ≤10%、终端纯码），纳入 `scripts/check` 全量门禁。

### [2026-12-30] 永久护栏：CI 门禁去除 macOS hosted runner 依赖（/baili-fix）
- **现象**：run `52726241510`（提交 `707fb95`）的 `Gate check (macos-15-intel)` 在 GitHub Actions 上报 `The job was not acquired by Runner of type hosted even after multiple attempts` 与 `Internal server error`，排队 15 分钟后被取消，`runner_id` 始终为 0；此前 `macos-latest` 门禁同样连续复现（run `52724354677`）。同一 run 的 Ubuntu、Windows、交叉编译任务均成功。
- **根因**：GitHub-hosted macOS runner 容量受限/分配失败，任务从未获得执行机器，属外部基础设施问题，并非工作流表达式或代码缺陷（`labels` 正确为 `macos-15-intel`）。移除 macOS 门禁后的最新提交 `ccbdbcd`（run `52729206581`）CI 已全绿。
- **修复边界**：`ci.yml` 与 `release.yml` 的 `gate` 矩阵统一为 `os: [ubuntu-latest, windows-latest]`，并移除 `ci.yml` 的 `macos_runner` 输入；`release.yml` 的 `build-macos`（DMG + 便携 ZIP 打包）保留，继续通过 `macos_runner` 输入在 `macos-15-intel` / `macos-26-intel` / `macos-15` / `macos-latest` 间切换；darwin 覆盖由 Linux 侧 6 目标交叉 `go vet`（含 `darwin/amd64`、`darwin/arm64`）与 `scripts/build.sh all` 交叉编译 + `file` 架构断言承担。
- **新增永久护栏**：`main_test.go` 新增 `TestCIWorkflowsAvoidBlockingMacOSGate`——静态锁定 `ci.yml` 不得出现 `macos-` 或 `inputs.macos_runner`、必须保留 `os: [ubuntu-latest, windows-latest]` 与 darwin 交叉 vet/架构断言；锁定 `release.yml` 的 `gate` 任务不含 `macos`，`build-macos` 保留 `macos_runner` 覆盖入口与 `scripts/release/package-macos.sh` 打包脚本，纳入 `scripts/check` 全量门禁。
- **Proof**：`scripts/check.ps1` 全绿（0 error / 0 warning）；GitHub Actions run `52729206581`（`ccbdbcd`）三任务全部 success；run `52726241510` job `163184176588` 的失败注解作为根因证据。

### [2026-12-30] 永久护栏：Landing 顶部导航栏日语相对英文右移与裁切（/baili-fix）
- **现象**：`https://lanbeam.pages.dev/?lang=en` 切换 `?lang=ja` 后顶部导航栏整体向右偏移，右侧工具组（检索、语言、主题、GitHub、X）超出页面内容右边界，窄视口下被视口裁切。
- **根因**：`.header-inner` 最大可用内容宽度为 `1180 - 2×56 = 1068px`，`justify-content: space-between` 下品牌与工具组为 `flex-shrink: 0`，导航项 `white-space: nowrap` 无法收缩；日语五个导航标签比英文宽约 89px，整行固有宽度约 `1139px`，超出容器约 `71px`，flex 溢出把工具栏推到容器右侧之外（宽屏也溢出，`body { overflow-x: clip }` 直接裁切）；英文固有宽度 `1054px` 也仅有约 14px 余量，在 ≈1120px 以下同样溢出，且原 `900px` 折叠断点过低。
- **修复边界**（`landing/styles.css`）：
  - 宽屏基线收紧：`header-inner` 间距 `16→12px`、导航项 `padding 12→10px` / `font-size 0.94→0.9rem`、导航间距 `6→4px`、工具区间距 `8→6px`、检索框宽 `190→140px`、语言按钮内边距 `10→8px`、导航下划线同步 `10px` 内缩。
  - 新增 `@media (max-width: 1199px)` 紧凑档（导航字号 `0.86rem`、内边距 `8px`、检索框 `124px` 并隐藏 `Ctrl+K` 提示）；`@media (max-width: 1119px)` 检索框折叠为 `36px` 纯图标按钮（保留 `aria-label`/`title` 与 `Ctrl+K` 快捷键）；导航折叠断点由 `900px` 上调至 `1023px` 显示汉堡菜单抽屉，保证 ≥1024px 才展示桌面导航。
- **新增永久护栏**：`main_test.go` `TestLandingHeaderFitsAllLanguagesGuardrail` —— 解析 `landing/site.config.js` 三语真实导航文案与 `landing/styles.css` 各断点尺寸，按保守字宽模型对 wide / 1199 / 1120 / 1024 四档视口计算「品牌 + 导航 + 工具区」宽度预算并断言不溢出，同时锁定三档断点块与汉堡折叠规则；修前 CSS 必挂、修后必过。
- **Proof**：`scripts/check.ps1` 全绿；Chrome CDP 实测 `ja/en/zh-CN` 在 1440/1280/1199/1120/1080/1024/1023/768/320 全部 `OVERFLOW_CONTENT=0`、右缘与内容右边界像素对齐（修复前 ja 1440 溢出 70.9px、1080 视口溢出并裁切 X 按钮）；证明截图 `C:/Users/htop/AppData/Local/Temp/lanbeam-landing-fix/proof-after-{en,ja}-1440.png`、`proof-after-ja-1080.png`；`CHANGELOG.md` `[Unreleased] → 问题修复` 已同步。
