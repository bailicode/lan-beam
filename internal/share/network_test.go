package share

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestClassifyNetworkProfileMatrix(t *testing.T) {
	cases := []struct {
		name      string
		signals   NetworkSignals
		profile   string
		risk      string
		untrusted bool
	}{
		{
			name:      "home private wifi wpa2",
			signals:   NetworkSignals{SSID: "MyHomeWiFi", Encryption: "WPA2-Personal", NetworkCategory: "Private", Wireless: true, Source: "windows"},
			profile:   NetworkProfileHome,
			risk:      "low",
			untrusted: false,
		},
		{
			name:      "home private ethernet",
			signals:   NetworkSignals{NetworkCategory: "Private", Source: "windows"},
			profile:   NetworkProfileHome,
			risk:      "low",
			untrusted: false,
		},
		{
			name:      "company domain joined",
			signals:   NetworkSignals{NetworkCategory: "Domain", DNSSuffix: "corp.example.com", Source: "windows"},
			profile:   NetworkProfileWork,
			risk:      "medium",
			untrusted: false,
		},
		{
			name:      "company wifi and corporate dns suffix",
			signals:   NetworkSignals{SSID: "Acme-Office", Encryption: "WPA2-Enterprise", NetworkCategory: "Private", DNSSuffix: "acme.internal", Wireless: true, Source: "windows"},
			profile:   NetworkProfileWork,
			risk:      "medium",
			untrusted: false,
		},
		{
			name:      "hotel open wifi",
			signals:   NetworkSignals{SSID: "Hotel-Guest-WiFi", Encryption: "Open", NetworkCategory: "Public", Wireless: true, Source: "windows"},
			profile:   NetworkProfilePublic,
			risk:      "high",
			untrusted: true,
		},
		{
			name:      "windows public network profile",
			signals:   NetworkSignals{NetworkCategory: "Public", Source: "windows"},
			profile:   NetworkProfilePublic,
			risk:      "high",
			untrusted: true,
		},
		{
			name:      "unsecured wifi despite private profile",
			signals:   NetworkSignals{SSID: "FreeCafe", Authentication: "Open", NetworkCategory: "Private", Wireless: true, Source: "windows"},
			profile:   NetworkProfilePublic,
			risk:      "high",
			untrusted: true,
		},
		{
			name:      "vpn or proxy overlay",
			signals:   NetworkSignals{SSID: "HomeWiFi", Encryption: "WPA2-Personal", NetworkCategory: "Private", Wireless: true, VPNOrProxy: true, VirtualAdapters: []string{"Clash TUN"}, Source: "windows"},
			profile:   NetworkProfileUnknown,
			risk:      "high",
			untrusted: true,
		},
		{
			name:      "unknown environment no signals",
			signals:   NetworkSignals{Source: "generic"},
			profile:   NetworkProfileUnknown,
			risk:      "high",
			untrusted: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile, risk, reasons := ClassifyNetwork(tc.signals)
			if profile != tc.profile || risk != tc.risk {
				t.Fatalf("ClassifyNetwork() = (%q,%q), want (%q,%q), reasons=%v", profile, risk, tc.profile, tc.risk, reasons)
			}
			if tc.untrusted && len(reasons) == 0 {
				t.Fatalf("untrusted profile must explain reasons")
			}
		})
	}
}

func TestNetworkFingerprintStableAndDistinct(t *testing.T) {
	a := NetworkSignals{SSID: "HomeNet", Encryption: "WPA2", NetworkCategory: "Private", DNSSuffix: "home.local"}
	b := NetworkSignals{SSID: "HomeNet", Encryption: "WPA2", NetworkCategory: "Private", DNSSuffix: "home.local"}
	c := NetworkSignals{SSID: "HotelNet", Encryption: "Open", NetworkCategory: "Public", DNSSuffix: "hotel.local"}
	fa, fb, fc := NetworkFingerprint(a), NetworkFingerprint(b), NetworkFingerprint(c)
	if len(fa) != 16 || fa != fb {
		t.Fatalf("fingerprint must be stable 16-hex: %q vs %q", fa, fb)
	}
	if fa == fc {
		t.Fatalf("different networks must have different fingerprints")
	}
}

