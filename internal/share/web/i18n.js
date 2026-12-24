(function (root, factory) {
  const api = factory();
  if (typeof module !== 'undefined' && module.exports) {
    module.exports = api;
  }
  if (root) {
    root.LanBeamI18n = api;
  }
})(typeof globalThis !== 'undefined' ? globalThis : (typeof window !== 'undefined' ? window : this), () => {
  'use strict';

  const STORAGE_KEY = 'lanbeam_lang';
  const SUPPORTED = ['zh-CN', 'ja', 'en'];
  const DEFAULT_TITLES = new Set([
    '',
    'LanBeam · 局域网快传',
    'LanBeam · LAN 高速共有',
    'LanBeam · LAN Fast Share',
    '百里工具箱-共享',
  ]);

  const LANG_META = {
    'zh-CN': { code: 'zh-CN', short: '中', label: '简体中文' },
    ja: { code: 'ja', short: '日', label: '日本語' },
    en: { code: 'en', short: 'EN', label: 'English' },
  };

  const DICTS = {
    'zh-CN': {
      'app.title': 'LanBeam · 局域网快传',

      'lang.switch': '切换界面语言',
      'lang.menuTitle': '界面语言',

      'common.copy': '复制',
      'common.close': '关闭',
      'common.cancel': '取消',
      'common.confirm': '确认',
      'common.ok': '确定',
      'common.show': '显示',
      'common.hide': '隐藏',
      'common.download': '下载',
      'common.preview': '预览',

      'auth.subtitle': '当前局域网分享已开启口令保护，请输入访问口令',
      'auth.pinPlaceholder': '输入口令 (PIN)',
      'auth.enter': '进入工作台',

      'paused.badge': '共享已暂停',
      'paused.defaultMessage': '宿主机当前已暂停局域网共享，请稍后再试或联系对方恢复共享。',
      'paused.waiting': '等待宿主机恢复共享，恢复后将自动重新连接…',
      'paused.retry': '立即刷新检查',
      'paused.stillPausedStatus': '宿主机仍处于暂停状态（{time} 检查），请稍后再试',
      'paused.unreachableStatus': '暂无法连接宿主机（{time} 检查），正在继续等待…',

      'topbar.peersTitle': '在线设备',
      'topbar.peersCount': '{count} 在线',
      'topbar.deviceTitle': '点击修改设备昵称',
      'topbar.myDevice': '我的设备',
      'topbar.qrTitle': '扫码连接与局域网地址',
      'topbar.qrBtn': '扫码 / 地址',
      'topbar.themeTitle': '切换浅色 / 深色主题',
      'topbar.themeAria': '切换主题',
      'topbar.aboutTitle': '关于 LanBeam',
      'topbar.logoutTitle': '退出口令登录',
      'topbar.logoutAria': '退出登录',

      'badge.readOnly': '只读模式',
      'badge.dirPaused': '目录已暂停',
      'badge.allowDelete': '允许删除',
      'badge.pinProtected': '口令保护',

      'peers.title': '当前在线终端',
      'peers.selfSuffix': '{name} (本机)',

      'device.defaultOs': '设备',
      'device.anonymous': '匿名设备',
      'device.lanPeer': '局域网设备',
      'device.unknown': '未知设备',
      'device.renameTitle': '设置设备昵称',
      'device.renameMessage': '该昵称将同步展示给局域网内的其他终端',
      'device.renamePlaceholder': '例如：张三的电脑',

      'host.state.sharing': '共享中',
      'host.state.paused': '服务已暂停',
      'host.state.streamOnly': '仅实时收发',
      'host.rootDirTitle': '当前共享根目录',
      'host.fwBtn': '⚠ 防火墙拦截 · 一键放行',
      'host.fwBtnTitle': '检测到防火墙拦截入站，点击申请管理员权限放行',
      'host.pickDir': '更换目录',
      'host.openDir': '打开目录',
      'host.dirPause': '暂停目录',
      'host.dirResume': '恢复目录',
      'host.dirPauseTitle': '独立暂停或恢复共享目录，不影响实时收发流',
      'host.pauseAll': '暂停全部',
      'host.resumeAll': '恢复全部',
      'host.pauseTitle': '暂停或恢复整个局域网服务（含实时收发流与共享目录）',
      'host.accessBtn': '访问动态',
      'host.accessTitle': '查看远端设备对共享文件的预览与下载动态',
      'host.settingsBtn': '服务设置',
      'host.openBrowserBtn': '浏览器打开',
      'host.hideQR': '收起二维码',
      'host.showQR': '显示二维码',
      'host.pickDirDialogTitle': '更换共享目录',
      'host.pickDirDialogMessage': '请输入宿主机上的本地文件夹绝对路径：',
      'host.pickDirDialogPlaceholder': '例如：D:\\Share',
      'host.pickDirDialogConfirm': '切换',

      'tabs.aria': '视图切换',
      'tabs.stream': '实时收发',
      'tabs.files': '共享目录',
      'pane.expandTitle': '展开 / 还原此栏',

      'stream.title': '实时收发流',
      'stream.inboxDir': '附件存入 {dir}/',
      'stream.inboxRoot': '附件存入根目录',
      'stream.clearBtn': '清空记录',
      'stream.clearTitle': '仅清空消息卡片，不删除磁盘文件',
      'stream.dropMask': '松开以发送到实时收发流（支持文件、图片与整个目录）',
      'stream.emptyTitle': '随时随地互传一切',
      'stream.emptyDesc': '输入文字/代码，按 Ctrl+V 粘贴截图，或直接拖入任意软件、文件与文件夹',
      'stream.revealTitle': '临时显示原文',
      'stream.hideTitle': '重新隐藏敏感内容',
      'stream.copySecretTitle': '复制完整原文',
      'stream.copyTextTitle': '复制文字',
      'stream.deleteCardTitle': '仅删除此消息卡片（不删磁盘文件）',
      'stream.badgeManualSecret': '🔒 密文',
      'stream.badgeAutoSecret': '🔒 敏感信息',
      'stream.folderMeta': '{count} 个文件 · {size}',
      'stream.browse': '浏览',
      'stream.downloadZip': '打包下载',
      'stream.imageZoomTitle': '{name} ({size}) — 点击查看大图',
      'stream.clearDialogTitle': '清空消息流记录',
      'stream.clearDialogMessage': '仅清空实时流中的消息卡片，已落盘到磁盘的文件不会被删除。是否继续？',

      'composer.pickFiles': '📎 文件',
      'composer.pickFilesTitle': '选择任意文件或软件安装包',
      'composer.pickImages': '🖼 图片',
      'composer.pickImagesTitle': '选择或拍摄图片',
      'composer.pickFolder': '📁 文件夹',
      'composer.pickFolderTitle': '选择并上传整个目录',
      'composer.sensitive': '🔒 密文',
      'composer.sensitiveTitle': '开启后本条消息将以 **** 隐藏显示，复制仍保留完整原文',
      'composer.hint': 'Ctrl+V 贴截图 · Enter 发送 · Shift+Enter 换行',
      'composer.placeholder': '输入文字、链接或代码片段...',
      'composer.send': '发送',

      'files.title': '共享目录',
      'files.root': '根目录',
      'files.pausedTag': '已暂停',
      'files.zeroItems': '0 个项目',
      'files.stats': '{dirs} 文件夹 · {files} 文件',
      'files.statsOneDir': '{dirs} 文件夹 · {files} 文件',
      'files.statsOneFile': '{dirs} 文件夹 · {files} 文件',
      'files.statsOneDirOneFile': '{dirs} 文件夹 · {files} 文件',
      'files.pauseShare': '暂停共享',
      'files.resumeShare': '恢复共享',
      'files.refreshTitle': '刷新目录',
      'files.dropMask': '松开以上传到当前浏览目录',
      'files.hostPausedBanner': '⏸ 共享目录已暂停对外共享（下方仅本机预览），左侧「实时收发流」正常运行',
      'files.resumeInlineBtn': '开启目录共享',
      'files.breadcrumbsAria': '目录路径',
      'files.searchPlaceholder': '筛选当前目录...',
      'files.sortAria': '排序方式',
      'files.sort.nameAsc': '名称 ↑',
      'files.sort.nameDesc': '名称 ↓',
      'files.sort.sizeDesc': '大小 ↓',
      'files.sort.sizeAsc': '大小 ↑',
      'files.sort.timeDesc': '时间 ↓',
      'files.sort.timeAsc': '时间 ↑',
      'files.uploadFile': '上传文件',
      'files.uploadFolder': '上传目录',
      'files.mkdir': '新建文件夹',
      'files.zipDir': '打包此目录 (.zip)',
      'files.batchCount': '已选 {count} 项',
      'files.batchZip': '打包下载 (.zip)',
      'files.batchDelete': '删除已选',
      'files.batchClear': '取消选择',
      'files.selectAllAria': '全选',
      'files.colName': '名称',
      'files.colSize': '大小',
      'files.colTime': '修改时间',
      'files.colActions': '操作',
      'files.emptyTitle': '当前目录为空',
      'files.emptyDesc': '可将文件或整个文件夹拖入此处上传',
      'files.remotePausedTitle': '宿主机已暂停共享目录',
      'files.remotePausedDesc': '共享目录的浏览、上传与下载已暂停，左侧「实时收发流」仍可正常互传文字、图片、文件与文件夹',
      'files.actionZip': '打包',
      'files.actionZipTitle': '流式打包为 .zip 下载',
      'files.actionPreview': '预览',
      'files.actionPreviewTitle': '预览文件',
      'files.actionDownload': '下载',
      'files.actionDownloadTitle': '下载文件',
      'files.actionDelete': '删除',
      'files.actionDeleteTitle': '物理删除宿主机文件',
      'files.accessTipPreview': '预览 {count} 次',
      'files.accessTipDownload': '下载/打包 {count} 次',
      'files.accessTipLastPeer': '最近：{peer}',
      'files.deleteDialogTitle': '确认删除宿主机文件',
      'files.deleteSingleLabel': '「{path}」',
      'files.deleteMultiLabel': '{count} 个所选项目',
      'files.deleteDialogMessage': '即将从磁盘永久删除 {label}，此操作无法撤销，是否继续？',
      'files.deleteDialogConfirm': '确认删除',
      'files.mkdirDialogTitle': '新建文件夹',
      'files.mkdirInPath': '创建于：{path}/',
      'files.mkdirInRoot': '创建于共享根目录',
      'files.mkdirPlaceholder': '输入文件夹名称',
      'files.mkdirConfirm': '创建',
      'files.defaultFolderName': '文件夹',
      'files.badgeFallback': 'FILE',

      'hostQr.title': '手机扫码直连',
      'hostQr.refreshTitle': '刷新局域网地址与防火墙状态',
      'hostQr.tip': '手机与电脑连同一 Wi-Fi，扫码即可互传文件与消息',
      'hostQr.pinLabel': '访问口令：',

      'qr.modalTitle': '扫码连接 / 局域网地址',
      'qr.curlLabel': '命令行快速直传 (curl)',
      'qr.curlHello': '你好',
      'qr.loadFailed': '二维码加载失败',
      'qr.ifaceCurrent': '当前',
      'qr.ifaceLocal': '本机',
      'qr.tagVirtual': '虚拟网卡',
      'qr.tagVirtualShort': '虚拟',
      'qr.tagPrimary': '推荐',
      'qr.fwAlertTitle': '⚠ 检测到本机防火墙可能拦截局域网访问',
      'qr.helpSummary': '其他设备打不开？点此排查',
      'qr.help1': '确认对方设备与本机连接在同一局域网/路由器，且未开启「AP 隔离 / 访客 Wi-Fi」。',
      'qr.help2Prefix': 'Windows 防火墙默认拦截入站：可在宿主机运行 ',
      'qr.help2Suffix': ' 弹窗一键放行。',
      'qr.help3': '若设备开启了代理/VPN（如 Clash / Mihomo），请开启「绕过局域网」并访问上方推荐的物理网卡地址。',

      'fw.profile.public': '公用网络',
      'fw.profile.private': '专用网络',
      'fw.profile.domain': '域网络',
      'fw.profile.unknown': '当前网络',
      'fw.reason.explicitBlock': '检测到当前程序存在显式入站阻止规则「{rule}」（在 {profile} 配置下优先级高于允许规则）',
      'fw.reason.winSilentDropPort': 'Windows 防火墙（{profile}）已开启「阻止入站」且禁用了弹窗提醒，端口 {port} 无入站放行规则，局域网设备会被静默拒绝',
      'fw.reason.winSilentDrop': 'Windows 防火墙（{profile}）已开启「阻止入站」且禁用了弹窗提醒，当前程序无入站放行规则，局域网设备会被静默拒绝',
      'fw.reason.winBlockInboundPort': 'Windows 防火墙（{profile}）已开启「阻止入站」，当前程序与端口 {port} 均无入站放行规则',
      'fw.reason.winBlockInbound': 'Windows 防火墙（{profile}）已开启「阻止入站」，当前程序无入站放行规则',
      'fw.reason.ufwPort': 'Linux 防火墙 (ufw) 已启用，但未检测到 TCP 端口 {port} 的入站放行规则',
      'fw.reason.ufw': 'Linux 防火墙 (ufw) 已启用，但未检测到入站放行规则',
      'fw.reason.firewalldPort': 'Linux 防火墙 (firewalld) 正在运行，但未检测到 TCP 端口 {port} 的放行规则',
      'fw.reason.firewalld': 'Linux 防火墙 (firewalld) 正在运行，但未检测到放行规则',
      'fw.reason.generic': '检测到防火墙可能拦截局域网访问，请点击上方「一键放行」或按说明配置放行规则。',

      'transfer.title': '传输队列',
      'transfer.clearDone': '清除已完成',
      'transfer.toggleTitle': '折叠 / 展开',
      'transfer.active': '正在传输 ({count})',
      'transfer.completed': '传输完成 ({count})',
      'transfer.done': '已完成',
      'transfer.canceled': '已取消',
      'transfer.failed': '失败',

      'preview.title': '预览',
      'preview.prev': '← 上一张',
      'preview.next': '下一张 →',
      'preview.copyAll': '复制全文',
      'preview.loading': '加载预览中...',
      'preview.binaryTitle': '二进制文件不支持文本预览',
      'preview.binaryDesc': '请点击右上角「下载」保存到本地使用',
      'preview.truncated': '文件较大，仅展示前 512 KB 内容；完整内容请点击下载',

      'settings.title': '服务设置',
      'settings.language': '界面语言',
      'settings.port': '监听端口（改端口后自动切换）',
      'settings.inbox': '收件目录（留空或 . 表示存根目录）',
      'settings.pin': '访问口令 PIN（留空则免密直连）',
      'settings.pinPlaceholder': '留空不设口令',
      'settings.pinToggleAria': '显示或隐藏口令',
      'settings.readOnly': '只读模式（禁止远端上传/发消息/新建目录）',
      'settings.allowDelete': '允许远端物理删除共享目录内文件',
      'settings.persist': '持久化实时消息历史到 .lanbeam/history.json',
      'settings.trayIdleAutoPause': '关窗进托盘后，空闲自动暂停全部共享',
      'settings.trayIdleMinutes': '空闲超时时长（分钟，1~1440，默认 10）',
      'settings.save': '保存并生效',

      'access.title': '文件访问动态',
      'access.summaryAll': '共 {total} 条记录',
      'access.summaryFiltered': '当前筛选 {shown} / {total} 条',
      'access.filterAria': '筛选访问类型',
      'access.filterAll': '全部',
      'access.filterDownload': '下载 / 打包',
      'access.filterPreview': '预览',
      'access.emptyTitle': '暂无远端访问记录',
      'access.emptyFilteredTitle': '当前筛选下无记录',
      'access.emptyDesc': '远端设备预览、下载或打包下载共享目录文件时，这里会实时记录',
      'access.actionDownload': '下载',
      'access.actionZip': '打包',
      'access.actionPreview': '预览',
      'access.toastDownload': '{peer} 下载了 {target}',
      'access.toastZip': '{peer} 打包下载了 {target}',
      'access.toastPreview': '{peer} 预览了 {target}',
      'access.includesPaths': '包含：{paths}',
      'access.pathSeparator': '、',
      'access.sharedRoot': '共享根目录',

      'about.title': '关于',
      'about.desc': '极轻、零依赖、离线可用的局域网消息与文件/目录双向收发工具。',
      'about.privacy': '🔒 纯局域网直连，不上传云端，零数据收集',
      'about.checkUpdates': '检查更新',
      'about.feedback': '问题反馈',
      'about.copyInfo': '复制版本信息',

      'error.authRequired': '需要口令认证',
      'error.hostPaused': '宿主机已暂停局域网共享',
      'error.dirPaused': '宿主机已暂停共享目录',
      'error.invalidPin': '口令错误，请重试',
      'error.readOnly': '当前为只读模式，禁止写入操作',
      'error.deleteDisabled': '未开启物理删除权限',
      'error.requestFailed': '请求失败 ({status})',
      'error.httpStatus': 'HTTP {status}',
      'error.networkInterrupted': '网络中断',
      'error.zipFailed': '打包失败 ({status})',

      'toast.copied': '已复制到剪贴板',
      'toast.copiedOriginal': '已复制完整原文到剪贴板',
      'toast.copyFailed': '复制失败，请手动选择复制',
      'toast.hostResumed': '宿主机已恢复局域网共享，已自动重连',
      'toast.hostStillPaused': '宿主机仍处于暂停状态，请稍后再试',
      'toast.hostUnreachable': '暂无法连接宿主机，正在继续等待',
      'toast.connectFailed': '连接服务失败: {error}',
      'toast.remoteDirPaused': '宿主机已暂停共享目录（实时收发流仍可正常使用）',
      'toast.remoteDirResumed': '宿主机已恢复共享目录',
      'toast.deleteFailed': '删除失败 ({path}): {error}',
      'toast.deleteDone': '删除完成',
      'toast.zipStarting': '正在流式打包下载...',
      'toast.fileUploadFailed': '{name} 上传失败: {error}',
      'toast.folderEmpty': '文件夹为空',
      'toast.folderUploadDone': '文件夹「{name}」上传完成',
      'toast.folderUploadFailed': '文件夹上传失败: {error}',
      'toast.hostStatusFailed': '读取宿主机状态失败: {error}',
      'toast.networkRefreshed': '已刷新局域网地址与防火墙状态',
      'toast.dirSwitched': '已切换共享目录',
      'toast.openedInBrowser': '已在默认浏览器中打开',
      'toast.hostDirPaused': '已暂停共享目录（实时收发流不受影响）',
      'toast.hostDirResumed': '已恢复共享目录',
      'toast.hostAllPaused': '已暂停全部局域网访问',
      'toast.hostAllResumed': '已恢复局域网共享',
      'toast.fwAllowed': '防火墙放行成功，手机现在可直接访问',
      'toast.fwStillBlocked': '规则已更新，若仍拦截请检查安全软件',
      'toast.accessCleared': '已清空文件访问记录',
      'toast.invalidPort': '端口范围须为 0~65535',
      'toast.invalidIdleMinutes': '空闲暂停时长须为 1~1440 分钟',
      'toast.portSwitched': '已切换至新端口 {port}，正在跳转...',
      'toast.settingsSaved': '设置已保存并立即生效',
      'toast.mkdirDone': '文件夹已创建',
      'toast.langSwitchFailed': '切换语言失败: {error}',
    },

    ja: {
      'app.title': 'LanBeam · LAN 高速共有',

      'lang.switch': '表示言語を切り替え',
      'lang.menuTitle': '表示言語',

      'common.copy': 'コピー',
      'common.close': '閉じる',
      'common.cancel': 'キャンセル',
      'common.confirm': '確認',
      'common.ok': 'OK',
      'common.show': '表示',
      'common.hide': '隠す',
      'common.download': 'ダウンロード',
      'common.preview': 'プレビュー',

      'auth.subtitle': 'このLAN共有はPINで保護されています。アクセスPINを入力してください',
      'auth.pinPlaceholder': 'PINを入力',
      'auth.enter': 'ワークスペースを開く',

      'paused.badge': '共有を一時停止中',
      'paused.defaultMessage': 'ホストが現在LAN共有を一時停止しています。しばらく待ってから再試行するか、ホストに再開を依頼してください。',
      'paused.waiting': 'ホストの共有再開を待機しています。再開されると自動で再接続します…',
      'paused.retry': '今すぐ再確認',
      'paused.stillPausedStatus': 'ホストは一時停止中のままです（{time} 確認）。しばらくしてから再試行してください',
      'paused.unreachableStatus': 'ホストに接続できません（{time} 確認）。待機を続けています…',

      'topbar.peersTitle': 'オンライン端末',
      'topbar.peersCount': '{count} オンライン',
      'topbar.deviceTitle': 'クリックして端末名を変更',
      'topbar.myDevice': 'この端末',
      'topbar.qrTitle': 'QRコード接続とLANアドレス',
      'topbar.qrBtn': 'QR / URL',
      'topbar.themeTitle': 'ライト / ダークテーマを切り替え',
      'topbar.themeAria': 'テーマを切り替え',
      'topbar.aboutTitle': 'LanBeam について',
      'topbar.logoutTitle': 'PINセッションからログアウト',
      'topbar.logoutAria': 'ログアウト',

      'badge.readOnly': '読み取り専用',
      'badge.dirPaused': 'フォルダ停止中',
      'badge.allowDelete': '削除許可',
      'badge.pinProtected': 'PIN保護',

      'peers.title': 'オンライン中の端末',
      'peers.selfSuffix': '{name} (この端末)',

      'device.defaultOs': '端末',
      'device.anonymous': '匿名端末',
      'device.lanPeer': 'LAN端末',
      'device.unknown': '不明な端末',
      'device.renameTitle': '端末名を設定',
      'device.renameMessage': 'この名前はLAN内の他の端末に表示されます',
      'device.renamePlaceholder': '例：MacBook Pro',

      'host.state.sharing': '共有中',
      'host.state.paused': 'サービス一時停止',
      'host.state.streamOnly': 'ストリームのみ',
      'host.rootDirTitle': '現在の共有ルートフォルダ',
      'host.fwBtn': '⚠ ファイアウォール遮断 · 許可',
      'host.fwBtnTitle': '着信がファイアウォールでブロックされています。クリックして管理者権限で許可します',
      'host.pickDir': 'フォルダ変更',
      'host.openDir': 'フォルダを開く',
      'host.dirPause': 'フォルダ停止',
      'host.dirResume': 'フォルダ再開',
      'host.dirPauseTitle': 'ライブストリームを維持したまま共有フォルダのみ一時停止/再開します',
      'host.pauseAll': 'すべて停止',
      'host.resumeAll': 'すべて再開',
      'host.pauseTitle': 'LAN共有全体（ライブストリームと共有フォルダ）を一時停止/再開します',
      'host.accessBtn': 'アクセス履歴',
      'host.accessTitle': '他端末による共有ファイルのプレビュー・ダウンロード履歴を表示',
      'host.settingsBtn': '設定',
      'host.openBrowserBtn': 'ブラウザで開く',
      'host.hideQR': 'QRを隠す',
      'host.showQR': 'QRを表示',
      'host.pickDirDialogTitle': '共有フォルダを変更',
      'host.pickDirDialogMessage': 'ホストPC上のフォルダの絶対パスを入力してください：',
      'host.pickDirDialogPlaceholder': '例：D:\\Share',
      'host.pickDirDialogConfirm': '変更',

      'tabs.aria': '表示切替',
      'tabs.stream': 'ストリーム',
      'tabs.files': '共有フォルダ',
      'pane.expandTitle': 'このペインを拡大 / 元に戻す',

      'stream.title': 'ライブストリーム',
      'stream.inboxDir': '添付先: {dir}/',
      'stream.inboxRoot': '添付先: ルート',
      'stream.clearBtn': '履歴をクリア',
      'stream.clearTitle': 'メッセージ履歴のみ消去し、ディスク上のファイルは削除しません',
      'stream.dropMask': 'ドロップしてライブストリームへ送信（ファイル・画像・フォルダ対応）',
      'stream.emptyTitle': '何でもすぐに送受信',
      'stream.emptyDesc': 'テキストやコードを入力、Ctrl+Vでスクリーンショットを貼り付け、またはファイル・フォルダをドラッグ＆ドロップ',
      'stream.revealTitle': '一時的に原文を表示',
      'stream.hideTitle': '機密情報を再マスク',
      'stream.copySecretTitle': '原文をすべてコピー',
      'stream.copyTextTitle': 'テキストをコピー',
      'stream.deleteCardTitle': 'このメッセージカードのみ削除（ディスク上のファイルは残ります）',
      'stream.badgeManualSecret': '🔒 機密',
      'stream.badgeAutoSecret': '🔒 機密情報',
      'stream.folderMeta': '{count} ファイル · {size}',
      'stream.browse': '開く',
      'stream.downloadZip': 'ZIP保存',
      'stream.imageZoomTitle': '{name} ({size}) — クリックして拡大',
      'stream.clearDialogTitle': 'ストリーム履歴をクリア',
      'stream.clearDialogMessage': 'ライブストリーム上のメッセージカードのみ消去します。保存済みファイルは削除されません。続行しますか？',

      'composer.pickFiles': '📎 ファイル',
      'composer.pickFilesTitle': '任意のファイルやインストーラーを選択',
      'composer.pickImages': '🖼 画像',
      'composer.pickImagesTitle': '画像を選択または撮影',
      'composer.pickFolder': '📁 フォルダ',
      'composer.pickFolderTitle': 'フォルダ全体を選択してアップロード',
      'composer.sensitive': '🔒 機密',
      'composer.sensitiveTitle': 'オンにするとこのメッセージは **** でマスク表示されます（コピー時は原文を保持）',
      'composer.hint': 'Ctrl+V で画像貼付 · Enter 送信 · Shift+Enter 改行',
      'composer.placeholder': 'テキスト、リンク、コードを入力...',
      'composer.send': '送信',

      'files.title': '共有フォルダ',
      'files.root': 'ルート',
      'files.pausedTag': '一時停止',
      'files.zeroItems': '0 件',
      'files.stats': '{dirs} フォルダ · {files} ファイル',
      'files.statsOneDir': '{dirs} フォルダ · {files} ファイル',
      'files.statsOneFile': '{dirs} フォルダ · {files} ファイル',
      'files.statsOneDirOneFile': '{dirs} フォルダ · {files} ファイル',
      'files.pauseShare': '一時停止',
      'files.resumeShare': '再開',
      'files.refreshTitle': 'フォルダを更新',
      'files.dropMask': 'ドロップして現在のフォルダにアップロード',
      'files.hostPausedBanner': '⏸ 共有フォルダの外部公開は一時停止中です（下はホスト側プレビューのみ）。ライブストリームは通常どおり利用できます',
      'files.resumeInlineBtn': 'フォルダ共有を再開',
      'files.breadcrumbsAria': 'フォルダパス',
      'files.searchPlaceholder': '現在のフォルダを検索...',
      'files.sortAria': '並び替え',
      'files.sort.nameAsc': '名前 ↑',
      'files.sort.nameDesc': '名前 ↓',
      'files.sort.sizeDesc': 'サイズ ↓',
      'files.sort.sizeAsc': 'サイズ ↑',
      'files.sort.timeDesc': '更新日時 ↓',
      'files.sort.timeAsc': '更新日時 ↑',
      'files.uploadFile': 'ファイル送信',
      'files.uploadFolder': 'フォルダ送信',
      'files.mkdir': '新規フォルダ',
      'files.zipDir': 'このフォルダをZIP保存',
      'files.batchCount': '{count} 件選択中',
      'files.batchZip': 'ZIPでまとめて保存',
      'files.batchDelete': '選択項目を削除',
      'files.batchClear': '選択解除',
      'files.selectAllAria': 'すべて選択',
      'files.colName': '名前',
      'files.colSize': 'サイズ',
      'files.colTime': '更新日時',
      'files.colActions': '操作',
      'files.emptyTitle': 'このフォルダは空です',
      'files.emptyDesc': 'ファイルまたはフォルダをここにドラッグ＆ドロップしてアップロードできます',
      'files.remotePausedTitle': 'ホストが共有フォルダを一時停止しています',
      'files.remotePausedDesc': '共有フォルダの閲覧・アップロード・ダウンロードは一時停止中ですが、「ライブストリーム」でのテキスト・画像・ファイル送受信は引き続き利用できます',
      'files.actionZip': 'ZIP',
      'files.actionZipTitle': 'ZIPとしてストリーミングダウンロード',
      'files.actionPreview': '表示',
      'files.actionPreviewTitle': 'ファイルをプレビュー',
      'files.actionDownload': '保存',
      'files.actionDownloadTitle': 'ファイルをダウンロード',
      'files.actionDelete': '削除',
      'files.actionDeleteTitle': 'ホスト上のファイルを完全削除',
      'files.accessTipPreview': 'プレビュー {count} 回',
      'files.accessTipDownload': 'ダウンロード/ZIP {count} 回',
      'files.accessTipLastPeer': '直近：{peer}',
      'files.deleteDialogTitle': 'ホスト上のファイル削除を確認',
      'files.deleteSingleLabel': '「{path}」',
      'files.deleteMultiLabel': '選択中の {count} 件',
      'files.deleteDialogMessage': '{label} をディスクから完全に削除します。この操作は取り消せません。続行しますか？',
      'files.deleteDialogConfirm': '削除する',
      'files.mkdirDialogTitle': '新規フォルダ作成',
      'files.mkdirInPath': '作成先：{path}/',
      'files.mkdirInRoot': '共有ルートフォルダに作成',
      'files.mkdirPlaceholder': 'フォルダ名を入力',
      'files.mkdirConfirm': '作成',
      'files.defaultFolderName': 'フォルダ',
      'files.badgeFallback': 'FILE',

      'hostQr.title': 'スマホでQR接続',
      'hostQr.refreshTitle': 'LANアドレスとファイアウォール状態を更新',
      'hostQr.tip': '同じWi-Fiに接続したスマホで読み取ると、すぐに送受信できます',
      'hostQr.pinLabel': 'アクセスPIN：',

      'qr.modalTitle': 'QR接続 / LANアドレス',
      'qr.curlLabel': 'コマンドライン高速送信 (curl)',
      'qr.curlHello': 'こんにちは',
      'qr.loadFailed': 'QRコードの読み込みに失敗しました',
      'qr.ifaceCurrent': '現在',
      'qr.ifaceLocal': 'ローカル',
      'qr.tagVirtual': '仮想NIC',
      'qr.tagVirtualShort': '仮想',
      'qr.tagPrimary': '推奨',
      'qr.fwAlertTitle': '⚠ ファイアウォールがLANアクセスを遮断している可能性があります',
      'qr.helpSummary': '他の端末から開けない場合のチェック項目',
      'qr.help1': '両方の端末が同じLAN/ルーターに接続されており、「AP分離 / ゲストWi-Fi」が無効であることを確認してください。',
      'qr.help2Prefix': 'Windows ファイアウォールは既定で着信をブロックします：ホストで ',
      'qr.help2Suffix': ' を実行して許可してください。',
      'qr.help3': 'プロキシやVPN（Clash / Mihomo等）を利用中の場合は「LANをバイパス」を有効にし、上の推奨物理NICアドレスを使用してください。',

      'fw.profile.public': 'パブリック',
      'fw.profile.private': 'プライベート',
      'fw.profile.domain': 'ドメイン',
      'fw.profile.unknown': '現在のネットワーク',
      'fw.reason.explicitBlock': 'このアプリに対する明示的な着信ブロック規則「{rule}」（{profile} プロファイル）が許可規則より優先されています',
      'fw.reason.winSilentDropPort': 'Windows ファイアウォール（{profile}）で着信がブロックされ通知も無効のため、ポート {port} へのLAN接続が暗黙に拒否される可能性があります',
      'fw.reason.winSilentDrop': 'Windows ファイアウォール（{profile}）で着信がブロックされ通知も無効のため、LAN接続が暗黙に拒否される可能性があります',
      'fw.reason.winBlockInboundPort': 'Windows ファイアウォール（{profile}）で着信がブロックされており、このアプリおよびポート {port} の許可規則がありません',
      'fw.reason.winBlockInbound': 'Windows ファイアウォール（{profile}）で着信がブロックされており、このアプリの許可規則がありません',
      'fw.reason.ufwPort': 'Linux ファイアウォール (ufw) が有効ですが、TCP ポート {port} の着信許可規則が見つかりません',
      'fw.reason.ufw': 'Linux ファイアウォール (ufw) が有効ですが、着信許可規則が見つかりません',
      'fw.reason.firewalldPort': 'Linux ファイアウォール (firewalld) が稼働中ですが、TCP ポート {port} の許可規則が見つかりません',
      'fw.reason.firewalld': 'Linux ファイアウォール (firewalld) が稼働中ですが、許可規則が見つかりません',
      'fw.reason.generic': 'ファイアウォールがLANアクセスを遮断している可能性があります。上の許可ボタンまたは手順に従って設定してください。',

      'transfer.title': '転送キュー',
      'transfer.clearDone': '完了済みをクリア',
      'transfer.toggleTitle': '折りたたむ / 展開',
      'transfer.active': '転送中 ({count})',
      'transfer.completed': '転送完了 ({count})',
      'transfer.done': '完了',
      'transfer.canceled': 'キャンセル済み',
      'transfer.failed': '失敗',

      'preview.title': 'プレビュー',
      'preview.prev': '← 前へ',
      'preview.next': '次へ →',
      'preview.copyAll': '全文コピー',
      'preview.loading': 'プレビューを読み込み中...',
      'preview.binaryTitle': 'バイナリファイルはテキストプレビューできません',
      'preview.binaryDesc': '右上の「ダウンロード」から保存して開いてください',
      'preview.truncated': 'ファイルサイズが大きいため先頭 512 KB のみ表示しています。全文はダウンロードしてください',

      'settings.title': 'サービス設定',
      'settings.language': '表示言語',
      'settings.port': '待受ポート（変更すると自動で切り替わります）',
      'settings.inbox': '受信フォルダ（空欄または . でルート保存）',
      'settings.pin': 'アクセスPIN（空欄でパスワードなし接続）',
      'settings.pinPlaceholder': '空欄でPINなし',
      'settings.pinToggleAria': 'PINの表示/非表示を切り替え',
      'settings.readOnly': '読み取り専用（他端末のアップロード・送信・フォルダ作成を禁止）',
      'settings.allowDelete': '他端末からの共有ファイル完全削除を許可',
      'settings.persist': 'ライブストリーム履歴を .lanbeam/history.json に永続化',
      'settings.trayIdleAutoPause': 'トレイ格納後、無操作時にすべての共有を自動一時停止',
      'settings.trayIdleMinutes': '無操作タイムアウト（分、1〜1440、既定 10）',
      'settings.save': '保存して適用',

      'access.title': 'ファイルアクセス履歴',
      'access.summaryAll': '全 {total} 件',
      'access.summaryFiltered': '表示中 {shown} / {total} 件',
      'access.filterAria': 'アクセス種別で絞り込み',
      'access.filterAll': 'すべて',
      'access.filterDownload': 'DL / ZIP',
      'access.filterPreview': 'プレビュー',
      'access.emptyTitle': 'アクセス履歴はまだありません',
      'access.emptyFilteredTitle': '条件に一致する履歴はありません',
      'access.emptyDesc': '他の端末が共有ファイルをプレビュー・ダウンロード・ZIP保存するとリアルタイムで記録されます',
      'access.actionDownload': 'DL',
      'access.actionZip': 'ZIP',
      'access.actionPreview': 'プレビュー',
      'access.toastDownload': '{peer} が {target} をダウンロードしました',
      'access.toastZip': '{peer} が {target} をZIPダウンロードしました',
      'access.toastPreview': '{peer} が {target} をプレビューしました',
      'access.includesPaths': '内容：{paths}',
      'access.pathSeparator': '、',
      'access.sharedRoot': '共有ルート',

      'about.title': 'アプリ情報',
      'about.desc': '超軽量・依存なし・オフライン対応のLAN双方向メッセージ＆ファイル/フォルダ共有ツール。',
      'about.privacy': '🔒 完全LAN内直結・クラウド送信なし・データ収集ゼロ',
      'about.checkUpdates': 'アップデート確認',
      'about.feedback': '不具合報告',
      'about.copyInfo': 'バージョン情報をコピー',

      'error.authRequired': 'PIN認証が必要です',
      'error.hostPaused': 'ホストがLAN共有を一時停止しています',
      'error.dirPaused': 'ホストが共有フォルダを一時停止しています',
      'error.invalidPin': 'PINが正しくありません。もう一度お試しください',
      'error.readOnly': '読み取り専用モードのため書き込みできません',
      'error.deleteDisabled': 'ファイルの完全削除は許可されていません',
      'error.requestFailed': 'リクエストに失敗しました ({status})',
      'error.httpStatus': 'HTTP {status}',
      'error.networkInterrupted': 'ネットワークが切断されました',
      'error.zipFailed': 'ZIP作成に失敗しました ({status})',

      'toast.copied': 'クリップボードにコピーしました',
      'toast.copiedOriginal': '原文をクリップボードにコピーしました',
      'toast.copyFailed': 'コピーに失敗しました。手動でコピーしてください',
      'toast.hostResumed': 'ホストがLAN共有を再開しました。自動で再接続しました',
      'toast.hostStillPaused': 'ホストはまだ一時停止中です。しばらくしてから再試行してください',
      'toast.hostUnreachable': 'ホストに接続できません。待機を続けています',
      'toast.connectFailed': 'サービス接続に失敗しました: {error}',
      'toast.remoteDirPaused': 'ホストが共有フォルダを一時停止しました（ライブストリームは利用可能）',
      'toast.remoteDirResumed': 'ホストが共有フォルダを再開しました',
      'toast.deleteFailed': '削除に失敗しました ({path}): {error}',
      'toast.deleteDone': '削除しました',
      'toast.zipStarting': 'ZIPのストリーミング作成を開始しました...',
      'toast.fileUploadFailed': '{name} のアップロードに失敗しました: {error}',
      'toast.folderEmpty': 'フォルダが空です',
      'toast.folderUploadDone': 'フォルダ「{name}」のアップロードが完了しました',
      'toast.folderUploadFailed': 'フォルダのアップロードに失敗しました: {error}',
      'toast.hostStatusFailed': 'ホスト状態の取得に失敗しました: {error}',
      'toast.networkRefreshed': 'LANアドレスとファイアウォール状態を更新しました',
      'toast.dirSwitched': '共有フォルダを切り替えました',
      'toast.openedInBrowser': '既定のブラウザで開きました',
      'toast.hostDirPaused': '共有フォルダを一時停止しました（ライブストリームは継続）',
      'toast.hostDirResumed': '共有フォルダを再開しました',
      'toast.hostAllPaused': 'すべてのLANアクセスを一時停止しました',
      'toast.hostAllResumed': 'LAN共有を再開しました',
      'toast.fwAllowed': 'ファイアウォールの許可に成功しました。スマホからアクセスできます',
      'toast.fwStillBlocked': '規則を更新しました。接続できない場合はセキュリティソフトをご確認ください',
      'toast.accessCleared': 'アクセス履歴をクリアしました',
      'toast.invalidPort': 'ポート番号は 0〜65535 の範囲で指定してください',
      'toast.invalidIdleMinutes': '無操作タイムアウトは 1〜1440 分で指定してください',
      'toast.portSwitched': '新しいポート {port} に切り替えました。移動しています...',
      'toast.settingsSaved': '設定を保存して適用しました',
      'toast.mkdirDone': 'フォルダを作成しました',
      'toast.langSwitchFailed': '言語の切り替えに失敗しました: {error}',
    },

    en: {
      'app.title': 'LanBeam · LAN Fast Share',

      'lang.switch': 'Switch language',
      'lang.menuTitle': 'Language',

      'common.copy': 'Copy',
      'common.close': 'Close',
      'common.cancel': 'Cancel',
      'common.confirm': 'Confirm',
      'common.ok': 'OK',
      'common.show': 'Show',
      'common.hide': 'Hide',
      'common.download': 'Download',
      'common.preview': 'Preview',

      'auth.subtitle': 'This LAN share is PIN-protected. Enter the access PIN to continue.',
      'auth.pinPlaceholder': 'Enter PIN',
      'auth.enter': 'Enter Workspace',

      'paused.badge': 'Sharing Paused',
      'paused.defaultMessage': 'The host has paused LAN sharing. Please try again later or ask the host to resume.',
      'paused.waiting': 'Waiting for the host to resume sharing. Will reconnect automatically…',
      'paused.retry': 'Check Again Now',
      'paused.stillPausedStatus': 'Host is still paused (checked at {time}). Please try again later.',
      'paused.unreachableStatus': 'Cannot reach host (checked at {time}). Still waiting…',

      'topbar.peersTitle': 'Online devices',
      'topbar.peersCount': '{count} online',
      'topbar.deviceTitle': 'Click to rename this device',
      'topbar.myDevice': 'My Device',
      'topbar.qrTitle': 'QR Code & LAN Addresses',
      'topbar.qrBtn': 'QR / URL',
      'topbar.themeTitle': 'Toggle light / dark theme',
      'topbar.themeAria': 'Toggle theme',
      'topbar.aboutTitle': 'About LanBeam',
      'topbar.logoutTitle': 'Sign out of PIN session',
      'topbar.logoutAria': 'Sign out',

      'badge.readOnly': 'Read-only',
      'badge.dirPaused': 'Folder Paused',
      'badge.allowDelete': 'Delete Allowed',
      'badge.pinProtected': 'PIN Protected',

      'peers.title': 'Online Devices',
      'peers.selfSuffix': '{name} (This device)',

      'device.defaultOs': 'Device',
      'device.anonymous': 'Anonymous',
      'device.lanPeer': 'LAN device',
      'device.unknown': 'Unknown device',
      'device.renameTitle': 'Rename Device',
      'device.renameMessage': 'This name will be visible to other devices on the LAN.',
      'device.renamePlaceholder': 'e.g. Alex Laptop',

      'host.state.sharing': 'Sharing',
      'host.state.paused': 'Service Paused',
      'host.state.streamOnly': 'Stream Only',
      'host.rootDirTitle': 'Current shared root folder',
      'host.fwBtn': '⚠ Firewall Blocked · Allow',
      'host.fwBtnTitle': 'Inbound traffic appears blocked by firewall. Click to request admin permission to allow.',
      'host.pickDir': 'Change Folder',
      'host.openDir': 'Open Folder',
      'host.dirPause': 'Pause Folder',
      'host.dirResume': 'Resume Folder',
      'host.dirPauseTitle': 'Pause or resume the shared folder independently without affecting Live Stream',
      'host.pauseAll': 'Pause All',
      'host.resumeAll': 'Resume All',
      'host.pauseTitle': 'Pause or resume all LAN sharing (both Live Stream and Shared Folder)',
      'host.accessBtn': 'Activity',
      'host.accessTitle': 'View preview and download activity from remote devices',
      'host.settingsBtn': 'Settings',
      'host.openBrowserBtn': 'Open in Browser',
      'host.hideQR': 'Hide QR',
      'host.showQR': 'Show QR',
      'host.pickDirDialogTitle': 'Change Shared Folder',
      'host.pickDirDialogMessage': 'Enter the absolute path to a local folder on the host:',
      'host.pickDirDialogPlaceholder': 'e.g. D:\\Share',
      'host.pickDirDialogConfirm': 'Switch',

      'tabs.aria': 'Switch view',
      'tabs.stream': 'Stream',
      'tabs.files': 'Files',
      'pane.expandTitle': 'Expand / restore pane',

      'stream.title': 'Live Stream',
      'stream.inboxDir': 'Saved to {dir}/',
      'stream.inboxRoot': 'Saved to root',
      'stream.clearBtn': 'Clear',
      'stream.clearTitle': 'Clear message cards only; files on disk are not deleted',
      'stream.dropMask': 'Drop to send to Live Stream (files, images, or folders)',
      'stream.emptyTitle': 'Share anything across your LAN',
      'stream.emptyDesc': 'Type text or code, press Ctrl+V to paste screenshots, or drag and drop files and folders here.',
      'stream.revealTitle': 'Temporarily show original text',
      'stream.hideTitle': 'Mask sensitive text again',
      'stream.copySecretTitle': 'Copy full original text',
      'stream.copyTextTitle': 'Copy text',
      'stream.deleteCardTitle': 'Remove message card only (keeps file on disk)',
      'stream.badgeManualSecret': '🔒 Secret',
      'stream.badgeAutoSecret': '🔒 Sensitive',
      'stream.folderMeta': '{count} files · {size}',
      'stream.browse': 'Browse',
      'stream.downloadZip': 'Download ZIP',
      'stream.imageZoomTitle': '{name} ({size}) — Click to enlarge',
      'stream.clearDialogTitle': 'Clear Stream History',
      'stream.clearDialogMessage': 'This clears message cards from Live Stream only. Saved files on disk will not be deleted. Continue?',

      'composer.pickFiles': '📎 Files',
      'composer.pickFilesTitle': 'Choose any files or installers',
      'composer.pickImages': '🖼 Images',
      'composer.pickImagesTitle': 'Choose or capture images',
      'composer.pickFolder': '📁 Folder',
      'composer.pickFolderTitle': 'Choose and upload an entire folder',
      'composer.sensitive': '🔒 Secret',
      'composer.sensitiveTitle': 'Mask this message with **** on screen while keeping full text when copied',
      'composer.hint': 'Ctrl+V paste image · Enter send · Shift+Enter newline',
      'composer.placeholder': 'Type text, links, or code snippets...',
      'composer.send': 'Send',

      'files.title': 'Shared Folder',
      'files.root': 'Root',
      'files.pausedTag': 'Paused',
      'files.zeroItems': '0 items',
      'files.stats': '{dirs} folders · {files} files',
      'files.statsOneDir': '{dirs} folder · {files} files',
      'files.statsOneFile': '{dirs} folders · {files} file',
      'files.statsOneDirOneFile': '{dirs} folder · {files} file',
      'files.pauseShare': 'Pause',
      'files.resumeShare': 'Resume',
      'files.refreshTitle': 'Refresh folder',
      'files.dropMask': 'Drop to upload into the current folder',
      'files.hostPausedBanner': '⏸ Shared folder is paused for remote devices (local preview below). Live Stream remains active.',
      'files.resumeInlineBtn': 'Resume Folder Share',
      'files.breadcrumbsAria': 'Folder path',
      'files.searchPlaceholder': 'Filter current folder...',
      'files.sortAria': 'Sort order',
      'files.sort.nameAsc': 'Name ↑',
      'files.sort.nameDesc': 'Name ↓',
      'files.sort.sizeDesc': 'Size ↓',
      'files.sort.sizeAsc': 'Size ↑',
      'files.sort.timeDesc': 'Modified ↓',
      'files.sort.timeAsc': 'Modified ↑',
      'files.uploadFile': 'Upload Files',
      'files.uploadFolder': 'Upload Folder',
      'files.mkdir': 'New Folder',
      'files.zipDir': 'Download ZIP',
      'files.batchCount': '{count} selected',
      'files.batchZip': 'Download ZIP',
      'files.batchDelete': 'Delete Selected',
      'files.batchClear': 'Clear Selection',
      'files.selectAllAria': 'Select all',
      'files.colName': 'Name',
      'files.colSize': 'Size',
      'files.colTime': 'Modified',
      'files.colActions': 'Actions',
      'files.emptyTitle': 'This folder is empty',
      'files.emptyDesc': 'Drag and drop files or folders here to upload.',
      'files.remotePausedTitle': 'Shared Folder Paused by Host',
      'files.remotePausedDesc': 'Browsing, uploading, and downloading in Shared Folder are paused. You can still send text, images, files, and folders via Live Stream.',
      'files.actionZip': 'ZIP',
      'files.actionZipTitle': 'Stream folder as .zip download',
      'files.actionPreview': 'View',
      'files.actionPreviewTitle': 'Preview file',
      'files.actionDownload': 'Download',
      'files.actionDownloadTitle': 'Download file',
      'files.actionDelete': 'Delete',
      'files.actionDeleteTitle': 'Permanently delete file on host',
      'files.accessTipPreview': '{count} previews',
      'files.accessTipDownload': '{count} downloads/ZIPs',
      'files.accessTipLastPeer': 'Last: {peer}',
      'files.deleteDialogTitle': 'Confirm Permanent Deletion',
      'files.deleteSingleLabel': '"{path}"',
      'files.deleteMultiLabel': '{count} selected items',
      'files.deleteDialogMessage': 'This will permanently delete {label} from disk and cannot be undone. Continue?',
      'files.deleteDialogConfirm': 'Delete',
      'files.mkdirDialogTitle': 'New Folder',
      'files.mkdirInPath': 'Create in: {path}/',
      'files.mkdirInRoot': 'Create in shared root folder',
      'files.mkdirPlaceholder': 'Enter folder name',
      'files.mkdirConfirm': 'Create',
      'files.defaultFolderName': 'folder',
      'files.badgeFallback': 'FILE',

      'hostQr.title': 'Scan to Connect',
      'hostQr.refreshTitle': 'Refresh LAN addresses & firewall status',
      'hostQr.tip': 'Connect phone & PC to the same Wi-Fi, then scan to transfer files & messages.',
      'hostQr.pinLabel': 'Access PIN:',

      'qr.modalTitle': 'QR Code / LAN Addresses',
      'qr.curlLabel': 'Quick CLI Transfer (curl)',
      'qr.curlHello': 'Hello',
      'qr.loadFailed': 'Failed to load QR code',
      'qr.ifaceCurrent': 'current',
      'qr.ifaceLocal': 'local',
      'qr.tagVirtual': 'Virtual',
      'qr.tagVirtualShort': 'Virtual',
      'qr.tagPrimary': 'Recommended',
      'qr.fwAlertTitle': '⚠ Host firewall may be blocking LAN access',
      'qr.helpSummary': 'Cannot connect from another device? Troubleshoot',
      'qr.help1': 'Ensure both devices are on the same LAN/router and AP Isolation / Guest Wi-Fi is disabled.',
      'qr.help2Prefix': 'Windows Firewall blocks inbound traffic by default: run ',
      'qr.help2Suffix': ' on the host to allow access.',
      'qr.help3': 'If a proxy or VPN (e.g. Clash / Mihomo) is active, enable "Bypass LAN" and use the recommended physical network address above.',

      'fw.profile.public': 'Public',
      'fw.profile.private': 'Private',
      'fw.profile.domain': 'Domain',
      'fw.profile.unknown': 'current',
      'fw.reason.explicitBlock': 'An explicit inbound block rule "{rule}" ({profile} profile) overrides allow rules for this app.',
      'fw.reason.winSilentDropPort': 'Windows Firewall ({profile}) silently blocks inbound traffic with no allow rule for port {port}.',
      'fw.reason.winSilentDrop': 'Windows Firewall ({profile}) silently blocks inbound traffic with no allow rule for this app.',
      'fw.reason.winBlockInboundPort': 'Windows Firewall ({profile}) blocks inbound traffic with no allow rule for this app or port {port}.',
      'fw.reason.winBlockInbound': 'Windows Firewall ({profile}) blocks inbound traffic with no allow rule for this app.',
      'fw.reason.ufwPort': 'Linux firewall (ufw) is active without an inbound allow rule for TCP port {port}.',
      'fw.reason.ufw': 'Linux firewall (ufw) is active without an inbound allow rule.',
      'fw.reason.firewalldPort': 'Linux firewall (firewalld) is running without an allow rule for TCP port {port}.',
      'fw.reason.firewalld': 'Linux firewall (firewalld) is running without an allow rule.',
      'fw.reason.generic': 'Firewall may block LAN access. Use the Allow button above or follow the troubleshooting steps.',

      'transfer.title': 'Transfers',
      'transfer.clearDone': 'Clear Done',
      'transfer.toggleTitle': 'Collapse / expand',
      'transfer.active': 'Transferring ({count})',
      'transfer.completed': 'Transfers ({count})',
      'transfer.done': 'Done',
      'transfer.canceled': 'Canceled',
      'transfer.failed': 'Failed',

      'preview.title': 'Preview',
      'preview.prev': '← Prev',
      'preview.next': 'Next →',
      'preview.copyAll': 'Copy All',
      'preview.loading': 'Loading preview...',
      'preview.binaryTitle': 'Binary files cannot be previewed as text',
      'preview.binaryDesc': 'Click "Download" in the top right to save and open it locally.',
      'preview.truncated': 'Large file: showing first 512 KB only. Download for the complete file.',

      'settings.title': 'Server Settings',
      'settings.language': 'Interface Language',
      'settings.port': 'Listen port (switches automatically after change)',
      'settings.inbox': 'Inbox folder (empty or . saves to root)',
      'settings.pin': 'Access PIN (leave blank for open LAN access)',
      'settings.pinPlaceholder': 'Leave blank for no PIN',
      'settings.pinToggleAria': 'Show or hide PIN',
      'settings.readOnly': 'Read-only mode (block remote uploads, messages, and new folders)',
      'settings.allowDelete': 'Allow remote devices to permanently delete files',
      'settings.persist': 'Persist Live Stream history to .lanbeam/history.json',
      'settings.trayIdleAutoPause': 'Auto-pause all sharing when idle in system tray',
      'settings.trayIdleMinutes': 'Idle timeout (minutes, 1–1440, default 10)',
      'settings.save': 'Save & Apply',

      'access.title': 'File Access Activity',
      'access.summaryAll': '{total} events',
      'access.summaryFiltered': 'Showing {shown} of {total}',
      'access.filterAria': 'Filter access type',
      'access.filterAll': 'All',
      'access.filterDownload': 'Download / ZIP',
      'access.filterPreview': 'Preview',
      'access.emptyTitle': 'No remote access activity yet',
      'access.emptyFilteredTitle': 'No events match this filter',
      'access.emptyDesc': 'Previews, downloads, and ZIP downloads from remote devices appear here in real time.',
      'access.actionDownload': 'Download',
      'access.actionZip': 'ZIP',
      'access.actionPreview': 'Preview',
      'access.toastDownload': '{peer} downloaded {target}',
      'access.toastZip': '{peer} downloaded {target} as ZIP',
      'access.toastPreview': '{peer} previewed {target}',
      'access.includesPaths': 'Includes: {paths}',
      'access.pathSeparator': ', ',
      'access.sharedRoot': 'Shared root',

      'about.title': 'About',
      'about.desc': 'Ultra-lightweight, zero-dependency, offline-ready LAN messaging and file/folder sharing tool.',
      'about.privacy': '🔒 Direct LAN only · No cloud upload · Zero telemetry',
      'about.checkUpdates': 'Check Updates',
      'about.feedback': 'Report Issue',
      'about.copyInfo': 'Copy Version Info',

      'error.authRequired': 'PIN authentication required',
      'error.hostPaused': 'Host has paused LAN sharing',
      'error.dirPaused': 'Host has paused the shared folder',
      'error.invalidPin': 'Incorrect PIN. Please try again.',
      'error.readOnly': 'Server is in read-only mode',
      'error.deleteDisabled': 'File deletion is disabled on the host',
      'error.requestFailed': 'Request failed ({status})',
      'error.httpStatus': 'HTTP {status}',
      'error.networkInterrupted': 'Network connection interrupted',
      'error.zipFailed': 'ZIP download failed ({status})',

      'toast.copied': 'Copied to clipboard',
      'toast.copiedOriginal': 'Copied full original text',
      'toast.copyFailed': 'Copy failed; please copy manually',
      'toast.hostResumed': 'Host resumed LAN sharing. Reconnected automatically.',
      'toast.hostStillPaused': 'Host is still paused. Please try again later.',
      'toast.hostUnreachable': 'Cannot reach host. Continuing to wait.',
      'toast.connectFailed': 'Failed to connect: {error}',
      'toast.remoteDirPaused': 'Host paused Shared Folder (Live Stream still works)',
      'toast.remoteDirResumed': 'Host resumed Shared Folder',
      'toast.deleteFailed': 'Delete failed ({path}): {error}',
      'toast.deleteDone': 'Deleted',
      'toast.zipStarting': 'Preparing ZIP download...',
      'toast.fileUploadFailed': 'Failed to upload {name}: {error}',
      'toast.folderEmpty': 'Folder is empty',
      'toast.folderUploadDone': 'Folder "{name}" uploaded',
      'toast.folderUploadFailed': 'Folder upload failed: {error}',
      'toast.hostStatusFailed': 'Failed to load host status: {error}',
      'toast.networkRefreshed': 'Refreshed LAN addresses and firewall status',
      'toast.dirSwitched': 'Shared folder updated',
      'toast.openedInBrowser': 'Opened in default browser',
      'toast.hostDirPaused': 'Shared folder paused (Live Stream unaffected)',
      'toast.hostDirResumed': 'Shared folder resumed',
      'toast.hostAllPaused': 'Paused all LAN access',
      'toast.hostAllResumed': 'Resumed LAN sharing',
      'toast.fwAllowed': 'Firewall rule added. Devices can now connect.',
      'toast.fwStillBlocked': 'Rules updated. Check third-party security software if still blocked.',
      'toast.accessCleared': 'Access activity cleared',
      'toast.invalidPort': 'Port must be between 0 and 65535',
      'toast.invalidIdleMinutes': 'Idle timeout must be between 1 and 1440 minutes',
      'toast.portSwitched': 'Switched to port {port}. Redirecting...',
      'toast.settingsSaved': 'Settings saved and applied',
      'toast.mkdirDone': 'Folder created',
      'toast.langSwitchFailed': 'Failed to switch language: {error}',
    },
  };

  function normalizeLang(raw) {
    if (typeof raw !== 'string') return '';
    const s = raw.trim().toLowerCase().replace(/_/g, '-');
    if (!s) return '';
    if (s === 'zh' || s.startsWith('zh-')) return 'zh-CN';
    if (s === 'ja' || s === 'jp' || s.startsWith('ja-') || s.startsWith('jp-')) return 'ja';
    if (s === 'en' || s.startsWith('en-')) return 'en';
    return '';
  }

  function detectBrowserLang(navOverride) {
    const nav = navOverride || (typeof navigator !== 'undefined' ? navigator : null);
    if (!nav) return 'en';
    const candidates = [];
    if (Array.isArray(nav.languages)) {
      for (const item of nav.languages) {
        if (typeof item === 'string' && item.trim()) candidates.push(item);
      }
    }
    if (typeof nav.language === 'string' && nav.language.trim()) {
      candidates.push(nav.language);
    }
    if (typeof nav.userLanguage === 'string' && nav.userLanguage.trim()) {
      candidates.push(nav.userLanguage);
    }
    for (const tag of candidates) {
      const norm = normalizeLang(tag);
      if (norm) return norm;
    }
    return 'en';
  }

  function isDefaultTitle(title) {
    if (title === null || title === undefined) return true;
    return DEFAULT_TITLES.has(String(title).trim());
  }

  function getSavedLang() {
    try {
      if (typeof localStorage === 'undefined') return '';
      return normalizeLang(localStorage.getItem(STORAGE_KEY) || '');
    } catch {
      return '';
    }
  }

  function saveLang(lang) {
    const norm = normalizeLang(lang);
    if (!norm) return false;
    try {
      if (typeof localStorage !== 'undefined') {
        localStorage.setItem(STORAGE_KEY, norm);
        return true;
      }
    } catch {}
    return false;
  }

  function resolveInitialLang(opts = {}) {
    const hostMode = !!opts.hostMode;
    const serverLang = normalizeLang(opts.serverLang || '');
    const saved = opts.savedLang !== undefined ? normalizeLang(opts.savedLang || '') : getSavedLang();
    const browser = opts.browserLang ? (normalizeLang(opts.browserLang) || 'en') : detectBrowserLang();
    if (hostMode) {
      return serverLang || saved || browser;
    }
    return saved || browser;
  }

  let currentLang = resolveInitialLang({ hostMode: false });

  function getLang() {
    return currentLang;
  }

  function setLang(raw, opts = {}) {
    const norm = normalizeLang(raw);
    if (!norm) return currentLang;
    currentLang = norm;
    if (opts && opts.persist) {
      saveLang(norm);
    }
    return currentLang;
  }

  function getMeta(lang) {
    const norm = normalizeLang(lang) || currentLang;
    return LANG_META[norm] || LANG_META.en;
  }

  function t(key, params, langOverride) {
    const lang = (langOverride && normalizeLang(langOverride)) || currentLang;
    const dict = DICTS[lang] || DICTS.en;
    let template = Object.prototype.hasOwnProperty.call(dict, key)
      ? dict[key]
      : (Object.prototype.hasOwnProperty.call(DICTS.en, key)
        ? DICTS.en[key]
        : (Object.prototype.hasOwnProperty.call(DICTS['zh-CN'], key) ? DICTS['zh-CN'][key] : key));
    if (params && typeof params === 'object') {
      template = String(template).replace(/\{([a-zA-Z0-9_]+)\}/g, (match, name) => {
        if (Object.prototype.hasOwnProperty.call(params, name) && params[name] !== undefined && params[name] !== null) {
          return String(params[name]);
        }
        return match;
      });
    }
    return template;
  }

  function applyDOM(root) {
    const doc = root || (typeof document !== 'undefined' ? document : null);
    if (!doc || typeof doc.querySelectorAll !== 'function') return;
    if (typeof document !== 'undefined' && document.documentElement) {
      document.documentElement.lang = currentLang;
    }
    doc.querySelectorAll('[data-i18n]').forEach((node) => {
      const key = node.getAttribute('data-i18n');
      if (key) node.textContent = t(key);
    });
    doc.querySelectorAll('[data-i18n-title]').forEach((node) => {
      const key = node.getAttribute('data-i18n-title');
      if (key) node.setAttribute('title', t(key));
    });
    doc.querySelectorAll('[data-i18n-placeholder]').forEach((node) => {
      const key = node.getAttribute('data-i18n-placeholder');
      if (key) node.setAttribute('placeholder', t(key));
    });
    doc.querySelectorAll('[data-i18n-aria-label]').forEach((node) => {
      const key = node.getAttribute('data-i18n-aria-label');
      if (key) node.setAttribute('aria-label', t(key));
    });
    doc.querySelectorAll('[data-i18n-alt]').forEach((node) => {
      const key = node.getAttribute('data-i18n-alt');
      if (key) node.setAttribute('alt', t(key));
    });
  }

  return {
    STORAGE_KEY,
    SUPPORTED,
    LANG_META,
    DICTS,
    normalizeLang,
    detectBrowserLang,
    isDefaultTitle,
    getSavedLang,
    saveLang,
    resolveInitialLang,
    getLang,
    setLang,
    getMeta,
    t,
    applyDOM,
  };
});
