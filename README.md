<p align="center">
  <img src="./assets/readme/hero.svg" width="100%" alt="LanBeam · 局域网快传：极轻桌面端、零 CGO、纯局域网离线双向收发工具" />
</p>

<p align="center">
  <a href="https://github.com/bailicode/lan-beam/releases">下载安装包</a> ·
  <a href="#界面预览">界面预览</a> ·
  <a href="#快速上手">快速上手</a> ·
  <a href="#核心能力">核心能力</a> ·
  <a href="#双模式隔离与安全边界">双模式隔离</a> ·
  <a href="#命令行与-curl">命令行与 curl</a> ·
  <a href="CHANGELOG.md">更新日志</a>
</p>

**LanBeam** 是一款极轻桌面端、零 CGO、纯局域网离线可用的消息与文件/目录双向收发工具。双击即可启动并展示高清二维码，同一局域网内的手机或电脑扫码/打开浏览器就能免装客户端互传文字、截图、大文件与整目录，全程不经过公网云端。

> 当前已发布首个公开预发布版本 [`v0.1.0-pre.1`](https://github.com/bailicode/lan-beam/releases/tag/v0.1.0-pre.1)（Pre-release），欢迎下载体验并反馈问题。

## 界面预览

<p align="center">
  <img src="./assets/readme/showcase.png" width="100%" alt="LanBeam 真实工作台界面预览：左侧为桌面宿主机三栏浅色界面（含本机控制栏、文件访问动态与常驻二维码），右侧为手机扫码远端深色浏览器界面（自动隐藏宿主机控制区）" />
</p>

<p align="center"><sub>左：桌面宿主机三栏工作台（浅色主题，含本机控制栏、访问动态角标与常驻高清二维码）· 右：手机扫码远端浏览器（深色主题，自动隐藏宿主机控制区）。内置界面使用示例数据截图。</sub></p>

## 快速上手

### 下载安装

前往 [GitHub Releases](https://github.com/bailicode/lan-beam/releases) 下载对应平台产物（`v0.1.0-pre.1` 提供三端 `x64` / `arm64` 共 14 个预编译包，压缩包体积约 **2.1–3.5 MiB**，并附 `SHA256SUMS.txt` 校验文件）：

| 平台 | 安装版 | 绿色便携版（内置 `LanBeam.portable`） |
| :--- | :--- | :--- |
| **Windows** (`x64` / `arm64`) | `LanBeam-<ver>-windows-<arch>-Setup.exe`（NSIS，默认当前用户免 UAC） | `LanBeam-<ver>-windows-<arch>-Portable.zip` |
| **macOS** (`x64` / `arm64`) | `LanBeam-<ver>-darwin-<arch>.dmg`（含 `LanBeam.app`） | `LanBeam-<ver>-darwin-<arch>-Portable.zip` |
| **Linux** (`x64` / `arm64`) | `LanBeam-<ver>-linux-<arch>.deb` / `.rpm` | `LanBeam-<ver>-linux-<arch>-Portable.tar.gz` |

> **真·便携绿色模式**：程序同级存在 `LanBeam.portable` 标记文件（便携包已内置）或传入 `--portable` 参数时，配置 `config.json` 与 WebView2 缓存统一存放在程序同级 `data/` 目录（macOS 为 `LanBeam.app` 同级 `data/`），不在系统目录留痕。

### 三步开始互传

1. **启动共享**：Windows 直接双击 `LanBeam.exe`（或把任意文件夹拖到 `LanBeam.exe` 图标上即可直接共享该目录）；macOS / Linux 运行 `LanBeam` 会自动在默认浏览器打开宿主机工作台。
2. **设备接入**：手机与电脑连接同一 Wi-Fi / 局域网，扫主窗口右侧高清二维码（或输入推荐局域网地址）即可进入工作台。
3. **双向收发**：在左侧「实时收发流」互传文字、代码、截图或拖入文件/文件夹（默认落盘至 `received/`，按需创建）；在右侧「共享目录」浏览、筛选、上传、新建目录或流式打包下载 `.zip`。

> **Windows 桌面托盘与内存释放说明**：复用系统自带 WebView2（不内嵌 Chromium 内核）；点击右上角关闭按钮会缩回系统托盘并销毁 WebView2 控制器与子进程树，后台仅保留纯 Go 托盘服务。若系统未安装 WebView2，会自动降级唤起默认浏览器。关窗进托盘后默认空闲 **10 分钟**自动暂停全部共享（可在服务设置中调整为 `1–1440` 分钟或关闭）。

## 核心能力

- **不限形态双向收发**：
  - 实时同步文字与代码片段（`Enter` 发送 / `Shift+Enter` 换行，保护中文输入法组合态防误发），支持 `Ctrl+V` 贴截图秒发。
  - 大文件流式上传/落盘（`256 KB` 缓冲复用，无读写超时断开，传输中断自动清理半成品，同名自动防覆盖重命名），下载支持 HTTP `Range` 断点续传。
  - 支持多层目录递归上传与按目录/多选流式 `.zip` 打包下载。
- **内置多类型在线预览**：
  - 支持图片灯箱预览（上下张切换）、音视频流式播放、PDF 内嵌预览，以及 **512 KB** 内文本/代码预览（自动识别二进制文件）。
  - 对 `.html`、`.htm`、`.svg`、`.xml`、`.js` 等活跃类型内联预览时自动降级为 `text/plain; charset=utf-8` 并附加 `Content-Security-Policy: sandbox` 与 `X-Content-Type-Options: nosniff`，防止同源 XSS。
- **宿主机精细控制与状态感知**：
  - 本机控制栏支持运行期热切共享目录、端口（改端口自动切换）、访问口令 PIN、只读模式、是否允许删除及消息历史持久化（`.lanbeam/history.json`）。
  - 支持**独立暂停共享目录**（仅暂停目录浏览/上传/下载，左侧实时收发流照常运行）与**全局暂停共享**（实时广播并断开远端 SSE，扫码访问返回自包含提示页，恢复后自动重连）。
  - 仅宿主机本机可见的**文件访问动态**（记录远端预览/下载/打包，内存保留最近 **200** 条，HTTP `Range` 分片 **30 秒**滑动窗口去重），支持一键清空。
  - 自动降权 WSL、Docker、VMware、Clash/Mihomo、Tailscale 等虚拟/代理网卡并排除 `198.18.0.0/15`、`100.64.0.0/10` 地址段；Windows 支持防火墙拦截检测与 UAC 一键放行，Linux 支持 `ufw` / `firewalld` 状态诊断并给出放行命令。
- **极轻体积与零 CGO**：
  - 全平台使用 `CGO_ENABLED=0` 静态构建，前端为原生 HTML / CSS / ES6 JS 并通过 `//go:embed` 内嵌二进制，无 Electron 与前端打包链。
  - 运行时默认调优 `GOGC=25` 与 `GOMEMLIMIT=32MiB`（尊重外部环境变量覆盖），并配合工作集裁剪。
  - 实测 6 平台未压缩单二进制约 **6.2–7.2 MiB**（`linux-arm64` 6.2 MiB ~ `windows-amd64` 7.2 MiB）；默认窗口尺寸 `1280×800` DIP（自适应 DPI 与工作区，记住上次尺寸、目录与偏好），支持单实例防多开。

## 双模式隔离与安全边界

<p align="center">
  <img src="./assets/readme/architecture.svg" width="100%" alt="LanBeam 双模式安全隔离与零云端架构图：宿主机仅限 127.0.0.1 加 32 字节随机 hostToken，核心 Go 服务负责无超时流式传输与路径防穿越，局域网远端设备可设 PIN 且调用 /api/host/* 一律返回 403" />
</p>

- **严格隔离本机控制权**：宿主机管理接口 `/api/host/*` 与文件访问动态事件仅允许本机回环地址并校验启动期生成的 32 字节随机 `hostToken`（HttpOnly Cookie 或 `X-LanBeam-Host-Token`）；远端设备调用一律返回 `403`，`/api/info` 也不向远端泄露 `hostMode` 与宿主机绝对路径。
- **文件系统与删除边界**：所有文件操作均经 `SafeResolve` 路径校验，严格限定在宿主机选定的共享根目录内；默认禁止 Web 端物理删除磁盘文件，须显式开启 `--allow-delete`。
- **使用边界提醒**：项目面向纯局域网离线直连，默认使用明文 HTTP（零证书配置）。在公共 Wi-Fi 或不受信网络中，建议开启 `--pin` 访问口令、`--readonly` 只读模式或 `--pause-dir` 暂停共享目录。详见 [SECURITY.md](SECURITY.md)。

## 命令行与 curl

### `--cli` 命令行模式

```bash
# 默认共享当前目录，监听 7010 端口并在终端打印二维码
LanBeam --cli

# 指定目录、端口、访问口令、允许删除与消息历史持久化
LanBeam --cli ./files -p 7010 --pin 1234 --allow-delete --persist

# 启动时暂停共享目录，仅开放左侧实时收发流
LanBeam --cli ./docs --pause-dir

# 只读分享并自动打开本机默认浏览器（Windows 可附加 --allow-firewall 自动弹窗放行）
LanBeam --cli ./docs --readonly --open
```

### `curl` 快捷直传

若启用了口令保护，在命令中附加 `-H "X-LanBeam-Pin: <PIN>"` 即可：

```bash
curl -d "hello from curl" http://127.0.0.1:7010/api/messages
curl -F "file=@app.exe" http://127.0.0.1:7010/api/upload
curl -T big.iso "http://127.0.0.1:7010/api/upload/raw?name=big.iso"
```

<details>
<summary>展开查看完整命令行参数（共 18 项）</summary>

| 参数 | 短参数 | 默认值 | 说明 |
| :--- | :---: | :---: | :--- |
| `--cli` | — | `false` | 以纯命令行模式运行（不打开桌面窗口或托盘） |
| `--tray` | — | `false` | 桌面模式下启动后直接驻留系统托盘 |
| `--portable` | — | `false` | 便携模式：将配置与缓存保存在程序同级 `data/` 目录 |
| `--no-single-instance` | — | `false` | 禁用桌面单实例互斥检查 |
| `--port` | `-p` | `7010` | 监听端口（被占用自动顺延，连续 3 次仍占用则随机分配；`0` 为随机端口） |
| `--host` | — | `lan` | 绑定监听地址（默认 `lan`：仅绑定局域网私有 IP 与 `127.0.0.1`，严禁 `0.0.0.0` / `::` / 公网 IP） |
| `--inbox` | — | `received` | 实时流上传文件保存子目录（`.` 表示存根目录） |
| `--pin` | — | `""` | 可选访问口令（留空免密直连） |
| `--readonly` | — | `false` | 只读模式（禁止发消息、上传、新建目录与删除） |
| `--pause-dir` | — | `false` | 启动时暂停共享目录，仅开放实时收发流 |
| `--allow-delete` | — | `false` | 允许 Web 端物理删除宿主机共享目录内文件 |
| `--persist` | — | `false` | 将实时消息流历史持久化到 `.lanbeam/history.json` |
| `--title` | — | `LanBeam · 局域网快传` | 自定义网页标题 |
| `--open` | — | `false` | CLI 模式下启动后自动打开本机默认浏览器 |
| `--no-qr` | — | `false` | CLI 模式下不在终端打印二维码 |
| `--allow-firewall` | — | `false` | Windows 检测到防火墙拦截时自动弹窗 UAC 放行 |
| `--debug` | `-d` | `false` | 打印 HTTP 访问日志 |
| `--version` | `-v` | — | 打印版本号并退出 |

</details>

## 从源码运行与参与贡献

需要 Go 1.22+（CI 与 Release 流水线使用 Go 1.24）：

```bash
go run .        # 桌面模式
go run . --cli  # 命令行模式
```

跨平台构建脚本、本地一键门禁检查、核心设计约束及打包说明见 [CONTRIBUTING.md](CONTRIBUTING.md)；版本变更见 [CHANGELOG.md](CHANGELOG.md)；安全策略见 [SECURITY.md](SECURITY.md)；社区规范见 [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)。

## 许可证

[MIT License](LICENSE) © 2026 BailiCode
