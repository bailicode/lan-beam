package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"

	"github.com/bailicode/lan-beam/internal/desktop"
	"github.com/bailicode/lan-beam/internal/share"
)

const appName = "LanBeam"

var appVersion = "0.1.0-pre.2"

type cliConfig struct {
	opts             share.Options
	allowFirewall    bool
	cliMode          bool
	startInTray      bool
	portable         bool
	noDeelevate      bool
	noSingleInstance bool
	showVersion      bool
	showHelp         bool
	hasRootArg       bool
	explicit         map[string]bool
}

var boolFlagNames = map[string]bool{
	"readonly":           true,
	"pause-dir":          true,
	"allow-delete":       true,
	"persist":            true,
	"https":              true,
	"open":               true,
	"no-qr":              true,
	"allow-firewall":     true,
	"cli":                true,
	"tray":               true,
	"portable":           true,
	"no-deelevate":       true,
	"no-single-instance": true,
	"debug":              true,
	"d":                  true,
	"version":            true,
	"v":                  true,
	"help":               true,
	"h":                  true,
}

// reorderFlagsAndPositional moves flags before positional arguments so both
// `lanbeam ./dir -p 7010` and `lanbeam -p 7010 ./dir` work with stdlib flag.
func reorderFlagsAndPositional(args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			flags = append(flags, arg)
			if strings.Contains(arg, "=") {
				continue
			}
			name := strings.TrimLeft(arg, "-")
			if !boolFlagNames[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}

func parseCLIArgs(args []string, out io.Writer) (cliConfig, error) {
	cfg := cliConfig{explicit: make(map[string]bool)}
	fs := flag.NewFlagSet("LanBeam", flag.ContinueOnError)
	fs.SetOutput(out)

	fs.IntVar(&cfg.opts.Port, "port", share.DefaultPort, "监听端口（被占用自动顺延，连续 3 次仍占用则随机分配，0 为随机端口）")
	fs.IntVar(&cfg.opts.Port, "p", share.DefaultPort, "监听端口（同 --port）")
	fs.StringVar(&cfg.opts.Host, "host", share.DefaultHost, "绑定监听地址（默认 lan：自动绑定本机局域网私有 IP 与 127.0.0.1，严禁通配或公网地址）")
	fs.StringVar(&cfg.opts.InboxDir, "inbox", "received", "实时流上传文件保存子目录（设为 . 表示存根目录）")
	fs.StringVar(&cfg.opts.PIN, "pin", "", "可选访问口令（留空则免密直连）")
	fs.BoolVar(&cfg.opts.ReadOnly, "readonly", false, "只读模式（禁止发消息、上传、新建目录与删除）")
	fs.BoolVar(&cfg.opts.DirPaused, "pause-dir", false, "启动时暂停共享目录，仅开放实时收发流")
	fs.BoolVar(&cfg.opts.AllowDelete, "allow-delete", false, "允许 Web 端物理删除宿主机共享目录内文件")
	fs.BoolVar(&cfg.opts.Persist, "persist", false, "将实时消息流历史持久化到 .lanbeam/history.json")
	fs.BoolVar(&cfg.opts.HTTPS, "https", false, "启用局域网 HTTPS 加密传输（自动生成本地根 CA 或配合自定义证书）")
	fs.StringVar(&cfg.opts.TLSCertFile, "tls-cert", "", "自定义 TLS 证书路径（PEM 格式，须与 --tls-key 成对使用）")
	fs.StringVar(&cfg.opts.TLSKeyFile, "tls-key", "", "自定义 TLS 私钥路径（PEM 格式，须与 --tls-cert 成对使用）")
	fs.StringVar(&cfg.opts.Title, "title", "", "自定义网页标题（默认 LanBeam · 局域网快传）")
	fs.BoolVar(&cfg.opts.OpenBrowser, "open", false, "CLI 模式下启动后自动打开本机默认浏览器")
	fs.BoolVar(&cfg.opts.NoQR, "no-qr", false, "CLI 模式下不在终端打印二维码")
	fs.BoolVar(&cfg.allowFirewall, "allow-firewall", false, "检测到 Windows 防火墙拦截时自动弹窗申请管理员权限一键放行")
	fs.BoolVar(&cfg.cliMode, "cli", false, "以纯命令行模式运行（不打开桌面窗口或托盘）")
	fs.BoolVar(&cfg.startInTray, "tray", false, "桌面模式下启动后直接驻留系统托盘")
	fs.BoolVar(&cfg.portable, "portable", false, "便携模式：将配置与缓存保存在程序同级 data/ 目录")
	fs.BoolVar(&cfg.noDeelevate, "no-deelevate", false, "禁用桌面端管理员权限自动降权重启")
	fs.BoolVar(&cfg.noSingleInstance, "no-single-instance", false, "禁用桌面单实例互斥检查")
	fs.BoolVar(&cfg.opts.Debug, "debug", false, "打印 HTTP 访问日志")
	fs.BoolVar(&cfg.opts.Debug, "d", false, "打印 HTTP 访问日志（同 --debug）")
	fs.BoolVar(&cfg.showVersion, "version", false, "打印版本号并退出")
	fs.BoolVar(&cfg.showVersion, "v", false, "打印版本号并退出（同 --version）")

	fs.Usage = func() {
		fmt.Fprintf(out, "%s v%s - 极轻零依赖的局域网消息与文件/目录双向收发工具\n\n", appName, appVersion)
		fmt.Fprintln(out, "用法:")
		fmt.Fprintln(out, "  LanBeam                  # 默认启动极轻桌面端（托盘 + 窗口 + 兼容浏览器）")
		fmt.Fprintln(out, "  LanBeam --cli [dir] [flags]")
		fmt.Fprintln(out, "\n示例:")
		fmt.Fprintln(out, "  LanBeam ./files")
		fmt.Fprintln(out, "  LanBeam --tray")
		fmt.Fprintln(out, "  LanBeam --portable")
		fmt.Fprintln(out, "  LanBeam --cli ./files -p 7010 --pin 1234")
		fmt.Fprintln(out, "  LanBeam --cli --allow-firewall")
		fmt.Fprintln(out, "\n选项:")
		fs.PrintDefaults()
	}

	reordered := reorderFlagsAndPositional(args)
	if err := fs.Parse(reordered); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			cfg.showHelp = true
			return cfg, nil
		}
		return cfg, err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "p" {
			cfg.explicit["port"] = true
			return
		}
		cfg.explicit[f.Name] = true
	})

	rest := fs.Args()
	if len(rest) > 1 {
		return cfg, fmt.Errorf("最多只能指定 1 个共享目录，当前收到 %d 个: %v", len(rest), rest)
	}
	cfg.opts.RootDir = "."
	if len(rest) == 1 {
		cfg.opts.RootDir = rest[0]
		cfg.hasRootArg = true
	}
	cfg.opts.Version = appVersion
	return cfg, nil
}

