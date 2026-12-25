package share

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

const (
	tlsCACertFileName = "lanbeam-ca.crt"
	tlsCAKeyFileName  = "lanbeam-ca.key"
	// Keep leaf cert validity <= 397 days to satisfy Apple/iOS/macOS Safari hard limits (398 days).
	tlsLeafValidDays = 397
	tlsCAValidYears  = 10
)

// TLSManager manages optional HTTPS certificates (auto local CA or custom cert/key pair)
// using Go's standard library only (zero CGO, zero external dependencies).
type TLSManager struct {
	mu          sync.RWMutex
	lang        string
	mode        string // "off" | "auto" | "custom"
	tlsDir      string
	caCert      *x509.Certificate
	caKey       *ecdsa.PrivateKey
	caCertPEM   []byte
	leafCert    *tls.Certificate
	leafX509    *x509.Certificate
	boundKey    string
	fingerprint string
	spkiHashes  []string
	tlsConfig   *tls.Config
}

// NewTLSManager constructs a TLSManager for the provided options and initial bound IPs.
// When opts.HTTPS is false, it returns an inactive ("off") manager with nil TLSConfig.
func NewTLSManager(opts Options, boundIPs []string) (*TLSManager, error) {
	lang := opts.EffectiveLanguage()
	tm := &TLSManager{mode: "off", lang: lang}
	if !opts.HTTPS {
		return tm, nil
	}
	hasCert := strings.TrimSpace(opts.TLSCertFile) != ""
	hasKey := strings.TrimSpace(opts.TLSKeyFile) != ""
	if hasCert != hasKey {
		return nil, errors.New(i18n.T(lang, "server.tls.err.cert_key_pair_required"))
	}

	if hasCert && hasKey {
		if err := tm.loadCustom(opts.TLSCertFile, opts.TLSKeyFile); err != nil {
			return nil, err
		}
		return tm, nil
	}

	dir := strings.TrimSpace(opts.TLSDir)
	if dir == "" {
		if cfgBase, err := os.UserConfigDir(); err == nil && cfgBase != "" {
			dir = filepath.Join(cfgBase, "LanBeam", "tls")
		} else {
			dir = filepath.Join(os.TempDir(), "LanBeam", "tls")
		}
	}
	tm.tlsDir = dir
	if err := tm.loadOrCreateCA(dir); err != nil {
		return nil, err
	}
	tm.mode = "auto"
	tm.tlsConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"http/1.1"},
		GetCertificate: func(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
			tm.mu.RLock()
			cert := tm.leafCert
			curLang := tm.lang
			tm.mu.RUnlock()
			if cert == nil {
				return nil, errors.New(i18n.T(curLang, "server.tls.err.leaf_not_ready"))
			}
			return cert, nil
		},
	}
	if err := tm.RefreshIPs(boundIPs); err != nil {
		return nil, err
	}
	return tm, nil
}

// SetLanguage updates the language used for TLS diagnostic error messages.
func (tm *TLSManager) SetLanguage(lang string) {
	if tm == nil {
		return
	}
	resolved := i18n.Resolve(lang)
	tm.mu.Lock()
	tm.lang = resolved
	tm.mu.Unlock()
}

func (tm *TLSManager) currentLang() string {
	if tm == nil {
		return i18n.Resolve("")
	}
	tm.mu.RLock()
	l := tm.lang
	tm.mu.RUnlock()
	if l == "" {
		return i18n.Resolve("")
	}
	return l
}

func (tm *TLSManager) loadCustom(certPath, keyPath string) error {
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(tm.currentLang(), "server.tls.err.load_custom"), err)
	}
	var parsedLeaf *x509.Certificate
	if len(pair.Certificate) > 0 {
		parsedLeaf, _ = x509.ParseCertificate(pair.Certificate[0])
	}
	tm.mode = "custom"
	tm.leafCert = &pair
	tm.leafX509 = parsedLeaf
	if parsedLeaf != nil {
		tm.fingerprint = formatCertFingerprint(parsedLeaf.Raw)
		tm.spkiHashes = uniqueStrings([]string{certSPKISHA256Base64(parsedLeaf)})
	}
	tm.tlsConfig = &tls.Config{
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"http/1.1"},
		Certificates: []tls.Certificate{pair},
	}
	return nil
}

