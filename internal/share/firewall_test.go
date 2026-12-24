package share

import (
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/bailicode/lan-beam/internal/i18n"
)

func TestAnalyzeWindowsFirewallSilentBlock(t *testing.T) {
	profileOut := `
Public Profile Settings: 
----------------------------------------------------------------------
State                                 ON
Firewall Policy                       BlockInbound,AllowOutbound
InboundUserNotification               Disable
`
	rulesOut := `
Rule Name:                            Other App
----------------------------------------------------------------------
Enabled:                              Yes
Direction:                            In
Profiles:                             Public
Protocol:                             TCP
LocalPort:                            9999
Program:                              C:\Other\app.exe
Action:                               Allow
`
	exe := `G:\AIDevlop\agent-vibercoding\saber\output\saber.exe`
	rep := AnalyzeWindowsFirewall(profileOut, rulesOut, exe, 7010)
	if !rep.Blocked {
		t.Fatalf("expected Blocked=true, got %+v", rep)
	}
	if !rep.SilentDrop {
		t.Fatalf("expected SilentDrop=true, got %+v", rep)
	}
	if rep.ExplicitBlock {
		t.Fatalf("expected ExplicitBlock=false, got %+v", rep)
	}
	if len(rep.FixCommands) < 2 || !strings.Contains(rep.FixCommands[0], exe) {
		t.Fatalf("unexpected FixCommands: %+v", rep.FixCommands)
	}
	if !strings.Contains(rep.FixCommands[0], "remoteip=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16") {
		t.Fatalf("expected private subnet remoteip restriction in FixCommands[0]: %q", rep.FixCommands[0])
	}
}

func TestAnalyzeWindowsFirewallExplicitBlockOverridesAllow(t *testing.T) {
	profileOut := `
Public Profile Settings:
State                                 ON
Firewall Policy                       BlockInbound,AllowOutbound
InboundUserNotification               Enable
`
	exe := `D:\local\bin\saber.exe`
	rulesOut := `
Rule Name:                            saber
----------------------------------------------------------------------
Enabled:                              Yes
Direction:                            In
Profiles:                             Public
Protocol:                             TCP
LocalPort:                            Any
Program:                              D:\local\bin\saber.exe
Action:                               Block

Rule Name:                            Saber Port 7010
----------------------------------------------------------------------
Enabled:                              Yes
Direction:                            In
Profiles:                             Public
Protocol:                             TCP
LocalPort:                            7010
Program:                              Any
Action:                               Allow
`
	rep := AnalyzeWindowsFirewall(profileOut, rulesOut, exe, 7010)
	if !rep.Blocked || !rep.ExplicitBlock {
		t.Fatalf("expected Blocked=true ExplicitBlock=true, got %+v", rep)
	}
	if len(rep.FixCommands) < 2 || !strings.Contains(rep.FixCommands[0], "delete rule") {
		t.Fatalf("expected delete rule fix command, got %+v", rep.FixCommands)
	}
}

func TestAnalyzeWindowsFirewallAllowedAndOff(t *testing.T) {
	profileOn := `
Private Profile Settings:
State                                 ON
Firewall Policy                       BlockInbound,AllowOutbound
`
	exe := `G:\saber\output\saber.exe`

	// Allowed by program path
	rulesProgAllow := `
Rule Name:                            Saber Share
----------------------------------------------------------------------
Enabled:                              Yes
Direction:                            In
Profiles:                             Domain,Private,Public
Protocol:                             TCP
LocalPort:                            Any
Program:                              g:\saber\output\saber.exe
Action:                               Allow
`
	if rep := AnalyzeWindowsFirewall(profileOn, rulesProgAllow, exe, 7010); rep.Blocked {
		t.Fatalf("expected Blocked=false when program allowed, got %+v", rep)
	}

	// Allowed by port range
	rulesPortAllow := `
Rule Name:                            Dev Range
----------------------------------------------------------------------
Enabled:                              Yes
Direction:                            In
Profiles:                             Private
Protocol:                             TCP
LocalPort:                            7005-7020
Program:                              Any
Action:                               Allow
`
	if rep := AnalyzeWindowsFirewall(profileOn, rulesPortAllow, exe, 7010); rep.Blocked {
		t.Fatalf("expected Blocked=false when port range allowed, got %+v", rep)
	}

	// Firewall OFF
	profileOff := `
Public Profile Settings:
State                                 OFF
Firewall Policy                       BlockInbound,AllowOutbound
`
	if rep := AnalyzeWindowsFirewall(profileOff, "", exe, 7010); rep.Blocked {
		t.Fatalf("expected Blocked=false when firewall is OFF, got %+v", rep)
	}
}