func mergeDesktopPrefs(cfg cliConfig, prefs desktop.Preferences) share.Options {
	opts := cfg.opts
	if !cfg.hasRootArg {
		opts.RootDir = desktop.ResolveFallbackRootDir(prefs.RootDir)
	}
	if !cfg.explicit["port"] && prefs.Port > 0 && prefs.Port <= 65535 {
		if !(prefs.ConfigVersion < desktop.CurrentConfigVersion && prefs.Port == desktop.LegacyDefaultPort) {
			opts.Port = prefs.Port
		}
	}
	if !cfg.explicit["inbox"] && prefs.InboxDir != "" {
		opts.InboxDir = prefs.InboxDir
	}
	if !cfg.explicit["pin"] && prefs.PIN != "" {
		opts.PIN = prefs.PIN
	}
	if !cfg.explicit["readonly"] && prefs.ReadOnly {
		opts.ReadOnly = true
	}
	if !cfg.explicit["pause-dir"] && !cfg.hasRootArg && prefs.DirPaused {
		opts.DirPaused = true
	}
	if !cfg.explicit["allow-delete"] && prefs.AllowDelete {
		opts.AllowDelete = true
	}
	if !cfg.explicit["persist"] && prefs.Persist {
		opts.Persist = true
	}
	if prefs.TrayIdleAutoPauseDisabled {
		opts.TrayIdleAutoPauseDisabled = true
	}
	if prefs.TrayIdleMinutes >= share.MinTrayIdlePauseMinutes && prefs.TrayIdleMinutes <= share.MaxTrayIdlePauseMinutes {
		opts.TrayIdleMinutes = prefs.TrayIdleMinutes
	}
	if !cfg.explicit["title"] && prefs.Title != "" && prefs.Title != "百里工具箱-共享" {
		opts.Title = prefs.Title
	}
	if !cfg.explicit["https"] && prefs.HTTPS {
		opts.HTTPS = true
	}
	if !cfg.explicit["tls-cert"] && prefs.TLSCertFile != "" {
		opts.TLSCertFile = prefs.TLSCertFile
	}
	if !cfg.explicit["tls-key"] && prefs.TLSKeyFile != "" {
		opts.TLSKeyFile = prefs.TLSKeyFile
	}
	opts.AutoUpdateDisabled = prefs.AutoUpdateDisabled
	opts.SkippedUpdateVersion = prefs.SkippedUpdateVersion
	opts.LastUpdateCheckAt = prefs.LastUpdateCheckAt
	opts.UpdateCheckDay = prefs.UpdateCheckDay
	opts.UpdateCheckCountToday = prefs.UpdateCheckCountToday
	return opts
}

