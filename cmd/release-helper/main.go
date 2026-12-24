package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	appName            = "LanBeam"
	portableMarkerName = "LanBeam.portable"
)

const portableMarkerContent = `# Keep this file next to LanBeam to enable Portable Mode.
# 保留此文件在 LanBeam 同级目录即可启用便携模式：
# 配置与缓存将保存在旁边的 data/ 目录中，不在系统目录留痕。
# このファイルを LanBeam と同じフォルダに置くとポータブルモードが有効になります：
# 設定とキャッシュは隣の data/ フォルダに保存され、システム領域には書き込みません。
`

const portableReadmeContent = `LanBeam Portable Mode / 便携绿色版说明 / ポータブル版ガイド
=========================================================

中文说明：
1. 本压缩包内置 LanBeam.portable 标记文件，解压到任意可写目录（如 U 盘）即可运行。
2. 便携模式下，配置文件 (config.json) 与 WebView2 缓存全部保存在本目录旁的 data/ 文件夹中，不会写入系统用户目录。
3. 也可以通过命令行参数强制开启便携模式：LanBeam --portable
4. 如需升级版本，保留 data/ 目录并替换可执行文件（macOS 为 LanBeam.app）即可。
5. Linux 首次运行如遇权限问题，请执行：chmod +x LanBeam && ./LanBeam

日本語ガイド：
1. 本アーカイブには LanBeam.portable マーカーファイルが含まれており、書き込み可能な任意のフォルダ（USB メモリなど）に展開してそのまま起動できます。
2. ポータブルモードでは、設定ファイル (config.json) と WebView2 キャッシュは隣の data/ フォルダに保存され、OS のユーザーディレクトリには書き込みません。
3. コマンドライン引数で強制的にポータブルモードを有効にすることもできます：LanBeam --portable
4. アップグレード時は data/ フォルダを残したまま実行ファイル（macOS は LanBeam.app）を置き換えてください。
5. Linux で初回起動時に実行権限が必要な場合は次を実行してください：chmod +x LanBeam && ./LanBeam

English Guide:
1. This archive includes the LanBeam.portable marker file. Extract to any writable folder (or USB drive) and run.
2. In portable mode, config.json and WebView2 cache are stored in the adjacent data/ folder instead of OS user directories.
3. You can also force portable mode via CLI flag: LanBeam --portable
4. To upgrade, keep your data/ folder and replace the executable (or LanBeam.app on macOS).
5. On Linux, run: chmod +x LanBeam && ./LanBeam
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: release-helper <icns|syso|portable|notes|winver> [flags]")
		os.Exit(1)
	}
	var err error
	switch os.Args[1] {
	case "icns":
		err = cmdICNS(os.Args[2:])
	case "syso":
		err = cmdSyso(os.Args[2:])
	case "portable":
		err = cmdPortable(os.Args[2:])
	case "notes":
		err = cmdNotes(os.Args[2:])
	case "winver":
		err = cmdWinVer(os.Args[2:])
	default:
		err = fmt.Errorf("unknown subcommand %q (expected icns, syso, portable, notes, or winver)", os.Args[1])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "release-helper %s error: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

// --- winver ---

var semverCoreRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)`)

func normalizeWinVersion(raw string) (string, error) {
	m := semverCoreRe.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return "", fmt.Errorf("invalid semver %q", raw)
	}
	parts := make([]int, 3)
	for i := 0; i < 3; i++ {
		v, err := strconv.Atoi(m[i+1])
		if err != nil || v < 0 || v > 65535 {
			return "", fmt.Errorf("version component out of range in %q", raw)
		}
		parts[i] = v
	}
	return fmt.Sprintf("%d.%d.%d.0", parts[0], parts[1], parts[2]), nil
}

