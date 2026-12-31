# Changelog

本项目的所有重要变更均记录于此文件。

格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本（SemVer）](https://semver.org/lang/zh-CN/)。

## [Unreleased]

<!-- 每次变更在此追加面向用户的记录；发布前归档至对应版本。 -->

### 问题修复
- **macOS runner 抢不到资源导致发布卡死**：`release.yml` 的 `publish` 不再依赖 `build-macos`，gate 完成后 Windows + Linux 共 10 份产物立即发布 GitHub Release（Release 说明中缺失的 macOS 行自动显示为 `—`）；新增 `macos-watchdog`（`needs: [prepare, gate]`，`actions: write`）从 gate 完成起计时 10 分钟，期间 `build-macos` 仍处于排队则待其余 job 完成后取消本次 run 整条跳过 macOS；若 macOS 在 10 分钟内分配到 runner 并构建成功，新增的 `attach-macos` 会把 4 份 macOS 产物补挂到同一 Release 并刷新 `SHA256SUMS.txt` 与说明；`main_test.go` 护栏同步覆盖新策略。
- **Landing 顶部导航栏切换日语（`?lang=ja`）后相对英文右移与裁切**：日语导航文案更长，旧版 `1180px` 容器与固定间距无法同时容纳「品牌 + 导航 + 工具栏」，右侧工具组（检索、语言、主题、GitHub、X）被挤出容器并超出右边界（英文在 1024px 左右也会溢出）；收紧导航/工具栏间距与检索框宽度，并新增 `1199px` / `1119px` / `1023px` 三档响应式适配（窄桌面检索折叠为图标、≤1023px 收进汉堡菜单），中/英/日在各宽度下均两端对齐无溢出；`main_test.go` 新增 `TestLandingHeaderFitsAllLanguagesGuardrail` 宽度预算护栏防回归。
- **CI 因 macOS hosted runner 无法分配而整条失败**：GitHub Actions 的 `Gate check (macos-15-intel)` 报 `The job was not acquired by Runner of type hosted even after multiple attempts`（macOS runner 容量受限，排队 15 分钟后取消、`runner_id` 为 0），导致 Ubuntu / Windows / 交叉编译均通过时 CI 仍判失败；`ci.yml` 与 `release.yml` 的 `gate` 暂时移除 macOS 门禁，darwin 改由 Linux 侧 6 目标交叉 `go vet` 与 `scripts/build.sh all` 交叉编译 + `file` 架构断言覆盖，`release.yml` 的 `build-macos` 保留并支持 `macos_runner` 手动切换；`main_test.go` 新增 `TestCIWorkflowsAvoidBlockingMacOSGate` 护栏防回归。
- **Landing Cloudflare Pages 部署工作流健壮性（`.github/workflows/cloudflare-pages.yml`）**：项目名、分支、目录与凭证改由 `env` 统一注入并前置校验，部署前确认 `./landing/index.html` 存在；新增幂等创建 Pages 项目（仅查询返回 404 时创建，409 视为已就绪，401/403 等异常直接失败并输出 CF 响应体），避免 `wrangler pages deploy` 报 `8000007 Project not found` 或凭证缺失时难以定位；升级 `cloudflare/wrangler-action@v4` 并配置 `cloudflare-pages` 环境与官网 URL，与 `pages.yml` 互不干扰。
- **构建 / 发布与双 Pages 工作流统一升级**：`ci.yml` 与 `release.yml` 改用 `go-version-file: go.mod` 读取 Go 版本、升级 `actions/checkout@v7` / `setup-go@v7` / `setup-node@v6` / `upload-artifact@v7` / `download-artifact@v8`，增加 6 目标交叉 `go vet`、`GOFLAGS=-buildvcs=false` 确定性构建、交叉编译产物的 `file` 架构断言及发布前 `sha256sum -c SHA256SUMS.txt` 校验；`pages.yml` 升级 `configure-pages@v6` / `upload-pages-artifact@v4` / `deploy-pages@v5` 并校验入口文件；`scripts/check.sh` / `check.ps1` 与 `main_test.go` 的部署护栏同步更新，避免版本升级后门禁误报。
- **Linux / macOS 构建因 `undefined: desktop.EnsureConsoleForCLI` 失败**：`main.go` 在 CLI / 帮助 / 版本路径无条件调用 `desktop.EnsureConsoleForCLI()`，而该函数此前仅定义在 Windows 专用的 `console_windows.go`；在 `console_other.go` 补齐非 Windows 空实现并增加跨平台符号护栏测试，三端零 CGO 编译与 CI 门禁恢复通过。
- **Windows CI 8.3 短路径触发收件目录清理误判与测试竞态**：`SafeResolve` / `scanInboxFiles` 将 `filepath.EvalSymlinks` 展开后的长路径与未展开的短路径（如 `RUNNER~1` vs `runneradmin`）直接比较，导致「symlink escapes shared root」误报及打开目录路径断言不一致；统一在 `isWithinRoot` 规范化两端路径，并让测试等待启动期清理 goroutine 完成后再准备样本文件，消除收件清理快照竞态。

### 界面优化
- **Landing 首页介绍配图按语言切换**：首屏右侧展示图由单一 `hero-showcase.png` 改为按当前语言（中 / 英 / 日）加载对应的界面截图（`assets/hero-showcase.png` / `hero-showcase-en.png` / `hero-showcase-ja.png`），切换语言后自动同步更新，`landing.config.json` 与 `site.config.js` 的 `assets.heroByLang` 保持同步。

## v0.1.0 - 2026-12-30

首个正式版（SemVer `0.1.0`）。

### 新功能
- **二维码中心叠加 LanBeam L LOGO（`/baili-do T20`）**：纯 Go 自研二维码由 ECC Level L 升级为 Level H（30% 容错，Versions 1–10 重算容量与格式信息），`/api/qr` 输出的 SVG 在中心白色隔离底上内嵌项目现有 `logo.svg` 的 L 图标（约 20% 边长、零新增依赖），宿主机扫码侧栏与「扫码连接 / 局域网地址」弹窗同步生效；`--cli` 终端二维码保持纯码可扫。
- **服务设置弹窗简洁重排与随机口令（`/baili-ux` `/baili-fix`）**：界面语言改为三语平铺单选卡片（选中态高亮 + ✓，保留键盘方向键与焦点环）；访问口令默认随机 6 位（`crypto.getRandomValues`），支持「↻ 换一个」「免密直连」与「手动输入 / 用随机」切换，保持未设口令时免密直连的原有安全默认；长复选框改为带主标题与说明的开关行，端口 / 容量 / 天数 / 超时改为 78px 短输入与单位后缀，收件目录改为 148px 输入并去掉数字上下箭头；低频项（端口、收件目录、自动清理、托盘空闲、IP、消息持久化）收进「更多设置」折叠区，HTTPS 与清理子参数随开关显隐，底部「取消 / 保存并生效」固定常驻，触屏热区 ≥44px；中 / 英 / 日三语文案同步。
- **实时收发流与预览弹窗图片支持一键复制、下载改为图标（`/baili-fix`）**：实时收发流图片卡片底部与点击大图后的预览弹窗头部均在下载旁新增「复制图片」图标按钮，下载由文字链接统一改为 thesvg.org 线性图标按钮；复制将图片转为 PNG 写入系统剪贴板（可直接粘贴到微信 / Word 等应用），HTTP 局域网非安全上下文或剪贴板受限时自动回退为复制图片链接并提示；中 / 英 / 日三语文案同步。
- **Landing 官网 CI 增补 Cloudflare Pages 部署并统一 HTTPS 域名（`/baili-do T19`）**：保留原 GitHub Pages 流水线，同时新增 `.github/workflows/cloudflare-pages.yml`（`push main` 与手动触发，通过 `cloudflare/wrangler-action@v3` 部署零构建静态目录 `./landing`），自定义域名 `lanbeam.bailicode.com` 在 Cloudflare Pages 控制台绑定；官网入口统一升级为 `https://lanbeam.bailicode.com/`（三份 README、宿主机外链白名单、内嵌「关于」弹窗与 Landing 配置同步）。
- **实时收发流微信式左右气泡与管理员 IP 显示开关**：聊天式时间流改为「自己的消息靠右、他人消息靠左」的双边聊天气泡（含头像、发送者、时间、敏感脱敏、复制/删除与附件卡片），服务端按已校验的 SSE `clientId` 精确标记消息归属，避免同名设备误判；新增仅管理员可在「服务设置」开关的「在实时收发流中显示发送者 IP」（默认关闭，开关实时同步所有在线设备并持久化，命令行另支持 `--show-ip`），开启后每条消息气泡上方显示发送者 IP；中/英/日三语文案同步。
- **Landing 主页补齐本轮安全与能力亮点**：新增「网络环境自动识别与一键加固」「默认不共享个人目录」两张安全边界卡片，以及「收件目录自动清理」「敏感文本自动脱敏与密文开关」「空闲静默更新与 SHA-256 校验」「托盘低内存待机与空闲自动暂停」四张核心能力卡片；同步快速上手文案（桌面端默认不共享个人目录）与中/英/日三语字典，`landing.config.json` 与 `site.config.js` 保持生成同步。
- **网络环境自动识别与一键安全加固（`/baili-do T18`）**：纯本地只读采集 WLAN SSID/加密方式、Windows 公用/专用/域网络类别、DNS 后缀、物理/虚拟网卡与 VPN/代理痕迹（零外网请求、零新依赖），自动将当前网络分为「家庭 / 公司 / 酒店或公共 / 未知复杂」四档；在复杂或不安全网络且尚未加固时，仅向宿主机本机视图弹出防护建议窗，列出风险原因并提供「一键开启 HTTPS + 随机 6 位 PIN」「仅设 PIN」「仅开 HTTPS」「暂不，记住此网络」；PIN 支持随机 6 位、手填、重新随机与明文切换，复用现有服务口令鉴权与 HTTPS 热切换，按网络指纹记忆选择、换网再提示且可清除；中/英/日三语文案同步。
- **统一官网入口 `https://lanbeam.bailicode.com/`**：「关于」弹窗新增「官网 · 了解更多」卡片，纳入宿主机外链白名单并适配中/英/日三语；三份 README 与 Landing 页脚的官网地址同步统一。
- **README 多语言化（简体中文 / English / 日本語）**：根 `README.md` 保留为中文主版并新增语言切换栏，补齐 `README.en.md` 与 `README.ja.md` 两份完整译文，术语与内置界面中/英/日三语保持一致。
- **项目 Landing 主页与 GitHub Pages 部署（`/landing-page-builder`）**：新增 `landing/landing.config.json`、零构建静态站点 `landing/` 与 `.github/workflows/pages.yml`；首屏直接展示下载主按钮、Windows / macOS / Linux 与校验文件快捷入口及版本说明，并提供中/英/日三语、明暗主题斜扫、命令面板、滚动进度条与一键回顶。
- **收件目录自动清理策略（`/baili-do T17`，默认启用）**：仅对应用私有存储下的收件目录 `received` 生效（绝不触碰用户显式共享的目录），支持容量上限（默认 1 GB，可调 100 MB~50 GB）与保留天数（默认 7 天，可调 1~365 天）双策略，任一超限即按最旧文件优先清理；后台每 10 分钟巡检并在收件完成后即时检查，跳过进行中上传、`.lanbeam.part`/`.lanbeam.meta.json` 分片与 `.lanbeam/history.json`，只删磁盘文件、保留聊天文字与卡片；「服务设置」弹窗可开关、调阈值、查看当前占用并点击「立即清理」。

### 问题修复
<!-- 每次修复问题后，在此以列表形式追加：- **模块/现象**：修复说明 -->
- **构建残留临时 Go 文件导致 `main redeclared`（`scripts/build.bat` / `scripts/build.sh`）**：构建启动即自动清理项目根目录遗留的 `*_tmp.go` / `tmp_*.go` 临时文件（如 `qa_host_token_tmp.go`），避免调试脚本的 `main()` 与 `main.go` 重复定义导致 Windows GUI 二进制编译失败，并在清理时输出提示。
- **Windows GUI 版 `LanBeam.exe -h` / `help` 不显示帮助**：修复 `-H=windowsgui` 单文件在终端调用帮助时输出丢失的问题——启动时先按需挂载/分配控制台并保留重定向句柄（不改变双击启动无黑框行为）；新增 `help` 子命令与 `-h`/`--help` 显式参数说明，帮助中显示项目地址 `https://github.com/bailicode/lan-beam` 并列出全部 29 个参数的中/英/日三语用法、默认值与 `[dir]` 位置参数说明，并支持 `LanBeam help --lang en`。
- **随机访问码 / 长数字串未自动打码（`/baili-fix`）**：实时收发流敏感文本脱敏补齐「无厂商前缀」的高熵随机字母数字串与 12 位以上长数字码识别（长度 12–32、大小写字母与数字混合、香农熵 ≥3.5），自动以 `********` 整条或局部掩码，并继续支持临时「显示 / 隐藏」与复制完整原文；排除短码、十六进制摘要、毫秒时间戳、重复片段与 SSH 公钥等误判。
- **实时收发流消息右侧留白（`/baili-fix`）**：复制、密文显隐与删除按钮从气泡内容框移入发送者/时间头部行，悬停或键盘聚焦时由时间让位显示操作，气泡宽度始终只由消息内容决定；头部行固定 `min-height: 22px`，悬停前后气泡零位移；触屏常显操作且保留 44px 热区，消息卡片支持键盘聚焦以唤出操作按钮。
- **手机扫码后只能删除自己发的消息、他人消息仅可复制（`/baili-fix`）**：聊天卡片按消息归属渲染操作按钮，自己的消息显示「复制 + 删除」，他人消息仅显示「复制」不再出现删除按钮；后端 `DELETE /api/messages/{id}` 同步加所有权校验（已验证的 SSE `clientId` 或发送者 IP 匹配才可删，否则返回 403，非本人绕过界面直调接口同样无权删除），本人删除后仍经 `message.deleted` SSE 实时同步到其它在线设备。
- **手机（UC 浏览器 / 黑白模式）发送按钮消失、消息气泡留白与刷新后自己消息跑到左侧（`/baili-fix`）**：全部派生颜色令牌改为字面的十六进制 / rgba 值（消除旧版移动浏览器不支持 `color-mix()` 导致气泡背景与边框失效、页面元素失去配色的问题）；聊天输入栏底栏改为不换行、工具栏横向滚动且发送按钮固定右侧并强化明暗与高对比度下的配色，避免手机输入法弹出或黑白模式切换时发送按钮被挤到下一行/看不见；修复 `isOwnMessage()` 以 `clientId` 不等即短路返回的逻辑，刷新后继续按发送者 IP、设备名识别本机消息，历史消息仍像微信一样显示在右侧；中/英/日界面文案无需改动。
- **自动清理关闭时「立即清理」按钮被禁用（`/baili-ux`）**：修复关闭自动清理策略后「立即清理」随阈值输入框一并置灰、无法按用户预期忽略设置直接清空的问题；现在仅禁用容量上限与保留天数输入，强制清空按钮始终可用，并在强制清空后展示已清空数量摘要。
- **扫码侧栏访问口令长期明文且无法直接复制（`/baili-fix` `/baili-ux`）**：点击「显示」后改为 10 秒自动重新隐藏（期间可点击「隐藏」立即收起，口令变更或收起扫码栏也会立即复位），并新增独立「复制」按钮可随时复制完整口令（无需先显示）；复制成功后按钮就地显示「已复制」微回执并沿用全局 Toast，口令栏改为单行布局避免新增按钮换行，中/英/日三语文案同步。
- **上传文件夹后在聊天中点击「浏览」无反应（`/baili-fix`）**：默认桌面模式不共享目录时，聊天文件夹卡片的「浏览」原先调用共享目录栏的 `loadFiles()` 直接返回且目录栏隐藏；即使开启目录共享，附件路径相对私有收件根目录也与共享根目录不一致。现新增仅对聊天附件路径授权、独立于目录共享/暂停的 `GET /api/stream/files`（严格限制在该附件子树内），点击「浏览」弹出「文件夹内容」窗口，支持进入子目录、预览/下载文件与打包下载，宿主机另提供「在文件夹中打开」按钮；中/英/日三语文案同步。
- **Windows 构建脚本加固（`scripts/build.bat`）**：启动即清空中断残留的 `resource_windows_*.syso` 并在所有退出路径统一清理；清除外部继承的 `GOOS`/`GOARCH`/`CGO_ENABLED`，避免 `build` 误产出非 Windows 二进制；新增 Go 1.22+ 版本校验、`dev` 无限参数转发、`-h`/`--help` 别名与 `VERSION` 引号剥离，并改用 `FAIL_CODE` 准确透传编译失败退出码。
- **发送图片/文件/文件夹时不显示最新消息（`/baili-do T16`）**：修复图片懒加载撑高消息卡片后底部被裁切、以及向上翻阅历史时自己发送附件不滚到新消息的问题；新增 `streamStickBottom` 贴底状态与图片/视频 `load`/`error` 后的布局纠偏，自己发送文字、图片、文件、文件夹均自动显示最新一条，同时保持阅读历史时远端新消息不抢占当前滚动位置。
- **出现滚动条后发送/收到新消息不显示最新一条（`/baili-fix`）**：修复消息卡片 `content-visibility: auto` 导致 `scrollHeight` 使用 76px 估算高度、滚动到底部定位失准且 `nearBottom` 判定失效的问题；消息卡片改为真实高度渲染并加 `flex-shrink: 0`，统一收口 `scrollMessagesToBottom()`（含下一帧纠偏），发送自己的消息强制滚动到最新、收到新消息在贴近底部时自动跟随。
- **右下角传输完成面板常驻不消失（`/baili-fix`）**：发送图片、文件、文件夹后右下角「传输完成」面板不再一直占用界面，改为所有任务结束（完成/失败/取消且无上传中或已暂停任务）后 1 秒自动隐藏并清空任务列表与文件引用释放内存；新上传开始时面板会重新弹出。
- **开启共享目录后聊天记录被清空（`/baili-fix`）**：修复未开启目录共享时已有的实时收发流聊天内容，在点击「选择共享目录」或任意宿主机配置变更后被全部清空的问题；热更新 `Server` 时继承原有内存消息仓库（并在持久化开关或私有存储目录变化时同步更新历史文件位置与持久化状态），仅用户主动「清空记录」才会清除聊天内容，聊天中的附件与引用关系同步保留。
- **禁止右键弹出菜单（`/baili-fix`）**：桌面 WebView2 外壳关闭默认右键上下文菜单（`PutAreDefaultContextMenusEnabled(false)`），内嵌工作台与宿主机暂停友好页同步拦截 `contextmenu` 事件，桌面端与局域网浏览器均不再显示右键菜单；键盘复制/粘贴等快捷键不受影响。
- **默认共享个人目录导致隐私暴露与界面拥挤（`/baili-fix`）**：桌面端启动改为默认不共享任何目录，界面只呈现「实时收发流」聊天框与「手机扫码直连」二维码区；聊天收件与历史记录改存应用私有 `data/` 目录，远端目录浏览/上传/下载默认 503。顶部宿主机控制栏显示「未共享目录 · 选择共享目录」，通过原生选文件夹显式开启后才出现共享目录栏，点「停止目录共享」即隐藏；旧配置中已保存的个人目录不会再自动对外共享，`--cli <目录>` 行为保持不变。
- **Landing 主页 LOGO 与顶部布局**：使用 `/landing-page-builder` 重新生成 `landing/`，品牌标识改用软件自带的 `internal/share/web/logo.svg`（并同步为 favicon），修复此前显示内置几何标的问题；顶部工具区恢复「检索 Ctrl+K → 多语言 → 明暗主题 → GitHub → X」五项目固定顺序，并补齐本地 LOGO 图片的渲染与尺寸约束。
- **Landing 主页「立即下载安装包」按钮不跳转**：修复首屏主 CTA 被模板渲染为 `data-copy` 复制按钮而非链接的问题，改为按 `hero.primaryHref` 在新标签页打开 GitHub Releases 下载页。
- **Landing 代码块复制后出现 `null` 字样**：修复 `triggerCopyButton()` 向 `replaceChildren()` 传入 `null` 被字符串化为文本节点的问题，改为仅在按钮带有标签时追加提示文案，复制成功与恢复态均只显示图标（带标签按钮仍显示「已复制」反馈）。

### 界面优化
- **宿主机控制栏去框分级（`/baili-ux`）**：将共享根目录与「更换/选择目录」「打开目录」合成为目录胶囊，两个暂停按钮合成分段控件，「访问动态 / 服务设置 / 浏览器打开」改为无边框工具簇并统一使用 thesvg.org 图标；移除 3 条竖分隔线，窄屏自动收为纯图标，暂停态自动切换恢复图标，所有按钮 `id`、文案绑定与事件逻辑保持不变。
- **「立即清理」改为限时撤销 / 延迟提交并忽略当前策略（`/baili-ux`）**：点击「立即清理」复用「清空记录」的 2 秒悬浮倒计时 Toast 与「取消」按钮（后台标签页自动暂停倒计时），提交后向 `POST /api/host/inbox-cleanup/run` 发送 `{"force":true}` 忽略自动清理开关、容量上限、保留天数与 mtime 宽限，清空私有收件目录内全部可清理文件；仍保护进行中上传、内部临时分片与符号链接，绝不触碰共享目录，中/英/日三语提示与宿主隔离护栏同步。
- **聊天气泡操作按钮图标化并内嵌同一内容框（`/baili-ux`）**：复制、敏感显隐与删除改为统一的 thesvg 线性图标按钮，直接内联在气泡内容框末行右侧，不再单独占一行；遵循渐进显露（悬停 / `:focus-within` 唤醒、触屏常显、粗指针 44px 热区），复制成功就地切换为对勾图标 1.4 秒微回执并补齐 `aria-label` / `title`。
- **收件目录清理设置布局规整与「打开收件目录」入口（`/baili-ux`）**：统一两列标签为单行并让输入框严格对齐，占用摘要与操作按钮同行右对齐（窄屏自动换行）；新增仅本机鉴权的「打开收件目录」按钮与 `/api/host/open-inbox` 接口，一键在资源管理器打开私有收件目录 `received`（目录不存在时自动创建），同步补齐中/英/日三语文案与布局防退化护栏。
- **桌面端上传目录消除浏览器原生确认弹窗**：桌面端点「文件夹」不再触发 Chromium 的「是否将 N 个文件上传到此站点？」原生弹窗，改为复用 Win32 原生选目录框，选定后弹出与「清空记录」同款的顶部居中 2 秒进度读条（可点击「取消」或按 `Esc` 中止），读条完成后由宿主机直接上传目录并保留层级结构；远端浏览器仍回退标准目录选择。
- **「清空记录」二次交互改为悬浮 Toast 进度读条与可取消倒计时**：移除确认弹窗，点击「清空记录」后在页面顶部居中弹出 Toast 消息卡片（不占用工作区布局、不推动消息列表），展示 2 秒进度读条与剩余秒数提示，读条完成自动清空消息卡片（仍保留磁盘文件）；读条期间可点击「取消」或按 `Esc` 即时中止，后台标签页自动暂停倒计时避免误清空，并同步中/英/日三语文案。
- **「关于」弹窗外链图标化**：GitHub / X 链接卡片改为左侧品牌图标徽标（复用 Landing 页同款 thesvg.org 官方 `social-github` / `social-x` 品牌 SVG，离线内嵌至 `ui-icons.js`）与右侧 `arrow-up-right` 外链箭头图标，移除原先的纯文本 `↗` 字符。
- **「关于」弹窗品牌主张统一**：将 `about.desc` 从功能描述改为品牌主张「像聊天一样传输，一切只在本地。」，同步 English（`Share like chatting. Keep everything local.`）/ 日本語（`チャットのように送受信、すべてローカル内で。`）及 `index.html` 默认文案，与 Landing 主页及 README 首屏保持一致。
- **软件界面图标统一采用 theSVG 图标库**：工作台全部静态与动态图标（含顶栏、宿主机控制栏、文件浏览器、消息/传输面板、空状态与弹窗关闭按钮）统一替换为 `@thesvg/ui` v5.1.0 `outline` 单色线性图标（来自 https://thesvg.org/ui，CC BY 4.0），沿用 Landing 页同库规范并离线内嵌至 `internal/share/web/ui-icons.js`（零 CDN、零网络请求），同步移除残留的 Unicode 箭头/警告符号图标并在「关于」弹窗补充图标署名；`scripts/check` 与内嵌 Web UI 门禁纳入图标库与占位符校验。
- **工作台 UI 全面重设计（`design-taste-frontend`）**：重构配色、字体、分栏与图标体系——亮色采用冷调石板纸面（`#eff1f4` / `#fbfcfd` / `#181c24` 主按钮 / `#0d6268` 强调色），暗色采用建筑石墨（`#111317` / `#181b21` / `#f1efea` 主按钮 / `#45c4bc` 强调色），内嵌离线 `Public Sans` 字体；改为单像素发丝线平铺分栏，全面替换为单色线性 SVG 图标，补齐 `:focus-visible`、无障碍标签、弹窗焦点恢复与 `prefers-reduced-motion` 支持，保持零外部字体 CDN、零 `backdrop-filter` 低内存渲染与全部响应式断点。
- **Celadon Mineral 主题令牌抽离与暂停页同步（`baili-taste`）**：将设计令牌独立抽离至 `internal/share/web/tokens.css` 并在 `index.html` 中先于 `style.css` 加载，统一亮色（`#EFF3F1` / `#F7FAF8` / `#1F5E63`）与暗色（`#0E1414` / `#171E1E` / `#74CBD2`）配色及暂停页视觉风格，同时在 `scripts/build.bat` 交互式桌面端构建完成后新增一键启动提示。
- **关于弹窗新增作者 X 账号入口**：在「关于」弹窗中增加 X（`https://x.com/bailicode`）开发动态关注入口，并纳入宿主机外链白名单与中/日/英三语适配。
- **顶栏右侧控件视觉统一与交互升级（`/baili-ux`）**：统一 `在线` / `设备` / `扫码` / 工具簇为 `30px` 基准高度与一致圆角，去除语言切换按钮孤立边框并按「状态 · 主操作 · 偏好工具」三段分隔；补齐浮层展开高亮、`Escape` 关闭、按压微回执、触屏 `pointer: coarse` 44px 热区外扩及主题切换 45° 对角斜扫动画（含首屏防闪烁与减弱动效降级）。
- **Landing 主页首屏文案层级**：主标题改用品牌主张「像聊天一样传输，一切只在本地。」，原「扫码即传，局域网离线双向收发」调整为独立副标题，移除原首屏说明段落并同步英/日三语文案。
- **Landing 页脚外链图标化**：右下角 GitHub / Site / X 文字链接改为页面同库 `@thesvg/ui` glass 图标（`social-github` / `globe` / `social-x`），保留 `aria-label` 与 `title` 并避开右下角回顶按钮。
- **Landing 首屏亮点列表化**：三条可核验亮点改为一行一个的竖排列表，并在每条前增加 5px 小圆点，提升阅读辨识度。
- **Landing 语言切换改为一键轮询**：右上角移除语言下拉弹窗，改为「语言图标 + 当前语种（ZH / EN / JA）」按钮，点击按 zh-CN → en → ja 循环切换；保留 URL 参数、本地存储与浏览器语言的自动识别与切换，移动端抽屉语言按钮继续可用。
- **Landing 品牌图标替换**：顶部与页脚的 GitHub / X 图标改用 thesvg.org 官方品牌 SVG（`/icon/github`、`/icon/x`），填充归一化为 `currentColor` 以适配明暗主题，其余图标仍为 `@thesvg/ui` glass 系列。

## v0.1.0-pre.2 - 2026-12-25

预发布预览版（SemVer 预发布版本号 `0.1.0-pre.2`）。

### 问题修复
- **Windows 桌面端开启/关闭 HTTPS 时软件退出（并增加优雅自动重启兜底）**：修复切换 HTTPS 模式重建 WebView2 时，未等待旧 `msedgewebview2.exe` 进程彻底退出就复用同一数据目录变更 SPKI 固定参数，触发 `ERROR_INVALID_STATE (0x8007139F)` 及 `go-webview2` 内部 `os.Exit(1)` 导致软件静默退出的问题；同时消除桌面端前端 `250ms` 抢先跳转竞态（切换协议原地无缝重载，约 0.3s 完成不断流、不丢消息），并补齐带 60 秒 3 次熔断保护的优雅自重启兜底机制（先释放 `7010` 端口与单实例互斥锁再拉起新进程）。
- **Windows 桌面端文件/图片/文件夹选择无响应**：修复通过安装器完成页或管理员权限启动桌面端时，因 Windows UIPI 与 WebView2 提权隔离导致点击「文件 / 图片 / 文件夹」上传按钮无响应的问题（NSIS 安装完成页改为经 Explorer 以标准用户权限启动，同时桌面端启动时自动检测高权限并安全降权重启，附 `--no-deelevate` 防循环开关）。

### 新功能
- **空闲静默软件更新检查与一键下载安装（默认开启，可随时关闭）**：启动后前 5 分钟静默不检查，仅在空闲时向 GitHub Releases 发起只读 HTTPS 查询（常规空闲 24 小时最多 1 次，极空闲/暂停态 4 小时复查且全天上限 3 次，离线或限流零打扰，不重置托盘空闲自动暂停计时）；智能跟随当前版本通道（正式版只推正式版，预发布版接收更新正式/预发布版）。发现新版本时仅在宿主机控制栏温和出现 **`⬆ 新版本 vX.Y.Z`** 胶囊按钮，点击可查看更新日志、强制校验官方 `SHA256SUMS.txt` 后一键下载安装（Windows 安装版自动释放端口并拉起向导；便携版安全解压原地替换并自动重启保留 `data/`；macOS/Linux 打开安装包/目录引导安装），支持「忽略此版本」并在「服务设置」开关及「关于」弹窗即时检测。
- **大文件上传分片断点续传（高速 HTTP 直连宿主机）**：上传 ≥8 MB 文件时自动启用 4–16 MB 动态分片并发写入单一 `.lanbeam.part` 文件（复用 256 KB 缓冲池，零写放大、重启后仍可续传、24h 自动清理过期碎片），配合头/中/尾采样指纹（<10ms，兼容 HTTP 局域网无 `SubtleCrypto` 环境）与传输面板「暂停 / 继续 / 取消」控制；原 `PUT /api/upload/raw` 与 `curl` 上传 100% 保持兼容。
- **任意设备间 WebRTC 点对点加密私聊与独立大文件断点直传（不经过服务端）**：在线设备列表点击任意设备即可发起端到端 DTLS 加密直连（宿主机仅通过 SSE 转发几 KB 轻量信令，零新增 Go 依赖、无外网 STUN/TURN）；私聊与大文件字节直达对端不经宿主机，内置敏感文本自动/手动脱敏、DataChannel 背压控窗、分片断点续传与防 OOM 三级落盘（桌面 `showSaveFilePicker` → OPFS 暂存 → 内存兜底），直连失败（如 Wi-Fi AP 隔离）自动提示并支持一键回退公屏。
- **可选局域网 HTTPS 加密模式（默认关闭，保持 HTTP 扫码零警告）**：新增 `--https` 参数与「服务设置」HTTPS 一键开关，使用纯 Go 标准库生成持久化本地 ECDSA 根 CA 与覆盖全部本机私网 IP 的 TLS 1.3 证书（有效期 ≤397 天，网卡变动自动重签 SAN），支持同端口 HTTP↔HTTPS 热切换（`http://` 自动 307 跳转）、`/api/tls/ca.crt` 根证书下载（不泄露私钥）与自定义证书导入；Windows WebView2 仅通过 SPKI 哈希固定信任本机自签证书。
- **托盘空闲自动暂停共享（默认开启、10 分钟可自定义）**：应用关窗进入托盘后，在设定的空闲时长（1~1440 分钟，默认 10 分钟）内无真实业务收发活动时自动暂停全部局域网共享并弹出托盘气泡通知；进行中的上传/下载/打包受保护不断连，重新开窗不误恢复，支持在 Web「服务设置」弹窗与 Windows 托盘右键菜单一键开关或调整时长（`--cli` 模式不启用）。
- **服务设置口令密码框与实时收发流敏感文本脱敏**：服务设置中的访问口令改为 `type="password"` 密码框（默认隐藏、每次开关自动复位隐藏，附行内「显示/隐藏」切换）；实时收发流支持自动识别常见 API Key / Token / JWT / PEM 私钥 / Bearer·Basic 鉴权 / 带密链接 / JSON 与中英文密码键值并局部打码为 `********`，同时提供发送栏单次「🔒 密文」手动开关，卡片支持临时「显示/隐藏」，点击「复制」始终复制完整原文。

### 安全加固
- **端口统一与四层纯局域网防外网护栏**：默认端口统一为 `7010`（旧配置 `7000` 自动迁移），默认监听模式固定为 `lan`（仅绑定本机 RFC1918 私网 IP 与 `127.0.0.1`，严禁 `0.0.0.0` / `::` / 公网 IP），HTTP 层拦截非局域网来源访问，Windows / Linux 防火墙放行规则限定私网段，并纳入 `scripts/check` 门禁守护。

## v0.1.0-pre.1 - 2026-12-22

首个公开预发布预览版（SemVer 预发布版本号 `0.1.0-pre.1`）。

### 新功能
- **Windows 极轻桌面端（零 CGO）**：基于系统 WebView2（不打包浏览器内核）与原生 Win32 系统托盘，支持无黑框单文件运行、关闭主窗口缩回托盘并销毁 WebView2 子进程树释放内存；未安装 WebView2 的环境自动降级唤起默认浏览器；支持单实例防多开、偏好与 DPI 自适应三栏窗口尺寸持久化记忆。
- **跨平台工作台与 CLI 兼容**：macOS / Linux 保持 `CGO_ENABLED=0` 零依赖构建，无参数启动自动打开系统浏览器工作台；全平台保留 `--cli` 命令行模式与 `curl` 快捷直传接口。
- **双模式工作台与安全隔离**：本机宿主机端提供顶部控制栏（点选共享目录、热切端口/PIN/权限、暂停/恢复、浏览器打开、Windows 防火墙 UAC 一键放行）与常驻高清二维码侧栏；局域网远端浏览器自动隐藏宿主机控制区，`/api/host/*` 严格限制 `127.0.0.1` 回环并校验启动期随机 Token。
- **独立共享目录暂停与友好暂停页**：支持仅暂停共享目录而不中断实时收发流（SSE、消息、流附件上传与下载）；全局暂停时实时广播并断开远端 SSE，扫码访问返回自包含友好提示页并支持恢复后自动重连。
- **不限形态双向收发**：支持文字/代码实时同步（`Enter` 发送 / `Shift+Enter` 换行，保护输入法组合态防误发）、`Ctrl+V` 贴截图秒发、任意大文件流式传输（无超时断开、中断清理半成品、HTTP `Range` 断点续传）与多层目录递归上传 / 流式 `.zip` 打包下载。
- **宿主机文件访问动态感知**：仅限本机可见的远端预览/下载/打包下载实时动态与文件累计次数（`Range` 分片 30s 滑动窗口去重、关联在线设备昵称与 IP、内存保留最近 200 条），支持一键清空与实时 Toast 提醒，远端彻底隔离不可见。
- **真·便携绿色模式（`Portable`）**：绿色压缩包内置 `LanBeam.portable` 标记（同时支持 `--portable` 参数），配置文件与 WebView2 缓存统一保存在程序同级 `data/` 目录（macOS 为 `LanBeam.app` 同级 `data/`），不在系统目录留痕。
- **三端安装/便携包与自动发布流水线**：提供 Windows（`Setup.exe` + `Portable.zip`）、macOS（`.dmg` + `Portable.zip`）、Linux（`.deb` + `.rpm` + `Portable.tar.gz`）共 14 种 `x64`/`ARM64` 产物及 `SHA256SUMS.txt`；GitHub Actions 支持 `v*` 标签（含 `v0.1.0-pre.1` 等标准 SemVer 预发布标签）自动过三平台门禁并发布 Release（含产品介绍、下载矩阵与折叠 SHA-256 校验表）。

### 性能优化
- Go 运行时默认调优 `GOGC=25` / `GOMEMLIMIT=32MiB`（尊重外部环境变量覆盖），配合 `sync.Pool` 256 KB 缓冲复用、按文件大小收紧预览缓冲、有界二维码缓存与流式 Windows 防火墙输出解析。
- WebView2 启用低内存启动参数并在失焦/最小化时切换 `LOW` 内存目标与裁剪子进程工作集，显著降低桌面驻留内存占用。
- 前端移除 `backdrop-filter` / `drop-shadow`，启用列表 `content-visibility: auto`、消息增量 DOM 更新、图片异步解码、传输进度 120ms 节流与预览关闭时媒体资源显式释放。

### 工程与构建
- 新增一键门禁脚本 `scripts/check.ps1` 与 `scripts/check.sh`（覆盖 `gofmt`、`go vet`、`node --check`、无超时边界断言与全量测试）。
- 构建脚本统一迁入 `scripts/`（`scripts/build.bat`、`scripts/build.sh`），新增纯 Go 零依赖发布助手 `cmd/release-helper`（支持 `icns`、`syso`、`portable`、`notes`、`winver`），Windows `.syso` 图标资源改为构建期动态生成并自动清理。
- 新增 `.gitattributes` 强制源码与脚本以 LF 换行符检出（`*.bat` 保留 CRLF），确保跨平台 CI 行为一致。