func TestAnalyzeWindowsFirewallLocalizedChinese(t *testing.T) {
	profileZH := `
公用配置文件 设置:
状态                                  启用
防火墙策略                            阻止入站,允许出站
入站用户通知                          禁用
`
	rep := AnalyzeWindowsFirewall(profileZH, "", `G:\saber.exe`, 7010)
	if !rep.Blocked || !rep.SilentDrop || rep.Profile != "Public" {
		t.Fatalf("localized Chinese parse failed: %+v", rep)
	}
}

func TestBuildWindowsFirewallFixScriptAndUTF16LE(t *testing.T) {
	exe := `C:\Users\O'Connor\中文目录\saber.exe`
	script := BuildWindowsFirewallFixScript(exe, "saber'old")
	if !strings.Contains(script, `'C:\Users\O''Connor\中文目录\saber.exe'`) {
		t.Fatalf("expected single-quote escaped path in script: %s", script)
	}
	if !strings.Contains(script, `delete rule name='saber''old'`) {
		t.Fatalf("expected escaped block rule delete in script: %s", script)
	}
	if !strings.Contains(script, `name='LANBeam'`) || !strings.Contains(script, `profile=any`) || !strings.Contains(script, `remoteip=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`) {
		t.Fatalf("expected LANBeam profile=any private remoteip allow rule in script: %s", script)
	}

	encoded := EncodePowerShellUTF16LE(script)
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64 decode failed: %v", err)
	}
	if len(raw)%2 != 0 {
		t.Fatalf("UTF-16LE byte length must be even, got %d", len(raw))
	}
	u16 := make([]uint16, len(raw)/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	decoded := string(utf16.Decode(u16))
	if decoded != script {
		t.Fatalf("UTF-16LE round-trip mismatch")
	}
}

func TestAnalyzeLinuxFirewall(t *testing.T) {
	ufwActive := `Status: active
To                         Action      From
--                         ------      ----
22/tcp                     ALLOW       Anywhere
`
	if rep := AnalyzeLinuxFirewall(ufwActive, "", "", 7010); !rep.Blocked || rep.Profile != "ufw" {
		t.Fatalf("expected ufw blocked=true, got %+v", rep)
	} else if len(rep.FixCommands) != 3 || !strings.Contains(rep.FixCommands[0], "192.168.0.0/16") || !strings.Contains(rep.FixCommands[1], "10.0.0.0/8") || !strings.Contains(rep.FixCommands[2], "172.16.0.0/12") {
		t.Fatalf("expected private subnet ufw fix commands, got %+v", rep.FixCommands)
	}
	ufwAllowed := ufwActive + "7010/tcp                   ALLOW       Anywhere\n"
	if rep := AnalyzeLinuxFirewall(ufwAllowed, "", "", 7010); rep.Blocked {
		t.Fatalf("expected ufw blocked=false when 7010/tcp allowed, got %+v", rep)
	}

	if rep := AnalyzeLinuxFirewall("", "running\n", "22/tcp 80/tcp\n", 7010); !rep.Blocked || rep.Profile != "firewalld" {
		t.Fatalf("expected firewalld blocked=true, got %+v", rep)
	}
	if rep := AnalyzeLinuxFirewall("", "running\n", "7010-7020/tcp\n", 7010); rep.Blocked {
		t.Fatalf("expected firewalld blocked=false for range, got %+v", rep)
	}
	if rep := AnalyzeLinuxFirewall("Status: inactive", "not running", "", 7010); rep.Blocked {
		t.Fatalf("expected inactive linux firewalls blocked=false, got %+v", rep)
	}
}

