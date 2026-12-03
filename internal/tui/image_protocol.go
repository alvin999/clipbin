package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/png"
	"math"
	"os"
	"strings"
)

type imageProtocol int

const (
	protoHalfBlock imageProtocol = iota
	protoASCII
	protoKitty
	protoITerm2
	protoSixel
)

func (p imageProtocol) String() string {
	switch p {
	case protoKitty:
		return "kitty"
	case protoITerm2:
		return "iterm2"
	case protoSixel:
		return "sixel"
	case protoASCII:
		return "ascii"
	default:
		return "halfblock"
	}
}

func (p imageProtocol) isNativeOverlay() bool {
	return p == protoKitty || p == protoITerm2 || p == protoSixel
}

func (p imageProtocol) next() imageProtocol {
	switch p {
	case protoSixel:
		return protoITerm2
	case protoITerm2:
		return protoKitty
	case protoKitty:
		return protoHalfBlock
	case protoHalfBlock:
		return protoASCII
	default:
		return protoSixel
	}
}

func detectImageProtocol() imageProtocol {
	if override := strings.ToLower(strings.TrimSpace(os.Getenv("CLIPBIN_IMAGE_PROTOCOL"))); override != "" && override != "auto" {
		switch override {
		case "kitty":
			return protoKitty
		case "iterm2", "iterm":
			return protoITerm2
		case "sixel":
			return protoSixel
		case "halfblock", "half":
			return protoHalfBlock
		case "ascii":
			return protoASCII
		}
	}

	if !isColorPreviewEnabled() {
		return protoASCII
	}

	// Terminal multiplexers require explicit passthrough config for native graphics.
	if os.Getenv("TMUX") != "" || os.Getenv("STY") != "" {
		return protoHalfBlock
	}

	term := strings.ToLower(os.Getenv("TERM"))
	termProgram := strings.ToLower(os.Getenv("TERM_PROGRAM"))

	if os.Getenv("KITTY_WINDOW_ID") != "" || strings.Contains(term, "kitty") ||
		termProgram == "ghostty" || os.Getenv("GHOSTTY_RESOURCES_DIR") != "" ||
		termProgram == "wezterm" {
		return protoKitty
	}
	if termProgram == "iterm.app" || termProgram == "mintty" ||
		termProgram == "warpterminal" || termProgram == "tabby" ||
		termProgram == "hyper" || termProgram == "vscode" {
		return protoITerm2
	}
	if isRunningInWindowsTerminal() || os.Getenv("KONSOLE_VERSION") != "" ||
		termProgram == "foot" || strings.Contains(term, "foot") ||
		strings.Contains(term, "mlterm") || strings.Contains(term, "sixel") {
		return protoSixel
	}

	return protoHalfBlock
}

// estimateCellPixelSize returns approximate terminal character cell dimensions in pixels.
func estimateCellPixelSize() (int, int) {
	return 8, 16
}

func renderNativeImageOverlayFromFile(imagePath string, proto imageProtocol, cols, rows int) (string, error) {
	if strings.TrimSpace(imagePath) == "" {
		return "", fmt.Errorf("empty image path")
	}
	f, err := os.Open(imagePath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return "", err
	}
	return renderNativeImageOverlay(img, proto, cols, rows)
}

func renderNativeImageOverlay(img image.Image, proto imageProtocol, cols, rows int) (string, error) {
	if img == nil || cols < minImagePreviewCols || rows < minImagePreviewRows {
		return "", nil
	}

	cellW, cellH := estimateCellPixelSize()
	maxPxW := min(1200, cols*cellW)
	maxPxH := min(900, rows*cellH)

	scaled := scaleImageToFit(img, maxPxW, maxPxH)

	switch proto {
	case protoKitty:
		return encodeKittyPNG(scaled, cols, rows)
	case protoITerm2:
		return encodeITerm2PNG(scaled, cols, rows)
	case protoSixel:
		return encodeSixel(scaled), nil
	default:
		return "", fmt.Errorf("unsupported native protocol: %s", proto.String())
	}
}

func scaleImageToFit(img image.Image, maxW, maxH int) *image.NRGBA {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, 1, 1))
	}

	scaleW := float64(maxW) / float64(srcW)
	scaleH := float64(maxH) / float64(srcH)
	scale := math.Min(scaleW, scaleH)
	if scale > 1.0 {
		scale = 1.0
	}

	dstW := max(1, min(maxW, int(math.Round(float64(srcW)*scale))))
	dstH := max(1, min(maxH, int(math.Round(float64(srcH)*scale))))

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	if dstW == srcW && dstH == srcH {
		draw.Draw(dst, dst.Bounds(), img, bounds.Min, draw.Src)
		return dst
	}

	stepX := float64(srcW) / float64(dstW)
	stepY := float64(srcH) / float64(dstH)
	subX := max(1, min(3, int(math.Ceil(stepX))))
	subY := max(1, min(3, int(math.Ceil(stepY))))

	for dy := 0; dy < dstH; dy++ {
		y0 := float64(bounds.Min.Y) + float64(dy)*stepY
		for dx := 0; dx < dstW; dx++ {
			x0 := float64(bounds.Min.X) + float64(dx)*stepX

			var sumR, sumG, sumB, sumA uint64
			samples := uint64(subX * subY)
			for sy := 0; sy < subY; sy++ {
				py := clampInt(int(y0+(float64(sy)+0.5)*stepY/float64(subY)), bounds.Min.Y, bounds.Max.Y-1)
				for sx := 0; sx < subX; sx++ {
					px := clampInt(int(x0+(float64(sx)+0.5)*stepX/float64(subX)), bounds.Min.X, bounds.Max.X-1)
					r, g, b, a := img.At(px, py).RGBA()
					sumR += uint64(r >> 8)
					sumG += uint64(g >> 8)
					sumB += uint64(b >> 8)
					sumA += uint64(a >> 8)
				}
			}

			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: uint8(sumR / samples),
				G: uint8(sumG / samples),
				B: uint8(sumB / samples),
				A: uint8(sumA / samples),
			})
		}
	}
	return dst
}

