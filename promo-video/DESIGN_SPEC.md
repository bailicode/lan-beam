# LanBeam 产品宣传片 — 设计规范与分镜放行书（DESIGN_SPEC）

- **创作模式**：自主自由创作（用户明确指令：「使用 /video-shotcraft 制作一个宣传片、配方你决定」，Agent 自主完成阶段 0–3 判断并连续推进到终检与交付）。
- **目标产品**：**LanBeam · 局域网快传**（`github.com/bailicode/lan-beam`）
- **成片规格**：`1920×1080`（16:9 横屏）、`30 fps`、总长 `1272 帧`（`42.40s`，严格对齐 `house-vibez.mp3` 86 拍整数网格 + 48kHz AAC 编码缓冲补偿 `0.04267s`），双版本同源交付（`out/promo.mp4` 带 BGM + SFX；`out/promo-nobgm.mp4` 无 BGM 仅保留 SFX）。

---

## 阶段 0：产品理解与执行约束

### 0.1 产品简报（Product Brief）
- **产品定位**：极轻桌面端（单二进制约 `6.2–7.2 MiB`、`CGO_ENABLED=0`、零前端打包链）、纯局域网离线可用的消息与文件/目录双向收发工作台。
- **目标受众**：
  1. **桌面宿主机用户 / 开发者**：在 Windows（WebView2 极轻窗口与托盘）、macOS、Linux 上运行 LanBeam，向同局域网设备高频互传代码、文字、密文、截图、构建包与嵌套目录。
  2. **局域网远端接入端**：同一 Wi-Fi / 有线局域网内的手机、平板或另一台电脑，扫码或打开局域网地址免装客户端直接使用。
- **核心卖点与必须展示功能清单（F1 硬约束，共 6 项）**：
  1. **三栏宿主机工作台与常驻高清二维码**（双击启动、本机控制栏、常驻扫码直连与推荐物理网卡地址）。
  2. **实时双向收发流与密文防窥**（多设备文字/代码同步、`Ctrl+V` 贴截图直发、`••••` 密文遮罩防窥且复制保留原文）。
  3. **共享目录高速浏览、批量收发与流式 `.zip` 打包**（多类型目录与大文件汇聚、256 KB 缓冲流式传输与 HTTP `Range` 续传）。
  4. **目录即时搜索筛选、本机访问动态角标与内置安全预览 / WebRTC DTLS 点对点直连**（输入关键词即时收敛、宿主机独享「预览/下载」动态角标、512 KB 代码/图片安全内联预览及 WebRTC DTLS 端到端加密直连）。
  5. **浅色/深色双主题切换与宿主机/远端权限严格隔离**（宿主机 `127.0.0.1 + 32B hostToken` 独享目录切换、独立暂停目录/全局暂停与设置；手机/远端深色双标签界面自动隐藏宿主机控制区，支持 PIN 口令与局域网 HTTPS）。
  6. **命令行 `--cli`、`curl` 快捷直传与三端零 CGO 极轻架构**（一行命令开共享、`curl -T` 无超时直传、6.2 MiB 零云端单二进制与三语 `zh-CN / ja / en` 支持）。

### 0.2 需求到执行决策表（Decision Table）

