package share

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTLSManagerAutoCAPersistenceMultiSANAndRefresh(t *testing.T) {
	tlsDir := t.TempDir()
	opts := Options{
		RootDir: t.TempDir(),
		HTTPS:   true,
		TLSDir:  tlsDir,
	}
	tm, err := NewTLSManager(opts, []string{"192.168.10.20"})
	if err != nil {
		t.Fatalf("NewTLSManager auto: %v", err)
	}
	if tm.Mode() != "auto" {
		t.Fatalf("expected auto mode, got %q", tm.Mode())
	}
	caPEM := tm.CACertPEM()
	if !bytes.Contains(caPEM, []byte("BEGIN CERTIFICATE")) {
		t.Fatalf("expected CA certificate PEM")
	}
	if bytes.Contains(caPEM, []byte("PRIVATE KEY")) {
		t.Fatalf("CA PEM must never contain private key")
	}
	if tm.FingerprintSHA256() == "" || len(tm.SPKISHA256Base64()) < 2 {
		t.Fatalf("expected fingerprint and leaf+CA SPKI pins")
	}

	leaf, err := tm.TLSConfig().GetCertificate(&tls.ClientHelloInfo{})
	if err != nil {
		t.Fatalf("GetCertificate: %v", err)
	}
	parsed, err := x509.ParseCertificate(leaf.Certificate[0])
	if err != nil {
		t.Fatalf("parse leaf: %v", err)
	}
	// Apple/Safari hard limit <= 398 days
	validDays := parsed.NotAfter.Sub(parsed.NotBefore).Hours() / 24
	if validDays > 398 {
		t.Fatalf("leaf validity %.1f days exceeds 398-day Safari cap", validDays)
	}
	hasLANIP := false
	hasLoop := false
	for _, ip := range parsed.IPAddresses {
		if ip.String() == "192.168.10.20" {
			hasLANIP = true
		}
		if ip.String() == "127.0.0.1" {
			hasLoop = true
		}
	}
	if !hasLANIP || !hasLoop {
		t.Fatalf("expected SANs to include 127.0.0.1 and 192.168.10.20, got %v", parsed.IPAddresses)
	}

	// RefreshIPs re-signs when bound IPs change
	prevFP := tm.FingerprintSHA256()
	if err := tm.RefreshIPs([]string{"10.0.0.5"}); err != nil {
		t.Fatalf("RefreshIPs: %v", err)
	}
	if tm.FingerprintSHA256() == prevFP {
		t.Fatalf("expected leaf cert re-signed when LAN IP changed")
	}
	leaf2, _ := tm.TLSConfig().GetCertificate(&tls.ClientHelloInfo{})
	parsed2, _ := x509.ParseCertificate(leaf2.Certificate[0])
	foundNew := false
	for _, ip := range parsed2.IPAddresses {
		if ip.String() == "10.0.0.5" {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("expected new SAN 10.0.0.5 after RefreshIPs, got %v", parsed2.IPAddresses)
	}

	// Reopening TLSManager reuses persisted root CA
	tm2, err := NewTLSManager(opts, []string{"10.0.0.5"})
	if err != nil {
		t.Fatalf("NewTLSManager reuse: %v", err)
	}
	if !bytes.Equal(tm2.CACertPEM(), caPEM) {
		t.Fatalf("expected persisted root CA reused across restarts")
	}
}

func TestTLSManagerCustomCertAndPairingValidation(t *testing.T) {
	dir := t.TempDir()
	// Half-configured cert without key must fail Normalize and NewTLSManager
	half := Options{RootDir: dir, HTTPS: true, TLSCertFile: "only.crt"}
	if err := half.Normalize(); err == nil {
		t.Fatalf("expected Normalize error when only cert is set")
	}
	if _, err := NewTLSManager(half, nil); err == nil {
		t.Fatalf("expected NewTLSManager error when only cert is set")
	}

	// Generate valid custom self-signed cert/key pair
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("gen key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "custom.local"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	certPath := filepath.Join(dir, "custom.crt")
	keyPath := filepath.Join(dir, "custom.key")
	keyDER, _ := x509.MarshalECPrivateKey(key)
	_ = os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
	_ = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600)

	tm, err := NewTLSManager(Options{RootDir: dir, HTTPS: true, TLSCertFile: certPath, TLSKeyFile: keyPath}, nil)
	if err != nil {
		t.Fatalf("NewTLSManager custom: %v", err)
	}
	if tm.Mode() != "custom" || len(tm.CACertPEM()) != 0 {
		t.Fatalf("expected custom mode with no downloadable local CA, got mode=%s caLen=%d", tm.Mode(), len(tm.CACertPEM()))
	}
}

func TestManagerSamePortHotToggleHTTPToHTTPSAndRedirect(t *testing.T) {
	root := t.TempDir()
	tlsDir := t.TempDir()
	mgr, err := NewManager(Options{
		RootDir: root,
		Host:    "127.0.0.1",
		Port:    0,
		TLSDir:  tlsDir,
		HTTPS:   false,
	}, true, HostActions{})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := mgr.Start(ctx)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer mgr.Close()

	port := st.Port
	if st.HTTPS || !strings.HasPrefix(st.PrimaryURL, "http://") {
		t.Fatalf("expected initial HTTP mode, got %+v", st)
	}

	// Authenticate host token over HTTP first
	httpClient := &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	baseHTTP := "http://127.0.0.1:" + itoa(port)
	req, _ := http.NewRequest(http.MethodPost, baseHTTP+"/api/host/config", strings.NewReader(`{"https":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-LanBeam-Host-Token", mgr.HostToken())
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("toggle https on: %v", err)
	}
	var cfgResp map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&cfgResp)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || cfgResp["schemeChanged"] != true || cfgResp["portChanged"] != false {
		t.Fatalf("expected same-port schemeChanged=true, got status=%d resp=%v", resp.StatusCode, cfgResp)
	}
	if mgr.Port() != port || !mgr.IsHTTPS() {
		t.Fatalf("expected port unchanged (%d==%d) and HTTPS enabled", mgr.Port(), port)
	}

	// Plain HTTP on the exact same port must 307 redirect to https://
	redirResp, err := httpClient.Get(baseHTTP + "/api/info")
	if err != nil {
		t.Fatalf("plain http after https toggle: %v", err)
	}
	_ = redirResp.Body.Close()
	if redirResp.StatusCode != http.StatusTemporaryRedirect {
		t.Fatalf("expected 307 redirect on plain HTTP, got %d", redirResp.StatusCode)
	}
	loc := redirResp.Header.Get("Location")
	if !strings.HasPrefix(loc, "https://127.0.0.1:"+itoa(port)+"/api/info") {
		t.Fatalf("unexpected redirect location: %q", loc)
	}

	// Download public root CA certificate over TLS (must verify with CA pool and never leak private key)
	tlsInsecureClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	baseHTTPS := "https://127.0.0.1:" + itoa(port)
	caResp, err := tlsInsecureClient.Get(baseHTTPS + "/api/tls/ca.crt")
	if err != nil {
		t.Fatalf("get ca.crt: %v", err)
	}
	caPEM, _ := io.ReadAll(caResp.Body)
	_ = caResp.Body.Close()
	if caResp.StatusCode != http.StatusOK || !bytes.Contains(caPEM, []byte("BEGIN CERTIFICATE")) || bytes.Contains(caPEM, []byte("PRIVATE KEY")) {
		t.Fatalf("invalid ca.crt response: status=%d", caResp.StatusCode)
	}

	// Verified TLS 1.3 handshake using downloaded root CA!
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		t.Fatalf("failed to append downloaded CA cert to pool")
	}
	verifiedClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: pool},
		},
	}
	infoResp, err := verifiedClient.Get(baseHTTPS + "/api/info")
	if err != nil {
		t.Fatalf("verified https /api/info failed: %v", err)
	}
	if infoResp.TLS == nil || infoResp.TLS.Version < tls.VersionTLS12 {
		t.Fatalf("expected TLS >= 1.2, got %+v", infoResp.TLS)
	}
	var info map[string]any
	_ = json.NewDecoder(infoResp.Body).Decode(&info)
	_ = infoResp.Body.Close()
	if info["https"] != true || info["tlsCaAvailable"] != true {
		t.Fatalf("expected https info flags, got %v", info)
	}
	if _, leaked := info["rootDir"]; leaked {
		t.Fatalf("remote /api/info leaked rootDir")
	}

	// Host bootstrap cookie over HTTPS must carry Secure flag
	noRedirVerified := &http.Client{
		Transport: verifiedClient.Transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	bootResp, err := noRedirVerified.Get(baseHTTPS + "/?host_token=" + url.QueryEscape(mgr.HostToken()))
	if err != nil {
		t.Fatalf("bootstrap https: %v", err)
	}
	_ = bootResp.Body.Close()
	foundSecureCookie := false
	for _, c := range bootResp.Cookies() {
		if c.Name == hostCookieName && c.Secure {
			foundSecureCookie = true
		}
	}
	if !foundSecureCookie {
		t.Fatalf("expected host cookie to have Secure=true over HTTPS, got %v", bootResp.Cookies())
	}

	// Toggle back to HTTP on same port
	offReq, _ := http.NewRequest(http.MethodPost, baseHTTPS+"/api/host/config", strings.NewReader(`{"https":false}`))
	offReq.Header.Set("Content-Type", "application/json")
	offReq.Header.Set("X-LanBeam-Host-Token", mgr.HostToken())
	offResp, err := verifiedClient.Do(offReq)
	if err != nil {
		t.Fatalf("toggle https off: %v", err)
	}
	_ = offResp.Body.Close()
	if mgr.IsHTTPS() || mgr.Port() != port {
		t.Fatalf("expected HTTPS off on same port %d", port)
	}
}

func itoa(n int) string {
	return (&url.URL{Host: "x:" + strings.TrimSpace(string(appendInt(nil, n)))}).Port()
}

func appendInt(dst []byte, n int) []byte {
	if n == 0 {
		return append(dst, '0')
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return append(dst, buf[i:]...)
}

func TestEmbeddedWebUIHTTPSGuardrails(t *testing.T) {
	htmlBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	for _, needle := range []string{`id="hs-https"`, `id="hs-tls-fingerprint"`, `id="hs-tls-ca-download"`, `/api/tls/ca.crt`, `id="hs-tls-cert"`, `id="hs-tls-key"`} {
		if !strings.Contains(string(htmlBytes), needle) {
			t.Fatalf("index.html missing %q", needle)
		}
	}
	for _, needle := range []string{`schemeChanged`, `tlsCaAvailable`, `tlsFingerprint`, `🔒 HTTPS`, `window.chrome && window.chrome.webview`, `res.bootstrapUrl`} {
		if !strings.Contains(string(appBytes), needle) {
			t.Fatalf("app.js missing %q", needle)
		}
	}
}
