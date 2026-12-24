package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeWinVersion(t *testing.T) {
	cases := map[string]string{
		"1.2.3":        "1.2.3.0",
		"v1.2.3":       "1.2.3.0",
		"v2.0.1-rc.1":  "2.0.1.0",
		"3.4.5-beta.2": "3.4.5.0",
		"0.1.0-pre.1":  "0.1.0.0",
		"v0.1.0-pre.1": "0.1.0.0",
	}
	for in, want := range cases {
		got, err := normalizeWinVersion(in)
		if err != nil || got != want {
			t.Fatalf("normalizeWinVersion(%q) = (%q, %v), want (%q, nil)", in, got, err, want)
		}
	}
	for _, bad := range []string{"bad", "pre-v0.1.0"} {
		if _, err := normalizeWinVersion(bad); err == nil {
			t.Fatalf("expected error for invalid version %q", bad)
		}
	}
}

func TestBuildICNSFromProjectIcon(t *testing.T) {
	icoPath := filepath.Join("..", "..", "internal", "desktop", "assets", "lanbeam.ico")
	icoData, err := os.ReadFile(icoPath)
	if err != nil {
		t.Fatalf("read project ico: %v", err)
	}
	icns, err := buildICNSFromICO(icoData)
	if err != nil {
		t.Fatalf("buildICNSFromICO: %v", err)
	}
	if len(icns) < 8 || string(icns[:4]) != "icns" {
		t.Fatalf("invalid icns magic: %q", icns[:min(4, len(icns))])
	}
	totalLen := int(binary.BigEndian.Uint32(icns[4:8]))
	if totalLen != len(icns) {
		t.Fatalf("icns header length = %d, actual = %d", totalLen, len(icns))
	}

	wantDims := map[string]int{
		"icp4": 16,
		"icp5": 32,
		"ic07": 128,
		"ic08": 256,
		"ic09": 512,
	}
	seen := make(map[string]bool)
	for off := 8; off < len(icns); {
		if off+8 > len(icns) {
			t.Fatalf("truncated chunk header at %d", off)
		}
		tag := string(icns[off : off+4])
		size := int(binary.BigEndian.Uint32(icns[off+4 : off+8]))
		if size < 8 || off+size > len(icns) {
			t.Fatalf("invalid chunk %s size %d at %d", tag, size, off)
		}
		payload := icns[off+8 : off+size]
		wantDim, ok := wantDims[tag]
		if !ok {
			t.Fatalf("unexpected icns chunk %q", tag)
		}
		img, err := png.Decode(bytes.NewReader(payload))
		if err != nil {
			t.Fatalf("chunk %s PNG decode failed: %v", tag, err)
		}
		if img.Bounds().Dx() != wantDim || img.Bounds().Dy() != wantDim {
			t.Fatalf("chunk %s dim = %dx%d, want %dx%d", tag, img.Bounds().Dx(), img.Bounds().Dy(), wantDim, wantDim)
		}
		_, _, _, a := img.At(0, 0).RGBA()
		if a != 0 {
			t.Fatalf("chunk %s corner (0,0) alpha = %d, want 0", tag, a)
		}
		seen[tag] = true
		off += size
	}
	if len(seen) != len(wantDims) {
		t.Fatalf("seen chunks = %v, want %v", seen, wantDims)
	}
}

