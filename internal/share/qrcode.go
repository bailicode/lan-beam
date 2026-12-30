package share

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// QRCode holds a square ISO/IEC 18004 QR Code symbol matrix.
type QRCode struct {
	Version int
	Size    int
	Modules [][]bool
}

type versionSpec struct {
	version       int
	size          int
	dataCodewords int
	ecPerBlock    int
	g1Blocks      int
	g1Data        int
	g2Blocks      int
	g2Data        int
	align         []int
}

// ECC Level H (30% recovery) specifications for Versions 1 through 10.
// High error correction keeps the center logo scannable while staying pure Go.
var qrVersionsH = []versionSpec{
	{1, 21, 9, 17, 1, 9, 0, 0, nil},
	{2, 25, 16, 28, 1, 16, 0, 0, []int{6, 18}},
	{3, 29, 26, 22, 2, 13, 0, 0, []int{6, 22}},
	{4, 33, 36, 16, 4, 9, 0, 0, []int{6, 26}},
	{5, 37, 46, 22, 2, 11, 2, 12, []int{6, 30}},
	{6, 41, 60, 28, 4, 15, 0, 0, []int{6, 34}},
	{7, 45, 66, 26, 4, 13, 1, 14, []int{6, 22, 38}},
	{8, 49, 86, 26, 4, 14, 2, 15, []int{6, 24, 42}},
	{9, 53, 100, 24, 4, 12, 4, 13, []int{6, 26, 46}},
	{10, 57, 122, 28, 6, 15, 2, 16, []int{6, 28, 50}},
}

// GF(256) exp and log tables with primitive polynomial 0x11d.
var (
	gfExp [512]byte
	gfLog [256]byte
)

func init() {
	x := 1
	for i := 0; i < 255; i++ {
		gfExp[i] = byte(x)
		gfLog[x] = byte(i)
		x <<= 1
		if x&0x100 != 0 {
			x ^= 0x11d
		}
	}
	for i := 255; i < 512; i++ {
		gfExp[i] = gfExp[i-255]
	}
}

func gfMul(a, b byte) byte {
	if a == 0 || b == 0 {
		return 0
	}
	return gfExp[int(gfLog[a])+int(gfLog[b])]
}

func rsGeneratorPoly(degree int) []byte {
	gen := []byte{1}
	for i := 0; i < degree; i++ {
		factor := []byte{1, gfExp[i]}
		next := make([]byte, len(gen)+1)
		for j, g := range gen {
			for k, f := range factor {
				next[j+k] ^= gfMul(g, f)
			}
		}
		gen = next
	}
	return gen
}

func rsComputeEC(data []byte, ecLen int) []byte {
	gen := rsGeneratorPoly(ecLen)
	rem := make([]byte, ecLen)
	for _, b := range data {
		coef := b ^ rem[0]
		copy(rem, rem[1:])
		rem[ecLen-1] = 0
		for i := 0; i < ecLen; i++ {
			rem[i] ^= gfMul(gen[i+1], coef)
		}
	}
	return rem
}

type bitWriter struct {
	bits []bool
}

func (bw *bitWriter) write(val uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		bw.bits = append(bw.bits, (val>>uint(i))&1 == 1)
	}
}

func (bw *bitWriter) bytes() []byte {
	out := make([]byte, (len(bw.bits)+7)/8)
	for i, bit := range bw.bits {
		if bit {
			out[i/8] |= 1 << uint(7-(i%8))
		}
	}
	return out
}

func selectVersion(dataLen int) (versionSpec, int, error) {
	for _, spec := range qrVersionsH {
		countBits := 8
		if spec.version >= 10 {
			countBits = 16
		}
		if 4+countBits+dataLen*8 <= spec.dataCodewords*8 {
			return spec, countBits, nil
		}
	}
	return versionSpec{}, 0, fmt.Errorf("qr payload too large (%d bytes; max 119)", dataLen)
}