func cmdWinVer(args []string) error {
	fs := flag.NewFlagSet("winver", flag.ContinueOnError)
	ver := fs.String("version", "", "SemVer version string (e.g. 1.2.0 or v1.2.0-rc.1)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	out, err := normalizeWinVersion(*ver)
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

// --- icns ---

func cmdICNS(args []string) error {
	fs := flag.NewFlagSet("icns", flag.ContinueOnError)
	icoPath := fs.String("ico", "", "Input multi-size PNG-encoded .ico file")
	outPath := fs.String("out", "", "Output .icns file path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *icoPath == "" || *outPath == "" {
		return errors.New("both --ico and --out are required")
	}
	icoData, err := os.ReadFile(*icoPath)
	if err != nil {
		return err
	}
	icnsData, err := buildICNSFromICO(icoData)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(*outPath, icnsData, 0o644)
}

func buildICNSFromICO(ico []byte) ([]byte, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		return nil, errors.New("invalid ICO header")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if count <= 0 || len(ico) < 6+16*count {
		return nil, errors.New("invalid ICO directory entries")
	}

	frames := make(map[int][]byte, count)
	for i := 0; i < count; i++ {
		off := 6 + 16*i
		w := int(ico[off])
		if w == 0 {
			w = 256
		}
		size := int(binary.LittleEndian.Uint32(ico[off+8 : off+12]))
		offset := int(binary.LittleEndian.Uint32(ico[off+12 : off+16]))
		if size <= 0 || offset < 0 || offset+size > len(ico) {
			return nil, fmt.Errorf("ICO entry %d out of bounds", i)
		}
		raw := ico[offset : offset+size]
		if !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) {
			return nil, fmt.Errorf("ICO entry %d (%dpx) is not PNG-encoded", i, w)
		}
		frames[w] = raw
	}

	png256, ok := frames[256]
	if !ok {
		return nil, errors.New("ICO must contain a 256x256 PNG frame")
	}
	img256, err := png.Decode(bytes.NewReader(png256))
	if err != nil {
		return nil, fmt.Errorf("decode 256px PNG: %w", err)
	}
	srcNRGBA := toNRGBA(img256)

	if _, ok := frames[128]; !ok {
		b, err := encodePNG(downscale2x(srcNRGBA))
		if err != nil {
			return nil, err
		}
		frames[128] = b
	}
	if _, ok := frames[512]; !ok {
		b, err := encodePNG(resizeBilinear(srcNRGBA, 512, 512))
		if err != nil {
			return nil, err
		}
		frames[512] = b
	}
	if _, ok := frames[16]; !ok {
		b, err := encodePNG(resizeBilinear(srcNRGBA, 16, 16))
		if err != nil {
			return nil, err
		}
		frames[16] = b
	}
	if _, ok := frames[32]; !ok {
		b, err := encodePNG(resizeBilinear(srcNRGBA, 32, 32))
		if err != nil {
			return nil, err
		}
		frames[32] = b
	}

	type icnsChunk struct {
		tag  string
		size int
	}
	specs := []icnsChunk{
		{"icp4", 16},
		{"icp5", 32},
		{"ic07", 128},
		{"ic08", 256},
		{"ic09", 512},
	}

	total := 8
	for _, s := range specs {
		total += 8 + len(frames[s.size])
	}
	var out bytes.Buffer
	out.Grow(total)
	out.WriteString("icns")
	_ = binary.Write(&out, binary.BigEndian, uint32(total))
	for _, s := range specs {
		data := frames[s.size]
		out.WriteString(s.tag)
		_ = binary.Write(&out, binary.BigEndian, uint32(8+len(data)))
		out.Write(data)
	}
	return out.Bytes(), nil
}

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok && n.Bounds().Min == (image.Point{}) {
		return n
	}
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			dst.Set(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)))
		}
	}
	return dst
}

func downscale2x(src *image.NRGBA) *image.NRGBA {
	w := src.Bounds().Dx() / 2
	h := src.Bounds().Dy() / 2
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var rSum, gSum, bSum, aSum uint32
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					c := src.NRGBAAt(x*2+dx, y*2+dy)
					a := uint32(c.A)
					rSum += uint32(c.R) * a
					gSum += uint32(c.G) * a
					bSum += uint32(c.B) * a
					aSum += a
				}
			}
			outA := uint8((aSum + 2) / 4)
			if aSum == 0 {
				dst.SetNRGBA(x, y, color.NRGBA{})
				continue
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8((rSum + aSum/2) / aSum),
				G: uint8((gSum + aSum/2) / aSum),
				B: uint8((bSum + aSum/2) / aSum),
				A: outA,
			})
		}
	}
	return dst
}

