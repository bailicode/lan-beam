<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="./assets/readme-banner-dark.png" />
    <source media="(prefers-color-scheme: light)" srcset="./assets/readme-banner-light.png" />
    <img alt="LanBeam · 局域网快传 Banner" src="./assets/readme-banner-dark.png" width="100%" />
  </picture>
</p>

<div align="center">
  <p><strong>极轻桌面端 · 零 CGO · 离线可用的局域网消息与文件/目录双向收发工具</strong></p>
  <p>双击即用（无命令行黑框），同时完全兼容局域网浏览器打开与 <code>--cli</code> 命令行直传。</p>
  <p>LanBeam is an open-source project by BailiCode. · <a href="https://github.com/bailicode/lan-beam">github.com/bailicode/lan-beam</a></p>
</div>

---

## 核心特性

- **极轻桌面端 & 低内存驻留**：
  - Windows 走纯 Go **零 CGO** 路线，复用系统自带 **WebView2**（不打包浏览器内核），单文件仅约 **7.0 MB**（含多尺寸应用图标）。
  - 关闭主窗口缩回系统托盘时自动**销毁 WebView2 子进程树**释放内存，后台待机仅约 **19 MB**；未安装 WebView2 的旧系统自动降级唤起默认浏览器。
  - 支持记忆上次共享目录与偏好设置、单实例防多开（再次双击自动唤起已有窗口）。
  - 拖入任意文件夹到 `LanBeam.exe` 图标即可直接以桌面模式共享该目录。
  - 提供**安装版**与**真·便携绿色版（`Portable`）**：绿色版自带 `LanBeam.portable` 标记（也支持 `--portable` 参数），配置 `config.json` 与 WebView2 缓存全部保存在程序同级 `data/` 目录。
- **本机控制 bar & 常驻高清二维码**：
  - 本机桌面端/宿主机窗口提供顶部控制栏（点选共享目录、打开目录、暂停/恢复局域网共享、端口/口令/权限可视化设置、浏览器打开、防火墙一键放行）与**常驻白底高对比度二维码侧栏**，手机一扫即连。
  - 局域网其他设备通过浏览器访问时自动隐藏宿主机控制区，仅保留清爽双栏收发界面；本机管理接口严格限制 `127.0.0.1` + 启动期随机 Token。
- **不限内容形态 & 跨平台兼容**：
  - 支持文字/代码实时同步、`Ctrl+V` 贴截图秒发、任意大文件流式落盘（无超时断开、中断自动清半成品、下载支持 HTTP Range 断点续传）与多层目录递归上传/流式 `.zip` 打包下载。
  - macOS / Linux 保持 `CGO_ENABLED=0` 一键交叉编译，双击/无参数启动自动唤起系统浏览器工作台。
  - 完整保留 `--cli` 纯命令行模式与 `curl` 快捷直传接口。

---

## 构建与校验

### 一键门禁检查

```powershell
# Windows
powershell -ExecutionPolicy Bypass -File scripts/check.ps1
```

```bash
# macOS / Linux
bash scripts/check.sh
```

### 跨平台脚本

- **Windows**：双击 `scripts\build.bat` 弹出菜单，或命令行：
  ```bat
  scripts\build.bat build          :: 编译无黑框桌面单文件 (output\LanBeam.exe)
  scripts\build.bat cli            :: 编译控制台 CLI 版 (output\LanBeam-cli.exe)
  scripts\build.bat all            :: 交叉编译 6 个平台目标 (Win GUI / Mac / Linux amd64+arm64)
  scripts\build.bat check          :: 运行一键门禁 (scripts\check.ps1)
  scripts\build.bat dev            :: 启动本地开发
  scripts\build.bat test           :: 运行全部测试
  scripts\build.bat fmt            :: 格式化代码
  scripts\build.bat clean          :: 清理 output\
  ```
- **macOS / Linux**：
  ```bash
  chmod +x scripts/build.sh
  ./scripts/build.sh build         # 编译当前平台二进制 (output/LanBeam)
  ./scripts/build.sh all           # 交叉编译全平台 6 个目标
  ./scripts/build.sh check         # 运行一键门禁 (scripts/check.sh)
  ./scripts/build.sh dev           # 本地开发运行
  ./scripts/build.sh test          # 运行测试（含 -race）
  ```

### 发布与三端安装包（GitHub Actions）