func TestAssessNetworkPromptAndMemory(t *testing.T) {
	public := NetworkSignals{SSID: "Hotel-Guest", Encryption: "Open", NetworkCategory: "Public", Wireless: true, Source: "windows"}
	fp := NetworkFingerprint(public)

	a := assessNetwork(public, nil, false)
	if !a.Untrusted || !a.ShouldPrompt || a.Decision != "" || a.Fingerprint != fp {
		t.Fatalf("first public assessment should prompt: %+v", a)
	}
	b := assessNetwork(public, map[string]string{fp: NetworkDecisionDismissed}, false)
	if b.ShouldPrompt || b.Decision != NetworkDecisionDismissed {
		t.Fatalf("dismissed fingerprint must not prompt again: %+v", b)
	}
	c := assessNetwork(public, nil, true)
	if c.ShouldPrompt {
		t.Fatalf("already hardened (PIN+HTTPS) must not prompt: %+v", c)
	}
	home := NetworkSignals{SSID: "Home", Encryption: "WPA2", NetworkCategory: "Private", Wireless: true, Source: "windows"}
	if assessNetwork(home, nil, false).ShouldPrompt {
		t.Fatalf("home network must not prompt")
	}
}

func TestGenerateSixDigitPIN(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 200; i++ {
		pin, err := GenerateSixDigitPIN()
		if err != nil {
			t.Fatalf("GenerateSixDigitPIN: %v", err)
		}
		if len(pin) != 6 || strings.Trim(pin, "0123456789") != "" {
			t.Fatalf("expected 6-digit numeric PIN, got %q", pin)
		}
		seen[pin] = true
	}
	if len(seen) < 150 {
		t.Fatalf("PIN generator looks non-random: only %d unique values in 200 draws", len(seen))
	}
}

func TestNormalizeNetworkDecisions(t *testing.T) {
	validFP := NetworkFingerprint(NetworkSignals{SSID: "Hotel"})
	in := map[string]string{
		validFP:            NetworkDecisionDismissed,
		"bad-fp":           NetworkDecisionHardened,
		"0123456789abcdef": "bogus",
	}
	norm := NormalizeNetworkDecisions(in)
	if len(norm) != 1 || norm[validFP] != NetworkDecisionDismissed {
		t.Fatalf("unexpected normalized decisions: %+v", norm)
	}
	if NormalizeNetworkDecision("  dismissed ") != NetworkDecisionDismissed || NormalizeNetworkDecision("unknown") != "" {
		t.Fatalf("unexpected decision normalization")
	}
}

