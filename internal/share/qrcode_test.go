package share

import (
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
		{"v1_short", "http://10.0.0.1:8", 1, 21},
		{"v2_url", "http://192.168.1.100:8080/", 2, 25},
		{"v3_long_url", strings.Repeat("a", 50), 3, 29},
		{"v5_medium", strings.Repeat("b", 100), 5, 37},
		{"v7_version_info", strings.Repeat("c", 150), 7, 45},
		{"v10_max", strings.Repeat("d", 250), 10, 57},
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

			// Verify format info copies match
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
	if _, err := EncodeQR(strings.Repeat("x", 272)); err == nil {
		t.Fatal("expected error for payload exceeding Version 10 capacity")
	}
}
