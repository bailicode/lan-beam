package share

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/bailicode/lan-beam/internal/i18n"
)

// FirewallReport summarizes whether the host firewall may block LAN inbound traffic.
type FirewallReport struct {
	Blocked       bool     `json:"blocked"`
	Profile       string   `json:"profile,omitempty"`
	SilentDrop    bool     `json:"silentDrop,omitempty"`
	ExplicitBlock bool     `json:"explicitBlock,omitempty"`
	BlockRuleName string   `json:"blockRuleName,omitempty"`
	Reason        string   `json:"reason,omitempty"`
	FixCommands   []string `json:"fixCommands,omitempty"`
}

type netshRule struct {
	name      string
	enabled   string
	direction string
	profiles  string
	protocol  string
	localPort string
	program   string
	action    string
}

// AnalyzeWindowsFirewall inspects `netsh advfirewall` outputs to detect silent or explicit inbound blocks.
func AnalyzeWindowsFirewall(profileOut, rulesOut, exePath string, port int) FirewallReport {
	return AnalyzeWindowsFirewallForLang(profileOut, rulesOut, exePath, port, "")
}

// AnalyzeWindowsFirewallForLang inspects `netsh advfirewall` outputs and formats Reason in lang.
func AnalyzeWindowsFirewallForLang(profileOut, rulesOut, exePath string, port int, lang string) FirewallReport {
	return AnalyzeWindowsFirewallReaderForLang(profileOut, strings.NewReader(rulesOut), exePath, port, lang)
}

// AnalyzeWindowsFirewallReader streams `netsh advfirewall firewall show rule` output line-by-line
// to avoid materializing multi-megabyte rule dumps in memory during startup.
func AnalyzeWindowsFirewallReader(profileOut string, rulesReader io.Reader, exePath string, port int) FirewallReport {
	return AnalyzeWindowsFirewallReaderForLang(profileOut, rulesReader, exePath, port, "")
}