func TestHostNetworkAPIHostOnlyAndDecisionPersistence(t *testing.T) {
	dir := t.TempDir()
	var saved Options
	m, err := NewManager(Options{RootDir: dir, Host: "127.0.0.1", Port: 0}, true, HostActions{
		OnConfigChanged: func(opts Options) { saved = opts },
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	prev := networkDetectorFn
	signals := NetworkSignals{SSID: "Hotel-Guest", Encryption: "Open", NetworkCategory: "Public", Wireless: true, Source: "windows"}
	networkDetectorFn = func(decisions map[string]string, hardened bool) NetworkAssessment {
		return assessNetwork(signals, decisions, hardened)
	}
	t.Cleanup(func() { networkDetectorFn = prev })
	if _, err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer m.Close()

	client := &http.Client{}
	base := "http://127.0.0.1:" + strconv.Itoa(m.Port())
	req, _ := http.NewRequest(http.MethodGet, base+"/api/host/network", nil)
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET /api/host/network: %v", err)
	}
	var assess NetworkAssessment
	if err := json.NewDecoder(resp.Body).Decode(&assess); err != nil {
		t.Fatalf("decode assessment: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || assess.Profile != NetworkProfilePublic || !assess.ShouldPrompt {
		t.Fatalf("unexpected assessment status=%d %+v", resp.StatusCode, assess)
	}

	// Missing host token must be rejected (same loopback-only host guard as other /api/host/* routes).
	respNoToken, err := client.Get(base + "/api/host/network")
	if err != nil {
		t.Fatalf("unauthorized GET: %v", err)
	}
	_ = respNoToken.Body.Close()
	if respNoToken.StatusCode != http.StatusForbidden {
		t.Fatalf("missing host token must return 403, got %d", respNoToken.StatusCode)
	}

	body, _ := json.Marshal(map[string]string{
		"fingerprint": assess.Fingerprint,
		"decision":    NetworkDecisionDismissed,
	})
	req, _ = http.NewRequest(http.MethodPost, base+"/api/host/network/decision", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("POST decision: %v", err)
	}
	var after NetworkAssessment
	if err := json.NewDecoder(resp.Body).Decode(&after); err != nil {
		t.Fatalf("decode after: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || after.ShouldPrompt || after.Decision != NetworkDecisionDismissed {
		t.Fatalf("decision not remembered: status=%d %+v", resp.StatusCode, after)
	}
	if saved.NetworkDecisions[assess.Fingerprint] != NetworkDecisionDismissed {
		t.Fatalf("decision not propagated to OnConfigChanged: %+v", saved.NetworkDecisions)
	}

	// Clearing the decision restores the prompt.
	body, _ = json.Marshal(map[string]string{"fingerprint": assess.Fingerprint, "decision": ""})
	req, _ = http.NewRequest(http.MethodPost, base+"/api/host/network/decision", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("POST clear decision: %v", err)
	}
	var cleared NetworkAssessment
	_ = json.NewDecoder(resp.Body).Decode(&cleared)
	_ = resp.Body.Close()
	if !cleared.ShouldPrompt || cleared.Decision != "" {
		t.Fatalf("cleared decision should prompt again: %+v", cleared)
	}

	// Invalid decision payload must be rejected.
	body, _ = json.Marshal(map[string]string{"fingerprint": assess.Fingerprint, "decision": "bogus"})
	req, _ = http.NewRequest(http.MethodPost, base+"/api/host/network/decision", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("POST invalid decision: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid decision must return 400, got %d", resp.StatusCode)
	}
}

func TestNetworkDetectorSourceHasNoOutboundCalls(t *testing.T) {
	raw, err := os.ReadFile("network.go")
	if err != nil {
		t.Fatalf("read network.go: %v", err)
	}
	src := string(raw)
	for _, forbidden := range []string{"http.Get", "http.Post", "http.Client", "net.Dial", "net/http"} {
		if strings.Contains(src, forbidden) {
			t.Fatalf("network detector must not perform outbound network calls; found %q", forbidden)
		}
	}
}

func TestParseWindowsNetworkJSONEnumAndUTF8(t *testing.T) {
	raw := []byte(`{"profiles":[{"Name":"酒店WiFi","NetworkCategory":0},{"Name":"Office","NetworkCategory":2}],"dns":"corp.example.com","adapters":[{"Name":"以太网","InterfaceType":6,"Status":"Up"},{"Name":"Mihomo","InterfaceType":53,"Status":"Up"}]}`)
	var s NetworkSignals
	s.SSID = "酒店WiFi"
	parseWindowsNetworkJSON(raw, &s)
	if s.NetworkCategory != "Public" {
		t.Fatalf("numeric Public enum not decoded: %+v", s)
	}
	if s.DNSSuffix != "corp.example.com" {
		t.Fatalf("dns suffix lost: %+v", s)
	}
	if !s.VPNOrProxy || len(s.VirtualAdapters) != 1 || s.VirtualAdapters[0] != "Mihomo" {
		t.Fatalf("virtual adapter not detected: %+v", s)
	}
	assess := assessNetwork(s, nil, false)
	if !assess.Untrusted || !assess.ShouldPrompt {
		t.Fatalf("untrusted hotel/VPN network must prompt: %+v", assess)
	}
}