| 维度 | 项目证据 | 执行决策与具体落地 |
|---|---|---|
| **页面复刻方式** | `internal/share/web/` 完整内嵌真实 Web 工作台，Go `share.Manager` 原生支持宿主机三栏与远端双栏/手机双标签 | 凡表现产品既有界面的镜头（S2/S4/S5/S6/S8/S10 截图元素）**100% 启动本地真实 Go 服务并用无头浏览器采集 2x 全页纹理 + 4x 主角切片 + `live-layout.json` 真实坐标**；仅抽象品牌片头（S1）、呼吸字卡（S3/S7）与 3D 命令行空间（S9）采用原生设计系统 tokens 排版。 |
| **数据安全口径** | 本机存在开发者真实路径、用户名与本地网卡 IP，直接截图会造成隐私泄露（D1/D2/D5） | **全量合成演示数据冻结采集**：在独立临时沙箱目录注入虚构研发发布包素材，采集时将 UI 展示路径固定脱敏为 `D:\StudioShare\ReleaseKit`，局域网地址统一为 RFC1918 示例 `http://192.168.1.18:7010`，设备名使用 `Windows 工作站` / `iPhone 16 · Safari` / `MacBook Pro`，零真实个人信息、零密钥泄露。 |
| **视觉蒙皮来源** | `internal/share/web/style.css`、`font.css`（自托管 `Public Sans`）与 `logo.svg` | 严格提取线上真实生效的 CSS 变量与 `logo.svg` 材质：浅色工作台 `#EFF1F4 / #FBFCFD + #0D6268` 深青强调色；深色远端与暗场舞台 `#0C0E13 / #111317 / #181B21 + #45C4BC` 青色光束；**严禁**漂移到 Ink Press 暖黄纸墨、赛博紫粉霓虹或产品明令禁止的 `backdrop-filter` 毛玻璃。 |
| **可读性与移动端** | 审美准则 Q11（1080p 短边叙事字幕 ≥56px，辅助必读字 ≥32px） | 全片解说字幕条采用 `58px` 高对比度胶囊字幕（≥56px）；字卡副标、统计数字、终端输出与片尾 GitHub 地址均 ≥`32–38px`；所有 3D 推进均走 CSS `zoom` 布局级栅格化 + 4x 切片防糊（Q2）。 |
| **音乐与音效** | 未预指定外部音乐；仓库 `assets/audio/bgm/house-vibez.mp3` 具完整 Mixkit 免费商用授权记录 | 前置用 `librosa` 实测 `house-vibez.mp3`（`121.988 BPM`，`T = 0.491852s`，`t0 = 0.06304s`，1x 网格命中率 `100%`、平均误差 `3.31ms`、全曲漂移 `0.28ms`），全片切点锚定整数拍 `beatF(n)`；全画面冲击严格控制在 2 处（≤3，R4）；SFX 全部从 Freesound 实时搜索下载 CC0 真实物理拟音，实测并补偿音源峰值滞后与 AAC 输出音轨偏移（S5/A9/A10）。 |

---

## 阶段 1：视觉方向与 Styleframe

### 1.1 三个候选方向与取舍
1. **方向 A —「Precision LAN Studio · 双模光束工作台」（选定）**
   - **依据**：直接生长自 LanBeam 真实的浅色宿主机工作台（`#EFF1F4` 底、`#FBFCFD` 面板、`#0D6268` 深青主色）与深色远端/图标黑曜石质感（`logo.svg` `#1E222B → #0C0E13` 渐变、`#111317` 深色底、`#45C4BC` 青色光束）。既保留亮场工具的干净克制与高对比可读性，又能在聚光特写（S2）、牌堆石墨桌面（S5）、昼夜斜扫换肤（S8）与 3D 终端（S9）中形成强烈的明暗节奏对比。
2. **方向 B —「Pure Daylight Paper Sheet」（弃用）**：全程浅灰白底缺乏暗场聚光与 3D 物件特写的环境反差（违反 Q7），且无法自然过渡到远端手机深色视图。
3. **方向 C —「Dark CLI Telemetry」（弃用）**：纯黑客终端风会削弱 LanBeam「双击即起三栏桌面 GUI、普通用户扫码即用」的易用性卖点。

### 1.2 提取自产品源码的视觉与动效性格 Tokens
- **字体栈**：
  - 主无衬线：`Public Sans`（从 `internal/share/web/latin.woff2` 复制进工程并在 `delayRender('fonts')` 中同步注册 `FontFace` + `unicodeRange`），中文回退 `"PingFang SC", "Microsoft YaHei", system-ui, sans-serif`。
  - 等宽遥测：`ui-monospace, "SFMono-Regular", Menlo, Consolas, monospace`（全开 `font-variant-numeric: tabular-nums`）。
- **色彩 Tokens**：
  - 亮场工作台：背景 `#EFF1F4`、主面板 `#FBFCFD`、次面板 `#F3F5F8`、分割线 `#DCE1E7 / #C4CBD5`、主墨色 `#15181F`、次级字 `#4F5562`、主强调色 `#0D6268`（深青）。
  - 暗场与远端深色：舞台渐变 `#171B23 → #0F1218 → #090B0F`、深色应用底 `#111317`、深色面板 `#181B21`、深色线 `#282C36`、反白字 `#F1EFEA`、次级字 `#9FA4AF`、光束强调色 `#45C4BC` / `#62D4CD`、在线状态绿 `#146642`（亮）/ `#3DD68C`（暗）、暂停琥珀 `#92400E`（亮）/ `#F2B441`（暗）。