func (tm *TLSManager) loadOrCreateCA(dir string) error {
	lang := tm.currentLang()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "server.tls.err.create_dir"), err)
	}
	crtPath := filepath.Join(dir, tlsCACertFileName)
	keyPath := filepath.Join(dir, tlsCAKeyFileName)

	if crtPEM, err := os.ReadFile(crtPath); err == nil {
		if keyPEM, kErr := os.ReadFile(keyPath); kErr == nil {
			if cert, key, pErr := parseCAFiles(crtPEM, keyPEM); pErr == nil {
				if time.Now().Before(cert.NotAfter.Add(-24 * time.Hour)) {
					tm.caCert = cert
					tm.caKey = key
					tm.caCertPEM = crtPEM
					return nil
				}
			}
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "server.tls.err.gen_ca_key"), err)
	}
	serial, err := randSerial()
	if err != nil {
		return err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "LanBeam Local Root CA",
			Organization: []string{"LanBeam LAN Transfer"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.AddDate(tlsCAValidYears, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "server.tls.err.sign_ca_cert"), err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	crtPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	if err := os.WriteFile(crtPath, crtPEM, 0o644); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "server.tls.err.write_ca_cert"), err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "server.tls.err.write_ca_key"), err)
	}
	tm.caCert = cert
	tm.caKey = key
	tm.caCertPEM = crtPEM
	return nil
}

func parseCAFiles(crtPEM, keyPEM []byte) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	cb, _ := pem.Decode(crtPEM)
	if cb == nil {
		return nil, nil, errors.New("invalid CA cert PEM")
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, nil, err
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil {
		return nil, nil, errors.New("invalid CA key PEM")
	}
	var key *ecdsa.PrivateKey
	if k, err := x509.ParseECPrivateKey(kb.Bytes); err == nil {
		key = k
	} else if pk, pErr := x509.ParsePKCS8PrivateKey(kb.Bytes); pErr == nil {
		var ok bool
		if key, ok = pk.(*ecdsa.PrivateKey); !ok {
			return nil, nil, errors.New("CA key is not ECDSA")
		}
	} else {
		return nil, nil, err
	}
	return cert, key, nil
}

func randSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, limit)
}

func normalizeSANIPs(boundIPs []string) []net.IP {
	seen := make(map[string]bool)
	var ips []net.IP
	add := func(raw string) {
		ip := net.ParseIP(strings.Trim(strings.TrimSpace(raw), "[]"))
		if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
			return
		}
		if ip4 := ip.To4(); ip4 != nil {
			ip = ip4
		}
		key := ip.String()
		if seen[key] {
			return
		}
		seen[key] = true
		ips = append(ips, ip)
	}
	add("127.0.0.1")
	add("::1")
	for _, s := range boundIPs {
		add(s)
	}
	sort.Slice(ips, func(i, j int) bool {
		return ips[i].String() < ips[j].String()
	})
	return ips
}

