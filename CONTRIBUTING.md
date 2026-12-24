# Contributing to LanBeam

感谢你关注并参与 **LanBeam** 的开源建设！无论是反馈 Bug、提出建议还是提交 Pull Request，都非常欢迎。

## 参与方式

- **报告 Bug**：提交 Issue 时请尽量提供版本号、操作系统/架构、复现步骤、预期行为与实际表现。
- **功能建议**：请说明具体使用场景及预期收益；项目坚持“极轻、零 CGO、纯局域网离线可用”的核心原则。
- **提交代码**：Fork 本仓库后基于 `main` 创建功能或修复分支，验证通过后提交 Pull Request。

## 开发环境

- **Go**：1.22+（CI 与 Release 流水线使用 Go 1.24），默认使用 `CGO_ENABLED=0` 零 CGO 构建。
- **Node.js（可选）**：22+，用于门禁脚本中的前端 `node --check` 语法校验。
- **打包工具（按需）**：
  - Windows 安装包需要 [NSIS 3](https://nsis.sourceforge.io/)（`makensis`）；
  - Linux `.deb`/`.rpm` 需要 [`nfpm`](https://github.com/goreleaser/nfpm)。

## 目录结构

| 路径 | 说明 |
| :--- | :--- |
| `main.go` | 程序入口、CLI 参数解析与偏好合并 |
| `internal/share/` | 核心 HTTP/SSE 服务、可热重启 `Manager`、文件流式传输、鉴权、访问感知、二维码与防火墙诊断 |
| `internal/share/web/` | 原生 HTML / CSS / ES6 JS 双模式工作台（通过 `//go:embed` 内嵌，无构建打包器） |
| `internal/desktop/` | Windows 零 CGO WebView2 桌面壳、托盘、原生选目录、单实例与跨平台偏好记忆 |
| `cmd/release-helper/` | 零外部依赖发布助手（`icns`、`syso`、`portable`、`notes`、`winver`） |
| `packaging/` | 三端打包模板（NSIS、macOS `Info.plist`、Linux `nfpm`/`.desktop`）与 Release 介绍文案 |
| `scripts/` | 门禁脚本（`check.ps1`/`check.sh`）、跨平台构建脚本（`build.bat`/`build.sh`）与发布打包脚本 |

## 常用开发与构建命令

```powershell
# Windows 本地运行
go run .                 # 桌面模式
go run . --cli           # 命令行模式

# Windows 构建脚本（自动动态生成并清理 .syso 图标资源）
scripts\build.bat build  # 编译桌面单文件 (output\LanBeam.exe)
scripts\build.bat cli    # 编译控制台 CLI 版 (output\LanBeam-cli.exe)
scripts\build.bat all    # 交叉编译 6 个平台目标 (Win/macOS/Linux amd64+arm64)
```

```bash
# macOS / Linux 构建脚本
./scripts/build.sh build # 编译当前平台二进制 (output/LanBeam)
./scripts/build.sh all   # 交叉编译 6 个平台目标
```

## 提交前门禁检查

提交 Pull Request 前，请确保本地一键门禁全部通过（与 GitHub Actions CI 完全一致）：

```powershell
# Windows
powershell -ExecutionPolicy Bypass -File scripts/check.ps1
```

```bash
# macOS / Linux（含 -race 竞态检测）
bash scripts/check.sh
```

门禁包含：`gofmt` 格式检查、`go vet ./...` 静态检查、`node --check internal/share/web/app.js`、无超时边界检查与全量 `go test`。

## 核心设计约束

提交改动时请务必遵守以下项目红线：

1. **保持零 CGO 与零前端打包器**：不要引入需要 CGO 或前端构建链的新依赖。
2. **保持 `ReadTimeout: 0` 与 `WriteTimeout: 0`**：`internal/share/server.go` 与 `internal/share/manager.go` 均禁止设置读写超时，防止大文件传输和 SSE 长连接中断。
3. **文件安全与句柄关闭**：所有文件操作必须经过 `internal/share/pathutil.go` 的安全路径校验；Windows 上删除文件前必须先 `Close` 句柄。
4. **宿主机控制严格隔离**：`/api/host/*` 与 `host.access` 事件仅限本机回环并校验随机 `hostToken`，不要向远端接口泄露宿主机路径或内部状态。
5. **端口与局域网绑定红线**：默认端口固定 `7010`、默认监听固定 `lan`（仅绑定 RFC1918 私有 IP 与 `127.0.0.1`），严禁将 `config.go` 或 `main.go` 改回 `0.0.0.0` / `::` 或移除 HTTP 来源拦截与防火墙私网段限制。
6. **勿导入 `go-webview2/pkg/webview2`**：该包在 Go 1.24 amd64 上存在 `init()` panic 问题，项目仅使用 `pkg/edge` 与 `webviewloader`。
7. **不要提交 `.syso` 文件**：Windows COFF 图标资源在构建时由 `cmd/release-helper syso` 动态生成并自动清理。
8. **保持 LF 换行符**：仓库通过 `.gitattributes` 统一使用 LF（`*.bat` 保留 CRLF）。

## 提交与 PR 规范

- 提交信息遵循 [Conventional Commits](https://www.conventionalcommits.org/zh-hans/v1.0.0/)：`feat:`、`fix:`、`docs:`、`refactor:`、`perf:`、`test:`、`chore:`。
- 修改核心逻辑或修复 Bug 时，请同步补充相应的单元测试或回归测试。
- 每个 PR 尽量聚焦单一主题，并在描述中说明改动背景、测试结果（UI 改动建议附截图）。
- 向本仓库提交贡献即表示你同意你的代码按照项目 [MIT License](LICENSE) 开源授权。