func TestBuildPortableArchives(t *testing.T) {
	tmp := t.TempDir()
	winBin := filepath.Join(tmp, "win-src.exe")
	linuxBin := filepath.Join(tmp, "linux-src")
	licPath := filepath.Join(tmp, "LICENSE")
	outDir := filepath.Join(tmp, "dist")

	if err := os.WriteFile(winBin, []byte("MZ-dummy-win"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(linuxBin, []byte("ELF-dummy-linux"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(licPath, []byte("MIT License"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Windows Portable ZIP
	winZip, err := buildPortableArchive(portableOptions{
		OS:      "windows",
		Arch:    "x64",
		Version: "1.2.0",
		Binary:  winBin,
		License: licPath,
		OutDir:  outDir,
	})
	if err != nil {
		t.Fatalf("windows portable build: %v", err)
	}
	if filepath.Base(winZip) != "LanBeam-1.2.0-windows-x64-Portable.zip" {
		t.Fatalf("unexpected windows zip name: %q", filepath.Base(winZip))
	}
	zr, err := zip.OpenReader(winZip)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	winFiles := make(map[string]bool)
	for _, f := range zr.File {
		winFiles[f.Name] = true
	}
	for _, want := range []string{
		"LanBeam-1.2.0-windows-x64-Portable/LanBeam.exe",
		"LanBeam-1.2.0-windows-x64-Portable/LanBeam.portable",
		"LanBeam-1.2.0-windows-x64-Portable/LICENSE",
		"LanBeam-1.2.0-windows-x64-Portable/README-Portable.txt",
	} {
		if !winFiles[want] {
			t.Fatalf("missing %q in windows zip: %v", want, winFiles)
		}
	}

	// Linux Portable tar.gz
	linuxTar, err := buildPortableArchive(portableOptions{
		OS:      "linux",
		Arch:    "arm64",
		Version: "v1.2.0",
		Binary:  linuxBin,
		License: licPath,
		OutDir:  outDir,
	})
	if err != nil {
		t.Fatalf("linux portable build: %v", err)
	}
	if filepath.Base(linuxTar) != "LanBeam-1.2.0-linux-arm64-Portable.tar.gz" {
		t.Fatalf("unexpected linux tar name: %q", filepath.Base(linuxTar))
	}
	tf, err := os.Open(linuxTar)
	if err != nil {
		t.Fatal(err)
	}
	defer tf.Close()
	gr, err := gzip.NewReader(tf)
	if err != nil {
		t.Fatal(err)
	}
	defer gr.Close()
	tr := tar.NewReader(gr)
	linuxModes := make(map[string]int64)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		linuxModes[hdr.Name] = hdr.Mode
	}
	if mode, ok := linuxModes["LanBeam-1.2.0-linux-arm64-Portable/LanBeam"]; !ok || mode&0o111 == 0 {
		t.Fatalf("expected executable Linux LanBeam binary, got ok=%v mode=%o", ok, mode)
	}
	for _, want := range []string{
		"LanBeam-1.2.0-linux-arm64-Portable/LanBeam.portable",
		"LanBeam-1.2.0-linux-arm64-Portable/LICENSE",
		"LanBeam-1.2.0-linux-arm64-Portable/README-Portable.txt",
	} {
		if _, ok := linuxModes[want]; !ok {
			t.Fatalf("missing %q in linux tar.gz: %v", want, linuxModes)
		}
	}
}

func TestGenerateReleaseNotesAndChecksums(t *testing.T) {
	tmp := t.TempDir()
	const ver = "1.2.0"
	const tag = "v1.2.0"
	const repo = "bailicode/lan-beam"

	allFiles := []string{
		"LanBeam-1.2.0-windows-x64-Setup.exe",
		"LanBeam-1.2.0-windows-arm64-Setup.exe",
		"LanBeam-1.2.0-windows-x64-Portable.zip",
		"LanBeam-1.2.0-windows-arm64-Portable.zip",
		"LanBeam-1.2.0-darwin-x64.dmg",
		"LanBeam-1.2.0-darwin-arm64.dmg",
		"LanBeam-1.2.0-darwin-x64-Portable.zip",
		"LanBeam-1.2.0-darwin-arm64-Portable.zip",
		"LanBeam-1.2.0-linux-x64.deb",
		"LanBeam-1.2.0-linux-arm64.deb",
		"LanBeam-1.2.0-linux-x64.rpm",
		"LanBeam-1.2.0-linux-arm64.rpm",
		"LanBeam-1.2.0-linux-x64-Portable.tar.gz",
		"LanBeam-1.2.0-linux-arm64-Portable.tar.gz",
	}

	wantHashes := make(map[string]string, len(allFiles))
	for _, f := range allFiles {
		if !strings.HasPrefix(f, "LanBeam-") {
			t.Fatalf("asset %q does not start with LanBeam-", f)
		}
		data := []byte("payload:" + f)
		if err := os.WriteFile(filepath.Join(tmp, f), data, 0o644); err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(data)
		wantHashes[f] = hex.EncodeToString(h[:])
	}

	md, sums, err := generateReleaseNotes(tmp, ver, tag, repo)
	if err != nil {
		t.Fatalf("generateReleaseNotes: %v", err)
	}

	for _, want := range []string{
		"## Download",
		"| Package | x64 | ARM64 |",
		"| Windows installer |",
		"| Windows portable ZIP |",
		"| macOS DMG |",
		"| macOS portable ZIP |",
		"| Linux Debian (.deb) |",
		"| Linux RPM (.rpm) |",
		"| Linux portable tar.gz |",
		"[Intel](https://github.com/bailicode/lan-beam/releases/download/v1.2.0/LanBeam-1.2.0-darwin-x64.dmg)",
		"[Apple silicon](https://github.com/bailicode/lan-beam/releases/download/v1.2.0/LanBeam-1.2.0-darwin-arm64.dmg)",
		"[All release assets](https://github.com/bailicode/lan-beam/releases/tag/v1.2.0)",
		"<details>",
		"<summary>SHA-256 checksums</summary>",
		"| File | SHA-256 |",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("release notes missing %q:\n%s", want, md)
		}
	}

	for _, f := range allFiles {
		sumLine := fmt.Sprintf("%s  %s", wantHashes[f], f)
		if !strings.Contains(sums, sumLine) {
			t.Fatalf("SHA256SUMS missing %q:\n%s", sumLine, sums)
		}
		if !strings.Contains(md, fmt.Sprintf("| `%s` | `%s` |", f, wantHashes[f])) {
			t.Fatalf("markdown checksum table missing %s", f)
		}
	}

	// Partial asset directory must render em-dash for missing packages.
	partial := t.TempDir()
	if err := os.WriteFile(filepath.Join(partial, "LanBeam-1.2.0-windows-x64-Portable.zip"), []byte("only"), 0o644); err != nil {
		t.Fatal(err)
	}
	partialMD, _, err := generateReleaseNotes(partial, ver, tag, repo)
	if err != nil {
		t.Fatalf("partial generateReleaseNotes: %v", err)
	}
	if !strings.Contains(partialMD, "| Windows installer | — | — |") {
		t.Fatalf("expected em-dash placeholders for missing installer:\n%s", partialMD)
	}
}

func TestGenerateReleaseNotesPrereleaseTag(t *testing.T) {
	tmp := t.TempDir()
	const ver = "0.1.0-pre.1"
	const tag = "v0.1.0-pre.1"
	const repo = "bailicode/lan-beam"

	asset := "LanBeam-0.1.0-pre.1-windows-x64-Setup.exe"
	if err := os.WriteFile(filepath.Join(tmp, asset), []byte("setup-bin"), 0o644); err != nil {
		t.Fatal(err)
	}

	md, _, err := generateReleaseNotes(tmp, ver, tag, repo)
	if err != nil {
		t.Fatalf("generateReleaseNotes: %v", err)
	}

	wantLink := "https://github.com/bailicode/lan-beam/releases/download/v0.1.0-pre.1/LanBeam-0.1.0-pre.1-windows-x64-Setup.exe"
	wantTag := "https://github.com/bailicode/lan-beam/releases/tag/v0.1.0-pre.1"
	if !strings.Contains(md, wantLink) {
		t.Fatalf("expected pre-release download link %q in:\n%s", wantLink, md)
	}
	if !strings.Contains(md, wantTag) {
		t.Fatalf("expected pre-release tag link %q in:\n%s", wantTag, md)
	}
	if strings.Contains(md, "vv0.1.0-pre.1") {
		t.Fatalf("release notes mangled pre-release tag into vv0.1.0-pre.1:\n%s", md)
	}
}

func TestGenerateReleaseNotesWithIntro(t *testing.T) {
	tmp := t.TempDir()
	asset := "LanBeam-0.1.0-pre.1-windows-x64-Setup.exe"
	if err := os.WriteFile(filepath.Join(tmp, asset), []byte("setup-bin"), 0o644); err != nil {
		t.Fatal(err)
	}
	intro := "**LanBeam** intro line\n\n## 核心亮点\n\n- Fast LAN transfer\n"
	md, _, err := generateReleaseNotesWithIntro(tmp, "0.1.0-pre.1", "v0.1.0-pre.1", "bailicode/lan-beam", intro)
	if err != nil {
		t.Fatalf("generateReleaseNotesWithIntro: %v", err)
	}
	introIdx := strings.Index(md, "## 核心亮点")
	dlIdx := strings.Index(md, "## Download")
	if introIdx < 0 || dlIdx < 0 || introIdx >= dlIdx {
		t.Fatalf("expected intro before Download section (introIdx=%d dlIdx=%d):\n%s", introIdx, dlIdx, md)
	}
}

func TestExtractChangelogSectionAndReleaseNotes(t *testing.T) {
	sample := `# Changelog

## [Unreleased]

### 问题修复
<!-- empty placeholder -->

### 新功能
- **功能 A**：说明 A

## [1.2.0] - 2026-12-24

### 问题修复
- **登录口令**：修复设置页口令明文显示
- **文件上传**：修复特殊字符文件名报错

## v0.1.0-pre.1 - 2026-12-22

### 新功能
- 预览版首发
`
	if got := extractChangelogSection(sample, "1.2.0"); !strings.Contains(got, "- **登录口令**：修复设置页口令明文显示") || !strings.Contains(got, "- **文件上传**：修复特殊字符文件名报错") {
		t.Fatalf("unexpected exact [1.2.0] changelog:\n%s", got)
	}
	if got := extractChangelogSection(sample, "v0.1.0-pre.1"); !strings.Contains(got, "- 预览版首发") {
		t.Fatalf("unexpected exact v0.1.0-pre.1 changelog:\n%s", got)
	}

	// Empty version section must not fall back to [Unreleased].
	emptyVer := "## [Unreleased]\n\n### 新功能\n- 未来功能\n\n## v1.0.0 - 2026-12-20\n\n### 问题修复\n<!-- none -->\n"
	if got := extractChangelogSection(emptyVer, "1.0.0"); got != "" {
		t.Fatalf("expected empty exact version to stay empty, got:\n%s", got)
	}

	// Missing version falls back to [Unreleased], strips HTML comments, and prunes empty ### 问题修复.
	fallback := extractChangelogSection(sample, "2.0.0")
	if !strings.Contains(fallback, "### 新功能") || !strings.Contains(fallback, "- **功能 A**：说明 A") {
		t.Fatalf("expected unreleased fallback features, got:\n%s", fallback)
	}
	if strings.Contains(fallback, "### 问题修复") || strings.Contains(fallback, "<!--") {
		t.Fatalf("expected empty 问题修复 heading and HTML comment pruned, got:\n%s", fallback)
	}

	// Embedded into generated Release notes between intro and Download.
	tmp := t.TempDir()
	asset := "LanBeam-1.2.0-windows-x64-Setup.exe"
	if err := os.WriteFile(filepath.Join(tmp, asset), []byte("setup-bin"), 0o644); err != nil {
		t.Fatal(err)
	}
	intro := "**LanBeam** intro\n\n## 核心亮点\n\n- 亮点\n"
	md, _, err := generateReleaseNotesWithOptions(tmp, "1.2.0", "v1.2.0", "bailicode/lan-beam", intro, sample)
	if err != nil {
		t.Fatalf("generateReleaseNotesWithOptions: %v", err)
	}
	introIdx := strings.Index(md, "## 核心亮点")
	updIdx := strings.Index(md, "## 本次更新")
	fixIdx := strings.Index(md, "- **登录口令**：修复设置页口令明文显示")
	dlIdx := strings.Index(md, "## Download")
	if !(introIdx >= 0 && introIdx < updIdx && updIdx < fixIdx && fixIdx < dlIdx) {
		t.Fatalf("unexpected section order (intro=%d upd=%d fix=%d dl=%d):\n%s", introIdx, updIdx, fixIdx, dlIdx, md)
	}

	// Validate against real repository CHANGELOG.md.
	realRaw, err := os.ReadFile(filepath.Join("..", "..", "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("read repo CHANGELOG.md: %v", err)
	}
	realPre := extractChangelogSection(string(realRaw), "0.1.0-pre.1")
	if !strings.Contains(realPre, "Windows 极轻桌面端") {
		t.Fatalf("real CHANGELOG.md v0.1.0-pre.1 missing expected entry:\n%s", realPre)
	}
	realUnreleased := extractChangelogSection(string(realRaw), "9.9.9")
	for _, want := range []string{"Windows 桌面端文件/图片/文件夹选择无响应", "托盘空闲自动暂停共享", "敏感文本脱敏"} {
		if !strings.Contains(string(realRaw), want) {
			t.Fatalf("real CHANGELOG.md missing %q", want)
		}
	}
	if strings.Contains(realUnreleased, "<!--") {
		t.Fatalf("real CHANGELOG.md [Unreleased] must strip HTML comments:\n%s", realUnreleased)
	}
}

func TestBuildWindowsSysoFromProjectIcon(t *testing.T) {
	icoPath := filepath.Join("..", "..", "internal", "desktop", "assets", "lanbeam.ico")
	icoData, err := os.ReadFile(icoPath)
	if err != nil {
		t.Fatalf("read project ico: %v", err)
	}
	count := int(binary.LittleEndian.Uint16(icoData[4:6]))
	wantFrames := make([][]byte, 0, count)
	for i := 0; i < count; i++ {
		off := 6 + 16*i
		sz := int(binary.LittleEndian.Uint32(icoData[off+8 : off+12]))
		ptr := int(binary.LittleEndian.Uint32(icoData[off+12 : off+16]))
		wantFrames = append(wantFrames, icoData[ptr:ptr+sz])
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

	cases := []struct {
		goarch    string
		machine   uint16
		relocType uint16
	}{
		{goarch: "amd64", machine: 0x8664, relocType: 0x0003},
		{goarch: "arm64", machine: 0xAA64, relocType: 0x0002},
	}

	for _, tc := range cases {
		t.Run(tc.goarch, func(t *testing.T) {
			data, err := buildWindowsSysoFromICO(icoData, tc.goarch)
			if err != nil {
				t.Fatalf("buildWindowsSysoFromICO(%s): %v", tc.goarch, err)
			}
			if len(data) < 60 {
				t.Fatalf("syso too short: %d", len(data))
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
					t.Fatalf("RT_ICON id=%d payload mismatch", id)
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

func TestReleaseWorkflowAndTemplatesGuardrails(t *testing.T) {
	root := filepath.Join("..", "..")
	mustContain := func(rel string, tokens ...string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		text := string(raw)
		for _, tok := range tokens {
			if !strings.Contains(text, tok) {
				t.Fatalf("%s missing required token %q", rel, tok)
			}
		}
	}

	mustContain(".github/workflows/release.yml",
		"tags:",
		"'v*'",
		"workflow_dispatch:",
		"needs: [prepare, gate]",
		"build-windows:",
		"build-macos:",
		"build-linux:",
		"publish:",
		"LanBeam-${VERSION}-windows-x64-Setup.exe",
		"LanBeam-${VERSION}-windows-arm64-Portable.zip",
		"LanBeam-${VERSION}-darwin-x64.dmg",
		"LanBeam-${VERSION}-darwin-arm64-Portable.zip",
		"LanBeam-${VERSION}-linux-x64.deb",
		"LanBeam-${VERSION}-linux-arm64.rpm",
		"LanBeam-${VERSION}-linux-x64-Portable.tar.gz",
		"SHA256SUMS.txt",
		"packaging/release-intro.md",
		"--changelog CHANGELOG.md",
		"gh release",
	)
	mustContain("CHANGELOG.md",
		"## [Unreleased]",
		"### 问题修复",
	)
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err == nil {
		mustContain("AGENTS.md",
			"CHANGELOG.md",
			"### 问题修复",
		)
	}
	wfRaw, err := os.ReadFile(filepath.Join(root, ".github/workflows/release.yml"))
	if err != nil {
		t.Fatalf("read .github/workflows/release.yml: %v", err)
	}
	if strings.Contains(string(wfRaw), "pre-v") {
		t.Fatal(".github/workflows/release.yml must not contain deprecated pre-v tag convention")
	}
	mustContain("packaging/windows/installer.nsi",
		"Unicode true",
		"MultiUser.nsh",
		"MUI2.nsh",
		"MULTIUSER_INSTALLMODE_DEFAULT_CURRENTUSER",
		"MULTIUSER_USE_PROGRAMFILES64",
		`MUI_FINISHPAGE_RUN_FUNCTION "LaunchAppAsStandardUser"`,
		`Function LaunchAppAsStandardUser`,
		`$WINDIR\explorer.exe`,
		`MUI_LANGUAGE "SimpChinese"`,
		`MUI_LANGUAGE "English"`,
		`MUI_LANGUAGE "Japanese"`,
		`LangString SecCoreName ${LANG_JAPANESE}`,
		`LangString SecDesktopName ${LANG_JAPANESE}`,
		`LangString LaunchNowText ${LANG_JAPANESE}`,
		`LangString StopRunningMsg ${LANG_JAPANESE}`,
		"LANBeamTrayWindowClass",
	)
	nsiRaw, err := os.ReadFile(filepath.Join(root, "packaging/windows/installer.nsi"))
	if err != nil {
		t.Fatalf("read packaging/windows/installer.nsi: %v", err)
	}
	if strings.Contains(string(nsiRaw), `!define MUI_FINISHPAGE_RUN "$INSTDIR`) {
		t.Fatal(`packaging/windows/installer.nsi must not directly launch $INSTDIR executable from elevated finish page`)
	}
	mustContain("packaging/macos/Info.plist.tmpl",
		"<string>LanBeam</string>",
		"<string>AppIcon</string>",
		"<key>CFBundleLocalizations</key>",
		"<string>zh_CN</string>",
		"<string>ja</string>",
		"<string>en</string>",
		"__VERSION__",
	)
	mustContain("packaging/linux/nfpm.yaml.tmpl",
		"name: lanbeam",
		"dst: /usr/bin/LanBeam",
		"dst: /usr/bin/lanbeam",
		"lanbeam.desktop",
		"lanbeam.svg",
	)
	mustContain("packaging/linux/lanbeam.desktop",
		"Name=LanBeam",
		"Comment[zh_CN]=",
		"Comment[ja]=",
		"Exec=/usr/bin/LanBeam",
		"Icon=lanbeam",
	)
	mustContain("scripts/release/package-macos.sh",
		"ポータブルモード",
		"日本語ガイド",
	)
	if !strings.Contains(portableMarkerContent, "ポータブルモード") {
		t.Fatal("portableMarkerContent missing Japanese guidance")
	}
	if !strings.Contains(portableReadmeContent, "日本語ガイド") {
		t.Fatal("portableReadmeContent missing Japanese guide section")
	}
}
