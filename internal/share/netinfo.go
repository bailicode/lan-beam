package share

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/bailicode/lan-beam/internal/i18n"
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

func isPrivateLANIPv4(ip net.IP) bool {
	if ip == nil {
		return false
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	return ip4[0] == 10 ||
		(ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31) ||
		(ip4[0] == 192 && ip4[1] == 168)
}

func isPrivateLANIP(ip net.IP) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		return isPrivateLANIPv4(ip4)
	}
	// Pure IPv6: allow RFC 4193 Unique Local Addresses (fc00::/7) only.
	return ip.IsPrivate()
}

// IsAllowedLANClientIP permits loopback, RFC1918/ULA private LAN, and link-local unicast peers only.
// Public IPs, CGNAT (100.64.0.0/10), Fake-IP (198.18.0.0/15), unspecified, and multicast are rejected.
func IsAllowedLANClientIP(ip net.IP) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	return ip.IsLoopback() || isPrivateLANIP(ip) || ip.IsLinkLocalUnicast()
}

// IsAllowedLANClientRequest validates that r.RemoteAddr belongs to loopback or a local LAN subnet.
func IsAllowedLANClientRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	raw := strings.TrimSpace(r.RemoteAddr)
	if raw == "" {
		return false
	}
	host, _, err := net.SplitHostPort(raw)
	if err != nil {
		host = raw
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	return IsAllowedLANClientIP(net.ParseIP(host))
}