// RefreshIPs re-signs the in-memory leaf TLS certificate if bound LAN IPs changed.
func (tm *TLSManager) RefreshIPs(boundIPs []string) error {
	if tm == nil {
		return nil
	}
	tm.mu.RLock()
	mode := tm.mode
	caCert := tm.caCert
	caKey := tm.caKey
	prevKey := tm.boundKey
	prevLeaf := tm.leafX509
	tm.mu.RUnlock()

	if mode != "auto" || caCert == nil || caKey == nil {
		return nil
	}
	ips := normalizeSANIPs(boundIPs)
	ipStrs := make([]string, len(ips))
	for i, ip := range ips {
		ipStrs[i] = ip.String()
	}
	keyStr := strings.Join(ipStrs, ",")
	if keyStr == prevKey && prevLeaf != nil && time.Now().Before(prevLeaf.NotAfter.Add(-48*time.Hour)) {
		return nil
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := randSerial()
	if err != nil {
		return err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "LanBeam LAN Server",
			Organization: []string{"LanBeam LAN Transfer"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.Add(time.Duration(tlsLeafValidDays) * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IPAddresses:           ips,
		DNSNames:              []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(tm.currentLang(), "server.tls.err.sign_leaf_cert"), err)
	}
	leafX509, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	leafPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	leafKeyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return err
	}
	leafKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: leafKeyDER})

	pair, err := tls.X509KeyPair(leafPEM, leafKeyPEM)
	if err != nil {
		return err
	}
	pair.Leaf = leafX509
	fp := formatCertFingerprint(leafX509.Raw)
	spki := uniqueStrings([]string{certSPKISHA256Base64(leafX509), certSPKISHA256Base64(caCert)})

	tm.mu.Lock()
	tm.leafCert = &pair
	tm.leafX509 = leafX509
	tm.boundKey = keyStr
	tm.fingerprint = fp
	tm.spkiHashes = spki
	tm.mu.Unlock()
	return nil
}

// Mode returns "off", "auto", or "custom".
func (tm *TLSManager) Mode() string {
	if tm == nil {
		return "off"
	}
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.mode
}

// TLSConfig returns the active tls.Config or nil when HTTPS is disabled.
func (tm *TLSManager) TLSConfig() *tls.Config {
	if tm == nil {
		return nil
	}
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.tlsConfig
}

// CACertPEM returns a copy of the public local root CA certificate PEM (never the private key).
func (tm *TLSManager) CACertPEM() []byte {
	if tm == nil {
		return nil
	}
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	if tm.mode != "auto" || len(tm.caCertPEM) == 0 {
		return nil
	}
	out := make([]byte, len(tm.caCertPEM))
	copy(out, tm.caCertPEM)
	return out
}

// FingerprintSHA256 returns the colon-separated SHA-256 fingerprint of the active leaf certificate.
func (tm *TLSManager) FingerprintSHA256() string {
	if tm == nil {
		return ""
	}
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return tm.fingerprint
}

// SPKISHA256Base64 returns Base64-encoded SHA-256 SPKI pins for WebView2 certificate pinning.
func (tm *TLSManager) SPKISHA256Base64() []string {
	if tm == nil {
		return nil
	}
	tm.mu.RLock()
	defer tm.mu.RUnlock()
	return append([]string(nil), tm.spkiHashes...)
}

func formatCertFingerprint(rawDER []byte) string {
	sum := sha256.Sum256(rawDER)
	hx := strings.ToUpper(hex.EncodeToString(sum[:]))
	var b strings.Builder
	for i := 0; i < len(hx); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(hx[i : i+2])
	}
	return b.String()
}

func certSPKISHA256Base64(cert *x509.Certificate) string {
	if cert == nil || len(cert.RawSubjectPublicKeyInfo) == 0 {
		return ""
	}
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return base64.StdEncoding.EncodeToString(sum[:])
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

type peekedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekedConn) Read(p []byte) (int, error) {
	return c.r.Read(p)
}

func isAllowedRedirectHost(hostHeader string) bool {
	h := strings.TrimSpace(hostHeader)
	if h == "" {
		return false
	}
	host := h
	if parsedHost, _, err := net.SplitHostPort(h); err == nil {
		host = parsedHost
	}
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return IsAllowedLANClientIP(ip)
}