// AnalyzeWindowsFirewallReaderForLang streams `netsh advfirewall firewall show rule` output line-by-line
// and formats diagnostic messages in lang.
func AnalyzeWindowsFirewallReaderForLang(profileOut string, rulesReader io.Reader, exePath string, port int, lang string) FirewallReport {
	resolvedLang := i18n.Resolve(lang)
	profile, stateOn, blockInbound, silentDrop := parseCurrentProfile(profileOut)
	if !stateOn {
		return FirewallReport{Blocked: false, Profile: profile}
	}

	normExe := normalizeWinPath(exePath)

	var (
		hasExplicitBlock bool
		blockRuleName    string
		hasAllow         bool
	)

	evalRule := func(r *netshRule) {
		if r == nil || (r.name == "" && r.program == "" && r.localPort == "") {
			return
		}
		if !isYes(r.enabled) {
			return
		}
		if r.direction != "" && !isInbound(r.direction) {
			return
		}
		if !profileMatches(r.profiles, profile) {
			return
		}
		if !protocolMatchesTCP(r.protocol) {
			return
		}
		if !portMatches(r.localPort, port) {
			return
		}

		ruleProg := normalizeWinPath(r.program)
		progIsAny := isAnyValue(ruleProg)
		progMatchesExe := normExe != "" && ruleProg == normExe

		if isBlockAction(r.action) {
			if progMatchesExe {
				hasExplicitBlock = true
				if blockRuleName == "" {
					blockRuleName = r.name
				}
			}
		} else if isAllowAction(r.action) {
			if progMatchesExe || (progIsAny && !isAnyValue(r.localPort)) {
				hasAllow = true
			}
		}
	}

	if rulesReader != nil {
		scanner := bufio.NewScanner(rulesReader)
		scanner.Buffer(make([]byte, 4096), 256*1024)
		var cur *netshRule
		flush := func() {
			evalRule(cur)
			cur = nil
		}
		for scanner.Scan() {
			applyNetshRuleLine(&cur, flush, scanner.Text())
		}
		flush()
	}

	report := FirewallReport{
		Profile:    profile,
		SilentDrop: silentDrop,
	}

	if hasExplicitBlock {
		report.Blocked = true
		report.ExplicitBlock = true
		if blockRuleName == "" {
			blockRuleName = "lanbeam"
		}
		report.BlockRuleName = blockRuleName
		report.Reason = i18n.T(resolvedLang, "firewall.reason.win_explicit_block", exePath, blockRuleName, displayProfile(profile, resolvedLang))
		report.FixCommands = []string{
			fmt.Sprintf(`netsh advfirewall firewall delete rule name="%s" program="%s"`, blockRuleName, exePath),
			fmt.Sprintf(`netsh advfirewall firewall add rule name="LANBeam" dir=in action=allow program="%s" enable=yes profile=any remoteip=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`, exePath),
		}
		return report
	}

	if blockInbound && !hasAllow {
		report.Blocked = true
		if silentDrop {
			report.Reason = i18n.T(resolvedLang, "firewall.reason.win_silent_drop", displayProfile(profile, resolvedLang), port)
		} else {
			report.Reason = i18n.T(resolvedLang, "firewall.reason.win_block_inbound", displayProfile(profile, resolvedLang), port)
		}
		cmds := make([]string, 0, 2)
		if exePath != "" {
			cmds = append(cmds, fmt.Sprintf(`netsh advfirewall firewall add rule name="LANBeam" dir=in action=allow program="%s" enable=yes profile=any remoteip=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`, exePath))
		}
		cmds = append(cmds, fmt.Sprintf(`netsh advfirewall firewall add rule name="LANBeam TCP %d" dir=in action=allow protocol=TCP localport=%d enable=yes profile=any remoteip=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`, port, port))
		report.FixCommands = cmds
		return report
	}

	return report
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// BuildWindowsFirewallFixScript builds a safe, injection-proof PowerShell script
// that clears any stale block/duplicate rules and adds a profile=any inbound allow rule.
func BuildWindowsFirewallFixScript(exePath, blockRuleName string) string {
	var b strings.Builder
	qExe := psQuote(exePath)
	if blockRuleName != "" {
		fmt.Fprintf(&b, "& netsh advfirewall firewall delete rule name=%s program=%s | Out-Null\n", psQuote(blockRuleName), qExe)
	}
	fmt.Fprintf(&b, "& netsh advfirewall firewall delete rule name='LANBeam' program=%s | Out-Null\n", qExe)
	fmt.Fprintf(&b, "& netsh advfirewall firewall add rule name='LANBeam' dir=in action=allow program=%s enable=yes profile=any remoteip=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16 | Out-Null\n", qExe)
	b.WriteString("exit $LASTEXITCODE\n")
	return b.String()
}

// EncodePowerShellUTF16LE encodes a PowerShell script for `-EncodedCommand`.
func EncodePowerShellUTF16LE(script string) string {
	u16 := utf16.Encode([]rune(script))
	raw := make([]byte, len(u16)*2)
	for i, code := range u16 {
		raw[i*2] = byte(code)
		raw[i*2+1] = byte(code >> 8)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

// AnalyzeLinuxFirewall inspects ufw / firewalld outputs for missing TCP inbound allow rules.
func AnalyzeLinuxFirewall(ufwOut, firewalldState, firewalldPorts string, port int) FirewallReport {
	return AnalyzeLinuxFirewallForLang(ufwOut, firewalldState, firewalldPorts, port, "")
}

// AnalyzeLinuxFirewallForLang inspects ufw / firewalld outputs and formats diagnostic reasons in lang.
func AnalyzeLinuxFirewallForLang(ufwOut, firewalldState, firewalldPorts string, port int, lang string) FirewallReport {
	resolvedLang := i18n.Resolve(lang)
	ufwLower := strings.ToLower(ufwOut)
	if strings.Contains(ufwLower, "status: active") {
		if !ufwAllowsTCPPort(ufwOut, port) {
			return FirewallReport{
				Blocked: true,
				Profile: "ufw",
				Reason:  i18n.T(resolvedLang, "firewall.reason.linux_ufw", port),
				FixCommands: []string{
					fmt.Sprintf("sudo ufw allow from 192.168.0.0/16 to any port %d proto tcp", port),
					fmt.Sprintf("sudo ufw allow from 10.0.0.0/8 to any port %d proto tcp", port),
					fmt.Sprintf("sudo ufw allow from 172.16.0.0/12 to any port %d proto tcp", port),
				},
			}
		}
		return FirewallReport{Blocked: false, Profile: "ufw"}
	}

	if strings.TrimSpace(strings.ToLower(firewalldState)) == "running" {
		if !firewalldAllowsTCPPort(firewalldPorts, port) {
			return FirewallReport{
				Blocked: true,
				Profile: "firewalld",
				Reason:  i18n.T(resolvedLang, "firewall.reason.linux_firewalld", port),
				FixCommands: []string{
					fmt.Sprintf("sudo firewall-cmd --add-port=%d/tcp", port),
					fmt.Sprintf("sudo firewall-cmd --permanent --add-port=%d/tcp", port),
				},
			}
		}
		return FirewallReport{Blocked: false, Profile: "firewalld"}
	}

	return FirewallReport{Blocked: false}
}

func ufwAllowsTCPPort(ufwOut string, port int) bool {
	portStr := strconv.Itoa(port)
	for _, raw := range strings.Split(strings.ReplaceAll(ufwOut, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		upper := strings.ToUpper(line)
		if !strings.Contains(upper, "ALLOW") || strings.Contains(upper, "DENY") || strings.Contains(upper, "REJECT") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		target := strings.ToLower(fields[0])
		if target == portStr+"/tcp" || target == portStr {
			return true
		}
		if strings.HasSuffix(target, "/tcp") && portMatches(strings.TrimSuffix(target, "/tcp"), port) {
			return true
		}
	}
	return false
}

func firewalldAllowsTCPPort(portsOut string, port int) bool {
	for _, tok := range strings.Fields(portsOut) {
		lower := strings.ToLower(tok)
		if strings.HasSuffix(lower, "/tcp") && portMatches(strings.TrimSuffix(lower, "/tcp"), port) {
			return true
		}
	}
	return false
}

func isBlockInboundPolicy(val string) bool {
	vl := strings.ToLower(strings.TrimSpace(val))
	if strings.Contains(vl, "blockinbound") ||
		strings.Contains(val, "阻止入站") ||
		strings.Contains(val, "受信をブロック") ||
		strings.Contains(val, "ブロック(受信)") ||
		strings.Contains(val, "ブロック（受信）") {
		return true
	}
	// Japanese Windows netsh may emit "ブロック,許可" (inbound,outbound).
	// Inspect only the inbound policy segment so "許可,ブロック" (allow inbound, block outbound) is not misread.
	inboundSeg := strings.TrimSpace(val)
	if idx := strings.IndexAny(inboundSeg, ",、"); idx >= 0 {
		inboundSeg = strings.TrimSpace(inboundSeg[:idx])
	}
	return strings.Contains(inboundSeg, "ブロック") && !strings.Contains(inboundSeg, "許可")
}

func parseCurrentProfile(out string) (profile string, stateOn bool, blockInbound bool, silentDrop bool) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if profile == "" {
			switch {
			case strings.Contains(lower, "public profile") ||
				strings.Contains(line, "公用配置文件") ||
				strings.Contains(line, "パブリック プロファイル") ||
				strings.Contains(line, "パブリックプロファイル"):
				profile = "Public"
			case strings.Contains(lower, "private profile") ||
				strings.Contains(line, "专用配置文件") ||
				strings.Contains(line, "プライベート プロファイル") ||
				strings.Contains(line, "プライベートプロファイル"):
				profile = "Private"
			case strings.Contains(lower, "domain profile") ||
				strings.Contains(line, "域配置文件") ||
				strings.Contains(line, "ドメイン プロファイル") ||
				strings.Contains(line, "ドメインプロファイル"):
				profile = "Domain"
			}
		}
		key, val, ok := splitNetshKV(line)
		if !ok {
			key, val, ok = splitProfileColumns(line)
		}
		if !ok {
			continue
		}
		kl := strings.ToLower(key)
		vl := strings.ToLower(val)
		switch {
		case kl == "state" || key == "状态" || key == "状態":
			stateOn = vl == "on" || val == "启用" || val == "有効"
		case kl == "firewall policy" || key == "防火墙策略" || key == "ファイアウォール ポリシー" || key == "ファイアウォールポリシー":
			blockInbound = isBlockInboundPolicy(val)
		case kl == "inboundusernotification" || key == "入站用户通知" || key == "受信ユーザー通知" || key == "受信ユーザー 通知":
			silentDrop = vl == "disable" || val == "禁用" || val == "無効"
		}
	}
	if profile == "" {
		profile = "Public"
	}
	return profile, stateOn, blockInbound, silentDrop
}

func applyNetshRuleLine(cur **netshRule, flush func(), rawLine string) {
	line := strings.TrimSpace(rawLine)
	if line == "" {
		flush()
		return
	}
	if strings.HasPrefix(line, "---") {
		return
	}
	key, val, ok := splitNetshKV(line)
	if !ok {
		key, val, ok = splitProfileColumns(line)
	}
	if !ok {
		return
	}
	kl := strings.ToLower(key)
	if kl == "rule name" || key == "规则名称" || key == "規則名" {
		flush()
		*cur = &netshRule{name: val}
		return
	}
	if *cur == nil {
		return
	}
	switch {
	case kl == "enabled" || key == "已启用" || key == "有効":
		(*cur).enabled = val
	case kl == "direction" || key == "方向":
		(*cur).direction = val
	case kl == "profiles" || key == "配置文件" || key == "プロファイル":
		(*cur).profiles = val
	case kl == "protocol" || key == "协议" || key == "プロトコル":
		(*cur).protocol = val
	case kl == "localport" || key == "本地端口" || key == "ローカル ポート" || key == "ローカルポート":
		(*cur).localPort = val
	case kl == "program" || key == "程序" || key == "プログラム":
		(*cur).program = val
	case kl == "action" || key == "操作":
		(*cur).action = val
	}
}

func parseNetshRules(out string) []netshRule {
	var rules []netshRule
	var cur *netshRule
	flush := func() {
		if cur != nil && (cur.name != "" || cur.program != "" || cur.localPort != "") {
			rules = append(rules, *cur)
		}
		cur = nil
	}

	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	for _, raw := range lines {
		applyNetshRuleLine(&cur, flush, raw)
	}
	flush()
	return rules
}

func splitProfileColumns(line string) (key, val string, ok bool) {
	// netsh `show currentprofile` separates columns with multiple spaces (e.g. "State        ON").
	// Split at the first run of >= 2 spaces or a tab.
	for i := 0; i < len(line); i++ {
		if line[i] == '\t' || (line[i] == ' ' && i+1 < len(line) && line[i+1] == ' ') {
			k := strings.TrimSpace(line[:i])
			v := strings.TrimSpace(line[i:])
			if k != "" && v != "" {
				return k, v, true
			}
			return "", "", false
		}
	}
	return "", "", false
}

func splitNetshKV(line string) (key, val string, ok bool) {
	// Support ASCII ':' (netsh English) and fullwidth '：' (some localized outputs).
	idx := strings.IndexByte(line, ':')
	if idx < 0 {
		idx = strings.Index(line, "：")
		if idx < 0 {
			return "", "", false
		}
		return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+len("："):]), true
	}
	return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:]), true
}

