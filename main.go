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
	"github.com/bailicode/lan-beam/internal/i18n"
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
	sawDoubleDash := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			sawDoubleDash = true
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
	if sawDoubleDash {
		flags = append(flags, "--")
	}
	return append(flags, positional...)
}

func normalizeLangFlag(raw, msgLang string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "auto") {
		return "", nil
	}
	if norm, ok := i18n.Normalize(s); ok {
		return norm, nil
	}
	return "", fmt.Errorf("%s", i18n.T(msgLang, "cli.err.invalid_lang", raw))
}

// prescanLangArg scans args for --lang / -lang (both "--lang ja" and "--lang=ja",
// stopping at "--") before creating flag.FlagSet so --help prints localized text.
func prescanLangArg(args []string) (string, error) {
	resolved := ""
	msgLang := func() string {
		if resolved != "" {
			return resolved
		}
		return i18n.DetectOSLanguage()
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") || len(arg) == 1 {
			continue
		}
		trimmed := strings.TrimPrefix(arg, "--")
		if trimmed == arg {
			trimmed = strings.TrimPrefix(arg, "-")
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "-") {
			continue
		}
		if name, val, hasEq := strings.Cut(trimmed, "="); hasEq {
			if name == "lang" {
				norm, err := normalizeLangFlag(val, msgLang())
				if err != nil {
					return "", err
				}
				resolved = norm
			}
			continue
		}
		if trimmed == "lang" {
			if i+1 >= len(args) {
				return "", fmt.Errorf("%s", i18n.T(msgLang(), "cli.err.missing_lang_value", arg))
			}
			i++
			norm, err := normalizeLangFlag(args[i], msgLang())
			if err != nil {
				return "", err
			}
			resolved = norm
			continue
		}
		if !boolFlagNames[trimmed] && i+1 < len(args) {
			i++
		}
	}
	return resolved, nil
}