func resizeBilinear(src *image.NRGBA, dstW, dstH int) *image.NRGBA {
	sw := float64(src.Bounds().Dx())
	sh := float64(src.Bounds().Dy())
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		fy := (float64(y)+0.5)*sh/float64(dstH) - 0.5
		if fy < 0 {
			fy = 0
		}
		if fy > sh-1 {
			fy = sh - 1
		}
		y0 := int(fy)
		y1 := y0 + 1
		if y1 >= int(sh) {
			y1 = int(sh) - 1
		}
		wy := fy - float64(y0)
		for x := 0; x < dstW; x++ {
			fx := (float64(x)+0.5)*sw/float64(dstW) - 0.5
			if fx < 0 {
				fx = 0
			}
			if fx > sw-1 {
				fx = sw - 1
			}
			x0 := int(fx)
			x1 := x0 + 1
			if x1 >= int(sw) {
				x1 = int(sw) - 1
			}
			wx := fx - float64(x0)

			c00 := src.NRGBAAt(x0, y0)
			c10 := src.NRGBAAt(x1, y0)
			c01 := src.NRGBAAt(x0, y1)
			c11 := src.NRGBAAt(x1, y1)

			w00 := (1 - wx) * (1 - wy)
			w10 := wx * (1 - wy)
			w01 := (1 - wx) * wy
			w11 := wx * wy

			// Premultiply alpha for clean transparent edges.
			a00, a10, a01, a11 := float64(c00.A), float64(c10.A), float64(c01.A), float64(c11.A)
			a := a00*w00 + a10*w10 + a01*w01 + a11*w11
			if a <= 0.5 {
				dst.SetNRGBA(x, y, color.NRGBA{})
				continue
			}
			r := (float64(c00.R)*a00*w00 + float64(c10.R)*a10*w10 + float64(c01.R)*a01*w01 + float64(c11.R)*a11*w11) / a
			g := (float64(c00.G)*a00*w00 + float64(c10.G)*a10*w10 + float64(c01.G)*a01*w01 + float64(c11.G)*a11*w11) / a
			b := (float64(c00.B)*a00*w00 + float64(c10.B)*a10*w10 + float64(c01.B)*a01*w01 + float64(c11.B)*a11*w11) / a
			dst.SetNRGBA(x, y, color.NRGBA{
				R: clampU8(r),
				G: clampU8(g),
				B: clampU8(b),
				A: clampU8(a),
			})
		}
	}
	return dst
}

func clampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// --- syso ---

