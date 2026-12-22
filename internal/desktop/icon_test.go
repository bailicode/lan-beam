package desktop

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"testing"
)

func parseICOFrames(t *testing.T, ico []byte) (sizes []int, frames [][]byte) {
	t.Helper()
	if len(ico) < 6 {
		t.Fatalf("IconICO too short: %d bytes", len(ico))
	}
	if typ := binary.LittleEndian.Uint16(ico[2:4]); typ != 1 {
		t.Fatalf("IconICO type = %d, want 1 (ICO)", typ)
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if count != 7 {
		t.Fatalf("IconICO image count = %d, want 7", count)
	}
	sizes = make([]int, 0, count)
	frames = make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		off := 6 + 16*i
		w := int(ico[off])
		if w == 0 {
			w = 256
		}
		h := int(ico[off+1])
		if h == 0 {
			h = 256
		}
		if w != h {
			t.Fatalf("entry[%d] non-square header size = %dx%d", i, w, h)
		}
		dataSize := int(binary.LittleEndian.Uint32(ico[off+8 : off+12]))
		dataOffset := int(binary.LittleEndian.Uint32(ico[off+12 : off+16]))
		if dataOffset+dataSize > len(ico) {
			t.Fatalf("entry[%d] out of bounds: off=%d size=%d total=%d", i, dataOffset, dataSize, len(ico))
		}
		sizes = append(sizes, w)
		frames = append(frames, ico[dataOffset:dataOffset+dataSize])
	}
	return sizes, frames
}

func TestIconICOMultiSizeTransparentIntegrity(t *testing.T) {
	sizes, frames := parseICOFrames(t, IconICO)
	wantSizes := []int{16, 24, 32, 48, 64, 128, 256}
	for i, wantDim := range wantSizes {
		if sizes[i] != wantDim {
			t.Fatalf("entry[%d] header size = %dx%d, want %dx%d", i, sizes[i], sizes[i], wantDim, wantDim)
		}
		img, err := png.Decode(bytes.NewReader(frames[i]))
		if err != nil {
			t.Fatalf("entry[%d] (%dpx) PNG decode failed: %v", i, wantDim, err)
		}
		b := img.Bounds()
		if b.Dx() != wantDim || b.Dy() != wantDim {
			t.Fatalf("entry[%d] decoded PNG size = %dx%d, want %dx%d", i, b.Dx(), b.Dy(), wantDim, wantDim)
		}
		// All four corners must be fully transparent (rounded-square icon shape).
		corners := [][2]int{
			{0, 0},
			{wantDim - 1, 0},
			{0, wantDim - 1},
			{wantDim - 1, wantDim - 1},
		}
		for _, pt := range corners {
			_, _, _, a := img.At(pt[0], pt[1]).RGBA()
			if a != 0 {
				t.Fatalf("entry[%d] (%dpx) corner (%d,%d) alpha = %d, want 0 (transparent)", i, wantDim, pt[0], pt[1], a)
			}
		}
		// Verify new "域刻 L" brand palette on 256px icon.
		if wantDim == 256 {
			// Dark charcoal rounded-square background.
			r, g, bl, al := img.At(128, 16).RGBA()
			if (al>>8) != 255 || (r>>8) > 55 || (g>>8) > 55 || (bl>>8) > 65 {
				t.Fatalf("expected dark charcoal background at (128,16), got RGBA8=(%d,%d,%d,%d)", r>>8, g>>8, bl>>8, al>>8)
			}
			// Bright off-white circle (#F5F6F8).
			r, g, bl, al = img.At(128, 64).RGBA()
			if (al>>8) != 255 || (r>>8) < 230 || (g>>8) < 230 || (bl>>8) < 230 {
				t.Fatalf("expected off-white circle pixel at (128,64), got RGBA8=(%d,%d,%d,%d)", r>>8, g>>8, bl>>8, al>>8)
			}
			// Dark cut-out L vertical groove.
			r, g, bl, al = img.At(92, 128).RGBA()
			if (al>>8) != 255 || (r>>8) > 45 || (g>>8) > 45 || (bl>>8) > 55 {
				t.Fatalf("expected dark L vertical groove pixel at (92,128), got RGBA8=(%d,%d,%d,%d)", r>>8, g>>8, bl>>8, al>>8)
			}
			// Dark cut-out L horizontal groove.
			r, g, bl, al = img.At(128, 168).RGBA()
			if (al>>8) != 255 || (r>>8) > 45 || (g>>8) > 45 || (bl>>8) > 55 {
				t.Fatalf("expected dark L horizontal groove pixel at (128,168), got RGBA8=(%d,%d,%d,%d)", r>>8, g>>8, bl>>8, al>>8)
			}
		}
	}
}
