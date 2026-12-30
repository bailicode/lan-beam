package share

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Network profile classifications derived from local-only OS signals.
const (
	NetworkProfileHome    = "home"
	NetworkProfileWork    = "work"
	NetworkProfilePublic  = "public"
	NetworkProfileUnknown = "unknown"

	NetworkDecisionDismissed = "dismissed"
	NetworkDecisionHardened  = "hardened"

	maxNetworkDecisions = 32
)

// NetworkSignals holds read-only local indicators about the current network.
type NetworkSignals struct {
	SSID            string   `json:"ssid,omitempty"`
	Authentication  string   `json:"authentication,omitempty"`
	Encryption      string   `json:"encryption,omitempty"`
	NetworkCategory string   `json:"networkCategory,omitempty"`
	DNSSuffix       string   `json:"dnsSuffix,omitempty"`
	Interfaces      []string `json:"interfaces,omitempty"`
	VirtualAdapters []string `json:"virtualAdapters,omitempty"`
	VPNOrProxy      bool     `json:"vpnOrProxy"`
	Wireless        bool     `json:"wireless"`
	Reasons         []string `json:"reasons,omitempty"`
	Source          string   `json:"source"`
}

// NetworkAssessment is the host-only risk summary and guard prompt decision.
type NetworkAssessment struct {
	Profile      string         `json:"profile"`
	RiskLevel    string         `json:"riskLevel"`
	Untrusted    bool           `json:"untrusted"`
	Fingerprint  string         `json:"fingerprint"`
	Decision     string         `json:"decision"`
	ShouldPrompt bool           `json:"shouldPrompt"`
	Signals      NetworkSignals `json:"signals"`
}

var networkDetectorFn = detectNetworkLocal

var (
	ssidRe           = regexp.MustCompile(`(?m)^\s*SSID\s*:\s*(.+?)\s*$`)
	authRe           = regexp.MustCompile(`(?m)^\s*Authentication\s*:\s*(.+?)\s*$`)
	encRe            = regexp.MustCompile(`(?m)^\s*Encryption\s*:\s*(.+?)\s*$`)
	ifaceNameRe      = regexp.MustCompile(`(?m)^\s*(?:Interface name|接口名称)\s*:\s*(.+?)\s*$`)
	fpKeyRe          = regexp.MustCompile(`^[a-f0-9]{16}$`)
	publicSSIDTokens = []string{
		"hotel", "motel", "inn", "airport", "cafe", "coffee", "starbucks",
		"guest", "public", "freewifi", "free wifi", "mall", "lobby", "transit",
		"subway", "library", "hospital", "酒店", "宾馆", "机场", "咖啡", "宾客", "免费", "公共",
	}
	workSSIDTokens = []string{
		"corp", "office", "company", "enterprise", "domain", "公司", "办公", "企业", "内网",
	}
	localDNSSuffixes = []string{
		".local", ".localdomain", ".lan", ".home", ".home.arpa", ".internal.lan",
	}
)

func matchAnyToken(lower string, tokens []string) bool {
	for _, tok := range tokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}

func isOpenNetwork(s NetworkSignals) bool {
	auth := strings.ToLower(strings.TrimSpace(s.Authentication))
	enc := strings.ToLower(strings.TrimSpace(s.Encryption))
	switch auth {
	case "open", "none", "开放", "无":
		return true
	}
	switch enc {
	case "none", "off", "无", "开放":
		return true
	}
	return false
}

func isCorporateDNSSuffix(suffix string) bool {
	s := strings.ToLower(strings.TrimSpace(suffix))
	if s == "" || !strings.Contains(s, ".") {
		return false
	}
	for _, local := range localDNSSuffixes {
		if strings.HasSuffix(s, local) {
			return false
		}
	}
	if strings.HasPrefix(s, "lan.") || strings.HasPrefix(s, "home.") {
		return false
	}
	return true
}