- **禁用清单（V3/V4）**：禁 Ink Press 暖米黄 `#f2eee6` 与衬线斜体琥珀皮；禁紫粉赛博霓虹；禁 `backdrop-filter` 毛玻璃；禁群发扫光（Q4）；禁手持相机抖动（Q3）。
- **品牌 → 动效性格 Tokens**（两轴定位：能量轴「中高·利落工程响应」，调性轴「专业信赖 × 亲和工具」）：
  - 三个品牌动效词：**干脆（Crisp）· 零延迟（Zero-Latency）· 边界分明（Isolated）**。
  - 常规入场时长：`18–22f`，主缓动 `bezier(0.16, 1, 0.3, 1)`（snappy ease-out）。
  - 实体落地过冲：严格用于有物理落座隐喻的元素（卡片弹起/归位、发牌 settle、合影飞入），统一 `y1 > 1`（`bezier(0.34, 1.4, 0.44, 1)` / `bezier(0.3, 0, 0.25, 1.15)`），squash = `0`。
  - 静止呼吸硬预算：片头与片尾品牌字标落定真静止 `≥ 30f (1.0s)`；批量入场收尾真静止 `≥ 18f (0.6s)`。
- **Styleframe 验证产物**：`promo-video/styleframes/index.html` 及 1920×1080 实测截图 `sf1.png`、`sf2.png`、`sf3.png`。

---

## 阶段 2：功能到镜头映射表

每项核心功能绑定唯一主角运动语法（P4：全片零重复主角手法），全部经 `gallery/api/library.json` 校验并完成配方卡 + 准确 demo TSX 三读：

| 功能模块 | 选用配方卡 | Gallery `style-key` | 准确参考 Demo TSX | 参考样片路径 | 备选卡与取舍依据 |
|---|---|---|---|---|---|
| 品牌立名与架构标签 | `brand-ink-open` | `brand-ink-open` | `demos/typography/brand-ink-open/BrandInkOpen.tsx` | `gallery/media/brand-ink-open.mp4` | 备选 `letterspace-materialize`；选 `brand-ink-open` 因准星描画+逐字压印+mono 打字机副标与满 1s hold 最契合「对准即传」的光束品牌感。 |
| 功能① 三栏工作台与常驻高清二维码 | `spotlight-hero-card` | `spotlight-hero-card` | `demos/opening/spotlight-hero-card/SpotlightHeroCard.tsx` | `gallery/media/spotlight-hero-card.mp4` | 备选 `crane-rise-reveal`；单主角聚光锁定右侧常驻二维码面板、斜侧 2.6x 高清推近+两圈轮廓光束+3D 注记，3.6s 完整动作弧最能立住「扫码即连」第一记忆点（Q5）。 |
| 章节呼吸与零云端指标引导（2 处） | `paper-title-card` | `paper-title-card` | `demos/typography/paper-title-card/PaperTitleCard.tsx` | `gallery/media/paper-title-card.mp4` | 备选 `blur-slide`；按目标产品换皮为 LanBeam 亮/暗纯净板面 + Public Sans 粗体 + 单个青色重点词 + `DigitRoll` 指标滚动，承担高能段之间的呼吸路标（C2）。 |
| 功能② 实时双向收发流与密文防窥 | `row-embed` | `row-embed` | `demos/ui-entrance/row-embed/RowEmbed.tsx` | `gallery/media/row-embed.mp4` | 备选 `list-stack-press`；4 条跨设备消息（代码、截图、`••••` 密文、归档回执）从空中 `rotateX` 收平嵌入真实流式槽位、底边亮 2px 青色接缝，精准表达「多端消息实时落盘入流」（Q9）。 |
| 功能③ 共享目录多类型文件高速汇聚 | `deck-deal-flyin` | `deck-deal-flyin` | `demos/ui-entrance/deck-deal-flyin/DeckDealFlyin.tsx` | `gallery/media/deck-deal-flyin.mp4` | 备选 `wall-reveal-moves`；暗色拉丝石墨桌面牌堆 orbit 环绕（Q7 四件套）+ 48px 蓄力预备拍 + 硬加速发牌入格 + 满板俯瞰静止，把多文件/目录快传的速度感拉满（R2）。 |
| 功能④ 目录即时筛选、访问动态与在线预览 / P2P | `type-and-filter` + `shot-transitions` | `type-and-filter` + `flash-cut` | `demos/interaction/type-and-filter/TypeAndFilter.tsx` + `assets/lib/FlashCut.tsx` | `gallery/media/type-and-filter.mp4` | 备选 `cursor-flyover`；`zoom 2.0` 真人节奏 `3f/字符` 输入搜索词、非目标项错峰退场、带「预览/下载」动态角标的目标文件滑入首槽、双圈青色涟漪点击穿透 `flash-cut` 揭开代码预览与 WebRTC DTLS P2P 直连（R3）。 |
| 功能⑤ 浅/深双主题切换与宿主机/远端隔离 | `theme-switch-moves` | `theme-sweep-toggle` | `demos/interaction/theme-switch-moves/ThemeSweepToggle.tsx` | `gallery/media/theme-sweep-toggle.mp4` | 备选 `palette-theme-ripple`（LanBeam 无 ⌘K 命令面板，顶栏有真实 `#theme-btn` 日夜图标，故 `theme-sweep-toggle` 100% 贴合真实交互！）；深色扫过真实同布局双截图后联动呈现右侧手机深色双标签远端视图（自动隐藏宿主机控制栏）。 |
| 功能⑥ `--cli` 命令行、`curl` 直传与单二进制 | `terminal-3d` | `terminal-3d` | `demos/camera/terminal-3d/Terminal3D.tsx` | `gallery/media/terminal-3d.mp4` | 备选 `document-typewriter-reveal`；LanBeam 原生支持 `--cli` 与 `curl -T` 无超时直传，三站 1:1 高清 3D 终端空间飞行 + 正弦拉远全景 + 第三站唯一 `● LAN READY` 泛光（Q4）极具开发者号召力。 |
| 品牌峰值收尾与功能全家福 | `outro-group-photo-launch` | `outro-group-photo-launch` | `demos/outro/outro-group-photo-launch/OutroGroupPhotoLaunch.tsx` | `gallery/media/outro-group-photo-launch.mp4` | 备选 `logo-shrink-wordmark-lockup`；9 块覆盖全部 6 大已展示功能的真实高清切片八方过冲飞入围住 `LanBeam` 标志与 `github.com/bailicode/lan-beam`，crane 落机位+舞台光+确定性微尘+≥1s 定格（Q8/R1）。 |

