package share

import (
	"net"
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