// ClassifyNetwork maps local signals to a profile, risk level, and reason codes.
func ClassifyNetwork(s NetworkSignals) (profile, risk string, reasons []string) {
	if s.VPNOrProxy || len(s.VirtualAdapters) > 0 {
		return NetworkProfileUnknown, "high", []string{"virtual_adapter"}
	}

	ssid := strings.ToLower(strings.TrimSpace(s.SSID))
	category := strings.ToLower(strings.TrimSpace(s.NetworkCategory))

	if isOpenNetwork(s) {
		reasons = append(reasons, "open_wifi")
	}
	if matchAnyToken(ssid, publicSSIDTokens) {
		reasons = append(reasons, "public_ssid")
	}
	if category == "public" {
		reasons = append(reasons, "public_profile")
	}
	if len(reasons) > 0 {
		return NetworkProfilePublic, "high", reasons
	}

	if category == "domain" || isCorporateDNSSuffix(s.DNSSuffix) || matchAnyToken(ssid, workSSIDTokens) {
		reasons = append(reasons, "work_indicator")
		return NetworkProfileWork, "medium", reasons
	}
	if category == "private" {
		return NetworkProfileHome, "low", nil
	}
	return NetworkProfileUnknown, "high", []string{"unknown_environment"}
}

// NetworkFingerprint returns a stable short hash of the network identity for decision memory.
func NetworkFingerprint(s NetworkSignals) string {
	subnet := ""
	if addrs := DiscoverLANAddresses(0); len(addrs) > 0 {
		if ip := net.ParseIP(addrs[0].IP); ip != nil {
			if ip4 := ip.To4(); ip4 != nil {
				subnet = ip4.Mask(net.CIDRMask(24, 32)).String()
			}
		}
	}
	key := strings.ToLower(strings.Join([]string{
		strings.TrimSpace(s.SSID),
		strings.TrimSpace(s.Authentication),
		strings.TrimSpace(s.Encryption),
		strings.TrimSpace(s.NetworkCategory),
		strings.TrimSpace(s.DNSSuffix),
		subnet,
	}, "|"))
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:8])
}

// NormalizeNetworkDecision validates and canonicalizes a remembered decision.
func NormalizeNetworkDecision(decision string) string {
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case NetworkDecisionDismissed:
		return NetworkDecisionDismissed
	case NetworkDecisionHardened:
		return NetworkDecisionHardened
	default:
		return ""
	}
}

// NormalizeNetworkDecisions keeps only well-formed fingerprints and valid decisions.
func NormalizeNetworkDecisions(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for fp, decision := range in {
		fp = strings.ToLower(strings.TrimSpace(fp))
		norm := NormalizeNetworkDecision(decision)
		if fpKeyRe.MatchString(fp) && norm != "" {
			out[fp] = norm
		}
		if len(out) >= maxNetworkDecisions {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func assessNetwork(s NetworkSignals, decisions map[string]string, hardened bool) NetworkAssessment {
	profile, risk, reasons := ClassifyNetwork(s)
	s.Reasons = reasons
	fp := NetworkFingerprint(s)
	decision := NormalizeNetworkDecision(decisions[fp])
	untrusted := profile == NetworkProfilePublic || profile == NetworkProfileUnknown
	return NetworkAssessment{
		Profile:      profile,
		RiskLevel:    risk,
		Untrusted:    untrusted,
		Fingerprint:  fp,
		Decision:     decision,
		ShouldPrompt: untrusted && !hardened && decision == "",
		Signals:      s,
	}
}

// GenerateSixDigitPIN returns a cryptographically random 6-digit numeric PIN.
func GenerateSixDigitPIN() (string, error) {
	var b [4]byte
	var out strings.Builder
	for i := 0; i < 6; i++ {
		for {
			if _, err := rand.Read(b[:]); err != nil {
				return "", err
			}
			// Rejection sampling avoids modulo bias (2^32 % 10 != 0).
			if v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3]); v < 4294967290 {
				out.WriteByte(byte('0' + v%10))
				break
			}
		}
	}
	return out.String(), nil
}

func detectNetworkLocal(decisions map[string]string, hardened bool) NetworkAssessment {
	return assessNetwork(collectNetworkSignals(), decisions, hardened)
}

func runLocalCommand(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	return cmd.Output()
}

// collectNetworkSignals reads only local OS state; it never performs outbound requests.
func collectNetworkSignals() NetworkSignals {
	s := NetworkSignals{Source: "generic"}
	if runtime.GOOS == "windows" {
		collectWindowsSignals(&s)
	} else {
		collectPOSIXSignals(&s)
	}
	if len(s.VirtualAdapters) > 0 {
		s.VPNOrProxy = true
	}
	return s
}

func collectWindowsSignals(s *NetworkSignals) {
	s.Source = "windows"
	if out, err := runLocalCommand(2500*time.Millisecond, "netsh", "wlan", "show", "interfaces"); err == nil {
		text := string(out)
		if m := ssidRe.FindStringSubmatch(text); len(m) > 1 {
			s.SSID = m[1]
		}
		if m := authRe.FindStringSubmatch(text); len(m) > 1 {
			s.Authentication = m[1]
		}
		if m := encRe.FindStringSubmatch(text); len(m) > 1 {
			s.Encryption = m[1]
		}
		if m := ifaceNameRe.FindStringSubmatch(text); len(m) > 1 {
			s.Wireless = true
			s.Interfaces = append(s.Interfaces, m[1])
		} else if s.SSID != "" {
			s.Wireless = true
		}
	}

	psScript := `[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); ` +
		`$profiles = @(Get-NetConnectionProfile -ErrorAction SilentlyContinue | Select-Object Name,NetworkCategory); ` +
		`$dns = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters' -Name 'Domain' -ErrorAction SilentlyContinue).Domain; ` +
		`$adapters = @(Get-NetAdapter -ErrorAction SilentlyContinue | Select-Object Name,InterfaceType,Status); ` +
		`[pscustomobject]@{profiles=$profiles;dns=$dns;adapters=$adapters} | ConvertTo-Json -Compress -Depth 4`
	if out, err := runLocalCommand(3000*time.Millisecond, "powershell", "-NoProfile", "-NonInteractive", "-Command", psScript); err == nil {
		parseWindowsNetworkJSON(out, s)
	}
}

func decodeNetworkCategory(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text)
	}
	var num int
	if json.Unmarshal(raw, &num) == nil {
		// Windows NETWORK_CATEGORY enum: Public=0, Private=1, Domain=2.
		switch num {
		case 0:
			return "Public"
		case 1:
			return "Private"
		case 2:
			return "Domain"
		}
	}
	return ""
}