// EncodeQR encodes text into an ISO/IEC 18004 Byte-mode QR code (ECC Level H, Versions 1-10).
func EncodeQR(text string) (*QRCode, error) {
	payload := []byte(text)
	spec, countBits, err := selectVersion(len(payload))
	if err != nil {
		return nil, err
	}

	// 1. Encode data bitstream
	var bw bitWriter
	bw.write(0b0100, 4) // Byte mode indicator
	bw.write(uint32(len(payload)), countBits)
	for _, b := range payload {
		bw.write(uint32(b), 8)
	}
	totalDataBits := spec.dataCodewords * 8
	rem := totalDataBits - len(bw.bits)
	if rem > 4 {
		rem = 4
	}
	bw.write(0, rem)
	if mod := len(bw.bits) % 8; mod != 0 {
		bw.write(0, 8-mod)
	}
	data := bw.bytes()
	padBytes := [2]byte{0xEC, 0x11}
	for i := 0; len(data) < spec.dataCodewords; i++ {
		data = append(data, padBytes[i%2])
	}

	// 2. Split into RS blocks and compute EC codewords
	numBlocks := spec.g1Blocks + spec.g2Blocks
	dataBlocks := make([][]byte, 0, numBlocks)
	ecBlocks := make([][]byte, 0, numBlocks)
	offset := 0
	for i := 0; i < spec.g1Blocks; i++ {
		blk := data[offset : offset+spec.g1Data]
		offset += spec.g1Data
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsComputeEC(blk, spec.ecPerBlock))
	}
	for i := 0; i < spec.g2Blocks; i++ {
		blk := data[offset : offset+spec.g2Data]
		offset += spec.g2Data
		dataBlocks = append(dataBlocks, blk)
		ecBlocks = append(ecBlocks, rsComputeEC(blk, spec.ecPerBlock))
	}

	// 3. Interleave data and EC codewords
	maxDataLen := spec.g1Data
	if spec.g2Data > maxDataLen {
		maxDataLen = spec.g2Data
	}
	stream := make([]byte, 0, spec.dataCodewords+numBlocks*spec.ecPerBlock)
	for col := 0; col < maxDataLen; col++ {
		for _, blk := range dataBlocks {
			if col < len(blk) {
				stream = append(stream, blk[col])
			}
		}
	}
	for col := 0; col < spec.ecPerBlock; col++ {
		for _, ec := range ecBlocks {
			stream = append(stream, ec[col])
		}
	}

	// 4. Build matrix with function patterns
	size := spec.size
	modules := newBoolMatrix(size)
	isFunc := newBoolMatrix(size)

	placeFinder := func(top, left int) {
		for r := -1; r <= 7; r++ {
			for c := -1; c <= 7; c++ {
				rr, cc := top+r, left+c
				if rr < 0 || rr >= size || cc < 0 || cc >= size {
					continue
				}
				isFunc[rr][cc] = true
				inOuter := r >= 0 && r <= 6 && c >= 0 && c <= 6 && (r == 0 || r == 6 || c == 0 || c == 6)
				inCenter := r >= 2 && r <= 4 && c >= 2 && c <= 4
				modules[rr][cc] = inOuter || inCenter
			}
		}
	}
	placeFinder(0, 0)
	placeFinder(0, size-7)
	placeFinder(size-7, 0)

	// Timing patterns
	for i := 8; i < size-8; i++ {
		dark := i%2 == 0
		modules[6][i] = dark
		isFunc[6][i] = true
		modules[i][6] = dark
		isFunc[i][6] = true
	}

	// Alignment patterns
	if len(spec.align) > 0 {
		for _, ar := range spec.align {
			for _, ac := range spec.align {
				// Skip areas overlapping finder patterns
				if (ar <= 8 && ac <= 8) || (ar <= 8 && ac >= size-9) || (ar >= size-9 && ac <= 8) {
					continue
				}
				for r := -2; r <= 2; r++ {
					for c := -2; c <= 2; c++ {
						rr, cc := ar+r, ac+c
						isFunc[rr][cc] = true
						dist := absInt(r)
						if absInt(c) > dist {
							dist = absInt(c)
						}
						modules[rr][cc] = dist != 1
					}
				}
			}
		}
	}

	// Dark module
	modules[size-8][8] = true
	isFunc[size-8][8] = true

	// Reserve format info areas
	for i := 0; i <= 8; i++ {
		if i != 6 {
			isFunc[8][i] = true
			isFunc[i][8] = true
		}
	}
	for i := 0; i < 8; i++ {
		isFunc[8][size-1-i] = true
	}
	for i := 0; i < 7; i++ {
		isFunc[size-1-i][8] = true
	}

	// Reserve and populate version info areas for Version >= 7
	if spec.version >= 7 {
		vBits := computeVersionInfoBits(spec.version)
		for i := 0; i < 18; i++ {
			dark := (vBits>>uint(i))&1 == 1
			r := i / 3
			c := size - 11 + (i % 3)
			modules[r][c] = dark
			isFunc[r][c] = true
			modules[c][r] = dark
			isFunc[c][r] = true
		}
	}

	// 5. Place data bits in zigzag order
	bitIdx := 0
	totalBits := len(stream) * 8
	upward := true
	for col := size - 1; col >= 1; col -= 2 {
		if col == 6 {
			col = 5
		}
		for step := 0; step < size; step++ {
			row := step
			if upward {
				row = size - 1 - step
			}
			for dx := 0; dx < 2; dx++ {
				cc := col - dx
				if isFunc[row][cc] {
					continue
				}
				if bitIdx < totalBits {
					modules[row][cc] = (stream[bitIdx/8]>>uint(7-(bitIdx%8)))&1 == 1
					bitIdx++
				}
			}
		}
		upward = !upward
	}

	// 6. Select best mask pattern
	bestMask := 0
	bestPenalty := int(^uint(0) >> 1)
	var bestMatrix [][]bool
	for mask := 0; mask < 8; mask++ {
		candidate := cloneMatrix(modules)
		applyMask(candidate, isFunc, mask)
		writeFormatInfo(candidate, mask)
		p := scorePenalty(candidate)
		if p < bestPenalty {
			bestPenalty = p
			bestMask = mask
			bestMatrix = candidate
		}
	}
	_ = bestMask

	return &QRCode{
		Version: spec.version,
		Size:    size,
		Modules: bestMatrix,
	}, nil
}