func cmdSyso(args []string) error {
	fs := flag.NewFlagSet("syso", flag.ContinueOnError)
	icoPath := fs.String("ico", filepath.Join("internal", "desktop", "assets", "lanbeam.ico"), "Input multi-size .ico file")
	arch := fs.String("arch", "all", "Target Windows arch: amd64, x64, arm64, or all")
	outDir := fs.String("out-dir", ".", "Output directory for resource_windows_<arch>.syso")
	if err := fs.Parse(args); err != nil {
		return err
	}
	icoData, err := os.ReadFile(*icoPath)
	if err != nil {
		return err
	}
	var arches []string
	switch strings.ToLower(strings.TrimSpace(*arch)) {
	case "all":
		arches = []string{"amd64", "arm64"}
	case "amd64", "x64":
		arches = []string{"amd64"}
	case "arm64":
		arches = []string{"arm64"}
	default:
		return fmt.Errorf("invalid --arch %q (expected amd64, x64, arm64, or all)", *arch)
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	for _, goarch := range arches {
		data, err := buildWindowsSysoFromICO(icoData, goarch)
		if err != nil {
			return fmt.Errorf("build syso for %s: %w", goarch, err)
		}
		outPath := filepath.Join(*outDir, fmt.Sprintf("resource_windows_%s.syso", goarch))
		if err := os.WriteFile(outPath, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func buildWindowsSysoFromICO(ico []byte, goarch string) ([]byte, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		return nil, errors.New("invalid ICO header")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if count <= 0 || len(ico) < 6+16*count {
		return nil, errors.New("invalid ICO directory entries")
	}

	var machine, relocType uint16
	switch strings.ToLower(strings.TrimSpace(goarch)) {
	case "amd64", "x64":
		machine = 0x8664
		relocType = 0x0003 // IMAGE_REL_AMD64_ADDR32NB
	case "arm64":
		machine = 0xAA64
		relocType = 0x0002 // IMAGE_REL_ARM64_ADDR32NB
	default:
		return nil, fmt.Errorf("unsupported goarch %q", goarch)
	}

	type icoFrame struct {
		dirPrefix []byte
		data      []byte
	}
	frames := make([]icoFrame, 0, count)
	for i := 0; i < count; i++ {
		off := 6 + 16*i
		size := int(binary.LittleEndian.Uint32(ico[off+8 : off+12]))
		offset := int(binary.LittleEndian.Uint32(ico[off+12 : off+16]))
		if size <= 0 || offset < 0 || offset+size > len(ico) {
			return nil, fmt.Errorf("ICO entry %d out of bounds", i)
		}
		frames = append(frames, icoFrame{
			dirPrefix: ico[off : off+12],
			data:      ico[offset : offset+size],
		})
	}

	// Build RT_GROUP_ICON payload referencing resource IDs 1..count.
	var grp bytes.Buffer
	grp.Write(ico[0:6])
	for i, f := range frames {
		grp.Write(f.dirPrefix)
		_ = binary.Write(&grp, binary.LittleEndian, uint16(i+1))
	}

	payloads := make([][]byte, 0, count+1)
	for _, f := range frames {
		payloads = append(payloads, f.data)
	}
	payloads = append(payloads, grp.Bytes())

	// Layout .rsrc section (offsets relative to .rsrc start):
	//   rootDir (32) -> iconDir (16 + 8*count) -> grpDir (24) -> langDirs (24*(count+1))
	//   -> dataEntries (16*(count+1)) -> 4-byte-aligned payloads
	const rootDirOff = 0
	const iconDirOff = 32
	grpDirOff := uint32(iconDirOff + 16 + 8*count)
	langDirStart := grpDirOff + 24
	dataEntriesStart := langDirStart + uint32(24*(count+1))
	payloadStart := dataEntriesStart + uint32(16*(count+1))

	var rsrc bytes.Buffer
	writeDirHeader := func(numIDEntries uint16) {
		var hdr [16]byte
		binary.LittleEndian.PutUint16(hdr[14:16], numIDEntries)
		rsrc.Write(hdr[:])
	}
	writeDirEntry := func(id, offset uint32) {
		_ = binary.Write(&rsrc, binary.LittleEndian, id)
		_ = binary.Write(&rsrc, binary.LittleEndian, offset)
	}

	// Root directory: RT_ICON (3) and RT_GROUP_ICON (14).
	_ = rootDirOff
	writeDirHeader(2)
	writeDirEntry(3, 0x80000000|uint32(iconDirOff))
	writeDirEntry(14, 0x80000000|grpDirOff)

	// RT_ICON directory: IDs 1..count.
	writeDirHeader(uint16(count))
	for i := 0; i < count; i++ {
		writeDirEntry(uint32(i+1), 0x80000000|(langDirStart+uint32(24*i)))
	}

	// RT_GROUP_ICON directory: ID 1.
	writeDirHeader(1)
	writeDirEntry(1, 0x80000000|(langDirStart+uint32(24*count)))

	// Language directories (en-US = 0x0409).
	for k := 0; k < count+1; k++ {
		writeDirHeader(1)
		writeDirEntry(0x0409, dataEntriesStart+uint32(16*k))
	}

	// Data entries.
	curRVA := payloadStart
	for _, p := range payloads {
		_ = binary.Write(&rsrc, binary.LittleEndian, curRVA)
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(len(p)))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // CodePage
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0)) // Reserved
		padded := (uint32(len(p)) + 3) &^ 3
		curRVA += padded
	}

	// Payloads padded to 4-byte alignment.
	var zeroPad [3]byte
	for _, p := range payloads {
		rsrc.Write(p)
		if rem := len(p) % 4; rem != 0 {
			rsrc.Write(zeroPad[:4-rem])
		}
	}

	rsrcBytes := rsrc.Bytes()
	nrel := uint32(count + 1)
	const coffHeaderSize = 20
	const secHeaderSize = 40
	const rptr = coffHeaderSize + secHeaderSize
	relptr := uint32(rptr + len(rsrcBytes))
	symptr := relptr + 10*nrel

	var out bytes.Buffer
	out.Grow(int(symptr) + 18 + 4)

	// COFF file header (20 bytes).
	_ = binary.Write(&out, binary.LittleEndian, machine)
	_ = binary.Write(&out, binary.LittleEndian, uint16(1)) // NumberOfSections
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // TimeDateStamp
	_ = binary.Write(&out, binary.LittleEndian, symptr)    // PointerToSymbolTable
	_ = binary.Write(&out, binary.LittleEndian, uint32(1)) // NumberOfSymbols
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // SizeOfOptionalHeader
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // Characteristics

	// Section header for .rsrc (40 bytes).
	var secName [8]byte
	copy(secName[:], ".rsrc")
	out.Write(secName[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))              // VirtualSize
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))              // VirtualAddress
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(rsrcBytes))) // SizeOfRawData
	_ = binary.Write(&out, binary.LittleEndian, uint32(rptr))           // PointerToRawData
	_ = binary.Write(&out, binary.LittleEndian, relptr)                 // PointerToRelocations
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))              // PointerToLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint16(nrel))           // NumberOfRelocations
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))              // NumberOfLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x40000040))     // IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ

	// Section data.
	out.Write(rsrcBytes)

	// Relocations (10 bytes each).
	for k := uint32(0); k < nrel; k++ {
		_ = binary.Write(&out, binary.LittleEndian, dataEntriesStart+16*k)
		_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // SymbolTableIndex = .rsrc
		_ = binary.Write(&out, binary.LittleEndian, relocType)
	}

	// Symbol table entry for .rsrc (18 bytes).
	out.Write(secName[:])
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // Value
	_ = binary.Write(&out, binary.LittleEndian, int16(1))  // SectionNumber (1-based)
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // Type
	out.WriteByte(3)                                       // IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)                                       // NumberOfAuxSymbols

	// Empty string table (size = 4).
	_ = binary.Write(&out, binary.LittleEndian, uint32(4))

	return out.Bytes(), nil
}