func parseWindowsNetworkJSON(out []byte, s *NetworkSignals) {
	var parsed struct {
		Profiles []struct {
			Name            string          `json:"Name"`
			NetworkCategory json.RawMessage `json:"NetworkCategory"`
		} `json:"profiles"`
		DNS      string `json:"dns"`
		Adapters []struct {
			Name          string          `json:"Name"`
			InterfaceType json.RawMessage `json:"InterfaceType"`
			Status        string          `json:"Status"`
		} `json:"adapters"`
	}
	if json.Unmarshal(out, &parsed) != nil {
		return
	}
	s.DNSSuffix = strings.TrimSpace(parsed.DNS)
	category := ""
	for _, p := range parsed.Profiles {
		c := decodeNetworkCategory(p.NetworkCategory)
		if c == "" {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(s.SSID)) {
			category = c
			break
		}
		if category == "" {
			category = c
		}
	}
	s.NetworkCategory = category
	for _, a := range parsed.Adapters {
		if !strings.EqualFold(a.Status, "Up") && !strings.EqualFold(a.Status, "connected") {
			continue
		}
		ifaceType := ""
		_ = json.Unmarshal(a.InterfaceType, &ifaceType)
		if isVirtualInterface(a.Name) || strings.Contains(strings.ToLower(ifaceType), "virtual") {
			s.VirtualAdapters = append(s.VirtualAdapters, a.Name)
			s.VPNOrProxy = true
		}
		if !containsString(s.Interfaces, a.Name) {
			s.Interfaces = append(s.Interfaces, a.Name)
		}
	}
}

func collectPOSIXSignals(s *NetworkSignals) {
	s.Source = "generic"
	if raw, err := os.ReadFile("/etc/resolv.conf"); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 || (fields[0] != "search" && fields[0] != "domain") {
				continue
			}
			if s.DNSSuffix == "" {
				s.DNSSuffix = fields[1]
			}
		}
	}
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			name := iface.Name
			s.Interfaces = append(s.Interfaces, name)
			if isVirtualInterface(name) {
				s.VirtualAdapters = append(s.VirtualAdapters, name)
				s.VPNOrProxy = true
			}
		}
	}
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}