func parseCLIArgs(args []string, out io.Writer) (cliConfig, error) {
	cfg := cliConfig{explicit: make(map[string]bool)}
	preLang, err := prescanLangArg(args)
	if err != nil {
		return cfg, err
	}
	cfg.opts.Language = preLang
	helpLang := i18n.Resolve(preLang)

	fs := flag.NewFlagSet("LanBeam", flag.ContinueOnError)
	fs.SetOutput(out)

	fs.IntVar(&cfg.opts.Port, "port", share.DefaultPort, i18n.T(helpLang, "cli.flag.port"))
	fs.IntVar(&cfg.opts.Port, "p", share.DefaultPort, i18n.T(helpLang, "cli.flag.p"))
	fs.StringVar(&cfg.opts.Host, "host", share.DefaultHost, i18n.T(helpLang, "cli.flag.host"))
	fs.StringVar(&cfg.opts.InboxDir, "inbox", "received", i18n.T(helpLang, "cli.flag.inbox"))
	fs.StringVar(&cfg.opts.PIN, "pin", "", i18n.T(helpLang, "cli.flag.pin"))
	fs.BoolVar(&cfg.opts.ReadOnly, "readonly", false, i18n.T(helpLang, "cli.flag.readonly"))
	fs.BoolVar(&cfg.opts.DirPaused, "pause-dir", false, i18n.T(helpLang, "cli.flag.pause_dir"))
	fs.BoolVar(&cfg.opts.AllowDelete, "allow-delete", false, i18n.T(helpLang, "cli.flag.allow_delete"))
	fs.BoolVar(&cfg.opts.Persist, "persist", false, i18n.T(helpLang, "cli.flag.persist"))
	fs.BoolVar(&cfg.opts.ShowSenderIP, "show-ip", false, i18n.T(helpLang, "cli.flag.show_ip"))
	fs.BoolVar(&cfg.opts.HTTPS, "https", false, i18n.T(helpLang, "cli.flag.https"))
	fs.StringVar(&cfg.opts.TLSCertFile, "tls-cert", "", i18n.T(helpLang, "cli.flag.tls_cert"))
	fs.StringVar(&cfg.opts.TLSKeyFile, "tls-key", "", i18n.T(helpLang, "cli.flag.tls_key"))
	fs.StringVar(&cfg.opts.Title, "title", "", i18n.T(helpLang, "cli.flag.title"))
	fs.StringVar(&cfg.opts.Language, "lang", "", i18n.T(helpLang, "cli.flag.lang"))
	fs.BoolVar(&cfg.opts.OpenBrowser, "open", false, i18n.T(helpLang, "cli.flag.open"))
	fs.BoolVar(&cfg.opts.NoQR, "no-qr", false, i18n.T(helpLang, "cli.flag.no_qr"))
	fs.BoolVar(&cfg.allowFirewall, "allow-firewall", false, i18n.T(helpLang, "cli.flag.allow_firewall"))
	fs.BoolVar(&cfg.cliMode, "cli", false, i18n.T(helpLang, "cli.flag.cli"))
	fs.BoolVar(&cfg.startInTray, "tray", false, i18n.T(helpLang, "cli.flag.tray"))
	fs.BoolVar(&cfg.portable, "portable", false, i18n.T(helpLang, "cli.flag.portable"))
	fs.BoolVar(&cfg.noDeelevate, "no-deelevate", false, i18n.T(helpLang, "cli.flag.no_deelevate"))
	fs.BoolVar(&cfg.noSingleInstance, "no-single-instance", false, i18n.T(helpLang, "cli.flag.no_single_instance"))
	fs.BoolVar(&cfg.opts.Debug, "debug", false, i18n.T(helpLang, "cli.flag.debug"))
	fs.BoolVar(&cfg.opts.Debug, "d", false, i18n.T(helpLang, "cli.flag.d"))
	fs.BoolVar(&cfg.showVersion, "version", false, i18n.T(helpLang, "cli.flag.version"))
	fs.BoolVar(&cfg.showVersion, "v", false, i18n.T(helpLang, "cli.flag.v"))
	fs.BoolVar(&cfg.showHelp, "help", false, i18n.T(helpLang, "cli.flag.help"))
	fs.BoolVar(&cfg.showHelp, "h", false, i18n.T(helpLang, "cli.flag.help"))

	fs.Usage = func() {
		fmt.Fprintf(out, "%s\n\n", i18n.T(helpLang, "cli.usage.header", appName, appVersion))
		fmt.Fprintf(out, "%s\n\n", i18n.T(helpLang, "cli.usage.repo_line", "https://github.com/bailicode/lan-beam"))
		fmt.Fprintln(out, i18n.T(helpLang, "cli.usage.section_usage"))
		fmt.Fprintln(out, i18n.T(helpLang, "cli.usage.desktop_line"))
		fmt.Fprintln(out, i18n.T(helpLang, "cli.usage.cli_line"))
		fmt.Fprintln(out, i18n.T(helpLang, "cli.usage.dir_line"))
		fmt.Fprintf(out, "\n%s\n", i18n.T(helpLang, "cli.usage.section_examples"))
		fmt.Fprintln(out, "  LanBeam ./files")
		fmt.Fprintln(out, "  LanBeam --tray")
		fmt.Fprintln(out, "  LanBeam --portable")
		fmt.Fprintln(out, "  LanBeam --lang en")
		fmt.Fprintln(out, "  LanBeam --cli ./files -p 7010 --pin 1234")
		fmt.Fprintln(out, "  LanBeam --cli --allow-firewall")
		fmt.Fprintf(out, "\n%s\n", i18n.T(helpLang, "cli.usage.section_options"))
		fs.PrintDefaults()
	}

	// `LanBeam help` (and `LanBeam help --lang en`) prints the same localized help.
	if len(args) > 0 && strings.EqualFold(args[0], "help") {
		fs.Usage()
		cfg.showHelp = true
		return cfg, nil
	}

	reordered := reorderFlagsAndPositional(args)
	if err := fs.Parse(reordered); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fs.Usage()
			cfg.showHelp = true
			return cfg, nil
		}
		return cfg, err
	}
	if cfg.showHelp {
		fs.Usage()
		return cfg, nil
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "p" {
			cfg.explicit["port"] = true
			return
		}
		cfg.explicit[f.Name] = true
	})

	normLang, err := normalizeLangFlag(cfg.opts.Language, helpLang)
	if err != nil {
		return cfg, err
	}
	cfg.opts.Language = normLang

	rest := fs.Args()
	if len(rest) > 1 {
		return cfg, fmt.Errorf("%s", i18n.T(helpLang, "cli.err.too_many_dirs", len(rest), rest))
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
	return mergeDesktopPrefsWithStorage(cfg, prefs, desktop.DefaultDataDir())
}