// --- portable ---

type portableOptions struct {
	OS      string
	Arch    string
	Version string
	Binary  string
	AppDir  string
	License string
	OutDir  string
}

func cmdPortable(args []string) error {
	fs := flag.NewFlagSet("portable", flag.ContinueOnError)
	var opt portableOptions
	fs.StringVar(&opt.OS, "os", "", "Target OS: windows, darwin, or linux")
	fs.StringVar(&opt.Arch, "arch", "", "Target arch: x64 or arm64")
	fs.StringVar(&opt.Version, "version", "", "Release version without leading v")
	fs.StringVar(&opt.Binary, "binary", "", "Path to built executable binary")
	fs.StringVar(&opt.AppDir, "app-dir", "", "Optional macOS LanBeam.app bundle directory")
	fs.StringVar(&opt.License, "license", "LICENSE", "Path to LICENSE file")
	fs.StringVar(&opt.OutDir, "out-dir", "dist", "Output directory")
	if err := fs.Parse(args); err != nil {
		return err
	}
	outPath, err := buildPortableArchive(opt)
	if err != nil {
		return err
	}
	fmt.Println(outPath)
	return nil
}

func portableArchiveName(osName, arch, version string) (folder, filename string, err error) {
	ver := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if ver == "" {
		return "", "", errors.New("--version is required")
	}
	if arch != "x64" && arch != "arm64" {
		return "", "", fmt.Errorf("invalid --arch %q (expected x64 or arm64)", arch)
	}
	folder = fmt.Sprintf("%s-%s-%s-%s-Portable", appName, ver, osName, arch)
	switch osName {
	case "windows", "darwin":
		return folder, folder + ".zip", nil
	case "linux":
		return folder, folder + ".tar.gz", nil
	default:
		return "", "", fmt.Errorf("invalid --os %q (expected windows, darwin, or linux)", osName)
	}
}

func buildPortableArchive(opt portableOptions) (string, error) {
	folder, filename, err := portableArchiveName(opt.OS, opt.Arch, opt.Version)
	if err != nil {
		return "", err
	}
	licenseBytes, err := os.ReadFile(opt.License)
	if err != nil {
		return "", fmt.Errorf("read license: %w", err)
	}
	if err := os.MkdirAll(opt.OutDir, 0o755); err != nil {
		return "", err
	}
	outPath := filepath.Join(opt.OutDir, filename)

	switch opt.OS {
	case "windows":
		if opt.Binary == "" {
			return "", errors.New("--binary is required for windows portable zip")
		}
		binBytes, err := os.ReadFile(opt.Binary)
		if err != nil {
			return "", fmt.Errorf("read binary: %w", err)
		}
		err = writeZipArchive(outPath, []archiveEntry{
			{name: path.Join(folder, appName+".exe"), data: binBytes, mode: 0o755},
			{name: path.Join(folder, portableMarkerName), data: []byte(portableMarkerContent), mode: 0o644},
			{name: path.Join(folder, "LICENSE"), data: licenseBytes, mode: 0o644},
			{name: path.Join(folder, "README-Portable.txt"), data: []byte(portableReadmeContent), mode: 0o644},
		})
		return outPath, err

	case "linux":
		if opt.Binary == "" {
			return "", errors.New("--binary is required for linux portable tar.gz")
		}
		binBytes, err := os.ReadFile(opt.Binary)
		if err != nil {
			return "", fmt.Errorf("read binary: %w", err)
		}
		err = writeTarGzArchive(outPath, []archiveEntry{
			{name: path.Join(folder, appName), data: binBytes, mode: 0o755},
			{name: path.Join(folder, portableMarkerName), data: []byte(portableMarkerContent), mode: 0o644},
			{name: path.Join(folder, "LICENSE"), data: licenseBytes, mode: 0o644},
			{name: path.Join(folder, "README-Portable.txt"), data: []byte(portableReadmeContent), mode: 0o644},
		})
		return outPath, err

	case "darwin":
		var entries []archiveEntry
		if opt.AppDir != "" {
			appEntries, err := collectDirEntries(opt.AppDir, path.Join(folder, filepath.Base(opt.AppDir)))
			if err != nil {
				return "", err
			}
			entries = append(entries, appEntries...)
		} else {
			if opt.Binary == "" {
				return "", errors.New("--app-dir or --binary is required for darwin portable zip")
			}
			binBytes, err := os.ReadFile(opt.Binary)
			if err != nil {
				return "", fmt.Errorf("read binary: %w", err)
			}
			entries = append(entries, archiveEntry{name: path.Join(folder, appName), data: binBytes, mode: 0o755})
		}
		entries = append(entries,
			archiveEntry{name: path.Join(folder, portableMarkerName), data: []byte(portableMarkerContent), mode: 0o644},
			archiveEntry{name: path.Join(folder, "LICENSE"), data: licenseBytes, mode: 0o644},
			archiveEntry{name: path.Join(folder, "README-Portable.txt"), data: []byte(portableReadmeContent), mode: 0o644},
		)
		err = writeZipArchive(outPath, entries)
		return outPath, err
	default:
		return "", fmt.Errorf("unsupported os %q", opt.OS)
	}
}