func normalizeWinPath(p string) string {
	p = strings.Trim(strings.TrimSpace(p), `"`)
	if p == "" {
		return ""
	}
	return strings.ToLower(strings.ReplaceAll(p, "/", `\`))
}

func isYes(s string) bool {
	trimmed := strings.TrimSpace(s)
	sl := strings.ToLower(trimmed)
	return sl == "yes" || trimmed == "是" || trimmed == "はい"
}

func isInbound(s string) bool {
	trimmed := strings.TrimSpace(s)
	sl := strings.ToLower(trimmed)
	return sl == "in" || sl == "inbound" || trimmed == "入" || trimmed == "入站" || trimmed == "受信" || trimmed == "入力"
}

func isAllowAction(s string) bool {
	trimmed := strings.TrimSpace(s)
	sl := strings.ToLower(trimmed)
	return sl == "allow" || trimmed == "允许" || trimmed == "許可"
}

func isBlockAction(s string) bool {
	trimmed := strings.TrimSpace(s)
	sl := strings.ToLower(trimmed)
	return sl == "block" || trimmed == "阻止" || trimmed == "ブロック"
}

func isAnyValue(s string) bool {
	trimmed := strings.TrimSpace(s)
	sl := strings.ToLower(trimmed)
	return sl == "" || sl == "any" || trimmed == "任何" || trimmed == "任意" || trimmed == "すべて"
}

func profileMatches(ruleProfiles, activeProfile string) bool {
	if isAnyValue(ruleProfiles) {
		return true
	}
	pl := strings.ToLower(strings.TrimSpace(ruleProfiles))
	switch activeProfile {
	case "Public":
		return strings.Contains(pl, "public") || strings.Contains(ruleProfiles, "公用") || strings.Contains(ruleProfiles, "パブリック")
	case "Private":
		return strings.Contains(pl, "private") || strings.Contains(ruleProfiles, "专用") || strings.Contains(ruleProfiles, "プライベート")
	case "Domain":
		return strings.Contains(pl, "domain") || strings.Contains(ruleProfiles, "域") || strings.Contains(ruleProfiles, "ドメイン")
	default:
		return true
	}
}

func protocolMatchesTCP(proto string) bool {
	if isAnyValue(proto) {
		return true
	}
	pl := strings.ToLower(strings.TrimSpace(proto))
	return pl == "tcp" || pl == "6"
}

func portMatches(spec string, port int) bool {
	if isAnyValue(spec) {
		return true
	}
	for _, tok := range strings.Split(spec, ",") {
		part := strings.TrimSpace(tok)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 == nil && err2 == nil && port >= lo && port <= hi {
				return true
			}
			continue
		}
		if p, err := strconv.Atoi(part); err == nil && p == port {
			return true
		}
	}
	return false
}

func displayProfile(p, lang string) string {
	switch p {
	case "Public":
		return i18n.T(lang, "firewall.profile.public")
	case "Private":
		return i18n.T(lang, "firewall.profile.private")
	case "Domain":
		return i18n.T(lang, "firewall.profile.domain")
	default:
		return p
	}
}
