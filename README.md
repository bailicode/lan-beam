<div align="center">
  <img src="internal/share/web/logo.svg" width="84" height="84" alt="LANBeam Logo" />
  <h1>LANBeam</h1>
  <p><strong>零外部依赖 · 单二进制 · 离线可用的局域网消息与文件/目录双向收发工具</strong></p>
  <p>打开 HTTP 地址或扫码即用，不限系统、不限格式、不限大小。</p>
</div>

---

## 核心特性

- **零外部依赖单二进制**：纯 Go 标准库实现 HTTP、SSE 实时推送、流式 Zip、QR 码编码器与 Windows 防火墙自检/UAC 一键放行；前端原生 HTML/CSS/JS 通过 `//go:embed` 内嵌，完全离线运行。
- **混合双视图工作台**：桌面端左「实时收发流」+ 右「共享目录浏览器」并排展示（支持单栏展开），手机端自动切换双 Tab 并带未读提醒；内置浅色/深色主题。
- **不限内容形态**：
  - **文字 / 代码**：实时多端同步、URL 自动可点击、一键复制。
  - **截图 / 图片**：页面任意位置 `Ctrl+V` / `Cmd+V` 粘贴截图秒发、内联缩略图与灯箱大图预览。
  - **任意文件 / 软件安装包**：`.exe` / `.dmg` / `.apk` / `.iso` 等无格式与大小限制，流式落盘零内存缓冲、无超时断开；中断/取消自动清理半成品文件；下载支持 HTTP Range 断点续传。
  - **完整多层目录**：拖拽或选择整个文件夹递归上传保留目录结构，实时流聚合为单张文件夹卡片，支持一键**零临时盘流式打包 `.zip`** 下载。
- **开箱即用 & 安全默认**：
  - 默认端口 `7000`，被占用自动顺延（`7001`, `7002`...）。
  - 同名文件自动重命名（`file (1).ext`）防覆盖；默认禁止 Web 端物理删除宿主机文件；`.html`/`.svg`/`.js`/`.xml` 内联预览强制降级 `text/plain` + 沙箱头防 XSS。
  - 智能识别并降权 `WSL` / `Docker` / `VMware` / `Mihomo` / `Clash` 等虚拟网卡，优先推荐物理局域网地址并打印终端二维码。
  - 内置 **Windows 防火墙启动自检 + `--allow-firewall` 一键 UAC 提权放行**，以及 **Linux `ufw` / `firewalld` 检测提示**。
  - 实时流附件默认按需存入 `<root>/received/`，消息记录默认纯内存无痕运行（可选 `--persist` 持久化）。
- **天然兼容命令行 (`curl`)**：浏览器与 `curl` 可随时混用直传。

---

## 安装与构建

### 方式一：`go install`

```bash
go install github.com/yezihack/lanbeam@latest
```

### 方式二：跨平台脚本（推荐源码开发）

- **Windows**：直接双击 `build.bat` 弹出菜单（回车一键编译 `output\lanbeam.exe`），也支持命令行：
  ```bat
  build.bat build          :: 编译当前平台二进制 (output\lanbeam.exe)
  build.bat all            :: 交叉编译 Win / Mac / Linux (amd64 + arm64 共 6 个二进制)
  build.bat dev            :: 启动本地开发服务 (go run .)
  build.bat test           :: 运行全部测试
  build.bat fmt            :: 格式化代码
  build.bat clean          :: 清理 output\
  ```
- **macOS / Linux**：
  ```bash
  chmod +x build.sh
  ./build.sh build         # 编译当前平台二进制 (output/lanbeam)
  ./build.sh all           # 交叉编译全平台 6 个二进制
  ./build.sh dev           # 本地开发运行
  ./build.sh test          # 运行测试（含 -race）
  ```

---

## 快速使用

```bash
# 默认共享当前目录，端口 7000（被占用自动顺延），终端打印局域网地址与二维码
lanbeam

# 共享指定目录并指定端口（参数放在目录前后均可）
lanbeam ./files -p 7000

# 开启访问口令、允许删除宿主机文件、并持久化消息历史
lanbeam ./files --pin 1234 --allow-delete --persist

# 纯只读分享并自动打开本机浏览器
lanbeam ./docs --readonly --open

# Windows 防火墙拦截时自动弹出管理员授权框一键放行
lanbeam --allow-firewall
```

### 命令行参数

| 参数 | 短参数 | 默认值 | 说明 |
|---|---|---|---|
| `--port` | `-p` | `7000` | 监听端口（被占用自动顺延，最多尝试 100 个；`0` 为随机端口） |
| `--host` | — | `0.0.0.0` | 绑定监听地址 |
| `--inbox` | — | `received` | 实时流上传文件的保存子目录（按需创建；设为 `.` 表示存根目录） |
| `--pin` | — | `""` | 可选访问口令（留空则免密直连） |
| `--readonly` | — | `false` | 只读模式（禁止发消息、上传、新建目录与删除） |
| `--allow-delete` | — | `false` | 显式允许 Web 端物理删除宿主机共享目录内文件 |
| `--persist` | — | `false` | 将实时消息流历史持久化到 `.lanbeam/history.json` 并在重启时恢复 |
| `--title` | — | `百里工具箱-共享` | 自定义网页标题 |
| `--open` | — | `false` | 启动后自动打开本机默认浏览器 |
| `--no-qr` | — | `false` | 不在终端打印二维码 |
| `--allow-firewall` | — | `false` | Windows 检测到防火墙拦截时自动弹出 UAC 授权框一键放行 |
| `--debug` | `-d` | `false` | 打印 HTTP 访问日志 |
| `--version` | `-v` | — | 打印版本号并退出 |

### `curl` 快捷直传

```bash
# 发送文字消息
curl -d "hello from curl" http://127.0.0.1:7000/api/messages

# 上传文件（multipart 流式直传）
curl -F "file=@app.exe" http://127.0.0.1:7000/api/upload

# 上传大文件（raw 二进制流）
curl -T big.iso "http://127.0.0.1:7000/api/upload/raw?name=big.iso"

# 开启 --pin 时附带请求头
curl -H "X-LanBeam-Pin: 1234" -F "file=@app.exe" http://127.0.0.1:7000/api/upload
```

---

## 许可证

[MIT](LICENSE)