type archiveEntry struct {
	name string
	data []byte
	mode fs.FileMode
}

func collectDirEntries(srcDir, dstRoot string) ([]archiveEntry, error) {
	var out []archiveEntry
	err := filepath.WalkDir(srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(srcDir, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := info.Mode().Perm()
		if strings.HasSuffix(filepath.ToSlash(rel), "Contents/MacOS/"+appName) {
			mode = 0o755
		}
		out = append(out, archiveEntry{
			name: path.Join(dstRoot, filepath.ToSlash(rel)),
			data: data,
			mode: mode,
		})
		return nil
	})
	return out, err
}

func writeZipArchive(outPath string, entries []archiveEntry) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	now := time.Now().UTC()
	for _, e := range entries {
		hdr := &zip.FileHeader{
			Name:     e.name,
			Method:   zip.Deflate,
			Modified: now,
		}
		hdr.SetMode(e.mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = zw.Close()
			_ = f.Close()
			return err
		}
		if _, err := w.Write(e.data); err != nil {
			_ = zw.Close()
			_ = f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func writeTarGzArchive(outPath string, entries []archiveEntry) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	gw, err := gzip.NewWriterLevel(f, gzip.BestCompression)
	if err != nil {
		_ = f.Close()
		return err
	}
	tw := tar.NewWriter(gw)
	now := time.Now().UTC()
	for _, e := range entries {
		hdr := &tar.Header{
			Name:    e.name,
			Size:    int64(len(e.data)),
			Mode:    int64(e.mode),
			ModTime: now,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			_ = tw.Close()
			_ = gw.Close()
			_ = f.Close()
			return err
		}
		if _, err := tw.Write(e.data); err != nil {
			_ = tw.Close()
			_ = gw.Close()
			_ = f.Close()
			return err
		}
	}
	if err := tw.Close(); err != nil {
		_ = gw.Close()
		_ = f.Close()
		return err
	}
	if err := gw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// --- notes ---

type assetChecksum struct {
	Name   string
	SHA256 string
}

func cmdNotes(args []string) error {
	fs := flag.NewFlagSet("notes", flag.ContinueOnError)
	dir := fs.String("dir", "dist", "Directory containing release assets")
	ver := fs.String("version", "", "Release version without leading v")
	tag := fs.String("tag", "", "Git tag (e.g. v1.2.0)")
	repo := fs.String("repo", "", "GitHub repository (owner/name)")
	outBody := fs.String("out-body", "release-notes.md", "Output Markdown file path")
	outSums := fs.String("out-sums", filepath.Join("dist", "SHA256SUMS.txt"), "Output SHA256SUMS.txt path")
	introFile := fs.String("intro", "", "Optional Markdown intro file prepended before Download section")
	changelogFile := fs.String("changelog", "", "Optional CHANGELOG.md file; extracts matching version (or [Unreleased] fallback) into Release notes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" || *ver == "" || *tag == "" || *repo == "" {
		return errors.New("--dir, --version, --tag, and --repo are required")
	}
	var introText string
	if strings.TrimSpace(*introFile) != "" {
		rawIntro, err := os.ReadFile(*introFile)
		if err != nil {
			return fmt.Errorf("read intro file: %w", err)
		}
		introText = string(rawIntro)
	}
	var changelogText string
	if strings.TrimSpace(*changelogFile) != "" {
		rawChangelog, err := os.ReadFile(*changelogFile)
		if err != nil {
			return fmt.Errorf("read changelog file: %w", err)
		}
		changelogText = string(rawChangelog)
	}
	body, sums, err := generateReleaseNotesWithOptions(*dir, *ver, *tag, *repo, introText, changelogText)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outBody), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(*outBody, []byte(body), 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outSums), 0o755); err != nil {
		return err
	}
	return os.WriteFile(*outSums, []byte(sums), 0o644)
}

var (
	htmlCommentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
	multiBlankRe  = regexp.MustCompile(`\n{3,}`)
)

func extractChangelogSection(changelogMD, rawVersion string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(changelogMD), "\r\n", "\n")
	if normalized == "" {
		return ""
	}
	ver := strings.TrimPrefix(strings.TrimSpace(rawVersion), "v")
	lines := strings.Split(normalized, "\n")

	var (
		inSection     bool
		curKind       string // "exact" | "unreleased" | ""
		curBuf        []string
		exactBody     string
		hasExact      bool
		unreleased    string
		hasUnreleased bool
	)
	flush := func() {
		if !inSection {
			return
		}
		body := strings.Join(curBuf, "\n")
		switch curKind {
		case "exact":
			exactBody = body
			hasExact = true
		case "unreleased":
			unreleased = body
			hasUnreleased = true
		}
		inSection = false
		curKind = ""
		curBuf = nil
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "## ") && !strings.HasPrefix(line, "### ") {
			flush()
			heading := strings.TrimSpace(strings.TrimPrefix(line, "## "))
			token := heading
			if idx := strings.Index(token, " - "); idx >= 0 {
				token = token[:idx]
			}
			if fields := strings.Fields(token); len(fields) > 0 {
				token = fields[0]
			}
			token = strings.Trim(token, "[]")
			inSection = true
			if strings.EqualFold(token, "unreleased") {
				curKind = "unreleased"
			} else if ver != "" && strings.EqualFold(strings.TrimPrefix(token, "v"), ver) {
				curKind = "exact"
			}
			continue
		}
		if inSection {
			curBuf = append(curBuf, line)
		}
	}
	flush()

	if hasExact {
		return cleanChangelogBody(exactBody)
	}
	if hasUnreleased {
		return cleanChangelogBody(unreleased)
	}
	return ""
}