func tuneRuntimeMemory() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(25)
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(32 << 20)
	}
}

func main() {
	tuneRuntimeMemory()
	cfg, err := parseCLIArgs(os.Args[1:], os.Stderr)
	if err != nil {
		desktop.AttachParentConsole()
		fmt.Fprintf(os.Stderr, "lanbeam 参数错误: %v\n", err)
		os.Exit(1)
	}
	if cfg.showHelp {
		desktop.AttachParentConsole()
		return
	}
	if cfg.showVersion {
		desktop.AttachParentConsole()
		fmt.Printf("%s v%s\n", appName, appVersion)
		return
	}
	if cfg.cliMode {
		desktop.AttachParentConsole()
		runCLI(cfg)
		return
	}
	runDesktop(cfg)
}

func runDesktop(cfg cliConfig) {
	if desktop.EnsureStandardUserForDesktop(cfg.noDeelevate, os.Args[1:]) {
		return
	}
	var guard *desktop.SingleInstanceGuard
	if !cfg.noSingleInstance && !cfg.explicit["port"] {
		var alreadyRunning bool
		guard, alreadyRunning = desktop.AcquireSingleInstance()
		if alreadyRunning {
			return
		}
	}
	defer func() {
		if guard != nil {
			guard.Release()
		}
	}()

	storage := desktop.ResolveStoragePaths(cfg.portable)
	prefsPath := storage.PrefsPath
	prefs := desktop.LoadPreferences(prefsPath)
	if !cfg.explicit["port"] && prefs.ConfigVersion < desktop.CurrentConfigVersion && prefs.Port == desktop.LegacyDefaultPort {
		_ = desktop.UpdatePreferences(prefsPath, func(p *desktop.Preferences) {
			if p.ConfigVersion < desktop.CurrentConfigVersion && p.Port == desktop.LegacyDefaultPort {
				p.Port = share.DefaultPort
				p.ConfigVersion = desktop.CurrentConfigVersion
			}
		})
		prefs.Port = share.DefaultPort
		prefs.ConfigVersion = desktop.CurrentConfigVersion
	}
	opts := mergeDesktopPrefs(cfg, prefs)
	opts.TLSDir = storage.TLSDir
	opts.Portable = storage.Portable
	if storage.WebViewDataDir != "" {
		opts.UpdateCacheDir = filepath.Join(filepath.Dir(storage.WebViewDataDir), "updates")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var mgr *share.Manager
	var releaseOnce sync.Once
	releaseResources := func() {
		releaseOnce.Do(func() {
			if mgr != nil {
				mgr.Close()
			}
			if guard != nil {
				guard.Release()
			}
		})
	}

	actions := share.HostActions{
		PickFolder: desktop.PickFolder,
		OpenFolder: desktop.OpenFolder,
		OnConfigChanged: func(next share.Options) {
			_ = desktop.UpdatePreferences(prefsPath, func(p *desktop.Preferences) {
				p.ApplyOptions(next)
			})
		},
		InstallUpdate: func(req share.UpdateInstallRequest) error {
			return desktop.InstallDownloadedUpdate(req, os.Args[1:], releaseResources, stop)
		},
	}

	var err error
	mgr, err = share.NewManager(opts, true, actions)
	if err != nil {
		desktop.AttachParentConsole()
		fmt.Fprintf(os.Stderr, "lanbeam init error: %v\n", err)
		os.Exit(1)
	}

	st, err := mgr.Start(ctx)
	if err != nil {
		desktop.AttachParentConsole()
		fmt.Fprintf(os.Stderr, "lanbeam start error: %v\n", err)
		os.Exit(1)
	}
	defer mgr.Close()

	if cfg.allowFirewall && st.Firewall.Blocked && runtime.GOOS == "windows" {
		_, _ = mgr.AllowFirewall()
	}
	desktop.TrimOwnMemory()

	runErr := desktop.Run(ctx, desktop.RunOptions{
		Manager:            mgr,
		StartInTray:        cfg.startInTray,
		AppTitle:           "LanBeam · 局域网快传",
		WebViewDataDir:     storage.WebViewDataDir,
		Portable:           storage.Portable,
		InitialWindowState: prefs.WindowState(),
		OnWindowStateChanged: func(ws desktop.WindowState) {
			_ = desktop.UpdatePreferences(prefsPath, func(p *desktop.Preferences) {
				p.ApplyWindowState(ws)
			})
		},
		RestartArgs:   os.Args[1:],
		BeforeRestart: releaseResources,
	})
	if errors.Is(runErr, desktop.ErrRestartRequested) {
		releaseResources()
		if err := desktop.RelaunchSelf(os.Args[1:], true); err != nil {
			desktop.AttachParentConsole()
			fmt.Fprintf(os.Stderr, "lanbeam auto-restart error: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if runErr != nil {
		os.Exit(1)
	}
}

func runCLI(cfg cliConfig) {
	srv, err := share.NewServer(cfg.opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lanbeam init error: %v\n", err)
		os.Exit(1)
	}
	norm := srv.Options()

	res, err := share.ListenLANWithFallback(norm.Host, norm.Port, share.DefaultPortFallbackAttempts, norm.Host == share.DefaultHost)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lanbeam listen error: %v\n", err)
		os.Exit(1)
	}
	actualPort := res.Port
	ln := res.Listener()
	if norm.Port != 0 && actualPort != norm.Port {
		fmt.Printf("提示: 端口 %d 已被占用，已自动切换至端口 %d\n", norm.Port, actualPort)
	}

	urls := res.URLs
	if norm.HTTPS {
		urls = share.ApplyURLScheme(urls, true)
	}
	primaryURL := urls[0].URL

	printBanner(norm, actualPort, urls, res.BoundAddrs(), res.HasLoopback())
	fw := handleFirewallCheck(norm.Host, actualPort, cfg.allowFirewall)
	srv.SetFirewallReport(fw)

	if !norm.NoQR {
		if qr, qrErr := share.EncodeQR(primaryURL); qrErr == nil {
			fmt.Printf("\n手机扫码直连 (%s):\n", primaryURL)
			fmt.Print(qr.RenderTerminal(isTerminal(os.Stdout)))
		}
	}

	if norm.OpenBrowser {
		_ = share.OpenBrowser(primaryURL)
	}

	fmt.Println("\n按 Ctrl+C 停止服务...")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Serve(ctx, ln, urls); err != nil {
		fmt.Fprintf(os.Stderr, "lanbeam server error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("%s 已停止。\n", appName)
}

func printBanner(opts share.Options, port int, urls []share.AddressInfo, boundAddrs []string, hasLoopback bool) {
	modes := make([]string, 0, 4)
	if opts.ReadOnly {
		modes = append(modes, "只读模式")
	} else {
		modes = append(modes, "双向收发")
	}
	if opts.DirPaused {
		modes = append(modes, "共享目录已暂停")
	}
	if opts.AllowDelete {
		modes = append(modes, "允许删除磁盘文件")
	} else {
		modes = append(modes, "禁止删磁盘文件")
	}
	if opts.PIN != "" {
		modes = append(modes, "已启用 PIN 口令")
	} else {
		modes = append(modes, "免密直连")
	}
	if opts.Persist {
		modes = append(modes, "消息持久化")
	} else {
		modes = append(modes, "消息仅存内存")
	}
	if opts.HTTPS {
		modes = append(modes, "HTTPS 加密")
	}

	inboxDisplay := opts.InboxDir
	if inboxDisplay == "" {
		inboxDisplay = ". (共享根目录)"
	} else {
		inboxDisplay += "/ (按需创建)"
	}

	fmt.Println("=====================================================")
	fmt.Printf("  %s v%s  -  局域网消息与文件综合收发\n", appName, opts.Version)
	fmt.Println("=====================================================")
	fmt.Printf("  共享目录 : %s\n", opts.RootDir)
	fmt.Printf("  收件目录 : %s\n", inboxDisplay)
	fmt.Printf("  运行模式 : %s\n", strings.Join(modes, " · "))
	if len(boundAddrs) > 0 {
		fmt.Printf("  监听绑定 : %s\n", strings.Join(boundAddrs, ", "))
	}
	fmt.Println("  访问地址 :")
	for _, u := range urls {
		tags := make([]string, 0, 2)
		if u.Primary {
			tags = append(tags, "推荐")
		}
		if u.Virtual {
			tags = append(tags, "虚拟网卡")
		}
		suffix := ""
		if len(tags) > 0 {
			suffix = " [" + strings.Join(tags, ", ") + "]"
		}
		fmt.Printf("    %s  (%s)%s\n", u.URL, u.Interface, suffix)
	}
	if hasLoopback && len(urls) > 0 && urls[0].IP != "127.0.0.1" {
		fmt.Printf("    http://127.0.0.1:%d  (本机)\n", port)
	}

	primary := urls[0].URL
	pinHeader := ""
	if opts.PIN != "" {
		pinHeader = ` -H "X-LanBeam-Pin: <PIN>"`
	}
	tlsFlag := ""
	if opts.HTTPS {
		tlsFlag = " -k"
	}
	fmt.Println("  curl 示例:")
	fmt.Printf("    发消息 : curl%s%s -d \"hello\" %s/api/messages\n", tlsFlag, pinHeader, primary)
	fmt.Printf("    传文件 : curl%s%s -F \"file=@app.exe\" %s/api/upload\n", tlsFlag, pinHeader, primary)
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return (info.Mode() & os.ModeCharDevice) != 0
}

func printFirewallWarning(fw share.FirewallReport) {
	fmt.Println()
	fmt.Println("[!] 防火墙拦截预警:")
	fmt.Printf("    %s\n", fw.Reason)
	if len(fw.FixCommands) > 0 {
		fmt.Println("    手动放行命令:")
		for _, cmdLine := range fw.FixCommands {
			fmt.Printf("      %s\n", cmdLine)
		}
	}
}

func handleFirewallCheck(host string, port int, autoAllow bool) share.FirewallReport {
	if isLoopbackHost(host) {
		return share.FirewallReport{}
	}
	exePath, _ := os.Executable()
	fw := share.DiagnoseLANFirewall(exePath, port)
	if !fw.Blocked {
		return fw
	}

	printFirewallWarning(fw)

	if runtime.GOOS == "windows" {
		shouldApply := autoAllow
		if !shouldApply && isTerminal(os.Stdin) && isTerminal(os.Stdout) {
			fmt.Print("    是否立即弹出管理员授权框 (UAC) 一键放行当前程序？[y/N]: ")
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			ans := strings.ToLower(strings.TrimSpace(line))
			if ans == "y" || ans == "yes" {
				shouldApply = true
			}
		}
		if shouldApply {
			fmt.Println("    正在请求 Windows 管理员授权 (UAC) 放行防火墙...")
			if err := share.ApplyFirewallAllow(exePath, port, fw); err != nil {
				fmt.Printf("    [!] 自动放行未完成: %v\n", err)
				return fw
			}
			fw = share.DiagnoseLANFirewall(exePath, port)
			if !fw.Blocked {
				fmt.Println("    [OK] 防火墙放行成功，局域网设备现在可直接访问。")
			} else {
				fmt.Println("    [!] 规则已写入，但防火墙自检仍提示可能受限，请核对上述手动命令。")
			}
		} else {
			fmt.Println("    提示: 下次可直接附加 --allow-firewall 参数自动弹窗一键放行。")
		}
	}

	return fw
}
