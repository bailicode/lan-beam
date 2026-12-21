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
	"runtime"
	"strings"
	"syscall"

	"github.com/yezihack/lanbeam/internal/share"
)

const (
	appName    = "LANBeam"
	appVersion = "1.0.0"
)

type cliConfig struct {
	opts          share.Options
	allowFirewall bool
	showVersion   bool
	showHelp      bool
}

var boolFlagNames = map[string]bool{
	"readonly":       true,
	"allow-delete":   true,
	"persist":        true,
	"open":           true,
	"no-qr":          true,
	"allow-firewall": true,
	"debug":          true,
	"d":              true,
	"version":        true,
	"v":              true,
	"help":           true,
	"h":              true,
}

// reorderFlagsAndPositional moves flags before positional arguments so both
// `lanbeam ./dir -p 7000` and `lanbeam -p 7000 ./dir` work with stdlib flag.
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
	var cfg cliConfig
	fs := flag.NewFlagSet("lanbeam", flag.ContinueOnError)
	fs.SetOutput(out)

	fs.IntVar(&cfg.opts.Port, "port", share.DefaultPort, "监听端口（被占用自动顺延，0 为随机端口）")
	fs.IntVar(&cfg.opts.Port, "p", share.DefaultPort, "监听端口（同 --port）")
	fs.StringVar(&cfg.opts.Host, "host", "0.0.0.0", "绑定监听地址")
	fs.StringVar(&cfg.opts.InboxDir, "inbox", "received", "实时流上传文件保存子目录（设为 . 表示存根目录）")
	fs.StringVar(&cfg.opts.PIN, "pin", "", "可选访问口令（留空则免密直连）")
	fs.BoolVar(&cfg.opts.ReadOnly, "readonly", false, "只读模式（禁止发消息、上传、新建目录与删除）")
	fs.BoolVar(&cfg.opts.AllowDelete, "allow-delete", false, "允许 Web 端物理删除宿主机共享目录内文件")
	fs.BoolVar(&cfg.opts.Persist, "persist", false, "将实时消息流历史持久化到 .lanbeam/history.json")
	fs.StringVar(&cfg.opts.Title, "title", "", "自定义网页标题（默认 百里工具箱-共享）")
	fs.BoolVar(&cfg.opts.OpenBrowser, "open", false, "启动后自动打开本机默认浏览器")
	fs.BoolVar(&cfg.opts.NoQR, "no-qr", false, "不在终端打印二维码")
	fs.BoolVar(&cfg.allowFirewall, "allow-firewall", false, "检测到 Windows 防火墙拦截时自动弹窗申请管理员权限一键放行")
	fs.BoolVar(&cfg.opts.Debug, "debug", false, "打印 HTTP 访问日志")
	fs.BoolVar(&cfg.opts.Debug, "d", false, "打印 HTTP 访问日志（同 --debug）")
	fs.BoolVar(&cfg.showVersion, "version", false, "打印版本号并退出")
	fs.BoolVar(&cfg.showVersion, "v", false, "打印版本号并退出（同 --version）")

	fs.Usage = func() {
		fmt.Fprintf(out, "%s v%s - 零外部依赖的局域网消息与文件/目录双向收发工具\n\n", appName, appVersion)
		fmt.Fprintln(out, "用法:")
		fmt.Fprintln(out, "  lanbeam [dir] [flags]")
		fmt.Fprintln(out, "\n示例:")
		fmt.Fprintln(out, "  lanbeam")
		fmt.Fprintln(out, "  lanbeam ./files -p 7000")
		fmt.Fprintln(out, "  lanbeam ./files --pin 1234 --allow-delete --persist")
		fmt.Fprintln(out, "  lanbeam --allow-firewall")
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

	rest := fs.Args()
	if len(rest) > 1 {
		return cfg, fmt.Errorf("最多只能指定 1 个共享目录，当前收到 %d 个: %v", len(rest), rest)
	}
	cfg.opts.RootDir = "."
	if len(rest) == 1 {
		cfg.opts.RootDir = rest[0]
	}
	cfg.opts.Version = appVersion
	return cfg, nil
}

func main() {
	cfg, err := parseCLIArgs(os.Args[1:], os.Stderr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lanbeam 参数错误: %v\n", err)
		os.Exit(1)
	}
	if cfg.showHelp {
		return
	}
	if cfg.showVersion {
		fmt.Printf("%s v%s\n", appName, appVersion)
		return
	}

	srv, err := share.NewServer(cfg.opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lanbeam init error: %v\n", err)
		os.Exit(1)
	}
	norm := srv.Options()

	ln, actualPort, err := share.ListenWithFallback(norm.Host, norm.Port, 100)
	if err != nil {
		fmt.Fprintf(os.Stderr, "lanbeam listen error: %v\n", err)
		os.Exit(1)
	}
	if norm.Port != 0 && actualPort != norm.Port {
		fmt.Printf("提示: 端口 %d 已被占用，已自动切换至端口 %d\n", norm.Port, actualPort)
	}

	urls := share.DiscoverLANAddresses(actualPort)
	primaryURL := urls[0].URL

	printBanner(norm, actualPort, urls)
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
	fmt.Println("LANBeam 已停止。")
}

func printBanner(opts share.Options, port int, urls []share.AddressInfo) {
	modes := make([]string, 0, 4)
	if opts.ReadOnly {
		modes = append(modes, "只读模式")
	} else {
		modes = append(modes, "双向收发")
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
	if len(urls) > 0 && urls[0].IP != "127.0.0.1" {
		fmt.Printf("    http://127.0.0.1:%d  (本机)\n", port)
	}

	primary := urls[0].URL
	pinHeader := ""
	if opts.PIN != "" {
		pinHeader = ` -H "X-LanBeam-Pin: <PIN>"`
	}
	fmt.Println("  curl 示例:")
	fmt.Printf("    发消息 : curl%s -d \"hello\" %s/api/messages\n", pinHeader, primary)
	fmt.Printf("    传文件 : curl%s -F \"file=@app.exe\" %s/api/upload\n", pinHeader, primary)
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