func cleanChangelogBody(raw string) string {
	stripped := htmlCommentRe.ReplaceAllString(raw, "")
	lines := strings.Split(stripped, "\n")

	type block struct {
		header string
		body   []string
	}
	var blocks []block
	cur := block{}
	hasContent := func(ls []string) bool {
		for _, l := range ls {
			if strings.TrimSpace(l) != "" {
				return true
			}
		}
		return false
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "### ") {
			if cur.header != "" || hasContent(cur.body) {
				blocks = append(blocks, cur)
			}
			cur = block{header: strings.TrimRight(line, " \t")}
			continue
		}
		cur.body = append(cur.body, strings.TrimRight(line, " \t"))
	}
	if cur.header != "" || hasContent(cur.body) {
		blocks = append(blocks, cur)
	}

	var kept []string
	for _, b := range blocks {
		if !hasContent(b.body) {
			continue
		}
		bodyText := strings.TrimSpace(strings.Join(b.body, "\n"))
		if b.header != "" {
			kept = append(kept, b.header+"\n"+bodyText)
		} else {
			kept = append(kept, bodyText)
		}
	}
	out := strings.Join(kept, "\n\n")
	out = multiBlankRe.ReplaceAllString(out, "\n\n")
	return strings.TrimSpace(out)
}

func generateReleaseNotes(dir, rawVersion, rawTag, repo string) (markdown string, sumsTxt string, err error) {
	return generateReleaseNotesWithOptions(dir, rawVersion, rawTag, repo, "", "")
}

func generateReleaseNotesWithIntro(dir, rawVersion, rawTag, repo, introMarkdown string) (markdown string, sumsTxt string, err error) {
	return generateReleaseNotesWithOptions(dir, rawVersion, rawTag, repo, introMarkdown, "")
}