func TestAnalyzeWindowsFirewallReaderParity(t *testing.T) {
	profileOn := `
Public Profile Settings:
State                                 ON
Firewall Policy                       BlockInbound,AllowOutbound
InboundUserNotification               Disable
`
	profileZH := `
公用配置文件 设置:
状态                                  启用
防火墙策略                            阻止入站,允许出站
入站用户通知                          禁用
`
	profileOff := `
Public Profile Settings:
State                                 OFF
Firewall Policy                       BlockInbound,AllowOutbound
`
	rulesMulti := `
Rule Name:                            Other App
----------------------------------------------------------------------
Enabled:                              Yes
Direction:                            In
Profiles:                             Public
Protocol:                             TCP
LocalPort:                            9000
Program:                              C:\Other\app.exe
Action:                               Allow

Rule Name:                            LanBeam Block
----------------------------------------------------------------------
Enabled:                              Yes
Direction:                            In
Profiles:                             Public
Protocol:                             TCP
LocalPort:                            Any
Program:                              C:\Apps\lanbeam.exe
Action:                               Block
`
	exe := `C:\Apps\lanbeam.exe`

	cases := []struct {
		name    string
		profile string
		rules   string
	}{
		{"english_explicit_block", profileOn, rulesMulti},
		{"chinese_silent_block", profileZH, ""},
		{"firewall_off_short_circuit", profileOff, rulesMulti},
	}
	for _, tc := range cases {
		want := AnalyzeWindowsFirewall(tc.profile, tc.rules, exe, 7010)
		got := AnalyzeWindowsFirewallReader(tc.profile, strings.NewReader(tc.rules), exe, 7010)
		if got.Blocked != want.Blocked || got.Profile != want.Profile || got.SilentDrop != want.SilentDrop ||
			got.ExplicitBlock != want.ExplicitBlock || got.BlockRuleName != want.BlockRuleName {
			t.Errorf("%s mismatch: got %+v, want %+v", tc.name, got, want)
		}
	}

	// Ensure Reader is not read at all when firewall is OFF.
	offRep := AnalyzeWindowsFirewallReader(profileOff, nil, exe, 7010)
	if offRep.Blocked {
		t.Fatalf("expected Blocked=false when firewall is OFF with nil reader, got %+v", offRep)
	}
}