---

## 阶段 3：音乐结构、完整分镜表与帧级时间轴

### 3.1 音乐节拍网格与能量结构（`house-vibez.mp3`）
- **实测常量**：`BPM = 121.988`，`SOURCE_BEAT0 = 0.06304s`，`BEAT_INT = 0.491852s`（约 `14.7556f / 拍`）。
- **网格验收**：`1x` 网格 `match_ratio = 100%`，`mean_abs_ms = 3.31ms (<10ms)`，`drift = 0.28ms (<5ms)`，第 0 拍精准命中首拍瞬态（误差 `3.06ms`）。
- **音乐段落映射**：
  - `b0–b16 (0.06s–7.93s)`：前奏铺垫段 → `S1` 品牌低开 + `S2` 聚光单主角立传（`b16` 鼓点落位恰好对应主角卡触地归位！）。
  - `b16–b32 (7.93s–15.80s)`：主律动建立 → `S2` hold 收束 + `S3` 字卡① + `S4` 实时收发流四连嵌入。
  - `b32–b48 (15.80s–23.67s)`：RMS 跃升至 `0.251` 高能段 → `S5` 牌堆环绕与硬加速发牌 + `S6` 搜索筛选与点击穿透预览。
  - `b48–b76 (23.67s–37.44s)`：中后段推进与 `b64` 二次能量抬升（RMS `0.280`）→ `S7` 字卡② + `S8` 15° 斜扫深色换肤与手机隔离同屏 + `S9` 3D 终端三站空间飞行。
  - `b76–b86 (37.44s–42.36s)`：全曲峰值收束 → `S10` 八方全家福合影飞入 + `b79` 字标重音压印 + 1.5s 静止定格。