func generateReleaseNotesWithOptions(dir, rawVersion, rawTag, repo, introMarkdown, changelogMarkdown string) (markdown string, sumsTxt string, err error) {
	ver := strings.TrimPrefix(strings.TrimSpace(rawVersion), "v")
	tag := strings.TrimSpace(rawTag)
	if tag == "" {
		tag = "v" + ver
	} else if !strings.HasPrefix(tag, "v") {
		tag = "v" + tag
	}
	repo = strings.Trim(strings.TrimSpace(repo), "/")

	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if name == "SHA256SUMS.txt" || strings.HasSuffix(lower, ".md") {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "", "", fmt.Errorf("no release assets found in %q", dir)
	}

	present := make(map[string]bool, len(names))
	checksums := make([]assetChecksum, 0, len(names))
	var sumsBuf strings.Builder
	for _, name := range names {
		sum, err := fileSHA256(filepath.Join(dir, name))
		if err != nil {
			return "", "", err
		}
		present[name] = true
		checksums = append(checksums, assetChecksum{Name: name, SHA256: sum})
		fmt.Fprintf(&sumsBuf, "%s  %s\n", sum, name)
	}

	baseURL := fmt.Sprintf("https://github.com/%s/releases/download/%s/", repo, tag)
	releaseTagURL := fmt.Sprintf("https://github.com/%s/releases/tag/%s", repo, tag)

	cell := func(filename, label string) string {
		if !present[filename] {
			return "—"
		}
		return fmt.Sprintf("[%s](%s%s)", label, baseURL, filename)
	}

	type downloadRow struct {
		pkg        string
		x64File    string
		x64Label   string
		arm64File  string
		arm64Label string
	}
	rows := []downloadRow{
		{"Windows installer", fmt.Sprintf("%s-%s-windows-x64-Setup.exe", appName, ver), "x64", fmt.Sprintf("%s-%s-windows-arm64-Setup.exe", appName, ver), "ARM64"},
		{"Windows portable ZIP", fmt.Sprintf("%s-%s-windows-x64-Portable.zip", appName, ver), "x64", fmt.Sprintf("%s-%s-windows-arm64-Portable.zip", appName, ver), "ARM64"},
		{"macOS DMG", fmt.Sprintf("%s-%s-darwin-x64.dmg", appName, ver), "Intel", fmt.Sprintf("%s-%s-darwin-arm64.dmg", appName, ver), "Apple silicon"},
		{"macOS portable ZIP", fmt.Sprintf("%s-%s-darwin-x64-Portable.zip", appName, ver), "Intel", fmt.Sprintf("%s-%s-darwin-arm64-Portable.zip", appName, ver), "Apple silicon"},
		{"Linux Debian (.deb)", fmt.Sprintf("%s-%s-linux-x64.deb", appName, ver), "x64", fmt.Sprintf("%s-%s-linux-arm64.deb", appName, ver), "ARM64"},
		{"Linux RPM (.rpm)", fmt.Sprintf("%s-%s-linux-x64.rpm", appName, ver), "x64", fmt.Sprintf("%s-%s-linux-arm64.rpm", appName, ver), "ARM64"},
		{"Linux portable tar.gz", fmt.Sprintf("%s-%s-linux-x64-Portable.tar.gz", appName, ver), "x64", fmt.Sprintf("%s-%s-linux-arm64-Portable.tar.gz", appName, ver), "ARM64"},
	}

	var md strings.Builder
	if trimmed := strings.TrimSpace(introMarkdown); trimmed != "" {
		md.WriteString(trimmed)
		md.WriteString("\n\n")
	}
	if changes := extractChangelogSection(changelogMarkdown, ver); changes != "" {
		md.WriteString("## 本次更新\n\n")
		md.WriteString(changes)
		md.WriteString("\n\n")
	}
	md.WriteString("## Download\n\n")
	md.WriteString("| Package | x64 | ARM64 |\n")
	md.WriteString("| :--- | :--- | :--- |\n")
	for _, r := range rows {
		fmt.Fprintf(&md, "| %s | %s | %s |\n", r.pkg, cell(r.x64File, r.x64Label), cell(r.arm64File, r.arm64Label))
	}
	md.WriteString("\n")
	fmt.Fprintf(&md, "Portable builds include `%s` and store config/cache in an adjacent `data/` directory (you can also pass `--portable`). macOS binaries are ad-hoc signed; if Gatekeeper blocks first launch, run `xattr -cr /Applications/LanBeam.app` or allow in System Settings. [All release assets](%s)\n\n", portableMarkerName, releaseTagURL)
	md.WriteString("<details>\n")
	md.WriteString("<summary>SHA-256 checksums</summary>\n\n")
	md.WriteString("| File | SHA-256 |\n")
	md.WriteString("| :--- | :--- |\n")
	for _, c := range checksums {
		fmt.Fprintf(&md, "| `%s` | `%s` |\n", c.Name, c.SHA256)
	}
	md.WriteString("\n</details>\n")

	return md.String(), sumsBuf.String(), nil
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