func newBoolMatrix(size int) [][]bool {
	m := make([][]bool, size)
	for i := range m {
		m[i] = make([]bool, size)
	}
	return m
}

func cloneMatrix(src [][]bool) [][]bool {
	dst := make([][]bool, len(src))
	for i := range src {
		dst[i] = make([]bool, len(src[i]))
		copy(dst[i], src[i])
	}
	return dst
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func maskBit(mask, r, c int) bool {
	switch mask {
	case 0:
		return (r+c)%2 == 0
	case 1:
		return r%2 == 0
	case 2:
		return c%3 == 0
	case 3:
		return (r+c)%3 == 0
	case 4:
		return (r/2+c/3)%2 == 0
	case 5:
		return (r*c)%2+(r*c)%3 == 0
	case 6:
		return ((r*c)%2+(r*c)%3)%2 == 0
	case 7:
		return ((r+c)%2+(r*c)%3)%2 == 0
	default:
		return false
	}
}

func applyMask(modules, isFunc [][]bool, mask int) {
	size := len(modules)
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			if !isFunc[r][c] && maskBit(mask, r, c) {
				modules[r][c] = !modules[r][c]
			}
		}
	}
}

func computeFormatInfoBits(eccBits, mask int) int {
	data := (eccBits << 3) | mask
	rem := data << 10
	const gen = 0x537
	for i := 14; i >= 10; i-- {
		if (rem>>uint(i))&1 != 0 {
			rem ^= gen << uint(i-10)
		}
	}
	return ((data << 10) | rem) ^ 0x5412
}

func computeVersionInfoBits(version int) int {
	rem := version << 12
	const gen = 0x1F25
	for i := 17; i >= 12; i-- {
		if (rem>>uint(i))&1 != 0 {
			rem ^= gen << uint(i-12)
		}
	}
	return (version << 12) | rem
}

func writeFormatInfo(modules [][]bool, mask int) {
	size := len(modules)
	// ECC Level H = 0b10
	bits := computeFormatInfoBits(0b10, mask)
	bitAt := func(i int) bool { return (bits>>uint(i))&1 == 1 }

	// Copy 1: around top-left finder
	modules[8][0] = bitAt(14)
	modules[8][1] = bitAt(13)
	modules[8][2] = bitAt(12)
	modules[8][3] = bitAt(11)
	modules[8][4] = bitAt(10)
	modules[8][5] = bitAt(9)
	modules[8][7] = bitAt(8)
	modules[8][8] = bitAt(7)
	modules[7][8] = bitAt(6)
	modules[5][8] = bitAt(5)
	modules[4][8] = bitAt(4)
	modules[3][8] = bitAt(3)
	modules[2][8] = bitAt(2)
	modules[1][8] = bitAt(1)
	modules[0][8] = bitAt(0)

	// Copy 2: bottom-left column and top-right row
	for i := 0; i < 7; i++ {
		modules[size-1-i][8] = bitAt(14 - i)
	}
	for i := 0; i < 8; i++ {
		modules[8][size-8+i] = bitAt(7 - i)
	}
}