func TestAnalyzeWindowsFirewallLocalizedJapanese(t *testing.T) {
	exe := `C:\Apps\lanbeam.exe`

	// 1. Public profile with silent drop (BlockInbound + notification disabled)
	profilePublicJA := `
パブリック プロファイル 設定:
----------------------------------------------------------------------
状態                                  有効
ファイアウォール ポリシー             ブロック,許可
受信ユーザー通知                      無効
`
	rep := AnalyzeWindowsFirewallForLang(profilePublicJA, "", exe, 7010, i18n.LangJA)
	if !rep.Blocked || !rep.SilentDrop || rep.Profile != "Public" {
		t.Fatalf("JA public silent drop parse failed: %+v", rep)
	}
	if !strings.Contains(rep.Reason, "パブリック / Public") || !strings.Contains(rep.Reason, "7010") {
		t.Fatalf("expected localized JA reason, got %q", rep.Reason)
	}

	// 2. Private profile with explicit program allow rule in Japanese netsh output
	profilePrivateJA := `
プライベート プロファイル 設定:
----------------------------------------------------------------------
状態                                  有効
ファイアウォール ポリシー             BlockInbound,AllowOutbound
受信ユーザー通知                      有効
`
	rulesAllowJA := `
規則名:                               LANBeam
----------------------------------------------------------------------
有効:                                 はい
方向:                                 受信
プロファイル:                         ドメイン,プライベート,パブリック
プロトコル:                           TCP
ローカル ポート:                      任意
プログラム:                           C:\Apps\lanbeam.exe
操作:                                 許可
`
	if rep := AnalyzeWindowsFirewallForLang(profilePrivateJA, rulesAllowJA, exe, 7010, i18n.LangJA); rep.Blocked || rep.Profile != "Private" {
		t.Fatalf("JA private allow rule parse failed: %+v", rep)
	}

	// 3. Domain profile with explicit block rule overriding port allow rule
	profileDomainJA := `
ドメイン プロファイル 設定:
----------------------------------------------------------------------
状態                                  有効
ファイアウォール ポリシー             ブロック,許可
受信ユーザー通知                      有効
`
	rulesBlockJA := `
規則名:                               LANBeam Block JA
----------------------------------------------------------------------
有効:                                 はい
方向:                                 受信
プロファイル:                         ドメイン
プロトコル:                           TCP
ローカル ポート:                      任意
プログラム:                           C:\Apps\lanbeam.exe
操作:                                 ブロック

規則名:                               LANBeam Port 7010
----------------------------------------------------------------------
有効:                                 はい
方向:                                 受信
プロファイル:                         ドメイン
プロトコル:                           TCP
ローカル ポート:                      7010
プログラム:                           任意
操作:                                 許可
`
	blockRep := AnalyzeWindowsFirewallForLang(profileDomainJA, rulesBlockJA, exe, 7010, i18n.LangJA)
	if !blockRep.Blocked || !blockRep.ExplicitBlock || blockRep.Profile != "Domain" || blockRep.BlockRuleName != "LANBeam Block JA" {
		t.Fatalf("JA domain explicit block parse failed: %+v", blockRep)
	}
	if !strings.Contains(blockRep.Reason, "ドメイン / Domain") || !strings.Contains(blockRep.Reason, "LANBeam Block JA") {
		t.Fatalf("expected localized JA explicit block reason, got %q", blockRep.Reason)
	}

	// 4. Disabled rule (有効: いいえ) must not grant allow
	rulesDisabledJA := `
規則名:                               LANBeam Disabled
----------------------------------------------------------------------
有効:                                 いいえ
方向:                                 受信
プロファイル:                         プライベート
プロトコル:                           TCP
ローカル ポート:                      7010
プログラム:                           任意
操作:                                 許可
`
	if rep := AnalyzeWindowsFirewallForLang(profilePrivateJA, rulesDisabledJA, exe, 7010, i18n.LangEN); !rep.Blocked {
		t.Fatalf("expected disabled JA allow rule to stay blocked, got %+v", rep)
	} else if !strings.Contains(rep.Reason, "Private") || !strings.Contains(rep.Reason, "Windows Firewall") {
		t.Fatalf("expected English localized reason, got %q", rep.Reason)
	}

	// 5. Firewall OFF (状態: 無効) short-circuits to Blocked=false
	profileOffJA := `
パブリック プロファイル 設定:
状態                                  無効
ファイアウォール ポリシー             ブロック,許可
`
	if rep := AnalyzeWindowsFirewallForLang(profileOffJA, rulesBlockJA, exe, 7010, i18n.LangJA); rep.Blocked || rep.Profile != "Public" {
		t.Fatalf("expected JA firewall OFF to return Blocked=false, got %+v", rep)
	}

	// 6. Inbound Allow / Outbound Block ("許可,ブロック") must not falsely flag inbound as blocked
	profileAllowInJA := `
プライベート プロファイル 設定:
状態                                  有効
ファイアウォール ポリシー             許可,ブロック
`
	if rep := AnalyzeWindowsFirewallForLang(profileAllowInJA, "", exe, 7010, i18n.LangJA); rep.Blocked {
		t.Fatalf("expected inbound-allow JA policy not to be blocked, got %+v", rep)
	}

	// 7. parseNetshRules parity with AnalyzeWindowsFirewallReader on Japanese fixture
	parsed := parseNetshRules(rulesBlockJA)
	if len(parsed) != 2 || parsed[0].name != "LANBeam Block JA" || parsed[1].localPort != "7010" || parsed[1].program != "任意" {
		t.Fatalf("parseNetshRules JA mismatch: %+v", parsed)
	}

	// 8. Linux firewall diagnostic reasons localize across zh-CN / ja / en
	ufwActive := "Status: active\n22/tcp ALLOW Anywhere\n"
	repZH := AnalyzeLinuxFirewallForLang(ufwActive, "", "", 7010, i18n.LangZH)
	repJA := AnalyzeLinuxFirewallForLang(ufwActive, "", "", 7010, i18n.LangJA)
	repEN := AnalyzeLinuxFirewallForLang(ufwActive, "", "", 7010, i18n.LangEN)
	if !strings.Contains(repZH.Reason, "防火墙") || !strings.Contains(repJA.Reason, "ファイアウォール") || !strings.Contains(repEN.Reason, "Linux firewall (ufw)") {
		t.Fatalf("unexpected localized Linux ufw reasons: zh=%q ja=%q en=%q", repZH.Reason, repJA.Reason, repEN.Reason)
	}
}
