package share

import (
	"net"
	"net/http/httptest"
	"testing"
)

func TestVirtualAddrClassificationAndScoring(t *testing.T) {
	cases := []struct {
		iface string
		ip    string
		want  bool
	}{
		{"以太网", "192.168.31.106", false},
		{"WLAN", "10.0.0.15", false},
		{"Mihomo", "198.18.0.1", true},
		{"Clash TUN", "198.18.1.2", true},
		{"CustomTUN", "198.19.0.1", true},
		{"Overlay", "100.64.10.2", true},
		{"vEthernet (WSL)", "172.27.208.1", true},
		{"VMware Network Adapter VMnet8", "192.168.9.1", true},
	}
	for _, tc := range cases {
		ip4 := net.ParseIP(tc.ip).To4()
		if got := isVirtualAddr(tc.iface, ip4); got != tc.want {
			t.Errorf("isVirtualAddr(%q, %q) = %v, want %v", tc.iface, tc.ip, got, tc.want)
		}
	}

	physScore := scoreIPv4(net.ParseIP("192.168.31.106").To4(), false)
	virtScore := scoreIPv4(net.ParseIP("198.18.0.1").To4(), true)
	if physScore <= virtScore {
		t.Fatalf("expected physical score (%d) > virtual score (%d)", physScore, virtScore)
	}
}