推送 `v*` 或 `pre-v*` 标签（如 `v1.2.0`、`pre-v0.1.0`）或在 Actions 页面手动触发 `Release` 工作流（可选 Draft 草稿试跑），将自动通过三平台门禁并并行构建发布以下产物（统一首字母大写 `LanBeam`，绿色版带 `Portable` 字样），同时生成下载矩阵表与折叠 SHA-256 校验表及 `SHA256SUMS.txt`：

| 平台 | 安装版 | 绿色便携版（内置 `LanBeam.portable`） |
|---|---|---|
| **Windows** (`x64` / `arm64`) | `LanBeam-<ver>-windows-<arch>-Setup.exe`（NSIS，单用户默认 / 全用户可选） | `LanBeam-<ver>-windows-<arch>-Portable.zip` |
| **macOS** (`x64` / `arm64`) | `LanBeam-<ver>-darwin-<arch>.dmg`（含 `LanBeam.app`） | `LanBeam-<ver>-darwin-<arch>-Portable.zip` |
| **Linux** (`x64` / `arm64`) | `LanBeam-<ver>-linux-<arch>.deb` / `.rpm` | `LanBeam-<ver>-linux-<arch>-Portable.tar.gz` |

本地构建 Windows 安装包与便携包（需安装 NSIS 3）：

```powershell
pwsh -ExecutionPolicy Bypass -File scripts/release/package-windows.ps1 -Version 1.1.0 -Arch all -OutDir dist
```

---

## 快速使用

### 桌面模式（推荐普通用户）

- **Windows**：直接双击 `LanBeam.exe`（或把文件夹拖到 `LanBeam.exe` 图标上）。
  - 主窗口右侧常驻高清二维码，手机连同一 Wi-Fi 扫码即用。
  - 点击右上角关闭按钮会最小化到右下角系统托盘并释放 WebView2 内存，右键托盘菜单可切换目录、暂停/恢复、浏览器打开、放行防火墙或彻底退出。
- **macOS / Linux**：运行 `./LanBeam` 自动启动服务并在默认浏览器中打开宿主机控制工作台。

### 命令行模式（`--cli`）

```bash
# 默认纯命令行共享当前目录，端口 7010
lanbeam --cli

# 指定共享目录、端口、口令、允许删除与历史持久化
lanbeam --cli ./files -p 7010 --pin 1234 --allow-delete --persist

# 只读分享并自动打开本机浏览器
lanbeam --cli ./docs --readonly --open

# Windows 防火墙拦截时自动弹出管理员授权框一键放行
lanbeam --cli --allow-firewall
```

### 常用参数

| 参数 | 短参数 | 默认值 | 说明 |
|---|---|---|---|
| `--cli` | — | `false` | 以纯命令行模式运行（不打开桌面窗口或托盘） |
| `--tray` | — | `false` | 桌面模式下启动后直接驻留系统托盘 |
| `--portable` | — | `false` | 便携模式：将 `config.json` 与 WebView2 缓存保存在程序同级 `data/` 目录（存在 `LanBeam.portable` 标记时自动启用） |
| `--no-single-instance` | — | `false` | 禁用桌面单实例互斥检查 |
| `--port` | `-p` | `7010` | 监听端口（被占用自动顺延，连续 3 次仍占用则随机分配；`0` 为随机端口） |
| `--host` | — | `0.0.0.0` | 绑定监听地址 |
| `--inbox` | — | `received` | 实时流上传文件的保存子目录（`.` 表示存根目录） |
| `--pin` | — | `""` | 可选访问口令（留空免密直连） |
| `--readonly` | — | `false` | 只读模式 |
| `--allow-delete` | — | `false` | 显式允许 Web 端物理删除宿主机共享目录内文件 |
| `--persist` | — | `false` | 将消息流历史持久化到 `.lanbeam/history.json` |
| `--title` | — | `LanBeam · 局域网快传` | 自定义网页标题 |
| `--open` | — | `false` | CLI 模式下启动后自动打开本机默认浏览器 |
| `--no-qr` | — | `false` | CLI 模式下不在终端打印二维码 |
| `--allow-firewall` | — | `false` | Windows 检测到防火墙拦截时自动弹窗 UAC 放行 |
| `--debug` | `-d` | `false` | 打印 HTTP 访问日志 |
| `--version` | `-v` | — | 打印版本号并退出 |

### `curl` 快捷直传

```bash
curl -d "hello from curl" http://127.0.0.1:7010/api/messages
curl -F "file=@app.exe" http://127.0.0.1:7010/api/upload
curl -T big.iso "http://127.0.0.1:7010/api/upload/raw?name=big.iso"
```

---

## 许可证

[MIT](LICENSE)
