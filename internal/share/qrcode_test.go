package share

import (
	"fmt"
	"strings"
	"testing"
)

func TestEncodeQRVersionsAndInvariants(t *testing.T) {
	cases := []struct {
		name        string
		payload     string
		wantVersion int
		wantSize    int
	}{
		{"v3_short", "http://10.0.0.1:8", 3, 29},
		{"v4_url", "http://192.168.1.100:8080/", 4, 33},
		{"v6_long_url", strings.Repeat("a", 50), 6, 41},
		{"v8_version_info", strings.Repeat("c", 70), 8, 49},
		{"v10_max", strings.Repeat("d", 119), 10, 57},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			qr, err := EncodeQR(tc.payload)
			if err != nil {
				t.Fatalf("EncodeQR failed: %v", err)
			}
			if qr.Version != tc.wantVersion {
				t.Errorf("version = %d, want %d", qr.Version, tc.wantVersion)
			}
			if qr.Size != tc.wantSize {
				t.Errorf("size = %d, want %d", qr.Size, tc.wantSize)
			}
			if len(qr.Modules) != qr.Size || len(qr.Modules[0]) != qr.Size {
				t.Fatalf("invalid matrix dimensions")
			}

			// Verify 3 finder pattern centers and outer borders
			checkFinder := func(top, left int) {
				for r := 0; r < 7; r++ {
					for c := 0; c < 7; c++ {
						want := r == 0 || r == 6 || c == 0 || c == 6 || (r >= 2 && r <= 4 && c >= 2 && c <= 4)
						if qr.Modules[top+r][left+c] != want {
							t.Errorf("finder mismatch at (%d,%d) for origin (%d,%d)", r, c, top, left)
						}
					}
				}
			}
			checkFinder(0, 0)
			checkFinder(0, qr.Size-7)
			checkFinder(qr.Size-7, 0)

			// Verify timing patterns
			for i := 8; i < qr.Size-8; i++ {
				want := i%2 == 0
				if qr.Modules[6][i] != want {
					t.Errorf("horizontal timing mismatch at col %d", i)
				}
				if qr.Modules[i][6] != want {
					t.Errorf("vertical timing mismatch at row %d", i)
				}
			}

			// Verify dark module
			if !qr.Modules[qr.Size-8][8] {
				t.Errorf("dark module at (%d, 8) must be true", qr.Size-8)
			}

			// Verify format info copies match and use ECC Level H (0b10)
			copy1 := [15]bool{
				qr.Modules[8][0], qr.Modules[8][1], qr.Modules[8][2], qr.Modules[8][3],
				qr.Modules[8][4], qr.Modules[8][5], qr.Modules[8][7], qr.Modules[8][8],
				qr.Modules[7][8], qr.Modules[5][8], qr.Modules[4][8], qr.Modules[3][8],
				qr.Modules[2][8], qr.Modules[1][8], qr.Modules[0][8],
			}
			var copy2 [15]bool
			for i := 0; i < 7; i++ {
				copy2[i] = qr.Modules[qr.Size-1-i][8]
			}
			for i := 0; i < 8; i++ {
				copy2[7+i] = qr.Modules[8][qr.Size-8+i]
			}
			if copy1 != copy2 {
				t.Errorf("format info copies mismatch: %v vs %v", copy1, copy2)
			}
			gotBits := 0
			for i, bit := range copy1 {
				if bit {
					gotBits |= 1 << uint(14-i)
				}
			}
			matchedH := false
			for mask := 0; mask < 8; mask++ {
				if computeFormatInfoBits(0b10, mask) == gotBits {
					matchedH = true
				}
				if computeFormatInfoBits(0b01, mask) == gotBits {
					t.Fatalf("format info still uses ECC Level L (mask %d)", mask)
				}
			}
			if !matchedH {
				t.Fatalf("format info 0x%04x does not match any ECC Level H mask", gotBits)
			}

			// Render checks
			term := qr.RenderTerminal(false)
			if len(term) == 0 || !strings.ContainsRune(term, '█') {
				t.Errorf("terminal render output looks empty")
			}
			termANSI := qr.RenderTerminal(true)
			if !strings.Contains(termANSI, "\x1b[30;47m") {
				t.Errorf("ANSI terminal render missing contrast escape codes")
			}
			svg := qr.RenderSVG()
			if !strings.HasPrefix(svg, "<svg ") || !strings.HasSuffix(svg, "</svg>") {
				t.Errorf("invalid SVG output")
			}
		})
	}
}

func TestEncodeQRTooLarge(t *testing.T) {
	if _, err := EncodeQR(strings.Repeat("x", 120)); err == nil {
		t.Fatal("expected error for payload exceeding Version 10 Level H capacity (119 bytes)")
	}
}

func TestRenderSVGCenterLogoGuardrails(t *testing.T) {
	qr, err := EncodeQR("http://192.168.1.100:7010")
	if err != nil {
		t.Fatal(err)
	}

	svg := qr.RenderSVG()
	for _, want := range []string{
		`lb-qr-logo-bg`, // namespaced gradient from web/logo.svg
		`M 138.70 100`,  // the white "L" glyph path of the project logo
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 160"`,
		`fill="#ffffff"`, // white knockout behind the logo
		`fill="#111827"`, // QR dark modules
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("RenderSVG missing %q", want)
		}
	}
	if strings.Contains(qr.RenderTerminal(false), "138.70") {
		t.Fatal("terminal QR should stay a pure QR code without the logo")
	}

	// Center knockout must stay well inside the 30% ECC Level H budget.
	for _, size := range []int{21, 25, 29, 33, 37, 41, 45, 49, 53, 57} {
		logo := qrLogoModules(size)
		if logo < 5 || logo > 11 || logo%2 == 0 {
			t.Fatalf("invalid logo modules %d for QR size %d", logo, size)
		}
		ratio := float64(logo*logo) / float64(size*size)
		if ratio > 0.10 {
			t.Fatalf("logo area %.1f%% exceeds 10%% ECC H safety budget for size %d", ratio*100, size)
		}
		start := (size - logo) / 2
		wantRect := fmt.Sprintf(`<rect x="%d" y="%d" width="%d" height="%d" fill="#ffffff"/>`,
			start+4, start+4, logo, logo)
		testQR := &QRCode{Size: size, Modules: newBoolMatrix(size)}
		if !strings.Contains(testQR.RenderSVG(), wantRect) {
			t.Errorf("size %d: expected centered white knockout %q", size, wantRect)
		}
	}
}