// IsForbiddenWildcardHost reports whether host represents an unspecified wildcard bind address.
func IsForbiddenWildcardHost(host string) bool {
	h := strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	switch h {
	case "0.0.0.0", "::", "*":
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsUnspecified() {
		return true
	}
	return false
}

// ValidateAndNormalizeBindHost enforces the LAN-only bind security policy.
// Empty, "lan", and "auto" normalize to DefaultHost ("lan"). Wildcard and public addresses are rejected.
func ValidateAndNormalizeBindHost(host string) (string, error) {
	return ValidateAndNormalizeBindHostForLang(host, "")
}

// ValidateAndNormalizeBindHostForLang validates host and formats security errors in lang.
func ValidateAndNormalizeBindHostForLang(host, lang string) (string, error) {
	h := strings.TrimSpace(host)
	lower := strings.ToLower(h)
	if lower == "" || lower == DefaultHost || lower == "auto" {
		return DefaultHost, nil
	}
	resolvedLang := i18n.Resolve(lang)
	if IsForbiddenWildcardHost(h) {
		return "", errors.New(i18n.T(resolvedLang, "server.err.bind_wildcard", host, DefaultHost))
	}
	if lower == "localhost" {
		return "127.0.0.1", nil
	}
	clean := strings.Trim(h, "[]")
	ip := net.ParseIP(clean)
	if ip == nil {
		return "", errors.New(i18n.T(resolvedLang, "server.err.bind_invalid", host, DefaultHost))
	}
	if ip.IsLoopback() || isPrivateLANIP(ip) {
		if ip4 := ip.To4(); ip4 != nil {
			return ip4.String(), nil
		}
		return ip.String(), nil
	}
	return "", errors.New(i18n.T(resolvedLang, "server.err.bind_non_lan", host, DefaultHost))
}

// DiscoverLANAddresses enumerates active private LAN IPv4 (RFC1918) addresses sorted with physical NICs first.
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
				if ip4 == nil || !isPrivateLANIPv4(ip4) {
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

func isAddrNotAvail(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, syscall.EADDRNOTAVAIL) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && errno == syscall.Errno(10049) { // WSAEADDRNOTAVAIL on Windows
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "cannot assign requested address") ||
		strings.Contains(msg, "requested address is not valid in its context")
}

// BoundListener pairs an explicitly bound LAN/loopback IP with its TCP listener.
type BoundListener struct {
	IP       string
	Listener net.Listener
}

// ListenResult describes all sockets bound for a LAN-only server instance.
type ListenResult struct {
	Port      int
	Listeners []BoundListener
	URLs      []AddressInfo
}

// BoundIPs returns the ordered list of bound IP strings.
func (r *ListenResult) BoundIPs() []string {
	if r == nil {
		return nil
	}
	out := make([]string, 0, len(r.Listeners))
	for _, bl := range r.Listeners {
		out = append(out, bl.IP)
	}
	return out
}

// BoundAddrs returns the ordered list of host:port bind addresses.
func (r *ListenResult) BoundAddrs() []string {
	if r == nil {
		return nil
	}
	out := make([]string, 0, len(r.Listeners))
	for _, bl := range r.Listeners {
		out = append(out, net.JoinHostPort(bl.IP, strconv.Itoa(r.Port)))
	}
	return out
}

// HasLoopback reports whether a loopback IP is included in the bound listeners.
func (r *ListenResult) HasLoopback() bool {
	if r == nil {
		return false
	}
	for _, bl := range r.Listeners {
		if ip := net.ParseIP(bl.IP); ip != nil && ip.IsLoopback() {
			return true
		}
	}
	return false
}

// Listener returns a single net.Listener multiplexing all bound sockets.
func (r *ListenResult) Listener() net.Listener {
	if r == nil || len(r.Listeners) == 0 {
		return nil
	}
	if len(r.Listeners) == 1 {
		return r.Listeners[0].Listener
	}
	raw := make([]net.Listener, 0, len(r.Listeners))
	for _, bl := range r.Listeners {
		raw = append(raw, bl.Listener)
	}
	return newMultiListener(raw)
}

// Close closes every bound listener.
func (r *ListenResult) Close() {
	if r == nil {
		return
	}
	for _, bl := range r.Listeners {
		if bl.Listener != nil {
			_ = bl.Listener.Close()
		}
	}
}

type acceptedConn struct {
	conn net.Conn
	err  error
}

type multiListener struct {
	listeners []net.Listener
	conns     chan acceptedConn
	done      chan struct{}
	allClosed chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup
}

func newMultiListener(listeners []net.Listener) *multiListener {
	ml := &multiListener{
		listeners: listeners,
		conns:     make(chan acceptedConn, len(listeners)*4),
		done:      make(chan struct{}),
		allClosed: make(chan struct{}),
	}
	for _, ln := range listeners {
		ml.wg.Add(1)
		go func(l net.Listener) {
			defer ml.wg.Done()
			for {
				c, err := l.Accept()
				if err != nil {
					select {
					case <-ml.done:
						return
					default:
					}
					var ne net.Error
					if errors.As(err, &ne) && ne.Timeout() {
						continue
					}
					select {
					case ml.conns <- acceptedConn{err: err}:
					case <-ml.done:
					}
					return
				}
				select {
				case ml.conns <- acceptedConn{conn: c}:
				case <-ml.done:
					_ = c.Close()
					return
				}
			}
		}(ln)
	}
	go func() {
		ml.wg.Wait()
		close(ml.allClosed)
	}()
	return ml
}

func (ml *multiListener) Accept() (net.Conn, error) {
	for {
		select {
		case ac := <-ml.conns:
			if ac.err != nil {
				select {
				case <-ml.done:
					return nil, net.ErrClosed
				default:
					select {
					case <-ml.allClosed:
						return nil, ac.err
					default:
						continue
					}
				}
			}
			return ac.conn, nil
		case <-ml.allClosed:
			select {
			case ac := <-ml.conns:
				if ac.conn != nil {
					return ac.conn, nil
				}
			default:
			}
			return nil, net.ErrClosed
		case <-ml.done:
			return nil, net.ErrClosed
		}
	}
}

func (ml *multiListener) Close() error {
	var firstErr error
	ml.closeOnce.Do(func() {
		close(ml.done)
		for _, ln := range ml.listeners {
			if err := ln.Close(); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		<-ml.allClosed
	})
	return firstErr
}

func (ml *multiListener) Addr() net.Addr {
	if len(ml.listeners) > 0 {
		return ml.listeners[0].Addr()
	}
	return nil
}

func listenSingleIP(ipStr string, port int) (net.Listener, int, error) {
	ip := net.ParseIP(strings.Trim(strings.TrimSpace(ipStr), "[]"))
	if ip == nil || ip.IsUnspecified() || (!ip.IsLoopback() && !isPrivateLANIP(ip)) {
		return nil, 0, errors.New(i18n.T("", "server.err.bind_refused", ipStr))
	}
	network := "tcp6"
	bindIP := ip.String()
	if ip4 := ip.To4(); ip4 != nil {
		network = "tcp4"
		bindIP = ip4.String()
	}
	ln, err := net.Listen(network, net.JoinHostPort(bindIP, strconv.Itoa(port)))
	if err != nil {
		return nil, 0, err
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}

func bindTargetsForHost(host string, includeLoopback bool, discovered []AddressInfo) (requiredIPs []string, optionalLANIPs []string, err error) {
	normHost, err := ValidateAndNormalizeBindHost(host)
	if err != nil {
		return nil, nil, err
	}
	if normHost == DefaultHost {
		requiredIPs = []string{"127.0.0.1"}
		var physical, virtual []string
		seen := map[string]bool{"127.0.0.1": true}
		for _, a := range discovered {
			ip := net.ParseIP(a.IP)
			if ip == nil || !isPrivateLANIPv4(ip) {
				continue
			}
			ipStr := ip.To4().String()
			if seen[ipStr] {
				continue
			}
			seen[ipStr] = true
			if a.Virtual {
				virtual = append(virtual, ipStr)
			} else {
				physical = append(physical, ipStr)
			}
		}
		if len(physical) > 0 {
			optionalLANIPs = physical
		} else if len(virtual) > 0 {
			optionalLANIPs = virtual
		}
		return requiredIPs, optionalLANIPs, nil
	}
	if ip := net.ParseIP(normHost); ip != nil && ip.IsLoopback() {
		return []string{normHost}, nil, nil
	}
	if includeLoopback {
		return []string{"127.0.0.1", normHost}, nil, nil
	}
	return []string{normHost}, nil, nil
}

func buildBoundAddressInfos(bound []BoundListener, port int, discovered []AddressInfo) []AddressInfo {
	discMap := make(map[string]AddressInfo, len(discovered))
	discOrder := make([]string, 0, len(discovered))
	for _, a := range discovered {
		if _, ok := discMap[a.IP]; !ok {
			discMap[a.IP] = a
			discOrder = append(discOrder, a.IP)
		}
	}

	boundSet := make(map[string]bool, len(bound))
	for _, bl := range bound {
		boundSet[bl.IP] = true
	}

	var nonLoopback []AddressInfo
	added := make(map[string]bool, len(bound))
	for _, ipStr := range discOrder {
		if !boundSet[ipStr] {
			continue
		}
		ip := net.ParseIP(ipStr)
		if ip == nil || ip.IsLoopback() {
			continue
		}
		info := discMap[ipStr]
		info.URL = "http://" + net.JoinHostPort(ipStr, strconv.Itoa(port))
		info.Primary = false
		nonLoopback = append(nonLoopback, info)
		added[ipStr] = true
	}
	for _, bl := range bound {
		if added[bl.IP] {
			continue
		}
		ip := net.ParseIP(bl.IP)
		if ip == nil || ip.IsLoopback() {
			continue
		}
		virt := false
		if ip4 := ip.To4(); ip4 != nil {
			virt = isVirtualAddr("", ip4)
		}
		nonLoopback = append(nonLoopback, AddressInfo{
			IP:        bl.IP,
			URL:       "http://" + net.JoinHostPort(bl.IP, strconv.Itoa(port)),
			Interface: "lan",
			Virtual:   virt,
		})
		added[bl.IP] = true
	}
	if len(nonLoopback) > 0 {
		nonLoopback[0].Primary = true
		return nonLoopback
	}

	loopIP := "127.0.0.1"
	for _, bl := range bound {
		if ip := net.ParseIP(bl.IP); ip != nil && ip.IsLoopback() {
			loopIP = bl.IP
			break
		}
	}
	return []AddressInfo{
		{
			IP:        loopIP,
			URL:       "http://" + net.JoinHostPort(loopIP, strconv.Itoa(port)),
			Interface: "loopback",
			Primary:   true,
		},
	}
}

func closeBoundListeners(bound []BoundListener) {
	for _, bl := range bound {
		if bl.Listener != nil {
			_ = bl.Listener.Close()
		}
	}
}

func tryBindAllOnPort(requiredIPs, optionalLANIPs []string, port int) ([]BoundListener, int, bool, error) {
	currentPort := port
	bound := make([]BoundListener, 0, len(requiredIPs)+len(optionalLANIPs))
	seen := make(map[string]bool, len(requiredIPs)+len(optionalLANIPs))

	for _, ipStr := range requiredIPs {
		if seen[ipStr] {
			continue
		}
		seen[ipStr] = true
		ln, p, err := listenSingleIP(ipStr, currentPort)
		if err != nil {
			closeBoundListeners(bound)
			return nil, 0, isAddrInUse(err), err
		}
		if port == 0 && len(bound) == 0 {
			currentPort = p
		}
		bound = append(bound, BoundListener{IP: ipStr, Listener: ln})
	}

	for _, ipStr := range optionalLANIPs {
		if seen[ipStr] {
			continue
		}
		seen[ipStr] = true
		ln, p, err := listenSingleIP(ipStr, currentPort)
		if err != nil {
			if isAddrInUse(err) {
				closeBoundListeners(bound)
				return nil, 0, true, err
			}
			if isAddrNotAvail(err) {
				continue
			}
			closeBoundListeners(bound)
			return nil, 0, false, err
		}
		if port == 0 && len(bound) == 0 {
			currentPort = p
		}
		bound = append(bound, BoundListener{IP: ipStr, Listener: ln})
	}

	return bound, currentPort, false, nil
}

// ListenLANWithFallback explicitly binds private LAN IP(s) and/or loopback on startPort,
// never binding wildcard (0.0.0.0 / ::) or public IP addresses.
func ListenLANWithFallback(host string, startPort int, maxAttempts int, includeLoopback bool) (*ListenResult, error) {
	normHost, err := ValidateAndNormalizeBindHost(host)
	if err != nil {
		return nil, err
	}
	if startPort < 0 || startPort > 65535 {
		return nil, fmt.Errorf("invalid port %d (must be 0..65535)", startPort)
	}
	discovered := DiscoverLANAddresses(0)
	requiredIPs, optionalLANIPs, err := bindTargetsForHost(normHost, includeLoopback, discovered)
	if err != nil {
		return nil, err
	}
	if len(requiredIPs) == 0 {
		return nil, errors.New("no valid local or LAN IP available to bind")
	}

	tryRandom := func(lastErr error) (*ListenResult, error) {
		for attempt := 0; attempt < 5; attempt++ {
			bound, actualPort, inUse, bErr := tryBindAllOnPort(requiredIPs, optionalLANIPs, 0)
			if bErr == nil {
				return &ListenResult{
					Port:      actualPort,
					Listeners: bound,
					URLs:      buildBoundAddressInfos(bound, actualPort, discovered),
				}, nil
			}
			lastErr = bErr
			if !inUse {
				return nil, bErr
			}
		}
		return nil, fmt.Errorf("could not bind random fallback port starting at %d: %w", startPort, lastErr)
	}

	if startPort == 0 {
		return tryRandom(nil)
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
		bound, actualPort, inUse, bErr := tryBindAllOnPort(requiredIPs, optionalLANIPs, port)
		if bErr == nil {
			return &ListenResult{
				Port:      actualPort,
				Listeners: bound,
				URLs:      buildBoundAddressInfos(bound, actualPort, discovered),
			}, nil
		}
		lastErr = bErr
		if !inUse {
			return nil, bErr
		}
	}
	return tryRandom(lastErr)
}

// ListenWithFallback binds LAN-only sockets for host:startPort, increments the port up to
// maxAttempts times on address-in-use errors, and falls back to an OS-assigned random port.
func ListenWithFallback(host string, startPort int, maxAttempts int) (net.Listener, int, error) {
	res, err := ListenLANWithFallback(host, startPort, maxAttempts, true)
	if err != nil {
		return nil, 0, err
	}
	return res.Listener(), res.Port, nil
}

// ApplyURLScheme returns a copy of urls with every URL scheme set to "https" or "http".
func ApplyURLScheme(urls []AddressInfo, https bool) []AddressInfo {
	scheme := "http://"
	oldPrefix := "https://"
	if https {
		scheme = "https://"
		oldPrefix = "http://"
	}
	out := make([]AddressInfo, len(urls))
	for i, u := range urls {
		info := u
		if strings.HasPrefix(info.URL, oldPrefix) {
			info.URL = scheme + strings.TrimPrefix(info.URL, oldPrefix)
		} else if !strings.HasPrefix(info.URL, scheme) && info.IP != "" {
			if idx := strings.LastIndex(info.URL, ":"); idx > 0 {
				info.URL = scheme + net.JoinHostPort(info.IP, info.URL[idx+1:])
			}
		}
		out[i] = info
	}
	return out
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