func scorePenalty(modules [][]bool) int {
	size := len(modules)
	penalty := 0

	// Rule 1: Runs of 5+ same-color modules in rows and columns
	for i := 0; i < size; i++ {
		rowRun, colRun := 1, 1
		for j := 1; j < size; j++ {
			if modules[i][j] == modules[i][j-1] {
				rowRun++
			} else {
				if rowRun >= 5 {
					penalty += 3 + (rowRun - 5)
				}
				rowRun = 1
			}
			if modules[j][i] == modules[j-1][i] {
				colRun++
			} else {
				if colRun >= 5 {
					penalty += 3 + (colRun - 5)
				}
				colRun = 1
			}
		}
		if rowRun >= 5 {
			penalty += 3 + (rowRun - 5)
		}
		if colRun >= 5 {
			penalty += 3 + (colRun - 5)
		}
	}

	// Rule 2: 2x2 blocks of same color
	for r := 0; r < size-1; r++ {
		for c := 0; c < size-1; c++ {
			v := modules[r][c]
			if modules[r][c+1] == v && modules[r+1][c] == v && modules[r+1][c+1] == v {
				penalty += 3
			}
		}
	}

	// Rule 3: Finder-like 1:1:3:1:1 patterns with 4-light margin
	matchesFinder := func(get func(int) bool, start int) bool {
		if start+10 >= size {
			return false
		}
		p1 := get(start) && !get(start+1) && get(start+2) && get(start+3) && get(start+4) &&
			!get(start+5) && get(start+6) && !get(start+7) && !get(start+8) && !get(start+9) && !get(start+10)
		p2 := !get(start) && !get(start+1) && !get(start+2) && !get(start+3) && get(start+4) &&
			!get(start+5) && get(start+6) && get(start+7) && get(start+8) && !get(start+9) && get(start+10)
		return p1 || p2
	}
	for i := 0; i < size; i++ {
		row := modules[i]
		rowGet := func(idx int) bool { return row[idx] }
		colGet := func(idx int) bool { return modules[idx][i] }
		for s := 0; s <= size-11; s++ {
			if matchesFinder(rowGet, s) {
				penalty += 40
			}
			if matchesFinder(colGet, s) {
				penalty += 40
			}
		}
	}

	// Rule 4: Dark module ratio balance
	dark := 0
	for r := 0; r < size; r++ {
		for c := 0; c < size; c++ {
			if modules[r][c] {
				dark++
			}
		}
	}
	total := size * size
	pct := (dark * 100) / total
	prev5 := (pct / 5) * 5
	next5 := prev5 + 5
	d1 := absInt(prev5-50) / 5
	d2 := absInt(next5-50) / 5
	if d1 < d2 {
		penalty += d1 * 10
	} else {
		penalty += d2 * 10
	}
	return penalty
}