func encodeKittyPNG(img image.Image, cols, rows int) (string, error) {
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		return "", err
	}
	encoded := base64.StdEncoding.EncodeToString(pngBuf.Bytes())

	const chunkSize = 4096
	var out strings.Builder
	for i := 0; i < len(encoded); i += chunkSize {
		end := min(len(encoded), i+chunkSize)
		more := 0
		if end < len(encoded) {
			more = 1
		}
		if i == 0 {
			fmt.Fprintf(&out, "\x1b_Gf=100,a=T,c=%d,r=%d,q=2,m=%d;%s\x1b\\", cols, rows, more, encoded[i:end])
		} else {
			fmt.Fprintf(&out, "\x1b_Gm=%d;%s\x1b\\", more, encoded[i:end])
		}
	}
	return out.String(), nil
}

func encodeITerm2PNG(img image.Image, cols, rows int) (string, error) {
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		return "", err
	}
	encoded := base64.StdEncoding.EncodeToString(pngBuf.Bytes())
	return fmt.Sprintf("\x1b]1337;File=inline=1;width=%d;height=%d;preserveAspectRatio=1:%s\x07", cols, rows, encoded), nil
}

func encodeSixel(img *image.NRGBA) string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return ""
	}

	// Composite transparent pixels against dark background before quantizing.
	opaque := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			blended := blendWithCheckerboard(c.R, c.G, c.B, c.A, x, y)
			opaque.SetRGBA(x, y, color.RGBA{R: blended.r, G: blended.g, B: blended.b, A: 255})
		}
	}

	paletted := image.NewPaletted(opaque.Bounds(), palette.Plan9)
	draw.FloydSteinberg.Draw(paletted, opaque.Bounds(), opaque, image.Point{})

	var out strings.Builder
	out.Grow(w * h)
	// DCS Sixel header with raster attributes (1:1 aspect ratio, WxH).
	fmt.Fprintf(&out, "\x1bPq\"1;1;%d;%d", w, h)

	// Emit palette definitions (0..255).
	for idx, c := range paletted.Palette {
		r, g, bl, _ := c.RGBA()
		rp := int(r>>8) * 100 / 255
		gp := int(g>>8) * 100 / 255
		bp := int(bl>>8) * 100 / 255
		fmt.Fprintf(&out, "#%d;2;%d;%d;%d", idx, rp, gp, bp)
	}

	used := make([]bool, len(paletted.Palette))
	bandRow := make([]byte, w)

	for y := 0; y < h; y += 6 {
		clear(used)
		maxY := min(6, h-y)
		for dy := 0; dy < maxY; dy++ {
			rowOff := (y + dy) * paletted.Stride
			for x := 0; x < w; x++ {
				used[paletted.Pix[rowOff+x]] = true
			}
		}

		firstColor := true
		for cIdx, ok := range used {
			if !ok {
				continue
			}

			lastNonZero := -1
			for x := 0; x < w; x++ {
				var mask byte
				for dy := 0; dy < maxY; dy++ {
					if paletted.Pix[(y+dy)*paletted.Stride+x] == uint8(cIdx) {
						mask |= 1 << dy
					}
				}
				bandRow[x] = 63 + mask
				if mask != 0 {
					lastNonZero = x
				}
			}
			if lastNonZero < 0 {
				continue
			}

			if !firstColor {
				out.WriteByte('$')
			}
			firstColor = false
			fmt.Fprintf(&out, "#%d", cIdx)

			// RLE encode up to lastNonZero.
			x := 0
			for x <= lastNonZero {
				ch := bandRow[x]
				run := 1
				for x+run <= lastNonZero && bandRow[x+run] == ch {
					run++
				}
				if run >= 4 {
					fmt.Fprintf(&out, "!%d%c", run, ch)
				} else {
					for k := 0; k < run; k++ {
						out.WriteByte(ch)
					}
				}
				x += run
			}
		}

		if y+6 < h {
			out.WriteByte('-')
		}
	}

	out.WriteString("\x1b\\")
	return out.String()
}

func clearKittyGraphicsSequence() string {
	return "\x1b_Ga=d,d=a,q=2;\x1b\\"
}