// dynamicTLSListener wraps a TCP listener so HTTP <-> HTTPS can hot-toggle on the exact same port.
// When HTTPS is active, TLS ClientHello (0x16) is passed directly as *tls.Conn to net/http,
// while plain HTTP requests on that port receive a 307 redirect to https://<host><uri>.
type dynamicTLSListener struct {
	raw    net.Listener
	getTLS func() *tls.Config
	ready  chan net.Conn
	done   chan struct{}
	once   sync.Once
}

func newDynamicTLSListener(raw net.Listener, getTLS func() *tls.Config) *dynamicTLSListener {
	dl := &dynamicTLSListener{
		raw:    raw,
		getTLS: getTLS,
		ready:  make(chan net.Conn, 64),
		done:   make(chan struct{}),
	}
	go dl.acceptLoop()
	return dl
}

func (dl *dynamicTLSListener) acceptLoop() {
	for {
		conn, err := dl.raw.Accept()
		if err != nil {
			dl.once.Do(func() { close(dl.done) })
			return
		}
		tlsCfg := dl.getTLS()
		if tlsCfg == nil {
			select {
			case dl.ready <- conn:
			case <-dl.done:
				_ = conn.Close()
				return
			}
			continue
		}
		go dl.classifyAndEnqueue(conn, tlsCfg)
	}
}

func (dl *dynamicTLSListener) classifyAndEnqueue(conn net.Conn, tlsCfg *tls.Config) {
	if addr, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		if !IsAllowedLANClientIP(addr.IP) {
			_ = conn.Close()
			return
		}
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReaderSize(conn, 4096)
	first, err := br.Peek(1)
	if err != nil || len(first) == 0 {
		_ = conn.Close()
		return
	}
	// Reset deadline immediately so long uploads & SSE streams never hit the peek timeout.
	_ = conn.SetReadDeadline(time.Time{})

	if first[0] == 0x16 {
		// Return *tls.Conn directly so net/http populates r.TLS and enables HTTP/1.1 TLS cleanly.
		tc := tls.Server(&peekedConn{Conn: conn, r: br}, tlsCfg)
		select {
		case dl.ready <- tc:
		case <-dl.done:
			_ = tc.Close()
		}
		return
	}

	switch first[0] {
	case 'G', 'P', 'H', 'D', 'O':
		dl.redirectPlainHTTPToHTTPS(conn, br)
	default:
		_ = conn.Close()
	}
}

func (dl *dynamicTLSListener) redirectPlainHTTPToHTTPS(conn net.Conn, br *bufio.Reader) {
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	lr := io.LimitReader(br, 4096)
	reader := bufio.NewReader(lr)

	reqLine, err := reader.ReadString('\n')
	if err != nil {
		return
	}
	parts := strings.Fields(strings.TrimSpace(reqLine))
	if len(parts) < 2 {
		return
	}
	uri := parts[1]
	if !strings.HasPrefix(uri, "/") {
		uri = "/"
	}
	host := ""
	for {
		line, rErr := reader.ReadString('\n')
		if rErr != nil {
			break
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			break
		}
		if len(trimmed) > 5 && strings.EqualFold(trimmed[:5], "host:") {
			host = strings.TrimSpace(trimmed[5:])
		}
	}
	if !isAllowedRedirectHost(host) {
		_, _ = io.WriteString(conn, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
		return
	}
	location := "https://" + host + uri
	resp := fmt.Sprintf("HTTP/1.1 307 Temporary Redirect\r\nLocation: %s\r\nContent-Length: 0\r\nConnection: close\r\n\r\n", location)
	_, _ = io.WriteString(conn, resp)
}

func (dl *dynamicTLSListener) Accept() (net.Conn, error) {
	select {
	case c := <-dl.ready:
		return c, nil
	case <-dl.done:
		return nil, net.ErrClosed
	}
}

func (dl *dynamicTLSListener) Close() error {
	dl.once.Do(func() { close(dl.done) })
	return dl.raw.Close()
}

func (dl *dynamicTLSListener) Addr() net.Addr {
	return dl.raw.Addr()
}
