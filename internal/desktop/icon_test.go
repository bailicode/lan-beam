package desktop

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"path/filepath"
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

func TestWindowsSysoIconParity(t *testing.T) {
	_, wantFrames := parseICOFrames(t, IconICO)
	cases := []struct {
		file      string
		machine   uint16
		relocType uint16
	}{
		{file: "resource_windows_amd64.syso", machine: 0x8664, relocType: 0x0003},
		{file: "resource_windows_arm64.syso", machine: 0xaa64, relocType: 0x0002},
	}

	readDataEntry := func(t *testing.T, rsrc []byte, langDirOff uint32) (uint32, uint32) {
		t.Helper()
		if int(langDirOff)+24 > len(rsrc) {
			t.Fatalf("lang dir out of bounds at %d", langDirOff)
		}
		dataEntryOff := binary.LittleEndian.Uint32(rsrc[langDirOff+20 : langDirOff+24])
		if int(dataEntryOff)+16 > len(rsrc) {
			t.Fatalf("data entry out of bounds at %d", dataEntryOff)
		}
		rva := binary.LittleEndian.Uint32(rsrc[dataEntryOff : dataEntryOff+4])
		size := binary.LittleEndian.Uint32(rsrc[dataEntryOff+4 : dataEntryOff+8])
		if int(rva)+int(size) > len(rsrc) {
			t.Fatalf("resource payload out of bounds: rva=%d size=%d len=%d", rva, size, len(rsrc))
		}
		return rva, size
	}

	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join("..", "..", tc.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read %s: %v", tc.file, err)
			}
			if len(data) < 60 {
				t.Fatalf("%s too short: %d", tc.file, len(data))
			}
			gotMachine := binary.LittleEndian.Uint16(data[0:2])
			nsec := binary.LittleEndian.Uint16(data[2:4])
			if gotMachine != tc.machine || nsec != 1 {
				t.Fatalf("COFF header mismatch: machine=0x%04x nsec=%d, want 0x%04x/1", gotMachine, nsec, tc.machine)
			}
			secName := string(bytes.TrimRight(data[20:28], "\x00"))
			if secName != ".rsrc" {
				t.Fatalf("section name = %q, want .rsrc", secName)
			}
			rsize := binary.LittleEndian.Uint32(data[36:40])
			rptr := binary.LittleEndian.Uint32(data[40:44])
			relptr := binary.LittleEndian.Uint32(data[44:48])
			nrel := int(binary.LittleEndian.Uint16(data[52:54]))
			if int(rptr)+int(rsize) > len(data) {
				t.Fatalf(".rsrc out of bounds: rptr=%d rsize=%d total=%d", rptr, rsize, len(data))
			}
			if nrel != len(wantFrames)+1 {
				t.Fatalf("reloc count = %d, want %d", nrel, len(wantFrames)+1)
			}
			for i := 0; i < nrel; i++ {
				roff := int(relptr) + 10*i
				if roff+10 > len(data) {
					t.Fatalf("reloc[%d] out of bounds", i)
				}
				rt := binary.LittleEndian.Uint16(data[roff+8 : roff+10])
				if rt != tc.relocType {
					t.Fatalf("reloc[%d] type = 0x%04x, want 0x%04x", i, rt, tc.relocType)
				}
			}

			rsrc := data[rptr : rptr+rsize]
			// Root dir has RT_ICON (id=3) and RT_GROUP_ICON (id=14).
			iconDirOff := binary.LittleEndian.Uint32(rsrc[20:24]) & 0x7fffffff
			grpDirOff := binary.LittleEndian.Uint32(rsrc[28:32]) & 0x7fffffff
			iconCount := int(binary.LittleEndian.Uint16(rsrc[iconDirOff+14 : iconDirOff+16]))
			if iconCount != len(wantFrames) {
				t.Fatalf("RT_ICON count = %d, want %d", iconCount, len(wantFrames))
			}
			for i, wantPNG := range wantFrames {
				eoff := int(iconDirOff) + 16 + 8*i
				id := binary.LittleEndian.Uint32(rsrc[eoff : eoff+4])
				if id != uint32(i+1) {
					t.Fatalf("RT_ICON entry[%d] id = %d, want %d", i, id, i+1)
				}
				langOff := binary.LittleEndian.Uint32(rsrc[eoff+4:eoff+8]) & 0x7fffffff
				rva, sz := readDataEntry(t, rsrc, langOff)
				gotPNG := rsrc[rva : rva+sz]
				if !bytes.Equal(gotPNG, wantPNG) {
					t.Fatalf("RT_ICON id=%d payload mismatch (got %d bytes, want %d bytes)", id, len(gotPNG), len(wantPNG))
				}
			}

			grpLangOff := binary.LittleEndian.Uint32(rsrc[grpDirOff+20:grpDirOff+24]) & 0x7fffffff
			grpRVA, grpSz := readDataEntry(t, rsrc, grpLangOff)
			grpData := rsrc[grpRVA : grpRVA+grpSz]
			if len(grpData) != 6+14*len(wantFrames) {
				t.Fatalf("RT_GROUP_ICON size = %d, want %d", len(grpData), 6+14*len(wantFrames))
			}
			if gotGrpCount := int(binary.LittleEndian.Uint16(grpData[4:6])); gotGrpCount != len(wantFrames) {
				t.Fatalf("RT_GROUP_ICON count = %d, want %d", gotGrpCount, len(wantFrames))
			}
		})
	}
}
