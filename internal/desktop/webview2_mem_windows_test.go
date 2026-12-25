//go:build windows

package desktop

import (
	"strings"
	"testing"
)

func TestWebView2LowMemoryArgsAndGUID(t *testing.T) {
	args := webView2BrowserArgs()
	if len(args) == 0 {
		t.Fatal("webView2BrowserArgs() returned empty slice")
	}

	seen := make(map[string]bool, len(args))
	for _, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\r\n") {
			t.Fatalf("invalid browser arg token %q (empty or contains whitespace)", a)
		}
		seen[a] = true
	}

	for _, required := range []string{
		"--disable-gpu",
		"--disable-gpu-compositing",
		"--disable-software-rasterizer",
		"--renderer-process-limit=1",
		"--num-raster-threads=1",
		"--enable-low-end-device-mode",
		"--js-flags=--optimize-for-size",
	} {
		if !seen[required] {
			t.Errorf("webView2BrowserArgs() missing required low-memory flag %q", required)
		}
	}

	// IID_ICoreWebView2_19: {6921F954-79B0-437F-A997-C85811897C68}
	wantTail := [8]byte{0xA9, 0x97, 0xC8, 0x58, 0x11, 0x89, 0x7C, 0x68}
	if iidICoreWebView2_19.Data1 != 0x6921F954 ||
		iidICoreWebView2_19.Data2 != 0x79B0 ||
		iidICoreWebView2_19.Data3 != 0x437F ||
		iidICoreWebView2_19.Data4 != wantTail {
		t.Fatalf("iidICoreWebView2_19 mismatch: got %+v", iidICoreWebView2_19)
	}

	if got := collectProcessTreePIDs(0); len(got) != 0 {
		t.Fatalf("collectProcessTreePIDs(0) = %v, want empty", got)
	}
	spkiArgs := webView2BrowserArgsWithSPKI([]string{"abc123==", "def456==", "abc123=="})
	foundPin := false
	for _, a := range spkiArgs {
		if a == "--ignore-certificate-errors-spki-list=abc123==,def456==" {
			foundPin = true
		}
		if a == "--ignore-certificate-errors" {
			t.Fatalf("must never globally disable TLS verification")
		}
	}
	if !foundPin {
		t.Fatalf("expected deduplicated SPKI pin arg, got %v", spkiArgs)
	}
	TrimOwnMemory()
}