- **全画面级冲击配额（R4 ≤ 3 处，间隔 ≥ 16 拍）**：
  1. `b43 (f636)`：`S6` 点击目标文件触发 `flash-cut`（10f 柔光闪切穿透进在线代码预览与 P2P 面板）。
  2. `b76 (f1124)`：`S10` 发布会开场舞台光带横扫入场（距上一处 `33 拍 ≥ 16 拍`）。

### 3.2 完整分镜表（设计放行基准）

| # | 时间 / 拍号 | 镜头与帧区间 | 关键动效、页面状态、字幕与声音 |
|---|---|---|---|
| **S1** | `0.0s–3.0s` (`b0–b6`) | **品牌开场** `f0–f90` (`90f`) | **卡**：`brand-ink-open`。黑曜石暗场 `#0C0E13` 上 `#45C4BC` 青色十字准星描画淡出，`LanBeam` 官方图标与字标逐字压印（scale 1.6→1 + blur 6→0），等宽副标 `6.2 MiB · ZERO CGO · 100% OFFLINE LAN` 打字浮现；**f46–f82 完整真静止 36f (1.2s ≥ 1s)**，f83–90 上浮交棒。**SFX**：准星起笔轻划 + 字标柔沉落定 + 交棒 whoosh。 |
| **S2** | `3.0s–8.9s` (`b6–b18`) | **单主角聚光立传：三栏工作台与扫码直连** `f90–f268` (`178f`) | **卡**：`spotlight-hero-card`。真实宿主机三栏浅色工作台 2x 全页截图关灯至 10%，聚光灯游走三站锁定右侧「手机扫码直连」面板（f124），相机 18f 斜侧推进 `zoom 1.98 / rotY -22°`（CSS `zoom` + 4x 面板切片无缝叠入），二维码面板弹起悬浮、两圈 `#45C4BC` 轮廓光束沿圆角扫描，左侧同一 3D 空间浮现大字注记「免装客户端 / **同 Wi-Fi 扫码即连**」（C3），`b16 (f236)` 触地归位并亮一圈落地光，**f236–f268 真静止 32f (1.07s ≥ 1.0s)**。**字幕（58px）**：「双击即起高清二维码 · 手机浏览器免装秒连」。**SFX**：推闸开灯开关声、悬浮 whoosh、光束微闪 shimmer、归位轻扣。 |
| **S3** | `8.9s–10.9s` (`b18–b22`) | **呼吸字卡①：双向收发主张** `f268–f327` (`59f`) | **卡**：`paper-title-card`（亮场板面 `#EFF1F4`）。逐词压印：「文字、截图、密文与整目录 / 局域网 **原速** 双向直达」（重点词 `#0D6268`），青色下划线 `scaleX 0→1`，副行 `DigitRoll` 滚定 `0` + `字节上云 · 256 KB 流式缓冲 · 支持断点续传与打包 ZIP`。**SFX**：干脆纸卡轻掠 swoosh。 |
| **S4** | `10.9s–14.4s` (`b22–b29`) | **实时双向收发流与密文保护** `f327–f431` (`104f`) | **卡**：`row-embed`。真实三栏工作台聚焦左栏「实时收发流」（`zoom 1.36→1.44` 平稳下摇），空槽位盖 `#FBFCFD` 真实底色补丁与虚线框；4 条真实消息切片（① Windows 工作站发布通知、② iPhone 16 `Ctrl+V` 局域网拓扑截图卡、③ MacBook Pro `••••` 密文防窥消息、④ Linux 构建节点归档回执）按递减间隔从上空 `rotateX(16°→0)` 加速砸入真实坐标槽位，触地瞬间底边展开 2px `#0D6268` 光缝（裁在圆角内），**f391–f431 静止呼吸 40f (1.33s ≥ 0.5s)**。**字幕（58px）**：「文字代码与 Ctrl+V 截图秒发 · 支持一键密文防窥」。**SFX**：切入轻 whoosh + 密文锁扣清脆机械轻点（不逐行机枪配音）。 |
| **S5** | `14.4s–19.3s` (`b29–b39`) | **共享目录牌堆环绕与硬加速发牌** `f431–f578` (`147f`) | **卡**：`deck-deal-flyin`。暗色拉丝石墨桌面上，18 张真实共享文件/文件夹行卡叠成物理实体牌堆，侧面倾斜机位 `rotX 46° / rotY -28°→22°` orbit 环绕（Q7 四件套）；f455–f465 牌堆下压 `48px` + 顶卡回拉 `30px` 蓄力预备拍；f465 起按硬加速曲线甩入右侧共享目录真实网格槽位，柔边光圈同步照亮工作台展板，左下角实时跳字计数 `18 ITEMS · 256 KB STREAM & ZIP`，**f527–f578 满板俯瞰静止 51f (1.70s ≥ 0.5s)**。**字幕（58px）**：「大文件与多层目录流式收发 · 支持断点续传与打包 ZIP」。**SFX**：环绕低频铺垫 + 蓄力发牌加速双样本交替轻擦（阶梯递减收成 swoosh）。 |
| **S6** | `19.3s–23.7s` (`b39–b48`) | **目录即时筛选、访问动态与在线预览 / P2P** `f578–f711` (`133f`) | **卡**：`type-and-filter` + `flash-cut`。真实共享目录页：相机贴近 `#file-search`（`zoom 2.0`），`3f/字符` 匀速键入 `api-con`（21f），停顿 10f 后拉回全景，非匹配项错峰下沉淡出，原生带宿主机独享 SVG「预览 2 · 下载 1」访问角标与「访问动态 3」提醒的 `api-contract-v2.md` 浮起滑入首槽；指针弧线滑至目标行触发双圈 `#0D6268` 点击涟漪，在 `b43 (f636)` 跨骑 10f `flash-cut` 切入真实**代码安全内联预览 + WebRTC DTLS 点对点加密直连弹窗**画面并保持 **60f (2.0s)** 清晰阅读。**字幕（58px）**：「即时筛选与访问动态感知 · 内置安全预览与 WebRTC 直连」。**SFX**：真实键盘敲击（Sequence 精确裁至打字时长 21f）+ 真实相机快门点击音 + 柔闪转场音。 |
| **S7** | `23.7s–25.7s` (`b48–b52`) | **呼吸字卡②：双模权限隔离引导** `f711–f770` (`59f`) | **卡**：`paper-title-card`（暗场黑曜石版 `#111317`）。逐词压印：「宿主机独享 **控制权** / 远端浏览器零越权」（重点词 `#45C4BC`），青色下划线收束，副行 `DigitRoll` 滚定 `32` + `字节随机令牌 · PIN 口令 · TLS 1.3 · 独立暂停目录`。**SFX**：干脆轻掠 swoosh。 |
| **S8** | `25.7s–30.6s` (`b52–b62`) | **15° 斜扫深色换肤与手机远端隔离同屏** `f770–f918` (`148f`) | **卡**：`theme-switch-moves`（`theme-sweep-toggle`）。开场 `zoom 1.9` 特写真实工作台顶栏右侧 `#theme-btn` 日夜图标与「独立暂停目录 / 暂停全部」宿主机控制区，指针按下切换图标，`15°` 青白晨昏光束线从开关侧自右向左斜扫整屏（62f），把逐像素同布局的**真实 2x 浅色宿主机工作台**就地换肤为**真实 2x 深色工作台**，相机同步拉开；f842 起右侧弹簧浮入真实**手机深色双标签远端界面**（`hostMode=false` 原生自动隐藏宿主机控制栏，正常深色工作态），两侧对照定格 **54f (1.8s)**。**字幕（58px）**：「浅色深色一键切换 · 手机远端自动隐藏本机控制区」。**SFX**：机械轻拨开关声 + 58f 宽幅斜扫 whoosh。 |
| **S9** | `30.6s–37.5s` (`b62–b76`) | **3D 终端空间巡礼：`--cli`、`curl` 直传与单二进制** `f918–f1124` (`206f`) | **卡**：`terminal-3d`。三座 `1280×620` 1:1 栅格化高清终端散布于黑曜石透视网格空间，逆相机两段 24f 飞行带 `sin` 拉远全景鼓包（三窗同框）与横向速度模糊：① `01 · cli-share` 敲入 `lanbeam --cli ./ReleaseKit -p 7010` 吐出局域网监听、回环令牌隔离、`SafeResolve + CSP sandbox` 与二维码就绪（起飞前清晰定格 17f）；② `02 · curl-stream` 敲入 `curl -T release.zip 192.168.1.18:7010/api/upload/raw` 跑满 22 格流式进度与原子落盘（起飞前全绿清晰定格 18f ≥ 14f）；③ `03 · zero-cgo` 敲入 `lanbeam --version` 吐出 `Windows · macOS · Linux | 简体中文 · 日本語 · English` 与全片唯一单点泛光徽章 `● LAN READY  6.2 MiB · ZERO CLOUD`（Q4），尾部 **31f (>1s)** 稳态缓推。**字幕（58px）**：「支持 CLI 与 curl 快捷直传 · 6.2 MiB 零依赖跨三端」。**SFX**：两段空间飞行 whoosh + 终端短促键盘声（各段精确裁剪 16f/17f/10f）+ `READY` 清澈微光声。 |
| **S10** | `37.5s–42.4s` (`b76–b86`) | **发布会全家福收场** `f1124–f1272` (`148f`) | **卡**：`outro-group-photo-launch`。开场舞台柔光横扫，模糊景深背景页之上，全片全部 6 大已展示功能的 **9 块真实代表切片**（① 宿主机控制条 `host-bar.png`、② 4x 手机扫码直连卡 `qr-panel-4x.png`、③ 带原生访问动态角标的共享目录表 `pane-files-card.png`、④ WebRTC DTLS 点对点加密弹窗 `p2p-modal-card.png`、⑤ 实时流拓扑截图卡 `msg-row-2.png`、⑥ `••••` 密文防窥卡 `msg-row-3.png`、⑦ 手机深色远端双标签视图 `mobile-remote-dark.png`、⑧ 代码安全预览窗 `preview-modal-card.png`、⑨ CLI 与 `curl` 直传终端卡 `cli-terminal-card.png`）从八方带 `bezier(0.34,1.4,0.44,1)` 真过冲与速度拖影飞入合拢；f1162 全员退后排降对比，`b79 (f1168)` 中央压印 **LanBeam 图标 + 字标**，青色标尺线向两侧射出延长线，下方 `38px` 高对比度开源地址 `github.com/bailicode/lan-beam` 与副标 `极轻单文件 · 纯局域网离线双向快传 · MIT 开源`（Q11 ≥32px，与前文字卡零重复文案 P4），crane `rotateX 4°→0` 落定 + 20 颗确定性微尘上飘，**f1202–f1260 真静止满 58f (1.93s ≥ 1s)** 后 12f 收暗定版。**SFX**：结尾三拍句式 `riser → impact → sparkle`（从 Freesound 独立选材并按峰值对齐）。 |