func mergeDesktopPrefsWithStorage(cfg cliConfig, prefs desktop.Preferences, dataDir string) share.Options {
	opts := cfg.opts
	// Default desktop startup shares no directory: stream files and history live
	// in an app-private data dir, and directory sharing requires an explicit opt-in.
	opts.StorageRoot = dataDir
	if cfg.hasRootArg {
		opts.RootDir = cfg.opts.RootDir
		opts.NoDirShare = false
	} else if prefs.DirShared && prefs.RootDir != "" {
		if info, err := os.Stat(prefs.RootDir); err == nil && info.IsDir() {
			opts.RootDir = prefs.RootDir
			opts.NoDirShare = false
		} else {
			opts.RootDir = dataDir
			opts.NoDirShare = true
		}
	} else {
		opts.RootDir = dataDir
		opts.NoDirShare = true
	}
	if !cfg.explicit["port"] && prefs.Port > 0 && prefs.Port <= 65535 {
		if !(prefs.ConfigVersion < desktop.CurrentConfigVersion && prefs.Port == desktop.LegacyDefaultPort) {
			opts.Port = prefs.Port
		}
	}
	if !cfg.explicit["inbox"] && prefs.InboxDir != "" {
		opts.InboxDir = prefs.InboxDir
	}
	opts.InboxCleanupDisabled = prefs.InboxCleanupDisabled
	if prefs.InboxMaxMB >= share.MinInboxMaxMB && prefs.InboxMaxMB <= share.MaxInboxMaxMB {
		opts.InboxMaxMB = prefs.InboxMaxMB
	}
	if prefs.InboxRetainDays >= share.MinInboxRetainDays && prefs.InboxRetainDays <= share.MaxInboxRetainDays {
		opts.InboxRetainDays = prefs.InboxRetainDays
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
	if !cfg.explicit["show-ip"] && prefs.ShowSenderIP {
		opts.ShowSenderIP = true
	}
	if prefs.TrayIdleAutoPauseDisabled {
		opts.TrayIdleAutoPauseDisabled = true
	}
	if prefs.TrayIdleMinutes >= share.MinTrayIdlePauseMinutes && prefs.TrayIdleMinutes <= share.MaxTrayIdlePauseMinutes {
		opts.TrayIdleMinutes = prefs.TrayIdleMinutes
	}
	if !cfg.explicit["title"] && !i18n.IsDefaultTitle(prefs.Title) {
		opts.Title = prefs.Title
	}
	if !cfg.explicit["lang"] && prefs.Language != "" {
		if norm, ok := i18n.Normalize(prefs.Language); ok {
			opts.Language = norm
		}
	}
	if opts.Language == "" {
		opts.Language = i18n.DetectOSLanguage()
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
	opts.NetworkDecisions = share.NormalizeNetworkDecisions(prefs.NetworkDecisions)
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

func wantsConsole(args []string) bool {
	for _, arg := range args {
		switch strings.ToLower(arg) {
		case "-h", "--help", "-help", "help", "-v", "--version", "-version", "--cli", "-cli":
			return true
		}
	}
	return false
}

func main() {
	tuneRuntimeMemory()
	// Attach/allocate console before parsing args so `-h` / `--help` / `help` and
	// errors are visible from a Windows GUI executable, while preserving redirection.
	if wantsConsole(os.Args[1:]) {
		desktop.EnsureConsoleForCLI()
	} else {
		desktop.AttachParentConsole()
	}
	cfg, err := parseCLIArgs(os.Args[1:], os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", i18n.T(cfg.opts.EffectiveLanguage(), "cli.err.args", err))
		os.Exit(1)
	}
	if cfg.showHelp {
		return
	}
	if cfg.showVersion {
		fmt.Printf("%s v%s\n", appName, appVersion)
		return
	}
	if cfg.cliMode {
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
	opts := mergeDesktopPrefsWithStorage(cfg, prefs, storage.DataDir)
	if opts.StorageRoot != "" {
		if err := os.MkdirAll(opts.StorageRoot, 0o755); err != nil {
			desktop.AttachParentConsole()
			fmt.Fprintf(os.Stderr, "%s\n", i18n.T(opts.EffectiveLanguage(), "cli.err.init", err))
			os.Exit(1)
		}
	}
	lang := opts.EffectiveLanguage()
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
		fmt.Fprintf(os.Stderr, "%s\n", i18n.T(lang, "cli.err.init", err))
		os.Exit(1)
	}

	st, err := mgr.Start(ctx)
	if err != nil {
		desktop.AttachParentConsole()
		fmt.Fprintf(os.Stderr, "%s\n", i18n.T(lang, "cli.err.start", err))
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
		AppTitle:           i18n.ResolveTitle(opts.Title, lang),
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
		restartLang := i18n.Resolve(mgr.Status().Language)
		releaseResources()
		if err := desktop.RelaunchSelf(os.Args[1:], true); err != nil {
			desktop.AttachParentConsole()
			fmt.Fprintf(os.Stderr, "%s\n", i18n.T(restartLang, "cli.err.auto_restart", err))
			os.Exit(1)
		}
		return
	}
	if runErr != nil {
		os.Exit(1)
	}
}

func runCLI(cfg cliConfig) {
	opts := cfg.opts
	lang := opts.EffectiveLanguage()
	opts.Title = i18n.ResolveTitle(opts.Title, lang)

	srv, err := share.NewServer(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", i18n.T(lang, "cli.err.init", err))
		os.Exit(1)
	}
	norm := srv.Options()
	lang = norm.EffectiveLanguage()

	res, err := share.ListenLANWithFallback(norm.Host, norm.Port, share.DefaultPortFallbackAttempts, norm.Host == share.DefaultHost)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", i18n.T(lang, "cli.err.listen", err))
		os.Exit(1)
	}
	actualPort := res.Port
	ln := res.Listener()
	if norm.Port != 0 && actualPort != norm.Port {
		fmt.Println(i18n.T(lang, "cli.msg.port_fallback", norm.Port, actualPort))
	}

	urls := res.URLs
	if norm.HTTPS {
		urls = share.ApplyURLScheme(urls, true)
	}
	primaryURL := urls[0].URL

	printBanner(os.Stdout, norm, actualPort, urls, res.BoundAddrs(), res.HasLoopback())
	fw := handleFirewallCheck(norm.Host, actualPort, cfg.allowFirewall, lang)
	srv.SetFirewallReport(fw)

	if !norm.NoQR {
		if qr, qrErr := share.EncodeQR(primaryURL); qrErr == nil {
			fmt.Printf("\n%s\n", i18n.T(lang, "cli.msg.qr_header", primaryURL))
			fmt.Print(qr.RenderTerminal(isTerminal(os.Stdout)))
		}
	}

	if norm.OpenBrowser {
		_ = share.OpenBrowser(primaryURL)
	}

	fmt.Printf("\n%s\n", i18n.T(lang, "cli.msg.press_ctrl_c"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Serve(ctx, ln, urls); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", i18n.T(lang, "cli.err.server", err))
		os.Exit(1)
	}
	fmt.Println(i18n.T(lang, "cli.msg.stopped", appName))
}

func printBanner(out io.Writer, opts share.Options, port int, urls []share.AddressInfo, boundAddrs []string, hasLoopback bool) {
	lang := opts.EffectiveLanguage()
	title := i18n.ResolveTitle(opts.Title, lang)

	modes := make([]string, 0, 6)
	if opts.ReadOnly {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.readonly"))
	} else {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.readwrite"))
	}
	if opts.DirPaused {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.dir_paused"))
	}
	if opts.AllowDelete {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.allow_delete"))
	} else {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.no_delete"))
	}
	if opts.PIN != "" {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.pin_enabled"))
	} else {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.no_pin"))
	}
	if opts.Persist {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.persist"))
	} else {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.memory_only"))
	}
	if opts.HTTPS {
		modes = append(modes, i18n.T(lang, "cli.banner.mode.https"))
	}

	inboxDisplay := i18n.T(lang, "cli.banner.inbox_root")
	if opts.InboxDir != "" {
		inboxDisplay = i18n.T(lang, "cli.banner.inbox_on_demand", opts.InboxDir)
	}

	fmt.Fprintln(out, "=====================================================")
	fmt.Fprintf(out, "  %s  (v%s) - %s\n", title, opts.Version, i18n.T(lang, "cli.banner.subtitle"))
	fmt.Fprintln(out, "=====================================================")
	fmt.Fprintln(out, i18n.T(lang, "cli.banner.root_dir", opts.RootDir))
	fmt.Fprintln(out, i18n.T(lang, "cli.banner.inbox_dir", inboxDisplay))
	fmt.Fprintln(out, i18n.T(lang, "cli.banner.run_mode", strings.Join(modes, " · ")))
	if len(boundAddrs) > 0 {
		fmt.Fprintln(out, i18n.T(lang, "cli.banner.bound_addrs", strings.Join(boundAddrs, ", ")))
	}
	fmt.Fprintln(out, i18n.T(lang, "cli.banner.access_urls"))
	for _, u := range urls {
		tags := make([]string, 0, 2)
		if u.Primary {
			tags = append(tags, i18n.T(lang, "cli.banner.tag.primary"))
		}
		if u.Virtual {
			tags = append(tags, i18n.T(lang, "cli.banner.tag.virtual"))
		}
		suffix := ""
		if len(tags) > 0 {
			suffix = " [" + strings.Join(tags, ", ") + "]"
		}
		fmt.Fprintf(out, "    %s  (%s)%s\n", u.URL, u.Interface, suffix)
	}
	if hasLoopback && len(urls) > 0 && urls[0].IP != "127.0.0.1" {
		scheme := "http"
		if opts.HTTPS {
			scheme = "https"
		}
		fmt.Fprintf(out, "    %s://127.0.0.1:%d  (%s)\n", scheme, port, i18n.T(lang, "cli.banner.loopback_label"))
	}

	if len(urls) > 0 {
		primary := urls[0].URL
		pinHeader := ""
		if opts.PIN != "" {
			pinHeader = ` -H "X-LanBeam-Pin: <PIN>"`
		}
		tlsFlag := ""
		if opts.HTTPS {
			tlsFlag = " -k"
		}
		curlFlags := tlsFlag + pinHeader
		fmt.Fprintln(out, i18n.T(lang, "cli.banner.curl_header"))
		fmt.Fprintln(out, i18n.T(lang, "cli.banner.curl_message", curlFlags, primary))
		fmt.Fprintln(out, i18n.T(lang, "cli.banner.curl_upload", curlFlags, primary))
	}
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

func printFirewallWarning(out io.Writer, fw share.FirewallReport, lang string) {
	fmt.Fprintln(out)
	fmt.Fprintln(out, i18n.T(lang, "cli.fw.warning_header"))
	fmt.Fprintf(out, "    %s\n", fw.Reason)
	if len(fw.FixCommands) > 0 {
		fmt.Fprintln(out, i18n.T(lang, "cli.fw.manual_commands"))
		for _, cmdLine := range fw.FixCommands {
			fmt.Fprintf(out, "      %s\n", cmdLine)
		}
	}
}

func handleFirewallCheck(host string, port int, autoAllow bool, lang string) share.FirewallReport {
	if isLoopbackHost(host) {
		return share.FirewallReport{}
	}
	exePath, _ := os.Executable()
	fw := share.DiagnoseLANFirewall(exePath, port)
	if !fw.Blocked {
		return fw
	}

	printFirewallWarning(os.Stdout, fw, lang)

	if runtime.GOOS == "windows" {
		shouldApply := autoAllow
		if !shouldApply && isTerminal(os.Stdin) && isTerminal(os.Stdout) {
			fmt.Print(i18n.T(lang, "cli.fw.uac_prompt"))
			line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
			ans := strings.ToLower(strings.TrimSpace(line))
			if ans == "y" || ans == "yes" {
				shouldApply = true
			}
		}
		if shouldApply {
			fmt.Println(i18n.T(lang, "cli.fw.uac_requesting"))
			if err := share.ApplyFirewallAllow(exePath, port, fw); err != nil {
				fmt.Println(i18n.T(lang, "cli.fw.uac_failed", err))
				return fw
			}
			fw = share.DiagnoseLANFirewall(exePath, port)
			if !fw.Blocked {
				fmt.Println(i18n.T(lang, "cli.fw.uac_success"))
			} else {
				fmt.Println(i18n.T(lang, "cli.fw.uac_still_blocked"))
			}
		} else {
			fmt.Println(i18n.T(lang, "cli.fw.tip_flag"))
		}
	}

	return fw
}
