package desktop

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createTestZip(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range entries {
		w, wErr := zw.Create(name)
		if wErr != nil {
			t.Fatal(wErr)
		}
		if _, wErr := w.Write(data); wErr != nil {
			t.Fatal(wErr)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestExtractPortableBinaryFromZipAndZipSlipGuard(t *testing.T) {
	tmp := t.TempDir()

	// Valid portable archive extracts LanBeam.exe cleanly.
	goodZip := filepath.Join(tmp, "good.zip")
	createTestZip(t, goodZip, map[string][]byte{
		"LanBeam.portable": []byte("portable\n"),
		"LanBeam.exe":      []byte("NEW-BINARY-BYTES"),
	})
	dest := filepath.Join(tmp, "staging", "LanBeam.exe")
	if err := ExtractPortableBinaryFromZip(goodZip, "LanBeam.exe", dest); err != nil {
		t.Fatalf("ExtractPortableBinaryFromZip good: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || string(got) != "NEW-BINARY-BYTES" {
		t.Fatalf("extracted content = %q, err=%v", string(got), err)
	}

	// Zip-Slip path traversal must be rejected.
	evilZip := filepath.Join(tmp, "evil.zip")
	createTestZip(t, evilZip, map[string][]byte{
		"../LanBeam.exe": []byte("EVIL"),
	})
	if err := ExtractPortableBinaryFromZip(evilZip, "LanBeam.exe", filepath.Join(tmp, "out2", "LanBeam.exe")); err == nil {
		t.Fatal("expected Zip-Slip archive to be rejected")
	}

	// Missing target binary returns error.
	missZip := filepath.Join(tmp, "miss.zip")
	createTestZip(t, missZip, map[string][]byte{"README.md": []byte("hi")})
	if err := ExtractPortableBinaryFromZip(missZip, "LanBeam.exe", filepath.Join(tmp, "out3", "LanBeam.exe")); err == nil {
		t.Fatal("expected missing binary error")
	}
}

func TestBuildPortableReplacePowerShellScript(t *testing.T) {
	script := BuildPortableReplacePowerShellScript(
		12345,
		`C:\My Tools\测试目录\O'Brien\LanBeam.exe`,
		`C:\Temp\stage\LanBeam.exe`,
		`C:\Temp\stage`,
		[]string{"--portable", "--https", "--tray", "-p", "7010"},
	)

	for _, want := range []string{
		"$oldPid = 12345",
		`'C:\My Tools\测试目录\O''Brien\LanBeam.exe'`,
		"Wait-Process -Id $oldPid",
		"$backupExe = $currentExe + '.old'",
		"Move-Item -LiteralPath $backupExe -Destination $currentExe",
		"Start-Process -FilePath $currentExe -ArgumentList @('--portable', '-p', '7010')",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("replace script missing %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "'--https'") || strings.Contains(script, "'--tray'") {
		t.Fatalf("replace script must strip --https and --tray:\n%s", script)
	}
}