### 3.3 帧级时间轴与静帧验收锚点（Implementation & QA Plan）

| Shot ID | `beatFrom → beatTo` | `from` | `duration` | 源文件 | 必检静帧（入场/峰值/落定） |
|---|---|---|---|---|---|
| `open` | `b0 → b6` | `0` | `90` | `src/lanbeam/scenes/SceneBrandOpen.tsx` | `f14`, `f36`, `f68` |
| `hero` | `b6 → b18` | `90` | `178` | `src/lanbeam/scenes/SceneSpotlightHero.tsx` | `f118`, `f172`, `f252` |
| `card1` | `b18 → b22` | `268` | `59` | `src/lanbeam/components/SlateTitleCard.tsx` | `f284`, `f310` |
| `stream` | `b22 → b29` | `327` | `104` | `src/lanbeam/scenes/SceneStreamEmbed.tsx` | `f345`, `f380`, `f418` |
| `deal` | `b29 → b39` | `431` | `147` | `src/lanbeam/scenes/SceneDeckDeal.tsx` | `f458`, `f496`, `f556` |
| `filter` | `b39 → b48` | `578` | `133` | `src/lanbeam/scenes/SceneFilterPreview.tsx` | `f594`, `f628`, `f686` |
| `card2` | `b48 → b52` | `711` | `59` | `src/lanbeam/components/SlateTitleCard.tsx` | `f728`, `f754` |
| `theme` | `b52 → b62` | `770` | `148` | `src/lanbeam/scenes/SceneThemeIsolation.tsx` | `f784`, `f812`, `f896` |
| `cli` | `b62 → b76` | `918` | `206` | `src/lanbeam/scenes/SceneTerminal3D.tsx` | `f948`, `f982`, `f1106` |
| `outro` | `b76 → b86` | `1124` | `148` | `src/lanbeam/scenes/SceneOutroLaunch.tsx` | `f1142`, `f1184`, `f1244` |