func TestValidateAndNormalizeBindHostRedLine(t *testing.T) {
	allowed := map[string]string{
		"":                DefaultHost,
		"   ":             DefaultHost,
		"lan":             DefaultHost,
		"LAN":             DefaultHost,
		"auto":            DefaultHost,
		"localhost":       "127.0.0.1",
		"127.0.0.1":       "127.0.0.1",
		"::1":             "::1",
		"[::1]":           "::1",
		"192.168.1.10":    "192.168.1.10",
		"10.0.0.5":        "10.0.0.5",
		"172.16.5.9":      "172.16.5.9",
		"fd00::1":         "fd00::1",
		"::ffff:10.0.0.1": "10.0.0.1",
	}
	for raw, want := range allowed {
		got, err := ValidateAndNormalizeBindHost(raw)
		if err != nil {
			t.Errorf("ValidateAndNormalizeBindHost(%q) unexpected error: %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("ValidateAndNormalizeBindHost(%q) = %q, want %q", raw, got, want)
		}
	}

	forbidden := []string{
		"0.0.0.0",
		"::",
		"[::]",
		"*",
		"0:0:0:0:0:0:0:0",
		"::ffff:0.0.0.0",
		"8.8.8.8",
		"1.1.1.1",
		"114.114.114.114",
		"100.64.1.2",
		"198.18.0.1",
		"169.254.1.1",
		"2001:4860:4860::8888",
		"example.com",
	}
	for _, raw := range forbidden {
		if got, err := ValidateAndNormalizeBindHost(raw); err == nil {
			t.Errorf("ValidateAndNormalizeBindHost(%q) = %q, expected error", raw, got)
		}
	}
}

func TestIsAllowedLANClientIP(t *testing.T) {
	allowed := []string{
		"127.0.0.1",
		"::1",
		"10.0.0.2",
		"172.16.0.1",
		"172.31.255.254",
		"192.168.1.20",
		"169.254.10.1",
		"fe80::1",
		"fd12:3456::1",
		"::ffff:192.168.1.5",
	}
	for _, s := range allowed {
		ip := net.ParseIP(s)
		if !IsAllowedLANClientIP(ip) {
			t.Errorf("expected IsAllowedLANClientIP(%q) = true", s)
		}
	}

	blocked := []string{
		"",
		"0.0.0.0",
		"::",
		"8.8.8.8",
		"1.1.1.1",
		"192.0.2.1",
		"100.64.0.1",
		"198.18.0.1",
		"224.0.0.1",
		"2001:4860:4860::8888",
		"ff02::1",
	}
	for _, s := range blocked {
		ip := net.ParseIP(s)
		if IsAllowedLANClientIP(ip) {
			t.Errorf("expected IsAllowedLANClientIP(%q) = false", s)
		}
	}

	reqPub := httptest.NewRequest("GET", "/api/info", nil)
	reqPub.RemoteAddr = "8.8.8.8:12345"
	if IsAllowedLANClientRequest(reqPub) {
		t.Fatal("expected public RemoteAddr rejected")
	}
	reqLAN := httptest.NewRequest("GET", "/api/info", nil)
	reqLAN.RemoteAddr = "192.168.31.8:12345"
	if !IsAllowedLANClientRequest(reqLAN) {
		t.Fatal("expected RFC1918 RemoteAddr allowed")
	}
}

func TestBindTargetsForHostSelection(t *testing.T) {
	// Physical NICs present -> select only physical RFC1918 IPs plus 127.0.0.1.
	mixed := []AddressInfo{
		{IP: "192.168.31.100", Interface: "WLAN", Virtual: false},
		{IP: "172.27.208.1", Interface: "vEthernet (WSL)", Virtual: true},
		{IP: "198.18.0.1", Interface: "Mihomo", Virtual: true},
	}
	req, opt, err := bindTargetsForHost(DefaultHost, true, mixed)
	if err != nil {
		t.Fatal(err)
	}
	if len(req) != 1 || req[0] != "127.0.0.1" {
		t.Fatalf("required = %v, want [127.0.0.1]", req)
	}
	if len(opt) != 1 || opt[0] != "192.168.31.100" {
		t.Fatalf("optional = %v, want [192.168.31.100]", opt)
	}

	// Only virtual RFC1918 NICs -> fall back to virtual RFC1918 IP, never 198.18/100.64.
	virtOnly := []AddressInfo{
		{IP: "172.27.208.1", Interface: "vEthernet (WSL)", Virtual: true},
		{IP: "198.18.0.1", Interface: "Mihomo", Virtual: true},
		{IP: "100.64.0.5", Interface: "Tailscale", Virtual: true},
	}
	req, opt, err = bindTargetsForHost(DefaultHost, true, virtOnly)
	if err != nil {
		t.Fatal(err)
	}
	if len(req) != 1 || req[0] != "127.0.0.1" || len(opt) != 1 || opt[0] != "172.27.208.1" {
		t.Fatalf("virtOnly got req=%v opt=%v, want [127.0.0.1] [172.27.208.1]", req, opt)
	}

	// Offline -> loopback only, never wildcard.
	req, opt, err = bindTargetsForHost(DefaultHost, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(req) != 1 || req[0] != "127.0.0.1" || len(opt) != 0 {
		t.Fatalf("offline got req=%v opt=%v, want [127.0.0.1] []", req, opt)
	}

	// Explicit LAN IP includes loopback when includeLoopback=true.
	req, opt, err = bindTargetsForHost("192.168.1.50", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(req) != 2 || req[0] != "127.0.0.1" || req[1] != "192.168.1.50" || len(opt) != 0 {
		t.Fatalf("explicit+loopback got req=%v opt=%v", req, opt)
	}
}

func TestListenLANWithFallbackRefusesWildcardAndPublicAndBindsOnlyPrivate(t *testing.T) {
	for _, bad := range []string{"0.0.0.0", "::", "*", "8.8.8.8"} {
		if res, err := ListenLANWithFallback(bad, 0, 1, true); err == nil {
			res.Close()
			t.Fatalf("ListenLANWithFallback(%q) succeeded, expected error", bad)
		}
	}

	res, err := ListenLANWithFallback(DefaultHost, 0, DefaultPortFallbackAttempts, true)
	if err != nil {
		t.Fatalf("ListenLANWithFallback(lan) failed: %v", err)
	}
	defer res.Close()
	if res.Port <= 0 {
		t.Fatalf("expected positive bound port, got %d", res.Port)
	}
	if !res.HasLoopback() {
		t.Fatalf("expected loopback bound in default lan mode, got %v", res.BoundIPs())
	}
	for _, ipStr := range res.BoundIPs() {
		ip := net.ParseIP(ipStr)
		if ip == nil || ip.IsUnspecified() || (!ip.IsLoopback() && !isPrivateLANIP(ip)) {
			t.Fatalf("unexpected non-LAN/wildcard bound IP %q", ipStr)
		}
	}
	ln := res.Listener()
	if ln == nil {
		t.Fatal("expected non-nil multiplexed listener")
	}
	if err := ln.Close(); err != nil {
		t.Fatalf("close multiplexed listener: %v", err)
	}
}
