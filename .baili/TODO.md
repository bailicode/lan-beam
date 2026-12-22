# 开发任务看板（纵向切片）

> 状态图例：`[ ]` 待做 · `[~]` 进行中 · `[x]` 已完成（已附 Proof）· `[!]` 阻塞需人工
> 类型图例：`自动`（可由 `/baili-dodo` 连续推进）· `需确认`（必须停下来让人类拍板）

| ID | 状态 | 任务（端到端切片） | 类型 | 来源 | 依赖 | 验收 Proof 标准 |
| :--- | :---: | :--- | :---: | :---: | :---: | :--- |
| T1 | `[x]` | 搭建一键 `scripts/check` 门禁（`gofmt` + `go vet` + JS 语法与边界检查 + 全量 `go test`，支持 Win/Unix） | 自动 | 插单 | 无 | 已通过：`scripts/check.ps1` 退出码 0（gofmt/vet/node --check/边界/go test 全绿，0.28s） |
| T2 | `[x]` | Stage 0 共享契约前置：可热重启的服务生命周期管理器 + 仅限本机 Token 鉴权的 `/api/host/*` 控制接口（切目录/端口/PIN/只读/删文件/持久化、暂停恢复、防火墙放行；兼容原 API） | 自动 | 插单 | T1 | 已通过：`scripts/check.ps1` 全绿；`manager_test.go` 覆盖远程/无 Token 403、Cookie 绕过 PIN、热切目录、暂停 503、mock 选目录与防火墙放行 |
| T3 | `[x]` | 双模式工作台升级：本机视图常驻高清二维码 + 图形化设置栏（点选目录/端口/PIN/权限开关、暂停恢复、浏览器打开、防火墙一键放行）；局域网浏览器端自动隐藏宿主机控制区 | 自动 | 插单 | T2 | 已通过：`scripts/check.ps1` 全绿（含 `node --check`）；断言内嵌 HTML 含 `#host-bar` / `#host-qr-panel` / `#host-settings-modal` 且远程 `/api/info` 不含 `hostMode`/`rootDir` |
| T4 | `[x]` | Windows 零 CGO 极轻桌面壳：`-H=windowsgui` 无黑框单文件 + 系统 WebView2 独立窗 + 原生选目录 + 系统托盘（关窗销毁 WebView 释放内存；缺 WebView2 自动降级浏览器；保留 `--cli` 与 `--tray`） | 自动 | 插单 | T3 | 已通过：`CGO_ENABLED=0` 构建 `output\lanbeam.exe` **6.98 MB**（7,316,480 B）；实测 `--tray` 后台 `19.1 MB` / `0` 个 WebView2 子进程；开窗（WebView2 树 109.87 MB）后 `WM_CLOSE` 缩托盘 `WebView2Procs: 1 -> 0` |
| T5 | `[x]` | 日常易用性闭环：持久化记忆上次共享目录与偏好设置、单实例防多开（二次双击唤起已有窗口，CLI/显式参数可跳过）；macOS/Linux 无参数启动自动开浏览器工作台 | 自动 | 插单 | T4 | 已通过：`scripts/check.ps1` 全绿；`prefs_test.go`、`singleinstance_windows_test.go`、`main_test.go` 全部通过 |
| T6 | `[x]` | 应用图标 `.syso`、跨平台构建脚本、CI 与文档同步（内嵌多尺寸 `.ico`、更新 `build.bat`/`build.sh`/`.github/workflows/ci.yml`/`README.md`/`.baili/MAP.md`） | 自动 | 插单 | T5 | 已通过：`scripts/check.ps1` 全绿；`build.bat build` 与 `build.bat all`（6 目标零 CGO）全部通过，Win amd64 **7.01 MB** |
| T7 | `[x]` | 客户端文件查看/下载感知闭环：后端埋点记录远端对文件的预览/下载/打包下载（排除本机、`Range` 去重、关联设备昵称与 IP、内存 200 条 + 文件累计次数）；新增仅本机鉴权的 `GET/DELETE /api/host/access-logs` 与仅推本机的 `host.access` SSE 事件；宿主机 UI 新增顶部「访问动态」按钮与明细弹窗、实时 Toast 提醒及文件行 `👁/⬇` 次数角标（远端彻底隐藏隔离） | 自动 | 插单 | T6 | 已通过：`scripts/check.ps1` 全绿、`-count=5` 压测全绿、Win & Linux 零 CGO `go build ./...` 退出码 0；覆盖 `host.access` 仅本机可收、`Range` 30s 去重、本机自查排除、`/api/host/access-logs` 远程 403 / 本机 200 与清空、内嵌 UI 控件断言 |
| T8 | `[x]` | 便携模式、版本号注入与 `LanBeam` 命名统一：将 `main.go` `appVersion` 改为可 `-ldflags` 注入的 `var`、`appName` 统一为 `LanBeam` 并新增 `--portable`；在 `prefs.go` / `app_windows.go` 实现真便携目录解析（检测同级/macOS `.app` 同级 `LanBeam.portable` 或 `--portable` 后将 `config.json` 与 WebView2 缓存落盘至 `<dir>/data/`）；统一 `build.sh`、`build.bat`、`ci.yml` 产物名为 `LanBeam` | 自动 | 插单 | T7 | 已通过：`scripts/check.ps1` 全绿；`TestResolveStoragePathsPortableAndStandard` 与 `TestParseCLIArgsPortableAndVersion` 通过；实测 `-ldflags "-s -w -X main.appVersion=9.9.9"` 构建后 `--version` 输出 `LanBeam v9.9.9`；`build.bat all` 6 目标零 CGO 均产出 `LanBeam` / `LanBeam.exe` |
| T9 | `[x]` | 三端打包与 GitHub Actions 自动发布流水线：新增 Windows NSIS（单用户默认 / 全用户可选）、macOS `.app` + `.dmg`（含纯 Go 生成 `AppIcon.icns` 与 ad-hoc 签名）、Linux `.deb`/`.rpm`（`nfpm`，含 `.desktop` 与 SVG 图标）及三端 `Portable` 打包脚本；新增纯 Go 发布助手 `cmd/release-helper`（`icns`/`portable`/`notes`/`winver`）与 Release 正文（截图同款 Download 矩阵表 + 折叠 SHA-256 表 + `SHA256SUMS.txt`）；新增 `.github/workflows/release.yml`（`v*` Tag 自动发布 + `workflow_dispatch` 手动/Draft 试跑）并同步文档 | 自动 | 插单 | T8 | 已通过：`scripts/check.ps1` 全绿（含 `cmd/release-helper` 4 组单测）；实测 `package-windows.ps1`（NSIS 3 + `/INPUTCHARSET UTF8`）产出 Win x64/arm64 `Setup.exe`（2.40 MB / 2.06 MB）与 `Portable.zip`（3.07 MB / 2.80 MB）；实测 Linux `x64` `Portable.tar.gz`、`AppIcon.icns`（129 KB）及 Release Download/SHA-256 说明生成；YAML 与 4 个 Shell 脚本语法全绿 |

## 变更说明

- 2026-12-21：用户完成 Q1–Q3 拍板后触发 `/baili-dodo`，采用 **`Stage 0 共享契约前置`** 插入 `T1`–`T6` 连续执行（全部标为 `自动`）。
- 2026-12-21（阶段收尾 `/baili-done`）：`T1`–`T6` 全部 `[x]` 完成（已完成 6 · 进行中 0 · 待做 0 · 阻塞 0），无遗留项。
- 后续中途新增任务统一追加到表格末尾（`来源` 填 `插单`），保留原有编号不重排。
- 2026-12-22（`/baili-add`）：采用 **`顺延追加`** 新增 `T7`（客户端文件查看/下载感知闭环），已确认 Q1/Q2 边界并直接开工。
- 2026-12-22（`/baili-add`）：采用 **`顺延追加`** 新增 `T8`–`T9`（便携模式、`LanBeam` 命名统一、三端安装/绿色包构建与 GitHub Actions Release 自动发布），用户已确认 Q1–Q3 并选择连续执行 `/baili-dodo`。