// RenderTerminal renders the QR code compactly using Unicode half-block characters.
// When useANSI is true, black-on-white ANSI colors ensure reliable scanning on dark terminals.
func (q *QRCode) RenderTerminal(useANSI bool) string {
	const quiet = 2
	total := q.Size + quiet*2
	isDark := func(r, c int) bool {
		rr, cc := r-quiet, c-quiet
		if rr < 0 || rr >= q.Size || cc < 0 || cc >= q.Size {
			return false
		}
		return q.Modules[rr][cc]
	}

	var b strings.Builder
	for r := 0; r < total; r += 2 {
		if useANSI {
			b.WriteString("\x1b[30;47m")
		}
		for c := 0; c < total; c++ {
			top := isDark(r, c)
			bot := false
			if r+1 < total {
				bot = isDark(r+1, c)
			}
			switch {
			case top && bot:
				b.WriteRune('█')
			case top && !bot:
				b.WriteRune('▀')
			case !top && bot:
				b.WriteRune('▄')
			default:
				b.WriteByte(' ')
			}
		}
		if useANSI {
			b.WriteString("\x1b[0m")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// qrLogoModules returns the odd module width of the centered logo knockout
// (~20% of the QR symbol), always well within the 30% Level H recovery budget.
func qrLogoModules(size int) int {
	n := (size*20 + 50) / 100
	if n%2 == 0 {
		n++
	}
	if n < 5 {
		n = 5
	}
	if n > 11 {
		n = 11
	}
	return n
}

var (
	qrLogoOnce  sync.Once
	qrLogoInner string
)

// qrLogoMarkup extracts the inner SVG of the project's L logo (web/logo.svg),
// namespacing its gradient id so it can be embedded inline without collisions.
func qrLogoMarkup() string {
	qrLogoOnce.Do(func() {
		data, err := webFS.ReadFile("web/logo.svg")
		if err != nil {
			return
		}
		s := string(data)
		open := strings.IndexByte(s, '>')
		closeIdx := strings.LastIndex(s, "</svg>")
		if open < 0 || closeIdx <= open {
			return
		}
		inner := s[open+1 : closeIdx]
		if titleStart := strings.Index(inner, "<title>"); titleStart >= 0 {
			if titleEnd := strings.Index(inner, "</title>"); titleEnd > titleStart {
				inner = inner[:titleStart] + inner[titleEnd+len("</title>"):]
			}
		}
		qrLogoInner = strings.ReplaceAll(inner, "bl-bg-c-29", "lb-qr-logo-bg")
	})
	return qrLogoInner
}

// RenderSVG renders the QR code as a crisp inline SVG with a 4-module quiet zone
// and the centered LanBeam L logo on a white knockout (ECC Level H keeps it scannable).
func (q *QRCode) RenderSVG() string {
	const quiet = 4
	total := q.Size + quiet*2
	var b strings.Builder
	b.Grow(128 + q.Size*q.Size*8)
	var num [32]byte
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 `)
	b.Write(strconv.AppendInt(num[:0], int64(total), 10))
	b.WriteByte(' ')
	b.Write(strconv.AppendInt(num[:0], int64(total), 10))
	b.WriteString(`" shape-rendering="crispEdges"><rect width="`)
	b.Write(strconv.AppendInt(num[:0], int64(total), 10))
	b.WriteString(`" height="`)
	b.Write(strconv.AppendInt(num[:0], int64(total), 10))
	b.WriteString(`" fill="#ffffff"/><path fill="#111827" d="`)
	for r := 0; r < q.Size; r++ {
		ry := int64(r + quiet)
		row := q.Modules[r]
		for c := 0; c < q.Size; c++ {
			if row[c] {
				b.WriteByte('M')
				b.Write(strconv.AppendInt(num[:0], int64(c+quiet), 10))
				b.WriteByte(',')
				b.Write(strconv.AppendInt(num[:0], ry, 10))
				b.WriteString("h1v1h-1z")
			}
		}
	}
	b.WriteString(`"/>`)
	if logo := qrLogoMarkup(); logo != "" {
		m := qrLogoModules(q.Size)
		start := quiet + (q.Size-m)/2
		b.WriteString(`<rect x="`)
		b.Write(strconv.AppendInt(num[:0], int64(start), 10))
		b.WriteString(`" y="`)
		b.Write(strconv.AppendInt(num[:0], int64(start), 10))
		b.WriteString(`" width="`)
		b.Write(strconv.AppendInt(num[:0], int64(m), 10))
		b.WriteString(`" height="`)
		b.Write(strconv.AppendInt(num[:0], int64(m), 10))
		b.WriteString(`" fill="#ffffff"/>`)
		// Nested SVG embeds the exact project logo with a 0.5-module white halo.
		pos := float64(start) + 0.5
		side := float64(m) - 1
		b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 160" x="`)
		b.Write(strconv.AppendFloat(num[:0], pos, 'f', 1, 64))
		b.WriteString(`" y="`)
		b.Write(strconv.AppendFloat(num[:0], pos, 'f', 1, 64))
		b.WriteString(`" width="`)
		b.Write(strconv.AppendFloat(num[:0], side, 'f', 1, 64))
		b.WriteString(`" height="`)
		b.Write(strconv.AppendFloat(num[:0], side, 'f', 1, 64))
		b.WriteString(`">`)
		b.WriteString(logo)
		b.WriteString(`</svg>`)
	}
	b.WriteString(`</svg>`)
	return b.String()
}
