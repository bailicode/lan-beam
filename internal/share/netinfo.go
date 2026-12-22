package share

import (
	"errors"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// AddressInfo describes a reachable HTTP address for the running server.
type AddressInfo struct {
	IP        string `json:"ip"`
	URL       string `json:"url"`
	Interface string `json:"interface"`
	Virtual   bool   `json:"virtual"`
	Primary   bool   `json:"primary"`
}

var virtualInterfaceTokens = []string{
	"docker", "wsl", "vethernet", "hyper-v", "vmware", "vmnet", "vbox",
	"virtual", "tailscale", "utun", "tun", "tap", "wg", "zerotier",
	"bridge", "br-", "npcap", "bluetooth",
	"mihomo", "clash", "sing-box", "singbox", "meta", "v2ray", "xray",
	"nekobox", "shadowsocks", "fakedns",
}

func isVirtualInterface(name string) bool {
	lower := strings.ToLower(name)
	for _, tok := range virtualInterfaceTokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}

// isVirtualAddr detects virtual/TUN interfaces by name or reserved proxy/CGNAT ranges (198.18.0.0/15, 100.64.0.0/10).
func isVirtualAddr(ifaceName string, ip4 net.IP) bool {
	if isVirtualInterface(ifaceName) {
		return true
	}
	if ip4 == nil {
		return false
	}
	// RFC 2544 benchmark range commonly used by Clash/Mihomo Fake-IP TUN adapters.
	if ip4[0] == 198 && (ip4[1] == 18 || ip4[1] == 19) {
		return true
	}
	// RFC 6598 CGNAT range commonly used by Tailscale/ZeroTier/VPN overlays.
	if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return true
	}
	return false
}

func scoreIPv4(ip net.IP, virtual bool) int {
	score := 0
	if !virtual {
		score += 100
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return -1
	}
	switch {
	case ip4[0] == 192 && ip4[1] == 168:
		score += 40
	case ip4[0] == 10:
		score += 30
	case ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31:
		score += 20
	default:
		score += 10
	}
	return score
}

// DiscoverLANAddresses enumerates active IPv4 addresses sorted with physical LAN NICs first.
func DiscoverLANAddresses(port int) []AddressInfo {
	type scoredAddr struct {
		info  AddressInfo
		score int
	}
	var found []scoredAddr
	seen := make(map[string]bool)

	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip == nil {
					continue
				}
				ip4 := ip.To4()
				if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() || ip4.IsUnspecified() {
					continue
				}
				ipStr := ip4.String()
				if seen[ipStr] {
					continue
				}
				seen[ipStr] = true
				virt := isVirtualAddr(iface.Name, ip4)
				found = append(found, scoredAddr{
					info: AddressInfo{
						IP:        ipStr,
						URL:       fmt.Sprintf("http://%s:%d", ipStr, port),
						Interface: iface.Name,
						Virtual:   virt,
					},
					score: scoreIPv4(ip4, virt),
				})
			}
		}
	}

	sort.SliceStable(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score > found[j].score
		}
		return found[i].info.IP < found[j].info.IP
	})

	result := make([]AddressInfo, 0, len(found)+1)
	for i, s := range found {
		info := s.info
		if i == 0 {
			info.Primary = true
		}
		result = append(result, info)
	}
	if len(result) == 0 {
		result = append(result, AddressInfo{
			IP:        "127.0.0.1",
			URL:       fmt.Sprintf("http://127.0.0.1:%d", port),
			Interface: "loopback",
			Primary:   true,
		})
	}
	return result
}

func isAddrInUse(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && errno == syscall.Errno(10048) { // WSAEADDRINUSE on Windows
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "only one usage of each socket address")
}

// ListenWithFallback binds host:startPort, increments the port up to maxAttempts times on
// address-in-use errors, and falls back to an OS-assigned random port if all attempts are occupied.
func ListenWithFallback(host string, startPort int, maxAttempts int) (net.Listener, int, error) {
	if startPort == 0 {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
		if err != nil {
			return nil, 0, err
		}
		return ln, ln.Addr().(*net.TCPAddr).Port, nil
	}
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	var lastErr error
	for i := 0; i < maxAttempts; i++ {
		port := startPort + i
		if port > 65535 {
			break
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err == nil {
			return ln, ln.Addr().(*net.TCPAddr).Port, nil
		}
		lastErr = err
		if !isAddrInUse(err) {
			return nil, 0, err
		}
	}
	// All sequential attempts were occupied (or overflowed 65535): fall back to a random free port.
	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		if lastErr != nil {
			return nil, 0, fmt.Errorf("could not bind port starting at %d (%w) or random fallback: %v", startPort, lastErr, err)
		}
		return nil, 0, fmt.Errorf("could not bind random fallback port starting at %d: %w", startPort, err)
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}

// OpenBrowser launches the system default browser for url.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
